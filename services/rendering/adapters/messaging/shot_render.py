"""`render_shot`: dựng video một shot của bước Sản xuất animation và báo kết quả qua outbox.

Lúc bộ dựng bắt đầu shot, sự kiện `shot_render_started` (qua outbox) cho visual-service biết bản render đã
rời hàng chờ; trong lúc dựng, phần trăm đã dựng đi qua `progress.fanout` (chỉ để hiện, không bền). Lệnh
không thuộc saga nào của dự án: lệnh huỷ bước không bỏ nó (xem `RenderingCommandDispatcher`). Mọi lần dựng
hỏng — payload sai, timeline có lỗi, bộ dựng hỏng, file trùng tên, lỗi ghi file — thành sự kiện
`shot_render_failed`, để orchestrator ghi bản render là `failed` thay vì chờ mãi. Bản Creator đã huỷ cũng
kết thúc bằng `shot_render_failed`; visual-service đã ghi nó `cancelled` nên từ chối sự kiện đó. Lệnh thiếu
`build_no` thì không có bản render nào để báo về, nên bị bỏ. Hợp đồng ở
`docs/contracts/animation-production-v1.md`.
"""

from __future__ import annotations

import asyncio
import json
import logging
import time

import asyncpg

from adapters.logging.correlation import set_correlation_id
from adapters.messaging.producer import build_envelope
from adapters.messaging.progress import ProgressPublisher
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from application.shot_render import ShotRender
from domain.illustration import IllustrationError
from domain.shot_timeline import ShotRenderCancelledError

logger = logging.getLogger(__name__)

COMMAND = "render_shot"
STARTED_EVENT = "shot_render_started"


class RenderShotCommandHandler:
    """Dựng một shot cho lệnh `render_shot`, báo lúc bắt đầu, tiến độ và kết quả."""

    def __init__(
        self, use_case: ShotRender, pool: asyncpg.Pool, inbox: InboxRepository, outbox: OutboxRepository,
        progress: ProgressPublisher | None = None,
    ) -> None:
        self._use_case = use_case
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox
        self._progress = progress
        # Giữ tham chiếu tới các lần gửi tiến độ đang chạy để chúng không bị dọn giữa chừng.
        self._sends: set[asyncio.Task] = set()

    def _send_progress(
        self, project_id: str, shot_id: str, build_no: int, percent: int, began: float,
    ) -> None:
        if self._progress is None:
            return
        task = asyncio.ensure_future(self._progress.publish_shot_render(
            project_id, shot_id, build_no, percent, time.monotonic() - began))
        self._sends.add(task)
        task.add_done_callback(self._sends.discard)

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

        shot_id = str(payload.get("shot_id", ""))
        loop = asyncio.get_running_loop()
        began = time.monotonic()

        async def started() -> None:
            nonlocal began
            began = time.monotonic()
            async with self._pool.acquire() as conn, conn.transaction():
                await self._outbox.enqueue(
                    conn, aggregate_id=project_id, event_type=STARTED_EVENT,
                    envelope=build_envelope(
                        saga_id, project_id, {"event_type": STARTED_EVENT, "build_no": build_no}))
            self._send_progress(project_id, shot_id, build_no, 0, began)

        def progressed(percent: int) -> None:
            loop.call_soon_threadsafe(self._send_progress, project_id, shot_id, build_no, percent, began)

        try:
            result = await self._use_case.render(
                project_id, payload, on_started=started, on_progress=progressed)
        except ShotRenderCancelledError as exc:
            logger.info("render_shot build_no=%s of project_id=%s stopped: %s", build_no, project_id, exc)
            event_type = "shot_render_failed"
            body = {"event_type": event_type, "build_no": build_no, "error_message": str(exc)}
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
