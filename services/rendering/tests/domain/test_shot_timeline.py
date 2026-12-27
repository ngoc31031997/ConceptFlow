"""Bộ kiểm tất định của timeline một shot: thân, bảng tham số, đích, bộ phận, trạng thái, chồng thời gian."""

from __future__ import annotations

import pytest

from domain.shot_timeline import (
    ACTION_TYPES,
    CODE_ASSET_FILE_MISSING,
    CODE_ATTACH_PART_MISSING,
    CODE_COMPONENT_MISSING,
    CODE_PARAMS_INVALID,
    CODE_PART_MISSING,
    CODE_PLACEMENT_OVERLAP,
    CODE_UNSUPPORTED,
    SIGN_CONVENTIONS,
    AssetFacts,
    InvalidShotRequestError,
    attach_part_missing_issues,
    build_scene_spec,
    builder_issues,
    check_shot,
    exports_component,
    param_problems,
    parse_shot_request,
    part_names,
    placement_overlap_issues,
    still_frame,
)
from tests.shot_timeline_fakes import (
    COMPARISON_OVERLAP_ERROR,
    COMPARISON_PAIR_AND_UNION_ERROR,
    HOLE_LEFT,
    HOLE_RIGHT,
    PROJECT,
    TWO_CLOCKS,
    codes,
    records,
    storyboard_asset,
    track,
)
from tests.shot_timeline_fakes import body as make_body

LAMP_FILE = {"asset_id": "AST-LAMP-001", "name": "Lamp", "version": 1,
             "file_path": f"/shared/{PROJECT}/asset-production/v1/AST-LAMP-001.tsx"}


def facts() -> dict[str, AssetFacts]:
    files = codes()
    return {
        asset_id: AssetFacts(
            asset_id=asset_id, name=record.name, kind=record.kind, tier=record.tier, views=record.views,
            states=tuple(s.state_id for s in record.states),
            code=files[f"/shared/{PROJECT}/asset-production/v1/{asset_id}.tsx"])
        for asset_id, record in records().items()}


def issues(**over):
    return check_shot(parse_shot_request(PROJECT, make_body(**over)), facts())


def codes_of(found) -> list[tuple[str, str]]:
    return [(i.code, i.action_id) for i in found]


# --- mỗi loại action với tham số đúng --------------------------------------------------------------------

VALID_ASSET_TRACKS = [
    track("ACT-001", "translate", {"to_position": "center", "arc": 0.3}),
    track("ACT-001", "translate", {"to_position": "off_right"}),
    track("ACT-001", "translate", {"by": {"dx": -200, "dy": 120}, "arc": -0.5}),
    track("ACT-001", "scale", {"to_scale": 1.3, "origin": "bottom"}),
    track("ACT-001", "rotate", {"to_degrees": -90, "origin": "top"}),
    track("ACT-001", "fade_in", {"from_opacity": 0, "to_opacity": 1}),
    track("ACT-001", "fade_out", {"to_opacity": 0}),
    track("ACT-001", "deform", {"mode": "squash_stretch", "amount": -0.2, "hold": False}),
    track("ACT-001", "deform", {"mode": "skew_x", "amount": 0.5, "origin": "bottom", "hold": True}),
    track("ACT-001", "state_change", {"transition": "cut"}, to_state="happy", end_time_seconds=0.0),
    track("ACT-001", "state_change", {"transition": "crossfade"}, to_state="happy"),
]


@pytest.mark.parametrize("entry", VALID_ASSET_TRACKS, ids=lambda e: f"{e['type']}-{sorted(e['params'])}")
def test_each_action_type_on_the_whole_asset_with_params_from_the_table_passes(entry):
    assert issues(tracks=[entry]) == []


VALID_PART_TRACKS = [
    track("ACT-001", "translate", {"by": {"dx": 0.1, "dy": -0.05}}, part="arm_left"),
    track("ACT-001", "scale", {"to_scale": 0.5}, part="head"),
    track("ACT-001", "rotate", {"to_degrees": 45}, part="arm_left"),
    track("ACT-001", "fade_in", {"from_opacity": 0.2, "to_opacity": 0.9}, part="head"),
    track("ACT-001", "fade_out", {"to_opacity": 0.1}, part="head"),
    track("ACT-001", "deform", {"mode": "skew_y", "amount": 0.25}, part="head"),
]


