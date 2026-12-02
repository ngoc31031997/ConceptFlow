"""RemotionScriptRenderer — feature/remotion-engine.

The subprocess layer (`node render.mjs`,
`ffprobe`) is monkeypatched in every test — these never invoke real Node or
Remotion.
"""

from __future__ import annotations

import io
import json
import time

import pytest

from adapters.rendering.material_table import MaterialTableError
from adapters.rendering.remotion_renderer import RemotionScriptRenderer, _extract_narrations
from domain.errors import AnimationEngineError
from domain.models import NarrationSegment, ScriptRenderRequest
from tests.kit_fixtures import phatsang_kit
from tests.material_fixtures import StaticMaterialTable, system_materials_prop

ENTRY_SCRIPT = """
import {registerRoot, Composition} from 'remotion';
export const narrations: string[] = ["dong mot", "dong hai"];
registerRoot(() => <Composition id="creator" component={() => null} />);
"""


def make_request(tmp_path, **overrides) -> ScriptRenderRequest:
    kwargs = dict(
        project_id="proj-1",
        script_content=ENTRY_SCRIPT,
        scene_class_name="creator",
        narration_segments=[
            NarrationSegment(scene_index=0, duration_seconds=2.0),
            NarrationSegment(scene_index=1, duration_seconds=3.0),
        ],
        engine="remotion",
        kit=phatsang_kit(),
    )
    kwargs.update(overrides)
    return ScriptRenderRequest(**kwargs)


class TestExtractNarrations:
    def test_extracts_double_quoted_array(self):
        assert _extract_narrations(ENTRY_SCRIPT) == ["dong mot", "dong hai"]

    def test_extracts_single_quoted_array(self):
        script = "export const narrations = ['a', 'b', 'c'];"
        assert _extract_narrations(script) == ["a", "b", "c"]

    def test_no_narrations_export_returns_empty(self):
        assert _extract_narrations("export default function() {}") == []

    def test_extracts_template_literal_array(self):
        script = "export const narrations: string[] = [`dong mot`, `dong hai`];"
        assert _extract_narrations(script) == ["dong mot", "dong hai"]

    def test_bracket_inside_a_narration_does_not_truncate_the_array(self):
        script = 'export const narrations: string[] = ["Xem muc [1] nhe.", "dong hai"];'
        assert _extract_narrations(script) == ["Xem muc [1] nhe.", "dong hai"]

    def test_ignores_a_narrations_array_left_in_a_comment(self):
        script = (
            '// narrations = ["gia 1", "gia 2", "gia 3"]\n'
            'export const narrations: string[] = ["that 1", "that 2"];'
        )
        assert _extract_narrations(script) == ["that 1", "that 2"]

    def test_ignores_an_unrelated_const_without_export(self):
        script = (
            "const myNarrations = ['rac 1', 'rac 2'];\n"
            "export const narrations = ['that 1', 'that 2'];"
        )
        assert _extract_narrations(script) == ["that 1", "that 2"]


class TestDryRun:
    def test_returns_narrations_in_order(self, tmp_path):
        renderer = RemotionScriptRenderer(StaticMaterialTable(), project_template_dir=str(tmp_path))
        result = renderer.dry_run(make_request(tmp_path))
        assert result.narrations == ["dong mot", "dong hai"]

    def test_raises_when_no_narrations(self, tmp_path):
        renderer = RemotionScriptRenderer(StaticMaterialTable(), project_template_dir=str(tmp_path))
        request = make_request(tmp_path, script_content="export default function() {}")
        with pytest.raises(AnimationEngineError, match="no narration"):
            renderer.dry_run(request)



class _FakeNode:
    """Stands in for the `node render.mjs` Popen: the renderer starts it in its
    own process group and registers it for cancellation, then streams both
    pipes line by line while it waits for the exit code."""

    def __init__(self, returncode=0, stderr="", stdout="", on_start=None, run_seconds=0.0):
        self.returncode = returncode
        self.stdout = io.StringIO(stdout)
        self.stderr = io.StringIO(stderr)
        self._on_start = on_start
        self._run_seconds = run_seconds
        self.pid = 0

    def factory(self, cmd, *args, **kwargs):
        if self._on_start:
            self._on_start(cmd)
        return self

    def wait(self, timeout=None):
        time.sleep(self._run_seconds)
        return self.returncode

    def kill(self):
        pass


