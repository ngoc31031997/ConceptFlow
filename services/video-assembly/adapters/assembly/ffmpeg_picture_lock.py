"""FfmpegPictureLockBuilder: builds a picture lock from a PictureLockPlan with ffmpeg.

First every clip's video is measured (ffprobe) and checked against the plan:
same width × height and fps, long enough; nothing is scaled or retimed to fit.
The voice-over comes next: every line's voice file is laid at its start second
on one silent track as long as the timeline (the voiceover wav, the stem the
sound mix of step 19 reads).

The picture is then cut into pieces on whole frames of the timeline: the part
of a clip that plays alone, or the fade or dissolve between two clips. A fade
is centred on the clips' boundary and each clip holds its last or first frame
(tpad clone, since step 16 renders no spare frames) for the half of the fade
that lies outside its own source range. Every piece is encoded losslessly by
its own ffmpeg run, which opens at most two clips, so memory does not grow with
the number of clips. A last run joins the pieces (concat demuxer), muxes the
voice-over in and encodes the film once at its delivery quality. The picture
lock is therefore exactly as long as the timeline and every clip starts at its
record_in. See ADR-0065.

Everything is written into a temporary folder next to output.dir and the
folder is renamed into place at the end, so a failed build leaves nothing
under the name visual-service points at.

While it builds it reports how far it has got through an optional callback:
the voice pass counts for the first VOICE_SHARE percent, the pieces for the
next PIECES_SHARE percent by the frames encoded, the joining run for the rest,
measured by ffmpeg's own -progress position over the timeline's length. The
percent stays below 100 until the build has succeeded.
"""

from __future__ import annotations

import json
import logging
import os
import shutil
import subprocess
import tempfile
import time
from collections.abc import Callable
from dataclasses import dataclass

from adapters.assembly.ffmpeg_animatic import (
    FFMPEG_BINARY,
    FFPROBE_BINARY,
    VOICE_SAMPLE_RATE,
    XFADE_NAMES,
    probe_duration,
    voice_track_args,
)
from adapters.messaging.cancellation import run_cancellable, run_cancellable_streaming
from domain.errors import AssemblyEngineError, MissingArtifactError
from domain.picture_lock import (
    EDIT_PROJECT_FOLDER,
    TIMELINE_FILE,
    ClipMedia,
    PictureLockClip,
    PictureLockPlan,
    check_clip_media,
)
from domain.plan_fields import TRANSITION_CUT

logger = logging.getLogger(__name__)

# A full re-encode of a long 1080p60/4k60 film takes many minutes; visual-service
# shows a build as failed after its own EDIT_BUILD_TIMEOUT (30 minutes).
DEFAULT_PICTURE_LOCK_TIMEOUT_SECONDS = 1800
VIDEO_CRF = "18"
VIDEO_PRESET = "medium"
AUDIO_BITRATE = "192k"
# Pieces are encoded again when joined; lossless keeps the picture lock one
# lossy generation away from the clips.
PIECE_ENCODING = ["-c:v", "libx264", "-preset", "ultrafast", "-qp", "0", "-pix_fmt", "yuv420p"]
PIECES_FOLDER = "pieces"
PIECE_LIST = "pieces.txt"
PROBE_TIMEOUT_SECONDS = 60
FOLDER_MODE = 0o755
# Share of the build's percent the voice pass stands for: it only lays a few
# short wav files on one track.
VOICE_SHARE = 5
# Share of the pieces: one ffmpeg start, a decode and a fast lossless encode per
# piece, measured at a bit under half of the picture's time on a 71-clip
# 1080p60 film; the joining run encodes every frame again with VIDEO_PRESET.
PIECES_SHARE = 40
# The percent is held below this until the build has succeeded.
DONE_PERCENT = 100
PHASE_VOICE = "voice"
PHASE_VIDEO = "video"

# Called with the running pass (PHASE_VOICE or PHASE_VIDEO) and the whole build's percent.
ProgressCallback = Callable[[str, int], None]


def _seconds(value: float) -> str:
    return f"{value:.3f}"


def _frame(seconds: float, fps: int) -> int:
    return int(round(seconds * fps))


