"""Kho hướng dẫn bộ vẽ trên PostgreSQL thật.

Chạy khi có `TEST_DATABASE_URL` trỏ tới một database trống dành riêng cho test (vd một container
postgres tạm); không có thì bị bỏ qua.
"""

from __future__ import annotations

import os

import asyncpg
import pytest

from adapters.persistence.drawer_guide_repository import DrawerGuideRepository
from domain.drawer_prompts import DrawerGuideNotFoundError, system_guide_texts

DATABASE_URL = os.environ.get("TEST_DATABASE_URL", "")
pytestmark = pytest.mark.skipif(not DATABASE_URL, reason="TEST_DATABASE_URL không đặt")


@pytest.fixture
async def pool():
    from adapters.persistence.db import SCHEMA  # đọc DATABASE_URL lúc import, nên chỉ nạp khi thật sự chạy

    pool = await asyncpg.create_pool(DATABASE_URL)
    async with pool.acquire() as conn:
        await conn.execute("DROP TABLE IF EXISTS drawer_guides")
        await conn.execute(SCHEMA)
    yield pool
    async with pool.acquire() as conn:
        await conn.execute("DROP TABLE IF EXISTS drawer_guides")
    await pool.close()


async def test_seed_inserts_both_guides_with_the_system_text(pool):
    repo = DrawerGuideRepository(pool)
    await repo.seed()
    guides = await repo.list_guides()
    texts = system_guide_texts()
    assert [g.kind for g in guides] == ["figure", "backdrop"]
    assert all(g.template_text == g.system_text == texts[g.kind] and g.is_default for g in guides)


async def test_a_restart_keeps_the_creators_edit_and_refreshes_the_system_text(pool):
    repo = DrawerGuideRepository(pool)
    await repo.seed()
    await repo.set_template("figure", "Vật liệu:\n{{materials}}")
    async with pool.acquire() as conn:
        # Bản gốc của một bản phát hành trước: lần nạp sau phải ghi đè bằng bản đang phát hành.
        await conn.execute("UPDATE drawer_guides SET system_text = 'cũ'")
        await conn.execute("DELETE FROM drawer_guides WHERE kind = 'backdrop'")
    await repo.seed()
    figure = await repo.get_guide("figure")
    assert figure.template_text == "Vật liệu:\n{{materials}}"
    assert figure.system_text == system_guide_texts()["figure"]
    assert (await repo.get_guide("backdrop")).is_default
    reset = await repo.reset_guide("figure")
    assert reset.is_default and reset.template_text == system_guide_texts()["figure"]


async def test_a_restart_gives_a_never_edited_guide_the_new_system_text(pool):
    repo = DrawerGuideRepository(pool)
    await repo.seed()
    await repo.set_template("backdrop", "Nền của Creator")
    async with pool.acquire() as conn:
        # Cả hai hàng nạp từ một bản gốc cũ; figure chưa sửa (mẫu bằng bản gốc cũ), backdrop đã sửa.
        await conn.execute("UPDATE drawer_guides SET system_text = 'cũ'")
        await conn.execute("UPDATE drawer_guides SET template_text = 'cũ' WHERE kind = 'figure'")
    await repo.seed()
    texts = system_guide_texts()
    figure = await repo.get_guide("figure")
    assert figure.template_text == figure.system_text == texts["figure"] and figure.is_default
    backdrop = await repo.get_guide("backdrop")
    assert backdrop.template_text == "Nền của Creator" and backdrop.system_text == texts["backdrop"]


async def test_unknown_kinds_are_not_found(pool):
    repo = DrawerGuideRepository(pool)
    await repo.seed()
    with pytest.raises(DrawerGuideNotFoundError):
        await repo.get_guide("poster")
    with pytest.raises(DrawerGuideNotFoundError):
        await repo.set_template("poster", "x")
    with pytest.raises(DrawerGuideNotFoundError):
        await repo.reset_guide("poster")
