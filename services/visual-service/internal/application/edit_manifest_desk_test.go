package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// editStore is an in-memory EditManifestStorePort.
type editStore struct {
	motions    []MotionRecord
	animations []AnimationProductionRecord
	reviews    []ShotReviewRecord
	draft      *EditManifestRecord
	locked     []EditManifestRecord
	rows       map[int][]domain.EditTimelineRow
	builds     []domain.EditBuild
}

func (s *editStore) MotionVersions(context.Context, string) ([]MotionRecord, error) {
	return s.motions, nil
}
func (s *editStore) MotionVersion(_ context.Context, _ string, v int) (MotionRecord, error) {
	for _, m := range s.motions {
		if m.Version == v {
			return m, nil
		}
	}
	return MotionRecord{}, domain.ErrNoVersion
}
func (s *editStore) AnimationVersions(context.Context, string) ([]AnimationProductionRecord, error) {
	return s.animations, nil
}
func (s *editStore) AnimationVersion(_ context.Context, _ string, v int) (AnimationProductionRecord, error) {
	for _, a := range s.animations {
		if a.Version == v {
			return a, nil
		}
	}
	return AnimationProductionRecord{}, domain.ErrNoVersion
}
func (s *editStore) ShotReviewVersions(context.Context, string) ([]ShotReviewRecord, error) {
	return s.reviews, nil
}
func (s *editStore) ShotReviewVersion(_ context.Context, _ string, v int) (ShotReviewRecord, error) {
	for _, r := range s.reviews {
		if r.Version == v {
			return r, nil
		}
	}
	return ShotReviewRecord{}, domain.ErrNoVersion
}
func (s *editStore) EditDraft(context.Context, string) (EditManifestRecord, error) {
	if s.draft == nil {
		return EditManifestRecord{}, domain.ErrEditNoDraft
	}
	return *s.draft, nil
}
func (s *editStore) EditVersions(context.Context, string) ([]EditManifestRecord, error) {
	return s.locked, nil
}
func (s *editStore) EditVersion(_ context.Context, _ string, v int) (EditManifestRecord, error) {
	for _, l := range s.locked {
		if l.Version == v {
			return l, nil
		}
	}
	return EditManifestRecord{}, domain.ErrNoVersion
}
func (s *editStore) TimelineRows(_ context.Context, _ string, v int) ([]domain.EditTimelineRow, error) {
	return append([]domain.EditTimelineRow{}, s.rows[v]...), nil
}
func (s *editStore) InsertEditDraft(_ context.Context, rec EditManifestRecord, rows []domain.EditTimelineRow) error {
	if s.draft != nil {
		return domain.ErrEditDraftExists
	}
	rec.Status, rec.Revision = domain.EditRowDraft, 0
	s.draft = &rec
	s.rows[rec.Version] = append([]domain.EditTimelineRow{}, rows...)
	return nil
}
func (s *editStore) sameRows(v int, revs map[string]int) bool {
	if len(s.rows[v]) != len(revs) {
		return false
	}
	for _, r := range s.rows[v] {
		if want, ok := revs[r.ShotID]; !ok || want != r.Revision {
			return false
		}
	}
	return true
}
func (s *editStore) RefreshEditDraft(_ context.Context, rec EditManifestRecord, rows []domain.EditTimelineRow, prior map[string]int) error {
	if s.draft == nil || s.draft.Revision != rec.Revision || !s.sameRows(rec.Version, prior) {
		return domain.ErrEditDraftChanged
	}
	rec.Revision++
	s.draft = &rec
	s.rows[rec.Version] = append([]domain.EditTimelineRow{}, rows...)
	return nil
}
func (s *editStore) SaveEditDraft(_ context.Context, rec EditManifestRecord) error {
	if s.draft == nil || s.draft.Revision != rec.Revision {
		return domain.ErrEditDraftChanged
	}
	rec.Revision++
	s.draft = &rec
	return nil
}
func (s *editStore) SaveTimelineRow(_ context.Context, _ string, v int, row domain.EditTimelineRow) error {
	if s.draft == nil || s.draft.Version != v {
		return domain.ErrEditDraftChanged
	}
	for i, r := range s.rows[v] {
		if r.ShotID == row.ShotID {
			if r.Revision != row.Revision {
				return domain.ErrEditDraftChanged
			}
			r.TransitionType, r.TransitionSeconds, r.TransitionSource, r.ClipHash = row.TransitionType, row.TransitionSeconds, row.TransitionSource, row.ClipHash
			r.Revision++
			s.rows[v][i] = r
			return nil
		}
	}
	return domain.ErrEditDraftChanged
}
func (s *editStore) LockEditDraft(_ context.Context, rec EditManifestRecord, revs map[string]int) error {
	if s.draft == nil || s.draft.Revision != rec.Revision || !s.sameRows(rec.Version, revs) {
		return domain.ErrEditDraftChanged
	}
	rec.Status = domain.EditRowLocked
	s.locked = append(s.locked, rec)
	s.draft = nil
	return nil
}
func (s *editStore) EditBuilds(_ context.Context, _ string, v int) ([]domain.EditBuild, error) {
	out := []domain.EditBuild{}
	for i := len(s.builds) - 1; i >= 0; i-- {
		if s.builds[i].Version == v {
			out = append(out, s.builds[i])
		}
	}
	return out, nil
}
func (s *editStore) InsertEditBuild(_ context.Context, _ string, v int, since time.Time, b domain.EditBuild, plan func(int) domain.PictureLockPlan) (domain.EditBuild, error) {
	if s.draft == nil || s.draft.Version != v {
		return domain.EditBuild{}, domain.ErrEditDraftChanged
	}
	for _, o := range s.builds {
		if o.Version == v && o.Unfinished() && o.RequestedAt.After(since) {
			return domain.EditBuild{}, domain.ErrEditBuildRunning
		}
	}
	b.BuildNo, b.Version, b.Status, b.RequestedAt = len(s.builds)+1, v, domain.BuildPending, editTestNow
	b.Plan = plan(b.BuildNo)
	s.builds = append(s.builds, b)
	return b, nil
}
func (s *editStore) FinishEditBuild(_ context.Context, projectID string, n int, r domain.EditBuildResult) error {
	for i := range s.builds {
		b := &s.builds[i]
		if b.BuildNo != n {
			continue
		}
		if !b.Unfinished() {
			return domain.ErrEditBuildFinished
		}
		t := editTestNow
		b.Status, b.PictureLockPath, b.VoiceoverPath, b.EditProjectPath, b.DurationSeconds, b.Error, b.FinishedAt =
			r.Status, r.VideoPath, r.VoicePath, r.ProjectPath, r.DurationSeconds, r.Error, &t
		if r.Status != domain.BuildReady || s.draft == nil || s.draft.Version != b.Version || n != len(s.builds) {
			return nil
		}
		hashes := domain.PlanClipHashes(projectID, b.Plan)
		for j, row := range s.rows[b.Version] {
			if h, ok := hashes[row.ShotID]; ok {
				no := n
				row.BuiltBuildNo, row.BuiltClipHash = &no, h
				s.rows[b.Version][j] = row
			}
		}
		return nil
	}
	return domain.ErrUnknownEditBuild
}
func (s *editStore) CancelEditBuild(_ context.Context, _ string, n int) error {
	for i := range s.builds {
		if s.builds[i].BuildNo == n {
			if !s.builds[i].Unfinished() {
				return domain.ErrEditBuildFinished
			}
			s.builds[i].Status = domain.BuildCancelled
			return nil
		}
	}
	return domain.ErrUnknownEditBuild
}

var editTestNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

// editAuthoring answers the latest script version and the voice report.
type editAuthoring struct {
	script   int
	voice    domain.VoiceReport
	requests []VoiceRequest
	err      error
}

func (a *editAuthoring) LatestScriptVersion(context.Context, string) (domain.ScriptVersion, error) {
	if a.script == 0 {
		return domain.ScriptVersion{}, domain.ErrScriptNotLocked
	}
	return domain.ScriptVersion{Version: a.script}, nil
}
func (a *editAuthoring) EnsureVoice(_ context.Context, _ string, req VoiceRequest) (domain.VoiceReport, error) {
	a.requests = append(a.requests, req)
	if a.err != nil {
		return domain.VoiceReport{}, a.err
	}
	return a.voice, nil
}

// editOrchestrator records the builds handed to it.
type editOrchestrator struct {
	plans map[int]domain.PictureLockPlan
	err   error
}

func (o *editOrchestrator) RequestPictureLock(_ context.Context, _ string, n int, p domain.PictureLockPlan) error {
	if o.err != nil {
		return o.err
	}
	o.plans[n] = p
	return nil
}

// editFixture is a video at step 18: shot-review v1 approving both shots of
// animation-production v1, which renders motion-spec v2 (script v4), and a
// ready voice for both lines.
func editFixture(approved ...string) (*EditManifestDesk, *editStore, *editAuthoring, *editOrchestrator) {
	motion := domain.MotionSpec{Version: 2, SourceVersions: domain.MotionSourceVersions{Script: 4}, Shots: []domain.MotionShot{
		{ShotID: "SH-001", DurationSeconds: 5, ScriptRefs: []string{"b1.1"}, NarrationSync: []domain.SyncMark{{ScriptRef: "b1.1", SyncPointSeconds: 0.5}},
			TransitionOut: &domain.ShotTransition{Type: "fade", TargetShotID: "SH-002", DurationSeconds: 0.5}},
		{ShotID: "SH-002", DurationSeconds: 7, ScriptRefs: []string{"b1.2"}},
	}}
	anim := domain.AnimationProduction{Version: 1, SourceVersions: domain.AnimationSourceVersions{MotionSpec: 2},
		RenderSettings: domain.RenderSettings{Quality: "1080p60", Width: 1920, Height: 1080, FPS: 60, Container: "mp4", Codec: "h264"},
		Shots: []domain.AnimationShot{{ShotID: "SH-001", Version: 2, RenderPath: "animation/v1/shots/SH-001_v2.mp4"},
			{ShotID: "SH-002", Version: 1, RenderPath: "animation/v1/shots/SH-002_v1.mp4"}}}
	if approved == nil {
		approved = []string{"SH-001", "SH-002"}
	}
	review := domain.ShotReview{Version: 1, SourceVersions: domain.ShotReviewSourceVersions{AnimationProduction: 1, MotionSpec: 2},
		ApprovalSummary: &domain.ApprovalSummary{ApprovedShots: approved}}
	store := &editStore{motions: []MotionRecord{{Version: 2, Doc: motion}}, animations: []AnimationProductionRecord{{Version: 1, Doc: anim}},
		reviews: []ShotReviewRecord{{Version: 1, Doc: review}}, rows: map[int][]domain.EditTimelineRow{}}
	auth := &editAuthoring{script: 4, voice: domain.VoiceReport{VoiceID: "vi-VN-HoaiMyNeural", Lines: []domain.VoiceLineState{
		{LineID: "b1.1", State: domain.VoiceReady, AudioPath: "audio/b1-1_aa.wav", DurationSeconds: 3.2},
		{LineID: "b1.2", State: domain.VoiceReady, AudioPath: "audio/b1-2_bb.wav", DurationSeconds: 2},
	}}}
	orch := &editOrchestrator{plans: map[int]domain.PictureLockPlan{}}
	desk := NewEditManifestDesk(store, auth, auth, orch)
	desk.now = func() time.Time { return editTestNow.Add(time.Minute) }
	return desk, store, auth, orch
}

