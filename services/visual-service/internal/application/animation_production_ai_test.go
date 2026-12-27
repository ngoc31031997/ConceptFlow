package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

type animationModels struct{}

func (animationModels) Models(context.Context) ([]ModelOption, error) {
	return []ModelOption{{ID: "ollama", Label: "Ollama", Local: true}, {ID: "deepseek-chat", Label: "DeepSeek"}}, nil
}
func (animationModels) StepDefaultModel(_ context.Context, step string) (string, error) {
	if step != AnimationStep {
		return "", ErrLLMFailed
	}
	return "ollama", nil
}

type animationAIFixture struct {
	animationDeskFixture
	llm *fakeLLM
	reg *RunRegistry
}

// newAnimationAI is the step 16 desk with a draft, the shipped prompts and a
// fake model whose replies the test queues.
func newAnimationAI(t *testing.T) animationAIFixture {
	t.Helper()
	f := newAnimationDesk()
	llm := &fakeLLM{replies: map[string][]string{}}
	reg := NewRunRegistry(0)
	f.desk.WithAI(NewExternalAIProvider(llm, llm), seedPrompts{}, animationModels{}, 0).WithRunRegistry(reg)
	if _, err := f.desk.Refresh(context.Background(), "p1"); err != nil {
		t.Fatal(err)
	}
	return animationAIFixture{animationDeskFixture: f, llm: llm, reg: reg}
}

const shotOneReply = `{"shot_id":"SH-001","extra_placements":[],"tracks":[{"action_id":"ACT-001","params":{"to_position":"center","arc":0.2}}]}`

func TestAnimationGeneratePreviewsThenStoresTheTimeline(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Generate(WithExternalAI(ctx, capture), "p1", "SH-001", "đi chậm"); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	if f.store.shots[1][0].Timeline.Params("ACT-001") != nil {
		t.Fatal("the preview must not write the shot row")
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	var pv ShotTimelinePreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if pv.ShotID != "SH-001" || pv.Timeline.Params("ACT-001")["to_position"] != "center" || len(pv.CreatorKept) != 0 || pv.Checks == nil ||
		pv.MotionKept == nil || len(pv.MotionKept) != 0 {
		t.Fatalf("preview %+v", pv)
	}
	if pv.StillPNGBase64 != "iVBORw0KGgo=" || len(f.rendering.checked) != 1 {
		t.Fatalf("the preview carries rendering's still: %q after %d checks", pv.StillPNGBase64, len(f.rendering.checked))
	}
	checkBody, _ := json.Marshal(f.rendering.checked[0])
	body := jsonObject(t, checkBody)
	if body["still_at_seconds"] != float64(5) || body["output"] != nil || body["build_no"] != nil || body["shot_version"] != nil ||
		body["tracks"].([]any)[0].(map[string]any)["params"].(map[string]any)["to_position"] != "center" {
		t.Errorf("timeline-check body is the scene of the previewed timeline with still_at_seconds: %s", checkBody)
	}
	if len(f.store.builds) != 0 {
		t.Error("the preview renders nothing")
	}
	req := f.llm.asked[len(f.llm.asked)-1]
	if req.Role != domain.PromptRoleShotTimeline || req.Step != AnimationStep || req.Model != "ollama" || !req.ExpectJSON {
		t.Fatalf("the turn is asked as %+v", req)
	}
	for _, want := range []string{
		"sân khấu 1280 × 720 đơn vị", "ngoài khung (chỉ dùng cho to_position",
		"SH-001 — beat  —  — 5 s — không tĩnh", "ACT-001 — translate — AST-A — 0–3 s — linear — – — (không có)",
		"cỡ khung: wide", "chủ thể — AST-A — lower_left", "tài sản của shot ở storyboard: AST-A (idle)",
		"AST-A — AstA — (không có)/character", "trạng thái: idle", "góc vẽ: front",
		"## GHI CHÚ CỦA CREATOR CHO LẦN NÀY\nđi chậm", "## THAM SỐ CUỐI CỦA SHOT TRƯỚC CHO CÙNG TÀI SẢN\n(không có)",
	} {
		if !strings.Contains(req.System, want) {
			t.Errorf("the prompt should carry %q", want)
		}
	}
	if strings.Contains(req.System, "{{") {
		t.Error("every variable is filled")
	}

	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	st, err := f.desk.Generate(ctx, "p1", "SH-001", "")
	if err != nil {
		t.Fatal(err)
	}
	row := f.store.shots[1][0]
	if row.Timeline.Params("ACT-001")["arc"] != 0.2 || row.InputHash != st.built.InputHashes["SH-001"] || row.WrittenAt == nil || len(row.CreatorFields) != 0 {
		t.Errorf("stored row %+v", row)
	}
	if st.Shots[0].Status != domain.ShotTimelineReady || len(f.renders.sent) != 0 || len(f.store.builds) != 0 {
		t.Errorf("applying only stores the timeline: status %s, sent %d, builds %d", st.Shots[0].Status, len(f.renders.sent), len(f.store.builds))
	}
	if src := st.Shots[0].ParamSources["ACT-001"]; src != TimelineSourceAI {
		t.Errorf("the AI's parameters show as the AI's: %q", src)
	}
	if len(f.rendering.checked) != 1 {
		t.Error("applying draws no preview still")
	}
}

func TestAnimationGeneratePreviewShowsTheBuilderErrorsAndStillApplies(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	issue := domain.ShotTimelineIssue{Code: "part_missing", ActionID: "ACT-001", Text: "không có <Part name=\"arm\">"}
	f.rendering.check = domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{issue}}
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Generate(WithExternalAI(ctx, capture), "p1", "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("builder errors still give a preview, got %v", err)
	}
	raw, _ := capture.Preview()
	body := jsonObject(t, raw)
	if _, has := body["still_png_base64"]; has {
		t.Errorf("no still at all, not an empty one: %s", raw)
	}
	errs, _ := body["render_errors"].([]any)
	if len(errs) != 1 || errs[0].(map[string]any)["code"] != "part_missing" || errs[0].(map[string]any)["action_id"] != "ACT-001" {
		t.Errorf("the preview lists rendering's errors: %s", raw)
	}
	// Applying stores the timeline and renders nothing.
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	if _, err := f.desk.Generate(ctx, "p1", "SH-001", ""); err != nil {
		t.Fatal(err)
	}
	if f.store.shots[1][0].Timeline.Params("ACT-001") == nil || len(f.renders.sent) != 0 || len(f.store.builds) != 0 {
		t.Errorf("applied without a render: sent %d, builds %d", len(f.renders.sent), len(f.store.builds))
	}
}

