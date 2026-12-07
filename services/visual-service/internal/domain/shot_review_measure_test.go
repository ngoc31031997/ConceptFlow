package domain

import (
	"testing"
)

// measureScene is a 5 s shot at 1920×1080 60 fps with ACT-001 (0–2 s) moving
// ASSET-A and ACT-002 (2–3,5 s) fading out ASSET-B, which carries a label.
func measureScene() (ShotMeasureContext, ShotMeasure) {
	tracks := []DocumentTrack{
		{ActionID: "ACT-001", TargetAssetID: "ASSET-A", Type: "translate", StartTimeSeconds: 0, EndTimeSeconds: 2},
		{ActionID: "ACT-002", TargetAssetID: "ASSET-B", Type: "fade_out", StartTimeSeconds: 2, EndTimeSeconds: 3.5, Params: map[string]any{"to_opacity": 0.0}},
	}
	c := ShotMeasureContext{
		Shot: AnimationShot{ShotID: "SH-004", DurationSeconds: 5, Timeline: DocumentTimeline{Tracks: tracks}},
		Motion: MotionShot{ShotID: "SH-004", DurationSeconds: 5, Actions: []MotionAction{
			{ActionID: "ACT-001", StartTimeSeconds: 0, EndTimeSeconds: 2},
			{ActionID: "ACT-002", StartTimeSeconds: 2, EndTimeSeconds: 3.5},
		}},
		Labels:         []ShotLabel{{Text: "Chân trời sự kiện", Target: "ASSET-B"}},
		RenderSettings: RenderSettings{Width: 1920, Height: 1080, FPS: 60},
	}
	m := ShotMeasure{RenderVersion: 1, DurationSeconds: 5, FPS: 60, Width: 1920, Height: 1080, HasVideo: true,
		BlackSegments: []TimeSegment{}, FreezeSegments: []TimeSegment{}}
	return c, m
}

func findings(c ShotMeasureContext, m ShotMeasure) map[string]MeasureFinding {
	out := map[string]MeasureFinding{}
	for _, f := range MeasureFindings(c, m, DefaultMeasureThresholds()) {
		out[f.Rule] = f
	}
	return out
}

func TestMeasureFindingsCleanShot(t *testing.T) {
	c, m := measureScene()
	if got := MeasureFindings(c, m, DefaultMeasureThresholds()); len(got) != 0 {
		t.Errorf("a shot that matches its schedule raises nothing: %+v", got)
	}
}

func TestMeasureFindingsStreams(t *testing.T) {
	c, m := measureScene()
	m.HasVideo, m.Width, m.Height, m.FPS = false, 0, 0, 0
	got := findings(c, m)
	if f := got[RVMNoVideo]; f.Severity != ShotIssueCritical || f.Issue != "SH-004: file không có hình." || f.Action == "" {
		t.Errorf("no video: %+v", f)
	}
	if len(got) != 1 {
		t.Errorf("with no video only the stream rules apply: %+v", got)
	}
	c, m = measureScene()
	m.HasAudio = true
	if f := findings(c, m)[RVMAudio]; f.Severity != ShotIssueMinor || f.Issue != "SH-004: mp4 có tiếng, shot không được có tiếng." {
		t.Errorf("audio: %+v", f)
	}
}

func TestMeasureFindingsDurationAndFormat(t *testing.T) {
	c, m := measureScene()
	m.DurationSeconds = 5.016 // within one frame at 60 fps
	if _, ok := findings(c, m)[RVMDuration]; ok {
		t.Error("one frame off is fine")
	}
	m.DurationSeconds = 5.2
	if f := findings(c, m)[RVMDuration]; f.Severity != ShotIssueMajor || f.Issue != "SH-004: mp4 dài 5,2 s, lịch 5 s." {
		t.Errorf("duration: %+v", f)
	}
	c, m = measureScene()
	m.FPS = 60.0000001
	if _, ok := findings(c, m)[RVMFormat]; ok {
		t.Error("60/1 read back as a float is 60")
	}
	m.Width, m.Height = 1280, 720
	if f := findings(c, m)[RVMFormat]; f.Severity != ShotIssueMajor || f.Issue != "SH-004: mp4 1280×720 60 fps, cài đặt 1920×1080 60 fps." {
		t.Errorf("format: %+v", f)
	}
}

func TestMeasureFindingsBlackAndFreeze(t *testing.T) {
	c, m := measureScene()
	m.BlackSegments = []TimeSegment{{Start: 1, End: 1.05}}
	if _, ok := findings(c, m)[RVMBlack]; ok {
		t.Error("a black stretch shorter than 0,1 s is ignored")
	}
	m.BlackSegments = []TimeSegment{{Start: 0, End: 0.5}, {Start: 4, End: 4.2}}
	if f := findings(c, m)[RVMBlack]; f.Severity != ShotIssueMajor || f.Issue != "SH-004: khung đen 0–0,5 s; khung đen 4–4,2 s." {
		t.Errorf("black: %+v", f)
	}

	c, m = measureScene()
	m.FreezeSegments = []TimeSegment{{Start: 3.5, End: 5}}
	if _, ok := findings(c, m)[RVMFreeze]; ok {
		t.Error("still after every track ends is how the shot looks")
	}
	m.FreezeSegments = []TimeSegment{{Start: 1, End: 2.5}}
	if f := findings(c, m)[RVMFreeze]; f.Severity != ShotIssueMajor || f.Issue != "SH-004: hình đứng yên 1–2,5 s trong lúc ACT-001, ACT-002 phải chạy." {
		t.Errorf("freeze: %+v", f)
	}
	m.FreezeSegments = []TimeSegment{{Start: 1, End: 1.5}}
	if _, ok := findings(c, m)[RVMFreeze]; ok {
		t.Error("a still stretch shorter than 1 s is ignored")
	}
	c.Shot.IsStatic = true
	c.Shot.Timeline.Tracks = nil
	c.Motion.Actions = nil
	c.Labels = nil
	m.FreezeSegments = []TimeSegment{{Start: 0, End: 5}}
	if got := findings(c, m); len(got) != 0 {
		t.Errorf("a static shot still for the whole shot is fine: %+v", got)
	}
}