@pytest.mark.parametrize("entry", VALID_PART_TRACKS, ids=lambda e: e["type"])
def test_each_action_type_on_a_part_with_params_from_the_part_column_passes(entry):
    assert issues(tracks=[entry]) == []


def test_a_static_shot_without_tracks_passes():
    assert issues(tracks=[]) == []


# --- tham số sai --------------------------------------------------------------------------------------------

BAD_PARAMS = [
    ("translate", False, {"to_position": "center", "by": {"dx": 1, "dy": 1}}, "đúng một trong"),
    ("translate", False, {}, "đúng một trong"),
    ("translate", False, {"to_position": "middle"}, "to_position"),
    ("translate", False, {"by": {"dx": 1300, "dy": 0}}, "dx = 1300 ngoài"),
    ("translate", False, {"by": {"dx": 0}}, "by phải là {dx, dy}"),
    ("translate", False, {"to_position": "center", "arc": 0.6}, "arc = 0,6 ngoài"),
    ("translate", True, {"to_position": "center"}, "khoá lạ to_position"),
    ("translate", True, {"by": {"dx": 1.5, "dy": 0}}, "dx = 1,5 ngoài [-1; 1]"),
    ("scale", False, {"to_scale": 9}, "to_scale = 9 ngoài [0,05; 8]"),
    ("scale", False, {"to_scale": "big"}, "to_scale phải là số"),
    ("scale", False, {"to_scale": 1, "origin": "left"}, "origin = 'left' ngoài"),
    ("scale", True, {"to_scale": 0.05}, "to_scale = 0,05 ngoài [0,1; 4]"),
    ("scale", True, {"to_scale": 1, "origin": "center"}, "khoá lạ origin"),
    ("rotate", False, {"to_degrees": 721}, "to_degrees = 721 ngoài"),
    ("rotate", False, {}, "thiếu to_degrees"),
    ("fade_in", False, {"from_opacity": 0.8, "to_opacity": 0.2}, "from_opacity phải nhỏ hơn to_opacity"),
    ("fade_in", False, {"to_opacity": 1}, "thiếu from_opacity"),
    ("fade_out", False, {"to_opacity": 1.2}, "to_opacity = 1,2 ngoài"),
    ("fade_out", False, {"to_opacity": True}, "to_opacity phải là số"),
    ("deform", False, {"mode": "bend", "amount": 0.2}, "mode = 'bend'"),
    ("deform", False, {"mode": "skew_x", "amount": 0}, "amount phải khác 0"),
    ("deform", False, {"mode": "skew_x", "amount": 0.7}, "amount = 0,7 ngoài"),
    ("deform", False, {"mode": "skew_x", "amount": 0.2, "hold": "yes"}, "hold phải là true hoặc false"),
    ("state_change", False, {"transition": "dissolve"}, "transition = 'dissolve'"),
    ("state_change", False, {"transition": "cut", "code": "<svg/>"}, "khoá lạ code"),
]


@pytest.mark.parametrize(("kind", "on_part", "params", "expected"), BAD_PARAMS)
def test_params_outside_the_table_are_named(kind, on_part, params, expected):
    problems = param_problems(kind, on_part, params)
    assert any(expected in p for p in problems), problems


def test_wrong_params_are_a_params_invalid_issue_on_the_action():
    found = issues(tracks=[track("ACT-007", "scale", {"to_scale": 20})])
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "ACT-007")]
    assert "to_scale = 20 ngoài" in found[0].text


# --- đích, bộ phận, trạng thái, thời gian ------------------------------------------------------------------


@pytest.mark.parametrize("kind", ["camera", "turn", "attach", "morph"])
def test_an_action_type_the_builder_cannot_do_is_unsupported(kind):
    found = issues(tracks=[track("ACT-001", kind, {})])
    assert codes_of(found) == [(CODE_UNSUPPORTED, "ACT-001")]
    assert kind in found[0].text


def test_an_action_on_the_backdrop_is_unsupported():
    found = issues(tracks=[track("ACT-001", "translate", {"by": {"dx": 10, "dy": 0}},
                                target_asset_id="AST-SPACE-001")])
    assert codes_of(found) == [(CODE_UNSUPPORTED, "ACT-001")]
    assert "nền AST-SPACE-001" in found[0].text


