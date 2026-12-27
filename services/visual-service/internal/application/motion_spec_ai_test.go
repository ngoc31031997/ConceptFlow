package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// b1Reply is the faked AI reply for beat b1 (one shot, SH-001): AST-A, which
// the frame does not place, is placed at center and moves to center_right.
const b1Reply = `{"shots":[{"shot_id":"SH-001","is_static":false,"duration_seconds":5,"start_state":{"a_pos":"left"},
 "actions":[{"target_asset_id":"AST-A","type":"translate","description":"đi","start_time_seconds":0,"end_time_seconds":2,"easing":"linear","part":"","to_state":"",
  "params":{"to_position":"center_right","arc":0}}],
 "extra_placements":[{"asset_id":"AST-A","position":"center","angle":"","state":""}],
 "end_state":{"a_pos":"right"},"narration_sync":[{"script_ref":"b1.1","sync_point_seconds":0,"purpose":"mở"}],
 "transition_out":{"type":"cut","target_shot_id":"SH-002","duration_seconds":0,"sequence_ref":"VP-002"},"technical_risks":[]}]}`

// b1ReplyBadParams is b1Reply with params out of the table's range.
var b1ReplyBadParams = strings.Replace(b1Reply, `"params":{"to_position":"center_right","arc":0}`, `"params":{"to_position":"center_right","arc":9}`, 1)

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
	if len(pv.Stills) != 1 || pv.Stills[0].ShotID != "SH-001" || pv.Stills[0].FirstPNGBase64 != "iVBORw0KGgo=" ||
		pv.Stills[0].StillPNGBase64 != "iVBORw0KGgo=" || len(pv.Stills[0].RenderErrors) != 0 {
		t.Fatalf("the preview carries the shot's first and last frame: %+v", pv.Stills)
	}
	if len(pv.ParamIssues) != 0 || len(pv.Checks) != 0 {
		t.Fatalf("a reply with good params has no param issue and no finding: %+v %+v", pv.ParamIssues, pv.Checks)
	}
	if len(r.board.checked) != 2 || r.board.checked[0].StillAtSeconds != 0 {
		t.Fatalf("two timeline-checks per shot of the beat, the first at second 0, got %+v", r.board.checked)
	}
	sc := r.board.checked[1]
	if sc.ShotID != "SH-001" || sc.StillAtSeconds != 5 || len(sc.Tracks) != 1 || sc.Tracks[0].Params["to_position"] != "center_right" ||
		len(sc.Frame.Placements) != 1 || sc.Frame.Placements[0].Position != "center" || sc.Frame.Placements[0].Source != domain.PlacementSourceTimeline ||
		string(sc.Kit) == "" {
		t.Fatalf("the scene is the previewed shot with its params and extra placement: %+v", sc)
	}
	if len(sc.Assets) != 1 || sc.Assets[0] != (domain.ShotAssetFile{AssetID: "AST-A", Name: "AssetA", Source: domain.SceneAssetSourceStoryboard}) {
		t.Fatalf("the still draws the step 11 code of the assets: %+v", sc.Assets)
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
		"trạng thái: open\n",
		"thời lượng hiện có: 5",
		"## SHOT LIỀN TRƯỚC BEAT (chuyển động đã lưu, kể cả tham số của từng hành động và tài sản đặt thêm)\n(không có)",
		"## SÂN KHẤU\nsân khấu 1280 × 720 đơn vị",
		"## TỪ VỰNG VỊ TRÍ\nô khung: upper_left",
		"- bộ phận: không hỗ trợ (máy kiểm báo lỗi)",
		"góc vẽ: front",
		"khung: cỡ (không có)\nđã đặt: (không có)\nô còn trống: upper_left, upper_center",
		"nền: không có tài sản nền\nhành động trong khung: ",
		"tài sản: AST-A:—",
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
	if len(r.board.checked) != 2 {
		t.Fatal("applying the preview must not draw the stills again")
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
	if len(r.board.checked) != 0 {
		t.Fatal("a run that stores at once draws no still")
	}
	sys := r.llm.asked[1].System
	for _, want := range []string{"SH-001 — VP-001 — thời lượng 5", `trạng thái cuối: {"a_pos":"right"}`,
		`hành động: ACT-001 translate AST-A 0–2: đi · params {"arc":0,"to_position":"center_right"}`,
		"đặt thêm: AST-A @ center (góc đầu, trạng thái của shot)", "chuyển cảnh ra: cut 0", "không có (beat cuối video)"} {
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

func TestMotionBeatPreviewStillsNameWhatKeepsAShotFromBeingDrawn(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	preview := func(reply string) MotionBeatPreview {
		t.Helper()
		r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{reply}
		capture := NewExternalAIRun(ExternalAICapture, "")
		if _, err := r.desk.GenerateBeat(WithExternalAI(ctx, capture), project, "b1", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
			t.Fatalf("a capture run stops at the preview, got %v", err)
		}
		raw, _ := capture.Preview()
		var pv MotionBeatPreview
		if err := json.Unmarshal(raw, &pv); err != nil {
			t.Fatal(err)
		}
		return pv
	}

	pv := preview(b1ReplyBadParams)
	if len(r.board.checked) != 0 {
		t.Fatal("a shot with an action without params is not sent to rendering")
	}
	if len(pv.Stills) != 1 || pv.Stills[0].StillPNGBase64 != "" || len(pv.Stills[0].RenderErrors) != 1 ||
		pv.Stills[0].RenderErrors[0].Code != StillParamsMissing || pv.Stills[0].RenderErrors[0].ActionID != "ACT-001" {
		t.Fatalf("params_missing names the action: %+v", pv.Stills)
	}
	if why := pv.ParamIssues["ACT-001"]; !strings.Contains(why, "arc") {
		t.Fatalf("the preview says why the params were dropped: %+v", pv.ParamIssues)
	}
	if len(pv.Checks) == 0 || pv.Checks[0].Code != domain.MSParams || pv.Checks[0].Level != domain.MotionLevelError {
		t.Fatalf("dropped params are an MS-PARAMS error: %+v", pv.Checks)
	}

	issue := domain.ShotTimelineIssue{Code: "part_missing", ActionID: "ACT-002", Text: "không có Part"}
	r.board.check = domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{issue}}
	pv = preview(b1Reply)
	if len(pv.Stills) != 1 || pv.Stills[0].StillPNGBase64 != "" || len(pv.Stills[0].RenderErrors) != 1 || pv.Stills[0].RenderErrors[0] != issue {
		t.Fatalf("the builder's errors stand in for the image: %+v", pv.Stills)
	}

	r.desk.kits = fakeKits{err: ErrReferenceKitMissing}
	checked := len(r.board.checked)
	pv = preview(b1Reply)
	if len(r.board.checked) != checked || len(pv.Stills) != 1 || len(pv.Stills[0].RenderErrors) != 1 || pv.Stills[0].RenderErrors[0].Code != StillKitMissing {
		t.Fatalf("no kit is kit_missing, with no call to rendering: %+v", pv.Stills)
	}
}

func TestMotionBeatPreviewFailsWhenRenderingDrawsNoStill(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	rev := r.draftRevision(t)
	for name, set := range map[string]func(){
		"no answer": func() { r.board.checkErr = fmt.Errorf("%w: 503", ErrTimelineCheckFailed) },
		"no error, no image": func() {
			r.board.checkErr, r.board.check = nil, domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{}}
		},
	} {
		set()
		r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
		capture := NewExternalAIRun(ExternalAICapture, "")
		_, err := r.desk.GenerateBeat(WithExternalAI(ctx, capture), project, "b1", "")
		if !errors.Is(err, ErrRenderingFailed) || !errors.Is(err, ErrMotionStillFailed) ||
			!strings.HasPrefix(err.Error(), "rendering không dựng được ảnh khung đầu hoặc khung cuối của SH-001: ") {
			t.Errorf("%s: want a clear rendering failure, got %v", name, err)
		}
		if _, ok := capture.Preview(); ok {
			t.Errorf("%s: no preview without the still", name)
		}
	}
	if r.draftRevision(t) != rev {
		t.Fatal("a failed preview stores nothing")
	}
}

func TestMotionApplyStoresParamIssuesUntilTheParamsAreWritten(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1ReplyBadParams}
	st, err := r.desk.GenerateBeat(ctx, project, "b1", "")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := r.store.MotionDraft(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rec.ParamIssues["ACT-001"], "arc") || len(rec.ParamIssues) != 1 {
		t.Fatalf("the draft keeps why the AI's params were dropped: %+v", rec.ParamIssues)
	}
	if st.ErrorCount == 0 || st.CanLock {
		t.Fatalf("dropped params block the lock: %+v", st.Checks)
	}
	shot := st.Beats[0].Shots[0]
	acts := []map[string]any{{"action_id": "ACT-001", "target_asset_id": "AST-A", "type": "translate", "description": "đi", "start_time_seconds": 0,
		"end_time_seconds": 2, "easing": "linear", "part": "", "to_state": "", "params": map[string]any{"by": map[string]any{"dx": 40, "dy": 0}}}}
	if _, err := r.desk.UpdateShot(ctx, project, shot.ShotID, shotEdit(t, map[string]any{"actions": acts})); err != nil {
		t.Fatal(err)
	}
	rec, err = r.store.MotionDraft(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.ParamIssues) != 0 {
		t.Fatalf("an action given params loses its issue: %+v", rec.ParamIssues)
	}
}

