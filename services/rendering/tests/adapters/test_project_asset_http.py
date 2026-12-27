"""Route tài sản dự án: use case thật chạy trên kho, ảnh, bộ dựng và model giả."""

from __future__ import annotations

import base64

import httpx
import pytest
from fastapi import FastAPI

from adapters.http.project_assets import create_project_asset_router
from adapters.storage.asset_production_files import AssetProductionFiles
from application.illustration_drawer import IllustrationDrawer
from application.illustration_library import IllustrationLibrary
from application.project_assets import ProjectAssets
from domain.illustration import CodeFinding
from tests.drawer_guide_fakes import seeded_guides
from tests.illustration_fakes import (
    REF,
    FakeFiles,
    FakePrompts,
    FakeReferences,
    FakeRenderer,
    FakeRepo,
    ScriptedChat,
    reply,
)
from tests.kit_fixtures import phatsang_kit
from tests.project_asset_fakes import FakeAssetFiles, FakeAssetRepo, RefusingProductionFiles

PROJECT = "7c1f2a9e-1111-2222-3333-444455556666"
BASE = f"/internal/v1/projects/{PROJECT}/assets"
SPACE = "export function Space() { return null; }"
SPACE_V2 = "export function Space({tint}) { return null; }"
NEW_ASSET = {
    "concept_id": "C1", "name": "Space", "kind": "backdrop", "tier": "background",
    "portrayal": "Vũ trụ tối", "must_not_imply": ["ban ngày"], "palette_tokens": ["navy"],
}


class Env:
    def __init__(self, production_root=None):
        self.lib_repo, self.lib_files = FakeRepo(), FakeFiles()
        self.rend, self.refs = FakeRenderer(), FakeReferences()
        self.library = IllustrationLibrary(self.lib_repo, self.lib_files, self.rend, self.refs)
        #: Luồng tài sản không gọi model: model giả không có câu trả lời nào và phải không bị gọi.
        self.chat = ScriptedChat([])
        self.prompts = FakePrompts()
        drawer = IllustrationDrawer(
            self.library, self.chat, self.prompts, self.refs, seeded_guides()[0], 1000)
        self.repo, self.files = FakeAssetRepo(), FakeAssetFiles()
        app = FastAPI()
        production = (
            RefusingProductionFiles() if production_root is None else AssetProductionFiles(production_root))
        use_case = ProjectAssets(self.repo, self.files, self.library, drawer, production)
        app.include_router(create_project_asset_router(use_case))
        self.client = httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://r")

    async def create(self, **extra) -> dict:
        r = await self.client.post(BASE, json={**NEW_ASSET, **extra})
        assert r.status_code == 201, r.text
        return r.json()

    async def call(self, aid, route, **extra):
        body = {"kit": phatsang_kit(), "ref_id": REF, **extra}
        return await self.client.post(f"{BASE}/{aid}/{route}", json=body)

    async def draw(self, aid, code=SPACE):
        """Áp dụng một code đã vẽ: bước cuối của một lượt vẽ."""
        return await self.call(aid, "draw-apply", code=code)


async def test_create_issues_codes_from_a_per_project_counter_never_reused():
    env = Env()
    first, second = await env.create(), await env.create()
    assert (first["asset_id"], second["asset_id"]) == ("AST-SPACE-001", "AST-SPACE-002")
    assert first["status"] == "planned" and first["version"] == 0 and first["to_library"] is True
    assert (await env.client.delete(f"{BASE}/AST-SPACE-002")).status_code == 204
    assert (await env.create())["asset_id"] == "AST-SPACE-003", "a deleted code must not come back"
    listed = (await env.client.get(BASE)).json()["assets"]
    assert [a["asset_id"] for a in listed] == ["AST-SPACE-001", "AST-SPACE-003"]


async def test_bad_bodies_and_unknown_assets_map_to_400_and_404():
    env = Env()
    assert (await env.client.post(BASE, content=b"{nope")).json() == {"error": "invalid JSON body"}
    assert (await env.client.post(BASE, json={**NEW_ASSET, "name": "bad name"})).status_code == 400
    assert (await env.client.get(f"{BASE}/AST-NOPE-001")).status_code == 404
    assert (await env.client.put(f"{BASE}/AST-NOPE-001", json=NEW_ASSET)).status_code == 404
    assert (await env.client.post(f"{BASE}/AST-NOPE-001/approve", json={})).status_code == 404


async def test_draw_prompt_builds_the_prompt_from_the_asset_without_calling_the_model_or_writing():
    env = Env()
    made = await env.create(palette_tokens=["navy"], expressions=["tĩnh"])
    before = dict(env.repo.rows)
    r = await env.call(made["asset_id"], "draw-prompt", palette=[{"token": "navy", "hex": "#0F1B3D"}])
    assert r.status_code == 200, r.text
    user = r.json()["user"]
    assert "Vẽ hình:" in user and "Vũ trụ tối" in user and "ban ngày" in user
    assert "không ghi tên màu: navy #0F1B3D." in user
    assert "tĩnh" in user and "Tên component bắt buộc: Space" in user
    assert r.json()["system"].strip()
    assert env.chat.calls == [] and env.repo.rows == before and env.files.files == {}


async def test_draw_check_renders_with_the_projects_kit_and_stores_nothing():
    env = Env()
    env.rend.warnings = [CodeFinding("[S3] nét thiếu strokeLinecap", 1)]
    made = await env.create()
    before = dict(env.repo.rows)
    r = await env.call(made["asset_id"], "draw-check", reply=reply("Space", SPACE))
    assert r.status_code == 200, r.text
    body = r.json()
    assert body["code"].strip() == SPACE
    assert base64.b64decode(body["png_base64"]).startswith(b"PNG:Space")
    assert body["warnings"] == [{"message": "[S3] nét thiếu strokeLinecap", "line": 1}]
    assert env.rend.last["kit"] == phatsang_kit() and env.rend.last["detail"] == "medium"
    assert env.repo.rows == before and env.files.files == {}, "a check must not write anything"
    assert env.chat.calls == []


