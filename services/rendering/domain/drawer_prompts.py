"""Prompt của bộ vẽ AI: vai (role), biến template và các đoạn chữ điền vào biến.

Template nằm ở llm-service (owner `rendering`); rendering chỉ điền biến và gọi model. Đoạn chữ của
biến `helpers` (linh kiện của kit) là hướng dẫn bộ vẽ: mẫu lưu ở bảng `drawer_guides` của rendering-db,
Creator sửa được, và có biến riêng (`{{materials}}`, `{{skeletons}}`...) được sinh lúc vẽ từ bảng vật liệu
và từ nguồn giá trị duy nhất trong code. Bản gốc (`system_text`) là các file trong `illustration_helpers/`.
See ADR-0056.
"""

from __future__ import annotations

import re
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from domain.illustration import (
    TIER_BACKGROUND,
    TIER_HERO,
    IllustrationKind,
    tier_or_support,
)
from domain.material import GROUPS, Material

PROMPT_OWNER = "rendering"
ROLE_FIGURE = "illustration_drawer"
ROLE_BACKDROP = "illustration_backdrop_drawer"
STEP_ILLUSTRATIONS = "illustrations"

#: Tên hiển thị của hai prompt hệ thống ở trang Prompt.
SYSTEM_PROMPT_NAMES = {
    ROLE_FIGURE: "Bộ vẽ hình minh hoạ",
    ROLE_BACKDROP: "Bộ vẽ nền minh hoạ",
}

#: Biến mà code điền từ phong cách tham chiếu (`drawing_*` và `layout_*` là trường cùng tên của phong cách).
STYLE_VARIABLES = (
    "style_name", "style_summary",
    "drawing_medium", "drawing_shape", "drawing_outline", "drawing_fill", "drawing_shading",
    "drawing_light", "drawing_depth", "drawing_perspective", "drawing_texture",
    "layout_structure", "layout_layering", "layout_persistent_elements",
)
#: Mọi biến mà một template của bộ vẽ được dùng.
FIGURE_VARIABLES = (*STYLE_VARIABLES, "tier", "helpers", "references")
BACKDROP_VARIABLES = (*STYLE_VARIABLES, "helpers", "references")

_PLACEHOLDER_RE = re.compile(r"\{\{([a-z][a-z0-9_]*)\}\}")
_HELPERS_DIR = Path(__file__).parent / "illustration_helpers"

_TIER_TEXT = {
    TIER_HERO: "HẠNG CHÍNH (hero): hình này là vật hoặc nhân vật mà video nói về — vẽ kỹ, 80–400 hình con, "
               "chia bộ phận (<Part>, <Bone>).",
    TIER_BACKGROUND: "HẠNG PHÔNG (background): hình này chỉ là vật xa hoặc trang trí — 3–15 hình con, một "
                     "khối rõ dáng, một vật liệu, không mặt.",
}
_TIER_SUPPORT_TEXT = ("HẠNG PHỤ (support): hình này có vai nhỏ — 20–80 hình con, đủ để nhận ra ngay, vài bộ "
                      "phận chuyển động.")


def role_for(kind: IllustrationKind) -> str:
    return ROLE_BACKDROP if kind == IllustrationKind.BACKDROP else ROLE_FIGURE


def variables_for(kind: IllustrationKind) -> tuple[str, ...]:
    return BACKDROP_VARIABLES if kind == IllustrationKind.BACKDROP else FIGURE_VARIABLES


def tier_instruction(tier: object) -> str:
    """Cho bộ vẽ biết hình đóng vai gì trong video."""
    return _TIER_TEXT.get(tier_or_support(tier), _TIER_SUPPORT_TEXT)


#: Khoá của hai hướng dẫn bộ vẽ (cột `kind` của `drawer_guides`).
GUIDE_FIGURE = "figure"
GUIDE_BACKDROP = "backdrop"
GUIDE_KINDS = (GUIDE_FIGURE, GUIDE_BACKDROP)
#: Biến mà mẫu hướng dẫn của mỗi loại được dùng. Nền vẽ SVG thô, không dùng <Shape>, <Rig>, <Mechanism>.
GUIDE_VARIABLES: dict[str, tuple[str, ...]] = {
    GUIDE_FIGURE: ("materials", "skeletons", "moods", "mechanism_views", "part_motions"),
    GUIDE_BACKDROP: (),
}
#: Biến mà mẫu phải có: thiếu `{{materials}}` thì AI không biết tên vật liệu nào hợp lệ.
REQUIRED_GUIDE_VARIABLES: dict[str, tuple[str, ...]] = {GUIDE_FIGURE: ("materials",), GUIDE_BACKDROP: ()}
MAX_GUIDE_LENGTH = 40000
#: Biến lấy từ danh sách cùng tên trong `vocabulary.json` (sinh từ code TS của kit).
VOCABULARY_VARIABLES = {
    "moods": "MOODS", "mechanism_views": "MECHANISM_VIEWS", "part_motions": "PART_MOTIONS",
}
#: Tên tiếng Việt của mỗi nhóm vật liệu trong `{{materials}}`, theo thứ tự của `GROUPS`.
MATERIAL_GROUP_TITLES = {
    "surface": "bề mặt",
    "metal": "kim loại",
    "transparent": "trong suốt",
    "living": "sinh vật",
    "material": "vật liệu",
    "nature": "tự nhiên",
    "light": "phát sáng",
}
_GUIDE_TITLES = {GUIDE_FIGURE: "Hướng dẫn bộ vẽ hình", GUIDE_BACKDROP: "Hướng dẫn bộ vẽ nền"}
_GUIDE_SEED_FILES = {GUIDE_FIGURE: "illustration_helpers_vi.txt", GUIDE_BACKDROP: "backdrop_helpers_vi.txt"}
#: Thụt đầu dòng của mỗi dòng trong danh sách nhiều dòng (`{{materials}}`, `{{skeletons}}`).
_LIST_INDENT = "  "


