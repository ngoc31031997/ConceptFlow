"""Route nội bộ của tài sản dự án: `/internal/v1/projects/{project_id}/assets…` (visual-service gọi).

Thân yêu cầu và trả về là JSON; lỗi là `{"error": "<thông báo>"}` với mã như route thư viện hình,
riêng code vẽ không qua kiểm là `422 {"error", "detail": {kind, message, line, snippet}}` và tài sản đổi
so với lúc chốt Sản xuất hình là `409 {"error", "code": "asset_changed", "assets"}`.
Hợp đồng ở `docs/contracts/storyboard-v1.md`; `production-check` và `snapshot` ở
`docs/contracts/asset-production-v1.md`.
"""

from __future__ import annotations

import base64
import json
import logging
from typing import Any

from fastapi import APIRouter, Request, Response
from fastapi.responses import JSONResponse
from pydantic import BaseModel, StrictInt, StrictStr, ValidationError

from adapters.http.illustrations import illustration_error
from application.project_assets import (
    AssetChangedError,
    ProductionCheckItem,
    ProjectAssets,
    SnapshotItem,
)
from domain.asset_types import asset_type
from domain.illustration import DrawCheckError, DrawErrorKind, IllustrationError
from domain.kit import InvalidKitError
from domain.project_asset import (
    DEFAULT_VIEWS,
    KIND_PROP,
    AssetArticulation,
    AssetContent,
    AssetInteraction,
    AssetInUseError,
    AssetNoArticulationError,
    AssetNoDetailError,
    AssetNotFoundError,
    AssetState,
    AssetStateError,
    BackdropLayer,
    BackdropLayout,
    ProjectAsset,
)

logger = logging.getLogger(__name__)


class _Body(BaseModel):
    """Thân tolerant: trường lạ bị bỏ, trường thiếu lấy mặc định, kiểu sai là "invalid JSON body"."""


class InteractionBody(_Body):
    verb: str = ""
    target: str = ""
    part: str = ""


class ArticulationBody(_Body):
    part: str = ""
    pivot: str = ""


class StateBody(_Body):
    state_id: str = ""
    description: str = ""
    #: Góc mà trạng thái được vẽ; thiếu hay rỗng = chỉ góc đầu (trạng thái đầu luôn ở mọi góc).
    views: list[str] | None = None


class ScaleBody(_Body):
    ref: str = ""
    ratio: float = 0.0


class ContentBody(_Body):
    slot: str = ""
    text: str = ""


class BackdropLayerBody(_Body):
    layer: str = ""
    description: str = ""


class BackdropLayoutBody(_Body):
    layers: list[BackdropLayerBody] | None = None
    horizon: str = ""
    free_zones: list[str] | None = None


class AssetBody(_Body):
    """Thân lập/sửa tài sản. `closest_view` trống lấy mặc định theo hạng; `views` thiếu là `["front"]` còn
    `views` rỗng bị từ chối. `detail_level` do máy tính, gửi lên thì bị bỏ qua.
    Có `type` thì `kind` và `group` do máy suy ra từ loại. `scale` thiếu là không so (`""`, 0);
    `backdrop_layout` thiếu hay `null` là chưa có bố cục."""

    concept_id: str = ""
    name: str = ""
    kind: str = KIND_PROP
    group: str = ""
    type: str = ""
    parent_asset_id: str = ""
    visual_rule_refs: list[str] | None = None
    states: list[StateBody] | None = None
    tier: str = "support"
    closest_view: str = ""
    interactions: list[InteractionBody] | None = None
    views: list[str] | None = None
    portrayal: str = ""
    appearance: str = ""
    scale: ScaleBody | None = None
    anchor: str = ""
    facing: str = ""
    content: list[ContentBody] | None = None
    backdrop_layout: BackdropLayoutBody | None = None
    must_not_imply: list[str] | None = None
    palette_tokens: list[str] | None = None
    expressions: list[str] | None = None
    articulation: list[ArticulationBody] | None = None
    base_illustration_id: str = ""
    units: list[str] | None = None
    to_library: bool = True
    library_folder_id: str = ""