def _ffprobe(stdout):
    return lambda *a, **k: type("R", (), {"returncode": 0, "stdout": stdout, "stderr": ""})()


class TestRender:
    def test_render_invokes_node_and_moves_output(self, tmp_path, monkeypatch):
        template_dir = tmp_path / "remotion_project"
        (template_dir / "src").mkdir(parents=True)
        media_root = tmp_path / "media"

        captured_cmd = {}

        def start_node(cmd):
            captured_cmd["cmd"] = cmd
            # Simulate the Node driver writing the output file it was told to.
            with open(cmd[cmd.index("--out") + 1], "wb") as f:
                f.write(b"fake video bytes")

        monkeypatch.setattr(
            "adapters.rendering.remotion_renderer.subprocess.Popen", _FakeNode(on_start=start_node).factory
        )
        monkeypatch.setattr("adapters.rendering.remotion_renderer.subprocess.run", _ffprobe("12.3"))

        renderer = RemotionScriptRenderer(
            StaticMaterialTable(),
            project_template_dir=str(template_dir), cache_root=str(media_root)
        )
        output_path = str(tmp_path / "final.mp4")
        result = renderer.render(make_request(tmp_path), output_path)

        assert captured_cmd["cmd"][0] == "node"
        assert "--entry" in captured_cmd["cmd"]
        assert "--id" in captured_cmd["cmd"]
        assert "creator" in captured_cmd["cmd"]
        assert result.video_path == output_path
        assert result.video_duration_seconds == 12.3
        # segment 0 starts at frame 0 (t=0s); segment 1 starts after 2s * 30fps = 60
        # frames plus the inter-shot gap (0.3s = 9 frames) = 69 frames = 2.3s
        assert result.wait_offsets == [0.0, 2.3]

        # The entry file lands at the fixed src/ path, not the media dir —
        # see RemotionScriptRenderer._entry_path()'s docstring.
        assert (template_dir / "src" / "CreatorEntry.tsx").read_text(encoding="utf-8") == ENTRY_SCRIPT

        # props.json carries frame-based timing, derived from real durations.
        props_files = list(media_root.glob("*/cf_props.json"))
        assert len(props_files) == 1
        props = json.loads(props_files[0].read_text())
        assert props["segments"] == [
            {"startFrame": 0, "durationInFrames": 60},
            {"startFrame": 69, "durationInFrames": 90},
        ]
        # No font chosen → the key is absent and conceptflow-mini keeps its default.
        assert "videoFont" not in props
        assert props["kit"] == phatsang_kit()
        assert props["materials"] == system_materials_prop()

    def test_render_passes_the_chosen_video_font(self, tmp_path, monkeypatch):
        template_dir = tmp_path / "remotion_project"
        (template_dir / "src").mkdir(parents=True)
        media_root = tmp_path / "media"

        def start_node(cmd):
            with open(cmd[cmd.index("--out") + 1], "wb") as f:
                f.write(b"fake video bytes")

        monkeypatch.setattr(
            "adapters.rendering.remotion_renderer.subprocess.Popen", _FakeNode(on_start=start_node).factory
        )
        monkeypatch.setattr("adapters.rendering.remotion_renderer.subprocess.run", _ffprobe("5.0"))
        renderer = RemotionScriptRenderer(
            StaticMaterialTable(),
            project_template_dir=str(template_dir), cache_root=str(media_root)
        )
        renderer.render(make_request(tmp_path, video_font="Montserrat"), str(tmp_path / "out.mp4"))

        props = json.loads(next(media_root.glob("*/cf_props.json")).read_text())
        assert props["videoFont"] == "Montserrat"

    def test_render_raises_on_nonzero_exit(self, tmp_path, monkeypatch):
        template_dir = tmp_path / "remotion_project"
        (template_dir / "src").mkdir(parents=True)
        monkeypatch.setattr(
            "adapters.rendering.remotion_renderer.subprocess.Popen",
            _FakeNode(returncode=1, stderr="boom").factory,
        )
        renderer = RemotionScriptRenderer(
            StaticMaterialTable(),
            project_template_dir=str(template_dir), cache_root=str(tmp_path / "media")
        )
        with pytest.raises(AnimationEngineError, match="boom"):
            renderer.render(make_request(tmp_path), str(tmp_path / "out.mp4"))

    def test_render_reports_renderMedia_percent_through_the_heartbeat(self, tmp_path, monkeypatch):
        template_dir = tmp_path / "remotion_project"
        (template_dir / "src").mkdir(parents=True)

        def start_node(cmd):
            with open(cmd[cmd.index("--out") + 1], "wb") as f:
                f.write(b"fake video bytes")

        # Unrelated stdout lines must be ignored; the last CF_PROGRESS wins.
        node = _FakeNode(
            stdout="Bundling...\nCF_PROGRESS 12\nCF_PROGRESS 57\n", on_start=start_node, run_seconds=0.2
        )
        monkeypatch.setattr("adapters.rendering.remotion_renderer.subprocess.Popen", node.factory)
        monkeypatch.setattr("adapters.rendering.remotion_renderer.subprocess.run", _ffprobe("5.0"))
        monkeypatch.setattr("adapters.rendering.remotion_renderer.HEARTBEAT_INTERVAL_SECONDS", 0.05)

        beats = []
        renderer = RemotionScriptRenderer(
            StaticMaterialTable(),
            project_template_dir=str(template_dir), cache_root=str(tmp_path / "media")
        )
        renderer.set_heartbeat(
            lambda elapsed, animation_index, percent: beats.append((animation_index, percent))
        )
        renderer.render(make_request(tmp_path), str(tmp_path / "out.mp4"))

        assert beats, "a render longer than the interval must beat at least once"
        assert beats[-1] == (None, 57)

    def test_render_raises_with_no_segments(self, tmp_path):
        renderer = RemotionScriptRenderer(StaticMaterialTable(), project_template_dir=str(tmp_path))
        request = make_request(tmp_path, narration_segments=[])
        with pytest.raises(AnimationEngineError, match="no narration_segments"):
            renderer.render(request, str(tmp_path / "out.mp4"))


