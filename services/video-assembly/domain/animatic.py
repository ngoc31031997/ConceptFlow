"""The plan of an animatic build, as visual-service computes it.

An animatic is the storyboard's still frames held for the motion-spec's shot
durations, joined by its transitions, with the temporary voice-over of each
line placed at the second the plan gives. visual-service owns the timing; this
service follows the plan exactly and refuses one it cannot follow, so a wrong
plan fails loudly instead of producing a video whose times do not match the
document that points at it. See ADR-0061.
"""

from __future__ import annotations

import os
from dataclasses import dataclass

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
MIN_HEIGHT = 144
MAX_HEIGHT = 2160
MIN_FPS = 1
MAX_FPS = 60

# A shot's transition_out, read by the shared plan reader.
AnimaticTransition = Transition


@dataclass(frozen=True)
class AnimaticShot:
    """One still frame held from start_seconds for duration_seconds."""

    shot_id: str
    frame_path: str
    start_seconds: float
    duration_seconds: float
    transition_out: AnimaticTransition | None


@dataclass(frozen=True)
class AnimaticLine:
    """One line's voice file, starting start_seconds into the animatic."""

    line_id: str
    audio_path: str
    start_seconds: float


@dataclass(frozen=True)
class AnimaticPlan:
    """Everything one build needs: the two output files, the frame size and
    rate, the shots in order and the lines."""

    build_no: int
    video_path: str
    voice_path: str
    height: int
    fps: int
    shots: tuple[AnimaticShot, ...]
    lines: tuple[AnimaticLine, ...]
    labels: bool

    @property
    def total_seconds(self) -> float:
        last = self.shots[-1]
        return last.start_seconds + last.duration_seconds


def _inside_project(path, project_id: str, what: str) -> str:
    """The normalized path, refused unless it lies in /shared/{project_id}/."""
    return inside_project(path, os.path.join(SHARED_ROOT, project_id), what)


def parse_animatic_plan(payload: dict, project_id: str) -> AnimaticPlan:
    """Reads and checks the plan of an assemble_animatic command.

    Every path must lie in /shared/{project_id}/ and every input file must
    exist; shots must follow each other with no gap or overlap, the last one
    has no transition out, and a fade or dissolve is never longer than either
    shot it joins (it is centred on their boundary). A plan that breaks any of
    this raises MissingArtifactError naming what is wrong.
    """
    build_no = payload.get("build_no")
    if isinstance(build_no, bool) or not isinstance(build_no, int) or build_no < 1:
        raise MissingArtifactError("thiếu build_no")
    output = payload.get("output")
    if not isinstance(output, dict):
        raise MissingArtifactError("thiếu output")
    video_path = _inside_project(output.get("video_path"), project_id, "output.video_path")
    voice_path = _inside_project(output.get("voice_path"), project_id, "output.voice_path")
    height = int_in(output, "height", MIN_HEIGHT, MAX_HEIGHT, "output")
    fps = int_in(output, "fps", MIN_FPS, MAX_FPS, "output")

    raw_shots = payload.get("shots")
    if not isinstance(raw_shots, list) or not raw_shots:
        raise MissingArtifactError("kế hoạch không có shot nào")
    shots: list[AnimaticShot] = []
    expected_start = 0.0
    for i, raw in enumerate(raw_shots):
        if not isinstance(raw, dict):
            raise MissingArtifactError(f"shots[{i}] phải là object")
        shot_id = raw.get("shot_id")
        if not isinstance(shot_id, str) or not shot_id:
            raise MissingArtifactError(f"shots[{i}]: thiếu shot_id")
        frame = _inside_project(raw.get("frame_path"), project_id, f"{shot_id} frame_path")
        if not os.path.isfile(frame):
            raise MissingArtifactError(f"{shot_id}: không có khung {frame}")
        start = number(raw, "start_seconds", shot_id)
        duration = number(raw, "duration_seconds", shot_id)
        if duration <= 0:
            raise MissingArtifactError(f"{shot_id}: thời lượng phải lớn hơn 0")
        if abs(start - expected_start) > TIMING_TOLERANCE_SECONDS:
            raise MissingArtifactError(
                f"{shot_id}: bắt đầu ở {start} s, phải là {round(expected_start, 3)} s"
            )
        transition = parse_transition(raw.get("transition_out"), shot_id, duration)
        shots.append(AnimaticShot(shot_id, frame, expected_start, duration, transition))
        expected_start += duration
    if shots[-1].transition_out is not None:
        raise MissingArtifactError(f"{shots[-1].shot_id} là shot cuối, không có chuyển cảnh ra")
    for prev, nxt in zip(shots, shots[1:], strict=False):
        if prev.transition_out is None:
            raise MissingArtifactError(f"{prev.shot_id}: thiếu chuyển cảnh sang {nxt.shot_id}")
        if prev.transition_out.duration_seconds > nxt.duration_seconds:
            raise MissingArtifactError(f"{prev.shot_id}: chuyển cảnh dài hơn {nxt.shot_id}")

    raw_lines = payload.get("lines")
    if not isinstance(raw_lines, list):
        raise MissingArtifactError("thiếu lines")
    total = expected_start
    lines: list[AnimaticLine] = []
    for i, raw in enumerate(raw_lines):
        if not isinstance(raw, dict):
            raise MissingArtifactError(f"lines[{i}] phải là object")
        line_id = raw.get("line_id")
        if not isinstance(line_id, str) or not line_id:
            raise MissingArtifactError(f"lines[{i}]: thiếu line_id")
        audio = _inside_project(raw.get("audio_path"), project_id, f"{line_id} audio_path")
        if not os.path.isfile(audio):
            raise MissingArtifactError(f"{line_id}: không có file giọng {audio}")
        start = number(raw, "start_seconds", line_id)
        if not 0 <= start < total:
            raise MissingArtifactError(
                f"{line_id}: bắt đầu ở {start} s, ngoài animatic dài {round(total, 3)} s"
            )
        lines.append(AnimaticLine(line_id, audio, start))

    labels = payload.get("labels", False)
    if not isinstance(labels, bool):
        raise MissingArtifactError("labels phải là true/false")
    return AnimaticPlan(build_no, video_path, voice_path, height, fps, tuple(shots), tuple(lines), labels)