async def test_draw_check_errors_are_structured_422s_for_every_kind_and_store_nothing():
    env = Env()
    aid = (await env.create())["asset_id"]
    before = dict(env.repo.rows)
    broken = "export function Space() {\n  const d = 1;\n  BROKEN;\n  return null;\n}"
    cases = [
        ("không có code", "no_code", None, None),
        (reply("Planet", "export function Planet() { return null; }"), "wrong_name", 1,
         "1: > export function Planet() { return null; }"),
        (reply("Space", "const x = 1;"), "wrong_name", None, None),
        (reply("Space", broken), "render", 3, "2:     const d = 1;\n3: >   BROKEN;\n4:     return null;"),
    ]
    for text, kind, line, snippet in cases:
        r = await env.call(aid, "draw-check", reply=text)
        assert r.status_code == 422, (kind, r.text)
        detail = r.json()["detail"]
        assert detail["kind"] == kind and detail["line"] == line and detail["snippet"] == snippet, detail
        assert r.json()["error"] == detail["message"] and detail["message"]
    env.rend.findings = [CodeFinding("TS1005: '>' expected.", 2)]
    r = await env.call(aid, "draw-check", reply=reply("Space", broken))
    assert r.json()["detail"]["kind"] == "syntax" and r.json()["detail"]["line"] == 2
    env.rend.findings = [CodeFinding("[S1] màu #ff0000 không thuộc bảng màu", 4)]
    r = await env.call(aid, "draw-check", reply=reply("Space", broken))
    assert r.json()["detail"]["kind"] == "kit" and "4: >   return null;" in r.json()["detail"]["snippet"]
    env.rend.findings = [CodeFinding("dựng hình hỏng: lỗi khi chạy", None)]
    r = await env.call(aid, "draw-check", reply=reply("Space", broken))
    assert r.json()["detail"] == {
        "kind": "render", "message": "Bộ dựng từ chối code — dựng hình hỏng: lỗi khi chạy.",
        "line": None, "snippet": None}
    assert env.files.files == {} and env.repo.rows == before
    assert env.chat.calls == [], "a failed check must not retry through the model"


async def test_draw_apply_rechecks_then_saves_the_preview_and_bumps_the_version():
    env = Env()
    env.rend.warnings = [CodeFinding("[S3] nét thiếu strokeLinecap", 1)]
    aid = (await env.create())["asset_id"]
    r = await env.draw(aid)
    assert r.status_code == 200, r.text
    drawn = r.json()
    assert drawn["status"] == "drawn" and drawn["version"] == 1 and drawn["code"] == SPACE
    assert drawn["preview_path"] == f"/shared/{PROJECT}/storyboard/assets/{aid}/v1.png"
    assert env.files.files[drawn["preview_path"]].startswith(b"PNG:Space")
    assert drawn["warnings"] == [{"message": "[S3] nét thiếu strokeLinecap", "line": 1}]
    assert env.lib_repo.rows.keys() == {k for k in env.lib_repo.rows if k.startswith("builtin-")}, \
        "drawing must not add anything to the library"
    bad = await env.draw(aid, code="export function Space() { BROKEN }")
    assert bad.status_code == 422 and bad.json()["detail"]["kind"] == "render"
    renamed = await env.draw(aid, code="export function Cosmos() { return null; }")
    assert renamed.status_code == 422 and renamed.json()["detail"]["kind"] == "wrong_name"
    empty = await env.draw(aid, code="  ")
    assert empty.status_code == 422 and empty.json()["detail"]["kind"] == "no_code"
    after = (await env.client.get(f"{BASE}/{aid}")).json()
    assert after["version"] == 1 and after["code"] == SPACE
    assert list(env.files.files) == [drawn["preview_path"]]


async def test_preview_serves_the_current_png_and_is_404_before_the_first_drawing():
    env = Env()
    aid = (await env.create())["asset_id"]
    assert (await env.client.get(f"{BASE}/{aid}/preview")).status_code == 404
    await env.draw(aid)
    r = await env.client.get(f"{BASE}/{aid}/preview")
    assert r.status_code == 200 and r.headers["content-type"] == "image/png"
    assert r.headers["cache-control"] == "private, no-cache" and r.content.startswith(b"PNG:Space")
    assert (await env.client.get(f"{BASE}/AST-NOPE-001/preview")).status_code == 404
    evil = await env.client.get(f"/internal/v1/projects/..%2Fx/assets/{aid}/preview")
    assert evil.status_code in (400, 404)


async def test_draw_routes_need_a_valid_kit_and_a_style_and_a_known_asset():
    env = Env()
    aid = (await env.create())["asset_id"]
    for route, extra in (("draw-prompt", {}), ("draw-check", {"reply": reply("Space", SPACE)}),
                         ("draw-apply", {"code": SPACE})):
        r = await env.client.post(f"{BASE}/{aid}/{route}", json={"ref_id": REF, **extra})
        assert r.status_code == 400 and "kit" in r.json()["error"], route
        r = await env.client.post(f"{BASE}/{aid}/{route}", json={"kit": phatsang_kit(), **extra})
        assert r.status_code == 400, route
        r = await env.call("AST-NOPE-001", route, **extra)
        assert r.status_code == 404, route
        assert (await env.client.post(f"{BASE}/{aid}/{route}", content=b"{nope")).status_code == 400
    assert env.files.files == {}


async def test_the_old_draw_and_redraw_routes_are_gone():
    env = Env()
    aid = (await env.create())["asset_id"]
    for route in ("draw", "redraw"):
        assert (await env.call(aid, route)).status_code in (404, 405)


async def test_draw_prompt_uses_the_base_illustrations_code_as_an_exemplar():
    env = Env()
    base = await env.library.create(
        env.lib_repo.rows["builtin-Tooth"].with_(
            id="", name="Planet", code="export function Planet() { return null; }",
            folder_id="thien-nhien-thoi-tiet", builtin=False, kind="backdrop"), REF)
    made = await env.create(base_illustration_id=base.id)
    r = await env.call(made["asset_id"], "draw-prompt")
    assert r.status_code == 200 and "export function Planet()" in r.json()["system"]


async def test_a_base_illustration_of_another_kind_is_refused():
    env = Env()
    r = await env.client.post(BASE, json={**NEW_ASSET, "base_illustration_id": "builtin-Tooth"})
    assert r.status_code == 400 and "cùng loại" in r.json()["error"]


async def test_redraw_prompt_needs_a_drawing_and_carries_the_current_code_and_note():
    env = Env()
    aid = (await env.create())["asset_id"]
    r = await env.call(aid, "draw-prompt", redraw=True, note="thêm sao")
    assert r.status_code == 409
    await env.draw(aid)
    r = await env.call(aid, "draw-prompt", redraw=True, note="thêm sao")
    assert r.status_code == 200, r.text
    user = r.json()["user"]
    assert "Vẽ lại hình Space" in user and "thêm sao" in user and SPACE in user
    plain = (await env.call(aid, "draw-prompt", redraw=True)).json()["user"]
    assert "vẽ một phiên bản khác" in plain
    r = await env.draw(aid, code=SPACE_V2)
    assert r.json()["version"] == 2 and r.json()["code"] == SPACE_V2
    only = f"/shared/{PROJECT}/storyboard/assets/{aid}/v2.png"
    assert list(env.files.files) == [only], "old preview removed"


