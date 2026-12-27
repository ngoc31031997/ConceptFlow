"""Lệnh `render_shot`: kiểm như timeline-check, dựng video, chuyển bộ file vào `output.dir`, không đè."""

from __future__ import annotations

import asyncio
import json
import os
import threading

import pytest

from adapters.storage.shot_render_files import ShotRenderFiles
from application.shot_render import ShotRender, ShotRenderRejectedError
from domain.shot_timeline import InvalidShotRequestError, ShotBuildFailedError, ShotRenderCancelledError
from tests.shot_timeline_fakes import (
    ATTACH_PART_MISSING_ERROR,
    COMPARISON_OVERLAP_ERROR,
    HOLE_LEFT,
    HOLE_RIGHT,
    PROJECT,
    TWO_CLOCKS,
    FakeFiles,
    FakeRecords,
    attached_body,
    body,
    comparison_body,
    comparison_codes,
    comparison_records,
    storyboard_asset,
    track,
)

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

    def shot_video(self, scene, width, height, fps, frames, video_path, poster_path, on_progress=None,
                   cancel=None):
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



async def test_an_asset_without_a_locked_file_is_rejected_even_when_its_storyboard_code_exists(tmp_path):
    use_case, builder = make(tmp_path)
    assets = [storyboard_asset("AST-ROBOT-001", "Robot")] + body()["assets"][1:]
    with pytest.raises(InvalidShotRequestError, match="file_path"):
        await use_case.render(PROJECT, payload(assets=assets))
    assert builder.calls == []

async def test_a_failed_build_leaves_no_file_behind(tmp_path):
    use_case, _ = make(tmp_path, FakeVideoBuilder(fail="Part arm_left không vẽ ra"))
    with pytest.raises(ShotBuildFailedError, match="arm_left"):
        await use_case.render(PROJECT, payload())
    assert os.listdir(shots_dir(tmp_path)) == []


async def test_an_extra_placement_over_the_frame_assets_rejects_the_render_with_placement_overlap(tmp_path):
    builder = FakeVideoBuilder(fail=COMPARISON_OVERLAP_ERROR)
    use_case = ShotRender(FakeRecords(comparison_records()), FakeFiles(comparison_codes()), builder,
                          ShotRenderFiles(tmp_path), asyncio.Semaphore(1))
    with pytest.raises(ShotRenderRejectedError) as raised:
        await use_case.render(PROJECT, payload(**comparison_body()))
    message = str(raised.value)
    assert message.startswith("timeline của SH-001 còn lỗi: placement_overlap: extra_placements: ")
    assert message.count("placement_overlap: ") == 1
    assert f"{TWO_CLOCKS} đặt thêm bị các hình {HOLE_LEFT}, {HOLE_RIGHT} che 31%" in message
    assert os.listdir(shots_dir(tmp_path)) == []


async def test_an_attach_part_the_target_does_not_draw_rejects_the_render_with_attach_part_missing(tmp_path):
    use_case, _ = make(tmp_path, FakeVideoBuilder(fail=ATTACH_PART_MISSING_ERROR))
    with pytest.raises(ShotRenderRejectedError) as raised:
        await use_case.render(PROJECT, payload(**attached_body()))
    message = str(raised.value)
    assert message.startswith("timeline của SH-001 còn lỗi: attach_part_missing: extra_placements: "
                              "attach_to gắn vào bộ phận “head” của AST-ROBOT-001")
    assert os.listdir(shots_dir(tmp_path)) == []


class StoppableVideoBuilder(FakeVideoBuilder):
    """Bộ dựng giả chạy tới khi cờ huỷ được bật, rồi ném ShotRenderCancelledError như bộ dựng thật."""

    def __init__(self) -> None:
        super().__init__()
        self.started = threading.Event()

    def shot_video(self, scene, width, height, fps, frames, video_path, poster_path, on_progress=None,
                   cancel=None):
        self.calls.append({"video": video_path})
        with open(video_path, "wb") as f:
            f.write(b"half an mp4")
        self.started.set()
        if not cancel.wait(timeout=5):
            raise AssertionError("the build was never told to stop")
        raise ShotRenderCancelledError("Creator đã huỷ bản render trong lúc dựng")


async def test_cancelling_a_build_that_is_rendering_stops_the_builder_and_publishes_nothing(tmp_path):
    builder = StoppableVideoBuilder()
    use_case, _ = make(tmp_path, builder)
    render = asyncio.create_task(use_case.render(PROJECT, payload()))
    assert await asyncio.to_thread(builder.started.wait, 5)
    assert use_case.cancel(PROJECT, 12) is True
    with pytest.raises(ShotRenderCancelledError):
        await render
    assert not shots_dir(tmp_path).exists() or os.listdir(shots_dir(tmp_path)) == []


async def test_a_build_cancelled_while_it_waits_is_dropped_without_reaching_the_builder(tmp_path):
    use_case, builder = make(tmp_path)
    assert use_case.cancel(PROJECT, 12) is False
    started: list[bool] = []

    async def on_started() -> None:
        started.append(True)

    with pytest.raises(ShotRenderCancelledError, match="trước khi dựng"):
        await use_case.render(PROJECT, payload(), on_started=on_started)
    assert builder.calls == [] and started == []
    assert not shots_dir(tmp_path).exists() or os.listdir(shots_dir(tmp_path)) == []


async def test_a_cancel_only_drops_its_own_build(tmp_path):
    use_case, builder = make(tmp_path)
    use_case.cancel(PROJECT, 11)
    result = await use_case.render(PROJECT, payload())
    assert result.video_path == f"{OUT_DIR}/SH-001_v2.mp4" and len(builder.calls) == 1


async def test_a_build_that_finishes_as_it_is_cancelled_is_discarded(tmp_path):
    use_case = None

    class FinishingBuilder(FakeVideoBuilder):
        def shot_video(self, *args, **kwargs):
            duration = super().shot_video(*args, **kwargs)
            use_case.cancel(PROJECT, 12)
            return duration

    use_case, _ = make(tmp_path, FinishingBuilder())
    with pytest.raises(ShotRenderCancelledError, match="vừa xong"):
        await use_case.render(PROJECT, payload())
    assert not shots_dir(tmp_path).exists() or os.listdir(shots_dir(tmp_path)) == []
