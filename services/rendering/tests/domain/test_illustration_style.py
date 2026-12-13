"""Bộ kiểm tra style: mỗi luật có ca vi phạm, và hình mẫu chuẩn phải sạch hoàn toàn."""

import json
from pathlib import Path

import pytest

from domain.illustration_style import check_style
from domain.kits import load_vocabulary
from domain.material import system_materials
from domain.vocabulary_rules import KitValues

PROJECT = Path(__file__).resolve().parents[2] / "remotion_project"
SKELETONS = json.loads((PROJECT / "src/conceptflow-mini/skeletons.json").read_text())
VALUES = KitValues(load_vocabulary(PROJECT), SKELETONS, [m.name for m in system_materials()])

SHAPES = "\n".join(
    f"      <Shape material=\"matte\" color={{color}} rect={{{{x: {i * 8}, y: 40, w: 6, h: 20}}}} />"
    for i in range(30)
)

CLEAN = f"""import React from 'react';
import {{useCurrentFrame}} from 'remotion';
import {{Figure, type FigureProps}} from './conceptflow-mini/illustration';
import {{Shape}} from './conceptflow-mini/material';

export function Blob({{color = '#FF9F43', ...fig}}: FigureProps & {{color?: string}}) {{
  const frame = useCurrentFrame();
  const bob = fig.still ? 0 : Math.sin(frame / 14) * 2;
  return (
    <Figure {{...fig}} size={{fig.size ?? 200}} vw={{200}} vh={{200}}>
      <g transform={{`translate(0 ${{bob}})`}}>
{SHAPES}
      </g>
    </Figure>
  );
}}
"""

HUMANOID_BONES = list(SKELETONS["humanoid"])

#: CLEAN nhận prop angle và vẽ một nhánh cho mỗi góc front, side.
ANGLED = CLEAN.replace(
    "{color = '#FF9F43', ...fig}: FigureProps & {color?: string}",
    "{color = '#FF9F43', angle = 'front', ...fig}: FigureProps & {color?: string; angle?: 'front' | 'side'}",
).replace("<g transform", "{angle === 'side' ? <g /> : null}<g transform", 1)


def with_parts(code, *names):
    """`code` có một <Mechanism> chứa một <Part> cho mỗi tên."""
    parts = "".join(f'<Part name="{n}" pivot={{[0, 0]}}>x</Part>' for n in names)
    return code.replace("<g transform", f"<Mechanism>{parts}</Mechanism><g transform", 1)


def rig_code(bones):
    inner = "\n".join(f'<Bone name="{b}" pivot={{[0, 0]}}>' for b in bones) + "\n" + "</Bone>\n" * len(bones)
    return CLEAN.replace("<g transform", f'<Rig skeleton="humanoid" height={{200}}>{inner}</Rig><g transform', 1)


def rules(code, **kwargs):
    errors, warnings = check_style(code, **kwargs)
    return sorted(f.rule for f in errors), sorted(f.rule for f in warnings)


def test_hinh_sach_khong_co_gi():
    assert rules(CLEAN) == ([], [])


@pytest.mark.parametrize("insert", [
    '<pattern />',
    '<text x={1}>Hi</text>',
    '<image href="x.png" />',
    '<foreignObject />',
])
def test_pattern_text_and_image_tags_only_warn(insert):
    errors, warnings = rules(CLEAN.replace("<g transform", insert + "<g transform", 1))
    assert errors == [] and "S1" in warnings, insert


@pytest.mark.parametrize("insert", [
    '<filter id={f}><feGaussianBlur stdDeviation={2} /></filter>',
    '<feDropShadow dx={2} />',
])
def test_hand_written_filters_block_saving(insert):
    errors, _ = rules(CLEAN.replace("<g transform", insert + "<g transform", 1))
    assert errors and set(errors) == {"S1"}, insert


def test_random_by_the_clock_blocks_saving():
    errors, _ = rules(CLEAN.replace("Math.sin(frame / 14)", "Math.random()", 1))
    assert errors == ["S22"]


