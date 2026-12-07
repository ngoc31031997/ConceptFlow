package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

// reviewModels is a fake catalog that knows step 17.
type reviewModels struct{ fakeModels }

func (reviewModels) StepDefaultModel(_ context.Context, step string) (string, error) {
	if step != ShotReviewStep {
		return "", ErrLLMFailed
	}
	return "ollama", nil
}

func (reviewModels) StepChannel(_ context.Context, step string) (string, error) {
	if step != ShotReviewStep {
		return "", ErrLLMFailed
	}
	return "manual", nil
}

type shotReviewAIFixture struct {
	desk  *ShotReviewDesk
	store *shotReviewStore
	llm   *fakeLLM
	reg   *RunRegistry
}

// newShotReviewAI is the step 17 desk with a measured draft, the shipped
// prompts and a fake model whose replies the test queues.
func newShotReviewAI(t *testing.T) shotReviewAIFixture {
	t.Helper()
	desk, store, rendering := newShotReviewDesk(t)
	rendering.storyboard.Shots = []domain.DocumentShot{{ShotID: "SH-002",
		OnScreenText: []domain.ShotLabel{{Text: "chân trời sự kiện", Target: "ASSET-A", Style: "callout"}}}}
	llm := &fakeLLM{replies: map[string][]string{}}
	reg := NewRunRegistry(0)
	desk.WithAI(NewExternalAIProvider(llm, llm), seedPrompts{}, reviewModels{}, 0).WithRunRegistry(reg)
	if _, err := desk.Refresh(context.Background(), srProject); err != nil {
		t.Fatal(err)
	}
	return shotReviewAIFixture{desk: desk, store: store, llm: llm, reg: reg}
}

const shotReviewAIReply = `{"shot_id":"SH-002","issues":[{"severity":"major","issue":"SR-001: ACT-001 mờ đi.","action":"Đổi to_opacity của ACT-001."}]}`