func readyResult(n int) domain.EditBuildResult {
	dir := "/shared/p1/edit/v1/b" + string(rune('0'+n))
	return domain.EditBuildResult{Status: domain.BuildReady, VideoPath: dir + "/picture-lock-v1.mp4", VoicePath: dir + "/voiceover-v1.wav",
		ProjectPath: dir + "/edit-project/", DurationSeconds: 12}
}

func hasCode(checks []domain.EditCheck, code string) bool {
	for _, c := range checks {
		if c.Code == code {
			return true
		}
	}
	return false
}

func TestEditDeskGateClosedWithoutALockedShotReview(t *testing.T) {
	desk, store, _, _ := editFixture()
	store.reviews = nil
	ctx := context.Background()
	st, err := desk.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.CanRun || !strings.Contains(st.RunBlocker, "shot-review.json chưa chốt ở bước 17") || st.Status != EditStatusEmpty || st.Inputs[0].State != EditInputMissing {
		t.Errorf("closed gate: %+v", st)
	}
	if _, err := desk.Refresh(ctx, "p1", true); !errors.Is(err, domain.ErrEditInputsMissing) {
		t.Errorf("refresh: %v", err)
	}
}

func TestEditDeskFullRoundBuildApproveLockUnlock(t *testing.T) {
	desk, store, auth, orch := editFixture()
	ctx := context.Background()

	st, err := desk.State(ctx, "p1")
	if err != nil || st.Status != EditStatusEmpty || !st.CanRun || len(auth.requests) == 0 || !auth.requests[0].ReportOnly {
		t.Fatalf("empty screen asks the voice report only: %+v %v %+v", st, err, auth.requests)
	}
	st, err = desk.Refresh(ctx, "p1", true)
	if err != nil || st.Status != EditStatusDraft || st.Version != 1 || len(st.Clips) != 2 {
		t.Fatalf("refresh creates draft v1: %+v %v", st, err)
	}
	if !hasCode(st.Checks, domain.EDNoBuild) || !st.CanBuild || st.CanLock || st.NarrationState.State != EditNarrationReady {
		t.Fatalf("a fresh draft can be built, not locked: %+v", st)
	}
	if st.Clips[0].MotionSpecTransition == nil || st.Clips[0].Built != ClipBuiltNone || st.Clips[0].VideoURL != "/v1/projects/p1/animation/v1/shots/SH-001_v2.mp4" {
		t.Errorf("clip view: %+v", st.Clips[0])
	}

	st, err = desk.Build(ctx, "p1", "lần đầu")
	if err != nil || st.Build == nil || st.Build.BuildNo != 1 || st.Build.Status != domain.BuildPending || st.CanBuild {
		t.Fatalf("build 1 pending: %+v %v", st, err)
	}
	if p := orch.plans[1]; p.Output.Dir != "/shared/p1/edit/v1/b1" || len(p.Clips) != 2 || len(p.Narration.Lines) != 2 {
		t.Errorf("plan handed to the orchestrator: %+v", p)
	}
	if _, err := desk.Build(ctx, "p1", ""); !errors.Is(err, domain.ErrEditBuildRunning) {
		t.Errorf("second build while one runs: %v", err)
	}
	if _, err := desk.SetTransition(ctx, "p1", "SH-001", "cut", 0, 0); !errors.Is(err, domain.ErrEditBuildRunning) {
		t.Errorf("the timeline is locked while building: %v", err)
	}

	if err := desk.BuildResult(ctx, "p1", 1, readyResult(1)); err != nil {
		t.Fatal(err)
	}
	if err := desk.BuildResult(ctx, "p1", 1, readyResult(1)); !errors.Is(err, domain.ErrEditBuildFinished) {
		t.Errorf("a second result: %v", err)
	}
	if b := store.builds[0]; b.PictureLockPath != "edit/v1/b1/picture-lock-v1.mp4" || b.EditProjectPath != "edit/v1/b1/edit-project/" {
		t.Errorf("paths are kept relative: %+v", b)
	}
	st, _ = desk.State(ctx, "p1")
	if st.Clips[0].Built != ClipBuiltCurrent || !hasCode(st.Checks, domain.EDNotReviewed) || st.Build.PictureLockURL != "/v1/projects/p1/edit/v1/b1/picture-lock-v1.mp4" {
		t.Fatalf("built, waiting for approval: %+v", st)
	}
	if _, err := desk.SetApproval(ctx, "p1", intp(9), ""); !errors.Is(err, domain.ErrUnknownEditBuild) {
		t.Errorf("approve an unknown build: %v", err)
	}
	st, err = desk.SetApproval(ctx, "p1", intp(1), "ổn")
	if err != nil || st.Document.Approval == nil || st.Document.Approval.BuildNo != 1 || !st.CanLock {
		t.Fatalf("approve b1: %+v %v", st, err)
	}
	st, err = desk.Lock(ctx, "p1", "chốt")
	if err != nil || st.Status != EditStatusLocked || !st.CanContinue || st.Document.Status != domain.EditLocked ||
		st.Document.PictureLockPath != "edit/v1/b1/picture-lock-v1.mp4" || st.Document.Narration.VoiceoverPath != "edit/v1/b1/voiceover-v1.wav" {
		t.Fatalf("locked: %+v %v", st, err)
	}
	if doc, err := desk.Document(ctx, "p1", 0, false); err != nil || doc.Version != 1 || doc.LockedAt == nil {
		t.Errorf("internal read of the locked version: %+v %v", doc, err)
	}
	if _, err := desk.SetTransition(ctx, "p1", "SH-001", "cut", 0, 0); !errors.Is(err, domain.ErrEditLocked) {
		t.Errorf("no write on a locked version: %v", err)
	}
	if err := desk.BuildResult(ctx, "p1", 1, readyResult(1)); !errors.Is(err, domain.ErrEditBuildFinished) {
		t.Errorf("result after lock: %v", err)
	}

	// Unlock: the Creator's transitions travel, the approval and build state do not.
	if _, err := desk.Unlock(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Unlock(ctx, "p1"); !errors.Is(err, domain.ErrEditDraftExists) {
		t.Errorf("unlock with a draft: %v", err)
	}
	st, _ = desk.State(ctx, "p1")
	if st.Version != 2 || st.Document.Approval != nil || st.Clips[0].Built != ClipBuiltNone || !hasCode(st.Checks, domain.EDNoBuild) {
		t.Fatalf("draft v2 must be built again: %+v", st)
	}
	if _, err := desk.Lock(ctx, "p1", ""); !errors.Is(err, domain.ErrEditChecksFailed) {
		t.Errorf("v2 cannot lock unbuilt: %v", err)
	}
}

func TestEditDeskRefusesABuildOfUnapprovedShots(t *testing.T) {
	desk, _, _, orch := editFixture("SH-001")
	ctx := context.Background()
	if _, err := desk.Refresh(ctx, "p1", true); err != nil {
		t.Fatal(err)
	}
	_, err := desk.Build(ctx, "p1", "")
	var refused *domain.EditBuildChecksError
	if !errors.As(err, &refused) || len(refused.Checks) != 1 || refused.Checks[0].Code != domain.EDNotApproved || !strings.Contains(refused.Checks[0].Text, "SH-002") {
		t.Fatalf("checks_failed naming SH-002: %v", err)
	}
	if len(orch.plans) != 0 {
		t.Error("nothing is sent to the orchestrator")
	}
}

func TestEditDeskTransitionEditsRevisionsAndApprovalOfAStaleBuild(t *testing.T) {
	desk, _, _, _ := editFixture()
	ctx := context.Background()
	if _, err := desk.Refresh(ctx, "p1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Build(ctx, "p1", ""); err != nil {
		t.Fatal(err)
	}
	if err := desk.BuildResult(ctx, "p1", 1, readyResult(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.SetTransition(ctx, "p1", "SH-404", "cut", 0, 0); !errors.Is(err, domain.ErrUnknownEditClip) {
		t.Errorf("unknown clip: %v", err)
	}
	if _, err := desk.SetTransition(ctx, "p1", "SH-001", "cut", 0, 7); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("an old row revision: %v", err)
	}
	if _, err := desk.SetTransition(ctx, "p1", "SH-002", "cut", 0, 0); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("transition on the last clip: %v", err)
	}
	st, err := desk.SetTransition(ctx, "p1", "SH-001", "dissolve", 1, 0)
	if err != nil || st.Clips[0].Built != ClipBuiltChanged || st.Clips[0].Revision != 1 || !hasCode(st.Checks, domain.EDBuildStale) ||
		!hasCode(st.Checks, domain.EDTransitionEdited) {
		t.Fatalf("a changed transition makes the build stale: %+v %v", st, err)
	}
	if _, err := desk.SetApproval(ctx, "p1", intp(1), ""); !errors.Is(err, domain.ErrEditBuildNotCurrent) {
		t.Errorf("approve a stale build: %v", err)
	}
	st, err = desk.ResetTransition(ctx, "p1", "SH-001", 1)
	if err != nil || st.Clips[0].Built != ClipBuiltCurrent || hasCode(st.Checks, domain.EDBuildStale) {
		t.Fatalf("reset to the motion-spec matches the build again: %+v %v", st, err)
	}
	st, err = desk.SetTransition(ctx, "p1", "SH-001", "dissolve", 1, st.Clips[0].Revision)
	if err != nil {
		t.Fatal(err)
	}
	st, err = desk.Refresh(ctx, "p1", false)
	if err != nil || st.Clips[0].TransitionOut.Source != domain.TransitionSourceMotionSpec {
		t.Fatalf("refresh without keeping transitions: %+v %v", st, err)
	}
}

func TestEditDeskCancelAndFailedOrchestrator(t *testing.T) {
	desk, store, _, orch := editFixture()
	ctx := context.Background()
	if _, err := desk.Refresh(ctx, "p1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Build(ctx, "p1", ""); err != nil {
		t.Fatal(err)
	}
	st, err := desk.CancelBuild(ctx, "p1", 1)
	if err != nil || st.Build.Status != domain.BuildCancelled || !st.CanBuild {
		t.Fatalf("cancel opens the build again: %+v %v", st, err)
	}
	if _, err := desk.CancelBuild(ctx, "p1", 1); !errors.Is(err, domain.ErrEditBuildFinished) {
		t.Errorf("cancel twice: %v", err)
	}
	if _, err := desk.CancelBuild(ctx, "p1", 9); !errors.Is(err, domain.ErrUnknownEditBuild) {
		t.Errorf("cancel unknown: %v", err)
	}
	if err := desk.BuildResult(ctx, "p1", 1, readyResult(1)); !errors.Is(err, domain.ErrEditBuildFinished) {
		t.Errorf("result of a cancelled build: %v", err)
	}

	orch.err = errors.New("orchestrator down")
	if _, err := desk.Build(ctx, "p1", ""); !errors.Is(err, domain.ErrEditBuildRequestFailed) {
		t.Fatalf("orchestrator refuses: %v", err)
	}
	if b := store.builds[1]; b.Status != domain.BuildFailed || !strings.Contains(b.Error, "orchestrator down") {
		t.Errorf("the build is recorded failed: %+v", b)
	}
	st, _ = desk.State(ctx, "p1")
	if !hasCode(st.Checks, domain.EDBuildFailed) {
		t.Errorf("ED-BUILD-FAILED shows: %+v", st.Checks)
	}
	if err := desk.BuildResult(ctx, "p1", 2, domain.EditBuildResult{Status: domain.BuildReady}); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("a ready result without paths: %v", err)
	}
}

