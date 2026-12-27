"""Tài sản của dự án ở bước Storyboard: lập, sửa, vẽ, duyệt và đưa vào thư viện hình.

Vẽ tài sản là ba bước rời: dựng prompt, kiểm và dựng thử câu trả lời của AI, áp dụng code đã kiểm.
Rendering không gọi model cho tài sản; visual-service giữ việc gọi AI qua lượt chạy.

Rendering không biết shot nào dùng tài sản: việc từ chối xoá tài sản đang được shot dùng thuộc về
visual-service, nơi giữ các shot. Rendering chỉ từ chối xoá tài sản đang là mốc cỡ (`scale_ref`) của tài sản
khác, vì cả hai đều nằm ở đây.

Ở bước Sản xuất hình, rendering chỉ kiểm code đang lưu theo danh sách bộ phận, trạng thái và ô góc × trạng
thái visual-service gửi tới, và chép code cùng ảnh hiện tại ra bộ file cố định của một bản chốt. Xem ADR-0062.
"""

from __future__ import annotations

import asyncio
import re
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Protocol

from application.illustration_drawer import (
    CheckedDrawing,
    CodeCheckRequest,
    CodePromptRequest,
    IllustrationDrawer,
)
from application.illustration_library import IllustrationLibrary
from application.illustration_ports import RenderedIllustration
from domain.asset_background import BackgroundMeasure, measure_own_background
from domain.drawer_prompts import build_for_asset
from domain.illustration import (
    CodeFinding,
    DrawCheckError,
    FolderTakenError,
    Illustration,
    IllustrationError,
    IllustrationFolder,
    IllustrationKind,
    IllustrationStatus,
    RefStyleRequiredError,
    kind_or_figure,
    normalize_tags,
    rename_export,
    validate_illustration_name,
)
from domain.illustration_style import PART_NAME_RE, PART_RE, check_style, is_person_body_part, wraps_person
from domain.kit import validate_kit
from domain.project_asset import (
    ANGLES,
    PROJECT_FOLDER_ID,
    PROJECT_FOLDER_NAME,
    PROJECT_SHORT_ID_LEN,
    AssetInUseError,
    AssetNotFoundError,
    AssetStateError,
    AssetStatus,
    ProjectAsset,
    apply_edit,
    describe_for_drawing,
    ensure_can_approve,
    ensure_can_draw,
    normalize_asset,
    validate_asset_id,
    validate_project_id,
)


class ProjectAssetRepoPort(Protocol):
    async def list_assets(self, project_id: str) -> list[ProjectAsset]: ...

    async def get_asset(self, project_id: str, asset_id: str) -> ProjectAsset:
        """Ném AssetNotFoundError khi không có."""

    async def create_asset(self, asset: ProjectAsset) -> ProjectAsset:
        """Cấp mã `AST-<TÊN>-<số>` từ bộ đếm theo dự án rồi lưu thành `planned`."""

    async def update_asset(self, asset: ProjectAsset) -> ProjectAsset: ...

    async def delete_asset(self, project_id: str, asset_id: str) -> None: ...


class ProjectAssetFilesPort(Protocol):
    def save(self, project_id: str, asset_id: str, version: int, png: bytes) -> str:
        """Ghi PNG của một phiên bản (file tạm rồi đổi tên), trả đường dẫn."""

    def read(self, path: str) -> bytes: ...

    def remove(self, project_id: str, asset_id: str) -> None:
        """Xoá thư mục ảnh của tài sản; không có thì không phải lỗi."""


class AssetProductionFilesPort(Protocol):
    def write_version(
        self, project_id: str, version: int, items: Sequence[tuple[str, str, bytes]],
    ) -> list[tuple[str, str, str]]:
        """Ghi `(asset_id, code, png)` thành bộ file của bản chốt `version` (thư mục tạm rồi đổi tên), thay
        bộ file cùng số đã có; trả `(asset_id, file_path, preview_path)` tính từ thư mục dự án."""


def _short_project_id(project_id: str) -> str:
    return re.sub(r"[^A-Za-z0-9]", "", project_id)[:PROJECT_SHORT_ID_LEN]


CODE_NOT_DRAWN = "not_drawn"
CODE_OK = "ok"
CODE_HAS_ERRORS = "has_errors"


