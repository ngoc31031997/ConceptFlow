"""The export_package plan: what is accepted, what is refused and why."""

from __future__ import annotations

import os

import pytest

from domain import delivery_package
from domain.delivery_package import (
    checksums_text,
    format_bytes,
    parse_delivery_export_plan,
    required_free_bytes,
)
from domain.errors import MissingArtifactError

PROJECT = "delivery-p1"


@pytest.fixture
def root(tmp_path, monkeypatch):
    monkeypatch.setattr(delivery_package, "SHARED_ROOT", str(tmp_path))
    project = tmp_path / PROJECT
    for rel in (
        "sound/v1/m2/video-with-final-audio.mp4",
        "sound/v1/m2/final-mix.wav",
        "thumbnail/thumbnail.png",
    ):
        (project / rel).parent.mkdir(parents=True, exist_ok=True)
        (project / rel).write_bytes(b"x")
    library = tmp_path / "audio-library" / "AUDLIB-0001" / "source.wav"
    library.parent.mkdir(parents=True)
    library.write_bytes(b"x")
    return tmp_path


def _payload(root, **over):
    project = f"{root}/{PROJECT}"
    payload = {
        "event_type": "export_package",
        "export_no": 3,
        "output": {"dir": f"{project}/delivery/v1/e3", "zip_name": f"{PROJECT}-delivery-v1.zip", "zip": True},
        "master": {"from": f"{project}/sound/v1/m2/video-with-final-audio.mp4", "to": "final-video.mp4"},
        "thumbnail": {
            "kind": "frame",
            "at_seconds": 0.5,
            "width": 1280,
            "height": 720,
            "max_bytes": 2097152,
            "to_dir": "publishing",
        },
        "copies": [
            {"from": f"{project}/sound/v1/m2/final-mix.wav", "to": "archive/audio/final-mix.wav"},
            {
                "from": f"{root}/audio-library/AUDLIB-0001/source.wav",
                "to": "archive/audio/library/AUDLIB-0001.wav",
            },
        ],
        "texts": [{"to": "subtitles/vi-VN.srt", "content": "1\n00:00:00,500 --> 00:00:01,000\nXin chào\n"}],
    }
    payload.update(over)
    return payload


def test_a_full_plan_is_read(root):
    plan = parse_delivery_export_plan(_payload(root), PROJECT)

    assert plan.export_no == 3
    assert plan.output_dir == f"{root}/{PROJECT}/delivery/v1/e3"
    assert plan.temp_dir == f"{root}/{PROJECT}/delivery/v1/.e3.tmp"
    assert plan.zip_name == f"{PROJECT}-delivery-v1.zip"
    assert plan.master.target == "final-video.mp4"
    assert plan.thumbnail.target("png") == "publishing/thumbnail.png"
    assert plan.thumbnail.target("jpeg") == "publishing/thumbnail.jpg"
    assert [c.target for c in plan.copies] == [
        "archive/audio/final-mix.wav",
        "archive/audio/library/AUDLIB-0001.wav",
    ]
    assert plan.texts[0].content == "1\n00:00:00,500 --> 00:00:01,000\nXin chào\n".encode()


def test_zip_off_needs_no_zip_name(root):
    plan = parse_delivery_export_plan(
        _payload(root, output={"dir": f"{root}/{PROJECT}/delivery/v1/e3", "zip": False}), PROJECT
    )
    assert plan.zip_name is None


def _refused(root, payload, match):
    with pytest.raises(MissingArtifactError, match=match):
        parse_delivery_export_plan(payload, PROJECT)


def test_an_existing_output_dir_is_refused(root):
    os.makedirs(f"{root}/{PROJECT}/delivery/v1/e3")
    _refused(root, _payload(root), "đã tồn tại")


