package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var animNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

// animFixture is one moving shot SH-001: the frame places AST-A (subject,
// lower_left, idle) and AST-B (main, center_right); AST-C is only referenced;
// AST-BG is the backdrop. ACT-001 moves AST-A, ACT-002 scales AST-B. Every
// pinned input is the latest and the shot has no timeline yet.
func animFixture() AnimationBuildInput {
	rs, _ := RenderSettingsFor("1080p60")
	sb := StoryboardDocument{Version: 3, SourceVersions: StoryboardSourceVersions{VisualConcept: 1, VisualPlan: 1, VisualSequence: 1},
		Assets: []DocumentAsset{
			{AssetID: "AST-A", Kind: AssetKindCharacter, Views: []string{"front", "side"}},
			{AssetID: "AST-B", Kind: AssetKindProp, Views: []string{"front"}},
			{AssetID: "AST-C", Kind: AssetKindProp, Views: []string{"front"}},
			{AssetID: "AST-BG", Kind: AssetKindBackdrop},
		},
		Shots: []DocumentShot{{ShotID: "SH-001",
			Composition: ShotComposition{Subject: "AST-A", SubjectPosition: "lower_left", MainObject: "AST-B", MainObjectPosition: "center_right", CameraView: CameraWide},
			AssetRefs:   []AssetRef{{AssetID: "AST-A", State: "idle"}, {AssetID: "AST-B"}, {AssetID: "AST-C"}, {AssetID: "AST-BG"}}}}}
	prod := AssetProduction{Version: 1, Assets: []ProductionAsset{
		{AssetID: "AST-A", Version: 1, States: []string{"idle", "scale_up"}},
		{AssetID: "AST-B", Version: 1}, {AssetID: "AST-C", Version: 1}, {AssetID: "AST-BG", Version: 1}}}
	motion := MotionSpec{Version: 2, Shots: []MotionShot{{ShotID: "SH-001", DurationSeconds: 5, Actions: []MotionAction{
		{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "translate", StartTimeSeconds: 0, EndTimeSeconds: 3, Easing: "linear"},
		{ActionID: "ACT-002", TargetAssetID: "AST-B", Type: "scale", StartTimeSeconds: 0, EndTimeSeconds: 5, Easing: "ease-in-out"},
	}}}}
	return AnimationBuildInput{ProjectID: "p1", Version: 1,
		Sources:        AnimationSources{AssetProduction: prod, Motion: motion, Storyboard: sb},
		Pinned:         AnimationSourceVersions{AssetProduction: 1, MotionSpec: 2, Storyboard: 3, AssetManifest: 1, KitHash: "k1", RenderSettings: "1080p60"},
		Latest:         AnimationLatest{AssetProduction: 1, MotionSpec: 2, KitHash: "k1", RenderQuality: "1080p60", OutputMode: VideoOutputLong},
		RenderSettings: rs, Rows: map[string]ShotProduction{"SH-001": NewShotProduction("SH-001", 0)},
		Builds: map[int]AnimationBuild{}, Now: animNow, BuildTimeout: AnimationBuildTimeout}
}

// withParams gives every action of SH-001 valid parameters.
func withParams(in AnimationBuildInput) AnimationBuildInput {
	row := in.Rows["SH-001"]
	row.Timeline.Tracks = []TimelineTrack{
		{ActionID: "ACT-001", Params: map[string]any{"to_position": "center"}},
		{ActionID: "ACT-002", Params: map[string]any{"to_scale": 1.3}},
	}
	in.Rows["SH-001"] = row
	return in
}

// written marks SH-001's timeline as written against its current input.
func written(in AnimationBuildInput) AnimationBuildInput {
	row := in.Rows["SH-001"]
	row.InputHash = BuildAnimationProduction(in).InputHashes["SH-001"]
	in.Rows["SH-001"] = row
	return in
}

