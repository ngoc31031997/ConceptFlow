"""FfmpegAnimaticBuilder: the filtergraphs it writes and a real build."""

from __future__ import annotations

import os
import shutil
import subprocess

import pytest

from adapters.assembly import ffmpeg_animatic
from adapters.assembly.ffmpeg_animatic import (
    FfmpegAnimaticBuilder,
    LineSpan,
    caption_filter,
    label_text,
    piece_filter,
    probe_duration,
    probe_size,
    timeline_pieces,
    voice_args,
)
from domain.animatic import AnimaticLine, AnimaticPlan, AnimaticShot, AnimaticTransition
from domain.errors import AssemblyEngineError

HAS_FFMPEG = shutil.which("ffmpeg") is not None and shutil.which("ffprobe") is not None
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"


def _plan(root: str, transitions=("fade", None), durations=(2.0, 3.0), lines=(), labels=True) -> AnimaticPlan:
    shots = []
    start = 0.0
    for i, (kind, d) in enumerate(zip(transitions, durations, strict=False)):
        t = None
        if kind == "cut":
            t = AnimaticTransition("cut", 0)
        elif kind is not None:
            t = AnimaticTransition(kind, 1.0)
        shots.append(AnimaticShot(f"SH-00{i + 1}", f"{root}/f{i}.png", start, d, t))
        start += d
    return AnimaticPlan(
        1,
        f"{root}/out/animatic-v1.mp4",
        f"{root}/out/voiceover-temp-v1.wav",
        240,
        10,
        tuple(shots),
        tuple(lines),
        labels,
    )


def test_a_fade_takes_half_its_length_from_each_shot_and_keeps_the_total():
    plan = _plan("/x", transitions=("fade", "cut", None), durations=(2.0, 3.0, 4.0))
    pieces = timeline_pieces(plan)
    # At 10 fps: the fade runs from 1.5 s to 2.5 s, centred on the boundary at 2 s.
    assert [(p.shot.shot_id, p.next_shot and p.next_shot.shot_id, p.frames) for p in pieces] == [
        ("SH-001", None, 15),
        ("SH-001", "SH-002", 10),
        ("SH-002", None, 25),
        ("SH-003", None, 40),
    ]
    assert "xfade=transition=fade:duration=1.000:offset=0" in piece_filter(plan, 426, pieces[1], FONT)


def test_pieces_cut_on_whole_frames_do_not_drift():
    count = 80
    plan = _plan("/x", transitions=("fade",) * (count - 1) + (None,), durations=(1.37,) * count)
    assert sum(p.frames for p in timeline_pieces(plan)) == round(plan.total_seconds * plan.fps)


def test_labels_show_shot_and_line_ids_only_when_asked():
    plan = _plan("/x")
    spans = [LineSpan("b1.1", 0.5, 2.25)]
    assert "drawtext=text='SH-001'" in piece_filter(plan, 426, timeline_pieces(plan)[0], FONT)
    captions = caption_filter(plan, spans, FONT)
    assert "drawtext=text='b1.1'" in captions and "enable='between(t,0.500,2.250)'" in captions
    unlabelled = _plan("/x", labels=False)
    assert "drawtext" not in piece_filter(unlabelled, 426, timeline_pieces(unlabelled)[0], FONT)
    assert caption_filter(unlabelled, spans, FONT) == "[0:v]null[video]"


def test_label_text_drops_filtergraph_syntax():
    assert label_text("SH-001") == "SH-001"
    assert label_text("b1.2':x=0,[v]") == "b1.2x0v"


def test_voice_track_places_each_line_at_its_start():
    plan = _plan("/x", lines=(AnimaticLine("b1.1", "/x/a.wav", 0.5), AnimaticLine("b1.2", "/x/b.wav", 2.25)))
    args = voice_args(plan, "/x/v.wav")
    graph = args[args.index("-filter_complex") + 1]
    assert "adelay=500:all=1" in graph and "adelay=2250:all=1" in graph
    assert "amix=inputs=3:duration=first:normalize=0[voice]" in graph
    assert args[args.index("-t") + 1] == "5.000"


def _frame(path: str, colour: str) -> None:
    subprocess.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-y",
            "-f",
            "lavfi",
            "-i",
            f"color=c={colour}:s=320x180",
            "-frames:v",
            "1",
            path,
        ],
        check=True,
    )


def _tone(path: str, seconds: float) -> None:
    subprocess.run(
        ["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", f"sine=frequency=440:duration={seconds}", path],
        check=True,
    )


@pytest.mark.skipif(
    not HAS_FFMPEG or not os.path.exists(FONT), reason="needs ffmpeg and the DejaVu font of the service image"
)
def test_builds_a_video_as_long_as_the_shots_with_the_voice(tmp_path):
    root = str(tmp_path)
    _frame(f"{root}/f0.png", "red")
    _frame(f"{root}/f1.png", "blue")
    _frame(f"{root}/f2.png", "green")
    _tone(f"{root}/a.wav", 1.0)
    plan = _plan(
        root,
        transitions=("fade", "cut", None),
        durations=(2.0, 1.5, 1.5),
        lines=(AnimaticLine("b1.1", f"{root}/a.wav", 0.5),),
    )

    duration = FfmpegAnimaticBuilder(timeout_seconds=120, font_file=FONT).build(plan)

    assert abs(duration - 5.0) < 0.15
    assert probe_size(plan.video_path) == (426, 240)
    assert abs(probe_duration(plan.voice_path) - 5.0) < 0.05
    assert sorted(os.listdir(f"{root}/out")) == ["animatic-v1.mp4", "voiceover-temp-v1.wav"]


@pytest.mark.skipif(not HAS_FFMPEG, reason="needs ffmpeg")
def test_a_failed_build_leaves_no_file(tmp_path, monkeypatch):
    root = str(tmp_path)
    _frame(f"{root}/f0.png", "red")
    _frame(f"{root}/f1.png", "blue")
    plan = _plan(root)
    monkeypatch.setattr(ffmpeg_animatic, "FFMPEG_BINARY", "ffmpeg-that-is-not-there")

    with pytest.raises(AssemblyEngineError):
        FfmpegAnimaticBuilder(timeout_seconds=30, font_file=FONT).build(plan)
    assert not os.path.exists(plan.video_path) and not os.path.exists(plan.voice_path)
