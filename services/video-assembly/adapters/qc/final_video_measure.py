"""FfmpegFinalVideoMeasurer: raw measurements of a finished mp4 for the final QC.

Composes the shared probes of `ffmpeg_probe` into the `measurements` shape of
the final-qc contract. Nothing is judged here. A measurement that fails leaves
its field out rather than carrying a made-up number; only a file that cannot
be read at all is an error. Nothing is written to disk. See ADR-0067.
"""

from __future__ import annotations

from adapters.qc.ffmpeg_probe import (
    DEFAULT_QC_TIMEOUT_SECONDS,
    detect_black_segments,
    measure_ebur128,
    probe_format,
    probe_publish_attributes,
    probe_streams,
)
from domain.errors import AssemblyEngineError
from domain.final_qc_measure import FinalVideoMeasurePlan

_VIDEO = "video"
_AUDIO = "audio"


def _present(**values) -> dict:
    return {key: value for key, value in values.items() if value is not None}


class FfmpegFinalVideoMeasurer:
    """Measures a final video with ffprobe and ffmpeg."""

    def __init__(self, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS) -> None:
        self._timeout = timeout_seconds

    def measure(self, plan: FinalVideoMeasurePlan) -> dict:
        """Returns the measurements of plan.video_path; raises AssemblyEngineError
        when ffprobe cannot read the file."""
        path = plan.video_path
        streams = probe_streams(path, self._timeout)
        if streams is None:
            raise AssemblyEngineError(f"ffprobe không đọc được {path}")
        has_video = any(s.get("codec_type") == _VIDEO for s in streams)
        audio = next((s for s in streams if s.get("codec_type") == _AUDIO), None)

        container = probe_format(path, self._timeout)
        attributes = probe_publish_attributes(path, self._timeout) if has_video else {}

        measurements: dict = {
            "format": _present(
                format_name=container.get("format_name"),
                duration_seconds=container.get("duration"),
                size_bytes=container.get("size"),
                bit_rate=container.get("bit_rate"),
                faststart=attributes.get("faststart"),
                has_video=has_video,
                has_audio=audio is not None,
            )
        }
        if attributes:
            measurements["video"] = _present(
                codec_name=attributes.get("codec_name"),
                profile=attributes.get("profile"),
                pix_fmt=attributes.get("pix_fmt"),
                width=attributes.get("width"),
                height=attributes.get("height"),
                frame_rate=attributes.get("frame_rate"),
                duration_seconds=attributes.get("duration"),
                start_time=attributes.get("start_time"),
            )
        if audio is not None:
            measurements["audio"] = _present(
                codec_name=audio.get("codec_name"),
                sample_rate=audio.get("sample_rate"),
                channels=audio.get("channels"),
                duration_seconds=audio.get("duration"),
                start_time=audio.get("start_time"),
            )
            loudness = measure_ebur128(path, self._timeout)
            if loudness:
                measurements["loudness"] = loudness
        if has_video:
            black = detect_black_segments(
                path,
                plan.black.min_seconds,
                plan.black.pixel_threshold,
                plan.black.picture_threshold,
                self._timeout,
            )
            if black is not None:
                measurements["black_segments"] = black
        return measurements