func TestAnimationGeneratePreviewTurnsStagingBuildIssuesIntoStep13Errors(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	share := 0.31
	f.rendering.check = domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{
		{Code: domain.BuildIssuePlacementOverlap, Text: "extra_placements: AST-B đặt thêm che 31% hình AST-A", AssetID: "AST-B", OtherAssetID: "AST-A", Share: &share},
		{Code: domain.BuildIssueAttachPartMissing, Text: "extra_placements: attach_to …", AssetID: "AST-A", Part: "head"},
	}}
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Generate(WithExternalAI(ctx, capture), "p1", "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("builder errors still give a preview, got %v", err)
	}
	raw, _ := capture.Preview()
	var pv ShotTimelinePreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	for _, c := range pv.Checks {
		if c.Level == domain.AnimationLevelError {
			codes[c.Code] = c.Text
		}
	}
	if text := codes[domain.ANPlacementOverlap]; !strings.Contains(text, "AST-B") || !strings.Contains(text, "AST-A") || !strings.Contains(text, "31%") {
		t.Errorf("the overlap names both assets and the share: %+v", pv.Checks)
	}
	if text := codes[domain.ANAttachPart]; !strings.Contains(text, "“head”") || !strings.Contains(text, "Sửa ở bước 13.") {
		t.Errorf("the missing part is an AN-ATTACH-PART error: %+v", pv.Checks)
	}
	if len(pv.RenderErrors) != 2 || pv.RenderErrors[0].OtherAssetID != "AST-A" {
		t.Errorf("render_errors keep rendering's fields: %+v", pv.RenderErrors)
	}
}