// rendered gives SH-001 a ready render v2 of what it is now, lasting seconds.
func rendered(in AnimationBuildInput, seconds float64) AnimationBuildInput {
	in = written(in)
	row := in.Rows["SH-001"]
	n := 7
	row.BuildNo, row.RenderStatus = &n, BuildReady
	row.RenderHash = BuildAnimationProduction(in).RenderHashes["SH-001"]
	row.ShotVersion, row.RenderPath, row.PreviewPath = 2, "animation/v1/shots/SH-001_v2.mp4", "animation/v1/shots/SH-001_v2.png"
	row.SourceProject, row.RenderedDurationSeconds = "animation/v1/shots/SH-001_v2.json", seconds
	row.UsedAssets = []UsedAsset{{AssetID: "AST-A", Version: 1}, {AssetID: "AST-B", Version: 1}}
	in.Rows["SH-001"] = row
	in.Builds[n] = AnimationBuild{BuildNo: n, Version: 1, ShotID: "SH-001", ShotVersion: 2, Status: BuildReady, RequestedAt: animNow.Add(-time.Minute)}
	return in
}

func checksOf(in AnimationBuildInput, code string) []AnimationCheck {
	out := []AnimationCheck{}
	for _, c := range BuildAnimationProduction(in).Checks {
		if c.Code == code {
			out = append(out, c)
		}
	}
	return out
}

func wantOne(t *testing.T, got []AnimationCheck, level, contains string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("want one item, got %+v", got)
	}
	if got[0].Level != level || !strings.Contains(got[0].Text, contains) {
		t.Errorf("want %s containing %q, got %+v", level, contains, got[0])
	}
}

func wantNone(t *testing.T, got []AnimationCheck) {
	t.Helper()
	if len(got) != 0 {
		t.Errorf("want no item, got %+v", got)
	}
}

func TestAnimationInputStale(t *testing.T) {
	in := animFixture()
	in.Latest.AssetProduction = 2
	wantOne(t, checksOf(in, ANInputStale), AnimationLevelError, "asset-production.json đã có v2, bước này đang dùng v1")

	in = animFixture()
	in.Latest.KitHash = "k2"
	wantOne(t, checksOf(in, ANInputStale), AnimationLevelError, "Kit tham chiếu đã đổi")

	in = animFixture()
	in.Latest.RenderQuality = "720p30"
	wantOne(t, checksOf(in, ANInputStale), AnimationLevelError, "Cài đặt render đã đổi (1080p60 → 720p30)")

	wantNone(t, checksOf(animFixture(), ANInputStale))
}

func TestAnimationChain(t *testing.T) {
	in := animFixture()
	in.Latest.MotionSpec = 3
	wantOne(t, checksOf(in, ANChain), AnimationLevelError, "motion-spec.json đã có v3, asset-production v1 chốt theo v2")
	wantNone(t, checksOf(animFixture(), ANChain))
}

func TestAnimationAspect(t *testing.T) {
	in := animFixture()
	in.Latest.OutputMode = "short"
	wantOne(t, checksOf(in, ANAspect), AnimationLevelError, "video dọc")
	wantNone(t, checksOf(animFixture(), ANAspect))
}

func TestAnimationParams(t *testing.T) {
	in := animFixture()
	row := in.Rows["SH-001"]
	row.Timeline.Tracks = []TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "center"}}}
	in.Rows["SH-001"] = row
	got := checksOf(in, ANParams)
	wantOne(t, got, AnimationLevelError, "SH-001 · ACT-002 (scale) chưa có tham số")
	if got[0].ActionID != "ACT-002" {
		t.Errorf("the item names the action, got %+v", got[0])
	}

	static := animFixture()
	static.Sources.Motion.Shots[0].IsStatic, static.Sources.Motion.Shots[0].Actions = true, nil
	wantNone(t, checksOf(static, ANParams))
}

func TestAnimationTimelineStaleNamesTheChangedPart(t *testing.T) {
	base := written(withParams(animFixture()))
	wantNone(t, checksOf(base, ANTimelineStale))

	in := written(withParams(animFixture()))
	in.Sources.Motion.Shots[0].Actions[0].EndTimeSeconds = 4
	wantOne(t, checksOf(in, ANTimelineStale), AnimationLevelError, "timeline viết khi action ở bước 13 khác bây giờ")

	in = written(withParams(animFixture()))
	in.Sources.Storyboard.Shots[0].Composition.SubjectPosition = "lower_center"
	wantOne(t, checksOf(in, ANTimelineStale), AnimationLevelError, "khung ở bước 11")

	in = written(withParams(animFixture()))
	in.Sources.AssetProduction.Assets[0].Version = 2
	wantOne(t, checksOf(in, ANTimelineStale), AnimationLevelError, "tài nguyên ở bước 15")

	in = written(withParams(animFixture()))
	in.Sources.Motion.Shots[0].Actions[0].Description = "đi chậm hơn"
	wantNone(t, checksOf(in, ANTimelineStale))

	// Confirming takes the current input hash.
	in = written(withParams(animFixture()))
	in.Sources.Motion.Shots[0].Actions[0].EndTimeSeconds = 4
	wantNone(t, checksOf(written(in), ANTimelineStale))
}

