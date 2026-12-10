"""FfmpegDeliveryPackager: writes a delivery package from a DeliveryExportPlan.

Before anything is written the free space of the shared volume is checked
against the bytes the export reads. Then, inside a temporary folder next to
output.dir:

1. the master and every copy are hard-linked (no extra disk on the same
   volume), or copied when the volume refuses a link; the master is hashed
   at its source (source_sha256) and must hash the same once placed;
2. the thumbnail is cut by ffmpeg (a frame of the placed master, or the
   Creator's upload), scaled and cropped to the plan's size, written as png,
   or as jpeg when the png is larger than the plan allows;
3. the texts are written verbatim;
4. every file is hashed with SHA-256, checksums.sha256 is written in
   sha256sum format, and every file is read and hashed a second time;
5. when asked, everything is zipped (stored, ZIP64), the zip is read back
   through its CRCs and hashed.

The folder is renamed into place at the end, so a failed export leaves
nothing under the name visual-service points at. Nothing is re-encoded
except the thumbnail. See ADR-0068.
"""

from __future__ import annotations

import hashlib
import logging
import os
import shutil
import subprocess
import time
import zipfile
from collections.abc import Callable

from adapters.assembly.ffmpeg_animatic import FFMPEG_BINARY, probe_duration, probe_size
from adapters.messaging.cancellation import run_cancellable
from domain.delivery_package import (
    CHECKSUMS_NAME,
    THUMBNAIL_FRAME,
    THUMBNAIL_JPEG,
    THUMBNAIL_PNG,
    DeliveryExportPlan,
    PackageFile,
    checksums_text,
    format_bytes,
    required_free_bytes,
)
from domain.errors import AssemblyEngineError, MissingArtifactError

logger = logging.getLogger(__name__)

# Two hashing passes and a zip of a few GB; visual-service shows an export as
# failed after its own DELIVERY_EXPORT_TIMEOUT (30 minutes), so the export
# stops before that.
DEFAULT_DELIVERY_EXPORT_TIMEOUT_SECONDS = 1500
# Free space wanted on top of the bytes the export reads.
DEFAULT_MIN_FREE_FACTOR = 1.2
# Same quality as the auto thumbnail of the assembler.
JPEG_QUALITY = 3
FOLDER_MODE = 0o755
HASH_CHUNK_BYTES = 1024 * 1024


def sha256_file(path: str) -> str:
    """The SHA-256 of a file as 64 lowercase hex digits, read in chunks."""
    digest = hashlib.sha256()
    with open(path, "rb") as f:
        while chunk := f.read(HASH_CHUNK_BYTES):
            digest.update(chunk)
    return digest.hexdigest()


def place_file(source: str, target: str) -> bool:
    """Hard-links source at target, or copies it when the volume refuses a
    link (another file system, no link support). True when linked."""
    os.makedirs(os.path.dirname(target), mode=FOLDER_MODE, exist_ok=True)
    try:
        os.link(source, target)
        return True
    except OSError as exc:
        logger.info("hard link %s -> %s refused (%s), copying", source, target, exc)
    shutil.copyfile(source, target)
    return False


def package_files(folder: str) -> list[str]:
    """Every file under folder, as sorted paths relative to it with '/' separators."""
    out = []
    for root, _dirs, names in os.walk(folder):
        for name in names:
            rel = os.path.relpath(os.path.join(root, name), folder)
            out.append(rel.replace(os.sep, "/"))
    return sorted(out)


def thumbnail_args(
    source_args: list[str], width: int, height: int, quality: list[str], out: str
) -> list[str]:
    """ffmpeg arguments that write one frame of the input, scaled to cover
    width × height and cropped to it."""
    return [
        "-y",
        *source_args,
        "-frames:v",
        "1",
        "-vf",
        f"scale={width}:{height}:force_original_aspect_ratio=increase,crop={width}:{height}",
        *quality,
        "-update",
        "1",
        out,
    ]


def _default_free_bytes(path: str) -> int:
    return shutil.disk_usage(path).free