def test_a_state_change_of_a_part_is_unsupported():
    found = issues(tracks=[track("ACT-001", "state_change", {"transition": "cut"}, part="head",
                                to_state="happy")])
    assert codes_of(found) == [(CODE_UNSUPPORTED, "ACT-001")]
    assert "head" in found[0].text


def test_a_part_the_code_does_not_draw_is_part_missing_naming_the_parts_it_has():
    found = issues(tracks=[track("ACT-001", "rotate", {"to_degrees": 10}, part="tail")])
    assert codes_of(found) == [(CODE_PART_MISSING, "ACT-001")]
    assert "arm_left, head" in found[0].text


def test_a_part_named_at_run_time_cannot_be_read_and_is_left_to_the_builder():
    names, dynamic = part_names('<Part name={label} pivot={[0, 0]}>x</Part><Part name="lid">y</Part>')
    assert names == {"lid"} and dynamic


def test_a_target_state_the_asset_does_not_have_is_params_invalid():
    found = issues(tracks=[track("ACT-001", "state_change", {"transition": "cut"}, to_state="sad")])
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "ACT-001")]
    assert "không có trạng thái 'sad' (có: idle, happy)" in found[0].text


@pytest.mark.parametrize(("over", "expected"), [
    ({"to_state": ""}, "state_change cần to_state"),
])
def test_a_state_change_without_target_state_is_params_invalid(over, expected):
    found = issues(tracks=[track("ACT-001", "state_change", {"transition": "cut"}, **over)])
    assert expected in found[0].text


def test_a_target_state_on_another_action_type_is_params_invalid():
    found = issues(tracks=[track("ACT-001", "rotate", {"to_degrees": 5}, to_state="happy")])
    assert "to_state chỉ dùng cho state_change" in found[0].text


@pytest.mark.parametrize(("start", "end", "expected"), [
    (-0.5, 1.0, "ngoài thời lượng shot 0–5 s"),
    (4.0, 5.5, "ngoài thời lượng shot 0–5 s"),
    (2.0, 2.0, "phải sau bắt đầu"),
    (3.0, 1.0, "phải sau bắt đầu"),
])
def test_times_outside_the_shot_or_reversed_are_params_invalid(start, end, expected):
    found = issues(tracks=[track("ACT-001", "rotate", {"to_degrees": 5}, start_time_seconds=start,
                                 end_time_seconds=end)])
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "ACT-001")]
    assert expected in found[0].text


def test_an_unknown_easing_is_params_invalid():
    found = issues(tracks=[track("ACT-001", "rotate", {"to_degrees": 5}, easing="bounce")])
    assert "easing 'bounce'" in found[0].text


def test_a_target_not_on_the_stage_is_params_invalid_until_an_extra_placement_puts_it_there():
    lamp = track("ACT-002", "fade_in", {"from_opacity": 0, "to_opacity": 1}, target_asset_id="AST-LAMP-001")
    assets = make_body()["assets"] + [LAMP_FILE]
    found = issues(tracks=[lamp], assets=assets)
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "ACT-002")]
    assert "không có trên sân khấu" in found[0].text
    frame = make_body()["frame"]
    frame["placements"].append({"asset_id": "AST-LAMP-001", "role": "", "position": "center", "angle": "",
                                "state": "on", "source": "timeline"})
    assert issues(tracks=[lamp], assets=assets, frame=frame) == []


def test_a_duplicate_or_empty_action_id_is_params_invalid():
    found = issues(tracks=[track("ACT-001", "rotate", {"to_degrees": 5}),
                           track("ACT-001", "scale", {"to_scale": 2}), track("", "scale", {"to_scale": 2})])
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "ACT-001"), (CODE_PARAMS_INVALID, "")]


