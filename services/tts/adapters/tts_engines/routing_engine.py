"""RoutingTTSEngine — picks the engine a voice belongs to, falls back when that
engine cannot deliver, and meters what it sends. See ADR-0023, ADR-0024 and
ADR-0069.

This sits behind TTSEnginePort like any other engine, so the use case stays
unaware that there is more than one. Keeping the routing here rather than in
the application layer lets engines be added or swapped without touching
business logic.

Edge is the only engine that is always present: it needs no account, so it is
both the default and the thing every other engine degrades to. A line Edge
refuses is read by the same voice on Azure, when Azure is configured.
"""

from __future__ import annotations

import json
import logging
import os
import threading
from datetime import UTC, datetime

from adapters.tts_engines.voice_registry import (
    AZURE_VOICE_PREFIX,
    ENGINE_AZURE,
    ENGINE_EDGE,
    ENGINE_GOOGLE,
    engine_for,
    fallback_voice_for,
)
from domain.errors import TTSEngineError
from domain.ports import TTSEnginePort

logger = logging.getLogger(__name__)

USAGE_PATH = "/shared/tts_usage.json"

# What each metered engine allows per month before characters start costing
# money. Azure's is a real free tier (F0: 500k neural characters).
# Google has no free tier, so its number is only a "you are spending real
# money" tripwire. Nothing here blocks synthesis.
FREE_TIER_CHARACTERS = {
    ENGINE_AZURE: 500_000,
    ENGINE_GOOGLE: 4_000_000,
}
WARN_AT_FRACTION = 0.8

CREDENTIAL_HINT = {
    ENGINE_AZURE: "AZURE_SPEECH_KEY and AZURE_SPEECH_REGION",
    ENGINE_GOOGLE: "GOOGLE_APPLICATION_CREDENTIALS",
}


class RoutingTTSEngine(TTSEnginePort):
    def __init__(
        self,
        edge: TTSEnginePort,
        metered: dict[str, TTSEnginePort] | None = None,
        usage_path: str = USAGE_PATH,
    ) -> None:
        self._edge = edge
        # Only holds the engines whose credentials are configured; a voice
        # belonging to any other engine resolves to Edge instead.
        self._metered = metered or {}
        self._usage_path = usage_path
        # Lines are read from several threads and share one usage file.
        self._usage_lock = threading.Lock()

    @property
    def available_engines(self) -> set[str]:
        """The engines that can actually synthesize here. Edge is always in the
        set — it needs no account, which is why everything degrades to it. The
        catalogue is filtered by this so the GUI never offers a voice that would
        quietly come back in a different engine's voice."""
        return {ENGINE_EDGE, *self._metered}

    def synthesize(self, text: str, voice_id: str, output_path: str) -> float:
        engine_name = engine_for(voice_id)
        engine = self._metered.get(engine_name)

        if engine is None:
            if engine_name != ENGINE_EDGE:
                fallback = fallback_voice_for(voice_id)
                logger.warning(
                    "%s TTS is not configured; voice %s falls back to %s. "
                    "Set %s to use the voice that was chosen.",
                    engine_name,
                    voice_id,
                    fallback,
                    CREDENTIAL_HINT.get(engine_name, "its credentials"),
                )
                voice_id = fallback
            return self._edge_then_azure(text, voice_id, output_path)

        try:
            duration = engine.synthesize(text, voice_id, output_path)
        except TTSEngineError as exc:
            # A network blip, an expired credential or a spent quota should cost
            # the chosen voice, not the whole render — but never silently
            fallback = fallback_voice_for(voice_id)
            logger.warning(
                "%s TTS failed for %s (%s); falling back to %s.",
                engine_name,
                voice_id,
                exc,
                fallback,
            )
            if engine_name == ENGINE_AZURE:
                return self._edge.synthesize(text, fallback, output_path)
            return self._edge_then_azure(text, fallback, output_path)

        self._record_usage(engine_name, len(text))
        return duration

    def _edge_then_azure(self, text: str, voice_id: str, output_path: str) -> float:
        """Reads with Edge, and with the same voice on Azure if Edge cannot.
        Raises TTSEngineError when neither can."""
        try:
            return self._edge.synthesize(text, voice_id, output_path)
        except TTSEngineError as edge_error:
            azure = self._metered.get(ENGINE_AZURE)
            if azure is None:
                raise
            logger.warning(
                "edge TTS failed for %s (%s); falling back to Azure.", voice_id, edge_error
            )
            try:
                duration = azure.synthesize(text, AZURE_VOICE_PREFIX + voice_id, output_path)
            except TTSEngineError as azure_error:
                raise TTSEngineError(f"Edge: {edge_error}; Azure: {azure_error}") from azure_error

        self._record_usage(ENGINE_AZURE, len(text))
        return duration

    def _record_usage(self, engine_name: str, characters: int) -> None:
        """Tracks characters sent to each metered engine, per month.

        Best-effort by design: a usage file that cannot be written is a
        reporting gap, not a reason to fail a render the Creator is waiting on.
        """
        with self._usage_lock:
            month = datetime.now(UTC).strftime("%Y-%m")
            try:
                usage = {}
                if os.path.isfile(self._usage_path):
                    with open(self._usage_path, encoding="utf-8") as f:
                        usage = json.load(f)
                if not isinstance(usage, dict):
                    usage = {}

                by_engine = usage.get(month)
                if not isinstance(by_engine, dict):
                    by_engine = {}
                total = int(by_engine.get(engine_name, 0)) + characters
                by_engine[engine_name] = total
                usage[month] = by_engine

                os.makedirs(os.path.dirname(self._usage_path), exist_ok=True)
                with open(self._usage_path, "w", encoding="utf-8") as f:
                    json.dump(usage, f)

                allowance = FREE_TIER_CHARACTERS.get(engine_name)
                if allowance and total > allowance * WARN_AT_FRACTION:
                    logger.warning(
                        "%s TTS usage for %s is %d characters, past %d%% of the "
                        "%d free allowance. Further synthesis may be billed.",
                        engine_name,
                        month,
                        total,
                        int(WARN_AT_FRACTION * 100),
                        allowance,
                    )
            except (OSError, ValueError):
                logger.exception("Could not record TTS usage at %s", self._usage_path)