async def test_fix_prompt_carries_the_broken_code_and_the_line_numbered_error():
    env = Env()
    aid = (await env.create())["asset_id"]
    broken = "export function Space() {\n  BROKEN;\n}"
    error = {"kind": "syntax", "message": "Code lỗi cú pháp — dòng 2: TS1005: ';' expected.",
             "line": 2, "snippet": "2: >   BROKEN;"}
    r = await env.call(aid, "draw-prompt", fix_error={"code": broken, "error": error})
    assert r.status_code == 200, r.text
    user = r.json()["user"]
    assert user.startswith("Vẽ hình:") and "Code lần trước của bạn:" in user and broken in user
    assert "dòng 2: TS1005" in user and "số dòng tính trong code trên" in user
    await env.draw(aid)
    r = await env.call(aid, "draw-prompt", redraw=True, note="thêm sao",
                       fix_error={"code": broken, "error": error})
    user = r.json()["user"]
    assert "Code hiện tại:" in user and SPACE in user and "thêm sao" in user and broken in user
    no_code = {"kind": "no_code", "message": "Câu trả lời không có khối code tsx.", "line": None,
               "snippet": None}
    r = await env.call(aid, "draw-prompt", redraw=True, fix_error={"code": "", "error": no_code})
    assert "sai khuôn: Câu trả lời không có khối code tsx." in r.json()["user"]
    unlined = {"kind": "render", "message": "không dùng 'fetch'", "line": 7, "snippet": None}
    r = await env.call(aid, "draw-prompt", fix_error={"code": broken, "error": unlined})
    assert "dòng 7: không dùng 'fetch'" in r.json()["user"]
    for bad in ({"code": broken}, {"code": broken, "error": {**error, "kind": "nope"}},
                {"code": broken, "error": {**error, "message": " "}}):
        r = await env.call(aid, "draw-prompt", fix_error=bad)
        assert r.status_code == 400 and "fix_error" in r.json()["error"], bad
    assert env.chat.calls == []


async def test_approve_needs_a_drawing_then_adds_the_drawing_to_the_project_folder():
    env = Env()
    aid = (await env.create())["asset_id"]
    assert (await env.client.post(f"{BASE}/{aid}/approve", json={})).status_code == 409
    await env.draw(aid)
    r = await env.client.post(f"{BASE}/{aid}/approve", json={"project_name": "Phát sáng", "ref_id": REF})
    assert r.status_code == 200, r.text
    approved = r.json()
    assert approved["status"] == "approved" and approved["library_illustration_id"]
    assert any(f.id == "tu-du-an" and f.name == "Từ dự án" for f in env.lib_repo.folders)
    row = env.lib_repo.rows[approved["library_illustration_id"]]
    assert row.folder_id == "tu-du-an" and row.status == "approved" and row.kind == "backdrop"
    assert row.name == "Space7c1f2a9e" and row.title == "Space-7c1f2a9e"
    assert "Phát sáng" in row.description and "export function Space7c1f2a9e(" in row.code
    assert (await env.library.preview(row.id))[0].startswith(b"PNG:Space")


async def test_approve_without_to_library_creates_nothing_in_the_library():
    env = Env()
    aid = (await env.create(to_library=False))["asset_id"]
    await env.draw(aid)
    r = await env.client.post(f"{BASE}/{aid}/approve", json={})
    assert r.json()["status"] == "approved" and r.json()["library_illustration_id"] == ""
    assert not any(not k.startswith("builtin-") for k in env.lib_repo.rows)


async def test_approve_into_a_chosen_folder_and_the_exemplar_folder_is_refused():
    env = Env()
    aid = (await env.create(library_folder_id="boi-canh"))["asset_id"]
    await env.draw(aid)
    r = await env.client.post(f"{BASE}/{aid}/approve", json={})
    assert env.lib_repo.rows[r.json()["library_illustration_id"]].folder_id == "boi-canh"
    bad = (await env.create(library_folder_id="hinh-mau"))["asset_id"]
    await env.draw(bad)
    assert (await env.client.post(f"{BASE}/{bad}/approve", json={})).status_code == 422


async def test_unapprove_returns_to_drawn_and_keeps_the_library_drawing():
    env = Env()
    aid = (await env.create())["asset_id"]
    assert (await env.client.post(f"{BASE}/{aid}/unapprove")).status_code == 409
    await env.draw(aid)
    lib_id = (await env.client.post(f"{BASE}/{aid}/approve", json={})).json()["library_illustration_id"]
    r = await env.client.post(f"{BASE}/{aid}/unapprove")
    assert r.json()["status"] == "drawn" and r.json()["library_illustration_id"] == lib_id
    assert lib_id in env.lib_repo.rows


async def test_approving_again_updates_the_same_library_drawing():
    env = Env()
    aid = (await env.create())["asset_id"]
    await env.draw(aid)
    lib_id = (await env.client.post(f"{BASE}/{aid}/approve", json={})).json()["library_illustration_id"]
    await env.draw(aid, code=SPACE_V2)
    again = (await env.client.post(f"{BASE}/{aid}/approve", json={})).json()
    assert again["library_illustration_id"] == lib_id and env.lib_repo.rows[lib_id].version == 2
    assert "tint" in env.lib_repo.rows[lib_id].code


async def test_editing_a_drawn_asset_sets_it_back_and_delete_removes_the_preview_only():
    env = Env()
    aid = (await env.create())["asset_id"]
    await env.draw(aid)
    r = await env.client.put(f"{BASE}/{aid}", json={**NEW_ASSET, "portrayal": "Vũ trụ sáng"})
    assert r.json()["status"] == "planned" and r.json()["version"] == 1 and r.json()["code"]
    assert env.files.files
    assert (await env.client.delete(f"{BASE}/{aid}")).status_code == 204
    assert not env.files.files and (await env.client.get(f"{BASE}/{aid}")).status_code == 404


async def test_a_listed_asset_has_units_and_no_detail_and_is_not_drawn_until_it_has_one():
    env = Env()
    listed = await env.client.post(BASE, json={
        "concept_id": "C1", "name": "Space", "kind": "backdrop", "tier": "background",
        "units": ["VP-001", "VP-002"]})
    assert listed.status_code == 201, listed.text
    made = listed.json()
    assert made["units"] == ["VP-001", "VP-002"] and made["has_detail"] is False and made["portrayal"] == ""
    refused = await env.call(made["asset_id"], "draw-prompt")
    assert refused.status_code == 409 and refused.json()["code"] == "asset_no_detail"
    refused = await env.draw(made["asset_id"])
    assert refused.status_code == 409 and refused.json()["code"] == "asset_no_detail"
    assert env.chat.calls == [] and env.files.files == {}, "nothing may be drawn or saved"
    written = await env.client.put(f"{BASE}/{made['asset_id']}", json={
        **NEW_ASSET, "units": ["VP-001", "VP-002"]})
    assert written.status_code == 200 and written.json()["has_detail"] is True
    assert (await env.draw(made["asset_id"])).status_code == 200