func TestAnimationUnsupported(t *testing.T) {
	in := animFixture()
	in.Sources.Motion.Shots[0].Actions[0].TargetAssetID = "AST-BG"
	wantOne(t, checksOf(in, ANUnsupported), AnimationLevelError, "hành động trên nền AST-BG")

	in = animFixture()
	in.Sources.Motion.Shots[0].Actions[0] = MotionAction{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: MotionActionStateChange,
		Part: "arm", ToState: "scale_up", StartTimeSeconds: 0, EndTimeSeconds: 1, Easing: "linear"}
	wantOne(t, checksOf(in, ANUnsupported), AnimationLevelError, "đổi trạng thái riêng một bộ phận (“arm”)")

	in = animFixture()
	in.Sources.Motion.Shots[0].Actions[0].Part = "arm"
	wantNone(t, checksOf(in, ANUnsupported))

	in = animFixture()
	in.Sources.Storyboard.Assets[0].Type = AssetTypeHuman
	in.Sources.Motion.Shots[0].Actions[0].Part = "head"
	wantOne(t, checksOf(in, ANUnsupported), AnimationLevelError, "chưa cử động riêng bộ phận cơ thể “head” của hình người AST-A")

	in = animFixture()
	in.Sources.Storyboard.Assets[0].Type = AssetTypeHuman
	wantNone(t, checksOf(in, ANUnsupported))
}

func TestAnimationPlacementAndExtraPlacement(t *testing.T) {
	in := animFixture()
	in.Sources.Motion.Shots[0].Actions[1].TargetAssetID = "AST-C"
	wantOne(t, checksOf(in, ANPlacement), AnimationLevelError, "ACT-002 dùng AST-C, khung storyboard không đặt tài sản này")
	wantNone(t, checksOf(in, ANExtraPlacement))

	row := in.Rows["SH-001"]
	row.Timeline.ExtraPlacements = []ExtraPlacement{{AssetID: "AST-C", Position: "upper_right"}}
	in.Rows["SH-001"] = row
	wantNone(t, checksOf(in, ANPlacement))
	wantOne(t, checksOf(in, ANExtraPlacement), AnimationLevelWarn, "AST-C không có trong khung storyboard; timeline đặt nó ở “upper_right”")
}

func TestAnimationPositionTaken(t *testing.T) {
	in := animFixture()
	row := in.Rows["SH-001"]
	row.Timeline.ExtraPlacements = []ExtraPlacement{{AssetID: "AST-C", Position: "lower_left"}}
	in.Rows["SH-001"] = row
	wantOne(t, checksOf(in, ANPositionTaken), AnimationLevelError, "AST-C đặt ở “lower_left”, vị trí này đã có AST-A")

	in = animFixture()
	row = in.Rows["SH-001"]
	row.Timeline.ExtraPlacements = []ExtraPlacement{{AssetID: "AST-Z", Position: "upper_left"}}
	in.Rows["SH-001"] = row
	wantOne(t, checksOf(in, ANPositionTaken), AnimationLevelError, "AST-Z không có trong shot ở storyboard v3")
}

