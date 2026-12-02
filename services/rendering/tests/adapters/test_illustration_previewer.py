"""Dựng xem trước thật một hình. Cần node_modules và một trình duyệt."""

import base64
import os
import shutil
from pathlib import Path

import pytest

from adapters.rendering.illustration_previewer import IllustrationPreviewer
from adapters.rendering.typescript_checker import TypeScriptChecker
from application.preview_illustration import PreviewIllustrationUseCase
from tests.domain.test_illustration_asset import GOOD
from tests.material_fixtures import StaticMaterialTable

PROJECT = Path(__file__).parents[2] / "remotion_project"
needs_browser = pytest.mark.skipif(
    not (PROJECT / "node_modules" / "@remotion" / "renderer").exists()
    or shutil.which("node") is None
    or not os.environ.get("REMOTION_BROWSER"),
    reason="cần remotion_project/node_modules và REMOTION_BROWSER",
)

PNG_MAGIC = b"\x89PNG"
GIF_MAGIC = b"GIF8"


@needs_browser
def test_dung_hinh_moi_hinh_co_san_va_bao_loi_code_hong():
    ts = TypeScriptChecker(PROJECT, timeout_seconds=90)
    previewer = IllustrationPreviewer(PROJECT, StaticMaterialTable(), timeout_seconds=240)
    uc = PreviewIllustrationUseCase(ts, previewer)
    try:
        out = uc.run("SchoolBus", GOOD)
        assert out.ok, out.diagnostics
        assert base64.b64decode(out.png)[:4] == PNG_MAGIC
        assert base64.b64decode(out.gif)[:4] == GIF_MAGIC

        builtin = uc.run("Tooth", props={"decay": 0.6}, gif=False)
        assert builtin.ok and builtin.gif == ""

        bad = uc.run("SchoolBus", GOOD.replace("fill={color}", "fill={colour}"))
        assert not bad.ok and bad.diagnostics[0]["line"] == 9
    finally:
        ts.close()
        previewer.close()


@needs_browser
def test_hinh_mau_chuan_dung_duoc_va_canh_bao_di_kem_ket_qua():
    from tests.domain.test_illustration_style import exemplars

    ts = TypeScriptChecker(PROJECT, timeout_seconds=90)
    previewer = IllustrationPreviewer(PROJECT, StaticMaterialTable(), timeout_seconds=240)
    uc = PreviewIllustrationUseCase(ts, previewer)
    try:
        for name, code in exemplars():
            out = uc.run(name, code, gif=False)
            assert out.ok and out.warnings == [], (name, out.diagnostics, out.warnings)
        # Màu ngoài bảng: vẫn dựng được, chỉ cảnh báo [S9].
        off = uc.run("SchoolBus", GOOD.replace("#FFC72C", "#123456"), gif=False)
        assert off.ok and any("[S9]" in w["message"] for w in off.warnings)
    finally:
        ts.close()
        previewer.close()


SHEET = """import React from 'react';
import {Shape} from './conceptflow-mini/material';
export function Sheet({x, y, size}: {x: number; y: number; size: number}) {
  return (
    <svg style={{position: 'absolute', left: x - size / 2, top: y - size / 2}}
      width={size} height={size} viewBox="0 0 300 300">
      <Shape material="MATERIAL" color="#F5F0E1" rect={{x: 40, y: 40, w: 220, h: 220}} />
    </svg>
  );
}
"""


@needs_browser
def test_a_drawing_in_paper_renders_and_an_unknown_material_names_the_valid_ones():
    from tests.kit_fixtures import phatsang_kit
    from tests.material_fixtures import system_materials_prop

    previewer = IllustrationPreviewer(PROJECT, StaticMaterialTable(), timeout_seconds=240)
    try:
        paper = previewer.preview(phatsang_kit(), "Sheet", SHEET.replace("MATERIAL", "paper"), gif=False)
        assert paper.ok, paper.error
        assert base64.b64decode(paper.png)[:4] == PNG_MAGIC
        unknown = previewer.preview(phatsang_kit(), "Sheet", SHEET.replace("MATERIAL", "xyz"), gif=False)
        names = ", ".join(m["name"] for m in system_materials_prop())
        assert not unknown.ok
        assert f'Vật liệu "xyz" không có trong bộ vật liệu (có: {names})' in unknown.error
    finally:
        previewer.close()
