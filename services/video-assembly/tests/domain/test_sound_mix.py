"""Reading and checking the plan of a sound mix, the ducking envelope and the per-line clarity."""

from __future__ import annotations

import math

import pytest

from domain import sound_mix
from domain.errors import MissingArtifactError
from domain.sound_mix import (
    Ducking,
    NarrationWindow,
    check_mix_media,
    clarity,
    duck_depth,
    duck_spans,
    parse_sound_mix_plan,
    window_loudness,
)


@pytest.fixture
def shared(tmp_path, monkeypatch):
    """A fake /shared with project p1's picture lock build and two library files."""
    monkeypatch.setattr(sound_mix, "SHARED_ROOT", str(tmp_path))
    build = tmp_path / "p1" / "edit" / "v1" / "b3"
    build.mkdir(parents=True)
    (build / "picture-lock-v1.mp4").write_bytes(b"mp4")
    (build / "voiceover-v1.wav").write_bytes(b"wav")
    for asset in ("AUDLIB-0001", "AUDLIB-0003"):
        (tmp_path / "audio-library" / asset).mkdir(parents=True)
        (tmp_path / "audio-library" / asset / "source.wav").write_bytes(b"wav")
    return tmp_path


def _music(shared, **over):
    track = {
        "track_id": "AUD-MUS-001",
        "type": "music",
        "path": f"{shared}/audio-library/AUDLIB-0001/source.wav",
        "start_seconds": 0,
        "source_in_seconds": 0,
        "duration_seconds": 12.0,
        "gain_db": -18,
        "fade_in_seconds": 1.0,
        "fade_out_seconds": 2.0,
        "loop": False,
        "ducking": True,
    }
    track.update(over)
    return track


def _sfx(shared, **over):
    track = {
        "track_id": "AUD-SFX-001",
        "type": "sfx",
        "path": f"{shared}/audio-library/AUDLIB-0003/source.wav",
        "start_seconds": 5.0,
        "source_in_seconds": 0,
        "duration_seconds": 1.2,
        "gain_db": -12,
        "fade_in_seconds": 0,
        "fade_out_seconds": 0,
        "loop": False,
        "ducking": False,
    }
    track.update(over)
    return track


def _payload(shared, **over):
    project = shared / "p1"
    p = {
        "event_type": "mix_audio",
        "mix_no": 2,
        "output": {
            "dir": f"{project}/sound/v1/m2",
            "mix_name": "final-mix.wav",
            "video_name": "video-with-final-audio.mp4",
            "sample_rate": 48000,
            "channels": 2,
            "loudness_target_lufs": -14,
            "true_peak_max_dbtp": -1.0,
        },
        "picture_lock": {
            "video_path": f"{project}/edit/v1/b3/picture-lock-v1.mp4",
            "duration_seconds": 12.0,
            "fps": 60,
        },
        "voiceover": {"path": f"{project}/edit/v1/b3/voiceover-v1.wav", "gain_db": 0, "highpass_hz": 80},
        "tracks": [_music(shared), _sfx(shared)],
        "ducking": {"db": -8, "attack_seconds": 0.2, "release_seconds": 0.4},
        "narration_windows": [{"line_id": "b1.1", "start_seconds": 0.5, "end_seconds": 3.7}],
    }
    p.update(over)
    return p


def test_a_valid_plan_is_read_with_every_output_path(shared):
    payload = _payload(shared)
    plan = parse_sound_mix_plan(payload, "p1")

    out = f"{shared}/p1/sound/v1/m2"
    assert plan.mix_no == 2 and plan.duration_seconds == 12.0 and plan.fps == 60
    assert (plan.sample_rate, plan.channels) == (48000, 2)
    assert (plan.loudness_target_lufs, plan.true_peak_max_dbtp) == (-14.0, -1.0)
    assert plan.final_mix_path == f"{out}/final-mix.wav"
    assert plan.video_path == f"{out}/video-with-final-audio.mp4"
    assert plan.voice_stem_path == f"{out}/stems/voiceover.wav"
    assert plan.bed_stem_path == f"{out}/stems/bed.wav"
    assert plan.project_path == f"{out}/mix-project/"
    assert [t.track_id for t in plan.tracks] == ["AUD-MUS-001", "AUD-SFX-001"]
    assert plan.tracks[0].ducking and not plan.tracks[1].ducking
    assert plan.windows == (NarrationWindow("b1.1", 0.5, 3.7),)
    assert plan.ducking == Ducking(-8.0, 0.2, 0.4)
    assert plan.payload is payload


