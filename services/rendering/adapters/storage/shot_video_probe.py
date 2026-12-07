"""Đo mp4 của shot trên ổ `/shared` bằng ffprobe (luồng, thời lượng, kích thước, fps) và một lượt ffmpeg
`blackdetect` + `freezedetect`, đọc đoạn từ log của hai bộ lọc.

ffmpeg không báo `freeze_end` cho đoạn đứng yên kéo tới hết file, và báo `black_end` của đoạn đen cuối file là
mốc bắt đầu của khung cuối; cả hai trường hợp `end` lấy bằng thời lượng file.
"""

from __future__ import annotations

import json
import re
import subprocess
from pathlib import Path

from domain.shot_measure import (
    BLACK_MIN_SECONDS,
    BLACK_PIXEL_THRESHOLD,
    FREEZE_MIN_SECONDS,
    FREEZE_NOISE_DB,
    InvalidMeasureRequestError,
    MeasureToolUnavailableError,
    Segment,
    ShotMeasurement,
    ShotVideoMissingError,
    ShotVideoUnreadableError,
)
from domain.shot_timeline import SHARED_ROOT

DEFAULT_MEASURE_TIMEOUT_SECONDS = 60

_BLACK_RE = re.compile(r"black_start:\s*(-?[\d.]+)\s+black_end:\s*(-?[\d.]+)")
_FREEZE_RE = re.compile(r"lavfi\.freezedetect\.freeze_(start|end):\s*(-?[\d.]+)")


class ShotVideoProbe:
    def __init__(
        self, root: str | Path = SHARED_ROOT, timeout_seconds: float = DEFAULT_MEASURE_TIMEOUT_SECONDS,
        ffprobe: str = "ffprobe", ffmpeg: str = "ffmpeg",
    ) -> None:
        self._root = Path(root)
        self._timeout = timeout_seconds
        self._ffprobe = ffprobe
        self._ffmpeg = ffmpeg

    def _local(self, project_id: str, video_path: str) -> Path:
        """File thật của `video_path`; liên kết trỏ ra ngoài thư mục animation của dự án bị từ chối."""
        local = self._root / Path(video_path).relative_to(SHARED_ROOT)
        folder = (self._root / project_id / "animation").resolve()
        resolved = local.resolve()
        if not resolved.is_relative_to(folder):
            raise InvalidMeasureRequestError(f"video_path ra ngoài thư mục animation: {video_path!r}")
        if not resolved.is_file():
            raise ShotVideoMissingError(f"không có file video: {video_path}")
        return resolved

    def _run(self, command: list[str]) -> subprocess.CompletedProcess[str]:
        try:
            done = subprocess.run(
                command, capture_output=True, text=True, errors="replace", timeout=self._timeout,
                check=False)
        except (OSError, subprocess.TimeoutExpired) as exc:
            raise MeasureToolUnavailableError(f"không chạy được {command[0]}: {exc}") from exc
        if done.returncode < 0:
            raise MeasureToolUnavailableError(f"{command[0]} bị dừng bởi tín hiệu {-done.returncode}")
        if done.returncode != 0:
            tail = " ".join(done.stderr.strip().splitlines()[-1:])
            raise ShotVideoUnreadableError(f"{command[0]} không đọc được file: {tail}")
        return done

    def measure(self, project_id: str, video_path: str) -> ShotMeasurement:
        path = self._local(project_id, video_path)
        probed = self._run([
            self._ffprobe, "-v", "error", "-of", "json", "-show_entries",
            "format=duration:stream=codec_type,codec_name,width,height,avg_frame_rate"
            ":stream_disposition=attached_pic", str(path)])
        try:
            data = json.loads(probed.stdout)
            duration = float(data["format"]["duration"])
            streams = data["streams"]
            # Ảnh bìa nhúng là một luồng "video" nhưng không phải hình của shot.
            video = next((s for s in streams if s.get("codec_type") == "video"
                          and not s.get("disposition", {}).get("attached_pic")), None)
            has_audio = any(s.get("codec_type") == "audio" for s in streams)
            width, height, fps, codec = 0, 0, 0.0, ""
            if video is not None:
                frames, seconds = video["avg_frame_rate"].split("/")
                fps = int(frames) / int(seconds)
                width, height, codec = int(video["width"]), int(video["height"]), video["codec_name"]
        except (ValueError, KeyError, TypeError, ZeroDivisionError) as exc:
            raise ShotVideoUnreadableError(
                f"ffprobe không đọc được thông số của {video_path}: {exc!r}") from exc

        black: tuple[Segment, ...] = ()
        freeze: tuple[Segment, ...] = ()
        if video is not None:
            log = self._run([
                self._ffmpeg, "-hide_banner", "-nostdin", "-nostats", "-xerror", "-i", str(path),
                "-map", "0:V:0", "-vf",
                f"blackdetect=d={BLACK_MIN_SECONDS}:pix_th={BLACK_PIXEL_THRESHOLD},"
                f"freezedetect=n={FREEZE_NOISE_DB}dB:d={FREEZE_MIN_SECONDS}",
                "-f", "null", "-"]).stderr
            black = _black_segments(log, duration, 1 / fps if fps else 0.0)
            freeze = _freeze_segments(log, duration)
        return ShotMeasurement(
            duration_seconds=round(duration, 3), fps=round(fps, 3), width=width, height=height,
            has_video=video is not None, has_audio=has_audio, video_codec=codec,
            black_segments=black, freeze_segments=freeze)


def _segment(start: float, end: float) -> Segment:
    return Segment(round(max(start, 0.0), 3), round(end, 3))


def _black_segments(log: str, duration: float, frame: float) -> tuple[Segment, ...]:
    found = []
    for match in _BLACK_RE.finditer(log):
        start, end = float(match[1]), float(match[2])
        # Nửa khung dư cho sai số làm tròn mốc thời gian của container.
        if end >= duration - frame * 1.5:
            end = duration
        found.append(_segment(start, end))
    return tuple(found)


def _freeze_segments(log: str, duration: float) -> tuple[Segment, ...]:
    found: list[Segment] = []
    start: float | None = None
    for match in _FREEZE_RE.finditer(log):
        if match[1] == "start":
            start = float(match[2])
        elif start is not None:
            found.append(_segment(start, float(match[2])))
            start = None
    if start is not None:
        found.append(_segment(start, duration))
    return tuple(found)
