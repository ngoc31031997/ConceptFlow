"""FfmpegSoundMixer: mixes and measures a sound mix from a SoundMixPlan with ffmpeg.

First the inputs are measured and checked against the plan (the voice-over
stem is as long as the picture lock within a frame, no track reads past the
end of its file, the picture lock has a video stream). Then four passes:

1. stems: the voice-over through a high-pass filter and its gain; each track
   cut to [source_in; source_in + duration) (looped when asked), faded,
   gained, delayed to its start and, for ducked music, multiplied by the
   ducking envelope of the line windows; the tracks summed into the bed.
   Both stems are exactly as long as the picture lock and written as 32-bit
   float, so a level above full scale is carried to the master unclipped.
2. loudnorm measures voice + bed (summed, amix normalize=0); a sum louder
   than loudnorm accepts as measured input (above 0 LUFS) is brought down by
   a fixed pre-gain and measured again.
3. loudnorm applies the measured values (after the same pre-gain) linearly to reach the plan's
   loudness and true-peak ceiling and writes final-mix.wav (PCM 24 bit).
4. the picture lock's video stream is copied as it is and final-mix.wav is
   muxed in as AAC 256 kb/s; the picture lock's own voice is not kept.

The master, the mp4 and the two stems are then measured (see measure()).

While it mixes it reports how far it has got through an optional callback:
each pass owns a band of the percent (PHASE_BANDS), and the four ffmpeg passes
move through their band by ffmpeg's own -progress position over the picture
lock's length. The percent stays below 100 until the mix has succeeded.
Everything is written into a temporary folder next to output.dir and the
folder is renamed into place at the end, so a failed mix leaves nothing under
the name visual-service points at. See ADR-0066.
"""

from __future__ import annotations

import json
import logging
import math
import os
import shutil
import subprocess
import tempfile
import time
from collections.abc import Callable

from adapters.assembly.ffmpeg_animatic import FFMPEG_BINARY, probe_duration
from adapters.assembly.ffmpeg_picture_lock import probe_clip
from adapters.assembly.ffmpeg_progress import DONE_PERCENT, PROGRESS_ARGS, JobProgress, ProgressCallback
from adapters.messaging.cancellation import run_cancellable, run_cancellable_streaming
from adapters.qc.ffmpeg_probe import (
    _last_json_object,
    measure_ebur128,
    measure_momentary_loudness,
    probe_streams,
)
from domain.errors import AssemblyEngineError, MissingArtifactError
from domain.sound_mix import (
    MIX_PROJECT_FILE,
    MIX_PROJECT_FOLDER,
    STEMS_FOLDER,
    DuckSpan,
    MixTrack,
    SoundMixPlan,
    check_mix_media,
    clarity,
    duck_spans,
)

logger = logging.getLogger(__name__)

# Copying the picture and two loudnorm passes over the audio are much quicker
# than a picture build; visual-service shows a mix as failed after its own
# SOUND_MIX_TIMEOUT (20 minutes), so the whole mix stops well before that.
DEFAULT_SOUND_MIX_TIMEOUT_SECONDS = 900
MASTER_CODEC = "pcm_s24le"
# The stems keep the level after gain and before normalisation, which may
# exceed full scale; 32-bit float keeps it unclipped for the master passes.
STEM_CODEC = "pcm_f32le"
VIDEO_AUDIO_CODEC = "aac"
VIDEO_AUDIO_BITRATE = "256k"
VIDEO_AUDIO_SAMPLE_RATE = 48000
FOLDER_MODE = 0o755
# loudnorm's own default range target; raised to the measured range when the
# master is wider, so the second pass can stay linear (it falls back to
# dynamic mode when the measured range exceeds the target).
DEFAULT_LRA_TARGET = 11.0
MAX_LRA_TARGET = 50.0
# loudnorm refuses a measured integrated loudness or threshold above 0 LUFS;
# a master that loud is first brought down by a fixed pre-gain and measured again.
MAX_MEASURED_LUFS = 0.0
LAYOUTS = {1: "mono", 2: "stereo"}
DECIMALS = 3

# The passes a mix reports its progress under, in the order they run.
PHASE_STEMS = "stems"
PHASE_LOUDNESS = "loudness"
PHASE_MASTER = "master"
PHASE_VIDEO = "video"
PHASE_MEASURE = "measure"
# The band of the mix's percent each pass moves through, from its start up to
# one below its end: the end is where the next pass starts, so the next pass's
# start is still a new percent and is reported under the next pass's name. The
# stems pass decodes, filters and sums every track; the loudness and master
# passes read the two stems once each; the mux copies the picture and encodes
# the master as AAC; the measurements read the master and both stems again.
PHASE_BANDS = {
    PHASE_STEMS: (0, 30),
    PHASE_LOUDNESS: (30, 45),
    PHASE_MASTER: (45, 65),
    PHASE_VIDEO: (65, 80),
    PHASE_MEASURE: (80, DONE_PERCENT),
}