def test_a_plan_without_tracks_or_lines_is_valid(shared):
    plan = parse_sound_mix_plan(_payload(shared, tracks=[], narration_windows=[]), "p1")

    assert plan.tracks == () and plan.windows == ()


def _refused(shared, match, **over):
    with pytest.raises(MissingArtifactError, match=match):
        parse_sound_mix_plan(_payload(shared, **over), "p1")


def test_an_existing_output_folder_is_never_overwritten(shared):
    (shared / "p1" / "sound" / "v1" / "m2").mkdir(parents=True)

    _refused(shared, "đã tồn tại")


@pytest.mark.parametrize(
    ("change", "match"),
    [
        ({"dir": "/elsewhere/sound/v1/m2"}, "ngoài thư mục của dự án"),
        ({"dir": "{project}/edit/v1/m2"}, "phải nằm dưới"),
        ({"dir": "{project}/sound"}, "phải nằm dưới"),
        ({"mix_name": "../final-mix.wav"}, "mix_name"),
        ({"video_name": "video.mov"}, "video_name"),
        ({"sample_rate": 22050}, "sample_rate"),
        ({"channels": 6}, "channels"),
        ({"loudness_target_lufs": -30}, "loudness_target_lufs"),
        ({"true_peak_max_dbtp": 0}, "true_peak_max_dbtp"),
    ],
)
def test_a_wrong_output_is_refused(shared, change, match):
    output = _payload(shared)["output"]
    output.update(
        {k: v.format(project=shared / "p1") if isinstance(v, str) else v for k, v in change.items()}
    )

    _refused(shared, match, output=output)


def test_inputs_must_lie_where_the_contract_puts_them_and_exist(shared):
    picture = {"video_path": "/elsewhere/picture-lock-v1.mp4", "duration_seconds": 12.0, "fps": 60}
    _refused(shared, "ngoài thư mục của dự án", picture_lock=picture)
    picture = {"video_path": f"{shared}/p1/edit/v1/b3/missing.mp4", "duration_seconds": 12.0, "fps": 60}
    _refused(shared, "không có file", picture_lock=picture)
    voice = {"path": f"{shared}/p1/edit/v1/b3/none.wav", "gain_db": 0, "highpass_hz": 80}
    _refused(shared, "không có file", voiceover=voice)
    (shared / "p1" / "audio").mkdir()
    (shared / "p1" / "audio" / "x.wav").write_bytes(b"wav")
    _refused(shared, "nằm ngoài kho audio", tracks=[_music(shared, path=f"{shared}/p1/audio/x.wav")])
    _refused(
        shared, "không có file", tracks=[_music(shared, path=f"{shared}/audio-library/AUDLIB-9/source.wav")]
    )


@pytest.mark.parametrize(
    ("change", "match"),
    [
        ({"start_seconds": 12.0}, "nằm ngoài picture lock"),
        ({"start_seconds": -1}, "nằm ngoài picture lock"),
        ({"source_in_seconds": -0.5}, "source_in_seconds"),
        ({"duration_seconds": 0}, "duration_seconds"),
        ({"gain_db": 15}, "gain_db"),
        ({"gain_db": -61}, "gain_db"),
        ({"fade_in_seconds": 8, "fade_out_seconds": 5}, "fade vào"),
        ({"fade_in_seconds": -1}, "fade vào"),
        ({"type": "voiceover"}, "loại"),
        ({"loop": "yes"}, "loop"),
        ({"track_id": ""}, "thiếu track_id"),
    ],
)
def test_a_wrong_track_is_refused(shared, change, match):
    _refused(shared, match, tracks=[_music(shared, **change)])