async def test_editing_the_units_of_a_drawn_asset_sets_it_back_to_planned():
    env = Env()
    made = await env.create(units=["VP-001"])
    aid = made["asset_id"]
    await env.draw(aid)
    r = await env.client.put(f"{BASE}/{aid}", json={**NEW_ASSET, "units": ["VP-001", "VP-003"]})
    assert r.status_code == 200 and r.json()["status"] == "planned"
    assert r.json()["units"] == ["VP-001", "VP-003"]
    assert r.json()["version"] == 1 and r.json()["code"].strip() == SPACE
    again = await env.client.put(f"{BASE}/{aid}", json={**NEW_ASSET, "units": ["VP-001", "VP-003"]})
    assert again.json()["status"] == "planned"
    assert (await env.client.get(f"{BASE}/{aid}")).json()["units"] == ["VP-001", "VP-003"]


HAND = {
    "concept_id": "C2", "name": "Hand", "kind": "character", "tier": "support", "portrayal": "Bàn tay",
}


async def test_create_fills_the_breakdown_defaults_and_returns_the_computed_detail_level():
    env = Env()
    made = await env.create(**HAND, detail_level="silhouette")
    assert made["kind"] == "character" and made["closest_view"] == "medium"
    assert made["views"] == ["front"] and made["interactions"] == [] and made["articulation"] == []
    assert made["detail_level"] == "medium", "detail_level is computed, a sent value is ignored"


async def test_breakdown_fields_round_trip_and_a_close_view_raises_the_detail_level():
    env = Env()
    cup = await env.create(concept_id="C3", name="Cup", kind="prop", tier="background", portrayal="Cốc")
    hand = await env.create(**HAND, closest_view="extreme_close", views=["front", "three_quarter"],
                            interactions=[{"verb": "grip", "target": cup["asset_id"], "part": "ngón cái"}],
                            articulation=[{"part": "ngón cái", "pivot": "gốc ngón cái"}])
    assert hand["detail_level"] == "rich" and hand["closest_view"] == "extreme_close"
    assert hand["interactions"] == [{"verb": "grip", "target": cup["asset_id"], "part": "ngón cái"}]
    assert hand["views"] == ["front", "three_quarter"]
    assert hand["articulation"] == [{"part": "ngón cái", "pivot": "gốc ngón cái"}]
    assert (await env.client.get(f"{BASE}/{hand['asset_id']}")).json() == hand


async def test_breakdown_values_outside_the_vocabulary_are_refused_with_vietnamese_400s():
    env = Env()
    cases = [
        ({"kind": "figure"}, "kind"),
        ({"closest_view": "macro"}, "closest_view"),
        ({"interactions": [{"verb": "hug", "part": "tay"}]}, "thao tác \"hug\" không hợp lệ"),
        ({"interactions": [{"verb": "grip", "part": " "}]}, "thiếu part"),
        ({"interactions": [{"verb": "grip", "part": "tay", "target": "AST-NOPE-001"}]},
         "không phải tài sản khác của dự án"),
        ({"interactions": [{"verb": "grip", "part": "tay", "target": "cái cốc"}]}, "không phải mã tài sản"),
        ({"views": ["front", "sideways"]}, "góc nhìn \"sideways\" không hợp lệ"),
        ({"views": []}, "views không được rỗng"),
        ({"views": ["front", "front"]}, "bị lặp"),
        ({"articulation": [{"part": "ngón cái", "pivot": ""}]}, "thiếu pivot"),
    ]
    for change, message in cases:
        r = await env.client.post(BASE, json={**HAND, **change})
        assert r.status_code == 400 and message in r.json()["error"], (change, r.text)
    assert env.repo.rows == {}, "a refused asset must not be stored"


async def test_an_asset_cannot_target_itself():
    env = Env()
    hand = await env.create(**HAND)
    body = {**HAND, "interactions": [{"verb": "point", "target": hand["asset_id"], "part": "ngón trỏ"}]}
    r = await env.client.put(f"{BASE}/{hand['asset_id']}", json=body)
    assert r.status_code == 400 and "không phải tài sản khác" in r.json()["error"]


async def test_editing_a_breakdown_field_of_a_drawn_asset_sets_it_back_to_planned():
    env = Env()
    aid = (await env.create())["asset_id"]
    await env.draw(aid)
    r = await env.client.put(f"{BASE}/{aid}", json={**NEW_ASSET, "views": ["front", "side"]})
    assert r.status_code == 200 and r.json()["status"] == "planned" and r.json()["version"] == 1


async def test_the_base_illustration_must_use_the_same_drawer_as_the_asset_kind():
    env = Env()
    prop = await env.client.post(BASE, json={**HAND, "kind": "prop", "base_illustration_id": "builtin-Tooth"})
    assert prop.status_code == 201, prop.text
    graphic = await env.client.post(
        BASE, json={**HAND, "kind": "graphic", "base_illustration_id": "builtin-MeadowBackdrop"})
    assert graphic.status_code == 400 and "cùng loại bộ vẽ" in graphic.json()["error"]


async def test_an_approved_character_enters_the_library_as_a_figure_at_its_computed_detail_level():
    env = Env()
    aid = (await env.create(**HAND, closest_view="close"))["asset_id"]
    assert (await env.draw(aid, "export function Hand() { return null; }")).status_code == 200
    r = await env.client.post(f"{BASE}/{aid}/approve", json={"project_name": "Phát sáng", "ref_id": REF})
    assert r.status_code == 200, r.text
    row = env.lib_repo.rows[r.json()["library_illustration_id"]]
    assert row.kind == "figure" and row.detail_level == "rich"


async def test_drawing_an_asset_renders_a_turnaround_of_its_views_and_one_view_stays_a_single_image():
    env = Env()
    hand = "export function Hand() { return null; }"
    aid = (await env.create(**HAND, views=["front", "side", "back"]))["asset_id"]
    r = await env.call(aid, "draw-check", reply=reply("Hand", hand))
    assert r.status_code == 200, r.text
    assert env.rend.last["views"] == ("front", "side", "back"), "draw-check must render every view"
    assert (await env.draw(aid, hand)).status_code == 200
    assert env.rend.last["views"] == ("front", "side", "back"), "the saved preview must be the turnaround"
    single = (await env.create())["asset_id"]
    assert (await env.draw(single)).status_code == 200
    assert env.rend.last["views"] == ("front",)


