"""Bộ vật liệu cho input prop `materials` của mọi lượt dựng Remotion, đọc từ bảng `materials`.

Bộ dựng chạy trong luồng làm việc (`asyncio.to_thread`), còn pool asyncpg thuộc event loop chính, nên
`DatabaseMaterialTable.current()` gửi lượt đọc sang event loop và chờ kết quả. Bảng nhỏ, đọc lại mỗi
lượt dựng, nên sửa ở Cài đặt · Vật liệu có hiệu lực ngay ở lượt dựng sau, không cần khởi động lại.
See ADR-0056.
"""

from __future__ import annotations

import asyncio
from collections.abc import Iterable
from typing import Protocol

from domain.material import Material

#: Thời gian tối đa chờ database trả bộ vật liệu cho một lượt dựng.
READ_TIMEOUT_SECONDS = 15.0


class MaterialTableError(RuntimeError):
    """Không đọc được bộ vật liệu, nên lượt dựng không chạy (không bao giờ vẽ với bộ đoán)."""


class MaterialLister(Protocol):
    async def list_materials(self) -> list[Material]: ...


def materials_prop(materials: Iterable[Material]) -> list[dict]:
    """Input prop `materials`: mỗi vật liệu là `Material` của hợp đồng, bỏ `ai_description`."""
    prop = []
    for material in materials:
        entry = material.to_json()
        del entry["ai_description"]
        prop.append(entry)
    return prop


class DatabaseMaterialTable:
    """Đọc bảng `materials` qua kho của nó trên event loop `loop`, cho một luồng làm việc."""

    def __init__(
        self, repo: MaterialLister, loop: asyncio.AbstractEventLoop,
        timeout_seconds: float = READ_TIMEOUT_SECONDS,
    ) -> None:
        self._repo = repo
        self._loop = loop
        self._timeout = timeout_seconds

    def current(self) -> list[dict]:
        """Bộ vật liệu hiện tại; ném `MaterialTableError` khi database không trả lời hay bảng rỗng."""
        try:
            asyncio.get_running_loop()
        except RuntimeError:
            pass
        else:
            # Chờ event loop từ chính luồng của nó thì treo mãi.
            raise MaterialTableError("đọc bộ vật liệu phải chạy trong luồng làm việc, không phải event loop")
        future = asyncio.run_coroutine_threadsafe(self._repo.list_materials(), self._loop)
        try:
            materials = future.result(timeout=self._timeout)
        except TimeoutError as exc:
            future.cancel()
            raise MaterialTableError(f"đọc bộ vật liệu quá {self._timeout:g}s") from exc
        except Exception as exc:
            raise MaterialTableError(f"không đọc được bộ vật liệu: {exc}") from exc
        if not materials:
            raise MaterialTableError("bộ vật liệu rỗng: bảng materials chưa được nạp")
        return materials_prop(materials)
