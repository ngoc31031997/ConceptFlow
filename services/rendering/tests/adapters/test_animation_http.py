"""Route `POST …/animation/timeline-check`: use case thật trên file, hồ sơ và bộ dựng giả."""

from __future__ import annotations

import asyncio

import httpx
from fastapi import FastAPI

from adapters.http.animation import create_animation_router
from adapters.storage.shot_video_probe import ShotVideoProbe
from application.shot_measure import ShotMeasure
from application.shot_timeline import ShotTimelineCheck
from tests.shot_timeline_fakes import PROJECT, FakeBuilder, FakeFiles, FakeRecords, body, track

URL = f"/internal/v1/projects/{PROJECT}/animation/timeline-check"


def client(builder: FakeBuilder | None = None) -> httpx.AsyncClient:
    check = ShotTimelineCheck(FakeRecords(), FakeFiles(), builder or FakeBuilder(), asyncio.Semaphore(1))
    app = FastAPI()
    app.include_router(create_animation_router(check, ShotMeasure(ShotVideoProbe())))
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
