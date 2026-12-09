package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

// finalQCModels is a fake catalog that knows step 20.
type finalQCModels struct{ fakeModels }

func (finalQCModels) StepDefaultModel(_ context.Context, step string) (string, error) {
	if step != FinalQCStep {
		return "", ErrLLMFailed
	}
	return "ollama", nil
}

func (finalQCModels) StepChannel(_ context.Context, step string) (string, error) {
	if step != FinalQCStep {
		return "", ErrLLMFailed
	}
	return "extension", nil
}

// fqScripts is a latest locked script the test can move on.
type fqScripts struct{ v domain.ScriptVersion }

func (s *fqScripts) LatestScriptVersion(context.Context, string) (domain.ScriptVersion, error) {
	return s.v, nil
}

// fqContentScript is locked script version: one beat with the two lines the
// edit-manifest narrates, a fact with its source and a hypothesis without.
func fqContentScript(t *testing.T, version int) domain.ScriptVersion {
	t.Helper()
	parts := []domain.ScriptVersionPart{}
	for _, p := range []struct {
		key string
		v   any
	}{
		{"brief", domain.Brief{LearningObjectives: []string{"hiểu A", " "}, Avoid: []string{"nói B chắc chắn"}}},
		{"facts", []map[string]any{
			{"ID": "F01", "type": "fact", "claim_vi": "A là thật", "source_title": "Sách A", "publisher": "NXB", "year": "2020",
				"url": "https://example.org/a", "quote": "A thật", "confidence": "high", "note": "", "must": true, "keep": true},
			{"ID": "F02", "type": "hypothesis", "claim_vi": "B có thể đúng", "confidence": "", "note": "chưa kiểm chứng", "keep": true},
		}},
		{"story", map[string]domain.StoryField{"question": {Text: "vì sao?"}, "payoff": {Text: "vì A"}}},
		{"order", []string{"b1"}},
		{"beat:b1", map[string]any{"title": "Mở"}},
		{"script:b1", map[string]any{"lines": []domain.Line{{ID: "b1.1", Text: "A là thật", Facts: []string{"F01"}}, {ID: "b1.2", Text: "Vậy đó"}}}},
		{"handoff:b1", domain.Handoff{}},
		{"glossary", map[string]any{"terms": []domain.GlossaryTerm{}}},
	} {
		raw, err := json.Marshal(p.v)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		parts = append(parts, domain.ScriptVersionPart{Key: p.key, SHA: hex.EncodeToString(sum[:]), Content: raw})
	}
	return domain.ScriptVersion{ProjectID: "p1", Version: version, Parts: parts}
}

const finalQCContentReply = `{"central_question":{"verdict":"answered","line_ids":["b1.1"],"reason":"Câu b1.1 nói A."},` +
	`"claims":[{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A là thật","fact_ids":["F01"],"verdict":"match","reason":""},` +
	`{"claim_id":"CL-02","line_ids":["b1.2"],"text":"Vậy đó","fact_ids":[],"verdict":"unsupported","reason":"Không dữ kiện nào nói."}]}`

type finalQCAIFixture struct {
	desk    *FinalQCDesk
	store   *fqStore
	scripts *fqScripts
	llm     *fakeLLM
	reg     *RunRegistry
}

// newFinalQCAI is the step 20 desk with a measured draft whose Creator items
// are all ticked pass, the shipped prompts and a fake model whose replies the
// test queues. No real model is called.
func newFinalQCAI(t *testing.T) finalQCAIFixture {
	t.Helper()
	d, store, _, _ := fqDesk(t)
	scripts := &fqScripts{v: fqContentScript(t, 4)}
	d.authoring = scripts
	llm := &fakeLLM{replies: map[string][]string{}}
	reg := NewRunRegistry(0)
	d.WithAI(NewExternalAIProvider(llm, llm), seedPrompts{}, finalQCModels{}, 0).WithRunRegistry(reg)
	fqReady(t, d, store)
	return finalQCAIFixture{desk: d, store: store, scripts: scripts, llm: llm, reg: reg}
}

const fqNote = "xem kỹ F02"

