"""Unit tests for PublishDeliveryUseCase: nothing is uploaded unless the manifest
is released and every file matches its recorded SHA-256. YouTube is a fake."""

from __future__ import annotations

import hashlib
from pathlib import Path

import pytest

from application.publish_delivery import PublishDeliveryUseCase
from application.publish_video import PublishVideoUseCase
from domain.errors import DeliveryRefusedError, MissingCredentialError
from domain.models import (
    DeliveryPublishCommand,
    DeliveryRelease,
    OAuthCredential,
    PublishRequest,
    PublishResult,
)
from domain.ports import DeliveryManifestPort, VideoPublisherPort
from tests.fakes import InMemoryCredentialStore, make_credential

PROJECT = "p1"


class FakeYouTube(VideoPublisherPort):
    def __init__(self) -> None:
        self.requests: list[PublishRequest] = []

    def publish(self, request: PublishRequest, credential: OAuthCredential) -> PublishResult:
        self.requests.append(request)
        return PublishResult(
            youtube_video_url="https://www.youtube.com/watch?v=abc", caption_status="uploaded"
        )


class FakeManifest(DeliveryManifestPort):
    def __init__(self, release: DeliveryRelease | None = None, refuse: str | None = None) -> None:
        self._release = release
        self._refuse = refuse
        self.calls: list[tuple[str, int, str]] = []

    def release(self, project_id: str, manifest_version: int, output_id: str) -> DeliveryRelease:
        self.calls.append((project_id, manifest_version, output_id))
        if self._refuse:
            raise DeliveryRefusedError(self._refuse)
        assert self._release is not None
        return self._release


def _sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def _write(shared: Path, name: str, data: bytes) -> str:
    path = shared / PROJECT / "delivery" / "v1" / "e1" / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)
    return str(path)


def _release(shared: Path, **overrides) -> DeliveryRelease:
    fields = dict(
        manifest_version=1,
        output_id="youtube",
        video_path=_write(shared, "final-video.mp4", b"video"),
        video_sha256=_sha(b"video"),
        title="Tiêu đề",
        description="Mô tả",
        tags=("a", "b"),
        thumbnail_path=_write(shared, "thumbnail.png", b"thumb"),
        thumbnail_sha256=_sha(b"thumb"),
        caption_path=_write(shared, "vi-VN.srt", b"caption"),
        caption_sha256=_sha(b"caption"),
        caption_language="vi-VN",
    )
    fields.update(overrides)
    return DeliveryRelease(**fields)


def _command(**overrides) -> DeliveryPublishCommand:
    fields = dict(publish_no=1, manifest_version=1, output_id="youtube", visibility="public")
    fields.update(overrides)
    return DeliveryPublishCommand(**fields)


def _use_case(manifest: FakeManifest, shared: Path, connected: bool = True):
    youtube = FakeYouTube()
    store = InMemoryCredentialStore([make_credential(channel_id="UC1")] if connected else [])
    return PublishDeliveryUseCase(manifest, PublishVideoUseCase(youtube, store), str(shared)), youtube


def test_publishes_the_exact_released_files_and_texts(tmp_path: Path) -> None:
    release = _release(tmp_path)
    use_case, youtube = _use_case(FakeManifest(release), tmp_path)

    result = use_case.publish(
        PROJECT, _command(publish_at="2026-12-20T10:00:00Z", visibility="private", channel_id="UC1")
    )

    assert result.youtube_video_url.endswith("abc")
    assert result.caption_status == "uploaded"
    [request] = youtube.requests
    assert request.video_path == release.video_path
    assert request.thumbnail_path == release.thumbnail_path
    assert request.caption_path == release.caption_path
    assert request.caption_language == "vi-VN"
    assert (request.title, request.description, request.tags) == ("Tiêu đề", "Mô tả", ["a", "b"])
    assert (request.visibility, request.publish_at, request.channel_id) == (
        "private",
        "2026-12-20T10:00:00Z",
        "UC1",
    )


def test_asks_the_manifest_for_the_commanded_version_and_output(tmp_path: Path) -> None:
    manifest = FakeManifest(_release(tmp_path))
    use_case, _ = _use_case(manifest, tmp_path)

    use_case.publish(PROJECT, _command(manifest_version=1, output_id="youtube"))

    assert manifest.calls == [(PROJECT, 1, "youtube")]


