"""measure_final_video: the measurer on real small files, the command handler,
the plan checks and the dispatch."""

from __future__ import annotations

import json
import shutil
import subprocess
from datetime import UTC, datetime, timedelta

import pytest

from adapters.messaging.cancellation import REGISTRY, CancelAwareOutbox
from adapters.messaging.consumer import SAGA_INDEPENDENT_COMMANDS, VideoAssemblyCommandDispatcher
from adapters.messaging.final_qc_measure import MeasureFinalVideoCommandHandler
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from adapters.qc.final_video_measure import FfmpegFinalVideoMeasurer
from domain import final_qc_measure
from domain.errors import AssemblyEngineError
from domain.final_qc_measure import BlackDetection, FinalVideoMeasurePlan, parse_final_video_measure_plan
from tests.adapters.fake_postgres import FakePool

PROJECT = "final-qc-p1"
BLACK = {"min_seconds": 0.1, "pixel_threshold": 0.10, "picture_threshold": 0.98}
FPS = 30
HAS_FFMPEG = shutil.which("ffmpeg") is not None and shutil.which("ffprobe") is not None
needs_ffmpeg = pytest.mark.skipif(not HAS_FFMPEG, reason="needs ffmpeg and ffprobe")


@pytest.fixture
def shared(tmp_path, monkeypatch):
    monkeypatch.setattr(final_qc_measure, "SHARED_ROOT", str(tmp_path))
    return tmp_path


def _ffmpeg(*args):
    subprocess.run(["ffmpeg", "-v", "error", "-y", *args], check=True)


def _video(path, with_audio=True, faststart=True):
    """2 s, 1280x720, 30 fps, h264, with 0.5 s of black from 0.75 s to 1.25 s,
    and a 440 Hz tone as aac when with_audio."""
    path.parent.mkdir(parents=True, exist_ok=True)
    args = [
        "-f",
        "lavfi",
        "-i",
        f"color=c=red:s=1280x720:r={FPS}:d=2",
    ]
    if with_audio:
        args += ["-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-c:a", "aac"]
    args += [
        "-vf",
        "drawbox=x=0:y=0:w=iw:h=ih:color=black:t=fill:enable='between(t,0.75,1.25)'",
        "-c:v",
        "libx264",
        "-pix_fmt",
        "yuv420p",
    ]
    if faststart:
        args += ["-movflags", "+faststart"]
    _ffmpeg(*args, str(path))


def _plan(path, black=None):
    return FinalVideoMeasurePlan(1, str(path), BlackDetection(**(black or BLACK)))


# --- the measurer on real files ----------------------------------------------


@needs_ffmpeg
def test_a_real_video_is_measured_in_every_field(tmp_path):
    video = tmp_path / "final.mp4"
    _video(video)

    m = FfmpegFinalVideoMeasurer(timeout_seconds=60).measure(_plan(video))

    assert m["video"]["width"] == 1280 and m["video"]["height"] == 720
    assert m["video"]["frame_rate"] == pytest.approx(30.0)
    assert m["video"]["codec_name"] == "h264" and m["video"]["pix_fmt"] == "yuv420p"
    assert m["video"]["profile"]
    assert m["video"]["duration_seconds"] == pytest.approx(2.0, abs=0.1)
    assert m["video"]["start_time"] == pytest.approx(0.0, abs=0.1)
    assert m["audio"]["codec_name"] == "aac" and m["audio"]["sample_rate"] == 48000
    assert m["audio"]["channels"] == 1
    assert m["audio"]["start_time"] == pytest.approx(0.0, abs=0.1)
    assert m["format"]["has_video"] is True and m["format"]["has_audio"] is True
    assert m["format"]["faststart"] is True
    assert m["format"]["format_name"].startswith("mov")
    assert m["format"]["size_bytes"] == video.stat().st_size and m["format"]["bit_rate"] > 0
    assert m["format"]["duration_seconds"] == pytest.approx(2.0, abs=0.1)
    # 0.5 s at 0.2 amplitude-free sine: just check the numbers exist and are plausible.
    assert -40 < m["loudness"]["integrated_lufs"] < 0
    assert m["loudness"]["true_peak_dbtp"] < 0
    assert m["loudness"]["loudness_range_lu"] >= 0
    assert len(m["black_segments"]) == 1
    segment = m["black_segments"][0]
    one_frame = 1 / FPS
    assert segment["start_seconds"] == pytest.approx(0.75, abs=one_frame)
    assert segment["end_seconds"] == pytest.approx(1.25, abs=one_frame)