class DrawBody(_Body):
    #: Kit của dự án; visual-service gửi kèm mỗi lần.
    kit: dict | None = None
    #: Phong cách tham chiếu của dự án: luật vẽ của nó vào prompt của bộ vẽ.
    ref_id: str = ""


class DrawErrorBody(_Body):
    kind: str = ""
    message: str = ""
    line: int | None = None
    snippet: str | None = None


class FixErrorBody(_Body):
    #: Code hỏng vừa nhận; rỗng khi câu trả lời không có code.
    code: str = ""
    error: DrawErrorBody | None = None


class PaletteColorBody(_Body):
    token: str = ""
    hex: str = ""


class DrawPromptBody(DrawBody):
    #: Bảng màu của ngôn ngữ hình ảnh đã chốt: mã hex của từng màu đi vào mô tả gửi AI vẽ.
    palette: list[PaletteColorBody] | None = None
    note: str = ""
    redraw: bool = False
    fix_error: FixErrorBody | None = None


class DrawCheckBody(DrawBody):
    #: Nguyên văn câu trả lời của AI.
    reply: str = ""


class DrawApplyBody(DrawBody):
    code: str = ""


class ApproveBody(_Body):
    project_name: str = ""
    ref_id: str = ""


class PairBody(_Body):
    """Một ô góc × trạng thái được hỏi ở `production-check`."""

    view: StrictStr
    state: StrictStr


class ProductionCheckAssetBody(_Body):
    asset_id: StrictStr
    parts: list[StrictStr] = []
    states: list[StrictStr] = []
    pairs: list[PairBody] = []


class ProductionCheckBody(_Body):
    """Thân `production-check`: thiếu `assets` hay mục không có `asset_id` là thân hỏng."""

    assets: list[ProductionCheckAssetBody]
    #: Bộ thông số vẽ của phong cách dự án, để dựng ảnh đo nền riêng; vắng thì các dòng chưa đo.
    kit: dict | None = None


class SnapshotAssetBody(_Body):
    asset_id: StrictStr
    version: StrictInt


class SnapshotBody(_Body):
    """Thân `snapshot`: `version` là số bản chốt Sản xuất hình; số phải là số nguyên JSON thật."""

    version: StrictInt
    assets: list[SnapshotAssetBody]


def _error(status: int, message: str) -> JSONResponse:
    return JSONResponse({"error": message}, status_code=status)


def _failure(exc: Exception) -> JSONResponse:
    """Lỗi nghiệp vụ thành mã HTTP; lỗi không lường trước được ghi log và trả 500, không nuốt."""
    if isinstance(exc, AssetChangedError):
        return JSONResponse(
            {"error": str(exc), "code": exc.code, "assets": exc.assets}, status_code=409)
    if isinstance(exc, DrawCheckError):
        return JSONResponse({"error": exc.message, "detail": exc.to_json()}, status_code=422)
    if isinstance(exc, AssetNotFoundError):
        return _error(404, str(exc))
    if isinstance(exc, AssetNoDetailError | AssetNoArticulationError | AssetInUseError):
        return JSONResponse({"error": str(exc), "code": exc.code}, status_code=409)
    if isinstance(exc, AssetStateError):
        return _error(409, str(exc))
    if isinstance(exc, IllustrationError | InvalidKitError):
        return illustration_error(exc)
    logger.exception("project asset route failed")
    return _error(500, f"lỗi không lường trước: {exc}")


async def _decode(request: Request, model: type[_Body]) -> Any:
    try:
        return model.model_validate(json.loads(await request.body() or b"{}"))
    except (ValueError, ValidationError):
        return None


def _palette(body: list[PaletteColorBody] | None) -> dict[str, str]:
    """Mã hex theo tên màu; màu thiếu tên hoặc mã thì bỏ, mô tả sẽ ghi màu đó là không có trong bảng."""
    return {c.token.strip(): c.hex.strip() for c in body or () if c.token.strip() and c.hex.strip()}


