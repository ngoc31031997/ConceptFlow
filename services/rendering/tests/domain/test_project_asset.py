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
    AssetContent,
    AssetInteraction,
    AssetNoArticulationError,
    AssetNoDetailError,
    AssetState,
    AssetStateError,
    AssetStatus,
    BackdropLayer,
    BackdropLayout,
    ProjectAsset,
    apply_edit,
    describe_for_drawing,
    detail_for_asset,
    draw_kind,
    ensure_can_approve,
    ensure_can_draw,
    explicit_state_views,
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
    text = describe_for_drawing(normalize_asset(ProjectAsset(**ATTACK_HAND)), {"AST-KEY-001": "Key"}, {})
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
        must_not_imply=("trời ban ngày",), palette_tokens=("navy",), expressions=("vui",), tier="hero"),
        {}, {"navy": "#0F1B3D", "ink": "#FFFFFF"})
    assert text.splitlines()[:5] == [
        "Vũ trụ tối, vài ngôi sao", "Không được gợi ra: trời ban ngày.",
        "Chỉ dùng các màu của bảng màu dự án, ghi bằng mã hex, không ghi tên màu: navy #0F1B3D.",
        "Cần các biểu cảm/tư thế: vui.", "Loại: phông nền (backdrop)."]
    assert "Hạng trong video: nền chính (hero); hạng quyết định cỡ hình trong khung." in text
    assert "Thao tác" not in text and "Bộ phận cử động" not in text
    assert text.endswith("Góc cần có: front (chính diện).")


def test_palette_tokens_missing_from_the_projects_palette_are_named_as_not_to_be_used():
    made = asset(palette_tokens=("navy", "space_blue"))
    line = describe_for_drawing(made, {}, {"navy": "#0F1B3D"}).splitlines()[1]
    assert line == (
        "Chỉ dùng các màu của bảng màu dự án, ghi bằng mã hex, không ghi tên màu: navy #0F1B3D. "
        "Không có trong bảng màu dự án nên không dùng: space_blue.")
    alone = describe_for_drawing(asset(palette_tokens=("space_blue",)), {}, {}).splitlines()[1]
    assert alone == "Không có trong bảng màu dự án nên không dùng: space_blue."


@pytest.mark.parametrize(("kind", "label"), [
    ("character", "nhân vật C"), ("prop", "trang trí"), ("graphic", "graphic phụ trợ"),
    ("backdrop", "nền xa"),
])
def test_the_tier_label_follows_the_kind(kind, label):
    text = describe_for_drawing(asset(kind=kind, tier="background", closest_view="extreme_wide"), {}, {})
    assert f"Hạng trong video: {label} (background);" in text
    assert "Cỡ cảnh gần nhất: viễn cảnh (extreme_wide): hình rất nhỏ hoặc ở xa." in text
    assert "Mức chi tiết khi vẽ: giản lược (silhouette)." in text


def test_an_interaction_without_a_target_names_no_asset():
    made = asset(kind="character", interactions=(AssetInteraction("point", "", "index_finger"),))
    assert "Thao tác hình này làm: chỉ vào (point) bằng index_finger." in describe_for_drawing(made, {}, {})


def test_an_interaction_aimed_at_an_asset_no_longer_in_the_project_stops_the_description():
    with pytest.raises(IllustrationError, match="AST-KEY-001 không còn trong dự án"):
        describe_for_drawing(normalize_asset(ProjectAsset(**ATTACK_HAND)), {}, {})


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
    assert out.states == (
        AssetState("idle", "đứng yên", ("front",)), AssetState("run_fast", "chạy nhanh", ("front",)))
    assert out.to_json()["states"][0] == {"state_id": "idle", "description": "đứng yên", "views": ["front"]}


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


# --- appearance / scale / anchor / facing / content / backdrop_layout / states[].views -------------------

LAYOUT = BackdropLayout(
    layers=(BackdropLayer(" sky ", " trời đêm "), BackdropLayer("near", "đồi")), horizon="low",
    free_zones=(" center ", "lower_left"))


def chart(**kw) -> ProjectAsset:
    return asset(type="chart", kind="graphic", name="Chart", tier="support", **kw)


