"""PublishDeliveryUseCase: publishes the files of a locked delivery-manifest.

The manifest is released by its owner (which re-checks final QC, the lock and
the licence), every file is hashed against the SHA-256 recorded in it, and only
then the existing PublishVideoUseCase uploads those exact files. See ADR-0068.
"""

from __future__ import annotations

import hashlib
import os

from application.publish_video import PublishVideoUseCase
from domain.errors import DeliveryRefusedError
from domain.models import DeliveryPublishCommand, DeliveryRelease, PublishRequest, PublishResult
from domain.ports import DeliveryManifestPort

DELIVERY_DIR = "delivery"
_HASH_CHUNK_BYTES = 1024 * 1024


class PublishDeliveryUseCase:
    """Publishes a locked delivery-manifest version to YouTube."""

    def __init__(
        self,
        manifest: DeliveryManifestPort,
        publish_video: PublishVideoUseCase,
        shared_dir: str,
    ) -> None:
        self._manifest = manifest
        self._publish_video = publish_video
        self._shared_dir = shared_dir

    def publish(self, project_id: str, command: DeliveryPublishCommand) -> PublishResult:
        """Uploads the released files of the command's manifest version.

        Raises:
            DeliveryRefusedError: the manifest cannot be released, or a file is
                missing, outside the project's delivery folder or differs from
                its recorded SHA-256. Nothing is uploaded.
            InvalidPublishRequestError, MissingCredentialError, UploadError:
                from PublishVideoUseCase.
        """
        release = self._manifest.release(project_id, command.manifest_version, command.output_id)
        self._verify(project_id, release)
        return self._publish_video.publish(
            PublishRequest(
                project_id=project_id,
                video_path=release.video_path,
                title=release.title,
                description=release.description,
                tags=list(release.tags),
                visibility=command.visibility,
                publish_at=command.publish_at,
                thumbnail_path=release.thumbnail_path or None,
                channel_id=command.channel_id,
                caption_path=release.caption_path or None,
                caption_language=release.caption_language or None,
            )
        )

    def _verify(self, project_id: str, release: DeliveryRelease) -> None:
        files = [(release.video_path, release.video_sha256)]
        if release.thumbnail_path:
            files.append((release.thumbnail_path, release.thumbnail_sha256))
        if release.caption_path:
            files.append((release.caption_path, release.caption_sha256))
        for path, expected in files:
            self._verify_file(project_id, release.manifest_version, path, expected)

    def _verify_file(self, project_id: str, version: int, path: str, expected_sha256: str) -> None:
        root = os.path.realpath(os.path.join(self._shared_dir, project_id, DELIVERY_DIR))
        resolved = os.path.realpath(path)
        if os.path.commonpath([root, resolved]) != root:
            raise DeliveryRefusedError(f"File {path} không nằm trong thư mục bàn giao của dự án; không đăng.")
        if not os.path.isfile(resolved):
            raise DeliveryRefusedError(f"File {path} không tồn tại; không đăng.")
        if not expected_sha256 or _sha256_of(resolved) != expected_sha256.lower():
            raise DeliveryRefusedError(
                f"File {path} khác SHA-256 trong delivery-manifest v{version}; không đăng."
            )


def _sha256_of(path: str) -> str:
    digest = hashlib.sha256()
    with open(path, "rb") as stream:
        for chunk in iter(lambda: stream.read(_HASH_CHUNK_BYTES), b""):
            digest.update(chunk)
    return digest.hexdigest()
