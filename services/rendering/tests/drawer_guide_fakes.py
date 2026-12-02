"""Bản giả trong bộ nhớ của kho hướng dẫn bộ vẽ, và use case thật dựng trên nó; không chạm database."""

from __future__ import annotations

from dataclasses import replace
from pathlib import Path

from application.drawer_guides import DrawerGuides
from application.materials import Materials
from domain.drawer_prompts import GUIDE_KINDS, DrawerGuide, DrawerGuideNotFoundError, system_guide_texts
from domain.material import system_materials
from tests.material_fakes import FakeMaterialRepo

REMOTION_DIR = Path(__file__).resolve().parents[1] / "remotion_project"


class FakeDrawerGuideRepo:
    """Giữ hàng trong một dict, nạp bản gốc giống kho thật (mẫu chưa sửa theo bản gốc mới, mẫu đã sửa giữ)."""

    def __init__(self) -> None:
        self.rows: dict[str, DrawerGuide] = {}

    def seed_now(self, texts: dict[str, str] | None = None) -> None:
        for kind, text in (texts or system_guide_texts()).items():
            current = self.rows.get(kind)
            self.rows[kind] = (
                DrawerGuide(kind=kind, template_text=text, system_text=text) if current is None
                else replace(current, system_text=text, template_text=(
                    text if current.template_text == current.system_text else current.template_text)))

    async def seed(self) -> None:
        self.seed_now()

    async def list_guides(self) -> list[DrawerGuide]:
        return [self.rows[k] for k in GUIDE_KINDS if k in self.rows]

    async def get_guide(self, kind: str) -> DrawerGuide:
        if kind not in self.rows:
            raise DrawerGuideNotFoundError(kind)
        return self.rows[kind]

    async def set_template(self, kind: str, template_text: str) -> DrawerGuide:
        self.rows[kind] = replace(await self.get_guide(kind), template_text=template_text)
        return self.rows[kind]

    async def reset_guide(self, kind: str) -> DrawerGuide:
        current = await self.get_guide(kind)
        self.rows[kind] = replace(current, template_text=current.system_text)
        return self.rows[kind]


def seeded_guides(
    remotion_dir: Path = REMOTION_DIR,
) -> tuple[DrawerGuides, FakeDrawerGuideRepo, FakeMaterialRepo]:
    """Use case hướng dẫn bộ vẽ với bản gốc và 32 vật liệu hệ thống đã nạp, đọc bộ xương và danh sách giá
    trị thật của gói Remotion."""
    guide_repo = FakeDrawerGuideRepo()
    guide_repo.seed_now()
    material_repo = FakeMaterialRepo()
    material_repo.rows = {m.name: m for m in system_materials()}
    return DrawerGuides(guide_repo, Materials(material_repo), remotion_dir), guide_repo, material_repo