def _seconds(value: float) -> str:
    return f"{value:.3f}"


def _number(value: float) -> str:
    """A plain decimal for a filter option or an expression (never 1e-05)."""
    return f"{value:.6f}".rstrip("0").rstrip(".") or "0"


def _format(plan: SoundMixPlan) -> str:
    return f"aresample={plan.sample_rate},aformat=sample_fmts=fltp:channel_layouts={LAYOUTS[plan.channels]}"


def duck_expression(spans: list[DuckSpan], db: float) -> str:
    """The volume filter expression of the ducking envelope over timeline time t.

    The depth of each span is min(fall, rise) clipped to [0; 1]: fall climbs
    from 0 at fall_start to 1 at full_start, rise drops from 1 at full_end to
    0 at rise_end; an attack or release of 0 is a step. Spans never overlap
    (duck_spans merges them), so their depths add up to the depth at t. The
    gain is 10^(db × depth / 20).
    """
    terms = []
    for span in spans:
        if span.full_start > span.fall_start:
            fall = f"(t-{_number(span.fall_start)})/{_number(span.full_start - span.fall_start)}"
        else:
            fall = f"gte(t,{_number(span.full_start)})"
        if span.rise_end > span.full_end:
            rise = f"({_number(span.rise_end)}-t)/{_number(span.rise_end - span.full_end)}"
        else:
            rise = f"lte(t,{_number(span.full_end)})"
        terms.append(f"clip(min({fall},{rise}),0,1)")
    return f"pow(10,{_number(db)}*({'+'.join(terms)})/20)"


def _track_chain(plan: SoundMixPlan, track: MixTrack, index: int, spans: list[DuckSpan]) -> str:
    duration = track.duration_seconds
    steps = [
        f"atrim=start={_seconds(track.source_in_seconds)}:duration={_seconds(duration)}",
        "asetpts=PTS-STARTPTS",
        _format(plan),
    ]
    if track.fade_in_seconds > 0:
        steps.append(f"afade=t=in:st=0:d={_seconds(track.fade_in_seconds)}")
    if track.fade_out_seconds > 0:
        fade_start = duration - track.fade_out_seconds
        steps.append(f"afade=t=out:st={_seconds(fade_start)}:d={_seconds(track.fade_out_seconds)}")
    steps.append(f"volume={_number(track.gain_db)}dB")
    steps.append(f"adelay={int(round(track.start_seconds * 1000))}:all=1")
    if track.ducking and spans:
        steps.append(f"volume='{duck_expression(spans, plan.ducking.db)}':eval=frame")
    return f"[{index}:a]{','.join(steps)}[t{index}]"


def stems_filter(plan: SoundMixPlan) -> str:
    """The filtergraph of the stems pass; its outputs are [voice] and [bed].

    Input 0 is silence as long as the picture lock (the bed's base, so the bed
    is never shorter and amix duration=first cuts it to length), input 1 the
    voice-over stem, inputs 2.. the tracks in plan order.
    """
    total = _seconds(plan.duration_seconds)
    voice = [_format(plan)]
    if plan.voice_highpass_hz > 0:
        voice.append(f"highpass=f={_number(plan.voice_highpass_hz)}")
    voice += [f"volume={_number(plan.voice_gain_db)}dB", "apad", f"atrim=end={total}"]
    parts = [f"[1:a]{','.join(voice)}[voice]"]
    spans = duck_spans(plan.windows, plan.ducking)
    labels = ["[0:a]"]
    for i, track in enumerate(plan.tracks, start=2):
        parts.append(_track_chain(plan, track, i, spans))
        labels.append(f"[t{i}]")
    parts.append(
        f"{''.join(labels)}amix=inputs={len(labels)}:duration=first:normalize=0,atrim=end={total}[bed]"
    )
    return ";".join(parts)


