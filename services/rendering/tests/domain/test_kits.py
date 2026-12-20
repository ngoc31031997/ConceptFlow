"""The skeletons the Remotion bundle draws with, read by Python from the same JSON the bundle imports."""

from pathlib import Path

import pytest

from domain.kits import load_person_body, load_skeletons, load_vocabulary

PROJECT = Path(__file__).resolve().parents[2] / "remotion_project"


def test_every_skeleton_has_exactly_one_root_and_only_known_parents():
    for name, tree in load_skeletons(PROJECT).items():
        roots = [bone for bone, parent in tree.items() if parent is None]
        assert len(roots) == 1, name
        assert all(parent is None or parent in tree for parent in tree.values()), name


def test_the_humanoid_has_the_bones_a_person_is_drawn_with():
    humanoid = load_skeletons(PROJECT)["humanoid"]
    bones = {"hips", "spine", "head", "armL", "foreArmL", "armR", "foreArmR"}
    bones |= {"thighL", "shinL", "thighR", "shinR"}
    assert bones == set(humanoid)


def test_vocabulary_lists_the_closed_values_kit_code_takes():
    vocabulary = load_vocabulary(PROJECT)
    assert vocabulary["MOODS"][0] == "neutral" and "angry" in vocabulary["MOODS"]
    assert vocabulary["MECHANISM_VIEWS"] == ["outside", "cutaway", "exploded"]
    assert {"stand", "lookUp"} <= set(vocabulary["PERSON_POSES"])
    assert all(len(set(values)) == len(values) for values in vocabulary.values())


def test_vocabulary_cycle_names_keep_their_order():
    assert load_vocabulary(PROJECT)["CYCLE_NAMES"] == ["walk", "run", "fly", "swim", "crawl"]


def test_vocabulary_missing_file_raises_a_clear_error(tmp_path):
    with pytest.raises(ValueError, match="npm run vocabulary"):
        load_vocabulary(tmp_path)


def test_vocabulary_broken_file_raises_a_clear_error(tmp_path):
    kit = tmp_path / "src" / "conceptflow-mini"
    kit.mkdir(parents=True)
    (kit / "vocabulary.json").write_text("{not json", encoding="utf-8")
    with pytest.raises(ValueError, match="vocabulary.json"):
        load_vocabulary(tmp_path)
    (kit / "vocabulary.json").write_text('{"MOODS": []}', encoding="utf-8")
    with pytest.raises(ValueError, match="mảng chuỗi không rỗng"):
        load_vocabulary(tmp_path)


def test_person_body_has_every_view_with_the_joints_a_wear_piece_reads():
    body = load_person_body(PROJECT)
    assert set(body["views"]) == set(load_vocabulary(PROJECT)["PERSON_VIEWS"])
    joints = {"neck", "head", "shoulderL", "shoulderR", "hipL", "hipR", "root", "waist"}
    for name, view in body["views"].items():
        assert set(view["joints"]) == joints, name
        assert all(len(view[key]) >= 3 for key in ("torso", "pants", "collar")), name


def test_person_body_missing_or_broken_file_raises_a_clear_error(tmp_path):
    with pytest.raises(ValueError, match="person-body.json"):
        load_person_body(tmp_path)
    folder = tmp_path / "src" / "conceptflow-mini"
    folder.mkdir(parents=True)
    (folder / "person-body.json").write_text("[]", encoding="utf-8")
    with pytest.raises(ValueError, match="không rỗng"):
        load_person_body(tmp_path)
