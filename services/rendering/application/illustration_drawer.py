"""Bộ vẽ AI theo luật của phong cách tham chiếu.

Hình của thư viện: mỗi hình một lượt gọi model, bộ dựng kiểm tra, và nếu chưa qua thì gửi lại kèm lỗi
có số dòng, tối đa `MAX_DRAW_ATTEMPTS` lượt. Tài sản của dự án: bộ vẽ chỉ dựng prompt (`code_prompt`)
và kiểm câu trả lời người gọi mang về (`check_reply`, `check_code`); không gọi model, không tự sửa.
"""

from __future__ import annotations

import logging
import re
from dataclasses import dataclass
from typing import Protocol

from application.illustration_library import IllustrationLibrary, normalize_illustration
from application.illustration_ports import (
    ChatPort,
    PromptSourcePort,
    ReferenceSourcePort,
    RenderedIllustration,
)
from domain import drawer_prompts
from domain.drawer_prompts import DrawerGuideError, DrawingBuild
from domain.illustration import (
    EXEMPLAR_FOLDER_ID,
    MAX_EXEMPLARS,
    DrawCheckError,
    DrawerPromptError,
    DrawErrorKind,
    Illustration,
    IllustrationError,
    IllustrationFilter,
    IllustrationKind,
    IllustrationReadOnlyError,
    IllustrationStatus,
    InvalidIllustrationError,
    RefStyleRequiredError,
    code_snippet,
    detail_for_tier,
    detail_or_medium,
    draw_check_error,
    kind_or_figure,
    tier_or_support,
    validate_illustration_name,
)
from domain.illustration_asset import rename_reserved_declarations

logger = logging.getLogger(__name__)

MAX_DRAW_ATTEMPTS = 3
#: Số hình đã duyệt của Creator cùng thư mục được nối sau Hình mẫu trong prompt.
MAX_OWN_REFERENCES = 2
DRAW_TEMPERATURE = 0.5
_NO_CODE_MESSAGE = "Câu trả lời không có khối code tsx."
NO_REFERENCES_TEXT = "(Chưa có hình tham chiếu — dựng đúng theo luật style và linh kiện ở trên.)"

_REPLY_FIELD_RE = re.compile(r"^(TÊN|TÊN HIỂN THỊ|THẺ|MÔ TẢ|CÁCH GỌI):\s*(.+)$", re.M)
_REPLY_CODE_RE = re.compile(r"```(?:tsx|typescript|ts|jsx)?\s*\n(.*?)```", re.S)
_EXPORT_NAME_RE = re.compile(r"^export function ([A-Z][A-Za-z0-9]*)\s*\(", re.M)


@dataclass
class DrawRequest:
    description: str
    folder_id: str
    ref_id: str
    name: str = ""  # tuỳ chọn; để trống thì model tự đề xuất
    model: str = ""  # tuỳ chọn: model riêng cho lượt này
    kind: IllustrationKind = IllustrationKind.FIGURE
    #: Vai của hình trong video (hero, support, background); hình thư viện lấy từ mức chi tiết.
    tier: str = "support"


@dataclass
class CodePromptRequest:
    """Prompt vẽ một component cho người gọi giữ kết quả (tài sản của dự án), không lưu vào thư viện."""

    description: str
    name: str  # tên component bắt buộc
    ref_id: str  # phong cách tham chiếu: luật vẽ của nó vào prompt
    kind: IllustrationKind = IllustrationKind.FIGURE
    #: Yêu cầu dựng của tài sản: khối `{{build}}` của prompt bộ vẽ.
    build: DrawingBuild = DrawingBuild()
    #: Code đang có khi vẽ lại; AI giữ tên và prop của nó.
    current_code: str = ""
    note: str = ""
    #: Code của hình gốc làm Hình mẫu để AI chỉnh.
    base_code: str = ""
    base_label: str = ""
    #: Gửi lại kèm lỗi: code hỏng vừa nhận (có thể rỗng khi câu trả lời không có code) và lỗi của nó.
    fix_code: str = ""
    fix_error: DrawCheckError | None = None


