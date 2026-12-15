"""FfmpegPictureLockBuilder: builds a picture lock from a PictureLockPlan with ffmpeg.

First every clip's video is measured (ffprobe) and checked against the plan:
same width × height and fps, long enough; nothing is scaled or retimed to fit.
Then two passes. The first lays every line's voice file at its start second
on one silent track as long as the timeline (the voiceover wav, the stem the
sound mix of step 19 reads). The second cuts each clip to [source_in;
source_out), normalises its frame rate, holds its first and last frame for half
of each fade or dissolve it takes part in (tpad clone, since step 16 renders
no spare frames), joins the clips with concat (cut) or xfade centred on their
boundary, and muxes the voiceover in. The picture lock is therefore exactly as
long as the timeline and every clip starts at its record_in. See ADR-0065.

Everything is written into a temporary folder next to output.dir and the
folder is renamed into place at the end, so a failed build leaves nothing
under the name visual-service points at.

While it builds it reports how far it has got through an optional callback:
the voice pass counts for the first VOICE_SHARE percent, the picture pass for
the rest, measured by ffmpeg's own -progress position over the timeline's
length. The percent stays below 100 until the build has succeeded.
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
PROBE_TIMEOUT_SECONDS = 60
FOLDER_MODE = 0o755
# Share of the build's percent the voice pass stands for: it only lays a few
# short wav files on one track, while the picture pass encodes every frame.
VOICE_SHARE = 5
# The percent is held below this until the build has succeeded.
DONE_PERCENT = 100
PHASE_VOICE = "voice"
PHASE_VIDEO = "video"

# Called with the running pass (PHASE_VOICE or PHASE_VIDEO) and the whole build's percent.
ProgressCallback = Callable[[str, int], None]


def _seconds(value: float) -> str:
    return f"{value:.3f}"


def _half(transition) -> float:
    """Half of a fade or dissolve, the time a clip's edge frame is held for it; 0 for a cut or none."""
    if transition is None or transition.type == TRANSITION_CUT:
        return 0.0
    return transition.duration_seconds / 2


def clip_lengths(plan: PictureLockPlan) -> list[float]:
    """How long each clip lasts in the join: its duration plus half of each fade it takes part in."""
    out = []
    for i, clip in enumerate(plan.clips):
        before = _half(plan.clips[i - 1].transition_out) if i > 0 else 0.0
        out.append(clip.duration_seconds + before + _half(clip.transition_out))
    return out


def video_filter(plan: PictureLockPlan) -> str:
    """The filtergraph of the picture pass; its output is [video].

    Each clip pads its tail by one spare frame more than it needs before the
    final trim, so a clip file up to one frame short (accepted by
    check_clip_media) still fills its exact length. The only setpts comes
    before fps: one after it would mark the stream variable-rate, which xfade
    refuses, and tpad already starts each clip at 0.
    """
    frame = 1 / plan.fps
    lengths = clip_lengths(plan)
    parts = []
    for i, clip in enumerate(plan.clips):
        before = _half(plan.clips[i - 1].transition_out) if i > 0 else 0.0
        after = _half(clip.transition_out)
        parts.append(
            f"[{i}:v]trim=start={_seconds(clip.source_in_seconds)}:end={_seconds(clip.source_out_seconds)},"
            f"setpts=PTS-STARTPTS,fps={plan.fps},setsar=1,format=yuv420p,"
            f"tpad=start_mode=clone:start_duration={_seconds(before)}:"
            f"stop_mode=clone:stop_duration={_seconds(after + frame)},"
            f"trim=duration={_seconds(lengths[i])}[v{i}]"
        )
    acc, held = "[v0]", lengths[0]
    for i in range(1, len(plan.clips)):
        out = f"[j{i}]"
        transition = plan.clips[i - 1].transition_out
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
    parts.append(f"{acc}null[video]")
    return ";".join(parts)


def video_args(plan: PictureLockPlan, voice_in: str, video_out: str) -> list[str]:
    """ffmpeg arguments of the picture pass, which also muxes the voiceover."""
    args = ["-y"]
    for clip in plan.clips:
        args += ["-i", clip.video_path]
    args += ["-i", voice_in]
    args += [
        "-filter_complex",
        video_filter(plan),
        "-map",
        "[video]",
        "-map",
        f"{len(plan.clips)}:a",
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
    return args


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
        each pass and once per whole-percent the picture pass advances; an
        exception it raises is logged and does not stop the build.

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
            self._ffmpeg(
                video_args(plan, voice, video),
                deadline,
                on_line=progress.video_line_reader(plan.total_seconds) if progress.active else None,
            )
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

    def video_line_reader(self, total_seconds: float) -> Callable[[str], None]:
        """A reader of ffmpeg -progress lines that turns the encoded position over
        total_seconds into the picture pass's share of the percent."""
        span = DONE_PERCENT - 1 - VOICE_SHARE

        def on_line(line: str) -> None:
            key, _, value = line.strip().partition("=")
            # out_time_us and (despite its name) out_time_ms are both microseconds.
            if key not in ("out_time_us", "out_time_ms") or not value.isdigit() or total_seconds <= 0:
                return
            done = min(1.0, int(value) / 1_000_000 / total_seconds)
            self(PHASE_VIDEO, VOICE_SHARE + int(done * span))

        return on_line
