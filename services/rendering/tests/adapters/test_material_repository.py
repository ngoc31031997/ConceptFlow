"""Kho vật liệu trên PostgreSQL thật.

Chạy khi có `TEST_DATABASE_URL` trỏ tới một database trống dành riêng cho test (vd một container
postgres tạm); không có thì bị bỏ qua, vì phần còn lại của bộ test không cần database.
"""

from __future__ import annotations

import os
from dataclasses import replace

import asyncpg
import pytest

from adapters.persistence.material_repository import MaterialRepository
from domain.material import (
    MaterialNameTakenError,
    MaterialNotFoundError,
    MaterialProfile,
    system_materials,
)

DATABASE_URL = os.environ.get("TEST_DATABASE_URL", "")
pytestmark = pytest.mark.skipif(not DATABASE_URL, reason="TEST_DATABASE_URL không đặt")

TABLES = "materials, project_assets, illustrations, illustration_folders"
VELVET = MaterialProfile(
    label="Nhung", group="material", ai_description="vải nhung", texture_channel="fabric", texture_scale=0.8,
    grain_frequency=1.1)


@pytest.fixture
async def pool():
    from adapters.persistence.db import SCHEMA  # đọc DATABASE_URL lúc import, nên chỉ nạp khi thật sự chạy

    pool = await asyncpg.create_pool(DATABASE_URL)
    async with pool.acquire() as conn:
        await conn.execute(f"DROP TABLE IF EXISTS {TABLES} CASCADE")
        await conn.execute(SCHEMA)
    yield pool
    async with pool.acquire() as conn:
        await conn.execute(f"DROP TABLE IF EXISTS {TABLES} CASCADE")
    await pool.close()


async def test_seed_on_an_empty_table_inserts_the_32_system_materials(pool):
    repo = MaterialRepository(pool)
    await repo.seed()
    rows = await repo.list_materials()
    shipped = system_materials()
    assert [(m.name, m.profile, m.position) for m in rows] == [
        (m.name, m.profile, m.position) for m in shipped]
    assert all(m.is_system and m.system_profile == m.profile and not m.is_modified for m in rows)


async def test_a_restart_keeps_the_creator_edit_and_refreshes_the_system_profile(pool):
    repo = MaterialRepository(pool)
    await repo.seed()
    shipped = {m.name: m for m in system_materials()}
    edited = replace(shipped["paper"].profile, label="Giấy báo")
    await repo.update_material("paper", edited, 40)
    async with pool.acquire() as conn:
        # Hồ sơ gốc cũ của một bản trước: lần nạp sau phải ghi đè nó bằng hồ sơ gốc đang phát hành.
        await conn.execute(
            "UPDATE materials SET system_profile = jsonb_set(system_profile, '{texture_scale}', '0.1') "
            "WHERE name IN ('paper', 'cardboard')")
        await conn.execute("UPDATE materials SET texture_scale = 0.1 WHERE name = 'cardboard'")
        await conn.execute("DELETE FROM materials WHERE name = 'fire'")
    await repo.seed()
    rows = {m.name: m for m in await repo.list_materials()}
    assert len(rows) == 32
    assert rows["paper"].profile == edited and rows["paper"].position == 40 and rows["paper"].is_modified
    assert rows["paper"].system_profile == shipped["paper"].profile
    assert rows["cardboard"].profile == shipped["cardboard"].profile, "an unedited row follows the new values"
    assert rows["fire"].profile == shipped["fire"].profile