def test_only_music_loops_or_ducks(shared):
    _refused(shared, "ducking chỉ dùng cho nhạc", tracks=[_sfx(shared, ducking=True)])
    _refused(shared, "lặp file chỉ dùng cho nhạc", tracks=[_sfx(shared, loop=True)])


def test_track_ids_are_unique_and_bounded_in_number(shared):
    _refused(shared, "track_id trùng: AUD-MUS-001", tracks=[_music(shared), _music(shared)])
    many = [_sfx(shared, track_id=f"AUD-SFX-{i:03}") for i in range(sound_mix.MAX_TRACKS + 1)]
    _refused(shared, "tối đa", tracks=many)


@pytest.mark.parametrize(
    "window",
    [
        {"line_id": "b1.1", "start_seconds": 11.5, "end_seconds": 12.5},
        {"line_id": "b1.1", "start_seconds": 2.0, "end_seconds": 2.0},
        {"line_id": "b1.1", "start_seconds": -0.1, "end_seconds": 1.0},
    ],
)
def test_a_line_window_outside_the_picture_lock_is_refused(shared, window):
    _refused(shared, "cửa sổ lời đọc", narration_windows=[window])


@pytest.mark.parametrize(
    ("ducking", "match"),
    [
        ({"db": 3, "attack_seconds": 0.2, "release_seconds": 0.4}, "db"),
        ({"db": -8, "attack_seconds": 3, "release_seconds": 0.4}, "attack_seconds"),
        ({"db": -8, "attack_seconds": 0.2}, "release_seconds"),
    ],
)
def test_wrong_ducking_or_voice_settings_are_refused(shared, ducking, match):
    _refused(shared, match, ducking=ducking)
    voice = _payload(shared)["voiceover"]
    _refused(shared, "highpass_hz", voiceover={**voice, "highpass_hz": 500})


def test_a_plan_without_mix_number_is_refused(shared):
    _refused(shared, "mix_no", mix_no=0)


def test_the_voice_stem_must_last_the_picture_lock_within_a_frame(shared):
    plan = parse_sound_mix_plan(_payload(shared), "p1")
    durations = {t.path: 20.0 for t in plan.tracks}

    check_mix_media(plan, 12.0 + 1 / 60, durations)
    with pytest.raises(MissingArtifactError, match="lệch hơn một khung hình"):
        check_mix_media(plan, 12.05, durations)


def test_a_track_must_not_read_past_the_end_of_its_file_unless_it_loops(shared):
    plan = parse_sound_mix_plan(
        _payload(shared, tracks=[_music(shared, source_in_seconds=50, duration_seconds=10)]), "p1"
    )
    with pytest.raises(MissingArtifactError, match="đoạn lấy 50–60 s vượt độ dài file 55.000 s"):
        check_mix_media(plan, 12.0, {plan.tracks[0].path: 55.0})

    looped = parse_sound_mix_plan(
        _payload(shared, tracks=[_music(shared, source_in_seconds=50, duration_seconds=10, loop=True)]), "p1"
    )
    check_mix_media(looped, 12.0, {looped.tracks[0].path: 55.0})


def test_lines_closer_than_attack_plus_release_merge_into_one_duck():
    ducking = Ducking(db=-8, attack_seconds=0.2, release_seconds=0.4)
    windows = [
        NarrationWindow("b1.2", 4.0, 5.0),
        NarrationWindow("b1.1", 1.0, 3.5),  # 0.5 s before b1.2 < 0.6 s: merged
        NarrationWindow("b2.1", 5.6, 7.0),  # exactly 0.6 s after: its own duck
    ]

    spans = duck_spans(windows, ducking)

    assert [(s.fall_start, s.full_start, s.full_end, s.rise_end) for s in spans] == [
        pytest.approx((0.8, 1.0, 5.0, 5.4)),
        pytest.approx((5.4, 5.6, 7.0, 7.4)),
    ]


