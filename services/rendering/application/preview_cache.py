"""Bộ nhớ tạm kết quả kiểm + dựng xem trước một hình, khoá theo dấu nội dung của đầu vào.

Cùng đầu vào (kit, bộ vật liệu, tên, code, props và mọi tham số ảnh hưởng ảnh) thì ảnh dựng ra
giống nhau, nên lần gọi lặp lại trong thời hạn dùng lại kết quả thay vì kiểm và dựng lại.
"""

from __future__ import annotations

import hashlib
import json
import threading
import time
from collections import OrderedDict
from collections.abc import Callable
from typing import Generic, TypeVar

#: Số kết quả giữ tối đa; đầy thì bỏ kết quả dùng lâu nhất chưa tới.
MAX_ENTRIES = 64
#: Thời hạn sống của một kết quả, tính bằng giây (30 phút).
TTL_SECONDS = 1800

T = TypeVar("T")


def content_key(payload: dict) -> str:
    """Dấu nội dung (sha256 hex) của `payload`: JSON gọn, khoá sắp xếp, giữ nguyên ký tự Unicode.

    Tuple trong `payload` được ghi như list; `payload` chỉ gồm kiểu JSON và tuple.
    """
    text = json.dumps(payload, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


class ResultCache(Generic[T]):
    """Bộ nhớ tạm LRU có hạn sống, an toàn khi nhiều luồng dùng chung."""

    def __init__(
        self, max_entries: int = MAX_ENTRIES, ttl_seconds: float = TTL_SECONDS,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        """`clock` trả về giây tăng dần; tiêm đồng hồ giả để thử hạn sống."""
        self._max = max_entries
        self._ttl = ttl_seconds
        self._clock = clock
        self._entries: OrderedDict[str, tuple[float, T]] = OrderedDict()
        self._lock = threading.Lock()

    def get(self, key: str) -> T | None:
        """Kết quả đang giữ của `key`, hoặc None nếu chưa có hay đã quá hạn; trúng thì coi là vừa dùng."""
        with self._lock:
            entry = self._entries.get(key)
            if entry is None:
                return None
            if self._clock() - entry[0] >= self._ttl:
                del self._entries[key]
                return None
            self._entries.move_to_end(key)
            return entry[1]

    def put(self, key: str, value: T) -> None:
        """Giữ `value` dưới `key` từ lúc này; vượt số tối đa thì bỏ kết quả dùng lâu nhất chưa tới."""
        with self._lock:
            self._entries[key] = (self._clock(), value)
            self._entries.move_to_end(key)
            while len(self._entries) > self._max:
                self._entries.popitem(last=False)