// preview runs the turn as a capture run and returns what it would write.
func (f finalQCAIFixture) preview(t *testing.T) json.RawMessage {
	t.Helper()
	f.llm.replies[domain.PromptRoleFinalQCContent] = []string{finalQCContentReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.ReviewContent(WithExternalAI(context.Background(), capture), "p1", fqNote); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	return raw
}

func (f finalQCAIFixture) apply(raw json.RawMessage) (*FinalQCState, error) {
	paste := NewExternalAIRun(ExternalAIPaste, finalQCContentReply).AfterPreview(raw)
	return f.desk.ReviewContent(WithExternalAI(WithRunID(context.Background(), "run-1"), paste), "p1", " "+fqNote+" ")
}

func (f finalQCAIFixture) draft() *FinalQCRecord { return f.store.draftRow() }

func TestFinalQCContentReviewPreviewsThenWritesOnlyTheSuggestion(t *testing.T) {
	f := newFinalQCAI(t)
	before := *f.draft()
	raw := f.preview(t)
	var pv FinalQCContentPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	wantHash := domain.FinalQCContentInputHash(f.scripts.v, fqNote)
	if pv.CentralQuestion.Question != "vì sao?" || pv.CentralQuestion.Verdict != domain.FQQuestionAnswered || len(pv.Claims) != 2 ||
		pv.Counts != (domain.FinalQCClaimCounts{Match: 1, Unsupported: 1}) || pv.ScriptVersion != 4 || pv.InputHash != wantHash || pv.Revision != before.Revision {
		t.Fatalf("preview %+v", pv)
	}
	if d := f.draft(); d.Revision != before.Revision || d.Draft.ContentReview != nil {
		t.Fatal("the preview must not write the draft")
	}

	prompt := f.llm.asked[0]
	if prompt.Step != FinalQCStep || prompt.Role != domain.PromptRoleFinalQCContent || prompt.Model != "ollama" || !prompt.ExpectJSON ||
		strings.Contains(prompt.System, "{{") || prompt.User != userTurnNudge {
		t.Fatalf("request: step %s role %s model %s, system %s", prompt.Step, prompt.Role, prompt.Model, prompt.System)
	}
	for _, want := range []string{
		"## CÂU HỎI TRUNG TÂM\nvì sao?\n",
		"## CÂU TRẢ LỜI CỐT LÕI ĐÃ DUYỆT\nvì A\n",
		"## NGƯỜI XEM CẦN HIỂU\n- hiểu A\n",
		"## VIDEO KHÔNG ĐƯỢC NÓI\n- nói B chắc chắn\n",
		"F01 [sự thật · high] A là thật\n  nguồn: Sách A · NXB · 2020\n  trích: «A thật»\nF02 [giả thuyết] B có thể đúng\n  (ghi chú: chưa kiểm chứng)\n",
		"— b1 —\nb1.1 [F01] A là thật\nb1.2 [] Vậy đó\n",
		"## GHI CHÚ CỦA CREATOR CHO LẦN NÀY\n" + fqNote + "\n",
	} {
		if !strings.Contains(prompt.System, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt.System, "https://example.org/a") {
		t.Error("the fact's url is left out")
	}

	st, err := f.apply(raw)
	if err != nil {
		t.Fatal(err)
	}
	cr := f.draft().Draft.ContentReview
	if cr == nil || cr.RunID != "run-1" || cr.ScriptVersion != 4 || cr.InputHash != wantHash || cr.Note != fqNote || !cr.AppliedAt.Equal(fqTestNow) ||
		cr.CentralQuestion.Question != "vì sao?" || len(cr.Claims) != 2 || cr.Counts.Unsupported != 1 {
		t.Fatalf("content review %+v", cr)
	}
	for _, id := range []string{"C-01", "C-02"} {
		if got, was := f.draft().Draft.Items[id], before.Draft.Items[id]; got != was {
			t.Errorf("%s changed: %+v → %+v", id, was, got)
		}
	}
	for _, c := range st.Checks {
		if c.Code == domain.FQAINotRun || c.Code == domain.FQAIStale {
			t.Errorf("an applied, current suggestion: %+v", c)
		}
	}
	if st.Document.ContentReview == nil || len(f.reg.List("p1")) != 0 {
		t.Error("the document carries the suggestion and the video is freed after the turn")
	}
}

func TestFinalQCContentReviewRefusesAMalformedReplyAndWritesNothing(t *testing.T) {
	f := newFinalQCAI(t)
	revision := f.draft().Revision
	for _, reply := range []string{
		`{"central_question":{"verdict":"answered","line_ids":[],"reason":""},"claims":[{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":["F09"],"verdict":"check","reason":"x"}]}`,
		`{"central_question":{"verdict":"answered","line_ids":[],"reason":""},"claims":[],"counts":{"match":0}}`,
	} {
		f.llm.replies[domain.PromptRoleFinalQCContent] = []string{reply}
		if _, err := f.desk.ReviewContent(context.Background(), "p1", ""); !errors.Is(err, domain.ErrUnreadableReply) {
			t.Fatalf("want ErrUnreadableReply, got %v", err)
		}
	}
	if d := f.draft(); d.Revision != revision || d.Draft.ContentReview != nil {
		t.Error("nothing is written")
	}
}

func TestFinalQCContentReviewApplyChecksAgain(t *testing.T) {
	ctx := context.Background()
	f := newFinalQCAI(t)
	raw := f.preview(t)
	f.store.rows[f.draft().Version].Revision++
	if _, err := f.apply(raw); !errors.Is(err, domain.ErrFinalQCChangedSincePreview) {
		t.Fatalf("a draft written since: %v", err)
	}
	raw = f.preview(t)
	paste := NewExternalAIRun(ExternalAIPaste, finalQCContentReply).AfterPreview(raw)
	if _, err := f.desk.ReviewContent(WithExternalAI(ctx, paste), "p1", "ghi chú khác"); !errors.Is(err, domain.ErrFinalQCChangedSincePreview) {
		t.Fatalf("another note than the preview's: %v", err)
	}
	f.scripts.v = fqContentScript(t, 5)
	if _, err := f.apply(raw); !errors.Is(err, domain.ErrFinalQCInputsOutdated) {
		t.Fatalf("a newer locked script: %v", err)
	}
	if _, err := f.desk.ReviewContent(ctx, "p1", ""); !errors.Is(err, domain.ErrFinalQCInputsOutdated) {
		t.Fatalf("a new turn: %v", err)
	}
	if f.draft().Draft.ContentReview != nil {
		t.Error("nothing is written")
	}
}

func TestFinalQCContentReviewGates(t *testing.T) {
	ctx := context.Background()
	d, _, _, _ := fqDesk(t)
	llm := &fakeLLM{replies: map[string][]string{}}
	d.WithAI(NewExternalAIProvider(llm, llm), seedPrompts{}, finalQCModels{}, 0)
	if _, err := d.ReviewContent(ctx, "p1", ""); !errors.Is(err, domain.ErrFinalQCNoDraft) {
		t.Errorf("no draft: %v", err)
	}

	f := newFinalQCAI(t)
	_, done := f.reg.Scope(RunScopeFinalQC).start(ctx, "p1", FinalQCContentKey)
	var busy *domain.UnitRunningError
	if _, err := f.desk.ReviewContent(ctx, "p1", ""); !errors.As(err, &busy) {
		t.Errorf("running: %v", err)
	}
	done()
	if _, err := f.desk.Lock(ctx, "p1", domain.FQGatePass, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.desk.ReviewContent(ctx, "p1", ""); !errors.Is(err, domain.ErrFinalQCLocked) {
		t.Errorf("locked: %v", err)
	}
	if len(llm.calls) != 0 || len(f.llm.calls) != 0 {
		t.Error("no refused turn reaches the model")
	}

	bare, _, _, _ := fqDesk(t)
	if _, err := bare.ReviewContent(ctx, "p1", ""); !errors.Is(err, ErrLLMNotConfigured) {
		t.Errorf("no AI wired: %v", err)
	}
}

func TestFinalQCModelAndChannel(t *testing.T) {
	ctx := context.Background()
	f := newFinalQCAI(t)
	st, err := f.desk.State(ctx, "p1")
	if err != nil || st.Model != "" || st.DefaultModel != "ollama" || st.Channel != "extension" || len(st.Models) != 2 {
		t.Fatalf("%+v %v", st, err)
	}
	if st, err = f.desk.SetModel(ctx, "p1", "deepseek-chat"); err != nil || st.Model != "deepseek-chat" {
		t.Fatalf("%v", err)
	}
	f.llm.replies[domain.PromptRoleFinalQCContent] = []string{finalQCContentReply}
	if _, err := f.desk.ReviewContent(ctx, "p1", ""); err != nil || f.llm.asked[0].Model != "deepseek-chat" {
		t.Fatalf("the turn runs on the video's model: %v", err)
	}
	if _, err := f.desk.SetModel(ctx, "p1", "nope"); !errors.Is(err, ErrUnknownModel) {
		t.Errorf("unknown model: %v", err)
	}
	if st, err = f.desk.SetModel(ctx, "p1", ""); err != nil || st.Model != "" {
		t.Errorf("back to the step default: %v", err)
	}
}
