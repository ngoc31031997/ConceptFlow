"""Bộ xương của rig mà gói Remotion vẽ được.

Nguồn duy nhất là `remotion_project/src/conceptflow-mini/skeletons.json`: TypeScript
import nó để vẽ, Python đọc để kiểm tra, nên hai bên không lệch nhau.

Các danh sách giá trị đóng mà code kit nhận (mood, tư thế, view...) viết một lần trong
`vocabulary.ts`; `vocabulary.json` sinh từ đó (`npm run vocabulary`) để Python đọc.
"""

from __future__ import annotations

import json
from pathlib import Path

SKELETON_FILE = Path("src") / "conceptflow-mini" / "skeletons.json"
VOCABULARY_FILE = Path("src") / "conceptflow-mini" / "vocabulary.json"
PERSON_BODY_FILE = Path("src") / "conceptflow-mini" / "person-body.json"


def load_skeletons(project_dir: str | Path) -> dict[str, dict[str, str | None]]:
    """Tên bộ xương -> {tên xương: xương cha (None ở gốc)}."""
    return json.loads((Path(project_dir) / SKELETON_FILE).read_text(encoding="utf-8"))


def load_vocabulary(project_dir: str | Path) -> dict[str, list[str]]:
    """Tên danh sách (MOODS, PERSON_POSES...) -> các giá trị hợp lệ, theo thứ tự trong `vocabulary.ts`.

    File thiếu hoặc hỏng là lỗi cấu hình của gói Remotion nên báo ngay, không có danh sách dự phòng.
    """
    path = Path(project_dir) / VOCABULARY_FILE
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        raise ValueError(f"Không đọc được {path}: {exc}. Chạy `npm run vocabulary` trong remotion_project.") from exc
    ok = isinstance(data, dict) and all(
        isinstance(values, list) and values and all(isinstance(v, str) for v in values) for values in data.values()
    )
    if not ok or not data:
        raise ValueError(f"{path} phải là object tên danh sách -> mảng chuỗi không rỗng.")
    return data


def load_person_body(project_dir: str | Path) -> dict:
    """Số liệu thân người của `<Person>` (khớp, độ dài xương, bán kính, đường viền từng góc) từ
    `person-body.json`, nguồn chung của code TypeScript và prompt bộ vẽ.

    File thiếu hoặc hỏng là lỗi cấu hình của gói Remotion nên báo ngay, không có số dự phòng.
    """
    path = Path(project_dir) / PERSON_BODY_FILE
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        raise ValueError(f"Không đọc được {path}: {exc}.") from exc
    if not isinstance(data, dict) or not data:
        raise ValueError(f"{path} phải là một object số liệu không rỗng.")
    return data
