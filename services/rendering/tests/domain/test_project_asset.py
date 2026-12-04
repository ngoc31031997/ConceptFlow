"""Luật của tài sản dự án: kiểm trường, đổi trạng thái, mô tả ghép cho bộ vẽ."""

from __future__ import annotations

import pytest

from domain.illustration import DetailLevel, IllustrationError, IllustrationKind
from domain.project_asset import (
    ANGLE_LABELS,
    ANGLES,
    CLOSEST_VIEW_LABELS,
    CLOSEST_VIEWS,
    KIND_LABELS,
    KINDS,
    TIER_LABELS,
    TIERS,
    VERB_LABELS,
    VERBS,
    AssetArticulation,
    AssetInteraction,
    AssetNoArticulationError,
    AssetNoDetailError,
    AssetState,
    AssetStateError,
    AssetStatus,
    ProjectAsset,
    apply_edit,
    describe_for_drawing,
    detail_for_asset,
    draw_kind,
    ensure_can_approve,
    ensure_can_draw,
    format_asset_id,
    normalize_asset,
    validate_asset_id,
)

RICH, MEDIUM, SILHOUETTE = DetailLevel.RICH, DetailLevel.MEDIUM, DetailLevel.SILHOUETTE


def asset(**kw) -> ProjectAsset:
    base = {
        "project_id": "p1", "concept_id": "C1", "name": "Space", "portrayal": "Vũ trụ tối, vài ngôi sao",
        "must_not_imply": (), "tier": "background", "kind": "backdrop",
    }
    base.update(kw)
    return ProjectAsset(**base)


def test_asset_id_is_the_uppercased_name_with_a_three_digit_number():
    assert format_asset_id("SchoolBus", 2) == "AST-SCHOOLBUS-002"
    validate_asset_id("AST-SPACE-001")
    with pytest.raises(IllustrationError):
        validate_asset_id("../x")


@pytest.mark.parametrize("change", [
    {"name": "bad name"}, {"concept_id": " ", "kind": "prop"}, {"kind": "sprite"}, {"kind": "figure"},
    {"tier": "epic"}, {"project_id": "../p"}, {"closest_view": "macro"},
    {"interactions": (AssetInteraction(verb="hug", part="tay"),)},
    {"interactions": (AssetInteraction(verb="grip", part=" "),)},
    {"interactions": (AssetInteraction(verb="grip", part="tay", target="cái cốc"),)},
    {"views": ()}, {"views": ("front", "sideways")}, {"views": ("front", " front")},
    {"articulation": (AssetArticulation(part=" ", pivot="gốc"),)},
    {"articulation": (AssetArticulation(part="ngón cái", pivot=""),)},
])
def test_normalize_rejects_invalid_fields(change):
    with pytest.raises(IllustrationError):
        normalize_asset(asset(**change))


def test_a_backdrop_may_have_no_concept():
    assert normalize_asset(asset(concept_id=" ")).concept_id == ""


def test_normalize_trims_and_dedupes_lists():
    out = normalize_asset(asset(palette_tokens=(" a ", "a", "", "b")))
    assert out.palette_tokens == ("a", "b")


def test_approving_needs_a_drawn_asset_with_code():
    with pytest.raises(AssetStateError):
        ensure_can_approve(asset())
    ensure_can_approve(asset(status=AssetStatus.DRAWN, code="export function Space() {}"))


def test_editing_the_portrayal_of_a_drawn_or_approved_asset_sets_it_back_to_planned():
    for status in (AssetStatus.DRAWN, AssetStatus.APPROVED):
        existing = asset(status=status, code="x", version=2)
        edited = apply_edit(existing, existing.with_(portrayal="Vũ trụ sáng"))
        assert edited.status == AssetStatus.PLANNED and edited.code == "x" and edited.version == 2


def test_editing_only_library_fields_keeps_the_status():
    existing = asset(status=AssetStatus.APPROVED, code="x")
    edited = apply_edit(existing, existing.with_(to_library=False, library_folder_id="do-vat"))
    assert edited.status == AssetStatus.APPROVED and not edited.to_library


