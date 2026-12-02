"""RemotionScriptRenderer — implements ScriptRendererPort with Remotion.

A Remotion composition is React-declarative: the script must export a plain
module-level `narrations: string[]`
array alongside their `registerRoot()`/`<Composition>` (`validate_script`
already requires the Composition/registerRoot pair to accept the script —
see domain/script_locator.py). That array can be
read straight off the source text with a regex, no Node process needed at
all for dry_run() — faster, and it means a broken dry pass can never be a
Remotion/Chromium problem, only a script problem.

Two-pass contract:
- dry_run(): regex-extract `narrations` from script_content. No video, no
  Node/Chromium spent.
- render(): convert each narration_segment's real TTS duration_seconds into
  frames (fixed FPS), group them into shots by the script's `shotLineCounts`
  (one line per shot when absent) and lay the shots out back-to-back as a
  `segments` prop, run the Node driver (bundle -> selectComposition ->
  renderMedia, per https://www.remotion.dev/docs/ssr-node) to produce the real
  video, and report wait_offsets — each narration line's start time in
  seconds — the contract Video Assembly reads. See ADR-0032.
"""

from __future__ import annotations

import json
import logging
import os
import re
import subprocess
import tempfile
import threading
import time
from collections.abc import Callable

from adapters.messaging.cancellation import REGISTRY
from adapters.rendering.material_table import MaterialTableError
from application.illustration_ports import MaterialTablePort
from domain.errors import AnimationEngineError
from domain.kit import InvalidKitError, validate_kit
from domain.models import DryRunResult, ScriptRenderRequest, ScriptRenderResult
from domain.ports import ScriptRendererPort

logger = logging.getLogger(__name__)

DEFAULT_RENDER_TIMEOUT_SECONDS = 1800
FPS = 30
# Each beat carries a real percentage, not just "alive".
HEARTBEAT_INTERVAL_SECONDS = 2
# Printed by render.mjs's renderMedia onProgress.
_PROGRESS_LINE_RE = re.compile(r"^CF_PROGRESS (\d+)\s*$")

# Shots laid back to back with zero gap (startFrame of shot N+1 == end of
# shot N) make the narration read as one unbroken stream with no breathing
# room between lines. A uniform pause after every shot but the last avoids
# that without touching
# the render contract: wait_offsets (below) is derived from these same
# startFrame values, so video-assembly's `adelay` placement of each
# narration's audio automatically shifts by the same gap — video and audio
# stay in sync, just with a silent hold on background between shots.
#
# Deliberately uniform (not larger at beat boundaries): NarrationSegment only
# carries a flat scene_index, not a beat id, so a bigger inter-beat pause
# would need that plumbed through orchestrator -> message schema ->
# llm-service -> here. Tracked as backlog in cr-047-video-quality-fixes.md
# instead of half-implementing it here.
INTER_SHOT_GAP_SECONDS = 0.3
# Between two narration lines of the same shot: each line is its own TTS
# clip, and a short breath keeps two clips from running into one another
# without the hold the gap between shots gives.
LINE_GAP_SECONDS = 0.1

CACHE_ROOT = "/shared/.remotion-media"
ENTRY_FILENAME = "CreatorEntry.tsx"
PROPS_FILENAME = "cf_props.json"

_SERVICE_ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
PROJECT_TEMPLATE_DIR = os.path.join(_SERVICE_ROOT, "remotion_project")
RENDER_SCRIPT = os.path.join(PROJECT_TEMPLATE_DIR, "render.mjs")

# Anchored on `export const narrations` (mirrors web-gui's
# scriptValidation.ts, which rejects a script missing the `export`) so a
# `// narrations = [...]` left in a comment, or an unrelated `const
# myNarrations = [...]`, can never be picked up in place of the real array.
_NARRATIONS_HEADER_RE = re.compile(
    r"export\s+const\s+narrations\s*(?::\s*string\s*\[\s*\]\s*)?=\s*\["
)
# Double/single/back-quoted string literals — matches web-gui's
# REMOTION_STRING_LITERAL_RE exactly, including the backtick (without it a
# `narrations` array of template literals would silently count as empty).
_STRING_LITERAL_RE = re.compile(r"""(['"`])((?:(?!\1)[^\\]|\\.)*)\1""")
# How many narration lines each shot is read in, in shot order, written by
# the code step's frame next to `narrations`. A script without it reads each
# narration line as one shot.
_SHOT_LINE_COUNTS_RE = re.compile(
    r"export\s+const\s+shotLineCounts\s*(?::\s*number\s*\[\s*\]\s*)?=\s*\[([^\]]*)\]"
)