@dataclass(frozen=True)
class Piece:
    """frames frames of the timeline from start_frame on: clip alone, or the
    fade or dissolve (an xfade name) from clip into next_clip."""

    start_frame: int
    frames: int
    clip: PictureLockClip
    next_clip: PictureLockClip | None = None
    transition: str = ""


def timeline_pieces(plan: PictureLockPlan) -> list[Piece]:
    """The pieces of the picture in playing order; together they cover every
    frame of the timeline once. A fade or dissolve takes half its length from
    each clip it joins."""
    pieces: list[Piece] = []
    cursor = 0
    for i, clip in enumerate(plan.clips):
        end = clip.record_in_seconds + clip.duration_seconds
        transition = clip.transition_out
        fades = transition is not None and transition.type != TRANSITION_CUT
        half = transition.duration_seconds / 2 if fades else 0.0
        fade_from = max(cursor, _frame(end - half, plan.fps))
        fade_to = max(fade_from, _frame(end + half, plan.fps))
        if fade_from > cursor:
            pieces.append(Piece(cursor, fade_from - cursor, clip))
        if fade_to > fade_from:
            pieces.append(
                Piece(fade_from, fade_to - fade_from, clip, plan.clips[i + 1], XFADE_NAMES[transition.type])
            )
        cursor = fade_to
    return pieces


def _clip_chain(plan: PictureLockPlan, piece: Piece, clip: PictureLockClip, index: int) -> str:
    """The chain that turns input index into clip's frames over the piece.

    The source is cut on whole frames (the clip file has the plan's fps, see
    check_clip_media). Before the clip's source_in the first frame is held,
    past its source_out the last one; the tail is padded by one spare frame
    more than the piece needs, so a clip file up to one frame short still fills
    it. The only setpts comes before fps: one after it would mark the stream
    variable-rate, which xfade refuses.
    """
    offset = piece.start_frame - _frame(clip.record_in_seconds, plan.fps)
    first = _frame(clip.source_in_seconds, plan.fps) + max(0, offset)
    last = _frame(clip.source_out_seconds, plan.fps)
    return (
        f"[{index}:v]trim=start_frame={first}:end_frame={last},setpts=PTS-STARTPTS,"
        f"fps={plan.fps},setsar=1,format=yuv420p,"
        f"tpad=start={max(0, -offset)}:start_mode=clone:stop={piece.frames + 1}:stop_mode=clone"
    )


def piece_filter(plan: PictureLockPlan, piece: Piece) -> str:
    """The filtergraph of one piece; its output is [video]."""
    if piece.next_clip is None:
        return f"{_clip_chain(plan, piece, piece.clip, 0)}[video]"
    return (
        f"{_clip_chain(plan, piece, piece.clip, 0)}[from];"
        f"{_clip_chain(plan, piece, piece.next_clip, 1)}[to];"
        f"[from][to]xfade=transition={piece.transition}:"
        f"duration={_seconds(piece.frames / plan.fps)}:offset=0[video]"
    )


def piece_args(plan: PictureLockPlan, piece: Piece, out: str) -> list[str]:
    """ffmpeg arguments that encode one piece losslessly, without sound."""
    clips = [piece.clip] if piece.next_clip is None else [piece.clip, piece.next_clip]
    args = ["-y"]
    for clip in clips:
        args += ["-i", clip.video_path]
    return args + [
        "-filter_complex",
        piece_filter(plan, piece),
        "-map",
        "[video]",
        "-frames:v",
        str(piece.frames),
        *PIECE_ENCODING,
        out,
    ]


def join_args(plan: PictureLockPlan, piece_list: str, voice_in: str, video_out: str) -> list[str]:
    """ffmpeg arguments of the run that joins the pieces named in piece_list,
    muxes the voice-over in and encodes the picture lock."""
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
        "-map",
        "0:v",
        "-map",
        "1:a",
        "-t",
        _seconds(plan.total_seconds),
        "-c:v",
        "libx264",
        "-preset",
        VIDEO_PRESET,
        "-crf",
        VIDEO_CRF,
        "-pix_fmt",
        "yuv420p",
        "-c:a",
        "aac",
        "-b:a",
        AUDIO_BITRATE,
        "-ar",
        str(VOICE_SAMPLE_RATE),
        "-movflags",
        "+faststart",
        "-f",
        "mp4",
        video_out,
    ]


