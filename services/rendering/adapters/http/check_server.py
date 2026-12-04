"""HTTP surface of the Rendering service — only the compile check.

The service is otherwise a message consumer. This runs inside the same
process and event loop, so the checks take a semaphore: a check (tsc and a
headless-browser layout pass) is heavy and must not stack up beside a real
render.
"""

from __future__ import annotations

import asyncio
import json
import logging
import time
from pathlib import Path
from typing import Literal

from fastapi import APIRouter, FastAPI
from fastapi.responses import JSONResponse
from pydantic import BaseModel

from adapters.http.check_metrics import CheckMetrics
from adapters.rendering.illustration_previewer import IllustrationPreviewError
from adapters.rendering.typescript_checker import TypeScriptCheckError
from application.check_script import CheckScriptUseCase, LayoutContext
from application.preview_illustration import PreviewIllustrationUseCase
from application.stills import StillsUseCase
from domain.asset_types import catalog_json
from domain.illustration import detail_for_tier
from domain.kit import InvalidKitError
from domain.layout_rules import SubtitleBand

logger = logging.getLogger(__name__)

# The list of fonts the rendering image installs; the Remotion project imports the same file.
FONTS_FILE = (
    Path(__file__).resolve().parents[2] / "remotion_project" / "src" / "conceptflow-mini" / "fonts.json"
)


def load_fonts(path: Path | None = None) -> dict:
    """Read and validate the font list; raises ValueError naming the reason."""
    path = path or FONTS_FILE
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise ValueError(f"font list {path.name} cannot be read: {exc}") from exc
    as_dict = data if isinstance(data, dict) else {}
    fonts, default = as_dict.get("fonts"), as_dict.get("default")
    if (not isinstance(fonts, list) or not fonts or not all(isinstance(f, str) and f for f in fonts)
            or not isinstance(default, str) or default not in fonts):
        raise ValueError(
            f"font list {path.name} is malformed: "
            "need a non-empty \"fonts\" list of names and a \"default\" among them"
        )
    return {"fonts": fonts, "default": default}


class IllustrationBody(BaseModel):
    kit: dict  # drawing tokens of the project's reference style; required
    # Role of the drawing in this video: "hero", "support" or "background"; the checker applies the
    # detail level of that tier. This preview is not tied to a project asset, so it carries no
    # moving parts or views.
    tier: Literal["hero", "support", "background"] = "support"
    name: str
    code: str = ""  # trống = hình dựng sẵn của bộ minh hoạ
    props: dict = {}
    gif: bool = True
    # "figure" (a figure of a shot) or "backdrop" (a whole-frame place).
    kind: Literal["figure", "backdrop"] = "figure"


class StillBody(BaseModel):
    """One frame of a sample composition of a kit."""
    composition: str
    kit: dict
    props: dict = {}
    frame: int = 10


class PruneBody(BaseModel):
    """Stills not in `keep` and older than `min_age_hours` are deleted."""
    keep: list[str] = []
    min_age_hours: float = 24


class SubtitleBandBody(BaseModel):
    """The strip burned-in subtitles cover, measured from the frame edge."""
    edge: Literal["top", "bottom"]
    px: int


class CheckBody(BaseModel):
    code: str
    kit: dict  # drawing tokens of the project's reference style; required
    scene_class_name: str = ""
    # For the layout check (Remotion only). No band = nothing is
    # burned into the frame; no font = the Stage's default.
    subtitle_band: SubtitleBandBody | None = None
    video_font: str = ""


