"""export_package: writes the delivery package of step 21 from visual-service's plan.

The orchestrator relays the command outside any saga. The answer is
`package_exported` with every written file, its hash and size, the
checksums file, the zip, the thumbnail and the hash of the QC'd master, or
`package_export_failed` with the reason; both carry the export number so
visual-service records the outcome on the right export. See ADR-0068.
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
from domain.delivery_package import DeliveryExportPlan, parse_delivery_export_plan
from domain.errors import AssemblyEngineError, MissingArtifactError

logger = logging.getLogger(__name__)

COMMAND = "export_package"
EVENT_EXPORTED = "package_exported"
EVENT_FAILED = "package_export_failed"


class DeliveryPackager(Protocol):
    """Writes the plan's package folder and returns what was written."""

    def export(self, plan: DeliveryExportPlan) -> dict: ...


class ExportPackageCommandHandler:
    """Turns one export_package command into the package and its answer event."""

    def __init__(
        self,
        packager: DeliveryPackager,
        pool: asyncpg.Pool,
        inbox: InboxRepository,
        outbox: OutboxRepository,
    ) -> None:
        self._packager = packager
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox

    async def handle(self, message) -> None:
        """Exports once per message id and records the answer event in the same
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

        export_no = payload.get("export_no")
        if isinstance(export_no, bool) or not isinstance(export_no, int) or export_no < 1:
            # Nothing to report the failure against: the export is unknown.
            logger.warning("%s without export_no for project_id=%s, dropping", COMMAND, project_id)
            await message.ack()
            return

        try:
            plan = parse_delivery_export_plan(payload, project_id)
            result = await asyncio.to_thread(self._packager.export, plan)
        except (MissingArtifactError, AssemblyEngineError) as exc:
            logger.warning("delivery export %s of project_id=%s failed: %s", export_no, project_id, exc)
            out = {"event_type": EVENT_FAILED, "export_no": export_no, "error_message": str(exc)}
        else:
            out = {"event_type": EVENT_EXPORTED, "export_no": export_no, **result}

        async with self._pool.acquire() as conn, conn.transaction():
            await self._outbox.enqueue(
                conn,
                aggregate_id=project_id,
                event_type=out["event_type"],
                envelope=build_envelope(saga_id, project_id, out),
            )
            await self._inbox.mark_processed(conn, message_id)
        await message.ack()