_FENCE_LINE_RE = re.compile(r"^[ \t]*`{3,}[ \t]*[A-Za-z]*[ \t]*$", re.MULTILINE)


def _sanitize_script(script_content: str) -> str:
    """Drops markdown code-fence lines (```tsx / ```) that an LLM left inside the
    script — they are never valid TSX and make esbuild fail with
    `Expected ";" but found "tsx"`. If the script holds a fenced block with
    prose around it, keeps only the first block's content."""
    fenced = re.search(
        r"^[ \t]*`{3,}[ \t]*[A-Za-z]*[ \t]*\n(.*?)^[ \t]*`{3,}[ \t]*$",
        script_content,
        re.MULTILINE | re.DOTALL,
    )
    if fenced:
        script_content = fenced.group(1)
    return _FENCE_LINE_RE.sub("", script_content)


def _strip_comments(text: str) -> str:
    """Removes `//` and `/* */` comments, respecting string literals, so a
    comment can never be mistaken for the real narrations array."""
    out: list[str] = []
    i, n = 0, len(text)
    in_string: str | None = None
    while i < n:
        ch = text[i]
        if in_string:
            out.append(ch)
            if ch == "\\" and i + 1 < n:
                out.append(text[i + 1])
                i += 2
                continue
            if ch == in_string:
                in_string = None
            i += 1
            continue
        if ch in ("'", '"', "`"):
            in_string = ch
            out.append(ch)
            i += 1
            continue
        if ch == "/" and i + 1 < n and text[i + 1] == "/":
            while i < n and text[i] != "\n":
                i += 1
            continue
        if ch == "/" and i + 1 < n and text[i + 1] == "*":
            i += 2
            while i + 1 < n and not (text[i] == "*" and text[i + 1] == "/"):
                i += 1
            i += 2
            continue
        out.append(ch)
        i += 1
    return "".join(out)


def _narrations_body(script_content: str) -> str | None:
    """Finds the `export const narrations = [...]` array and returns its
    body — the raw text between the brackets — or None if absent.

    Scans bracket/string-aware instead of the old `[^\\]]*` regex, which cut
    the array short at the first `]` even when it was inside a narration
    string (e.g. `"Xem mục [1] nhé."`).
    """
    stripped = _strip_comments(script_content)
    header = _NARRATIONS_HEADER_RE.search(stripped)
    if not header:
        return None
    i, n = header.end(), len(stripped)
    depth = 1
    in_string: str | None = None
    start = i
    while i < n and depth > 0:
        ch = stripped[i]
        if in_string:
            if ch == "\\" and i + 1 < n:
                i += 2
                continue
            if ch == in_string:
                in_string = None
            i += 1
            continue
        if ch in ("'", '"', "`"):
            in_string = ch
        elif ch == "[":
            depth += 1
        elif ch == "]":
            depth -= 1
        i += 1
    return stripped[start : i - 1]


