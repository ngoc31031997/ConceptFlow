"""Lệnh `render_shot`: kiểm như timeline-check, dựng video, chuyển bộ file vào `output.dir`, không đè."""

from __future__ import annotations

import asyncio
import json
import os

import pytest

from adapters.storage.shot_render_files import ShotRenderFiles
from application.shot_render import ShotRender, ShotRenderRejectedError
from domain.shot_timeline import InvalidShotRequestError, ShotBuildFailedError
from tests.shot_timeline_fakes import PROJECT, FakeFiles, FakeRecords, body, track

OUT_DIR = f"/shared/{PROJECT}/animation/v1/shots"


def payload(**over) -> dict:
    value = body(build_no=12, shot_version=2, event_type="render_shot",
                 output={"dir": OUT_DIR, "name": "SH-001_v2", "width": 854, "height": 480, "fps": 15,
                         "codec": "h264"})
    value.update(over)
    return value


class FakeVideoBuilder:
    """Bộ dựng video giả: ghi file mp4/png giả vào đúng đường dẫn được giao, hoặc ném lỗi đã đặt."""

    def __init__(self, fail: str = "") -> None:
        self.calls: list[dict] = []
        self.fail = fail

    def shot_video(self, scene, width, height, fps, frames, video_path, poster_path, on_progress=None):
        self.calls.append({"scene": scene, "width": width, "height": height, "fps": fps, "frames": frames,
                           "video": video_path, "poster": poster_path})
        if on_progress is not None:
            for percent in (0, 50, 100):
                on_progress(percent)
        if self.fail:
            raise ShotBuildFailedError(self.fail)
        with open(video_path, "wb") as f:
            f.write(b"mp4")
        with open(poster_path, "wb") as f:
            f.write(b"png")
        return frames / fps


def make(tmp_path, builder=None):
    builder = builder or FakeVideoBuilder()
    use_case = ShotRender(FakeRecords(), FakeFiles(), builder, ShotRenderFiles(tmp_path), asyncio.Semaphore(1))
    return use_case, builder


def shots_dir(tmp_path):
    return tmp_path / PROJECT / "animation" / "v1" / "shots"


async def test_a_valid_command_renders_at_the_render_settings_and_publishes_three_files(tmp_path):
    use_case, builder = make(tmp_path)
    result = await use_case.render(PROJECT, payload())
    [call] = builder.calls
    assert (call["width"], call["height"], call["fps"], call["frames"]) == (854, 480, 15, 75)
    assert result.video_path == f"{OUT_DIR}/SH-001_v2.mp4"
    assert result.poster_path == f"{OUT_DIR}/SH-001_v2.png"
    assert result.source_path == f"{OUT_DIR}/SH-001_v2.json"
    assert result.duration_seconds == 5.0
    assert result.used_assets == ({"asset_id": "AST-ROBOT-001", "version": 1},
                                  {"asset_id": "AST-STAR-001", "version": 1},
                                  {"asset_id": "AST-SPACE-001", "version": 1})
    folder = shots_dir(tmp_path)
    assert sorted(os.listdir(folder)) == ["SH-001_v2.json", "SH-001_v2.mp4", "SH-001_v2.png"]
    assert json.loads((folder / "SH-001_v2.json").read_text()) == payload()


async def test_an_existing_file_is_never_overwritten_and_nothing_new_appears(tmp_path):
    use_case, _ = make(tmp_path)
    folder = shots_dir(tmp_path)
    folder.mkdir(parents=True)
    (folder / "SH-001_v2.png").write_bytes(b"old")
    with pytest.raises(ShotRenderRejectedError, match="SH-001_v2"):
        await use_case.render(PROJECT, payload())
    assert os.listdir(folder) == ["SH-001_v2.png"]
    assert (folder / "SH-001_v2.png").read_bytes() == b"old"


async def test_a_timeline_with_issues_is_not_built(tmp_path):
    use_case, builder = make(tmp_path)
    bad = payload(tracks=[track("ACT-001", "translate", {"to_position": "nowhere"})])
    with pytest.raises(ShotRenderRejectedError, match="params_invalid"):
        await use_case.render(PROJECT, bad)
    assert builder.calls == []
    assert not shots_dir(tmp_path).exists() or os.listdir(shots_dir(tmp_path)) == []


@pytest.mark.parametrize("over", [
    {"output": {"dir": "/shared/other/animation/v1/shots", "name": "SH-001_v2", "width": 854, "height": 480,
                "fps": 15, "codec": "h264"}},
    {"output": {"dir": OUT_DIR, "name": "SH-001_v3", "width": 854, "height": 480, "fps": 15, "codec": "h264"}},
    {"output": {"dir": OUT_DIR, "name": "SH-001_v2", "width": 0, "height": 480, "fps": 15, "codec": "h264"}},
    {"output": {"dir": OUT_DIR, "name": "SH-001_v2", "width": 854, "height": 480, "fps": 15, "codec": "vp9"}},
    {"shot_version": 0},
])
async def test_a_wrong_output_is_rejected_before_building(tmp_path, over):
    use_case, builder = make(tmp_path)
    with pytest.raises(ShotRenderRejectedError):
        await use_case.render(PROJECT, payload(**over))
    assert builder.calls == []


async def test_a_malformed_body_is_rejected_by_the_timeline_check_parser(tmp_path):
    use_case, builder = make(tmp_path)
    with pytest.raises(InvalidShotRequestError):
        await use_case.render(PROJECT, payload(duration_seconds=-1))
    assert builder.calls == []


async def test_a_failed_build_leaves_no_file_behind(tmp_path):
    use_case, _ = make(tmp_path, FakeVideoBuilder(fail="Part arm_left không vẽ ra"))
    with pytest.raises(ShotBuildFailedError, match="arm_left"):
        await use_case.render(PROJECT, payload())
    assert os.listdir(shots_dir(tmp_path)) == []
