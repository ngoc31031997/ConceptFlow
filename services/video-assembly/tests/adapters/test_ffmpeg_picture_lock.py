"""FfmpegPictureLockBuilder: the filtergraph it writes and real builds on small clips."""

from __future__ import annotations

import json
import os
import shutil
import subprocess

import pytest

from adapters.assembly import ffmpeg_picture_lock
from adapters.assembly.ffmpeg_animatic import probe_duration
from adapters.assembly.ffmpeg_picture_lock import (
    FfmpegPictureLockBuilder,
    clip_lengths,
    probe_clip,
    video_filter,
)
from domain import picture_lock
from domain.errors import AssemblyEngineError, MissingArtifactError
from domain.picture_lock import parse_picture_lock_plan

HAS_FFMPEG = shutil.which("ffmpeg") is not None and shutil.which("ffprobe") is not None
needs_ffmpeg = pytest.mark.skipif(not HAS_FFMPEG, reason="needs ffmpeg and ffprobe")
WIDTH, HEIGHT, FPS = 320, 180, 30


@pytest.fixture
def project(tmp_path, monkeypatch):
    monkeypatch.setattr(picture_lock, "SHARED_ROOT", str(tmp_path))
    root = tmp_path / "p1"
    (root / "animation" / "v1" / "shots").mkdir(parents=True)
    (root / "audio").mkdir()
    return root


def _clip_payload(root, shot_id, duration, record_in, transition):
    return {
        "shot_id": shot_id,
        "video_path": f"{root}/animation/v1/shots/{shot_id}_v1.mp4",
        "source_in_seconds": 0,
        "source_out_seconds": duration,
        "record_in_seconds": record_in,
        "transition_out": transition,
    }


def _payload(root, clips, lines=(), size=(WIDTH, HEIGHT), fps=FPS):
    return {
        "event_type": "assemble_picture_lock",
        "build_no": 1,
        "output": {
            "dir": f"{root}/edit/v1/b1",
            "video_name": "picture-lock-v1.mp4",
            "voice_name": "voiceover-v1.wav",
            "width": size[0],
            "height": size[1],
            "fps": fps,
        },
        "clips": clips,
        "narration": {"lines": list(lines)},
    }


def _touch_clips(root, clips):
    for clip in clips:
        open(clip["video_path"], "wb").close()


def test_a_fade_holds_half_its_length_on_both_sides_and_is_centred_on_the_boundary(project):
    clips = [
        _clip_payload(project, "SH-001", 5.0, 0, {"type": "fade", "duration_seconds": 0.5}),
        _clip_payload(project, "SH-002", 7.0, 5.0, {"type": "cut", "duration_seconds": 0}),
        _clip_payload(project, "SH-003", 2.0, 12.0, None),
    ]
    _touch_clips(project, clips)
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")

    assert clip_lengths(plan) == [5.25, 7.25, 2.0]
    graph = video_filter(plan)
    one_frame = f"{1 / FPS:.3f}"
    # SH-001 holds its last frame d/2 (plus one spare frame), SH-002 its first frame d/2.
    assert f"start_duration=0.000:stop_mode=clone:stop_duration={0.25 + 1 / FPS:.3f}" in graph
    assert f"start_duration=0.250:stop_mode=clone:stop_duration={one_frame}" in graph
    assert "trim=duration=5.250" in graph and "trim=duration=7.250" in graph
    # The fade runs from record_out - d/2 = 4.75 s.
    assert "xfade=transition=fade:duration=0.500:offset=4.750" in graph
    assert "concat=n=2:v=1:a=0" in graph
    assert f"fps={FPS}" in graph and graph.endswith("null[video]")


def _video(path, colour, seconds, size=(WIDTH, HEIGHT), fps=FPS):
    subprocess.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-y",
            "-f",
            "lavfi",
            "-i",
            f"color=c={colour}:s={size[0]}x{size[1]}:r={fps}:d={seconds}",
            "-c:v",
            "libx264",
            "-pix_fmt",
            "yuv420p",
            path,
        ],
        check=True,
    )


def _tone(path, seconds):
    subprocess.run(
        ["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", f"sine=frequency=440:duration={seconds}", path],
        check=True,
    )


def _pixel(path, seconds):
    """The (r, g, b) of a centre pixel of the frame shown at `seconds` (a 2×2
    crop, since yuv420p cannot be cropped to an odd size)."""
    raw = subprocess.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-ss",
            f"{seconds}",
            "-i",
            path,
            "-frames:v",
            "1",
            "-vf",
            "crop=2:2",
            "-f",
            "rawvideo",
            "-pix_fmt",
            "rgb24",
            "-",
        ],
        capture_output=True,
        check=True,
    ).stdout
    return tuple(raw[:3])


def _video_stream_seconds(path):
    return float(
        subprocess.run(
            [
                "ffprobe",
                "-v",
                "error",
                "-select_streams",
                "v:0",
                "-show_entries",
                "stream=duration",
                "-of",
                "csv=p=0",
                path,
            ],
            capture_output=True,
            text=True,
            check=True,
        ).stdout.strip()
    )


def _two_clips_with_a_fade(root):
    clips = [
        _clip_payload(root, "SH-001", 1.0, 0, {"type": "fade", "duration_seconds": 0.5}),
        _clip_payload(root, "SH-002", 1.0, 1.0, None),
    ]
    _video(clips[0]["video_path"], "red", 1.0)
    _video(clips[1]["video_path"], "blue", 1.0)
    return clips


