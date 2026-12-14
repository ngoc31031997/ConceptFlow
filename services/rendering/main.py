"""Composition root for the Rendering Service.

AMQP consumer with a PostgreSQL-backed Outbox/Inbox (ADR-0013), plus the
internal HTTP compile check. No public REST endpoint — readiness is
signaled via a sentinel file (Infrastructure Design).
"""

from __future__ import annotations

import asyncio
import logging
import os
import signal
from pathlib import Path

import aio_pika
import uvicorn

from adapters.http.animation import create_animation_router
from adapters.http.check_metrics import CheckMetrics
from adapters.http.check_server import create_check_app
from adapters.http.drawer_guides import create_drawer_guide_router
from adapters.http.illustrations import create_illustration_router
from adapters.http.materials import create_material_router
from adapters.http.project_assets import create_project_asset_router
from adapters.http.storyboard import create_storyboard_router
from adapters.llm.client import LLMServiceClient, push_system_prompts_until_accepted
from adapters.messaging.cancellation import CancelAwareOutbox, listen_for_cancels
from adapters.messaging.consumer import (
    RenderingCommandDispatcher,
    RenderScriptCommandHandler,
    ValidateScriptCommandHandler,
)
from adapters.messaging.producer import EVENTS_EXCHANGE, EVENTS_ROUTING_KEY
from adapters.messaging.progress import PROGRESS_EXCHANGE, ProgressPublisher
from adapters.messaging.purge import PurgeProjectArtifactsCommandHandler
from adapters.messaging.shot_render import RenderShotCommandHandler
from adapters.persistence.db import create_pool
from adapters.persistence.drawer_guide_repository import DrawerGuideRepository
from adapters.persistence.illustration_repository import IllustrationRepository
from adapters.persistence.inbox import InboxRepository
from adapters.persistence.material_repository import MaterialRepository
from adapters.persistence.outbox import OutboxRepository
from adapters.persistence.project_asset_repository import ProjectAssetRepository
from adapters.persistence.relay import OutboxRelay
from adapters.persistence.storyboard_repository import StoryboardRepository
from adapters.rendering.layout_checker import LayoutChecker
from adapters.rendering.library_renderer import InProcessIllustrationRenderer
from adapters.rendering.material_table import DatabaseMaterialTable
from adapters.rendering.remotion_renderer import (
    CACHE_ROOT,
    DEFAULT_RENDER_TIMEOUT_SECONDS,
    RemotionScriptRenderer,
)
from adapters.rendering.scene_builders import scene_builders
from adapters.rendering.typescript_checker import TypeScriptChecker
from adapters.storage.artifact_paths import purge_project_artifacts
from adapters.storage.asset_production_files import AssetProductionFiles
from adapters.storage.illustration_files import ILLUSTRATIONS_ROOT, IllustrationFiles
from adapters.storage.project_asset_files import ProjectAssetFiles
from adapters.storage.shot_render_files import ShotRenderFiles
from adapters.storage.shot_video_probe import DEFAULT_MEASURE_TIMEOUT_SECONDS, ShotVideoProbe
from adapters.storage.storyboard_files import StoryboardFiles
from adapters.visual.client import VisualServiceClient
from application.check_script import CheckScriptUseCase
from application.drawer_guides import DrawerGuides
from application.illustration_backup import IllustrationBackup
from application.illustration_drawer import IllustrationDrawer
from application.illustration_library import IllustrationLibrary
from application.materials import Materials
from application.preview_illustration import PreviewIllustrationUseCase
from application.project_assets import ProjectAssets
from application.render_script import RenderScriptUseCase
from application.shot_measure import ShotMeasure
from application.shot_render import ShotRender
from application.shot_timeline import ShotTimelineCheck
from application.stills import StillsUseCase
from application.storyboard import Storyboard
from application.validate_script import ValidateScriptUseCase, ValueTables
from domain import lottie_catalog
from domain.drawer_prompts import load_system_prompts
from domain.kits import load_skeletons, load_vocabulary
from domain.vocabulary_rules import require_vocabulary

