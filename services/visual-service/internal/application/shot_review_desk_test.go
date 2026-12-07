package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// shotReviewStore is an in-memory ShotReviewStorePort.
type shotReviewStore struct {
	motions     []MotionRecord
	productions []AssetProductionRecord
	animations  []AnimationProductionRecord
	draft       *ShotReviewRecord
	locked      []ShotReviewRecord
	model       string
}

func (s *shotReviewStore) MotionVersions(context.Context, string) ([]MotionRecord, error) {
	return s.motions, nil
}
func (s *shotReviewStore) MotionVersion(_ context.Context, _ string, v int) (MotionRecord, error) {
	for _, m := range s.motions {
		if m.Version == v {
			return m, nil
		}
	}
	return MotionRecord{}, domain.ErrNoVersion
}
func (s *shotReviewStore) ProductionVersions(context.Context, string) ([]AssetProductionRecord, error) {
	return s.productions, nil
}
func (s *shotReviewStore) AnimationVersions(context.Context, string) ([]AnimationProductionRecord, error) {
	return s.animations, nil
}
func (s *shotReviewStore) AnimationVersion(_ context.Context, _ string, v int) (AnimationProductionRecord, error) {
	for _, a := range s.animations {
		if a.Version == v {
			return a, nil
		}
	}
	return AnimationProductionRecord{}, domain.ErrNoVersion
}

// clone gives the desk its own copy, as a database read would.
func cloneReview(rec ShotReviewRecord) ShotReviewRecord {
	raw, _ := json.Marshal(rec.Draft)
	var d domain.ShotReviewDraft
	_ = json.Unmarshal(raw, &d)
	rec.Draft = d.Normalized()
	raw, _ = json.Marshal(rec.Doc)
	var doc domain.ShotReview
	_ = json.Unmarshal(raw, &doc)
	rec.Doc = doc
	return rec
}

func (s *shotReviewStore) ShotReviewDraft(context.Context, string) (ShotReviewRecord, error) {
	if s.draft == nil {
		return ShotReviewRecord{}, domain.ErrShotReviewNoDraft
	}
	return cloneReview(*s.draft), nil
}
func (s *shotReviewStore) ShotReviewVersions(context.Context, string) ([]ShotReviewRecord, error) {
	out := []ShotReviewRecord{}
	for _, l := range s.locked {
		out = append(out, ShotReviewRecord{Version: l.Version, Note: l.Note, LockedAt: l.LockedAt, ApprovedCount: len(l.Doc.ApprovalSummary.ApprovedShots)})
	}
	return out, nil
}
func (s *shotReviewStore) ShotReviewVersion(_ context.Context, _ string, v int) (ShotReviewRecord, error) {
	for _, l := range s.locked {
		if l.Version == v {
			return cloneReview(l), nil
		}
	}
	return ShotReviewRecord{}, domain.ErrNoVersion
}
func (s *shotReviewStore) InsertShotReviewDraft(_ context.Context, rec ShotReviewRecord) error {
	if s.draft != nil {
		return domain.ErrShotReviewDraftExists
	}
	for _, l := range s.locked {
		if l.Version == rec.Version {
			return domain.ErrShotReviewDraftExists
		}
	}
	rec = cloneReview(rec)
	rec.Revision, rec.Status = 0, domain.ShotReviewRowDraft
	s.draft = &rec
	return nil
}
func (s *shotReviewStore) SaveShotReviewDraft(_ context.Context, rec ShotReviewRecord) error {
	if s.draft == nil || s.draft.Revision != rec.Revision {
		return domain.ErrShotReviewDraftChanged
	}
	rec = cloneReview(rec)
	rec.Revision++
	s.draft = &rec
	return nil
}
func (s *shotReviewStore) LockShotReviewDraft(_ context.Context, rec ShotReviewRecord) error {
	if s.draft == nil || s.draft.Revision != rec.Revision {
		return domain.ErrShotReviewDraftChanged
	}
	rec = cloneReview(rec)
	rec.Status = domain.ShotReviewRowLocked
	s.locked = append(s.locked, rec)
	s.draft = nil
	return nil
}
func (s *shotReviewStore) ConceptVersion(_ context.Context, _ string, v int) (VersionRecord, error) {
	raw, err := json.Marshal(domain.Document{Version: v, RepresentationRules: domain.DocumentRepresentation{
		Typography: domain.Typography{Labels: domain.Labels{MinPx: 28}}}})
	return VersionRecord{Version: v, Document: raw}, err
}
func (s *shotReviewStore) ShotReviewModel(context.Context, string) (string, error) {
	return s.model, nil
}
func (s *shotReviewStore) SetShotReviewModel(_ context.Context, _ string, m string) error {
	s.model = m
	return nil
}

