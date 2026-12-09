"""The plan of a sound mix (step 19), as visual-service computes it, and the
pure arithmetic of the mix: the ducking envelope and the per-line clarity.

A sound mix lays the licensed music and sound effects under the picture lock's
voice-over stem, ducks the music while a line is read, normalises the master
to the plan's loudness and muxes it over the picture lock's own video stream.
visual-service owns the tracks and their timing; this service follows the plan
exactly and refuses one it cannot follow, never moving or trimming a track to
make it fit. The music is ducked by an envelope computed from the known line
windows, not by a signal-driven compressor, so the drop is exactly the number
the Creator set and a re-mix gives the same file. See ADR-0066.
"""

from __future__ import annotations

import math
import os
import re
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any

from domain.errors import MissingArtifactError
from domain.plan_fields import inside_folder, inside_project, int_in, number, number_in

SHARED_ROOT = "/shared"
SOUND_FOLDER = "sound"
AUDIO_LIBRARY_FOLDER = "audio-library"
STEMS_FOLDER = "stems"
VOICE_STEM_NAME = "voiceover.wav"
BED_STEM_NAME = "bed.wav"
MIX_PROJECT_FOLDER = "mix-project"
MIX_PROJECT_FILE = "mix.json"

TRACK_MUSIC = "music"
TRACK_SFX = "sfx"
TRACK_TYPES = (TRACK_MUSIC, TRACK_SFX)
SAMPLE_RATES = (48000, 44100)
CHANNEL_COUNTS = (1, 2)
LOUDNESS_TARGET_RANGE = (-24.0, -9.0)
TRUE_PEAK_RANGE = (-3.0, -0.1)
GAIN_RANGE = (-60.0, 12.0)
DUCKING_DB_RANGE = (-24.0, 0.0)
DUCKING_RAMP_RANGE = (0.0, 2.0)
HIGHPASS_RANGE = (0.0, 200.0)
MIN_FPS = 1
MAX_FPS = 60
# One ffmpeg input per track; the plan's own limit (SOUND_MIX_MAX_TRACKS) is
# checked by visual-service, this one keeps the filtergraph bounded.
MAX_TRACKS = 32
MIX_NAME = re.compile(r"[A-Za-z0-9._-]+\.wav")
VIDEO_NAME = re.compile(r"[A-Za-z0-9._-]+\.mp4")
# Momentary loudness (EBU R128) is measured over the last 400 ms.
MOMENTARY_WINDOW_SECONDS = 0.4
# ebur128 logs one momentary value every 100 ms, stamped a few samples short
# of the exact tenth; this much slack keeps the frame on the window's edge.
FRAME_TIME_SLACK_SECONDS = 0.05
# The absolute gate of EBU R128: anything quieter counts as silence.
SILENCE_FLOOR_LUFS = -70.0
# Seconds are sums of decimals: a difference this small is float noise, not a gap.
FLOAT_SLACK_SECONDS = 1e-6
NOTE_LINE_TOO_SHORT = "câu quá ngắn"
NOTE_VOICE_SILENT = "không nghe thấy lời đọc"


@dataclass(frozen=True)
class MixTrack:
    """One music or sound-effect file, used from source_in for duration seconds
    and placed at start_seconds on the picture lock's timeline."""

    track_id: str
    type: str
    path: str
    start_seconds: float
    source_in_seconds: float
    duration_seconds: float
    gain_db: float
    fade_in_seconds: float
    fade_out_seconds: float
    loop: bool
    ducking: bool


@dataclass(frozen=True)
class NarrationWindow:
    """When a line of the voice-over is read, in picture-lock seconds."""

    line_id: str
    start_seconds: float
    end_seconds: float


@dataclass(frozen=True)
class Ducking:
    """How far ducked music drops (dB, ≤ 0) and how long it takes to drop and come back."""

    db: float
    attack_seconds: float
    release_seconds: float


@dataclass(frozen=True)
class DuckSpan:
    """One stretch of ducking: the music falls from fall_start to full_start,
    stays down until full_end and is back up at rise_end."""

    fall_start: float
    full_start: float
    full_end: float
    rise_end: float