@pytest.mark.parametrize(
    "reason",
    [
        "Bước 20 chưa đạt (final_qc_not_passed)",
        "Bản bàn giao chưa chốt (delivery_not_locked)",
        "Bản bàn giao đã cũ (delivery_stale)",
        "Giấy phép hết hạn (license_expired)",
    ],
)
def test_does_not_publish_when_the_manifest_is_refused(tmp_path: Path, reason: str) -> None:
    use_case, youtube = _use_case(FakeManifest(refuse=reason), tmp_path)

    with pytest.raises(DeliveryRefusedError, match=reason.split(" (")[0]):
        use_case.publish(PROJECT, _command())

    assert youtube.requests == []


@pytest.mark.parametrize("field", ["video", "thumbnail", "caption"])
def test_does_not_publish_when_a_file_differs_from_its_hash(tmp_path: Path, field: str) -> None:
    release = _release(tmp_path, **{f"{field}_sha256": _sha(b"other")})
    use_case, youtube = _use_case(FakeManifest(release), tmp_path)

    with pytest.raises(DeliveryRefusedError, match="khác SHA-256 trong delivery-manifest v1"):
        use_case.publish(PROJECT, _command())

    assert youtube.requests == []


def test_does_not_publish_a_file_the_manifest_gives_no_hash_for(tmp_path: Path) -> None:
    use_case, youtube = _use_case(FakeManifest(_release(tmp_path, video_sha256="")), tmp_path)

    with pytest.raises(DeliveryRefusedError):
        use_case.publish(PROJECT, _command())

    assert youtube.requests == []


def test_does_not_publish_a_missing_file(tmp_path: Path) -> None:
    release = _release(tmp_path, video_path=str(tmp_path / PROJECT / "delivery" / "nope.mp4"))
    use_case, youtube = _use_case(FakeManifest(release), tmp_path)

    with pytest.raises(DeliveryRefusedError, match="không tồn tại"):
        use_case.publish(PROJECT, _command())

    assert youtube.requests == []


def test_does_not_publish_a_file_outside_the_delivery_folder(tmp_path: Path) -> None:
    outside = tmp_path / PROJECT / "edit" / "final.mp4"
    outside.parent.mkdir(parents=True)
    outside.write_bytes(b"video")
    release = _release(tmp_path, video_path=str(outside))
    use_case, youtube = _use_case(FakeManifest(release), tmp_path)

    with pytest.raises(DeliveryRefusedError, match="không nằm trong thư mục bàn giao"):
        use_case.publish(PROJECT, _command())

    assert youtube.requests == []


def test_does_not_publish_through_a_path_that_escapes_with_dotdot(tmp_path: Path) -> None:
    _write(tmp_path, "final-video.mp4", b"video")
    secret = tmp_path / PROJECT / "secret.mp4"
    secret.write_bytes(b"video")
    escaping = str(tmp_path / PROJECT / "delivery" / ".." / "secret.mp4")
    use_case, youtube = _use_case(FakeManifest(_release(tmp_path, video_path=escaping)), tmp_path)

    with pytest.raises(DeliveryRefusedError, match="không nằm trong thư mục bàn giao"):
        use_case.publish(PROJECT, _command())

    assert youtube.requests == []


def test_omits_thumbnail_and_caption_the_manifest_does_not_carry(tmp_path: Path) -> None:
    release = _release(
        tmp_path,
        thumbnail_path="",
        thumbnail_sha256="",
        caption_path="",
        caption_sha256="",
        caption_language="",
    )
    use_case, youtube = _use_case(FakeManifest(release), tmp_path)

    use_case.publish(PROJECT, _command())

    [request] = youtube.requests
    assert (
        request.thumbnail_path is None and request.caption_path is None and request.caption_language is None
    )


def test_a_disconnected_channel_is_not_published_to(tmp_path: Path) -> None:
    use_case, youtube = _use_case(FakeManifest(_release(tmp_path)), tmp_path, connected=False)

    with pytest.raises(MissingCredentialError):
        use_case.publish(PROJECT, _command())

    assert youtube.requests == []
