"""Route tài sản dự án: use case thật chạy trên kho, ảnh, bộ dựng và model giả."""

from __future__ import annotations

import base64

import httpx
from fastapi import FastAPI

from adapters.http.project_assets import create_project_asset_router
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
from tests.project_asset_fakes import FakeAssetFiles, FakeAssetRepo

PROJECT = "7c1f2a9e-1111-2222-3333-444455556666"
BASE = f"/internal/v1/projects/{PROJECT}/assets"
SPACE = "export function Space() { return null; }"
SPACE_V2 = "export function Space({tint}) { return null; }"
NEW_ASSET = {
    "concept_id": "C1", "name": "Space", "kind": "backdrop", "tier": "background",
    "portrayal": "Vũ trụ tối", "must_not_imply": ["ban ngày"], "palette_tokens": ["navy"],
}


class Env:
    def __init__(self):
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
        use_case = ProjectAssets(self.repo, self.files, self.library, drawer)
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
    r = await env.call(made["asset_id"], "draw-prompt")
    assert r.status_code == 200, r.text
    user = r.json()["user"]
    assert "Vẽ hình:" in user and "Vũ trụ tối" in user and "ban ngày" in user and "navy" in user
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
    assert got["states"] == [{"state_id": "idle", "description": "đứng yên"}]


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
