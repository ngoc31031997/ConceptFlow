package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// fakeAnimaticStore keeps step 14's rows and builds in memory, over the
// locked motion-spec and visual concept of fakeMotionStore.
type fakeAnimaticStore struct {
	*fakeMotionStore
	reviews []AnimaticRecord
	builds  []domain.AnimaticBuild
	model   string
}

func cloneAnimatic(r AnimaticRecord) AnimaticRecord {
	raw, _ := json.Marshal(r)
	var out AnimaticRecord
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *fakeAnimaticStore) AnimaticDraft(context.Context, string) (AnimaticRecord, error) {
	for _, r := range s.reviews {
		if r.Status == domain.AnimaticRowDraft {
			return cloneAnimatic(r), nil
		}
	}
	return AnimaticRecord{}, domain.ErrReviewNoDraft
}
func (s *fakeAnimaticStore) AnimaticVersions(context.Context, string) ([]AnimaticRecord, error) {
	var out []AnimaticRecord
	for _, r := range s.reviews {
		if r.Status == domain.AnimaticRowLocked {
			out = append(out, r)
		}
	}
	return out, nil
}
func (s *fakeAnimaticStore) AnimaticVersion(_ context.Context, _ string, n int) (AnimaticRecord, error) {
	for _, r := range s.reviews {
		if r.Status == domain.AnimaticRowLocked && r.Version == n {
			return cloneAnimatic(r), nil
		}
	}
	return AnimaticRecord{}, domain.ErrNoVersion
}
func (s *fakeAnimaticStore) InsertAnimaticDraft(_ context.Context, rec AnimaticRecord) error {
	for _, r := range s.reviews {
		if r.Status == domain.AnimaticRowDraft || r.Version == rec.Version {
			return domain.ErrReviewDraftExists
		}
	}
	rec.Status, rec.Revision = domain.AnimaticRowDraft, 0
	s.reviews = append(s.reviews, cloneAnimatic(rec))
	return nil
}
func (s *fakeAnimaticStore) SaveAnimaticDraft(_ context.Context, rec AnimaticRecord) error {
	for i, r := range s.reviews {
		if r.Status == domain.AnimaticRowDraft {
			if r.Revision != rec.Revision {
				return domain.ErrReviewDraftChanged
			}
			rec.Status, rec.Revision = domain.AnimaticRowDraft, r.Revision+1
			s.reviews[i] = cloneAnimatic(rec)
			return nil
		}
	}
	return domain.ErrReviewDraftChanged
}
func (s *fakeAnimaticStore) LockAnimaticDraft(_ context.Context, rec AnimaticRecord) error {
	for i, r := range s.reviews {
		if r.Status == domain.AnimaticRowDraft && r.Revision == rec.Revision {
			rec.Status = domain.AnimaticRowLocked
			s.reviews[i] = cloneAnimatic(rec)
			return nil
		}
	}
	return domain.ErrReviewDraftChanged
}
func (s *fakeAnimaticStore) LatestAnimaticBuild(context.Context, string) (domain.AnimaticBuild, error) {
	if len(s.builds) == 0 {
		return domain.AnimaticBuild{}, domain.ErrUnknownBuild
	}
	return s.builds[len(s.builds)-1], nil
}
func (s *fakeAnimaticStore) AnimaticBuild(_ context.Context, _ string, n int) (domain.AnimaticBuild, error) {
	for _, b := range s.builds {
		if b.BuildNo == n {
			return b, nil
		}
	}
	return domain.AnimaticBuild{}, domain.ErrUnknownBuild
}
func (s *fakeAnimaticStore) InsertAnimaticBuild(_ context.Context, _ string, plan func(int) (domain.AnimaticPlan, error), refs domain.AnimaticBuildRefs) (domain.AnimaticBuild, error) {
	n := len(s.builds) + 1
	p, err := plan(n)
	if err != nil {
		return domain.AnimaticBuild{}, err
	}
	b := domain.AnimaticBuild{BuildNo: n, Status: domain.BuildPending, Plan: p, InputRefs: refs, RequestedAt: animaticNow}
	s.builds = append(s.builds, b)
	return b, nil
}
func (s *fakeAnimaticStore) FinishAnimaticBuild(_ context.Context, _ string, n int, r domain.AnimaticBuildResult) error {
	for i, b := range s.builds {
		if b.BuildNo == n {
			if b.Status != domain.BuildPending && b.Status != domain.BuildRunning {
				return domain.ErrBuildFinished
			}
			at := animaticNow
			b.Status, b.AnimaticPath, b.VoiceoverTempPath, b.DurationSeconds, b.Error, b.FinishedAt = r.Status, r.AnimaticPath, r.VoiceoverTempPath, r.DurationSeconds, r.Error, &at
			s.builds[i] = b
			return nil
		}
	}
	return domain.ErrUnknownBuild
}
func (s *fakeAnimaticStore) AnimaticModel(context.Context, string) (string, error) {
	return s.model, nil
}
func (s *fakeAnimaticStore) SetAnimaticModel(_ context.Context, _ string, m string) error {
	s.model = m
	return nil
}

