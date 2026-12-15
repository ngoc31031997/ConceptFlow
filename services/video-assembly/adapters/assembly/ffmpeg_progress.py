"""Progress of a multi-pass ffmpeg job, for the screen that waits on it.

A job (the picture lock of step 18, the sound mix of step 19) runs several
ffmpeg passes one after the other and reports how far the whole job has got
as a pass name and a whole percent. JobProgress forwards those reports to the
caller's callback at most once per whole percent, never moving back, and
never lets a failing callback fail the job: progress is UX-only.

A pass run with PROGRESS_ARGS writes ffmpeg's -progress key=value lines to
stdout; position_reader turns its encoded position over the pass's length into
the pass's share of the job's percent.
"""

from __future__ import annotations

import logging
from collections.abc import Callable

logger = logging.getLogger(__name__)

# Called with the running pass and the whole job's percent.
ProgressCallback = Callable[[str, int], None]

# ffmpeg options that write -progress lines to stdout instead of the stats line to stderr.
PROGRESS_ARGS = ["-progress", "pipe:1", "-nostats"]

# The percent is held below this until the job has succeeded.
DONE_PERCENT = 100

# -progress keys of the encoded position; out_time_ms is, despite its name, microseconds too.
_POSITION_KEYS = ("out_time_us", "out_time_ms")
_MICROSECONDS = 1_000_000


class JobProgress:
    """Forwards a job's progress to the caller's callback, at most once per whole
    percent, and never lets the callback fail the job."""

    def __init__(self, callback: ProgressCallback | None, job: str) -> None:
        """job names the job in the log line of a failing callback."""
        self._callback = callback
        self._job = job
        self._last = -1

    @property
    def active(self) -> bool:
        """Whether anyone listens: without a callback ffmpeg need not write progress."""
        return self._callback is not None

    def __call__(self, phase: str, percent: int) -> None:
        if self._callback is None or percent <= self._last:
            return
        self._last = percent
        try:
            self._callback(phase, percent)
        except Exception:  # noqa: BLE001 — progress is UX-only, never fail the job
            logger.exception("%s progress callback failed; continuing", self._job)

    def position_reader(
        self, phase: str, start: int, end: int, total_seconds: float
    ) -> Callable[[str], None]:
        """A reader of one pass's ffmpeg -progress lines that maps the encoded
        position over total_seconds onto [start; end] of the job's percent."""
        span = end - start

        def on_line(line: str) -> None:
            key, _, value = line.strip().partition("=")
            if key not in _POSITION_KEYS or not value.isdigit() or total_seconds <= 0:
                return
            done = min(1.0, int(value) / _MICROSECONDS / total_seconds)
            self(phase, start + int(done * span))

        return on_line