def test_two_actions_on_one_property_of_one_target_may_not_overlap_but_may_follow_each_other():
    first = track("ACT-001", "translate", {"by": {"dx": 10, "dy": 0}}, end_time_seconds=3)
    second = track("ACT-002", "translate", {"to_position": "center"}, start_time_seconds=2,
                   end_time_seconds=4)
    found = issues(tracks=[first, second])
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "ACT-002")]
    assert "ACT-001 và ACT-002 cùng đổi vị trí của AST-ROBOT-001 trong 2–3 s" in found[0].text
    following = {**second, "start_time_seconds": 3}
    turning = track("ACT-002", "rotate", {"to_degrees": 30}, start_time_seconds=1, end_time_seconds=2)
    fade_and_fade = [track("ACT-003", "fade_in", {"from_opacity": 0, "to_opacity": 1}, end_time_seconds=1),
                     track("ACT-004", "fade_out", {"to_opacity": 0}, start_time_seconds=0.5)]
    assert issues(tracks=[first, following]) == []
    assert issues(tracks=[first, turning]) == []
    assert codes_of(issues(tracks=fade_and_fade)) == [(CODE_PARAMS_INVALID, "ACT-004")]
    parts = [track("ACT-001", "rotate", {"to_degrees": 30}, part="head"),
             track("ACT-002", "rotate", {"to_degrees": 30}, part="arm_left")]
    assert issues(tracks=parts) == []


# --- bố cục và tài sản --------------------------------------------------------------------------------------


def _with_extra(**placement):
    frame = make_body()["frame"]
    entry = {"asset_id": "AST-LAMP-001", "role": "", "position": "center", "angle": "", "state": "",
             "source": "timeline"}
    entry.update(placement)
    frame["placements"].append(entry)
    assets = make_body()["assets"] + [LAMP_FILE]
    return issues(frame=frame, assets=assets, tracks=[])


def test_an_extra_placement_on_a_taken_position_is_params_invalid_naming_the_holder():
    found = _with_extra(position="lower_left")
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "")]
    assert "vị trí này đã có AST-ROBOT-001" in found[0].text


@pytest.mark.parametrize(("over", "expected"), [
    ({"angle": "side"}, "không có góc nhìn 'side'"),
    ({"angle": "upside"}, "ngoài từ vựng"),
    ({"state": "broken"}, "không có trạng thái 'broken'; trạng thái: off, on"),
])
def test_an_extra_placement_angle_or_state_the_asset_does_not_have_is_params_invalid(over, expected):
    found = _with_extra(**over)
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "")]
    assert found[0].text.startswith("extra_placements:") and expected in found[0].text


def test_a_component_the_file_does_not_export_is_component_missing():
    assets = make_body()["assets"]
    assets[0]["name"] = "Droid"
    found = issues(assets=assets)
    assert (CODE_COMPONENT_MISSING, "") in codes_of(found)
    assert "không export component 'Droid'" in found[0].text


def test_a_placed_asset_without_a_locked_file_is_asset_file_missing():
    found = issues(assets=make_body()["assets"][1:])
    assert codes_of(found) == [(CODE_ASSET_FILE_MISSING, "")]


@pytest.mark.parametrize(("code", "name", "exported"), [
    ("export function Robot() {}", "Robot", True),
    ("export const Robot = () => null;", "Robot", True),
    ("export {Sparkle as Star} from './x';", "Star", True),
    ("export {Sparkle} from './x';", "Star", False),
    ("function Robot() {}", "Robot", False),
    ("export function RobotArm() {}", "Robot", False),
])
def test_component_exports_are_read_from_declarations_and_export_lists(code, name, exported):
    assert exports_component(code, name) is exported


# --- thân sai hình dạng là 400 -----------------------------------------------------------------------------


@pytest.mark.parametrize(("over", "reason"), [
    ({"shot_id": "S1"}, "mã shot"),
    ({"duration_seconds": 0}, "duration_seconds"),
    ({"kit": None}, "kit"),
    ({"frame": {"background": {"color": "#000"}, "camera_view": "drone", "placements": []}}, "camera_view"),
    ({"tracks": [{"action_id": "ACT-001"}]}, "tracks[0]"),
    ({"tracks": [track("ACT-001", "rotate", "spin")]}, "params"),
    ({"assets": [{"asset_id": "AST-ROBOT-001", "name": "Robot", "version": 1,
                  "file_path": "/shared/other/asset-production/v1/AST-ROBOT-001.tsx"}]}, "file_path"),
    ({"assets": [{"asset_id": "AST-ROBOT-001", "name": "Robot", "version": 1,
                  "file_path": f"/shared/{PROJECT}/asset-production/../../etc/x.tsx"}]}, "file_path"),
    ({"still_at_seconds": 9}, "still_at_seconds"),
])
def test_a_malformed_body_is_refused_before_any_check(over, reason):
    with pytest.raises(InvalidShotRequestError, match=reason.replace("[", r"\[").replace("]", r"\]")):
        parse_shot_request(PROJECT, make_body(**over))


