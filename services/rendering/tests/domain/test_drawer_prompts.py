"""Biến và đoạn chữ của prompt bộ vẽ; domain thư viện hình."""

from __future__ import annotations

from pathlib import Path

import pytest

from domain import drawer_prompts as dp
from domain.illustration import (
    BUILTIN_DETAIL,
    DetailLevel,
    IllustrationKind,
    builtin_illustrations,
    exemplar_copy_name,
    normalize_tags,
    rename_export,
    system_folders,
    tier_for_detail,
)
from domain.material import GROUPS, Material, MaterialProfile
from domain.project_asset import (
    AssetArticulation,
    AssetContent,
    AssetState,
    ProjectAsset,
    explicit_state_views,
    normalize_asset,
)
from domain.kits import load_person_body, load_vocabulary
from tests.illustration_fakes import STYLE

PROJECT = Path(__file__).resolve().parents[2] / "remotion_project"


def test_style_values_take_the_reference_styles_own_words():
    values = dp.style_values(STYLE)
    assert set(values) == set(dp.STYLE_VARIABLES)
    assert values["style_name"] == "Khoa học phát sáng" and values["drawing_shading"] == "theo nguồn sáng"
    assert values["layout_persistent_elements"] == ""


def test_a_style_with_no_detail_gives_empty_values_not_errors():
    values = dp.style_values({"id": "R01", "name": "Tên"})
    assert (
        values["style_name"] == "Tên" and values["drawing_medium"] == "" and values["layout_structure"] == ""
    )


def test_fill_replaces_only_known_placeholders_and_keeps_code_braces():
    assert dp.fill("a {{x}} b {{color, ground}} {{y}}", {"x": "1", "y": "2"}) == "a 1 b {{color, ground}} 2"
    assert dp.placeholders("{{a}} {{b_1}} {{color, ground}}") == {"a", "b_1"}


def test_roles_variables_and_helpers_follow_the_kind():
    assert dp.role_for(IllustrationKind.FIGURE) == "illustration_drawer"
    assert dp.role_for(IllustrationKind.BACKDROP) == "illustration_backdrop_drawer"
    assert "build" in dp.variables_for(IllustrationKind.FIGURE)
    assert "tier" not in dp.variables_for(IllustrationKind.FIGURE)
    assert "build" not in dp.variables_for(IllustrationKind.BACKDROP)
    assert dp.guide_kind_for(IllustrationKind.FIGURE) == "figure"
    assert dp.guide_kind_for(IllustrationKind.BACKDROP) == "backdrop"


RICH_TEXT = (
    "MỨC CHI TIẾT: KỸ (rich) — hình được xem gần hoặc là thứ video nói về: vẽ kỹ, 80–400 hình con, "
    "chia bộ phận (<Part> trong <Mechanism>, hoặc <Bone> trong <Rig>); gradient tự viết tối đa 8.")


@pytest.mark.parametrize(("detail", "text"), [
    (DetailLevel.RICH, RICH_TEXT),
    (DetailLevel.MEDIUM, "MỨC CHI TIẾT: VỪA (medium) — 20–80 hình con, đủ để nhận ra ngay, vài bộ "
                         "phận chuyển động; gradient tự viết tối đa 4."),
    (DetailLevel.SILHOUETTE, "MỨC CHI TIẾT: GIẢN LƯỢC (silhouette) — hình chỉ thấy nhỏ hoặc ở xa: "
                             "3–15 hình con, một khối rõ dáng, một vật liệu, không mặt; không gradient "
                             "tự viết."),
])
def test_a_library_drawing_gets_only_the_detail_paragraph(detail, text):
    assert dp.build_instruction(dp.DrawingBuild(detail=detail)) == text


