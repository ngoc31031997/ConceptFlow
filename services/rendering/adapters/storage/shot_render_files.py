"""File của các bản render shot: `{root}/{project_id}/animation/v{n}/shots/<shot_id>_v{k}.mp4|.png|.json`.

Bộ file được ghi trọn vào thư mục tạm `.<name>.tmp` nằm ngay trong `shots/` (cùng ổ đĩa), rồi mỗi file được
nối cứng (`os.link`) sang tên thật: `os.link` không bao giờ đè file đã có, nên một bản render trùng tên là lỗi
chứ không thay file cũ, và người đọc không bao giờ thấy một file dở. Đường dẫn nhận và trả là đường dẫn tuyệt
đối dưới `/shared/`.
"""

from __future__ import annotations

import os
import shutil
from pathlib import Path

from domain.project_asset import validate_project_id
from domain.shot_timeline import SHARED_ROOT


class ShotRenderFiles:
    def __init__(self, root: str | Path = SHARED_ROOT) -> None:
        self._root = Path(root)

    def _local(self, project_id: str, output_dir: str) -> Path:
        """Thư mục thật của `output_dir`; ra ngoài `/shared/{project_id}/animation/` → ValueError."""
        validate_project_id(project_id)
        relative = Path(output_dir).relative_to(Path(SHARED_ROOT) / project_id)
        if ".." in relative.parts or not relative.parts or relative.parts[0] != "animation":
            raise ValueError(f"thư mục render phải nằm dưới animation/ của dự án: {output_dir!r}")
        return self._root / project_id / relative

    def staging(self, project_id: str, output_dir: str, name: str) -> Path:
        folder = self._local(project_id, output_dir)
        tmp = folder / f".{name}.tmp"
        shutil.rmtree(tmp, ignore_errors=True)
        tmp.mkdir(parents=True)
        return tmp

    def publish(self, staging: Path, output_dir: str, name: str, extensions: tuple[str, ...]) -> list[str]:
        """Nối từng `<name><ext>` sang `output_dir`, file đầu của `extensions` xuất hiện sau cùng.

        File đích nào đã có → FileExistsError; các file vừa nối của lần này được gỡ lại, file đã có từ trước
        còn nguyên.
        """
        folder = staging.parent
        taken = [folder / f"{name}{ext}" for ext in extensions if (folder / f"{name}{ext}").exists()]
        if taken:
            raise FileExistsError(", ".join(p.name for p in taken))
        linked: list[Path] = []
        try:
            for ext in reversed(extensions):
                target = folder / f"{name}{ext}"
                os.link(staging / f"{name}{ext}", target)
                linked.append(target)
        except BaseException:
            for path in linked:
                path.unlink(missing_ok=True)
            raise
        return [f"{output_dir}/{name}{ext}" for ext in extensions]

    def discard(self, staging: Path) -> None:
        shutil.rmtree(staging, ignore_errors=True)

    def remove_project(self, project_id: str) -> None:
        """Xoá cả thư mục animation của dự án; không có thì không phải lỗi."""
        validate_project_id(project_id)
        shutil.rmtree(self._root / project_id / "animation", ignore_errors=True)