def _backdrop_layout(body: BackdropLayoutBody | None) -> BackdropLayout | None:
    if body is None:
        return None
    return BackdropLayout(
        layers=tuple(
            BackdropLayer(layer=item.layer, description=item.description) for item in body.layers or ()),
        horizon=body.horizon, free_zones=tuple(body.free_zones or ()))


def _asset_from(project_id: str, body: AssetBody) -> ProjectAsset:
    """Tài sản từ thân yêu cầu. Loại có trong danh mục quyết định `kind` ngay từ đây, để mặc định điểm đặt
    và hướng mặt của phông nền chỉ áp cho tài sản thật sự là phông nền."""
    scale = body.scale or ScaleBody()
    found = asset_type(body.type.strip())
    kind = found.kind if found is not None else body.kind
    return ProjectAsset(
        project_id=project_id, concept_id=body.concept_id, name=body.name, kind=kind, group=body.group,
        type=body.type, parent_asset_id=body.parent_asset_id,
        visual_rule_refs=tuple(body.visual_rule_refs or ()),
        states=tuple(
            AssetState(state_id=s.state_id, description=s.description, views=tuple(s.views or ()))
            for s in body.states or ()),
        tier=body.tier,
        closest_view=body.closest_view,
        interactions=tuple(
            AssetInteraction(verb=i.verb, target=i.target, part=i.part) for i in body.interactions or ()),
        views=DEFAULT_VIEWS if body.views is None else tuple(body.views),
        portrayal=body.portrayal, appearance=body.appearance, scale_ref=scale.ref, scale_ratio=scale.ratio,
        anchor=body.anchor, facing=body.facing,
        content=tuple(AssetContent(slot=c.slot, text=c.text) for c in body.content or ()),
        backdrop_layout=_backdrop_layout(body.backdrop_layout),
        must_not_imply=tuple(body.must_not_imply or ()),
        palette_tokens=tuple(body.palette_tokens or ()), expressions=tuple(body.expressions or ()),
        articulation=tuple(
            AssetArticulation(part=a.part, pivot=a.pivot) for a in body.articulation or ()),
        base_illustration_id=body.base_illustration_id, units=tuple(body.units or ()),
        to_library=body.to_library, library_folder_id=body.library_folder_id)


def _fix_error(body: FixErrorBody | None) -> tuple[str, DrawCheckError | None]:
    """Code hỏng và lỗi có cấu trúc của "gửi lại kèm lỗi"; lỗi thiếu loại hợp lệ hay thông báo là 400."""
    if body is None:
        return "", None
    err = body.error
    kinds = {k.value for k in DrawErrorKind}
    if err is None or err.kind not in kinds or not err.message.strip():
        raise IllustrationError(
            "fix_error cần error có kind (" + ", ".join(sorted(kinds)) + ") và message")
    return body.code, DrawCheckError(DrawErrorKind(err.kind), err.message, err.line, err.snippet)


