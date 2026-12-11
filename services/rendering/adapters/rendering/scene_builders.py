"""The two scene builders of the rendering service and the gates that queue their work.

A builder is one long-lived Node process (IllustrationPreviewer) that takes one request at a time.
Short builds (library previews, storyboard frames, stills, a shot timeline's check still) share
`preview`; a shot's whole video goes to `video`, which has its own process and gate. A video takes
minutes, so with one shared builder every preview asked for during a render would wait for it.
See ADR-0063.
"""

from __future__ import annotations

import asyncio
from dataclasses import dataclass
from pathlib import Path

from adapters.rendering.illustration_previewer import IllustrationPreviewer
from application.illustration_ports import MaterialTablePort


@dataclass(frozen=True)
class SceneBuilders:
    """The preview builder and the shot video builder, each with the gate its builds queue behind."""

    preview: IllustrationPreviewer
    preview_gate: asyncio.Semaphore
    video: IllustrationPreviewer
    video_gate: asyncio.Semaphore

    def close(self) -> None:
        """Stops both Node processes; a builder that never started is left as it is."""
        self.preview.close()
        self.video.close()


def scene_builders(
    project_dir: str | Path, materials: MaterialTablePort, preview_timeout_seconds: int,
    video_timeout_seconds: int,
) -> SceneBuilders:
    """Builds the two builders; neither starts its Node process until its first build."""
    return SceneBuilders(
        preview=IllustrationPreviewer(project_dir, materials, timeout_seconds=preview_timeout_seconds),
        preview_gate=asyncio.Semaphore(1),
        video=IllustrationPreviewer(
            project_dir, materials, timeout_seconds=preview_timeout_seconds,
            video_timeout_seconds=video_timeout_seconds),
        video_gate=asyncio.Semaphore(1),
    )
