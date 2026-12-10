"""Domain-specific exceptions for the Publisher Service."""

from __future__ import annotations

VALID_VISIBILITIES = ("public", "unlisted", "private")


class InvalidPublishRequestError(Exception):
    """Raised when zero-trust validation of a publish_video request fails:
    missing/nonexistent video_path, empty title, or invalid visibility
    (Business Rule 1, 2, 4)."""


class MissingCredentialError(Exception):
    """Raised when publishing is attempted before OAuth authentication
    (Story E1) has completed."""


class DeliveryRefusedError(Exception):
    """Raised when a delivery publication must not go ahead: the locked
    delivery-manifest cannot be released (not locked, final QC not passed,
    stale, licence expired, unknown output), it cannot be read, or a file
    does not match the SHA-256 recorded in it. The message is shown to the
    Creator as the reason of the failed publication."""


class UploadError(Exception):
    """Raised when the YouTube upload fails (network/API error) or times
    out after UPLOAD_TIMEOUT_SECONDS (Business Rule 8).

    A transient failure — mapped to a publish_failed event the
    Orchestrator/GUI may retry.
    """