def test_an_attack_hand_gets_rich_detail_two_parts_and_two_angles():
    hand = normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="AttackHand", kind="prop", tier="support",
        closest_view="close", portrayal="Bàn tay", articulation=(
            AssetArticulation("thumb", "gốc ngón cái"), AssetArticulation("index_finger", "gốc ngón trỏ")),
        views=("front", "side")))
    build = dp.build_for_asset(hand)
    assert build.detail == DetailLevel.RICH and build.parts == ("thumb", "index_finger")
    assert dp.build_instruction(build).split("\n\n") == [
        RICH_TEXT,
        "LOẠI: ĐẠO CỤ (prop) — vật có khối: mỗi khối là <Shape> với material gần nhất chất liệu "
        "thật của vật; vật có bộ phận chạy hay cử động thì dựng trên <Mechanism> với một <Part> cho "
        "mỗi bộ phận; không mặt trừ khi mô tả yêu cầu.",
        dp._NO_BACKGROUND_TEXT,
        "BỘ PHẬN CỬ ĐỘNG — mỗi bộ phận dưới đây là MỘT <Part name=\"…\"> riêng, name chép đúng từng "
        "ký tự, pivot đặt tại điểm xoay ghi kèm, nằm trong một <Mechanism>; với nhân vật, đặt "
        "<Mechanism> bên trong <Bone> mang bộ phận đó. Vẽ mỗi bộ phận tách khỏi khối bên cạnh đủ để "
        "thấy nó cử động, kể cả khi phong cách gộp các khối; mọi phần khác giữ đúng phong cách:\n"
        "- thumb — điểm xoay: gốc ngón cái\n"
        "- index_finger — điểm xoay: gốc ngón trỏ",
        "GÓC NHÌN — component nhận prop angle với các giá trị \"front\"|\"side\" (mặc định \"front\") "
        "và vẽ một nhánh riêng cho từng góc: front (chính diện), side (ngang). Mọi nhánh là cùng một "
        "vật: cùng tỉ lệ, cùng màu, cùng tên bộ phận; chỉ đổi hướng nhìn. Bộ phận bị che ở một góc "
        "thì không vẽ phần bị che, nhưng <Part> của nó vẫn có trong nhánh đó với cùng name.",
    ]


def test_a_character_seen_in_extreme_close_up_gets_its_kind_one_angle_and_surface_detail():
    eye = normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="Girl", kind="character", tier="background",
        closest_view="extreme_close", portrayal="Cô bé", views=("three_quarter",)))
    paragraphs = dp.build_instruction(dp.build_for_asset(eye)).split("\n\n")
    assert paragraphs == [
        RICH_TEXT,
        "LOẠI: NHÂN VẬT (character) — người dựng từ <Person> của kit, trang phục khác áo thường vẽ "
        "bằng <Wear> (xem LOẠI CHI TIẾT human); con vật và nhân vật hoá dựng trên <Rig> với đủ "
        "<Bone> của một bộ xương trong danh sách linh kiện; biểu cảm theo mood và các tư thế mô "
        "tả yêu cầu.",
        dp._NO_BACKGROUND_TEXT,
        "GÓC NHÌN: vẽ hình nhìn từ three_quarter (nghiêng ba phần tư).",
        "CẬN ĐẶC TẢ (extreme_close) — sẽ có shot một bộ phận của hình lấp cả khung: vẽ chi tiết bề "
        "mặt của các bộ phận được cận (thường là bộ phận làm thao tác): vân, nếp, mép, khe, đường "
        "nối, ốc vít… đúng theo vật, bằng khối và nét của phong cách, không bằng pattern hay ảnh.",
    ]


def test_a_graphic_gets_the_graphic_paragraph():
    sign = normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="Arrow", kind="graphic", tier="support", portrayal="Mũi tên"))
    graphic = (
        "LOẠI: ĐỒ HOẠ (graphic) — ký hiệu mang thông tin: vẽ phẳng, cạnh, góc và tỉ lệ chính xác như "
        "sơ đồ, đọc được ngay ở cỡ nhỏ; không mặt, không bộ xương; chỉ vẽ nội dung của hình (các nhóm, nhãn, "
        "đường chia mảnh mỏng), không vẽ nền, thẻ hay khung phủ cả hộp.")
    paragraphs = dp.build_instruction(dp.build_for_asset(sign)).split("\n\n")
    assert graphic in paragraphs
    assert paragraphs.index(dp._NO_BACKGROUND_TEXT) == paragraphs.index(graphic) + 1


