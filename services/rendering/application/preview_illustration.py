"""Kiểm tra rồi dựng xem trước một hình của thư viện minh hoạ.

Thứ tự: luật tĩnh (tên, import, trùng tên; luật style và giá trị prop của kit, với bộ vật liệu
đọc từ bảng `materials` ngay lúc kiểm) → tsc thật → dựng PNG/GIF. Hình
hỏng ở bước nào thì trả lỗi có số dòng của bước đó, để nút "Sửa code" hay
lượt vẽ lại của LLM biết sửa chỗ nào.
"""

from __future__ import annotations

import logging
from dataclasses import dataclass, field

from adapters.rendering.illustration_previewer import IllustrationPreviewer
from adapters.rendering.typescript_checker import TypeScriptChecker
from application.preview_cache import ResultCache, content_key
from domain.illustration_asset import validate_asset_code
from domain.illustration_style import check_style
from domain.kit import validate_kit
from domain.vocabulary_rules import KitValues

log = logging.getLogger(__name__)


@dataclass
class IllustrationPreview:
    ok: bool
    diagnostics: list[dict] = field(default_factory=list)
    png: str = ""
    gif: str = ""
    #: Vi phạm luật style không chặn lưu (luật S.. trong illustration_style_vi.txt).
    warnings: list[dict] = field(default_factory=list)


