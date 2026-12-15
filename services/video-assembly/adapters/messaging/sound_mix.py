"""mix_audio: mixes and measures the sound mix of step 19 from visual-service's plan.

The orchestrator relays the command outside any saga. The answer is
`audio_mixed` with the four output paths, the mix project folder and the
measurements, or `audio_mix_failed` with the reason; both carry the mix
number so visual-service records the outcome on the right mix. See ADR-0066.

While the mix runs, its percent goes to `progress.fanout` (step "sound_mix",
with the mix number), which api-gateway streams to the screen; progress is
UX-only and never part of the answer.
"""

from __future__ import annotations

import asyncio
import json
import logging
from typing import Protocol

import asyncpg

from adapters.assembly.ffmpeg_progress import ProgressCallback
from adapters.logging.correlation import set_correlation_id
from adapters.messaging.producer import build_envelope
from adapters.messaging.progress import ProgressPublisher
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from domain.errors import AssemblyEngineError, MissingArtifactError
from domain.sound_mix import SoundMixPlan, parse_sound_mix_plan

logger = logging.getLogger(__name__)

COMMAND = "mix_audio"
EVENT_MIXED = "audio_mixed"
EVENT_FAILED = "audio_mix_failed"


class SoundMixer(Protocol):
    """Writes the plan's output folder and returns the mix's measurements,
    calling on_progress (pass name, whole mix's percent) as it goes."""

    def mix(self, plan: SoundMixPlan, on_progress: ProgressCallback | None = None) -> dict: ...


class MixAudioCommandHandler:
    """Turns one mix_audio command into the mix and its answer event."""

    def __init__(
        self,
        mixer: SoundMixer,
        pool: asyncpg.Pool,
        inbox: InboxRepository,
        outbox: OutboxRepository,
        progress: ProgressPublisher | None = None,
    ) -> None:
        self._mixer = mixer
        # Optional: without a publisher the mix sends no progress.
        self._progress = progress
        self._pool = pool
        self._inbox = inbox
        self._outbox = outbox

    async def handle(self, message) -> None:
        """Mixes once per message id and records the answer event in the same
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

        mix_no = payload.get("mix_no")
        if isinstance(mix_no, bool) or not isinstance(mix_no, int) or mix_no < 1:
            # Nothing to report the failure against: the mix is unknown.
            logger.warning("%s without mix_no for project_id=%s, dropping", COMMAND, project_id)
            await message.ack()
            return

        try:
            plan = parse_sound_mix_plan(payload, project_id)
            on_progress = self._on_progress(project_id, mix_no)
            measurements = await asyncio.to_thread(self._mixer.mix, plan, on_progress)
        except (MissingArtifactError, AssemblyEngineError) as exc:
            logger.warning("sound mix %s of project_id=%s failed: %s", mix_no, project_id, exc)
            out = {"event_type": EVENT_FAILED, "mix_no": mix_no, "error_message": str(exc)}
        else:
            out = {
                "event_type": EVENT_MIXED,
                "mix_no": mix_no,
                "final_mix_path": plan.final_mix_path,
                "video_path": plan.video_path,
                "project_path": plan.project_path,
                "voice_stem_path": plan.voice_stem_path,
                "bed_stem_path": plan.bed_stem_path,
                "measurements": measurements,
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

    def _on_progress(self, project_id: str, mix_no: int) -> ProgressCallback | None:
        """The callback that sends one mix's progress, or None without a publisher."""
        if self._progress is None:
            return None
        progress = self._progress

        def send(phase: str, percent: int) -> None:
            progress.publish_sound_mix_progress(project_id, mix_no, phase, percent)

        return send
