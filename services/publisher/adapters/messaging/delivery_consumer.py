"""AMQP handler of publish_delivery from publisher.commands, and the router
that picks it or the publish_video handler by the command's event_type.

Like publish_video, the upload runs through asyncio.to_thread so the event
loop keeps serving heartbeats and the Outbox relay. Exactly one Outbox row per
command: delivery_published or delivery_publish_failed. The command never
touches a project's status. See ADR-0068.
"""

from __future__ import annotations

import asyncio
import json
import logging
from typing import Protocol

import asyncpg

from adapters.logging.correlation import set_correlation_id
from adapters.messaging.consumer import AckableMessage
from adapters.messaging.producer import delivery_publish_failed_envelope, delivery_published_envelope
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from application.publish_delivery import PublishDeliveryUseCase
from domain.errors import (
    DeliveryRefusedError,
    InvalidPublishRequestError,
    MissingCredentialError,
    UploadError,
)
from domain.models import DeliveryPublishCommand

logger = logging.getLogger(__name__)

PUBLISH_DELIVERY = "publish_delivery"


class MessageHandler(Protocol):
    """A consumer callback for one kind of command."""

    async def handle(self, message: AckableMessage) -> None: ...


class PublishDeliveryCommandHandler:
    """Handles publish_delivery commands."""

    def __init__(
        self,
        use_case: PublishDeliveryUseCase,
        pool: asyncpg.Pool,
        inbox: InboxRepository,
        outbox: OutboxRepository,
    ) -> None:
        self._use_case = use_case
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox

    async def handle(self, message: AckableMessage) -> None:
        envelope = json.loads(message.body)
        message_id = envelope["message_id"]
        saga_id = envelope["saga_id"]
        project_id = envelope["project_id"]
        set_correlation_id(saga_id)

        if await self._inbox.has_processed(message_id):
            logger.info("Skipping already-processed message_id=%s", message_id)
            await message.ack()
            return

        payload = envelope["payload"]
        publish_no = payload.get("publish_no")
        if not isinstance(publish_no, int) or isinstance(publish_no, bool) or publish_no < 1:
            logger.error(
                "Dropping publish_delivery without a valid publish_no: message_id=%s project_id=%s",
                message_id,
                project_id,
            )
            await message.ack()
            return

        try:
            command = _parse_command(publish_no, payload)
            result = await asyncio.to_thread(self._use_case.publish, project_id, command)
        except (
            DeliveryRefusedError,
            InvalidPublishRequestError,
            MissingCredentialError,
            UploadError,
        ) as exc:
            logger.warning(
                "publish_delivery failed for project_id=%s publish_no=%s: %s", project_id, publish_no, exc
            )
            event_type = "delivery_publish_failed"
            out_envelope = delivery_publish_failed_envelope(saga_id, project_id, publish_no, str(exc))
        else:
            event_type = "delivery_published"
            out_envelope = delivery_published_envelope(
                saga_id, project_id, publish_no, result.youtube_video_url, result.caption_status
            )

        async with self._pool.acquire() as conn, conn.transaction():
            await self._outbox.enqueue(
                conn, aggregate_id=project_id, event_type=event_type, envelope=out_envelope
            )
            await self._inbox.mark_processed(conn, message_id)

        await message.ack()


def _parse_command(publish_no: int, payload: dict) -> DeliveryPublishCommand:
    """Builds the command from its payload; a missing or mistyped field is a
    refused publication, not a crash."""
    try:
        return DeliveryPublishCommand(
            publish_no=publish_no,
            manifest_version=int(payload["manifest_version"]),
            output_id=str(payload["output_id"]),
            visibility=str(payload["visibility"]),
            publish_at=payload.get("publish_at"),
            channel_id=payload.get("channel_id"),
        )
    except (KeyError, TypeError, ValueError) as exc:
        raise InvalidPublishRequestError(f"publish_delivery thiếu hoặc sai trường: {exc}") from exc


class PublisherCommandRouter:
    """Sends a command to the delivery handler when its event_type is
    publish_delivery, and to the publish_video handler otherwise (publish_video
    or no event_type)."""

    def __init__(self, publish_video: MessageHandler, publish_delivery: MessageHandler) -> None:
        self._publish_video = publish_video
        self._publish_delivery = publish_delivery

    async def handle(self, message: AckableMessage) -> None:
        event_type = json.loads(message.body).get("payload", {}).get("event_type")
        handler = self._publish_delivery if event_type == PUBLISH_DELIVERY else self._publish_video
        await handler.handle(message)