class PreviewIllustrationUseCase:
    def __init__(
        self, typescript: TypeScriptChecker, previewer: IllustrationPreviewer,
        skeletons: dict[str, dict[str, str | None]], vocabulary: dict[str, list[str]],
        cache: ResultCache[IllustrationPreview] | None = None,
    ) -> None:
        """`skeletons` và `vocabulary` là bộ xương và các danh sách giá trị của gói Remotion
        (domain.kits.load_skeletons, load_vocabulary). `cache` giữ các kết quả dựng thành công theo dấu
        nội dung của đầu vào; bỏ trống thì dùng bộ nhớ tạm mặc định (64 kết quả, 30 phút)."""
        self._cache: ResultCache[IllustrationPreview] = cache if cache is not None else ResultCache()
        self._ts = typescript
        self._preview = previewer
        self._skeletons = skeletons
        self._vocabulary = vocabulary

    def run(
        self, kit: dict, name: str, code: str = "", props: dict | None = None, gif: bool = True,
        kind: str = "figure", detail: str = "medium", views: tuple[str, ...] = (),
        parts: tuple[str, ...] = (), states: tuple[str, ...] = (), type_id: str = "",
        slots: tuple[str, ...] = (), cells: tuple[tuple[str, str], ...] = (), background: str = "",
    ) -> IllustrationPreview:
        """Kiểm tra rồi dựng một hình (`kind` "figure") hay một nền ("backdrop") theo `kit`
        của phong cách tham chiếu.

        `detail` là mức chi tiết khi vẽ; luật số hình con và gradient theo mức. `parts` là tên các bộ
        phận cử động của tài sản, mỗi bộ phận phải có một <Part>; nhiều góc trong `views` thì component
        phải nhận prop angle và vẽ đủ các góc.
        `views` là các góc nhìn của tài sản: nhiều góc thì ảnh là bảng turnaround mỗi góc một ô (chỉ cho
        hình); nền chỉ dựng góc đầu tiên và kèm một cảnh báo nêu các góc không có trong ảnh.
        Thiếu hoặc sai `kit` thì ném InvalidKitError; không đọc được bộ vật liệu thì ném
        IllustrationPreviewError.

        `states` là mã các trạng thái của tài sản (theo thứ tự) và `type_id` loại chi tiết: nhiều trạng thái
        thì component phải nhận prop state vẽ đủ các trạng thái; một trạng thái thì ảnh đơn với prop state
        đó; nền không có trạng thái nên bỏ `states` và báo bằng một cảnh báo. `slots` là tên các ô chữ:
        `<text>` trong `<Part>` của một ô không bị cảnh báo S1. `cells` là các ô `(view, state)` được khai:
        nhiều trạng thái và nhiều góc thì ảnh là lưới hàng trạng thái × cột góc, ô được khai vẽ hình,
        ô không khai để trống và ghi "không khai"; chỉ nhiều trạng thái thì lưới mỗi trạng thái một ô.
        `background` là màu nền CSS của ảnh (`transparent` cho PNG có alpha); rỗng thì dùng nền mặc
        định của host.

        Bộ vật liệu đọc một lần ở đầu lượt và dùng cho luật style, cho dấu nội dung và cho lượt dựng, nên
        ảnh luôn khớp với dấu của nó. Cùng đầu vào (kể cả bộ vật liệu) trong thời hạn thì trả lại kết
        quả đã giữ mà không kiểm hay dựng lại; chỉ kết quả thành công được giữ."""
        validate_kit(kit)
        material_rows = self._preview.materials()
        key = content_key({
            "kit": kit, "materials": material_rows, "name": name, "code": code, "props": props,
            "gif": gif, "kind": kind, "detail": detail, "views": views, "parts": parts,
            "states": states, "type_id": type_id, "slots": slots, "cells": cells,
            "background": background,
        })
        kept = self._cache.get(key)
        if kept is not None:
            log.debug("preview_illustration: dùng lại kết quả đã giữ %s", key[:12])
            return _copy(kept)
        result = self._check_and_render(
            kit, name, code, props, gif, kind, detail, views, parts, states, type_id, slots, cells,
            material_rows, background)
        if result.ok:
            self._cache.put(key, _copy(result))
        return result

    def _check_and_render(
        self, kit: dict, name: str, code: str, props: dict | None, gif: bool, kind: str, detail: str,
        views: tuple[str, ...], parts: tuple[str, ...], states: tuple[str, ...], type_id: str,
        slots: tuple[str, ...], cells: tuple[tuple[str, str], ...], material_rows: list[dict],
        background: str,
    ) -> IllustrationPreview:
        """Luật tĩnh, tsc rồi dựng; `material_rows` là bộ vật liệu dùng cho cả luật style lẫn lượt dựng."""
        if code:
            issues = validate_asset_code(name, code)
            if issues:
                return IllustrationPreview(False, [{"message": i.message, "line": i.line} for i in issues])
            materials = [m["name"] for m in material_rows]
            values = KitValues(self._vocabulary, self._skeletons, materials)
            style_errors, style_warnings = check_style(
                code, kind, detail, values, parts, views, states, type_id, slots)
            warnings = [{"message": f.text(), "line": f.line} for f in style_warnings]
            if style_errors:
                found = [{"message": f.text(), "line": f.line} for f in style_errors]
                return IllustrationPreview(False, found, warnings=warnings)
            diags = self._ts.check(code)
            if diags:
                found = [{"message": f"{d.code}: {d.message}", "line": d.line} for d in diags]
                return IllustrationPreview(False, found)
        else:
            warnings = []  # hình có sẵn của bộ minh hoạ: đã duyệt tay
        if kind == "backdrop" and len(views) > 1:
            warnings = [*warnings, {"message": _backdrop_views_warning(views), "line": None}]
            views = views[:1]
        if kind == "backdrop" and states:
            warnings = [*warnings, {"message": _backdrop_states_warning(states), "line": None}]
            states = ()
            cells = ()
        out = self._preview.preview(
            kit, name, code, props, gif, kind, views, states, cells, materials=material_rows,
            background=background)
        if not out.ok:
            return IllustrationPreview(False, [{"message": out.error, "line": None}], warnings=warnings)
        return IllustrationPreview(True, png=out.png, gif=out.gif, warnings=warnings)


def _copy(preview: IllustrationPreview) -> IllustrationPreview:
    """Bản sao có danh sách riêng, để người gọi sửa kết quả không làm đổi kết quả đang giữ."""
    return IllustrationPreview(
        preview.ok, [dict(d) for d in preview.diagnostics], preview.png, preview.gif,
        [dict(w) for w in preview.warnings])


def _backdrop_views_warning(views: tuple[str, ...]) -> str:
    """Cảnh báo cho nền có nhiều góc: ảnh xem trước nền là một khung ngang, chỉ dựng được một góc."""
    return (f"ảnh xem trước nền chỉ dựng góc {views[0]}; các góc {', '.join(views[1:])} không có trong ảnh")


def _backdrop_states_warning(states: tuple[str, ...]) -> str:
    """Cảnh báo cho nền có trạng thái: nền là một khung ngang không đổi theo prop state."""
    return f"ảnh xem trước nền không dựng trạng thái ({', '.join(states)})"
