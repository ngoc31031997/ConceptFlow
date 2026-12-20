"""Hướng dẫn bộ vẽ: liệt kê, sửa, khôi phục bản gốc, và ghép đoạn `{{helpers}}` mỗi lần vẽ.

Luật và cách sinh từng biến ở `domain.drawer_prompts`. Biến được sinh lúc ghép từ nguồn duy nhất của
nó: bảng vật liệu (qua use case vật liệu), `skeletons.json` và `vocabulary.json` của gói Remotion. Hợp
đồng ở `docs/contracts/illustration-library-v1.md` (mục Hướng dẫn bộ vẽ).
"""

from __future__ import annotations

from collections.abc import Callable
from pathlib import Path
from typing import Any, Protocol

from domain import drawer_prompts as dp
from domain.drawer_prompts import DrawerGuide, DrawerGuideBuildError, InvalidDrawerGuideError
from domain.illustration import IllustrationKind
from domain.kits import load_person_body, load_skeletons, load_vocabulary
from domain.material import Material


class DrawerGuideRepoPort(Protocol):
    async def list_guides(self) -> list[DrawerGuide]: ...

    async def get_guide(self, kind: str) -> DrawerGuide: ...

    async def set_template(self, kind: str, template_text: str) -> DrawerGuide: ...

    async def reset_guide(self, kind: str) -> DrawerGuide: ...


class MaterialListPort(Protocol):
    async def list(self) -> list[Material]: ...


class DrawerGuides:
    """Use case của hướng dẫn bộ vẽ; lỗi là các `DrawerGuideError` của domain."""

    def __init__(self, repo: DrawerGuideRepoPort, materials: MaterialListPort, remotion_dir: Path) -> None:
        self._repo = repo
        self._materials = materials
        self._remotion_dir = remotion_dir

    async def list(self) -> list[DrawerGuide]:
        return await self._repo.list_guides()

    async def update(self, kind: str, raw: Any) -> DrawerGuide:
        """Lưu mẫu mới của `kind` sau khi qua luật của loại đó (biến cho phép, biến bắt buộc, độ dài)."""
        dp.validate_guide_kind(kind)
        if not isinstance(raw, dict):
            raise InvalidDrawerGuideError("Thân yêu cầu phải là một đối tượng JSON")
        template = dp.validate_guide_template(kind, raw.get("template_text"))
        return await self._repo.set_template(kind, template)

    async def reset(self, kind: str) -> DrawerGuide:
        return await self._repo.reset_guide(dp.validate_guide_kind(kind))

    async def helpers(self, kind: IllustrationKind) -> str:
        """Đoạn `{{helpers}}` cho bộ vẽ của `kind`: mẫu Creator đang dùng, mọi biến đã điền.

        Chỉ sinh biến mà mẫu dùng. Biến không sinh được thì báo `DrawerGuideBuildError`, không thay bằng
        danh sách cũ hay chữ trống.
        """
        guide = await self._repo.get_guide(dp.guide_kind_for(kind))
        used = dp.placeholders(guide.template_text)
        values: dict[str, str] = {}
        for variable in sorted(used & set(dp.GUIDE_VARIABLES[guide.kind])):
            if variable == "materials":
                values[variable] = dp.materials_text(await self._materials.list())
            elif variable == "skeletons":
                values[variable] = dp.skeletons_text(self._read(load_skeletons, "skeletons.json"))
            elif variable == "person_body":
                values[variable] = dp.person_body_text(self._read(load_person_body, "person-body.json"))
            else:
                vocabulary = self._read(load_vocabulary, "vocabulary.json")
                values[variable] = dp.vocabulary_text(vocabulary, variable)
        return dp.assemble_guide(guide.kind, guide.template_text, values)

    def _read(self, loader: Callable[[Path], Any], file_name: str) -> Any:
        try:
            return loader(self._remotion_dir)
        except (OSError, ValueError) as exc:
            raise DrawerGuideBuildError(f"Không đọc được {file_name} của gói Remotion: {exc}") from exc
