"""SynthesizeLinesUseCase — reads script lines outside a render saga (ADR-0040).

Unlike a scene batch, every line is answered on its own: a line that cannot be
read carries its reason and the others are still read. A line already read in
the same voice with the same wording is not read again (cache_hit). Several
lines can be read at once, because waiting on the voice service is most of the
time a line takes.
"""

from __future__ import annotations

from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor, as_completed
from contextvars import copy_context
from dataclasses import dataclass

from adapters.storage.artifact_paths import (
    audio_exists,
    compute_line_audio_path,
    compute_line_cache_key,
    ensure_parent_dir,
    is_valid_line_id,
    read_duration_seconds,
)
from adapters.tts_engines.voice_registry import resolve_voice_id
from domain.errors import EmptyTextError, TTSEngineError, UnsupportedLanguageError
from domain.ports import TTSEnginePort

SUPPORTED_LANGUAGES = ("vi", "en")


@dataclass(frozen=True)
class LineSpeechRequest:
    line_id: str
    text: str
    language: str
    voice_id: str | None = None
    # Handed back unchanged so the caller can tell which wording was read.
    ref: str = ""


@dataclass(frozen=True)
class LineSpeechResult:
    line_id: str
    ref: str
    audio_path: str = ""
    duration_seconds: float = 0.0
    cache_key: str = ""
    cache_hit: bool = False
    error: str = ""


class SynthesizeLinesUseCase:
    def __init__(self, engine: TTSEnginePort, concurrency: int = 1) -> None:
        """concurrency is how many lines are read at the same time."""
        self._engine = engine
        self._concurrency = concurrency

    def execute(
        self,
        project_id: str,
        lines: list[LineSpeechRequest],
        should_stop: Callable[[], bool] | None = None,
        on_result: Callable[[LineSpeechResult], None] | None = None,
    ) -> list[LineSpeechResult]:
        """Returns one result per line, in the order the lines were given.

        should_stop, checked before each line, lets the caller abandon the
        rest (the Creator cancelled): the remaining lines come back as errors
        saying so, never as silent successes. on_result is called, always in
        the calling thread, with each line's result as soon as it is known."""

        def read(line: LineSpeechRequest) -> LineSpeechResult:
            if should_stop is not None and should_stop():
                return LineSpeechResult(line.line_id, line.ref, error="cancelled")
            return self._one(project_id, line)

        results: dict[int, LineSpeechResult] = {}

        def finish(index: int, result: LineSpeechResult) -> None:
            results[index] = result
            if on_result is not None:
                on_result(result)

        if self._concurrency <= 1:
            for index, line in enumerate(lines):
                finish(index, read(line))
        else:
            pool = ThreadPoolExecutor(self._concurrency, thread_name_prefix="tts-line")
            try:
                # Each thread gets a copy of the caller's context, which is
                # where should_stop finds the command it is asked about.
                pending = {
                    pool.submit(copy_context().run, read, line): index
                    for index, line in enumerate(lines)
                }
                for future in as_completed(pending):
                    finish(pending[future], future.result())
            finally:
                # After a failure, lines not started yet are dropped.
                pool.shutdown(cancel_futures=True)
        return [results[index] for index in range(len(lines))]

    def _one(self, project_id: str, line: LineSpeechRequest) -> LineSpeechResult:
        fail = lambda why: LineSpeechResult(line.line_id, line.ref, error=why)  # noqa: E731
        if not is_valid_line_id(line.line_id):
            return fail(f"mã câu không hợp lệ: {line.line_id!r}")
        text = line.text.strip()
        try:
            if not text:
                raise EmptyTextError
            if line.language not in SUPPORTED_LANGUAGES:
                raise UnsupportedLanguageError(line.language, list(SUPPORTED_LANGUAGES))
        except EmptyTextError:
            return fail("câu trống")
        except UnsupportedLanguageError as exc:
            return fail(str(exc))

        voice_id = resolve_voice_id(line.voice_id, line.language)
        cache_key = compute_line_cache_key(voice_id, text)
        path = compute_line_audio_path(project_id, line.line_id, cache_key)
        hit = audio_exists(path)
        try:
            if not hit:
                ensure_parent_dir(path)
                self._engine.synthesize(text, voice_id, path)
            duration = read_duration_seconds(path)
        except (TTSEngineError, OSError) as exc:
            return fail(f"không đọc được câu: {exc}")
        return LineSpeechResult(line.line_id, line.ref, path, duration, cache_key, hit)