func TestEditDeskTimedOutBuildShowsFailedAndAllowsAnother(t *testing.T) {
	desk, _, _, _ := editFixture()
	ctx := context.Background()
	if _, err := desk.Refresh(ctx, "p1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Build(ctx, "p1", ""); err != nil {
		t.Fatal(err)
	}
	desk.now = func() time.Time { return editTestNow.Add(time.Hour) }
	st, err := desk.State(ctx, "p1")
	if err != nil || st.Build.Status != domain.BuildFailed || !strings.Contains(st.Build.Error, "30 phút") || !st.CanBuild {
		t.Fatalf("a timed-out build: %+v %v", st, err)
	}
	if st, err = desk.Build(ctx, "p1", ""); err != nil || st.Build.BuildNo != 2 {
		t.Fatalf("build again: %+v %v", st, err)
	}
	if err := desk.BuildResult(ctx, "p1", 1, readyResult(1)); err != nil {
		t.Fatal(err)
	}
	st, _ = desk.State(ctx, "p1")
	if st.Clips[0].Built != ClipBuiltNone {
		t.Errorf("a late result of an older build only goes to the build log: %+v", st.Clips[0])
	}
}

func TestEditDeskNarrationAndASecondVersion(t *testing.T) {
	desk, _, auth, _ := editFixture()
	ctx := context.Background()
	if _, err := desk.Narration(ctx, "p1", false); !errors.Is(err, domain.ErrEditNoDraft) {
		t.Errorf("narration without a draft: %v", err)
	}
	if _, err := desk.Refresh(ctx, "p1", true); err != nil {
		t.Fatal(err)
	}
	auth.requests = nil
	if _, err := desk.Narration(ctx, "p1", true); err != nil {
		t.Fatal(err)
	}
	if r := auth.requests[0]; r.ReportOnly || !r.Force || r.ScriptVersion != 4 || strings.Join(r.LineIDs, ",") != "b1.1,b1.2" {
		t.Errorf("narration asks every line of the pinned script read again: %+v", r)
	}
	auth.err = domain.ErrVoiceFailed
	if _, err := desk.State(ctx, "p1"); !errors.Is(err, domain.ErrVoiceFailed) {
		t.Errorf("authoring not answering fails the screen: %v", err)
	}
	auth.err = nil

	if _, err := desk.Build(ctx, "p1", ""); err != nil {
		t.Fatal(err)
	}
	if err := desk.BuildResult(ctx, "p1", 1, readyResult(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.SetApproval(ctx, "p1", intp(1), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Lock(ctx, "p1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Unlock(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Build(ctx, "p1", ""); err != nil {
		t.Fatal(err)
	}
	r := readyResult(2)
	r.VideoPath, r.VoicePath, r.ProjectPath = "/shared/p1/edit/v2/b2/picture-lock-v2.mp4", "/shared/p1/edit/v2/b2/voiceover-v2.wav", "/shared/p1/edit/v2/b2/edit-project/"
	if err := desk.BuildResult(ctx, "p1", 2, r); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.SetApproval(ctx, "p1", intp(2), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Lock(ctx, "p1", ""); err != nil {
		t.Errorf("a new picture lock is a change: %v", err)
	}
}

func intp(n int) *int { return &n }
