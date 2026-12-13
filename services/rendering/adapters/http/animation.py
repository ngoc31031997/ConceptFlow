"""Route nội bộ của bước Sản xuất animation (visual-service gọi).

`POST /internal/v1/projects/{project_id}/animation/timeline-check` kiểm timeline của một shot và trả ảnh
một khung; không ghi gì.
`POST …/animation/measure` đo mp4 của một shot đã render và trả số liệu thô; không ghi gì. Hợp đồng ở
`docs/contracts/shot-review-v1.md`.
`POST …/animation/builds/{build_no}/cancel` dừng bản render shot đang dựng, hoặc bỏ nó khi tới lượt.
Lỗi là `{"error": "<thông báo>"}`. Hợp đồng ở `docs/contracts/animation-production-v1.md`.
"""

from __future__ import annotations

import json
import logging

from fastapi import APIRouter, Request
from fastapi.responses import JSONResponse

from application.shot_measure import ShotMeasure
from application.shot_render import ShotRender
from application.shot_timeline import ShotTimelineCheck
from domain.illustration import IllustrationError
from domain.project_asset import validate_project_id
from domain.shot_measure import (
    InvalidMeasureRequestError,
    MeasureToolUnavailableError,
    ShotVideoMissingError,
    ShotVideoUnreadableError,
)
from domain.shot_timeline import InvalidShotRequestError, ShotBuilderUnavailableError

logger = logging.getLogger(__name__)


def _error(status: int, message: str) -> JSONResponse:
    return JSONResponse({"error": message}, status_code=status)


def create_animation_router(
    timeline_check: ShotTimelineCheck, shot_measure: ShotMeasure, shot_render: ShotRender,
) -> APIRouter:
    """Route nội bộ của bước Sản xuất animation: kiểm timeline, đo video, huỷ bản render shot."""
    router = APIRouter()

    @router.post("/internal/v1/projects/{project_id}/animation/builds/{build_no}/cancel")
    async def cancel_shot_render(project_id: str, build_no: int):
        try:
            validate_project_id(project_id)
        except IllustrationError as exc:
            return _error(400, str(exc))
        if build_no < 1:
            return _error(400, f"build_no phải là số nguyên dương: {build_no}")
        building = shot_render.cancel(project_id, build_no)
        logger.info("cancel shot render build_no=%s of project_id=%s (building=%s)",
                    build_no, project_id, building)
        return {"build_no": build_no, "building": building}

    @router.post("/internal/v1/projects/{project_id}/animation/timeline-check")
    async def check_timeline(project_id: str, request: Request):
        try:
            body = json.loads(await request.body() or b"null")
        except ValueError:
            return _error(400, "invalid JSON body")
        try:
            validate_project_id(project_id)
            return (await timeline_check.check(project_id, body)).to_json()
        except ShotBuilderUnavailableError as exc:
            return _error(503, f"bộ dựng cảnh không chạy được: {exc}")
        except (InvalidShotRequestError, IllustrationError) as exc:
            return _error(400, str(exc))
        except Exception as exc:
            logger.exception("timeline check failed")
            return _error(500, f"lỗi không lường trước: {exc}")

    @router.post("/internal/v1/projects/{project_id}/animation/measure")
    async def measure_shot(project_id: str, request: Request):
        try:
            body = json.loads(await request.body() or b"null")
        except ValueError:
            return _error(400, "invalid JSON body")
        try:
            return (await shot_measure.measure(project_id, body)).to_json()
        except ShotVideoMissingError as exc:
            return _error(404, str(exc))
        except ShotVideoUnreadableError as exc:
            return _error(422, str(exc))
        except MeasureToolUnavailableError as exc:
            return _error(503, str(exc))
        except (InvalidMeasureRequestError, IllustrationError) as exc:
            return _error(400, str(exc))
        except Exception as exc:
            logger.exception("shot measure failed")
            return _error(500, f"lỗi không lường trước: {exc}")

    return router
