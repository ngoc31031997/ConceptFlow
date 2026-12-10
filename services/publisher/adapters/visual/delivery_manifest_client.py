"""HTTP client of visual-service's release route for a locked delivery-manifest.

Blocking (urllib): callers run it off the event loop.
"""

from __future__ import annotations

import json
import urllib.error
import urllib.parse
import urllib.request

from domain.errors import DeliveryRefusedError
from domain.models import DeliveryRelease
from domain.ports import DeliveryManifestPort

DEFAULT_TIMEOUT_SECONDS = 30


class VisualDeliveryManifestClient(DeliveryManifestPort):
    """Reads GET /internal/v1/visual/{id}/delivery-manifest/release.

    A 409 or 404 carries the Vietnamese reason the Creator sees; it becomes a
    DeliveryRefusedError so nothing is published."""

    def __init__(self, base_url: str, timeout_seconds: float = DEFAULT_TIMEOUT_SECONDS) -> None:
        self._base_url = base_url.rstrip("/")
        self._timeout_seconds = timeout_seconds

    def release(self, project_id: str, manifest_version: int, output_id: str) -> DeliveryRelease:
        query = urllib.parse.urlencode({"version": manifest_version, "output": output_id})
        project = urllib.parse.quote(project_id, safe="")
        url = f"{self._base_url}/internal/v1/visual/{project}/delivery-manifest/release?{query}"
        try:
            with urllib.request.urlopen(url, timeout=self._timeout_seconds) as response:  # noqa: S310
                body = json.loads(response.read())
        except urllib.error.HTTPError as exc:
            raise DeliveryRefusedError(_refusal_message(exc)) from exc
        except (urllib.error.URLError, TimeoutError, json.JSONDecodeError) as exc:
            raise DeliveryRefusedError(f"không đọc được delivery-manifest từ visual-service: {exc}") from exc
        return _to_release(body)


def _refusal_message(exc: urllib.error.HTTPError) -> str:
    """The owner's own message when it sent one, else the status line."""
    try:
        message = json.loads(exc.read()).get("error")
    except (ValueError, AttributeError):
        message = None
    return message or f"visual-service từ chối bản bàn giao (HTTP {exc.code})"


def _to_release(body: dict) -> DeliveryRelease:
    try:
        return DeliveryRelease(
            manifest_version=int(body["manifest_version"]),
            output_id=str(body["output_id"]),
            video_path=str(body["video_path"]),
            video_sha256=str(body["video_sha256"]),
            title=str(body["title"]),
            description=str(body.get("description") or ""),
            tags=tuple(body.get("tags") or ()),
            thumbnail_path=str(body.get("thumbnail_path") or ""),
            thumbnail_sha256=str(body.get("thumbnail_sha256") or ""),
            caption_path=str(body.get("caption_path") or ""),
            caption_sha256=str(body.get("caption_sha256") or ""),
            caption_language=str(body.get("caption_language") or ""),
        )
    except (KeyError, TypeError, ValueError) as exc:
        raise DeliveryRefusedError(
            f"delivery-manifest của visual-service thiếu hoặc sai trường: {exc}"
        ) from exc
