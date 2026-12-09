"""The plan of a final-video measurement (step 20), as visual-service sends it.

The command names the video to measure and the black-frame thresholds; this
service measures the file as it is and reports raw numbers, never a verdict:
the rules that judge them belong to visual-service. See ADR-0067.
"""

from __future__ import annotations

import os
from dataclasses import dataclass

from domain.errors import MissingArtifactError
from domain.plan_fields import inside_folder, number_in
from domain.sound_mix import SHARED_ROOT, SOUND_FOLDER

BLACK_MIN_SECONDS_RANGE = (0.01, 10.0)
BLACK_THRESHOLD_RANGE = (0.0, 1.0)


@dataclass(frozen=True)
class BlackDetection:
    """What counts as a black stretch: at least min_seconds long, pixels at or
    below pixel_threshold in luma, at least picture_threshold of the frame."""

    min_seconds: float
    pixel_threshold: float
    picture_threshold: float


@dataclass(frozen=True)
class FinalVideoMeasurePlan:
    """One measurement of one video, answered under measure_no."""

    measure_no: int
    video_path: str
    black: BlackDetection


def parse_final_video_measure_plan(payload: dict, project_id: str) -> FinalVideoMeasurePlan:
    """Reads and checks the plan of a measure_final_video command.

    video_path lies under /shared/{project_id}/sound/ and is an existing file;
    the black thresholds are within their limits. A plan that breaks any of
    this raises MissingArtifactError naming what is wrong.
    """
    measure_no = payload.get("measure_no")
    if isinstance(measure_no, bool) or not isinstance(measure_no, int) or measure_no < 1:
        raise MissingArtifactError("thiếu measure_no")
    sound_root = os.path.join(SHARED_ROOT, project_id, SOUND_FOLDER)
    video_path = inside_folder(payload.get("video_path"), sound_root, "video_path", f"{sound_root}/")
    if not os.path.isfile(video_path):
        raise MissingArtifactError(f"video_path: không có file {video_path}")
    black = payload.get("black")
    if not isinstance(black, dict):
        raise MissingArtifactError("thiếu black")
    return FinalVideoMeasurePlan(
        measure_no=measure_no,
        video_path=video_path,
        black=BlackDetection(
            min_seconds=number_in(black, "min_seconds", *BLACK_MIN_SECONDS_RANGE, "black"),
            pixel_threshold=number_in(black, "pixel_threshold", *BLACK_THRESHOLD_RANGE, "black"),
            picture_threshold=number_in(black, "picture_threshold", *BLACK_THRESHOLD_RANGE, "black"),
        ),
    )
