"""Shared-volume path convention for Video Assembly artifacts.

Pure filesystem helpers, no framework dependency — constructed directly by
the application/adapter layers rather than injected (dependency-injection.md).
"""

from __future__ import annotations

import os
import shutil

SHARED_VOLUME_ROOT = "/shared"
# Same folder name as domain.picture_lock.EDIT_FOLDER; this module stays
# import-free so the cross-service contract test can load it on its own.
EDIT_FOLDER = "edit"
# Same folder name as domain.sound_mix.SOUND_FOLDER, for the same reason.
SOUND_FOLDER = "sound"
# Same folder name as domain.delivery_package.DELIVERY_FOLDER, for the same reason.
DELIVERY_FOLDER = "delivery"


def video_output_path(project_id: str) -> str:
    """Conventional path: /shared/{project_id}/video/final.mp4"""
    return os.path.join(SHARED_VOLUME_ROOT, project_id, "video", "final.mp4")


def caption_output_path(project_id: str) -> str:
    """Conventional path for the caption track: same directory and
    stem as the video, .srt extension — mirrors video_output_path so the two
    artifacts are found the same way."""
    return os.path.join(SHARED_VOLUME_ROOT, project_id, "video", "final.srt")


def normalized_channel_asset_path(kind: str, render_quality: str) -> str:
    """Conventional path for a Creator-uploaded intro/outro after
    NormalizeChannelAssetCommandHandler transcodes it:
    /shared/channel-assets/{kind}/{render_quality}/normalized.mp4

    Keyed by render_quality: an uploaded file gets a real, quality-specific
    transcode here, one per render_quality.
    """
    return os.path.join(SHARED_VOLUME_ROOT, "channel-assets", kind, render_quality, "normalized.mp4")


def channel_asset_with_music_path(kind: str, render_quality: str, version: int) -> str:
    """Where NormalizeChannelAssetCommandHandler writes the intro/outro clip
    after muxing the Creator's music bed into it (the music is
    baked in at asset-build time, so per-project assembly never has to know
    about it):
    /shared/channel-assets/{kind}/{render_quality}/with_music_v{version}.mp4

    Versioned because the input of that mux is the currently active asset's
    own file — an unversioned name would have ffmpeg read and write the same
    path on the second music upload.
    """
    return os.path.join(
        SHARED_VOLUME_ROOT, "channel-assets", kind, render_quality, f"with_music_v{version}.mp4"
    )


def video_exists(video_path: str) -> bool:
    return os.path.isfile(video_path)


def ensure_parent_dir(path: str) -> None:
    os.makedirs(os.path.dirname(path), exist_ok=True)


def file_exists(path: str) -> bool:
    return os.path.isfile(path)


def _safe_project_id(project_id: str) -> str:
    """A project id is a single path segment. Anything else could make the
    purge delete outside the project's own directory."""
    if not project_id or project_id in (".", "..") or "/" in project_id or "\\" in project_id:
        raise ValueError(f"unsafe project_id {project_id!r}")
    return project_id


def _remove(path: str) -> None:
    try:
        os.remove(path)
    except FileNotFoundError:
        pass


def _rmdir_if_empty(path: str) -> None:
    try:
        os.rmdir(path)
    except OSError:
        pass  # not empty (another service's files) or already gone


def edit_output_dir(project_id: str) -> str:
    """Folder of every picture-lock build of a project (step 18):
    /shared/{project_id}/edit/, one v{n}/b{b}/ subfolder per build."""
    return os.path.join(SHARED_VOLUME_ROOT, project_id, EDIT_FOLDER)


def sound_output_dir(project_id: str) -> str:
    """Folder of every sound mix of a project (step 19):
    /shared/{project_id}/sound/, one v{n}/m{m}/ subfolder per mix."""
    return os.path.join(SHARED_VOLUME_ROOT, project_id, SOUND_FOLDER)


def delivery_output_dir(project_id: str) -> str:
    """Folder of every delivery package of a project (step 21):
    /shared/{project_id}/delivery/, one v{n}/e{e}/ subfolder per export."""
    return os.path.join(SHARED_VOLUME_ROOT, project_id, DELIVERY_FOLDER)


def purge_project_artifacts(project_id: str) -> None:
    """Remove what Video Assembly owns for a deleted project —
    final.mp4, final.srt and the whole edit/, sound/ and delivery/ folders
    (unfinished export folders included). Never
    touches rendered.mp4 or timing.json (rendering's), audio (tts's) or the
    shared audio library. Idempotent."""
    pid = _safe_project_id(project_id)
    project_dir = os.path.join(SHARED_VOLUME_ROOT, pid)
    video_dir = os.path.join(project_dir, "video")
    _remove(os.path.join(video_dir, "final.mp4"))
    _remove(os.path.join(video_dir, "final.srt"))
    _rmdir_if_empty(video_dir)
    for folder in (edit_output_dir(pid), sound_output_dir(pid), delivery_output_dir(pid)):
        try:
            shutil.rmtree(folder)
        except FileNotFoundError:
            pass
    _rmdir_if_empty(project_dir)
