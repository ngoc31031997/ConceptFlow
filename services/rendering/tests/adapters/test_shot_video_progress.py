"""Bộ dựng video shot nói chuyện với tiến trình Node: dòng tiến độ, câu trả lời và quá giờ.

Dùng một script Node giả đứng thay `illustration_preview.mjs`, nên không cần Remotion hay trình duyệt.
"""

from __future__ import annotations

import shutil
import threading

import pytest

from adapters.rendering.illustration_previewer import IllustrationPreviewer
from domain.shot_timeline import ShotBuilderUnavailableError, ShotBuildFailedError, ShotRenderCancelledError
from tests.material_fixtures import StaticMaterialTable

needs_node = pytest.mark.skipif(shutil.which("node") is None, reason="cần node")

# Báo sẵn sàng, rồi với mỗi yêu cầu gửi ba dòng tiến độ và một câu trả lời hỏng (để không cần ffprobe).
REPLYING = """
import {createInterface} from 'node:readline';
const out = (m) => process.stdout.write(JSON.stringify(m) + '\\n');
out({ready: true});
createInterface({input: process.stdin}).on('line', (line) => {
  const req = JSON.parse(line);
  for (const p of [0, 40, 100]) out({id: req.id, progress: p});
  out({id: 'someone-else', progress: 7});
  out({id: req.id, ok: false, error: 'cảnh hỏng'});
});
"""

# Báo sẵn sàng rồi không bao giờ trả lời.
SILENT = """
import {createInterface} from 'node:readline';
process.stdout.write(JSON.stringify({ready: true}) + '\\n');
createInterface({input: process.stdin}).on('line', () => {});
"""


# Như illustration_preview.mjs: một shot_video chạy tới khi dòng `cancel` của nó tới, rồi trả lời `cancelled`;
# yêu cầu sau đó được trả lời bình thường (cùng tiến trình).
STOPPABLE = """
import {createInterface} from 'node:readline';
const out = (m) => process.stdout.write(JSON.stringify(m) + '\\n');
out({ready: true});
const running = new Set();
createInterface({input: process.stdin}).on('line', (line) => {
  const req = JSON.parse(line);
  if (req.op === 'cancel') {
    const error = 'Creator đã huỷ bản render trong lúc dựng';
    if (running.delete(req.id)) out({id: req.id, ok: false, cancelled: true, error});
    return;
  }
  if (req.op === 'shot_video' && req.output.endsWith('slow.mp4')) {
    running.add(req.id);
    out({id: req.id, progress: 10});
    return;
  }
  out({id: req.id, ok: false, error: 'pid ' + process.pid});
});
"""


def builder(tmp_path, script: str, video_timeout: int = 30) -> IllustrationPreviewer:
    (tmp_path / "illustration_preview.mjs").write_text(script, encoding="utf-8")
    return IllustrationPreviewer(tmp_path, StaticMaterialTable([]), timeout_seconds=30,
                                 video_timeout_seconds=video_timeout)


@needs_node
def test_progress_lines_of_the_build_reach_the_callback_and_are_not_taken_for_its_answer(tmp_path):
    previewer = builder(tmp_path, REPLYING)
    seen: list[int] = []
    try:
        with pytest.raises(ShotBuildFailedError, match="cảnh hỏng"):
            previewer.shot_video({}, 1280, 720, 30, 30, str(tmp_path / "a.mp4"), str(tmp_path / "a.png"),
                                 on_progress=seen.append)
    finally:
        previewer.close()
    assert seen == [0, 40, 100]


@needs_node
def test_a_build_past_its_limit_says_the_shot_video_took_too_long(tmp_path):
    previewer = builder(tmp_path, SILENT, video_timeout=1)
    try:
        with pytest.raises(ShotBuilderUnavailableError, match="^dựng video shot quá 1 giây$"):
            previewer.shot_video({}, 1280, 720, 30, 30, str(tmp_path / "a.mp4"), str(tmp_path / "a.png"))
    finally:
        previewer.close()


@needs_node
def test_a_cancel_stops_the_running_build_and_keeps_the_builder_for_the_next_one(tmp_path):
    previewer = builder(tmp_path, STOPPABLE)
    cancel = threading.Event()

    def stop_after_progress(percent: int) -> None:
        cancel.set()

    try:
        with pytest.raises(ShotRenderCancelledError, match="trong lúc dựng"):
            previewer.shot_video({}, 1280, 720, 30, 30, str(tmp_path / "slow.mp4"), str(tmp_path / "a.png"),
                                 on_progress=stop_after_progress, cancel=cancel)
        first = previewer._proc.pid
        with pytest.raises(ShotBuildFailedError, match=f"pid {first}"):
            previewer.shot_video({}, 1280, 720, 30, 30, str(tmp_path / "b.mp4"), str(tmp_path / "b.png"))
    finally:
        previewer.close()


@needs_node
def test_a_build_cancelled_before_it_is_sent_never_reaches_the_builder(tmp_path):
    previewer = builder(tmp_path, STOPPABLE)
    cancel = threading.Event()
    cancel.set()
    try:
        with pytest.raises(ShotRenderCancelledError, match="trước khi dựng"):
            previewer.shot_video({}, 1280, 720, 30, 30, str(tmp_path / "slow.mp4"), str(tmp_path / "a.png"),
                                 cancel=cancel)
        assert previewer._proc is None
    finally:
        previewer.close()