async def test_a_table_from_before_softness_gains_the_column_and_unedited_rows_follow_the_seed(pool):
    from adapters.persistence.db import SCHEMA

    repo = MaterialRepository(pool)
    await repo.seed()
    async with pool.acquire() as conn:
        # Bảng và hồ sơ gốc như trước khi có softness: không có cột, jsonb không có khoá.
        await conn.execute("ALTER TABLE materials DROP COLUMN softness")
        await conn.execute("UPDATE materials SET system_profile = system_profile - 'softness'")
        await conn.execute("UPDATE materials SET label = 'Tuyết của tôi' WHERE name = 'snow'")
        await conn.execute(SCHEMA)
    await repo.seed()
    shipped = {m.name: m for m in system_materials()}
    rows = {m.name: m for m in await repo.list_materials()}
    assert rows["smoke"].profile == shipped["smoke"].profile and rows["smoke"].profile.softness > 0
    assert not rows["smoke"].is_modified
    assert rows["snow"].profile.label == "Tuyết của tôi" and rows["snow"].profile.softness == 0
    assert all(rows[n].profile == shipped[n].profile for n in shipped if n != "snow")


async def test_softness_is_stored_updated_and_reset(pool):
    repo = MaterialRepository(pool)
    await repo.seed()
    created = await repo.create_material("haze", replace(VELVET, softness=0.4), None)
    assert created.profile.softness == 0.4
    smoke = await repo.get_material("smoke")
    edited = await repo.update_material("smoke", replace(smoke.profile, softness=0.1), None)
    assert edited.profile.softness == 0.1 and edited.is_modified
    async with pool.acquire() as conn:
        await conn.execute(
            "UPDATE materials SET system_profile = system_profile - 'softness' WHERE name = 'matte'")
    await repo.update_material("matte", replace(VELVET, softness=0.9), None)
    assert (await repo.reset_material("smoke")).profile == smoke.profile
    assert (await repo.reset_material("matte")).profile.softness == 0


async def test_create_update_reset_and_delete(pool):
    repo = MaterialRepository(pool)
    await repo.seed()
    created = await repo.create_material("velvet", VELVET, None)
    assert (created.position, created.is_system, created.system_profile) == (32, False, None)
    with pytest.raises(MaterialNameTakenError):
        await repo.create_material("velvet", VELVET, 1)
    moved = await repo.update_material("velvet", replace(VELVET, thin=True), None)
    assert moved.profile.thin and moved.position == 32
    with pytest.raises(MaterialNotFoundError):
        await repo.update_material("nothing", VELVET, None)
    await repo.update_material("crystal", VELVET, 50)
    reset = await repo.reset_material("crystal")
    assert reset.profile == {m.name: m for m in system_materials()}["crystal"].profile
    assert reset.position == 50 and not reset.is_modified
    with pytest.raises(MaterialNotFoundError):
        await repo.reset_material("velvet")
    await repo.delete_material("velvet")
    with pytest.raises(MaterialNotFoundError):
        await repo.get_material("velvet")


async def test_find_uses_matches_the_literal_in_illustrations_and_project_assets(pool):
    repo = MaterialRepository(pool)
    async with pool.acquire() as conn:
        await conn.execute("INSERT INTO illustration_folders (id, name) VALUES ('f', 'F')")
        await conn.execute(
            "INSERT INTO illustrations (id, name, title, folder_id, code) VALUES "
            "('i1', 'Curtain', 'Rèm cửa', 'f', '<Shape material=\"velvet\" />'), "
            "('i2', 'Sofa', '', 'f', '<Shape material=''velvet'' />'), "
            "('i3', 'Other', 'Khác', 'f', '<Shape material=\"velvets\" /> velvet'), "
            "('i4', 'Lamp', 'Đèn', 'f', '<Shape material={on ? ''velvet'' : ''glass''} />'), "
            "('i5', 'Bag', '', 'f', '<Shape material={''velvet''} />'), "
            "('i6', 'Box', '', 'f', '<Shape material={velvet} />')")
        await conn.execute(
            "INSERT INTO project_assets (project_id, asset_id, concept_id, name, code) VALUES "
            "('p', 'RAM-1', 'c', 'Rèm', '<Shape material=\"velvet\" />')")
    uses = await repo.find_uses("velvet")
    assert sorted((u.id, u.name) for u in uses) == [
        ("RAM-1", "Rèm"), ("i1", "Rèm cửa"), ("i2", "Sofa"), ("i4", "Đèn"), ("i5", "Bag")]
