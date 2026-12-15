"""assemble_picture_lock: the command handler, its answer events and its dispatch."""

from __future__ import annotations

import json
from datetime import UTC, datetime, timedelta

import pytest

from adapters.messaging.cancellation import REGISTRY, CancelAwareOutbox
from adapters.messaging.consumer import VideoAssemblyCommandDispatcher
from adapters.messaging.picture_lock import AssemblePictureLockCommandHandler
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from domain import picture_lock
from domain.errors import AssemblyEngineError
from tests.adapters.fake_postgres import FakePool

PROJECT = "pl-cancel-p1"


class _Msg:
    def __init__(self, body: bytes) -> None:
        self.body = body
        self.acked = False
        self.rejected = False

    async def ack(self) -> None:
        self.acked = True

    async def reject(self, requeue: bool = False) -> None:
        self.rejected = True


class _Builder:
    def __init__(self, duration=2.0, error=None, steps=()):
        self.plans = []
        self._duration, self._error, self._steps = duration, error, steps

    def build(self, plan, on_progress=None):
        self.plans.append(plan)
        for phase, percent in self._steps:
            if on_progress is not None:
                on_progress(phase, percent)
        if self._error:
            raise self._error
        return self._duration


@pytest.fixture
def project(tmp_path, monkeypatch):
    monkeypatch.setattr(picture_lock, "SHARED_ROOT", str(tmp_path))
    root = tmp_path / PROJECT
    (root / "animation" / "v1" / "shots").mkdir(parents=True)
    (root / "animation" / "v1" / "shots" / "SH-001_v1.mp4").write_bytes(b"mp4")
    return root


def _body(root, message_id="m1", timestamp=None, **payload_over):
    payload = {
        "event_type": "assemble_picture_lock",
        "build_no": 3,
        "output": {
            "dir": f"{root}/edit/v1/b3",
            "video_name": "picture-lock-v1.mp4",
            "voice_name": "voiceover-v1.wav",
            "width": 1920,
            "height": 1080,
            "fps": 60,
        },
        "clips": [
            {
                "shot_id": "SH-001",
                "video_path": f"{root}/animation/v1/shots/SH-001_v1.mp4",
                "source_in_seconds": 0,
                "source_out_seconds": 2.0,
                "record_in_seconds": 0,
                "transition_out": None,
            }
        ],
        "narration": {"lines": []},
    }
    payload.update(payload_over)
    envelope = {
        "message_id": message_id,
        "saga_id": "s1",
        "project_id": PROJECT,
        "event_type": "assemble_picture_lock",
        "payload": payload,
    }
    if timestamp:
        envelope["timestamp"] = timestamp
    return json.dumps(envelope).encode()


class _Progress:
    def __init__(self):
        self.sent = []

    def publish_picture_lock_progress(self, project_id, build_no, phase, percent):
        self.sent.append((project_id, build_no, phase, percent))


def _handler(builder, outbox=None, progress=None):
    pool = FakePool()
    return (
        AssemblePictureLockCommandHandler(
            builder, pool, InboxRepository(pool), outbox or OutboxRepository(), progress
        ),
        pool,
    )


def _event(pool):
    events = list(pool.store.outbox_events.values())
    assert len(events) == 1, f"expected one event, got {events}"
    return events[0]["payload"]["payload"]


@pytest.mark.asyncio
async def test_a_build_reports_its_three_outputs_and_length(project):
    builder = _Builder(duration=2.0004)
    handler, pool = _handler(builder)
    msg = _Msg(_body(project))

    await handler.handle(msg)

    assert msg.acked and len(builder.plans) == 1
    assert _event(pool) == {
        "event_type": "picture_lock_assembled",
        "build_no": 3,
        "video_path": f"{project}/edit/v1/b3/picture-lock-v1.mp4",
        "voice_path": f"{project}/edit/v1/b3/voiceover-v1.wav",
        "project_path": f"{project}/edit/v1/b3/edit-project/",
        "duration_seconds": 2.0,
    }


