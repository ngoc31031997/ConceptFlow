"""Hồ sơ vật liệu: luật kiểm tra, bộ vật liệu hệ thống và cách nạp lại không đè chỉnh sửa của Creator."""

from __future__ import annotations

from dataclasses import replace

import pytest

from domain.material import (
    GRAIN_FREQUENCY_MAX,
    GRAIN_FREQUENCY_MIN,
    GROUPS,
    SPECULAR_CHANNELS,
    TEXTURE_CHANNELS,
    InvalidMaterialError,
    Material,
    MaterialProfile,
    parse_position,
    parse_profile,
    profile_from_json,
    seeded_profile,
    system_materials,
    validate_name,
)

# Cách bộ vẽ trong material.tsx vẽ 13 vật liệu gốc, chép từ các hằng của nó:
# THIN_MATERIALS, GLOSSY_MATERIALS (kit.specular[tên], hệ số 1), vân kit.texture[tên] hệ số 1 với
# TEXTURE_FREQUENCY, và nhánh riêng của emissive.
OLD_THIN = {"skin", "leaf", "organic"}
OLD_GLOSSY = {"glossy", "metal", "glass"}
OLD_TEXTURE_FREQUENCY = {"fur": 0.7, "fabric": 0.9, "wood": 0.04, "stone": 0.25, "organic": 0.18, "leaf": 0.3}
OLD_NAMES = ["matte", "glossy", "metal", "glass", "skin", "fur", "fabric", "wood", "stone", "organic", "leaf",
             "liquid", "emissive"]

# Bảng (c) của câu chữ đã duyệt: name → (group, label, ai_description).
APPROVED = {
    "matte": ("surface", "Mờ", "mờ"),
    "glossy": ("surface", "Bóng", "bóng"),
    "plastic": ("surface", "Nhựa", "nhựa"),
    "rubber": ("surface", "Cao su", "cao su"),
    "ceramic": ("surface", "Sứ, gốm men", "sứ, gốm men"),
    "metal": ("metal", "Kim loại", "vàng, đồng, thép, bạc đều là metal, phân biệt bằng color"),
    "glass": ("transparent", "Kính", "kính"),
    "ice": ("transparent", "Băng", "băng"),
    "crystal": ("transparent", "Pha lê, đá quý", "pha lê, đá quý"),
    "liquid": ("transparent", "Chất lỏng", "nước, chất lỏng"),
    "skin": ("living", "Da", "da người, da vật"),
    "fur": ("living", "Lông thú", "lông thú"),
    "feather": ("living", "Lông vũ", "lông vũ"),
    "scales": ("living", "Vảy", "vảy"),
    "bone": ("living", "Xương, ngà, vỏ ốc", "xương, ngà, vỏ ốc"),
    "organic": ("living", "Thịt, mô, quả", "thịt, mô, quả"),
    "leaf": ("living", "Lá", "lá, cánh hoa"),
    "fabric": ("material", "Vải", "vải"),
    "leather": ("material", "Da thuộc", "da thuộc"),
    "paper": ("material", "Giấy", "giấy, sách, bản đồ"),
    "cardboard": ("material", "Bìa các-tông", "bìa các-tông"),
    "wood": ("material", "Gỗ", "gỗ"),
    "stone": ("material", "Đá", "đá"),
    "clay": ("material", "Đất nung", "đất nung, gốm mộc"),
    "concrete": ("material", "Bê tông", "bê tông"),
    "brick": ("material", "Gạch", "gạch"),
    "sand": ("nature", "Cát", "cát"),
    "soil": ("nature", "Đất", "đất"),
    "snow": ("nature", "Tuyết", "tuyết"),
    "smoke": ("nature", "Khói, mây, sương", "khói, mây, sương"),
    "emissive": ("light", "Phát sáng", "đèn, màn hình, mặt trời"),
    "fire": ("light", "Lửa", "lửa, than hồng"),
}


def body(**overrides) -> dict:
    raw = {
        "name": "velvet", "label": "Nhung", "group": "material", "ai_description": "vải nhung, rèm",
        "specular_channel": "glossy", "specular_scale": 0.2, "texture_channel": "fabric",
        "texture_scale": 0.8, "grain_frequency": 1.1, "thin": False, "emissive": False,
    }
    raw.update(overrides)
    return raw


def by_name() -> dict[str, Material]:
    return {m.name: m for m in system_materials()}


