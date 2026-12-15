"""FfmpegSoundMixer and the audio measurements: the filtergraph it writes and
real mixes and measurements on small generated files."""

from __future__ import annotations

import json
import math
import os
import shutil
import subprocess

import pytest

from adapters.assembly import ffmpeg_sound_mix
from adapters.assembly.ffmpeg_sound_mix import (
    FfmpegSoundMixer,
    duck_expression,
    lra_target,
    parse_loudnorm_measure,
    stems_args,
    stems_filter,
)
from adapters.qc.ffmpeg_probe import measure_ebur128, measure_momentary_loudness, probe_streams
from domain import sound_mix
from domain.errors import AssemblyEngineError, MissingArtifactError
from domain.sound_mix import (
    Ducking,
    NarrationWindow,
    duck_depth,
    duck_spans,
    parse_sound_mix_plan,
    window_loudness,
)

HAS_FFMPEG = shutil.which("ffmpeg") is not None and shutil.which("ffprobe") is not None
needs_ffmpeg = pytest.mark.skipif(not HAS_FFMPEG, reason="needs ffmpeg and ffprobe")
FPS = 30
PROJECT = "p1"


@pytest.fixture
def shared(tmp_path, monkeypatch):
    """A fake /shared with project p1's edit build and the audio library."""
    monkeypatch.setattr(sound_mix, "SHARED_ROOT", str(tmp_path))
    (tmp_path / PROJECT / "edit" / "v1" / "b1").mkdir(parents=True)
    (tmp_path / "audio-library").mkdir()
    return tmp_path


def _library(shared, asset_id, name="source.wav"):
    folder = shared / "audio-library" / asset_id
    folder.mkdir(exist_ok=True)
    return folder / name


def _payload(shared, tracks=(), windows=(), duration=2.0, **over):
    edit = shared / PROJECT / "edit" / "v1" / "b1"
    payload = {
        "event_type": "mix_audio",
        "mix_no": 2,
        "output": {
            "dir": f"{shared}/{PROJECT}/sound/v1/m2",
            "mix_name": "final-mix.wav",
            "video_name": "video-with-final-audio.mp4",
            "sample_rate": 48000,
            "channels": 2,
            "loudness_target_lufs": -14,
            "true_peak_max_dbtp": -1.0,
        },
        "picture_lock": {
            "video_path": f"{edit}/picture-lock-v1.mp4",
            "duration_seconds": duration,
            "fps": FPS,
        },
        "voiceover": {"path": f"{edit}/voiceover-v1.wav", "gain_db": 0, "highpass_hz": 80},
        "tracks": list(tracks),
        "ducking": {"db": -8, "attack_seconds": 0.2, "release_seconds": 0.4},
        "narration_windows": list(windows),
    }
    payload.update(over)
    return payload


def _track(path, track_id="AUD-MUS-001", kind="music", **over):
    track = {
        "track_id": track_id,
        "type": kind,
        "path": str(path),
        "start_seconds": 0,
        "source_in_seconds": 0,
        "duration_seconds": 2.0,
        "gain_db": -18,
        "fade_in_seconds": 0,
        "fade_out_seconds": 0,
        "loop": False,
        "ducking": False,
    }
    track.update(over)
    return track


def _touch_inputs(shared):
    edit = shared / PROJECT / "edit" / "v1" / "b1"
    (edit / "picture-lock-v1.mp4").write_bytes(b"mp4")
    (edit / "voiceover-v1.wav").write_bytes(b"wav")


# --- filtergraph ------------------------------------------------------------


def test_the_stems_graph_cleans_the_voice_places_each_track_and_sums_without_normalising(shared):
    _touch_inputs(shared)
    music, sfx = _library(shared, "AUDLIB-0001"), _library(shared, "AUDLIB-0003")
    music.write_bytes(b"wav")
    sfx.write_bytes(b"wav")
    tracks = [
        _track(music, fade_in_seconds=1.0, fade_out_seconds=0.5, ducking=True, loop=True),
        _track(
            sfx,
            "AUD-SFX-001",
            "sfx",
            start_seconds=1.25,
            source_in_seconds=0.5,
            duration_seconds=0.5,
            gain_db=-12,
        ),
    ]
    windows = [{"line_id": "b1.1", "start_seconds": 0.5, "end_seconds": 1.5}]
    plan = parse_sound_mix_plan(_payload(shared, tracks, windows), PROJECT)

    graph = stems_filter(plan)

    assert (
        "[1:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,highpass=f=80,volume=0dB"
        in graph
    )
    assert "atrim=start=0.500:duration=0.500" in graph and "adelay=1250:all=1" in graph
    assert "afade=t=in:st=0:d=1.000" in graph and "afade=t=out:st=1.500:d=0.500" in graph
    assert "volume=-18dB" in graph and "volume=-12dB" in graph
    assert "amix=inputs=3:duration=first:normalize=0,atrim=end=2.000[bed]" in graph
    # Only the music ducks.
    assert graph.count(":eval=frame") == 1 and "[2:a]" in graph.split(":eval=frame")[0]
    args = stems_args(plan, "v.wav", "b.wav")
    assert args[args.index(str(music)) - 3 : args.index(str(music))] == ["-stream_loop", "-1", "-i"]
    assert args.count("pcm_f32le") == 2


