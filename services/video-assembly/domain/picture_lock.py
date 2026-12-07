"""The plan of a picture-lock build (step 18), as visual-service computes it.

A picture lock is the approved shot videos of step 16 joined in timeline
order by their transitions, with the official voice-over (one voice file per
script line, placed at the second the plan gives) muxed in. visual-service
owns the timeline; this service follows the plan exactly and refuses one it
cannot follow, never scaling, retiming or reordering anything to make it fit.
See ADR-0065.
"""

from __future__ import annotations

import os
import re
from collections.abc import Mapping
from dataclasses import dataclass
from typing import Any

from domain.errors import MissingArtifactError
from domain.plan_fields import (
    TIMING_TOLERANCE_SECONDS,
    Transition,
    inside_project,
    int_in,
    number,
    parse_transition,
)

SHARED_ROOT = "/shared"
EDIT_FOLDER = "edit"
EDIT_PROJECT_FOLDER = "edit-project"
TIMELINE_FILE = "timeline.json"
MIN_DIMENSION = 16
MAX_DIMENSION = 3840
MIN_FPS = 1
MAX_FPS = 60
# A clip's frame rate is read back as a ratio (60/1, 30000/1001); this much
# difference from the plan's fps still counts as the same rate.
FPS_TOLERANCE = 0.01
VIDEO_NAME = re.compile(r"[A-Za-z0-9._-]+\.mp4")
VOICE_NAME = re.compile(r"[A-Za-z0-9._-]+\.wav")


@dataclass(frozen=True)
class PictureLockClip:
    """One shot video, used from source_in to source_out and placed at record_in."""

    shot_id: str
    video_path: str
    source_in_seconds: float
    source_out_seconds: float
    record_in_seconds: float
    transition_out: Transition | None

    @property
    def duration_seconds(self) -> float:
        return self.source_out_seconds - self.source_in_seconds


@dataclass(frozen=True)
class PictureLockLine:
    """One line's voice file, starting start_seconds into the picture lock."""

    line_id: str
    audio_path: str
    start_seconds: float


@dataclass(frozen=True)
class ClipMedia:
    """What a clip's video file really is, as measured from the file."""

    width: int
    height: int
    fps: float
    duration_seconds: float


@dataclass(frozen=True)
class PictureLockPlan:
    """Everything one build needs: where to write, the frame size and rate,
    the clips in timeline order, the voice lines and the command payload
    itself (written as the edit project's timeline.json)."""

    build_no: int
    output_dir: str
    video_name: str
    voice_name: str
    width: int
    height: int
    fps: int
    clips: tuple[PictureLockClip, ...]
    lines: tuple[PictureLockLine, ...]
    payload: Mapping[str, Any]

    @property
    def total_seconds(self) -> float:
        last = self.clips[-1]
        return last.record_in_seconds + last.duration_seconds

    @property
    def video_path(self) -> str:
        return os.path.join(self.output_dir, self.video_name)

    @property
    def voice_path(self) -> str:
        return os.path.join(self.output_dir, self.voice_name)

    @property
    def project_path(self) -> str:
        """The edit project folder, with a trailing slash as the document writes it."""
        return os.path.join(self.output_dir, EDIT_PROJECT_FOLDER) + os.sep


def _project_dir(project_id: str) -> str:
    return os.path.join(SHARED_ROOT, project_id)


def _file_name(output: dict, key: str, pattern: re.Pattern[str]) -> str:
    value = output.get(key)
    if not isinstance(value, str) or not pattern.fullmatch(value) or value.startswith("."):
        raise MissingArtifactError(f"output.{key}: {value!r} không phải tên file hợp lệ")
    return value


def _output_dir(output: dict, project_id: str) -> str:
    project = _project_dir(project_id)
    path = inside_project(output.get("dir"), project, "output.dir")
    edit_root = os.path.join(project, EDIT_FOLDER)
    if os.path.commonpath([edit_root, path]) != edit_root or path == edit_root:
        raise MissingArtifactError(f"output.dir: {path} phải nằm dưới {edit_root}/")
    if os.path.lexists(path):
        raise MissingArtifactError(f"output.dir: {path} đã tồn tại, không ghi đè")
    return path