func TestMotionGenerateBeatRefusesAnExtraPlacementTheManifestDoesNotHave(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	rev := r.draftRevision(t)
	for name, reply := range map[string]string{
		"an angle the asset is not drawn from": strings.Replace(b1Reply, `"angle":""`, `"angle":"back"`, 1),
		"a state the asset does not have":      strings.Replace(b1Reply, `"state":""}]`, `"state":"closed"}]`, 1),
		"a position outside the frame cells":   strings.Replace(b1Reply, `"position":"center"`, `"position":"off_left"`, 1),
	} {
		r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{reply}
		if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); !errors.Is(err, domain.ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", name, err)
		}
	}
	if r.draftRevision(t) != rev {
		t.Fatal("a refused reply stores nothing")
	}
}

// b1AttachReply is b1Reply with a second asset of the frame, AST-B, attached
// on the head of AST-A.
var b1AttachReply = strings.Replace(b1Reply, `"extra_placements":[{"asset_id":"AST-A","position":"center","angle":"","state":""}]`,
	`"extra_placements":[{"asset_id":"AST-A","position":"center","angle":"","state":""},{"asset_id":"AST-B","attach_to":{"asset_id":"AST-A","part":"head","side":"on"},"angle":"","state":""}]`, 1)

// withAttachableAssets gives the rig's storyboard and manifest a second asset
// AST-B, sized at 0.2 of AST-A, and AST-A a part "head".
func withAttachableAssets(t *testing.T, r *motionAIRig) {
	t.Helper()
	var board domain.StoryboardDocument
	if err := json.Unmarshal(r.board.boards[0].Document, &board); err != nil {
		t.Fatal(err)
	}
	board.Assets = append(board.Assets, domain.DocumentAsset{AssetID: "AST-B", Name: "AssetB", Kind: domain.AssetKindCharacter,
		Scale: domain.AssetScale{Ref: "AST-A", Ratio: 0.2}})
	for i := range board.Shots {
		board.Shots[i].AssetRefs = append(board.Shots[i].AssetRefs, domain.AssetRef{AssetID: "AST-B"})
	}
	r.board.boards[0].Document = mustJSON(t, board)
	manifest := domain.AssetManifest{Version: 1, Assets: []domain.ManifestAsset{
		{AssetID: "AST-A", Views: []string{"front"}, States: []domain.ManifestState{{StateID: "open"}}, Parts: []domain.ManifestPart{{Name: "head"}}},
		{AssetID: "AST-B", Views: []string{"front"}, States: []domain.ManifestState{{StateID: "on"}}},
	}}
	r.store.manifests = []ManifestVersionRecord{{Version: 1, Document: mustJSON(t, manifest)}}
}

