"""Dựng video một shot cho lệnh `render_shot` của bước Sản xuất animation.

Phần dựng cảnh của lệnh qua đúng bộ kiểm của `timeline-check` (`parse_shot_request` + `check_shot`); có mục
lỗi thì không dựng. Bộ dựng cảnh ghi mp4 và ảnh khung cuối vào một thư mục tạm, cạnh đó là `<name>.json` chép
nguyên payload; chỉ khi đủ ba file chúng mới được chuyển vào `output.dir`, và không bao giờ đè file đã có. Xem
ADR-0063.

Creator huỷ một bản render theo `(project_id, build_no)`: bản đang dựng dừng ngay, bản còn chờ trong hàng bị
bỏ khi tới lượt. Danh sách bản bị huỷ chỉ nằm trong bộ nhớ của tiến trình.
"""

from __future__ import annotations

import asyncio
import json
import re
import threading
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from pathlib import Path
from typing import Protocol

from application.shot_timeline import ShotAssetFilesPort, ShotAssetRecordsPort, read_asset_facts
from domain.illustration import IllustrationError
from domain.shot_timeline import (
    SHARED_ROOT,
    ShotBuildFailedError,
    ShotRenderCancelledError,
    TimelineIssue,
    build_scene_spec,
    builder_issues,
    check_shot,
    frame_count,
    parse_shot_request,
)

#: Thư mục của các bản render shot: `/shared/{project_id}/animation/v{n}/shots`.
OUTPUT_DIR_RE = re.compile(r"^animation/v[1-9]\d*/shots$")
CODECS = ("h264",)
MAX_SIDE = 3840
MAX_FPS = 60


class ShotRenderRejectedError(IllustrationError):
    """Lệnh dựng được đọc nhưng không dựng được: payload sai, timeline có lỗi, file đích đã có."""


def timeline_rejected(shot_id: str, issues: list[TimelineIssue]) -> ShotRenderRejectedError:
    """Lỗi từ chối dựng liệt kê các mục của timeline.

    Thông báo: `timeline của <shot_id> còn lỗi: <code>[ (<action_id>)]: <text>; …`.
    """
    listed = "; ".join(f"{i.code}{f' ({i.action_id})' if i.action_id else ''}: {i.text}" for i in issues)
    return ShotRenderRejectedError(f"timeline của {shot_id} còn lỗi: {listed}")


class ShotVideoPort(Protocol):
    def shot_video(
        self, scene: dict, width: int, height: int, fps: int, frames: int, video_path: str, poster_path: str,
        on_progress: Callable[[int], None] | None = None,
        cancel: threading.Event | None = None,
    ) -> float:
        """Dựng cả shot thành mp4 (`video_path`) và PNG khung cuối (`poster_path`); trả thời lượng đo từ file.

        `on_progress` nhận phần trăm đã dựng mỗi khi nó đổi, gọi từ luồng của bộ dựng. `cancel` bật → dừng
        lượt dựng và ném ShotRenderCancelledError. Ném ShotBuildFailedError khi cảnh không dựng được,
        ShotBuilderUnavailableError khi bộ dựng không chạy.
        """


class ShotOutputPort(Protocol):
    def staging(self, project_id: str, output_dir: str, name: str) -> Path:
        """Thư mục tạm rỗng, cùng ổ đĩa với `output_dir`, để ghi bộ file của bản render `name`."""

    def publish(self, staging: Path, output_dir: str, name: str, extensions: tuple[str, ...]) -> list[str]:
        """Chuyển `<name><ext>` từ `staging` vào `output_dir`, trả đường dẫn tuyệt đối theo thứ tự `extensions`.

        Có file đích nào đã tồn tại → FileExistsError và không file nào được chuyển.
        """

    def discard(self, staging: Path) -> None:
        """Xoá thư mục tạm cùng mọi thứ còn trong đó."""


@dataclass(frozen=True)
class ShotRenderResult:
    video_path: str
    poster_path: str
    source_path: str
    duration_seconds: float
    used_assets: tuple[dict, ...]


@dataclass(frozen=True)
class _Output:
    dir: str
    name: str
    width: int
    height: int
    fps: int


def _positive_int(value: object, key: str, high: int) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or not 1 <= value <= high:
        raise ShotRenderRejectedError(f"output.{key} phải là số nguyên trong [1; {high}]: {value!r}")
    return value


def parse_output(project_id: str, payload: dict) -> _Output:
    """Kiểm `output` và `shot_version` của lệnh; thư mục phải là `/shared/{project_id}/animation/v{n}/shots`
    và tên phải là `<shot_id>_v<shot_version>`."""
    output = payload.get("output")
    if not isinstance(output, dict):
        raise ShotRenderRejectedError("lệnh thiếu output")
    folder = output.get("dir")
    prefix = f"{SHARED_ROOT}/{project_id}/"
    if not isinstance(folder, str) or not folder.startswith(prefix) or not OUTPUT_DIR_RE.match(
            folder[len(prefix):]):
        raise ShotRenderRejectedError(
            f"output.dir phải là {prefix}animation/v{{n}}/shots: {folder!r}")
    version = payload.get("shot_version")
    if isinstance(version, bool) or not isinstance(version, int) or version < 1:
        raise ShotRenderRejectedError(f"shot_version phải là số nguyên dương: {version!r}")
    name = output.get("name")
    expected = f"{payload.get('shot_id')}_v{version}"
    if name != expected:
        raise ShotRenderRejectedError(f"output.name phải là {expected!r}: {name!r}")
    codec = output.get("codec")
    if codec not in CODECS:
        raise ShotRenderRejectedError(f"output.codec phải thuộc {CODECS}: {codec!r}")
    return _Output(
        dir=folder, name=name, width=_positive_int(output.get("width"), "width", MAX_SIDE),
        height=_positive_int(output.get("height"), "height", MAX_SIDE),
        fps=_positive_int(output.get("fps"), "fps", MAX_FPS))