def test_every_kind_but_backdrop_gets_the_no_background_paragraph():
    for kind in ("character", "prop", "graphic"):
        build = dp.DrawingBuild(detail=DetailLevel.RICH, kind=kind)
        assert dp._NO_BACKGROUND_TEXT in dp.build_instruction(build).split("\n\n"), kind
    for kind in ("backdrop", ""):
        build = dp.DrawingBuild(detail=DetailLevel.RICH, kind=kind)
        assert dp._NO_BACKGROUND_TEXT not in dp.build_instruction(build), kind


def test_the_seeded_figure_template_asks_for_the_build_block():
    path = Path(dp.__file__).parent / "system_prompts" / "illustration_drawer.txt"
    template = path.read_text(encoding="utf-8")
    assert "## YÊU CẦU DỰNG HÌNH NÀY\n\n{{build}}" in template and "{{tier}}" not in template
    assert dp.placeholders(template) <= set(dp.FIGURE_VARIABLES)
    assert "mỗi bộ phận cử động trong yêu cầu dựng là một <Part> đúng tên nằm trong <Mechanism>" \
        in template


def test_system_prompts_load_from_role_named_files_and_report_the_missing_ones(tmp_path):
    (tmp_path / "illustration_drawer.txt").write_text("TEMPLATE", encoding="utf-8")
    found, missing = dp.load_system_prompts(tmp_path)
    assert [(p.role, p.template_text) for p in found] == [("illustration_drawer", "TEMPLATE")]
    assert found[0].name == dp.SYSTEM_PROMPT_NAMES["illustration_drawer"]
    assert missing == ["illustration_backdrop_drawer"]


def test_both_approved_system_prompts_ship_and_use_only_known_variables():
    directory = dp.Path(dp.__file__).parent / "system_prompts"
    found, missing = dp.load_system_prompts(directory)
    assert missing == [] and {p.role for p in found} == set(dp.SYSTEM_PROMPT_NAMES)
    allowed = {
        dp.ROLE_FIGURE: set(dp.FIGURE_VARIABLES), dp.ROLE_BACKDROP: set(dp.BACKDROP_VARIABLES)}
    for prompt in found:
        assert dp.placeholders(prompt.template_text) <= allowed[prompt.role], prompt.role


def test_builtins_are_the_34_figures_and_6_backdrops_of_the_kit():
    rows = builtin_illustrations()
    assert len(rows) == 40 and sum(r.kind == IllustrationKind.BACKDROP for r in rows) == 6
    assert len({r.name for r in rows}) == 40 and all(r.builtin and r.id == "builtin-" + r.name for r in rows)
    folders = {f.id for f in system_folders()}
    assert {r.folder_id for r in rows} <= folders
    assert {r.name: r.detail_level for r in rows if r.name in BUILTIN_DETAIL} == BUILTIN_DETAIL
    assert next(r for r in rows if r.name == "Person").detail_level == DetailLevel.RICH


def test_every_builtin_is_exported_by_the_kit_source():
    from pathlib import Path

    project = Path(__file__).resolve().parents[2] / "remotion_project" / "src" / "conceptflow-mini"
    source = "".join(p.read_text(encoding="utf-8") for p in project.glob("*.tsx"))
    missing = [
        r.name
        for r in builtin_illustrations()
        if f"export function {r.name}" not in source and f"export const {r.name}" not in source
    ]
    assert missing == []


def test_system_folders_are_numbered_from_one_with_the_exemplar_folder_first():
    folders = system_folders()
    assert [f.position for f in folders] == list(range(1, 15)) and folders[0].id == "hinh-mau"
    assert all(f.is_system for f in folders)


