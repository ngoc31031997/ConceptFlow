"""FfmpegAnimaticBuilder: builds an animatic from an AnimaticPlan with ffmpeg.

The voice-over comes first: every line's voice file is laid at its start second
on one silent track as long as the animatic. The picture is then cut into
pieces, each a shot held still or the fade or dissolve between two shots, and
every piece is encoded by its own ffmpeg run, so memory does not grow with the
number of shots. A last run joins the pieces, writes the line being read on the
picture when the plan asks for labels, and muxes the voice-over in. A fade is
centred on the shot boundary and the pieces are cut on whole frames of one
timeline, so the animatic is exactly as long as the sum of the shot durations
and every shot starts at the second the plan gives. See ADR-0061.

Both files are written next to their target and renamed into place, so a
failed build never leaves a half-written file under the name the document
points at.
"""

from __future__ import annotations

import contextvars
import logging
import os
import re
import shutil
import subprocess
import tempfile
from collections.abc import Sequence
from concurrent.futures import ThreadPoolExecutor
from concurrent.futures import TimeoutError as FutureTimeoutError
from dataclasses import dataclass
from typing import Protocol

from adapters.messaging.cancellation import run_cancellable
from domain.animatic import AnimaticPlan, AnimaticShot
from domain.errors import AssemblyEngineError
from domain.plan_fields import TRANSITION_CUT

logger = logging.getLogger(__name__)

FFMPEG_BINARY = "ffmpeg"
FFPROBE_BINARY = "ffprobe"
DEFAULT_ANIMATIC_TIMEOUT_SECONDS = 600
DEFAULT_FONT_FILE = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
VOICE_SAMPLE_RATE = 48000
LABEL_MARGIN = 12
# Label text height as a share of the frame height.
LABEL_FONT_SHARE = 1 / 22
LABEL_UNSAFE = re.compile(r"[^A-Za-z0-9._-]")
XFADE_NAMES = {"fade": "fade", "dissolve": "dissolve"}
# The pieces are encoded again when joined, so they are written fast and
# close to lossless.
PIECE_ENCODING = ["-c:v", "libx264", "-preset", "ultrafast", "-crf", "12", "-pix_fmt", "yuv420p"]


@dataclass(frozen=True)
class LineSpan:
    """When a line is heard: from start_seconds to end_seconds of the animatic."""

    line_id: str
    start_seconds: float
    end_seconds: float


def _seconds(value: float) -> str:
    return f"{value:.3f}"


def _even(value: float) -> int:
    return max(2, int(round(value / 2)) * 2)


def label_text(text: str) -> str:
    """A shot or line id as drawtext can show it: ids are ASCII letters,
    digits, dot, dash and underscore, so anything else (which the filtergraph
    would read as syntax) is dropped rather than escaped."""
    return LABEL_UNSAFE.sub("", text)


def _escape_option_path(path: str) -> str:
    escaped = path.replace("\\", "\\\\").replace(":", "\\:").replace("'", "\\'")
    return f"'{escaped}'"


@dataclass(frozen=True)
class Piece:
    """A run of frames of the timeline: one shot held still, or, when
    next_shot is set, the transition from shot to next_shot."""

    frames: int
    shot: AnimaticShot
    next_shot: AnimaticShot | None = None
    transition: str = ""


def timeline_pieces(plan: AnimaticPlan) -> list[Piece]:
    """The pieces of the picture in playing order. A fade or dissolve takes
    half its length from each shot it joins."""

    def frame(seconds: float) -> int:
        return int(round(seconds * plan.fps))

    pieces: list[Piece] = []
    cursor = 0
    for i, shot in enumerate(plan.shots):
        end = shot.start_seconds + shot.duration_seconds
        transition = shot.transition_out
        fades = transition is not None and transition.type != TRANSITION_CUT
        half = transition.duration_seconds / 2 if fades else 0
        fade_from = max(cursor, frame(end - half))
        fade_to = max(fade_from, frame(end + half))
        if fade_from > cursor:
            pieces.append(Piece(fade_from - cursor, shot))
        if fade_to > fade_from:
            pieces.append(Piece(fade_to - fade_from, shot, plan.shots[i + 1], transition.type))
        cursor = fade_to
    return pieces


class TimedVoiceLine(Protocol):
    """A voice file heard from start_seconds into the video."""

    audio_path: str
    start_seconds: float