def test_no_highpass_when_it_is_off_and_no_envelope_without_lines(shared):
    _touch_inputs(shared)
    music = _library(shared, "AUDLIB-0001")
    music.write_bytes(b"wav")
    payload = _payload(shared, [_track(music, ducking=True)])
    payload["voiceover"]["highpass_hz"] = 0

    graph = stems_filter(parse_sound_mix_plan(payload, PROJECT))

    assert "highpass" not in graph and "eval=frame" not in graph


def _evaluate(expression: str, t: float) -> float:
    """Evaluates an ffmpeg volume expression of this module in Python (same function names)."""
    functions = {
        "pow": math.pow,
        "clip": lambda x, low, high: min(max(x, low), high),
        "min": min,
        "gte": lambda a, b: 1.0 if a >= b else 0.0,
        "lte": lambda a, b: 1.0 if a <= b else 0.0,
    }
    return eval(expression, {"__builtins__": {}}, {**functions, "t": t})  # noqa: S307 — our own expression


@pytest.mark.parametrize(("attack", "release"), [(0.2, 0.4), (0.0, 0.0), (0.0, 0.3)])
def test_the_volume_expression_follows_the_ducking_envelope(attack, release):
    ducking = Ducking(db=-8, attack_seconds=attack, release_seconds=release)
    windows = [
        NarrationWindow("b1.1", 1.0, 2.0),
        NarrationWindow("b1.2", 2.3, 3.0),
        NarrationWindow("b2.1", 5.0, 6.0),
    ]
    spans = duck_spans(windows, ducking)
    expression = duck_expression(spans, ducking.db)

    for step in range(0, 80):
        t = step / 10 + 0.05
        expected = 10 ** (-8 * duck_depth(spans, t) / 20)
        assert _evaluate(expression, t) == pytest.approx(expected, abs=1e-9), f"gain differs at t={t}"


def test_loudnorm_measure_is_read_from_the_last_json_block():
    stderr = (
        'noise {"x": 1}\n{\n "input_i" : "-20.10", "input_tp" : "-3.2", "input_lra" : "4.0",\n'
        ' "input_thresh" : "-30.3", "target_offset" : "0.1", "output_i": "-14"\n}\n'
    )
    assert parse_loudnorm_measure(stderr) == {
        "input_i": -20.1,
        "input_tp": -3.2,
        "input_lra": 4.0,
        "input_thresh": -30.3,
        "target_offset": 0.1,
    }


def test_a_silent_master_cannot_be_normalised():
    stderr = (
        '{"input_i": "-inf", "input_tp": "-inf", "input_lra": "0.0", '
        '"input_thresh": "-inf", "target_offset": "inf"}'
    )
    with pytest.raises(AssemblyEngineError, match="im lặng"):
        parse_loudnorm_measure(stderr)


def test_the_range_target_widens_to_the_measured_range_so_the_pass_stays_linear():
    assert lra_target(4.0) == 11.0
    assert lra_target(13.42) == 13.5
    assert lra_target(80.0) == 50.0


# --- real files -------------------------------------------------------------


def _ffmpeg(*args):
    subprocess.run(["ffmpeg", "-v", "error", "-y", *args], check=True)


def _wave(path, expression, seconds, rate=48000, layout="mono", codec="pcm_s16le"):
    """A wav file of an aevalsrc expression."""
    _ffmpeg(
        "-f",
        "lavfi",
        "-i",
        f"aevalsrc={expression}:s={rate}:c={layout}:d={seconds}",
        "-c:a",
        codec,
        str(path),
    )


