"""Bộ dựng cảnh thật: đọc file tsx đã chốt, kiểm timeline và dựng một khung của shot trong Chromium.

Các test dựng ảnh cần remotion_project/node_modules và một trình duyệt (REMOTION_BROWSER).
"""

from __future__ import annotations

import asyncio
import base64
import os
import shutil
import struct
from pathlib import Path

import pytest

from adapters.rendering.illustration_previewer import IllustrationPreviewer
from adapters.storage.asset_production_files import AssetProductionFiles
from application.shot_timeline import ShotTimelineCheck
from domain.shot_timeline import (
    STAGE_HEIGHT,
    STAGE_WIDTH,
    STILL_FPS,
    AssetFacts,
    ShotBuildFailedError,
    build_scene_spec,
    check_shot,
    parse_shot_request,
)
from tests.material_fixtures import StaticMaterialTable
from tests.shot_timeline_fakes import PROJECT, FakeRecords, body, records, track

REMOTION = Path(__file__).parents[2] / "remotion_project"
needs_browser = pytest.mark.skipif(
    not (REMOTION / "node_modules" / "@remotion" / "renderer").exists()
    or shutil.which("node") is None
    or not os.environ.get("REMOTION_BROWSER"),
    reason="cần remotion_project/node_modules và REMOTION_BROWSER",
)

# Nhân vật có hai bộ phận và hai trạng thái vẽ khác màu; bộ phận `lid` đặt tên lúc chạy.
ROBOT = """import React from 'react';
import {Figure} from './conceptflow-mini/illustration';
import {Mechanism, Part} from './conceptflow-mini/skeleton';
const lid = 'lid';
export function Robot({state = 'idle', angle = 'front', ...fig}: any) {
  const body = state === 'happy' ? '#FFC23D' : '#3D7BFF';
  return (
    <Figure {...fig} vw={200} vh={300}>
      <Mechanism>
        <rect x={50} y={110} width={100} height={130} rx={18} fill={body} />
        <Part name="head" pivot={[100, 110]}>
          <rect x={60} y={30} width={80} height={70} fill="#DDE3EE" />
        </Part>
        <Part name="arm_left" pivot={[50, 130]}>
          <rect x={18} y={125} width={30} height={90} fill={body} />
        </Part>
        {state === 'happy' ? (
          <Part name={lid}><rect x={60} y={20} width={80} height={10} fill="#000" /></Part>
        ) : null}
        <rect x={60} y={240} width={30} height={50} fill="#1F2430" />
      </Mechanism>
    </Figure>
  );
}
"""
STAR = "export {Sparkle as Star} from './conceptflow-mini/illustration';\n"
SPACE = ("import React from 'react';\nimport {SpaceBackdrop} from './conceptflow-mini/backdrops';\n"
         "export function Space(p: any) { return <SpaceBackdrop color=\"#0F1B3D\" ground=\"#1B2A5C\" "
         "light=\"#FFE9A8\" {...p} />; }\n")


def _png_size(data: bytes) -> tuple[int, int]:
    assert data[:4] == b"\x89PNG"
    return struct.unpack(">II", data[16:24])


def _files(root: Path) -> AssetProductionFiles:
    files = AssetProductionFiles(root)
    files.write_version(PROJECT, 1, [("AST-ROBOT-001", ROBOT, b"png"), ("AST-STAR-001", STAR, b"png"),
                                     ("AST-SPACE-001", SPACE, b"png")])
    return files


def test_read_code_reads_a_locked_file_and_refuses_paths_outside_the_project_folder(tmp_path):
    files = _files(tmp_path)
    folder = f"/shared/{PROJECT}/asset-production"
    assert files.read_code(PROJECT, f"{folder}/v1/AST-STAR-001.tsx") == STAR
    with pytest.raises(FileNotFoundError):
        files.read_code(PROJECT, f"{folder}/v1/AST-NOPE-001.tsx")
    with pytest.raises(ValueError):
        files.read_code(PROJECT, f"{folder}/../storyboard/x.tsx")
    with pytest.raises(ValueError):
        files.read_code(PROJECT, "/shared/other/asset-production/v1/AST-STAR-001.tsx")


@pytest.fixture(scope="module")
def previewer():
    previewer = IllustrationPreviewer(REMOTION, StaticMaterialTable(), timeout_seconds=300)
    yield previewer
    previewer.close()


def _check(previewer, root: Path) -> ShotTimelineCheck:
    return ShotTimelineCheck(FakeRecords(records()), _files(root), previewer, asyncio.Semaphore(1))