def _clips(raw_clips, project_id: str) -> list[PictureLockClip]:
    if not isinstance(raw_clips, list) or not raw_clips:
        raise MissingArtifactError("kế hoạch không có clip nào")
    project = _project_dir(project_id)
    clips: list[PictureLockClip] = []
    expected_in = 0.0
    for i, raw in enumerate(raw_clips):
        if not isinstance(raw, dict):
            raise MissingArtifactError(f"clips[{i}] phải là object")
        shot_id = raw.get("shot_id")
        if not isinstance(shot_id, str) or not shot_id:
            raise MissingArtifactError(f"clips[{i}]: thiếu shot_id")
        video = inside_project(raw.get("video_path"), project, f"{shot_id} video_path")
        if not os.path.isfile(video):
            raise MissingArtifactError(f"{shot_id}: không có file video {video}")
        source_in = number(raw, "source_in_seconds", shot_id)
        source_out = number(raw, "source_out_seconds", shot_id)
        if source_in < 0 or source_out <= source_in:
            raise MissingArtifactError(
                f"{shot_id}: đoạn dùng [{source_in}; {source_out}) phải bắt đầu từ 0 trở lên và dài hơn 0"
            )
        record_in = number(raw, "record_in_seconds", shot_id)
        if abs(record_in - expected_in) > TIMING_TOLERANCE_SECONDS:
            raise MissingArtifactError(
                f"{shot_id}: record_in {record_in} s, phải là {round(expected_in, 3)} s (clip liên tục)"
            )
        duration = source_out - source_in
        transition = parse_transition(raw.get("transition_out"), shot_id, duration)
        clips.append(PictureLockClip(shot_id, video, source_in, source_out, expected_in, transition))
        expected_in += duration
    if clips[-1].transition_out is not None:
        raise MissingArtifactError(f"{clips[-1].shot_id} là clip cuối, không có chuyển cảnh ra")
    for prev, nxt in zip(clips, clips[1:], strict=False):
        if prev.transition_out is None:
            raise MissingArtifactError(f"{prev.shot_id}: thiếu chuyển cảnh sang {nxt.shot_id}")
        if prev.transition_out.duration_seconds > nxt.duration_seconds:
            raise MissingArtifactError(f"{prev.shot_id}: chuyển cảnh dài hơn {nxt.shot_id}")
    return clips


def _lines(narration, project_id: str, total: float) -> list[PictureLockLine]:
    if not isinstance(narration, dict) or not isinstance(narration.get("lines"), list):
        raise MissingArtifactError("thiếu narration.lines")
    project = _project_dir(project_id)
    lines: list[PictureLockLine] = []
    for i, raw in enumerate(narration["lines"]):
        if not isinstance(raw, dict):
            raise MissingArtifactError(f"narration.lines[{i}] phải là object")
        line_id = raw.get("line_id")
        if not isinstance(line_id, str) or not line_id:
            raise MissingArtifactError(f"narration.lines[{i}]: thiếu line_id")
        audio = inside_project(raw.get("audio_path"), project, f"{line_id} audio_path")
        if not os.path.isfile(audio):
            raise MissingArtifactError(f"{line_id}: không có file giọng {audio}")
        start = number(raw, "start_seconds", line_id)
        if not 0 <= start < total:
            raise MissingArtifactError(
                f"{line_id}: bắt đầu ở {start} s, ngoài picture lock dài {round(total, 3)} s"
            )
        lines.append(PictureLockLine(line_id, audio, start))
    return lines


def parse_picture_lock_plan(payload: dict, project_id: str) -> PictureLockPlan:
    """Reads and checks the plan of an assemble_picture_lock command.

    Every path must lie in /shared/{project_id}/; output.dir lies under its
    edit/ folder and must not exist yet; every clip and voice file exists;
    clips follow each other with no gap or overlap; the last clip has no
    transition out, every other one has one, and a fade or dissolve is never
    longer than either clip it joins (it is centred on their boundary); every
    line starts inside the picture lock. A plan that breaks any of this raises
    MissingArtifactError naming what is wrong. The clip files' own size, rate
    and length are checked by check_clip_media once they are measured.
    """
    build_no = payload.get("build_no")
    if isinstance(build_no, bool) or not isinstance(build_no, int) or build_no < 1:
        raise MissingArtifactError("thiếu build_no")
    output = payload.get("output")
    if not isinstance(output, dict):
        raise MissingArtifactError("thiếu output")
    output_dir = _output_dir(output, project_id)
    video_name = _file_name(output, "video_name", VIDEO_NAME)
    voice_name = _file_name(output, "voice_name", VOICE_NAME)
    width = int_in(output, "width", MIN_DIMENSION, MAX_DIMENSION, "output")
    height = int_in(output, "height", MIN_DIMENSION, MAX_DIMENSION, "output")
    if width % 2 or height % 2:
        raise MissingArtifactError(f"output: {width} × {height} phải là số chẵn (h264 yuv420p)")
    fps = int_in(output, "fps", MIN_FPS, MAX_FPS, "output")

    clips = _clips(payload.get("clips"), project_id)
    total = clips[-1].record_in_seconds + clips[-1].duration_seconds
    lines = _lines(payload.get("narration"), project_id, total)
    return PictureLockPlan(
        build_no,
        output_dir,
        video_name,
        voice_name,
        width,
        height,
        fps,
        tuple(clips),
        tuple(lines),
        payload,
    )


def check_clip_media(plan: PictureLockPlan, media: Mapping[str, ClipMedia]) -> None:
    """Refuses a clip whose file is not the plan's width × height and fps, or is
    shorter than its source_out less one frame. media maps each clip's
    video_path to what was measured from it."""
    frame = 1 / plan.fps
    for clip in plan.clips:
        m = media[clip.video_path]
        if (m.width, m.height) != (plan.width, plan.height):
            raise MissingArtifactError(
                f"{clip.shot_id}: video {m.width} × {m.height}, picture lock cần {plan.width} × {plan.height}"
            )
        if abs(m.fps - plan.fps) > FPS_TOLERANCE:
            raise MissingArtifactError(
                f"{clip.shot_id}: video {m.fps:g} fps, picture lock cần {plan.fps} fps"
            )
        if m.duration_seconds < clip.source_out_seconds - frame:
            raise MissingArtifactError(
                f"{clip.shot_id}: video dài {m.duration_seconds:.3f} s, cần tới {clip.source_out_seconds} s"
            )
