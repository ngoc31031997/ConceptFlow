"""Kiểm tra rồi dựng xem trước một hình của thư viện minh hoạ.

Thứ tự: luật tĩnh (tên, import, trùng tên; luật style và giá trị prop của kit, với bộ vật liệu
đọc từ bảng `materials` ngay lúc kiểm) → tsc thật → dựng PNG/GIF. Hình
hỏng ở bước nào thì trả lỗi có số dòng của bước đó, để nút "Sửa code" hay
lượt vẽ lại của LLM biết sửa chỗ nào.
"""

from __future__ import annotations

from dataclasses import dataclass, field

from adapters.rendering.illustration_previewer import IllustrationPreviewer
from adapters.rendering.typescript_checker import TypeScriptChecker
from domain.illustration_asset import validate_asset_code
from domain.illustration_style import check_style
from domain.kit import validate_kit
from domain.vocabulary_rules import KitValues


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
    ) -> None:
        """`skeletons` và `vocabulary` là bộ xương và các danh sách giá trị của gói Remotion
        (domain.kits.load_skeletons, load_vocabulary)."""
        self._ts = typescript
        self._preview = previewer
        self._skeletons = skeletons
        self._vocabulary = vocabulary

    def run(
        self, kit: dict, name: str, code: str = "", props: dict | None = None, gif: bool = True,
        kind: str = "figure", detail: str = "medium", views: tuple[str, ...] = (),
        parts: tuple[str, ...] = (), states: tuple[str, ...] = (), type_id: str = "",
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
        thì component phải nhận prop state vẽ đủ các trạng thái và ảnh là lưới mỗi trạng thái một ô ở góc
        chính (góc đầu tiên của `views`, kèm cảnh báo nếu còn góc khác); một trạng thái thì ảnh đơn với prop
        state đó; nền không có trạng thái nên bỏ `states` và báo bằng một cảnh báo."""
        validate_kit(kit)
        if code:
            issues = validate_asset_code(name, code)
            if issues:
                return IllustrationPreview(False, [{"message": i.message, "line": i.line} for i in issues])
            materials = [m["name"] for m in self._preview.materials()]
            values = KitValues(self._vocabulary, self._skeletons, materials)
            style_errors, style_warnings = check_style(
                code, kind, detail, values, parts, views, states, type_id)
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
        if len(states) > 1 and len(views) > 1:
            warnings = [*warnings, {"message": _states_views_warning(states, views), "line": None}]
        out = self._preview.preview(kit, name, code, props, gif, kind, views, states)
        if not out.ok:
            return IllustrationPreview(False, [{"message": out.error, "line": None}], warnings=warnings)
        return IllustrationPreview(True, png=out.png, gif=out.gif, warnings=warnings)


def _backdrop_views_warning(views: tuple[str, ...]) -> str:
    """Cảnh báo cho nền có nhiều góc: ảnh xem trước nền là một khung ngang, chỉ dựng được một góc."""
    return (f"ảnh xem trước nền chỉ dựng góc {views[0]}; các góc {', '.join(views[1:])} không có trong ảnh")


def _backdrop_states_warning(states: tuple[str, ...]) -> str:
    """Cảnh báo cho nền có trạng thái: nền là một khung ngang không đổi theo prop state."""
    return f"ảnh xem trước nền không dựng trạng thái ({', '.join(states)})"


def _states_views_warning(states: tuple[str, ...], views: tuple[str, ...]) -> str:
    """Cảnh báo cho hình có nhiều trạng thái và nhiều góc: lưới trạng thái chỉ dựng ở góc chính."""
    return (f"lưới {len(states)} trạng thái chỉ dựng ở góc {views[0]}; các góc {', '.join(views[1:])} "
            "không có trong ảnh")
