"""PostgreSQL cho bảng `materials` của rendering-db, và dò code dùng một vật liệu.

Hồ sơ nằm trong các cột thường; `system_profile` (jsonb) giữ hồ sơ gốc của vật liệu hệ thống.
"""

from __future__ import annotations

import json

import asyncpg

from domain.illustration import format_time
from domain.material import (
    Material,
    MaterialNameTakenError,
    MaterialNotFoundError,
    MaterialProfile,
    MaterialUse,
    profile_from_json,
    seeded_profile,
    system_materials,
)
from domain.vocabulary_rules import uses_material

COLUMNS = """name, label, "group", ai_description, specular_channel, specular_scale, texture_channel,
    texture_scale, grain_frequency, thin, emissive, softness, position, is_system, system_profile, created_at,
    updated_at"""

#: Số nơi dùng tối đa mà lỗi xoá liệt kê.
MAX_USES_LISTED = 50


def _to_material(row: asyncpg.Record) -> Material:
    (name, label, group, ai_description, specular_channel, specular_scale, texture_channel, texture_scale,
     grain_frequency, thin, emissive, softness, position, is_system, system_profile, created,
     updated) = tuple(row)
    stored = json.loads(system_profile) if isinstance(system_profile, str) else system_profile
    return Material(
        name=name,
        profile=MaterialProfile(
            label=label, group=group, ai_description=ai_description, specular_channel=specular_channel,
            specular_scale=specular_scale, texture_channel=texture_channel, texture_scale=texture_scale,
            grain_frequency=grain_frequency, thin=thin, emissive=emissive, softness=softness),
        position=position, is_system=is_system,
        system_profile=profile_from_json(stored) if stored else None,
        created_at=format_time(created), updated_at=format_time(updated))


def _profile_json(profile: MaterialProfile) -> str:
    return json.dumps(profile.to_json(), ensure_ascii=False)


def _profile_args(p: MaterialProfile) -> tuple:
    return (p.label, p.group, p.ai_description, p.specular_channel, p.specular_scale, p.texture_channel,
            p.texture_scale, p.grain_frequency, p.thin, p.emissive, p.softness)


#: Đặt các cột hồ sơ từ $2..$12 (thứ tự của `_profile_args`).
_SET_PROFILE = """label = $2, "group" = $3, ai_description = $4, specular_channel = $5, specular_scale = $6,
    texture_channel = $7, texture_scale = $8, grain_frequency = $9, thin = $10, emissive = $11,
    softness = $12"""


