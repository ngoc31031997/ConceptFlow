"""Ảnh xem trước cho một hình của thư viện minh hoạ.

Giống TypeScriptChecker: một tiến trình Node sống lâu
(`remotion_project/illustration_preview.mjs`) đóng gói host và mở trình duyệt
MỘT lần, rồi mỗi yêu cầu chỉ tốn một lần dựng. Một yêu cầu một lúc.

Mỗi yêu cầu mang `kit` và bộ vật liệu (`materials`), đọc lại từ bảng `materials` mỗi lần dựng.
"""

from __future__ import annotations

import json
import os
import queue
import shutil
import subprocess
import tempfile
import threading
import time
import uuid
from collections import deque
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path

from adapters.rendering.material_table import MaterialTableError
from adapters.rendering.remotion_renderer import _probe_duration
from adapters.rendering.typescript_checker import _pump
from application.illustration_ports import MaterialTablePort
from domain.errors import AnimationEngineError
from domain.shot_timeline import ShotBuilderUnavailableError, ShotBuildFailedError, ShotRenderCancelledError


class IllustrationPreviewError(RuntimeError):
    """Bộ dựng xem trước không chạy được (khác với hình vẽ sai)."""


#: Khoảng giây giữa hai lần xem cờ huỷ trong lúc chờ bộ dựng trả lời.
CANCEL_POLL_SECONDS = 0.5
CANCELLED_WHILE_BUILDING = "Creator đã huỷ bản render trong lúc dựng"


def _span(seconds: int) -> str:
    """Một khoảng thời gian để đọc: số phút khi chia hết cho 60, không thì số giây."""
    return f"{seconds // 60} phút" if seconds % 60 == 0 else f"{seconds} giây"


@dataclass(frozen=True)
class PreviewResult:
    ok: bool
    png: str = ""  # base64
    gif: str = ""  # base64
    error: str = ""


