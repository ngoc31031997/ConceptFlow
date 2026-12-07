"""`render_shot`: dựng video một shot của bước Sản xuất animation và báo kết quả qua outbox.

Lệnh không thuộc saga nào của dự án: lệnh huỷ bước không bỏ nó (xem `RenderingCommandDispatcher`). Mọi lần
dựng hỏng — payload sai, timeline có lỗi, bộ dựng hỏng, file trùng tên, lỗi ghi file — thành sự kiện
`shot_render_failed`, để orchestrator ghi bản render là `failed` thay vì chờ mãi. Lệnh thiếu `build_no` thì
không có bản render nào để báo về, nên bị bỏ. Hợp đồng ở `docs/contracts/animation-production-v1.md`.
"""

from __future__ import annotations

import json
import logging

import asyncpg

from adapters.logging.correlation import set_correlation_id
from adapters.messaging.producer import build_envelope
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from application.shot_render import ShotRender
from domain.illustration import IllustrationError

logger = logging.getLogger(__name__)

COMMAND = "render_shot"


class RenderShotCommandHandler:
    def __init__(
        self, use_case: ShotRender, pool: asyncpg.Pool, inbox: InboxRepository, outbox: OutboxRepository,
    ) -> None:
        self._use_case = use_case
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox

    async def handle(self, message) -> None:
        envelope = json.loads(message.body)
        message_id = envelope["message_id"]
        saga_id = envelope.get("saga_id", "")
        project_id = envelope["project_id"]
        set_correlation_id(saga_id)

        if await self._inbox.has_processed(message_id):
            logger.info("Skipping already-processed message_id=%s", message_id)
            await message.ack()
            return

        payload = envelope.get("payload")
        build_no = payload.get("build_no") if isinstance(payload, dict) else None
        if isinstance(build_no, bool) or not isinstance(build_no, int) or build_no < 1:
            logger.warning("Bỏ lệnh render_shot của project_id=%s: thiếu build_no hợp lệ (%r)",
                           project_id, build_no)
            async with self._pool.acquire() as conn, conn.transaction():
                await self._inbox.mark_processed(conn, message_id)
            await message.ack()
            return

        try:
            result = await self._use_case.render(project_id, payload)
        except (IllustrationError, OSError, ValueError) as exc:
            logger.warning("render_shot build_no=%s failed for project_id=%s: %s", build_no, project_id, exc)
            event_type = "shot_render_failed"
            body = {"event_type": event_type, "build_no": build_no, "error_message": str(exc)}
        else:
            event_type = "shot_rendered"
            body = {
                "event_type": event_type, "build_no": build_no, "video_path": result.video_path,
                "poster_path": result.poster_path, "source_path": result.source_path,
                "duration_seconds": result.duration_seconds, "used_assets": list(result.used_assets),
            }

        async with self._pool.acquire() as conn, conn.transaction():
            await self._outbox.enqueue(
                conn, aggregate_id=project_id, event_type=event_type,
                envelope=build_envelope(saga_id, project_id, body))
            await self._inbox.mark_processed(conn, message_id)
        await message.ack()