def stems_args(plan: SoundMixPlan, voice_out: str, bed_out: str) -> list[str]:
    """ffmpeg arguments of the stems pass; a looping track's input repeats endlessly."""
    total = _seconds(plan.duration_seconds)
    args = [
        "-y",
        "-f",
        "lavfi",
        "-t",
        total,
        "-i",
        f"anullsrc=r={plan.sample_rate}:cl={LAYOUTS[plan.channels]}",
        "-i",
        plan.voice_path,
    ]
    for track in plan.tracks:
        if track.loop:
            args += ["-stream_loop", "-1"]
        args += ["-i", track.path]
    args += ["-filter_complex", stems_filter(plan)]
    for label, out in (("[voice]", voice_out), ("[bed]", bed_out)):
        args += ["-map", label, "-t", total, "-c:a", STEM_CODEC, "-ar", str(plan.sample_rate), out]
    return args


def _sum_filter(pregain_db: float) -> str:
    """voice + bed, then the pre-gain when there is one."""
    graph = "[0:a][1:a]amix=inputs=2:duration=first:normalize=0"
    if pregain_db:
        graph += f",volume={_number(pregain_db)}dB"
    return graph


def needs_pregain(measured: dict) -> bool:
    """Whether the measured master is louder than loudnorm accepts as measured
    input (integrated loudness and threshold at most 0 LUFS)."""
    return measured["input_i"] > MAX_MEASURED_LUFS or measured["input_thresh"] > MAX_MEASURED_LUFS


def _loudnorm_target(plan: SoundMixPlan, lra: float) -> str:
    return (
        f"loudnorm=I={_number(plan.loudness_target_lufs)}:TP={_number(plan.true_peak_max_dbtp)}"
        f":LRA={_number(lra)}"
    )


def measure_pass_args(plan: SoundMixPlan, voice: str, bed: str, pregain_db: float = 0.0) -> list[str]:
    """ffmpeg arguments of the loudnorm measuring pass over voice + bed (after the pre-gain)."""
    return [
        "-i",
        voice,
        "-i",
        bed,
        "-filter_complex",
        f"{_sum_filter(pregain_db)},{_loudnorm_target(plan, DEFAULT_LRA_TARGET)}:print_format=json",
        "-f",
        "null",
        "-",
    ]


def lra_target(measured_lra: float) -> float:
    """The range target that lets the linear pass run: the default, or the measured range when wider."""
    return min(MAX_LRA_TARGET, max(DEFAULT_LRA_TARGET, math.ceil(measured_lra * 10) / 10))


def master_args(
    plan: SoundMixPlan, voice: str, bed: str, measured: dict, master_out: str, pregain_db: float = 0.0
) -> list[str]:
    """ffmpeg arguments of the linear loudnorm pass that writes the master;
    measured is what the measuring pass read with the same pre-gain."""
    lra = lra_target(measured["input_lra"])
    loudnorm = (
        f"{_loudnorm_target(plan, lra)}"
        f":measured_I={_number(measured['input_i'])}:measured_TP={_number(measured['input_tp'])}"
        f":measured_LRA={_number(measured['input_lra'])}:measured_thresh={_number(measured['input_thresh'])}"
        f":offset={_number(measured['target_offset'])}:linear=true:print_format=summary"
    )
    total = _seconds(plan.duration_seconds)
    return [
        "-y",
        "-i",
        voice,
        "-i",
        bed,
        "-filter_complex",
        f"{_sum_filter(pregain_db)},{loudnorm},{_format(plan)}[master]",
        "-map",
        "[master]",
        "-t",
        total,
        "-c:a",
        MASTER_CODEC,
        "-ar",
        str(plan.sample_rate),
        master_out,
    ]


def mux_args(plan: SoundMixPlan, master: str, video_out: str) -> list[str]:
    """ffmpeg arguments of the mux: the picture lock's video copied, the master as AAC."""
    return [
        "-y",
        "-i",
        plan.picture_lock_path,
        "-i",
        master,
        "-map",
        "0:v:0",
        "-map",
        "1:a:0",
        "-c:v",
        "copy",
        "-c:a",
        VIDEO_AUDIO_CODEC,
        "-b:a",
        VIDEO_AUDIO_BITRATE,
        "-ar",
        str(VIDEO_AUDIO_SAMPLE_RATE),
        "-ac",
        str(plan.channels),
        "-movflags",
        "+faststart",
        "-f",
        "mp4",
        video_out,
    ]


_LOUDNORM_KEYS = ("input_i", "input_tp", "input_lra", "input_thresh", "target_offset")


