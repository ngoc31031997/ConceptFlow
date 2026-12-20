"""Bộ kiểm tra style: mỗi luật có ca vi phạm, và hình mẫu chuẩn phải sạch hoàn toàn."""

import json
from pathlib import Path

import pytest

from domain.illustration_style import check_style, is_person_body_part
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


# ---- Người dựng từ <Person> (H1-H3, W1-W4, và các luật cũ đổi theo) ----

FIXTURES = PROJECT / "kit_tests" / "fixtures"
ASTRONAUT = (FIXTURES / "astronaut.tsx").read_text(encoding="utf-8")
DOCTOR = (FIXTURES / "doctor.tsx").read_text(encoding="utf-8")
THREE_VIEWS = ("front", "three_quarter", "side")
FALL_STATES = ("free_fall", "horizon_crossing", "inside_horizon", "tidal_stretch", "tidal_extreme")

#: Tài sản loại người, trang phục phi hành gia do AI vẽ, kiểu FallingPerson.
FALLING_PERSON = r"""import React from 'react';
import {
  Person, Wear, puffPoints, shadeOf, smoothPath, taperPath,
  type FigureProps, type Mood, type PersonPose, type PersonView,
} from './conceptflow-mini/illustration';
import {Shape} from './conceptflow-mini/material';

type State = 'free_fall' | 'horizon_crossing' | 'inside_horizon' | 'tidal_stretch' | 'tidal_extreme';

const SUIT = '#F2F5FA';
const TRIM = '#91A8C4';
const PACK = '#C9D3E2';
const VISOR = '#63DCEB';
const BOOT = '#5E7896';
const GOLD = '#F4C66A';
/** How far the suit stands out from the body, in body units. */
const PAD = 5;

/** Pose, stretch along the body and face of each state. */
const STATES: Record<State, {pose: PersonPose; stretch: number; mood: Mood}> = {
  'free_fall': {pose: 'float', stretch: 0, mood: 'neutral'},
  'horizon_crossing': {pose: 'float', stretch: 0, mood: 'surprised'},
  'inside_horizon': {pose: 'float', stretch: 0.2, mood: 'worried'},
  'tidal_stretch': {pose: 'cheer', stretch: 0.6, mood: 'pain'},
  'tidal_extreme': {pose: 'cheer', stretch: 1, mood: 'pain'},
};

/** Backpack [x, y, w, h] in body units per view; drawn behind the torso. */
const PACK_BOX: Record<PersonView, [number, number, number, number]> = {
  'front': [-58, -168, 116, 118],
  'three_quarter': [-70, -166, 66, 118],
  'side': [-66, -164, 44, 116],
};
/** Chest panel [x, y, w, h] in body units per view. */
const PANEL: Record<PersonView, [number, number, number, number]> = {
  'front': [-20, -118, 40, 28],
  'three_quarter': [-2, -118, 30, 28],
  'side': [8, -118, 14, 26],
};

/** An astronaut falling toward a black hole, built on the kit's Person; the suit is drawn per slot. */
export function FallingPerson({
  angle = 'front',
  state = 'free_fall',
  ...fig
}: FigureProps & {angle?: 'front' | 'three_quarter' | 'side'; state?: State}) {
  const look = STATES[state] ?? STATES['free_fall'];
  return (
    <Person
      {...fig}
      view={angle}
      pose={look.pose}
      stretch={look.stretch}
      mood={look.mood}
      ground={false}
      skin="#E9B99A"
      hair="#2E2440"
      shirt={SUIT}
      pants={SUIT}
      shoe={BOOT}
    >
      <Wear slot="back">
        {(b) => {
          const [x, y, w, h] = PACK_BOX[b.view];
          return <Shape material="plastic" color={PACK} rect={{x, y, w, h}} />;
        }}
      </Wear>
      <Wear slot="torso" replace>
        {(b) => {
          const [x, y, w, h] = PANEL[b.view];
          return (
            <>
              <Shape material="fabric" color={SUIT} d={smoothPath(puffPoints(b.torso, 1.1, [b.joints.neck[0], -70]))} />
              <Shape material="plastic" color={PACK} rect={{x, y, w, h}} />
              <Shape material="rubber" color={TRIM} ellipse={{cx: b.joints.neck[0] + (b.view === 'front' ? 0 : 4), cy: b.joints.neck[1] - 6, rx: b.view === 'side' ? 30 : 40, ry: 13}} />
            </>
          );
        }}
      </Wear>
      <Wear slot="hips" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={smoothPath(puffPoints(b.pants, 1.1, [0, -10]))} />}
      </Wear>
      <Wear slot="upperArm" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />}
      </Wear>
      <Wear slot="foreArm" replace>
        {(b) => (
          <>
            <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, -3], [0, 3], b.r1 + PAD + 1, b.r1 + PAD + 1)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, b.length - 7], [0, b.length - 1], b.r2 + PAD + 1, b.r2 + PAD + 1)} />
          </>
        )}
      </Wear>
      <Wear slot="wrist" side="L">
        {(b) => (
          <>
            <Shape material="metal" color={shadeOf(GOLD, -0.3)} d={taperPath([0, -16], [0, -11], b.r2 + PAD + 1, b.r2 + PAD + 1)} />
            <Shape material="metal" color={GOLD} ellipse={{cx: b.thumb * (4 + PAD), cy: -13.5, rx: 6.5, ry: 6.5}} />
            <Shape material="glass" color={SUIT} ellipse={{cx: b.thumb * (4 + PAD), cy: -13.5, rx: 4.2, ry: 4.2}} />
          </>
        )}
      </Wear>
      <Wear slot="hand" replace>
        {(b) => (
          <>
            <Shape material="rubber" color={shadeOf(TRIM, -0.06)} ellipse={{cx: b.thumb * 10.6, cy: 7, rx: 8.3, ry: 5.9}} />
            <Shape material="rubber" color={TRIM} ellipse={{cx: 0, cy: 10.6, rx: 11.8, ry: 14.2}} />
          </>
        )}
      </Wear>
      <Wear slot="thigh" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />}
      </Wear>
      <Wear slot="shin" replace>
        {(b) => (
          <>
            <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, -3], [0, 3], b.r1 + PAD, b.r1 + PAD)} />
          </>
        )}
      </Wear>
      <Wear slot="foot" view="front" replace>
        {(b) => <Shape material="rubber" color={BOOT} ellipse={{cx: b.outward * 3, cy: 9.8, rx: 18.3, ry: 13.4}} />}
      </Wear>
      <Wear slot="foot" view="three_quarter" replace>
        {() => <Shape material="rubber" color={BOOT} ellipse={{cx: 9, cy: 7.3, rx: 25.6, ry: 12.8}} />}
      </Wear>
      <Wear slot="foot" view="side" replace>
        {() => <Shape material="rubber" color={BOOT} ellipse={{cx: 9, cy: 7.3, rx: 25.6, ry: 12.8}} />}
      </Wear>
      <Wear slot="head" layer="under">
        {(b) => <Shape material="glass" color={shadeOf(VISOR, -0.75)} opacity={0.55} ellipse={{cx: b.joints.head[0] + (b.view === 'front' ? 0 : 4), cy: b.joints.head[1] - 2, rx: 64, ry: 64}} />}
      </Wear>
      <Wear slot="head">
        {(b) => (
          <>
            <Shape material="glass" color={VISOR} opacity={0.14} ellipse={{cx: b.joints.head[0] + (b.view === 'front' ? 0 : 4), cy: b.joints.head[1] - 2, rx: 64, ry: 64}} />
            <Shape material="rubber" color={SUIT} ellipse={{cx: b.joints.neck[0], cy: b.joints.neck[1] - 4, rx: b.view === 'side' ? 34 : 44, ry: 10}} />
          </>
        )}
      </Wear>
    </Person>
  );
}"""

