"""CÁCH GỌI của các hình có sẵn liệt kê đúng giá trị mà code TypeScript chấp nhận."""

from __future__ import annotations

import re
from pathlib import Path

import pytest

from domain.illustration import _FIGURES
from domain.kits import load_vocabulary

PROJECT = Path(__file__).resolve().parents[2] / "remotion_project"
USAGE = {row[0]: row[5] for row in _FIGURES}


def listed(usage: str, prop: str) -> list[str]:
    """Các giá trị của `prop="a"|"b"` trong một dòng CÁCH GỌI."""
    match = re.search(rf'\b{prop}=("[^"]+"(?:\|"[^"]+")*)', usage)
    assert match, f"CÁCH GỌI không liệt kê {prop}: {usage}"
    return re.findall(r'"([^"]+)"', match.group(1))


@pytest.mark.parametrize(("figure", "prop", "list_name"), [
    ("Person", "pose", "PERSON_POSES"),
    ("Person", "mood", "MOODS"),
    ("Person", "age", "PERSON_AGES"),
    ("Person", "outfit", "PERSON_OUTFITS"),
    ("Person", "hairStyle", "HAIR_STYLES"),
    ("Person", "framing", "PERSON_FRAMINGS"),
    ("Tooth", "mood", "MOODS"),
])
def test_usage_lists_exactly_the_vocabulary_values(figure, prop, list_name):
    assert listed(USAGE[figure], prop) == load_vocabulary(PROJECT)[list_name]


def test_person_usage_has_every_pose_of_the_vocabulary():
    poses = listed(USAGE["Person"], "pose")
    assert "float" in poses and len(poses) == len(load_vocabulary(PROJECT)["PERSON_POSES"])


def test_germ_usage_lists_the_moods_and_variants_its_code_accepts():
    source = (PROJECT / "src/conceptflow-mini/illustration.tsx").read_text(encoding="utf-8")
    declared = re.search(r"mood\?: ((?:'\w+'(?: \| )?)+); variant\?: number", source)
    assert declared, "kiểu prop của Germ đã đổi: cập nhật CÁCH GỌI và test này"
    assert listed(USAGE["Germ"], "mood") == re.findall(r"'(\w+)'", declared.group(1))
    assert "variant={0|1|2|3}" in USAGE["Germ"]