def parse_loudnorm_measure(stderr: str) -> dict:
    """The five numbers of loudnorm's measuring pass. A silent master (−inf)
    or a missing value raises AssemblyEngineError: it cannot be normalised."""
    printed = _last_json_object(stderr)
    if printed is None:
        raise AssemblyEngineError("loudnorm không in số đo")
    out = {}
    for key in _LOUDNORM_KEYS:
        try:
            value = float(printed[key])
        except (KeyError, TypeError, ValueError) as exc:
            raise AssemblyEngineError(f"loudnorm thiếu số đo {key}") from exc
        if not math.isfinite(value):
            raise AssemblyEngineError("bản mix im lặng (loudness −∞), không chuẩn hoá được")
        out[key] = value
    return out


def _stream(streams: list[dict] | None, codec_type: str) -> dict | None:
    for stream in streams or []:
        if stream.get("codec_type") == codec_type:
            return stream
    return None


def _put(out: dict, key: str, value) -> None:
    if value is not None:
        out[key] = round(value, DECIMALS) if isinstance(value, float) else value


def measure(
    plan: SoundMixPlan, master: str, video: str, voice_stem: str, bed_stem: str, timeout_seconds: int
) -> dict:
    """The measurements of a finished mix, as the sound-mix contract names them.

    Lengths of the master, of the mp4's video and audio streams and of the
    picture lock's video stream; av_offset_seconds = audio start − video start
    in the mp4; integrated loudness, true peak and loudness range of the
    master; its sample rate and channel count; and clarity[], the voice and
    bed loudness in each line window, read from the stems (after gain, before
    normalisation). A value that could not be measured is left out, never
    guessed.
    """
    out: dict = {}
    master_audio = _stream(probe_streams(master, timeout_seconds), "audio")
    if master_audio:
        _put(out, "final_mix_duration_seconds", master_audio.get("duration"))
    mp4 = probe_streams(video, timeout_seconds)
    mp4_video, mp4_audio = _stream(mp4, "video"), _stream(mp4, "audio")
    if mp4_video:
        _put(out, "video_duration_seconds", mp4_video.get("duration"))
    if mp4_audio:
        _put(out, "video_audio_duration_seconds", mp4_audio.get("duration"))
    if mp4_video and mp4_audio and "start_time" in mp4_video and "start_time" in mp4_audio:
        _put(out, "av_offset_seconds", mp4_audio["start_time"] - mp4_video["start_time"])
    picture = _stream(probe_streams(plan.picture_lock_path, timeout_seconds), "video")
    if picture:
        _put(out, "picture_lock_duration_seconds", picture.get("duration"))

    levels = measure_ebur128(master, timeout_seconds)
    _put(out, "integrated_lufs", levels.get("integrated_lufs"))
    _put(out, "true_peak_dbtp", levels.get("true_peak_dbtp"))
    _put(out, "loudness_range_lu", levels.get("loudness_range_lu"))
    if master_audio:
        _put(out, "sample_rate", master_audio.get("sample_rate"))
        _put(out, "channels", master_audio.get("channels"))

    voice_momentary = measure_momentary_loudness(voice_stem, timeout_seconds)
    bed_momentary = measure_momentary_loudness(bed_stem, timeout_seconds)
    if voice_momentary is not None and bed_momentary is not None:
        try:
            out["clarity"] = clarity(plan.windows, voice_momentary, bed_momentary)
        except ValueError as exc:
            logger.warning("clarity of mix %s not measured: %s", plan.mix_no, exc)
    return out


