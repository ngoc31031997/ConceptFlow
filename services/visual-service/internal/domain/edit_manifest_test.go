package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const editProject = "p1"

var editNow = time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC)

// editMotion is a two-shot motion-spec: SH-001 5 s reading b1.1 at 0,5 s with
// a 0,5 s fade into SH-002, SH-002 7 s reading b1.2.
func editMotion() MotionSpec {
	return MotionSpec{Version: 2, SourceVersions: MotionSourceVersions{Script: 4}, Shots: []MotionShot{
		{ShotID: "SH-001", DurationSeconds: 5, ScriptRefs: []string{"b1.1"}, NarrationSync: []SyncMark{{ScriptRef: "b1.1", SyncPointSeconds: 0.5}},
			TransitionOut: &ShotTransition{Type: "fade", TargetShotID: "SH-002", DurationSeconds: 0.5}},
		{ShotID: "SH-002", DurationSeconds: 7, ScriptRefs: []string{"b1.2"}},
	}}
}

func editAnimation() AnimationProduction {
	return AnimationProduction{Version: 1, RenderSettings: RenderSettings{Quality: "1080p60", Width: 1920, Height: 1080, FPS: 60, Container: "mp4", Codec: "h264"},
		Shots: []AnimationShot{
			{ShotID: "SH-002", Version: 1, RenderPath: "animation/v1/shots/SH-002_v1.mp4"},
			{ShotID: "SH-001", Version: 2, RenderPath: "animation/v1/shots/SH-001_v2.mp4"},
		}}
}

func editVoice() VoiceReport {
	return VoiceReport{VoiceID: "vi-VN-HoaiMyNeural", Lines: []VoiceLineState{
		{LineID: "b1.1", State: VoiceReady, AudioPath: "audio/b1-1_aa.wav", DurationSeconds: 3.2},
		{LineID: "b1.2", State: VoiceReady, AudioPath: "audio/b1-2_bb.wav", DurationSeconds: 2},
	}}
}

