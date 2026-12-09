"""Đo đạc cho QC — TOÀN BỘ I/O nằm ở đây.

`domain/qc_rules.py` là hàm thuần và không được biết ffmpeg tồn tại; module này
là chỗ duy nhất chạy tiến trình con để lấy số đo, rồi trả về dict thuần đưa
thẳng vào luật.

Mọi hàm ở đây **không ném**: một phép đo hỏng trả None/`{}` và luật tương ứng
im lặng bỏ qua: cổng QC hỏng không được biến thành cổng khoá. Việc
phân biệt "chấm được nhưng không có finding" với "không chấm được" là của
handler, dựa trên `probe_video()['ok']`.
"""

from __future__ import annotations

import json
import logging
import math
import os
import re
import subprocess

from adapters.assembly.ffmpeg_assembler import FFMPEG_BINARY, _probe_audio_duration

logger = logging.getLogger(__name__)

#: `-af loudnorm ... -f null -` đọc hết file một lượt. Trần thời gian riêng để
#: một file hỏng không treo consumer.
DEFAULT_QC_TIMEOUT_SECONDS = 600

LOUDNORM_MEASURE_FILTER = "loudnorm=I=-14:TP=-1.5:LRA=11:print_format=json"


def _run(cmd: list[str], timeout_seconds: int) -> subprocess.CompletedProcess | None:
    try:
        return subprocess.run(cmd, capture_output=True, text=True, timeout=timeout_seconds)
    except (OSError, subprocess.SubprocessError) as exc:
        logger.warning("QC probe %s failed: %s", cmd[0], exc)
        return None


def measure_loudness(
    video_path: str, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS
) -> float | None:
    """LUFS tích hợp thật của file cuối.

    `loudnorm ... print_format=json` in khối JSON ra STDERR sau mọi log khác —
    lấy khối `{...}` cuối cùng trong stderr chứ không parse cả stderr.
    """
    result = _run(
        [
            FFMPEG_BINARY, "-hide_banner", "-nostats",
            "-i", video_path,
            "-af", LOUDNORM_MEASURE_FILTER,
            "-f", "null", "-",
        ],
        timeout_seconds,
    )
    if result is None:
        return None
    payload = _last_json_object(result.stderr or "")
    if payload is None:
        logger.warning("loudnorm printed no JSON for %s", video_path)
        return None
    try:
        value = float(payload["input_i"])
    except (KeyError, TypeError, ValueError):
        return None
    # loudnorm báo -inf/-70 cho file câm; không có gì để chấm.
    return None if value <= -70.0 else value


def _last_json_object(text: str) -> dict | None:
    depth = 0
    start = None
    best = None
    for index, char in enumerate(text):
        if char == "{":
            if depth == 0:
                start = index
            depth += 1
        elif char == "}" and depth > 0:
            depth -= 1
            if depth == 0 and start is not None:
                best = text[start : index + 1]
    if best is None:
        return None
    try:
        parsed = json.loads(best)
    except json.JSONDecodeError:
        return None
    return parsed if isinstance(parsed, dict) else None


_PEAK_RE = re.compile(r"Peak_level=\s*(-?[\d.]+|-?inf)", re.IGNORECASE)


def measure_peak_dbfs(
    video_path: str, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS
) -> float | None:
    """Peak level (dBFS) qua `astats`. Lấy giá trị LỚN NHẤT trong mọi
    kênh/khối astats in ra — clipping ở một kênh vẫn là clipping."""
    result = _run(
        [
            FFMPEG_BINARY, "-hide_banner", "-nostats",
            "-i", video_path,
            "-af", "astats=metadata=1:reset=0",
            "-f", "null", "-",
        ],
        timeout_seconds,
    )
    if result is None:
        return None
    peaks = []
    for match in _PEAK_RE.finditer(result.stderr or ""):
        raw = match.group(1)
        try:
            peaks.append(float(raw))
        except ValueError:
            continue  # "-inf" — kênh câm
    return max(peaks) if peaks else None


def probe_publish_attributes(
    video_path: str, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS
) -> dict:
    """Thông số luồng hình đầu tiên và +faststart của file cuối: độ phân giải,
    framerate, pix_fmt, codec_name, profile, duration, start_time (mỗi giá trị
    chỉ có mặt khi ffprobe báo được).

    Trả `{}` khi ffprobe không đọc được — handler coi đó là không chấm được.
    """
    result = _run(
        [
            "ffprobe", "-v", "error",
            "-select_streams", "v:0",
            "-show_entries",
            "stream=codec_name,profile,width,height,pix_fmt,r_frame_rate,duration,start_time",
            "-of", "json",
            video_path,
        ],
        timeout_seconds,
    )
    if result is None or result.returncode != 0:
        logger.warning("ffprobe could not read %s for QC", video_path)
        return {}
    try:
        streams = json.loads(result.stdout or "{}").get("streams") or []
    except json.JSONDecodeError:
        return {}
    if not streams:
        return {}
    stream = streams[0]

    attributes: dict = {
        "width": stream.get("width"),
        "height": stream.get("height"),
        "pix_fmt": stream.get("pix_fmt"),
        "frame_rate": _parse_rational(stream.get("r_frame_rate")),
    }
    for key in ("codec_name", "profile"):
        if isinstance(stream.get(key), str) and stream[key]:
            attributes[key] = stream[key]
    for key in ("duration", "start_time"):
        value = _finite(str(stream.get(key, "")))
        if value is not None:
            attributes[key] = value
    faststart = _probe_faststart(video_path)
    if faststart is not None:
        attributes["faststart"] = faststart
    return attributes