// shotReviewRendering is a fake rendering: one storyboard and a measurement
// per video path (a missing one is a 404 refusal).
type shotReviewRendering struct {
	storyboard domain.StoryboardDocument
	measures   map[string]domain.ShotMeasurement
	measured   []string
	// onMeasure runs while a shot is being measured.
	onMeasure func()
}

func (r *shotReviewRendering) StoryboardVersion(_ context.Context, projectID string, v int) (StoryboardVersionRecord, error) {
	raw, err := json.Marshal(r.storyboard)
	return StoryboardVersionRecord{ProjectID: projectID, Version: v, Document: raw}, err
}
func (r *shotReviewRendering) MeasureShot(_ context.Context, _, videoPath string) (domain.ShotMeasurement, error) {
	r.measured = append(r.measured, videoPath)
	if r.onMeasure != nil {
		r.onMeasure()
	}
	m, ok := r.measures[videoPath]
	if !ok {
		return domain.ShotMeasurement{}, fmt.Errorf("%w: rendering trả 404: không có file %s", ErrShotMeasureFailed, videoPath)
	}
	return m, nil
}

const srProject = "p1"

func srAnimationShot(id string, k int) domain.AnimationShot {
	return domain.AnimationShot{ShotID: id, Version: k, RenderPath: fmt.Sprintf("animation/v1/shots/%s_v%d.mp4", id, k),
		PreviewPath: fmt.Sprintf("animation/v1/shots/%s_v%d.png", id, k), DurationSeconds: 5,
		Timeline: domain.DocumentTimeline{Tracks: []domain.DocumentTrack{{ActionID: "ACT-001", TargetAssetID: "ASSET-A", Type: "translate", StartTimeSeconds: 0, EndTimeSeconds: 2}}}}
}

func srAnimation(version int, shots ...domain.AnimationShot) AnimationProductionRecord {
	return AnimationProductionRecord{ProjectID: srProject, Version: version, Status: AnimationRowLocked, Doc: domain.AnimationProduction{
		Version: version, Status: domain.AnimationLocked, Shots: shots,
		SourceVersions: domain.AnimationSourceVersions{AssetProduction: 1, MotionSpec: 2, Storyboard: 3},
		RenderSettings: domain.RenderSettings{Width: 1920, Height: 1080, FPS: 60}}}
}

func cleanMeasure() domain.ShotMeasurement {
	return domain.ShotMeasurement{DurationSeconds: 5, FPS: 60, Width: 1920, Height: 1080, HasVideo: true}
}

func newShotReviewDesk(t *testing.T) (*ShotReviewDesk, *shotReviewStore, *shotReviewRendering) {
	t.Helper()
	motion := domain.MotionSpec{Version: 2, Shots: []domain.MotionShot{
		{ShotID: "SH-001", DurationSeconds: 5, Actions: []domain.MotionAction{{ActionID: "ACT-001", StartTimeSeconds: 0, EndTimeSeconds: 2}}},
		{ShotID: "SH-002", DurationSeconds: 5, Actions: []domain.MotionAction{{ActionID: "ACT-001", StartTimeSeconds: 0, EndTimeSeconds: 2}}},
	}}
	store := &shotReviewStore{motions: []MotionRecord{{Version: 2, Doc: motion}}, productions: []AssetProductionRecord{{Version: 1}},
		animations: []AnimationProductionRecord{srAnimation(1, srAnimationShot("SH-001", 1), srAnimationShot("SH-002", 1))}}
	black := cleanMeasure()
	black.BlackSegments = []domain.TimeSegment{{Start: 0, End: 0.5}}
	rendering := &shotReviewRendering{
		storyboard: domain.StoryboardDocument{Version: 3, SourceVersions: domain.StoryboardSourceVersions{VisualConcept: 4}},
		measures: map[string]domain.ShotMeasurement{
			"/shared/p1/animation/v1/shots/SH-001_v1.mp4": cleanMeasure(),
			"/shared/p1/animation/v1/shots/SH-002_v1.mp4": black,
		}}
	desk := NewShotReviewDesk(store, rendering, domain.DefaultMeasureThresholds())
	desk.now = func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) }
	return desk, store, rendering
}