def voice_track_args(lines: Sequence[TimedVoiceLine], total_seconds: float, voice_out: str) -> list[str]:
    """ffmpeg arguments of a voice-over pass: a silent mono track total_seconds
    long with each line delayed to its start and mixed at full level, written
    as 48 kHz mono 16-bit wav."""
    total = _seconds(total_seconds)
    args = ["-y", "-f", "lavfi", "-t", total, "-i", f"anullsrc=r={VOICE_SAMPLE_RATE}:cl=mono"]
    for line in lines:
        args += ["-i", line.audio_path]
    parts = []
    labels = ["[0:a]"]
    for i, line in enumerate(lines, start=1):
        delay_ms = int(round(line.start_seconds * 1000))
        parts.append(
            f"[{i}:a]aresample={VOICE_SAMPLE_RATE},aformat=sample_fmts=fltp:channel_layouts=mono,"
            f"adelay={delay_ms}:all=1[a{i}]"
        )
        labels.append(f"[a{i}]")
    parts.append(f"{''.join(labels)}amix=inputs={len(labels)}:duration=first:normalize=0[voice]")
    args += [
        "-filter_complex",
        ";".join(parts),
        "-map",
        "[voice]",
        "-t",
        total,
        "-c:a",
        "pcm_s16le",
        "-ar",
        str(VOICE_SAMPLE_RATE),
        "-ac",
        "1",
        voice_out,
    ]
    return args


def voice_args(plan: AnimaticPlan, voice_out: str) -> list[str]:
    """ffmpeg arguments of the animatic's voice-over pass (voice_track_args over its lines)."""
    return voice_track_args(plan.lines, plan.total_seconds, voice_out)


def _label_box(height: int, font_file: str) -> str:
    font_size = max(10, int(round(height * LABEL_FONT_SHARE)))
    font = _escape_option_path(font_file)
    return f"fontcolor=white:box=1:boxcolor=black@0.55:boxborderw=6:fontsize={font_size}:fontfile={font}"


def piece_filter(plan: AnimaticPlan, width: int, piece: Piece, font_file: str) -> str:
    """The filtergraph of one piece; its output is [video]."""
    shots = [piece.shot] if piece.next_shot is None else [piece.shot, piece.next_shot]
    chains = []
    for i, shot in enumerate(shots):
        chain = (
            f"[{i}:v]scale={width}:{plan.height}:force_original_aspect_ratio=decrease,"
            f"pad={width}:{plan.height}:(ow-iw)/2:(oh-ih)/2,setsar=1,fps={plan.fps},format=yuv420p"
        )
        if plan.labels:
            chain += (
                f",drawtext=text='{label_text(shot.shot_id)}':x={LABEL_MARGIN}:y=h-th-{LABEL_MARGIN}:"
                f"{_label_box(plan.height, font_file)}"
            )
        chains.append(chain)
    if piece.next_shot is None:
        return f"{chains[0]}[video]"
    return (
        f"{chains[0]}[from];{chains[1]}[to];[from][to]xfade=transition={XFADE_NAMES[piece.transition]}:"
        f"duration={_seconds(piece.frames / plan.fps)}:offset=0[video]"
    )


def piece_args(plan: AnimaticPlan, width: int, piece: Piece, out: str, font_file: str) -> list[str]:
    """ffmpeg arguments that encode one piece, without sound."""
    # One frame more than needed is read; -frames:v cuts the exact count.
    held = _seconds((piece.frames + 1) / plan.fps)
    shots = [piece.shot] if piece.next_shot is None else [piece.shot, piece.next_shot]
    args = ["-y"]
    for shot in shots:
        args += ["-loop", "1", "-framerate", str(plan.fps), "-t", held, "-i", shot.frame_path]
    return args + [
        "-filter_complex",
        piece_filter(plan, width, piece, font_file),
        "-map",
        "[video]",
        "-frames:v",
        str(piece.frames),
        *PIECE_ENCODING,
        out,
    ]


def caption_filter(plan: AnimaticPlan, lines: list[LineSpan], font_file: str) -> str:
    """The filtergraph of the joining run: the id of the line being read,
    when the plan asks for labels. Its output is [video]."""
    tail = "null"
    if plan.labels and lines:
        box = _label_box(plan.height, font_file)
        tail = ",".join(
            f"drawtext=text='{label_text(span.line_id)}':x=w-tw-{LABEL_MARGIN}:y=h-th-{LABEL_MARGIN}:{box}:"
            f"enable='between(t,{_seconds(span.start_seconds)},{_seconds(span.end_seconds)})'"
            for span in lines
        )
    return f"[0:v]{tail}[video]"


def join_args(
    plan: AnimaticPlan, lines: list[LineSpan], piece_list: str, voice_in: str, video_out: str, font_file: str
) -> list[str]:
    """ffmpeg arguments of the run that joins the pieces named in piece_list
    and muxes the voice-over."""
    return [
        "-y",
        "-f",
        "concat",
        "-safe",
        "0",
        "-i",
        piece_list,
        "-i",
        voice_in,
        "-filter_complex",
        caption_filter(plan, lines, font_file),
        "-map",
        "[video]",
        "-map",
        "1:a",
        "-t",
        _seconds(plan.total_seconds),
        "-c:v",
        "libx264",
        "-preset",
        "veryfast",
        "-crf",
        "28",
        "-pix_fmt",
        "yuv420p",
        "-c:a",
        "aac",
        "-b:a",
        "128k",
        "-movflags",
        "+faststart",
        "-f",
        "mp4",
        video_out,
    ]