@dataclass
class CodeCheckRequest:
    """Kiểm một component với kit của người gọi; component phải mang đúng tên `name`."""

    name: str
    kit: dict
    kind: IllustrationKind = IllustrationKind.FIGURE
    #: Yêu cầu dựng của tài sản: bộ kiểm hình kiểm theo mức chi tiết, bộ phận cử động, ô chữ và góc nhìn
    #: của nó; ảnh dựng thử là lưới hàng trạng thái × cột góc của các ô được khai, hay bảng turnaround.
    build: DrawingBuild = DrawingBuild()


@dataclass
class CheckedDrawing:
    """Code đã qua kiểm và kết quả dựng thử của nó (PNG, cảnh báo style)."""

    code: str
    rendered: RenderedIllustration


@dataclass
class DrawnReply:
    name: str
    title: str
    tags: str
    description: str
    usage: str
    code: str


def malformed_turn(user: str, error: str) -> str:
    """Lượt kế khi câu trả lời trước sai khuôn (không có code dùng được)."""
    return f"{user}\n\nLần trước câu trả lời sai khuôn: {error}. Trả lời lại đúng khuôn."


def failed_code_turn(user: str, code: str, error: str) -> str:
    """Lượt kế khi code trước chưa qua kiểm: kèm code đó và lỗi có số dòng tính trong code đó."""
    return (
        f"{user}\n\nCode lần trước của bạn:\n```tsx\n{code}```\n\n"
        f"Chưa qua kiểm tra: {error}\nSửa đúng các lỗi đó (số dòng tính trong code trên), "
        "giữ nguyên ý hình, trả lời lại đầy đủ theo khuôn.")


def parse_drawn_reply(text: str) -> DrawnReply:
    fields = {"TÊN": "", "TÊN HIỂN THỊ": "", "THẺ": "", "MÔ TẢ": "", "CÁCH GỌI": ""}
    for m in _REPLY_FIELD_RE.finditer(text):
        fields[m.group(1)] = m.group(2).strip()
    code = _REPLY_CODE_RE.search(text)
    if code is None:
        raise IllustrationError("câu trả lời không có khối ```tsx")
    body = code.group(1).strip() + "\n"
    # Hàm được export mới là sự thật; dòng TÊN nói khác thì bỏ qua.
    exported = _EXPORT_NAME_RE.search(body)
    name = exported.group(1) if exported else fields["TÊN"]
    if exported:
        body = rename_reserved_declarations(name, body)
    return DrawnReply(
        name=name, title=fields["TÊN HIỂN THỊ"], tags=fields["THẺ"], description=fields["MÔ TẢ"],
        usage=fields["CÁCH GỌI"], code=body)


class HelpersSourcePort(Protocol):
    async def helpers(self, kind: IllustrationKind) -> str:
        """Hướng dẫn linh kiện cho bộ vẽ của `kind`, đã điền biến; lỗi là `DrawerGuideError`."""
        ...