@needs_ffmpeg
def test_builds_a_picture_lock_as_long_as_the_timeline_with_its_voiceover(project):
    clips = _two_clips_with_a_fade(project)
    voice = f"{project}/audio/b1-1_000000000000.wav"
    _tone(voice, 0.6)
    lines = [{"line_id": "b1.1", "audio_path": voice, "start_seconds": 0.3}]
    payload = _payload(project, clips, lines)
    plan = parse_picture_lock_plan(payload, "p1")

    duration = FfmpegPictureLockBuilder(timeout_seconds=120).build(plan)

    assert abs(duration - 2.0) <= 1 / FPS + 0.03, f"picture lock is {duration} s, timeline 2.0 s"
    video_seconds = _video_stream_seconds(plan.video_path)
    assert abs(video_seconds - 2.0) <= 1 / FPS, f"video stream is {video_seconds} s, not 2.0 s ± 1 frame"
    # The 0.5 s fade is centred on the 1.0 s boundary: pure red before 0.75 s,
    # a mix at 1.0 s, pure blue after 1.25 s.
    red, mid, blue = (_pixel(plan.video_path, t) for t in (0.6, 1.0, 1.4))
    assert red[0] > 200 and red[2] < 50, f"before the fade the frame is red, got {red}"
    assert 60 < mid[0] < 200 and 60 < mid[2] < 200, f"at the boundary the frames are mixed, got {mid}"
    assert blue[2] > 200 and blue[0] < 50, f"after the fade the frame is blue, got {blue}"
    media = probe_clip(plan.video_path)
    assert (media.width, media.height) == (WIDTH, HEIGHT) and abs(media.fps - FPS) < 0.01
    audio = subprocess.run(
        [
            "ffprobe",
            "-v",
            "error",
            "-select_streams",
            "a:0",
            "-show_entries",
            "stream=codec_name",
            "-of",
            "csv=p=0",
            plan.video_path,
        ],
        capture_output=True,
        text=True,
        check=True,
    ).stdout.strip()
    assert audio == "aac", "the picture lock carries the voiceover"
    assert abs(probe_duration(plan.voice_path) - 2.0) < 0.05
    with open(os.path.join(plan.project_path, "timeline.json"), encoding="utf-8") as f:
        assert json.load(f) == payload
    assert sorted(os.listdir(f"{project}/edit/v1")) == ["b1"], "no temporary folder is left behind"


@needs_ffmpeg
def test_a_build_reports_its_passes_and_a_rising_percent_below_done(project):
    clips = _two_clips_with_a_fade(project)
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")
    seen = []
    voice_share = ffmpeg_picture_lock.VOICE_SHARE

    FfmpegPictureLockBuilder(timeout_seconds=120).build(plan, lambda phase, pct: seen.append((phase, pct)))

    assert seen[0] == ("voice", 0), f"the voice pass is reported first, got {seen[:2]}"
    assert seen[1] == ("video", voice_share), f"then the picture pass starts, got {seen[:2]}"
    percents = [p for _, p in seen]
    assert percents == sorted(set(percents)), f"each percent is reported once and only rises: {percents}"
    assert percents[-1] > voice_share, f"the picture pass reports its encoding: {percents}"
    assert percents[-1] < 100, "100 is never reported: the answer event marks the end"
    assert all(phase == "video" for phase, _ in seen[1:])


@needs_ffmpeg
def test_a_failing_progress_callback_does_not_stop_the_build(project):
    clips = _two_clips_with_a_fade(project)
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")

    def broken(phase, percent):
        raise RuntimeError("progress stream is down")

    duration = FfmpegPictureLockBuilder(timeout_seconds=120).build(plan, broken)

    assert duration > 0 and os.path.exists(plan.video_path), "the build finishes although progress failed"


@needs_ffmpeg
def test_a_clip_of_another_size_is_refused_without_writing(project):
    clips = _two_clips_with_a_fade(project)
    _video(clips[1]["video_path"], "blue", 1.0, size=(640, 360))
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")

    with pytest.raises(MissingArtifactError) as err:
        FfmpegPictureLockBuilder(timeout_seconds=60).build(plan)
    assert "SH-002" in str(err.value) and "640 × 360" in str(err.value)
    assert not os.path.exists(f"{project}/edit")


@needs_ffmpeg
def test_an_ffmpeg_failure_removes_the_temporary_folder(project, monkeypatch):
    clips = _two_clips_with_a_fade(project)
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")
    monkeypatch.setattr(ffmpeg_picture_lock, "FFMPEG_BINARY", "ffmpeg-that-is-not-there")

    with pytest.raises(AssemblyEngineError):
        FfmpegPictureLockBuilder(timeout_seconds=60).build(plan)
    assert not os.path.exists(plan.output_dir)
    assert os.listdir(f"{project}/edit/v1") == []


@needs_ffmpeg
def test_an_output_folder_that_appears_during_the_build_is_not_overwritten(project, monkeypatch):
    clips = _two_clips_with_a_fade(project)
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")
    real_probe = ffmpeg_picture_lock.probe_duration

    def probe_then_race(path):
        os.makedirs(plan.output_dir)
        return real_probe(path)

    monkeypatch.setattr(ffmpeg_picture_lock, "probe_duration", probe_then_race)

    with pytest.raises(AssemblyEngineError) as err:
        FfmpegPictureLockBuilder(timeout_seconds=120).build(plan)
    assert "không ghi đè" in str(err.value)
    assert os.listdir(plan.output_dir) == [] and os.listdir(f"{project}/edit/v1") == ["b1"]