func TestShotReviewGateWithoutAnimationProduction(t *testing.T) {
	desk, store, _ := newShotReviewDesk(t)
	store.animations = nil
	ctx := context.Background()
	st, err := desk.State(ctx, srProject)
	if err != nil {
		t.Fatal(err)
	}
	if st.CanRun || st.RunBlocker != "Chưa chạy được: animation-production.json chưa chốt ở bước 16." || st.Status != ShotReviewStatusEmpty ||
		st.Inputs[0].State != ShotReviewInputMissing {
		t.Errorf("gate closed: %+v", st)
	}
	if _, err := desk.Refresh(ctx, srProject); !errors.Is(err, domain.ErrShotReviewInputsMissing) {
		t.Errorf("refresh without step 16: %v", err)
	}
	if store.draft != nil {
		t.Error("nothing is written when the gate is closed")
	}
}

func TestShotReviewRefreshPinsAndMeasures(t *testing.T) {
	desk, store, rendering := newShotReviewDesk(t)
	ctx := context.Background()
	st, err := desk.State(ctx, srProject)
	if err != nil || !st.CanRun || st.Inputs[3].Version != 4 {
		t.Fatalf("empty screen shows the chain it would pin: %+v %v", st, err)
	}
	if len(rendering.measured) != 0 {
		t.Fatal("reading the screen measures nothing")
	}
	st, err = desk.Refresh(ctx, srProject)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.ShotReviewSourceVersions{AnimationProduction: 1, MotionSpec: 2, Storyboard: 3, VisualConcept: 4, AssetProduction: 1}
	if store.draft.InputRefs != want || st.Status != ShotReviewStatusDraft || st.Version != 1 {
		t.Fatalf("pins %+v status %s", store.draft.InputRefs, st.Status)
	}
	if strings.Join(rendering.measured, ",") != "/shared/p1/animation/v1/shots/SH-001_v1.mp4,/shared/p1/animation/v1/shots/SH-002_v1.mp4" {
		t.Errorf("each shot measured once at its absolute path: %v", rendering.measured)
	}
	if len(st.Shots) != 2 || st.Shots[0].Measure == nil || st.Shots[0].Decision != domain.ShotPending ||
		st.Shots[0].VideoURL != "/v1/projects/p1/animation/v1/shots/SH-001_v1.mp4" || st.Shots[0].PreviewURL != "/v1/projects/p1/animation/v1/shots/SH-001_v1.png" {
		t.Fatalf("shots: %+v", st.Shots)
	}
	issues := st.Document.Issues
	if len(issues) != 1 || issues[0].IssueID != "SR-001" || issues[0].ShotID != "SH-002" || issues[0].Rule != domain.RVMBlack || issues[0].Source != domain.IssueSourceMachine {
		t.Fatalf("machine issue: %+v", issues)
	}
	if st.CanLock || st.PendingCount == 0 {
		t.Errorf("pending shots block the lock: %+v", st.Blockers)
	}

	// Refreshing again measures nothing new and adds no issue.
	rendering.measured = nil
	if st, err = desk.Refresh(ctx, srProject); err != nil || len(rendering.measured) != 0 || len(st.Document.Issues) != 1 {
		t.Errorf("second refresh: %v %v %+v", err, rendering.measured, st.Document.Issues)
	}
	// "Đo lại" measures the same render again: a measured entry, no new issue.
	if st, err = desk.Measure(ctx, srProject, "SH-002", st.Revision); err != nil {
		t.Fatal(err)
	}
	h := st.Document.Issues[0].History
	if len(st.Document.Issues) != 1 || h[len(h)-1].Event != domain.IssueMeasured || h[len(h)-1].Note != "máy đo vẫn thấy" {
		t.Errorf("measure again: %+v", st.Document.Issues)
	}
	if _, err := desk.Measure(ctx, srProject, "SH-404", st.Revision); !errors.Is(err, domain.ErrUnknownReviewShot) {
		t.Errorf("unknown shot: %v", err)
	}
	if _, err := desk.Measure(ctx, srProject, "SH-001", st.Revision-1); !errors.Is(err, domain.ErrShotReviewDraftChanged) {
		t.Errorf("old revision: %v", err)
	}
}

