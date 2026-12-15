"""Progress publisher for assemble_video, the picture lock of step 18 and the sound mix of step 19.

Mirrors services/rendering/adapters/messaging/progress.py and
services/tts/adapters/messaging/progress.py: assembly runs one or more
blocking ffmpeg subprocesses in a worker thread (asyncio.to_thread), long
enough that silence between the "assembling_video" status and the final
event reads as a hang.

Published to `progress.fanout` (ADR-0017), fire-and-forget and deliberately
NOT routed through the Outbox — progress is UX-only, never part of the
durable, exactly-once state Outbox/Inbox exist to protect
(messaging-design.md).

Both publish methods are called from a worker thread (the builders run
via asyncio.to_thread), so they schedule the
actual publish onto the event loop with run_coroutine_threadsafe rather than
awaiting directly — there is no running loop in that thread to await on.
"""

from __future__ import annotations

import asyncio
import json
import logging

import aio_pika

logger = logging.getLogger(__name__)

PROGRESS_EXCHANGE = "progress.fanout"
ASSEMBLE_VIDEO_STEP = "assemble_video"
PICTURE_LOCK_STEP = "picture_lock"
SOUND_MIX_STEP = "sound_mix"


class ProgressPublisher:
    def __init__(self, exchange: aio_pika.abc.AbstractExchange, loop: asyncio.AbstractEventLoop) -> None:
        self._exchange = exchange
        self._loop = loop

    def publish_merge_progress(self, project_id: str, percent: int) -> None:
        """One event per whole-percent the encoder advances (ffmpeg -progress),
        so at most ~100 pings per assembly."""
        self._schedule(
            {
                "project_id": project_id,
                "step": ASSEMBLE_VIDEO_STEP,
                "status": "in_progress",
                "merge_percent": percent,
            }
        )

    def publish_picture_lock_progress(self, project_id: str, build_no: int, phase: str, percent: int) -> None:
        """One event per whole-percent a picture lock build of step 18 advances.

        `phase` names the ffmpeg pass that runs ("voice" lays the narration
        track, "video" encodes the picture with it); `render_percent` is the
        whole build's 0-100. `build_no` lets the screen tell this build from
        an older one still finishing after a cancel."""
        self._schedule(
            {
                "project_id": project_id,
                "step": PICTURE_LOCK_STEP,
                "status": "in_progress",
                "build_no": build_no,
                "phase": phase,
                "render_percent": percent,
            }
        )

    def publish_sound_mix_progress(self, project_id: str, mix_no: int, phase: str, percent: int) -> None:
        """One event per whole-percent a sound mix of step 19 advances.

        `phase` names the pass that runs ("stems", "loudness", "master",
        "video", "measure"); `render_percent` is the whole mix's 0-100.
        `mix_no` lets the screen tell this mix from an older one still
        finishing after a cancel."""
        self._schedule(
            {
                "project_id": project_id,
                "step": SOUND_MIX_STEP,
                "status": "in_progress",
                "mix_no": mix_no,
                "phase": phase,
                "render_percent": percent,
            }
        )

    def _schedule(self, message: dict) -> None:
        async def _publish() -> None:
            try:
                await self._exchange.publish(
                    aio_pika.Message(json.dumps(message).encode()), routing_key=""
                )
            except Exception:  # noqa: BLE001 — progress is UX-only, never fail real work
                logger.exception("Could not publish progress for %s", message.get("project_id"))

        try:
            asyncio.run_coroutine_threadsafe(_publish(), self._loop)
        except Exception:  # noqa: BLE001 — same posture: never let progress break the caller
            logger.exception("Could not schedule progress publish for %s", message.get("project_id"))
