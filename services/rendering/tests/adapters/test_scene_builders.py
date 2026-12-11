"""The shot video builder is a process and a queue of its own, so previews do not wait for a render."""

from __future__ import annotations

import asyncio
import base64
from pathlib import Path

from adapters.rendering.scene_builders import scene_builders
from application.shot_timeline import ShotTimelineCheck
from tests.material_fixtures import StaticMaterialTable
from tests.shot_timeline_fakes import PNG, PROJECT, FakeBuilder, FakeFiles, FakeRecords, body

REMOTION = Path(__file__).resolve().parents[2] / "remotion_project"


def make():
    return scene_builders(
        REMOTION, StaticMaterialTable(), preview_timeout_seconds=180, video_timeout_seconds=900)


def test_previews_and_shot_videos_get_separate_builders_and_gates():
    builders = make()
    assert builders.preview is not builders.video
    assert builders.preview_gate is not builders.video_gate
    assert builders.video._video_timeout == 900
    assert builders.preview._timeout == 180 and builders.video._timeout == 180


def test_closing_builders_that_never_started_does_nothing():
    make().close()


async def test_a_timeline_check_still_is_built_while_a_shot_video_holds_the_video_gate():
    builders = make()
    check = ShotTimelineCheck(FakeRecords(), FakeFiles(), FakeBuilder(), builders.preview_gate)
    async with builders.video_gate:
        result = await asyncio.wait_for(check.check(PROJECT, body()), timeout=5)
    assert result.errors == () and base64.b64decode(result.png_base64) == PNG