def _ratio(raw: str) -> float:
    num, _, den = raw.partition("/")
    return float(num) / float(den or 1)


def probe_clip(path: str) -> ClipMedia:
    """Width, height, frame rate and length of a video file's first video stream."""
    result = subprocess.run(
        [
            FFPROBE_BINARY,
            "-v",
            "error",
            "-select_streams",
            "v:0",
            "-show_entries",
            "stream=width,height,r_frame_rate:format=duration",
            "-of",
            "json",
            path,
        ],
        capture_output=True,
        text=True,
        timeout=PROBE_TIMEOUT_SECONDS,
    )
    if result.returncode != 0:
        raise AssemblyEngineError(f"ffprobe {path}: {result.stderr.strip()}")
    try:
        info = json.loads(result.stdout)
        stream = info["streams"][0]
        return ClipMedia(
            width=int(stream["width"]),
            height=int(stream["height"]),
            fps=_ratio(stream["r_frame_rate"]),
            duration_seconds=float(info["format"]["duration"]),
        )
    except (ValueError, KeyError, IndexError, ZeroDivisionError) as exc:
        raise MissingArtifactError(f"{path}: không đọc được luồng video ({exc})") from exc


class FfmpegPictureLockBuilder:
    """Builds the picture lock, its voiceover and its edit project from a plan,
    within a bounded time."""

    def __init__(self, timeout_seconds: int = DEFAULT_PICTURE_LOCK_TIMEOUT_SECONDS) -> None:
        self._timeout_seconds = timeout_seconds

    def build(self, plan: PictureLockPlan, on_progress: ProgressCallback | None = None) -> float:
        """Writes plan.output_dir (video, voiceover, edit-project/timeline.json)
        and returns the video's measured length in seconds.

        on_progress, when given, is called from this thread at the start of
        each pass and once per whole-percent the pieces and the joining run
        advance; an exception it raises is logged and does not stop the build.

        A clip file that does not match the plan raises MissingArtifactError;
        any other failure, including the time limit, is AssemblyEngineError.
        Either way output.dir is not created and the temporary folder is gone.
        """
        deadline = time.monotonic() + self._timeout_seconds
        try:
            return self._run(plan, deadline, _SafeProgress(on_progress))
        except (AssemblyEngineError, MissingArtifactError):
            raise
        except subprocess.TimeoutExpired as exc:
            raise AssemblyEngineError(f"dựng picture lock quá {self._timeout_seconds} s") from exc
        except Exception as exc:  # noqa: BLE001 — any engine failure becomes a domain error
            logger.exception("picture lock build failed")
            raise AssemblyEngineError(str(exc)) from exc

    def _run(self, plan: PictureLockPlan, deadline: float, progress: _SafeProgress) -> float:
        media = {path: probe_clip(path) for path in {clip.video_path for clip in plan.clips}}
        check_clip_media(plan, media)
        parent = os.path.dirname(plan.output_dir)
        os.makedirs(parent, exist_ok=True)
        tmp = tempfile.mkdtemp(prefix=f".{os.path.basename(plan.output_dir)}.part-", dir=parent)
        try:
            os.chmod(tmp, FOLDER_MODE)
            voice = os.path.join(tmp, plan.voice_name)
            video = os.path.join(tmp, plan.video_name)
            progress(PHASE_VOICE, 0)
            self._ffmpeg(voice_track_args(plan.lines, plan.total_seconds, voice), deadline)
            progress(PHASE_VIDEO, VOICE_SHARE)
            pieces_dir = os.path.join(tmp, PIECES_FOLDER)
            os.mkdir(pieces_dir)
            piece_list = self._encode_pieces(plan, pieces_dir, deadline, progress)
            self._ffmpeg(
                join_args(plan, piece_list, voice, video),
                deadline,
                on_line=progress.join_line_reader(plan.total_seconds) if progress.active else None,
            )
            shutil.rmtree(pieces_dir)
            project = os.path.join(tmp, EDIT_PROJECT_FOLDER)
            os.mkdir(project, FOLDER_MODE)
            with open(os.path.join(project, TIMELINE_FILE), "w", encoding="utf-8") as f:
                json.dump(plan.payload, f, ensure_ascii=False, indent=2)
            duration = probe_duration(video)
            if os.path.lexists(plan.output_dir):
                raise AssemblyEngineError(f"{plan.output_dir} đã tồn tại, không ghi đè")
            os.rename(tmp, plan.output_dir)
            return duration
        finally:
            if os.path.lexists(tmp):
                try:
                    shutil.rmtree(tmp)
                except OSError:
                    logger.exception("could not remove the temporary picture lock folder %s", tmp)

    def _encode_pieces(
        self, plan: PictureLockPlan, pieces_dir: str, deadline: float, progress: _SafeProgress
    ) -> str:
        """Encodes every piece into pieces_dir and returns the concat list of them."""
        pieces = timeline_pieces(plan)
        total = sum(piece.frames for piece in pieces)
        done = 0
        names = []
        for i, piece in enumerate(pieces):
            name = f"piece-{i:05d}.mp4"
            self._ffmpeg(piece_args(plan, piece, os.path.join(pieces_dir, name)), deadline)
            names.append(name)
            done += piece.frames
            progress.pieces_done(done, total)
        piece_list = os.path.join(pieces_dir, PIECE_LIST)
        with open(piece_list, "w", encoding="utf-8") as f:
            f.writelines(f"file '{name}'\n" for name in names)
        return piece_list

    def _ffmpeg(self, args: list[str], deadline: float, on_line: Callable[[str], None] | None = None) -> None:
        """Runs one ffmpeg pass within the time left; with on_line, ffmpeg writes
        its -progress key=value lines to stdout and each reaches on_line."""
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise AssemblyEngineError(f"dựng picture lock quá {self._timeout_seconds} s")
        base = [FFMPEG_BINARY, "-hide_banner", "-nostdin"]
        if on_line is None:
            result = run_cancellable([*base, *args], timeout=remaining)
        else:
            result = run_cancellable_streaming(
                [*base, "-progress", "pipe:1", "-nostats", *args], on_line, timeout=remaining
            )
        if result.returncode != 0:
            raise AssemblyEngineError(f"ffmpeg exited with code {result.returncode}: {result.stderr[-2000:]}")