#: Người tối thiểu: `<Person>` chuyền view={angle}, không `<Wear>`.
BARE_PERSON = """import React from 'react';
import {Person, type FigureProps, type PersonView} from './conceptflow-mini/illustration';

export function Walker({angle = 'front', ...fig}: FigureProps & {angle?: PersonView}) {
  return <Person {...fig} view={angle} pose="walk" />;
}
"""

#: Người tự dựng bằng <Rig skeleton="humanoid"> (kiểu cũ).
OWN_RIG = rig_code(HUMANOID_BONES)

BARE_TAG = '<Person {...fig} view={angle} pose="walk" />'


def person_with(*wears, head=""):
    """BARE_PERSON có các thẻ <Wear> (chuỗi) làm con của <Person>."""
    body = "".join(wears)
    return BARE_PERSON.replace(BARE_TAG, f'<Person {{...fig}} view={{angle}} pose="walk"{head}>{body}</Person>')


def check(code, **kwargs):
    kwargs.setdefault("values", VALUES)
    kwargs.setdefault("type_id", "human")
    kwargs.setdefault("views", THREE_VIEWS)
    errors, warnings = check_style(code, **kwargs)
    return [f.text() for f in errors], [f.text() for f in warnings]


def rules_of(findings):
    return sorted({text.split("]")[0].lstrip("[") for text in findings})


