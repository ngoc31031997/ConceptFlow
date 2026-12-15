"""mix_audio: the command handler, its answer events and its dispatch."""

from __future__ import annotations

import json
from datetime import UTC, datetime, timedelta

import pytest

from adapters.messaging.cancellation import REGISTRY, CancelAwareOutbox
from adapters.messaging.consumer import SAGA_INDEPENDENT_COMMANDS, VideoAssemblyCommandDispatcher
from adapters.messaging.sound_mix import MixAudioCommandHandler
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from domain import sound_mix
from domain.errors import AssemblyEngineError, MissingArtifactError
from tests.adapters.fake_postgres import FakePool

PROJECT = "mix-cancel-p1"
MEASUREMENTS = {"integrated_lufs": -14.1, "true_peak_dbtp": -1.4, "clarity": []}


class _Msg:
    def __init__(self, body: bytes) -> None:
        self.body = body
        self.acked = False
        self.rejected = False

    async def ack(self) -> None:
        self.acked = True

    async def reject(self, requeue: bool = False) -> None:
        self.rejected = True


class _Mixer:
    def __init__(self, measurements=None, error=None, steps=()):
        self.plans = []
        self._measurements, self._error, self._steps = measurements or MEASUREMENTS, error, steps

    def mix(self, plan, on_progress=None):
        self.plans.append(plan)
        for phase, percent in self._steps:
            if on_progress is not None:
                on_progress(phase, percent)
        if self._error:
            raise self._error
        return self._measurements


class _Progress:
    def __init__(self):
        self.sent = []

    def publish_sound_mix_progress(self, project_id, mix_no, phase, percent):
        self.sent.append((project_id, mix_no, phase, percent))


@pytest.fixture
def project(tmp_path, monkeypatch):
    monkeypatch.setattr(sound_mix, "SHARED_ROOT", str(tmp_path))
    root = tmp_path / PROJECT
    build = root / "edit" / "v1" / "b3"
    build.mkdir(parents=True)
    (build / "picture-lock-v1.mp4").write_bytes(b"mp4")
    (build / "voiceover-v1.wav").write_bytes(b"wav")
    return root


def _body(root, message_id="m1", timestamp=None, **payload_over):
    payload = {
        "event_type": "mix_audio",
        "mix_no": 2,
        "output": {
            "dir": f"{root}/sound/v1/m2",
            "mix_name": "final-mix.wav",
            "video_name": "video-with-final-audio.mp4",
            "sample_rate": 48000,
            "channels": 2,
            "loudness_target_lufs": -14,
            "true_peak_max_dbtp": -1.0,
        },
        "picture_lock": {
            "video_path": f"{root}/edit/v1/b3/picture-lock-v1.mp4",
            "duration_seconds": 12.0,
            "fps": 60,
        },
        "voiceover": {"path": f"{root}/edit/v1/b3/voiceover-v1.wav", "gain_db": 0, "highpass_hz": 80},
        "tracks": [],
        "ducking": {"db": -8, "attack_seconds": 0.2, "release_seconds": 0.4},
        "narration_windows": [{"line_id": "b1.1", "start_seconds": 0.5, "end_seconds": 3.7}],
    }
    payload.update(payload_over)
    envelope = {
        "message_id": message_id,
        "saga_id": "s1",
        "project_id": PROJECT,
        "event_type": "mix_audio",
        "payload": payload,
    }
    if timestamp:
        envelope["timestamp"] = timestamp
    return json.dumps(envelope).encode()


def _handler(mixer, outbox=None, progress=None):
    pool = FakePool()
    return (
        MixAudioCommandHandler(mixer, pool, InboxRepository(pool), outbox or OutboxRepository(), progress),
        pool,
    )


def _event(pool):
    events = list(pool.store.outbox_events.values())
    assert len(events) == 1, f"expected one event, got {events}"
    return events[0]["payload"]["payload"]


@pytest.mark.asyncio
async def test_a_mix_reports_its_outputs_and_measurements(project):
    mixer = _Mixer()
    handler, pool = _handler(mixer)
    msg = _Msg(_body(project))

    await handler.handle(msg)

    out = f"{project}/sound/v1/m2"
    assert msg.acked and len(mixer.plans) == 1
    assert _event(pool) == {
        "event_type": "audio_mixed",
        "mix_no": 2,
        "final_mix_path": f"{out}/final-mix.wav",
        "video_path": f"{out}/video-with-final-audio.mp4",
        "project_path": f"{out}/mix-project/",
        "voice_stem_path": f"{out}/stems/voiceover.wav",
        "bed_stem_path": f"{out}/stems/bed.wav",
        "measurements": MEASUREMENTS,
    }


