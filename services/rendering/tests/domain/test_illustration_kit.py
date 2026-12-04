"""Bộ minh hoạ phẳng: code, linh kiện mô tả cho bộ vẽ và danh sách import
của Code Merger phải khớp nhau.

Ba nơi cùng mô tả một bộ component:
  - remotion_project/src/conceptflow-mini/*.tsx — code thật;
  - rendering/domain/illustration_helpers/illustration_helpers_vi.txt — bản gốc của hướng dẫn
    bộ vẽ hình (linh kiện bộ vẽ đọc), chia nhóm theo module để model import đúng nơi;
  - llm-service/app/pipeline/merger.py ILLUSTRATION_KIT — thứ khung code import sẵn.
Lệch là: model import một tên từ module không xuất nó (tsc từ chối), hoặc gọi một
component không tồn tại.
"""

import json
import re
import shutil
from pathlib import Path

import pytest

from adapters.rendering.typescript_checker import TypeScriptChecker

RENDERING = Path(__file__).resolve().parents[2]
SERVICES = RENDERING.parent
KIT = RENDERING / "remotion_project" / "src" / "conceptflow-mini" / "illustration.tsx"
SCENE = KIT.with_name("scene.tsx")
BACKDROPS = KIT.with_name("backdrops.tsx")
HELPERS_DOC = RENDERING / "domain" / "illustration_helpers" / "illustration_helpers_vi.txt"
MERGER = SERVICES / "llm-service" / "app" / "pipeline" / "merger.py"

# Linh kiện để vẽ hình mới, không phải hình để đặt lên khung.
HELPERS = {"Figure", "HeldAt"}
RIG = KIT.with_name("rig.tsx")


MODULES = {
    "film": ("FILM_KIT", "FILM_HELPERS"),
    "material": ("MATERIAL_KIT", "MATERIAL_HELPERS"),
    "procedural": ("PROCEDURAL_KIT", "PROCEDURAL_HELPERS"),
    "shader": ("SHADER_KIT", "SHADER_HELPERS"),
    "skeleton": ("SKELETON_KIT", "SKELETON_HELPERS"),
}


def module_exports(name: str) -> tuple[set[str], set[str]]:
    """(components, other exports) of a conceptflow-mini module: a capitalised
    function is a component, anything else (hooks, tables, maths) is a helper."""
    text = KIT.with_name(f"{name}.tsx").read_text(encoding="utf-8")
    names = set(re.findall(r"^export (?:function|const) (\w+)", text, re.M))
    components = {n for n in names if n[0].isupper() and not n.isupper() and not n.endswith("Provider")}
    return components, names - components


def kit_module_components() -> set[str]:
    return set().union(*(module_exports(m)[0] for m in MODULES))


def rig_exports() -> set[str]:
    return set(re.findall(r"^export function ([A-Z]\w*)\(", RIG.read_text(encoding="utf-8"), re.M))


def all_exports() -> set[str]:
    text = KIT.read_text(encoding="utf-8")
    return set(re.findall(r"^export (?:function|const) (\w+)", text, re.M))


def kit_exports() -> set[str]:
    return {n for n in all_exports() if n[0].isupper() and not n.isupper()} - HELPERS


def scene_exports() -> tuple[set[str], set[str]]:
    """(component, hook) của scene.tsx."""
    names = set(re.findall(r"^export function (\w+)", SCENE.read_text(encoding="utf-8"), re.M))
    return {n for n in names if n[0].isupper()}, {n for n in names if n.startswith("use")}


def backdrop_exports() -> set[str]:
    return set(re.findall(r"^export function (\w+Backdrop)\(", BACKDROPS.read_text(encoding="utf-8"), re.M))


def test_bo_minh_hoa_co_du_cac_hinh_toi_thieu():
    # Những hình mà ví dụ trong prompt và luật "minh hoạ đúng cái đang nói" dựa vào.
    assert {"Backdrop", "Panel", "Person", "Tooth", "Germ", "Toothbrush", "Candy", "Bubble"} <= kit_exports()