@needs_ffmpeg
def test_a_video_without_sound_says_so_and_has_no_loudness(tmp_path):
    video = tmp_path / "silent.mp4"
    _video(video, with_audio=False)

    m = FfmpegFinalVideoMeasurer(timeout_seconds=60).measure(_plan(video))

    assert m["format"]["has_audio"] is False
    assert "audio" not in m and "loudness" not in m
    assert m["video"]["width"] == 1280 and len(m["black_segments"]) == 1


@needs_ffmpeg
def test_a_video_without_black_has_an_empty_black_list(tmp_path):
    video = tmp_path / "clean.mp4"
    _video(video)

    m = FfmpegFinalVideoMeasurer(timeout_seconds=60).measure(
        _plan(video, black={**BLACK, "min_seconds": 2.0})
    )

    assert m["black_segments"] == []


@needs_ffmpeg
def test_moov_after_mdat_is_reported_as_not_faststart(tmp_path):
    video = tmp_path / "slow.mp4"
    _video(video, faststart=False)

    m = FfmpegFinalVideoMeasurer(timeout_seconds=60).measure(_plan(video))

    assert m["format"]["faststart"] is False


@needs_ffmpeg
def test_a_file_ffprobe_cannot_read_is_an_error_not_empty_numbers(tmp_path):
    broken = tmp_path / "broken.mp4"
    broken.write_bytes(b"not a video")

    with pytest.raises(AssemblyEngineError):
        FfmpegFinalVideoMeasurer(timeout_seconds=60).measure(_plan(broken))


# --- the plan --------------------------------------------------------------------


def _video_path(shared):
    path = shared / PROJECT / "sound" / "v1" / "m2" / "video-with-final-audio.mp4"
    path.parent.mkdir(parents=True)
    path.write_bytes(b"mp4")
    return path


def test_a_plan_reads_the_path_and_the_black_thresholds(shared):
    path = _video_path(shared)

    plan = parse_final_video_measure_plan({"measure_no": 3, "video_path": str(path), "black": BLACK}, PROJECT)

    assert plan == FinalVideoMeasurePlan(3, str(path), BlackDetection(0.1, 0.10, 0.98))


@pytest.mark.parametrize(
    "change, fragment",
    [
        ({"measure_no": 0}, "measure_no"),
        ({"video_path": "/etc/passwd"}, "video_path"),
        ({"video_path": "{root}/edit/v1/x.mp4"}, "video_path"),
        ({"video_path": "{root}/sound/../edit/x.mp4"}, "video_path"),
        ({"video_path": "{root}/sound/v1/missing.mp4"}, "không có file"),
        ({"video_path": None}, "video_path"),
        ({"black": None}, "black"),
        ({"black": {**BLACK, "min_seconds": 0}}, "min_seconds"),
        ({"black": {**BLACK, "pixel_threshold": 1.5}}, "pixel_threshold"),
        ({"black": {"min_seconds": 0.1, "pixel_threshold": 0.1}}, "picture_threshold"),
    ],
)
def test_a_plan_that_breaks_a_rule_is_refused_with_the_field_named(shared, change, fragment):
    from domain.errors import MissingArtifactError

    path = _video_path(shared)
    payload = {"measure_no": 1, "video_path": str(path), "black": BLACK}
    root = str(shared / PROJECT)
    payload.update({k: v.format(root=root) if isinstance(v, str) else v for k, v in change.items()})

    with pytest.raises(MissingArtifactError, match=fragment):
        parse_final_video_measure_plan(payload, PROJECT)


# --- the handler ---------------------------------------------------------------------


class _Msg:
    def __init__(self, body: bytes) -> None:
        self.body = body
        self.acked = False
        self.rejected = False

    async def ack(self) -> None:
        self.acked = True

    async def reject(self, requeue: bool = False) -> None:
        self.rejected = True


class _Measurer:
    def __init__(self, measurements=None, error=None):
        self.plans = []
        self._measurements = measurements if measurements is not None else {"format": {"has_audio": True}}
        self._error = error

    def measure(self, plan):
        self.plans.append(plan)
        if self._error:
            raise self._error
        return self._measurements