@dataclass(frozen=True)
class CodeReading:
    """Code đang lưu của một tài sản đọc theo luật style của chính nó.

    `status` là `not_drawn` (chưa có code), `ok` hoặc `has_errors`; `errors` là thông báo của luật;
    `named_parts` là tên các `<Part name=…>` có trong code.
    """

    status: str
    errors: tuple[str, ...]
    named_parts: frozenset[str]
    code: str

    def has_part(self, name: str) -> bool:
        """Bộ phận `name` có trong code: một `<Part name>` cùng tên, hay một bộ phận cơ thể mà `<Person>`
        của code đã dựng sẵn."""
        return name in self.named_parts or (wraps_person(self.code) and is_person_body_part(name))

    def has_string(self, value: str) -> bool:
        """`value` có xuất hiện dạng chuỗi (nháy đơn, nháy kép hay backtick) trong code không."""
        return re.search(rf"['\"`]{re.escape(value)}['\"`]", self.code) is not None

    def has_state(self, state: str) -> bool:
        """Mã trạng thái `state` có xuất hiện dạng chuỗi trong code không."""
        return self.has_string(state)

    def has_pair(self, view: str, state: str, view_count: int, state_count: int) -> bool:
        """Ô `(view, state)` có trong code theo kiểm tĩnh: tài sản chỉ có một góc hoặc code có chuỗi góc,
        và tài sản chỉ có một trạng thái hoặc code có chuỗi trạng thái. Cùng cách nhận nhánh của luật G1,
        G2; không chứng minh được có nhánh riêng cho từng cặp. Chưa có code thì không ô nào có."""
        if self.status == CODE_NOT_DRAWN:
            return False
        return ((view_count < 2 or self.has_string(view))
                and (state_count < 2 or self.has_string(state)))

    def missing_pairs(
        self, pairs: Sequence[tuple[str, str]], asset: ProjectAsset,
    ) -> list[dict]:
        """Các ô `{view, state}` của `pairs` mà code của `asset` không có (`has_pair`)."""
        return [
            {"view": view, "state": state} for view, state in pairs
            if not self.has_pair(view, state, len(asset.views), len(asset.states))]

    def missing_layers(self, asset: ProjectAsset) -> list[str]:
        """Lớp khai trong bố cục phông mà code không có chuỗi tên lớp; tài sản không có bố cục thì rỗng."""
        if asset.backdrop_layout is None:
            return []
        return [
            layer.layer for layer in asset.backdrop_layout.layers
            if self.status == CODE_NOT_DRAWN or not self.has_string(layer.layer)]


def _asset_parts_and_states(asset: ProjectAsset) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """Bộ phận (gồm ô chữ) và trạng thái mà luật style đòi ở tài sản; nền không có cả hai."""
    build = build_for_asset(asset)
    if asset.draw_kind != IllustrationKind.FIGURE:
        return (), ()
    return tuple(build.parts), tuple(build.state_ids)


def read_code(asset: ProjectAsset) -> CodeReading:
    """Kiểm code đang lưu bằng `check_style` (bộ phận, góc nhìn, trạng thái, loại của chính tài sản) và đọc
    tên các Part trong code; không gọi model, không ghi gì. Dùng chung cho `code-check` và `production-check`.
    """
    if not asset.code.strip():
        return CodeReading(CODE_NOT_DRAWN, (), frozenset(), "")
    build = build_for_asset(asset)
    parts, states = _asset_parts_and_states(asset)
    errors, _ = check_style(
        asset.code, kind_or_figure(asset.draw_kind), build.detail, None, parts, build.views, states,
        build.type_id, build.slots)
    tags = (PART_NAME_RE.search(t.group(1)) for t in PART_RE.finditer(asset.code))
    named = frozenset(next(g for g in m.groups() if g) for m in tags if m)
    texts = tuple(e.text() for e in errors)
    return CodeReading(CODE_HAS_ERRORS if texts else CODE_OK, texts, named, asset.code)


def _asset_cells(asset: ProjectAsset) -> tuple[tuple[str, str], ...]:
    """Các ô góc × trạng thái được khai của tài sản; nền không có ô nào."""
    if asset.draw_kind != IllustrationKind.FIGURE:
        return ()
    return build_for_asset(asset).cells


