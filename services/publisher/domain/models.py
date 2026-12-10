"""Domain value objects for the Publisher Service (module-structure.md)."""

from __future__ import annotations

from dataclasses import dataclass, field
from datetime import datetime


@dataclass(frozen=True)
class OAuthApp:
    """One Google OAuth client — i.e. one GCP project, i.e. one quota bucket
    (ADR-0026 tier 1).

    Sourced from a client_secret*.json file in the secrets directory. The
    number of apps controls throughput (each GCP project gets its own
    10,000 units/day, and videos.insert costs 1,600); the number of
    credentials controls how many channels can be published to. Those are
    two independent axes, which is why this is a separate type from
    OAuthCredential rather than fields on it.
    """

    client_id: str
    client_secret: str
    project_id: str
    redirect_uris: tuple[str, ...] = ()
    source_file: str = ""

    @property
    def label(self) -> str:
        """Human-facing name for the app picker — the GCP project id is what
        the Creator sees in Cloud Console, so it is what they can match on."""
        return self.project_id or self.client_id.split("-")[0]

    def accepts_redirect(self, redirect_uri: str) -> bool:
        """Google matches redirect URIs byte-for-byte, so this comparison is
        deliberately exact — a trailing-slash difference is a real mismatch,
        not a near miss."""
        return redirect_uri in self.redirect_uris


@dataclass(frozen=True)
class OAuthCredential:
    """One consented YouTube channel (ADR-0026 tier 2; ADR-0016: plaintext,
    local-only threat model).

    Keyed by channel_id rather than a fixed id=1 row: a Google account can
    own many channels (its personal one plus any number of Brand Accounts),
    and a token is bound to exactly the one channel picked at consent time,
    so "one Google account" is not a useful key.

    client_id records which app minted this credential. That is not
    bookkeeping — a refresh token can only be refreshed with the very
    client_id/secret pair that issued it, so once more than one app exists
    a single global pair fails with invalid_client.
    """

    access_token: str
    refresh_token: str
    expires_at: datetime
    channel_id: str
    client_id: str = ""
    channel_title: str = ""
    is_default: bool = False
    # The scopes Google actually granted at consent, not the scopes the app
    # asked for (a Creator can decline one on Google's consent screen). An
    # empty tuple means "no scopes recorded", which is read as
    # "youtube.upload only" — never as "has force-ssl too"
    # (ADR-0028). Deliberately not Optional: "no scopes recorded" and "we
    # checked and there are none" would otherwise be indistinguishable.
    scopes: tuple[str, ...] = ()


@dataclass(frozen=True)
class PublishRequest:
    """Input to publishing — video artifact plus YouTube metadata (Story E2)."""

    project_id: str
    video_path: str
    title: str
    description: str | None = None
    tags: list[str] = field(default_factory=list)
    visibility: str = ""
    publish_at: str | None = None  # RFC3339 — only valid alongside visibility == "private"
    thumbnail_path: str | None = None  # absolute path on shared_artifacts, from a manual upload
    channel_id: str | None = None  # None => the default channel
    # The .srt Video Assembly wrote when subtitle_mode asked
    # for a caption track. None when subtitles are off or burn-in only.
    caption_path: str | None = None
    # BCP-47 language the caption track is in — required
    # by captions.insert, and needed to tell YouTube what to auto-translate
    # FROM. Only meaningful alongside caption_path.
    caption_language: str | None = None


@dataclass(frozen=True)
class DeliveryRelease:
    """What visual-service lets the publisher upload for one locked
    delivery-manifest version and output: absolute file paths with the
    SHA-256 recorded in the manifest, and the texts to publish with them.

    An empty thumbnail or caption path means the manifest carries none."""

    manifest_version: int
    output_id: str
    video_path: str
    video_sha256: str
    title: str
    description: str = ""
    tags: tuple[str, ...] = ()
    thumbnail_path: str = ""
    thumbnail_sha256: str = ""
    caption_path: str = ""
    caption_sha256: str = ""
    caption_language: str = ""


@dataclass(frozen=True)
class DeliveryPublishCommand:
    """The publish_delivery command: which locked manifest version and output
    to publish and with which channel settings. Files and texts are not in the
    command; they come from the released manifest."""

    publish_no: int
    manifest_version: int
    output_id: str
    visibility: str
    publish_at: str | None = None
    channel_id: str | None = None  # None => the default channel


@dataclass(frozen=True)
class PublishResult:
    """Output of publishing, returned as the event payload.

    Deliberately minimal (Business Rule 5) — GUI only needs the URL to
    show the Creator a link to their published video.
    """

    youtube_video_url: str
    # Unlike a failed thumbnail (visible the moment the
    # Creator opens YouTube), a failed or skipped caption upload is
    # otherwise silent, so it has to travel back through the result rather
    # than live only in a log line:
    #   None             — no caption_path was requested
    #   "uploaded"       — captions.insert succeeded
    #   "skipped_no_scope" — credential was not granted the force-ssl scope
    #   "failed"         — captions.insert was attempted and raised
    caption_status: str | None = None