func TestShotReviewMeasureFailureIsKeptOnTheShot(t *testing.T) {
	desk, _, rendering := newShotReviewDesk(t)
	delete(rendering.measures, "/shared/p1/animation/v1/shots/SH-002_v1.mp4")
	st, err := desk.Refresh(context.Background(), srProject)
	if err != nil {
		t.Fatalf("a failed measurement does not fail the refresh: %v", err)
	}
	s := st.Shots[1]
	if s.Measure != nil || !strings.Contains(s.MeasureError, "rendering không đo được mp4 của shot") || !strings.Contains(s.MeasureError, "404") {
		t.Errorf("measure error: %+v", s)
	}
	if len(st.Document.Issues) != 0 {
		t.Errorf("no issue from a failed measurement: %+v", st.Document.Issues)
	}
}

func TestShotReviewMeasurementKeepsAnEditMadeMeanwhile(t *testing.T) {
	desk, store, rendering := newShotReviewDesk(t)
	ctx := context.Background()
	st, err := desk.Refresh(ctx, srProject)
	if err != nil {
		t.Fatal(err)
	}
	// While SH-001 is measured again, the Creator decides SH-002.
	rev := st.Revision
	rendering.onMeasure = func() {
		rendering.onMeasure = nil
		if _, err := desk.SetDecision(ctx, srProject, "SH-002", domain.ShotRevise, "", rev); err != nil {
			t.Fatal(err)
		}
	}
	if st, err = desk.Measure(ctx, srProject, "SH-001", rev); err != nil {
		t.Fatal(err)
	}
	if st.Shots[1].Decision != domain.ShotRevise || store.draft.Draft.Shots[0].Measure == nil {
		t.Errorf("both writes kept: %+v", st.Shots)
	}
}