def _code_check_row(asset: ProjectAsset) -> dict:
    parts, states = _asset_parts_and_states(asset)
    cells = _asset_cells(asset)
    reading = read_code(asset)
    pairs_missing = reading.missing_pairs(cells, asset)
    return {
        "asset_id": asset.asset_id, "status": reading.status,
        "parts": {"found": sum(1 for p in parts if reading.has_part(p)), "required": len(parts)},
        "states": {"found": sum(1 for s in states if reading.has_state(s)), "required": len(states)},
        "pairs": {"found": len(cells) - len(pairs_missing), "required": len(cells)},
        "pairs_missing": pairs_missing, "layers_missing": reading.missing_layers(asset),
        "errors": list(reading.errors),
    }


@dataclass(frozen=True)
class ProductionCheckItem:
    """Một tài sản cần kiểm ở bước Sản xuất hình: bộ phận, trạng thái và ô `(view, state)` mà các tài liệu
    đã chốt đòi; `pairs` rỗng thì không kiểm ô."""

    asset_id: str
    parts: tuple[str, ...] = ()
    states: tuple[str, ...] = ()
    pairs: tuple[tuple[str, str], ...] = ()


def _parts_missing(reading: CodeReading, asset: ProjectAsset, parts: Sequence[str]) -> list[str]:
    """Bộ phận được hỏi mà code của `asset` không có.

    Hình cần một `<Part name>` cùng tên. Phông không dùng `<Part>`: mỗi lớp sâu là một nhánh theo tên lớp
    (`layer === 'far'`), nên bộ phận của phông có khi tên đó xuất hiện dạng chuỗi trong code, cùng cách
    `missing_layers` nhận lớp ở bước Storyboard.
    """
    if asset.draw_kind == IllustrationKind.BACKDROP:
        return [p for p in parts if not reading.has_string(p)]
    return [p for p in parts if not reading.has_part(p)]


def _states_missing(reading: CodeReading, asset: ProjectAsset, states: Sequence[str]) -> list[str]:
    """Trạng thái được hỏi mà code của `asset` không có dạng chuỗi.

    Phông chỉ khai một trạng thái thì code vẽ đúng trạng thái đó mà không cần nhánh hay chuỗi tên, như luật
    style ở bước Storyboard (phông không bị đòi trạng thái); trạng thái được hỏi mà phông không khai vẫn
    phải có trong code.
    """
    declared = {s.state_id for s in asset.states}
    single_backdrop_state = asset.draw_kind == IllustrationKind.BACKDROP and len(declared) < 2
    return [
        s for s in states
        if not (single_backdrop_state and s in declared) and not reading.has_state(s)]


def _production_check_row(asset: ProjectAsset | None, item: ProductionCheckItem) -> dict:
    if asset is None:
        return {
            "asset_id": item.asset_id, "found": False, "version": 0, "asset_status": "", "code_status": "",
            "style_errors": [], "parts_missing": [], "states_missing": [], "pairs_missing": [],
        }
    reading = read_code(asset)
    return {
        "asset_id": asset.asset_id, "found": True, "version": asset.version,
        "asset_status": asset.status.value, "code_status": reading.status,
        "style_errors": list(reading.errors),
        "parts_missing": _parts_missing(reading, asset, item.parts),
        "states_missing": _states_missing(reading, asset, item.states),
        "pairs_missing": reading.missing_pairs(item.pairs, asset),
    }


#: Màu nền của ảnh dựng để đo nền riêng của tài sản: trong suốt, để chỉ còn điểm ảnh tài sản tự vẽ.
TRANSPARENT_BACKGROUND = "transparent"


def own_background_warning(measure: BackgroundMeasure) -> str:
    """Cảnh báo cho tài sản tự vẽ nền riêng: trong shot nó hiện thành một tấm thẻ dán lên phông."""
    return (
        f"tài sản tự vẽ nền/tấm riêng phủ kín hộp của nó (độ phủ {round(measure.coverage * 100)}%): "
        "trong shot nó sẽ hiện như một tấm thẻ dán lên phông; hãy bỏ tấm nền, chỉ vẽ phần hình")


