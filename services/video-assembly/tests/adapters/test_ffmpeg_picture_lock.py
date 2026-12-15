"""FfmpegPictureLockBuilder: the pieces it cuts the timeline into, their
filtergraphs and real builds on small clips."""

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
    Piece,
    piece_args,
    piece_filter,
    probe_clip,
    timeline_pieces,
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


def _fade_then_cut_plan(project):
    clips = [
        _clip_payload(project, "SH-001", 5.0, 0, {"type": "fade", "duration_seconds": 0.4}),
        _clip_payload(project, "SH-002", 7.0, 5.0, {"type": "cut", "duration_seconds": 0}),
        _clip_payload(project, "SH-003", 2.0, 12.0, None),
    ]
    _touch_clips(project, clips)
    return parse_picture_lock_plan(_payload(project, clips), "p1")


def test_the_timeline_is_cut_into_pieces_that_cover_every_frame_once(project):
    plan = _fade_then_cut_plan(project)
    sh1, sh2, sh3 = plan.clips

    pieces = timeline_pieces(plan)

    # The 0.4 s fade is centred on the 5.0 s boundary: frames 144..156 at 30 fps.
    assert pieces == [
        Piece(0, 144, sh1),
        Piece(144, 12, sh1, sh2, "fade"),
        Piece(156, 204, sh2),
        Piece(360, 60, sh3),
    ]
    assert sum(p.frames for p in pieces) == 14 * FPS, "the pieces are exactly as long as the timeline"


def test_a_fade_piece_holds_the_edge_frames_for_the_half_outside_each_clip(project):
    plan = _fade_then_cut_plan(project)
    fade = timeline_pieces(plan)[1]

    graph = piece_filter(plan, fade)

    # SH-001 plays its last 0.2 s (frames 144..150) then holds its last frame.
    assert "[0:v]trim=start_frame=144:end_frame=150,setpts=PTS-STARTPTS" in graph
    assert "tpad=start=0:start_mode=clone:stop=13:stop_mode=clone[from]" in graph
    # SH-002 holds its first frame for 0.2 s (6 frames) before it starts playing.
    assert "[1:v]trim=start_frame=0:end_frame=210,setpts=PTS-STARTPTS" in graph
    assert "tpad=start=6:start_mode=clone:stop=13:stop_mode=clone[to]" in graph
    assert graph.endswith("[from][to]xfade=transition=fade:duration=0.400:offset=0[video]")
    assert f"fps={FPS}" in graph


def test_a_clip_after_a_fade_starts_its_own_piece_past_the_frames_the_fade_used(project):
    plan = _fade_then_cut_plan(project)
    alone = timeline_pieces(plan)[2]

    graph = piece_filter(plan, alone)

    assert graph.startswith("[0:v]trim=start_frame=6:end_frame=210,")
    assert graph.endswith("tpad=start=0:start_mode=clone:stop=205:stop_mode=clone[video]")


def test_every_piece_run_opens_at_most_two_clips(project):
    plan = _fade_then_cut_plan(project)

    for piece in timeline_pieces(plan):
        args = piece_args(plan, piece, "/tmp/piece.mp4")
        inputs = [args[i + 1] for i, arg in enumerate(args) if arg == "-i"]
        assert len(inputs) == (1 if piece.next_clip is None else 2), f"{piece} opens {inputs}"
        assert args[args.index("-frames:v") + 1] == str(piece.frames)


def _video(path, colour, seconds, size=(WIDTH, HEIGHT), fps=FPS, colour_range="tv"):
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
            "-vf",
            f"scale=out_range={colour_range},format=yuv420p",
            "-c:v",
            "libx264",
            "-pix_fmt",
            "yuv420p",
            "-color_range",
            colour_range,
            path,
        ],
        check=True,
    )


def _video_format(path):
    """The (pix_fmt, color_range) ffprobe reports for the first video stream."""
    out = subprocess.run(
        [
            "ffprobe",
            "-v",
            "error",
            "-select_streams",
            "v:0",
            "-show_entries",
            "stream=pix_fmt,color_range",
            "-of",
            "csv=p=0",
            path,
        ],
        capture_output=True,
        text=True,
        check=True,
    ).stdout.strip()
    pix_fmt, colour_range = out.split(",")
    return pix_fmt, colour_range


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
    assert sorted(os.listdir(plan.output_dir)) == [
        "edit-project",
        "picture-lock-v1.mp4",
        "voiceover-v1.wav",
    ], "the pieces are not left in the output folder"


@needs_ffmpeg
def test_full_range_clips_give_a_limited_range_yuv420p_picture_lock(project):
    clips = [
        _clip_payload(project, "SH-001", 1.0, 0, {"type": "fade", "duration_seconds": 0.5}),
        _clip_payload(project, "SH-002", 1.0, 1.0, None),
    ]
    _video(clips[0]["video_path"], "red", 1.0, colour_range="pc")
    _video(clips[1]["video_path"], "blue", 1.0, colour_range="pc")
    assert _video_format(clips[0]["video_path"]) == ("yuvj420p", "pc"), "the test clips are full range"
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")

    FfmpegPictureLockBuilder(timeout_seconds=120).build(plan)

    # An h264 stream with no range flag is limited range; ffprobe says unknown.
    pix_fmt, colour_range = _video_format(plan.video_path)
    assert pix_fmt == "yuv420p", f"the picture lock is yuv420p, got {pix_fmt}"
    assert colour_range in ("tv", "unknown"), f"the picture lock is limited range, got {colour_range}"
    red, blue = (_pixel(plan.video_path, t) for t in (0.4, 1.6))
    assert red[0] > 200 and red[1] < 50 and red[2] < 50, f"the red clip keeps its colour, got {red}"
    assert blue[2] > 200 and blue[0] < 50 and blue[1] < 50, f"the blue clip keeps its colour, got {blue}"


@needs_ffmpeg
def test_a_cut_plays_each_clip_from_its_source_in_for_its_own_length(project):
    clips = [
        _clip_payload(project, "SH-001", 1.0, 0, {"type": "cut", "duration_seconds": 0}),
        _clip_payload(project, "SH-002", 1.0, 1.0, None),
    ]
    clips[1]["source_in_seconds"], clips[1]["source_out_seconds"] = 0.5, 1.5
    _video(clips[0]["video_path"], "red", 1.0)
    # SH-002 is green for its first 0.5 s, then blue; only the blue part is used.
    subprocess.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-y",
            "-f",
            "lavfi",
            "-i",
            f"color=c=green:s={WIDTH}x{HEIGHT}:r={FPS}:d=0.5",
            "-f",
            "lavfi",
            "-i",
            f"color=c=blue:s={WIDTH}x{HEIGHT}:r={FPS}:d=1.5",
            "-filter_complex",
            "[0:v][1:v]concat=n=2:v=1:a=0",
            "-c:v",
            "libx264",
            "-pix_fmt",
            "yuv420p",
            clips[1]["video_path"],
        ],
        check=True,
    )
    plan = parse_picture_lock_plan(_payload(project, clips), "p1")

    FfmpegPictureLockBuilder(timeout_seconds=120).build(plan)

    video_seconds = _video_stream_seconds(plan.video_path)
    assert abs(video_seconds - 2.0) <= 1 / FPS, f"video stream is {video_seconds} s, not 2.0 s ± 1 frame"
    red, blue = _pixel(plan.video_path, 0.95), _pixel(plan.video_path, 1.05)
    assert red[0] > 200 and red[2] < 50, f"SH-001 plays up to the cut, got {red}"
    assert blue[2] > 200 and blue[1] < 50, f"SH-002 starts at its source_in, past its green part, got {blue}"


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