class RemotionScriptRenderer(ScriptRendererPort):
    """Dựng video bằng Remotion. `materials` là bộ vật liệu, đọc lại mỗi lượt dựng thật và đưa vào
    input prop `materials` cạnh `kit`; lượt dry không cần nó."""

    def __init__(
        self,
        materials: MaterialTablePort,
        timeout_seconds: int = DEFAULT_RENDER_TIMEOUT_SECONDS,
        cache_root: str | None = CACHE_ROOT,
        project_template_dir: str = PROJECT_TEMPLATE_DIR,
    ) -> None:
        self._materials = materials
        self._timeout_seconds = timeout_seconds
        self._cache_root = cache_root
        self._project_template_dir = project_template_dir
        self._on_heartbeat: Callable[..., None] | None = None

    def dry_run(self, request: ScriptRenderRequest) -> DryRunResult:
        narrations = _extract_narrations(request.script_content)
        if not narrations:
            raise AnimationEngineError(
                "the script produced no narration — it needs a module-level "
                '`export const narrations: string[] = [...]` with at least one line'
            )
        return DryRunResult(narrations=narrations)

    def render(self, request: ScriptRenderRequest, output_path: str) -> ScriptRenderResult:
        segments, wait_offsets = _segments_from(
            request.narration_segments, _extract_shot_line_counts(request.script_content)
        )
        if not segments:
            raise AnimationEngineError(
                "render() called with no narration_segments — nothing to time the "
                "composition against"
            )

        media_dir, ephemeral = self._media_dir_for(request.project_id)
        entry_path = self._entry_path()
        props_path = os.path.join(media_dir, PROPS_FILENAME)
        rendered_path = os.path.join(media_dir, "output.mp4")
        try:
            with open(entry_path, "w", encoding="utf-8") as f:
                f.write(_sanitize_script(request.script_content))
            with open(props_path, "w", encoding="utf-8") as f:
                try:
                    kit = validate_kit(request.kit)
                except InvalidKitError as exc:
                    raise AnimationEngineError(f"render_scenes: {exc}") from exc
                try:
                    materials = self._materials.current()
                except MaterialTableError as exc:
                    raise AnimationEngineError(f"render_scenes: {exc}") from exc
                props: dict = {"segments": segments, "kit": kit, "materials": materials}
                if request.video_font:
                    props["videoFont"] = request.video_font
                json.dump(props, f)

            self._run_node(
                [
                    "--entry", entry_path,
                    "--id", request.scene_class_name,
                    "--props", props_path,
                    "--out", rendered_path,
                ],
                timeout=self._timeout_seconds,
            )

            video_duration = _probe_duration(rendered_path)
            os.replace(rendered_path, output_path)
        finally:
            if ephemeral:
                import shutil

                shutil.rmtree(media_dir, ignore_errors=True)

        return ScriptRenderResult(
            video_path=output_path,
            wait_offsets=wait_offsets,
            video_duration_seconds=video_duration,
        )

    def set_heartbeat(self, callback: Callable[..., None] | None) -> None:
        """Set per command; called as callback(elapsed, None, percent)."""
        self._on_heartbeat = callback

    def _run_node(self, script_args: list[str], timeout: int) -> None:
        cmd = ["node", RENDER_SCRIPT] + script_args

        # Popen rather than run so a cancel can kill node (and what it spawned):
        # own process group, registered with the cancel registry.
        process = subprocess.Popen(  # noqa: S603 — cmd is built here, not user input
            cmd,
            cwd=self._project_template_dir,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            start_new_session=True,
        )
        REGISTRY.register(process)

        started = time.monotonic()
        stderr_lines: list[str] = []
        # None until renderMedia starts: bundling comes first and reports nothing.
        latest_percent: list[int | None] = [None]
        done = threading.Event()

        # Both pipes are drained on their own threads: reading one while node
        # blocks writing the other would deadlock once a pipe buffer fills.
        def drain_stdout() -> None:
            for line in process.stdout:
                match = _PROGRESS_LINE_RE.match(line)
                if match:
                    latest_percent[0] = min(100, int(match.group(1)))

        def drain_stderr() -> None:
            for line in process.stderr:
                stderr_lines.append(line)

        def beat() -> None:
            while not done.wait(HEARTBEAT_INTERVAL_SECONDS):
                try:
                    self._on_heartbeat(time.monotonic() - started, None, latest_percent[0])
                except Exception:  # noqa: BLE001 — progress is UX-only
                    logger.exception("Heartbeat callback failed; continuing the render")

        readers = [
            threading.Thread(target=drain_stdout, daemon=True),
            threading.Thread(target=drain_stderr, daemon=True),
        ]
        for reader in readers:
            reader.start()
        heartbeat = None
        if self._on_heartbeat is not None:
            heartbeat = threading.Thread(target=beat, daemon=True)
            heartbeat.start()

        try:
            returncode = process.wait(timeout=timeout)
        except subprocess.TimeoutExpired as exc:
            process.kill()
            process.wait()
            raise AnimationEngineError(f"Remotion render timed out after {timeout}s") from exc
        finally:
            REGISTRY.unregister(process)
            done.set()
            for reader in readers:
                reader.join(timeout=5)
            if heartbeat is not None:
                heartbeat.join(timeout=1)

        if returncode != 0:
            stderr = "".join(stderr_lines)
            logger.warning("Remotion render failed: %s", stderr)
            raise AnimationEngineError(f"Remotion render failed:\n{stderr}")

    def _entry_path(self) -> str:
        """Where the Creator's script gets written before bundle() reads it.

        Deliberately a **fixed** path inside the project template's own
        `src/` directory, not the per-project media_dir: the entry file's
        `import {TitleText} from './conceptflow-mini/primitives'` is a
        relative ES module specifier resolved against the *importing file's
        own location* — writing it anywhere outside `src/` breaks that
        import. Same tradeoff, same reasoning, as the discarded Motion
        Canvas attempt's `_scene_path()`: one render at a time shares this
        slot, which already holds in practice since
        RenderScriptCommandHandler/ValidateScriptCommandHandler process one
        message at a time per consumer.
        """
        return os.path.join(self._project_template_dir, "src", ENTRY_FILENAME)

    def _media_dir_for(self, project_id: str) -> tuple[str, bool]:
        if self._cache_root is None:
            return tempfile.mkdtemp(prefix="remotion-media-"), True
        media_dir = os.path.join(self._cache_root, project_id)
        os.makedirs(media_dir, exist_ok=True)
        return media_dir, False