async def attack_hand(env: Env) -> tuple[str, str]:
    """Một Key và một AttackHand kẹp Key bằng ngón cái: đạo cụ hạng phụ, cận cảnh, hai bộ phận, hai góc."""
    key = await env.create(concept_id="C3", name="Key", kind="prop", tier="background", portrayal="Chìa khoá")
    hand = await env.create(
        concept_id="C2", name="AttackHand", kind="prop", tier="support", closest_view="close",
        portrayal="Bàn tay kẻ tấn công", views=["front", "side"],
        interactions=[{"verb": "pinch", "target": key["asset_id"], "part": "thumb"}],
        articulation=[
            {"part": "thumb", "pivot": "gốc ngón cái"}, {"part": "index_finger", "pivot": "gốc ngón trỏ"}])
    return key["asset_id"], hand["asset_id"]


async def test_the_draw_prompt_carries_the_assets_build_block_and_names_the_target_asset():
    env = Env()
    _, aid = await attack_hand(env)
    r = await env.call(aid, "draw-prompt")
    assert r.status_code == 200, r.text
    system, user = r.json()["system"], r.json()["user"]
    assert "DỰNG: MỨC CHI TIẾT: KỸ (rich)" in system and "LOẠI: ĐẠO CỤ (prop)" in system
    assert "- thumb — điểm xoay: gốc ngón cái\n- index_finger — điểm xoay: gốc ngón trỏ" in system
    assert 'prop angle với các giá trị "front"|"side" (mặc định "front")' in system
    assert "Thao tác hình này làm: kẹp (pinch) Key bằng thumb." in user
    assert "Mức chi tiết khi vẽ: kỹ (rich)." in user
    assert "Góc cần có: front (chính diện), side (ngang)." in user


async def test_checking_a_drawing_passes_the_assets_detail_parts_and_views_to_the_checker():
    env = Env()
    _, aid = await attack_hand(env)
    code = "export function AttackHand() { return null; }"
    assert (await env.call(aid, "draw-check", reply=reply("AttackHand", code))).status_code == 200
    assert env.rend.last["detail"] == "rich"
    assert env.rend.last["parts"] == ("thumb", "index_finger") and env.rend.last["views"] == ("front", "side")
    assert (await env.draw(aid, code)).status_code == 200
    assert env.rend.last["parts"] == ("thumb", "index_finger"), "draw-apply checks the same build"


async def test_a_drawing_prompt_aimed_at_a_deleted_asset_is_refused_until_the_interaction_is_fixed():
    env = Env()
    key, aid = await attack_hand(env)
    assert (await env.client.delete(f"{BASE}/{key}")).status_code == 204
    r = await env.call(aid, "draw-prompt")
    assert r.status_code == 400 and f"{key} không còn trong dự án" in r.json()["error"]


async def test_enriched_fields_round_trip_and_the_type_sets_the_kind():
    env = Env()
    machine = await env.create(type="device", kind="backdrop", name="Machine", tier="hero",
                               portrayal="Máy", articulation=[{"part": "gear", "pivot": "center"}])
    assert (machine["type"], machine["group"], machine["kind"]) == ("device", "prop", "prop")
    part = await env.create(
        type="component", name="StateBox", parent_asset_id=machine["asset_id"],
        visual_rule_refs=["color_system"], states=[{"state_id": "idle", "description": "đứng yên"}])
    got = (await env.client.get(f"{BASE}/{part['asset_id']}")).json()
    assert got["parent_asset_id"] == machine["asset_id"] and got["visual_rule_refs"] == ["color_system"]
    assert got["states"] == [{"state_id": "idle", "description": "đứng yên", "views": ["front"]}]


async def test_bad_type_state_or_parent_is_a_400():
    env = Env()
    for extra in ({"type": "sprite"}, {"states": [{"state_id": "Bad", "description": "x"}]},
                  {"parent_asset_id": "AST-NOPE-001"}, {"parent_asset_id": "máy"}):
        assert (await env.client.post(BASE, json={**NEW_ASSET, **extra})).status_code == 400, extra


async def test_drawing_a_type_that_needs_moving_parts_without_articulation_is_a_409():
    env = Env()
    made = await env.create(type="device", name="Machine", tier="hero")
    r = await env.call(made["asset_id"], "draw-prompt")
    assert r.status_code == 409 and r.json()["code"] == "asset_no_articulation"


async def test_editing_the_states_of_a_drawn_asset_sends_it_back_to_planned():
    env = Env()
    made = await env.create()
    assert (await env.draw(made["asset_id"])).status_code == 200
    r = await env.client.put(f"{BASE}/{made['asset_id']}", json={
        **NEW_ASSET, "states": [{"state_id": "night", "description": "đêm"}]})
    assert r.status_code == 200 and r.json()["status"] == "planned"


TWO_STATES = [{"state_id": "open", "description": "mở"}, {"state_id": "closed", "description": "đóng"}]
DOOR_FULL = (
    "export function Door({state, ...fig}) { return <Figure {...fig} size vw vh>"
    "{state === 'open' ? <g/> : state === 'closed' ? <g/> : null}</Figure>; }")
DOOR_NO_CLOSED = (
    "export function Door({state, ...fig}) { return <Figure {...fig} size vw vh>"
    "{state === 'open' ? <g/> : null}</Figure>; }")


async def test_code_check_reports_each_asset_and_changes_nothing():
    env = Env()
    kit = {"concept_id": "C1", "kind": "prop", "tier": "support", "portrayal": "Cửa", "states": TWO_STATES}
    full = await env.create(**kit, name="Door")
    short = await env.create(**kit, name="Gate")
    blank = await env.create(**kit, name="Wall")
    for aid, name, code in ((full["asset_id"], "Door", DOOR_FULL),
                            (short["asset_id"], "Gate", DOOR_NO_CLOSED.replace("Door", "Gate"))):
        env.repo.rows[(PROJECT, aid)] = env.repo.rows[(PROJECT, aid)].with_(code=code)
    before = dict(env.repo.rows)

    r = await env.client.get(f"{BASE}/code-check")

    assert r.status_code == 200
    rows = {x["asset_id"]: x for x in r.json()["assets"]}
    assert rows[full["asset_id"]]["status"] == "ok"
    assert rows[full["asset_id"]]["states"] == {"found": 2, "required": 2}
    assert rows[full["asset_id"]]["errors"] == []
    bad = rows[short["asset_id"]]
    assert bad["status"] == "has_errors" and bad["states"] == {"found": 1, "required": 2}
    assert any("closed" in e for e in bad["errors"])
    assert rows[blank["asset_id"]]["status"] == "not_drawn"
    assert rows[blank["asset_id"]]["states"] == {"found": 0, "required": 2}
    assert env.repo.rows == before


