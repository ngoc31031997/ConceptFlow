"""assemble_picture_lock: builds the picture lock of step 18 from visual-service's plan.

The orchestrator relays the command outside any saga. The answer is
`picture_lock_assembled` with the three outputs and the video's length, or
`picture_lock_assembly_failed` with the reason; both carry the build number so
visual-service records the outcome on the right build. See ADR-0065.

While the build runs, its percent goes to `progress.fanout` (step
"picture_lock", with the build number), which api-gateway streams to the
screen; progress is UX-only and never part of the answer.
"""

from __future__ import annotations

import asyncio
import json
import logging
from collections.abc import Callable
from typing import Protocol

import asyncpg

from adapters.logging.correlation import set_correlation_id
from adapters.messaging.producer import build_envelope
from adapters.messaging.progress import ProgressPublisher
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from domain.errors import AssemblyEngineError, MissingArtifactError
from domain.picture_lock import PictureLockPlan, parse_picture_lock_plan

logger = logging.getLogger(__name__)

# Called with the running pass and the whole build's percent.
ProgressCallback = Callable[[str, int], None]

COMMAND = "assemble_picture_lock"
EVENT_ASSEMBLED = "picture_lock_assembled"
EVENT_FAILED = "picture_lock_assembly_failed"


class PictureLockBuilder(Protocol):
    """Builds the plan's output folder and returns the video's length in seconds,
    calling on_progress (pass name, whole build's percent) as it goes."""

    def build(self, plan: PictureLockPlan, on_progress: ProgressCallback | None = None) -> float: ...


class AssemblePictureLockCommandHandler:
    """Turns one assemble_picture_lock command into the build and its answer event."""

    def __init__(
        self,
        builder: PictureLockBuilder,
        pool: asyncpg.Pool,
        inbox: InboxRepository,
        outbox: OutboxRepository,
        progress: ProgressPublisher | None = None,
    ) -> None:
        self._builder = builder
        # Optional: without a publisher the build sends no progress.
        self._progress = progress
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox

    async def handle(self, message) -> None:
        """Builds once per message id and records the answer event in the same
        transaction that marks the message processed."""
        envelope = json.loads(message.body)
        message_id = envelope["message_id"]
        saga_id = envelope["saga_id"]
        project_id = envelope["project_id"]
        payload = envelope.get("payload") or {}
        set_correlation_id(saga_id)

        if await self._inbox.has_processed(message_id):
            await message.ack()
            return

        build_no = payload.get("build_no")
        if isinstance(build_no, bool) or not isinstance(build_no, int) or build_no < 1:
            # Nothing to report the failure against: the build is unknown.
            logger.warning("%s without build_no for project_id=%s, dropping", COMMAND, project_id)
            await message.ack()
            return

        try:
            plan = parse_picture_lock_plan(payload, project_id)
            on_progress = self._on_progress(project_id, build_no)
            duration = await asyncio.to_thread(self._builder.build, plan, on_progress)
        except (MissingArtifactError, AssemblyEngineError) as exc:
            logger.warning("picture lock build %s of project_id=%s failed: %s", build_no, project_id, exc)
            out = {"event_type": EVENT_FAILED, "build_no": build_no, "error_message": str(exc)}
        else:
            out = {
                "event_type": EVENT_ASSEMBLED,
                "build_no": build_no,
                "video_path": plan.video_path,
                "voice_path": plan.voice_path,
                "project_path": plan.project_path,
                "duration_seconds": round(duration, 3),
            }

        async with self._pool.acquire() as conn, conn.transaction():
            await self._outbox.enqueue(
                conn,
                aggregate_id=project_id,
                event_type=out["event_type"],
                envelope=build_envelope(saga_id, project_id, out),
            )
            await self._inbox.mark_processed(conn, message_id)
        await message.ack()

    def _on_progress(self, project_id: str, build_no: int) -> ProgressCallback | None:
        """The callback that sends one build's progress, or None without a publisher."""
        if self._progress is None:
            return None
        progress = self._progress

        def send(phase: str, percent: int) -> None:
            progress.publish_picture_lock_progress(project_id, build_no, phase, percent)

        return send