@pytest.mark.asyncio
async def test_build_progress_is_published_with_the_project_and_build_number(project):
    builder = _Builder(steps=[("voice", 0), ("video", 5), ("video", 60)])
    progress = _Progress()
    handler, pool = _handler(builder, progress=progress)

    await handler.handle(_Msg(_body(project)))

    assert progress.sent == [
        (PROJECT, 3, "voice", 0),
        (PROJECT, 3, "video", 5),
        (PROJECT, 3, "video", 60),
    ], "every step the builder reports reaches the progress stream tagged with its build"
    assert _event(pool)["event_type"] == "picture_lock_assembled"


@pytest.mark.asyncio
async def test_a_build_without_a_progress_publisher_gets_no_progress_callback(project):
    seen = []

    class _Spy(_Builder):
        def build(self, plan, on_progress=None):
            seen.append(on_progress)
            return super().build(plan, on_progress)

    handler, _pool = _handler(_Spy())

    await handler.handle(_Msg(_body(project)))

    assert seen == [None], "without a publisher the builder is not asked for progress"


@pytest.mark.asyncio
async def test_a_bad_plan_is_reported_failed_with_its_reason_without_building(project):
    builder = _Builder()
    handler, pool = _handler(builder)

    await handler.handle(_Msg(_body(project, clips=[])))

    event = _event(pool)
    assert event == {
        "event_type": "picture_lock_assembly_failed",
        "build_no": 3,
        "error_message": "kế hoạch không có clip nào",
    }
    assert builder.plans == []


@pytest.mark.asyncio
async def test_an_engine_failure_is_reported_failed(project):
    handler, pool = _handler(_Builder(error=AssemblyEngineError("ffmpeg exited with code 1")))

    await handler.handle(_Msg(_body(project)))

    event = _event(pool)
    assert event["event_type"] == "picture_lock_assembly_failed" and "ffmpeg" in event["error_message"]


@pytest.mark.asyncio
async def test_a_command_without_build_number_is_dropped(project):
    handler, pool = _handler(_Builder())
    msg = _Msg(_body(project, build_no=None))

    await handler.handle(msg)

    assert msg.acked and not pool.store.outbox_events


@pytest.mark.asyncio
async def test_a_duplicate_command_is_built_once(project):
    builder = _Builder()
    handler, pool = _handler(builder)

    await handler.handle(_Msg(_body(project)))
    await handler.handle(_Msg(_body(project)))

    assert len(builder.plans) == 1 and len(pool.store.outbox_events) == 1


class _Unused:
    async def handle(self, message):
        raise AssertionError("assemble_video must not run")


@pytest.mark.asyncio
async def test_the_dispatcher_routes_assemble_picture_lock(project):
    builder = _Builder()
    handler, _ = _handler(builder)
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), assemble_picture_lock=handler)
    msg = _Msg(_body(project))

    await dispatcher.handle(msg)

    assert msg.acked and len(builder.plans) == 1


@pytest.mark.asyncio
async def test_a_saga_cancel_of_the_project_neither_drops_nor_silences_the_build(project):
    now = datetime.now(UTC)
    stamp = (now - timedelta(seconds=5)).isoformat().replace("+00:00", "Z")
    builder = _Builder()
    # The real outbox wrapper, which drops events of a cancelled saga command.
    handler, pool = _handler(builder, outbox=CancelAwareOutbox(OutboxRepository()))
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), assemble_picture_lock=handler)
    REGISTRY.cancel(PROJECT, now)
    try:
        msg = _Msg(_body(project, timestamp=stamp))
        await dispatcher.handle(msg)
    finally:
        REGISTRY._cancelled_at.pop(PROJECT, None)

    assert msg.acked and len(builder.plans) == 1, "the build must run despite the saga cancel"
    assert _event(pool)["event_type"] == "picture_lock_assembled"