logging.basicConfig(level=logging.WARNING)
logger = logging.getLogger(__name__)

COMMANDS_QUEUE = "rendering.commands"
RABBITMQ_URL = os.environ["RABBITMQ_URL"]
READY_SENTINEL_PATH = "/tmp/ready"



LOTTIE_MANIFEST = Path(__file__).parent / "remotion_project" / "lottie" / "manifest.json"


def env_flag(name: str, default: bool) -> bool:
    raw = os.environ.get(name, "").strip().lower()
    if raw == "":
        return default
    if raw in ("1", "true", "yes", "on"):
        return True
    if raw in ("0", "false", "no", "off"):
        return False
    raise ValueError(f"{name} must be true or false, got {raw!r}")


def approved_lottie_ids() -> set[str]:
    """Ids a Remotion script may pass to <LottieClip>; read per call so a
    manifest fixed by hand is picked up without restarting the consumer."""
    return {a.id for a in lottie_catalog.approved(lottie_catalog.load_manifest(LOTTIE_MANIFEST))}

async def run() -> None:
    timeout_seconds = int(os.environ.get("RENDER_TIMEOUT_SECONDS", DEFAULT_RENDER_TIMEOUT_SECONDS))
    pool = await create_pool()
    # Every Remotion render reads the material table for its `materials` input prop, so the system
    # materials are seeded before the first command or check can arrive.
    material_repo = MaterialRepository(pool)
    await material_repo.seed()
    # The drawer guides fill {{helpers}} of every AI draw: their system text is refreshed from the seed
    # files on each start, while the Creator's edited template is kept.
    guide_repo = DrawerGuideRepository(pool)
    await guide_repo.seed()
    material_table = DatabaseMaterialTable(material_repo, asyncio.get_running_loop())
    renderer = RemotionScriptRenderer(material_table, timeout_seconds=timeout_seconds)
    # The value rule reads these lists on every check and on the pre-TTS validation; a missing one is a
    # packaging error, found now.
    remotion_dir = Path(__file__).parent / "remotion_project"
    skeletons, vocabulary = load_skeletons(remotion_dir), load_vocabulary(remotion_dir)
    require_vocabulary(vocabulary)
    value_tables = ValueTables(vocabulary, skeletons, material_table)
    use_case = RenderScriptUseCase(renderer)

    inbox = InboxRepository(pool)
    outbox = CancelAwareOutbox(OutboxRepository())

    connection = await aio_pika.connect_robust(RABBITMQ_URL)
    channel = await connection.channel()
    # One command at a time. RenderingCommandDispatcher's docstring states the
    # commands "cùng phải xếp hàng sau nhau" — but that only holds if the
    # broker stops handing us the next one before the current render is done.
    # Without this, aio-pika prefetches the whole queue and `queue.consume()`
    # schedules every delivery as its own task, so several renders would run
    # at once and fight over the container's CPU and memory.
    await channel.set_qos(prefetch_count=1)
    exchange = await channel.get_exchange(EVENTS_EXCHANGE)
    progress_exchange = await channel.get_exchange(PROGRESS_EXCHANGE)
    queue = await channel.get_queue(COMMANDS_QUEUE)

    def make_persistent_message(body: bytes) -> aio_pika.Message:
        return aio_pika.Message(body, delivery_mode=aio_pika.DeliveryMode.PERSISTENT)

    # Hai bộ dựng cảnh, mỗi bộ một tiến trình Node khởi động lúc cần: `previewer` cho các lần dựng ngắn
    # (xem trước hình, khung storyboard, ảnh kiểm timeline của shot), xếp hàng qua `preview_gate`;
    # bộ riêng cho video shot của `render_shot`, để ảnh xem trước không phải chờ một video dài. See ADR-0063.
    builders = scene_builders(
        Path(__file__).parent / "remotion_project", material_table,
        preview_timeout_seconds=int(os.environ.get("ILLUSTRATION_PREVIEW_TIMEOUT_SECONDS", "180")),
        video_timeout_seconds=int(os.environ.get("SHOT_RENDER_TIMEOUT_SECONDS", timeout_seconds)),
    )
    previewer, preview_gate = builders.preview, builders.preview_gate
    production_files = AssetProductionFiles()
    # Một ShotRender cho cả lệnh `render_shot` lẫn route huỷ, để lệnh huỷ tới đúng bản đang dựng.
    shot_render = ShotRender(
        ProjectAssetRepository(pool), production_files, builders.video, ShotRenderFiles(),
        builders.video_gate)

    command_handler = RenderingCommandDispatcher(
        # Cổng kiểm tra chạy trước TTS: script sai bị chặn trước khi
        # tiêu quota giọng đọc.
        ValidateScriptCommandHandler(
            ValidateScriptUseCase(renderer, approved_lottie_ids, value_tables), pool, inbox, outbox
        ),
        RenderScriptCommandHandler(
            use_case, pool, inbox, outbox, ProgressPublisher(progress_exchange)
        ),
        # Dọn video đã dựng và cache Remotion của project bị xoá.
        purge_project_artifacts=PurgeProjectArtifactsCommandHandler(
            lambda project_id: purge_project_artifacts(project_id, CACHE_ROOT), pool, inbox, outbox
        ),
        # Video từng shot của bước Sản xuất animation. See ADR-0063.
        render_shot=RenderShotCommandHandler(
            shot_render, pool, inbox, outbox, ProgressPublisher(progress_exchange)),
    )
    relay = OutboxRelay(pool, exchange, make_persistent_message, EVENTS_ROUTING_KEY)
    relay.start()

    # How many render commands are in flight when a check starts.
    check_metrics = CheckMetrics()

    async def handle_counted(message):
        with check_metrics.command_running():
            await command_handler.handle(message)

    consumer_tag = await queue.consume(handle_counted)
    # Cancel requests arrive on their own fanout, not behind the running render.
    await listen_for_cancels(channel)

    # The compile check the llm-service calls before a generated
    # script is saved. Same process, same event loop; internal network only.
    typescript = TypeScriptChecker(
        Path(__file__).parent / "remotion_project",
        timeout_seconds=int(os.environ.get("TSC_TIMEOUT_SECONDS", "90")),
    )
    # Load React/Remotion's type declarations now, not on the first check.
    warm_typescript = asyncio.create_task(asyncio.to_thread(typescript.warm))
    # After tsc passes, every shot is drawn in headless Chromium and
    # its measured layout held to the layout rules. Off = each check says so.
    layout = None
    warm_layout = None
    if env_flag("LAYOUT_CHECK_ENABLED", True):
        layout = LayoutChecker(
            Path(__file__).parent / "remotion_project", material_table,
            timeout_seconds=int(os.environ.get("LAYOUT_CHECK_TIMEOUT_SECONDS", "60")),
        )
        # Bundle the probe page and start the browser now, not on the first check.
        warm_layout = asyncio.create_task(asyncio.to_thread(layout.warm))
    else:
        logger.warning("LAYOUT_CHECK_ENABLED=false — code checks will not look at the layout")
    check_use_case = CheckScriptUseCase(
        ValidateScriptUseCase(renderer, approved_lottie_ids, value_tables), typescript, layout,
        value_tables)
    stills = StillsUseCase(previewer, os.environ.get("STILLS_DIR", "/shared/stills"))
    preview = PreviewIllustrationUseCase(typescript, previewer, skeletons, vocabulary)

    # Thư viện hình minh hoạ và bộ vẽ AI. Hình vẽ theo bộ thông số của một phong cách tham chiếu
    # (visual-service); bộ vẽ gọi model qua llm-service và đọc prompt của nó ở đó.
    visual = VisualServiceClient(os.environ.get("VISUAL_SERVICE_URL", "http://visual-service:8000"))
    llm = LLMServiceClient(
        os.environ.get("LLM_SERVICE_URL", "http://llm-service:8000"),
        float(os.environ.get("LLM_SERVICE_TIMEOUT_SECONDS", "0")))
    illustration_repo = IllustrationRepository(pool)
    await illustration_repo.seed()
    illustration_files = IllustrationFiles(os.environ.get("ILLUSTRATIONS_DIR", ILLUSTRATIONS_ROOT))
    library = IllustrationLibrary(
        illustration_repo, illustration_files, InProcessIllustrationRenderer(preview, preview_gate), visual)
    materials = Materials(material_repo)
    guides = DrawerGuides(guide_repo, materials, remotion_dir)
    drawer = IllustrationDrawer(
        library, llm, llm, visual, guides, int(os.environ.get("ILLUSTRATION_MAX_OUTPUT_TOKENS", "128000")))
    library_router = create_illustration_router(
        library, drawer, IllustrationBackup(library, illustration_files.read), visual)
    library_router.include_router(create_project_asset_router(ProjectAssets(
        ProjectAssetRepository(pool), ProjectAssetFiles(), library, drawer, production_files)))
    library_router.include_router(create_storyboard_router(Storyboard(
        StoryboardRepository(pool), ProjectAssetRepository(pool), StoryboardFiles(), previewer,
        preview_gate, production_files, ShotRenderFiles())))
    # Bước Sản xuất animation: kiểm timeline của một shot và dựng một khung bằng bộ dựng cảnh, đọc file tsx
    # đã chốt ở Sản xuất hình, hay code tài sản hiện tại ở bước Storyboard cho ảnh xem trước. See ADR-0063.
    # Bước Review shot đo mp4 đã render bằng ffprobe/ffmpeg. See ADR-0064.
    shot_measure = ShotMeasure(ShotVideoProbe(timeout_seconds=int(
        os.environ.get("SHOT_MEASURE_TIMEOUT_SECONDS", DEFAULT_MEASURE_TIMEOUT_SECONDS))))
    library_router.include_router(create_animation_router(ShotTimelineCheck(
        ProjectAssetRepository(pool), production_files, previewer, preview_gate), shot_measure, shot_render))
    library_router.include_router(create_material_router(materials))
    library_router.include_router(create_drawer_guide_router(guides))
    system_prompts, missing_prompts = load_system_prompts(Path(__file__).parent / "domain" / "system_prompts")
    if missing_prompts:
        logger.error(
            "no system prompt shipped for %s — the AI drawer cannot draw until llm-service has it",
            ", ".join(missing_prompts))
    push_prompts = None
    if system_prompts:
        push_prompts = asyncio.create_task(push_system_prompts_until_accepted(llm, system_prompts))
    check_server = uvicorn.Server(uvicorn.Config(
        create_check_app(
            check_use_case, concurrency=int(os.environ.get("CHECK_CONCURRENCY", "2")), metrics=check_metrics,
            illustrations=preview, stills=stills, library_router=library_router, preview_gate=preview_gate,
        ),
        host="0.0.0.0", port=int(os.environ.get("CHECK_HTTP_PORT", "8000")), log_level="warning",
    ))
    check_server_task = asyncio.create_task(check_server.serve())

    with open(READY_SENTINEL_PATH, "w") as f:
        f.write("ready")
    logger.info("Rendering Service ready — consuming '%s'", COMMANDS_QUEUE)

    # SIGTERM's default disposition terminates the process immediately,
    # unlike SIGINT (KeyboardInterrupt) — without a handler, `docker stop`
    # kills us before the `finally` below ever runs, and the AMQP connection
    # / DB pool are torn down uncleanly instead of closed.
    stop_event = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGTERM, signal.SIGINT):
        loop.add_signal_handler(sig, stop_event.set)

    try:
        await stop_event.wait()
        logger.info("Shutdown signal received — draining Rendering Service")
    finally:
        check_server.should_exit = True
        await check_server_task
        if push_prompts is not None:
            push_prompts.cancel()
        await llm.close()
        await visual.close()
        await warm_typescript
        typescript.close()
        if layout is not None:
            await warm_layout
            layout.close()
        builders.close()
        await queue.cancel(consumer_tag)
        await relay.stop()
        await connection.close()
        await pool.close()


if __name__ == "__main__":
    asyncio.run(run())