def test_the_system_set_has_the_32_approved_materials_in_the_approved_order_and_wording():
    materials = system_materials()
    assert [m.name for m in materials] == list(APPROVED)
    for m in materials:
        assert (m.profile.group, m.profile.label, m.profile.ai_description) == APPROVED[m.name], m.name
    assert [m.position for m in materials] == list(range(32))
    assert all(m.is_system and m.system_profile == m.profile and not m.is_modified for m in materials)


def test_every_system_profile_passes_the_same_rules_as_a_creator_material():
    for m in system_materials():
        assert parse_profile({"name": m.name, **m.profile.to_json()}) == m.profile, m.name
        validate_name(m.name)


@pytest.mark.parametrize("name", OLD_NAMES)
def test_the_13_original_materials_are_drawn_exactly_as_the_drawer_constants_drew_them(name):
    p = by_name()[name].profile
    if name == "emissive":
        assert p.emissive and p.specular_channel == "none" and p.texture_channel == "none"
        return
    assert not p.emissive
    assert p.softness == 0.0, "hard edge"
    assert p.thin is (name in OLD_THIN), "thin edge"
    if name in OLD_GLOSSY:
        assert (p.specular_channel, p.specular_scale) == (name, 1.0), "specular from kit.specular[name]"
    else:
        assert p.specular_channel == "none", "no specular"
    if name in OLD_TEXTURE_FREQUENCY:
        assert (p.texture_channel, p.texture_scale, p.grain_frequency) == (
            name, 1.0, OLD_TEXTURE_FREQUENCY[name]), "grain from kit.texture[name]"
    else:
        assert p.texture_channel == "none", "no grain"


def test_new_materials_borrow_the_planned_channels():
    m = by_name()
    assert m["paper"].profile.thin and m["paper"].profile.texture_channel == "fabric"
    assert m["paper"].profile.grain_frequency > m["fabric"].profile.grain_frequency
    assert m["crystal"].profile.specular_scale == 1.5 and m["crystal"].profile.specular_channel == "glass"
    assert m["fire"].profile.emissive
    assert m["smoke"].profile == replace(
        m["smoke"].profile, specular_channel="none", texture_channel="none", thin=True)


@pytest.mark.parametrize("name", ["paper", "ab", "x" * 24])
def test_a_lowercase_slug_of_2_to_24_letters_is_a_valid_name(name):
    assert validate_name(name) == name


@pytest.mark.parametrize("name", ["", "a", "x" * 25, "Paper", "giấy", "pa-per", "pa per", "p4per", None, 3])
def test_any_other_name_is_rejected_in_vietnamese(name):
    with pytest.raises(InvalidMaterialError, match="Tên vật liệu"):
        validate_name(name)


def test_a_complete_body_parses_into_a_profile():
    assert parse_profile(body()) == MaterialProfile(
        label="Nhung", group="material", ai_description="vải nhung, rèm", specular_channel="glossy",
        specular_scale=0.2, texture_channel="fabric", texture_scale=0.8, grain_frequency=1.1)


@pytest.mark.parametrize("field,value,message", [
    ("label", "", "Tên hiển thị không được để trống"),
    ("label", "   ", "Tên hiển thị không được để trống"),
    ("label", "x" * 61, "Tên hiển thị dài quá 60"),
    ("label", None, "Tên hiển thị"),
    ("ai_description", "", "Mô tả cho AI không được để trống"),
    ("ai_description", "x" * 401, "Mô tả cho AI dài quá 400"),
    ("group", "metals", "`group` phải là một trong: " + ", ".join(GROUPS)),
    ("specular_channel", "chrome", "`specular_channel` phải là một trong: " + ", ".join(SPECULAR_CHANNELS)),
    ("texture_channel", "silk", "`texture_channel` phải là một trong: " + ", ".join(TEXTURE_CHANNELS)),
    ("specular_scale", -0.1, "`specular_scale` phải là một số từ 0 đến 2"),
    ("specular_scale", 2.01, "`specular_scale`"),
    ("specular_scale", "1", "`specular_scale`"),
    ("specular_scale", True, "`specular_scale`"),
    ("texture_scale", 3, "`texture_scale` phải là một số từ 0 đến 2"),
    ("grain_frequency", 0.004, "`grain_frequency` phải là một số từ 0.005 đến 2"),
    ("grain_frequency", 2.5, "`grain_frequency`"),
    ("grain_frequency", float("nan"), "`grain_frequency`"),
    ("thin", "yes", "`thin` phải là true hoặc false"),
    ("emissive", 1, "`emissive` phải là true hoặc false"),
    ("softness", -0.1, "`softness` phải là một số từ 0 đến 1"),
    ("softness", 1.01, "`softness`"),
    ("softness", "0.5", "`softness`"),
    ("softness", True, "`softness`"),
    ("softness", None, "`softness`"),
])
def test_each_field_rule_rejects_with_a_vietnamese_message(field, value, message):
    with pytest.raises(InvalidMaterialError) as caught:
        parse_profile(body(**{field: value}))
    assert message in str(caught.value)


