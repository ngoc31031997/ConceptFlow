"""AMQP command consumer — handles the commands on rendering.commands.

RenderScriptUseCase.render() can legitimately run for minutes (a full Remotion
render, up to RENDER_TIMEOUT_SECONDS). Calling it directly from this
coroutine would block the asyncio event loop for that entire duration —
starving RabbitMQ heartbeats and the OutboxRelay. It's therefore run via
asyncio.to_thread().
"""

from __future__ import annotations

import asyncio
import json
import logging
from typing import Protocol

import asyncpg

from adapters.logging.correlation import set_correlation_id
from adapters.messaging.cancellation import REGISTRY
from adapters.messaging.producer import (
    rendering_completed_envelope,
    rendering_failed_envelope,
    script_validated_envelope,
    validation_failed_envelope,
)
from adapters.messaging.progress import ProgressPublisher
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from application.render_script import RenderScriptUseCase
from application.validate_script import ScriptValidationError, ValidateScriptUseCase
from domain.errors import AnimationEngineError, InvalidDurationError
from domain.models import NarrationSegment, ScriptRenderRequest

logger = logging.getLogger(__name__)


class AckableMessage(Protocol):
    """Minimal surface of aio-pika's IncomingMessage we depend on."""

    body: bytes

    async def ack(self) -> None: ...

    async def reject(self, requeue: bool = False) -> None: ...


class RenderScriptCommandHandler:
    def __init__(
        self,
        use_case: RenderScriptUseCase,
        pool: asyncpg.Pool,
        inbox: InboxRepository,
        outbox: OutboxRepository,
        progress: ProgressPublisher | None = None,
    ) -> None:
        self._use_case = use_case
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox
        self._progress = progress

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

        try:
            # Built inside the try so a malformed payload lands on the same
            # failure path as a failed render. Outside it, the KeyError escaped
            # `handle` entirely: aio-pika logged "Task exception was never
            # retrieved" and the delivery was left neither acked nor nacked, so
            # it held a prefetch slot until the connection dropped and the Saga
            # waited forever for an event nobody would ever publish.
            request = ScriptRenderRequest(
                project_id=project_id,
                script_content=payload["script_content"],
                scene_class_name=payload["scene_class_name"],
                narration_segments=[
                    NarrationSegment(
                        scene_index=s["scene_index"],
                        audio_path=s.get("audio_path"),
                        duration_seconds=s["duration_seconds"],
                    )
                    for s in payload["scenes"]
                ],
                render_quality=payload.get("render_quality"),
                engine=payload.get("engine", "remotion"),
                video_font=payload.get("video_font"),
                kit=payload.get("kit"),
            )
            # The renderer's heartbeat fires on the render thread, but aio-pika
            # is only safe to touch from the event loop — hence the hop back.
            loop = asyncio.get_running_loop()

            def emit_heartbeat(
                elapsed: float, animation_index: int | None, percent: int | None = None
            ) -> None:
                if self._progress is None:
                    return
                asyncio.run_coroutine_threadsafe(
                    self._progress.publish_render_heartbeat(project_id, elapsed, animation_index, percent),
                    loop,
                )

            self._use_case.set_heartbeat(emit_heartbeat)
            result = await asyncio.to_thread(self._use_case.render, request)
        except (ValueError, InvalidDurationError, AnimationEngineError, KeyError, TypeError) as exc:
            logger.warning("render_scenes failed for project_id=%s: %s", project_id, exc)
            event_type = "rendering_failed"
            final_envelope = rendering_failed_envelope(saga_id, project_id, str(exc))
        else:
            event_type = "rendering_completed"
            final_envelope = rendering_completed_envelope(
                saga_id,
                project_id,
                result.video_path,
                result.wait_offsets,
                result.video_duration_seconds,
            )

        async with self._pool.acquire() as conn, conn.transaction():
            await self._outbox.enqueue(
                conn, aggregate_id=project_id, event_type=event_type, envelope=final_envelope
            )
            await self._inbox.mark_processed(conn, message_id)

        await message.ack()


