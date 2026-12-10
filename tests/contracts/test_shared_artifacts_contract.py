"""Every service's artifact_paths helper must agree with docs/contracts/shared-artifacts.md."""

import importlib.util
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2] / "services"


def _load(service: str):
    path = ROOT / service / "adapters" / "storage" / "artifact_paths.py"
    spec = importlib.util.spec_from_file_location(f"{service.replace('-', '_')}_artifact_paths", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_paths_match_the_contract():
    tts, rendering, va = _load("tts"), _load("rendering"), _load("video-assembly")
    assert tts.compute_audio_path("P", 3, "v", "x").startswith("/shared/P/audio/")
    assert tts.compute_line_audio_path("P", "b1.2", "0123456789ab") == "/shared/P/audio/b1-2_0123456789ab.wav"
    assert rendering.compute_video_path("P") == "/shared/P/video/rendered.mp4"
    assert rendering.compute_timing_path("P") == "/shared/P/video/timing.json"
    assert va.video_output_path("P") == "/shared/P/video/final.mp4"
    assert va.caption_output_path("P") == "/shared/P/video/final.srt"
    assert va.edit_output_dir("P") == "/shared/P/edit"
    assert va.sound_output_dir("P") == "/shared/P/sound"
    assert va.delivery_output_dir("P") == "/shared/P/delivery"
    assert not hasattr(rendering, "compute_channel_asset_path")  # intro/outro only come from uploads
    assert va.normalized_channel_asset_path("intro", "q").startswith("/shared/channel-assets/intro/q/")


def test_each_purge_touches_only_its_own_files(tmp_path):
    tts, rendering, va = _load("tts"), _load("rendering"), _load("video-assembly")
    files = {
        "tts": "audio/0.wav", "rendering": "video/rendered.mp4", "rendering2": "video/timing.json",
        "va": "video/final.mp4", "va2": "video/final.srt",
        "va3": "edit/v1/b2/picture-lock-v1.mp4", "va4": "edit/v1/b2/edit-project/timeline.json",
        "va5": "sound/v1/m2/final-mix.wav", "va6": "sound/v1/m2/stems/bed.wav",
        "va7": "delivery/v1/e3/final-video.mp4", "va8": "delivery/v1/.e4.tmp/checksums.sha256",
        "gateway": "thumbnail/t.png", "gateway2": "music/m.mp3",
    }

    def build():
        for rel in files.values():
            p = tmp_path / "P" / rel
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_bytes(b"x")

    def present():
        return {k for k, rel in files.items() if (tmp_path / "P" / rel).exists()}

    for mod in (tts, rendering, va):
        mod.SHARED_VOLUME_ROOT = str(tmp_path)
    build()
    tts.purge_project_artifacts("P")
    assert present() == set(files) - {"tts"}
    rendering.purge_project_artifacts("P")
    assert present() == set(files) - {"tts", "rendering", "rendering2"}
    va.purge_project_artifacts("P")
    assert present() == {"gateway", "gateway2"}  # the Gateway's uploads are not theirs to delete
    assert not (tmp_path / "P" / "edit").exists(), "video-assembly removes its whole edit/ folder"
    assert not (tmp_path / "P" / "sound").exists(), "video-assembly removes its whole sound/ folder"
    assert not (tmp_path / "P" / "delivery").exists(), "video-assembly removes its whole delivery/ folder"


def test_project_folders_of_rendering_are_in_the_contract():
    doc = (ROOT.parent / "docs" / "contracts" / "shared-artifacts.md").read_text(encoding="utf-8")
    storage = ROOT / "rendering" / "adapters" / "storage"
    for module, folder in (("asset_production_files", "asset-production"), ("shot_render_files", "animation")):
        assert f"/shared/{{project_id}}/{folder}/" in doc
        assert f'"{folder}"' in (storage / f"{module}.py").read_text(encoding="utf-8")


def test_the_picture_lock_folder_of_video_assembly_is_in_the_contract():
    doc = (ROOT.parent / "docs" / "contracts" / "shared-artifacts.md").read_text(encoding="utf-8")
    va = _load("video-assembly")
    folder = va.EDIT_FOLDER
    assert f"| `/shared/{{project_id}}/{folder}/v{{n}}/b{{b}}/picture-lock-v{{n}}.mp4`" in doc
    row = next(line for line in doc.splitlines() if f"/shared/{{project_id}}/{folder}/" in line)
    assert "| video-assembly |" in row, "edit/ is written by video-assembly"
    assert va.edit_output_dir("P") == f"/shared/P/{folder}"


def test_the_sound_mix_folder_of_video_assembly_is_in_the_contract():
    doc = (ROOT.parent / "docs" / "contracts" / "shared-artifacts.md").read_text(encoding="utf-8")
    va = _load("video-assembly")
    folder = va.SOUND_FOLDER
    assert f"| `/shared/{{project_id}}/{folder}/v{{n}}/m{{m}}/final-mix.wav`" in doc
    row = next(line for line in doc.splitlines() if f"/shared/{{project_id}}/{folder}/" in line)
    assert "| video-assembly |" in row, "sound/ is written by video-assembly"
    assert va.sound_output_dir("P") == f"/shared/P/{folder}"


def test_the_delivery_folder_of_video_assembly_is_in_the_contract():
    doc = (ROOT.parent / "docs" / "contracts" / "shared-artifacts.md").read_text(encoding="utf-8")
    va = _load("video-assembly")
    folder = va.DELIVERY_FOLDER
    assert f"| `/shared/{{project_id}}/{folder}/v{{n}}/e{{e}}/final-video.mp4`" in doc
    row = next(line for line in doc.splitlines() if f"/shared/{{project_id}}/{folder}/" in line)
    assert "| video-assembly |" in row, "delivery/ is written by video-assembly"
    assert va.delivery_output_dir("P") == f"/shared/P/{folder}"
    domain = ROOT / "video-assembly" / "domain" / "delivery_package.py"
    assert f'DELIVERY_FOLDER = "{folder}"' in domain.read_text(encoding="utf-8")


def test_the_audio_library_folder_of_the_gateway_is_in_the_contract():
    doc = (ROOT.parent / "docs" / "contracts" / "shared-artifacts.md").read_text(encoding="utf-8")
    row = next(line for line in doc.splitlines() if line.startswith("| `/shared/audio-library/{asset_id}/source.{ext}`"))
    assert "| api-gateway |" in row, "audio-library/ is written by api-gateway"
    handler = ROOT / "api-gateway" / "src" / "handlers" / "audioLibraryHandler.js"
    assert "'audio-library'" in handler.read_text(encoding="utf-8")