async def test_code_check_of_a_project_without_assets_is_empty():
    env = Env()
    r = await env.client.get(f"{BASE}/code-check")
    assert r.status_code == 200 and r.json() == {"assets": []}


DOOR_WITH_LEAF = DOOR_FULL.replace("<g/> :", '<Part name="leaf"><g/></Part> :', 1)


async def _doors(env):
    """Ba tài sản có trạng thái: một có code đủ (kèm Part "leaf"), một thiếu "closed", một chưa vẽ."""
    kit = {"concept_id": "C1", "kind": "prop", "tier": "support", "portrayal": "Cửa", "states": TWO_STATES}
    full = (await env.create(**kit, name="Door"))["asset_id"]
    short = (await env.create(**kit, name="Gate"))["asset_id"]
    blank = (await env.create(**kit, name="Wall"))["asset_id"]
    for aid, code in ((full, DOOR_WITH_LEAF), (short, DOOR_NO_CLOSED.replace("Door", "Gate"))):
        env.repo.rows[(PROJECT, aid)] = env.repo.rows[(PROJECT, aid)].with_(code=code, version=3)
    return full, short, blank


async def test_production_check_names_missing_parts_and_states_agrees_with_code_check_and_writes_nothing():
    env = Env()
    full, short, blank = await _doors(env)
    before = dict(env.repo.rows)
    wanted = {"parts": ["leaf", "hinge"], "states": ["open", "closed", "night"]}

    r = await env.client.post(f"{BASE}/production-check", json={"assets": [
        {"asset_id": full, **wanted}, {"asset_id": short, **wanted}, {"asset_id": blank, **wanted},
        {"asset_id": "AST-GHOST-001", **wanted}]})

    assert r.status_code == 200, r.text
    rows = {x["asset_id"]: x for x in r.json()["assets"]}
    checked = {x["asset_id"]: x for x in (await env.client.get(f"{BASE}/code-check")).json()["assets"]}
    for aid in (full, short, blank):
        assert rows[aid]["found"] is True
        assert rows[aid]["code_status"] == checked[aid]["status"], "must agree with code-check"
        assert rows[aid]["style_errors"] == checked[aid]["errors"]
    assert rows[full] == {
        "asset_id": full, "found": True, "version": 3, "asset_status": "planned",
        "code_status": checked[full]["status"], "style_errors": checked[full]["errors"],
        "parts_missing": ["hinge"], "states_missing": ["night"], "pairs_missing": [],
        "own_background": None, "coverage": None}
    assert rows[short]["code_status"] == "has_errors"
    assert rows[short]["parts_missing"] == ["leaf", "hinge"]
    assert rows[short]["states_missing"] == ["closed", "night"]
    assert rows[blank]["code_status"] == "not_drawn" and rows[blank]["version"] == 0
    assert rows[blank]["parts_missing"] == ["leaf", "hinge"]
    assert rows[blank]["states_missing"] == ["open", "closed", "night"]
    assert rows["AST-GHOST-001"] == {
        "asset_id": "AST-GHOST-001", "found": False, "version": 0, "asset_status": "", "code_status": "",
        "style_errors": [], "parts_missing": [], "states_missing": [], "pairs_missing": [],
        "own_background": None, "coverage": None}
    assert env.repo.rows == before and env.files.files == {}, "production-check must not write anything"
    assert env.chat.calls == [] and env.rend.calls == [], "production-check must not call a model or render"


async def test_production_check_refuses_bad_bodies_and_malformed_asset_ids_with_400():
    env = Env()
    url = f"{BASE}/production-check"
    assert (await env.client.post(url, content=b"{nope")).status_code == 400
    assert (await env.client.post(url, json={})).status_code == 400
    assert (await env.client.post(url, json={"assets": [{"parts": ["a"]}]})).status_code == 400
    assert (await env.client.post(url, json={"assets": [{"asset_id": "A", "parts": [1]}]})).status_code == 400
    r = await env.client.post(url, json={"assets": [{"asset_id": "not-an-asset"}]})
    assert r.status_code == 400 and "not-an-asset" in r.json()["error"]
    assert (await env.client.post(url, json={"assets": []})).json() == {"assets": []}


async def _drawn_space(env):
    """Một nền đã vẽ (có code, ảnh, phiên bản 1) và đã duyệt."""
    aid = (await env.create())["asset_id"]
    assert (await env.draw(aid)).status_code == 200
    return aid


async def test_snapshot_copies_code_and_preview_into_the_locked_version_folder(tmp_path):
    env = Env(tmp_path)
    space = await _drawn_space(env)
    asset = env.repo.rows[(PROJECT, space)]

    r = await env.client.post(f"{BASE}/snapshot", json={
        "version": 2, "assets": [{"asset_id": space, "version": asset.version}]})

    assert r.status_code == 200, r.text
    assert r.json() == {"assets": [{
        "asset_id": space, "file_path": f"asset-production/v2/{space}.tsx",
        "preview_path": f"asset-production/v2/{space}.png"}]}
    folder = tmp_path / PROJECT / "asset-production"
    assert (folder / "v2" / f"{space}.tsx").read_bytes() == asset.code.encode("utf-8")
    assert (folder / "v2" / f"{space}.png").read_bytes() == env.files.read(asset.preview_path)
    assert sorted(p.name for p in folder.iterdir()) == ["v2"], "the temporary folder must be gone"


async def test_snapshot_replaces_a_leftover_folder_of_the_same_version(tmp_path):
    env = Env(tmp_path)
    space = await _drawn_space(env)
    leftover = tmp_path / PROJECT / "asset-production" / "v1"
    leftover.mkdir(parents=True)
    (leftover / "AST-OLD-001.tsx").write_text("stale")

    r = await env.client.post(
        f"{BASE}/snapshot", json={"version": 1, "assets": [{"asset_id": space, "version": 1}]})

    assert r.status_code == 200, r.text
    assert sorted(p.name for p in leftover.iterdir()) == [f"{space}.png", f"{space}.tsx"]
    assert sorted(p.name for p in leftover.parent.iterdir()) == ["v1"]


async def test_snapshot_with_a_changed_missing_or_undrawn_asset_is_a_409_and_writes_nothing(tmp_path):
    env = Env(tmp_path)
    space = await _drawn_space(env)
    blank = (await env.create(name="Sky"))["asset_id"]
    before = dict(env.repo.rows)

    r = await env.client.post(f"{BASE}/snapshot", json={"version": 1, "assets": [
        {"asset_id": space, "version": 2}, {"asset_id": blank, "version": 0},
        {"asset_id": "AST-GHOST-001", "version": 1}]})

    assert r.status_code == 409, r.text
    body = r.json()
    assert body["code"] == "asset_changed" and body["error"]
    assert body["assets"] == [
        {"asset_id": space, "expected": 2, "actual": 1},
        {"asset_id": blank, "expected": 0, "actual": 0},
        {"asset_id": "AST-GHOST-001", "expected": 1, "actual": 0}]
    assert not (tmp_path / PROJECT).exists(), "a refused snapshot must not write any file"
    assert env.repo.rows == before