// fakeVoice answers authoring-service's voice-lines/ensure from a table of lines.
type fakeVoice struct {
	lines map[string]domain.VoiceLineState
	asked []VoiceRequest
}

func (f *fakeVoice) EnsureVoice(_ context.Context, _ string, req VoiceRequest) (domain.VoiceReport, error) {
	f.asked = append(f.asked, req)
	out := domain.VoiceReport{VoiceID: "vi-VN-HoaiMyNeural"}
	for _, id := range req.LineIDs {
		l, ok := f.lines[id]
		if !ok {
			l = domain.VoiceLineState{LineID: id, State: "none"}
		}
		if !req.ReportOnly && l.State != domain.VoiceReady {
			l.State = domain.VoicePending
			f.lines[id] = l
		}
		out.Lines = append(out.Lines, l)
	}
	return out, nil
}

type fakeBuilds struct {
	requests []int
	err      error
}

func (f *fakeBuilds) RequestAnimatic(_ context.Context, _ string, n int, _ domain.AnimaticPlan) error {
	f.requests = append(f.requests, n)
	return f.err
}

var animaticNow = time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)

type animaticRig struct {
	desk   *AnimaticReviewDesk
	store  *fakeAnimaticStore
	voice  *fakeVoice
	builds *fakeBuilds
	llm    *fakeLLM
}

func lockedMotion() MotionRecord {
	doc := domain.NewMotionSpec(project, 2)
	doc.Status = domain.MotionDocLocked
	doc.SourceVersions = domain.MotionSourceVersions{Storyboard: 1, Script: 1}
	doc.Timing = domain.MotionTiming{TotalPlannedSeconds: 8}
	doc.Shots = []domain.MotionShot{
		{ShotID: "SH-001", BeatID: "b1", UnitID: "VP-001", FramePath: "storyboard/v1/SH-001.png", ScriptRefs: []string{"b1.1"}, DurationSeconds: 5,
			Actions:       []domain.MotionAction{{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "translate", Description: "đi", EndTimeSeconds: 2, Easing: "linear"}},
			TransitionOut: &domain.ShotTransition{Type: "cut", TargetShotID: "SH-002"}},
		{ShotID: "SH-002", BeatID: "b2", UnitID: "VP-002", FramePath: "storyboard/v1/SH-002.png", ScriptRefs: []string{"b2.1"}, DurationSeconds: 3, IsStatic: true},
	}
	return MotionRecord{ProjectID: project, Version: 2, Status: domain.MotionRowLocked, Doc: doc}
}

func newAnimaticRig(t *testing.T) *animaticRig {
	t.Helper()
	m := newMotionRig(t)
	m.store.rows = []MotionRecord{lockedMotion()}
	store := &fakeAnimaticStore{fakeMotionStore: m.store}
	voice := &fakeVoice{lines: map[string]domain.VoiceLineState{
		"b1.1": {LineID: "b1.1", State: domain.VoiceReady, AudioPath: "/shared/p1/audio/b1-1.wav", DurationSeconds: 3},
		"b2.1": {LineID: "b2.1", State: domain.VoiceReady, AudioPath: "/shared/p1/audio/b2-1.wav", DurationSeconds: 2},
	}}
	builds := &fakeBuilds{}
	llm := &fakeLLM{replies: map[string][]string{}}
	desk := NewAnimaticReviewDesk(store, m.board, &fakeAuthoring{v: lockedScript(t, 1, "C")}, voice, builds).
		WithRunRegistry(m.reg).WithAI(NewExternalAIProvider(llm, llm), motionPrompts{}, animaticModels{}, 0)
	desk.now = func() time.Time { return animaticNow }
	if _, err := desk.Refresh(context.Background(), project); err != nil {
		t.Fatal(err)
	}
	return &animaticRig{desk: desk, store: store, voice: voice, builds: builds, llm: llm}
}

