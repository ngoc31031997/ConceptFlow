"""Luật giá trị V1: prop của kit chỉ nhận giá trị có trong danh sách của nó, báo dòng và giá trị hợp lệ."""

from __future__ import annotations

from pathlib import Path

import pytest

from domain.kits import load_skeletons, load_vocabulary
from domain.material import system_materials
from domain.vocabulary_rules import (
    REQUIRED_LISTS,
    KitValues,
    check_values,
    literal_values,
    require_vocabulary,
    uses_material,
)

PROJECT = Path(__file__).resolve().parents[2] / "remotion_project"
VOCABULARY = load_vocabulary(PROJECT)
SKELETONS = load_skeletons(PROJECT)
TABLE = [m.name for m in system_materials() if m.name != "paper"]
VALUES = KitValues(VOCABULARY, SKELETONS, TABLE)


def messages(code: str, values: KitValues = VALUES) -> list[tuple[int, str]]:
    return [(f.line, f.message) for f in check_values(code, values)]


@pytest.mark.parametrize("component, prop, good, bad, list_name", [
    ("Rig", "mood", "happy", "furious", "MOODS"),
    ("Eyes", "mood", "sad", "sleepy", "MOODS"),
    ("Brows", "mood", "angry", "raised", "MOODS"),
    ("Mouth", "mood", "pain", "smile", "MOODS"),
    ("Person", "mood", "worried", "calm", "MOODS"),
    ("Tooth", "mood", "surprised", "evil", "MOODS"),
    ("Person", "pose", "lookUp", "run", "PERSON_POSES"),
    ("Person", "toPose", "jump", "fly", "PERSON_POSES"),
    ("Person", "age", "elder", "teen", "PERSON_AGES"),
    ("Person", "outfit", "coat", "suit", "PERSON_OUTFITS"),
    ("Person", "hairStyle", "bun", "curly", "HAIR_STYLES"),
    ("Person", "framing", "bust", "close", "PERSON_FRAMINGS"),
    ("Mechanism", "view", "cutaway", "inside", "MECHANISM_VIEWS"),
    ("Airplane", "view", "exploded", "top", "MECHANISM_VIEWS"),
    ("Part", "motion", "hinge", "spin", "PART_MOTIONS"),
    ("ReachingHand", "pose", "grip", "fist", "HAND_POSES"),
    ("ShaderLayer", "shader", "caustics", "fire", "SHADER_NAMES"),
    ("MeadowBackdrop", "layer", "far", "ground", "BACKDROP_LAYERS"),
])
def test_each_vocabulary_prop_passes_a_listed_value_and_names_the_valid_ones_for_another(
    component, prop, good, bad, list_name,
):
    assert messages(f'<{component} {prop}="{good}" />') == []
    assert messages(f'const a = 1;\n<{component} {prop}="{bad}" />') == [
        (2, f'<{component}> {prop} "{bad}" không có (có: {", ".join(VOCABULARY[list_name])})')]


def test_a_material_not_in_the_table_fails_and_passes_once_the_table_has_it():
    code = 'const x = 1;\n\n<Shape material="paper" color={c} rect={{x: 0, y: 0, w: 1, h: 1}} />'
    assert messages(code) == [(3, f'<Shape> material "paper" không có (có: {", ".join(TABLE)})')]
    assert messages(code, KitValues(VOCABULARY, SKELETONS, [*TABLE, "paper"])) == []


def test_materials_are_not_checked_when_the_table_could_not_be_read():
    assert messages('<Shape material="paper" />', KitValues(VOCABULARY, SKELETONS, None)) == []


def test_person_run_in_shot_code_lists_the_fourteen_poses():
    shot = """export const Shot1: React.FC = () => (
  <AbsoluteFill>
    <Person x={960} y={600} size={420} pose="run" mood="happy" />
  </AbsoluteFill>
);"""
    found = check_values(shot, VALUES)
    assert len(VOCABULARY["PERSON_POSES"]) == 14
    assert [(f.rule, f.line) for f in found] == [("V1", 3)]
    assert found[0].message == (
        '<Person> pose "run" không có (có: stand, sit, wave, point, think, cheer, ouch, shrug, walk, hold, '
        'reach, crouch, jump, lookUp)')


@pytest.mark.parametrize("value", ["{'run'}", '{"run"}', "'run'", '"run"'])
def test_every_literal_spelling_is_read(value):
    assert [line for line, _ in messages(f"<Person pose={value} />")] == [1]