def create_project_asset_router(assets: ProjectAssets) -> APIRouter:
    router = APIRouter()
    bad_json = _error(400, "invalid JSON body")
    base = "/internal/v1/projects/{project_id}/assets"

    @router.get(base)
    async def list_assets(project_id: str):
        try:
            return {"assets": [a.to_json() for a in await assets.list_assets(project_id)]}
        except Exception as exc:
            return _failure(exc)

    @router.get(base + "/code-check")
    async def code_check(project_id: str):
        try:
            return {"assets": await assets.code_check(project_id)}
        except Exception as exc:
            return _failure(exc)

    @router.post(base + "/production-check")
    async def production_check(project_id: str, request: Request):
        body = await _decode(request, ProductionCheckBody)
        if body is None:
            return bad_json
        items = [
            ProductionCheckItem(
                a.asset_id, tuple(a.parts), tuple(a.states), tuple((p.view, p.state) for p in a.pairs))
            for a in body.assets]
        try:
            return {"assets": await assets.production_check(project_id, items, body.kit)}
        except Exception as exc:
            return _failure(exc)

    @router.post(base + "/snapshot")
    async def snapshot(project_id: str, request: Request):
        body = await _decode(request, SnapshotBody)
        if body is None:
            return bad_json
        items = [SnapshotItem(a.asset_id, a.version) for a in body.assets]
        try:
            written = await assets.snapshot(project_id, body.version, items)
        except Exception as exc:
            return _failure(exc)
        return {"assets": [
            {"asset_id": a, "file_path": f, "preview_path": p} for a, f, p in written]}

    @router.post(base)
    async def create_asset(project_id: str, request: Request):
        body = await _decode(request, AssetBody)
        if body is None:
            return bad_json
        try:
            return JSONResponse(
                (await assets.create(_asset_from(project_id, body))).to_json(), status_code=201)
        except Exception as exc:
            return _failure(exc)

    @router.get(base + "/{asset_id}")
    async def get_asset(project_id: str, asset_id: str):
        try:
            return (await assets.get(project_id, asset_id)).to_json()
        except Exception as exc:
            return _failure(exc)

    @router.get(base + "/{asset_id}/preview")
    async def preview_asset(project_id: str, asset_id: str):
        try:
            png = await assets.preview(project_id, asset_id)
        except Exception as exc:
            return _failure(exc)
        return Response(png, media_type="image/png", headers={"Cache-Control": "private, no-cache"})

    @router.put(base + "/{asset_id}")
    async def update_asset(project_id: str, asset_id: str, request: Request):
        body = await _decode(request, AssetBody)
        if body is None:
            return bad_json
        try:
            return (await assets.update(project_id, asset_id, _asset_from(project_id, body))).to_json()
        except Exception as exc:
            return _failure(exc)

    @router.delete(base + "/{asset_id}")
    async def delete_asset(project_id: str, asset_id: str):
        try:
            await assets.delete(project_id, asset_id)
        except Exception as exc:
            return _failure(exc)
        return Response(status_code=204)

    @router.post(base + "/{asset_id}/draw-prompt")
    async def draw_prompt(project_id: str, asset_id: str, request: Request):
        body = await _decode(request, DrawPromptBody)
        if body is None:
            return bad_json
        try:
            fix_code, fix_error = _fix_error(body.fix_error)
            system, user = await assets.draw_prompt(
                project_id, asset_id, body.kit, body.ref_id, palette=_palette(body.palette),
                note=body.note, redraw=body.redraw, fix_code=fix_code, fix_error=fix_error)
        except Exception as exc:
            return _failure(exc)
        return {"system": system, "user": user}

    @router.post(base + "/{asset_id}/draw-check")
    async def draw_check(project_id: str, asset_id: str, request: Request):
        body = await _decode(request, DrawCheckBody)
        if body is None:
            return bad_json
        try:
            result = await assets.draw_check(project_id, asset_id, body.kit, body.ref_id, body.reply)
        except Exception as exc:
            return _failure(exc)
        checked = result.checked
        return {
            "code": checked.code,
            "png_base64": base64.b64encode(checked.rendered.png).decode("ascii"),
            "warnings": [w.to_json() for w in checked.rendered.warnings],
            "own_background": result.background.own_background,
            "coverage": result.background.coverage,
        }

    @router.post(base + "/{asset_id}/draw-apply")
    async def draw_apply(project_id: str, asset_id: str, request: Request):
        body = await _decode(request, DrawApplyBody)
        if body is None:
            return bad_json
        try:
            return (await assets.draw_apply(
                project_id, asset_id, body.kit, body.ref_id, body.code)).to_json()
        except Exception as exc:
            return _failure(exc)

    @router.post(base + "/{asset_id}/approve")
    async def approve_asset(project_id: str, asset_id: str, request: Request):
        body = await _decode(request, ApproveBody)
        if body is None:
            return bad_json
        try:
            return (await assets.approve(project_id, asset_id, body.project_name, body.ref_id)).to_json()
        except Exception as exc:
            return _failure(exc)

    @router.post(base + "/{asset_id}/unapprove")
    async def unapprove_asset(project_id: str, asset_id: str):
        try:
            return (await assets.unapprove(project_id, asset_id)).to_json()
        except Exception as exc:
            return _failure(exc)

    return router
