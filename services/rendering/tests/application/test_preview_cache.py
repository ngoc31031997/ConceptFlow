"""Bộ nhớ tạm kết quả xem trước: cùng đầu vào dựng một lần, khác một chi tiết thì dựng lại."""

from __future__ import annotations

from pathlib import Path

from application.preview_cache import MAX_ENTRIES, TTL_SECONDS, ResultCache
from application.preview_illustration import IllustrationPreview, PreviewIllustrationUseCase
from domain.kits import load_skeletons, load_vocabulary
from tests.domain.test_illustration_style import CLEAN
from tests.kit_fixtures import phatsang_kit

PROJECT = Path(__file__).resolve().parents[2] / "remotion_project"


class Clock:
    def __init__(self):
        self.now = 0.0

    def __call__(self):
        return self.now


class CountingTs:
    def __init__(self):
        self.checks = 0

    def check(self, code):
        self.checks += 1
        return []


class CountingPreviewer:
    def __init__(self, materials=("matte",), ok=True):
        self.names, self.ok, self.calls, self.passed_materials = list(materials), ok, 0, None

    def materials(self):
        return [{"name": n} for n in self.names]

    def preview(self, kit, name, code, props, gif, kind, views=(), states=(), cells=(), materials=None, background=""):
        self.calls += 1
        self.passed_materials = materials
        ok, calls = self.ok, self.calls

        class Out:
            png = f"png{calls}"
            gif = "gif"
            error = "" if ok else "hỏng"

        Out.ok = ok
        return Out()


def build(previewer=None, clock=None, max_entries=MAX_ENTRIES):
    previewer = previewer or CountingPreviewer()
    ts = CountingTs()
    cache = ResultCache[IllustrationPreview](max_entries, TTL_SECONDS, clock or Clock())
    case = PreviewIllustrationUseCase(
        ts, previewer, load_skeletons(PROJECT), load_vocabulary(PROJECT), cache)
    return case, previewer, ts


def test_the_same_inputs_render_once_and_return_the_kept_result():
    case, previewer, ts = build()
    first = case.run(phatsang_kit(), "Blob", CLEAN)
    second = case.run(phatsang_kit(), "Blob", CLEAN)
    assert first.ok and previewer.calls == 1 and ts.checks == 1
    assert second == first


def test_a_kept_result_is_a_copy_the_caller_may_change():
    case, _, _ = build()
    case.run(phatsang_kit(), "Blob", CLEAN).warnings.append({"message": "x", "line": None})
    again = case.run(phatsang_kit(), "Blob", CLEAN)
    assert {"message": "x", "line": None} not in again.warnings


def test_a_different_code_kit_gif_or_cells_renders_again():
    case, previewer, _ = build()
    case.run(phatsang_kit(), "Blob", CLEAN)
    case.run(phatsang_kit(), "Blob", CLEAN + "\n")
    other_kit = {**phatsang_kit(), "radius": 0.2}
    case.run(other_kit, "Blob", CLEAN)
    case.run(phatsang_kit(), "Blob", CLEAN, gif=False)
    case.run(phatsang_kit(), "Blob", CLEAN, cells=(("front", "idle"),))
    assert previewer.calls == 5


def test_a_different_material_set_renders_again_and_is_the_set_given_to_the_builder():
    case, previewer, _ = build()
    case.run(phatsang_kit(), "Blob", CLEAN)
    previewer.names = ["matte", "glass"]
    case.run(phatsang_kit(), "Blob", CLEAN)
    assert previewer.calls == 2
    assert previewer.passed_materials == [{"name": "matte"}, {"name": "glass"}]


def test_a_failed_render_is_not_kept():
    case, previewer, _ = build(CountingPreviewer(ok=False))
    assert not case.run(phatsang_kit(), "Blob", CLEAN).ok
    assert not case.run(phatsang_kit(), "Blob", CLEAN).ok
    assert previewer.calls == 2


def test_a_result_expires_after_thirty_minutes():
    clock = Clock()
    case, previewer, _ = build(clock=clock)
    case.run(phatsang_kit(), "Blob", CLEAN)
    clock.now = TTL_SECONDS - 1
    case.run(phatsang_kit(), "Blob", CLEAN)
    assert previewer.calls == 1
    clock.now = TTL_SECONDS + 1
    case.run(phatsang_kit(), "Blob", CLEAN)
    assert previewer.calls == 2


def test_the_least_recently_used_result_is_evicted_at_the_size_limit():
    case, previewer, _ = build()
    for i in range(MAX_ENTRIES + 1):
        case.run(phatsang_kit(), "Blob", CLEAN, props={"n": i})
    assert previewer.calls == MAX_ENTRIES + 1
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": MAX_ENTRIES})
    assert previewer.calls == MAX_ENTRIES + 1, "the newest entry is still kept"
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": 0})
    assert previewer.calls == MAX_ENTRIES + 2, "the oldest entry was evicted"


def test_a_hit_makes_the_entry_the_most_recently_used():
    case, previewer, _ = build(max_entries=2)
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": 1})
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": 2})
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": 1})
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": 3})
    assert previewer.calls == 3
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": 1})
    assert previewer.calls == 3, "the refreshed entry survived"
    case.run(phatsang_kit(), "Blob", CLEAN, props={"n": 2})
    assert previewer.calls == 4, "the untouched entry was evicted"