def _body(path, message_id="m1", timestamp=None, **payload_over):
    payload = {"event_type": "measure_final_video", "measure_no": 4, "video_path": str(path), "black": BLACK}
    payload.update(payload_over)
    envelope = {
        "message_id": message_id,
        "saga_id": "s1",
        "project_id": PROJECT,
        "event_type": "measure_final_video",
        "payload": payload,
    }
    if timestamp:
        envelope["timestamp"] = timestamp
    return json.dumps(envelope).encode()


def _handler(measurer, outbox=None):
    pool = FakePool()
    return MeasureFinalVideoCommandHandler(
        measurer, pool, InboxRepository(pool), outbox or OutboxRepository()
    ), pool


def _event(pool):
    events = list(pool.store.outbox_events.values())
    assert len(events) == 1, f"expected one event, got {events}"
    return events[0]["payload"]["payload"]


@pytest.mark.asyncio
async def test_a_measurement_reports_its_numbers_without_a_verdict(shared):
    measurer = _Measurer()
    handler, pool = _handler(measurer)
    msg = _Msg(_body(_video_path(shared)))

    await handler.handle(msg)

    assert msg.acked and len(measurer.plans) == 1
    assert _event(pool) == {
        "event_type": "final_video_measured",
        "measure_no": 4,
        "measurements": {"format": {"has_audio": True}},
    }


@pytest.mark.asyncio
async def test_a_video_outside_the_sound_folder_is_reported_failed_without_measuring(shared):
    measurer = _Measurer()
    handler, pool = _handler(measurer)
    elsewhere = shared / PROJECT / "edit" / "x.mp4"
    elsewhere.parent.mkdir(parents=True)
    elsewhere.write_bytes(b"mp4")

    await handler.handle(_Msg(_body(elsewhere)))

    event = _event(pool)
    assert event["event_type"] == "final_video_measure_failed" and event["measure_no"] == 4
    assert "video_path" in event["error_message"]
    assert measurer.plans == []


@pytest.mark.asyncio
async def test_a_measurer_failure_is_reported_failed_with_its_reason(shared):
    error = AssemblyEngineError("ffprobe không đọc được x.mp4")
    handler, pool = _handler(_Measurer(error=error))

    await handler.handle(_Msg(_body(_video_path(shared))))

    assert _event(pool) == {
        "event_type": "final_video_measure_failed",
        "measure_no": 4,
        "error_message": str(error),
    }


@pytest.mark.asyncio
async def test_a_command_without_measure_number_is_dropped(shared):
    handler, pool = _handler(_Measurer())
    msg = _Msg(_body(_video_path(shared), measure_no=None))

    await handler.handle(msg)

    assert msg.acked and not pool.store.outbox_events


@pytest.mark.asyncio
async def test_a_duplicate_command_is_measured_once(shared):
    measurer = _Measurer()
    handler, pool = _handler(measurer)
    path = _video_path(shared)

    await handler.handle(_Msg(_body(path)))
    await handler.handle(_Msg(_body(path)))

    assert len(measurer.plans) == 1 and len(pool.store.outbox_events) == 1


class _Unused:
    async def handle(self, message):
        raise AssertionError("assemble_video must not run")


@pytest.mark.asyncio
async def test_the_dispatcher_routes_measure_final_video(shared):
    measurer = _Measurer()
    handler, _ = _handler(measurer)
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), measure_final_video=handler)
    msg = _Msg(_body(_video_path(shared)))

    await dispatcher.handle(msg)

    assert msg.acked and len(measurer.plans) == 1


@pytest.mark.asyncio
async def test_a_saga_cancel_of_the_project_neither_drops_nor_silences_the_measurement(shared):
    assert "measure_final_video" in SAGA_INDEPENDENT_COMMANDS
    now = datetime.now(UTC)
    stamp = (now - timedelta(seconds=5)).isoformat().replace("+00:00", "Z")
    measurer = _Measurer()
    # The real outbox wrapper, which drops events of a cancelled saga command.
    handler, pool = _handler(measurer, outbox=CancelAwareOutbox(OutboxRepository()))
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), measure_final_video=handler)
    REGISTRY.cancel(PROJECT, now)
    try:
        msg = _Msg(_body(_video_path(shared), timestamp=stamp))
        await dispatcher.handle(msg)
    finally:
        REGISTRY._cancelled_at.pop(PROJECT, None)

    assert msg.acked and len(measurer.plans) == 1, "the measurement must run despite the saga cancel"
    assert _event(pool)["event_type"] == "final_video_measured"
