package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

// motionPrompts serves the shipped template of every role.
type motionPrompts struct{}

func (motionPrompts) ActiveTemplate(_ context.Context, role string) (string, error) {
	for _, p := range domain.SystemPrompts() {
		if p.Role == role {
			return p.TemplateText, nil
		}
	}
	return "", ErrPromptNotFound
}

type motionModels struct{}

func (motionModels) Models(context.Context) ([]ModelOption, error) {
	return []ModelOption{{ID: "ollama", Label: "Ollama", Local: true}, {ID: "deepseek-chat", Label: "DeepSeek"}}, nil
}

func (motionModels) StepDefaultModel(_ context.Context, step string) (string, error) {
	if step != MotionStep {
		return "", ErrLLMFailed
	}
	return "ollama", nil
}

// b1Reply is the faked AI reply for beat b1 (one shot, SH-001).
const b1Reply = `{"shots":[{"shot_id":"SH-001","is_static":false,"duration_seconds":5,"start_state":{"a_pos":"left"},
 "actions":[{"target_asset_id":"AST-A","type":"translate","description":"đi","start_time_seconds":0,"end_time_seconds":2,"easing":"linear","part":"","to_state":""}],
 "end_state":{"a_pos":"right"},"narration_sync":[{"script_ref":"b1.1","sync_point_seconds":0,"purpose":"mở"}],
 "transition_out":{"type":"cut","target_shot_id":"SH-002","duration_seconds":0,"sequence_ref":"VP-002"},"technical_risks":[]}]}`

type motionAIRig struct {
	*motionRig
	llm *fakeLLM
}

func newMotionAIRig(t *testing.T) *motionAIRig {
	t.Helper()
	r := newMotionRig(t)
	llm := &fakeLLM{replies: map[string][]string{}}
	r.desk.WithAI(NewExternalAIProvider(llm, llm), motionPrompts{}, motionModels{}, 0)
	if _, err := r.desk.Refresh(context.Background(), project); err != nil {
		t.Fatal(err)
	}
	return &motionAIRig{motionRig: r, llm: llm}
}