def test_no_duck_without_lines_or_with_a_zero_drop():
    assert duck_spans([], Ducking(-8, 0.2, 0.4)) == []
    assert duck_spans([NarrationWindow("b1.1", 1, 2)], Ducking(0, 0.2, 0.4)) == []


def test_the_duck_ramps_linearly_over_attack_and_release():
    spans = duck_spans([NarrationWindow("b1.1", 1.0, 2.0)], Ducking(-8, 0.2, 0.4))

    assert duck_depth(spans, 0.7) == 0
    assert duck_depth(spans, 0.9) == pytest.approx(0.5)
    assert duck_depth(spans, 1.5) == 1
    assert duck_depth(spans, 2.1) == pytest.approx(0.75)
    assert duck_depth(spans, 2.5) == 0


def test_a_zero_attack_and_release_is_a_step():
    spans = duck_spans([NarrationWindow("b1.1", 1.0, 2.0)], Ducking(-8, 0, 0))

    assert [duck_depth(spans, t) for t in (0.99, 1.0, 2.0, 2.01)] == [0, 1, 1, 0]


def _flat(level, seconds=4.0):
    """Momentary values every 100 ms at one level, stamped as ebur128 does."""
    return [(i / 10 - 0.0000227, level) for i in range(1, int(seconds * 10) + 1)]


def test_window_loudness_is_the_energy_mean_of_the_blocks_inside_the_window():
    momentary = [(t, -20.0 if t < 2.0 else -30.0) for t, _ in _flat(0)]

    assert window_loudness(momentary, 0.5, 1.5) == pytest.approx(-20.0)
    # The 21 blocks ending at 1.4 … 3.4 s: seven at -20 LUFS (up to the one
    # stamped just short of 2.0 s), fourteen at -30 LUFS.
    mixed = window_loudness(momentary, 1.0, 3.4)
    assert mixed == pytest.approx(10 * math.log10((7 * 10**-2 + 14 * 10**-3) / 21), abs=0.01)
    assert window_loudness(momentary, 5.0, 6.0) is None
    assert window_loudness([(0.4, -math.inf), (0.5, -math.inf)], 0.0, 0.5) == -math.inf


def test_clarity_is_the_voice_over_the_bed_in_each_line():
    windows = [NarrationWindow("b1.1", 0.5, 2.0)]

    assert clarity(windows, _flat(-16.04), _flat(-31.5)) == [
        {
            "line_id": "b1.1",
            "start_seconds": 0.5,
            "end_seconds": 2.0,
            "voice_lufs": -16.0,
            "bed_lufs": -31.5,
            "diff_lu": 15.5,
        }
    ]


def test_clarity_leaves_out_what_cannot_be_compared():
    windows = [NarrationWindow("b1.1", 0.5, 2.0), NarrationWindow("b1.2", 2.0, 2.3)]

    silent_bed, short = clarity(windows, _flat(-16.0), _flat(-120.7))
    assert silent_bed["bed_lufs"] is None and silent_bed["diff_lu"] is None
    assert silent_bed["voice_lufs"] == -16.0
    assert short["note"] == "câu quá ngắn" and short["voice_lufs"] is None and short["diff_lu"] is None

    silent_voice = clarity(windows[:1], _flat(-120.7), _flat(-30.0))[0]
    assert silent_voice["note"] == "không nghe thấy lời đọc"
    assert silent_voice["voice_lufs"] is None and silent_voice["diff_lu"] is None
    assert silent_voice["bed_lufs"] == -30.0


def test_clarity_refuses_to_guess_a_window_the_measurement_did_not_cover():
    with pytest.raises(ValueError, match="b9.1"):
        clarity([NarrationWindow("b9.1", 10.0, 11.0)], _flat(-16.0), _flat(-30.0))
