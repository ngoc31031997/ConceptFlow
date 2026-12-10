"""Event envelope builders for video_published / publish_failed
(interface-contracts.md).

Only builds envelope dicts — the consumer writes them to the Outbox, and
OutboxRelay (adapters/persistence/relay.py) is the only place that
actually publishes (ADR-0013).
"""

from __future__ import annotations

import uuid
from datetime import UTC, datetime

EVENTS_EXCHANGE = "events.direct"
EVENTS_ROUTING_KEY = "orchestrator"
SCHEMA_VERSION = "1.0"


def build_envelope(saga_id: str, project_id: str, payload: dict) -> dict:
    return {
        "message_id": str(uuid.uuid4()),
        "saga_id": saga_id,
        "project_id": project_id,
        "schema_version": SCHEMA_VERSION,
        "timestamp": datetime.now(UTC).isoformat(),
        "payload": payload,
    }


def video_published_envelope(
    saga_id: str, project_id: str, youtube_video_url: str, caption_status: str | None = None
) -> dict:
    payload = {"event_type": "video_published", "youtube_video_url": youtube_video_url}
    if caption_status is not None:
        # Absent rather than null when no caption was requested — the same
        # way video_assembled carries caption_path (Video Assembly's producer.py).
        payload["caption_status"] = caption_status
    return build_envelope(saga_id, project_id, payload)


def delivery_published_envelope(
    saga_id: str,
    project_id: str,
    publish_no: int,
    youtube_video_url: str,
    caption_status: str | None = None,
) -> dict:
    """Event of a delivery publication that reached YouTube."""
    payload = {
        "event_type": "delivery_published",
        "publish_no": publish_no,
        "youtube_video_url": youtube_video_url,
    }
    if caption_status is not None:
        payload["caption_status"] = caption_status
    return build_envelope(saga_id, project_id, payload)


def delivery_publish_failed_envelope(
    saga_id: str, project_id: str, publish_no: int, error_message: str
) -> dict:
    """Event of a delivery publication that was refused or failed."""
    return build_envelope(
        saga_id,
        project_id,
        {"event_type": "delivery_publish_failed", "publish_no": publish_no, "error_message": error_message},
    )


def publish_failed_envelope(saga_id: str, project_id: str, error_message: str) -> dict:
    return build_envelope(
        saga_id, project_id, {"event_type": "publish_failed", "error_message": error_message}
    )
