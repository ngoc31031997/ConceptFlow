"""Quản lý bộ vật liệu: liệt kê, thêm, sửa, xoá, khôi phục mặc định.

Luật kiểm tra ở `domain.material`; cổng lưu trữ là `MaterialRepoPort`. Hợp đồng ở
`docs/contracts/illustration-library-v1.md` (mục Vật liệu).
"""

from __future__ import annotations

from typing import Any, Protocol

from domain.material import (
    InvalidMaterialError,
    Material,
    MaterialInUseError,
    MaterialProfile,
    MaterialUse,
    NotSystemMaterialError,
    SystemMaterialError,
    parse_position,
    parse_profile,
    validate_name,
)


class MaterialRepoPort(Protocol):
    async def list_materials(self) -> list[Material]: ...

    async def get_material(self, name: str) -> Material: ...

    async def create_material(
        self, name: str, profile: MaterialProfile, position: int | None) -> Material: ...

    async def update_material(
        self, name: str, profile: MaterialProfile, position: int | None) -> Material: ...

    async def delete_material(self, name: str) -> None: ...

    async def find_uses(self, name: str) -> list[MaterialUse]: ...

    async def reset_material(self, name: str) -> Material: ...


def _object(raw: Any) -> dict:
    if not isinstance(raw, dict):
        raise InvalidMaterialError("Thân yêu cầu phải là một đối tượng JSON")
    return raw


class Materials:
    """Use case của trang Cài đặt · Vật liệu; lỗi là các `MaterialError` của domain."""

    def __init__(self, repo: MaterialRepoPort) -> None:
        self._repo = repo

    async def list(self) -> list[Material]:
        """Mọi vật liệu, theo `position` rồi `name`."""
        return await self._repo.list_materials()

    async def create(self, raw: Any) -> Material:
        """Thêm vật liệu của Creator; `is_system` và các trường server tính trong thân bị bỏ."""
        body = _object(raw)
        name = validate_name(body.get("name"))
        return await self._repo.create_material(name, parse_profile(body), parse_position(body))

    async def update(self, name: str, raw: Any) -> Material:
        """Thay cả hồ sơ của `name`; tên trong thân, nếu có, phải bằng tên trên đường dẫn."""
        body = _object(raw)
        if "name" in body and body["name"] != name:
            raise InvalidMaterialError(
                "Không đổi được tên vật liệu: tên trong thân phải bằng tên trên đường dẫn")
        return await self._repo.update_material(name, parse_profile(body), parse_position(body))

    async def delete(self, name: str) -> None:
        """Xoá vật liệu của Creator khi không còn code nào dùng nó."""
        material = await self._repo.get_material(name)
        if material.is_system:
            raise SystemMaterialError()
        used_by = await self._repo.find_uses(name)
        if used_by:
            raise MaterialInUseError(used_by)
        await self._repo.delete_material(name)

    async def reset(self, name: str) -> Material:
        """Đặt hồ sơ của vật liệu hệ thống về hồ sơ gốc, giữ vị trí."""
        material = await self._repo.get_material(name)
        if not material.is_system:
            raise NotSystemMaterialError()
        return await self._repo.reset_material(name)