func TestAnimationOverlap(t *testing.T) {
	set := func(b MotionAction) AnimationBuildInput {
		in := animFixture()
		a := MotionAction{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "translate", StartTimeSeconds: 0, EndTimeSeconds: 3, Easing: "linear"}
		in.Sources.Motion.Shots[0].Actions = []MotionAction{a, b}
		return in
	}
	wantOne(t, checksOf(set(MotionAction{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: "translate", StartTimeSeconds: 2, EndTimeSeconds: 4}), ANOverlap),
		AnimationLevelError, "ACT-001 và ACT-002 cùng đổi vị trí của AST-A trong 2–3 s")
	wantNone(t, checksOf(set(MotionAction{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: "rotate", StartTimeSeconds: 2, EndTimeSeconds: 4}), ANOverlap))
	wantNone(t, checksOf(set(MotionAction{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: "translate", StartTimeSeconds: 3, EndTimeSeconds: 4}), ANOverlap))

	in := animFixture()
	in.Sources.Motion.Shots[0].Actions = []MotionAction{
		{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "rotate", Part: "arm", StartTimeSeconds: 0, EndTimeSeconds: 3},
		{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: "rotate", Part: "leg", StartTimeSeconds: 0, EndTimeSeconds: 3},
	}
	wantNone(t, checksOf(in, ANOverlap))
	in.Sources.Motion.Shots[0].Actions[1].Part = "arm"
	wantOne(t, checksOf(in, ANOverlap), AnimationLevelError, "góc xoay của AST-A / “arm” trong 0–3 s")
}

func TestAnimationNotRendered(t *testing.T) {
	wantOne(t, checksOf(written(withParams(animFixture())), ANNotRendered), AnimationLevelError, "SH-001 chưa render.")

	in := rendered(withParams(animFixture()), 5)
	wantNone(t, checksOf(in, ANNotRendered))

	row := in.Rows["SH-001"]
	row.Timeline.Tracks[1].Params = map[string]any{"to_scale": 2.0}
	in.Rows["SH-001"] = row
	wantOne(t, checksOf(in, ANNotRendered), AnimationLevelError, "bản render v2 cũ hơn timeline hoặc cài đặt hiện tại")
}

func TestAnimationRenderFailed(t *testing.T) {
	in := rendered(withParams(animFixture()), 5)
	row := in.Rows["SH-001"]
	n := 8
	row.BuildNo, row.RenderStatus, row.RenderError = &n, BuildFailed, "asset_file_missing: AST-B"
	in.Rows["SH-001"] = row
	in.Builds[n] = AnimationBuild{BuildNo: n, ShotVersion: 3, Status: BuildFailed, RequestedAt: animNow}
	wantOne(t, checksOf(in, ANRenderFailed), AnimationLevelError, "SH-001 · render v3 lỗi: asset_file_missing: AST-B.")

	// A ready render after a failed one clears it.
	wantNone(t, checksOf(rendered(withParams(animFixture()), 5), ANRenderFailed))

	// A render waiting in rendering's queue for hours has not failed.
	queued := rendered(withParams(animFixture()), 5)
	row = queued.Rows["SH-001"]
	row.BuildNo, row.RenderStatus = &n, BuildPending
	queued.Rows["SH-001"] = row
	queued.Builds[n] = AnimationBuild{BuildNo: n, ShotVersion: 3, Status: BuildPending, RequestedAt: animNow.Add(-5 * time.Hour)}
	wantNone(t, checksOf(queued, ANRenderFailed))

	// A running render times out counted from its start, not from its request.
	started := animNow.Add(-36 * time.Minute)
	timedOut := rendered(withParams(animFixture()), 5)
	row = timedOut.Rows["SH-001"]
	row.BuildNo, row.RenderStatus = &n, BuildRunning
	timedOut.Rows["SH-001"] = row
	timedOut.Builds[n] = AnimationBuild{BuildNo: n, ShotVersion: 3, Status: BuildRunning, RequestedAt: animNow.Add(-5 * time.Hour), StartedAt: &started}
	wantOne(t, checksOf(timedOut, ANRenderFailed), AnimationLevelError, "đang dựng quá 35 phút mà rendering không báo kết quả")

	recent := animNow.Add(-10 * time.Minute)
	running := rendered(withParams(animFixture()), 5)
	row = running.Rows["SH-001"]
	row.BuildNo, row.RenderStatus = &n, BuildRunning
	running.Rows["SH-001"] = row
	running.Builds[n] = AnimationBuild{BuildNo: n, ShotVersion: 3, Status: BuildRunning, RequestedAt: animNow.Add(-5 * time.Hour), StartedAt: &recent}
	wantNone(t, checksOf(running, ANRenderFailed))
}