@pytest.mark.asyncio
async def test_mix_progress_is_published_with_the_project_and_mix_number(project):
    mixer = _Mixer(steps=[("stems", 0), ("stems", 12), ("master", 45), ("measure", 80)])
    progress = _Progress()
    handler, pool = _handler(mixer, progress=progress)

    await handler.handle(_Msg(_body(project)))

    assert progress.sent == [
        (PROJECT, 2, "stems", 0),
        (PROJECT, 2, "stems", 12),
        (PROJECT, 2, "master", 45),
        (PROJECT, 2, "measure", 80),
    ], "every step the mixer reports reaches the progress stream tagged with its mix"
    assert _event(pool)["event_type"] == "audio_mixed"


@pytest.mark.asyncio
async def test_a_mix_without_a_progress_publisher_gets_no_progress_callback(project):
    seen = []

    class _Spy(_Mixer):
        def mix(self, plan, on_progress=None):
            seen.append(on_progress)
            return super().mix(plan, on_progress)

    handler, _pool = _handler(_Spy())

    await handler.handle(_Msg(_body(project)))

    assert seen == [None], "without a publisher the mixer is not asked for progress"


@pytest.mark.asyncio
async def test_a_bad_plan_is_reported_failed_with_its_reason_without_mixing(project):
    mixer = _Mixer()
    handler, pool = _handler(mixer)

    await handler.handle(_Msg(_body(project, output={})))

    event = _event(pool)
    assert event["event_type"] == "audio_mix_failed" and event["mix_no"] == 2
    assert "output.dir" in event["error_message"]
    assert mixer.plans == []


@pytest.mark.asyncio
@pytest.mark.parametrize(
    "error",
    [
        AssemblyEngineError("ffmpeg exited with code 1: boom"),
        MissingArtifactError("voiceover: stem dài 11.000 s"),
    ],
)
async def test_a_mixer_failure_is_reported_failed_with_its_reason(project, error):
    handler, pool = _handler(_Mixer(error=error))

    await handler.handle(_Msg(_body(project)))

    assert _event(pool) == {"event_type": "audio_mix_failed", "mix_no": 2, "error_message": str(error)}


@pytest.mark.asyncio
async def test_a_command_without_mix_number_is_dropped(project):
    handler, pool = _handler(_Mixer())
    msg = _Msg(_body(project, mix_no=None))

    await handler.handle(msg)

    assert msg.acked and not pool.store.outbox_events


@pytest.mark.asyncio
async def test_a_duplicate_command_is_mixed_once(project):
    mixer = _Mixer()
    handler, pool = _handler(mixer)

    await handler.handle(_Msg(_body(project)))
    await handler.handle(_Msg(_body(project)))

    assert len(mixer.plans) == 1 and len(pool.store.outbox_events) == 1


class _Unused:
    async def handle(self, message):
        raise AssertionError("assemble_video must not run")


@pytest.mark.asyncio
async def test_the_dispatcher_routes_mix_audio(project):
    mixer = _Mixer()
    handler, _ = _handler(mixer)
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), mix_audio=handler)
    msg = _Msg(_body(project))

    await dispatcher.handle(msg)

    assert msg.acked and len(mixer.plans) == 1


@pytest.mark.asyncio
async def test_a_saga_cancel_of_the_project_neither_drops_nor_silences_the_mix(project):
    assert "mix_audio" in SAGA_INDEPENDENT_COMMANDS
    now = datetime.now(UTC)
    stamp = (now - timedelta(seconds=5)).isoformat().replace("+00:00", "Z")
    mixer = _Mixer()
    # The real outbox wrapper, which drops events of a cancelled saga command.
    handler, pool = _handler(mixer, outbox=CancelAwareOutbox(OutboxRepository()))
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), mix_audio=handler)
    REGISTRY.cancel(PROJECT, now)
    try:
        msg = _Msg(_body(project, timestamp=stamp))
        await dispatcher.handle(msg)
    finally:
        REGISTRY._cancelled_at.pop(PROJECT, None)

    assert msg.acked and len(mixer.plans) == 1, "the mix must run despite the saga cancel"
    assert _event(pool)["event_type"] == "audio_mixed"