def test_the_astronaut_example_passes_the_human_checks_with_its_views_and_states():
    errors, warnings = check(FALLING_PERSON, states=FALL_STATES)
    assert errors == [] and warnings == []


@pytest.mark.parametrize("code, states", [
    (ASTRONAUT, ("stand", "float", "walk", "stretch")),
    (DOCTOR, ("stand",)),
])
def test_the_kit_test_fixtures_pass_the_human_checks(code, states):
    errors, warnings = check(code, states=states)
    assert errors == [] and warnings == []


def test_the_example_also_passes_without_the_kit_values():
    errors, _ = check(FALLING_PERSON, values=None, states=FALL_STATES)
    assert errors == []


def test_a_human_asset_that_builds_its_own_humanoid_rig_fails_h1_and_h2():
    errors, _ = check(OWN_RIG)
    assert {"H1", "H2"} <= set(rules_of(errors))
    h2 = next(e for e in errors if e.startswith("[H2]"))
    assert "<Person>" in h2
    # cũng chạy khi không có bảng giá trị của kit (màn kiểm code ở bước 11 và 16)
    assert {"H1", "H2"} <= set(rules_of(check(OWN_RIG, values=None)[0]))


@pytest.mark.parametrize("type_id", ["animal", ""])
def test_an_asset_of_another_type_may_build_its_own_humanoid_rig(type_id):
    errors, _ = check(OWN_RIG, type_id=type_id, views=())
    assert not {"H1", "H2"} & set(rules_of(errors))


def test_h1_passes_once_the_human_asset_is_built_from_person():
    assert check(BARE_PERSON)[0] == []


def test_h2_ignores_a_rig_of_another_skeleton():
    code = BARE_PERSON.replace(
        "return <Person", 'const r = <Rig skeleton="quadruped" height={200}></Rig>;\n  return <Person')
    assert "H2" not in rules_of(check(code)[0])


@pytest.mark.parametrize("views, flagged", [
    (("front", "back"), "back"), (("side", "top"), "top"), (("front", "back", "top"), "back, top"),
])
def test_h3_rejects_views_person_cannot_draw(views, flagged):
    errors, _ = check(BARE_PERSON, views=views)
    h3 = [e for e in errors if e.startswith("[H3]")]
    assert len(h3) == 1 and f"góc {flagged} (có:" in h3[0]


def test_h3_needs_a_human_asset_and_passes_with_the_three_views():
    assert not [e for e in check(BARE_PERSON, type_id="animal", views=("front", "back"))[0] if "[H3]" in e]
    assert not [e for e in check(BARE_PERSON)[0] if "[H3]" in e]


def test_w1_wear_outside_person_is_an_error():
    outside = BARE_PERSON.replace(
        "return <Person", 'const w = <Wear slot="head">{() => null}</Wear>;\n  return <Person')
    errors, _ = check(outside)
    assert rules_of(errors) == ["W1"]
    assert "con trực tiếp của <Person>" in errors[0]
    assert check(person_with('<Wear slot="head">{() => null}</Wear>'))[0] == []