def test_the_new_fields_are_cleaned_and_returned():
    out = normalize_asset(chart(
        appearance=" cột xanh ", scale_ref="AST-HAND-001", scale_ratio=0.5, anchor=" center ",
        facing="viewer", content=(AssetContent(" axis_x ", " Thời gian "),)))
    assert (out.appearance, out.scale_ref, out.scale_ratio) == ("cột xanh", "AST-HAND-001", 0.5)
    assert (out.anchor, out.facing) == ("center", "viewer")
    assert out.content == (AssetContent("axis_x", "Thời gian"),)
    body = out.to_json()
    assert body["scale"] == {"ref": "AST-HAND-001", "ratio": 0.5}
    assert body["content"] == [{"slot": "axis_x", "text": "Thời gian"}] and body["backdrop_layout"] is None


def test_a_backdrop_layout_is_cleaned_and_a_missing_anchor_or_facing_of_a_backdrop_is_center_and_none():
    out = normalize_asset(asset(backdrop_layout=LAYOUT))
    assert out.backdrop_layout == BackdropLayout(
        layers=(BackdropLayer("sky", "trời đêm"), BackdropLayer("near", "đồi")), horizon="low",
        free_zones=("center", "lower_left"))
    assert (out.anchor, out.facing) == ("center", "none")
    assert out.to_json()["backdrop_layout"] == {
        "layers": [{"layer": "sky", "description": "trời đêm"}, {"layer": "near", "description": "đồi"}],
        "horizon": "low", "free_zones": ["center", "lower_left"]}
    assert normalize_asset(asset(anchor="bottom_center", facing="left")).anchor == "bottom_center"


def test_missing_new_fields_are_empty_and_not_an_error():
    out = normalize_asset(chart())
    assert (out.appearance, out.scale_ref, out.scale_ratio, out.anchor, out.facing) == ("", "", 0.0, "", "")
    assert out.content == () and out.backdrop_layout is None


@pytest.mark.parametrize(("change", "words"), [
    ({"anchor": "middle"}, 'anchor "middle" không hợp lệ'),
    ({"facing": "up"}, 'facing "up" không hợp lệ'),
    ({"scale_ref": "AST-HAND-001"}, "scale.ratio phải là số dương"),
    ({"scale_ref": "AST-HAND-001", "scale_ratio": -1.0}, "scale.ratio phải là số dương"),
    ({"scale_ref": "AST-HAND-001", "scale_ratio": float("inf")}, "scale.ratio phải là số dương"),
    ({"scale_ref": "AST-HAND-001", "scale_ratio": float("nan")}, "scale.ratio phải là số dương"),
    ({"scale_ratio": 2.0}, "scale.ratio phải là 0 khi scale.ref trống"),
    ({"scale_ref": "bàn tay", "scale_ratio": 1.0}, 'scale.ref "bàn tay" không phải mã tài sản'),
    ({"content": (AssetContent("Axis X", "t"),)}, 'slot "Axis X" của content không hợp lệ'),
    ({"content": (AssetContent("axis", "a"), AssetContent("axis", "b"))}, 'slot "axis" của content bị lặp'),
    ({"content": (AssetContent("axis", " "),)}, 'ô "axis" của content thiếu text'),
    ({"backdrop_layout": LAYOUT}, "backdrop_layout chỉ dùng cho phông nền"),
])
def test_wrong_new_values_are_refused_with_a_message_naming_them(change, words):
    with pytest.raises(IllustrationError) as err:
        normalize_asset(chart(**change))
    assert words in str(err.value)


@pytest.mark.parametrize(("layout", "words"), [
    (BackdropLayout(layers=(), horizon="low"), "cần ít nhất một lớp"),
    (BackdropLayout(layers=(BackdropLayer("ground", "đất"),), horizon="low"),
     'lớp phông "ground" không hợp lệ'),
    (BackdropLayout(layers=(BackdropLayer("far", "a"), BackdropLayer("far", "b")), horizon="low"),
     'lớp phông "far" bị lặp'),
    (BackdropLayout(layers=(BackdropLayer("far", " "),), horizon="low"), 'lớp phông "far" thiếu description'),
    (BackdropLayout(layers=(BackdropLayer("far", "a"),), horizon="top"), 'horizon "top"'),
    (BackdropLayout(layers=(BackdropLayer("far", "a"),), horizon=""), 'horizon ""'),
    (BackdropLayout(layers=(BackdropLayer("far", "a"),), horizon="low", free_zones=("middle",)),
     'vùng trống "middle" không hợp lệ'),
    (BackdropLayout(layers=(BackdropLayer("far", "a"),), horizon="low", free_zones=("center", "center")),
     "free_zones có vùng bị lặp"),
])
def test_a_wrong_backdrop_layout_is_refused(layout, words):
    with pytest.raises(IllustrationError) as err:
        normalize_asset(asset(backdrop_layout=layout))
    assert words in str(err.value)