async def test_snapshot_of_an_asset_without_a_preview_or_whose_preview_file_is_gone_is_a_409(tmp_path):
    env = Env(tmp_path)
    space = await _drawn_space(env)
    body = {"version": 1, "assets": [{"asset_id": space, "version": 1}]}

    def gone(path):
        raise FileNotFoundError(path)

    env.files.read = gone
    r = await env.client.post(f"{BASE}/snapshot", json=body)
    assert r.status_code == 409 and r.json()["assets"] == [{"asset_id": space, "expected": 1, "actual": 1}]
    env.repo.rows[(PROJECT, space)] = env.repo.rows[(PROJECT, space)].with_(preview_path="")
    assert (await env.client.post(f"{BASE}/snapshot", json=body)).status_code == 409
    assert not (tmp_path / PROJECT).exists()


async def test_snapshot_refuses_bad_bodies_versions_and_asset_ids_with_400(tmp_path):
    env = Env(tmp_path)
    space = await _drawn_space(env)
    url = f"{BASE}/snapshot"
    good = [{"asset_id": space, "version": 1}]
    assert (await env.client.post(url, content=b"{nope")).status_code == 400
    assert (await env.client.post(url, json={"assets": good})).status_code == 400
    assert (await env.client.post(url, json={"version": "2", "assets": good})).status_code == 400
    assert (await env.client.post(url, json={"version": True, "assets": good})).status_code == 400
    assert (await env.client.post(url, json={"version": 0, "assets": good})).status_code == 400
    assert (await env.client.post(url, json={"version": 1, "assets": [{"asset_id": "bad", "version": 1}]})
            ).status_code == 400
    assert (await env.client.post(url, json={"version": 1, "assets": good + good})).status_code == 400
    assert not (tmp_path / PROJECT).exists()


def test_a_failed_write_leaves_the_previous_version_folder_and_no_temporary_folder(tmp_path, monkeypatch):
    files = AssetProductionFiles(tmp_path)
    files.write_version(PROJECT, 1, [("AST-SPACE-001", "first", b"PNG1")])
    folder = tmp_path / PROJECT / "asset-production"

    def broken_write(self, data):
        raise OSError("disk full")

    monkeypatch.setattr("pathlib.Path.write_bytes", broken_write)
    with pytest.raises(OSError, match="disk full"):
        files.write_version(PROJECT, 1, [("AST-SPACE-001", "second", b"PNG2")])
    monkeypatch.undo()
    assert sorted(p.name for p in folder.iterdir()) == ["v1"]
    assert (folder / "v1" / "AST-SPACE-001.tsx").read_text() == "first"


async def test_the_new_fields_round_trip_and_a_put_replaces_them():
    env = Env()
    hand = await env.create(
        name="Hand", kind="prop", type="device", articulation=[{"part": "f", "pivot": "c"}])
    body = {
        "name": "Chart", "type": "chart", "views": ["front", "side"], "appearance": " cột xanh ",
        "scale": {"ref": hand["asset_id"], "ratio": 0.5}, "anchor": "center", "facing": "viewer",
        "content": [{"slot": "axis_x", "text": "Thời gian"}],
        "states": [{"state_id": "idle", "description": "yên"},
                   {"state_id": "up", "description": "tăng", "views": ["side"]},
                   {"state_id": "down", "description": "giảm"}],
    }
    chart = await env.create(**body)
    got = (await env.client.get(f"{BASE}/{chart['asset_id']}")).json()
    assert got["appearance"] == "cột xanh" and got["scale"] == {"ref": hand["asset_id"], "ratio": 0.5}
    assert (got["anchor"], got["facing"]) == ("center", "viewer") and got["backdrop_layout"] is None
    assert got["content"] == [{"slot": "axis_x", "text": "Thời gian"}]
    assert [s["views"] for s in got["states"]] == [["front", "side"], ["side"], ["front"]]
    put = await env.client.put(f"{BASE}/{chart['asset_id']}", json={**NEW_ASSET, **body, "scale": None,
                                                                   "content": None, "anchor": ""})
    assert put.status_code == 200, put.text
    assert put.json()["scale"] == {"ref": "", "ratio": 0} and put.json()["content"] == []
    assert put.json()["anchor"] == ""


async def test_a_backdrop_gets_center_and_none_and_its_layout_round_trips():
    env = Env()
    layout = {"layers": [{"layer": "far", "description": "núi"}, {"layer": "near", "description": "cỏ"}],
              "horizon": "middle", "free_zones": ["center", "lower_center"]}
    created = await env.create(backdrop_layout=layout)
    assert (created["anchor"], created["facing"]) == ("center", "none")
    assert created["backdrop_layout"] == layout
    assert (await env.create(backdrop_layout=None))["backdrop_layout"] is None


@pytest.mark.parametrize(("extra", "words"), [
    ({"anchor": "middle"}, 'anchor "middle" không hợp lệ'),
    ({"facing": "up"}, 'facing "up" không hợp lệ'),
    ({"scale": {"ref": "AST-NOPE-001", "ratio": 1}}, 'scale.ref "AST-NOPE-001" không phải tài sản khác'),
    ({"scale": {"ref": "", "ratio": 1}}, "scale.ratio phải là 0"),
    ({"backdrop_layout": {"layers": [{"layer": "ground", "description": "đất"}], "horizon": "low"}},
     'lớp phông "ground" không hợp lệ'),
    ({"backdrop_layout": {}}, "cần ít nhất một lớp"),
    ({"content": [{"slot": "label", "text": "OK"}]}, "content chỉ dùng cho tài sản nhóm"),
    ({"views": ["front"], "states": [{"state_id": "idle", "description": "yên"},
                                     {"state_id": "on", "description": "bật", "views": ["side"]}]},
     'góc "side" không nằm trong views'),
])
async def test_wrong_new_values_are_a_400_with_a_vietnamese_message(extra, words):
    env = Env()
    r = await env.client.post(BASE, json={**NEW_ASSET, **extra})
    assert r.status_code == 400 and words in r.json()["error"], r.text


