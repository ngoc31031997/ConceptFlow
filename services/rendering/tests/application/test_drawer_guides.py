"""Hướng dẫn bộ vẽ: ghép `{{helpers}}` vào prompt gửi cho model giả, sửa, khôi phục, khởi động lại."""

from __future__ import annotations

import json
import shutil
from dataclasses import replace

import pytest

from application.drawer_guides import DrawerGuides
from application.illustration_drawer import DrawRequest, IllustrationDrawer
from application.illustration_library import IllustrationLibrary
from application.materials import Materials
from domain.drawer_prompts import (
    DrawerGuideBuildError,
    DrawerGuideNotFoundError,
    InvalidDrawerGuideError,
    system_guide_texts,
)
from domain.illustration import DrawerPromptError, IllustrationKind
from domain.kits import load_skeletons, load_vocabulary
from domain.material import system_materials
from tests.drawer_guide_fakes import REMOTION_DIR, seeded_guides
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

MOTO = "export function Motorbike({color = '#E8453C', ...fig}) { return null; }"
GROUP_LINES = (
    "  bề mặt: matte (mờ), glossy (bóng), plastic (nhựa), rubber (cao su), ceramic (sứ, gốm men)",
    "  kim loại: metal (vàng, đồng, thép, bạc đều là metal, phân biệt bằng color)",
    "  trong suốt: glass (kính), ice (băng), crystal (pha lê, đá quý), liquid (nước, chất lỏng)",
    "  sinh vật: skin (da người, da vật), fur (lông thú), feather (lông vũ), scales (vảy), "
    "bone (xương, ngà, vỏ ốc), organic (thịt, mô, quả), leaf (lá, cánh hoa)",
    "  vật liệu: fabric (vải), leather (da thuộc), paper (giấy, sách, bản đồ), cardboard (bìa các-tông), "
    "wood (gỗ), stone (đá), clay (đất nung, gốm mộc), concrete (bê tông), brick (gạch)",
    "  tự nhiên: sand (cát), soil (đất), snow (tuyết), smoke (khói, mây, sương)",
    "  phát sáng: emissive (đèn, màn hình, mặt trời), fire (lửa, than hồng)",
)


def make_drawer(guides: DrawerGuides) -> tuple[IllustrationDrawer, ScriptedChat]:
    refs = FakeReferences()
    library = IllustrationLibrary(FakeRepo(), FakeFiles(), FakeRenderer(), refs)
    chat = ScriptedChat([reply("Motorbike", MOTO)])
    return IllustrationDrawer(library, chat, FakePrompts(), refs, guides, 1000), chat


async def drawn_system_prompt(guides: DrawerGuides, kind: IllustrationKind = IllustrationKind.FIGURE) -> str:
    drawer, chat = make_drawer(guides)
    await drawer.draw(DrawRequest(description="xe máy đỏ", folder_id="phuong-tien", ref_id=REF, kind=kind))
    return chat.calls[0]["system"]


async def test_the_figure_prompt_sent_to_the_model_lists_every_material_bone_mood_view_and_motion():
    system = await drawn_system_prompt(seeded_guides()[0])
    # Bảng vật liệu: đúng mẫu đã duyệt, nhóm theo thứ tự cố định, ngay sau câu giới thiệu.
    assert "\n".join(GROUP_LINES) in system
    assert "không bằng tên mới:\n" + GROUP_LINES[0] in system
    assert "\nTuỳ chọn: depth" in system
    for material in system_materials():
        assert f"{material.name} ({material.profile.ai_description})" in system, material.name
    assert len(system_materials()) == 32
    # Bộ xương: đủ sáu bộ, mỗi xương ghi gốc hoặc cha của nó, theo thứ tự trong file.
    skeletons = load_skeletons(REMOTION_DIR)
    assert list(skeletons) == ["humanoid", "quadruped", "bird", "fish", "insect", "worm"]
    for name, bones in skeletons.items():
        line = "  " + name + ": " + ", ".join(
            f"{bone} (gốc)" if parent is None else f"{bone} (gắn vào {parent})"
            for bone, parent in bones.items())
        assert line in system, name
    vocabulary = load_vocabulary(REMOTION_DIR)
    assert f"type Mood — CHỈ một trong các giá trị: {', '.join(vocabulary['MOODS'])}. " in system
    assert "neutral, happy, sad, worried, surprised, pain, angry" in system
    assert "view CHỈ là một trong: outside, cutaway, exploded." in system
    assert "motion của <Part> CHỈ là một trong: rotate, hinge, slide, none." in system
    assert "{{" + "materials}}" not in system and "{{skeletons}}" not in system


async def test_the_backdrop_prompt_gets_the_backdrop_guide_unchanged():
    system = await drawn_system_prompt(seeded_guides()[0], IllustrationKind.BACKDROP)
    assert system_guide_texts()["backdrop"] in system
    assert "bề mặt:" not in system