class _SafeProgress:
    """Forwards progress to the caller's callback, at most once per whole percent,
    and never lets the callback fail the build."""

    def __init__(self, callback: ProgressCallback | None) -> None:
        self._callback = callback
        self._last = -1

    @property
    def active(self) -> bool:
        """Whether anyone listens: without a callback ffmpeg writes no progress."""
        return self._callback is not None

    def __call__(self, phase: str, percent: int) -> None:
        if self._callback is None or percent <= self._last:
            return
        self._last = percent
        try:
            self._callback(phase, percent)
        except Exception:  # noqa: BLE001 — progress is UX-only, never fail the build
            logger.exception("picture lock progress callback failed; continuing")

    def pieces_done(self, done_frames: int, total_frames: int) -> None:
        """Reports the pieces' share of the percent once done_frames of
        total_frames are encoded."""
        if total_frames > 0:
            self(PHASE_VIDEO, VOICE_SHARE + done_frames * PIECES_SHARE // total_frames)

    def join_line_reader(self, total_seconds: float) -> Callable[[str], None]:
        """A reader of the joining run's ffmpeg -progress lines that turns the
        encoded position over total_seconds into that run's share of the percent."""
        base = VOICE_SHARE + PIECES_SHARE
        span = DONE_PERCENT - 1 - base

        def on_line(line: str) -> None:
            key, _, value = line.strip().partition("=")
            # out_time_us and (despite its name) out_time_ms are both microseconds.
            if key not in ("out_time_us", "out_time_ms") or not value.isdigit() or total_seconds <= 0:
                return
            done = min(1.0, int(value) / 1_000_000 / total_seconds)
            self(PHASE_VIDEO, base + int(done * span))

        return on_line
