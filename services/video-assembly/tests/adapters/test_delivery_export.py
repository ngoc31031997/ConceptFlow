"""export_package: the packager on real small files, the command handler, its
answer events, its dispatch and the purge of delivery/."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import zipfile
from datetime import UTC, datetime, timedelta

import pytest

from adapters.assembly import delivery_package as packager_module
from adapters.assembly.delivery_package import FfmpegDeliveryPackager, sha256_file
from adapters.messaging.cancellation import REGISTRY, CancelAwareOutbox
from adapters.messaging.consumer import SAGA_INDEPENDENT_COMMANDS, VideoAssemblyCommandDispatcher
from adapters.messaging.delivery_export import ExportPackageCommandHandler
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.outbox import OutboxRepository
from adapters.storage import artifact_paths
from domain import delivery_package
from domain.delivery_package import parse_delivery_export_plan
from domain.errors import AssemblyEngineError, MissingArtifactError
from tests.adapters.fake_postgres import FakePool

PROJECT = "delivery-p1"
HAS_FFMPEG = shutil.which("ffmpeg") is not None and shutil.which("ffprobe") is not None
needs_ffmpeg = pytest.mark.skipif(not HAS_FFMPEG, reason="needs ffmpeg and ffprobe")
SRT = "1\n00:00:00,500 --> 00:00:01,500\nXin chào thế giới\n"
DESCRIPTION = "# Hố đen\n\nVì sao ánh sáng không thoát ra?\n"
PLENTY = 10**15


def _ffmpeg(*args):
    subprocess.run(["ffmpeg", "-v", "error", "-y", *args], check=True)


def _probe(path) -> dict:
    out = subprocess.run(
        ["ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json", str(path)],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    return json.loads(out)


@pytest.fixture
def shared(tmp_path, monkeypatch):
    """A project with a 2 s 1280x720 30 fps h264+aac master (the QC'd video),
    a wav, a shot render and a 4000x3000 upload, under a temporary /shared."""
    if not HAS_FFMPEG:
        pytest.skip("needs ffmpeg and ffprobe")
    monkeypatch.setattr(delivery_package, "SHARED_ROOT", str(tmp_path))
    project = tmp_path / PROJECT
    mix = project / "sound" / "v1" / "m2"
    mix.mkdir(parents=True)
    _ffmpeg(
        "-f",
        "lavfi",
        "-i",
        "testsrc2=s=1280x720:r=30:d=2",
        "-f",
        "lavfi",
        "-i",
        "sine=frequency=440:sample_rate=48000:duration=2",
        "-c:v",
        "libx264",
        "-pix_fmt",
        "yuv420p",
        "-c:a",
        "aac",
        "-shortest",
        str(mix / "video-with-final-audio.mp4"),
    )
    _ffmpeg(
        "-f", "lavfi", "-i", "sine=frequency=220:sample_rate=48000:duration=1", str(mix / "final-mix.wav")
    )
    shots = project / "animation" / "v1" / "shots"
    shots.mkdir(parents=True)
    shutil.copyfile(mix / "video-with-final-audio.mp4", shots / "SH-001_v2.mp4")
    upload = project / "thumbnail"
    upload.mkdir()
    _ffmpeg("-f", "lavfi", "-i", "testsrc2=s=4000x3000:d=1", "-frames:v", "1", str(upload / "thumbnail.png"))
    library = tmp_path / "audio-library" / "AUDLIB-0001"
    library.mkdir(parents=True)
    shutil.copyfile(mix / "final-mix.wav", library / "source.wav")
    return tmp_path


def _payload(shared, export_no=3, zip_on=True, thumbnail=None, **over):
    project = f"{shared}/{PROJECT}"
    payload = {
        "event_type": "export_package",
        "export_no": export_no,
        "output": {
            "dir": f"{project}/delivery/v1/e{export_no}",
            "zip_name": f"{PROJECT}-delivery-v1.zip",
            "zip": zip_on,
        },
        "master": {"from": f"{project}/sound/v1/m2/video-with-final-audio.mp4", "to": "final-video.mp4"},
        "thumbnail": thumbnail
        or {
            "kind": "frame",
            "at_seconds": 0.5,
            "width": 1280,
            "height": 720,
            "max_bytes": 2097152,
            "to_dir": "publishing",
        },
        "copies": [
            {
                "from": f"{project}/animation/v1/shots/SH-001_v2.mp4",
                "to": "archive/edit-project/shots/SH-001_v2.mp4",
            },
            {"from": f"{project}/sound/v1/m2/final-mix.wav", "to": "archive/audio/final-mix.wav"},
            {
                "from": f"{shared}/audio-library/AUDLIB-0001/source.wav",
                "to": "archive/audio/library/AUDLIB-0001.wav",
            },
        ],
        "texts": [
            {"to": "subtitles/vi-VN.srt", "content": SRT},
            {"to": "publishing/video-description.md", "content": DESCRIPTION},
            {"to": "archive/audio/licenses.json", "content": "[]"},
        ],
    }
    payload.update(over)
    return payload


def _export(shared, packager=None, **kw):
    plan = parse_delivery_export_plan(_payload(shared, **kw), PROJECT)
    return plan, (packager or FfmpegDeliveryPackager(free_bytes=lambda _p: PLENTY)).export(plan)


def _rel(result, path):
    return os.path.relpath(path, result["dir"])


@needs_ffmpeg
def test_a_package_holds_the_qc_bytes_a_playable_master_and_verifiable_checksums(shared):
    plan, result = _export(shared)
    out = plan.output_dir
    master_src = plan.master.source

    assert result["dir"] == out and os.path.isdir(out)
    assert not os.path.exists(plan.temp_dir)
    # The master is the QC'd file itself: same bytes, and on one volume the same inode.
    assert result["source_sha256"] == sha256_file(master_src) == sha256_file(f"{out}/final-video.mp4")
    assert os.stat(f"{out}/final-video.mp4").st_ino == os.stat(master_src).st_ino
    probe = _probe(f"{out}/final-video.mp4")
    video = next(s for s in probe["streams"] if s["codec_type"] == "video")
    audio = next(s for s in probe["streams"] if s["codec_type"] == "audio")
    assert (video["codec_name"], video["width"], video["height"], video["r_frame_rate"]) == (
        "h264",
        1280,
        720,
        "30/1",
    )
    assert (audio["codec_name"], audio["sample_rate"]) == ("aac", "48000")
    assert float(probe["format"]["duration"]) == pytest.approx(2.0, abs=0.1)
    # The texts are written verbatim.
    with open(f"{out}/subtitles/vi-VN.srt", encoding="utf-8") as f:
        assert f.read() == SRT
    with open(f"{out}/publishing/video-description.md", encoding="utf-8") as f:
        assert f.read() == DESCRIPTION
    # sha256sum -c accepts the checksums file (shasum -a 256 -c on macOS).
    checker = ["sha256sum", "-c"] if shutil.which("sha256sum") else ["shasum", "-a", "256", "-c"]
    run = subprocess.run([*checker, "checksums.sha256"], cwd=out, capture_output=True, text=True)
    assert run.returncode == 0, run.stdout + run.stderr
    with open(f"{out}/checksums.sha256", encoding="utf-8") as f:
        listed = [line.split("  ", 1)[1] for line in f.read().splitlines()]
    assert listed == sorted(listed)
    assert set(listed) == {_rel(result, f["path"]) for f in result["files"]} - {"checksums.sha256"}
    # Every reported hash and size is the file's own.
    for item in result["files"]:
        assert (
            sha256_file(item["path"]) == item["sha256"]
            and os.path.getsize(item["path"]) == item["size_bytes"]
        )
    assert result["checksums_path"] == f"{out}/checksums.sha256"
    assert result["verified"] is True


@needs_ffmpeg
def test_the_zip_is_stored_and_holds_every_file_of_the_package(shared):
    _, result = _export(shared)
    zipped = result["zip"]

    assert zipped["path"] == f"{result['dir']}/{PROJECT}-delivery-v1.zip"
    assert sha256_file(zipped["path"]) == zipped["sha256"]
    assert os.path.getsize(zipped["path"]) == zipped["size_bytes"]
    with zipfile.ZipFile(zipped["path"]) as archive:
        assert archive.testzip() is None
        assert sorted(archive.namelist()) == sorted(_rel(result, f["path"]) for f in result["files"])
        assert {info.compress_type for info in archive.infolist()} == {zipfile.ZIP_STORED}
        with archive.open("final-video.mp4") as f:
            assert f.read() == open(f"{result['dir']}/final-video.mp4", "rb").read()
    assert _rel(result, zipped["path"]) not in {_rel(result, f["path"]) for f in result["files"]}


@needs_ffmpeg
def test_without_zip_no_zip_is_written(shared):
    _, result = _export(shared, zip_on=False)

    assert result["zip"] is None
    assert not [n for n in os.listdir(result["dir"]) if n.endswith(".zip")]


@needs_ffmpeg
def test_a_frame_thumbnail_is_a_1280x720_png_of_the_master(shared):
    _, result = _export(shared)
    thumb = result["thumbnail"]

    assert thumb["path"] == f"{result['dir']}/publishing/thumbnail.png"
    assert (thumb["width"], thumb["height"], thumb["format"]) == (1280, 720, "png")
    stream = _probe(thumb["path"])["streams"][0]
    assert (stream["codec_name"], stream["width"], stream["height"]) == ("png", 1280, 720)
    assert os.path.getsize(thumb["path"]) == thumb["size_bytes"]


@needs_ffmpeg
def test_an_uploaded_4000x3000_image_is_cropped_to_1280x720(shared):
    thumb = {
        "kind": "upload",
        "from": f"{shared}/{PROJECT}/thumbnail/thumbnail.png",
        "width": 1280,
        "height": 720,
        "max_bytes": 2097152,
        "to_dir": "publishing",
    }
    _, result = _export(shared, thumbnail=thumb)

    stream = _probe(result["thumbnail"]["path"])["streams"][0]
    assert (stream["width"], stream["height"]) == (1280, 720)


@needs_ffmpeg
def test_a_png_over_the_limit_becomes_a_jpeg(shared):
    png_size = os.path.getsize(_export(shared, export_no=7)[1]["thumbnail"]["path"])
    thumb = {
        "kind": "frame",
        "at_seconds": 0.5,
        "width": 1280,
        "height": 720,
        "max_bytes": png_size - 1,
        "to_dir": "publishing",
    }
    _, result = _export(shared, thumbnail=thumb)

    assert result["thumbnail"]["format"] == "jpeg"
    assert result["thumbnail"]["path"].endswith("publishing/thumbnail.jpg")
    assert _probe(result["thumbnail"]["path"])["streams"][0]["codec_name"] == "mjpeg"
    assert not os.path.exists(f"{result['dir']}/publishing/thumbnail.png")
    assert result["thumbnail"]["size_bytes"] <= png_size - 1


@needs_ffmpeg
def test_a_jpeg_still_over_the_limit_fails_and_leaves_nothing(shared):
    thumb = {
        "kind": "frame",
        "at_seconds": 0.5,
        "width": 1280,
        "height": 720,
        "max_bytes": 100,
        "to_dir": "publishing",
    }
    plan = parse_delivery_export_plan(_payload(shared, thumbnail=thumb), PROJECT)

    with pytest.raises(AssemblyEngineError, match="vẫn lớn hơn giới hạn"):
        FfmpegDeliveryPackager(free_bytes=lambda _p: PLENTY).export(plan)
    assert not os.path.exists(plan.output_dir) and not os.path.exists(plan.temp_dir)


@needs_ffmpeg
def test_a_frame_past_the_end_of_the_master_is_refused(shared):
    thumb = {
        "kind": "frame",
        "at_seconds": 5.0,
        "width": 1280,
        "height": 720,
        "max_bytes": 2097152,
        "to_dir": "publishing",
    }
    plan = parse_delivery_export_plan(_payload(shared, thumbnail=thumb), PROJECT)

    with pytest.raises(MissingArtifactError, match="nằm ngoài video"):
        FfmpegDeliveryPackager(free_bytes=lambda _p: PLENTY).export(plan)
    assert not os.path.exists(plan.temp_dir)


@needs_ffmpeg
def test_too_little_disk_fails_before_writing_anything(shared):
    plan = parse_delivery_export_plan(_payload(shared), PROJECT)

    with pytest.raises(AssemblyEngineError, match="Không đủ dung lượng: cần .*, còn 1,0 KB."):
        FfmpegDeliveryPackager(free_bytes=lambda _p: 1024).export(plan)
    assert not os.path.exists(f"{shared}/{PROJECT}/delivery")


@needs_ffmpeg
def test_a_copy_is_made_when_the_volume_refuses_a_hard_link(shared, monkeypatch):
    def refuse(_src, _dst):
        raise OSError(18, "Invalid cross-device link")

    monkeypatch.setattr(packager_module.os, "link", refuse)
    plan, result = _export(shared)

    master = f"{result['dir']}/final-video.mp4"
    assert os.stat(master).st_ino != os.stat(plan.master.source).st_ino
    assert sha256_file(master) == result["source_sha256"]


@needs_ffmpeg
def test_a_master_that_does_not_hash_like_its_source_is_refused(shared, monkeypatch):
    def corrupt(src, dst):
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        with open(src, "rb") as f, open(dst, "wb") as g:
            g.write(f.read() + b"x")
        return False

    monkeypatch.setattr(packager_module, "place_file", corrupt)
    plan = parse_delivery_export_plan(_payload(shared), PROJECT)

    with pytest.raises(AssemblyEngineError, match="khác byte với video đã qua QC"):
        FfmpegDeliveryPackager(free_bytes=lambda _p: PLENTY).export(plan)
    assert not os.path.exists(plan.output_dir) and not os.path.exists(plan.temp_dir)


@needs_ffmpeg
def test_a_leftover_temp_folder_of_the_same_export_is_replaced(shared):
    plan = parse_delivery_export_plan(_payload(shared), PROJECT)
    os.makedirs(f"{plan.temp_dir}/stale")
    open(f"{plan.temp_dir}/stale/junk.bin", "wb").close()

    result = FfmpegDeliveryPackager(free_bytes=lambda _p: PLENTY).export(plan)

    assert not os.path.exists(f"{result['dir']}/stale")
    assert not os.path.exists(plan.temp_dir)


# --- command handler ------------------------------------------------------


class _Msg:
    def __init__(self, body: bytes) -> None:
        self.body = body
        self.acked = False
        self.rejected = False

    async def ack(self) -> None:
        self.acked = True

    async def reject(self, requeue: bool = False) -> None:
        self.rejected = True


def _body(shared, message_id="m1", timestamp=None, **payload_over):
    envelope = {
        "message_id": message_id,
        "saga_id": "s1",
        "project_id": PROJECT,
        "event_type": "export_package",
        "payload": _payload(shared, **payload_over),
    }
    if timestamp:
        envelope["timestamp"] = timestamp
    return json.dumps(envelope).encode()


def _handler(outbox=None, packager=None):
    pool = FakePool()
    packager = packager or FfmpegDeliveryPackager(free_bytes=lambda _p: PLENTY)
    return ExportPackageCommandHandler(
        packager, pool, InboxRepository(pool), outbox or OutboxRepository()
    ), pool


def _event(pool):
    events = list(pool.store.outbox_events.values())
    assert len(events) == 1, f"expected one event, got {events}"
    return events[0]["payload"]["payload"]


@needs_ffmpeg
async def test_an_export_reports_package_exported_with_every_file(shared):
    handler, pool = _handler()
    msg = _Msg(_body(shared))

    await handler.handle(msg)

    event = _event(pool)
    out = f"{shared}/{PROJECT}/delivery/v1/e3"
    assert msg.acked
    assert set(event) == {
        "event_type",
        "export_no",
        "dir",
        "files",
        "checksums_path",
        "zip",
        "thumbnail",
        "source_sha256",
        "verified",
    }
    assert event["event_type"] == "package_exported" and event["export_no"] == 3 and event["dir"] == out
    assert {f["path"] for f in event["files"]} >= {f"{out}/final-video.mp4", f"{out}/checksums.sha256"}
    assert all(set(f) == {"path", "sha256", "size_bytes"} for f in event["files"])
    assert set(event["zip"]) == {"path", "sha256", "size_bytes"}
    assert set(event["thumbnail"]) == {"path", "width", "height", "format", "size_bytes"}
    assert event["verified"] is True


@needs_ffmpeg
async def test_a_bad_plan_is_reported_failed_with_its_reason(shared):
    handler, pool = _handler()

    await handler.handle(_Msg(_body(shared, master={"from": "/etc/passwd", "to": "final-video.mp4"})))

    event = _event(pool)
    assert event["event_type"] == "package_export_failed" and event["export_no"] == 3
    assert "master.from" in event["error_message"]
    assert not os.path.exists(f"{shared}/{PROJECT}/delivery")


@needs_ffmpeg
async def test_an_existing_export_folder_is_reported_failed_not_overwritten(shared):
    out = shared / PROJECT / "delivery" / "v1" / "e3"
    out.mkdir(parents=True)
    (out / "keep.txt").write_text("old")
    handler, pool = _handler()

    await handler.handle(_Msg(_body(shared)))

    event = _event(pool)
    assert event["event_type"] == "package_export_failed" and "đã tồn tại" in event["error_message"]
    assert os.listdir(out) == ["keep.txt"]


@needs_ffmpeg
async def test_too_little_disk_is_reported_failed(shared):
    handler, pool = _handler(packager=FfmpegDeliveryPackager(free_bytes=lambda _p: 0))

    await handler.handle(_Msg(_body(shared)))

    event = _event(pool)
    assert event == {
        "event_type": "package_export_failed",
        "export_no": 3,
        "error_message": event["error_message"],
    }
    assert event["error_message"].startswith("Không đủ dung lượng: cần ")


@needs_ffmpeg
async def test_a_command_without_export_number_is_dropped(shared):
    handler, pool = _handler()
    msg = _Msg(_body(shared, export_no=None))

    await handler.handle(msg)

    assert msg.acked and not pool.store.outbox_events


@needs_ffmpeg
async def test_a_duplicate_command_is_exported_once(shared):
    handler, pool = _handler()

    await handler.handle(_Msg(_body(shared)))
    await handler.handle(_Msg(_body(shared)))

    assert len(pool.store.outbox_events) == 1


class _Unused:
    async def handle(self, message):
        raise AssertionError("assemble_video must not run")


@needs_ffmpeg
async def test_the_dispatcher_routes_export_package(shared):
    handler, pool = _handler()
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), export_package=handler)
    msg = _Msg(_body(shared))

    await dispatcher.handle(msg)

    assert msg.acked and _event(pool)["event_type"] == "package_exported"


@needs_ffmpeg
async def test_a_saga_cancel_of_the_project_neither_drops_nor_silences_a_failing_export(shared):
    assert "export_package" in SAGA_INDEPENDENT_COMMANDS
    now = datetime.now(UTC)
    stamp = (now - timedelta(seconds=5)).isoformat().replace("+00:00", "Z")
    # The real outbox wrapper, which drops events of a cancelled saga command.
    handler, pool = _handler(outbox=CancelAwareOutbox(OutboxRepository()))
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), export_package=handler)
    REGISTRY.cancel(PROJECT, now)
    try:
        msg = _Msg(_body(shared, timestamp=stamp, master={"from": "/etc/passwd", "to": "final-video.mp4"}))
        await dispatcher.handle(msg)
    finally:
        REGISTRY._cancelled_at.pop(PROJECT, None)

    assert msg.acked
    assert _event(pool)["event_type"] == "package_export_failed", "the failure must reach visual-service"


@needs_ffmpeg
async def test_a_saga_cancel_of_the_project_does_not_stop_a_good_export(shared):
    now = datetime.now(UTC)
    stamp = (now - timedelta(seconds=5)).isoformat().replace("+00:00", "Z")
    handler, pool = _handler(outbox=CancelAwareOutbox(OutboxRepository()))
    dispatcher = VideoAssemblyCommandDispatcher(_Unused(), export_package=handler)
    REGISTRY.cancel(PROJECT, now)
    try:
        await dispatcher.handle(_Msg(_body(shared, timestamp=stamp)))
    finally:
        REGISTRY._cancelled_at.pop(PROJECT, None)

    assert _event(pool)["event_type"] == "package_exported"


# --- purge ----------------------------------------------------------------


def test_purge_removes_every_delivery_export_and_unfinished_folder(tmp_path, monkeypatch):
    monkeypatch.setattr(artifact_paths, "SHARED_VOLUME_ROOT", str(tmp_path))
    export = tmp_path / "p" / "delivery" / "v1" / "e3"
    (export / "publishing").mkdir(parents=True)
    (export / "final-video.mp4").write_bytes(b"x")
    (export / "publishing" / "thumbnail.png").write_bytes(b"x")
    unfinished = tmp_path / "p" / "delivery" / "v1" / ".e4.tmp"
    unfinished.mkdir()
    (unfinished / "final-video.mp4").write_bytes(b"x")
    upload = tmp_path / "p" / "thumbnail" / "thumbnail.png"
    upload.parent.mkdir(parents=True)
    upload.write_bytes(b"x")

    artifact_paths.purge_project_artifacts("p")
    artifact_paths.purge_project_artifacts("p")

    assert artifact_paths.delivery_output_dir("p") == f"{tmp_path}/p/delivery"
    assert not (tmp_path / "p" / "delivery").exists()
    assert upload.exists(), "thumbnail/ uploads belong to api-gateway"