class FfmpegSoundMixer:
    """Mixes the master, the video with final audio and the stems from a plan,
    and measures them, within a bounded time."""

    def __init__(self, timeout_seconds: int = DEFAULT_SOUND_MIX_TIMEOUT_SECONDS) -> None:
        self._timeout_seconds = timeout_seconds

    def mix(self, plan: SoundMixPlan, on_progress: ProgressCallback | None = None) -> dict:
        """Writes plan.output_dir (final mix, video, stems/, mix-project/mix.json)
        and returns its measurements.

        on_progress, when given, is called from this thread at the start of
        each pass and once per whole-percent an ffmpeg pass advances; an
        exception it raises is logged and does not stop the mix.

        An input that does not match the plan raises MissingArtifactError;
        any other failure, including the time limit, is AssemblyEngineError.
        Either way output.dir is not created and the temporary folder is gone.
        """
        deadline = time.monotonic() + self._timeout_seconds
        try:
            return self._run(plan, deadline, JobProgress(on_progress, "sound mix"))
        except (AssemblyEngineError, MissingArtifactError):
            raise
        except subprocess.TimeoutExpired as exc:
            raise AssemblyEngineError(f"mix âm thanh quá {self._timeout_seconds} s") from exc
        except Exception as exc:  # noqa: BLE001 — any engine failure becomes a domain error
            logger.exception("sound mix failed")
            raise AssemblyEngineError(str(exc)) from exc

    def _check_inputs(self, plan: SoundMixPlan) -> None:
        probe_clip(plan.picture_lock_path)  # refuses a file without a video stream
        track_seconds = {path: probe_duration(path) for path in {t.path for t in plan.tracks}}
        check_mix_media(plan, probe_duration(plan.voice_path), track_seconds)

    def _run(self, plan: SoundMixPlan, deadline: float, progress: JobProgress) -> dict:
        self._check_inputs(plan)
        parent = os.path.dirname(plan.output_dir)
        os.makedirs(parent, exist_ok=True)
        tmp = tempfile.mkdtemp(prefix=f".{os.path.basename(plan.output_dir)}.part-", dir=parent)
        try:
            os.chmod(tmp, FOLDER_MODE)
            stems = os.path.join(tmp, STEMS_FOLDER)
            os.mkdir(stems, FOLDER_MODE)
            voice = os.path.join(stems, os.path.basename(plan.voice_stem_path))
            bed = os.path.join(stems, os.path.basename(plan.bed_stem_path))
            master = os.path.join(tmp, plan.mix_name)
            video = os.path.join(tmp, plan.video_name)
            self._pass(PHASE_STEMS, stems_args(plan, voice, bed), plan, deadline, progress)
            pregain = 0.0
            measured = parse_loudnorm_measure(
                self._pass(PHASE_LOUDNESS, measure_pass_args(plan, voice, bed), plan, deadline, progress)
            )
            if needs_pregain(measured):
                pregain = plan.loudness_target_lufs - measured["input_i"]
                measured = parse_loudnorm_measure(
                    self._pass(
                        PHASE_LOUDNESS, measure_pass_args(plan, voice, bed, pregain), plan, deadline, progress
                    )
                )
            self._pass(
                PHASE_MASTER,
                master_args(plan, voice, bed, measured, master, pregain),
                plan,
                deadline,
                progress,
            )
            self._pass(PHASE_VIDEO, mux_args(plan, master, video), plan, deadline, progress)
            project = os.path.join(tmp, MIX_PROJECT_FOLDER)
            os.mkdir(project, FOLDER_MODE)
            with open(os.path.join(project, MIX_PROJECT_FILE), "w", encoding="utf-8") as f:
                json.dump(plan.payload, f, ensure_ascii=False, indent=2)
            progress(PHASE_MEASURE, PHASE_BANDS[PHASE_MEASURE][0])
            measurements = measure(plan, master, video, voice, bed, self._remaining(deadline))
            if os.path.lexists(plan.output_dir):
                raise AssemblyEngineError(f"{plan.output_dir} đã tồn tại, không ghi đè")
            os.rename(tmp, plan.output_dir)
            return measurements
        finally:
            if os.path.lexists(tmp):
                try:
                    shutil.rmtree(tmp)
                except OSError:
                    logger.exception("could not remove the temporary sound mix folder %s", tmp)

    def _remaining(self, deadline: float) -> int:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise AssemblyEngineError(f"mix âm thanh quá {self._timeout_seconds} s")
        return max(1, int(remaining))

    def _pass(
        self, phase: str, args: list[str], plan: SoundMixPlan, deadline: float, progress: JobProgress
    ) -> str:
        """Runs one ffmpeg pass of the mix, reporting its start and, while anyone
        listens, its position within the pass's band; returns ffmpeg's stderr."""
        start, end = PHASE_BANDS[phase]
        progress(phase, start)
        on_line = (
            progress.position_reader(phase, start, end - 1, plan.duration_seconds)
            if progress.active
            else None
        )
        return self._ffmpeg(args, deadline, on_line)

    def _ffmpeg(self, args: list[str], deadline: float, on_line: Callable[[str], None] | None = None) -> str:
        """Runs ffmpeg within the time left and returns its stderr; with on_line,
        ffmpeg writes its -progress key=value lines to stdout and each reaches on_line."""
        remaining = self._remaining(deadline)
        base = [FFMPEG_BINARY, "-hide_banner", "-nostdin"]
        if on_line is None:
            result = run_cancellable([*base, *args], timeout=remaining)
        else:
            result = run_cancellable_streaming([*base, *PROGRESS_ARGS, *args], on_line, timeout=remaining)
        if result.returncode != 0:
            raise AssemblyEngineError(f"ffmpeg exited with code {result.returncode}: {result.stderr[-2000:]}")
        return result.stderr