def test_tags_are_trimmed_lowercased_and_deduplicated_in_order():
    assert normalize_tags([" Xe ", "xe", "", "Máy Bay", "xe"]) == ("xe", "máy bay")


def test_exemplar_copy_names_count_up_and_stay_within_the_name_length():
    assert exemplar_copy_name("Bus", set()) == "BusMau"
    assert exemplar_copy_name("Bus", {"BusMau", "BusMau2"}) == "BusMau3"
    long = "A" * 41
    assert len(exemplar_copy_name(long, set())) == 41


def test_rename_export_changes_the_function_and_the_usage_tags_only():
    code, usage = rename_export(
        "export function Bus({color}) {}\n// Bus", "<Bus color /> <BusStop />", "BusMau"
    )
    assert code == "export function BusMau({color}) {}\n// Bus"
    assert usage == "<BusMau color /> <BusStop />"


def test_tier_for_detail_maps_every_level():
    assert [tier_for_detail(d) for d in ("rich", "medium", "silhouette", "", "x")] == [
        "hero",
        "support",
        "background",
        "support",
        "support",
    ]


# --- Hướng dẫn bộ vẽ ---


def test_every_material_group_has_a_vietnamese_title_in_print_order():
    assert tuple(dp.MATERIAL_GROUP_TITLES) == GROUPS


def test_the_seed_guides_pass_their_own_rules():
    texts = dp.system_guide_texts()
    assert set(texts) == set(dp.GUIDE_KINDS)
    for kind, text in texts.items():
        assert dp.validate_guide_template(kind, text) == text
    assert dp.placeholders(texts["figure"]) == set(dp.GUIDE_VARIABLES["figure"])
    assert dp.placeholders(texts["backdrop"]) == set(), "the backdrop guide has no variables"
    assert "<Figure" in texts["figure"] and "useLayerBox" in texts["backdrop"]


def _material(name: str, group: str, description: str, position: int) -> Material:
    return Material(
        name=name, position=position,
        profile=MaterialProfile(label=name, group=group, ai_description=description))


def test_materials_are_printed_one_line_per_group_in_group_order_and_empty_groups_are_left_out():
    text = dp.materials_text([
        _material("fire", "light", "lửa", 0),
        _material("matte", "surface", "mờ", 1),
        _material("glossy", "surface", "bóng", 2),
    ])
    assert text == "  bề mặt: matte (mờ), glossy (bóng)\n  phát sáng: fire (lửa)"


def test_a_material_in_an_unknown_group_or_an_empty_table_fails_in_vietnamese():
    with pytest.raises(dp.DrawerGuideBuildError, match='nhóm lạ "kitchen"'):
        dp.materials_text([_material("pan", "kitchen", "chảo", 0)])
    with pytest.raises(dp.DrawerGuideBuildError, match="Bảng vật liệu trống"):
        dp.materials_text([])


def test_skeletons_print_an_indented_tree_with_each_child_right_under_its_parent():
    text = dp.skeletons_text({
        "biped": {"hips": None, "spine": "hips", "head": "spine", "arm": "spine", "thigh": "hips", "shin": "thigh"},
        "worm": {"seg1": None, "seg2": "seg1"}})
    assert text == ("  biped:\n    hips (gốc)\n      spine\n        head\n        arm\n      thigh\n        shin\n"
                    "  worm:\n    seg1 (gốc)\n      seg2")


@pytest.mark.parametrize("skeletons, error", [
    ({}, "trống"),
    ({"fish": {}}, "không có xương"),
    ({"fish": {"body": None, "fin": None}}, "đúng một xương gốc"),
    ({"fish": {"body": None, "fin": "tail"}}, 'gắn vào "tail"'),
])
def test_a_broken_skeleton_table_fails_instead_of_printing_a_partial_list(skeletons, error):
    with pytest.raises(dp.DrawerGuideBuildError, match=error):
        dp.skeletons_text(skeletons)