def _extract_narrations(script_content: str) -> list[str]:
    body = _narrations_body(script_content)
    if body is None:
        return []
    return [m.group(2) for m in _STRING_LITERAL_RE.finditer(body)]


def _extract_shot_line_counts(script_content: str) -> list[int] | None:
    """`shotLineCounts` of the script, or None when it declares none."""
    match = _SHOT_LINE_COUNTS_RE.search(_strip_comments(script_content))
    if match is None:
        return None
    counts: list[int] = []
    for item in (part.strip() for part in match.group(1).split(",")):
        if not item:
            continue
        if not item.isdigit() or int(item) < 1:
            raise AnimationEngineError(f"shotLineCounts must list whole numbers >= 1, got {item!r}")
        counts.append(int(item))
    return counts


def _segments_from(
    narration_segments, shot_line_counts: list[int] | None = None
) -> tuple[list[dict], list[float]]:
    """The composition's `segments` prop and the second each narration line
    starts at (`wait_offsets`: one per narration line, in order).

    Without `shot_line_counts` every narration line is one shot. With them,
    the lines of a shot are laid end to end inside its segment,
    LINE_GAP_SECONDS apart, and the segment carries `lines`: the frame, from
    the start of the shot, each of its lines starts at.
    """
    ordered = sorted(narration_segments, key=lambda s: s.scene_index)
    counts = shot_line_counts if shot_line_counts is not None else [1] * len(ordered)
    if sum(counts) != len(ordered):
        raise AnimationEngineError(
            f"shotLineCounts adds up to {sum(counts)} lines but the script has "
            f"{len(ordered)} narration lines"
        )
    shot_gap_frames = round(INTER_SHOT_GAP_SECONDS * FPS)
    line_gap_frames = round(LINE_GAP_SECONDS * FPS)
    segments: list[dict] = []
    wait_offsets: list[float] = []
    frame_cursor = 0
    position = 0
    for shot_index, count in enumerate(counts):
        shot_start = frame_cursor
        lines: list[int] = []
        for line_index, seg in enumerate(ordered[position:position + count]):
            if line_index > 0:
                frame_cursor += line_gap_frames
            lines.append(frame_cursor - shot_start)
            wait_offsets.append(frame_cursor / FPS)
            frame_cursor += max(1, round(seg.duration_seconds * FPS))
        position += count
        segment: dict = {"startFrame": shot_start, "durationInFrames": frame_cursor - shot_start}
        if shot_line_counts is not None:
            segment["lines"] = lines
        segments.append(segment)
        if shot_index < len(counts) - 1:
            frame_cursor += shot_gap_frames
    return segments, wait_offsets


def _probe_duration(video_path: str) -> float:
    result = subprocess.run(
        [
            "ffprobe", "-v", "error",
            "-show_entries", "format=duration",
            "-of", "csv=p=0",
            video_path,
        ],
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        raise AnimationEngineError(f"ffprobe failed on the rendered video: {result.stderr}")
    try:
        return float(result.stdout.strip())
    except ValueError as exc:
        raise AnimationEngineError(
            f"ffprobe returned an unreadable duration: {result.stdout!r}"
        ) from exc