@dataclass(frozen=True)
class SoundMixPlan:
    """Everything one mix needs: where to write, the master format and
    loudness, the picture lock, the voice-over stem, the tracks, the ducking,
    the line windows and the command payload itself (written as mix.json)."""

    mix_no: int
    output_dir: str
    mix_name: str
    video_name: str
    sample_rate: int
    channels: int
    loudness_target_lufs: float
    true_peak_max_dbtp: float
    picture_lock_path: str
    duration_seconds: float
    fps: int
    voice_path: str
    voice_gain_db: float
    voice_highpass_hz: float
    tracks: tuple[MixTrack, ...]
    ducking: Ducking
    windows: tuple[NarrationWindow, ...]
    payload: Mapping[str, Any]

    @property
    def final_mix_path(self) -> str:
        return os.path.join(self.output_dir, self.mix_name)

    @property
    def video_path(self) -> str:
        return os.path.join(self.output_dir, self.video_name)

    @property
    def voice_stem_path(self) -> str:
        return os.path.join(self.output_dir, STEMS_FOLDER, VOICE_STEM_NAME)

    @property
    def bed_stem_path(self) -> str:
        return os.path.join(self.output_dir, STEMS_FOLDER, BED_STEM_NAME)

    @property
    def project_path(self) -> str:
        """The mix project folder, with a trailing slash as the document writes it."""
        return os.path.join(self.output_dir, MIX_PROJECT_FOLDER) + os.sep


def _project_dir(project_id: str) -> str:
    return os.path.join(SHARED_ROOT, project_id)


def _file_name(output: dict, key: str, pattern: re.Pattern[str]) -> str:
    value = output.get(key)
    if not isinstance(value, str) or not pattern.fullmatch(value) or value.startswith("."):
        raise MissingArtifactError(f"output.{key}: {value!r} không phải tên file hợp lệ")
    return value


def _output_dir(output: dict, project_id: str) -> str:
    project = _project_dir(project_id)
    path = inside_project(output.get("dir"), project, "output.dir")
    sound_root = os.path.join(project, SOUND_FOLDER)
    if os.path.commonpath([sound_root, path]) != sound_root or path == sound_root:
        raise MissingArtifactError(f"output.dir: {path} phải nằm dưới {sound_root}/")
    if os.path.lexists(path):
        raise MissingArtifactError(f"output.dir: {path} đã tồn tại, không ghi đè")
    return path


def _existing_file(path: str, what: str) -> str:
    if not os.path.isfile(path):
        raise MissingArtifactError(f"{what}: không có file {path}")
    return path


def _choice(raw: dict, key: str, allowed: Sequence[int], what: str) -> int:
    value = raw.get(key)
    if isinstance(value, bool) or value not in allowed:
        raise MissingArtifactError(f"{what}: {key} phải là một trong {', '.join(map(str, allowed))}")
    return int(value)


def _flag(raw: dict, key: str, what: str) -> bool:
    value = raw.get(key, False)
    if not isinstance(value, bool):
        raise MissingArtifactError(f"{what}: {key} phải là true hoặc false")
    return value