def test_content_belongs_only_to_infographic_and_interface_assets():
    text = (AssetContent("label", "OK"),)
    assert normalize_asset(asset(type="control", kind="prop", content=text)).content == text
    for other in (asset(type="device", kind="prop", content=text), asset(kind="prop", content=text)):
        with pytest.raises(IllustrationError, match="content chỉ dùng cho tài sản nhóm"):
            normalize_asset(other)


def test_the_first_state_is_at_every_view_and_an_empty_later_state_only_at_the_first_view():
    out = normalize_asset(chart(views=("front", "side", "back"), states=(
        AssetState("idle", "yên", ("side",)), AssetState("on", "bật"),
        AssetState("off", "tắt", (" back ", "side")))))
    assert [s.views for s in out.states] == [("front", "side", "back"), ("front",), ("back", "side")]
    assert out.to_json()["states"][2]["views"] == ["back", "side"]


@pytest.mark.parametrize(("views", "words"), [
    (("back",), 'góc "back" không nằm trong views của tài sản'),
    (("left",), 'góc "left" không hợp lệ'),
    (("side", "side"), "có góc bị lặp"),
])
def test_a_state_view_outside_the_asset_views_is_refused(views, words):
    with pytest.raises(IllustrationError) as err:
        normalize_asset(chart(views=("front", "side"), states=(
            AssetState("idle", "yên"), AssetState("on", "bật", views))))
    assert words in str(err.value) and '"on"' in str(err.value)


def test_stored_states_without_any_views_key_read_as_every_state_at_every_view():
    stored = (AssetState("idle", "yên"), AssetState("on", "bật"))
    legacy = explicit_state_views(stored, ("front", "side"), legacy=True)
    assert [s.views for s in legacy] == [("front", "side"), ("front", "side")]
    current = explicit_state_views(
        (AssetState("idle", "yên", ("front",)), AssetState("on", "bật"), AssetState("off", "tắt", ("side",))),
        ("front", "side"), legacy=False)
    assert [s.views for s in current] == [("front", "side"), ("front",), ("side",)]


@pytest.mark.parametrize("change", [
    {"appearance": "cột đỏ"}, {"scale_ref": "AST-HAND-001", "scale_ratio": 0.3}, {"anchor": "bottom_center"},
    {"facing": "left"}, {"content": (AssetContent("axis_x", "t"),)},
    {"states": (AssetState("idle", "yên"), AssetState("on", "bật", ("side",)))},
])
def test_editing_a_new_drawing_field_of_a_drawn_asset_sets_it_back_to_planned(change):
    existing = normalize_asset(chart(
        views=("front", "side"), states=(AssetState("idle", "yên"), AssetState("on", "bật")))).with_(
        asset_id="AST-CHART-001", status=AssetStatus.DRAWN, code="x", version=1)
    assert apply_edit(existing, existing.with_(appearance="")).status == AssetStatus.DRAWN
    assert apply_edit(existing, existing.with_(**change)).status == AssetStatus.PLANNED


def test_a_backdrop_layout_edit_sets_a_drawn_backdrop_back_to_planned():
    existing = asset(status=AssetStatus.DRAWN, code="x", version=1)
    assert apply_edit(existing, existing.with_(backdrop_layout=LAYOUT)).status == AssetStatus.PLANNED


def test_the_scale_ref_cannot_be_the_asset_itself():
    with pytest.raises(IllustrationError, match="chính tài sản này"):
        normalize_asset(chart(asset_id="AST-CHART-001", scale_ref="AST-CHART-001", scale_ratio=1.0))



# --- mô tả gửi bộ vẽ: hình dáng, cỡ, điểm đặt, hướng mặt, chữ cố định, bố cục phông ---------------------