// preview runs the turn as a capture run and returns what it would add.
func (f shotReviewAIFixture) preview(t *testing.T) json.RawMessage {
	t.Helper()
	f.llm.replies[domain.PromptRoleShotReview] = []string{shotReviewAIReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Review(WithExternalAI(context.Background(), capture), srProject, "SH-002", "xem kỹ nhãn"); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	return raw
}

func (f shotReviewAIFixture) apply(raw json.RawMessage) (*ShotReviewState, error) {
	paste := NewExternalAIRun(ExternalAIPaste, shotReviewAIReply).AfterPreview(raw)
	return f.desk.Review(WithExternalAI(context.Background(), paste), srProject, "SH-002", "xem kỹ nhãn")
}

func TestShotReviewAIPreviewsThenAddsOnlyIssues(t *testing.T) {
	f := newShotReviewAI(t)
	revision := f.store.draft.Revision
	raw := f.preview(t)
	var pv ShotReviewPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if pv.ShotID != "SH-002" || pv.RenderVersion != 1 || pv.Revision != revision || len(pv.Issues) != 1 {
		t.Fatalf("preview %+v", pv)
	}
	if len(f.store.draft.Draft.Issues) != 1 || f.store.draft.Revision != revision {
		t.Fatal("the preview must not write the draft")
	}
	prompt := f.llm.asked[0]
	if prompt.Step != ShotReviewStep || prompt.Model != "ollama" || !prompt.ExpectJSON || strings.Contains(prompt.System, "{{") {
		t.Fatalf("request: step %s model %s, system %s", prompt.Step, prompt.Model, prompt.System)
	}
	for _, want := range []string{
		"animation/v1/shots/SH-002_v1.mp4 — render v1 — animation-production v1 — 1920×1080 60 fps",
		domain.TimelineStageText(), domain.TimelineParamTableText(), domain.MeasureRulesText(domain.DefaultMeasureThresholds()),
		`"action_id":"ACT-001"`, "đoạn đen: 0–0.5 s", "SR-001 — RV-M-BLACK — major — mở — ",
		`"chân trời sự kiện" — bám ASSET-A — callout — chữ ≥ 28 px — 4 từ — hiện 0–5 s theo timeline (5 s), cần ≥ 1.5 s`,
		"xem kỹ nhãn",
	} {
		if !strings.Contains(prompt.System, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}

	st, err := f.apply(raw)
	if err != nil {
		t.Fatal(err)
	}
	issues := st.Document.Issues
	if len(issues) != 2 || issues[1].IssueID != "SR-002" || issues[1].Source != domain.IssueSourceAI || issues[1].Status != domain.ShotIssueOpen ||
		issues[1].RenderVersion != 1 || issues[1].History[0].By != "ai" || issues[0].Source != domain.IssueSourceMachine || len(issues[0].History) != 1 {
		t.Fatalf("issues %+v", issues)
	}
	if st.Shots[1].Decision != domain.ShotPending {
		t.Error("the AI decides nothing")
	}
	if len(f.reg.List(srProject)) != 0 {
		t.Error("the shot is freed after the turn")
	}
}

func TestShotReviewAIRefusesAMalformedReplyAndWritesNothing(t *testing.T) {
	f := newShotReviewAI(t)
	revision := f.store.draft.Revision
	f.llm.replies[domain.PromptRoleShotReview] = []string{`{"shot_id":"SH-001","issues":[]}`}
	if _, err := f.desk.Review(context.Background(), srProject, "SH-002", ""); !errors.Is(err, domain.ErrUnreadableReply) {
		t.Fatalf("want ErrUnreadableReply, got %v", err)
	}
	if f.store.draft.Revision != revision || len(f.store.draft.Draft.Issues) != 1 {
		t.Error("nothing is written")
	}
}

func TestShotReviewAIApplyChecksTheRulesAgain(t *testing.T) {
	ctx := context.Background()
	f := newShotReviewAI(t)
	raw := f.preview(t)
	if _, err := f.desk.SetDecision(ctx, srProject, "SH-001", domain.ShotRevise, "", f.store.draft.Revision); err != nil {
		t.Fatal(err)
	}
	// The fake store keeps the revision itself; a write by another request moves it.
	f.store.draft.Revision++
	if _, err := f.apply(raw); !errors.Is(err, domain.ErrShotReviewChangedSincePreview) {
		t.Fatalf("a draft written since: %v", err)
	}
	raw = f.preview(t)
	f.store.animations = append(f.store.animations, srAnimation(2, srAnimationShot("SH-001", 1), srAnimationShot("SH-002", 2)))
	if _, err := f.apply(raw); !errors.Is(err, domain.ErrShotReviewInputsOutdated) {
		t.Fatalf("a newer animation-production: %v", err)
	}
	if _, err := f.desk.Review(ctx, srProject, "SH-002", ""); !errors.Is(err, domain.ErrShotReviewInputsOutdated) {
		t.Fatalf("a new turn: %v", err)
	}
	if len(f.store.draft.Draft.Issues) != 1 {
		t.Error("nothing is added")
	}
}

func TestShotReviewAIGates(t *testing.T) {
	ctx := context.Background()
	f := newShotReviewAI(t)
	if _, err := f.desk.Review(ctx, srProject, "SH-404", ""); !errors.Is(err, domain.ErrUnknownReviewShot) {
		t.Errorf("unknown shot: %v", err)
	}
	_, done := f.reg.Scope(RunScopeShotReview).start(ctx, srProject, "SH-002")
	var busy *domain.UnitRunningError
	if _, err := f.desk.Review(ctx, srProject, "SH-002", ""); !errors.As(err, &busy) {
		t.Errorf("running shot: %v", err)
	}
	done()
	f.store.draft = nil
	if _, err := f.desk.Review(ctx, srProject, "SH-002", ""); !errors.Is(err, domain.ErrShotReviewNoDraft) {
		t.Errorf("no draft: %v", err)
	}
	if len(f.llm.calls) != 0 {
		t.Error("no refused turn reaches the model")
	}
}

func TestShotReviewModelAndChannel(t *testing.T) {
	ctx := context.Background()
	f := newShotReviewAI(t)
	st, err := f.desk.State(ctx, srProject)
	if err != nil || st.Model != "" || st.DefaultModel != "ollama" || st.Channel != "manual" || len(st.Models) != 2 {
		t.Fatalf("%+v %v", st, err)
	}
	if st, err = f.desk.SetModel(ctx, srProject, "deepseek-chat"); err != nil || st.Model != "deepseek-chat" {
		t.Fatalf("%v", err)
	}
	if _, err := f.desk.SetModel(ctx, srProject, "nope"); !errors.Is(err, ErrUnknownModel) {
		t.Errorf("unknown model: %v", err)
	}
}
