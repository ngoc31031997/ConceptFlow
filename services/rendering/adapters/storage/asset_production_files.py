"""Bộ file của một bản chốt Sản xuất hình: `{root}/{project_id}/asset-production/v{n}/<asset_id>.tsx|.png`.

Một bản chốt được ghi trọn vào thư mục tạm `.v{n}.tmp` rồi mới đổi tên thành `v{n}`, nên người đọc không bao
giờ thấy bộ file dở. Đường dẫn trả về tính từ `{root}/{project_id}/`.
"""

from __future__ import annotations

import os
import shutil
from collections.abc import Sequence
from pathlib import Path

from domain.project_asset import validate_asset_id, validate_project_id

SHARED_ROOT = "/shared"
FOLDER = "asset-production"


class AssetProductionFiles:
    def __init__(self, root: str | Path = SHARED_ROOT) -> None:
        self._root = Path(root)

    def write_version(
        self, project_id: str, version: int, items: Sequence[tuple[str, str, bytes]],
    ) -> list[tuple[str, str, str]]:
        """Ghi bộ file của bản chốt `version` từ các bộ `(asset_id, code, png)`.

        Trả `(asset_id, file_path, preview_path)` theo thứ tự đầu vào. Thư mục `v{version}` đã có thì bị thay
        trọn; ghi hỏng giữa chừng thì xoá thư mục tạm và ném lại lỗi, `v{version}` cũ (nếu có) còn nguyên.
        """
        if version < 1:
            raise ValueError(f"số bản chốt phải nguyên dương: {version}")
        for asset_id, _, _ in items:
            validate_asset_id(asset_id)
        folder = self._folder(project_id)
        tmp = folder / f".v{version}.tmp"
        target = folder / f"v{version}"
        shutil.rmtree(tmp, ignore_errors=True)
        tmp.mkdir(parents=True)
        try:
            for asset_id, code, png in items:
                (tmp / f"{asset_id}.tsx").write_bytes(code.encode("utf-8"))
                (tmp / f"{asset_id}.png").write_bytes(png)
            old = self._swap_in(tmp, target)
        except BaseException:
            shutil.rmtree(tmp, ignore_errors=True)
            raise
        if old is not None:
            shutil.rmtree(old)
        relative = f"{FOLDER}/v{version}"
        return [(a, f"{relative}/{a}.tsx", f"{relative}/{a}.png") for a, _, _ in items]

    def read_code(self, project_id: str, file_path: str) -> str:
        """Code tsx của một file đã chốt; `file_path` tuyệt đối dưới `/shared/{project_id}/asset-production/`.

        Đường dẫn ra ngoài thư mục Sản xuất hình của dự án → ValueError; không có file → FileNotFoundError.
        """
        folder = self._folder(project_id)
        relative = Path(file_path).relative_to(Path(SHARED_ROOT) / project_id / FOLDER)
        path = (folder / relative).resolve()
        if not path.is_relative_to(folder.resolve()) or path.suffix != ".tsx":
            raise ValueError(f"file tài nguyên phải là .tsx dưới {FOLDER}/ của dự án: {file_path!r}")
        return path.read_text(encoding="utf-8")

    def remove_project(self, project_id: str) -> None:
        """Xoá cả thư mục Sản xuất hình của dự án; không có thì không phải lỗi."""
        shutil.rmtree(self._folder(project_id), ignore_errors=True)

    @staticmethod
    def _swap_in(tmp: Path, target: Path) -> Path | None:
        """Đổi tên `tmp` thành `target`, trả thư mục cũ đã dời sang một bên (người gọi xoá) hoặc None.

        Đổi tên hỏng thì `target` cũ được trả về chỗ cũ trước khi ném lại lỗi.
        """
        if not target.exists():
            os.replace(tmp, target)
            return None
        old = target.with_name(f".{target.name}.old")
        shutil.rmtree(old, ignore_errors=True)
        os.replace(target, old)
        try:
            os.replace(tmp, target)
        except BaseException:
            os.replace(old, target)
            raise
        return old

    def _folder(self, project_id: str) -> Path:
        validate_project_id(project_id)
        return self._root / project_id / FOLDER