@pytest.mark.parametrize(
    "folder",
    ["sound/v1/e3", "delivery/e3", "delivery/v1/e4", "delivery/v1/x/e3", "delivery/v0/e3"],
)
def test_an_output_dir_outside_delivery_v_n_e_export_no_is_refused(root, folder):
    payload = _payload(root, output={"dir": f"{root}/{PROJECT}/{folder}", "zip": False})
    _refused(root, payload, "output.dir")


def test_a_master_outside_the_project_is_refused(root):
    other = root / "other" / "v.mp4"
    other.parent.mkdir()
    other.write_bytes(b"x")
    _refused(root, _payload(root, master={"from": str(other), "to": "final-video.mp4"}), "master.from")


def test_a_master_from_the_audio_library_is_refused(root):
    payload = _payload(
        root, master={"from": f"{root}/audio-library/AUDLIB-0001/source.wav", "to": "final-video.mp4"}
    )
    _refused(root, payload, "master.from")


def test_a_symlink_that_leaves_the_project_is_refused(root, tmp_path):
    outside = tmp_path / "outside.wav"
    outside.write_bytes(b"x")
    link = root / PROJECT / "sound" / "link.wav"
    link.symlink_to(outside)
    payload = _payload(root, copies=[{"from": str(link), "to": "archive/audio/x.wav"}])
    _refused(root, payload, "trỏ ra ngoài")


def test_a_missing_source_is_refused(root):
    payload = _payload(root, copies=[{"from": f"{root}/{PROJECT}/sound/none.wav", "to": "archive/x.wav"}])
    _refused(root, payload, "không có file")


@pytest.mark.parametrize("target", ["../x.wav", "/abs.wav", "a//b.wav", ".hidden", "a/../b", "a b.wav", ""])
def test_a_target_that_is_not_a_plain_relative_path_is_refused(root, target):
    payload = _payload(root, copies=[{"from": f"{root}/{PROJECT}/sound/v1/m2/final-mix.wav", "to": target}])
    _refused(root, payload, "copies")


def test_two_files_at_the_same_target_are_refused(root):
    payload = _payload(root, texts=[{"to": "final-video.mp4", "content": "x"}])
    _refused(root, payload, "cùng đường dẫn")


def test_a_target_that_is_also_a_folder_is_refused(root):
    payload = _payload(root, texts=[{"to": "archive", "content": "x"}])
    _refused(root, payload, "vừa là file vừa là thư mục")


@pytest.mark.parametrize(
    "target", ["checksums.sha256", "publishing/thumbnail.png", f"{PROJECT}-delivery-v1.zip"]
)
def test_a_target_the_service_writes_itself_is_refused(root, target):
    payload = _payload(root, texts=[{"to": target, "content": "x"}])
    _refused(root, payload, "do video-assembly ghi")


def test_a_text_that_is_not_utf8_is_refused(root):
    payload = _payload(root, texts=[{"to": "a.md", "content": "\ud800"}])
    _refused(root, payload, "UTF-8")


def test_an_upload_thumbnail_outside_the_project_is_refused(root):
    thumb = dict(
        _payload(root)["thumbnail"], kind="upload", **{"from": f"{root}/audio-library/AUDLIB-0001/source.wav"}
    )
    _refused(root, _payload(root, thumbnail=thumb), "thumbnail.from")


@pytest.mark.parametrize("export_no", [None, 0, True, "3"])
def test_a_missing_export_number_is_refused(root, export_no):
    _refused(root, _payload(root, export_no=export_no), "export_no")


def test_checksums_are_in_sha256sum_format_sorted_by_path():
    text = checksums_text({"b/x": "1" * 64, "a.mp4": "2" * 64})
    assert text == f"{'2' * 64}  a.mp4\n{'1' * 64}  b/x\n"


def test_free_space_needed_doubles_when_zipped():
    assert required_free_bytes(1000, False, 1.2) == 1200
    assert required_free_bytes(1000, True, 1.2) == 2400


def test_byte_counts_read_vietnamese_style():
    assert format_bytes(512) == "512 B"
    assert format_bytes(1536) == "1,5 KB"
    assert format_bytes(3 * 1024**3) == "3,0 GB"