class IllustrationPreviewer:
    def __init__(
        self, project_dir: str | Path, materials: MaterialTablePort, timeout_seconds: int = 180,
        node: str = "node", video_timeout_seconds: int | None = None,
    ) -> None:
        self._dir = Path(project_dir)
        self._materials = materials
        self._timeout = timeout_seconds
        # Dựng cả một shot thành video lâu hơn nhiều so với một ảnh xem trước.
        self._video_timeout = video_timeout_seconds or timeout_seconds
        self._node = node
        self._lock = threading.Lock()
        self._proc: subprocess.Popen[str] | None = None
        self._replies: queue.Queue[str | None] = queue.Queue()
        self._stderr: deque[str] = deque(maxlen=40)

    def _start(self) -> None:
        script = self._dir / "illustration_preview.mjs"
        node = shutil.which(self._node)
        if node is None or not script.exists():
            raise IllustrationPreviewError(f"không chạy được {script} (node={node})")
        self._replies = queue.Queue()
        self._stderr.clear()
        self._proc = subprocess.Popen(
            [node, str(script)], cwd=self._dir,
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
            text=True, encoding="utf-8", bufsize=1, env={**os.environ, "NO_COLOR": "1"},
        )
        threading.Thread(target=_pump, args=(self._proc.stdout, self._replies.put), daemon=True).start()
        threading.Thread(
            target=_pump,
            args=(self._proc.stderr, lambda s: s is not None and self._stderr.append(s)),
            daemon=True,
        ).start()
        self._await(lambda reply: reply.get("ready") is True)

    def _stop(self) -> None:
        proc, self._proc = self._proc, None
        if proc is not None:
            try:
                proc.kill()
                proc.wait(timeout=5)
            except (OSError, subprocess.TimeoutExpired):
                pass

    def close(self) -> None:
        with self._lock:
            self._stop()

    def _await(
        self, match, timeout: int | None = None, task: str = "xem trước",
        on_other: Callable[[dict], None] | None = None,
        cancel: threading.Event | None = None, on_cancel: Callable[[], None] | None = None,
    ) -> dict:
        """Chờ dòng trả lời đầu tiên khớp `match`; dòng JSON khác (nếu có `on_other`) được đưa cho nó.

        Khi `cancel` được bật, `on_cancel` được gọi một lần (từ luồng đang chờ) rồi vẫn chờ câu trả lời.
        Quá `timeout` giây hay tiến trình thoát → dừng tiến trình và ném IllustrationPreviewError, nêu `task`.
        """
        limit = timeout or self._timeout
        deadline = time.monotonic() + limit
        asked_to_cancel = False
        while True:
            if cancel is not None and on_cancel is not None and not asked_to_cancel and cancel.is_set():
                asked_to_cancel = True
                on_cancel()
            wait = max(0.0, deadline - time.monotonic())
            if cancel is not None and not asked_to_cancel:
                wait = min(wait, CANCEL_POLL_SECONDS)
            try:
                line = self._replies.get(timeout=wait)
            except queue.Empty:
                if time.monotonic() < deadline:
                    continue
                self._stop()
                raise IllustrationPreviewError(f"{task} quá {_span(limit)}") from None
            if line is None:
                tail = "".join(self._stderr).strip()[-1500:]
                self._stop()
                raise IllustrationPreviewError(f"bộ dựng xem trước đã thoát: {tail or 'không có output'}")
            try:
                reply = json.loads(line)
            except ValueError:
                continue  # Remotion đôi khi in log ra stdout
            if match(reply):
                return reply
            if on_other is not None:
                on_other(reply)

    def materials(self) -> list[dict]:
        """Bộ vật liệu mà lượt dựng tiếp theo dùng; không đọc được thì ném IllustrationPreviewError."""
        try:
            return self._materials.current()
        except MaterialTableError as exc:
            raise IllustrationPreviewError(str(exc)) from exc

    def preview(
        self, kit: dict, name: str, code: str = "", props: dict | None = None, gif: bool = True,
        kind: str = "figure", views: tuple[str, ...] = (), states: tuple[str, ...] = (),
        cells: tuple[tuple[str, str], ...] = (), materials: list[dict] | None = None, background: str = "",
    ) -> PreviewResult:
        """Dựng ảnh xem trước (và GIF nếu `gif`) của một hình.

        `views` là các góc nhìn của tài sản theo thứ tự: rỗng thì dựng hình không có prop `angle` (hình thư
        viện), một góc thì ảnh đơn với prop `angle` đó, nhiều góc thì bảng turnaround mỗi góc một ô có nhãn.
        `states` là mã các trạng thái: một trạng thái thì ảnh đơn với prop `state` đó, nhiều trạng thái thì
        lưới mỗi trạng thái một ô có nhãn, vẽ ở góc đầu tiên của `views` (nếu có); rỗng thì không có prop
        `state`. Nhiều trạng thái và nhiều góc thì ảnh là lưới hàng trạng thái × cột góc: `cells` là các ô
        `(view, state)` được khai và được vẽ, ô khác để trống có nhãn "không khai".
        `materials` là bộ vật liệu người gọi đã dùng để kiểm; None thì đọc lại từ bảng.
        `background` là màu nền CSS của ảnh đơn hay lưới; rỗng thì dùng màu nền mặc định của host,
        `transparent` cho ảnh PNG có kênh alpha.
        """
        if materials is None:
            materials = self.materials()
        with self._lock:
            if self._proc is None or self._proc.poll() is not None:
                self._start()
            assert self._proc is not None and self._proc.stdin is not None
            rid = uuid.uuid4().hex
            msg = {
                "id": rid, "kit": kit, "materials": materials, "name": name, "props": props or {}, "gif": gif,
                "kind": kind, "views": list(views),
                "states": list(states), "cells": [{"view": v, "state": s} for v, s in cells],
            }
            if code:
                msg["code"] = code
            if background:
                msg["background"] = background
            try:
                self._proc.stdin.write(json.dumps(msg) + "\n")
                self._proc.stdin.flush()
            except OSError as exc:
                self._stop()
                raise IllustrationPreviewError(f"bộ dựng xem trước không nhận input: {exc}") from exc
            reply = self._await(lambda r: r.get("id") == rid)
        if reply.get("ok"):
            return PreviewResult(True, png=reply.get("png", ""), gif=reply.get("gif", ""))
        return PreviewResult(False, error=str(reply.get("error", "lỗi không rõ")))

    def still(
        self, kit: dict, materials: list[dict], composition: str, output: str, frame: int = 10,
        props: dict | None = None,
    ) -> None:
        """Dựng một khung của composition mẫu `composition` ra file `output` (PNG).

        Bộ vật liệu do người gọi đưa (lấy từ `materials()`), để khoá cache của ảnh và ảnh dựng ra
        dùng cùng một bộ."""
        with self._lock:
            if self._proc is None or self._proc.poll() is not None:
                self._start()
            assert self._proc is not None and self._proc.stdin is not None
            rid = uuid.uuid4().hex
            msg = {
                "id": rid, "op": "still", "kit": kit, "materials": materials, "composition": composition,
                "frame": frame, "props": props or {}, "output": output,
            }
            try:
                self._proc.stdin.write(json.dumps(msg) + "\n")
                self._proc.stdin.flush()
            except OSError as exc:
                self._stop()
                raise IllustrationPreviewError(f"bộ dựng xem trước không nhận input: {exc}") from exc
            reply = self._await(lambda r: r.get("id") == rid)
        if not reply.get("ok"):
            raise IllustrationPreviewError(str(reply.get("error", "lỗi không rõ")))

    def frame(self, spec: dict, output: str) -> None:
        """Dựng một khung storyboard 1280x720 (nhiều hình + nhãn chữ gắn vào hình) ra file `output` (PNG).

        `spec` mang kit, background, placements (mỗi cái có `asset_id`), camera_view, text_color và
        on_screen_text: mỗi nhãn `{text, min_px, target, style}`, `target` là `asset_id` của một placement.
        Bộ vật liệu được đọc ở đây và gửi kèm.
        """
        materials = self.materials()
        with self._lock:
            if self._proc is None or self._proc.poll() is not None:
                self._start()
            assert self._proc is not None and self._proc.stdin is not None
            rid = uuid.uuid4().hex
            msg = {**spec, "materials": materials, "id": rid, "op": "frame", "output": output}
            try:
                self._proc.stdin.write(json.dumps(msg) + "\n")
                self._proc.stdin.flush()
            except OSError as exc:
                self._stop()
                raise IllustrationPreviewError(f"bộ dựng xem trước không nhận input: {exc}") from exc
            reply = self._await(lambda r: r.get("id") == rid)
        if not reply.get("ok"):
            raise IllustrationPreviewError(str(reply.get("error", "lỗi không rõ")))

    def shot_still(self, scene: dict, width: int, height: int, fps: int, frames: int, frame: int) -> bytes:
        """PNG của khung `frame` của một shot do bộ dựng cảnh (`ShotScene`) dựng ở cỡ `width`x`height`.

        `scene` là thân của `domain.shot_timeline.build_scene_spec`. Cảnh không dựng được (code tài nguyên ném
        lỗi, bộ phận được điều khiển không vẽ ra...) → ShotBuildFailedError; bộ dựng không chạy được →
        ShotBuilderUnavailableError. File ảnh tạm bị xoá trước khi trả.
        """
        try:
            materials = self.materials()
        except IllustrationPreviewError as exc:
            raise ShotBuilderUnavailableError(str(exc)) from exc
        folder = tempfile.mkdtemp(prefix="shot-still-")
        output = os.path.join(folder, "still.png")
        try:
            with self._lock:
                try:
                    if self._proc is None or self._proc.poll() is not None:
                        self._start()
                    assert self._proc is not None and self._proc.stdin is not None
                    rid = uuid.uuid4().hex
                    msg = {**scene, "materials": materials, "id": rid, "op": "shot", "width": width,
                           "height": height, "fps": fps, "frames": frames, "frame": frame, "output": output}
                    try:
                        self._proc.stdin.write(json.dumps(msg) + "\n")
                        self._proc.stdin.flush()
                    except OSError as exc:
                        self._stop()
                        raise IllustrationPreviewError(f"bộ dựng xem trước không nhận input: {exc}") from exc
                    reply = self._await(lambda r: r.get("id") == rid)
                except IllustrationPreviewError as exc:
                    raise ShotBuilderUnavailableError(str(exc)) from exc
            if not reply.get("ok"):
                raise ShotBuildFailedError(str(reply.get("error", "lỗi không rõ")))
            return Path(output).read_bytes()
        finally:
            shutil.rmtree(folder, ignore_errors=True)

    def shot_video(
        self, scene: dict, width: int, height: int, fps: int, frames: int, video_path: str, poster_path: str,
        on_progress: Callable[[int], None] | None = None, cancel: threading.Event | None = None,
    ) -> float:
        """Dựng cả shot (`ShotScene`) thành mp4 h264 `video_path` và PNG khung cuối `poster_path`.

        `on_progress` nhận phần trăm đã dựng (0–100) mỗi khi nó đổi, gọi từ luồng đang chờ bộ dựng.
        `cancel` bật (trước hay trong lúc dựng) → bộ dựng dừng lượt này, giữ tiến trình và trình duyệt cho
        lượt sau, và hàm ném ShotRenderCancelledError. Trả thời lượng của mp4 đo bằng ffprobe. Cảnh không dựng
        được hay file ra không đọc được → ShotBuildFailedError; bộ dựng không chạy được (kể cả quá giờ) →
        ShotBuilderUnavailableError.
        """

        def progress_line(reply: dict) -> None:
            percent = reply.get("progress")
            if on_progress is not None and reply.get("id") == rid and isinstance(percent, int):
                on_progress(percent)

        def send_cancel() -> None:
            try:
                assert self._proc is not None and self._proc.stdin is not None
                self._proc.stdin.write(json.dumps({"op": "cancel", "id": rid}) + "\n")
                self._proc.stdin.flush()
            except OSError as exc:
                self._stop()
                raise IllustrationPreviewError(f"bộ dựng không nhận lệnh dừng: {exc}") from exc

        try:
            materials = self.materials()
        except IllustrationPreviewError as exc:
            raise ShotBuilderUnavailableError(str(exc)) from exc
        with self._lock:
            if cancel is not None and cancel.is_set():
                raise ShotRenderCancelledError("Creator đã huỷ bản render trước khi dựng")
            try:
                if self._proc is None or self._proc.poll() is not None:
                    self._start()
                assert self._proc is not None and self._proc.stdin is not None
                rid = uuid.uuid4().hex
                msg = {**scene, "materials": materials, "id": rid, "op": "shot_video", "width": width,
                       "height": height, "fps": fps, "frames": frames, "output": video_path,
                       "poster": poster_path}
                try:
                    self._proc.stdin.write(json.dumps(msg) + "\n")
                    self._proc.stdin.flush()
                except OSError as exc:
                    self._stop()
                    raise IllustrationPreviewError(f"bộ dựng xem trước không nhận input: {exc}") from exc
                # Dòng tiến độ cũng mang `id`; chỉ dòng có `ok` là trả lời.
                reply = self._await(
                    lambda r: r.get("id") == rid and "ok" in r, self._video_timeout, task="dựng video shot",
                    on_other=progress_line, cancel=cancel, on_cancel=send_cancel)
            except IllustrationPreviewError as exc:
                raise ShotBuilderUnavailableError(str(exc)) from exc
        if reply.get("cancelled"):
            raise ShotRenderCancelledError(str(reply.get("error") or CANCELLED_WHILE_BUILDING))
        if not reply.get("ok"):
            raise ShotBuildFailedError(str(reply.get("error", "lỗi không rõ")))
        try:
            return _probe_duration(video_path)
        except AnimationEngineError as exc:
            raise ShotBuildFailedError(str(exc)) from exc