def _probe(args: list[str]) -> str:
    result = subprocess.run([FFPROBE_BINARY, "-v", "error", *args], capture_output=True, text=True)
    if result.returncode != 0:
        raise AssemblyEngineError(f"ffprobe {args[-1]}: {result.stderr.strip()}")
    return result.stdout.strip()


def probe_duration(path: str) -> float:
    """Length of a media file in seconds."""
    raw = _probe(["-show_entries", "format=duration", "-of", "csv=p=0", path])
    try:
        return float(raw)
    except ValueError as exc:
        raise AssemblyEngineError(f"ffprobe {path}: không đọc được thời lượng {raw!r}") from exc


def probe_size(path: str) -> tuple[int, int]:
    """Width and height of an image or video."""
    raw = _probe(
        ["-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0:s=x", path]
    )
    try:
        w, h = raw.split("x")
        return int(w), int(h)
    except ValueError as exc:
        raise AssemblyEngineError(f"ffprobe {path}: không đọc được kích thước {raw!r}") from exc


def line_spans(plan: AnimaticPlan) -> list[LineSpan]:
    """When each line is heard, from its start and its voice file's length."""
    total = plan.total_seconds
    return [
        LineSpan(
            line.line_id, line.start_seconds, min(total, line.start_seconds + probe_duration(line.audio_path))
        )
        for line in plan.lines
    ]


class FfmpegAnimaticBuilder:
    """Builds the animatic video and its voice-over from a plan, in a worker
    thread with a bounded time."""

    def __init__(
        self, timeout_seconds: int = DEFAULT_ANIMATIC_TIMEOUT_SECONDS, font_file: str = DEFAULT_FONT_FILE
    ) -> None:
        self._timeout_seconds = timeout_seconds
        self._font_file = font_file
        self._executor = ThreadPoolExecutor(max_workers=1, thread_name_prefix="ffmpeg-animatic")

    def build(self, plan: AnimaticPlan) -> float:
        """Writes plan.video_path and plan.voice_path and returns the video's
        length. Any failure is AssemblyEngineError; the target files are then
        untouched."""
        ctx = contextvars.copy_context()
        future = self._executor.submit(ctx.run, self._run, plan)
        try:
            return future.result(timeout=self._timeout_seconds)
        except FutureTimeoutError as exc:
            raise AssemblyEngineError(f"dựng animatic quá {self._timeout_seconds} s") from exc
        except AssemblyEngineError:
            raise
        except Exception as exc:  # noqa: BLE001 — any engine failure becomes a domain error
            logger.exception("animatic build failed")
            raise AssemblyEngineError(str(exc)) from exc

    def _run(self, plan: AnimaticPlan) -> float:
        for path in (plan.video_path, plan.voice_path):
            os.makedirs(os.path.dirname(path), exist_ok=True)
        voice_tmp = plan.voice_path + ".part.wav"
        video_tmp = plan.video_path + ".part.mp4"
        pieces_dir = tempfile.mkdtemp(prefix=".animatic-pieces-", dir=os.path.dirname(plan.video_path))
        try:
            self._ffmpeg(voice_args(plan, voice_tmp))
            frame_w, frame_h = probe_size(plan.shots[0].frame_path)
            width = _even(plan.height * frame_w / frame_h)
            piece_list = self._encode_pieces(plan, width, pieces_dir)
            self._ffmpeg(
                join_args(plan, line_spans(plan), piece_list, voice_tmp, video_tmp, self._font_file)
            )
            duration = probe_duration(video_tmp)
            os.replace(voice_tmp, plan.voice_path)
            os.replace(video_tmp, plan.video_path)
            return duration
        finally:
            shutil.rmtree(pieces_dir, ignore_errors=True)
            for tmp in (voice_tmp, video_tmp):
                try:
                    os.remove(tmp)
                except FileNotFoundError:
                    pass

    def _encode_pieces(self, plan: AnimaticPlan, width: int, pieces_dir: str) -> str:
        """Encodes every piece into pieces_dir and returns the concat list of them."""
        names = []
        for i, piece in enumerate(timeline_pieces(plan)):
            name = f"piece-{i:05d}.mp4"
            self._ffmpeg(piece_args(plan, width, piece, os.path.join(pieces_dir, name), self._font_file))
            names.append(name)
        piece_list = os.path.join(pieces_dir, "pieces.txt")
        with open(piece_list, "w", encoding="utf-8") as f:
            f.writelines(f"file '{name}'\n" for name in names)
        return piece_list

    @staticmethod
    def _ffmpeg(args: list[str]) -> None:
        # Cancellable: inside a command this child is killed if the Creator cancels.
        result = run_cancellable([FFMPEG_BINARY, "-hide_banner", "-nostdin", *args])
        if result.returncode != 0:
            raise AssemblyEngineError(f"ffmpeg exited with code {result.returncode}: {result.stderr[-2000:]}")