class FfmpegDeliveryPackager:
    """Writes the package folder of a plan and returns what was written, within a bounded time."""

    def __init__(
        self,
        timeout_seconds: int = DEFAULT_DELIVERY_EXPORT_TIMEOUT_SECONDS,
        min_free_factor: float = DEFAULT_MIN_FREE_FACTOR,
        free_bytes: Callable[[str], int] = _default_free_bytes,
    ) -> None:
        self._timeout_seconds = timeout_seconds
        self._min_free_factor = min_free_factor
        self._free_bytes = free_bytes

    def export(self, plan: DeliveryExportPlan) -> dict:
        """Writes plan.output_dir and returns {dir, files, checksums_path, zip,
        thumbnail, source_sha256, verified} with absolute paths.

        files lists every file of the folder (checksums.sha256 included, the
        zip not) as {path, sha256, size_bytes}. An input that does not match
        the plan raises MissingArtifactError; any other failure, including too
        little disk, a hash that does not read back the same and the time
        limit, is AssemblyEngineError. Either way output.dir is not created and
        the temporary folder is gone.
        """
        deadline = time.monotonic() + self._timeout_seconds
        try:
            self._check_free_space(plan)
            return self._run(plan, deadline)
        except (AssemblyEngineError, MissingArtifactError):
            raise
        except subprocess.TimeoutExpired as exc:
            raise AssemblyEngineError(f"xuất gói quá {self._timeout_seconds} s") from exc
        except Exception as exc:  # noqa: BLE001 — any engine failure becomes a domain error
            logger.exception("delivery export %s failed", plan.export_no)
            raise AssemblyEngineError(str(exc)) from exc

    def _check_free_space(self, plan: DeliveryExportPlan) -> None:
        source_bytes = sum(os.path.getsize(p) for p in plan.sources())
        source_bytes += sum(len(t.content) for t in plan.texts)
        need = required_free_bytes(source_bytes, plan.zip_name is not None, self._min_free_factor)
        free = self._free_bytes(plan.project_dir)
        if free < need:
            raise AssemblyEngineError(
                f"Không đủ dung lượng: cần {format_bytes(need)}, còn {format_bytes(free)}."
            )

    def _run(self, plan: DeliveryExportPlan, deadline: float) -> dict:
        tmp = plan.temp_dir
        os.makedirs(os.path.dirname(tmp), mode=FOLDER_MODE, exist_ok=True)
        if os.path.lexists(tmp):
            # Left by an earlier attempt at this same export that never finished.
            logger.warning("removing the unfinished export folder %s", tmp)
            shutil.rmtree(tmp)
        os.mkdir(tmp, FOLDER_MODE)
        try:
            source_sha256 = sha256_file(plan.master.source)
            for item in (plan.master, *plan.copies):
                self._remaining(deadline)
                place_file(item.source, self._at(tmp, item))
            for text in plan.texts:
                path = os.path.join(tmp, text.target)
                os.makedirs(os.path.dirname(path), mode=FOLDER_MODE, exist_ok=True)
                with open(path, "wb") as f:
                    f.write(text.content)
            thumbnail = self._thumbnail(plan, tmp, deadline)

            hashes = self._hash_all(tmp, package_files(tmp), deadline)
            if hashes[plan.master.target] != source_sha256:
                raise AssemblyEngineError(
                    f"{plan.master.target} khác byte với video đã qua QC ({plan.master.source})"
                )
            with open(os.path.join(tmp, CHECKSUMS_NAME), "w", encoding="utf-8", newline="\n") as f:
                f.write(checksums_text(hashes))
            hashes[CHECKSUMS_NAME] = sha256_file(os.path.join(tmp, CHECKSUMS_NAME))
            self._verify(tmp, hashes, deadline)

            zipped = None
            if plan.zip_name is not None:
                zipped = self._zip(tmp, plan.zip_name, sorted(hashes), deadline)

            if os.path.lexists(plan.output_dir):
                raise AssemblyEngineError(f"{plan.output_dir} đã tồn tại, không ghi đè")
            os.rename(tmp, plan.output_dir)
        finally:
            if os.path.lexists(tmp):
                try:
                    shutil.rmtree(tmp)
                except OSError:
                    logger.exception("could not remove the temporary export folder %s", tmp)
        return self._result(plan, hashes, thumbnail, zipped, source_sha256)

    @staticmethod
    def _at(folder: str, item: PackageFile) -> str:
        return os.path.join(folder, item.target)

    def _hash_all(self, folder: str, paths: list[str], deadline: float) -> dict[str, str]:
        hashes = {}
        for rel in paths:
            self._remaining(deadline)
            hashes[rel] = sha256_file(os.path.join(folder, rel))
        return hashes

    def _verify(self, folder: str, hashes: dict[str, str], deadline: float) -> None:
        """Reads every file a second time; the folder must hold exactly the
        hashed files, each with the same hash."""
        on_disk = package_files(folder)
        if on_disk != sorted(hashes):
            raise AssemblyEngineError(f"gói có file lạ hoặc thiếu file: {sorted(set(on_disk) ^ set(hashes))}")
        for rel, expected in self._hash_all(folder, on_disk, deadline).items():
            if expected != hashes[rel]:
                raise AssemblyEngineError(f"Băm đọc lại không khớp ở {rel}; file có thể hỏng khi ghi.")

    def _zip(self, folder: str, name: str, paths: list[str], deadline: float) -> dict:
        path = os.path.join(folder, name)
        with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_STORED, allowZip64=True) as archive:
            for rel in paths:
                self._remaining(deadline)
                archive.write(os.path.join(folder, rel), arcname=rel)
        self._remaining(deadline)
        with zipfile.ZipFile(path) as archive:
            broken = archive.testzip()
            if broken is not None:
                raise AssemblyEngineError(f"zip đọc lại lỗi CRC ở {broken}")
            if sorted(archive.namelist()) != paths:
                raise AssemblyEngineError("zip không chứa đúng tập file của gói")
        return {"name": name, "sha256": sha256_file(path), "size_bytes": os.path.getsize(path)}

    def _thumbnail(self, plan: DeliveryExportPlan, folder: str, deadline: float) -> dict:
        spec = plan.thumbnail
        if spec.kind == THUMBNAIL_FRAME:
            master = self._at(folder, plan.master)
            duration = probe_duration(master)
            if spec.at_seconds >= duration:
                raise MissingArtifactError(
                    f"thumbnail: khung {spec.at_seconds:g} s nằm ngoài video ({duration:.3f} s)"
                )
            source_args = ["-ss", f"{spec.at_seconds:.3f}", "-i", master]
        else:
            source_args = ["-i", spec.source]

        image_format = THUMBNAIL_PNG
        out = os.path.join(folder, spec.target(image_format))
        os.makedirs(os.path.dirname(out), mode=FOLDER_MODE, exist_ok=True)
        self._ffmpeg(thumbnail_args(source_args, spec.width, spec.height, [], out), deadline)
        size = self._written_size(out)
        if size > spec.max_bytes:
            os.remove(out)
            image_format = THUMBNAIL_JPEG
            out = os.path.join(folder, spec.target(image_format))
            quality = ["-q:v", str(JPEG_QUALITY)]
            self._ffmpeg(thumbnail_args(source_args, spec.width, spec.height, quality, out), deadline)
            size = self._written_size(out)
            if size > spec.max_bytes:
                raise AssemblyEngineError(
                    f"thumbnail jpg {format_bytes(size)} vẫn lớn hơn giới hạn {format_bytes(spec.max_bytes)}"
                )
        width, height = probe_size(out)
        if (width, height) != (spec.width, spec.height):
            raise AssemblyEngineError(f"thumbnail {width}×{height}, cần {spec.width}×{spec.height}")
        return {
            "target": spec.target(image_format),
            "width": width,
            "height": height,
            "format": image_format,
            "size_bytes": size,
        }

    @staticmethod
    def _written_size(path: str) -> int:
        if not os.path.isfile(path) or os.path.getsize(path) == 0:
            raise AssemblyEngineError(f"ffmpeg không ghi được {os.path.basename(path)}")
        return os.path.getsize(path)

    @staticmethod
    def _result(
        plan: DeliveryExportPlan, hashes: dict[str, str], thumbnail: dict, zipped, source_sha256
    ) -> dict:
        def absolute(rel: str) -> str:
            return os.path.join(plan.output_dir, rel)

        return {
            "dir": plan.output_dir,
            "files": [
                {"path": absolute(rel), "sha256": sha, "size_bytes": os.path.getsize(absolute(rel))}
                for rel, sha in sorted(hashes.items())
            ],
            "checksums_path": absolute(CHECKSUMS_NAME),
            "zip": None
            if zipped is None
            else {
                "path": absolute(zipped["name"]),
                "sha256": zipped["sha256"],
                "size_bytes": zipped["size_bytes"],
            },
            "thumbnail": {
                "path": absolute(thumbnail["target"]),
                "width": thumbnail["width"],
                "height": thumbnail["height"],
                "format": thumbnail["format"],
                "size_bytes": thumbnail["size_bytes"],
            },
            "source_sha256": source_sha256,
            "verified": True,
        }

    def _remaining(self, deadline: float) -> int:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise AssemblyEngineError(f"xuất gói quá {self._timeout_seconds} s")
        return max(1, int(remaining))

    def _ffmpeg(self, args: list[str], deadline: float) -> None:
        result = run_cancellable(
            [FFMPEG_BINARY, "-hide_banner", "-nostdin", "-v", "error", *args],
            timeout=self._remaining(deadline),
        )
        if result.returncode != 0:
            raise AssemblyEngineError(f"ffmpeg exited with code {result.returncode}: {result.stderr[-2000:]}")
