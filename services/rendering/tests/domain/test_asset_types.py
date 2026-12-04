"""Bộ loại tài sản: nhóm, loại, kind và yêu cầu mặc định."""

from __future__ import annotations

from domain.asset_types import GROUP_IDS, GROUPS, TYPES, TYPES_BY_ID, asset_type, catalog_json
from domain.project_asset import KINDS

EXPECTED_TYPE_COUNT = 39
EXPECTED_GROUP_COUNT = 9


def test_the_catalog_holds_nine_groups_and_every_type_of_the_requirements_table():
    assert len(GROUPS) == EXPECTED_GROUP_COUNT
    assert len(TYPES) == EXPECTED_TYPE_COUNT == len(TYPES_BY_ID), "type ids must be unique"


def test_every_type_belongs_to_a_known_group_and_a_drawer_kind():
    for t in TYPES:
        assert t.group_id in GROUP_IDS, f"{t.type_id} has an unknown group"
        assert t.kind in KINDS, f"{t.type_id} has an unknown kind"
        assert t.label.strip() and t.layer_hints.strip()
    assert {t.group_id for t in TYPES} == set(GROUP_IDS), "every group has at least one type"


def test_kinds_follow_the_requirements_table():
    assert TYPES_BY_ID["human"].kind == "character"
    assert TYPES_BY_ID["device"].kind == "prop"
    assert TYPES_BY_ID["backdrop"].kind == "backdrop"
    assert TYPES_BY_ID["chart"].kind == "graphic"
    assert TYPES_BY_ID["set_piece"].kind == "prop"


def test_lookup_and_json_catalog():
    assert asset_type("device").needs_articulation is True
    assert asset_type("nope") is None and asset_type("") is None
    body = catalog_json()
    assert len(body["groups"]) == EXPECTED_GROUP_COUNT and len(body["types"]) == EXPECTED_TYPE_COUNT
    assert set(body["types"][0]) == {
        "type_id", "group_id", "kind", "label", "needs_articulation", "needs_states", "layer_hints"}