def _track(raw, index: int, library: str, total: float) -> MixTrack:
    if not isinstance(raw, dict):
        raise MissingArtifactError(f"tracks[{index}] phải là object")
    track_id = raw.get("track_id")
    if not isinstance(track_id, str) or not track_id:
        raise MissingArtifactError(f"tracks[{index}]: thiếu track_id")
    kind = raw.get("type")
    if kind not in TRACK_TYPES:
        raise MissingArtifactError(f"{track_id}: loại {kind!r} không thuộc {', '.join(TRACK_TYPES)}")
    path = inside_folder(raw.get("path"), library, f"{track_id} path", f"kho audio {library}/")
    _existing_file(path, track_id)
    start = number(raw, "start_seconds", track_id)
    if not 0 <= start < total:
        raise MissingArtifactError(
            f"{track_id}: bắt đầu {start:g} s nằm ngoài picture lock (0–{round(total, 3):g} s)"
        )
    source_in = number(raw, "source_in_seconds", track_id)
    if source_in < 0:
        raise MissingArtifactError(f"{track_id}: source_in_seconds phải từ 0 trở lên")
    duration = number(raw, "duration_seconds", track_id)
    if duration <= 0:
        raise MissingArtifactError(f"{track_id}: duration_seconds phải lớn hơn 0")
    gain = number_in(raw, "gain_db", *GAIN_RANGE, track_id)
    fade_in = number(raw, "fade_in_seconds", track_id)
    fade_out = number(raw, "fade_out_seconds", track_id)
    if fade_in < 0 or fade_out < 0 or fade_in + fade_out > duration:
        raise MissingArtifactError(
            f"{track_id}: fade vào + fade ra ({fade_in + fade_out:g} s) phải từ 0 và không dài hơn "
            f"track ({duration:g} s)"
        )
    loop = _flag(raw, "loop", track_id)
    ducking = _flag(raw, "ducking", track_id)
    if kind != TRACK_MUSIC and loop:
        raise MissingArtifactError(f"{track_id}: lặp file chỉ dùng cho nhạc")
    if kind != TRACK_MUSIC and ducking:
        raise MissingArtifactError(f"{track_id}: ducking chỉ dùng cho nhạc")
    return MixTrack(track_id, kind, path, start, source_in, duration, gain, fade_in, fade_out, loop, ducking)


def _tracks(raw_tracks, total: float) -> list[MixTrack]:
    if not isinstance(raw_tracks, list):
        raise MissingArtifactError("tracks phải là mảng")
    if len(raw_tracks) > MAX_TRACKS:
        raise MissingArtifactError(f"kế hoạch có {len(raw_tracks)} track, tối đa {MAX_TRACKS}")
    library = os.path.join(SHARED_ROOT, AUDIO_LIBRARY_FOLDER)
    tracks = [_track(raw, i, library, total) for i, raw in enumerate(raw_tracks)]
    ids = [t.track_id for t in tracks]
    duplicates = sorted({i for i in ids if ids.count(i) > 1})
    if duplicates:
        raise MissingArtifactError(f"track_id trùng: {', '.join(duplicates)}")
    return tracks


def _windows(raw_windows, total: float) -> list[NarrationWindow]:
    if not isinstance(raw_windows, list):
        raise MissingArtifactError("narration_windows phải là mảng")
    windows: list[NarrationWindow] = []
    for i, raw in enumerate(raw_windows):
        if not isinstance(raw, dict):
            raise MissingArtifactError(f"narration_windows[{i}] phải là object")
        line_id = raw.get("line_id")
        if not isinstance(line_id, str) or not line_id:
            raise MissingArtifactError(f"narration_windows[{i}]: thiếu line_id")
        start = number(raw, "start_seconds", line_id)
        end = number(raw, "end_seconds", line_id)
        if not 0 <= start < end <= total:
            raise MissingArtifactError(
                f"{line_id}: cửa sổ lời đọc {start:g}–{end:g} s phải nằm trong 0–{round(total, 3):g} s "
                f"và dài hơn 0"
            )
        windows.append(NarrationWindow(line_id, start, end))
    return windows


def _section(payload: dict, key: str) -> dict:
    value = payload.get(key)
    if not isinstance(value, dict):
        raise MissingArtifactError(f"thiếu {key}")
    return value