func TestShotReviewDecideLockUnlock(t *testing.T) {
	desk, store, _ := newShotReviewDesk(t)
	ctx := context.Background()
	st, err := desk.Refresh(ctx, srProject)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := desk.SetDecision(ctx, srProject, "SH-001", domain.ShotApprove, "", st.Revision+5); !errors.Is(err, domain.ErrShotReviewDraftChanged) {
		t.Errorf("stale revision: %v", err)
	}
	if _, err := desk.SetDecision(ctx, srProject, "SH-002", domain.ShotApprove, "", st.Revision); !errors.Is(err, domain.ErrShotHasBlockingIssue) {
		t.Errorf("approve with the black-frame issue open: %v", err)
	}
	if _, err := desk.Lock(ctx, srProject, ""); err == nil {
		t.Fatal("lock with pending shots")
	} else {
		var le *domain.ShotReviewLockError
		if !errors.As(err, &le) || !strings.Contains(strings.Join(le.Blockers, " "), "chưa có quyết định") {
			t.Errorf("blockers: %v", err)
		}
	}
	if st, err = desk.SetDecision(ctx, srProject, "SH-001", domain.ShotApprove, "", st.Revision); err != nil {
		t.Fatal(err)
	}
	if st, err = desk.SetDecision(ctx, srProject, "SH-002", domain.ShotRevise, "khung đen", st.Revision); err != nil {
		t.Fatal(err)
	}
	if !st.Shots[0].CanApprove || st.Shots[1].CanApprove || strings.Join(st.Shots[1].OpenIssueIDs, ",") != "SR-001" {
		t.Errorf("cards: %+v", st.Shots)
	}
	if _, err := desk.Lock(ctx, srProject, ""); err == nil || !strings.Contains(err.Error(), "SR-001") {
		t.Fatalf("a major issue open blocks the lock: %v", err)
	}
	res, err := desk.RequestFix(ctx, srProject, "SH-002", []string{"SR-001"}, "Bỏ khung đen đầu shot.", st.Revision)
	if err != nil || res.Fix != (ShotFix{Step: 16, ShotID: "SH-002", Note: "Bỏ khung đen đầu shot."}) || res.State.Document.Issues[0].Status != domain.ShotIssueFixing {
		t.Fatalf("fix: %+v %v", res, err)
	}
	if st, err = desk.CloseIssue(ctx, srProject, "SR-001", "báo sai", res.State.Revision); err != nil {
		t.Fatal(err)
	}
	if !st.CanLock {
		t.Fatalf("revise shots do not block: %v", st.Blockers)
	}
	if st, err = desk.Lock(ctx, srProject, " xong "); err != nil {
		t.Fatal(err)
	}
	doc := store.locked[0].Doc
	if st.Status != ShotReviewStatusLocked || !st.CanContinue || doc.Status != domain.ShotReviewLocked || doc.ApprovalSummary.Note != "xong" ||
		strings.Join(doc.ApprovalSummary.ApprovedShots, ",") != "SH-001" || *doc.ApprovalSummary.ApprovedBy != "creator" || st.Versions[0].ApprovedCount != 1 {
		t.Fatalf("locked: %+v / %+v", st, doc.ApprovalSummary)
	}
	if _, err := desk.Refresh(ctx, srProject); !errors.Is(err, domain.ErrShotReviewLocked) {
		t.Errorf("refresh while locked: %v", err)
	}
	if _, err := desk.SetDecision(ctx, srProject, "SH-001", domain.ShotRevise, "", 0); !errors.Is(err, domain.ErrShotReviewLocked) {
		t.Errorf("edit while locked: %v", err)
	}
	got, err := desk.Document(ctx, srProject, 0, false)
	if err != nil || got.Version != 1 || got.Status != domain.ShotReviewLocked {
		t.Errorf("internal document: %+v %v", got, err)
	}
	if _, err := desk.Document(ctx, srProject, 0, true); !errors.Is(err, domain.ErrNoVersion) {
		t.Errorf("no draft to export: %v", err)
	}
	if _, err := desk.Unlock(ctx, srProject); err != nil {
		t.Fatal(err)
	}
	if store.draft.Version != 2 || len(store.draft.Draft.Issues) != 1 || len(store.draft.Draft.Issues[0].History) < 3 ||
		store.draft.NextIssueSeq != 2 || store.draft.Draft.Shots[0].Measure == nil {
		t.Errorf("unlock copies shots, measures, issues and history: %+v", store.draft)
	}
	if _, err := desk.Unlock(ctx, srProject); !errors.Is(err, domain.ErrShotReviewDraftExists) {
		t.Errorf("second unlock: %v", err)
	}
	if _, err := desk.Lock(ctx, srProject, ""); !errors.Is(err, domain.ErrNothingToLock) {
		t.Errorf("lock unchanged: %v", err)
	}
	draft, err := desk.Document(ctx, srProject, 0, true)
	if err != nil || draft.Status != domain.ShotReviewInReview || draft.ApprovalSummary == nil || draft.ApprovalSummary.ApprovedBy != nil {
		t.Errorf("draft export: %+v %v", draft, err)
	}
	if _, err := desk.Version(ctx, srProject, 9); !errors.Is(err, domain.ErrNoVersion) {
		t.Errorf("unknown version: %v", err)
	}
}