def test_thieu_figure_la_loi():
    code = CLEAN.replace("<Figure {...fig} size={fig.size ?? 200} vw={200} vh={200}>", "<svg>").replace("</Figure>", "</svg>")
    assert "S16" in rules(code)[0]


@pytest.mark.parametrize("detail, limit", [("rich", 8), ("medium", 4), ("silhouette", 0)])
def test_hand_written_gradients_are_limited_by_detail_level(detail, limit):
    gradients = "<linearGradient />" * (limit + 1)
    errors, _ = rules(CLEAN.replace("<g transform", gradients + "<g transform", 1), detail=detail)
    assert "S1" in errors
    at_limit = "<linearGradient />" * limit
    errors, _ = rules(CLEAN.replace("<g transform", at_limit + "<g transform", 1), detail=detail)
    assert "S1" not in errors


@pytest.mark.parametrize("detail, copies, warned", [
    ("rich", 1, True), ("medium", 1, False), ("medium", 3, True), ("silhouette", 1, True),
])
def test_the_number_of_shapes_is_judged_by_detail_level(detail, copies, warned):
    # CLEAN draws 30 shapes; `copies` repeats them (3 copies = 90 shapes)
    _, warnings = rules(CLEAN.replace(SHAPES, SHAPES * copies), detail=detail)
    assert ("S4" in warnings) is warned


def test_big_forms_that_are_not_shapes_get_a_material_warning():
    raw = "".join('<rect x={1} y={1} width={9} height={9} fill={color} />' for _ in range(3))
    code = CLEAN.replace(SHAPES, raw * 12)
    assert "M1" in rules(code)[1]
    assert "M1" not in rules(CLEAN)[1]


def test_a_rich_drawing_without_parts_is_told_to_split_into_parts():
    assert "T1" in rules(CLEAN, detail="rich")[1]
    assert "T1" not in rules(with_parts(CLEAN, "a"), detail="rich")[1]
    assert "T1" not in rules(CLEAN, detail="medium")[1]


def test_every_moving_part_needs_its_own_named_part():
    parts = ("thumb", "index_finger")
    assert rules(with_parts(CLEAN, "thumb", "index_finger"), parts=parts)[0] == []
    findings, _ = check_style(with_parts(CLEAN, "thumb"), parts=parts)
    assert [f.rule for f in findings] == ["P1"]
    assert "có 1 <Part>, cần ít nhất 2" in findings[0].message
    assert "thiếu: index_finger" in findings[0].message
    findings, _ = check_style(CLEAN, parts=parts)
    assert [f.rule for f in findings] == ["P1"] and "thiếu: thumb, index_finger" in findings[0].message


def test_a_part_whose_name_differs_from_the_moving_part_is_reported_by_name():
    findings, _ = check_style(with_parts(CLEAN, "thumb", "finger"), parts=("thumb", "index_finger"))
    assert [f.rule for f in findings] == ["P1"]
    assert findings[0].message.startswith("thiếu <Part> cho bộ phận cử động: index_finger")


def test_parts_named_at_run_time_are_only_counted():
    dynamic = CLEAN.replace(
        "<g transform", "<Mechanism><Part name={a} /><Part name={b} /></Mechanism><g transform", 1)
    assert rules(dynamic, parts=("thumb", "index_finger"))[0] == []
    assert rules(dynamic, parts=("thumb", "index_finger", "palm"))[0] == ["P1"]


def test_a_drawing_with_several_views_takes_an_angle_prop_with_a_branch_per_view():
    assert rules(ANGLED, views=("front", "side"))[0] == []
    findings, _ = check_style(CLEAN, views=("front", "side"))
    assert [f.rule for f in findings] == ["G1"] and "prop angle" in findings[0].message
    findings, _ = check_style(ANGLED, views=("front", "side", "back"))
    assert [f.rule for f in findings] == ["G1"]
    assert findings[0].message.startswith("prop angle chưa xử lý góc: back")


