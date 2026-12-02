"""Bản giả trong bộ nhớ của kho vật liệu, dùng chung cho test use case và test HTTP; không chạm database."""

from __future__ import annotations

from dataclasses import replace

from domain.material import (
    Material,
    MaterialNameTakenError,
    MaterialNotFoundError,
    MaterialProfile,
    MaterialUse,
    seeded_profile,
    system_materials,
)
from domain.vocabulary_rules import uses_material


class FakeMaterialRepo:
    """Giữ hàng trong một dict; `codes` là code của hình/tài sản mà `find_uses` dò, theo `(id, tên)`."""

    def __init__(self) -> None:
        self.rows: dict[str, Material] = {}
        self.codes: dict[tuple[str, str], str] = {}

    async def seed(self) -> None:
        for shipped in system_materials():
            current = self.rows.get(shipped.name)
            if current is None:
                self.rows[shipped.name] = shipped
            elif current.is_system:
                self.rows[shipped.name] = replace(
                    current, profile=seeded_profile(current.profile, current.system_profile, shipped.profile),
                    system_profile=shipped.profile)

    async def list_materials(self) -> list[Material]:
        return sorted(self.rows.values(), key=lambda m: (m.position, m.name))

    async def get_material(self, name: str) -> Material:
        if name not in self.rows:
            raise MaterialNotFoundError()
        return self.rows[name]

    async def create_material(self, name: str, profile: MaterialProfile, position: int | None) -> Material:
        if name in self.rows:
            raise MaterialNameTakenError()
        if position is None:
            position = max((m.position for m in self.rows.values()), default=-1) + 1
        self.rows[name] = Material(name=name, profile=profile, position=position)
        return self.rows[name]

    async def update_material(self, name: str, profile: MaterialProfile, position: int | None) -> Material:
        current = await self.get_material(name)
        self.rows[name] = replace(
            current, profile=profile, position=current.position if position is None else position)
        return self.rows[name]

    async def delete_material(self, name: str) -> None:
        self.rows.pop(name, None)

    async def find_uses(self, name: str) -> list[MaterialUse]:
        return [MaterialUse(id=i, name=n) for (i, n), code in self.codes.items()
                if uses_material(code, name)][:50]

    async def reset_material(self, name: str) -> Material:
        current = await self.get_material(name)
        if current.system_profile is None:
            raise MaterialNotFoundError()
        self.rows[name] = replace(current, profile=current.system_profile)
        return self.rows[name]
