"""Route của bộ vật liệu: mã trạng thái và thân JSON, với use case thật chạy trên kho giả trong bộ nhớ."""

from __future__ import annotations

import httpx
from fastapi import FastAPI

from adapters.http.materials import create_material_router
from application.materials import Materials
from tests.material_fakes import FakeMaterialRepo


def velvet(**overrides) -> dict:
    raw = {
        "name": "velvet", "label": "Nhung", "group": "material", "ai_description": "vải nhung, rèm",
        "specular_channel": "none", "specular_scale": 0, "texture_channel": "fabric",
        "texture_scale": 0.8, "grain_frequency": 1.1, "thin": False, "emissive": False,
    }
    raw.update(overrides)
    return raw


class Env:
    def __init__(self) -> None:
        self.repo = FakeMaterialRepo()
        app = FastAPI()
        app.include_router(create_material_router(Materials(self.repo)))
        self.client = httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://r")


async def seeded() -> Env:
    env = Env()
    await env.repo.seed()
    return env


async def test_list_returns_the_materials_by_position_without_the_system_profile():
    env = await seeded()
    r = await env.client.get("/v1/materials")
    assert r.status_code == 200
    rows = r.json()["materials"]
    assert len(rows) == 32 and rows[0]["name"] == "matte" and rows[-1]["name"] == "fire"
    assert all("system_profile" not in m for m in rows)
    assert rows[0]["is_system"] is True and rows[0]["is_modified"] is False


async def test_create_returns_201_and_the_material():
    env = await seeded()
    r = await env.client.post("/v1/admin/materials", json=velvet())
    assert r.status_code == 201, r.text
    assert r.json()["name"] == "velvet" and r.json()["position"] == 32 and r.json()["is_system"] is False


async def test_create_errors_are_400_for_rules_and_409_for_a_taken_name():
    env = await seeded()
    r = await env.client.post("/v1/admin/materials", json=velvet(name="paper"))
    assert (r.status_code, r.json()) == (409, {"error": "Tên vật liệu đã có"})
    r = await env.client.post("/v1/admin/materials", json=velvet(name="Velvet"))
    assert r.status_code == 400 and "Tên vật liệu" in r.json()["error"]
    r = await env.client.post("/v1/admin/materials", json=velvet(grain_frequency=0))
    assert r.status_code == 400 and "grain_frequency" in r.json()["error"]
    r = await env.client.post("/v1/admin/materials", json=velvet(position=-1))
    assert r.status_code == 400 and "position" in r.json()["error"]


async def test_a_body_that_is_not_a_json_object_is_a_400_on_every_write_route():
    env = await seeded()
    for method, path in [("POST", "/v1/admin/materials"), ("PUT", "/v1/admin/materials/paper")]:
        r = await env.client.request(method, path, content=b"{not json")
        assert r.status_code == 400 and r.json()["error"] == "Thân yêu cầu không phải JSON hợp lệ"
        r = await env.client.request(method, path, json=[1])
        assert r.status_code == 400 and "đối tượng JSON" in r.json()["error"]


async def test_put_replaces_the_profile_and_marks_a_system_material_modified():
    env = await seeded()
    r = await env.client.put("/v1/admin/materials/paper", json=velvet(name="paper", label="Giấy báo"))
    assert r.status_code == 200, r.text
    assert r.json()["label"] == "Giấy báo" and r.json()["is_modified"] is True


async def test_put_errors_are_400_for_a_renamed_or_invalid_body_and_404_for_an_unknown_name():
    env = await seeded()
    r = await env.client.put("/v1/admin/materials/paper", json=velvet(name="cardboard"))
    assert r.status_code == 400 and "tên trên đường dẫn" in r.json()["error"]
    r = await env.client.put("/v1/admin/materials/paper", json=velvet(name="paper", thin="no"))
    assert r.status_code == 400 and "thin" in r.json()["error"]
    r = await env.client.put("/v1/admin/materials/nothing", json=velvet(name="nothing"))
    assert (r.status_code, r.json()) == (404, {"error": "Không có vật liệu này"})


async def test_delete_returns_204_for_an_unused_creator_material():
    env = await seeded()
    await env.client.post("/v1/admin/materials", json=velvet())
    r = await env.client.delete("/v1/admin/materials/velvet")
    assert r.status_code == 204 and "velvet" not in env.repo.rows


async def test_delete_errors_403_system_404_unknown_409_in_use_with_the_list():
    env = await seeded()
    r = await env.client.delete("/v1/admin/materials/paper")
    assert r.status_code == 403 and "hệ thống" in r.json()["error"]
    r = await env.client.delete("/v1/admin/materials/nothing")
    assert r.status_code == 404
    await env.client.post("/v1/admin/materials", json=velvet())
    env.repo.codes[("i1", "Rèm cửa")] = '<Shape material="velvet" />'
    env.repo.codes[("RAM-1", "Rèm")] = "<Shape material='velvet' />"
    r = await env.client.delete("/v1/admin/materials/velvet")
    assert r.status_code == 409
    assert r.json()["used_by"] == [{"id": "i1", "name": "Rèm cửa"}, {"id": "RAM-1", "name": "Rèm"}]
    assert r.json()["error"]
    assert "velvet" in env.repo.rows


async def test_reset_returns_the_system_profile_and_errors_403_for_a_creator_material_and_404():
    env = await seeded()
    await env.client.put("/v1/admin/materials/paper", json=velvet(name="paper", position=60))
    r = await env.client.post("/v1/admin/materials/paper/reset")
    assert r.status_code == 200
    assert r.json()["label"] == "Giấy" and r.json()["position"] == 60 and r.json()["is_modified"] is False
    await env.client.post("/v1/admin/materials", json=velvet())
    r = await env.client.post("/v1/admin/materials/velvet/reset")
    assert r.status_code == 403 and "hệ thống" in r.json()["error"]
    assert (await env.client.post("/v1/admin/materials/nothing/reset")).status_code == 404


async def test_softness_is_optional_on_write_and_always_returned():
    env = await seeded()
    r = await env.client.post("/v1/admin/materials", json=velvet())
    assert r.status_code == 201 and r.json()["softness"] == 0
    r = await env.client.put("/v1/admin/materials/velvet", json=velvet(softness=0.6))
    assert r.status_code == 200 and r.json()["softness"] == 0.6
    r = await env.client.put("/v1/admin/materials/velvet", json=velvet(softness=2))
    assert r.status_code == 400 and "softness" in r.json()["error"]
    listed = (await env.client.get("/v1/materials")).json()["materials"]
    smoke = next(m for m in listed if m["name"] == "smoke")
    assert smoke["softness"] > 0 and smoke["is_modified"] is False
    r = await env.client.put("/v1/admin/materials/smoke", json={**smoke, "softness": 0.1})
    assert r.json()["is_modified"] is True
    r = await env.client.post("/v1/admin/materials/smoke/reset")
    assert r.json()["softness"] == smoke["softness"] and r.json()["is_modified"] is False