func TestShotReviewRefreshFollowsANewRender(t *testing.T) {
	desk, store, rendering := newShotReviewDesk(t)
	ctx := context.Background()
	st, err := desk.Refresh(ctx, srProject)
	if err != nil {
		t.Fatal(err)
	}
	if st, err = desk.SetDecision(ctx, srProject, "SH-001", domain.ShotApprove, "", st.Revision); err != nil {
		t.Fatal(err)
	}
	if st, err = desk.SetDecision(ctx, srProject, "SH-002", domain.ShotRevise, "", st.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = desk.RequestFix(ctx, srProject, "SH-002", []string{"SR-001"}, "bỏ khung đen", st.Revision); err != nil {
		t.Fatal(err)
	}
	// Step 16 renders SH-002 again and locks v2.
	sh2 := srAnimationShot("SH-002", 2)
	sh2.RenderPath = "animation/v2/shots/SH-002_v2.mp4"
	store.animations = append(store.animations, srAnimation(2, srAnimationShot("SH-001", 1), sh2))
	rendering.measures["/shared/p1/animation/v2/shots/SH-002_v2.mp4"] = cleanMeasure()
	if st, err = desk.State(ctx, srProject); err != nil {
		t.Fatal(err)
	}
	if st.Inputs[0].State != ShotReviewInputStale || st.ErrorCount == 0 || st.Shots[1].NewerRenderVersion == nil || *st.Shots[1].NewerRenderVersion != 2 ||
		st.Shots[0].NewerRenderVersion != nil {
		t.Fatalf("stale: %+v", st)
	}
	rendering.measured = nil
	if st, err = desk.Refresh(ctx, srProject); err != nil {
		t.Fatal(err)
	}
	if strings.Join(rendering.measured, ",") != "/shared/p1/animation/v2/shots/SH-002_v2.mp4" {
		t.Errorf("only the new render is measured: %v", rendering.measured)
	}
	if st.Shots[0].Decision != domain.ShotApprove || st.Shots[1].Decision != domain.ShotPending || st.Shots[1].RenderVersion != 2 {
		t.Errorf("decisions: %+v", st.Shots)
	}
	is := st.Document.Issues[0]
	h := is.History
	if is.Status != domain.ShotIssueFixing || h[len(h)-2].Event != domain.IssueRendered || h[len(h)-1].Note != "máy đo không còn thấy" {
		t.Errorf("issue after the new render: %+v", is)
	}
	found := false
	for _, c := range st.Checks {
		found = found || c.Code == domain.RVFixRendered
	}
	if !found {
		t.Errorf("fix rendered warning: %+v", st.Checks)
	}
}

func TestShotReviewRefreshRefusedWhileAIRuns(t *testing.T) {
	desk, _, _ := newShotReviewDesk(t)
	reg := NewRunRegistry(0)
	desk.WithRunRegistry(reg)
	ctx := context.Background()
	if _, err := desk.Refresh(ctx, srProject); err != nil {
		t.Fatal(err)
	}
	_, finish := reg.Scope(RunScopeShotReview).start(ctx, srProject, "SH-001")
	defer finish()
	if _, err := desk.Refresh(ctx, srProject); !errors.Is(err, domain.ErrUnitRunning) {
		t.Errorf("refresh while an AI turn runs: %v", err)
	}
	st, err := desk.State(ctx, srProject)
	if err != nil || strings.Join(st.ReviewRunning, ",") != "SH-001" || !strings.Contains(strings.Join(st.Blockers, " "), "đang chạy lượt AI") {
		t.Errorf("running shots: %+v %v", st, err)
	}
}

func TestShotReviewIssueCommands(t *testing.T) {
	desk, _, _ := newShotReviewDesk(t)
	ctx := context.Background()
	st, err := desk.Refresh(ctx, srProject)
	if err != nil {
		t.Fatal(err)
	}
	if st, err = desk.AddIssue(ctx, srProject, domain.ShotIssueInput{ShotID: "SH-001", Severity: "minor", Issue: "Chân trời trông như mặt cứng."}, st.Revision); err != nil {
		t.Fatal(err)
	}
	id := st.Document.Issues[1].IssueID
	if id != "SR-002" || st.Document.Issues[1].Source != domain.IssueSourceCreator {
		t.Fatalf("added: %+v", st.Document.Issues)
	}
	act := "Làm mềm mép."
	if st, err = desk.EditIssue(ctx, srProject, id, domain.ShotIssueEdit{Action: &act}, st.Revision); err != nil || st.Document.Issues[1].Action != act {
		t.Fatalf("edit: %v", err)
	}
	if _, err = desk.ReopenIssue(ctx, srProject, id, "", st.Revision); !errors.Is(err, domain.ErrShotIssueOpen) {
		t.Errorf("reopen open: %v", err)
	}
	stale := 0
	if _, err = desk.DeleteIssue(ctx, srProject, id, &stale); !errors.Is(err, domain.ErrShotReviewDraftChanged) {
		t.Errorf("delete with an old revision: %v", err)
	}
	if st, err = desk.DeleteIssue(ctx, srProject, id, nil); err != nil || len(st.Document.Issues) != 1 {
		t.Fatalf("delete: %v", err)
	}
	if _, err = desk.CloseIssue(ctx, srProject, "SR-404", "", st.Revision); !errors.Is(err, domain.ErrUnknownShotIssue) {
		t.Errorf("close unknown: %v", err)
	}
}