def test_vocabulary_variables_join_the_values_and_a_missing_list_fails():
    assert dp.vocabulary_text({"MOODS": ["neutral", "happy"]}, "moods") == "neutral, happy"
    with pytest.raises(dp.DrawerGuideBuildError, match="PART_MOTIONS"):
        dp.vocabulary_text({"MOODS": ["neutral"]}, "part_motions")


def test_template_rules_name_the_unknown_variable_and_the_allowed_list():
    with pytest.raises(dp.InvalidDrawerGuideError) as exc:
        dp.validate_guide_template("figure", "{{materials}} {{colors}}")
    assert "{{colors}}" in str(exc.value)
    for name in dp.GUIDE_VARIABLES["figure"]:
        assert "{{" + name + "}}" in str(exc.value)
    with pytest.raises(dp.InvalidDrawerGuideError, match="không có biến nào"):
        dp.validate_guide_template("backdrop", "nền {{materials}}")
    with pytest.raises(dp.InvalidDrawerGuideError, match=r"phải có \{\{materials\}\}"):
        dp.validate_guide_template("figure", "chỉ có {{moods}}")
    with pytest.raises(dp.InvalidDrawerGuideError, match="không rỗng"):
        dp.validate_guide_template("figure", "   ")
    with pytest.raises(dp.InvalidDrawerGuideError, match="dài quá"):
        dp.validate_guide_template("figure", "{{materials}}" + "x" * dp.MAX_GUIDE_LENGTH)
    # Ngoặc nhọn kép của JSX không phải biến.
    assert dp.validate_guide_template("backdrop", "backdropProps={{color, ground}}")
    with pytest.raises(dp.DrawerGuideNotFoundError, match="figure, backdrop"):
        dp.validate_guide_kind("poster")


def test_assembly_fills_every_variable_and_refuses_a_missing_value():
    assert dp.assemble_guide("figure", "A {{materials}} {{x: 1}}", {"materials": "m"}) == "A m {{x: 1}}"
    with pytest.raises(dp.DrawerGuideBuildError, match=r"\{\{moods\}\}"):
        dp.assemble_guide("figure", "{{materials}} {{moods}}", {"materials": "m"})


def _device(**changes):
    return normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="Press", type="device", tier="support", closest_view="close",
        portrayal="Máy ép", articulation=(AssetArticulation("lid", "bản lề"),), **changes))


def test_a_typed_asset_gets_the_type_paragraph_after_its_kind():
    paragraphs = dp.build_instruction(dp.build_for_asset(_device())).split("\n\n")
    assert paragraphs[3] == (
        "LOẠI CHI TIẾT: device — máy, thiết bị. Khâu dựng chuyển động sẽ điều khiển hình theo yêu cầu của "
        "loại này: bộ phận chạy (bánh răng, nắp, cửa ra), trạng thái bật/tắt/chạy. Dựng hình sao cho mỗi "
        "phần trong yêu cầu đó tách được: phần có tên trong BỘ PHẬN CỬ ĐỘNG là <Part> đúng tên đó; phần "
        "khác vẫn vẽ thành khối hay nhóm riêng, không hoà vào khối bên cạnh.")
    assert paragraphs[1].startswith("LOẠI: ĐẠO CỤ") and paragraphs[4].startswith("BỘ PHẬN CỬ ĐỘNG")


def test_several_states_get_one_branch_each_between_the_parts_and_the_angles():
    states = (AssetState("closed", "nắp đóng"), AssetState("open", "nắp mở"))
    paragraphs = dp.build_instruction(dp.build_for_asset(_device(states=states))).split("\n\n")
    heads = [p.split(" —")[0].split(":")[0] for p in paragraphs]
    assert heads.index("TRẠNG THÁI") == heads.index("BỘ PHẬN CỬ ĐỘNG") + 1 and heads[-1] == "GÓC NHÌN"
    assert paragraphs[heads.index("TRẠNG THÁI")] == (
        "TRẠNG THÁI — component nhận prop state với các giá trị \"closed\"|\"open\" (mặc định \"closed\") "
        "và vẽ một nhánh riêng cho từng trạng thái:\n- closed — nắp đóng\n- open — nắp mở\n"
        "Mọi nhánh là cùng một vật: cùng hộp vw × vh, cùng tỉ lệ, cùng màu, phần không đổi giữ đúng chỗ; "
        "chỉ đổi điều mô tả của trạng thái nói. Mỗi <Part> và <Bone> có trong mọi nhánh với cùng name: bộ "
        "phận bị che hay chưa hiện ở một trạng thái thì không vẽ phần đó, nhưng <Part> của nó vẫn có "
        "trong nhánh với cùng name. state và angle là hai prop độc lập: mỗi góc nhìn có đủ mọi trạng "
        "thái. Trạng thái chỉ đổi theo prop state, không đổi theo frame.")


