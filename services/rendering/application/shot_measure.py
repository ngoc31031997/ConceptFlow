"""Đo mp4 của một shot đã render: đồng bộ với yêu cầu, không ghi file, không phán quyết."""

from __future__ import annotations

import asyncio
from typing import Protocol

from domain.project_asset import validate_project_id
from domain.shot_measure import ShotMeasurement, parse_video_path


class ShotVideoProbePort(Protocol):
    def measure(self, project_id: str, video_path: str) -> ShotMeasurement:
        """Đo file `video_path` của dự án.

        Ném InvalidMeasureRequestError (đường dẫn thật ra ngoài thư mục), ShotVideoMissingError,
        ShotVideoUnreadableError hoặc MeasureToolUnavailableError.
        """


class ShotMeasure:
    def __init__(self, probe: ShotVideoProbePort) -> None:
        self._probe = probe

    async def measure(self, project_id: str, body: object) -> ShotMeasurement:
        validate_project_id(project_id)
        video_path = parse_video_path(project_id, body)
        return await asyncio.to_thread(self._probe.measure, project_id, video_path)