func TestAnimationGeneratePreviewWithoutAnAnswerOrImageIsAnError(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	f.rendering.check = domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{}}
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Generate(WithExternalAI(ctx, capture), "p1", "SH-001", ""); !errors.Is(err, domain.ErrShotStillFailed) {
		t.Errorf("no error and no image: want ErrShotStillFailed, got %v", err)
	}
	if _, ok := capture.Preview(); ok {
		t.Error("no preview without a still or an error")
	}
	f = newAnimationAI(t)
	f.rendering.checkErr = ErrTimelineCheckFailed
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	if _, err := f.desk.Generate(WithExternalAI(ctx, NewExternalAIRun(ExternalAICapture, "")), "p1", "SH-001", ""); !errors.Is(err, ErrRenderingFailed) {
		t.Errorf("rendering down: %v", err)
	}
}

func TestAnimationApplyKeepsTheTimelineWithoutRenderingWhenAChecksBlocks(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	// Two translates of AST-A overlap: AN-OVERLAP keeps the shot from rendering.
	sh := &f.store.motions[0].Shots[0]
	sh.Actions = append(sh.Actions, domain.MotionAction{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: "translate",
		StartTimeSeconds: 1, EndTimeSeconds: 4, Easing: "linear"})
	llm := &fakeLLM{replies: map[string][]string{domain.PromptRoleShotTimeline: {
		`{"shot_id":"SH-001","extra_placements":[],"tracks":[{"action_id":"ACT-001","params":{"to_position":"center"}},{"action_id":"ACT-002","params":{"to_position":"upper_left"}}]}`}}}
	f.desk.WithAI(NewExternalAIProvider(llm, llm), seedPrompts{}, animationModels{}, 0).WithRunRegistry(NewRunRegistry(0))
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	st, err := f.desk.Generate(ctx, "p1", "SH-001", "")
	if err != nil {
		t.Fatal(err)
	}
	if f.store.shots[1][0].Timeline.Params("ACT-002") == nil || len(f.renders.sent) != 0 || len(f.store.builds) != 0 {
		t.Errorf("the timeline is stored and nothing is rendered: sent %d", len(f.renders.sent))
	}
	if st.Shots[0].Status != domain.ShotNeedsFix {
		t.Errorf("the shot needs a fix: %s", st.Shots[0].Status)
	}
}

func TestAnimationApplyNeverAsksTheOrchestrator(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	f.renders.err = errors.New("trả 503")
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	if _, err := f.desk.Generate(ctx, "p1", "SH-001", ""); err != nil {
		t.Fatalf("applying stores the timeline whatever the orchestrator does: %v", err)
	}
	if f.store.shots[1][0].Timeline.Params("ACT-001") == nil || len(f.store.builds) != 0 {
		t.Errorf("timeline stored, no render recorded: %+v %+v", f.store.shots[1][0], f.store.builds)
	}
}

func TestAnimationGenerateRefusesAMalformedReplyAndWritesNothing(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	for _, bad := range []string{
		`{"shot_id":"SH-001","extra_placements":[],"tracks":[{"action_id":"ACT-001","params":{"to_position":"center"},"code":"<svg/>"}]}`,
		`{"shot_id":"SH-001","extra_placements":[],"tracks":[]}`,
		`{"shot_id":"SH-001","extra_placements":[],"tracks":[{"action_id":"ACT-001","params":{"to_position":"center","by":{"dx":1,"dy":1}}}]}`,
	} {
		f.llm.replies[domain.PromptRoleShotTimeline] = []string{bad}
		if _, err := f.desk.Generate(ctx, "p1", "SH-001", ""); !errors.Is(err, domain.ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", bad, err)
		}
	}
	if row := f.store.shots[1][0]; row.Revision != 0 || row.Timeline.Params("ACT-001") != nil {
		t.Errorf("nothing is written: %+v", row)
	}
	if len(f.reg.List("p1")) != 0 {
		t.Error("the shot is freed after the turn")
	}
}

// twoActionReply writes both actions of SH-001 once secondAction gives it ACT-002.
const twoActionReply = `{"shot_id":"SH-001","extra_placements":[],"tracks":[{"action_id":"ACT-001","params":{"to_position":"center","arc":0.2}},` +
	`{"action_id":"ACT-002","params":{"to_position":"upper_left"}}]}`