def test_one_state_keeps_the_state_prop_with_a_single_value():
    build = dp.build_for_asset(_device(states=(AssetState("closed", "nắp đóng"),)))
    assert (
        "TRẠNG THÁI — component nhận prop state với một giá trị \"closed\" (mặc định \"closed\") và vẽ "
        "hình ở trạng thái: nắp đóng.") in dp.build_instruction(build).split("\n\n")


def test_an_untyped_asset_without_states_gets_the_old_prompt():
    plain = normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="Press", kind="prop", tier="support", closest_view="close",
        portrayal="Máy ép", articulation=(AssetArticulation("lid", "bản lề"),)))
    text = dp.build_instruction(dp.build_for_asset(plain))
    assert "LOẠI CHI TIẾT" not in text and "TRẠNG THÁI" not in text
    assert text == dp.build_instruction(dp.DrawingBuild(
        detail=plain.detail_level, kind="prop", closest_view="close", articulation=plain.articulation,
        views=plain.views))


def test_the_drawer_template_asks_for_the_state_prop_in_its_self_check():
    path = Path(dp.__file__).parent / "system_prompts" / "illustration_drawer.txt"
    assert ("yêu cầu dựng có đoạn TRẠNG THÁI thì có prop state nhận đúng các state_id đã cho, mặc định là "
            "trạng thái đầu, và một nhánh vẽ cho từng trạng thái") in path.read_text(encoding="utf-8")



# --- ô chữ và ma trận góc × trạng thái ------------------------------------------------------------------

THREE_STATES = (
    AssetState("idle", "nghỉ"), AssetState("pressing", "đang ấn", views=("front",)),
    AssetState("lit", "sáng đèn", views=("front", "side")))


def test_the_declared_cells_run_state_by_state_then_view_by_view():
    build = dp.build_for_asset(_device(views=("front", "side"), states=THREE_STATES))
    assert build.cells == (
        ("front", "idle"), ("side", "idle"), ("front", "pressing"), ("front", "lit"), ("side", "lit"))
    assert not build.full_matrix


def test_two_views_by_three_states_declaring_four_pairs_give_four_cells():
    states = (AssetState("idle", "nghỉ"), AssetState("pressing", "đang ấn"), AssetState("lit", "sáng"))
    build = dp.build_for_asset(_device(views=("front", "side"), states=states))
    assert build.cells == (("front", "idle"), ("side", "idle"), ("front", "pressing"), ("front", "lit"))


def test_a_partial_matrix_lists_the_pairs_per_view_and_draws_the_first_state_elsewhere():
    paragraphs = dp.build_instruction(
        dp.build_for_asset(_device(views=("front", "side"), states=THREE_STATES))).split("\n\n")
    states = next(p for p in paragraphs if p.startswith("TRẠNG THÁI"))
    assert states.endswith(
        "nhưng <Part> của nó vẫn có trong nhánh với cùng name. state và angle là hai prop độc lập. Chỉ cần "
        "vẽ các cặp góc và trạng thái dưới đây, mỗi góc một dòng:\n"
        "- front: idle, pressing, lit\n- side: idle, lit\n"
        "Cặp góc và trạng thái không có trong danh sách thì vẽ trạng thái \"idle\" ở góc đó, không ném lỗi. "
        "Trạng thái chỉ đổi theo prop state, không đổi theo frame.")


