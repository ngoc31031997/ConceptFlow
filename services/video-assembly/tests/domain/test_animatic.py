"""Reading and checking the plan of an animatic build."""

from __future__ import annotations

import pytest

from domain import animatic
from domain.animatic import parse_animatic_plan
from domain.errors import MissingArtifactError


@pytest.fixture
def shared(tmp_path, monkeypatch):
    """A fake /shared with project p1's frames and voice files."""
    monkeypatch.setattr(animatic, "SHARED_ROOT", str(tmp_path))
    project = tmp_path / "p1"
    (project / "storyboard" / "v3").mkdir(parents=True)
    (project / "audio").mkdir()
    for shot in ("SH-001", "SH-002"):
        (project / "storyboard" / "v3" / f"{shot}.png").write_bytes(b"png")
    (project / "audio" / "b1-1.wav").write_bytes(b"wav")
    return project


def _payload(project, **over):
    p = {
        "event_type": "assemble_animatic",
        "build_no": 2,
        "output": {
            "video_path": f"{project}/animatic/animatic-v2.mp4",
            "voice_path": f"{project}/animatic/voiceover-temp-v2.wav",
            "height": 480,
            "fps": 30,
        },
        "shots": [
            {
                "shot_id": "SH-001",
                "frame_path": f"{project}/storyboard/v3/SH-001.png",
                "start_seconds": 0,
                "duration_seconds": 5,
                "transition_out": {"type": "fade", "duration_seconds": 1},
            },
            {
                "shot_id": "SH-002",
                "frame_path": f"{project}/storyboard/v3/SH-002.png",
                "start_seconds": 5,
                "duration_seconds": 7,
                "transition_out": None,
            },
        ],
        "lines": [{"line_id": "b1.1", "audio_path": f"{project}/audio/b1-1.wav", "start_seconds": 0.5}],
        "labels": True,
    }
    p.update(over)
    return p


def test_reads_a_good_plan(shared):
    plan = parse_animatic_plan(_payload(shared), "p1")
    assert plan.build_no == 2 and plan.height == 480 and plan.fps == 30 and plan.labels
    assert [s.shot_id for s in plan.shots] == ["SH-001", "SH-002"]
    assert plan.shots[0].transition_out.type == "fade" and plan.shots[1].transition_out is None
    assert plan.total_seconds == 12
    assert plan.lines[0].start_seconds == 0.5


def test_refuses_a_path_outside_the_project(shared):
    p = _payload(shared)
    p["output"]["video_path"] = f"{shared}/../other/animatic.mp4"
    with pytest.raises(MissingArtifactError, match="ngoài thư mục"):
        parse_animatic_plan(p, "p1")


def test_refuses_a_missing_frame(shared):
    p = _payload(shared)
    p["shots"][1]["frame_path"] = f"{shared}/storyboard/v3/SH-009.png"
    with pytest.raises(MissingArtifactError, match="không có khung"):
        parse_animatic_plan(p, "p1")


def test_refuses_shots_with_a_gap(shared):
    p = _payload(shared)
    p["shots"][1]["start_seconds"] = 5.5
    with pytest.raises(MissingArtifactError, match="phải là 5"):
        parse_animatic_plan(p, "p1")


@pytest.mark.parametrize(
    ("first", "last", "match"),
    [
        ({"type": "cut", "duration_seconds": 0}, {"type": "cut", "duration_seconds": 0}, "shot cuối"),
        (None, None, "thiếu chuyển cảnh"),
        ({"type": "cut", "duration_seconds": 1}, None, "cut không có thời lượng"),
        ({"type": "wipe", "duration_seconds": 1}, None, "không thuộc"),
        ({"type": "fade", "duration_seconds": 8}, None, "không dài hơn shot"),
    ],
)
def test_refuses_bad_transitions(shared, first, last, match):
    p = _payload(shared)
    p["shots"][0]["transition_out"], p["shots"][1]["transition_out"] = first, last
    with pytest.raises(MissingArtifactError, match=match):
        parse_animatic_plan(p, "p1")


def test_refuses_a_line_outside_the_animatic_or_without_file(shared):
    p = _payload(shared)
    p["lines"][0]["start_seconds"] = 12
    with pytest.raises(MissingArtifactError, match="ngoài animatic"):
        parse_animatic_plan(p, "p1")
    p = _payload(shared)
    p["lines"][0]["audio_path"] = f"{shared}/audio/b9-9.wav"
    with pytest.raises(MissingArtifactError, match="không có file giọng"):
        parse_animatic_plan(p, "p1")


@pytest.mark.parametrize("bad", [0, -1, True, "2", None])
def test_refuses_a_bad_build_number(shared, bad):
    with pytest.raises(MissingArtifactError, match="build_no"):
        parse_animatic_plan(_payload(shared, build_no=bad), "p1")


def test_refuses_an_empty_plan(shared):
    with pytest.raises(MissingArtifactError, match="không có shot"):
        parse_animatic_plan(_payload(shared, shots=[]), "p1")
