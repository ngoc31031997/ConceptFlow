"""Unit tests for the publish_delivery consumer and the command router, using
the in-memory pool of fake_postgres and a fake use case (no YouTube)."""

from __future__ import annotations

import json

import pytest

from adapters.messaging.consumer import PublishVideoCommandHandler
from adapters.messaging.delivery_consumer import PublishDeliveryCommandHandler, PublisherCommandRouter
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from domain.errors import DeliveryRefusedError, MissingCredentialError, UploadError
from domain.models import PublishResult
from tests.adapters.fake_postgres import FakePool


class FakeDeliveryUseCase:
    def __init__(self, result: PublishResult | None = None, fail_with: Exception | None = None) -> None:
        self._result = result
        self._fail_with = fail_with
        self.calls = []

    def publish(self, project_id, command):
        self.calls.append((project_id, command))
        if self._fail_with is not None:
            raise self._fail_with
        return self._result


class FakeVideoUseCase:
    def __init__(self) -> None:
        self.calls = []

    def publish(self, request):
        self.calls.append(request)
        return PublishResult(youtube_video_url="https://youtu.be/old")


class FakeMessage:
    def __init__(self, body: bytes) -> None:
        self.body = body
        self.acked = False

    async def ack(self) -> None:
        self.acked = True


def _command_body(message_id: str = "m1", **payload_overrides) -> bytes:
    payload = {
        "event_type": "publish_delivery",
        "publish_no": 3,
        "manifest_version": 2,
        "output_id": "youtube",
        "visibility": "public",
        "publish_at": None,
    }
    payload.update(payload_overrides)
    payload = {k: v for k, v in payload.items() if v is not _ABSENT}
    return json.dumps(
        {"message_id": message_id, "saga_id": "s1", "project_id": "p1", "payload": payload}
    ).encode()


_ABSENT = object()


def _handler(use_case):
    pool = FakePool()
    return PublishDeliveryCommandHandler(use_case, pool, InboxRepository(pool), OutboxRepository()), pool


def _only_event(pool: FakePool) -> dict:
    assert len(pool.store.outbox_events) == 1
    return next(iter(pool.store.outbox_events.values()))


@pytest.mark.asyncio
async def test_success_enqueues_delivery_published_with_publish_no() -> None:
    use_case = FakeDeliveryUseCase(PublishResult("https://youtu.be/abc", "uploaded"))
    handler, pool = _handler(use_case)
    message = FakeMessage(_command_body(channel_id="UC1"))

    await handler.handle(message)

    assert message.acked
    event = _only_event(pool)
    assert event["event_type"] == "delivery_published"
    assert event["payload"]["payload"] == {
        "event_type": "delivery_published",
        "publish_no": 3,
        "youtube_video_url": "https://youtu.be/abc",
        "caption_status": "uploaded",
    }
    project_id, command = use_case.calls[0]
    assert project_id == "p1"
    assert (command.publish_no, command.manifest_version, command.output_id) == (3, 2, "youtube")
    assert (command.visibility, command.publish_at, command.channel_id) == ("public", None, "UC1")


@pytest.mark.asyncio
async def test_absent_channel_means_default_channel() -> None:
    use_case = FakeDeliveryUseCase(PublishResult("https://youtu.be/abc"))
    handler, _ = _handler(use_case)

    await handler.handle(FakeMessage(_command_body()))

    assert use_case.calls[0][1].channel_id is None


@pytest.mark.asyncio
@pytest.mark.parametrize(
    "error",
    [
        DeliveryRefusedError("Bước 20 chưa đạt"),
        MissingCredentialError("chưa kết nối"),
        UploadError("lỗi mạng"),
    ],
)
async def test_refusal_or_failure_enqueues_delivery_publish_failed(error: Exception) -> None:
    handler, pool = _handler(FakeDeliveryUseCase(fail_with=error))
    message = FakeMessage(_command_body())

    await handler.handle(message)

    assert message.acked
    event = _only_event(pool)
    assert event["event_type"] == "delivery_publish_failed"
    assert event["payload"]["payload"] == {
        "event_type": "delivery_publish_failed",
        "publish_no": 3,
        "error_message": str(error),
    }


@pytest.mark.asyncio
async def test_a_command_missing_a_field_fails_without_calling_the_use_case() -> None:
    use_case = FakeDeliveryUseCase(PublishResult("https://youtu.be/abc"))
    handler, pool = _handler(use_case)

    await handler.handle(FakeMessage(_command_body(output_id=_ABSENT)))

    assert use_case.calls == []
    assert _only_event(pool)["event_type"] == "delivery_publish_failed"


@pytest.mark.asyncio
@pytest.mark.parametrize("publish_no", [_ABSENT, None, 0, "3", True])
async def test_a_command_without_a_valid_publish_no_is_acked_and_dropped(publish_no) -> None:
    use_case = FakeDeliveryUseCase(PublishResult("https://youtu.be/abc"))
    handler, pool = _handler(use_case)
    message = FakeMessage(_command_body(publish_no=publish_no))

    await handler.handle(message)

    assert message.acked
    assert use_case.calls == []
    assert pool.store.outbox_events == {}


@pytest.mark.asyncio
async def test_an_already_processed_message_is_skipped() -> None:
    use_case = FakeDeliveryUseCase(PublishResult("https://youtu.be/abc"))
    handler, pool = _handler(use_case)

    await handler.handle(FakeMessage(_command_body("dup")))
    second = FakeMessage(_command_body("dup"))
    await handler.handle(second)

    assert second.acked
    assert len(use_case.calls) == 1
    assert len(pool.store.outbox_events) == 1


@pytest.mark.asyncio
async def test_router_sends_publish_delivery_and_publish_video_to_their_handlers() -> None:
    delivery_case = FakeDeliveryUseCase(PublishResult("https://youtu.be/new"))
    video_case = FakeVideoUseCase()
    pool = FakePool()
    inbox, outbox = InboxRepository(pool), OutboxRepository()
    router = PublisherCommandRouter(
        PublishVideoCommandHandler(video_case, pool, inbox, outbox),
        PublishDeliveryCommandHandler(delivery_case, pool, inbox, outbox),
    )
    legacy = {
        "message_id": "m2",
        "saga_id": "s2",
        "project_id": "p2",
        "payload": {"video_path": "/shared/p2/video.mp4", "title": "T", "visibility": "public"},
    }

    await router.handle(FakeMessage(_command_body("m1")))
    await router.handle(FakeMessage(json.dumps(legacy).encode()))

    assert len(delivery_case.calls) == 1
    assert len(video_case.calls) == 1
    events = sorted(e["event_type"] for e in pool.store.outbox_events.values())
    assert events == ["delivery_published", "video_published"]
