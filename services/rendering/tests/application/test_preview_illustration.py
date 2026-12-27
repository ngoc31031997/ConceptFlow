"""Kiểm tra trước khi dựng một hình: luật giá trị V1 đọc bộ vật liệu từ bảng và chặn trước tsc."""

from __future__ import annotations

from pathlib import Path

import pytest

from adapters.rendering.illustration_previewer import IllustrationPreviewError
from application.preview_illustration import PreviewIllustrationUseCase
from domain.kits import load_skeletons, load_vocabulary
from tests.domain.test_illustration_style import ANGLED, CLEAN, STATED, with_parts
from tests.kit_fixtures import phatsang_kit

PROJECT = Path(__file__).resolve().parents[2] / "remotion_project"
PAPER = CLEAN.replace('material="matte"', 'material="paper"', 1)


class FakeTs:
    def __init__(self):
        self.seen = []

    def check(self, code):
        self.seen.append(code)
        return []


class FakePreviewer:
    def __init__(self, materials=("matte",), error=None):
        self.names, self.error, self.previews, self.views = materials, error, 0, None
        self.states = None
        self.cells = None

    def materials(self):
        if self.error:
            raise self.error
        return [{"name": n} for n in self.names]

    def preview(self, kit, name, code, props, gif, kind, views=(), states=(), cells=(), materials=None, background=""):
        self.previews += 1
        self.views = views
        self.states = states
        self.cells = cells

        class Out:
            ok, png, gif, error = True, "cG5n", "", ""

        return Out()


def use_case(previewer, ts=None):
    return PreviewIllustrationUseCase(
        ts or FakeTs(), previewer, load_skeletons(PROJECT), load_vocabulary(PROJECT))


def test_a_material_missing_from_the_table_is_refused_before_tsc_with_the_table_listed():
    ts, previewer = FakeTs(), FakePreviewer(("matte", "glass"))
    out = use_case(previewer, ts).run(phatsang_kit(), "Blob", PAPER)
    assert not out.ok and ts.seen == [] and previewer.previews == 0
    assert out.diagnostics == [
        {"message": '[V1] <Shape> material "paper" không có (có: matte, glass)', "line": 12}]


def test_the_same_drawing_renders_once_the_table_has_the_material():
    previewer = FakePreviewer(("matte", "paper"))
    out = use_case(previewer).run(phatsang_kit(), "Blob", PAPER)
    assert out.ok and previewer.previews == 1


def test_an_unreadable_material_table_stops_the_preview():
    previewer = FakePreviewer(error=IllustrationPreviewError("bộ vật liệu rỗng"))
    with pytest.raises(IllustrationPreviewError):
        use_case(previewer).run(phatsang_kit(), "Blob", CLEAN)


def test_a_figure_with_several_views_is_rendered_as_a_sheet_of_those_views():
    previewer = FakePreviewer()
    out = use_case(previewer).run(phatsang_kit(), "Blob", ANGLED, views=("front", "side"))
    assert out.ok and previewer.views == ("front", "side") and out.warnings == []


def test_a_drawing_missing_a_view_or_a_moving_part_is_refused_before_tsc():
    ts, previewer = FakeTs(), FakePreviewer()
    out = use_case(previewer, ts).run(phatsang_kit(), "Blob", CLEAN, views=("front", "side"))
    assert not out.ok and ts.seen == [] and previewer.previews == 0
    assert out.diagnostics[0]["message"].startswith("[G1] hình cần 2 góc nhìn (front, side)")
    out = use_case(previewer, ts).run(
        phatsang_kit(), "Blob", with_parts(CLEAN, "thumb"), parts=("thumb", "lid"))
    assert not out.ok and out.diagnostics[0]["message"].startswith("[P1] có 1 <Part>, cần ít nhất 2")
    assert use_case(previewer, ts).run(
        phatsang_kit(), "Blob", with_parts(CLEAN, "thumb", "lid"), parts=("thumb", "lid")).ok


def test_a_drawing_without_views_is_rendered_without_angles():
    previewer = FakePreviewer()
    assert use_case(previewer).run(phatsang_kit(), "Blob", CLEAN).ok and previewer.views == ()


def test_a_backdrop_with_several_views_renders_its_first_view_and_warns_about_the_rest():
    previewer = FakePreviewer()
    views = ("front", "side", "top")
    out = use_case(previewer).run(phatsang_kit(), "Tooth", "", kind="backdrop", views=views)
    assert out.ok and previewer.views == ("front",)
    assert out.warnings == [{"message": "ảnh xem trước nền chỉ dựng góc front; các góc side, top không có "
                                        "trong ảnh", "line": None}]


def test_a_figure_with_several_states_is_rendered_as_a_grid_of_those_states_at_the_main_angle():
    previewer = FakePreviewer()
    out = use_case(previewer).run(phatsang_kit(), "Blob", STATED, states=("closed", "open"))
    assert out.ok and previewer.states == ("closed", "open") and out.warnings == []
    assert previewer.views == ()


def test_a_drawing_missing_a_state_is_refused_before_tsc_and_names_it():
    ts, previewer = FakeTs(), FakePreviewer()
    out = use_case(previewer, ts).run(phatsang_kit(), "Blob", CLEAN, states=("closed", "open"))
    assert not out.ok and ts.seen == [] and previewer.previews == 0
    assert out.diagnostics[0]["message"].startswith("[G2] hình cần 2 trạng thái (closed, open)")


def test_several_states_with_several_angles_hand_the_declared_cells_to_the_matrix_without_a_warning():
    previewer = FakePreviewer()
    both = STATED.replace(
        "state = 'closed',", "state = 'closed', angle = 'front',").replace(
        "state?: 'closed' | 'open'", "state?: 'closed' | 'open'; angle?: 'front' | 'side'").replace(
        "{state === 'open'", "{angle === 'side' ? <g /> : null}{state === 'open'")
    cells = (("front", "closed"), ("side", "closed"), ("front", "open"))
    out = use_case(previewer).run(
        phatsang_kit(), "Blob", both, views=("front", "side"), states=("closed", "open"), cells=cells)
    assert out.ok and previewer.states == ("closed", "open") and previewer.views == ("front", "side")
    assert previewer.cells == cells
    assert out.warnings == []


def test_a_text_inside_a_content_slot_part_is_not_an_s1_warning():
    previewer = FakePreviewer()
    code = CLEAN.replace(
        "</Figure>",
        '<Mechanism><Part name="label" pivot={[0, 0]}><text>12%</text></Part></Mechanism></Figure>')
    out = use_case(previewer).run(phatsang_kit(), "Blob", code, parts=("label",), slots=("label",))
    assert out.ok and not any("[S1]" in w["message"] for w in out.warnings)


def test_a_backdrop_drops_its_states_and_warns():
    previewer = FakePreviewer()
    out = use_case(previewer).run(phatsang_kit(), "Tooth", "", kind="backdrop", states=("day", "night"))
    assert out.ok and previewer.states == ()
    assert out.warnings == [{"message": "ảnh xem trước nền không dựng trạng thái (day, night)", "line": None}]


def test_a_drawing_without_states_is_rendered_without_the_state_prop():
    previewer = FakePreviewer()
    assert use_case(previewer).run(phatsang_kit(), "Blob", CLEAN).ok and previewer.states == ()