def _parse_rational(raw: str | None) -> float | None:
    if not raw:
        return None
    numerator, _, denominator = str(raw).partition("/")
    try:
        value = float(numerator) / float(denominator or 1)
    except (ValueError, ZeroDivisionError):
        return None
    return value if value > 0 else None


def _probe_faststart(video_path: str) -> bool | None:
    """`+faststart` nghĩa là moov atom đứng TRƯỚC mdat. Đọc thẳng bảng atom ở
    đầu file thay vì gọi thêm công cụ ngoài: bốn byte độ dài + bốn byte tên,
    lặp cho tới khi gặp moov hoặc mdat."""
    try:
        with open(video_path, "rb") as handle:
            offset = 0
            size = os.path.getsize(video_path)
            while offset < size:
                handle.seek(offset)
                header = handle.read(8)
                if len(header) < 8:
                    return None
                box_size = int.from_bytes(header[:4], "big")
                box_type = header[4:8]
                if box_type == b"moov":
                    return True
                if box_type == b"mdat":
                    return False
                if box_size == 1:  # 64-bit largesize
                    extended = handle.read(8)
                    if len(extended) < 8:
                        return None
                    box_size = int.from_bytes(extended, "big")
                if box_size <= 0:
                    return None
                offset += box_size
    except OSError as exc:
        logger.warning("could not inspect atoms of %s: %s", video_path, exc)
        return None
    return None


EBUR128_FILTER = "ebur128=peak=true"
# The summary block ebur128 prints once the whole input is read.
_SUMMARY_MARK = "Summary:"
_INTEGRATED_RE = re.compile(r"I:\s*(-?[\d.]+|-?inf)\s*LUFS")
_LRA_RE = re.compile(r"LRA:\s*(-?[\d.]+|-?inf)\s*LU\b")
_TRUE_PEAK_RE = re.compile(r"True peak:\s*Peak:\s*(-?[\d.]+|-?inf)\s*dBFS")
# One per-100 ms frame line: "t: 1.2  TARGET:-23 LUFS    M: -20.1 S: ...".
_FRAME_RE = re.compile(r"\bt:\s*([\d.]+)\s+TARGET:.*?\bM:\s*(-?[\d.]+|-?inf)")
#: Below the EBU R128 absolute gate ebur128 reports −70 LUFS: nothing was measured.
EBUR128_SILENCE_LUFS = -70.0


def _ebur128_stderr(path: str, timeout_seconds: int) -> str | None:
    result = _run(
        [
            FFMPEG_BINARY, "-hide_banner", "-nostats",
            "-i", path,
            "-af", EBUR128_FILTER,
            "-f", "null", "-",
        ],
        timeout_seconds,
    )
    if result is None or result.returncode != 0:
        logger.warning("ebur128 could not read %s", path)
        return None
    return result.stderr or ""


def _finite(raw: str) -> float | None:
    try:
        value = float(raw)
    except ValueError:
        return None
    return value if math.isfinite(value) else None


def measure_ebur128(path: str, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS) -> dict:
    """Integrated loudness (LUFS), true peak (dBTP) and loudness range (LU)
    of a whole file, from one `ebur128=peak=true` pass.

    Returns {"integrated_lufs", "true_peak_dbtp", "loudness_range_lu"}; a value
    that could not be measured is left out (a silent file has no integrated
    loudness and no true peak), so no number is ever made up.
    """
    stderr = _ebur128_stderr(path, timeout_seconds)
    if stderr is None or _SUMMARY_MARK not in stderr:
        return {}
    summary = stderr[stderr.rindex(_SUMMARY_MARK):]
    out: dict = {}
    integrated = _INTEGRATED_RE.search(summary)
    if integrated:
        value = _finite(integrated.group(1))
        if value is not None and value > EBUR128_SILENCE_LUFS:
            out["integrated_lufs"] = value
    lra = _LRA_RE.search(summary)
    if lra:
        value = _finite(lra.group(1))
        if value is not None:
            out["loudness_range_lu"] = value
    peak = _TRUE_PEAK_RE.search(summary)
    if peak:
        value = _finite(peak.group(1))
        if value is not None:
            out["true_peak_dbtp"] = value
    return out