class IllustrationDrawer:
    def __init__(
        self, library: IllustrationLibrary, chat: ChatPort, prompts: PromptSourcePort,
        references: ReferenceSourcePort, guides: HelpersSourcePort, max_tokens: int,
    ) -> None:
        self._library = library
        self._chat = chat
        self._prompts = prompts
        self._references = references
        self._guides = guides
        self._max_tokens = max_tokens

    async def _reference_text(
        self, folder_id: str, skip_id: str, kind: IllustrationKind, base: str = "",
    ) -> str:
        """Hình tham chiếu: Hình mẫu Creator đã chọn (cho hình), rồi các hình đã duyệt cùng loại và cùng
        thư mục của Creator."""
        parts: list[str] = [base] if base else []

        def add(i: Illustration, why: str) -> bool:
            if not i.code or i.id == skip_id:
                return False
            parts.append(f"### {i.name} — {i.title} ({why})\n```tsx\n{i.code}```\n\n")
            return True

        exemplars = [] if kind == IllustrationKind.BACKDROP else await self._library.exemplars()
        for exemplar in exemplars[:MAX_EXEMPLARS]:
            add(exemplar, "hình mẫu chuẩn")
        if folder_id and folder_id != EXEMPLAR_FOLDER_ID:
            mine = await self._library.repo.list_illustrations(
                IllustrationFilter(folder_id=folder_id, status=IllustrationStatus.APPROVED.value))
            own = 0
            for i in mine:
                if own < MAX_OWN_REFERENCES and not i.read_only and kind_or_figure(i.kind) == kind \
                        and add(i, "hình Creator đã duyệt, cùng thư mục"):
                    own += 1
        return "".join(parts).strip()

    async def _system_prompt(
        self, folder_id: str, skip_id: str, kind: IllustrationKind, style: dict, build: DrawingBuild,
        base: str = "",
    ) -> tuple[str, str]:
        """Prompt hệ thống của bộ vẽ, đã điền biến, và role của nó. Template đọc từ llm-service mỗi lần vẽ."""
        role = drawer_prompts.role_for(kind)
        template = await self._prompts.get_template(role)
        allowed = set(drawer_prompts.variables_for(kind))
        unknown = drawer_prompts.placeholders(template) - allowed
        if unknown:
            raise IllustrationError(
                f"prompt {role} có biến code không biết điền: {', '.join(sorted(unknown))}")
        values = drawer_prompts.style_values(style)
        values["build"] = drawer_prompts.build_instruction(build)
        try:
            values["helpers"] = await self._guides.helpers(kind)
        except DrawerGuideError as exc:
            raise DrawerPromptError(f"Không dựng được hướng dẫn linh kiện cho bộ vẽ: {exc}") from exc
        references = await self._reference_text(folder_id, skip_id, kind, base)
        values["references"] = references or NO_REFERENCES_TEXT
        text = drawer_prompts.fill(template, values)
        return text, role

    async def _draw(
        self, system: str, role: str, user: str, model: str, ref_id: str, kit: dict,
        kind: IllustrationKind, detail: str,
    ) -> tuple[DrawnReply, RenderedIllustration]:
        """Chạy model tới khi bộ dựng nhận hình. `user` là lượt đầu; mỗi lượt hỏng nối thêm code vừa
        vẽ và lỗi."""
        model = model or await self._prompts.step_default_model(drawer_prompts.STEP_ILLUSTRATIONS)
        turn = user
        last_err: IllustrationError | None = None
        for attempt in range(1, MAX_DRAW_ATTEMPTS + 1):
            res = await self._chat.chat(
                system=system, user=turn, model=model, max_tokens=self._max_tokens,
                temperature=DRAW_TEMPERATURE, role=role, step=drawer_prompts.STEP_ILLUSTRATIONS,
                phase=f"attempt_{attempt}")
            try:
                reply = parse_drawn_reply(res.content)
                validate_illustration_name(reply.name)
            except IllustrationError as exc:
                last_err = exc
                turn = malformed_turn(user, str(exc))
                continue
            try:
                out = await self._library.render(ref_id, reply.name, reply.code, kind, detail, kit=kit)
            except InvalidIllustrationError as exc:
                last_err = exc
                turn = failed_code_turn(user, reply.code, str(exc))
                continue
            return reply, out
        prefix = f"AI vẽ {MAX_DRAW_ATTEMPTS} lần vẫn chưa qua kiểm tra: "
        if isinstance(last_err, InvalidIllustrationError):
            raise InvalidIllustrationError(last_err.diagnostics, prefix=prefix)
        raise IllustrationError(prefix + str(last_err))

    async def draw(self, req: DrawRequest) -> Illustration:
        """Nhờ model vẽ một hình mới và lưu thành bản nháp."""
        description = req.description.strip()
        if not description:
            raise IllustrationError("mô tả hình cần vẽ là bắt buộc")
        await self._library.writable_folder(req.folder_id)
        user = "Vẽ hình: " + description
        if req.name.strip():
            user += "\nTên component bắt buộc: " + req.name.strip()
        kind = kind_or_figure(req.kind)
        if not req.ref_id:
            raise RefStyleRequiredError()
        detail = detail_for_tier(tier_or_support(req.tier))
        kit = await self._library.kit_for(req.ref_id)
        style = await self._references.get_style(req.ref_id)
        system, role = await self._system_prompt(req.folder_id, "", kind, style, DrawingBuild(detail=detail))
        reply, out = await self._draw(system, role, user, req.model, req.ref_id, kit, kind, detail)
        row = normalize_illustration(Illustration(
            name=reply.name, title=reply.title, folder_id=req.folder_id,
            tags=tuple(reply.tags.split(",")), description=reply.description, usage=reply.usage,
            code=reply.code, kind=kind, ref_id=req.ref_id, detail_level=detail))
        saved = await self._library.repo.create_illustration(row.with_(
            status=IllustrationStatus.DRAFT, version=1, warnings=tuple(out.warnings)))
        await self._library.save_preview(saved.id, saved.version, out)
        return saved.with_(has_preview=True)

    async def redraw(self, illustration_id: str, note: str, model: str, ref_id: str = "") -> Illustration:
        """Nhờ model vẽ lại một hình của Creator theo ghi chú ("bánh xe to hơn"). Tên giữ nguyên; kết quả
        là một phiên bản nháp mới."""
        existing = await self._library.repo.get_illustration(illustration_id)
        if existing.read_only:
            raise IllustrationReadOnlyError()
        user = (
            f"Vẽ lại hình {existing.name} ({existing.title}): {existing.description}\n"
            f"Giữ nguyên tên component {existing.name} và các prop đang có.\n"
            f"Code hiện tại:\n```tsx\n{existing.code}```")
        if note.strip():
            user += "\nYêu cầu sửa của Creator: " + note.strip()
        else:
            user += "\nCreator chưa ưng hình này: vẽ một phiên bản khác, đúng luật style hơn."
        style_ref = existing.ref_id or ref_id
        if not style_ref:
            raise RefStyleRequiredError()
        detail = detail_or_medium(existing.detail_level)
        kit = await self._library.kit_for(style_ref)
        style = await self._references.get_style(style_ref)
        system, role = await self._system_prompt(
            existing.folder_id, existing.id, existing.kind, style, DrawingBuild(detail=detail))
        reply, out = await self._draw(system, role, user, model, style_ref, kit, existing.kind, detail)
        if reply.name != existing.name:
            raise IllustrationError(
                f"AI đổi tên component thành {reply.name} — vẽ lại phải giữ tên {existing.name}")
        saved = await self._library.repo.update_illustration(existing.with_(
            code=reply.code, usage=reply.usage or existing.usage, ref_id=style_ref,
            status=IllustrationStatus.DRAFT, version=existing.version + 1, warnings=tuple(out.warnings)))
        await self._library.save_preview(illustration_id, saved.version, out)
        return saved.with_(has_preview=True)

    async def code_prompt(self, req: CodePromptRequest) -> tuple[str, str]:
        """Prompt hệ thống và lượt người dùng để vẽ (hoặc vẽ lại, khi có `current_code`) một component
        với tên bắt buộc `req.name`; không gọi model, không ghi gì.

        Có `fix_error` thì lượt người dùng nối thêm code hỏng và lỗi của nó, cùng lời như vòng tự sửa
        của thư viện hình.
        """
        description = req.description.strip()
        if not description:
            raise IllustrationError("mô tả hình cần vẽ là bắt buộc")
        if not req.ref_id:
            raise RefStyleRequiredError()
        kind = kind_or_figure(req.kind)
        if req.current_code.strip():
            user = (
                f"Vẽ lại hình {req.name}: {description}\n"
                f"Giữ nguyên tên component {req.name} và các prop đang có.\n"
                f"Code hiện tại:\n```tsx\n{req.current_code}```")
            user += ("\nYêu cầu sửa của Creator: " + req.note.strip()) if req.note.strip() else (
                "\nCreator chưa ưng hình này: vẽ một phiên bản khác, đúng luật style hơn.")
        else:
            user = f"Vẽ hình: {description}\nTên component bắt buộc: {req.name}"
        if req.fix_error is not None:
            user = _fix_turn(user, req.fix_code, req.fix_error)
        base = ""
        if req.base_code.strip():
            label = req.base_label or "hình gốc"
            base = (
                f"### {label} (hình gốc của tài sản: chỉnh từ hình này thay vì vẽ lại từ đầu)\n"
                f"```tsx\n{req.base_code}```\n\n")
        style = await self._references.get_style(req.ref_id)
        system, _ = await self._system_prompt("", "", kind, style, req.build, base)
        return system, user

    async def check_reply(self, reply_text: str, req: CodeCheckRequest) -> CheckedDrawing:
        """Rút khối code khỏi câu trả lời của AI rồi kiểm như `check_code`. Không có khối code dùng được
        là DrawCheckError `no_code`."""
        try:
            code = parse_drawn_reply(reply_text).code
        except IllustrationError as exc:
            raise DrawCheckError(DrawErrorKind.NO_CODE, _NO_CODE_MESSAGE) from exc
        return await self.check_code(code, req)

    async def check_code(self, code: str, req: CodeCheckRequest) -> CheckedDrawing:
        """Kiểm tên component rồi dựng thử `code` với kit của người gọi; không ghi gì, không thử lại.

        Chỉ dựng PNG (`gif=False`): tài sản dự án chỉ lưu PNG nên không cần render GIF.

        Lỗi là DrawCheckError: `wrong_name` khi hàm export không mang đúng `req.name`, còn lại theo
        chẩn đoán của bộ dựng (`syntax`, `render`, `kit`) kèm dòng và đoạn code quanh dòng.
        """
        if not code.strip():
            raise DrawCheckError(DrawErrorKind.NO_CODE, _NO_CODE_MESSAGE)
        exported = _EXPORT_NAME_RE.search(code)
        if exported is None:
            raise DrawCheckError(
                DrawErrorKind.WRONG_NAME, f"Code không có 'export function {req.name}(' ở đầu dòng.")
        if exported.group(1) != req.name:
            line = code.count("\n", 0, exported.start()) + 1
            raise DrawCheckError(
                DrawErrorKind.WRONG_NAME,
                f"AI đặt tên component là {exported.group(1)} — phải giữ tên {req.name}.",
                line, code_snippet(code, line))
        try:
            out = await self._library.render(
                "", req.name, code, kind_or_figure(req.kind), req.build.detail, kit=req.kit,
                views=req.build.views, parts=req.build.parts, states=req.build.state_ids,
                type_id=req.build.type_id, slots=req.build.slots, cells=req.build.cells, gif=False)
        except InvalidIllustrationError as exc:
            raise draw_check_error(code, exc.diagnostics) from exc
        return CheckedDrawing(code=code, rendered=out)


def _fix_turn(user: str, code: str, error: DrawCheckError) -> str:
    """Lượt "gửi lại kèm lỗi": code hỏng và lỗi có số dòng, như một lượt của vòng tự sửa."""
    text = error.message
    if error.line is not None and f"dòng {error.line}" not in text:
        text = f"dòng {error.line}: {text}"
    if error.kind == DrawErrorKind.NO_CODE or not code.strip():
        return malformed_turn(user, text)
    return failed_code_turn(user, code, text)