class ShotRender:
    def __init__(
        self, records: ShotAssetRecordsPort, files: ShotAssetFilesPort, builder: ShotVideoPort,
        output: ShotOutputPort, gate: asyncio.Semaphore,
    ) -> None:
        self._records = records
        self._files = files
        self._builder = builder
        self._output = output
        self._gate = gate
        # Bản render Creator đã huỷ mà lệnh của nó chưa chạy xong, và cờ huỷ của bản đang dựng.
        self._cancelled: set[tuple[str, int]] = set()
        self._building: dict[tuple[str, int], threading.Event] = {}

    def cancel(self, project_id: str, build_no: int) -> bool:
        """Huỷ bản render `build_no` của dự án; trả True khi nó đang dựng (bộ dựng dừng ngay).

        Bản chưa tới lượt bị bỏ khi lệnh của nó tới. Lệnh của bản bị huỷ kết thúc bằng
        ShotRenderCancelledError.
        """
        key = (project_id, build_no)
        self._cancelled.add(key)
        building = self._building.get(key)
        if building is None:
            return False
        building.set()
        return True

    async def render(
        self, project_id: str, payload: dict, on_started: Callable[[], Awaitable[None]] | None = None,
        on_progress: Callable[[int], None] | None = None,
    ) -> ShotRenderResult:
        """Kiểm rồi dựng một shot và chuyển bộ file vào `output.dir`.

        `on_started` được chờ đúng lúc bộ dựng bắt đầu shot này (đã qua kiểm, đã tới lượt); `on_progress`
        nhận phần trăm đã dựng, gọi từ luồng của bộ dựng.

        Bản render (`build_no` của payload) bị huỷ trước hay trong lúc dựng → ShotRenderCancelledError.
        Payload hay timeline sai, file đích đã có → ShotRenderRejectedError; thân sai hình dạng →
        InvalidShotRequestError; bộ dựng báo tài sản đặt thêm che tài sản khác → ShotRenderRejectedError
        liệt kê từng mục `placement_overlap`, cũng vậy với `attach_part_missing` khi tài sản đích không vẽ bộ
        phận được gắn vào; cảnh không dựng được → ShotBuildFailedError; bộ dựng không chạy
        được → ShotBuilderUnavailableError; lỗi ghi file → OSError. Lỗi nào cũng không để lại file trong
        `output.dir`.
        """
        key = (project_id, payload.get("build_no"))
        try:
            return await self._render(project_id, payload, key, on_started, on_progress)
        finally:
            self._cancelled.discard(key)

    def _check_cancelled(self, key: tuple) -> None:
        if key in self._cancelled:
            raise ShotRenderCancelledError("Creator đã huỷ bản render trước khi dựng")

    async def _render(
        self, project_id: str, payload: dict, key: tuple,
        on_started: Callable[[], Awaitable[None]] | None, on_progress: Callable[[int], None] | None,
    ) -> ShotRenderResult:
        self._check_cancelled(key)
        request = parse_shot_request(project_id, payload)
        out = parse_output(project_id, payload)
        facts, missing = await read_asset_facts(self._records, self._files, project_id, request.assets)
        issues = missing + check_shot(request, facts)
        if issues:
            raise timeline_rejected(request.shot_id, issues)
        scene = build_scene_spec(request, facts)
        frames = frame_count(request.duration_seconds, out.fps)
        placed = [p.asset_id for p in request.placements]
        if request.background_asset_id:
            placed.append(request.background_asset_id)
        used = tuple({"asset_id": a.asset_id, "version": a.version}
                     for a in sorted(request.assets, key=lambda a: placed.index(a.asset_id))
                     if a.asset_id in placed)

        staging = self._output.staging(project_id, out.dir, out.name)
        try:
            video = staging / f"{out.name}.mp4"
            poster = staging / f"{out.name}.png"
            async with self._gate:
                self._check_cancelled(key)
                cancel = threading.Event()
                self._building[key] = cancel
                try:
                    if on_started is not None:
                        await on_started()
                    duration = await asyncio.to_thread(
                        self._builder.shot_video, scene, out.width, out.height, out.fps, frames, str(video),
                        str(poster), on_progress, cancel)
                except ShotBuildFailedError as exc:
                    overlaps = builder_issues(str(exc))
                    if overlaps:
                        raise timeline_rejected(request.shot_id, overlaps) from exc
                    raise
                finally:
                    del self._building[key]
                if cancel.is_set():
                    raise ShotRenderCancelledError("Creator đã huỷ bản render lúc bộ dựng vừa xong")
            for path in (video, poster):
                if not path.is_file() or path.stat().st_size == 0:
                    raise ShotRenderRejectedError(f"bộ dựng không ghi ra {path.name}")
            (staging / f"{out.name}.json").write_text(
                json.dumps(payload, ensure_ascii=False, indent=2), encoding="utf-8")
            try:
                video_path, poster_path, source_path = self._output.publish(
                    staging, out.dir, out.name, (".mp4", ".png", ".json"))
            except FileExistsError as exc:
                raise ShotRenderRejectedError(f"đã có bản render {out.name} trong {out.dir}: {exc}") from exc
        finally:
            self._output.discard(staging)
        return ShotRenderResult(video_path, poster_path, source_path, duration, used)
