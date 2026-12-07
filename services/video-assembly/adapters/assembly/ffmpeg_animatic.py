"""FfmpegAnimaticBuilder: builds an animatic from an AnimaticPlan with ffmpeg.

Two passes. The first lays every line's voice file at its start second on one
silent track as long as the animatic (the temporary voice-over wav). The
second holds each still frame, joins the frames with a cut (concat) or a
cross-fade (xfade) centred on the shot boundary, writes the shot id and the
line being read on the picture when the plan asks for labels, and muxes the
voice-over in. A fade of d seconds lengthens both shots it joins by d/2, so
the animatic is exactly as long as the sum of the shot durations and every
shot starts at the second the plan gives. See ADR-0061.

Both files are written next to their target and renamed into place, so a
failed build never leaves a half-written file under the name the document
points at.
"""

from __future__ import annotations

import contextvars
import logging
import os
import re
import subprocess
from collections.abc import Sequence
from concurrent.futures import ThreadPoolExecutor
from concurrent.futures import TimeoutError as FutureTimeoutError
from dataclasses import dataclass
from typing import Protocol

from adapters.messaging.cancellation import run_cancellable
from domain.animatic import AnimaticPlan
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


def clip_lengths(plan: AnimaticPlan) -> list[float]:
    """How long each frame is held: its duration plus half of each fade it takes part in."""
    out = []
    for i, shot in enumerate(plan.shots):
        length = shot.duration_seconds
        if shot.transition_out is not None and shot.transition_out.type != TRANSITION_CUT:
            length += shot.transition_out.duration_seconds / 2
        if i > 0:
            prev = plan.shots[i - 1].transition_out
            if prev is not None and prev.type != TRANSITION_CUT:
                length += prev.duration_seconds / 2
        out.append(length)
    return out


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


def video_filter(plan: AnimaticPlan, width: int, lines: list[LineSpan], font_file: str) -> str:
    """The filtergraph of the picture pass; its output is [video]."""
    height = plan.height
    font_size = max(10, int(round(height * LABEL_FONT_SHARE)))
    font = _escape_option_path(font_file)
    box = f"fontcolor=white:box=1:boxcolor=black@0.55:boxborderw=6:fontsize={font_size}:fontfile={font}"
    parts = []
    for i, shot in enumerate(plan.shots):
        chain = (
            f"[{i}:v]scale={width}:{height}:force_original_aspect_ratio=decrease,"
            f"pad={width}:{height}:(ow-iw)/2:(oh-ih)/2,setsar=1,fps={plan.fps},format=yuv420p"
        )
        if plan.labels:
            chain += (
                f",drawtext=text='{label_text(shot.shot_id)}':x={LABEL_MARGIN}:y=h-th-{LABEL_MARGIN}:{box}"
            )
        parts.append(f"{chain}[v{i}]")
    lengths = clip_lengths(plan)
    acc, held = "[v0]", lengths[0]
    for i in range(1, len(plan.shots)):
        out = f"[j{i}]"
        transition = plan.shots[i - 1].transition_out
        if transition is None or transition.type == TRANSITION_CUT:
            parts.append(f"{acc}[v{i}]concat=n=2:v=1:a=0{out}")
            held += lengths[i]
        else:
            d = transition.duration_seconds
            parts.append(
                f"{acc}[v{i}]xfade=transition={XFADE_NAMES[transition.type]}:"
                f"duration={_seconds(d)}:offset={_seconds(held - d)}{out}"
            )
            held += lengths[i] - d
        acc = out
    tail = "null"
    if plan.labels and lines:
        tail = ",".join(
            f"drawtext=text='{label_text(span.line_id)}':x=w-tw-{LABEL_MARGIN}:y=h-th-{LABEL_MARGIN}:{box}:"
            f"enable='between(t,{_seconds(span.start_seconds)},{_seconds(span.end_seconds)})'"
            for span in lines
        )
    parts.append(f"{acc}{tail}[video]")
    return ";".join(parts)


def video_args(
    plan: AnimaticPlan, width: int, lines: list[LineSpan], voice_in: str, video_out: str, font_file: str
) -> list[str]:
    """ffmpeg arguments of the picture pass, which also muxes the voice-over."""
    args = ["-y"]
    for shot, length in zip(plan.shots, clip_lengths(plan), strict=False):
        args += ["-loop", "1", "-framerate", str(plan.fps), "-t", _seconds(length), "-i", shot.frame_path]
    args += ["-i", voice_in]
    voice_index = len(plan.shots)
    args += [
        "-filter_complex",
        video_filter(plan, width, lines, font_file),
        "-map",
        "[video]",
        "-map",
        f"{voice_index}:a",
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
    return args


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
        try:
            self._ffmpeg(voice_args(plan, voice_tmp))
            frame_w, frame_h = probe_size(plan.shots[0].frame_path)
            width = _even(plan.height * frame_w / frame_h)
            self._ffmpeg(video_args(plan, width, line_spans(plan), voice_tmp, video_tmp, self._font_file))
            duration = probe_duration(video_tmp)
            os.replace(voice_tmp, plan.voice_path)
            os.replace(video_tmp, plan.video_path)
            return duration
        finally:
            for tmp in (voice_tmp, video_tmp):
                try:
                    os.remove(tmp)
                except FileNotFoundError:
                    pass

    @staticmethod
    def _ffmpeg(args: list[str]) -> None:
        # Cancellable: inside a command this child is killed if the Creator cancels.
        result = run_cancellable([FFMPEG_BINARY, "-hide_banner", "-nostdin", *args])
        if result.returncode != 0:
            raise AssemblyEngineError(f"ffmpeg exited with code {result.returncode}: {result.stderr[-2000:]}")
