"""Kiểm tra trước khi dựng một hình: luật giá trị V1 đọc bộ vật liệu từ bảng và chặn trước tsc."""

from __future__ import annotations

from pathlib import Path

import pytest

from adapters.rendering.illustration_previewer import IllustrationPreviewError
from application.preview_illustration import PreviewIllustrationUseCase
from domain.kits import load_skeletons, load_vocabulary
from tests.domain.test_illustration_style import ANGLED, CLEAN, with_parts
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

    def materials(self):
        if self.error:
            raise self.error
        return [{"name": n} for n in self.names]

    def preview(self, kit, name, code, props, gif, kind, views=()):
        self.previews += 1
        self.views = views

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