class DrawerGuideError(Exception):
    """Gốc của lỗi hướng dẫn bộ vẽ; thông báo hiển thị thẳng cho Creator."""


class InvalidDrawerGuideError(DrawerGuideError):
    """Mẫu hướng dẫn vi phạm một luật khi lưu (rỗng, quá dài, biến lạ, thiếu biến bắt buộc)."""


class DrawerGuideNotFoundError(DrawerGuideError):
    def __init__(self, kind: str) -> None:
        super().__init__(
            f"Không có hướng dẫn bộ vẽ \"{kind}\"; chỉ có: {', '.join(GUIDE_KINDS)}")


class DrawerGuideBuildError(DrawerGuideError):
    """Không sinh được một biến của hướng dẫn (bảng vật liệu, bộ xương hay danh sách giá trị hỏng)."""


@dataclass(frozen=True)
class DrawerGuide:
    """Một hàng của `drawer_guides`: mẫu Creator đang dùng và bản gốc của hệ thống."""

    kind: str
    template_text: str
    system_text: str
    updated_at: str = ""

    @property
    def is_default(self) -> bool:
        return self.template_text == self.system_text

    def to_json(self) -> dict:
        return {
            "kind": self.kind, "template_text": self.template_text, "system_text": self.system_text,
            "is_default": self.is_default, "variables": list(GUIDE_VARIABLES[self.kind]),
        }


def guide_kind_for(kind: IllustrationKind) -> str:
    """Hướng dẫn mà bộ vẽ của một loại hình dùng."""
    return GUIDE_BACKDROP if kind == IllustrationKind.BACKDROP else GUIDE_FIGURE


def validate_guide_kind(kind: str) -> str:
    if kind not in GUIDE_KINDS:
        raise DrawerGuideNotFoundError(kind)
    return kind


def system_guide_texts() -> dict[str, str]:
    """Bản gốc của mỗi hướng dẫn, đọc từ file seed cạnh code; mỗi lần khởi động nạp vào `system_text`."""
    return {
        kind: (_HELPERS_DIR / name).read_text(encoding="utf-8").strip()
        for kind, name in _GUIDE_SEED_FILES.items()
    }


def _variables(names: Sequence[str]) -> str:
    """Tên biến viết như trong mẫu: `{{a}}, {{b}}`."""
    return ", ".join("{{" + name + "}}" for name in names)


def _allowed_text(kind: str) -> str:
    allowed = GUIDE_VARIABLES[kind]
    return _variables(allowed) if allowed else "không có biến nào"


def check_guide_variables(kind: str, template: str) -> None:
    """Báo lỗi khi mẫu có biến không thuộc loại của nó hoặc thiếu biến bắt buộc."""
    title = _GUIDE_TITLES[kind]
    unknown = sorted(placeholders(template) - set(GUIDE_VARIABLES[kind]))
    if unknown:
        raise InvalidDrawerGuideError(
            f"{title} có biến lạ: {_variables(unknown)}. "
            f"Biến cho phép: {_allowed_text(kind)}")
    missing = [v for v in REQUIRED_GUIDE_VARIABLES[kind] if v not in placeholders(template)]
    if missing:
        raise InvalidDrawerGuideError(
            f"{title} phải có {_variables(missing)} để AI biết các giá trị hợp lệ")


def validate_guide_template(kind: str, raw: Any) -> str:
    """Mẫu mà Creator lưu: chuỗi không rỗng, tối đa `MAX_GUIDE_LENGTH` ký tự, đúng biến của loại."""
    if not isinstance(raw, str) or not raw.strip():
        raise InvalidDrawerGuideError("template_text phải là chuỗi không rỗng")
    if len(raw) > MAX_GUIDE_LENGTH:
        raise InvalidDrawerGuideError(f"template_text dài quá {MAX_GUIDE_LENGTH} ký tự")
    check_guide_variables(kind, raw)
    return raw