ATTACK_HAND = dict(
    project_id="p1", concept_id="C1", name="AttackHand", kind="prop", tier="support", closest_view="close",
    portrayal="Bàn tay kẻ tấn công", interactions=(AssetInteraction("pinch", "AST-KEY-001", "thumb"),),
    articulation=(
        AssetArticulation("thumb", "gốc ngón cái"), AssetArticulation("index_finger", "gốc ngón trỏ")),
    views=("front", "side"))


def test_description_says_what_the_asset_is_and_does_in_the_approved_words():
    text = describe_for_drawing(normalize_asset(ProjectAsset(**ATTACK_HAND)), {"AST-KEY-001": "Key"})
    assert text == (
        "Bàn tay kẻ tấn công\n"
        "Loại: đạo cụ (prop).\n"
        "Hạng trong video: phụ (support); hạng quyết định cỡ hình trong khung.\n"
        "Cỡ cảnh gần nhất: cận cảnh (close): cả hình lấp gần hết khung.\n"
        "Mức chi tiết khi vẽ: kỹ (rich).\n"
        "Thao tác hình này làm: kẹp (pinch) Key bằng thumb.\n"
        "Bộ phận cử động: thumb (điểm xoay: gốc ngón cái); index_finger (điểm xoay: gốc ngón trỏ).\n"
        "Góc cần có: front (chính diện), side (ngang).")


def test_description_keeps_constraints_palette_and_expressions_before_the_breakdown_lines():
    text = describe_for_drawing(asset(
        must_not_imply=("trời ban ngày",), palette_tokens=("navy",), expressions=("vui",), tier="hero"), {})
    assert text.splitlines()[:5] == [
        "Vũ trụ tối, vài ngôi sao", "Không được gợi ra: trời ban ngày.",
        "Chỉ dùng các màu của bảng màu dự án: navy.",
        "Cần các biểu cảm/tư thế: vui.", "Loại: phông nền (backdrop)."]
    assert "Hạng trong video: nền chính (hero); hạng quyết định cỡ hình trong khung." in text
    assert "Thao tác" not in text and "Bộ phận cử động" not in text
    assert text.endswith("Góc cần có: front (chính diện).")


@pytest.mark.parametrize(("kind", "label"), [
    ("character", "nhân vật C"), ("prop", "trang trí"), ("graphic", "graphic phụ trợ"),
    ("backdrop", "nền xa"),
])
def test_the_tier_label_follows_the_kind(kind, label):
    text = describe_for_drawing(asset(kind=kind, tier="background", closest_view="extreme_wide"), {})
    assert f"Hạng trong video: {label} (background);" in text
    assert "Cỡ cảnh gần nhất: viễn cảnh (extreme_wide): hình rất nhỏ hoặc ở xa." in text
    assert "Mức chi tiết khi vẽ: giản lược (silhouette)." in text


def test_an_interaction_without_a_target_names_no_asset():
    made = asset(kind="character", interactions=(AssetInteraction("point", "", "index_finger"),))
    assert "Thao tác hình này làm: chỉ vào (point) bằng index_finger." in describe_for_drawing(made, {})


def test_an_interaction_aimed_at_an_asset_no_longer_in_the_project_stops_the_description():
    with pytest.raises(IllustrationError, match="AST-KEY-001 không còn trong dự án"):
        describe_for_drawing(normalize_asset(ProjectAsset(**ATTACK_HAND)), {})


def test_every_value_of_the_breakdown_vocabularies_has_a_label():
    assert set(VERB_LABELS) == set(VERBS) and set(ANGLE_LABELS) == set(ANGLES)
    assert set(CLOSEST_VIEW_LABELS) == set(CLOSEST_VIEWS) and set(KIND_LABELS) == set(KINDS)
    assert all(set(TIER_LABELS[k]) == set(TIERS) for k in KINDS) and set(TIER_LABELS) == set(KINDS)


def test_a_listed_asset_has_no_detail_until_it_has_a_portrayal():
    listed = normalize_asset(asset(portrayal="", units=(" VP-001 ", "VP-002", "VP-001", "")))
    assert listed.units == ("VP-001", "VP-002") and not listed.has_detail
    assert listed.to_json()["has_detail"] is False and listed.to_json()["units"] == ["VP-001", "VP-002"]
    assert not asset(portrayal="  ").has_detail and asset().has_detail
    with pytest.raises(AssetNoDetailError) as caught:
        ensure_can_draw(listed)
    assert caught.value.code == "asset_no_detail" and isinstance(caught.value, AssetStateError)
    ensure_can_draw(asset())