EVERY_ACTION = {
    "translate": track("ACT-001", "translate", {"to_position": "center", "arc": 0.3}),
    "scale": track("ACT-001", "scale", {"to_scale": 1.4, "origin": "bottom"}),
    "rotate": track("ACT-001", "rotate", {"to_degrees": 30, "origin": "bottom"}),
    "fade_in": track("ACT-001", "fade_in", {"from_opacity": 0, "to_opacity": 0.4}),
    "fade_out": track("ACT-001", "fade_out", {"to_opacity": 0.3}),
    "deform": track("ACT-001", "deform", {"mode": "skew_x", "amount": 0.3, "hold": True}),
    "state_change": track("ACT-001", "state_change", {"transition": "crossfade"}, to_state="happy"),
    "part_rotate": track("ACT-001", "rotate", {"to_degrees": 120}, part="arm_left"),
    "part_translate": track("ACT-001", "translate", {"by": {"dx": 0, "dy": -0.15}}, part="head"),
}


@needs_browser
async def test_each_action_type_changes_the_last_frame_of_the_shot(previewer, tmp_path):
    check = _check(previewer, tmp_path)
    still = await check.check(PROJECT, body(tracks=[]))
    assert still.errors == ()
    static = base64.b64decode(still.png_base64)
    assert _png_size(static) == (STAGE_WIDTH, STAGE_HEIGHT)
    for name, entry in EVERY_ACTION.items():
        result = await check.check(PROJECT, body(tracks=[entry]))
        assert result.errors == (), (name, [e.to_json() for e in result.errors])
        frame = base64.b64decode(result.png_base64)
        assert _png_size(frame) == (STAGE_WIDTH, STAGE_HEIGHT), name
        assert frame != static, f"{name} left the last frame as it was"


@needs_browser
async def test_the_same_timeline_renders_the_same_pixels(previewer, tmp_path):
    check = _check(previewer, tmp_path)
    tracks = [EVERY_ACTION["translate"], {**EVERY_ACTION["part_rotate"], "action_id": "ACT-002"}]
    first = await check.check(PROJECT, body(tracks=tracks, still_at_seconds=1.0))
    second = await check.check(PROJECT, body(tracks=tracks, still_at_seconds=1.0))
    assert first.png_base64 and first.png_base64 == second.png_base64


@needs_browser
async def test_a_driven_part_the_drawing_never_draws_is_build_failed(previewer, tmp_path):
    check = _check(previewer, tmp_path)
    lid = track("ACT-009", "rotate", {"to_degrees": 10}, part="lid")
    result = await check.check(PROJECT, body(tracks=[lid]))
    assert [e.code for e in result.errors] == ["build_failed"]
    assert 'ACT-009: <Part name="lid"> of AST-ROBOT-001 was not drawn' in result.errors[0].text
    assert result.png_base64 == ""


@needs_browser
def test_the_stage_scales_evenly_to_the_video_size(previewer):
    request = parse_shot_request(PROJECT, body(tracks=[EVERY_ACTION["scale"]]))
    codes = {"AST-ROBOT-001": ROBOT, "AST-STAR-001": STAR, "AST-SPACE-001": SPACE}
    facts = {
        asset_id: AssetFacts(asset_id, record.name, record.kind, record.tier, record.views,
                             tuple(s.state_id for s in record.states), codes[asset_id])
        for asset_id, record in records().items() if asset_id in codes}
    assert check_shot(request, facts) == []
    scene = build_scene_spec(request, facts)
    png = previewer.shot_still(scene, 1920, 1080, 60, 300, 299)
    assert _png_size(png) == (1920, 1080)
    small = previewer.shot_still(scene, 854, 480, 15, 75, 74)
    assert _png_size(small) == (854, 480)


@needs_browser
def test_a_drawing_that_throws_is_a_build_failure_not_an_unavailable_builder(previewer, tmp_path):
    request = parse_shot_request(PROJECT, body(tracks=[]))
    broken = {"asset_id": "AST-STAR-001", "code": "export function Star() { throw new Error('boom'); }",
              "name": "Star", "position": "upper_right", "tier": "support", "source": "storyboard"}
    scene = {"kit": request.kit, "background": {"color": "#000000"}, "placements": [broken],
             "camera_view": "wide", "on_screen_text": [], "text_color": "#FFFFFF", "duration_seconds": 5.0,
             "tracks": []}
    with pytest.raises(ShotBuildFailedError, match="boom"):
        previewer.shot_still(scene, STAGE_WIDTH, STAGE_HEIGHT, STILL_FPS, 150, 149)