def test_w2_side_only_on_limb_slots():
    errors, _ = check(person_with('<Wear slot="head" side="L">{() => null}</Wear>'))
    assert rules_of(errors) == ["W2"] and "side chỉ dùng cho chỗ gắn ở tay chân" in errors[0]
    assert check(person_with('<Wear slot="wrist" side="L">{() => null}</Wear>'))[0] == []
    assert "W2" not in rules_of(check(person_with('<Wear slot={slot} side="L">{() => null}</Wear>'))[0])


def test_w3_a_slot_with_per_view_wears_needs_every_view_of_the_asset():
    two = person_with(
        '<Wear slot="foot" view="front">{() => null}</Wear>',
        '<Wear slot="foot" view="side">{() => null}</Wear>')
    errors, _ = check(two)
    assert rules_of(errors) == ["W3"]
    assert "chỗ gắn foot thiếu mảnh cho góc three_quarter" in errors[0]
    assert check(two, views=("front", "side"))[0] == []
    three = person_with(*(f'<Wear slot="foot" view="{v}">{{() => null}}</Wear>' for v in THREE_VIEWS))
    assert check(three)[0] == []


def test_w3_a_wear_without_view_or_with_a_runtime_view_covers_every_view():
    base = '<Wear slot="foot" view="front">{() => null}</Wear>'
    assert check(person_with(base, '<Wear slot="foot">{() => null}</Wear>'))[0] == []
    assert check(person_with(base, '<Wear slot="foot" view={v}>{() => null}</Wear>'))[0] == []


def test_w3_does_not_run_without_asset_views():
    one = person_with('<Wear slot="foot" view="front">{() => null}</Wear>')
    assert check(one, views=())[0] == []


def test_w4_warns_when_a_view_slot_has_the_same_picture_for_every_view():
    flat = person_with('<Wear slot="torso"><Shape material="fabric" color="#fff" /></Wear>')
    errors, warnings = check(flat)
    assert errors == [] and rules_of(warnings) == ["W4"]
    assert '<Wear slot="torso"> dùng cùng một hình cho mọi góc' in warnings[0]
    assert check(person_with('<Wear slot="torso">{(b) => <g />}</Wear>'))[1] == []
    assert "W4" not in rules_of(check(person_with('<Wear slot="torso" view="front"><g /></Wear>'))[1])
    assert check(person_with('<Wear slot="upperArm"><g /></Wear>'))[1] == []
    assert check(flat, views=("front",))[1] == []


def test_s16_person_counts_as_the_figure_wrapper():
    assert "S16" not in rules_of(check(BARE_PERSON, type_id="")[0])
    no_figure = CLEAN.replace("<Figure", "<svg").replace("</Figure>", "</svg>")
    assert "S16" in rules_of(check(no_figure, type_id="", views=())[0])


def test_s4_and_s12_do_not_apply_to_code_wrapping_person():
    assert check(BARE_PERSON, type_id="")[1] == []  # không S4 (không có hình con), không S12 (không prop color)
    no_color = CLEAN.replace("{color = '#FF9F43', ...fig}: FigureProps & {color?: string}", "{...fig}: FigureProps")
    assert "S12" in rules_of(check(no_color, type_id="", views=())[1])
    assert "S4" in rules_of(check(CLEAN.replace(SHAPES, ""), type_id="", views=())[1])


def test_t1_person_counts_as_divided_into_parts():
    assert "T1" not in rules_of(check(BARE_PERSON, detail="rich", type_id="")[1])
    assert "T1" in rules_of(check(CLEAN, detail="rich", type_id="", views=())[1])


def test_g1_person_view_angle_covers_the_person_views_but_not_other_angles():
    assert check(BARE_PERSON, type_id="")[0] == []
    errors, _ = check(BARE_PERSON, type_id="", views=("front", "back"))
    assert [e for e in errors if e.startswith("[G1]")] == [
        "[G1] prop angle chưa xử lý góc: back — vẽ một nhánh riêng cho từng góc"]
    with_back = BARE_PERSON.replace("return <Person", "const b = angle === 'back';\n  return <Person")
    assert not [e for e in check(with_back, type_id="", views=("front", "back"))[0] if e.startswith("[G1]")]


