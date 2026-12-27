"""Route `POST …/animation/timeline-check`: use case thật trên file, hồ sơ và bộ dựng giả."""

from __future__ import annotations

import asyncio

import httpx
from fastapi import FastAPI

from adapters.http.animation import create_animation_router
from adapters.storage.shot_video_probe import ShotVideoProbe
from application.shot_measure import ShotMeasure
from application.shot_render import ShotRender
from application.shot_timeline import ShotTimelineCheck
from tests.shot_timeline_fakes import (
    COMPARISON_OVERLAP_ERROR,
    HOLE_LEFT,
    HOLE_RIGHT,
    PROJECT,
    TWO_CLOCKS,
    FakeBuilder,
    FakeFiles,
    FakeRecords,
    body,
    comparison_body,
    comparison_codes,
    comparison_records,
    drawn_records,
    storyboard_asset,
    track,
)

URL = f"/internal/v1/projects/{PROJECT}/animation/timeline-check"


def client(
    builder: FakeBuilder | None = None, shot_render: ShotRender | None = None,
    records: FakeRecords | None = None, files: FakeFiles | None = None,
) -> httpx.AsyncClient:
    check = ShotTimelineCheck(
        records or FakeRecords(), files or FakeFiles(), builder or FakeBuilder(), asyncio.Semaphore(1))
    app = FastAPI()
    app.include_router(create_animation_router(check, ShotMeasure(ShotVideoProbe()), shot_render))
    return httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://rendering")


async def test_a_valid_timeline_answers_200_with_no_errors_and_a_png():
    async with client() as http:
        response = await http.post(URL, json=body())
    assert response.status_code == 200
    assert response.json()["errors"] == [] and response.json()["png_base64"]


async def test_timeline_issues_answer_200_with_coded_errors_and_an_empty_png():
    async with client() as http:
        response = await http.post(URL, json=body(tracks=[
            track("ACT-001", "camera", {}), track("ACT-002", "rotate", {"to_degrees": 5}, part="tail")]))
    assert response.status_code == 200
    payload = response.json()
    assert [(e["code"], e["action_id"]) for e in payload["errors"]] == [
        ("AN-UNSUPPORTED", "ACT-001"), ("part_missing", "ACT-002")]
    assert payload["png_base64"] == ""


async def test_a_body_that_is_not_json_or_has_the_wrong_shape_is_a_400():
    async with client() as http:
        broken = await http.post(URL, content=b"{not json")
        shapeless = await http.post(URL, json={"shot_id": "SH-001"})
        bad_project = await http.post("/internal/v1/projects/..bad/animation/timeline-check", json=body())
    assert broken.status_code == 400 and broken.json() == {"error": "invalid JSON body"}
    assert shapeless.status_code == 400 and "duration_seconds" in shapeless.json()["error"]
    assert bad_project.status_code == 400


async def test_a_builder_that_does_not_run_is_a_503():
    async with client(FakeBuilder(unavailable="quá 180s")) as http:
        response = await http.post(URL, json=body())
    assert response.status_code == 503 and "quá 180s" in response.json()["error"]


async def test_a_scene_that_fails_to_build_is_a_build_failed_error_not_a_5xx():
    async with client(FakeBuilder(fail="Robot threw: boom")) as http:
        response = await http.post(URL, json=body())
    assert response.status_code == 200
    expected = [{"code": "build_failed", "action_id": "", "text": "Robot threw: boom"}]
    assert response.json()["errors"] == expected



async def test_an_overlapping_extra_placement_answers_200_with_placement_overlap_errors():
    builder = FakeBuilder(fail=COMPARISON_OVERLAP_ERROR)
    async with client(builder, records=FakeRecords(comparison_records()),
                      files=FakeFiles(comparison_codes())) as http:
        response = await http.post(URL, json=comparison_body())
    assert response.status_code == 200
    errors = response.json()["errors"]
    fields = {"code", "action_id", "text", "asset_id", "other_asset_id", "share"}
    assert [set(e) for e in errors] == [fields]
    assert [(e["code"], e["action_id"], e["asset_id"], e["other_asset_id"], e["share"]) for e in errors] == [
        ("placement_overlap", "", TWO_CLOCKS, f"{HOLE_LEFT}+{HOLE_RIGHT}", 0.31)]
    assert response.json()["png_base64"] == ""


async def test_storyboard_assets_answer_200_with_a_png_built_from_the_storyboard_code():
    rows = drawn_records()
    builder = FakeBuilder()
    assets = [storyboard_asset("AST-ROBOT-001", "Robot"), storyboard_asset("AST-STAR-001", "Star"),
              storyboard_asset("AST-SPACE-001", "Space")]
    async with client(builder, records=FakeRecords(rows)) as http:
        response = await http.post(URL, json=body(assets=assets))
    assert response.status_code == 200
    assert response.json()["errors"] == [] and response.json()["png_base64"]
    assert builder.calls[0]["scene"]["placements"][0]["code"] == rows["AST-ROBOT-001"].code


async def test_a_storyboard_asset_not_drawn_yet_answers_200_with_asset_file_missing_and_no_png():
    rows = drawn_records()
    rows["AST-ROBOT-001"] = rows["AST-ROBOT-001"].with_(code="")
    builder = FakeBuilder()
    assets = [storyboard_asset("AST-ROBOT-001", "Robot")] + body()["assets"][1:]
    async with client(builder, records=FakeRecords(rows)) as http:
        response = await http.post(URL, json=body(assets=assets))
    assert response.status_code == 200
    assert [e["code"] for e in response.json()["errors"]] == ["asset_file_missing"]
    assert response.json()["png_base64"] == "" and builder.calls == []

class RecordingShotRender:
    """Đứng thay ShotRender: ghi lại bản render được huỷ và báo nó đang dựng hay không."""

    def __init__(self, building: bool) -> None:
        self.building = building
        self.cancelled: list[tuple[str, int]] = []

    def cancel(self, project_id: str, build_no: int) -> bool:
        self.cancelled.append((project_id, build_no))
        return self.building


async def test_cancel_route_stops_the_build_and_says_whether_it_was_rendering():
    renders = RecordingShotRender(building=True)
    async with client(shot_render=renders) as http:
        response = await http.post(f"/internal/v1/projects/{PROJECT}/animation/builds/12/cancel")
    assert response.status_code == 200
    assert response.json() == {"build_no": 12, "building": True}
    assert renders.cancelled == [(PROJECT, 12)]


async def test_cancel_route_refuses_a_bad_project_or_build_number():
    renders = RecordingShotRender(building=False)
    async with client(shot_render=renders) as http:
        bad_project = await http.post("/internal/v1/projects/..%2Fetc/animation/builds/12/cancel")
        bad_build = await http.post(f"/internal/v1/projects/{PROJECT}/animation/builds/0/cancel")
        not_a_number = await http.post(f"/internal/v1/projects/{PROJECT}/animation/builds/abc/cancel")
    assert bad_project.status_code in (400, 404)
    assert bad_build.status_code == 400
    assert not_a_number.status_code == 422
    assert renders.cancelled == []