class MaterialRepository:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self._pool = pool

    async def seed(self) -> None:
        """Nạp bộ vật liệu hệ thống mỗi lần khởi động, trong một giao dịch.

        Thêm hàng còn thiếu; với hàng hệ thống đã có, làm mới `system_profile` và chỉ đổi hồ sơ khi Creator
        chưa sửa nó (`seeded_profile`). Vật liệu của Creator trùng tên một vật liệu hệ thống được giữ nguyên.
        """
        async with self._pool.acquire() as conn, conn.transaction():
            for shipped in system_materials():
                row = await conn.fetchrow(
                    f"SELECT {COLUMNS} FROM materials WHERE name = $1 FOR UPDATE", shipped.name)
                if row is None:
                    await conn.execute(
                        """
                        INSERT INTO materials (name, label, "group", ai_description, specular_channel,
                            specular_scale, texture_channel, texture_scale, grain_frequency, thin, emissive,
                            softness, position, is_system, system_profile)
                        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, true, $14::jsonb)
                        """, shipped.name, *_profile_args(shipped.profile), shipped.position,
                        _profile_json(shipped.profile))
                    continue
                current = _to_material(row)
                if not current.is_system:
                    continue
                profile = seeded_profile(current.profile, current.system_profile, shipped.profile)
                if profile == current.profile and current.system_profile == shipped.profile:
                    continue
                await conn.execute(
                    f"""
                    UPDATE materials SET {_SET_PROFILE}, system_profile = $13::jsonb, updated_at = now()
                    WHERE name = $1
                    """, shipped.name, *_profile_args(profile), _profile_json(shipped.profile))

    async def list_materials(self) -> list[Material]:
        rows = await self._pool.fetch(f"SELECT {COLUMNS} FROM materials ORDER BY position, name")
        return [_to_material(r) for r in rows]

    async def get_material(self, name: str) -> Material:
        row = await self._pool.fetchrow(f"SELECT {COLUMNS} FROM materials WHERE name = $1", name)
        if row is None:
            raise MaterialNotFoundError()
        return _to_material(row)

    async def create_material(self, name: str, profile: MaterialProfile, position: int | None) -> Material:
        """Thêm vật liệu của Creator; `position` bỏ trống thì lấy lớn nhất + 1."""
        try:
            row = await self._pool.fetchrow(
                f"""
                INSERT INTO materials (name, label, "group", ai_description, specular_channel, specular_scale,
                    texture_channel, texture_scale, grain_frequency, thin, emissive, softness, position,
                    is_system)
                VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
                    COALESCE($13::int, (SELECT COALESCE(MAX(position), -1) + 1 FROM materials)), false)
                RETURNING {COLUMNS}
                """, name, *_profile_args(profile), position)
        except asyncpg.UniqueViolationError as exc:
            raise MaterialNameTakenError() from exc
        return _to_material(row)

    async def update_material(self, name: str, profile: MaterialProfile, position: int | None) -> Material:
        """Thay cả hồ sơ; `position` bỏ trống thì giữ vị trí cũ."""
        row = await self._pool.fetchrow(
            f"""
            UPDATE materials SET {_SET_PROFILE}, position = COALESCE($13::int, position), updated_at = now()
            WHERE name = $1
            RETURNING {COLUMNS}
            """, name, *_profile_args(profile), position)
        if row is None:
            raise MaterialNotFoundError()
        return _to_material(row)

    async def delete_material(self, name: str) -> None:
        await self._pool.execute("DELETE FROM materials WHERE name = $1", name)

    async def find_uses(self, name: str) -> list[MaterialUse]:
        """Hình và tài sản có prop `material` nhận chữ `name`, tối đa 50 nơi.

        SQL chỉ lọc thô các hàng có `code` chứa `name`; giữ lại hàng mà bộ đọc prop của luật giá trị
        (domain.vocabulary_rules.uses_material) thấy `material="name"`, `material='name'`,
        `material={'name'}` hay `name` ở một nhánh ba ngôi. `name` đã qua luật tên (chỉ a-z), nên không có
        ký tự đặc biệt nào của LIKE.
        """
        rows = await self._pool.fetch(
            """
            SELECT id, COALESCE(NULLIF(title, ''), name), code FROM illustrations
            WHERE code LIKE $1
            UNION ALL
            SELECT asset_id, name, code FROM project_assets
            WHERE code LIKE $1
            """, f"%{name}%")
        uses = [MaterialUse(id=r[0], name=r[1]) for r in rows if uses_material(r[2], name)]
        return uses[:MAX_USES_LISTED]

    async def reset_material(self, name: str) -> Material:
        """Đặt hồ sơ về `system_profile`, giữ vị trí; hàng không có hồ sơ gốc thì không đổi.

        Hồ sơ gốc lưu trước khi có `softness` không mang trường này: nó là 0, như `profile_from_json`.
        """
        row = await self._pool.fetchrow(
            f"""
            UPDATE materials SET
                label = system_profile->>'label', "group" = system_profile->>'group',
                ai_description = system_profile->>'ai_description',
                specular_channel = system_profile->>'specular_channel',
                specular_scale = (system_profile->>'specular_scale')::double precision,
                texture_channel = system_profile->>'texture_channel',
                texture_scale = (system_profile->>'texture_scale')::double precision,
                grain_frequency = (system_profile->>'grain_frequency')::double precision,
                thin = (system_profile->>'thin')::boolean, emissive = (system_profile->>'emissive')::boolean,
                softness = COALESCE((system_profile->>'softness')::double precision, 0),
                updated_at = now()
            WHERE name = $1 AND system_profile IS NOT NULL
            RETURNING {COLUMNS}
            """, name)
        if row is None:
            raise MaterialNotFoundError()
        return _to_material(row)
