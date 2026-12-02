"""Route của bộ vật liệu (api-gateway chuyển nguyên request tới đây).

Thân yêu cầu và trả về là JSON; lỗi là `{"error": "<thông báo>"}`, riêng xoá vật liệu đang dùng có thêm
`used_by`. Hợp đồng ở `docs/contracts/illustration-library-v1.md` (mục Vật liệu).
"""

from __future__ import annotations

import json
from typing import Any

from fastapi import APIRouter, Request, Response
from fastapi.responses import JSONResponse

from application.materials import Materials
from domain.material import (
    MaterialError,
    MaterialInUseError,
    MaterialNameTakenError,
    MaterialNotFoundError,
    NotSystemMaterialError,
    SystemMaterialError,
)

_NOT_JSON = "Thân yêu cầu không phải JSON hợp lệ"


def _error(status: int, message: str) -> JSONResponse:
    return JSONResponse({"error": message}, status_code=status)


def material_error(exc: MaterialError) -> JSONResponse:
    """Trạng thái HTTP và thân lỗi cho một lỗi của bộ vật liệu."""
    if isinstance(exc, MaterialInUseError):
        return JSONResponse(
            {"error": str(exc), "used_by": [u.to_json() for u in exc.used_by]}, status_code=409)
    if isinstance(exc, MaterialNameTakenError):
        return _error(409, str(exc))
    if isinstance(exc, MaterialNotFoundError):
        return _error(404, str(exc))
    if isinstance(exc, SystemMaterialError | NotSystemMaterialError):
        return _error(403, str(exc))
    # InvalidMaterialError: thân vi phạm một luật kiểm tra.
    return _error(400, str(exc))


async def _json(request: Request) -> tuple[bool, Any]:
    """`(True, thân đã giải mã)`, hoặc `(False, None)` khi thân không phải JSON."""
    try:
        return True, json.loads(await request.body())
    except ValueError:
        return False, None


def create_material_router(materials: Materials) -> APIRouter:
    router = APIRouter()

    @router.get("/v1/materials")
    async def list_materials():
        return {"materials": [m.to_json() for m in await materials.list()]}

    @router.post("/v1/admin/materials")
    async def create_material(request: Request):
        ok, body = await _json(request)
        if not ok:
            return _error(400, _NOT_JSON)
        try:
            created = await materials.create(body)
        except MaterialError as exc:
            return material_error(exc)
        return JSONResponse(created.to_json(), status_code=201)

    @router.put("/v1/admin/materials/{name}")
    async def update_material(name: str, request: Request):
        ok, body = await _json(request)
        if not ok:
            return _error(400, _NOT_JSON)
        try:
            return (await materials.update(name, body)).to_json()
        except MaterialError as exc:
            return material_error(exc)

    @router.delete("/v1/admin/materials/{name}")
    async def delete_material(name: str):
        try:
            await materials.delete(name)
        except MaterialError as exc:
            return material_error(exc)
        return Response(status_code=204)

    @router.post("/v1/admin/materials/{name}/reset")
    async def reset_material(name: str):
        try:
            return (await materials.reset(name)).to_json()
        except MaterialError as exc:
            return material_error(exc)

    return router
