"""Route của hướng dẫn bộ vẽ: mã trạng thái và thân JSON, với use case thật trên kho giả trong bộ nhớ."""

from __future__ import annotations

import httpx
from fastapi import FastAPI

from adapters.http.drawer_guides import create_drawer_guide_router
from domain.drawer_prompts import system_guide_texts
from tests.drawer_guide_fakes import seeded_guides


def client() -> httpx.AsyncClient:
    app = FastAPI()
    app.include_router(create_drawer_guide_router(seeded_guides()[0]))
    return httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://r")


async def test_list_returns_both_guides_with_their_variables():
    r = await client().get("/v1/drawer-guides")
    assert r.status_code == 200
    guides = r.json()["guides"]
    assert [g["kind"] for g in guides] == ["figure", "backdrop"]
    figure, backdrop = guides
    assert figure["variables"] == [
        "materials", "skeletons", "moods", "mechanism_views", "part_motions",
        "person_views", "person_poses", "person_slots", "person_body"]
    assert backdrop["variables"] == []
    assert figure["is_default"] and figure["template_text"] == system_guide_texts()["figure"]
    assert set(figure) == {"kind", "template_text", "system_text", "is_default", "variables"}


async def test_put_saves_a_valid_template_and_reset_restores_the_system_text():
    c = client()
    r = await c.put("/v1/admin/drawer-guides/figure", json={"template_text": "Vật liệu:\n{{materials}}"})
    assert r.status_code == 200
    assert r.json()["template_text"] == "Vật liệu:\n{{materials}}" and not r.json()["is_default"]
    r = await c.post("/v1/admin/drawer-guides/figure/reset")
    assert r.status_code == 200 and r.json()["is_default"]


async def test_put_rejects_bad_templates_with_400_and_unknown_kinds_with_404():
    c = client()
    r = await c.put("/v1/admin/drawer-guides/figure", json={"template_text": "{{materials}} {{colors}}"})
    assert r.status_code == 400
    assert "{{colors}}" in r.json()["error"] and "{{part_motions}}" in r.json()["error"]
    r = await c.put("/v1/admin/drawer-guides/figure", json={"template_text": "{{moods}}"})
    assert r.status_code == 400 and "{{materials}}" in r.json()["error"]
    r = await c.put("/v1/admin/drawer-guides/backdrop", json={"template_text": ""})
    assert r.status_code == 400
    r = await c.put("/v1/admin/drawer-guides/figure", content=b"not json")
    assert r.status_code == 400
    r = await c.put("/v1/admin/drawer-guides/poster", json={"template_text": "{{materials}}"})
    assert r.status_code == 404
    r = await c.post("/v1/admin/drawer-guides/poster/reset")
    assert r.status_code == 404