func TestMeasureFindingsActionTiming(t *testing.T) {
	c, m := measureScene()
	c.Shot.Timeline.Tracks[0].EndTimeSeconds = 4.2
	c.Motion.Actions[0].EndTimeSeconds = 3.5
	if f := findings(c, m)[RVMActionTiming]; f.Severity != ShotIssueMajor || f.Issue != "SH-004: ACT-001 kết thúc ở 4,2 s, lịch 3,5 s." {
		t.Errorf("timing: %+v", f)
	}
	c, m = measureScene()
	m.DurationSeconds = 3
	c.Motion.DurationSeconds = 3
	f := findings(c, m)[RVMActionTiming]
	if f.Issue != "SH-004: ACT-002 kết thúc ở 3,5 s, sau cuối file 3 s." {
		t.Errorf("a track past the end of the file: %+v", f)
	}
}

func TestMeasureFindingsTextTime(t *testing.T) {
	c, m := measureScene()
	c.Labels = []ShotLabel{{Text: "Hố đen", Target: "ASSET-A"}}
	m.DurationSeconds, c.Motion.DurationSeconds = 2, 2
	c.Shot.Timeline.Tracks = c.Shot.Timeline.Tracks[:1]
	if _, ok := findings(c, m)[RVMTextTime]; ok {
		t.Error("a short label shown 2 s is readable")
	}
	// Six words need 2 s; ASSET-B fades in at 1 s and is gone at 2,2 s: shown 1,2 s.
	c, m = measureScene()
	c.Labels = []ShotLabel{{Text: "ánh sáng không thoát ra được", Target: "ASSET-B"}}
	c.Shot.Timeline.Tracks = []DocumentTrack{
		{ActionID: "ACT-001", TargetAssetID: "ASSET-B", Type: "fade_in", StartTimeSeconds: 1, EndTimeSeconds: 1.5, Params: map[string]any{"from_opacity": 0.0, "to_opacity": 1.0}},
		{ActionID: "ACT-002", TargetAssetID: "ASSET-B", Type: "fade_out", StartTimeSeconds: 2, EndTimeSeconds: 2.2, Params: map[string]any{"to_opacity": 0.0}},
	}
	c.Motion.Actions = []MotionAction{{ActionID: "ACT-001", StartTimeSeconds: 1, EndTimeSeconds: 1.5}, {ActionID: "ACT-002", StartTimeSeconds: 2, EndTimeSeconds: 2.2}}
	if f := findings(c, m)[RVMTextTime]; f.Severity != ShotIssueMinor || f.Issue != "SH-004: nhãn “ánh sáng không thoát ra được” hiện 1,2 s, cần ít nhất 2 s để đọc." {
		t.Errorf("text time: %+v", f)
	}
}

func TestVisibleSeconds(t *testing.T) {
	fade := func(typ string, s, e float64, p map[string]any) DocumentTrack {
		return DocumentTrack{TargetAssetID: "A", Type: typ, StartTimeSeconds: s, EndTimeSeconds: e, Params: p}
	}
	for name, c := range map[string]struct {
		tracks []DocumentTrack
		want   float64
	}{
		"no fade shows the whole shot":       {nil, 5},
		"fade out to 0 hides after its end":  {[]DocumentTrack{fade("fade_out", 2, 3, map[string]any{"to_opacity": 0.0})}, 3},
		"fade out to 0,5 keeps it shown":     {[]DocumentTrack{fade("fade_out", 2, 3, map[string]any{"to_opacity": 0.5})}, 5},
		"fade in from 0 hides until it runs": {[]DocumentTrack{fade("fade_in", 1, 2, map[string]any{"from_opacity": 0.0})}, 4},
		"in, out, in again": {[]DocumentTrack{fade("fade_in", 0, 1, map[string]any{"from_opacity": 0.0}),
			fade("fade_out", 1, 2, map[string]any{"to_opacity": 0.0}), fade("fade_in", 4, 4.5, map[string]any{"from_opacity": 0.0})}, 3},
		"a fade running past the end is cut": {[]DocumentTrack{fade("fade_in", 4, 6, map[string]any{"from_opacity": 0.0})}, 1},
	} {
		if got := visibleSeconds(c.tracks, "A", 5); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := visibleSeconds([]DocumentTrack{{TargetAssetID: "A", Part: "arm", Type: "fade_out", EndTimeSeconds: 1}}, "A", 5); got != 5 {
		t.Errorf("a part's fade does not hide the asset: %v", got)
	}
}

// visibleSeconds is the total of the stretches an asset shows.
func visibleSeconds(tracks []DocumentTrack, assetID string, length float64) float64 {
	total := 0.0
	for _, s := range visibleSegments(tracks, assetID, length) {
		total += s.Length()
	}
	return total
}

func TestMeasureThresholdsValidate(t *testing.T) {
	if err := DefaultMeasureThresholds().Validate(); err != nil {
		t.Fatal(err)
	}
	th := DefaultMeasureThresholds()
	th.FreezeMinSeconds = 0
	if err := th.Validate(); err == nil {
		t.Error("a zero threshold is refused")
	}
}
