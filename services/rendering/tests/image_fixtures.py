"""Ảnh PNG có kênh alpha sinh bằng code, dùng cho test phép đo nền riêng của tài sản."""

from __future__ import annotations

import io
from collections.abc import Callable

from PIL import Image


def transparent_png(width: int, height: int, opaque_at: Callable[[int, int], bool]) -> bytes:
    """PNG RGBA `width` x `height` trên nền trong suốt; điểm ảnh `(x, y)` đục (đỏ) khi `opaque_at(x, y)`."""
    image = Image.new("RGBA", (width, height), (0, 0, 0, 0))
    pixels = image.load()
    for y in range(height):
        for x in range(width):
            if opaque_at(x, y):
                pixels[x, y] = (200, 30, 30, 255)
    out = io.BytesIO()
    image.save(out, format="PNG")
    return out.getvalue()
