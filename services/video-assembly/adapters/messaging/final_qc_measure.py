"""measure_final_video: measures the final video of step 20 and reports raw numbers.

The orchestrator relays the command outside any saga. The answer is
`final_video_measured` with the measurements, or `final_video_measure_failed`
with the reason; both carry the measure number so visual-service records the
outcome on the right measurement. No verdict is given here. See ADR-0067.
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
from domain.errors import AssemblyEngineError, MissingArtifactError
from domain.final_qc_measure import FinalVideoMeasurePlan, parse_final_video_measure_plan

logger = logging.getLogger(__name__)

COMMAND = "measure_final_video"
EVENT_MEASURED = "final_video_measured"
EVENT_FAILED = "final_video_measure_failed"


class FinalVideoMeasurer(Protocol):
    """Measures the plan's video and returns its measurements."""

    def measure(self, plan: FinalVideoMeasurePlan) -> dict: ...


class MeasureFinalVideoCommandHandler:
    """Turns one measure_final_video command into its measurements event."""

    def __init__(
        self,
        measurer: FinalVideoMeasurer,
        pool: asyncpg.Pool,
        inbox: InboxRepository,
        outbox: OutboxRepository,
    ) -> None:
        self._measurer = measurer
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox

    async def handle(self, message) -> None:
        """Measures once per message id and records the answer event in the same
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

        measure_no = payload.get("measure_no")
        if isinstance(measure_no, bool) or not isinstance(measure_no, int) or measure_no < 1:
            # Nothing to report the failure against: the measurement is unknown.
            logger.warning("%s without measure_no for project_id=%s, dropping", COMMAND, project_id)
            await message.ack()
            return

        try:
            plan = parse_final_video_measure_plan(payload, project_id)
            measurements = await asyncio.to_thread(self._measurer.measure, plan)
        except (MissingArtifactError, AssemblyEngineError) as exc:
            logger.warning("final video measure %s of project_id=%s failed: %s", measure_no, project_id, exc)
            out = {"event_type": EVENT_FAILED, "measure_no": measure_no, "error_message": str(exc)}
        else:
            out = {"event_type": EVENT_MEASURED, "measure_no": measure_no, "measurements": measurements}

        async with self._pool.acquire() as conn, conn.transaction():
            await self._outbox.enqueue(
                conn,
                aggregate_id=project_id,
                event_type=out["event_type"],
                envelope=build_envelope(saga_id, project_id, out),
            )
            await self._inbox.mark_processed(conn, message_id)
        await message.ack()
