"""Route của hướng dẫn bộ vẽ (api-gateway chuyển nguyên request tới đây).

Lỗi là `{"error": "<thông báo>"}`. Hợp đồng ở `docs/contracts/illustration-library-v1.md` (mục Hướng dẫn
bộ vẽ).
"""

from __future__ import annotations

import json

from fastapi import APIRouter, Request
from fastapi.responses import JSONResponse

from application.drawer_guides import DrawerGuides
from domain.drawer_prompts import DrawerGuideError, DrawerGuideNotFoundError, validate_guide_kind

_NOT_JSON = "Thân yêu cầu không phải JSON hợp lệ"


def _error(status: int, message: str) -> JSONResponse:
    return JSONResponse({"error": message}, status_code=status)


def drawer_guide_error(exc: DrawerGuideError) -> JSONResponse:
    """`404` cho loại hướng dẫn lạ; mọi lỗi khác là mẫu vi phạm luật (`400`)."""
    if isinstance(exc, DrawerGuideNotFoundError):
        return _error(404, str(exc))
    return _error(400, str(exc))


def create_drawer_guide_router(guides: DrawerGuides) -> APIRouter:
    router = APIRouter()

    @router.get("/v1/drawer-guides")
    async def list_guides():
        return {"guides": [g.to_json() for g in await guides.list()]}

    @router.put("/v1/admin/drawer-guides/{kind}")
    async def update_guide(kind: str, request: Request):
        try:
            validate_guide_kind(kind)
        except DrawerGuideError as exc:
            return drawer_guide_error(exc)
        try:
            body = json.loads(await request.body())
        except ValueError:
            return _error(400, _NOT_JSON)
        try:
            return (await guides.update(kind, body)).to_json()
        except DrawerGuideError as exc:
            return drawer_guide_error(exc)

    @router.post("/v1/admin/drawer-guides/{kind}/reset")
    async def reset_guide(kind: str):
        try:
            return (await guides.reset(kind)).to_json()
        except DrawerGuideError as exc:
            return drawer_guide_error(exc)

    return router
