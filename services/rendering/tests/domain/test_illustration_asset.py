"""Luật tĩnh cho một hình của thư viện minh hoạ."""

from domain.illustration_asset import rename_reserved_declarations, validate_asset_code

GOOD = """import React from 'react';
import {useCurrentFrame} from 'remotion';
import {Figure, Face, type FigureProps} from './conceptflow-mini/illustration';

export function SchoolBus({color = '#FFC72C', ...fig}: FigureProps & {color?: string}) {
  const frame = useCurrentFrame();
  return (
    <Figure {...fig} size={fig.size ?? 320} vw={320} vh={200}>
      <rect x={10} y={20} width={300} height={140} rx={28} fill={color} />
      <Face mood="happy" blink={false} talking={false} frame={frame} cx={260} cy={125} glasses={false} />
    </Figure>
  );
}
"""


def messages(name, code):
    return [i.message for i in validate_asset_code(name, code)]


def test_hinh_dung_luat_khong_co_loi():
    assert validate_asset_code("SchoolBus", GOOD) == []


def test_ten_phai_la_pascal_case_va_khop_export():
    assert any("PascalCase" in m for m in messages("school_bus", GOOD))
    assert any("export function Truck(" in m for m in messages("Truck", GOOD))


def test_chan_import_ngoai_danh_sach_va_ghi_so_dong():
    code = "import lodash from 'lodash';\n" + GOOD
    issues = validate_asset_code("SchoolBus", code)
    assert [(i.line, "lodash" in i.message) for i in issues] == [(1, True)]


def test_chan_ten_trung_khung_script_va_ham_nguy_hiem():
    code = GOOD + "\nconst PALETTE = {};\nfunction Shot1_2() { return fetch('x'); }\n"
    msgs = messages("SchoolBus", code)
    assert any("PALETTE" in m for m in msgs)
    assert any("Shot1_2" in m for m in msgs)
    assert any("fetch" in m for m in msgs)


TAKEN = """import React from 'react';
import {Figure, type FigureProps} from './conceptflow-mini/illustration';

const PALETTE = {cyan: '#63DCEB', red: '#E5484D'};
export const LAYOUT = {w: 320, h: 200};
type ShotProps = {glow?: number};

export function LightSignal(fig: FigureProps & ShotProps) {
  // PALETTE chỉ là màu riêng của tín hiệu
  const label = "PALETTE";
  const tint = `${PALETTE.cyan}`;
  const box = fig.theme?.PALETTE;
  return (
    <Figure {...fig} size={fig.size ?? 320} vw={LAYOUT.w} vh={LAYOUT.h}>
      <circle cx={160} cy={100} r={40} fill={PALETTE.red} stroke={tint} data-label={label} />
    </Figure>
  );
}
"""


def test_doi_ten_khai_bao_trung_khung_script_thanh_ten_rieng_cua_hinh():
    out = rename_reserved_declarations("LightSignal", TAKEN)
    assert "const LightSignal_PALETTE = {" in out
    assert "export const LightSignal_LAYOUT = {" in out
    assert "type LightSignal_ShotProps = " in out and "FigureProps & LightSignal_ShotProps" in out
    assert "fill={LightSignal_PALETTE.red}" in out and "`${LightSignal_PALETTE.cyan}`" in out
    assert "vw={LightSignal_LAYOUT.w}" in out
    assert "// PALETTE chỉ là màu riêng" in out and 'const label = "PALETTE";' in out
    assert "fig.theme?.PALETTE" in out
    assert "import React from 'react';" in out
    assert validate_asset_code("LightSignal", out) == []


def test_khong_doi_react_va_code_khong_trung_ten():
    code = GOOD.replace("export function SchoolBus", "const React = null;\nexport function SchoolBus")
    assert rename_reserved_declarations("SchoolBus", code) == code
    assert rename_reserved_declarations("SchoolBus", GOOD) == GOOD


def test_khong_doi_khi_ten_rieng_da_co_trong_file():
    code = TAKEN.replace("export function", "const LightSignal_PALETTE = 1;\nexport function")
    out = rename_reserved_declarations("LightSignal", code)
    assert "const PALETTE = {" in out and "const LightSignal_LAYOUT" in out