def test_both_branches_of_a_ternary_are_checked_on_their_own_lines():
    code = ("<Person\n  pose={talking\n    ? 'wave'\n    : 'run'}\n"
            "  mood={a ? (b ? 'happy' : 'grumpy') : 'sad'} />")
    assert [(line, msg.split(" không")[0]) for line, msg in messages(code)] == [
        (4, '<Person> pose "run"'), (5, '<Person> mood "grumpy"')]


@pytest.mark.parametrize("value", [
    "{pose}", "{`ru${'n'}`}", "{pickPose('run')}", "{poses[i]}", "{p ?? 'stand'}", "{a?.b ? x : y}",
])
def test_dynamic_values_are_left_to_tsc_and_the_renderer(value):
    assert messages(f"<Person pose={value} />") == []


def test_a_tag_with_arrows_and_comparisons_in_its_props_is_read_to_its_real_end():
    code = "<Person onX={() => a > b} still={n > 2} pose=\"run\" />"
    assert [msg.split(" không")[0] for _, msg in messages(code)] == ['<Person> pose "run"']


def test_bone_names_follow_the_skeleton_of_the_enclosing_rig():
    code = """<Rig skeleton="bird" height={200}>
  <Bone name="wingL" pivot={[0, 0]}>
    <Bone name="armL" pivot={[0, 0]} />
  </Bone>
</Rig>
<Rig skeleton="humanoid" height={200}>
  <Bone name="armL" pivot={[0, 0]} />
  <Bone name="tail" pivot={[0, 0]} />
</Rig>
<Bone name="anything" pivot={[0, 0]} />"""
    found = messages(code)
    assert [(line, msg.split(" (có")[0]) for line, msg in found] == [
        (3, '<Bone> name "armL" không có trong bộ xương bird'),
        (8, '<Bone> name "tail" không có trong bộ xương humanoid'),
    ]
    assert found[0][1].endswith(f"(có: {', '.join(SKELETONS['bird'])})")


def test_bones_under_a_rig_with_a_dynamic_skeleton_are_not_checked():
    assert messages('<Rig skeleton={kind} height={1}><Bone name="whatever" pivot={[0, 0]} /></Rig>') == []


def test_rig_skeleton_and_cycle_name_are_checked():
    code = '<Rig skeleton="dragon" cycle={{name: \'gallop\', period: 1}} height={1}>\n</Rig>'
    assert [msg.split(" (có")[0] for _, msg in messages(code)] == [
        '<Rig> skeleton "dragon" không có', '<Rig> cycle "gallop" không có']
    assert messages("<Rig skeleton=\"fish\" cycle={{name: 'swim'}} height={1}></Rig>") == []


def test_a_figure_with_its_own_mood_type_is_not_held_to_the_kit_moods():
    assert messages('<Germ mood="evil" /><MyBug mood="sleepy" pose="run" />') == []


def test_a_missing_vocabulary_list_is_a_packaging_error():
    require_vocabulary(VOCABULARY)
    broken = {k: v for k, v in VOCABULARY.items() if k != "PERSON_POSES"}
    with pytest.raises(ValueError, match="PERSON_POSES"):
        require_vocabulary(broken)
    with pytest.raises(ValueError, match="PERSON_POSES"):
        check_values('<Person pose="run" />', KitValues(broken, SKELETONS, TABLE))
    assert set(REQUIRED_LISTS) <= set(VOCABULARY)


def test_the_kit_sources_themselves_pass_the_rule():
    for path in sorted((PROJECT / "src" / "conceptflow-mini").glob("*.tsx")):
        values = KitValues(VOCABULARY, SKELETONS, [m.name for m in system_materials()])
        assert check_values(path.read_text(encoding="utf-8"), values) == [], path.name


def test_literal_values_reads_a_prop_of_every_component_with_its_line():
    code = "<Shape material='glass' />\n<Lamp material={on ? 'velvet' : 'glass'} />"
    assert literal_values(code, "material") == [("glass", 1), ("velvet", 2), ("glass", 2)]


@pytest.mark.parametrize("code, used", [
    ('<Shape material="velvet" />', True),
    ("<Shape material='velvet' />", True),
    ("<Shape material={'velvet'} />", True),
    ("<Shape material={on ? 'velvet' : 'glass'} />", True),
    ("<Shape material={on ? 'glass' : \"velvet\"} />", True),
    ('<Shape material="velvets" /> velvet', False),
    ("<Shape material={velvet} />", False),
])
def test_uses_material_reads_the_same_literals_as_the_rule(code, used):
    assert uses_material(code, "velvet") is used