@pytest.mark.parametrize("field", ["label", "group", "ai_description", "specular_channel", "specular_scale",
                                   "texture_channel", "texture_scale", "grain_frequency", "thin", "emissive"])
def test_every_profile_field_is_required(field):
    raw = body()
    del raw[field]
    with pytest.raises(InvalidMaterialError):
        parse_profile(raw)


def test_range_edges_are_accepted_and_a_none_channel_keeps_its_scale():
    p = parse_profile(body(specular_channel="none", specular_scale=2, texture_scale=0,
                           grain_frequency=GRAIN_FREQUENCY_MIN))
    assert (p.specular_channel, p.specular_scale, p.texture_scale) == ("none", 2.0, 0.0)
    assert parse_profile(body(grain_frequency=GRAIN_FREQUENCY_MAX)).grain_frequency == 2.0


def test_position_is_optional_and_must_be_a_non_negative_integer():
    assert parse_position({}) is None
    assert parse_position({"position": 0}) == 0
    for bad in (-1, 1.5, "3", True):
        with pytest.raises(InvalidMaterialError, match="position"):
            parse_position({"position": bad})


def test_to_json_has_the_contract_fields_and_never_the_system_profile():
    paper = by_name()["paper"]
    edited = replace(paper, profile=replace(paper.profile, label="Giấy báo"))
    out = edited.to_json()
    assert set(out) == {
        "name", "label", "group", "ai_description", "specular_channel", "specular_scale", "texture_channel",
        "texture_scale", "grain_frequency", "thin", "emissive", "softness", "position", "is_system",
        "is_modified", "created_at", "updated_at"}
    assert out["is_modified"] is True and out["label"] == "Giấy báo"
    assert Material(name="velvet", profile=parse_profile(body())).to_json()["is_modified"] is False


def test_reseeding_keeps_a_creator_edit_and_follows_new_shipped_values_otherwise():
    shipped_before = by_name()["paper"].profile
    shipped_after = replace(shipped_before, texture_scale=0.7)
    edited = replace(shipped_before, label="Giấy báo")
    assert seeded_profile(edited, shipped_before, shipped_after) == edited
    assert seeded_profile(shipped_before, shipped_before, shipped_after) == shipped_after
    assert seeded_profile(edited, None, shipped_after) == edited


def test_smoke_is_the_only_soft_system_material():
    soft = {m.name: m.profile.softness for m in system_materials() if m.profile.softness > 0}
    assert list(soft) == ["smoke"]
    assert 0 < soft["smoke"] <= 1


def test_softness_is_optional_in_a_body_and_defaults_to_a_hard_edge():
    assert parse_profile(body()).softness == 0.0
    assert parse_profile(body(softness=0)).softness == 0.0
    assert parse_profile(body(softness=1)).softness == 1.0
    assert parse_profile(body(softness=0.35)).softness == 0.35


def test_softness_counts_for_is_modified_and_round_trips_through_the_stored_system_profile():
    smoke = by_name()["smoke"]
    assert replace(smoke, profile=replace(smoke.profile, softness=0.2)).is_modified
    assert profile_from_json(smoke.profile.to_json()) == smoke.profile


def test_a_stored_system_profile_from_before_softness_reads_as_a_hard_edge():
    stored = by_name()["smoke"].profile.to_json()
    del stored["softness"]
    assert profile_from_json(stored).softness == 0.0


def test_reseeding_an_unedited_row_stored_before_softness_takes_the_shipped_softness():
    shipped = by_name()["smoke"].profile
    old_json = replace(shipped, softness=0.0).to_json()
    del old_json["softness"]
    stored_system = profile_from_json(old_json)
    # The new column gives every existing row softness 0, so an unedited row equals its stored profile.
    unedited = replace(shipped, softness=0.0)
    assert seeded_profile(unedited, stored_system, shipped) == shipped
    edited = replace(unedited, label="Sương sớm")
    assert seeded_profile(edited, stored_system, shipped) == edited