def test_editing_the_units_of_a_drawn_or_approved_asset_sets_it_back_to_planned():
    for status in (AssetStatus.DRAWN, AssetStatus.APPROVED):
        existing = asset(status=status, code="x", version=2, units=("VP-001",))
        edited = apply_edit(existing, existing.with_(units=("VP-001", "VP-002")))
        assert edited.status == AssetStatus.PLANNED and edited.code == "x"
        assert edited.units == ("VP-001", "VP-002")
    same = asset(status=AssetStatus.DRAWN, code="x", units=("VP-001",))
    assert apply_edit(same, same.with_(units=("VP-001",))).status == AssetStatus.DRAWN


# Bảng hạng × cỡ cảnh gần nhất: mức cao hơn giữa mức theo hạng và mức theo cỡ cảnh.
DETAIL_TABLE = [
    ("hero", "extreme_close", RICH), ("hero", "close", RICH), ("hero", "medium", RICH),
    ("hero", "wide", RICH), ("hero", "extreme_wide", RICH),
    ("support", "extreme_close", RICH), ("support", "close", RICH), ("support", "medium", MEDIUM),
    ("support", "wide", MEDIUM), ("support", "extreme_wide", MEDIUM),
    ("background", "extreme_close", RICH), ("background", "close", RICH), ("background", "medium", MEDIUM),
    ("background", "wide", MEDIUM), ("background", "extreme_wide", SILHOUETTE),
]


@pytest.mark.parametrize(("tier", "closest_view", "expected"), DETAIL_TABLE)
def test_detail_level_is_the_higher_of_the_tier_and_closest_view_levels(tier, closest_view, expected):
    assert detail_for_asset(tier, closest_view) == expected
    made = normalize_asset(asset(kind="prop", tier=tier, closest_view=closest_view))
    assert made.detail_level == expected and made.to_json()["detail_level"] == expected.value


def test_the_detail_table_covers_every_tier_and_closest_view():
    assert len({(t, v) for t, v, _ in DETAIL_TABLE}) == 15


@pytest.mark.parametrize(("kind", "expected"), [
    ("character", IllustrationKind.FIGURE), ("prop", IllustrationKind.FIGURE),
    ("graphic", IllustrationKind.FIGURE), ("backdrop", IllustrationKind.BACKDROP),
])
def test_every_kind_maps_to_the_figure_or_backdrop_drawer(kind, expected):
    assert draw_kind(kind) == expected and asset(kind=kind).draw_kind == expected


@pytest.mark.parametrize(("tier", "closest_view"), [
    ("hero", "close"), ("support", "medium"), ("background", "wide"),
])
def test_an_omitted_closest_view_defaults_by_tier_and_views_default_to_front(tier, closest_view):
    made = normalize_asset(ProjectAsset(project_id="p1", concept_id="C1", name="Hand", tier=tier))
    assert made.closest_view == closest_view and made.views == ("front",)
    assert made.kind == "prop" and made.interactions == () and made.articulation == ()


def test_normalize_trims_interactions_views_and_articulation_and_keeps_their_order():
    made = normalize_asset(asset(
        kind="character",
        interactions=(AssetInteraction(verb=" grip ", target=" AST-CUP-001 ", part=" ngón cái "),
                      AssetInteraction(verb="point", part="ngón trỏ")),
        views=(" three_quarter", "front "),
        articulation=(AssetArticulation(part=" ngón cái ", pivot=" gốc ngón cái "),)))
    assert made.interactions == (
        AssetInteraction(verb="grip", target="AST-CUP-001", part="ngón cái"),
        AssetInteraction(verb="point", target="", part="ngón trỏ"))
    assert made.views == ("three_quarter", "front")
    assert made.articulation == (AssetArticulation(part="ngón cái", pivot="gốc ngón cái"),)
    body = made.to_json()
    assert body["interactions"][0] == {"verb": "grip", "target": "AST-CUP-001", "part": "ngón cái"}
    assert body["views"] == ["three_quarter", "front"]
    assert body["articulation"] == [{"part": "ngón cái", "pivot": "gốc ngón cái"}]


