"""Đọc code của tài sản dự án: bộ phận cơ thể do `<Person>` dựng được tính là đã có."""

from application.project_assets import CODE_OK, CodeReading, _code_check_row, read_code
from domain.project_asset import AssetArticulation, AssetState, ProjectAsset

PERSON = """import React from 'react';
import {Person, type FigureProps, type PersonView} from './conceptflow-mini/illustration';

export function Walker({angle = 'front', ...fig}: FigureProps & {angle?: PersonView}) {
  return <Person {...fig} view={angle} pose="walk" />;
}
"""
FLAP = '<Part name="visor_flip" pivot={[0, 0]}>x</Part>'
BODY_PARTS = ("head", "left_arm", "right_arm", "torso")


def human(code, *parts):
    return ProjectAsset(
        project_id="p1", asset_id="AST-WALKER-001", name="Walker", type="human",
        views=("front", "side"), states=(AssetState("idle"),),
        articulation=tuple(AssetArticulation(p, "0,0") for p in parts), code=code)


def test_body_parts_covered_by_person_count_as_found():
    asset = human(PERSON, *BODY_PARTS)
    row = _code_check_row(asset)
    assert row["parts"] == {"found": 4, "required": 4}
    assert row["status"] == CODE_OK and row["errors"] == []


def test_a_costume_part_still_needs_its_own_part():
    parts = (*BODY_PARTS, "visor_flip")
    missing = _code_check_row(human(PERSON, *parts))
    assert missing["parts"] == {"found": 4, "required": 5}
    assert any(e.startswith("[P1]") and "visor_flip" in e for e in missing["errors"])
    covered = _code_check_row(human(PERSON.replace("return <Person", f"const m = {FLAP};\n  return <Person"), *parts))
    assert covered["parts"] == {"found": 5, "required": 5} and covered["errors"] == []


def test_has_part_does_not_credit_body_parts_to_code_without_person():
    plain = CodeReading(CODE_OK, (), frozenset({"visor_flip"}), "export function A() { return null; }")
    assert plain.has_part("visor_flip") and not plain.has_part("head")
    assert read_code(human(PERSON, *BODY_PARTS)).has_part("left_arm")