func TestMotionPreviewSendsAttachWithTheAssetListRatio(t *testing.T) {
	r := newMotionRig(t)
	llm := &fakeLLM{replies: map[string][]string{}}
	r.desk.WithAI(NewExternalAIProvider(llm, llm), motionPrompts{}, motionModels{}, 0)
	ar := &motionAIRig{motionRig: r, llm: llm}
	withAttachableAssets(t, ar)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1AttachReply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := r.desk.GenerateBeat(WithExternalAI(ctx, capture), project, "b1", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	if len(r.board.checked) != 2 {
		t.Fatalf("two timeline-checks for the shot, got %d", len(r.board.checked))
	}
	placements := r.board.checked[0].Frame.Placements
	var attached *domain.ShotFramePlacement
	for i, p := range placements {
		if p.AssetID == "AST-B" {
			attached = &placements[i]
		}
	}
	want := domain.ShotPlacementAttach{AssetID: "AST-A", Part: "head", Side: "on", Ratio: 0.2}
	if attached == nil || attached.Attach == nil || *attached.Attach != want || attached.Position != "" || attached.Source != domain.PlacementSourceTimeline {
		t.Fatalf("the attached placement carries attach with the ratio and no position: %+v", placements)
	}
	body := jsonObject(t, mustJSON(t, r.board.checked[0]))
	frame := body["frame"].(map[string]any)
	last := frame["placements"].([]any)[1].(map[string]any)
	if a, ok := last["attach"].(map[string]any); !ok || len(a) != 4 || a["ratio"] != 0.2 || last["position"] != "" {
		t.Errorf("attach goes to rendering as {asset_id, part, side, ratio}: %v", last)
	}
}

func TestMotionStagingBuildIssuesOfThePreviewAreBlockingErrorsOnceApplied(t *testing.T) {
	share := 0.31
	for name, tc := range map[string]struct {
		issue domain.ShotTimelineIssue
		code  string
		words []string
	}{
		"placement_overlap": {domain.ShotTimelineIssue{Code: domain.BuildIssuePlacementOverlap, Text: "extra_placements: AST-A đặt thêm che 31% hình AST-Z",
			AssetID: "AST-A", OtherAssetID: "AST-Z", Share: &share}, domain.MSPlacementOverlap, []string{"AST-A", "AST-Z", "31%"}},
		"attach_part_missing": {domain.ShotTimelineIssue{Code: domain.BuildIssueAttachPartMissing, Text: "extra_placements: attach_to …",
			AssetID: "AST-A", Part: "head"}, domain.MSAttachPart, []string{"“head”", "AST-A"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newMotionAIRig(t)
			ctx := context.Background()
			r.board.check = domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{tc.issue}}
			r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
			capture := NewExternalAIRun(ExternalAICapture, "")
			if _, err := r.desk.GenerateBeat(WithExternalAI(ctx, capture), project, "b1", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
				t.Fatalf("a capture run stops at the preview, got %v", err)
			}
			raw, _ := capture.Preview()
			var pv MotionBeatPreview
			if err := json.Unmarshal(raw, &pv); err != nil {
				t.Fatal(err)
			}
			hasError := func(checks []domain.MotionCheck) *domain.MotionCheck {
				for i, c := range checks {
					if c.Code == tc.code && c.Level == domain.MotionLevelError && c.ShotID == "SH-001" {
						return &checks[i]
					}
				}
				return nil
			}
			c := hasError(pv.Checks)
			if c == nil {
				t.Fatalf("the preview shows a %s error: %+v", tc.code, pv.Checks)
			}
			for _, w := range tc.words {
				if !strings.Contains(c.Text, w) {
					t.Errorf("the item lacks %q: %s", w, c.Text)
				}
			}
			if len(pv.ParamIssues) != 0 {
				t.Errorf("param_issues of the preview only name actions: %+v", pv.ParamIssues)
			}

			paste := NewExternalAIRun(ExternalAIPaste, b1Reply).AfterPreview(raw)
			st, err := r.desk.GenerateBeat(WithExternalAI(ctx, paste), project, "b1", "")
			if err != nil {
				t.Fatal(err)
			}
			if hasError(st.Checks) == nil || st.ErrorCount == 0 {
				t.Fatalf("the applied draft keeps the %s error: %+v", tc.code, st.Checks)
			}
			st, err = r.desk.State(ctx, project)
			if err != nil {
				t.Fatal(err)
			}
			if hasError(st.Checks) == nil || st.CanLock {
				t.Fatalf("the stored error blocks the lock: can_lock %v, %+v", st.CanLock, st.Checks)
			}

			st, err = r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, map[string]any{"duration_seconds": 4}))
			if err != nil {
				t.Fatal(err)
			}
			if hasError(st.Checks) != nil {
				t.Errorf("an edited shot drops what the builder found on the old one: %+v", st.Checks)
			}
		})
	}
}
