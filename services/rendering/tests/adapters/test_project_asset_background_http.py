"""Phép đo nền riêng của tài sản ở `draw-check` (bước 11) và `production-check` (bước 15)."""

from __future__ import annotations

from domain.asset_background import MIN_BOX_COVERAGE
from tests.adapters.test_project_asset_http import BASE, NEW_ASSET, SPACE, Env
from tests.domain.test_illustration_style import CLEAN
from tests.illustration_fakes import reply
from tests.image_fixtures import transparent_png
from tests.kit_fixtures import phatsang_kit

FIGURE_ASSET = {**NEW_ASSET, "name": "Panel", "kind": "prop"}
#: Code của một hình chữ nhật không có lỗi style, đặt tên Panel.
PANEL = CLEAN.replace("Blob", "Panel")
PANEL_PNG = transparent_png(100, 100, lambda x, y: 5 <= x < 95 and 5 <= y < 95)


async def _drawn_figure(env: Env) -> str:
    aid = (await env.create(**FIGURE_ASSET))["asset_id"]
    drawn = await env.draw(aid, PANEL)
    assert drawn.status_code == 200, drawn.text
    return aid


async def test_draw_check_flags_a_figure_that_paints_its_own_panel_and_renders_it_transparent():
    env = Env()
    env.rend.background_png = PANEL_PNG
    aid = (await env.create(**FIGURE_ASSET))["asset_id"]
    r = await env.call(aid, "draw-check", reply=reply("Panel", PANEL))
    assert r.status_code == 200, r.text
    body = r.json()
    assert body["own_background"] is True and body["coverage"] >= MIN_BOX_COVERAGE
    assert any("nền" in w["message"] and "thẻ" in w["message"] for w in body["warnings"]), body["warnings"]
    assert [c["background"] for c in env.rend.background_calls] == ["transparent"]


async def test_draw_check_of_a_figure_with_open_corners_carries_the_fields_without_a_warning():
    env = Env()
    aid = (await env.create(**FIGURE_ASSET))["asset_id"]
    body = (await env.call(aid, "draw-check", reply=reply("Panel", PANEL))).json()
    assert body["own_background"] is False and body["coverage"] == 0.0
    assert body["warnings"] == []


async def test_draw_check_of_a_backdrop_is_never_measured_or_rendered_transparent():
    env = Env()
    aid = (await env.create())["asset_id"]
    body = (await env.call(aid, "draw-check", reply=reply("Space", SPACE))).json()
    assert body["own_background"] is False and body["coverage"] == 0.0
    assert env.rend.background_calls == []


async def test_production_check_rows_carry_the_measurement_for_figures_and_backdrops():
    env = Env()
    env.rend.background_png = PANEL_PNG
    figure = await _drawn_figure(env)
    backdrop = (await env.create())["asset_id"]
    assert (await env.draw(backdrop, SPACE)).status_code == 200
    r = await env.client.post(f"{BASE}/production-check", json={
        "kit": phatsang_kit(), "assets": [{"asset_id": figure}, {"asset_id": backdrop}]})
    assert r.status_code == 200, r.text
    rows = {row["asset_id"]: row for row in r.json()["assets"]}
    assert rows[figure]["own_background"] is True and rows[figure]["coverage"] >= MIN_BOX_COVERAGE
    assert rows[backdrop]["own_background"] is False and rows[backdrop]["coverage"] == 0.0
    assert [c["name"] for c in env.rend.background_calls] == ["Panel"], "a backdrop must not be rendered"


async def test_production_check_without_a_kit_leaves_the_measurement_unset():
    env = Env()
    figure = await _drawn_figure(env)
    r = await env.client.post(f"{BASE}/production-check", json={"assets": [{"asset_id": figure}]})
    row = r.json()["assets"][0]
    assert row["own_background"] is None and row["coverage"] is None
    assert env.rend.background_calls == []