def test_validation_errors_are_in_vietnamese_and_name_the_bad_value():
    with pytest.raises(IllustrationError, match="góc nhìn \"sideways\" không hợp lệ"):
        normalize_asset(asset(views=("sideways",)))
    with pytest.raises(IllustrationError, match="views không được rỗng"):
        normalize_asset(asset(views=()))
    with pytest.raises(IllustrationError, match="bị lặp"):
        normalize_asset(asset(views=("front", "front")))
    with pytest.raises(IllustrationError, match="thao tác \"hug\" không hợp lệ"):
        normalize_asset(asset(interactions=(AssetInteraction(verb="hug", part="tay"),)))


@pytest.mark.parametrize("change", [
    {"closest_view": "extreme_close"},
    {"interactions": (AssetInteraction(verb="grip", part="ngón cái"),)},
    {"views": ("front", "side")},
    {"articulation": (AssetArticulation(part="ngón cái", pivot="gốc"),)},
])
def test_editing_a_breakdown_field_of_a_drawn_or_approved_asset_sets_it_back_to_planned(change):
    for status in (AssetStatus.DRAWN, AssetStatus.APPROVED):
        existing = asset(status=status, code="x", version=2)
        edited = apply_edit(existing, existing.with_(**change))
        assert edited.status == AssetStatus.PLANNED and edited.code == "x" and edited.version == 2
        for name, value in change.items():
            assert getattr(edited, name) == value


# --- group / type / parent / rule refs / states ----------------------------------------------------------

def test_a_type_sets_the_kind_and_the_group():
    out = normalize_asset(asset(type="chart", kind="prop", concept_id="C1"))
    assert (out.type, out.group, out.kind) == ("chart", "infographic", "graphic")


def test_an_asset_without_a_type_keeps_its_kind_and_has_no_group():
    out = normalize_asset(asset())
    assert (out.type, out.group, out.kind) == ("", "", "backdrop")


@pytest.mark.parametrize("change", [
    {"type": "sprite"}, {"type": "chart", "group": "character"}, {"group": "prop"},
    {"parent_asset_id": "máy"},
    {"states": (AssetState("Bad Id", "x"),)}, {"states": (AssetState("tên_việt", "x"),)},
    {"states": (AssetState("on", "bật"), AssetState("on", "bật lại"))}, {"states": (AssetState("on", " "),)},
    {"states": (AssetState("_on", "x"),)}, {"states": (AssetState("on__off", "x"),)},
])
def test_bad_type_group_parent_or_states_are_refused(change):
    with pytest.raises(IllustrationError):
        normalize_asset(asset(**change))


def test_states_rule_refs_and_parent_are_cleaned_and_kept():
    out = normalize_asset(asset(
        type="component", kind="prop", parent_asset_id=" AST-MACHINE-001 ",
        visual_rule_refs=(" color_system ", "color_system", ""),
        states=(AssetState(" idle ", " đứng yên "), AssetState("run_fast", "chạy nhanh"))))
    assert out.parent_asset_id == "AST-MACHINE-001" and out.visual_rule_refs == ("color_system",)
    assert out.states == (AssetState("idle", "đứng yên"), AssetState("run_fast", "chạy nhanh"))
    assert out.to_json()["states"][0] == {"state_id": "idle", "description": "đứng yên"}


def test_editing_the_states_of_a_drawn_asset_sets_it_back_to_planned_but_type_or_parent_do_not():
    drawn = asset(type="component", kind="prop", code="x", version=1, status=AssetStatus.DRAWN)
    states = apply_edit(drawn, drawn.with_(states=(AssetState("on", "bật"),)))
    assert states.status == AssetStatus.PLANNED and states.code == "x"
    retyped = apply_edit(drawn, drawn.with_(type="tool", parent_asset_id="AST-MACHINE-001"))
    assert retyped.status == AssetStatus.DRAWN and retyped.type == "tool"


def test_a_type_that_needs_moving_parts_cannot_be_drawn_without_articulation():
    device = asset(type="device", kind="prop", portrayal="Máy")
    with pytest.raises(AssetNoArticulationError):
        ensure_can_draw(device)
    ensure_can_draw(device.with_(articulation=(AssetArticulation("gear", "center"),)))
    ensure_can_draw(asset(type="tool", kind="prop", portrayal="Kính lúp"))
    ensure_can_draw(asset(kind="prop", portrayal="Máy cũ"))
