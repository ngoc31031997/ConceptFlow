"""The plan of a delivery package export (step 21), as visual-service sends it.

visual-service builds every text of the package and names every file to put
in it; this service checks the plan, then links or copies the files, cuts the
thumbnail, writes the texts verbatim, hashes everything and zips it. The
master is the very file final QC measured: it is linked or copied byte for
byte and never re-encoded. A plan this service cannot follow exactly is
refused with its reason, never repaired. See ADR-0068.
"""

from __future__ import annotations

import math
import os
import re
from collections.abc import Iterable
from dataclasses import dataclass

from domain.errors import MissingArtifactError
from domain.plan_fields import inside_folder, int_in, number
from domain.sound_mix import AUDIO_LIBRARY_FOLDER, SHARED_ROOT

DELIVERY_FOLDER = "delivery"
CHECKSUMS_NAME = "checksums.sha256"
THUMBNAIL_STEM = "thumbnail"
THUMBNAIL_PNG = "png"
THUMBNAIL_JPEG = "jpeg"
THUMBNAIL_EXTENSIONS = {THUMBNAIL_PNG: "png", THUMBNAIL_JPEG: "jpg"}
THUMBNAIL_FRAME = "frame"
THUMBNAIL_UPLOAD = "upload"
THUMBNAIL_KINDS = (THUMBNAIL_FRAME, THUMBNAIL_UPLOAD)
THUMBNAIL_SIDE_RANGE = (16, 7680)
THUMBNAIL_MAX_BYTES_RANGE = (1, 100 * 1024 * 1024)
VERSION_DIR = re.compile(r"v[1-9][0-9]*")
ZIP_NAME = re.compile(r"[A-Za-z0-9._-]+\.zip")
# One path segment of a file inside the package: no hidden names, nothing a
# shell or a zip reader would read differently.
SEGMENT = re.compile(r"[A-Za-z0-9_-][A-Za-z0-9._-]*")


@dataclass(frozen=True)
class PackageFile:
    """One file to place in the package: source on the shared volume, target
    relative to the export folder."""

    source: str
    target: str


@dataclass(frozen=True)
class PackageText:
    """One text file to write verbatim at target (relative to the export folder)."""

    target: str
    content: bytes


@dataclass(frozen=True)
class ThumbnailSpec:
    """How to make the thumbnail: a frame of the master at at_seconds, or the
    Creator's uploaded image at source; scaled and cropped to width × height,
    written as png, or as jpeg when the png is larger than max_bytes."""

    kind: str
    at_seconds: float | None
    source: str | None
    width: int
    height: int
    max_bytes: int
    target_dir: str

    def target(self, image_format: str) -> str:
        """The thumbnail's path relative to the export folder in that format."""
        return f"{self.target_dir}/{THUMBNAIL_STEM}.{THUMBNAIL_EXTENSIONS[image_format]}"


@dataclass(frozen=True)
class DeliveryExportPlan:
    """One export of one delivery manifest version, answered under export_no."""

    export_no: int
    project_id: str
    output_dir: str
    zip_name: str | None
    master: PackageFile
    thumbnail: ThumbnailSpec
    copies: tuple[PackageFile, ...]
    texts: tuple[PackageText, ...]

    @property
    def temp_dir(self) -> str:
        """The folder the package is written into before it is renamed to output_dir."""
        parent, name = os.path.split(self.output_dir)
        return os.path.join(parent, f".{name}.tmp")

    @property
    def project_dir(self) -> str:
        """The project's own folder on the shared volume."""
        return os.path.join(SHARED_ROOT, self.project_id)

    def sources(self) -> list[str]:
        """Every file the export reads from the shared volume."""
        paths = [self.master.source, *(c.source for c in self.copies)]
        if self.thumbnail.source is not None:
            paths.append(self.thumbnail.source)
        return paths


def _section(payload: dict, key: str) -> dict:
    value = payload.get(key)
    if not isinstance(value, dict):
        raise MissingArtifactError(f"thiếu {key}")
    return value


def _relative_target(value, what: str) -> str:
    """A path inside the export folder: relative, made of plain segments, no '..'."""
    if not isinstance(value, str) or not value:
        raise MissingArtifactError(f"{what}: thiếu đường dẫn đích")
    segments = value.split("/")
    if value.startswith("/") or not all(SEGMENT.fullmatch(s) for s in segments):
        raise MissingArtifactError(f"{what}: {value!r} không phải đường dẫn tương đối hợp lệ trong gói")
    return value