def test_a_full_matrix_keeps_the_every_view_has_every_state_wording():
    every = tuple(AssetState(s.state_id, s.description, views=("front", "side")) for s in THREE_STATES)
    build = dp.build_for_asset(_device(views=("front", "side"), states=every))
    assert build.full_matrix
    text = dp.build_instruction(build)
    assert "state và angle là hai prop độc lập: mỗi góc nhìn có đủ mọi trạng thái." in text


def test_legacy_states_read_as_every_state_at_every_view_keep_the_full_matrix_wording():
    legacy = explicit_state_views(
        (AssetState("idle", "nghỉ"), AssetState("lit", "sáng")), ("front", "side"), legacy=True)
    hand = _device(views=("front", "side"), states=THREE_STATES).with_(states=legacy)
    build = dp.build_for_asset(hand)
    assert build.cells == (("front", "idle"), ("side", "idle"), ("front", "lit"), ("side", "lit"))
    assert "mỗi góc nhìn có đủ mọi trạng thái" in dp.build_instruction(build)


def _panel():
    return normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="Panel", type="chart", tier="support", portrayal="Bảng",
        articulation=(AssetArticulation("bar_1", "đáy cột"),),
        content=(AssetContent("bar_1", "12%"), AssetContent("title", "Doanh thu"))))


def test_content_slots_are_required_parts_and_get_their_own_paragraph_after_the_moving_parts():
    build = dp.build_for_asset(_panel())
    assert build.slots == ("bar_1", "title") and build.parts == ("bar_1", "title")
    paragraphs = dp.build_instruction(build).split("\n\n")
    at = next(i for i, p in enumerate(paragraphs) if p.startswith("Ô CHỮ"))
    assert paragraphs[at - 1].startswith("BỘ PHẬN CỬ ĐỘNG")
    assert paragraphs[at] == (
        "Ô CHỮ — hình mang chữ cố định ở các ô dưới đây; chữ của từng ô ghi trong mô tả, chép đúng từng ký "
        "tự. Mỗi ô là MỘT <Part name=\"…\"> riêng, name chép đúng từng ký tự, nằm trong một <Mechanism>, "
        "pivot đặt ở giữa ô; ô đã có trong BỘ PHẬN CỬ ĐỘNG là chính <Part> đó, không vẽ thêm lần nữa. Chữ vẽ "
        "bằng <text> bên trong <Part> của ô, đủ lớn để đọc được ở cỡ cảnh gần nhất, cùng màu và nét với hình. Chữ "
        "trong ô dùng phông của video, không tự chọn phông khác. Đây là chữ duy nhất được có trên hình:\n"
        "- bar_1\n- title")


def test_the_two_drawer_seeds_carry_the_approved_self_check_sentences():
    folder = Path(dp.__file__).parent / "system_prompts"
    figure = (folder / "illustration_drawer.txt").read_text(encoding="utf-8")
    backdrop = (folder / "illustration_backdrop_drawer.txt").read_text(encoding="utf-8")
    assert ("không pattern/ảnh, không chữ trừ các ô của đoạn Ô CHỮ trong yêu cầu dựng (mỗi ô là một <Part> "
            "đúng tên), không tự viết <filter> hay bộ lọc fe*;") in figure
    assert ("một nhánh vẽ cho từng trạng thái; đoạn đó có danh sách cặp góc và trạng thái thì vẽ đúng các "
            "cặp đó, cặp khác vẽ trạng thái đầu;") in figure
    assert ("giữa khung để trống cho nhân vật, hoặc, khi mô tả ghi vùng để trống, để trống đúng các vùng đó; "
            "mô tả ghi bố cục phông thì mỗi lớp vẽ đúng điều mô tả của lớp đó;") in backdrop


def human_asset(**fields):
    return normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="Worker", kind="character", type="human", tier="hero",
        portrayal="Người thợ", views=("front", "side"), **fields))


