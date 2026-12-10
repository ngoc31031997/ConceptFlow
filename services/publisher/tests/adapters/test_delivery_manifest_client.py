"""Tests of the release client against a local HTTP server standing in for
visual-service."""

from __future__ import annotations

import json
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer

import pytest

from adapters.visual.delivery_manifest_client import VisualDeliveryManifestClient
from domain.errors import DeliveryRefusedError

RELEASE_BODY = {
    "manifest_version": 2,
    "output_id": "youtube",
    "video_path": "/shared/p1/delivery/v2/e1/final-video.mp4",
    "video_sha256": "aa",
    "thumbnail_path": "/shared/p1/delivery/v2/e1/thumbnail.png",
    "thumbnail_sha256": "bb",
    "caption_path": "/shared/p1/delivery/v2/e1/vi-VN.srt",
    "caption_sha256": "cc",
    "caption_language": "vi-VN",
    "title": "Tiêu đề",
    "description": "Mô tả",
    "tags": ["x", "y"],
}


@pytest.fixture
def visual_server():
    """Serves one canned (status, body) and records the request paths."""
    state = {"status": 200, "body": RELEASE_BODY, "paths": []}

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            state["paths"].append(self.path)
            raw = (
                json.dumps(state["body"]).encode() if not isinstance(state["body"], bytes) else state["body"]
            )
            self.send_response(state["status"])
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def log_message(self, *args):
            return

    server = HTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    state["url"] = f"http://127.0.0.1:{server.server_port}"
    yield state
    server.shutdown()
    server.server_close()
    thread.join()


def test_reads_the_release_with_version_and_output(visual_server) -> None:
    client = VisualDeliveryManifestClient(visual_server["url"])

    release = client.release("p1", 2, "youtube")

    assert visual_server["paths"] == [
        "/internal/v1/visual/p1/delivery-manifest/release?version=2&output=youtube"
    ]
    assert release.manifest_version == 2
    assert release.video_sha256 == "aa" and release.caption_language == "vi-VN"
    assert release.tags == ("x", "y") and release.description == "Mô tả"


@pytest.mark.parametrize(
    ("status", "code"),
    [
        (409, "final_qc_not_passed"),
        (409, "delivery_not_locked"),
        (409, "delivery_stale"),
        (409, "license_expired"),
        (404, ""),
    ],
)
def test_a_refusal_carries_the_owners_message(visual_server, status: int, code: str) -> None:
    visual_server["status"] = status
    visual_server["body"] = {"error": f"lý do {code}", "code": code}

    with pytest.raises(DeliveryRefusedError, match=f"lý do {code}"):
        VisualDeliveryManifestClient(visual_server["url"]).release("p1", 2, "youtube")


def test_a_refusal_without_a_body_message_names_the_status(visual_server) -> None:
    visual_server["status"] = 409
    visual_server["body"] = b"not json"

    with pytest.raises(DeliveryRefusedError, match="HTTP 409"):
        VisualDeliveryManifestClient(visual_server["url"]).release("p1", 2, "youtube")


def test_a_body_missing_a_required_field_is_refused(visual_server) -> None:
    visual_server["body"] = {k: v for k, v in RELEASE_BODY.items() if k != "video_sha256"}

    with pytest.raises(DeliveryRefusedError, match="thiếu hoặc sai trường"):
        VisualDeliveryManifestClient(visual_server["url"]).release("p1", 2, "youtube")


def test_an_unreachable_service_is_refused(visual_server) -> None:
    client = VisualDeliveryManifestClient("http://127.0.0.1:1", timeout_seconds=2)

    with pytest.raises(DeliveryRefusedError, match="không đọc được"):
        client.release("p1", 2, "youtube")