func TestAnimationRenderDuration(t *testing.T) {
	wantOne(t, checksOf(rendered(withParams(animFixture()), 5.02), ANRenderDuration), AnimationLevelError, "mp4 dài 5,02 s, motion-spec 5 s")
	wantNone(t, checksOf(rendered(withParams(animFixture()), 5.01), ANRenderDuration))
}

func TestAnimationOutOfFrame(t *testing.T) {
	in := animFixture()
	row := in.Rows["SH-001"]
	row.Timeline.Tracks = []TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"by": map[string]any{"dx": 1200.0, "dy": 0.0}}}}
	in.Rows["SH-001"] = row
	// AST-A starts at lower_left: (213,33; 600); +1200 → x 1413,33.
	wantOne(t, checksOf(in, ANOutOfFrame), AnimationLevelWarn, "tâm AST-A kết thúc ngoài khung (1413,33, 600)")

	row.Timeline.Tracks = []TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "off_right"}}}
	in.Rows["SH-001"] = row
	wantNone(t, checksOf(in, ANOutOfFrame))
}

func TestAnimationStateSame(t *testing.T) {
	in := animFixture()
	in.Sources.Motion.Shots[0].Actions[1] = MotionAction{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: MotionActionStateChange,
		ToState: "idle", StartTimeSeconds: 3, EndTimeSeconds: 4, Easing: "linear"}
	wantOne(t, checksOf(in, ANStateSame), AnimationLevelWarn, "ACT-002 đổi AST-A sang “idle”, nhưng nó đang ở trạng thái này")
	in.Sources.Motion.Shots[0].Actions[1].ToState = "scale_up"
	wantNone(t, checksOf(in, ANStateSame))
}

func shotStatusOf(in AnimationBuildInput) string {
	return BuildAnimationProduction(in).Doc.Shots[0].Status
}

func TestAnimationShotStatusRule(t *testing.T) {
	if got := shotStatusOf(animFixture()); got != ShotNotStarted {
		t.Errorf("no parameters: want not_started, got %s", got)
	}
	if got := shotStatusOf(written(withParams(animFixture()))); got != ShotTimelineReady {
		t.Errorf("every action has parameters: want timeline_ready, got %s", got)
	}
	ready := rendered(withParams(animFixture()), 5)
	if got := shotStatusOf(ready); got != ShotReadyForReview {
		t.Errorf("current ready render: want ready_for_review, got %s", got)
	}
	running := rendered(withParams(animFixture()), 5)
	row := running.Rows["SH-001"]
	n := 9
	row.BuildNo, row.RenderStatus = &n, BuildRunning
	running.Rows["SH-001"] = row
	running.Builds[n] = AnimationBuild{BuildNo: n, Status: BuildRunning, RequestedAt: animNow.Add(-time.Minute)}
	if got := shotStatusOf(running); got != ShotRendering {
		t.Errorf("render running: want rendering, got %s", got)
	}
	broken := written(withParams(animFixture()))
	broken.Sources.Motion.Shots[0].Actions[0].EndTimeSeconds = 4
	if got := shotStatusOf(broken); got != ShotNeedsFix {
		t.Errorf("check error: want needs_fix, got %s", got)
	}
	// Rendering wins over a check error.
	running.Sources.Motion.Shots[0].Actions[0].EndTimeSeconds = 4
	if got := shotStatusOf(running); got != ShotRendering {
		t.Errorf("rendering comes first: got %s", got)
	}
}

func TestAnimationDocumentShot(t *testing.T) {
	doc := BuildAnimationProduction(written(withParams(animFixture()))).Doc
	if doc.DocumentID != "animation-production-v1" || doc.Status != AnimationInProgress || doc.RenderSettings.Width != 1920 {
		t.Fatalf("head: %+v", doc)
	}
	s := doc.Shots[0]
	if strings.Join(s.AssetIDs, ",") != "AST-BG,AST-A,AST-B" || s.RenderPath != "" || s.Version != 0 {
		t.Errorf("before render: asset ids %v, render %q v%d", s.AssetIDs, s.RenderPath, s.Version)
	}
	if len(s.Timeline.Tracks) != 2 || s.Timeline.Tracks[0].Type != "translate" || s.Timeline.Tracks[0].Params["to_position"] != "center" {
		t.Errorf("tracks copy the action and its parameters: %+v", s.Timeline.Tracks)
	}
	s = BuildAnimationProduction(rendered(withParams(animFixture()), 5)).Doc.Shots[0]
	if strings.Join(s.AssetIDs, ",") != "AST-A,AST-B" || s.RenderPath != "animation/v1/shots/SH-001_v2.mp4" || s.Version != 2 {
		t.Errorf("after render the render's assets and file: %+v", s)
	}
	rows := ShotStatusCSVRows(BuildAnimationProduction(rendered(withParams(animFixture()), 5)).Doc)
	if strings.Join(rows[0], "|") != "SH-001|AST-A;AST-B|animation/v1/shots/SH-001_v2.mp4|ready_for_review|" {
		t.Errorf("csv row: %v", rows[0])
	}
}

