"""Đo xem một tài sản có tự vẽ nền riêng (một tấm/thẻ phủ kín hộp của nó) từ ảnh PNG nền trong suốt.

Tài sản tự vẽ nền riêng sẽ hiện trong shot như một tấm thẻ dán lên phông. Phép đo chỉ đọc kênh alpha:
hộp là hộp bao các điểm ảnh đục, và độ phủ là tỉ lệ điểm ảnh đục trong hộp đó.
"""

from __future__ import annotations

import io
from dataclasses import dataclass

from PIL import Image

#: Điểm ảnh có alpha từ mức này (0-255) trở lên là điểm ảnh đục.
OPAQUE_ALPHA = 128
#: Độ phủ tối thiểu của hộp để coi là tự vẽ nền riêng. Tấm hay thẻ, kể cả bo góc lớn hay hai thẻ đặt cạnh
#: nhau, phủ gần hết hộp; vật tròn hay không đều phủ rõ ràng ít hơn (hình tròn hay elip đặc ~0.785).
#: Vật phẳng như mặt màn hình cũng có thể vượt ngưỡng; kết quả chỉ là cảnh báo để Creator quyết định.
MIN_BOX_COVERAGE = 0.9
#: Số chữ số thập phân của độ phủ trả về.
COVERAGE_DIGITS = 3


@dataclass(frozen=True)
class BackgroundMeasure:
    """Kết quả đo: `coverage` là tỉ lệ điểm ảnh đục trong hộp bao (0 khi ảnh trống), `own_background`
    là true khi `coverage` >= MIN_BOX_COVERAGE."""

    own_background: bool
    coverage: float


def measure_own_background(png: bytes) -> BackgroundMeasure:
    """Đo ảnh PNG có kênh alpha của một tài sản dựng trên nền trong suốt.

    Hộp là hộp bao các điểm ảnh đục (alpha >= OPAQUE_ALPHA); `own_background` khi tỉ lệ đục của hộp
    >= MIN_BOX_COVERAGE. Ảnh không có điểm ảnh đục nào thì không có nền riêng. PNG hỏng là ValueError.
    """
    try:
        alpha = Image.open(io.BytesIO(png)).convert("RGBA").getchannel("A")
    except OSError as exc:
        raise ValueError(f"không đọc được ảnh PNG: {exc}") from exc
    box = alpha.point(lambda v: 255 if v >= OPAQUE_ALPHA else 0).getbbox()
    if box is None:
        return BackgroundMeasure(False, 0.0)
    histogram = alpha.crop(box).histogram()
    coverage = round(sum(histogram[OPAQUE_ALPHA:]) / sum(histogram), COVERAGE_DIGITS)
    return BackgroundMeasure(coverage >= MIN_BOX_COVERAGE, coverage)