def create_check_app(
    use_case: CheckScriptUseCase, concurrency: int = 2, metrics: CheckMetrics | None = None,
    illustrations: PreviewIllustrationUseCase | None = None,
    stills: StillsUseCase | None = None,
    library_router: APIRouter | None = None,
    preview_gate: asyncio.Semaphore | None = None,
) -> FastAPI:
    metrics = metrics or CheckMetrics()
    app = FastAPI(title="rendering-check")
    gate = asyncio.Semaphore(concurrency)

    @app.get("/health")
    async def health() -> dict:
        return {"status": "ok"}

    @app.get("/metrics/checks")
    async def check_metrics() -> dict:
        return metrics.snapshot()

    async def run(engine: str, body: CheckBody):
        queued = time.monotonic()
        started = queued
        renders_running = 0
        timed_out = False
        try:
            async with gate:
                started = time.monotonic()
                # Sampled when the check starts, not when it was queued: this is
                # the render it actually competes with for CPU.
                renders_running = metrics.renders_running
                try:
                    band = body.subtitle_band
                    layout = LayoutContext(
                        subtitle_band=SubtitleBand(band.edge, band.px) if band else None,
                        video_font=body.video_font,
                        kit=body.kit,
                    )
                    out = await asyncio.to_thread(
                        use_case.check, engine, body.code, body.scene_class_name, layout)
                except ValueError as exc:
                    return JSONResponse({"error": str(exc)}, status_code=400)
                except TypeScriptCheckError as exc:
                    # The checker itself is broken: say so, never answer "ok".
                    timed_out = "timed out" in str(exc)
                    logger.error("typescript check could not run: %s", exc)
                    return JSONResponse({"error": str(exc)}, status_code=503)
        except asyncio.CancelledError:
            # The caller gave up (llm-service's RENDERING_CHECK_TIMEOUT_SECONDS).
            timed_out = True
            raise
        finally:
            now = time.monotonic()
            metrics.record(
                wait_seconds=started - queued, run_seconds=now - started,
                renders_running=renders_running, timed_out=timed_out,
            )
            logger.info(
                "check engine=%s wait=%.2fs run=%.2fs renders_running=%d timed_out=%s",
                engine, started - queued, now - started, renders_running, timed_out,
            )
        return {
            "ok": out.ok,
            "diagnostics": [
                {"message": d.message, "line": d.line, "kind": d.kind, "rule": d.rule}
                for d in out.diagnostics
            ],
            "warnings": out.warnings,
        }

    @app.post("/v1/check/remotion")
    async def check_remotion(body: CheckBody):
        return await run("remotion", body)

    # Xem trước một hình của thư viện minh hoạ. Hàng đợi riêng, một
    # yêu cầu một lúc — bộ dựng xem trước chỉ mở một tab trình duyệt. Thư viện hình dùng chung
    # hàng đợi này (`preview_gate`), nên một lượt vẽ của thư viện và một lượt xem trước không chen nhau.
    preview_gate = preview_gate or asyncio.Semaphore(1)

    @app.post("/v1/illustrations/preview")
    async def preview_illustration(body: IllustrationBody):
        if illustrations is None:
            return JSONResponse({"error": "illustration preview is not enabled"}, status_code=404)
        async with preview_gate:
            try:
                out = await asyncio.to_thread(
                    illustrations.run, body.kit, body.name, body.code, body.props, body.gif, body.kind,
                    detail_for_tier(body.tier).value)
            except InvalidKitError as exc:
                return JSONResponse({"error": str(exc)}, status_code=400)
            except (IllustrationPreviewError, TypeScriptCheckError) as exc:
                logger.error("illustration preview could not run: %s", exc)
                return JSONResponse({"error": str(exc)}, status_code=503)
        return {
            "ok": out.ok, "diagnostics": out.diagnostics, "warnings": out.warnings,
            "png": out.png, "gif": out.gif,
        }

    @app.get("/v1/fonts")
    async def list_fonts():
        try:
            return load_fonts()
        except ValueError as exc:
            logger.error("font list unavailable: %s", exc)
            return JSONResponse({"error": str(exc)}, status_code=500)

    @app.get("/v1/asset-types")
    async def list_asset_types():
        return catalog_json()

    still_gate = asyncio.Semaphore(1)

    @app.post("/v1/stills")
    async def make_still(body: StillBody):
        if stills is None:
            return JSONResponse({"error": "stills are not enabled"}, status_code=404)
        async with still_gate:
            try:
                out = await asyncio.to_thread(
                    stills.render, body.composition, body.kit, body.props, body.frame)
            except InvalidKitError as exc:
                return JSONResponse({"error": str(exc)}, status_code=400)
            except IllustrationPreviewError as exc:
                logger.error("still could not be rendered: %s", exc)
                return JSONResponse({"error": str(exc)}, status_code=503)
        return {"file": out.file, "cache_hit": out.cache_hit}

    @app.post("/v1/stills/prune")
    async def prune_stills(body: PruneBody):
        if stills is None:
            return JSONResponse({"error": "stills are not enabled"}, status_code=404)
        try:
            removed = await asyncio.to_thread(stills.prune, body.keep, body.min_age_hours)
        except ValueError as exc:
            return JSONResponse({"error": str(exc)}, status_code=400)
        return {"removed": removed}

    if library_router is not None:
        app.include_router(library_router)
    return app
