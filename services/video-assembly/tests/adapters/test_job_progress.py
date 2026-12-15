"""JobProgress: how a multi-pass ffmpeg job's percent reaches its callback."""

from __future__ import annotations

from adapters.assembly.ffmpeg_progress import JobProgress


def test_the_percent_reaches_the_callback_once_per_value_and_never_moves_back():
    sent = []
    progress = JobProgress(lambda phase, percent: sent.append((phase, percent)), "test job")

    for phase, percent in [("a", 0), ("a", 0), ("a", 7), ("b", 5), ("b", 30)]:
        progress(phase, percent)

    assert sent == [("a", 0), ("a", 7), ("b", 30)], "repeats and backward steps are not sent"


def test_a_pass_position_maps_onto_its_band_of_the_percent():
    sent = []
    progress = JobProgress(lambda phase, percent: sent.append((phase, percent)), "test job")
    reader = progress.position_reader("master", 40, 60, total_seconds=10.0)

    for line in ["frame=12\n", "out_time_us=2500000\n", "out_time_ms=5000000\n", "out_time=00:00:05\n"]:
        reader(line)
    reader("out_time_us=N/A\n")
    reader("out_time_us=99000000\n")

    assert sent == [("master", 45), ("master", 50), ("master", 60)], (
        "only position keys count, and a position past the end stops at the band's end"
    )


def test_a_failing_callback_is_swallowed_and_without_one_nothing_listens():
    def broken(phase, percent):
        raise RuntimeError("progress stream is down")

    JobProgress(broken, "test job")("a", 1)

    assert JobProgress(broken, "test job").active
    assert not JobProgress(None, "test job").active