def measure_momentary_loudness(
    path: str, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS
) -> list[tuple[float, float]] | None:
    """Momentary loudness every 100 ms as (t, lufs): each value is the
    loudness of [t − 0.4 s; t]; a silent block is −inf. None when the file
    could not be read."""
    stderr = _ebur128_stderr(path, timeout_seconds)
    if stderr is None:
        return None
    frames = []
    for match in _FRAME_RE.finditer(stderr):
        try:
            frames.append((float(match.group(1)), float(match.group(2))))
        except ValueError:
            continue
    return frames or None


def probe_streams(path: str, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS) -> list[dict] | None:
    """Every stream of a media file as {codec_type, codec_name, start_time,
    duration, sample_rate, channels}, each value present only when ffprobe
    reports it (as a number where it is one). None when ffprobe cannot read the file."""
    result = _run(
        [
            "ffprobe", "-v", "error",
            "-show_entries", "stream=codec_type,codec_name,start_time,duration,sample_rate,channels",
            "-of", "json",
            path,
        ],
        timeout_seconds,
    )
    if result is None or result.returncode != 0:
        logger.warning("ffprobe could not read the streams of %s", path)
        return None
    try:
        raw_streams = json.loads(result.stdout or "{}").get("streams") or []
    except json.JSONDecodeError:
        return None
    streams = []
    for raw in raw_streams:
        stream: dict = {"codec_type": raw.get("codec_type")}
        if isinstance(raw.get("codec_name"), str) and raw["codec_name"]:
            stream["codec_name"] = raw["codec_name"]
        for key in ("start_time", "duration"):
            value = _finite(str(raw.get(key, "")))
            if value is not None:
                stream[key] = value
        for key in ("sample_rate", "channels"):
            try:
                stream[key] = int(raw[key])
            except (KeyError, TypeError, ValueError):
                continue
        streams.append(stream)
    return streams


def probe_format(path: str, timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS) -> dict:
    """Container-level facts of a media file: {format_name, duration, size,
    bit_rate}, each present only when ffprobe reports it (numbers as numbers).
    `{}` when ffprobe cannot read the file."""
    result = _run(
        [
            "ffprobe", "-v", "error",
            "-show_entries", "format=format_name,duration,size,bit_rate",
            "-of", "json",
            path,
        ],
        timeout_seconds,
    )
    if result is None or result.returncode != 0:
        logger.warning("ffprobe could not read the container of %s", path)
        return {}
    try:
        raw = json.loads(result.stdout or "{}").get("format") or {}
    except json.JSONDecodeError:
        return {}
    out: dict = {}
    if isinstance(raw.get("format_name"), str) and raw["format_name"]:
        out["format_name"] = raw["format_name"]
    duration = _finite(str(raw.get("duration", "")))
    if duration is not None:
        out["duration"] = duration
    for key in ("size", "bit_rate"):
        try:
            out[key] = int(raw[key])
        except (KeyError, TypeError, ValueError):
            continue
    return out


_BLACK_RE = re.compile(r"black_start:\s*(-?[\d.]+)\s+black_end:\s*(-?[\d.]+)")


def detect_black_segments(
    path: str,
    min_seconds: float,
    pixel_threshold: float,
    picture_threshold: float,
    timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS,
) -> list[dict] | None:
    """Black stretches of the video stream as [{start_seconds, end_seconds}],
    from one `blackdetect` pass over the whole file. An empty list means the
    file was measured and has none; None means it could not be measured."""
    result = _run(
        [
            FFMPEG_BINARY, "-hide_banner", "-nostats",
            "-i", path,
            "-an",
            "-vf", f"blackdetect=d={min_seconds}:pix_th={pixel_threshold}:pic_th={picture_threshold}",
            "-f", "null", "-",
        ],
        timeout_seconds,
    )
    if result is None or result.returncode != 0:
        logger.warning("blackdetect could not read %s", path)
        return None
    segments = []
    for match in _BLACK_RE.finditer(result.stderr or ""):
        start, end = _finite(match.group(1)), _finite(match.group(2))
        if start is not None and end is not None:
            segments.append({"start_seconds": start, "end_seconds": end})
    return segments


def measure_narration_durations(
    narration_segments: list[dict], timeout_seconds: int = DEFAULT_QC_TIMEOUT_SECONDS
) -> list[dict]:
    """Gắn `duration_seconds` thật vào từng đoạn narration cho luật chồng lấn narration.

    Tái dùng `_probe_audio_duration` của ffmpeg_assembler (cùng quy ước: file
    không đọc được → 0.0 kèm cảnh báo). 0.0 được bỏ đi thay vì để lại, vì một
    thời lượng bịa bằng 0 sẽ khiến luật chồng lấn im lặng bỏ qua đoạn đó — đúng
    hành vi mong muốn."""
    del timeout_seconds  # _probe_audio_duration tự quản, giữ tham số cho đối xứng
    measured = []
    for segment in narration_segments or []:
        item = dict(segment)
        duration = _probe_audio_duration(segment["audio_path"])
        if duration > 0.0:
            item["duration_seconds"] = duration
        measured.append(item)
    return measured