def test_a_placement_outside_the_frame_vocabulary_or_a_label_on_an_absent_asset_is_a_400():
    frame = make_body()["frame"]
    frame["placements"][0]["position"] = "off_left"
    with pytest.raises(InvalidShotRequestError, match="position"):
        parse_shot_request(PROJECT, make_body(frame=frame))
    frame = make_body()["frame"]
    frame["on_screen_text"][0]["target"] = "AST-LAMP-001"
    with pytest.raises(InvalidShotRequestError, match="target"):
        parse_shot_request(PROJECT, make_body(frame=frame))


# --- thân của bộ dựng --------------------------------------------------------------------------------------


def test_the_scene_spec_carries_code_layout_defaults_and_tracks_unchanged():
    request = parse_shot_request(PROJECT, make_body())
    spec = build_scene_spec(request, facts())
    robot, star = spec["placements"]
    assert robot["tier"] == "hero" and robot["angle"] == "front" and robot["state"] == "idle"
    assert star == {"asset_id": "AST-STAR-001", "code": codes()[f"/shared/{PROJECT}/asset-production/v1/"
                                                                   "AST-STAR-001.tsx"],
                    "name": "Star", "position": "upper_right", "tier": "support", "source": "storyboard",
                    "angle": "front"}
    assert spec["background"]["backdrop"]["name"] == "Space"
    assert spec["tracks"] == make_body()["tracks"]


def test_an_asset_placed_by_the_timeline_is_always_a_support_asset():
    frame = make_body()["frame"]
    frame["placements"][0].update(source="timeline", role="")
    spec = build_scene_spec(parse_shot_request(PROJECT, make_body(frame=frame)), facts())
    assert spec["placements"][0]["tier"] == "support"


@pytest.mark.parametrize(("at", "frame"), [(0.0, 0), (1.0, 30), (5.0, 149), (4.99, 149)])
def test_the_still_frame_of_a_moment_is_clamped_to_the_last_frame(at, frame):
    assert still_frame(at, 5.0, 30) == frame


def test_every_signed_parameter_has_its_direction_written_down():
    assert set(SIGN_CONVENTIONS) == {
        "dx", "dy", "to_degrees", "arc", "squash_stretch.amount", "skew_x.amount", "skew_y.amount"}
    assert "xuống" in SIGN_CONVENTIONS["dy"] and "kim đồng hồ" in SIGN_CONVENTIONS["to_degrees"]
    assert len(ACTION_TYPES) == 7


# --- mục tài sản dựng từ code ở bước Storyboard ------------------------------------------------------------


def test_a_storyboard_asset_is_read_only_when_the_caller_allows_it():
    assets = make_body()["assets"]
    assets[0] = storyboard_asset("AST-ROBOT-001", "Robot")
    request = parse_shot_request(PROJECT, make_body(assets=assets), storyboard_assets=True)
    robot = request.asset_file("AST-ROBOT-001")
    assert robot is not None and robot.from_storyboard and robot.file_path == "" and robot.version == 0
    with pytest.raises(InvalidShotRequestError, match="file_path"):
        parse_shot_request(PROJECT, make_body(assets=assets))


@pytest.mark.parametrize(("entry", "reason"), [
    ({**storyboard_asset("AST-ROBOT-001", "Robot"), "version": 1}, "version 0"),
    ({**storyboard_asset("AST-ROBOT-001", "Robot"),
      "file_path": f"/shared/{PROJECT}/asset-production/v1/AST-ROBOT-001.tsx"}, "không có file_path"),
    ({**storyboard_asset("AST-ROBOT-001", "Robot"), "source": "draft"}, "source"),
    ({"asset_id": "AST-ROBOT-001", "name": "Robot", "version": 0,
      "file_path": f"/shared/{PROJECT}/asset-production/v1/AST-ROBOT-001.tsx"}, "version"),
])
def test_a_storyboard_asset_of_the_wrong_shape_is_refused(entry, reason):
    with pytest.raises(InvalidShotRequestError, match=reason):
        parse_shot_request(PROJECT, make_body(assets=[entry]), storyboard_assets=True)


