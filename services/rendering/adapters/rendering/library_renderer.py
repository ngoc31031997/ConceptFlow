"""Bộ dựng của thư viện hình: gọi thẳng use case xem trước trong cùng tiến trình.

Dùng chung hàng đợi một-yêu-cầu-một-lúc với `POST /v1/illustrations/preview`, vì bộ dựng chỉ mở một
tab trình duyệt.
"""

from __future__ import annotations

import asyncio
import base64

from adapters.rendering.illustration_previewer import IllustrationPreviewError
from adapters.rendering.typescript_checker import TypeScriptCheckError
from application.illustration_ports import RenderedIllustration
from application.preview_illustration import PreviewIllustrationUseCase
from domain.illustration import CodeFinding, RendererUnavailableError


def _findings(items: list[dict]) -> list[CodeFinding]:
    return [CodeFinding(message=i["message"], line=i.get("line")) for i in items]


class InProcessIllustrationRenderer:
    def __init__(self, preview: PreviewIllustrationUseCase, gate: asyncio.Semaphore) -> None:
        self._preview = preview
        self._gate = gate

    async def render(
        self, kit: dict, name: str, code: str, kind: str, detail: str, views: tuple[str, ...] = (),
        parts: tuple[str, ...] = (), states: tuple[str, ...] = (), type_id: str = "",
        slots: tuple[str, ...] = (), cells: tuple[tuple[str, str], ...] = (), *, gif: bool = True,
        background: str = "",
    ) -> RenderedIllustration:
        """Kiểm rồi dựng một hình theo mức chi tiết `detail`; `views` nhiều góc cho ảnh bảng turnaround,
        `states` nhiều trạng thái cho ảnh lưới trạng thái, cả hai cho lưới trạng thái × góc theo `cells`.
        `gif` False bỏ qua ảnh GIF; khi đó `RenderedIllustration.gif` rỗng. `background` là màu nền CSS của
        ảnh (`transparent` cho PNG có alpha), rỗng thì nền mặc định."""
        async with self._gate:
            try:
                out = await asyncio.to_thread(
                    self._preview.run, kit, name, code, None, gif, kind, detail, views, parts,
                    states, type_id, slots, cells, background)
            except (IllustrationPreviewError, TypeScriptCheckError) as exc:
                raise RendererUnavailableError(f"dựng xem trước: {exc}") from exc
        if not out.ok:
            return RenderedIllustration(False, _findings(out.diagnostics), _findings(out.warnings))
        return RenderedIllustration(
            True, warnings=_findings(out.warnings), png=base64.b64decode(out.png),
            gif=base64.b64decode(out.gif) if out.gif else b"")