def _real_inside(path: str, folder: str) -> bool:
    real, root = os.path.realpath(path), os.path.realpath(folder)
    return os.path.commonpath([root, real]) == root and real != root


def _existing_source(value, folders: Iterable[str], what: str) -> str:
    """The normalized path of an existing file lying inside one of folders,
    also after its links are followed."""
    folders = list(folders)
    for folder in folders:
        try:
            path = inside_folder(value, folder, what, f"{folder}/")
        except MissingArtifactError:
            continue
        if not _real_inside(path, folder):
            raise MissingArtifactError(f"{what}: {value} trỏ ra ngoài {folder}/")
        if not os.path.isfile(path):
            raise MissingArtifactError(f"{what}: không có file {path}")
        return path
    if not isinstance(value, str) or not value:
        raise MissingArtifactError(f"{what}: thiếu đường dẫn")
    raise MissingArtifactError(f"{what}: {value} nằm ngoài {' hoặc '.join(f + '/' for f in folders)}")


def _output_dir(output: dict, project_id: str, export_no: int) -> str:
    """/shared/{project_id}/delivery/v{n}/e{export_no}, not yet existing."""
    delivery_root = os.path.join(SHARED_ROOT, project_id, DELIVERY_FOLDER)
    path = inside_folder(output.get("dir"), delivery_root, "output.dir", f"{delivery_root}/")
    version_dir, export_dir = os.path.split(path)
    if (
        os.path.dirname(version_dir) != delivery_root
        or not VERSION_DIR.fullmatch(os.path.basename(version_dir))
        or export_dir != f"e{export_no}"
    ):
        raise MissingArtifactError(f"output.dir: {path} phải là {delivery_root}/v{{n}}/e{export_no}")
    if os.path.lexists(path):
        raise MissingArtifactError(f"output.dir: {path} đã tồn tại, không ghi đè")
    return path


def _zip_name(output: dict) -> str | None:
    wanted = output.get("zip")
    if not isinstance(wanted, bool):
        raise MissingArtifactError("output.zip phải là true hoặc false")
    if not wanted:
        return None
    name = output.get("zip_name")
    if not isinstance(name, str) or not ZIP_NAME.fullmatch(name) or name.startswith("."):
        raise MissingArtifactError(f"output.zip_name: {name!r} không phải tên file zip hợp lệ")
    return name


def _project_folders(project_id: str) -> tuple[str, str]:
    return os.path.join(SHARED_ROOT, project_id), os.path.join(SHARED_ROOT, AUDIO_LIBRARY_FOLDER)


def _master(raw: dict, project_id: str) -> PackageFile:
    project, _ = _project_folders(project_id)
    return PackageFile(
        source=_existing_source(raw.get("from"), [project], "master.from"),
        target=_relative_target(raw.get("to"), "master.to"),
    )


def _thumbnail(raw: dict, project_id: str) -> ThumbnailSpec:
    project, _ = _project_folders(project_id)
    kind = raw.get("kind")
    if kind not in THUMBNAIL_KINDS:
        raise MissingArtifactError(f"thumbnail.kind {kind!r} không thuộc {', '.join(THUMBNAIL_KINDS)}")
    at_seconds = source = None
    if kind == THUMBNAIL_FRAME:
        at_seconds = number(raw, "at_seconds", "thumbnail")
        if at_seconds < 0:
            raise MissingArtifactError("thumbnail: at_seconds không được âm")
    else:
        source = _existing_source(raw.get("from"), [project], "thumbnail.from")
    return ThumbnailSpec(
        kind=kind,
        at_seconds=at_seconds,
        source=source,
        width=int_in(raw, "width", *THUMBNAIL_SIDE_RANGE, "thumbnail"),
        height=int_in(raw, "height", *THUMBNAIL_SIDE_RANGE, "thumbnail"),
        max_bytes=int_in(raw, "max_bytes", *THUMBNAIL_MAX_BYTES_RANGE, "thumbnail"),
        target_dir=_relative_target(raw.get("to_dir"), "thumbnail.to_dir"),
    )