// passingEditInput is a draft every check passes: both shots approved, the
// voice ready, build 3 ready from the timeline now and approved.
func passingEditInput(t *testing.T) EditCheckInput {
	t.Helper()
	rows, err := BuildEditTimeline(editAnimation(), editMotion(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	in := EditCheckInput{ProjectID: editProject, Version: 1,
		Refs:  EditSourceVersions{ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4, RenderSettings: "1080p60"},
		Chain: EditChain{LatestShotReview: 1, LatestAnimation: 1, LatestMotion: 2, LatestScript: 4},
		Rows:  rows, Approved: map[string]bool{"SH-001": true, "SH-002": true}, Motion: editMotion(),
		LineIDs: EditLineIDs(rows, editMotion()), Voice: editVoice(), RenderSettings: editAnimation().RenderSettings,
		Now: editNow, Timeout: EditBuildTimeout}
	in.Lines = PlaceEditNarration(editProject, rows, editMotion(), in.Voice)
	in.Builds = []EditBuild{readyBuild(in, 3, 12)}
	in.Approval = &EditApproval{ApprovedBy: EditApprover, ApprovedAt: editNow, BuildNo: 3}
	return in
}

// readyBuild is build n made from in's timeline now, lasting seconds.
func readyBuild(in EditCheckInput, n int, seconds float64) EditBuild {
	st := in.BuildState()
	finished := editNow.Add(-time.Minute)
	return EditBuild{BuildNo: n, Version: in.Version, Status: BuildReady,
		Plan:         BuildPictureLockPlan(in.ProjectID, in.Version, n, in.Rows, in.RenderSettings, in.Lines),
		TimelineHash: st.TimelineHash, NarrationHash: st.NarrationHash, DurationSeconds: seconds,
		PictureLockPath: "edit/v1/b3/picture-lock-v1.mp4", VoiceoverPath: "edit/v1/b3/voiceover-v1.wav", EditProjectPath: "edit/v1/b3/edit-project/",
		RequestedAt: editNow.Add(-5 * time.Minute), FinishedAt: &finished}
}

// editCodes lists the findings of one code.
func editCodes(checks []EditCheck, code string) []EditCheck {
	out := []EditCheck{}
	for _, c := range checks {
		if c.Code == code {
			out = append(out, c)
		}
	}
	return out
}

func TestBuildEditTimelineLaysShotsInMotionOrderEndToEnd(t *testing.T) {
	rows, err := BuildEditTimeline(editAnimation(), editMotion(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].ShotID != "SH-001" || rows[1].ShotID != "SH-002" {
		t.Fatalf("clips must follow the motion-spec order: %+v", rows)
	}
	a, b := rows[0], rows[1]
	if a.Position != 1 || a.RecordInSeconds != 0 || a.RecordOutSeconds != 5 || a.SourceOutSeconds != 5 || a.RenderVersion != 2 ||
		a.TransitionType != "fade" || a.TransitionSeconds != 0.5 || a.TransitionSource != TransitionSourceMotionSpec {
		t.Errorf("first clip: %+v", a)
	}
	if b.RecordInSeconds != 5 || b.RecordOutSeconds != 12 || b.TransitionType != "" || EditTotalSeconds(rows) != 12 {
		t.Errorf("second clip starts where the first ends and has no transition: %+v", b)
	}
	if a.ClipHash == "" || a.ClipHash != EditClipHash(a) {
		t.Error("each row carries its clip hash")
	}
	anim := editAnimation()
	anim.Shots = append(anim.Shots, AnimationShot{ShotID: "SH-009"})
	if _, err := BuildEditTimeline(anim, editMotion(), nil, false); !errors.Is(err, ErrEditChainBroken) {
		t.Errorf("a shot the motion-spec lacks breaks the chain: %v", err)
	}
}

func TestBuildEditTimelineKeepsCreatorTransitionsOnlyBetweenTheSameNeighbours(t *testing.T) {
	rows, _ := BuildEditTimeline(editAnimation(), editMotion(), nil, false)
	edited, err := SetEditTransition(rows, "SH-001", "dissolve", 1)
	if err != nil {
		t.Fatal(err)
	}
	built := 3
	edited.BuiltBuildNo, edited.BuiltClipHash = &built, "old"
	rows[0] = edited

	kept, _ := BuildEditTimeline(editAnimation(), editMotion(), rows, true)
	if kept[0].TransitionType != "dissolve" || kept[0].TransitionSource != TransitionSourceCreator || kept[0].BuiltBuildNo == nil {
		t.Errorf("keep_transitions keeps the Creator's dissolve and the build state: %+v", kept[0])
	}
	if kept[0].Revision != rows[0].Revision {
		t.Errorf("an unchanged row keeps its revision: %d → %d", rows[0].Revision, kept[0].Revision)
	}
	dropped, _ := BuildEditTimeline(editAnimation(), editMotion(), rows, false)
	if dropped[0].TransitionType != "fade" || dropped[0].TransitionSource != TransitionSourceMotionSpec || dropped[0].Revision != rows[0].Revision+1 {
		t.Errorf("without keep_transitions the motion-spec's fade comes back and the row's revision grows: %+v", dropped[0])
	}

	// SH-003 now sits between SH-001 and SH-002: the edited boundary is gone.
	motion := editMotion()
	motion.Shots = []MotionShot{motion.Shots[0], {ShotID: "SH-003", DurationSeconds: 2, TransitionOut: &ShotTransition{Type: "cut"}}, motion.Shots[1]}
	anim := editAnimation()
	anim.Shots = append(anim.Shots, AnimationShot{ShotID: "SH-003", Version: 1, RenderPath: "animation/v1/shots/SH-003_v1.mp4"})
	moved, _ := BuildEditTimeline(anim, motion, rows, true)
	if moved[0].TransitionSource != TransitionSourceMotionSpec || moved[1].ShotID != "SH-003" || moved[2].RecordInSeconds != 7 {
		t.Errorf("a Creator transition whose clips are no longer neighbours goes back to the motion-spec: %+v", moved)
	}
}

func TestSetAndResetEditTransition(t *testing.T) {
	rows, _ := BuildEditTimeline(editAnimation(), editMotion(), nil, false)
	for name, c := range map[string]struct {
		shot, kind string
		d          float64
	}{
		"last clip":       {"SH-002", "fade", 0.5},
		"unknown type":    {"SH-001", "wipe", 0.5},
		"cut with length": {"SH-001", "cut", 0.3},
		"fade with none":  {"SH-001", "fade", 0},
		"negative":        {"SH-001", "dissolve", -1},
	} {
		if _, err := SetEditTransition(rows, c.shot, c.kind, c.d); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
	}
	if _, err := SetEditTransition(rows, "SH-404", "cut", 0); !errors.Is(err, ErrUnknownEditClip) {
		t.Errorf("unknown clip: %v", err)
	}
	r, err := SetEditTransition(rows, "SH-001", "cut", 0)
	if err != nil || r.TransitionType != "cut" || r.TransitionSource != TransitionSourceCreator || r.ClipHash == rows[0].ClipHash {
		t.Fatalf("set cut: %+v %v", r, err)
	}
	rows[0] = r
	back, err := ResetEditTransition(rows, "SH-001", editMotion())
	if err != nil || back.TransitionType != "fade" || back.TransitionSeconds != 0.5 || back.TransitionSource != TransitionSourceMotionSpec {
		t.Errorf("reset gives back the motion-spec's fade: %+v %v", back, err)
	}
}

func TestEditNarrationIsPlacedLikeTheAnimatic(t *testing.T) {
	rows, _ := BuildEditTimeline(editAnimation(), editMotion(), nil, false)
	m := editMotion()
	m.Shots[0].FramePath, m.Shots[1].FramePath = "storyboard/f1.png", "storyboard/f2.png"
	plan, err := BuildAnimaticPlan(editProject, 1, m, editVoice())
	if err != nil {
		t.Fatal(err)
	}
	lines := PlaceEditNarration(editProject, rows, editMotion(), editVoice())
	if len(lines) != len(plan.Lines) {
		t.Fatalf("same lines: %+v vs %+v", lines, plan.Lines)
	}
	for i, l := range lines {
		a := plan.Lines[i]
		if l.LineID != a.LineID || l.StartSeconds != a.StartSeconds || l.DurationSeconds != a.DurationSeconds || SharedPath(editProject, l.AudioPath) != a.AudioPath {
			t.Errorf("line %d differs from the animatic: %+v vs %+v", i, l, a)
		}
	}
	if lines[0].StartSeconds != 0.5 || lines[1].StartSeconds != 5 || lines[0].AudioPath != "audio/b1-1_aa.wav" {
		t.Errorf("b1.1 at its mark, b1.2 at its shot start, paths relative: %+v", lines)
	}
	voice := editVoice()
	voice.Lines[1].State = VoiceRunning
	if got := PlaceEditNarration(editProject, rows, editMotion(), voice); len(got) != 0 {
		t.Errorf("no line is placed until every line is ready: %+v", got)
	}
}

func TestEditChecksPassOnAFinishedDraft(t *testing.T) {
	in := passingEditInput(t)
	checks := EditChecks(in)
	errs, pending, _ := EditCounts(checks)
	if errs != 0 || pending != 0 {
		t.Fatalf("a finished draft has no error or pending item: %+v", checks)
	}
	if got := editCodes(checks, EDFreeze); len(got) != 1 || !strings.Contains(got[0].Text, "mỗi bên 0,25 s") {
		t.Errorf("each fade is reported as holding d/2 on each side: %+v", got)
	}
	if st := in.BuildState(); st.Current == nil || st.Current.BuildNo != 3 {
		t.Errorf("build 3 is current: %+v", st)
	}
}

func TestEditCheckInputStaleAndChain(t *testing.T) {
	in := passingEditInput(t)
	in.Chain.LatestShotReview = 2
	got := editCodes(EditChecks(in), EDInputStale)
	if len(got) != 1 || !strings.Contains(got[0].Text, "v2") || !strings.Contains(got[0].Text, "Dùng v2") || !BlocksEditBuild(EDInputStale) {
		t.Errorf("a newer shot-review: %+v", got)
	}
	for name, c := range map[string]struct {
		mutate func(*EditChain)
		want   string
	}{
		"animation": {func(c *EditChain) { c.LatestAnimation = 2 }, "Mở bước 17"},
		"motion":    {func(c *EditChain) { c.LatestMotion = 3 }, "Mở bước 16"},
		"script":    {func(c *EditChain) { c.LatestScript = 5 }, "Mở bước 13"},
	} {
		in := passingEditInput(t)
		c.mutate(&in.Chain)
		got := editCodes(EditChecks(in), EDChain)
		if len(got) != 1 || got[0].Level != EditLevelError || !strings.Contains(got[0].Text, c.want) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestEditCheckNotApproved(t *testing.T) {
	in := passingEditInput(t)
	delete(in.Approved, "SH-002")
	got := editCodes(EditChecks(in), EDNotApproved)
	if len(got) != 1 || !strings.Contains(got[0].Text, "SH-002") || strings.Contains(got[0].Text, "SH-001") || !BlocksEditBuild(EDNotApproved) {
		t.Errorf("an unapproved shot: %+v", got)
	}
}

func TestEditCheckTransition(t *testing.T) {
	cases := map[string]struct {
		mutate func([]EditTimelineRow)
		want   string
	}{
		"missing":       {func(r []EditTimelineRow) { r[0].TransitionType, r[0].TransitionSeconds = "", 0 }, "thiếu chuyển cảnh sang SH-002"},
		"longer":        {func(r []EditTimelineRow) { r[0].TransitionSeconds = 6 }, "dài hơn SH-001 (5 s)"},
		"cut length":    {func(r []EditTimelineRow) { r[0].TransitionType, r[0].TransitionSeconds = "cut", 0.3 }, "cut không có thời lượng"},
		"on last clip":  {func(r []EditTimelineRow) { r[1].TransitionType, r[1].TransitionSeconds = "cut", 0 }, "clip cuối"},
		"fade no time":  {func(r []EditTimelineRow) { r[0].TransitionSeconds = 0 }, "lớn hơn 0 s"},
		"unknown kind":  {func(r []EditTimelineRow) { r[0].TransitionType = "wipe" }, "không thuộc"},
		"longer than b": {func(r []EditTimelineRow) { r[1].DurationSeconds = 0.4; r[0].TransitionSeconds = 0.5 }, "dài hơn SH-002 (0,4 s)"},
	}
	for name, c := range cases {
		in := passingEditInput(t)
		c.mutate(in.Rows)
		got := editCodes(EditChecks(in), EDTransition)
		if len(got) == 0 || !strings.Contains(got[0].Text, c.want) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	in := passingEditInput(t)
	in.Rows[0].TransitionType, in.Rows[0].TransitionSeconds = "cut", 0
	if got := editCodes(EditChecks(in), EDTransition); len(got) != 0 {
		t.Errorf("a cut of 0 s is fine: %+v", got)
	}
}

func TestEditCheckNarrationMissingAndReading(t *testing.T) {
	in := passingEditInput(t)
	in.Voice.Lines[1].State = "none"
	in.Lines = PlaceEditNarration(editProject, in.Rows, in.Motion, in.Voice)
	got := editCodes(EditChecks(in), EDNarrationMissing)
	if len(got) != 1 || !strings.Contains(got[0].Text, "1/2") || !strings.Contains(got[0].Text, "b1.2") {
		t.Errorf("a line with no voice: %+v", got)
	}
	in.Voice.Lines[1].State = VoiceRunning
	got = editCodes(EditChecks(in), EDNarrationMissing)
	if len(got) != 1 || !strings.Contains(got[0].Text, "đang đọc 1/2") {
		t.Errorf("a line being read: %+v", got)
	}
}

func TestEditCheckNarrationOut(t *testing.T) {
	in := passingEditInput(t)
	in.Lines[1].DurationSeconds = 6.8 // ends at 11,8 s of 12 s
	if got := editCodes(EditChecks(in), EDNarrationOut); len(got) != 0 {
		t.Errorf("a line ending before the timeline is fine: %+v", got)
	}
	in.Lines[1].DurationSeconds = 7.4
	got := editCodes(EditChecks(in), EDNarrationOut)
	if len(got) != 1 || !strings.Contains(got[0].Text, "12,4 s") || !strings.Contains(got[0].Text, "bị cắt") {
		t.Errorf("a line cut off: %+v", got)
	}
	in.Lines[1].StartSeconds = 12
	got = editCodes(EditChecks(in), EDNarrationOut)
	if len(got) != 1 || !strings.Contains(got[0].Text, "bắt đầu ở 12 s") {
		t.Errorf("a line starting after the end: %+v", got)
	}
}

func TestEditBuildChecks(t *testing.T) {
	in := passingEditInput(t)
	in.Builds = nil
	if got := editCodes(EditChecks(in), EDNoBuild); len(got) != 1 || got[0].Level != EditLevelPending {
		t.Errorf("no build: %+v", got)
	}

	in = passingEditInput(t)
	failed := EditBuild{BuildNo: 4, Version: 1, Status: BuildFailed, Error: "ffmpeg hỏng", RequestedAt: editNow}
	in.Builds = append([]EditBuild{failed}, in.Builds...)
	if got := editCodes(EditChecks(in), EDBuildFailed); len(got) != 1 || !strings.Contains(got[0].Text, "b4 lỗi: ffmpeg hỏng") {
		t.Errorf("newest build failed: %+v", got)
	}
	in.Builds[0] = EditBuild{BuildNo: 4, Version: 1, Status: BuildPending, RequestedAt: editNow.Add(-time.Hour)}
	if got := editCodes(EditChecks(in), EDBuildFailed); len(got) != 1 || !strings.Contains(got[0].Text, "30 phút") {
		t.Errorf("a build past the timeout counts as failed: %+v", got)
	}
	in.Builds[0].Status = BuildCancelled
	if got := editCodes(EditChecks(in), EDBuildFailed); len(got) != 0 {
		t.Errorf("a cancelled build is not a failure: %+v", got)
	}

	in = passingEditInput(t)
	in.Rows[0].TransitionType, in.Rows[0].TransitionSeconds, in.Rows[0].TransitionSource = "dissolve", 1, TransitionSourceCreator
	got := editCodes(EditChecks(in), EDBuildStale)
	if len(got) != 1 || !strings.Contains(got[0].Text, "chuyển cảnh") || strings.Contains(got[0].Text, "lời dẫn") {
		t.Errorf("a transition changed after the build: %+v", got)
	}
	if edited := editCodes(EditChecks(in), EDTransitionEdited); len(edited) != 1 || !strings.Contains(edited[0].Text, "dissolve 1 s, motion-spec v2 ghi fade 0,5 s") {
		t.Errorf("a Creator transition is reported against the motion-spec: %+v", edited)
	}

	in = passingEditInput(t)
	in.Rows[1].RenderPath = "animation/v2/shots/SH-002_v2.mp4"
	if got := editCodes(EditChecks(in), EDBuildStale); len(got) != 1 || !strings.Contains(got[0].Text, "shot") {
		t.Errorf("a new render: %+v", got)
	}

	in = passingEditInput(t)
	in.Voice.Lines[0].AudioPath = "audio/b1-1_cc.wav"
	in.Lines = PlaceEditNarration(editProject, in.Rows, in.Motion, in.Voice)
	if got := editCodes(EditChecks(in), EDBuildStale); len(got) != 1 || !strings.Contains(got[0].Text, "lời dẫn") {
		t.Errorf("a line read again: %+v", got)
	}

	in = passingEditInput(t)
	in.Builds[0].DurationSeconds = 12.01
	if got := editCodes(EditChecks(in), EDDuration); len(got) != 0 {
		t.Errorf("within a frame at 60 fps: %+v", got)
	}
	in.Builds[0].DurationSeconds = 12.05
	if got := editCodes(EditChecks(in), EDDuration); len(got) != 1 || !strings.Contains(got[0].Text, "12,05") {
		t.Errorf("more than a frame off: %+v", got)
	}
}

func TestEditCheckNotReviewed(t *testing.T) {
	in := passingEditInput(t)
	in.Approval = nil
	if got := editCodes(EditChecks(in), EDNotReviewed); len(got) != 1 || !strings.Contains(got[0].Text, "b3") {
		t.Errorf("not approved: %+v", got)
	}
	in = passingEditInput(t)
	in.Approval.BuildNo = 2
	newer := readyBuild(in, 4, 12)
	in.Builds = append([]EditBuild{newer}, in.Builds...)
	if got := editCodes(EditChecks(in), EDNotReviewed); len(got) != 1 || got[0].Level != EditLevelPending || !strings.Contains(got[0].Text, "b4") {
		t.Errorf("approved b2, built b4: %+v", got)
	}
}

func TestEditVoiceWarnings(t *testing.T) {
	in := passingEditInput(t)
	in.Lines[0].DurationSeconds = 4.9 // b1.1 from 0,5 s to 5,4 s; SH-001 ends at 5 s
	checks := EditChecks(in)
	if got := editCodes(checks, EDVoiceOverrun); len(got) != 1 || !strings.Contains(got[0].Text, "SH-001 · lời đọc tới 5,4 s, shot hết ở 5 s") {
		t.Errorf("overrun: %+v", got)
	}
	if got := editCodes(checks, EDVoiceOverlap); len(got) != 1 || !strings.Contains(got[0].Text, "b1.2 bắt đầu 5 s, b1.1 còn đọc tới 5,4 s") {
		t.Errorf("overlap: %+v", got)
	}
}

func TestEditLockBlockers(t *testing.T) {
	in := passingEditInput(t)
	doc := BuildEditManifest(EditDocInput{ProjectID: editProject, Version: 2, Refs: in.Refs, RenderSettings: in.RenderSettings, Rows: in.Rows,
		Approved: in.Approved, VoiceID: in.Voice.VoiceID, Lines: in.Lines, Build: &in.Builds[0], Approval: in.Approval})
	if b, _ := EditLockBlockers(EditLockState{Draft: &doc, Checks: EditChecks(in)}); len(b) != 0 {
		t.Errorf("a finished draft can be locked: %v", b)
	}
	prev := LockEditManifest(doc, editNow)
	prev.Version = 1
	b, only := EditLockBlockers(EditLockState{Draft: &doc, Checks: EditChecks(in), Previous: &prev})
	if !only || len(b) != 1 || !strings.Contains(b[0], "v1") {
		t.Errorf("same as v1: %v %v", b, only)
	}
	b, only = EditLockBlockers(EditLockState{Draft: &doc, Checks: EditChecks(in), BuildRunning: true, RunBlocker: ErrEditInputsMissing.Error()})
	if only || len(b) != 2 {
		t.Errorf("a running build and a closed gate block: %v", b)
	}
	if b, _ := EditLockBlockers(EditLockState{}); len(b) != 1 {
		t.Errorf("no draft: %v", b)
	}
}

func TestBuildEditManifestMatchesTheContractExample(t *testing.T) {
	in := passingEditInput(t)
	doc := BuildEditManifest(EditDocInput{ProjectID: editProject, Version: 1, Refs: in.Refs, RenderSettings: in.RenderSettings, Rows: in.Rows,
		Approved: in.Approved, VoiceID: in.Voice.VoiceID, Lines: in.Lines, Build: &in.Builds[0], Approval: in.Approval})
	if doc.DocumentID != "edit-manifest-v1" || doc.Status != EditInProgress || doc.PictureLockPath != "edit/v1/b3/picture-lock-v1.mp4" ||
		doc.EditProjectPath != "edit/v1/b3/edit-project/" || doc.Timeline.TotalSeconds != 12 || doc.Narration.Source != EditNarrationSource ||
		doc.Narration.ScriptVersion != 4 || doc.Narration.VoiceoverPath != "edit/v1/b3/voiceover-v1.wav" || doc.Build == nil || doc.Build.BuildNo != 3 {
		t.Fatalf("document: %+v", doc)
	}
	c := doc.Timeline.Clips[0]
	if !c.Approved || c.TransitionOut == nil || c.TransitionOut.TargetShotID != "SH-002" || c.TransitionOut.Source != TransitionSourceMotionSpec ||
		doc.Timeline.Clips[1].TransitionOut != nil {
		t.Errorf("clips: %+v", doc.Timeline.Clips)
	}
	locked := LockEditManifest(doc, editNow)
	if locked.Status != EditLocked || locked.LockedAt == nil || doc.Status != EditInProgress {
		t.Errorf("lock: %+v", locked)
	}
}

func TestPictureLockPlanAndClipHashes(t *testing.T) {
	in := passingEditInput(t)
	p := BuildPictureLockPlan(editProject, 1, 3, in.Rows, in.RenderSettings, in.Lines)
	if p.Output.Dir != "/shared/p1/edit/v1/b3" || p.Output.VideoName != "picture-lock-v1.mp4" || p.Output.VoiceName != "voiceover-v1.wav" ||
		p.Output.FPS != 60 || p.Clips[0].VideoPath != "/shared/p1/animation/v1/shots/SH-001_v2.mp4" || p.Clips[0].TransitionOut.Type != "fade" ||
		p.Clips[1].TransitionOut != nil || p.Narration.Lines[0].AudioPath != "/shared/p1/audio/b1-1_aa.wav" {
		t.Fatalf("plan: %+v", p)
	}
	hashes := PlanClipHashes(editProject, p)
	if hashes["SH-001"] != in.Rows[0].ClipHash || hashes["SH-002"] != in.Rows[1].ClipHash {
		t.Errorf("the plan's clip hashes equal the rows' clip hashes: %v", hashes)
	}
	empty := BuildPictureLockPlan(editProject, 1, 3, in.Rows, in.RenderSettings, nil)
	if empty.Narration.Lines == nil {
		t.Error("narration.lines is a list even with no line")
	}
}

func TestEditBuildResultValidateAndRelative(t *testing.T) {
	ok := EditBuildResult{Status: BuildReady, VideoPath: "/shared/p1/edit/v1/b3/picture-lock-v1.mp4", VoicePath: "/shared/p1/edit/v1/b3/voiceover-v1.wav",
		ProjectPath: "/shared/p1/edit/v1/b3/edit-project/", DurationSeconds: 12}
	if err := ok.Validate("p1"); err != nil {
		t.Fatal(err)
	}
	rel := ok.Relative("p1")
	if rel.VideoPath != "edit/v1/b3/picture-lock-v1.mp4" || rel.VoicePath != "edit/v1/b3/voiceover-v1.wav" || rel.ProjectPath != "edit/v1/b3/edit-project/" {
		t.Errorf("relative: %+v", rel)
	}
	for name, r := range map[string]EditBuildResult{
		"no length":     {Status: BuildReady, VideoPath: ok.VideoPath, VoicePath: ok.VoicePath, ProjectPath: ok.ProjectPath},
		"no voice":      {Status: BuildReady, VideoPath: ok.VideoPath, ProjectPath: ok.ProjectPath, DurationSeconds: 1},
		"outside edit":  {Status: BuildReady, VideoPath: "/shared/p1/animation/x.mp4", VoicePath: ok.VoicePath, ProjectPath: ok.ProjectPath, DurationSeconds: 1},
		"other project": {Status: BuildReady, VideoPath: "/shared/p2/edit/v1/b3/x.mp4", VoicePath: ok.VoicePath, ProjectPath: ok.ProjectPath, DurationSeconds: 1},
		"climbs out":    {Status: BuildReady, VideoPath: "/shared/p1/edit/../x.mp4", VoicePath: ok.VoicePath, ProjectPath: ok.ProjectPath, DurationSeconds: 1},
		"unknown":       {Status: "done"},
	} {
		if err := r.Validate("p1"); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
	}
	if err := (EditBuildResult{Status: BuildFailed, Error: "x"}).Validate("p1"); err != nil {
		t.Errorf("failed needs nothing else: %v", err)
	}
}