class ValidateScriptCommandHandler:
    """Cổng kiểm tra trước TTS.

    Lượt dry chạy toolchain Remotion trong một subprocess, nên cũng phải chạy qua
    `to_thread` như lượt render thật — nếu không nó khoá event loop và bỏ đói
    heartbeat của RabbitMQ lẫn OutboxRelay.
    """

    def __init__(
        self,
        use_case: ValidateScriptUseCase,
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

        try:
            # Dựng request bên trong try: một payload thiếu field là script
            # không kiểm tra được, tức là đúng nghĩa `validation_failed` — chứ
            # không phải một KeyError bay khỏi `handle` và để lại message không
            # ack cũng không nack (xem RenderScriptCommandHandler).
            request = ScriptRenderRequest(
                project_id=project_id,
                script_content=payload["script_content"],
                # Rỗng nghĩa là để use case tự tìm trong script.
                scene_class_name=payload.get("scene_class_name", ""),
                # Lượt dry không dùng tới thời lượng — nó là thứ sinh ra chúng.
                narration_segments=[],
                render_quality=payload.get("render_quality"),
                engine=payload.get("engine", "remotion"),
            )
            result = await asyncio.to_thread(self._use_case.validate, request)
        except (ScriptValidationError, AnimationEngineError, ValueError, KeyError, TypeError) as exc:
            logger.warning("validate_script failed for project_id=%s: %s", project_id, exc)
            event_type = "validation_failed"
            final_envelope = validation_failed_envelope(saga_id, project_id, str(exc))
        else:
            event_type = "script_validated"
            final_envelope = script_validated_envelope(
                saga_id,
                project_id,
                result.dry_run.narrations,
                result.dry_run.visuals,
                result.dry_run.beats,
                result.dry_run.chapters,
                [str(issue) for issue in result.warnings],
                scene_class_name=result.scene_class_name,
                engine=result.engine,
            )

        async with self._pool.acquire() as conn, conn.transaction():
            await self._outbox.enqueue(
                conn, aggregate_id=project_id, event_type=event_type, envelope=final_envelope
            )
            await self._inbox.mark_processed(conn, message_id)

        await message.ack()


class RenderingCommandDispatcher:
    """Một queue cho mọi lệnh của Rendering.

    `rendering.commands` mang `validate_script` (lượt dry, trước TTS),
    `render_scenes` (lượt thật, sau TTS) và `purge_project_artifacts`. Dùng
    chung một queue vì các lệnh dựng hình cùng cần toolchain Remotion và cùng
    phải xếp hàng sau nhau — nhiều queue chỉ tạo ra khả năng chúng chạy song
    song và tranh nhau CPU của cùng một container.

    `render_shot` (bước Sản xuất animation) đi cùng queue nhưng không thuộc saga của dự án: lệnh huỷ bước
    saga không bỏ nó, cũng không chặn sự kiện kết quả của nó — một bản render bị bỏ im lặng sẽ treo ở
    orchestrator tới hết hạn.
    """

    #: Lệnh không thuộc saga của dự án, nên lệnh huỷ bước không chạm tới.
    SAGA_FREE_COMMANDS = frozenset({"render_shot"})

    def __init__(
        self,
        validate: ValidateScriptCommandHandler,
        render: RenderScriptCommandHandler,
        purge_project_artifacts=None,
        render_shot=None,
    ) -> None:
        self._handlers = {
            "validate_script": validate.handle,
            "render_scenes": render.handle,
        }
        if purge_project_artifacts is not None:
            self._handlers["purge_project_artifacts"] = purge_project_artifacts.handle
        if render_shot is not None:
            self._handlers["render_shot"] = render_shot.handle

    async def handle(self, message: AckableMessage) -> None:
        try:
            envelope = json.loads(message.body)
            command = envelope.get("event_type")
        except (ValueError, TypeError) as exc:
            # Cùng lý lẽ với nhánh "lệnh không rõ" bên dưới: một envelope không
            # parse được sẽ không parse được ở lần thử lại. Reject thay vì để
            # exception bay ra khỏi `handle` — aio-pika chỉ log "Task exception
            # was never retrieved" và message nằm lại mãi, không ack không nack,
            # giữ suốt một suất prefetch.
            logger.warning("Bỏ envelope không đọc được trên rendering.commands: %s", exc)
            await message.reject(requeue=False)
            return

        project_id = envelope.get("project_id", "")
        command_ts = envelope.get("timestamp")
        saga_free = command in self.SAGA_FREE_COMMANDS
        if not saga_free and REGISTRY.is_cancelled(project_id, command_ts):
            # Creator cancelled this step while the command still waited in the
            # queue (or a retry has not been sent yet): do nothing, and do not
            # report — the Orchestrator already marked the step cancelled.
            logger.info("Bỏ lệnh %r của project_id=%s vì đã bị huỷ", command, project_id)
            await message.ack()
            return

        handler = self._handlers.get(command)
        if handler is None:
            # Ack chứ không nack: một lệnh không hiểu được sẽ không tự hiểu được
            # ở lần thử lại, nên nack chỉ tạo vòng lặp vô tận qua DLQ.
            logger.warning("Bỏ qua lệnh không rõ %r cho rendering.commands", command)
            await message.ack()
            return

        try:
            if saga_free:
                await handler(message)
            else:
                with REGISTRY.command(project_id, command_ts):
                    await handler(message)
        except Exception:
            # Lưới cuối. Handler đã tự lo payload sai (thành event *_failed),
            # nên tới đây chỉ còn lỗi hạ tầng — reject không requeue, và quan trọng
            # nhất là message không bao giờ bị bỏ lửng ở trạng thái unacked.
            logger.exception("Lệnh %r thất bại ngoài dự kiến, chuyển sang DLQ (không tự thử lại)", command)
            # requeue=False: dead-letter thẳng sang *.commands.dlq, nơi
            # Orchestrator đánh dấu bước thất bại để Creator tự bấm thử lại.
            # Requeue sẽ lặp vô hạn (không backoff) tới TTL 24h, chạy lại một
            # lệnh tốn vài phút mà Creator không hề biết.
            await message.reject(requeue=False)