def test_a_storyboard_asset_that_does_not_export_its_component_names_the_storyboard_code():
    assets = [storyboard_asset("AST-ROBOT-001", "Droid")] + make_body()["assets"][1:]
    request = parse_shot_request(PROJECT, make_body(assets=assets), storyboard_assets=True)
    found = check_shot(request, facts())
    assert (CODE_COMPONENT_MISSING, "") in codes_of(found)
    assert "code ở bước Storyboard của AST-ROBOT-001" in found[0].text


def test_the_builder_overlap_error_reads_back_as_one_issue_per_pair_and_per_union():
    found = placement_overlap_issues(COMPARISON_PAIR_AND_UNION_ERROR + "\n" + COMPARISON_PAIR_AND_UNION_ERROR)
    assert [issue.to_json() | {"text": ""} for issue in found] == [
        {"code": CODE_PLACEMENT_OVERLAP, "action_id": "", "text": "", "asset_id": TWO_CLOCKS,
         "other_asset_id": HOLE_LEFT, "share": 0.26},
        {"code": CODE_PLACEMENT_OVERLAP, "action_id": "", "text": "", "asset_id": TWO_CLOCKS,
         "other_asset_id": HOLE_RIGHT, "share": 0.26},
        {"code": CODE_PLACEMENT_OVERLAP, "action_id": "", "text": "", "asset_id": TWO_CLOCKS,
         "other_asset_id": f"{HOLE_LEFT}+{HOLE_RIGHT}", "share": 0.40}]
    assert found[0].text == (
        f"extra_placements: {TWO_CLOCKS} đặt thêm che 26% hình {HOLE_LEFT} ở đầu shot "
        f"(tính theo hộp nhỏ hơn; tối đa 25%); chọn ô khác cho {TWO_CLOCKS}")


def test_a_union_of_frame_assets_over_an_extra_placement_reads_back_with_the_joined_ids():
    [issue] = placement_overlap_issues(COMPARISON_OVERLAP_ERROR)
    assert (issue.asset_id, issue.share) == (TWO_CLOCKS, 0.31)
    assert issue.other_asset_id == f"{HOLE_LEFT}+{HOLE_RIGHT}"
    assert issue.text == (
        f"extra_placements: {TWO_CLOCKS} đặt thêm bị các hình {HOLE_LEFT}, {HOLE_RIGHT} che 31% (tối đa 25%) "
        "ở đầu shot; chọn ô khác hay gắn vào tài sản (attach_to)")


def test_a_builder_error_that_is_not_an_overlap_reads_back_as_no_overlap_issue():
    assert placement_overlap_issues('ACT-009: <Part name="lid"> of AST-ROBOT-001 was not drawn') == []


def test_an_issue_other_than_placement_overlap_keeps_its_three_fields():
    [issue] = _with_extra(position="lower_left")
    assert set(issue.to_json()) == {"code", "action_id", "text"}


# --- tài sản gắn vào bộ phận của tài sản khác -------------------------------------------------------------

ON_HEAD = {"asset_id": "AST-ROBOT-001", "part": "head", "side": "on", "ratio": 0.25}


def _attached(attach, position=""):
    """Đèn đặt thêm gắn vào robot theo `attach`; position rỗng trừ khi truyền vào."""
    return _with_extra(position=position, attach=attach)


def _attached_body(attach=ON_HEAD):
    frame = make_body()["frame"]
    frame["placements"].append({"asset_id": "AST-LAMP-001", "role": "", "angle": "", "state": "",
                                "source": "timeline", "attach": attach})
    return make_body(frame=frame, assets=make_body()["assets"] + [LAMP_FILE], tracks=[])


def test_an_attached_extra_placement_needs_no_position_and_passes():
    assert check_shot(parse_shot_request(PROJECT, _attached_body()), facts()) == []
    assert _attached(ON_HEAD) == []
    assert _attached({**ON_HEAD, "part": "", "side": "right", "ratio": 0}) == []


def test_an_attached_placement_ignores_its_position_even_on_a_taken_cell():
    assert _attached(ON_HEAD, position="lower_left") == []


def test_the_scene_spec_carries_attach_instead_of_position():
    spec = build_scene_spec(parse_shot_request(PROJECT, _attached_body()), facts())
    lamp = spec["placements"][-1]
    assert lamp["attach"] == {"asset_id": "AST-ROBOT-001", "part": "head", "side": "on", "ratio": 0.25}
    assert "position" not in lamp and lamp["tier"] == "support" and lamp["source"] == "timeline"


