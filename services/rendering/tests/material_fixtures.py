"""Bộ vật liệu hệ thống dưới dạng input prop `materials`, cho test cần một bộ hợp lệ.

`tests/fixtures/materials.json` là bản ghi ra đĩa của chính bộ này, cho kit test của Node đọc; nó được
sinh ra từ `domain.material`, không chép tay. Sinh lại sau khi đổi bộ hệ thống:

    python -m tests.material_fixtures      (từ services/rendering)
"""

from __future__ import annotations

import copy
import json
from pathlib import Path

from adapters.rendering.material_table import materials_prop
from domain.material import system_materials

MATERIALS_FIXTURE = Path(__file__).parent / "fixtures" / "materials.json"


def system_materials_prop() -> list[dict]:
    """Input prop `materials` của bộ vật liệu hệ thống, mới mỗi lần gọi (sửa thoải mái)."""
    return materials_prop(system_materials())


def materials_fixture_text() -> str:
    """Nội dung đúng của `tests/fixtures/materials.json`."""
    return json.dumps(system_materials_prop(), ensure_ascii=False, indent=2) + "\n"


class StaticMaterialTable:
    """Bộ vật liệu cố định cho bộ dựng trong test; `current()` trả bản sao để test không sửa nhầm."""

    def __init__(self, materials: list[dict] | None = None) -> None:
        self.materials = system_materials_prop() if materials is None else materials

    def current(self) -> list[dict]:
        return copy.deepcopy(self.materials)


if __name__ == "__main__":
    MATERIALS_FIXTURE.write_text(materials_fixture_text(), encoding="utf-8")