func TestAnimationLockBlockers(t *testing.T) {
	in := rendered(withParams(animFixture()), 5)
	built := BuildAnimationProduction(in)
	blockers, nothingOnly := AnimationLockBlockers(AnimationLockState{Draft: &built.Doc, Checks: built.Checks})
	if len(blockers) != 0 || nothingOnly {
		t.Fatalf("a clean draft locks: %v", blockers)
	}
	locked := LockAnimationProduction(built.Doc, built.Checks, animNow)
	if locked.Status != AnimationLocked || locked.LockedAt == nil || locked.Review.ApprovedAt == nil {
		t.Fatalf("lock: %+v", locked)
	}
	blockers, nothingOnly = AnimationLockBlockers(AnimationLockState{Draft: &built.Doc, Checks: built.Checks, Previous: &locked})
	if !nothingOnly || len(blockers) != 1 {
		t.Errorf("same as v1: want only nothing_changed, got %v", blockers)
	}

	row := in.Rows["SH-001"]
	n := 9
	row.BuildNo, row.RenderStatus = &n, BuildRunning
	in.Rows["SH-001"] = row
	in.Builds[n] = AnimationBuild{BuildNo: n, Status: BuildRunning, RequestedAt: animNow}
	built = BuildAnimationProduction(in)
	blockers, _ = AnimationLockBlockers(AnimationLockState{Draft: &built.Doc, Checks: built.Checks})
	if !strings.Contains(strings.Join(blockers, " "), "Còn 1 shot đang render.") {
		t.Errorf("a running render blocks: %v", blockers)
	}
	if b, _ := AnimationLockBlockers(AnimationLockState{}); len(b) != 1 {
		t.Errorf("no draft: %v", b)
	}
}

func TestAnimationLockCommentsAreTheWarnings(t *testing.T) {
	in := rendered(withParams(animFixture()), 5)
	in.Sources.Motion.Shots[0].Actions = append(in.Sources.Motion.Shots[0].Actions, MotionAction{ActionID: "ACT-003", TargetAssetID: "AST-A",
		Type: MotionActionStateChange, ToState: "idle", StartTimeSeconds: 4, EndTimeSeconds: 5})
	built := BuildAnimationProduction(in)
	locked := LockAnimationProduction(built.Doc, built.Checks, animNow)
	if len(locked.Review.Comments) != 1 || locked.Review.Comments[0].Code != ANStateSame {
		t.Errorf("comments: %+v", locked.Review.Comments)
	}
}