def test_one_view_needs_no_angle_prop():
    assert rules(CLEAN, views=("side",))[0] == []


def test_a_backdrop_is_not_checked_for_parts_or_angles():
    errors, _ = rules(BACKDROP, kind="backdrop", parts=("lid",), views=("front", "side"))
    assert "P1" not in errors and "G1" not in errors


def test_a_rig_must_declare_every_bone_of_its_skeleton():
    errors, _ = rules(rig_code(HUMANOID_BONES), values=VALUES)
    assert errors == []
    errors, _ = rules(rig_code(HUMANOID_BONES[:-2]), values=VALUES)
    assert errors == ["R1"]
    findings, _ = check_style(rig_code(HUMANOID_BONES[:-2]), values=VALUES)
    assert "thighR" in findings[0].message and "shinR" in findings[0].message
    assert "armL" not in findings[0].message


def test_a_rig_with_an_unknown_skeleton_is_one_value_error_listing_the_skeletons():
    code = CLEAN.replace("<g transform", '<Rig skeleton="dragon" height={200}></Rig><g transform', 1)
    findings, _ = check_style(code, values=VALUES)
    assert [f.rule for f in findings] == ["V1"]
    assert findings[0].text() == (
        '[V1] <Rig> skeleton "dragon" không có (có: humanoid, quadruped, bird, fish, insect, worm)')


def test_a_material_missing_from_the_table_is_an_error_and_passes_once_the_table_has_it():
    code = CLEAN.replace('material="matte"', 'material="velvet"', 1)
    findings, _ = check_style(code, values=VALUES)
    assert [f.rule for f in findings] == ["V1"] and findings[0].line == 12
    assert findings[0].message.startswith('<Shape> material "velvet" không có (có: matte, glossy, ')
    with_velvet = KitValues(VALUES.vocabulary, SKELETONS, [*VALUES.materials, "velvet"])
    assert check_style(code, values=with_velvet)[0] == []


def test_values_are_not_checked_without_the_kit_values():
    assert rules(CLEAN.replace('material="matte"', 'material="velvet"', 1)) == ([], [])


def test_an_unknown_detail_level_is_refused():
    with pytest.raises(ValueError, match="mức chi tiết"):
        check_style(CLEAN, detail="hero")


@pytest.mark.parametrize("change, replacement, rule", [
    ("<g transform", '<rect fill={color} stroke="#3A1F4B" /><g transform', "S2"),
    ("fig.still ? 0 : ", "", "S20"),
])
def test_canh_bao_khong_chan(change, replacement, rule):
    errors, warnings = rules(CLEAN.replace(change, replacement, 1))
    assert errors == []
    assert rule in warnings


def test_mau_ngoai_bang_mau_kenh_khong_canh_bao():
    errors, warnings = rules(CLEAN.replace("'#FF9F43'", "'#123456'", 1))
    assert errors == [] and warnings == []


def test_mau_chinh_khong_doi_duoc_qua_prop_color():
    props = "{color = '#FF9F43', ...fig}: FigureProps & {color?: string}"
    assert "S12" in rules(CLEAN.replace(props, "{...fig}: FigureProps"))[1]


def test_id_viet_cung_canh_bao_S25():
    code = CLEAN.replace("<g transform", '<clipPath id="a" /><g transform', 1)
    assert "S25" in rules(code)[1]


BACKDROP = """import React from 'react';
import {useVideoConfig} from 'remotion';
import {useLayerBox} from './conceptflow-mini/scene';

export function Dusk({layer, color, ground, light}) {
  const {width, height} = useVideoConfig();
  const box = useLayerBox();
  if (layer !== 'sky') return null;
  return <svg width={box.width} height={box.height}><rect width={width} height={height} fill={color} /></svg>;
}
"""


def test_a_backdrop_that_follows_the_rules_is_clean():
    errors, _ = check_style(BACKDROP, kind="backdrop")
    assert errors == []