def exported_names(module: str) -> set[str]:
    """Mọi tên một module conceptflow-mini xuất ra, kể cả tên xuất lại bằng `export {..}`."""
    text = KIT.with_name(f"{module}.tsx").read_text(encoding="utf-8")
    names = set(re.findall(r"^export (?:function|const|type|interface) (\w+)", text, re.M))
    for group in re.findall(r"^export (?:type )?\{([^}]*)\}", text, re.M):
        names |= {n.strip().split(" as ")[-1] for n in group.split(",") if n.strip()}
    return names


def test_moi_linh_kien_cua_bo_ve_import_duoc_tu_module_ghi_o_nhom_cua_no():
    groups = re.split(r"^Từ '\./conceptflow-mini/(\w+)':\n", HELPERS_DOC.read_text(encoding="utf-8"), flags=re.M)
    assert len(groups) > 1, "illustration_helpers_vi.txt không còn chia nhóm theo module"
    for module, body in zip(groups[1::2], groups[2::2]):
        tags = set(re.findall(r"<([A-Z]\w*)", body))
        assert tags, module
        assert tags - exported_names(module) == set(), f"'{module}' không xuất các tên này"


def test_dong_mechanism_cua_bo_ve_lay_gia_tri_tu_kit_va_noi_kieu_prop_cua_code():
    # Dòng mô tả chỉ có tên prop thì model đoán giá trị (view="front", inside="…") và tsc từ chối.
    # Danh sách giá trị do biến sinh từ vocabulary; phần nghĩa của view chỉ được nhắc tên có thật.
    vocabulary = json.loads(
        KIT.with_name("vocabulary.json").read_text(encoding="utf-8"))
    source = KIT.with_name("skeleton.tsx").read_text(encoding="utf-8")
    line = next(ln for ln in HELPERS_DOC.read_text(encoding="utf-8").splitlines() if ln.startswith("- <Mechanism"))
    assert "{{mechanism_views}}" in line and "{{part_motions}}" in line
    quoted = set(re.findall(r'"([a-z]+)"', line.split("Nghĩa:", 1)[1].split("motion của", 1)[0]))
    assert quoted == set(vocabulary["MECHANISM_VIEWS"]), quoted
    part_props = re.search(r"^export function Part\(\{.*?\}: \{(.*?)\}\)", source, re.M | re.S)
    assert part_props, "skeleton.tsx không còn khai báo props của Part"
    flags = set(re.findall(r"(\w+)\?: boolean;", part_props.group(1)))
    assert flags == {"inside", "casing"}, flags
    said = re.search(r"([^.]*) là cờ đúng/sai", line)
    assert said, "dòng <Mechanism> phải nói các prop boolean của Part là cờ đúng/sai"
    assert {f for f in flags if f not in said.group(1)} == set(), said.group(1)


def test_illustration_xuat_lai_linh_kien_cua_material():
    # Model hay viết `import {Shape} from './conceptflow-mini/illustration'`; tên đó phải dùng được.
    assert {"Shape", "GroundShadow"} <= exported_names("illustration")
    # Tương tự với các phần của skeleton (TS2459 khi model import Mechanism/Part từ illustration).
    assert {"Mechanism", "Part", "Rig", "Bone", "Eyes", "Brows", "Mouth"} <= exported_names("illustration")


