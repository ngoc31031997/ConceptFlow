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
import threading
import time
import uuid
from collections import deque
from dataclasses import dataclass
from pathlib import Path

from adapters.rendering.material_table import MaterialTableError
from adapters.rendering.typescript_checker import _pump
from application.illustration_ports import MaterialTablePort


class IllustrationPreviewError(RuntimeError):
    """Bộ dựng xem trước không chạy được (khác với hình vẽ sai)."""


@dataclass(frozen=True)
class PreviewResult:
    ok: bool
    png: str = ""  # base64
    gif: str = ""  # base64
    error: str = ""


class IllustrationPreviewer:
    def __init__(
        self, project_dir: str | Path, materials: MaterialTablePort, timeout_seconds: int = 180,
        node: str = "node",
    ) -> None:
        self._dir = Path(project_dir)
        self._materials = materials
        self._timeout = timeout_seconds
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

    def _await(self, match) -> dict:
        deadline = time.monotonic() + self._timeout
        while True:
            try:
                line = self._replies.get(timeout=max(0.0, deadline - time.monotonic()))
            except queue.Empty:
                self._stop()
                raise IllustrationPreviewError(f"xem trước quá {self._timeout}s") from None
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

    def materials(self) -> list[dict]:
        """Bộ vật liệu mà lượt dựng tiếp theo dùng; không đọc được thì ném IllustrationPreviewError."""
        try:
            return self._materials.current()
        except MaterialTableError as exc:
            raise IllustrationPreviewError(str(exc)) from exc

    def preview(
        self, kit: dict, name: str, code: str = "", props: dict | None = None, gif: bool = True,
        kind: str = "figure", views: tuple[str, ...] = (), states: tuple[str, ...] = (),
    ) -> PreviewResult:
        """Dựng ảnh xem trước (và GIF nếu `gif`) của một hình.

        `views` là các góc nhìn của tài sản theo thứ tự: rỗng thì dựng hình không có prop `angle` (hình thư
        viện), một góc thì ảnh đơn với prop `angle` đó, nhiều góc thì bảng turnaround mỗi góc một ô có nhãn.
        `states` là mã các trạng thái: một trạng thái thì ảnh đơn với prop `state` đó, nhiều trạng thái thì
        lưới mỗi trạng thái một ô có nhãn, vẽ ở góc đầu tiên của `views` (nếu có); rỗng thì không có prop
        `state`.
        """
        materials = self.materials()
        with self._lock:
            if self._proc is None or self._proc.poll() is not None:
                self._start()
            assert self._proc is not None and self._proc.stdin is not None
            rid = uuid.uuid4().hex
            msg = {
                "id": rid, "kit": kit, "materials": materials, "name": name, "props": props or {}, "gif": gif,
                "kind": kind, "views": list(views),
                "states": list(states),
            }
            if code:
                msg["code"] = code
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