def materials_text(materials: Sequence[Material]) -> str:
    """`{{materials}}`: mỗi nhóm một dòng `<tên nhóm>: name (ai_description), …`.

    Nhóm theo thứ tự của `GROUPS`, trong nhóm theo thứ tự của `materials` (vị trí hiển thị); nhóm rỗng
    không in. Bảng rỗng hay vật liệu thuộc nhóm không có tên tiếng Việt là lỗi.
    """
    if not materials:
        raise DrawerGuideBuildError("Bảng vật liệu trống: không có tên vật liệu nào để đưa vào hướng dẫn")
    by_group: dict[str, list[str]] = {group: [] for group in GROUPS}
    for material in materials:
        group = material.profile.group
        if group not in by_group or group not in MATERIAL_GROUP_TITLES:
            raise DrawerGuideBuildError(
                f"Vật liệu \"{material.name}\" thuộc nhóm lạ \"{group}\"; nhóm hợp lệ: {', '.join(GROUPS)}")
        by_group[group].append(f"{material.name} ({material.profile.ai_description})")
    return "\n".join(
        f"{_LIST_INDENT}{MATERIAL_GROUP_TITLES[group]}: {', '.join(items)}"
        for group, items in by_group.items() if items)


def skeletons_text(skeletons: Mapping[str, Mapping[str, str | None]]) -> str:
    """`{{skeletons}}`: mỗi bộ xương một dòng, xương theo thứ tự trong file; gốc ghi "gốc", xương khác
    ghi "gắn vào <cha>". Bộ xương rỗng, không có đúng một gốc, hay có cha không thuộc bộ là lỗi."""
    if not isinstance(skeletons, Mapping) or not skeletons:
        raise DrawerGuideBuildError("Danh sách bộ xương trống hoặc sai dạng")
    lines = []
    for name, bones in skeletons.items():
        if not isinstance(bones, Mapping) or not bones:
            raise DrawerGuideBuildError(f"Bộ xương \"{name}\" không có xương nào")
        roots = [bone for bone, parent in bones.items() if parent is None]
        if len(roots) != 1:
            raise DrawerGuideBuildError(
                f"Bộ xương \"{name}\" phải có đúng một xương gốc, đang có {len(roots)}")
        parts = []
        for bone, parent in bones.items():
            if parent is not None and parent not in bones:
                raise DrawerGuideBuildError(
                    f"Xương \"{bone}\" của bộ xương \"{name}\" gắn vào \"{parent}\" không có trong bộ")
            parts.append(f"{bone} (gốc)" if parent is None else f"{bone} (gắn vào {parent})")
        lines.append(f"{_LIST_INDENT}{name}: {', '.join(parts)}")
    return "\n".join(lines)


def vocabulary_text(vocabulary: Mapping[str, Sequence[str]], variable: str) -> str:
    """Biến lấy từ một danh sách của `vocabulary.json`: các giá trị nối bằng `, `."""
    key = VOCABULARY_VARIABLES[variable]
    values = vocabulary.get(key)
    if not values:
        raise DrawerGuideBuildError(
            f"vocabulary.json không có danh sách {key} cho {_variables([variable])}")
    return ", ".join(values)


def assemble_guide(kind: str, template: str, values: Mapping[str, str]) -> str:
    """Mẫu hướng dẫn đã điền biến; biến lạ hay biến chưa có giá trị là lỗi, không để trống."""
    check_guide_variables(kind, template)
    missing = sorted(placeholders(template) - set(values))
    if missing:
        raise DrawerGuideBuildError(
            f"Chưa sinh được biến {_variables(missing)} của {_GUIDE_TITLES[kind].lower()}")
    return fill(template, dict(values)).strip()


def style_values(style: dict) -> dict[str, str]:
    """Giá trị các biến phong cách, lấy nguyên chữ của phong cách tham chiếu (trường trống thì rỗng)."""
    out = {"style_name": str(style.get("name") or ""), "style_summary": str(style.get("summary") or "")}
    for group in ("drawing", "layout"):
        fields = style.get(group) or {}
        keys = (
            ("medium", "shape", "outline", "fill", "shading", "light", "depth", "perspective", "texture")
            if group == "drawing" else ("structure", "layering", "persistent_elements"))
        for key in keys:
            out[f"{group}_{key}"] = str(fields.get(key) or "").strip()
    return out


def placeholders(template: str) -> set[str]:
    return set(_PLACEHOLDER_RE.findall(template))


def fill(template: str, values: dict[str, str]) -> str:
    """Thay mỗi `{{biến}}` của template bằng giá trị của nó; chữ khác (kể cả `{{color, ground}}` của
    code) giữ nguyên."""
    return _PLACEHOLDER_RE.sub(lambda m: values[m.group(1)], template)


@dataclass(frozen=True)
class SystemPrompt:
    role: str
    name: str
    template_text: str


def load_system_prompts(directory: Path) -> tuple[list[SystemPrompt], list[str]]:
    """Đọc prompt hệ thống từ `<directory>/<role>.txt`. Trả các prompt có file và các role chưa có file."""
    found: list[SystemPrompt] = []
    missing: list[str] = []
    for role, name in SYSTEM_PROMPT_NAMES.items():
        path = directory / f"{role}.txt"
        if path.is_file():
            found.append(SystemPrompt(role=role, name=name, template_text=path.read_text(encoding="utf-8")))
        else:
            missing.append(role)
    return found, missing