func TestValidateTrackParams(t *testing.T) {
	ok := []struct {
		typ, part string
		params    map[string]any
	}{
		{"translate", "", map[string]any{"to_position": "center", "arc": 0.2}},
		{"translate", "", map[string]any{"by": map[string]any{"dx": -1280.0, "dy": 720.0}}},
		{"translate", "arm", map[string]any{"by": map[string]any{"dx": 0.5, "dy": -1.0}}},
		{"scale", "", map[string]any{"to_scale": 8.0, "origin": "bottom"}},
		{"scale", "arm", map[string]any{"to_scale": 0.1}},
		{"rotate", "", map[string]any{"to_degrees": -720.0}},
		{"fade_in", "", map[string]any{"from_opacity": 0.0, "to_opacity": 1.0}},
		{"fade_out", "arm", map[string]any{"to_opacity": 0.0}},
		{"deform", "", map[string]any{"mode": "skew_x", "amount": -0.5, "hold": true}},
		{MotionActionStateChange, "", map[string]any{"transition": "crossfade"}},
	}
	for _, c := range ok {
		if err := ValidateTrackParams("t", c.typ, c.part, c.params); err != nil {
			t.Errorf("%s/%q %v: %v", c.typ, c.part, c.params, err)
		}
	}
	bad := []struct {
		typ, part string
		params    map[string]any
		why       string
	}{
		{"translate", "", map[string]any{"to_position": "center", "by": map[string]any{"dx": 1.0, "dy": 1.0}}, "đúng một"},
		{"translate", "", map[string]any{"to_position": "nowhere"}, "to_position"},
		{"translate", "", map[string]any{"by": map[string]any{"dx": 1281.0, "dy": 0.0}}, "ngoài khoảng"},
		{"translate", "", map[string]any{"to_position": "center", "arc": 0.6}, "arc"},
		{"translate", "arm", map[string]any{"to_position": "center"}, "khoá lạ"},
		{"scale", "", map[string]any{"to_scale": 0.01}, "to_scale"},
		{"scale", "arm", map[string]any{"to_scale": 1.0, "origin": "top"}, "khoá lạ"},
		{"rotate", "", map[string]any{"to_degrees": "90"}, "phải là số"},
		{"fade_in", "", map[string]any{"from_opacity": 1.0, "to_opacity": 0.5}, "nhỏ hơn"},
		{"fade_out", "", map[string]any{}, "thiếu to_opacity"},
		{"deform", "", map[string]any{"mode": "skew_x", "amount": 0.0, "hold": false}, "khác 0"},
		{"deform", "", map[string]any{"mode": "skew_x", "amount": 0.2}, "thiếu hold"},
		{MotionActionStateChange, "", map[string]any{"transition": "cut", "code": "<svg/>"}, "khoá lạ"},
		{"translate", "", nil, "thiếu params"},
	}
	for _, c := range bad {
		err := ValidateTrackParams("t", c.typ, c.part, c.params)
		if !errors.Is(err, ErrInvalidEdit) || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s/%q %v: want ErrInvalidEdit with %q, got %v", c.typ, c.part, c.params, c.why, err)
		}
	}
}

func TestValidateTimeline(t *testing.T) {
	sh := animFixture().Sources.Motion.Shots[0]
	views := map[string][]string{"AST-C": {"front"}}
	states := map[string][]string{"AST-C": {"on"}}
	good := ShotTimeline{Tracks: []TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "center"}}},
		ExtraPlacements: []ExtraPlacement{{AssetID: "AST-C", Position: "upper_right", Angle: "front", State: "on"}}}
	if err := ValidateTimeline(sh, good, views, states); err != nil {
		t.Fatal(err)
	}
	for _, tl := range []ShotTimeline{
		{Tracks: []TimelineTrack{{ActionID: "ACT-404", Params: map[string]any{}}}},
		{Tracks: []TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "center"}}, {ActionID: "ACT-001", Params: map[string]any{"to_position": "center"}}}},
		{ExtraPlacements: []ExtraPlacement{{AssetID: "AST-C", Position: "off_left"}}},
		{ExtraPlacements: []ExtraPlacement{{AssetID: "AST-C", Position: "center", Angle: "back"}}},
		{ExtraPlacements: []ExtraPlacement{{AssetID: "AST-C", Position: "center", State: "off"}}},
	} {
		if err := ValidateTimeline(sh, tl, views, states); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%+v: want ErrInvalidEdit, got %v", tl, err)
		}
	}
}

func TestRenderSettingsFor(t *testing.T) {
	cases := map[string][3]int{"480p15": {854, 480, 15}, "720p30": {1280, 720, 30}, "1080p60": {1920, 1080, 60}, "4k60": {3840, 2160, 60}}
	for q, want := range cases {
		rs, err := RenderSettingsFor(q)
		if err != nil || rs.Width != want[0] || rs.Height != want[1] || rs.FPS != want[2] || rs.Container != "mp4" || rs.Codec != "h264" || rs.Quality != q {
			t.Errorf("%s: %+v %v", q, rs, err)
		}
	}
	if _, err := RenderSettingsFor("8k120"); !errors.Is(err, ErrRenderSettingsUnknown) {
		t.Errorf("unknown quality: %v", err)
	}
}