async def test_the_scale_ref_must_be_another_asset_of_the_same_project():
    env = Env()
    space = await env.create()
    r = await env.client.put(
        f"{BASE}/{space['asset_id']}", json={**NEW_ASSET, "scale": {"ref": space["asset_id"], "ratio": 1}})
    assert r.status_code == 400 and "chính tài sản này" in r.json()["error"]
    other = await env.client.post(
        "/internal/v1/projects/p-other/assets", json={**NEW_ASSET, "name": "Moon"})
    foreign = {"ref": other.json()["asset_id"], "ratio": 1}
    r = await env.client.post(BASE, json={**NEW_ASSET, "scale": foreign})
    assert r.status_code == 400 and "không phải tài sản khác của dự án này" in r.json()["error"]


async def test_an_asset_that_is_the_scale_ref_of_another_cannot_be_deleted():
    env = Env()
    hand = await env.create(name="Hand")
    cup = await env.create(name="Cup", scale={"ref": hand["asset_id"], "ratio": 0.2})
    r = await env.client.delete(f"{BASE}/{hand['asset_id']}")
    assert r.status_code == 409 and r.json()["code"] == "asset_in_use"
    assert cup["asset_id"] in r.json()["error"]
    assert (await env.client.get(f"{BASE}/{hand['asset_id']}")).status_code == 200
    assert (await env.client.delete(f"{BASE}/{cup['asset_id']}")).status_code == 204
    assert (await env.client.delete(f"{BASE}/{hand['asset_id']}")).status_code == 204



# --- ô góc × trạng thái, lớp phông và ô chữ ở kiểm code và lượt vẽ -------------------------------------

#: Cửa hai góc front, side và ba trạng thái; "lit" chỉ khai ở front: bốn ô trên sáu.
DOOR_MATRIX = {
    "concept_id": "C1", "kind": "prop", "tier": "support", "portrayal": "Cửa", "views": ["front", "side"],
    "states": [{"state_id": "idle", "description": "nghỉ"},
               {"state_id": "open", "description": "mở", "views": ["front"]},
               {"state_id": "lit", "description": "sáng", "views": ["front"]}],
}
DOOR_MATRIX_CODE = (
    "export function Door({state, angle, ...fig}) { return <Figure {...fig} size vw vh>"
    "{angle === 'side' ? <g/> : angle === 'front' ? <g/> : null}"
    "{state === 'idle' ? <g/> : state === 'open' ? <g/> : null}</Figure>; }")


async def test_code_check_counts_the_declared_view_state_cells_and_names_the_missing_ones():
    env = Env()
    full = (await env.create(**DOOR_MATRIX, name="Door"))["asset_id"]
    blank = (await env.create(**DOOR_MATRIX, name="Gate"))["asset_id"]
    env.repo.rows[(PROJECT, full)] = env.repo.rows[(PROJECT, full)].with_(code=DOOR_MATRIX_CODE)
    before = dict(env.repo.rows)

    rows = {x["asset_id"]: x for x in (await env.client.get(f"{BASE}/code-check")).json()["assets"]}

    assert rows[full]["pairs"] == {"found": 3, "required": 4}
    assert rows[full]["pairs_missing"] == [{"view": "front", "state": "lit"}]
    assert rows[full]["layers_missing"] == []
    assert rows[blank]["pairs"] == {"found": 0, "required": 4} and len(rows[blank]["pairs_missing"]) == 4
    assert env.repo.rows == before


async def test_code_check_of_a_backdrop_names_the_layers_its_code_does_not_draw():
    env = Env()
    layout = {"layers": [{"layer": "sky", "description": "trời"}, {"layer": "near", "description": "đồi"}],
              "horizon": "low", "free_zones": ["center"]}
    aid = (await env.create(backdrop_layout=layout))["asset_id"]
    code = "export function Space({layer}) { return layer === 'sky' ? <rect/> : null; }"
    env.repo.rows[(PROJECT, aid)] = env.repo.rows[(PROJECT, aid)].with_(code=code)
    row = (await env.client.get(f"{BASE}/code-check")).json()["assets"][0]
    assert row["layers_missing"] == ["near"]
    assert row["pairs"] == {"found": 0, "required": 0} and row["pairs_missing"] == []


async def test_production_check_reads_backdrop_parts_as_layer_names_and_its_only_state_as_drawn():
    env = Env()
    layout = {"layers": [{"layer": "far", "description": "sao"}, {"layer": "mid", "description": "tinh vân"}],
              "horizon": "none", "free_zones": ["center"]}
    aid = (await env.create(
        backdrop_layout=layout, states=[{"state_id": "base_space", "description": "nghỉ"}]))["asset_id"]
    code = "export function Space({layer}) { return layer === 'far' ? <rect/> : null; }"
    env.repo.rows[(PROJECT, aid)] = env.repo.rows[(PROJECT, aid)].with_(code=code)

    r = await env.client.post(f"{BASE}/production-check", json={"assets": [
        {"asset_id": aid, "parts": ["far", "mid"], "states": ["base_space", "storm"]}]})

    assert r.status_code == 200, r.text
    row = r.json()["assets"][0]
    assert row["parts_missing"] == ["mid"], "a backdrop layer counts when the code names it, without <Part>"
    assert row["states_missing"] == ["storm"], "only an undeclared state must be in the code"


async def test_production_check_names_the_asked_cells_the_code_does_not_have():
    env = Env()
    aid = (await env.create(**DOOR_MATRIX, name="Door"))["asset_id"]
    env.repo.rows[(PROJECT, aid)] = env.repo.rows[(PROJECT, aid)].with_(code=DOOR_MATRIX_CODE)
    pairs = [{"view": "side", "state": "idle"}, {"view": "front", "state": "lit"}]
    r = await env.client.post(
        f"{BASE}/production-check", json={"assets": [{"asset_id": aid, "pairs": pairs}]})
    assert r.status_code == 200, r.text
    assert r.json()["assets"][0]["pairs_missing"] == [{"view": "front", "state": "lit"}]
    bad = await env.client.post(f"{BASE}/production-check", json={"assets": [
        {"asset_id": aid, "pairs": [{"view": "diagonal", "state": "idle"}]}]})
    assert bad.status_code == 400 and "diagonal" in bad.json()["error"]


async def test_drawing_hands_the_declared_cells_and_content_slots_to_the_renderer():
    env = Env()
    aid = (await env.create(**DOOR_MATRIX, name="Door"))["asset_id"]
    assert (await env.draw(aid, DOOR_MATRIX_CODE)).status_code == 200
    assert env.rend.last["cells"] == (
        ("front", "idle"), ("side", "idle"), ("front", "open"), ("front", "lit"))
    chart = (await env.create(
        concept_id="C2", name="Chart", type="chart", tier="support", portrayal="Biểu đồ",
        content=[{"slot": "title", "text": "Doanh thu"}]))["asset_id"]
    assert (await env.draw(chart, "export function Chart() { return null; }")).status_code == 200
    assert env.rend.last["slots"] == ("title",) and "title" in env.rend.last["parts"]
