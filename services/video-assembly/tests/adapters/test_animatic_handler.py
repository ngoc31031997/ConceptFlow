"""assemble_animatic: the command handler and its answer events."""

from __future__ import annotations

import json

import pytest

from adapters.messaging.animatic import AssembleAnimaticCommandHandler
from adapters.messaging.consumer import VideoAssemblyCommandDispatcher
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from domain import animatic
from domain.errors import AssemblyEngineError
from tests.adapters.fake_postgres import FakePool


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
    def __init__(self, duration=12.0, error=None):
        self.plans = []
        self._duration, self._error = duration, error

    def build(self, plan):
        self.plans.append(plan)
        if self._error:
            raise self._error
        return self._duration


@pytest.fixture
def project(tmp_path, monkeypatch):
    monkeypatch.setattr(animatic, "SHARED_ROOT", str(tmp_path))
    root = tmp_path / "p1"
    (root / "storyboard").mkdir(parents=True)
    (root / "storyboard" / "SH-001.png").write_bytes(b"png")
    return root


def _body(root, message_id="m1", **payload_over):
    payload = {
        "event_type": "assemble_animatic",
        "build_no": 3,
        "output": {
            "video_path": f"{root}/animatic/animatic-v3.mp4",
            "voice_path": f"{root}/animatic/voiceover-temp-v3.wav",
            "height": 480,
            "fps": 30,
        },
        "shots": [
            {
                "shot_id": "SH-001",
                "frame_path": f"{root}/storyboard/SH-001.png",
                "start_seconds": 0,
                "duration_seconds": 12,
                "transition_out": None,
            }
        ],
        "lines": [],
        "labels": True,
    }
    payload.update(payload_over)
    return json.dumps(
        {
            "message_id": message_id,
            "saga_id": "s1",
            "project_id": "p1",
            "event_type": "assemble_animatic",
            "payload": payload,
        }
    ).encode()


def _handler(builder):
    pool = FakePool()
    return AssembleAnimaticCommandHandler(builder, pool, InboxRepository(pool), OutboxRepository()), pool


def _event(pool):
    events = list(pool.store.outbox_events.values())
    assert len(events) == 1
    return events[0]["payload"]["payload"]


@pytest.mark.asyncio
async def test_a_build_reports_its_files_and_length(project):
    builder = _Builder(duration=12.0004)
    handler, pool = _handler(builder)
    msg = _Msg(_body(project))

    await handler.handle(msg)

    assert msg.acked and len(builder.plans) == 1
    assert _event(pool) == {
        "event_type": "animatic_assembled",
        "build_no": 3,
        "video_path": f"{project}/animatic/animatic-v3.mp4",
        "voice_path": f"{project}/animatic/voiceover-temp-v3.wav",
        "duration_seconds": 12.0,
    }


@pytest.mark.asyncio
async def test_a_bad_plan_is_reported_failed_without_building(project):
    builder = _Builder()
    handler, pool = _handler(builder)

    await handler.handle(_Msg(_body(project, shots=[])))

    event = _event(pool)
    assert event["event_type"] == "animatic_assembly_failed" and event["build_no"] == 3
    assert "không có shot" in event["error_message"] and builder.plans == []


@pytest.mark.asyncio
async def test_an_engine_failure_is_reported_failed(project):
    handler, pool = _handler(_Builder(error=AssemblyEngineError("ffmpeg exited with code 1")))

    await handler.handle(_Msg(_body(project)))

    event = _event(pool)
    assert event["event_type"] == "animatic_assembly_failed" and "ffmpeg" in event["error_message"]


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


@pytest.mark.asyncio
async def test_the_dispatcher_routes_assemble_animatic(project):
    builder = _Builder()
    handler, _ = _handler(builder)

    class _Unused:
        async def handle(self, message):
            raise AssertionError("assemble_video must not run")

    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), assemble_animatic=handler)
    msg = _Msg(_body(project))
    await dispatcher.handle(msg)

    assert msg.acked and len(builder.plans) == 1
