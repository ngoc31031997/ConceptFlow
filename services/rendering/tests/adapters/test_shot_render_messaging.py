"""`render_shot` trên rendering.commands: sự kiện kết quả qua outbox, bỏ lệnh thiếu build_no, không bị huỷ saga."""

from __future__ import annotations

import asyncio
import json
from datetime import UTC, datetime

from adapters.messaging.cancellation import REGISTRY, CancelAwareOutbox
from adapters.messaging.consumer import RenderingCommandDispatcher
from adapters.messaging.shot_render import RenderShotCommandHandler
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from adapters.storage.shot_render_files import ShotRenderFiles
from application.shot_render import ShotRender
from tests.adapters.fake_postgres import FakePool
from tests.application.test_shot_render import OUT_DIR, FakeVideoBuilder, payload
from tests.shot_timeline_fakes import PROJECT, FakeFiles, FakeRecords


class FakeMessage:
    def __init__(self, body: bytes) -> None:
        self.body = body
        self.acked = False
        self.rejected: bool | None = None

    async def ack(self) -> None:
        self.acked = True

    async def reject(self, requeue: bool = False) -> None:
        self.rejected = requeue


class Unused:
    async def handle(self, message):
        raise AssertionError("render_shot must not reach the saga handlers")


def message(body: dict, message_id: str = "shot-msg-1", stamp: str = "2026-12-06T00:00:00Z") -> FakeMessage:
    envelope = {"message_id": message_id, "saga_id": "", "project_id": PROJECT, "schema_version": "1.0",
                "timestamp": stamp, "event_type": "render_shot", "payload": body}
    return FakeMessage(json.dumps(envelope).encode())


class FakeProgress:
    """Ghi lại các tin tiến độ shot thay vì gửi lên progress.fanout."""

    def __init__(self) -> None:
        self.sent: list[tuple[str, str, int, int]] = []

    async def publish_shot_render(self, project_id, shot_id, build_no, percent, elapsed_seconds):
        self.sent.append((project_id, shot_id, build_no, percent))


def build(tmp_path, builder=None, progress=None):
    pool = FakePool()
    handler = RenderShotCommandHandler(
        ShotRender(FakeRecords(), FakeFiles(), builder or FakeVideoBuilder(), ShotRenderFiles(tmp_path),
                   asyncio.Semaphore(1)),
        pool, InboxRepository(pool), CancelAwareOutbox(OutboxRepository()), progress)
    return RenderingCommandDispatcher(validate=Unused(), render=Unused(), render_shot=handler), pool


def events(pool) -> list[dict]:
    return [row["payload"]["payload"] for row in pool.store.outbox_events.values()]


def outcome(pool) -> dict:
    """The one outcome event of the build; a started event may come before it."""
    [event] = [e for e in events(pool) if e["event_type"] != "shot_render_started"]
    return event


async def test_a_rendered_shot_reports_paths_duration_and_used_assets(tmp_path):
    dispatcher, pool = build(tmp_path)
    msg = message(payload())
    await dispatcher.handle(msg)
    assert msg.acked
    started, event = events(pool)
    assert started == {"event_type": "shot_render_started", "build_no": 12}
    assert event == {
        "event_type": "shot_rendered", "build_no": 12, "video_path": f"{OUT_DIR}/SH-001_v2.mp4",
        "poster_path": f"{OUT_DIR}/SH-001_v2.png", "source_path": f"{OUT_DIR}/SH-001_v2.json",
        "duration_seconds": 5.0,
        "used_assets": [{"asset_id": "AST-ROBOT-001", "version": 1}, {"asset_id": "AST-STAR-001", "version": 1},
                        {"asset_id": "AST-SPACE-001", "version": 1}]}
    assert "shot-msg-1" in pool.store.processed_message_ids


async def test_an_existing_file_reports_shot_render_failed(tmp_path):
    dispatcher, pool = build(tmp_path)
    folder = tmp_path / PROJECT / "animation" / "v1" / "shots"
    folder.mkdir(parents=True)
    (folder / "SH-001_v2.mp4").write_bytes(b"old")
    await dispatcher.handle(message(payload()))
    event = outcome(pool)
    assert event["event_type"] == "shot_render_failed" and event["build_no"] == 12
    assert "SH-001_v2" in event["error_message"]
    assert (folder / "SH-001_v2.mp4").read_bytes() == b"old"


async def test_a_wrong_payload_and_a_failed_build_report_shot_render_failed(tmp_path):
    dispatcher, pool = build(tmp_path)
    await dispatcher.handle(message(payload(duration_seconds="five"), "m-bad"))
    failing, pool2 = build(tmp_path, FakeVideoBuilder(fail="code tài nguyên ném lỗi"))
    await failing.handle(message(payload(), "m-fail"))
    # A payload refused before building never starts; a build that fails had started.
    [bad] = events(pool)
    assert [e["event_type"] for e in events(pool2)] == ["shot_render_started", "shot_render_failed"]
    fail = outcome(pool2)
    assert bad["event_type"] == fail["event_type"] == "shot_render_failed"
    assert bad["error_message"] and "ném lỗi" in fail["error_message"]


async def test_a_command_without_build_no_is_dropped_without_an_event(tmp_path):
    builder = FakeVideoBuilder()
    dispatcher, pool = build(tmp_path, builder)
    body = payload()
    del body["build_no"]
    msg = message(body)
    await dispatcher.handle(msg)
    assert msg.acked and events(pool) == [] and builder.calls == []


async def test_a_saga_cancel_of_the_project_neither_drops_the_command_nor_its_event(tmp_path):
    dispatcher, pool = build(tmp_path)
    REGISTRY.cancel(PROJECT, datetime(2026, 12, 6, 0, 0, 5, tzinfo=UTC))  # after the command's stamp
    try:
        msg = message(payload())
        await dispatcher.handle(msg)
    finally:
        REGISTRY._cancelled_at.pop(PROJECT, None)
    assert msg.acked
    assert [e["event_type"] for e in events(pool)] == ["shot_render_started", "shot_rendered"]


async def test_a_running_build_sends_its_percent_for_the_shot(tmp_path):
    progress = FakeProgress()
    dispatcher, _ = build(tmp_path, progress=progress)
    await dispatcher.handle(message(payload()))
    for _ in range(3):  # let the sends the builder's thread scheduled run
        await asyncio.sleep(0)
    # 0 when the build starts, then each percent the builder reports.
    assert [p[3] for p in progress.sent] == [0, 0, 50, 100]
    assert {p[:3] for p in progress.sent} == {(PROJECT, "SH-001", 12)}


async def test_a_cancelled_build_reports_shot_render_failed_without_starting(tmp_path):
    builder = FakeVideoBuilder()
    pool = FakePool()
    use_case = ShotRender(
        FakeRecords(), FakeFiles(), builder, ShotRenderFiles(tmp_path), asyncio.Semaphore(1))
    handler = RenderShotCommandHandler(
        use_case, pool, InboxRepository(pool), CancelAwareOutbox(OutboxRepository()))
    dispatcher = RenderingCommandDispatcher(validate=Unused(), render=Unused(), render_shot=handler)
    use_case.cancel(PROJECT, 12)
    msg = message(payload())
    await dispatcher.handle(msg)
    assert msg.acked and builder.calls == []
    [event] = events(pool)
    assert event["event_type"] == "shot_render_failed" and event["build_no"] == 12
    assert "huỷ" in event["error_message"]