async def test_a_material_the_creator_adds_or_edits_reaches_the_next_draw():
    guides, _, materials = seeded_guides()
    await Materials(materials).create({
        "name": "velvet", "label": "Nhung", "group": "material", "ai_description": "vải nhung",
        "specular_channel": "none", "specular_scale": 0, "texture_channel": "fabric", "texture_scale": 0.8,
        "grain_frequency": 1.1, "thin": False, "emissive": False})
    paper = materials.rows["paper"]
    materials.rows["paper"] = replace(paper, profile=replace(paper.profile, ai_description="giấy báo"))
    system = await drawn_system_prompt(guides)
    assert "brick (gạch), velvet (vải nhung)" in system
    assert "paper (giấy báo)" in system


async def test_the_creators_template_is_what_the_model_reads():
    guides, _, _ = seeded_guides()
    await guides.update("figure", {"template_text": "CHỈ: {{materials}}\nXƯƠNG:\n{{skeletons}}"})
    system = await drawn_system_prompt(guides)
    assert "CHỈ:   bề mặt: matte (mờ)" in system and "\n  worm: seg1 (gốc)" in system
    assert "<Figure" not in system


async def test_a_variable_that_cannot_be_built_stops_the_draw_with_a_vietnamese_error(tmp_path):
    kit_dir = tmp_path / "src" / "conceptflow-mini"
    kit_dir.mkdir(parents=True)
    shutil.copy(REMOTION_DIR / "src" / "conceptflow-mini" / "skeletons.json", kit_dir / "skeletons.json")
    (kit_dir / "vocabulary.json").write_text(
        json.dumps({"MOODS": ["neutral"]}), encoding="utf-8")
    guides, _, _ = seeded_guides(tmp_path)
    drawer, chat = make_drawer(guides)
    with pytest.raises(DrawerPromptError, match="vocabulary.json không có danh sách MECHANISM_VIEWS"):
        await drawer.draw(DrawRequest(description="xe", folder_id="phuong-tien", ref_id=REF))
    assert chat.calls == [], "the model is not called with a partial guide"

    broken, _, materials = seeded_guides()
    materials.rows = {}
    with pytest.raises(DrawerGuideBuildError, match="Bảng vật liệu trống"):
        await broken.helpers(IllustrationKind.FIGURE)


async def test_update_rejects_unknown_variables_missing_materials_and_unknown_kinds():
    guides, repo, _ = seeded_guides()
    before = dict(repo.rows)
    with pytest.raises(InvalidDrawerGuideError, match=r"\{\{colors\}\}.*\{\{materials\}\}, \{\{skel"):
        await guides.update("figure", {"template_text": "{{materials}} {{colors}}"})
    with pytest.raises(InvalidDrawerGuideError, match="phải có"):
        await guides.update("figure", {"template_text": "không có vật liệu"})
    with pytest.raises(InvalidDrawerGuideError):
        await guides.update("backdrop", {"template_text": "{{moods}}"})
    with pytest.raises(InvalidDrawerGuideError, match="đối tượng JSON"):
        await guides.update("figure", ["x"])
    with pytest.raises(DrawerGuideNotFoundError):
        await guides.update("poster", {"template_text": "{{materials}}"})
    with pytest.raises(DrawerGuideNotFoundError):
        await guides.reset("poster")
    assert repo.rows == before


async def test_reset_puts_back_the_system_text_and_a_restart_keeps_the_creators_edit():
    guides, repo, _ = seeded_guides()
    edited = await guides.update("figure", {"template_text": "Vật liệu:\n{{materials}}"})
    assert not edited.is_default and edited.to_json()["variables"][0] == "materials"
    # Khởi động lại với bản gốc mới: system_text làm mới, mẫu của Creator giữ nguyên.
    repo.seed_now({**system_guide_texts(), "figure": system_guide_texts()["figure"] + "\nDòng mới."})
    after_restart = {g.kind: g for g in await guides.list()}
    assert after_restart["figure"].template_text == "Vật liệu:\n{{materials}}"
    assert after_restart["figure"].system_text.endswith("Dòng mới.")
    assert after_restart["backdrop"].is_default
    reset = await guides.reset("figure")
    assert reset.is_default and reset.template_text.endswith("Dòng mới.")


async def test_a_restart_with_a_new_system_text_updates_a_guide_the_creator_never_edited():
    guides, repo, _ = seeded_guides()
    new_figure = system_guide_texts()["figure"] + "\nDòng mới."
    repo.seed_now({**system_guide_texts(), "figure": new_figure})
    figure = {g.kind: g for g in await guides.list()}["figure"]
    assert figure.template_text == figure.system_text == new_figure and figure.is_default
