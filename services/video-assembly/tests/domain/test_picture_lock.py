"""Reading and checking the plan of a picture-lock build."""

from __future__ import annotations

import pytest

from adapters.storage import artifact_paths
from domain import picture_lock
from domain.errors import MissingArtifactError
from domain.picture_lock import ClipMedia, check_clip_media, parse_picture_lock_plan


@pytest.fixture
def shared(tmp_path, monkeypatch):
    """A fake /shared with project p1's shot videos and voice file."""
    monkeypatch.setattr(picture_lock, "SHARED_ROOT", str(tmp_path))
    project = tmp_path / "p1"
    (project / "animation" / "v1" / "shots").mkdir(parents=True)
    (project / "audio").mkdir()
    for name in ("SH-001_v2.mp4", "SH-002_v1.mp4"):
        (project / "animation" / "v1" / "shots" / name).write_bytes(b"mp4")
    (project / "audio" / "b1-1_3f2a9c0d1e2b.wav").write_bytes(b"wav")
    return project


def _payload(project, **over):
    p = {
        "event_type": "assemble_picture_lock",
        "build_no": 3,
        "output": {
            "dir": f"{project}/edit/v1/b3",
            "video_name": "picture-lock-v1.mp4",
            "voice_name": "voiceover-v1.wav",
            "width": 1920,
            "height": 1080,
            "fps": 60,
        },
        "clips": [
            {
                "shot_id": "SH-001",
                "video_path": f"{project}/animation/v1/shots/SH-001_v2.mp4",
                "source_in_seconds": 0,
                "source_out_seconds": 5.0,
                "record_in_seconds": 0,
                "transition_out": {"type": "fade", "duration_seconds": 0.5},
            },
            {
                "shot_id": "SH-002",
                "video_path": f"{project}/animation/v1/shots/SH-002_v1.mp4",
                "source_in_seconds": 0,
                "source_out_seconds": 7.0,
                "record_in_seconds": 5.0,
                "transition_out": None,
            },
        ],
        "narration": {
            "lines": [
                {
                    "line_id": "b1.1",
                    "audio_path": f"{project}/audio/b1-1_3f2a9c0d1e2b.wav",
                    "start_seconds": 0.5,
                }
            ]
        },
    }
    p.update(over)
    return p


def _refused(payload, text):
    with pytest.raises(MissingArtifactError) as err:
        parse_picture_lock_plan(payload, "p1")
    assert text in str(err.value), f"expected {text!r} in {err.value!r}"


def test_a_valid_plan_is_read_with_its_outputs_and_total(shared):
    plan = parse_picture_lock_plan(_payload(shared), "p1")
    assert plan.build_no == 3 and plan.total_seconds == 12.0
    assert plan.video_path == f"{shared}/edit/v1/b3/picture-lock-v1.mp4"
    assert plan.voice_path == f"{shared}/edit/v1/b3/voiceover-v1.wav"
    assert plan.project_path == f"{shared}/edit/v1/b3/edit-project/"
    assert [c.shot_id for c in plan.clips] == ["SH-001", "SH-002"]
    assert plan.clips[0].transition_out.type == "fade" and plan.clips[1].transition_out is None
    assert plan.lines[0].start_seconds == 0.5
    assert plan.payload["build_no"] == 3


def test_output_dir_must_be_under_the_projects_edit_folder(shared):
    out = dict(_payload(shared)["output"], dir=f"{shared}/animation/v1/b3")
    _refused(_payload(shared, output=out), "phải nằm dưới")
    out = dict(out, dir=f"{shared}/edit")
    _refused(_payload(shared, output=out), "phải nằm dưới")
    out = dict(out, dir=f"{shared}/../p2/edit/v1/b3")
    _refused(_payload(shared, output=out), "nằm ngoài thư mục của dự án")


def test_an_existing_output_dir_is_never_overwritten(shared):
    (shared / "edit" / "v1" / "b3").mkdir(parents=True)
    _refused(_payload(shared), "đã tồn tại")


@pytest.mark.parametrize("name", ["../x.mp4", "a/b.mp4", "picture-lock.mov", ".hidden.mp4", ""])
def test_output_file_names_are_single_safe_names(shared, name):
    out = dict(_payload(shared)["output"], video_name=name)
    _refused(_payload(shared, output=out), "không phải tên file hợp lệ")


def test_odd_frame_size_is_refused(shared):
    out = dict(_payload(shared)["output"], width=1921)
    _refused(_payload(shared, output=out), "số chẵn")


def test_a_missing_clip_file_is_refused(shared):
    payload = _payload(shared)
    payload["clips"][1]["video_path"] = f"{shared}/animation/v1/shots/SH-009_v1.mp4"
    _refused(payload, "không có file video")


def test_clips_must_follow_each_other(shared):
    payload = _payload(shared)
    payload["clips"][1]["record_in_seconds"] = 5.5
    _refused(payload, "clip liên tục")


def test_last_clip_has_no_transition_and_others_need_one(shared):
    payload = _payload(shared)
    payload["clips"][1]["transition_out"] = {"type": "cut", "duration_seconds": 0}
    _refused(payload, "clip cuối")
    payload = _payload(shared)
    payload["clips"][0]["transition_out"] = None
    _refused(payload, "thiếu chuyển cảnh sang SH-002")


def test_transition_rules(shared):
    payload = _payload(shared)
    payload["clips"][0]["transition_out"] = {"type": "cut", "duration_seconds": 0.3}
    _refused(payload, "cut không có thời lượng")
    payload["clips"][0]["transition_out"] = {"type": "wipe", "duration_seconds": 0.5}
    _refused(payload, "không thuộc")
    payload["clips"][0]["transition_out"] = {"type": "fade", "duration_seconds": 6}
    _refused(payload, "không dài hơn shot")
    payload["clips"][0]["source_out_seconds"] = 8.0
    payload["clips"][1]["record_in_seconds"] = 8.0
    payload["clips"][0]["transition_out"] = {"type": "dissolve", "duration_seconds": 7.5}
    _refused(payload, "chuyển cảnh dài hơn SH-002")


def test_a_line_must_start_inside_the_picture_lock(shared):
    payload = _payload(shared)
    payload["narration"]["lines"][0]["start_seconds"] = 12.0
    _refused(payload, "ngoài picture lock")


def test_missing_parts_are_named(shared):
    _refused(_payload(shared, clips=[]), "không có clip")
    _refused(_payload(shared, narration=None), "narration.lines")
    _refused(_payload(shared, build_no=0), "build_no")


def test_clip_media_must_match_size_rate_and_length(shared):
    plan = parse_picture_lock_plan(_payload(shared), "p1")
    good = {c.video_path: ClipMedia(1920, 1080, 60.0, c.source_out_seconds) for c in plan.clips}
    check_clip_media(plan, good)

    first = plan.clips[0].video_path
    one_frame_short = dict(good, **{first: ClipMedia(1920, 1080, 60.0, 5.0 - 1 / 60)})
    check_clip_media(plan, one_frame_short)

    for media, text in (
        (ClipMedia(1280, 720, 60.0, 5.0), "1280 × 720"),
        (ClipMedia(1920, 1080, 30.0, 5.0), "30 fps"),
        (ClipMedia(1920, 1080, 60.0, 4.9), "dài 4.900 s"),
    ):
        with pytest.raises(MissingArtifactError) as err:
            check_clip_media(plan, dict(good, **{first: media}))
        assert "SH-001" in str(err.value) and text in str(err.value)


def test_purge_and_plan_agree_on_the_edit_folder():
    assert artifact_paths.EDIT_FOLDER == picture_lock.EDIT_FOLDER