// secondAction gives SH-001 a second translate of AST-A after the first, with
// params (nil for none).
func secondAction(f animationDeskFixture, params map[string]any) {
	sh := &f.store.motions[0].Shots[0]
	sh.Actions = append(sh.Actions, domain.MotionAction{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: "translate",
		StartTimeSeconds: 3, EndTimeSeconds: 5, Easing: "linear", Params: params})
}

func TestAnimationGenerateKeepsTheCreatorsFields(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	secondAction(f.animationDeskFixture, nil)
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"by": map[string]any{"dx": 40.0, "dy": 0.0}})}); err != nil {
		t.Fatal(err)
	}
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{twoActionReply, twoActionReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Generate(WithExternalAI(ctx, capture), "p1", "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatal(err)
	}
	if !strings.Contains(f.llm.asked[0].System, `ACT-001.params = {"by":{"dx":40,"dy":0}}`) {
		t.Error("the prompt names the Creator's field with its value")
	}
	raw, _ := capture.Preview()
	var pv ShotTimelinePreview
	_ = json.Unmarshal(raw, &pv)
	if strings.Join(pv.CreatorKept, ",") != "ACT-001.params" || pv.Timeline.Params("ACT-001")["to_position"] != nil {
		t.Fatalf("the Creator's params win: %+v", pv)
	}
	if _, err := f.desk.Generate(ctx, "p1", "SH-001", ""); err != nil {
		t.Fatal(err)
	}
	if p := f.store.shots[1][0].Timeline.Params("ACT-001"); p["by"] == nil || p["to_position"] != nil {
		t.Errorf("stored params %+v", p)
	}
}

func TestAnimationGenerateRefusesAShotWithEveryParameterAndNoError(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center"})}); err != nil {
		t.Fatal(err)
	}
	for _, shot := range []string{"SH-001", "SH-002"} {
		if _, err := f.desk.Generate(ctx, "p1", shot, ""); !errors.Is(err, domain.ErrAnimationShotHasNoErrors) {
			t.Errorf("%s: want ErrAnimationShotHasNoErrors, got %v", shot, err)
		}
	}
	if len(f.llm.asked) != 0 {
		t.Error("no model turn for a shot with nothing to write")
	}
}

func TestAnimationGenerateFillsMissingParametersAndKeepsStep13s(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	step13 := map[string]any{"to_position": "upper_right"}
	f.store.motions[0].Shots[0].Actions[0].Params = step13
	secondAction(f.animationDeskFixture, nil)
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{twoActionReply, twoActionReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Generate(WithExternalAI(ctx, capture), "p1", "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a shot missing ACT-002's parameters gets a turn: %v", err)
	}
	if !strings.Contains(f.llm.asked[0].System, `ACT-001.params = {"to_position":"upper_right"}`) {
		t.Error("the prompt names step 13's parameters as kept")
	}
	raw, _ := capture.Preview()
	var pv ShotTimelinePreview
	_ = json.Unmarshal(raw, &pv)
	if strings.Join(pv.MotionKept, ",") != "ACT-001.params" || len(pv.CreatorKept) != 0 ||
		pv.Timeline.Params("ACT-001")["to_position"] != "upper_right" || pv.Timeline.Params("ACT-002")["to_position"] != "upper_left" {
		t.Fatalf("step 13's parameters win and the AI fills ACT-002: %+v", pv)
	}
	st, err := f.desk.Generate(ctx, "p1", "SH-001", "")
	if err != nil {
		t.Fatal(err)
	}
	row := f.store.shots[1][0]
	if row.Timeline.Params("ACT-001")["to_position"] != "upper_right" || row.Timeline.Params("ACT-002") == nil || len(row.CreatorFields) != 0 {
		t.Errorf("stored row %+v", row)
	}
	if src := st.Shots[0].ParamSources; src["ACT-001"] != TimelineSourceMotionSpec || src["ACT-002"] != TimelineSourceAI {
		t.Errorf("sources after the turn: %+v", src)
	}
}