def _picture_lock(path, seconds):
    """A small picture lock with its own (old) voice track, as step 18 writes it."""
    _ffmpeg(
        "-f",
        "lavfi",
        "-i",
        f"color=c=blue:s=160x90:r={FPS}:d={seconds}",
        "-f",
        "lavfi",
        "-i",
        f"sine=frequency=300:duration={seconds}",
        "-c:v",
        "libx264",
        "-pix_fmt",
        "yuv420p",
        "-c:a",
        "aac",
        "-shortest",
        str(path),
    )


def _frames(path):
    out = subprocess.run(
        [
            "ffprobe",
            "-v",
            "error",
            "-count_packets",
            "-select_streams",
            "v:0",
            "-show_entries",
            "stream=nb_read_packets",
            "-of",
            "csv=p=0",
            str(path),
        ],
        capture_output=True,
        text=True,
        check=True,
    )
    return int(out.stdout.strip())


def _real_inputs(shared, seconds=2.0, voice="0.3*sin(2*PI*220*t)"):
    edit = shared / PROJECT / "edit" / "v1" / "b1"
    _picture_lock(edit / "picture-lock-v1.mp4", seconds)
    _wave(edit / "voiceover-v1.wav", voice, seconds)
    return edit


@needs_ffmpeg
def test_measurements_of_a_known_tone_without_clipping(tmp_path):
    tone = tmp_path / "tone.wav"
    # A 1 kHz mono sine peaking at -20 dBFS reads -23 LUFS (EBU Tech 3341) and -20 dBTP.
    _wave(tone, "0.1*sin(2*PI*1000*t)", 3.0)

    levels = measure_ebur128(str(tone))

    assert levels["integrated_lufs"] == pytest.approx(-23.0, abs=0.3)
    assert levels["true_peak_dbtp"] == pytest.approx(-20.0, abs=0.3)
    assert levels["loudness_range_lu"] >= 0


@needs_ffmpeg
def test_measurements_of_a_clipped_tone_show_the_true_peak_over_full_scale(tmp_path):
    clipped = tmp_path / "clipped.wav"
    _wave(clipped, "clip(1.6*sin(2*PI*997*t)\\,-1\\,1)", 2.0)

    levels = measure_ebur128(str(clipped))

    assert levels["true_peak_dbtp"] > 0.0, f"a clipped wave has inter-sample overs, got {levels}"


@needs_ffmpeg
def test_a_silent_file_has_no_loudness_or_peak_rather_than_a_made_up_one(tmp_path):
    silent = tmp_path / "silent.wav"
    _wave(silent, "0", 1.0)

    levels = measure_ebur128(str(silent))

    assert "integrated_lufs" not in levels and "true_peak_dbtp" not in levels


@needs_ffmpeg
def test_an_unreadable_file_measures_nothing(tmp_path):
    broken = tmp_path / "broken.wav"
    broken.write_bytes(b"not audio")

    assert measure_ebur128(str(broken)) == {}
    assert measure_momentary_loudness(str(broken)) is None
    assert probe_streams(str(broken)) is None