func (r *motionAIRig) draftRevision(t *testing.T) int {
	t.Helper()
	rec, err := r.store.MotionDraft(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Revision
}

func TestMotionGenerateBeatPreviewsThenAppliesThePreview(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	before := r.draftRevision(t)

	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := r.desk.GenerateBeat(WithExternalAI(ctx, capture), project, "b1", "nhanh hơn"); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	if r.draftRevision(t) != before {
		t.Fatal("the preview must store nothing")
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	var pv MotionBeatPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if pv.BeatID != "b1" || len(pv.Shots) != 1 || pv.Shots[0].Actions[0].ActionID != "ACT-001" || pv.Revision != before {
		t.Fatalf("preview %+v", pv)
	}

	req := r.llm.asked[0]
	if req.Role != domain.PromptRoleMotionSpecBeat || req.Step != MotionStep || req.Model != "ollama" || !req.ExpectJSON {
		t.Fatalf("the turn is asked as %+v", req)
	}
	for _, want := range []string{
		"## SHOT LIỀN SAU BEAT (mã, unit, chuyển cảnh từ unit trước của chuỗi hình, trạng thái đầu nếu đã có)\nSH-002 — VP-002\n",
		"trạng thái đầu: chưa có chuyển động",
		"VP-001 — narration_min_s 4 — planned_s 5 — shot SH-001",
		"b1.1 — A\nb1.2 — B",
		"AST-A —",
		"trạng thái: open — ",
		"thời lượng hiện có: 5",
		"## SHOT LIỀN TRƯỚC BEAT (chuyển động đã lưu)\n(không có)",
		"nhanh hơn",
	} {
		if !strings.Contains(req.System, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(req.System, "{{") {
		t.Error("a variable was left unfilled")
	}

	paste := NewExternalAIRun(ExternalAIPaste, b1Reply).AfterPreview(raw)
	st, err := r.desk.GenerateBeat(WithExternalAI(ctx, paste), project, "b1", "nhanh hơn")
	if err != nil {
		t.Fatal(err)
	}
	if st.Beats[0].State != MotionBeatApplied || st.Beats[0].Shots[0].Actions[0].ActionID != "ACT-001" || st.Model != "" || st.DefaultModel != "ollama" {
		t.Fatalf("b1 after apply: %+v", st.Beats[0])
	}
}

func TestMotionGenerateBeatRefusesAPreviewTheDraftOutgrew(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := r.desk.GenerateBeat(WithExternalAI(ctx, capture), project, "b1", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatal(err)
	}
	raw, _ := capture.Preview()
	if _, err := r.desk.UpdateShot(ctx, project, "SH-002", shotEdit(t, map[string]any{"is_static": true})); err != nil {
		t.Fatal(err)
	}
	rev := r.draftRevision(t)
	paste := NewExternalAIRun(ExternalAIPaste, b1Reply).AfterPreview(raw)
	if _, err := r.desk.GenerateBeat(WithExternalAI(ctx, paste), project, "b1", ""); !errors.Is(err, domain.ErrMotionShotChanged) {
		t.Fatalf("applying a preview after an edit: want ErrMotionShotChanged, got %v", err)
	}
	if r.draftRevision(t) != rev {
		t.Fatal("a refused apply must store nothing")
	}
}

func TestMotionGenerateBeatRefusesAnUnusableReply(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	rev := r.draftRevision(t)
	bad := map[string]string{
		"an empty action_id":  strings.Replace(b1Reply, `"target_asset_id":"AST-A"`, `"action_id":"","target_asset_id":"AST-A"`, 1),
		"another beat's shot": strings.Replace(b1Reply, `"shot_id":"SH-001"`, `"shot_id":"SH-002"`, 1),
		"a shape error":       strings.Replace(b1Reply, `"easing":"linear"`, `"easing":"bounce"`, 1),
	}
	for name, reply := range bad {
		r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{reply}
		if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); !errors.Is(err, domain.ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", name, err)
		}
	}
	if r.draftRevision(t) != rev {
		t.Fatal("an unusable reply must store nothing")
	}
}

func TestMotionGenerateBeatWithoutARunStoresAtOnce(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
	st, err := r.desk.GenerateBeat(ctx, project, "b1", "")
	if err != nil {
		t.Fatal(err)
	}
	if st.Beats[0].State != MotionBeatApplied {
		t.Fatalf("b1: %s", st.Beats[0].State)
	}
	// b2 reads the stored motion of b1's last shot.
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{`{"shots":[{"shot_id":"SH-002","is_static":true,"duration_seconds":3,"start_state":{},"actions":[],"end_state":{},"narration_sync":[],"transition_out":null,"technical_risks":[]}]}`}
	if _, err := r.desk.GenerateBeat(ctx, project, "b2", ""); err != nil {
		t.Fatal(err)
	}
	sys := r.llm.asked[1].System
	for _, want := range []string{"SH-001 — VP-001 — thời lượng 5", `trạng thái cuối: {"a_pos":"right"}`,
		"hành động: ACT-001 translate AST-A 0–2: đi", "chuyển cảnh ra: cut 0", "không có (beat cuối video)"} {
		if !strings.Contains(sys, want) {
			t.Errorf("the b2 prompt lacks %q", want)
		}
	}
}

func TestMotionGenerateBeatCancelledMidRunLeavesNoBeatRunning(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	rev := r.draftRevision(t)
	r.llm.entered = make(chan struct{})
	errc := make(chan error, 1)
	go func() {
		_, err := r.desk.GenerateBeat(ctx, project, "b1", "")
		errc <- err
	}()
	<-r.llm.entered
	st, err := r.desk.State(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Beats[0].State != MotionBeatRunning {
		t.Fatalf("b1 while the model runs: %s", st.Beats[0].State)
	}
	if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); !errors.Is(err, domain.ErrUnitRunning) {
		t.Fatalf("a second run of a running beat: want ErrUnitRunning, got %v", err)
	}
	stopped, err := r.reg.CancelKey(project, RunScopeMotion, "b1")
	if err != nil || !stopped {
		t.Fatalf("cancel: stopped %v, %v", stopped, err)
	}
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("the cancelled run: want context.Canceled, got %v", err)
	}
	st, err = r.desk.State(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Beats[0].State != MotionBeatEmpty || len(r.reg.List(project)) != 0 {
		t.Fatalf("after the cancel b1 is %s, running %v", st.Beats[0].State, r.reg.List(project))
	}
	if r.draftRevision(t) != rev {
		t.Fatal("a cancelled run must store nothing")
	}
}

func TestMotionGenerateBeatNeedsCurrentInputsAndAKnownBeat(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	if _, err := r.desk.GenerateBeat(ctx, project, "b9", ""); !errors.Is(err, domain.ErrUnknownMotionBeat) {
		t.Fatalf("an unknown beat: want ErrUnknownMotionBeat, got %v", err)
	}
	r.store.manifests = append(r.store.manifests, ManifestVersionRecord{Version: 2, Document: r.store.manifests[0].Document})
	if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); !errors.Is(err, domain.ErrMotionInputsOutdated) {
		t.Fatalf("a newer manifest: want ErrMotionInputsOutdated, got %v", err)
	}
	if len(r.llm.calls) != 0 {
		t.Fatal("no model turn may run before the checks pass")
	}
}

func TestMotionSetModel(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	if _, err := r.desk.SetModel(ctx, project, "nope"); !errors.Is(err, ErrUnknownModel) {
		t.Fatalf("an unknown model: want ErrUnknownModel, got %v", err)
	}
	st, err := r.desk.SetModel(ctx, project, "deepseek-chat")
	if err != nil || st.Model != "deepseek-chat" || len(st.Models) != 2 {
		t.Fatalf("model saved: %+v %v", st, err)
	}
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
	if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); err != nil {
		t.Fatal(err)
	}
	if r.llm.asked[0].Model != "deepseek-chat" {
		t.Fatalf("the turn ran on %q", r.llm.asked[0].Model)
	}
}