def parse_sound_mix_plan(payload: dict, project_id: str) -> SoundMixPlan:
    """Reads and checks the plan of a mix_audio command.

    output.dir lies under /shared/{project_id}/sound/ and must not exist yet;
    the picture lock and the voice-over stem lie in /shared/{project_id}/,
    every track file in /shared/audio-library/, and every file exists; every
    number is within the contract's limits; a track starts inside the picture
    lock, its fades fit in it, only music loops or ducks; every line window
    lies inside the picture lock. A plan that breaks any of this raises
    MissingArtifactError naming what is wrong. The files' own lengths and
    streams are checked by check_mix_media once they are measured.
    """
    mix_no = payload.get("mix_no")
    if isinstance(mix_no, bool) or not isinstance(mix_no, int) or mix_no < 1:
        raise MissingArtifactError("thiếu mix_no")
    output = _section(payload, "output")
    output_dir = _output_dir(output, project_id)
    mix_name = _file_name(output, "mix_name", MIX_NAME)
    video_name = _file_name(output, "video_name", VIDEO_NAME)
    sample_rate = _choice(output, "sample_rate", SAMPLE_RATES, "output")
    channels = _choice(output, "channels", CHANNEL_COUNTS, "output")
    loudness = number_in(output, "loudness_target_lufs", *LOUDNESS_TARGET_RANGE, "output")
    true_peak = number_in(output, "true_peak_max_dbtp", *TRUE_PEAK_RANGE, "output")

    project = _project_dir(project_id)
    picture = _section(payload, "picture_lock")
    picture_path = _existing_file(
        inside_project(picture.get("video_path"), project, "picture_lock.video_path"), "picture_lock"
    )
    total = number(picture, "duration_seconds", "picture_lock")
    if total <= 0:
        raise MissingArtifactError("picture_lock: duration_seconds phải lớn hơn 0")
    fps = int_in(picture, "fps", MIN_FPS, MAX_FPS, "picture_lock")

    voice = _section(payload, "voiceover")
    voice_path = _existing_file(inside_project(voice.get("path"), project, "voiceover.path"), "voiceover")
    voice_gain = number_in(voice, "gain_db", *GAIN_RANGE, "voiceover")
    highpass = number_in(voice, "highpass_hz", *HIGHPASS_RANGE, "voiceover")

    duck = _section(payload, "ducking")
    ducking = Ducking(
        db=number_in(duck, "db", *DUCKING_DB_RANGE, "ducking"),
        attack_seconds=number_in(duck, "attack_seconds", *DUCKING_RAMP_RANGE, "ducking"),
        release_seconds=number_in(duck, "release_seconds", *DUCKING_RAMP_RANGE, "ducking"),
    )
    tracks = _tracks(payload.get("tracks"), total)
    windows = _windows(payload.get("narration_windows"), total)
    return SoundMixPlan(
        mix_no=mix_no,
        output_dir=output_dir,
        mix_name=mix_name,
        video_name=video_name,
        sample_rate=sample_rate,
        channels=channels,
        loudness_target_lufs=loudness,
        true_peak_max_dbtp=true_peak,
        picture_lock_path=picture_path,
        duration_seconds=total,
        fps=fps,
        voice_path=voice_path,
        voice_gain_db=voice_gain,
        voice_highpass_hz=highpass,
        tracks=tuple(tracks),
        ducking=ducking,
        windows=tuple(windows),
        payload=payload,
    )


def check_mix_media(plan: SoundMixPlan, voice_seconds: float, track_seconds: Mapping[str, float]) -> None:
    """Refuses a voice-over stem whose length is not the picture lock's within
    one frame, and a track whose used part [source_in; source_in + duration)
    runs past the end of its file (a looping music track excepted).
    track_seconds maps each track's path to the measured length of its file."""
    frame = 1 / plan.fps + FLOAT_SLACK_SECONDS
    if abs(voice_seconds - plan.duration_seconds) > frame:
        raise MissingArtifactError(
            f"voiceover: stem dài {voice_seconds:.3f} s, picture lock {plan.duration_seconds:.3f} s "
            f"(lệch hơn một khung hình)"
        )
    for track in plan.tracks:
        if track.loop:
            continue
        length = track_seconds[track.path]
        end = track.source_in_seconds + track.duration_seconds
        if end > length + frame:
            raise MissingArtifactError(
                f"{track.track_id}: đoạn lấy {track.source_in_seconds:g}–{end:g} s vượt độ dài file "
                f"{length:.3f} s"
            )