def test_g1_still_needs_the_angle_prop_and_a_branch_without_person_view_angle():
    fixed_view = BARE_PERSON.replace("view={angle}", 'view="front"')
    assert "G1" in rules_of(check(fixed_view, type_id="")[0])
    no_prop = fixed_view.replace("angle = 'front', ", "")
    assert "G1" in rules_of(check(no_prop, type_id="")[0])


def test_p2_person_satisfies_the_moving_part_need_of_a_human_type_only():
    assert "P2" not in rules_of(check(BARE_PERSON)[0])
    assert "P2" in rules_of(check(CLEAN, views=())[0])
    assert "P2" in rules_of(check(BARE_PERSON, type_id="device", views=())[0])


@pytest.mark.parametrize("name, body", [
    ("head", True), ("left_arm", True), ("forearm_r", True), ("right-hand", True), ("near_leg", True),
    ("upper_arm_l", True), ("rightFoot", True), ("Left Eye", True), ("jaw", True),
    ("left_lower_leg", True), ("right_lower_leg", True), ("left_shoulder", True), ("hair", True),
    ("body_rim_light", True), ("face_shadow", True), ("eyebrows", True), ("left_eyebrow", True), ("eyelids", True),
    ("rim_light", False), ("shadow", False), ("watch_strap", False), ("wristwatch", False),
    ("visor_flip", False), ("backpack_lid", False), ("torso_twist", False), ("left", False), ("", False),
])
def test_is_person_body_part_names(name, body):
    assert is_person_body_part(name) is body


def test_p1_does_not_ask_person_code_for_body_parts_but_asks_for_costume_parts():
    parts = ("head", "left_arm", "right_arm", "torso", "visor_flip")
    errors, _ = check(BARE_PERSON, parts=parts)
    assert rules_of(errors) == ["P1"]
    assert "visor_flip" in errors[0] and "head" not in errors[0] and "left_arm" not in errors[0]
    covered = BARE_PERSON.replace(
        "return <Person", 'const m = <Part name="visor_flip" pivot={[0, 0]}>x</Part>;\n  return <Person')
    assert check(covered, parts=parts)[0] == []
    assert check(BARE_PERSON, parts=("head", "left_arm", "torso"))[0] == []


def test_p1_skips_lower_leg_and_body_light_names_of_a_person_asset():
    parts = ("left_thigh", "left_lower_leg", "right_lower_leg", "body_rim_light", "watch_strap")
    errors, _ = check(BARE_PERSON, parts=parts)
    assert rules_of(errors) == ["P1"]
    assert "watch_strap" in errors[0] and "lower_leg" not in errors[0] and "body_rim_light" not in errors[0]


def test_p1_still_asks_non_person_code_for_every_part():
    errors, _ = check(CLEAN, parts=("head", "left_arm"), type_id="", views=())
    assert rules_of(errors) == ["P1"] and "head" in errors[0] and "left_arm" in errors[0]


def test_old_non_human_assets_are_unaffected_by_the_person_rules():
    assert check(CLEAN, type_id="", views=()) == ([], [])
    assert check(OWN_RIG, type_id="", views=())[0] == []


def test_person_and_wear_props_are_read_from_the_vocabulary():
    wear = '<Wear slot="cape" side="M" layer="middle" view="back">{() => null}</Wear>'
    code = person_with(wear, head=' cycle={{name: "moonwalk"}}').replace("view={angle}", 'view="behind"')
    messages = " ".join(check(code, views=())[0])
    for expected in ('<Wear> slot "cape"', '<Wear> side "M"', '<Wear> layer "middle"', '<Wear> view "back"',
                     '<Person> view "behind"', '<Person> cycle'):
        assert expected in messages, expected
    float_pose = BARE_PERSON.replace('pose="walk"', 'pose="float"')
    assert "V1" not in rules_of(check(float_pose, views=())[0])


def test_wear_and_rig_named_in_a_comment_are_not_tags():
    commented = BARE_PERSON.replace(
        "return <Person",
        '// a <Wear slot="head"> here, and <Rig skeleton="humanoid"> there\n  /* <Wear slot="back"> */\n'
        "  return <Person")
    assert not {"H1", "H2", "W1"} & set(rules_of(check(commented)[0]))
