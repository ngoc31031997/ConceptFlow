"""Route `POST …/animation/measure` với ffprobe/ffmpeg thật trên video nhỏ dựng bằng `lavfi`."""

from __future__ import annotations

import shutil
import subprocess
from pathlib import Path

import httpx
import pytest
from fastapi import FastAPI

from adapters.http.animation import create_animation_router
from adapters.storage.shot_video_probe import ShotVideoProbe
from application.shot_measure import ShotMeasure

pytestmark = pytest.mark.skipif(
    shutil.which("ffmpeg") is None or shutil.which("ffprobe") is None, reason="cần ffmpeg và ffprobe")

URL = "/internal/v1/projects/p1/animation/measure"
SHOTS = "p1/animation/v1/shots"


def make_video(path: Path, *sources: str, audio: bool = False) -> None:
    command = ["ffmpeg", "-v", "error"]
    for source in sources:
        command += ["-f", "lavfi", "-i", source]
    if audio:
        command += ["-f", "lavfi", "-i", "sine=d=2"]
    joined = "".join(f"[{i}]" for i in range(len(sources)))
    command += ["-filter_complex", f"{joined}concat=n={len(sources)}[v]", "-map", "[v]"]
    if audio:
        command += ["-map", f"{len(sources)}:a", "-c:a", "aac"]
    command += ["-c:v", "libx264", "-pix_fmt", "yuv420p", str(path)]
    subprocess.run(command, check=True, capture_output=True, timeout=60)


def colour(name: str, seconds: float) -> str:
    return f"color={name}:s=64x48:r=30:d={seconds}"


def moving(seconds: float) -> str:
    return f"testsrc2=s=64x48:r=30:d={seconds}"


@pytest.fixture
def shots(tmp_path: Path) -> Path:
    folder = tmp_path / SHOTS
    folder.mkdir(parents=True)
    return folder


async def post(root: Path, body: object, probe: ShotVideoProbe | None = None) -> httpx.Response:
    app = FastAPI()
    app.include_router(create_animation_router(None, ShotMeasure(probe or ShotVideoProbe(root)), None))
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://rendering") as http:
        return await http.post(URL, json=body)


def path_of(name: str) -> dict:
    return {"video_path": f"/shared/{SHOTS}/{name}"}


async def test_black_and_frozen_segments_are_reported_at_their_times_and_nothing_is_written(tmp_path, shots):
    # đen 0–0,5; chuyển động 0,5–1,5; đỏ đứng yên 1,5–3,0; chuyển động 3,0–4,0; đen 4,0–4,5 (hết file)
    make_video(shots / "SH-001_v1.mp4", colour("black", 0.5), moving(1), colour("red", 1.5), moving(1),
               colour("black", 0.5))
    before = sorted(p.name for p in shots.iterdir())

    response = await post(tmp_path, path_of("SH-001_v1.mp4"))

    assert response.status_code == 200
    result = response.json()
    assert result["duration_seconds"] == pytest.approx(4.5, abs=0.001)
    assert (result["fps"], result["width"], result["height"]) == (30.0, 64, 48)
    assert (result["has_video"], result["has_audio"], result["video_codec"]) == (True, False, "h264")
    assert [(s["start"], s["end"]) for s in result["black_segments"]] == [
        pytest.approx((0.0, 0.5), abs=0.04), pytest.approx((4.0, 4.5), abs=0.04)]
    assert result["black_segments"][-1]["end"] == result["duration_seconds"]
    assert [(s["start"], s["end"]) for s in result["freeze_segments"]] == [
        pytest.approx((1.5, 3.0), abs=0.04)]
    assert sorted(p.name for p in shots.iterdir()) == before


async def test_a_freeze_that_runs_to_the_end_ends_at_the_duration(tmp_path, shots):
    make_video(shots / "SH-002_v1.mp4", colour("red", 2), audio=True)
    result = (await post(tmp_path, path_of("SH-002_v1.mp4"))).json()
    assert result["has_audio"] is True and result["black_segments"] == []
    assert result["freeze_segments"] == [{"start": 0.0, "end": result["duration_seconds"]}]


async def test_a_file_without_a_video_stream_has_no_picture_figures(tmp_path, shots):
    subprocess.run(["ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=d=1", str(shots / "a.mp4")],
                   check=True, capture_output=True, timeout=60)
    result = (await post(tmp_path, path_of("a.mp4"))).json()
    assert (result["has_video"], result["has_audio"]) == (False, True)
    assert (result["width"], result["height"], result["fps"], result["video_codec"]) == (0, 0, 0.0, "")
    assert result["black_segments"] == [] and result["freeze_segments"] == []


async def test_a_missing_file_is_a_404_and_a_broken_file_is_a_422(tmp_path, shots):
    (shots / "broken.mp4").write_bytes(b"not a video")
    missing = await post(tmp_path, path_of("SH-009_v1.mp4"))
    broken = await post(tmp_path, path_of("broken.mp4"))
    assert missing.status_code == 404 and "SH-009_v1.mp4" in missing.json()["error"]
    assert broken.status_code == 422 and broken.json()["error"]


@pytest.mark.parametrize("body", [
    None, {}, {"video_path": 3}, {"video_path": "/shared/p2/animation/v1/shots/a.mp4"},
    {"video_path": "/shared/p1/animation/../../p2/a.mp4"}, {"video_path": "/shared/p1/assets/a.mp4"},
    {"video_path": f"/shared/{SHOTS}/a.mp4", "extra": 1},
])
async def test_a_bad_body_or_a_path_outside_the_animation_folder_is_a_400(tmp_path, body):
    assert (await post(tmp_path, body)).status_code == 400


async def test_a_link_that_leaves_the_animation_folder_is_a_400(tmp_path, shots):
    (tmp_path / "secret.mp4").write_bytes(b"x")
    (shots / "link.mp4").symlink_to(tmp_path / "secret.mp4")
    assert (await post(tmp_path, path_of("link.mp4"))).status_code == 400


async def test_a_tool_that_does_not_run_is_a_503(tmp_path, shots):
    make_video(shots / "SH-003_v1.mp4", moving(0.5))
    for probe in (ShotVideoProbe(tmp_path, ffprobe="no-such-ffprobe"),
                  ShotVideoProbe(tmp_path, ffmpeg="no-such-ffmpeg")):
        assert (await post(tmp_path, path_of("SH-003_v1.mp4"), probe)).status_code == 503