@pytest.mark.parametrize(("attach", "expected"), [
    ("AST-ROBOT-001", "attach phải là đối tượng JSON"),
    ({**ON_HEAD, "angle": 0}, "khoá lạ: angle"),
    ({"asset_id": "AST-ROBOT-001", "part": "head", "side": "on"}, "thiếu khoá: ratio"),
    ({**ON_HEAD, "side": "behind"}, "attach.side 'behind' ngoài on, above, below, left, right"),
    ({**ON_HEAD, "ratio": -0.1}, "attach.ratio -0.1 phải là số ≥ 0"),
    ({**ON_HEAD, "ratio": "0.2"}, "attach.ratio '0.2' phải là số ≥ 0"),
    ({**ON_HEAD, "ratio": True}, "attach.ratio True phải là số ≥ 0"),
    ({**ON_HEAD, "part": "a b"}, "attach.part 'a b'"),
    ({**ON_HEAD, "asset_id": "robot"}, "attach.asset_id 'robot' không phải mã tài sản"),
])
def test_an_attach_of_the_wrong_shape_is_params_invalid(attach, expected):
    found = _attached(attach)
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "")]
    assert found[0].text.startswith("extra_placements: AST-LAMP-001 attach_to:") and expected in found[0].text


@pytest.mark.parametrize(("attach", "expected"), [
    ({**ON_HEAD, "asset_id": "AST-MOON-001"}, "đích AST-MOON-001 không phải tài sản khác có trên sân khấu"),
    ({**ON_HEAD, "asset_id": "AST-LAMP-001"}, "đích AST-LAMP-001 không phải tài sản khác có trên sân khấu"),
])
def test_an_attach_to_an_asset_not_on_the_stage_or_to_itself_is_params_invalid(attach, expected):
    found = _attached(attach)
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "")] and expected in found[0].text


def test_an_attach_to_an_attached_asset_is_params_invalid_because_attachments_do_not_chain():
    body = _attached_body()
    body["frame"]["placements"][1].update(source="timeline", role="", position="")
    body["frame"]["placements"][1]["attach"] = dict(ON_HEAD)
    body["frame"]["placements"][-1]["attach"] = {**ON_HEAD, "asset_id": "AST-STAR-001"}
    found = check_shot(parse_shot_request(PROJECT, body), facts())
    assert [i.text for i in found if "nối chuỗi" in i.text] == [
        "extra_placements: AST-LAMP-001 attach_to: đích AST-STAR-001 cũng đang gắn vào tài sản khác; "
        "không gắn nối chuỗi"]


def test_a_storyboard_placement_may_not_be_attached():
    body = make_body()
    body["frame"]["placements"][1]["attach"] = dict(ON_HEAD)
    found = check_shot(parse_shot_request(PROJECT, body), facts())
    assert codes_of(found) == [(CODE_PARAMS_INVALID, "")]
    assert "chỉ tài sản đặt thêm" in found[0].text


def test_the_builder_attach_part_missing_error_reads_back_as_one_issue_with_asset_and_part():
    message = ("Error: attach_part_missing: AST-ROBOT-001 has no part head\n"
               "    at ShotScene (bundle.js:1:2)\nattach_part_missing: AST-ROBOT-001 has no part head")
    [issue] = attach_part_missing_issues(message)
    assert issue.code == CODE_ATTACH_PART_MISSING == "attach_part_missing"
    value = issue.to_json()
    assert value["asset_id"] == "AST-ROBOT-001" and value["part"] == "head" and value["action_id"] == ""
    assert set(value) == {"code", "action_id", "text", "asset_id", "part"}
    assert "“head” của AST-ROBOT-001" in value["text"]


def test_builder_issues_read_both_overlaps_and_missing_attach_parts():
    found = builder_issues(COMPARISON_OVERLAP_ERROR + "; attach_part_missing: AST-ROBOT-001 has no part arm")
    assert [i.code for i in found] == [CODE_PLACEMENT_OVERLAP, CODE_ATTACH_PART_MISSING]
    assert builder_issues('ACT-009: <Part name="lid"> of AST-ROBOT-001 was not drawn') == []