type animaticModels struct{}

func (animaticModels) Models(context.Context) ([]ModelOption, error) {
	return []ModelOption{{ID: "ollama", Label: "Ollama", Local: true}}, nil
}
func (animaticModels) StepDefaultModel(_ context.Context, step string) (string, error) {
	if step != AnimaticStep {
		return "", ErrLLMFailed
	}
	return "ollama", nil
}

// built builds the animatic and reports it ready.
func (r *animaticRig) built(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := r.desk.Build(ctx, project); err != nil {
		t.Fatal(err)
	}
	n := len(r.store.builds)
	err := r.desk.BuildResult(ctx, project, n, domain.AnimaticBuildResult{Status: domain.BuildReady,
		AnimaticPath: "/shared/" + project + "/animatic/animatic-v1.mp4", VoiceoverTempPath: "/shared/" + project + "/animatic/voiceover-temp-v1.wav", DurationSeconds: 8})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAnimaticRefreshPinsTheLockedMotionSpecAndItsInputs(t *testing.T) {
	r := newAnimaticRig(t)
	st, err := r.desk.State(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != AnimaticStatusDraft || st.Document.SourceVersions != (domain.AnimaticSourceVersions{MotionSpec: 2, Storyboard: 1, Script: 1, VisualConcept: 1}) {
		t.Fatalf("draft pins %+v", st.Document.SourceVersions)
	}
	voice := st.Inputs[len(st.Inputs)-1]
	if voice.State != AnimaticVoiceReady || *voice.LinesReady != 2 || *voice.LinesTotal != 2 || voice.VoiceID == "" {
		t.Errorf("voice box = %+v", voice)
	}
	if !st.CanBuild || codesOf(st.Checks) != "AR-NO-ANIMATIC,AR-DECISION" {
		t.Errorf("can build %v, checks %s", st.CanBuild, codesOf(st.Checks))
	}
	for _, req := range r.voice.asked {
		if !req.ReportOnly {
			t.Error("reading the screen must not ask for any reading")
		}
	}
}

func codesOf(checks []domain.AnimaticCheck) string {
	out := []string{}
	for _, c := range checks {
		out = append(out, c.Code)
	}
	return strings.Join(out, ",")
}

func TestAnimaticRefreshNeedsALockedMotionSpec(t *testing.T) {
	m := newMotionRig(t)
	store := &fakeAnimaticStore{fakeMotionStore: m.store}
	desk := NewAnimaticReviewDesk(store, m.board, &fakeAuthoring{v: lockedScript(t, 1, "C")}, &fakeVoice{lines: map[string]domain.VoiceLineState{}}, &fakeBuilds{})
	if _, err := desk.Refresh(context.Background(), project); !errors.Is(err, domain.ErrReviewInputsMissing) {
		t.Errorf("no locked motion-spec should be inputs missing, got %v", err)
	}
}

func TestAnimaticBuildHandsThePlanOverAndTheResultBecomesTheAnimatic(t *testing.T) {
	r := newAnimaticRig(t)
	ctx := context.Background()
	st, err := r.desk.Build(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.builds.requests) != 1 || st.Build == nil || st.Build.Status != domain.BuildPending || st.CanBuild {
		t.Fatalf("requests %v, build %+v, can build %v", r.builds.requests, st.Build, st.CanBuild)
	}
	if _, err := r.desk.Build(ctx, project); !errors.Is(err, domain.ErrBuildRunning) {
		t.Errorf("a second build while one runs should be refused, got %v", err)
	}
	err = r.desk.BuildResult(ctx, project, 1, domain.AnimaticBuildResult{Status: domain.BuildReady,
		AnimaticPath: "/shared/" + project + "/animatic/animatic-v1.mp4", VoiceoverTempPath: "/shared/" + project + "/animatic/voiceover-temp-v1.wav", DurationSeconds: 8})
	if err != nil {
		t.Fatal(err)
	}
	st, _ = r.desk.State(ctx, project)
	a := st.Document.Animatic
	if a == nil || a.AnimaticPath != "animatic/animatic-v1.mp4" || a.TargetDurationSeconds != 8 || a.BuildNo != 1 || len(a.Shots) != 2 || a.Shots[1].StartSeconds != 5 {
		t.Fatalf("animatic = %+v", a)
	}
	if codesOf(st.Checks) != "AR-DECISION" {
		t.Errorf("after a fresh build only the decision is missing, got %s", codesOf(st.Checks))
	}
	if err := r.desk.BuildResult(ctx, project, 1, domain.AnimaticBuildResult{Status: domain.BuildFailed}); !errors.Is(err, domain.ErrBuildFinished) {
		t.Errorf("a second outcome for one build should be refused, got %v", err)
	}
}

func TestAnimaticBuildRefusesWithoutVoiceAndRecordsAFailedHandOver(t *testing.T) {
	r := newAnimaticRig(t)
	ctx := context.Background()
	r.voice.lines["b2.1"] = domain.VoiceLineState{LineID: "b2.1", State: domain.VoiceRunning}
	if _, err := r.desk.Build(ctx, project); !errors.Is(err, domain.ErrVoiceNotReady) {
		t.Fatalf("a line still being read should block the build, got %v", err)
	}
	st, _ := r.desk.State(ctx, project)
	if st.CanBuild || st.Inputs[len(st.Inputs)-1].State != AnimaticVoiceReading {
		t.Errorf("the voice box should say reading and block the build, got %+v", st.Inputs[len(st.Inputs)-1])
	}

	r.voice.lines["b2.1"] = domain.VoiceLineState{LineID: "b2.1", State: domain.VoiceReady, AudioPath: "/shared/p1/audio/b2-1.wav", DurationSeconds: 2}
	r.builds.err = errors.New("orchestrator down")
	if _, err := r.desk.Build(ctx, project); !errors.Is(err, domain.ErrBuildRequestFailed) {
		t.Fatalf("a refused hand-over should be reported, got %v", err)
	}
	if b := r.store.builds[0]; b.Status != domain.BuildFailed || !strings.Contains(b.Error, "orchestrator down") {
		t.Errorf("the build should be recorded failed, got %+v", b)
	}
}

func TestAnimaticVoiceAsksForTheMissingLines(t *testing.T) {
	r := newAnimaticRig(t)
	delete(r.voice.lines, "b2.1")
	if _, err := r.desk.Voice(context.Background(), project, true); err != nil {
		t.Fatal(err)
	}
	var asked *VoiceRequest
	for i := range r.voice.asked {
		if !r.voice.asked[i].ReportOnly {
			asked = &r.voice.asked[i]
		}
	}
	if asked == nil || !asked.Force || asked.ScriptVersion != 1 || strings.Join(asked.LineIDs, ",") != "b1.1,b2.1" {
		t.Errorf("voice should ask for the lines of the pinned script, got %+v", asked)
	}
}

func TestAStaleAnimaticBlocksTheLockUntilBuiltAgain(t *testing.T) {
	r := newAnimaticRig(t)
	ctx := context.Background()
	r.built(t)
	r.voice.lines["b1.1"] = domain.VoiceLineState{LineID: "b1.1", State: domain.VoiceReady, AudioPath: "/shared/p1/audio/b1-1-new.wav", DurationSeconds: 3}
	st, _ := r.desk.State(ctx, project)
	if !strings.Contains(codesOf(st.Checks), "AR-STALE") {
		t.Errorf("a line read again should make the animatic stale, got %s", codesOf(st.Checks))
	}
	if _, err := r.desk.Review(ctx, project, ""); !errors.Is(err, domain.ErrAnimaticStale) {
		t.Errorf("the AI should not review a stale animatic, got %v", err)
	}
}

func TestAnimaticIssuesDecisionLockAndUnlock(t *testing.T) {
	r := newAnimaticRig(t)
	ctx := context.Background()
	r.built(t)
	st, err := r.desk.AddIssue(ctx, project, domain.AnimaticIssueInput{Severity: domain.IssueMajor, Category: "clarity", ShotIDs: []string{"SH-002"}, Description: "Nhanh."})
	if err != nil {
		t.Fatal(err)
	}
	if st.Document.Issues[0].IssueID != "ANI-001" || st.Document.Issues[0].Source != domain.IssueSourceCreator {
		t.Fatalf("issue = %+v", st.Document.Issues[0])
	}
	if st, err = r.desk.SetDecision(ctx, project, domain.AnimaticApprove); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(codesOf(st.Checks), "AR-OPEN-MAJOR") || st.CanLock {
		t.Fatalf("an open major issue should block approval, got %s", codesOf(st.Checks))
	}
	var lockErr *domain.AnimaticLockError
	if _, err := r.desk.Lock(ctx, project, ""); !errors.As(err, &lockErr) {
		t.Fatalf("the lock should name its blockers, got %v", err)
	}
	if _, err := r.desk.UpdateIssue(ctx, project, "ANI-001", domain.AnimaticIssueInput{Severity: domain.IssueMajor, Category: "clarity",
		ShotIDs: []string{"SH-002"}, Description: "Nhanh."}, domain.IssueResolved); err != nil {
		t.Fatal(err)
	}
	st, err = r.desk.Lock(ctx, project, "")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != AnimaticStatusLocked || !st.CanContinue || st.Document.Approval == nil || st.Document.Approval.Note != "Duyệt tiền kỳ" {
		t.Fatalf("locked with approve should open step 15, got %+v", st)
	}
	doc, err := r.desk.Document(ctx, project, 0, false)
	if err != nil || doc.Status != domain.AnimaticDocLocked || *doc.Decision != domain.AnimaticApprove {
		t.Fatalf("document = %+v %v", doc, err)
	}

	st, err = r.desk.Unlock(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != 2 || st.Document.Decision != nil || st.Document.Approval != nil || len(st.Document.Issues) != 1 || !st.CanContinue {
		t.Errorf("unlock should copy the issues, clear the decision and keep the locked v1 for step 15, got %+v", st)
	}
	if _, err := r.desk.DeleteIssue(ctx, project, "ANI-009"); !errors.Is(err, domain.ErrUnknownIssue) {
		t.Errorf("an unknown issue should be refused, got %v", err)
	}
	if _, err := r.desk.SetDecision(ctx, project, "maybe"); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("an unknown decision should be refused, got %v", err)
	}
}

const animaticReply = `{"summary":"Mạch rõ, đoạn cuối nhanh.","issues":[{"severity":"minor","category":"pacing","shot_ids":["SH-002"],"description":"SH-002 hết trước khi câu b2.1 ngấm.","recommended_action":"Giữ SH-002 thêm.","fix_step":13},{"severity":"minor","category":"clarity","shot_ids":["SH-009"],"description":"Không rõ.","recommended_action":"Thêm nhãn.","fix_step":null}]}`

func TestAnimaticReviewPreviewsThenAddsTheIssues(t *testing.T) {
	r := newAnimaticRig(t)
	ctx := context.Background()
	r.built(t)
	r.llm.replies[domain.PromptRoleAnimaticReview] = []string{animaticReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := r.desk.Review(WithExternalAI(ctx, capture), project, ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	var pv AnimaticReviewPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if len(pv.Issues) != 2 || len(pv.Issues[1].UnknownShots) != 1 || pv.BuildNo != 1 {
		t.Fatalf("preview = %+v", pv)
	}
	req := r.llm.asked[len(r.llm.asked)-1]
	if req.Role != domain.PromptRoleAnimaticReview || req.Step != AnimaticStep || strings.Contains(req.System, "{{") {
		t.Fatalf("the turn is asked as %+v", req.Role)
	}
	prompt := req.System
	for _, want := range []string{"SH-001 — beat b1 — VP-001 — 0–5 (5)", "b1.1 — 0–3 — SH-001", "thời lượng animatic 8 · mục tiêu 8"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt should carry %q", want)
		}
	}

	r.llm.replies[domain.PromptRoleAnimaticReview] = []string{animaticReply}
	st, err := r.desk.Review(ctx, project, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Document.Issues) != 2 || st.Document.Issues[0].Source != domain.IssueSourceAI || st.Document.Animatic.Summary != "Mạch rõ, đoạn cuối nhanh." {
		t.Fatalf("applied review = %+v", st.Document)
	}
	if !strings.Contains(codesOf(st.Checks), "AR-SHOT-REF") {
		t.Errorf("an issue on a shot the motion-spec lacks should be reported, got %s", codesOf(st.Checks))
	}
}