def test_a_backdrop_without_a_layer_prop_is_an_error():
    errors, _ = rules(BACKDROP.replace("{layer, color, ground, light}", "{color, ground, light}"), kind="backdrop")
    assert errors == ["B1"]


def test_a_backdrop_with_a_fixed_frame_size_is_an_error():
    code = BACKDROP.replace("import {useVideoConfig} from 'remotion';\n", "").replace(
        "import {useLayerBox} from './conceptflow-mini/scene';\n", "").replace(
        "const {width, height} = useVideoConfig();\n  const box = useLayerBox();",
        "const width = 1920, height = 1080, box = {width, height};",
    )
    errors, _ = rules(code, kind="backdrop")
    assert errors == ["B2"]


def test_a_backdrop_with_a_face_is_an_error():
    errors, _ = rules(BACKDROP.replace("return <svg", "return <Eyes /> || <svg"), kind="backdrop")
    assert errors == ["B5"]


#: CLEAN nhận prop state và vẽ một nhánh cho mỗi trạng thái closed, open.
STATED = CLEAN.replace(
    "{color = '#FF9F43', ...fig}: FigureProps & {color?: string}",
    "{color = '#FF9F43', state = 'closed', ...fig}: "
    "FigureProps & {color?: string; state?: 'closed' | 'open'}",
).replace("<g transform", "{state === 'open' ? <g /> : null}<g transform", 1)


def test_a_drawing_with_several_states_takes_a_state_prop_with_a_branch_per_state():
    assert rules(STATED, states=("closed", "open"))[0] == []
    findings, _ = check_style(CLEAN, states=("closed", "open"))
    assert [f.rule for f in findings] == ["G2"] and "prop state" in findings[0].message
    findings, _ = check_style(STATED, states=("closed", "open", "jammed", "broken"))
    assert [f.rule for f in findings] == ["G2"]
    assert findings[0].message.startswith("prop state chưa xử lý trạng thái: jammed, broken")


def test_without_states_or_with_one_state_no_state_prop_is_needed():
    assert rules(CLEAN)[0] == [] and rules(CLEAN, states=("closed",))[0] == []


def test_a_type_that_needs_moving_parts_needs_at_least_one_part_in_the_code():
    findings, _ = check_style(CLEAN, type_id="device")
    assert [f.rule for f in findings] == ["P2"] and "device" in findings[0].message
    assert check_style(with_parts(CLEAN, "lid"), type_id="device")[0] == []
    assert check_style(CLEAN, type_id="tool")[0] == [] and check_style(CLEAN, type_id="")[0] == []


def test_a_backdrop_is_not_checked_for_states_or_type():
    errors, _ = rules(BACKDROP, kind="backdrop", states=("closed", "open"), type_id="device")
    assert "G2" not in errors and "P2" not in errors



def test_text_inside_the_part_of_a_content_slot_is_not_an_s1_warning_but_text_elsewhere_is():
    inside = CLEAN.replace(
        "<g transform",
        '<Mechanism><Part name="title" pivot={[0, 0]}><g><text>Doanh thu</text></g></Part>'
        '<Part name="lid" pivot={[0, 0]}><text>x</text></Part></Mechanism><g transform', 1)
    errors, warnings = check_style(inside, parts=("title", "lid"), slots=("title",))
    s1 = [w for w in warnings if w.rule == "S1"]
    assert errors == [] and len(s1) == 1
    assert s1[0].line == inside[:inside.index("<text>x")].count("\n") + 1
    _, without_slots = check_style(inside, parts=("title", "lid"))
    assert len([w for w in without_slots if w.rule == "S1"]) == 2


def test_a_content_slot_without_its_part_is_a_p1_error():
    errors, _ = check_style(with_parts(CLEAN, "bar_1"), parts=("bar_1", "title"), slots=("title",))
    assert [e.rule for e in errors] == ["P1"] and "title" in errors[0].message