@pytest.mark.skipif(not MERGER.exists(), reason="llm-service không có trong cây này")
def test_khung_code_cua_merger_import_dung_bo_minh_hoa():
    text = MERGER.read_text(encoding="utf-8")
    block = re.search(r"ILLUSTRATION_KIT = \((.*?)\)", text, re.S)
    assert block, "merger.py không còn ILLUSTRATION_KIT"
    imported = set(re.findall(r'"(\w+)"', block.group(1)))
    assert imported == kit_exports()
    helpers = re.search(r"ILLUSTRATION_HELPERS = \((.*?)\)", text, re.S)
    assert helpers, "merger.py không còn ILLUSTRATION_HELPERS"
    # Mọi thứ còn lại mà bộ minh hoạ xuất ra: hình của thư viện được dán vào script cần chúng.
    assert set(re.findall(r'"(\w+)"', helpers.group(1))) == all_exports() - kit_exports()
    rig = re.search(r"RIG_KIT = \((.*?)\)", text, re.S)
    assert rig, "merger.py không còn RIG_KIT"
    assert set(re.findall(r'"(\w+)"', rig.group(1))) == rig_exports()
    components, hooks = scene_exports()
    scene = re.search(r"SCENE_KIT = \((.*?)\)", text, re.S)
    assert scene and set(re.findall(r'"(\w+)"', scene.group(1))) == components
    scene_helpers = re.search(r"SCENE_HELPERS = \((.*?)\)", text, re.S)
    assert scene_helpers and set(re.findall(r'"(\w+)"', scene_helpers.group(1))) == hooks
    backdrops = re.search(r"BACKDROP_KIT = \((.*?)\)", text, re.S)
    assert backdrops and set(re.findall(r'"(\w+)"', backdrops.group(1))) == backdrop_exports()
    for module, (kit_name, helpers_name) in MODULES.items():
        components, others = module_exports(module)
        listed = {}
        for tuple_name in (kit_name, helpers_name):
            m = re.search(rf"{tuple_name} = \((.*?)\)", text, re.S)
            assert m, f"merger.py không còn {tuple_name}"
            listed[tuple_name] = set(re.findall(r'"(\w+)"', m.group(1)))
        assert listed[kit_name] == components, module
        assert listed[helpers_name] == others, module


REAL = RENDERING / "remotion_project"
needs_real = pytest.mark.skipif(
    not (REAL / "node_modules" / "typescript").exists() or shutil.which("node") is None,
    reason="remotion_project/node_modules is not installed here",
)


@needs_real
def test_shot_dung_bo_minh_hoa_qua_duoc_tsc():
    names = ", ".join(sorted(kit_exports()))
    script = f"""import React from 'react';
import {{AbsoluteFill, interpolate, useCurrentFrame}} from 'remotion';
import {{{names}}} from './conceptflow-mini/illustration';

const PALETTE = {{room: '#FFC857', night: '#140B3A', germ: '#8BC34A'}};
const LAYOUT = {{kid: {{x: 400, y: 610, size: 440}}}};

export function Shot1_1({{duration}}: {{duration: number}}) {{
  const frame = useCurrentFrame();
  const decay = interpolate(frame, [0, duration], [0, 1],
    {{extrapolateLeft: 'clamp', extrapolateRight: 'clamp'}});
  return (
    <AbsoluteFill>
      <Backdrop color={{PALETTE.room}} floor={{PALETTE.night}} floorY={{830}} />
      <Person {{...LAYOUT.kid}} pose="ouch" mood="pain" age="child" talking />
      <Panel x={{990}} y={{0}} w={{930}} h={{1080}} color={{PALETTE.night}}>
        <Tooth x={{400}} y={{500}} size={{360}} decay={{decay}} />
        <Germ x={{200}} y={{300}} size={{140}} color={{PALETTE.germ}} variant={{2}} flip />
      </Panel>
      <Bubble x={{1500}} y={{300}} w={{300}} h={{120}} thought>Ối!</Bubble>
    </AbsoluteFill>
  );
}}
"""
    ts = TypeScriptChecker(REAL, timeout_seconds=90)
    try:
        assert ts.check(script) == []
        bad = script.replace('pose="ouch"', 'pose="dance"')
        assert [d.code for d in ts.check(bad)] == ["TS2322"]
    finally:
        ts.close()