def duck_spans(windows: Sequence[NarrationWindow], ducking: Ducking) -> list[DuckSpan]:
    """The stretches where ducked music is down, from the line windows.

    Windows closer to each other than attack + release (or overlapping) are
    merged, so the music never comes halfway back up between two lines and
    the spans' ramps never overlap. Empty when there is no line or the drop
    is 0 dB.
    """
    if ducking.db == 0 or not windows:
        return []
    ordered = sorted(windows, key=lambda w: (w.start_seconds, w.end_seconds))
    merged: list[list[float]] = []
    reach = ducking.attack_seconds + ducking.release_seconds
    for window in ordered:
        if merged and window.start_seconds - merged[-1][1] < reach - FLOAT_SLACK_SECONDS:
            merged[-1][1] = max(merged[-1][1], window.end_seconds)
        else:
            merged.append([window.start_seconds, window.end_seconds])
    return [
        DuckSpan(
            fall_start=start - ducking.attack_seconds,
            full_start=start,
            full_end=end,
            rise_end=end + ducking.release_seconds,
        )
        for start, end in merged
    ]


def duck_depth(spans: Sequence[DuckSpan], t: float) -> float:
    """How far down ducked music is at t: 0 (full level) to 1 (down by the whole drop),
    rising and falling linearly over the attack and release."""
    for span in spans:
        if t < span.fall_start or t > span.rise_end:
            continue
        if t < span.full_start:
            return (t - span.fall_start) / (span.full_start - span.fall_start)
        if t <= span.full_end:
            return 1.0
        return (span.rise_end - t) / (span.rise_end - span.full_end)
    return 0.0


def window_loudness(momentary: Sequence[tuple[float, float]], start: float, end: float) -> float | None:
    """Loudness (LUFS) of [start; end] as the energy mean of the momentary
    values whose 400 ms block lies inside it; None when no block does.

    momentary holds (t, lufs) pairs, each value measured over [t − 0.4; t];
    a silent block (−inf) counts as zero energy.
    """
    first = start + MOMENTARY_WINDOW_SECONDS - FRAME_TIME_SLACK_SECONDS
    last = end + FRAME_TIME_SLACK_SECONDS
    energies = [10 ** (lufs / 10) for t, lufs in momentary if first <= t <= last]
    if not energies:
        return None
    mean = sum(energies) / len(energies)
    return 10 * math.log10(mean) if mean > 0 else -math.inf


def _rounded(value: float) -> float:
    return round(value, 1)


def clarity(
    windows: Sequence[NarrationWindow],
    voice_momentary: Sequence[tuple[float, float]],
    bed_momentary: Sequence[tuple[float, float]],
) -> list[dict]:
    """How much louder the voice is than the music and effects in each line window.

    Each entry is {line_id, start_seconds, end_seconds, voice_lufs, bed_lufs,
    diff_lu}. A line shorter than 400 ms has no measurable block: every level
    is null with note "câu quá ngắn". A bed below −70 LUFS is silence:
    bed_lufs and diff_lu are null. A voice below −70 LUFS has voice_lufs and
    diff_lu null with note "không nghe thấy lời đọc". A window with no
    measured block at all raises ValueError: the measurement did not cover
    the timeline, and no level is guessed for it.
    """
    out: list[dict] = []
    for window in windows:
        entry: dict = {
            "line_id": window.line_id,
            "start_seconds": window.start_seconds,
            "end_seconds": window.end_seconds,
            "voice_lufs": None,
            "bed_lufs": None,
            "diff_lu": None,
        }
        out.append(entry)
        if window.end_seconds - window.start_seconds < MOMENTARY_WINDOW_SECONDS:
            entry["note"] = NOTE_LINE_TOO_SHORT
            continue
        voice = window_loudness(voice_momentary, window.start_seconds, window.end_seconds)
        bed = window_loudness(bed_momentary, window.start_seconds, window.end_seconds)
        if voice is None or bed is None:
            raise ValueError(f"không có số đo loudness trong cửa sổ {window.line_id}")
        bed_audible = bed >= SILENCE_FLOOR_LUFS
        if bed_audible:
            entry["bed_lufs"] = _rounded(bed)
        if voice < SILENCE_FLOOR_LUFS:
            entry["note"] = NOTE_VOICE_SILENT
            continue
        entry["voice_lufs"] = _rounded(voice)
        if bed_audible:
            entry["diff_lu"] = _rounded(voice - bed)
    return out
