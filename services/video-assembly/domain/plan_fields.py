"""Field readers shared by the build plans visual-service sends (animatic, picture lock).

Each reader either returns a checked value or raises MissingArtifactError naming
the field and what is wrong with it, so a wrong plan fails with a reason the
Creator can act on instead of a stack trace.
"""

from __future__ import annotations

import math
import os
from dataclasses import dataclass

from domain.errors import MissingArtifactError

TRANSITION_CUT = "cut"
TRANSITION_TYPES = (TRANSITION_CUT, "fade", "dissolve")
# Start times are sums of decimal seconds; allow float noise, not a real gap.
TIMING_TOLERANCE_SECONDS = 0.01


@dataclass(frozen=True)
class Transition:
    """How a shot passes into the next one; a cut has no duration."""

    type: str
    duration_seconds: float


def inside_folder(path, folder: str, what: str, folder_label: str) -> str:
    """The normalized path, refused unless it lies strictly inside folder;
    folder_label names the folder in the refusal."""
    if not isinstance(path, str) or not path:
        raise MissingArtifactError(f"{what}: thiếu đường dẫn")
    norm = os.path.normpath(path)
    if os.path.commonpath([folder, norm]) != folder or norm == folder:
        raise MissingArtifactError(f"{what}: {path} nằm ngoài {folder_label}")
    return norm


def inside_project(path, project_dir: str, what: str) -> str:
    """The normalized path, refused unless it lies strictly inside project_dir."""
    return inside_folder(path, project_dir, what, "thư mục của dự án")


def number_in(raw: dict, key: str, low: float, high: float, what: str) -> float:
    """raw[key] as a finite float within [low, high]."""
    value = number(raw, key, what)
    if not low <= value <= high:
        raise MissingArtifactError(f"{what}: {key} {value:g} ngoài khoảng {low:g} … {high:g}")
    return value


def number(raw: dict, key: str, what: str) -> float:
    """raw[key] as a finite float; a bool, a string or a missing key is refused."""
    value = raw.get(key)
    if isinstance(value, bool) or not isinstance(value, int | float) or not math.isfinite(value):
        raise MissingArtifactError(f"{what}: {key} phải là số")
    return float(value)


def int_in(raw: dict, key: str, low: int, high: int, what: str) -> int:
    """raw[key] as a whole number within [low, high]."""
    value = raw.get(key)
    if (
        isinstance(value, bool)
        or not isinstance(value, int | float)
        or value != int(value)
        or not low <= value <= high
    ):
        raise MissingArtifactError(f"{what}: {key} phải là số nguyên từ {low} đến {high}")
    return int(value)


def parse_transition(raw, shot_id: str, duration: float) -> Transition | None:
    """A shot's transition_out: null, a cut of 0 s, or a fade/dissolve longer
    than 0 s and not longer than the shot it leaves."""
    if raw is None:
        return None
    if not isinstance(raw, dict):
        raise MissingArtifactError(f"{shot_id}: transition_out phải là object hoặc null")
    kind = raw.get("type")
    if kind not in TRANSITION_TYPES:
        raise MissingArtifactError(
            f"{shot_id}: chuyển cảnh {kind!r} không thuộc {', '.join(TRANSITION_TYPES)}"
        )
    seconds = number(raw, "duration_seconds", f"{shot_id} transition_out")
    if kind == TRANSITION_CUT and seconds != 0:
        raise MissingArtifactError(f"{shot_id}: cut không có thời lượng")
    if kind != TRANSITION_CUT and not 0 < seconds <= duration:
        raise MissingArtifactError(f"{shot_id}: {kind} cần thời lượng lớn hơn 0 và không dài hơn shot")
    return Transition(type=kind, duration_seconds=seconds)
