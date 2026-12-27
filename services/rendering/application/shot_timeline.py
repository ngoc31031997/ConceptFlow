"""Kiểm timeline của một shot và dựng một khung xem trước, không ghi gì (`animation/timeline-check`).

Đọc code tsx của từng tài sản (file đã chốt, hay code hiện tại trong hồ sơ ở bước Storyboard với mục
`source: "storyboard"`) và hồ sơ tài sản (hạng, loại, góc nhìn, trạng thái), chạy bộ kiểm tất
định của `domain.shot_timeline`; không có mục lỗi thì nhờ bộ dựng cảnh vẽ đúng một khung (mặc định khung
cuối shot) ở cỡ sân khấu. Cùng hàng đợi một-yêu-cầu-một-lúc với xem trước hình và khung storyboard. Xem
ADR-0063.
"""

from __future__ import annotations

import asyncio
import base64
from dataclasses import dataclass
from typing import Protocol

from domain.project_asset import AssetNotFoundError, ProjectAsset
from domain.shot_timeline import (
    CODE_ASSET_FILE_MISSING,
    CODE_BUILD_FAILED,
    STAGE_HEIGHT,
    STAGE_WIDTH,
    STILL_FPS,
    AssetFacts,
    ShotBuildFailedError,
    TimelineIssue,
    build_scene_spec,
    builder_issues,
    check_shot,
    frame_count,
    parse_shot_request,
    still_frame,
)


class ShotAssetRecordsPort(Protocol):
    async def get_asset(self, project_id: str, asset_id: str) -> ProjectAsset:
        """Hồ sơ tài sản ở bước Storyboard, kèm code hiện tại; không có thì ném AssetNotFoundError."""


class ShotAssetFilesPort(Protocol):
    def read_code(self, project_id: str, file_path: str) -> str:
        """Code tsx của file tài nguyên đã chốt; không có file thì ném FileNotFoundError."""


class ShotStillPort(Protocol):
    def shot_still(self, scene: dict, width: int, height: int, fps: int, frames: int, frame: int) -> bytes:
        """PNG của khung `frame` của cảnh `scene`.

        Ném ShotBuildFailedError khi bộ dựng chạy nhưng cảnh không dựng được, ShotBuilderUnavailableError
        khi bộ dựng không chạy được.
        """


@dataclass(frozen=True)
class TimelineCheckResult:
    """Kết quả kiểm: các mục lỗi, và ảnh PNG (base64) của một khung khi không có lỗi."""

    errors: tuple[TimelineIssue, ...]
    png_base64: str

    def to_json(self) -> dict:
        return {"errors": [e.to_json() for e in self.errors], "png_base64": self.png_base64}


class ShotTimelineCheck:
    def __init__(
        self, records: ShotAssetRecordsPort, files: ShotAssetFilesPort, builder: ShotStillPort,
        gate: asyncio.Semaphore,
    ) -> None:
        self._records = records
        self._files = files
        self._builder = builder
        self._gate = gate

    async def check(self, project_id: str, body: object) -> TimelineCheckResult:
        """Kiểm thân `body` rồi dựng một khung.

        Thân sai hình dạng → InvalidShotRequestError (400). Bộ dựng không chạy được →
        ShotBuilderUnavailableError (503). Mọi lỗi khác của timeline nằm trong `errors`, khi đó không dựng.
        Bộ dựng báo tài sản đặt thêm che tài sản khác → một mục `placement_overlap` mỗi cặp; tài sản đích
        không vẽ bộ phận được gắn vào → mục `attach_part_missing`; lỗi dựng khác → một mục `build_failed`.
        """
        request = parse_shot_request(project_id, body, storyboard_assets=True)
        facts, missing = await read_asset_facts(self._records, self._files, project_id, request.assets)
        errors = missing + check_shot(request, facts)
        if errors:
            return TimelineCheckResult(tuple(errors), "")
        scene = build_scene_spec(request, facts)
        frames = frame_count(request.duration_seconds, STILL_FPS)
        frame = still_frame(request.still_at_seconds, request.duration_seconds, STILL_FPS)
        try:
            async with self._gate:
                png = await asyncio.to_thread(
                    self._builder.shot_still, scene, STAGE_WIDTH, STAGE_HEIGHT, STILL_FPS, frames, frame)
        except ShotBuildFailedError as exc:
            overlaps = builder_issues(str(exc))
            if overlaps:
                return TimelineCheckResult(tuple(overlaps), "")
            return TimelineCheckResult((TimelineIssue(CODE_BUILD_FAILED, "", str(exc)),), "")
        return TimelineCheckResult((), base64.b64encode(png).decode("ascii"))


async def read_asset_facts(
    records: ShotAssetRecordsPort, files: ShotAssetFilesPort, project_id: str, assets,
) -> tuple[dict[str, AssetFacts], list[TimelineIssue]]:
    """Hồ sơ và code của từng tài sản; tài sản thiếu file, hồ sơ hay code thành mục `asset_file_missing`.

    Mục có file lấy code từ file đã chốt; mục `source: "storyboard"` lấy code hiện tại trong hồ sơ tài sản ở
    bước Storyboard.
    """
    facts: dict[str, AssetFacts] = {}
    missing: list[TimelineIssue] = []
    for asset in assets:
        code = ""
        if not asset.from_storyboard:
            try:
                code = files.read_code(project_id, asset.file_path)
            except FileNotFoundError:
                missing.append(TimelineIssue(CODE_ASSET_FILE_MISSING, "", (
                    f"không có file {asset.file_path} của {asset.asset_id}")))
                continue
        try:
            record = await records.get_asset(project_id, asset.asset_id)
        except AssetNotFoundError:
            missing.append(TimelineIssue(CODE_ASSET_FILE_MISSING, "", (
                f"dự án không có tài sản {asset.asset_id} (hồ sơ góc nhìn, trạng thái, hạng)")))
            continue
        if asset.from_storyboard:
            code = record.code
            if not code.strip():
                missing.append(TimelineIssue(CODE_ASSET_FILE_MISSING, "", (
                    f"tài sản {asset.asset_id} chưa có code ở bước Storyboard (chưa vẽ)")))
                continue
        facts[asset.asset_id] = AssetFacts(
            asset_id=asset.asset_id, name=asset.name, kind=record.kind, tier=record.tier,
            views=tuple(record.views), states=tuple(s.state_id for s in record.states), code=code)
    return facts, missing