def test_a_human_asset_is_built_from_person_and_wear_not_from_a_rig():
    asset = human_asset(articulation=(AssetArticulation(part="apron_flap", pivot="mép tạp dề"),))
    text = dp.build_instruction(dp.build_for_asset(asset))
    paragraphs = text.split("\n\n")
    assert paragraphs[0] in dp._HUMAN_DETAIL_TEXT.values()
    assert paragraphs[0] != dp._DETAIL_TEXT[asset.detail_level]
    assert paragraphs[3].startswith("LOẠI CHI TIẾT: human — người.")
    assert "CHỈ từ <Person> của kit" in paragraphs[3] and "view={angle}" in paragraphs[3]
    assert paragraphs[4].startswith(dp._ARTICULATION_HEAD_HUMAN)
    assert paragraphs[4].endswith("- apron_flap — điểm xoay: mép tạp dề")
    assert "đặt <Mechanism> bên trong <Bone>" not in text


def test_a_non_human_asset_keeps_the_generic_texts():
    asset = normalize_asset(ProjectAsset(
        project_id="p1", concept_id="C1", name="Lamp", kind="prop", tier="support", portrayal="Đèn",
        articulation=(AssetArticulation(part="shade", pivot="bản lề"),)))
    text = dp.build_instruction(dp.build_for_asset(asset))
    assert dp._ARTICULATION_HEAD in text and dp._ARTICULATION_HEAD_HUMAN not in text
    assert "<Person>" not in text


def test_the_human_detail_text_keeps_the_gradient_caps_of_the_generic_one():
    assert set(dp._HUMAN_DETAIL_TEXT) == set(dp._DETAIL_TEXT)
    for level, generic in dp._DETAIL_TEXT.items():
        human = dp._HUMAN_DETAIL_TEXT[level]
        assert ("không gradient tự viết" in generic) == ("không gradient tự viết" in human)
        assert ("tối đa 8" in generic) == ("tối đa 8" in human)
        assert ("tối đa 4" in generic) == ("tối đa 4" in human)


def test_person_vocabulary_variables_join_the_kit_lists():
    vocabulary = load_vocabulary(PROJECT)
    for variable, key in (
            ("person_views", "PERSON_VIEWS"), ("person_poses", "PERSON_POSES"),
            ("person_slots", "PERSON_SLOTS")):
        assert variable in dp.GUIDE_VARIABLES["figure"]
        assert dp.vocabulary_text(vocabulary, variable) == ", ".join(vocabulary[key])
    assert "float" in dp.vocabulary_text(vocabulary, "person_poses").split(", ")


def test_the_person_body_table_prints_the_numbers_of_person_body_json():
    body = load_person_body(PROJECT)
    text = dp.person_body_text(body)
    lines = text.split("\n")
    assert len(lines) == 1 + len(body["views"]) and all(line.startswith("  ") for line in lines)
    assert f"upperArm {body['lengths']['upperArm']}" in lines[0]
    assert f"đầu rx {body['head']['rx']} ry {body['head']['ry']}" in lines[0]
    assert f"sàn y {body['sole']}, đỉnh tóc y {body['top']}" in lines[0]
    for line, (view, data) in zip(lines[1:], body["views"].items(), strict=True):
        assert line.startswith(f"  {view}: neck [")
        x, y = data["joints"]["shoulderL"]
        assert f"shoulderL [{x}, {y}]" in line
    assert "[[" not in text


def test_a_broken_person_body_fails_instead_of_printing_a_partial_table():
    with pytest.raises(dp.DrawerGuideBuildError, match="person-body.json"):
        dp.person_body_text({"lengths": {}})


def test_the_seeded_figure_guide_uses_the_declared_person_variables():
    path = Path(dp.__file__).parent / "illustration_helpers" / "illustration_helpers_vi.txt"
    used = dp.placeholders(path.read_text(encoding="utf-8"))
    assert {"person_views", "person_poses", "person_slots", "person_body"} <= used