class TestKit:
    def test_a_render_without_a_pinned_kit_is_refused_before_node_starts(self, tmp_path, monkeypatch):
        template_dir = tmp_path / "remotion_project"
        (template_dir / "src").mkdir(parents=True)
        started = []
        monkeypatch.setattr(
            "adapters.rendering.remotion_renderer.subprocess.Popen", lambda *a, **k: started.append(a)
        )
        renderer = RemotionScriptRenderer(
            StaticMaterialTable(),
            project_template_dir=str(template_dir), cache_root=str(tmp_path / "media")
        )
        with pytest.raises(AnimationEngineError, match="thiếu kit"):
            renderer.render(make_request(tmp_path, kit=None), str(tmp_path / "out.mp4"))
        assert started == []

    def test_a_render_whose_material_table_cannot_be_read_fails_before_node_starts(
        self, tmp_path, monkeypatch,
    ):
        template_dir = tmp_path / "remotion_project"
        (template_dir / "src").mkdir(parents=True)
        started = []
        monkeypatch.setattr(
            "adapters.rendering.remotion_renderer.subprocess.Popen", lambda *a, **k: started.append(a)
        )

        class Unreadable:
            def current(self):
                raise MaterialTableError("không đọc được bộ vật liệu: connection refused")

        renderer = RemotionScriptRenderer(
            Unreadable(), project_template_dir=str(template_dir), cache_root=str(tmp_path / "media"))
        with pytest.raises(AnimationEngineError, match="không đọc được bộ vật liệu"):
            renderer.render(make_request(tmp_path), str(tmp_path / "out.mp4"))
        assert started == []