func TestAnimationGenerateRewritesStep13sParametersOfAShotWithAnError(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	// Two translates of AST-A overlap: AN-OVERLAP is an error the AI may fix by
	// rewriting step 13's parameters.
	f.store.motions[0].Shots[0].Actions[0].Params = map[string]any{"to_position": "upper_right"}
	sh := &f.store.motions[0].Shots[0]
	sh.Actions = append(sh.Actions, domain.MotionAction{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: "translate",
		StartTimeSeconds: 1, EndTimeSeconds: 4, Easing: "linear", Params: map[string]any{"to_position": "upper_left"}})
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{twoActionReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := f.desk.Generate(WithExternalAI(ctx, capture), "p1", "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a shot with an error gets a turn: %v", err)
	}
	raw, _ := capture.Preview()
	var pv ShotTimelinePreview
	_ = json.Unmarshal(raw, &pv)
	if len(pv.MotionKept) != 0 || pv.Timeline.Params("ACT-001")["to_position"] != "center" {
		t.Fatalf("the AI rewrites step 13's parameters: %+v", pv)
	}
}

func TestAnimationApplyRefusedWhenTheShotChangedSincePreview(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	reply, err := f.desk.Generate(WithExternalAI(ctx, NewExternalAIRun(ExternalAICapture, "")), "p1", "SH-001", "")
	if !errors.Is(err, ErrExternalAIPreviewReady) || reply != nil {
		t.Fatal(err)
	}
	st, _ := f.desk.State(ctx, "p1")
	sh, _ := st.motionShot("SH-001")
	tl, _ := domain.ParseShotTimelineReply([]byte(shotOneReply), sh, nil, nil)
	note := "x"
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{ReviewNote: &note}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.desk.applyTimeline(ctx, "p1", "SH-001", tl, 0); !errors.Is(err, domain.ErrAnimationShotChangedSincePreview) {
		t.Errorf("want ErrAnimationShotChangedSincePreview, got %v", err)
	}
}

func TestAnimationGenerateGates(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	if _, err := f.desk.Generate(ctx, "p1", "SH-404", ""); !errors.Is(err, domain.ErrUnknownAnimationShot) {
		t.Errorf("unknown shot: %v", err)
	}
	f.store.productions = append(f.store.productions, domain.AssetProduction{Version: 2,
		SourceVersions: domain.AssetProductionSourceVersions{AssetManifest: 4, MotionSpec: 2, Storyboard: 3}})
	if _, err := f.desk.Generate(ctx, "p1", "SH-001", ""); !errors.Is(err, domain.ErrAnimationInputsOutdated) {
		t.Errorf("older pins: %v", err)
	}
	f = newAnimationAI(t)
	_, finish := f.reg.Scope(RunScopeAnimation).start(ctx, "p1", "SH-001")
	var busy *domain.UnitRunningError
	if _, err := f.desk.Generate(ctx, "p1", "SH-001", ""); !errors.As(err, &busy) {
		t.Errorf("a shot under an AI turn: %v", err)
	}
	st, err := f.desk.State(ctx, "p1")
	if err != nil || st.CanLock || !strings.Contains(strings.Join(st.Blockers, " "), "Còn 1 shot đang chạy lượt AI.") {
		t.Errorf("the lock waits for the AI turn: %+v %v", st.Blockers, err)
	}
	finish()
	if _, err := newAnimationDesk().desk.Generate(ctx, "p1", "SH-001", ""); !errors.Is(err, ErrLLMNotConfigured) {
		t.Errorf("no AI wired: %v", err)
	}
}

func TestAnimationModel(t *testing.T) {
	ctx := context.Background()
	f := newAnimationAI(t)
	st, err := f.desk.State(ctx, "p1")
	if err != nil || st.Model != "" || st.DefaultModel != "ollama" || len(st.Models) != 2 {
		t.Fatalf("models on the screen: %+v %v", st, err)
	}
	if _, err := f.desk.SetModel(ctx, "p1", "gpt-9"); !errors.Is(err, ErrUnknownModel) {
		t.Errorf("unknown model: %v", err)
	}
	st, err = f.desk.SetModel(ctx, "p1", "deepseek-chat")
	if err != nil || st.Model != "deepseek-chat" {
		t.Fatalf("set model: %+v %v", st, err)
	}
	f.llm.replies[domain.PromptRoleShotTimeline] = []string{shotOneReply}
	if _, err := f.desk.Generate(ctx, "p1", "SH-001", ""); err != nil {
		t.Fatal(err)
	}
	if f.llm.asked[0].Model != "deepseek-chat" {
		t.Errorf("the turn runs on the video's model, got %q", f.llm.asked[0].Model)
	}
}