@needs_ffmpeg
def test_a_real_mix_writes_every_output_at_the_picture_locks_length_and_measures_it(shared):
    _real_inputs(shared)
    music = _library(shared, "AUDLIB-0001")
    _wave(music, "0.5*sin(2*PI*440*t)", 3.0, layout="stereo")
    windows = [
        {"line_id": "b1.1", "start_seconds": 0.2, "end_seconds": 1.8},
        {"line_id": "b1.2", "start_seconds": 1.8, "end_seconds": 1.9},
    ]
    payload = _payload(shared, [_track(music, ducking=True)], windows)
    plan = parse_sound_mix_plan(payload, PROJECT)

    m = FfmpegSoundMixer().mix(plan)

    out = shared / PROJECT / "sound" / "v1" / "m2"
    assert sorted(os.listdir(out)) == ["final-mix.wav", "mix-project", "stems", "video-with-final-audio.mp4"]
    assert sorted(os.listdir(out / "stems")) == ["bed.wav", "voiceover.wav"]
    assert json.loads((out / "mix-project" / "mix.json").read_text()) == payload
    assert not [n for n in os.listdir(out.parent) if n.startswith(".")], "the temporary folder is gone"
    frame = 1 / FPS
    assert m["final_mix_duration_seconds"] == pytest.approx(2.0, abs=frame)
    assert m["picture_lock_duration_seconds"] == pytest.approx(2.0, abs=frame)
    assert m["video_duration_seconds"] == pytest.approx(m["picture_lock_duration_seconds"], abs=1e-3)
    assert m["video_audio_duration_seconds"] == pytest.approx(2.0, abs=frame)
    assert abs(m["av_offset_seconds"]) <= 0.02
    assert m["integrated_lufs"] == pytest.approx(-14.0, abs=1.5)
    assert m["true_peak_dbtp"] <= -1.0 + 0.1
    assert "loudness_range_lu" in m
    assert (m["sample_rate"], m["channels"]) == (48000, 2)
    first, short = m["clarity"]
    assert first["line_id"] == "b1.1" and first["diff_lu"] == pytest.approx(
        first["voice_lufs"] - first["bed_lufs"], abs=0.11
    )
    assert first["diff_lu"] > 6, f"music at -18 dB ducked by 8 dB sits well under the voice: {first}"
    assert short == {
        "line_id": "b1.2",
        "start_seconds": 1.8,
        "end_seconds": 1.9,
        "voice_lufs": None,
        "bed_lufs": None,
        "diff_lu": None,
        "note": "câu quá ngắn",
    }
    # The picture is copied: same frames; only the new audio is in the mp4.
    video = out / "video-with-final-audio.mp4"
    picture = shared / PROJECT / "edit" / "v1" / "b1" / "picture-lock-v1.mp4"
    assert _frames(video) == _frames(picture)
    assert [s["codec_type"] for s in probe_streams(str(video))] == ["video", "audio"]
    wav = probe_streams(str(out / "final-mix.wav"))[0]
    assert wav["sample_rate"] == 48000


@needs_ffmpeg
def test_a_mix_reports_every_pass_in_order_with_a_rising_percent_below_done(shared):
    _real_inputs(shared)
    music = _library(shared, "AUDLIB-0001")
    _wave(music, "0.5*sin(2*PI*440*t)", 3.0, layout="stereo")
    plan = parse_sound_mix_plan(_payload(shared, [_track(music)]), PROJECT)
    reports = []

    FfmpegSoundMixer().mix(plan, lambda phase, percent: reports.append((phase, percent)))

    phases = list(dict.fromkeys(phase for phase, _ in reports))
    assert phases == ["stems", "loudness", "master", "video", "measure"], f"passes out of order: {reports}"
    percents = [percent for _, percent in reports]
    assert percents == sorted(set(percents)), f"the percent only rises, once per value: {percents}"
    assert percents[0] == 0 and percents[-1] < 100, f"the mix's end is its result, not 100: {percents}"
    assert any(0 < p < 30 for p in percents), f"the stems pass moves within its band: {percents}"


@needs_ffmpeg
def test_a_failing_progress_callback_does_not_stop_the_mix(shared):
    _real_inputs(shared)
    plan = parse_sound_mix_plan(_payload(shared), PROJECT)

    def broken(phase, percent):
        raise RuntimeError("progress stream is down")

    m = FfmpegSoundMixer().mix(plan, broken)

    assert os.path.exists(plan.final_mix_path) and "integrated_lufs" in m, (
        "the mix finishes although progress failed"
    )


@needs_ffmpeg
def test_hot_tracks_are_normalised_under_the_true_peak_ceiling(shared):
    _real_inputs(shared, voice="0.9*sin(2*PI*220*t)")
    music = _library(shared, "AUDLIB-0001")
    _wave(music, "0.9*sin(2*PI*1000*t)", 2.0)
    payload = _payload(shared, [_track(music, gain_db=12)])
    payload["voiceover"]["gain_db"] = 12

    m = FfmpegSoundMixer().mix(parse_sound_mix_plan(payload, PROJECT))

    bed = measure_ebur128(str(shared / PROJECT / "sound" / "v1" / "m2" / "stems" / "bed.wav"))
    assert bed["true_peak_dbtp"] > 0.0, "the bed stem keeps its level above full scale (float wav)"
    assert m["true_peak_dbtp"] <= -1.0 + 0.1, f"the master stays under the ceiling: {m}"
    assert m["integrated_lufs"] == pytest.approx(-14.0, abs=1.5)


