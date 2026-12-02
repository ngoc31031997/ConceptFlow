"""Cổng kiểm tra trước TTS."""

from __future__ import annotations

import dataclasses

import pytest

from pathlib import Path

from adapters.rendering.material_table import MaterialTableError
from application.validate_script import ScriptValidationError, ValidateScriptUseCase, ValueTables
from domain.errors import UnsupportedEngineError
from domain.kits import load_skeletons, load_vocabulary
from domain.models import DryRunResult, ScriptRenderRequest
from domain.ports import ScriptRendererPort

VALID = (
    "import { registerRoot, Composition } from 'remotion';\n"
    "export const narrations: string[] = ['một'];\n"
    "const Root = () => <Composition id=\"DemoVideo\" component={X} />;\n"
    "registerRoot(Root);\n"
)


class FakeRenderer(ScriptRendererPort):
    def __init__(self, result: DryRunResult | None = None) -> None:
        self.dry_runs: list[ScriptRenderRequest] = []
        self._result = result or DryRunResult(narrations=["một"])

    def dry_run(self, request):
        self.dry_runs.append(request)
        return self._result

    def render(self, request, output_path):  # pragma: no cover - không dùng ở đây
        raise AssertionError("validate không được gọi render")


def make_request(script: str = VALID) -> ScriptRenderRequest:
    return ScriptRenderRequest(
        project_id="proj-1",
        script_content=script,
        scene_class_name="DemoVideo",
        narration_segments=[],
    )


def test_tra_ve_loi_thoai_tu_luot_dry():
    renderer = FakeRenderer(DryRunResult(narrations=["một", "hai"], beats=[(0, "hook")]))

    result = ValidateScriptUseCase(renderer).validate(make_request())

    assert result.dry_run.narrations == ["một", "hai"]
    assert result.dry_run.beats == [(0, "hook")]
    assert len(renderer.dry_runs) == 1


def test_tu_choi_script_rong():
    with pytest.raises(ScriptValidationError):
        ValidateScriptUseCase(FakeRenderer()).validate(make_request("   "))


def test_engine_khac_remotion_bi_tu_choi_truoc_luot_dry():
    renderer = FakeRenderer()

    with pytest.raises(UnsupportedEngineError, match="manim"):
        ValidateScriptUseCase(renderer).validate(dataclasses.replace(make_request(), engine="manim"))

    assert renderer.dry_runs == []


REMOTION_WITH_CLIP = (
    "export const narrations: string[] = ['một'];\n"
    "const A = () => <LottieClip id=\"cat.idle\" />;\n"
)


def test_chan_lottie_id_ngoai_danh_muc_truoc_luot_dry():
    renderer = FakeRenderer()
    use_case = ValidateScriptUseCase(renderer, lambda: {"cat.thinking"})
    with pytest.raises(ScriptValidationError, match="cat.idle"):
        use_case.validate(make_request(REMOTION_WITH_CLIP))
    assert renderer.dry_runs == []


def test_cho_qua_khi_id_da_duyet():
    use_case = ValidateScriptUseCase(FakeRenderer(), lambda: {"cat.idle"})
    assert use_case.validate(make_request(REMOTION_WITH_CLIP)).dry_run is not None


def test_tu_tim_ten_composition_khi_request_de_trong():
    """Không có bước parse_script, nên tên composition rỗng là bình thường."""
    renderer = FakeRenderer()

    result = ValidateScriptUseCase(renderer).validate(
        dataclasses.replace(make_request(), scene_class_name="")
    )

    assert result.scene_class_name == "DemoVideo" and result.engine == "remotion"
    assert renderer.dry_runs[0].scene_class_name == "DemoVideo"


def test_khong_tim_thay_composition_la_loi_validate():
    renderer = FakeRenderer()

    with pytest.raises(ScriptValidationError, match="không tìm thấy Remotion composition"):
        ValidateScriptUseCase(renderer).validate(
            dataclasses.replace(make_request("x = 1\n"), scene_class_name="")
        )

    assert renderer.dry_runs == []


class FakeMaterials:
    def __init__(self, names=("matte", "glass"), error=None):
        self.names, self.error = names, error

    def current(self):
        if self.error:
            raise self.error
        return [{"name": n} for n in self.names]


def value_tables(materials=None):
    project = Path(__file__).resolve().parents[2] / "remotion_project"
    return ValueTables(load_vocabulary(project), load_skeletons(project), materials or FakeMaterials())


WITH_RUN_POSE = VALID + '<Person x={960} y={600} size={420} pose="run" />\n'
WITH_GOOD_POSE = VALID + '<Person x={960} y={600} size={420} pose="wave" />\n'


def test_a_value_outside_the_kit_blocks_before_the_dry_pass_with_the_valid_values():
    renderer = FakeRenderer()
    use_case = ValidateScriptUseCase(renderer, values=value_tables())
    with pytest.raises(ScriptValidationError) as caught:
        use_case.validate(make_request(WITH_RUN_POSE))
    assert renderer.dry_runs == []
    [issue] = caught.value.issues
    assert issue.message.startswith("[V1] <Person> pose \"run\"") and "wave" in issue.message
    assert issue.line == 5


def test_values_the_kit_has_pass_the_value_rule():
    result = ValidateScriptUseCase(FakeRenderer(), values=value_tables()).validate(make_request(WITH_GOOD_POSE))
    assert result.warnings == []


def test_an_unreadable_material_table_is_a_warning_not_a_silent_pass():
    tables = value_tables(FakeMaterials(error=MaterialTableError("database down")))
    result = ValidateScriptUseCase(FakeRenderer(), values=tables).validate(make_request(WITH_GOOD_POSE))
    [warning] = result.warnings
    assert not warning.is_blocking and "KHÔNG kiểm tra được" in warning.message and "database down" in warning.message