@dataclass(frozen=True)
class AssetDrawCheck:
    """Kết quả kiểm một câu trả lời vẽ: code đã qua kiểm với ảnh dựng thử, và phép đo nền riêng của hình."""

    checked: CheckedDrawing
    background: BackgroundMeasure


@dataclass(frozen=True)
class SnapshotItem:
    """Một tài sản của bản chốt Sản xuất hình và phiên bản code mà visual-service đã kiểm."""

    asset_id: str
    version: int


class AssetChangedError(IllustrationError):
    """Tài sản của bản chốt không còn như lúc visual-service đọc (mất, chưa có code hay ảnh, đổi phiên bản).

    `assets` là `[{asset_id, expected, actual}]`; `actual` là 0 khi tài sản không còn.
    """

    code = "asset_changed"

    def __init__(self, assets: list[dict]) -> None:
        self.assets = assets
        names = ", ".join(a["asset_id"] for a in assets)
        super().__init__(
            f"Tài sản đã đổi so với lúc đọc: {names}. Tải lại bước Sản xuất hình rồi chốt lại.")


class ProjectAssets:
    def __init__(
        self, repo: ProjectAssetRepoPort, files: ProjectAssetFilesPort, library: IllustrationLibrary,
        drawer: IllustrationDrawer, production: AssetProductionFilesPort,
    ) -> None:
        self._repo = repo
        self._files = files
        self._library = library
        self._drawer = drawer
        self._production = production

    # --- đọc, lập, sửa, xoá ---

    async def list_assets(self, project_id: str) -> list[ProjectAsset]:
        validate_project_id(project_id)
        return await self._repo.list_assets(project_id)

    async def get(self, project_id: str, asset_id: str) -> ProjectAsset:
        validate_project_id(project_id)
        validate_asset_id(asset_id)
        return await self._repo.get_asset(project_id, asset_id)

    async def preview(self, project_id: str, asset_id: str) -> bytes:
        """PNG xem trước hiện tại; ném AssetNotFoundError khi tài sản chưa có ảnh hoặc file đã mất."""
        asset = await self.get(project_id, asset_id)
        if not asset.preview_path:
            raise AssetNotFoundError()
        try:
            return await asyncio.to_thread(self._files.read, asset.preview_path)
        except FileNotFoundError as exc:
            raise AssetNotFoundError() from exc

    async def create(self, asset: ProjectAsset) -> ProjectAsset:
        """Lập tài sản mới ở `planned`; mã do máy cấp."""
        asset = normalize_asset(asset)
        await self._check_base(asset)
        await self._check_parent(asset)
        await self._check_targets(asset)
        await self._check_scale(asset)
        return await self._repo.create_asset(asset)

    async def update(self, project_id: str, asset_id: str, edited: ProjectAsset) -> ProjectAsset:
        existing = await self.get(project_id, asset_id)
        merged = apply_edit(existing, edited.with_(project_id=project_id))
        await self._check_base(merged)
        await self._check_parent(merged)
        await self._check_targets(merged)
        await self._check_scale(merged)
        return await self._repo.update_asset(merged)

    async def delete(self, project_id: str, asset_id: str) -> None:
        """Xoá tài sản và ảnh xem trước. Hình đã đưa vào thư viện được giữ. Tài sản đang là mốc cỡ của tài
        sản khác thì không xoá (AssetInUseError), không tự xoá cỡ của các tài sản đó."""
        await self.get(project_id, asset_id)
        users = [a for a in await self._repo.list_assets(project_id) if a.scale_ref == asset_id]
        if users:
            raise AssetInUseError(asset_id, users)
        await self._repo.delete_asset(project_id, asset_id)
        await asyncio.to_thread(self._files.remove, project_id, asset_id)

    async def code_check(self, project_id: str) -> list[dict]:
        """Kiểm code đang lưu của mọi tài sản theo luật style (bộ phận, góc nhìn, trạng thái, loại);
        không vẽ lại, không gọi model, không ghi gì.

        Mỗi dòng: `asset_id`, `status` (`not_drawn` khi chưa có code, `ok`, `has_errors`), `parts`,
        `states` và `pairs` (ô góc × trạng thái được khai) dạng `{found, required}`, `pairs_missing` là các
        ô `{view, state}` code không có, `layers_missing` là lớp của bố cục phông code không có chuỗi tên,
        `errors` là thông báo của luật. Nền không có bộ phận, trạng thái và ô nên `required` là 0. Ô và lớp
        thiếu chỉ là dữ liệu cho cảnh báo, không vào `errors`.
        """
        validate_project_id(project_id)
        return [_code_check_row(a) for a in await self._repo.list_assets(project_id)]

    # --- sản xuất hình ---

    async def production_check(
        self, project_id: str, items: Sequence[ProductionCheckItem], kit: dict | None = None,
    ) -> list[dict]:
        """Kiểm code đang lưu của từng tài sản được hỏi; không gọi model, không ghi gì.

        Mỗi dòng: `asset_id`, `found`, `version`, `asset_status`, `code_status` và `style_errors` (cùng
        luật với `code_check`), `parts_missing` (bộ phận được hỏi mà code không có `<Part name>`,
        với phông là tên lớp; xem `_parts_missing`), `states_missing` (trạng thái được hỏi không xuất hiện
        dạng chuỗi trong code; xem `_states_missing`), `pairs_missing` (ô
        `{view, state}` được hỏi mà code không có, theo `CodeReading.has_pair`). Tài sản không có
        trong dự án thì `found` là false, các trường khác rỗng hoặc 0. Mã tài sản sai dạng hay góc của ô
        ngoài từ vựng góc là IllustrationError.

        Mỗi dòng còn có `own_background` và `coverage`: phép đo "tài sản tự vẽ nền riêng" (xem
        `measure_background`) trên ảnh dựng nền trong suốt bằng `kit`. Nền luôn là false và 0; hình có code
        qua luật style và có `kit` thì được đo; còn lại (không tìm thấy, chưa vẽ, code có lỗi, không có
        `kit`) cả hai là None, nghĩa là chưa đo.
        """
        validate_project_id(project_id)
        for item in items:
            validate_asset_id(item.asset_id)
            for view, _state in item.pairs:
                if view not in ANGLES:
                    raise IllustrationError(
                        f'ô "{view}" của {item.asset_id} không hợp lệ: góc phải là một trong '
                        f'{", ".join(ANGLES)}')
        valid_kit = validate_kit(kit) if kit is not None else None
        assets = {a.asset_id: a for a in await self._repo.list_assets(project_id)}
        rows = [_production_check_row(assets.get(i.asset_id), i) for i in items]
        for row in rows:
            asset = assets.get(row["asset_id"])
            measure = None
            if asset is not None and asset.draw_kind == IllustrationKind.BACKDROP:
                measure = BackgroundMeasure(False, 0.0)
            elif asset is not None and row["code_status"] == CODE_OK and valid_kit is not None:
                measure = await self.measure_background(asset, asset.code, valid_kit)
            row["own_background"] = measure.own_background if measure is not None else None
            row["coverage"] = measure.coverage if measure is not None else None
        return rows

    async def measure_background(self, asset: ProjectAsset, code: str, kit: dict) -> BackgroundMeasure:
        """Đo `code` của `asset` có tự vẽ nền riêng không, trên ảnh dựng nền trong suốt ở trạng thái và góc
        đầu tiên của tài sản; không ghi gì.

        Nền không có nền riêng để đo nên luôn là (false, 0) và không dựng. Bộ dựng dùng chung bộ nhớ tạm
        của xem trước nên cùng code, kit, trạng thái và góc không dựng lại.
        Code bị bộ dựng từ chối là InvalidIllustrationError; bộ dựng không chạy được là
        RendererUnavailableError.
        """
        if asset.draw_kind == IllustrationKind.BACKDROP:
            return BackgroundMeasure(False, 0.0)
        build = build_for_asset(asset)
        out = await self._library.render(
            "", asset.name, code, IllustrationKind.FIGURE, build.detail, kit=kit, views=build.views[:1],
            parts=build.parts, states=build.state_ids[:1], type_id=build.type_id, slots=build.slots,
            gif=False, background=TRANSPARENT_BACKGROUND)
        return await asyncio.to_thread(measure_own_background, out.png)

    async def snapshot(
        self, project_id: str, version: int, items: Sequence[SnapshotItem],
    ) -> list[tuple[str, str, str]]:
        """Chép code và ảnh xem trước hiện tại của các tài sản ra bộ file của bản chốt `version`.

        Mọi tài sản phải có thật, có code và ảnh, và đang ở đúng phiên bản được nêu; có mục sai thì ném
        AssetChangedError và không ghi gì. Số bản chốt không nguyên dương, mã sai dạng hay trùng mã là
        IllustrationError. Trả `(asset_id, file_path, preview_path)` tính từ `/shared/{project_id}/`.
        """
        validate_project_id(project_id)
        if version < 1:
            raise IllustrationError(f"số bản chốt phải nguyên dương: {version}")
        seen: set[str] = set()
        for item in items:
            validate_asset_id(item.asset_id)
            if item.asset_id in seen:
                raise IllustrationError(f"tài sản {item.asset_id} có hai lần trong bản chốt")
            seen.add(item.asset_id)
        assets = {a.asset_id: a for a in await self._repo.list_assets(project_id)}
        changed: list[dict] = []
        files: list[tuple[str, str, bytes]] = []
        for item in items:
            asset = assets.get(item.asset_id)
            png = await self._snapshot_preview(asset) if asset is not None else None
            if asset is None or not asset.code.strip() or png is None or asset.version != item.version:
                changed.append({
                    "asset_id": item.asset_id, "expected": item.version,
                    "actual": asset.version if asset is not None else 0})
                continue
            files.append((asset.asset_id, asset.code, png))
        if changed:
            raise AssetChangedError(changed)
        return await asyncio.to_thread(self._production.write_version, project_id, version, files)

    async def _snapshot_preview(self, asset: ProjectAsset) -> bytes | None:
        """PNG xem trước hiện tại của tài sản, hoặc None khi tài sản chưa có ảnh hay file đã mất."""
        if not asset.preview_path:
            return None
        try:
            return await asyncio.to_thread(self._files.read, asset.preview_path)
        except FileNotFoundError:
            return None

    # --- vẽ ---

    async def draw_prompt(
        self, project_id: str, asset_id: str, kit: object, ref_id: str, *, palette: Mapping[str, str],
        note: str = "", redraw: bool = False, fix_code: str = "", fix_error: DrawCheckError | None = None,
    ) -> tuple[str, str]:
        """Prompt hệ thống và lượt người dùng để vẽ tài sản; không gọi model, không ghi gì.

        Vẽ lần đầu cần chi tiết (AssetNoDetailError); vẽ lại cần code đang có (AssetStateError) và đưa
        code đó cùng `note` vào prompt. `fix_error` nối code hỏng `fix_code` và lỗi của nó vào prompt,
        cho cả lần vẽ đầu và vẽ lại. `palette` là mã hex theo tên màu của bảng màu dự án.
        """
        asset, _ = await self._drawing_inputs(project_id, asset_id, kit, ref_id)
        if redraw and not asset.code.strip():
            raise AssetStateError("tài sản chưa có hình để vẽ lại — hãy vẽ trước")
        if not redraw:
            ensure_can_draw(asset)
        base_code, base_label = await self._base_reference(asset)
        names = {a.asset_id: a.name for a in await self._repo.list_assets(project_id)}
        return await self._drawer.code_prompt(CodePromptRequest(
            description=describe_for_drawing(asset, names, palette), name=asset.name, ref_id=ref_id,
            kind=asset.draw_kind, build=build_for_asset(asset),
            current_code=asset.code if redraw else "", note=note, base_code=base_code,
            base_label=base_label, fix_code=fix_code, fix_error=fix_error))

    async def draw_check(
        self, project_id: str, asset_id: str, kit: object, ref_id: str, reply: str,
    ) -> AssetDrawCheck:
        """Rút code khỏi câu trả lời của AI, kiểm và dựng thử, rồi đo hình có tự vẽ nền riêng không
        (`measure_background`); không ghi gì. Hình tự vẽ nền riêng thì thêm một cảnh báo vào
        `checked.rendered.warnings`. Lỗi của câu trả lời là DrawCheckError."""
        asset, valid_kit = await self._drawing_inputs(project_id, asset_id, kit, ref_id)
        checked = await self._drawer.check_reply(reply, self._check_request(asset, valid_kit))
        measure = await self.measure_background(asset, checked.code, valid_kit)
        if measure.own_background:
            checked.rendered.warnings.append(CodeFinding(own_background_warning(measure)))
        return AssetDrawCheck(checked, measure)

    async def draw_apply(
        self, project_id: str, asset_id: str, kit: object, ref_id: str, code: str,
    ) -> ProjectAsset:
        """Kiểm và dựng lại `code`, lưu ảnh của phiên bản mới, tăng `version`, tài sản về `drawn`.

        Không tin kết quả kiểm trước đó; code không qua là DrawCheckError và không ghi gì. Lần vẽ đầu
        (tài sản chưa có code) vẫn cần chi tiết.
        """
        asset, valid_kit = await self._drawing_inputs(project_id, asset_id, kit, ref_id)
        if not asset.code.strip():
            ensure_can_draw(asset)
        checked = await self._drawer.check_code(code, self._check_request(asset, valid_kit))
        version = asset.version + 1
        path = await asyncio.to_thread(
            self._files.save, project_id, asset_id, version, checked.rendered.png)
        return await self._repo.update_asset(asset.with_(
            code=checked.code, version=version, preview_path=path, status=AssetStatus.DRAWN,
            warnings=tuple(checked.rendered.warnings)))

    async def _drawing_inputs(
        self, project_id: str, asset_id: str, kit: object, ref_id: str,
    ) -> tuple[ProjectAsset, dict]:
        """Tài sản, kit đã kiểm và phong cách tham chiếu bắt buộc, chung cho ba bước vẽ."""
        asset = await self.get(project_id, asset_id)
        valid_kit = validate_kit(kit)
        if not ref_id:
            raise RefStyleRequiredError()
        return asset, valid_kit

    @staticmethod
    def _check_request(asset: ProjectAsset, kit: dict) -> CodeCheckRequest:
        return CodeCheckRequest(
            name=asset.name, kit=kit, kind=asset.draw_kind, build=build_for_asset(asset))

    async def _check_base(self, asset: ProjectAsset) -> None:
        """Hình gốc phải có trong thư viện và cùng loại bộ vẽ với tài sản."""
        if not asset.base_illustration_id:
            return
        base = await self._library.get(asset.base_illustration_id)
        if base.kind != asset.draw_kind:
            raise IllustrationError(
                f"hình gốc {base.name} là {base.kind.value}, tài sản {asset.kind} vẽ bằng bộ vẽ "
                f"{asset.draw_kind.value}: phải cùng loại bộ vẽ")

    async def _check_parent(self, asset: ProjectAsset) -> None:
        """`parent_asset_id` phải là mã của một tài sản khác trong cùng dự án."""
        if not asset.parent_asset_id:
            return
        known = {a.asset_id for a in await self._repo.list_assets(asset.project_id)} - {asset.asset_id}
        if asset.parent_asset_id not in known:
            raise IllustrationError(
                f'parent_asset_id "{asset.parent_asset_id}" không phải tài sản khác của dự án này')

    async def _check_targets(self, asset: ProjectAsset) -> None:
        """Mỗi `target` không trống của thao tác phải là mã của một tài sản khác trong cùng dự án."""
        targets = {i.target for i in asset.interactions if i.target}
        if not targets:
            return
        known = {a.asset_id for a in await self._repo.list_assets(asset.project_id)} - {asset.asset_id}
        for interaction in asset.interactions:
            if interaction.target and interaction.target not in known:
                raise IllustrationError(
                    f'target "{interaction.target}" của thao tác "{interaction.verb}" không phải tài sản '
                    "khác của dự án này")

    async def _check_scale(self, asset: ProjectAsset) -> None:
        """`scale_ref` không trống phải là mã của một tài sản khác trong cùng dự án."""
        if not asset.scale_ref:
            return
        if asset.scale_ref == asset.asset_id:
            raise IllustrationError("scale.ref không được là chính tài sản này")
        known = {a.asset_id for a in await self._repo.list_assets(asset.project_id)} - {asset.asset_id}
        if asset.scale_ref not in known:
            raise IllustrationError(f'scale.ref "{asset.scale_ref}" không phải tài sản khác của dự án này')

    async def _base_reference(self, asset: ProjectAsset) -> tuple[str, str]:
        """Code và nhãn của hình gốc làm Hình mẫu; hình có sẵn của kit không có code thì không dùng được."""
        if not asset.base_illustration_id:
            return "", ""
        base = await self._library.get(asset.base_illustration_id)
        return base.code, f"{base.name} — {base.title}"

    # --- duyệt ---

    async def approve(self, project_id: str, asset_id: str, project_name: str, ref_id: str) -> ProjectAsset:
        """Duyệt một tài sản đã vẽ; nếu `to_library` thì đưa hình vào thư viện."""
        asset = await self.get(project_id, asset_id)
        ensure_can_approve(asset)
        library_id = asset.library_illustration_id
        if asset.to_library:
            library_id = await self._to_library(asset, project_name, ref_id)
        return await self._repo.update_asset(
            asset.with_(status=AssetStatus.APPROVED, library_illustration_id=library_id))

    async def unapprove(self, project_id: str, asset_id: str) -> ProjectAsset:
        """Bỏ duyệt, về `drawn`. Hình đã vào thư viện được giữ nguyên."""
        asset = await self.get(project_id, asset_id)
        if asset.status != AssetStatus.APPROVED:
            raise AssetStateError("tài sản chưa được duyệt")
        return await self._repo.update_asset(asset.with_(status=AssetStatus.DRAWN))

    async def _library_folder(self, asset: ProjectAsset) -> str:
        """Thư mục đích; thư mục mặc định "Từ dự án" được tạo khi chưa có."""
        folder_id = asset.library_folder_id or PROJECT_FOLDER_ID
        if folder_id != PROJECT_FOLDER_ID:
            await self._library.writable_folder(folder_id)
            return folder_id
        if not any(f.id == folder_id for f in await self._library.folders()):
            try:
                await self._library.create_folder(
                    IllustrationFolder(id=folder_id, name=PROJECT_FOLDER_NAME,
                                       description="hình do các dự án vẽ và duyệt"))
            except FolderTakenError:
                pass  # một lần duyệt khác vừa tạo thư mục này
        return folder_id

    async def _to_library(self, asset: ProjectAsset, project_name: str, ref_id: str) -> str:
        """Tạo (hoặc cập nhật, nếu tài sản đã đưa vào trước đó) hình thư viện từ code và ảnh của tài sản.

        Tên hàm export là `{tên}{8 ký tự đầu của mã dự án}` để không đụng hình cùng tên của dự án khác,
        còn tiêu đề là `{tên}-{8 ký tự đầu}`.
        """
        folder_id = await self._library_folder(asset)
        short = _short_project_id(asset.project_id)
        lib_name = f"{asset.name}{short}"
        validate_illustration_name(lib_name)
        code, usage = rename_export(asset.code, "", lib_name)
        png = await asyncio.to_thread(self._files.read, asset.preview_path)
        description = f"{asset.portrayal} (tài sản của dự án {project_name.strip() or asset.project_id})"
        row = Illustration(
            name=lib_name, title=f"{asset.name}-{short}", folder_id=folder_id,
            tags=normalize_tags(["du-an", asset.concept_id]), description=description, usage=usage,
            code=code, kind=asset.draw_kind, ref_id=ref_id,
            detail_level=asset.detail_level, status=IllustrationStatus.APPROVED, version=1,
            warnings=asset.warnings)
        out = RenderedIllustration(ok=True, png=png)
        existing = await self._existing_library_row(asset)
        if existing is None:
            saved = await self._library.repo.create_illustration(row)
        else:
            saved = await self._library.repo.update_illustration(row.with_(
                id=existing.id, version=existing.version + 1))
        await self._library.save_preview(saved.id, saved.version, out)
        return saved.id

    async def _existing_library_row(self, asset: ProjectAsset) -> Illustration | None:
        if not asset.library_illustration_id:
            return None
        try:
            row = await self._library.get(asset.library_illustration_id)
        except IllustrationError:
            return None  # hình đã bị Creator xoá khỏi thư viện: tạo lại
        return None if row.read_only else row
