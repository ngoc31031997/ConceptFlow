"""purge_project_artifacts."""

from __future__ import annotations

import json

import pytest

from adapters.messaging.purge import PurgeProjectArtifactsCommandHandler
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from adapters.storage import artifact_paths
from tests.adapters.fake_postgres import FakePool


class _Msg:
    def __init__(self, body: bytes) -> None:
        self.body = body
        self.acked = False

    async def ack(self) -> None:
        self.acked = True


def _envelope(project_id="proj-1", message_id="m1") -> bytes:
    return json.dumps({"message_id": message_id, "saga_id": "s1", "project_id": project_id,
                       "event_type": "purge_project_artifacts", "payload": {}}).encode()


def _handler(purge):
    pool = FakePool()
    return PurgeProjectArtifactsCommandHandler(purge, pool, InboxRepository(pool), OutboxRepository()), pool


@pytest.mark.asyncio
async def test_purges_and_reports_success():
    calls = []
    handler, pool = _handler(calls.append)
    msg = _Msg(_envelope())

    await handler.handle(msg)

    assert calls == ["proj-1"] and msg.acked
    event = next(iter(pool.store.outbox_events.values()))
    assert event["event_type"] == "artifacts_purged"
    assert event["payload"]["payload"]["service"] == "video_assembly"


@pytest.mark.asyncio
async def test_duplicate_message_is_purged_once():
    calls = []
    handler, pool = _handler(calls.append)

    await handler.handle(_Msg(_envelope()))
    await handler.handle(_Msg(_envelope()))

    assert calls == ["proj-1"] and len(pool.store.outbox_events) == 1


@pytest.mark.asyncio
async def test_failure_is_reported_not_raised():
    def boom(_):
        raise OSError("disk gone")

    handler, pool = _handler(boom)
    msg = _Msg(_envelope())

    await handler.handle(msg)

    assert msg.acked
    event = next(iter(pool.store.outbox_events.values()))
    assert event["event_type"] == "purge_failed"
    assert "disk gone" in event["payload"]["payload"]["error_message"]


@pytest.mark.parametrize("bad", ["", "..", "a/b", "."])
def test_unsafe_project_id_is_refused(bad):
    with pytest.raises(ValueError):
        artifact_paths.purge_project_artifacts(bad)


def test_purge_removes_final_but_not_rendered(tmp_path, monkeypatch):
    monkeypatch.setattr(artifact_paths, "SHARED_VOLUME_ROOT", str(tmp_path))
    video = tmp_path / "p" / "video"
    video.mkdir(parents=True)
    for name in ("final.mp4", "final.srt", "rendered.mp4"):
        (video / name).write_bytes(b"x")

    artifact_paths.purge_project_artifacts("p")
    artifact_paths.purge_project_artifacts("p")

    assert not (video / "final.mp4").exists() and not (video / "final.srt").exists()
    assert (video / "rendered.mp4").exists()


def test_purge_removes_every_picture_lock_build_but_not_shot_renders(tmp_path, monkeypatch):
    monkeypatch.setattr(artifact_paths, "SHARED_VOLUME_ROOT", str(tmp_path))
    build = tmp_path / "p" / "edit" / "v2" / "b5"
    (build / "edit-project").mkdir(parents=True)
    (build / "picture-lock-v2.mp4").write_bytes(b"x")
    (build / "edit-project" / "timeline.json").write_text("{}")
    shot = tmp_path / "p" / "animation" / "v1" / "shots" / "SH-001_v1.mp4"
    shot.parent.mkdir(parents=True)
    shot.write_bytes(b"x")

    artifact_paths.purge_project_artifacts("p")
    artifact_paths.purge_project_artifacts("p")

    assert artifact_paths.edit_output_dir("p") == f"{tmp_path}/p/edit"
    assert not (tmp_path / "p" / "edit").exists()
    assert shot.exists(), "shot renders belong to rendering"


def test_purge_removes_every_sound_mix_but_not_the_shared_audio_library(tmp_path, monkeypatch):
    monkeypatch.setattr(artifact_paths, "SHARED_VOLUME_ROOT", str(tmp_path))
    mix = tmp_path / "p" / "sound" / "v1" / "m2"
    (mix / "stems").mkdir(parents=True)
    (mix / "final-mix.wav").write_bytes(b"x")
    (mix / "stems" / "bed.wav").write_bytes(b"x")
    library = tmp_path / "audio-library" / "AUDLIB-0001" / "source.wav"
    library.parent.mkdir(parents=True)
    library.write_bytes(b"x")

    artifact_paths.purge_project_artifacts("p")
    artifact_paths.purge_project_artifacts("p")

    assert artifact_paths.sound_output_dir("p") == f"{tmp_path}/p/sound"
    assert not (tmp_path / "p").exists()
    assert library.exists(), "the audio library is shared by every project"