def test_the_description_adds_appearance_scale_anchor_facing_and_fixed_text_in_the_approved_words():
    made = normalize_asset(chart(
        portrayal="Cột cao nhất là điểm nhấn, gợi ra sự chênh lệch rõ.",
        appearance="khung chữ nhật dẹt, bốn cột đứng cách đều.", scale_ref="AST-PRESENTER-001",
        scale_ratio=0.6, anchor="center", facing="none",
        articulation=(AssetArticulation("bar_1", "đáy cột"),),
        content=(AssetContent("axis_x", "2019 2020 2021 2022"), AssetContent("bar_1", "12%"))))
    lines = describe_for_drawing(made, {"AST-PRESENTER-001": "Presenter"}, {}).split("\n")
    assert lines[1] == "Hình dáng: khung chữ nhật dẹt, bốn cột đứng cách đều."
    start = lines.index("Mức chi tiết khi vẽ: vừa (medium).") + 1
    assert lines[start:] == [
        "Cỡ tương đối: cao bằng 0.6 lần Presenter. Khâu dựng dùng số này để đặt cỡ hình trong khung; khi vẽ, "
        "giữ cho phần nào chạm hay khớp với Presenter có tỉ lệ hợp với cỡ đó.",
        "Điểm đặt của cả hình: giữa — hình lơ lửng, hoặc là hình đồ hoạ; điểm đặt là tâm của hình (center).",
        "Hướng mặt ở góc front (chính diện): không có hướng (none).",
        "Bộ phận cử động: bar_1 (điểm xoay: đáy cột).",
        "Chữ cố định trên hình, chép đúng từng ký tự; mỗi ô là một phần tách riêng, ghi ở đoạn Ô CHỮ của yêu "
        "cầu dựng. Ngoài các ô này, hình không có chữ nào khác:",
        "- axis_x: «2019 2020 2021 2022»",
        "- bar_1: «12%»",
        "Góc cần có: front (chính diện).",
    ]


def test_the_description_of_a_backdrop_lays_out_its_layers_horizon_and_free_zones():
    made = normalize_asset(asset(
        portrayal="Một xưởng nhỏ yên tĩnh, ánh sáng chiều ấm.",
        backdrop_layout=BackdropLayout(
            layers=(BackdropLayer("sky", "trời chiều nhạt qua ô cửa sổ lớn."),
                    BackdropLayer("mid", "tường gạch và giá dụng cụ.")),
            horizon="low", free_zones=("center", "center_right"))))
    lines = describe_for_drawing(made, {}, {}).split("\n")
    anchor = (
        "Điểm đặt của cả hình: giữa — hình lơ lửng, hoặc là hình đồ hoạ; điểm đặt là tâm của hình (center).")
    assert lines[lines.index(anchor):] == [
        anchor,
        "Hướng mặt ở góc front (chính diện): không có hướng (none).",
        "Bố cục phông, các lớp từ xa đến gần; mỗi lớp vẽ trong nhánh layer cùng tên, lớp không có trong danh "
        "sách thì nhánh đó trả null:",
        "- sky (trời): trời chiều nhạt qua ô cửa sổ lớn.",
        "- mid (giữa): tường gạch và giá dụng cụ.",
        "Đường chân trời hay mép mặt sàn: thấp, ở phần dưới khung (low).",
        "Vùng để trống cho tài sản khác đứng vào, không vẽ chi tiết rối mắt ở đó: giữa (center), "
        "giữa-phải (center_right).",
        "Góc cần có: front (chính diện).",
    ]


def test_a_backdrop_layout_without_free_zones_has_no_free_zone_line():
    made = normalize_asset(asset(backdrop_layout=BackdropLayout(
        layers=(BackdropLayer("far", "núi"),), horizon="none")))
    text = describe_for_drawing(made, {}, {})
    assert "Đường chân trời hay mép mặt sàn: không có (none)." in text and "Vùng để trống" not in text


def test_a_scale_reference_no_longer_in_the_project_is_said_not_to_compare_and_missing_fields_are_left_out():
    made = normalize_asset(chart(scale_ref="AST-GONE-001", scale_ratio=2.0))
    text = describe_for_drawing(made, {}, {})
    assert "Cỡ tương đối: không so với tài sản nào." in text.split("\n")
    for head in ("Hình dáng", "Điểm đặt", "Hướng mặt", "Chữ cố định", "Bố cục phông"):
        assert head not in text
    assert "Cỡ tương đối" not in describe_for_drawing(normalize_asset(chart()), {}, {})


def test_the_facing_at_other_views_is_asked_only_when_the_asset_has_other_views():
    one = describe_for_drawing(normalize_asset(chart(facing="right")), {}, {}).split("\n")
    assert "Hướng mặt ở góc front (chính diện): quay sang phải màn hình (right)." in one
    assert "Ở các góc khác, giữ cùng phía quay khi góc đó còn thấy được hướng." not in one
    turned = normalize_asset(chart(facing="left", views=("side", "front")))
    two = describe_for_drawing(turned, {}, {}).split("\n")
    at = two.index("Hướng mặt ở góc side (ngang): quay sang trái màn hình (left).")
    assert two[at + 1] == "Ở các góc khác, giữ cùng phía quay khi góc đó còn thấy được hướng."
