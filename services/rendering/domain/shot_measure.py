"""Số đo thô của mp4 một shot đã render, cho máy đo của bước Review shot.

Module này chỉ nêu hình dạng số liệu, lỗi và luật đường dẫn; so số liệu với lịch của shot và phán quyết là
việc của visual-service. Hợp đồng ở `docs/contracts/shot-review-v1.md`. Xem ADR-0064.
"""

from __future__ import annotations

from dataclasses import asdict, dataclass

from domain.illustration import IllustrationError
from domain.shot_timeline import SHARED_ROOT

#: Tham số lọc là một phần của contract: đổi là đổi contract.
BLACK_MIN_SECONDS = 0.1
BLACK_PIXEL_THRESHOLD = 0.10
FREEZE_MIN_SECONDS = 1.0
FREEZE_NOISE_DB = -60


class InvalidMeasureRequestError(IllustrationError):
    """Thân yêu cầu hỏng hoặc đường dẫn nằm ngoài thư mục animation của dự án."""


class ShotVideoMissingError(IllustrationError):
    """Không có file video ở đường dẫn đã cho."""


class ShotVideoUnreadableError(IllustrationError):
    """ffprobe hay ffmpeg không đọc được nội dung file."""


class MeasureToolUnavailableError(IllustrationError):
    """ffprobe hay ffmpeg không chạy được, kể cả quá giờ."""


@dataclass(frozen=True)
class Segment:
    start: float
    end: float


@dataclass(frozen=True)
class ShotMeasurement:
    """Số giây đã làm tròn 3 chữ số. File không có hình: `fps`, `width`, `height` là 0, `video_codec` rỗng."""

    duration_seconds: float
    fps: float
    width: int
    height: int
    has_video: bool
    has_audio: bool
    video_codec: str
    black_segments: tuple[Segment, ...]
    freeze_segments: tuple[Segment, ...]

    def to_json(self) -> dict:
        return asdict(self)


def parse_video_path(project_id: str, body: object) -> str:
    """`video_path` của thân `{video_path}`: file tuyệt đối dưới `/shared/{project_id}/animation/`."""
    if not isinstance(body, dict) or set(body) != {"video_path"}:
        raise InvalidMeasureRequestError("thân phải là {video_path}")
    path = body["video_path"]
    prefix = f"{SHARED_ROOT}/{project_id}/animation/"
    if (not isinstance(path, str) or not path.startswith(prefix) or "\0" in path
            or any(part in ("", ".", "..") for part in path[len(prefix):].split("/"))):
        raise InvalidMeasureRequestError(f"video_path phải là file dưới {prefix}: {path!r}")
    return path