def _copies(raw, project_id: str) -> tuple[PackageFile, ...]:
    if not isinstance(raw, list):
        raise MissingArtifactError("copies phải là mảng")
    folders = _project_folders(project_id)
    out = []
    for i, item in enumerate(raw):
        if not isinstance(item, dict):
            raise MissingArtifactError(f"copies[{i}] phải là object")
        out.append(
            PackageFile(
                source=_existing_source(item.get("from"), folders, f"copies[{i}].from"),
                target=_relative_target(item.get("to"), f"copies[{i}].to"),
            )
        )
    return tuple(out)


def _texts(raw) -> tuple[PackageText, ...]:
    if not isinstance(raw, list):
        raise MissingArtifactError("texts phải là mảng")
    out = []
    for i, item in enumerate(raw):
        if not isinstance(item, dict) or not isinstance(item.get("content"), str):
            raise MissingArtifactError(f"texts[{i}]: content phải là chuỗi")
        try:
            content = item["content"].encode("utf-8")
        except UnicodeEncodeError as exc:
            raise MissingArtifactError(f"texts[{i}]: content không phải UTF-8 hợp lệ") from exc
        out.append(PackageText(target=_relative_target(item.get("to"), f"texts[{i}].to"), content=content))
    return tuple(out)


def check_targets_distinct(targets: list[str]) -> None:
    """Refuses two files at the same path, and a file whose path is a folder of another."""
    seen: set[str] = set()
    for target in targets:
        if target in seen:
            raise MissingArtifactError(f"{target}: hai file cùng đường dẫn trong gói")
        seen.add(target)
    for target in targets:
        parts = target.split("/")
        for i in range(1, len(parts)):
            folder = "/".join(parts[:i])
            if folder in seen:
                raise MissingArtifactError(f"{folder}: vừa là file vừa là thư mục trong gói")


def parse_delivery_export_plan(payload: dict, project_id: str) -> DeliveryExportPlan:
    """Reads and checks the plan of an export_package command.

    output.dir is /shared/{project_id}/delivery/v{n}/e{export_no} and does not
    exist yet; master.from, thumbnail.from and copies[].from are existing
    files in the project's folder (copies may also come from the shared audio
    library); every target is a plain relative path, none repeats, none is
    checksums.sha256, the zip or a thumbnail name. A plan that breaks any of
    this raises MissingArtifactError naming what is wrong.
    """
    export_no = payload.get("export_no")
    if isinstance(export_no, bool) or not isinstance(export_no, int) or export_no < 1:
        raise MissingArtifactError("thiếu export_no")
    output = _section(payload, "output")
    output_dir = _output_dir(output, project_id, export_no)
    zip_name = _zip_name(output)
    master = _master(_section(payload, "master"), project_id)
    thumbnail = _thumbnail(_section(payload, "thumbnail"), project_id)
    copies = _copies(payload.get("copies", []), project_id)
    texts = _texts(payload.get("texts", []))

    reserved = [CHECKSUMS_NAME, *(thumbnail.target(f) for f in THUMBNAIL_EXTENSIONS)]
    if zip_name is not None:
        reserved.append(zip_name)
    targets = [master.target, *(c.target for c in copies), *(t.target for t in texts)]
    for target in targets:
        if target in reserved:
            raise MissingArtifactError(f"{target}: tên này do video-assembly ghi, không dùng được")
    check_targets_distinct([*targets, *reserved])
    return DeliveryExportPlan(
        export_no=export_no,
        project_id=project_id,
        output_dir=output_dir,
        zip_name=zip_name,
        master=master,
        thumbnail=thumbnail,
        copies=copies,
        texts=texts,
    )


def checksums_text(hashes: dict[str, str]) -> str:
    """The checksums.sha256 file in sha256sum format: one '<hex>  <path>' line
    per file, sorted by path, ending with a newline."""
    return "".join(f"{hashes[path]}  {path}\n" for path in sorted(hashes))


def required_free_bytes(source_bytes: int, zipped: bool, factor: float) -> int:
    """The free space an export needs before it starts: factor × the bytes it
    reads, doubled when the package is also zipped."""
    return math.ceil(factor * source_bytes * (2 if zipped else 1))


def format_bytes(value: int) -> str:
    """A byte count for a message the Creator reads, Vietnamese style (1,5 GB)."""
    if value < 1024:
        return f"{value} B"
    size = value / 1024
    for unit in ("KB", "MB"):
        if size < 1024:
            return f"{size:.1f} {unit}".replace(".", ",")
        size /= 1024
    return f"{size:.1f} GB".replace(".", ",")
