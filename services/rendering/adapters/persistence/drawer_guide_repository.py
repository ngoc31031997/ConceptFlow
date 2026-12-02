"""PostgreSQL cho bảng `drawer_guides` của rendering-db: hướng dẫn bộ vẽ hình và nền."""

from __future__ import annotations

import asyncpg

from domain.drawer_prompts import GUIDE_KINDS, DrawerGuide, DrawerGuideNotFoundError, system_guide_texts
from domain.illustration import format_time

COLUMNS = "kind, template_text, system_text, updated_at"


def _to_guide(row: asyncpg.Record) -> DrawerGuide:
    kind, template_text, system_text, updated = tuple(row)
    return DrawerGuide(
        kind=kind, template_text=template_text, system_text=system_text, updated_at=format_time(updated))


class DrawerGuideRepository:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self._pool = pool

    async def seed(self) -> None:
        """Nạp bản gốc mỗi lần khởi động, trong một giao dịch.

        Hàng thiếu thì thêm với `template_text` = bản gốc. Hàng đã có làm mới `system_text`; `template_text`
        của nó theo bản gốc mới khi Creator chưa sửa (bằng `system_text` cũ), còn mẫu Creator đã sửa giữ
        nguyên.
        """
        async with self._pool.acquire() as conn, conn.transaction():
            for kind, text in system_guide_texts().items():
                await conn.execute(
                    """
                    INSERT INTO drawer_guides (kind, template_text, system_text) VALUES ($1, $2, $2)
                    ON CONFLICT (kind) DO UPDATE SET
                        template_text = CASE WHEN drawer_guides.template_text = drawer_guides.system_text
                            THEN EXCLUDED.system_text ELSE drawer_guides.template_text END,
                        system_text = EXCLUDED.system_text, updated_at = now()
                    WHERE drawer_guides.system_text <> EXCLUDED.system_text
                    """, kind, text)

    async def list_guides(self) -> list[DrawerGuide]:
        """Các hướng dẫn theo thứ tự của `GUIDE_KINDS`."""
        rows = await self._pool.fetch(f"SELECT {COLUMNS} FROM drawer_guides")
        by_kind = {r["kind"]: _to_guide(r) for r in rows}
        return [by_kind[kind] for kind in GUIDE_KINDS if kind in by_kind]

    async def get_guide(self, kind: str) -> DrawerGuide:
        row = await self._pool.fetchrow(f"SELECT {COLUMNS} FROM drawer_guides WHERE kind = $1", kind)
        if row is None:
            raise DrawerGuideNotFoundError(kind)
        return _to_guide(row)

    async def set_template(self, kind: str, template_text: str) -> DrawerGuide:
        row = await self._pool.fetchrow(
            f"""
            UPDATE drawer_guides SET template_text = $2, updated_at = now() WHERE kind = $1
            RETURNING {COLUMNS}
            """, kind, template_text)
        if row is None:
            raise DrawerGuideNotFoundError(kind)
        return _to_guide(row)

    async def reset_guide(self, kind: str) -> DrawerGuide:
        """Đặt `template_text` về `system_text`."""
        row = await self._pool.fetchrow(
            f"""
            UPDATE drawer_guides SET template_text = system_text, updated_at = now() WHERE kind = $1
            RETURNING {COLUMNS}
            """, kind)
        if row is None:
            raise DrawerGuideNotFoundError(kind)
        return _to_guide(row)
