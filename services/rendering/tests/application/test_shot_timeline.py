"""Kiểm timeline một shot: đọc file và hồ sơ tài sản, kiểm, rồi mới nhờ bộ dựng vẽ một khung."""

from __future__ import annotations

import asyncio
import base64

import pytest

from application.shot_timeline import ShotTimelineCheck
from domain.shot_timeline import (
    CODE_ASSET_FILE_MISSING,
    CODE_BUILD_FAILED,
    CODE_PARAMS_INVALID,
    InvalidShotRequestError,
    ShotBuilderUnavailableError,
)
from tests.shot_timeline_fakes import (
    PNG,
    PROJECT,
    FakeBuilder,
    FakeFiles,
    FakeRecords,
    body,
    codes,
    drawn_records,
    records,
    storyboard_asset,
    track,
)


def make(builder=None, files=None, rows=None):
    builder = builder or FakeBuilder()
    return ShotTimelineCheck(FakeRecords(rows), FakeFiles(files), builder, asyncio.Semaphore(1)), builder


async def test_a_valid_timeline_is_built_once_at_stage_size_and_returns_the_png_of_the_last_frame():
    check, builder = make()
    result = await check.check(PROJECT, body())
    assert result.errors == () and base64.b64decode(result.png_base64) == PNG
    [call] = builder.calls
    settings = (call["width"], call["height"], call["fps"], call["frames"], call["frame"])
    assert settings == (1280, 720, 30, 150, 149)
    assert [p["asset_id"] for p in call["scene"]["placements"]] == ["AST-ROBOT-001", "AST-STAR-001"]
    assert call["scene"]["tracks"][0]["params"] == {"to_position": "center", "arc": 0}


async def test_still_at_seconds_picks_the_frame_that_is_built():
    check, builder = make()
    await check.check(PROJECT, body(still_at_seconds=1.0))
    assert builder.calls[0]["frame"] == 30


async def test_a_timeline_with_issues_is_not_built_and_returns_no_image():
    check, builder = make()
    result = await check.check(PROJECT, body(tracks=[track("ACT-001", "scale", {"to_scale": 99})]))
    assert [(e.code, e.action_id) for e in result.errors] == [(CODE_PARAMS_INVALID, "ACT-001")]
    assert result.png_base64 == "" and builder.calls == []


async def test_a_missing_locked_file_or_asset_record_is_asset_file_missing_and_nothing_is_built():
    files = codes()
    files.pop(f"/shared/{PROJECT}/asset-production/v1/AST-STAR-001.tsx")
    rows = records()
    rows.pop("AST-SPACE-001")
    check, builder = make(files=files, rows=rows)
    result = await check.check(PROJECT, body())
    assert [e.code for e in result.errors] == [CODE_ASSET_FILE_MISSING, CODE_ASSET_FILE_MISSING]
    assert "AST-STAR-001.tsx" in result.errors[0].text and "AST-SPACE-001" in result.errors[1].text
    assert builder.calls == []


async def test_a_scene_the_builder_cannot_build_is_one_build_failed_issue_with_its_message():
    check, _ = make(FakeBuilder(fail="<Part name=\"head\"> of AST-ROBOT-001 was not drawn"))
    result = await check.check(PROJECT, body())
    assert [(e.code, e.text) for e in result.errors] == [
        (CODE_BUILD_FAILED, "<Part name=\"head\"> of AST-ROBOT-001 was not drawn")]
    assert result.png_base64 == ""


async def test_a_builder_that_does_not_run_is_raised_not_turned_into_an_image():
    check, _ = make(FakeBuilder(unavailable="node exited"))
    with pytest.raises(ShotBuilderUnavailableError, match="node exited"):
        await check.check(PROJECT, body())


async def test_a_malformed_body_is_raised_before_reading_any_file():
    check, builder = make(files={})
    with pytest.raises(InvalidShotRequestError):
        await check.check(PROJECT, {"shot_id": "SH-001"})
    assert builder.calls == []


def storyboard_assets() -> list[dict]:
    return [storyboard_asset(a, n)
            for a, n in (("AST-ROBOT-001", "Robot"), ("AST-STAR-001", "Star"), ("AST-SPACE-001", "Space"))]


async def test_storyboard_assets_are_built_from_the_current_storyboard_code_without_reading_any_file():
    rows = drawn_records()
    check, builder = make(files={}, rows=rows)
    result = await check.check(PROJECT, body(assets=storyboard_assets()))
    assert result.errors == () and base64.b64decode(result.png_base64) == PNG
    [call] = builder.calls
    robot = call["scene"]["placements"][0]
    assert robot["asset_id"] == "AST-ROBOT-001" and robot["code"] == rows["AST-ROBOT-001"].code
    assert call["scene"]["background"]["backdrop"]["code"] == rows["AST-SPACE-001"].code


async def test_a_storyboard_asset_without_code_or_record_is_asset_file_missing_and_nothing_is_built():
    rows = drawn_records()
    rows["AST-STAR-001"] = rows["AST-STAR-001"].with_(code="")
    rows.pop("AST-SPACE-001")
    check, builder = make(files={}, rows=rows)
    result = await check.check(PROJECT, body(assets=storyboard_assets()))
    assert [e.code for e in result.errors] == [CODE_ASSET_FILE_MISSING, CODE_ASSET_FILE_MISSING]
    assert "AST-STAR-001" in result.errors[0].text and "chưa có code" in result.errors[0].text
    assert "AST-SPACE-001" in result.errors[1].text
    assert result.png_base64 == "" and builder.calls == []


async def test_locked_files_and_storyboard_assets_can_be_mixed_in_one_check():
    assets = body()["assets"]
    assets[1] = storyboard_asset("AST-STAR-001", "Star")
    check, builder = make(rows=drawn_records())
    result = await check.check(PROJECT, body(assets=assets))
    assert result.errors == ()
    robot, star = builder.calls[0]["scene"]["placements"]
    assert robot["code"] == codes()[f"/shared/{PROJECT}/asset-production/v1/AST-ROBOT-001.tsx"]
    assert star["code"] == drawn_records()["AST-STAR-001"].code
