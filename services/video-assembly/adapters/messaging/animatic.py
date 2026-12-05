"""assemble_animatic: builds the animatic of step 14 from visual-service's plan.

The orchestrator relays the command outside any saga. The answer is
`animatic_assembled` with the two files and the video's length, or
`animatic_assembly_failed` with the reason; both carry the build number so
visual-service records the outcome on the right build. See ADR-0061.
"""

from __future__ import annotations

import asyncio
import json
import logging
from typing import Protocol

import asyncpg

from adapters.logging.correlation import set_correlation_id
from adapters.messaging.producer import build_envelope
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from domain.animatic import AnimaticPlan, parse_animatic_plan
from domain.errors import AssemblyEngineError, MissingArtifactError

logger = logging.getLogger(__name__)

EVENT_ASSEMBLED = "animatic_assembled"
EVENT_FAILED = "animatic_assembly_failed"


class AnimaticBuilder(Protocol):
    """Builds the plan's two files and returns the video's length in seconds."""

    def build(self, plan: AnimaticPlan) -> float: ...


class AssembleAnimaticCommandHandler:
    """Turns one assemble_animatic command into the build and its answer event."""

    def __init__(
        self,
        builder: AnimaticBuilder,
        pool: asyncpg.Pool,
        inbox: InboxRepository,
        outbox: OutboxRepository,
    ) -> None:
        self._builder = builder
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox

    async def handle(self, message) -> None:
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
            logger.warning("assemble_animatic without build_no for project_id=%s, dropping", project_id)
            await message.ack()
            return

        try:
            plan = parse_animatic_plan(payload, project_id)
            duration = await asyncio.to_thread(self._builder.build, plan)
        except (MissingArtifactError, AssemblyEngineError) as exc:
            logger.warning("animatic build %s of project_id=%s failed: %s", build_no, project_id, exc)
            out = {"event_type": EVENT_FAILED, "build_no": build_no, "error_message": str(exc)}
        else:
            out = {
                "event_type": EVENT_ASSEMBLED,
                "build_no": build_no,
                "video_path": plan.video_path,
                "voice_path": plan.voice_path,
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
