"""Phép đo tài sản tự vẽ nền riêng trên ảnh PNG nền trong suốt."""

from __future__ import annotations

import io

import pytest
from PIL import Image

from domain.asset_background import measure_own_background
from tests.image_fixtures import transparent_png

SIZE = 400
MARGIN = 40


def _rounded_rect(radius: int):
    """Điểm ảnh của hình chữ nhật đặc cách mép MARGIN, bo góc bán kính `radius`."""
    lo, hi = MARGIN, SIZE - MARGIN - 1

    def opaque(x: int, y: int) -> bool:
        if not (lo <= x <= hi and lo <= y <= hi):
            return False
        cx = min(max(x, lo + radius), hi - radius)
        cy = min(max(y, lo + radius), hi - radius)
        return (x - cx) ** 2 + (y - cy) ** 2 <= radius**2

    return opaque


def _rounded_card(x0: int, y0: int, x1: int, y1: int, radius: int):
    """Điểm ảnh của một thẻ đặc bo góc bán kính `radius` trong hộp `[x0, x1] x [y0, y1]`."""

    def opaque(x: int, y: int) -> bool:
        if not (x0 <= x <= x1 and y0 <= y <= y1):
            return False
        cx = min(max(x, x0 + radius), x1 - radius)
        cy = min(max(y, y0 + radius), y1 - radius)
        return (x - cx) ** 2 + (y - cy) ** 2 <= radius**2

    return opaque


def test_solid_panel_with_small_rounded_corners_has_its_own_background():
    measure = measure_own_background(transparent_png(SIZE, SIZE, _rounded_rect(radius=6)))
    assert measure.own_background is True, f"a filled panel must be flagged, got {measure}"
    assert measure.coverage > 0.99


def test_solid_circle_has_no_own_background_because_it_covers_little_of_its_box():
    centre, radius = SIZE / 2, SIZE / 2 - MARGIN
    png = transparent_png(SIZE, SIZE, lambda x, y: (x - centre) ** 2 + (y - centre) ** 2 <= radius**2)
    measure = measure_own_background(png)
    assert measure.own_background is False, f"a filled circle must not be flagged, got {measure}"
    assert 0.7 < measure.coverage < 0.85


def test_two_large_radius_cards_side_by_side_have_their_own_background():
    left, right = _rounded_card(40, 40, 195, 360, 50), _rounded_card(205, 40, 360, 360, 50)
    measure = measure_own_background(transparent_png(SIZE, SIZE, lambda x, y: left(x, y) or right(x, y)))
    assert measure.own_background is True, f"two cards covering the box must be flagged, got {measure}"
    assert measure.coverage >= 0.9


def test_two_separate_shape_groups_have_no_own_background():
    def two_groups(x: int, y: int) -> bool:
        return (10 <= x < 60 and 10 <= y < 60) or (140 <= x < 190 and 140 <= y < 190)

    measure = measure_own_background(transparent_png(SIZE, SIZE, two_groups))
    assert measure.own_background is False, f"two separated shapes must not be flagged, got {measure}"
    assert measure.coverage < 0.5


def test_fully_transparent_image_has_no_own_background():
    measure = measure_own_background(transparent_png(SIZE, SIZE, lambda x, y: False))
    assert (measure.own_background, measure.coverage) == (False, 0.0)


def test_rgb_image_without_alpha_is_read_as_fully_opaque():
    out = io.BytesIO()
    Image.new("RGB", (40, 40), (10, 10, 10)).save(out, format="PNG")
    assert measure_own_background(out.getvalue()).own_background is True


def test_unreadable_png_is_a_value_error():
    with pytest.raises(ValueError):
        measure_own_background(b"not a png")