func TestAnimationBuildResultValidate(t *testing.T) {
	ready := AnimationBuildResult{Status: BuildReady, VideoPath: "/shared/p1/animation/v1/shots/SH-001_v2.mp4",
		PosterPath: "/shared/p1/animation/v1/shots/SH-001_v2.png", SourcePath: "/shared/p1/animation/v1/shots/SH-001_v2.json", DurationSeconds: 5}
	if err := ready.Validate("p1"); err != nil {
		t.Fatal(err)
	}
	noLength := ready
	noLength.DurationSeconds = 0
	outside := ready
	outside.VideoPath = "/shared/p2/animation/x.mp4"
	escape := ready
	escape.PosterPath = "/shared/p1/animation/../storyboard/x.png"
	for _, r := range []AnimationBuildResult{noLength, outside, escape, {Status: "done"}} {
		if err := r.Validate("p1"); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%+v: want ErrInvalidEdit, got %v", r, err)
		}
	}
	if err := (AnimationBuildResult{Status: BuildFailed, Error: "x"}).Validate("p1"); err != nil {
		t.Errorf("failed result: %v", err)
	}
}

// inputHashShot is a moving shot with two actions and no parameters.
func inputHashShot() MotionShot {
	return MotionShot{ShotID: "SH-001", DurationSeconds: 4, Actions: []MotionAction{
		{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "move", Description: "đi sang phải", StartTimeSeconds: 0, EndTimeSeconds: 2, Easing: "ease_in_out"},
		{ActionID: "ACT-002", TargetAssetID: "AST-B", Type: "state_change", StartTimeSeconds: 2, EndTimeSeconds: 3, Easing: "linear", ToState: "open"},
	}}
}

func inputHashOf(sh MotionShot) string {
	layout := ShotLayout{BackgroundAssetID: "AST-BG", CameraView: "wide",
		Placements: []ShotPlacement{{AssetID: "AST-A", Role: "subject", Position: "center", Angle: "front"}}}
	return ShotInputHash(sh, layout, StoryboardSourceVersions{Script: 1, VisualConcept: 2, VisualPlan: 3, VisualSequence: 4},
		[]string{"AST-B", "AST-A", "AST-BG"}, map[string]int{"AST-A": 2, "AST-B": 1, "AST-BG": 3})
}

// shotWithoutParamsHash is the input hash of inputHashShot as stored rows
// already carry it; a shot without parameters must keep hashing to it.
const shotWithoutParamsHash = "0b1177eedecbd3af.73d3eef28526495e.161b13657ba6414a"

func TestShotInputHashOfAShotWithoutParametersIsUnchanged(t *testing.T) {
	if got := inputHashOf(inputHashShot()); got != shotWithoutParamsHash {
		t.Fatalf("hash of a shot without parameters = %s, want the stored %s", got, shotWithoutParamsHash)
	}
	sh := inputHashShot()
	sh.Actions[0].Params, sh.Actions[1].Params, sh.ExtraPlacements = map[string]any{}, map[string]any{}, []ExtraPlacement{}
	if got := inputHashOf(sh); got != shotWithoutParamsHash {
		t.Fatalf("empty params and extra placements changed the hash: %s, want %s", got, shotWithoutParamsHash)
	}
}

func TestShotInputHashNamesParameterChangesAsActionChanges(t *testing.T) {
	base := strings.Split(shotWithoutParamsHash, ".")
	withParams := inputHashShot()
	withParams.Actions[0].Params = map[string]any{"by": map[string]any{"x": 0.2, "y": 0.0}}
	withPlacement := inputHashShot()
	withPlacement.ExtraPlacements = []ExtraPlacement{{AssetID: "AST-B", Position: "upper_right"}}
	for name, sh := range map[string]MotionShot{"params": withParams, "extra placements": withPlacement} {
		got := strings.Split(inputHashOf(sh), ".")
		if got[0] == base[0] || got[1] != base[1] || got[2] != base[2] {
			t.Errorf("%s: hash parts %v, want only the action part to differ from %v", name, got, base)
		}
	}
	if a, b := inputHashOf(withParams), inputHashOf(withPlacement); a == b {
		t.Errorf("params and extra placements hash the same: %s", a)
	}
}