@needs_ffmpeg
def test_music_drops_by_the_ducking_level_while_a_line_is_read_and_a_sound_effect_starts_on_time(shared):
    _real_inputs(shared, seconds=4.0)
    music = _library(shared, "AUDLIB-0001")
    _wave(music, "0.5*sin(2*PI*440*t)", 4.0)
    sfx = _library(shared, "AUDLIB-0003")
    _wave(sfx, "0.5*sin(2*PI*880*t)", 1.0)
    tracks = [
        _track(music, duration_seconds=4.0, gain_db=0, ducking=True),
        _track(sfx, "AUD-SFX-001", "sfx", start_seconds=1.5, duration_seconds=1.0, gain_db=0),
    ]
    payload = _payload(
        shared, tracks, [{"line_id": "b1.1", "start_seconds": 0.5, "end_seconds": 1.4}], duration=4.0
    )
    payload["ducking"] = {"db": -12, "attack_seconds": 0.1, "release_seconds": 0.1}

    FfmpegSoundMixer().mix(parse_sound_mix_plan(payload, PROJECT))

    bed = measure_momentary_loudness(str(shared / PROJECT / "sound" / "v1" / "m2" / "stems" / "bed.wav"))
    ducked = window_loudness(bed, 0.5, 1.4)
    full = window_loudness(bed, 3.0, 4.0)
    assert full - ducked == pytest.approx(12.0, abs=0.6), f"music ducked {full - ducked:.2f} dB, expected 12"
    # Before the effect starts the bed is the music alone; with it the bed is louder.
    assert window_loudness(bed, 2.6, 3.0) is not None
    with_sfx = window_loudness(bed, 1.6, 2.5)
    assert with_sfx > full + 2, "the effect is heard from 1.5 s on"


@needs_ffmpeg
def test_a_voice_stem_of_another_length_is_refused_without_writing(shared):
    edit = _real_inputs(shared)
    _wave(edit / "voiceover-v1.wav", "0.3*sin(2*PI*220*t)", 1.5)

    with pytest.raises(MissingArtifactError, match="stem dài 1.500 s"):
        FfmpegSoundMixer().mix(parse_sound_mix_plan(_payload(shared), PROJECT))

    assert not (shared / PROJECT / "sound").exists()


@needs_ffmpeg
def test_a_track_reading_past_its_file_is_refused_unless_it_loops(shared):
    _real_inputs(shared)
    music = _library(shared, "AUDLIB-0001")
    _wave(music, "0.5*sin(2*PI*440*t)", 1.0)

    with pytest.raises(MissingArtifactError, match="vượt độ dài file"):
        FfmpegSoundMixer().mix(parse_sound_mix_plan(_payload(shared, [_track(music)]), PROJECT))

    m = FfmpegSoundMixer().mix(parse_sound_mix_plan(_payload(shared, [_track(music, loop=True)]), PROJECT))
    assert m["final_mix_duration_seconds"] == pytest.approx(2.0, abs=1 / FPS)


@needs_ffmpeg
def test_a_picture_lock_without_video_is_refused(shared):
    edit = _real_inputs(shared)
    _wave(edit / "picture-lock-v1.mp4", "0", 2.0, codec="pcm_s16le")

    with pytest.raises(MissingArtifactError):
        FfmpegSoundMixer().mix(parse_sound_mix_plan(_payload(shared), PROJECT))


@needs_ffmpeg
def test_an_ffmpeg_failure_is_an_engine_error_and_leaves_no_folder(shared, monkeypatch):
    _real_inputs(shared)

    def fail(_stderr):
        raise AssemblyEngineError("loudnorm không in số đo")

    monkeypatch.setattr(ffmpeg_sound_mix, "parse_loudnorm_measure", fail)

    with pytest.raises(AssemblyEngineError, match="loudnorm"):
        FfmpegSoundMixer().mix(parse_sound_mix_plan(_payload(shared), PROJECT))

    sound = shared / PROJECT / "sound" / "v1"
    assert os.listdir(sound) == [], "neither output.dir nor the temporary folder is left"


@needs_ffmpeg
def test_an_output_folder_created_meanwhile_is_not_overwritten(shared, monkeypatch):
    _real_inputs(shared)
    plan = parse_sound_mix_plan(_payload(shared), PROJECT)
    real_measure = ffmpeg_sound_mix.measure

    def measure_then_race(*args):
        os.makedirs(plan.output_dir)
        return real_measure(*args)

    monkeypatch.setattr(ffmpeg_sound_mix, "measure", measure_then_race)

    with pytest.raises(AssemblyEngineError, match="đã tồn tại"):
        FfmpegSoundMixer().mix(plan)

    assert os.listdir(plan.output_dir) == []
    assert sorted(os.listdir(os.path.dirname(plan.output_dir))) == ["m2"]
