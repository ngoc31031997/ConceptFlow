package application

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"visual/internal/domain"
)

func TestMotionFixShotPreviewsThenStoresOnlyThatShot(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	// An action on an asset the shot does not have is a failed check to fix.
	broken := strings.Replace(b1Reply, `"target_asset_id":"AST-A"`, `"target_asset_id":"AST-NOPE"`, 1)
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{broken}
	if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); err != nil {
		t.Fatal(err)
	}
	before := r.draftRevision(t)

	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := r.desk.FixShot(WithExternalAI(ctx, capture), project, "SH-001", "giữ nhịp chậm"); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	if r.draftRevision(t) != before {
		t.Fatal("the preview must store nothing")
	}
	asked := r.llm.asked[len(r.llm.asked)-1].System
	for _, want := range []string{"CHỈ SỬA shot SH-001", "- MS-ASSET-REF: ", "chỉ được dùng các tài sản của shot này: AST-A", "giữ nhịp chậm"} {
		if !strings.Contains(asked, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	var pv MotionBeatPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if len(pv.Shots) != 1 || pv.Shots[0].ShotID != "SH-001" || pv.Shots[0].Actions[0].TargetAssetID != "AST-A" {
		t.Fatalf("preview %+v", pv)
	}

	paste := NewExternalAIRun(ExternalAIPaste, b1Reply).AfterPreview(raw)
	st, err := r.desk.FixShot(WithExternalAI(ctx, paste), project, "SH-001", "giữ nhịp chậm")
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Beats[0].Shots[0].Actions[0].TargetAssetID; got != "AST-A" {
		t.Fatalf("the shot was not fixed, it still moves %s", got)
	}
	for _, s := range st.Beats[1].Shots {
		if s.HasMotion() {
			t.Fatalf("a shot outside the fix was written: %s", s.ShotID)
		}
	}
	if _, err := r.desk.FixShot(ctx, project, "SH-001", ""); !errors.Is(err, domain.ErrShotHasNoErrors) {
		t.Fatalf("a shot with no failed check is refused, got %v", err)
	}
}

func TestMotionShotFixIgnoresTheOtherShotsOfTheReply(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	other := `{"shot_id":"SH-999","is_static":true,"duration_seconds":1,"start_state":{},"actions":[],"end_state":{},"narration_sync":[],"transition_out":null,"technical_risks":[]}`
	proposals, err := domain.ParseMotionReply([]byte(strings.Replace(b1Reply, `{"shots":[`, `{"shots":[`+other+`,`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	pv, err := r.desk.PreviewShotFix(ctx, project, "SH-001", proposals)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Shots) != 1 || pv.Shots[0].ShotID != "SH-001" {
		t.Fatalf("preview %+v", pv)
	}
	if _, err := r.desk.PreviewShotFix(ctx, project, "SH-001", proposals[:1]); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Fatalf("a reply without the shot is refused, got %v", err)
	}
}

func TestMotionShotFixReplacesTheCreatorFieldsItChanges(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	broken := strings.Replace(b1Reply, `"target_asset_id":"AST-A"`, `"target_asset_id":"AST-NOPE"`, 1)
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{broken}
	if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); err != nil {
		t.Fatal(err)
	}
	// The Creator owns every field of the broken shot, and one of another shot.
	rec, err := r.desk.draft(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	rec.CreatorFields = addCreatorFields(addCreatorFields(rec.CreatorFields, "SH-001", domain.MotionShotFields), "SH-002", []string{domain.ShotFieldActions})
	if _, err := r.desk.store.SaveMotionDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}

	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := r.desk.FixShot(WithExternalAI(ctx, capture), project, "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	if asked := r.llm.asked[len(r.llm.asked)-1].System; strings.Contains(asked, "SH-001.actions") {
		t.Error("the prompt tells the model to keep a field it is asked to fix")
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	var pv MotionBeatPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if got := pv.CreatorReplaced["SH-001"]; !slices.Equal(got, []string{domain.ShotFieldActions}) {
		t.Fatalf("only the changed field is replaced, got %v", got)
	}

	paste := NewExternalAIRun(ExternalAIPaste, b1Reply).AfterPreview(raw)
	st, err := r.desk.FixShot(WithExternalAI(ctx, paste), project, "SH-001", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Beats[0].Shots[0].Actions[0].TargetAssetID; got != "AST-A" {
		t.Fatalf("the Creator's actions kept the failed check, it still moves %s", got)
	}
	after, err := r.desk.draft(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(after.CreatorFields, "SH-001.actions") {
		t.Error("a replaced field must stop counting as the Creator's")
	}
	for _, p := range []string{"SH-001.duration_seconds", "SH-002.actions"} {
		if !slices.Contains(after.CreatorFields, p) {
			t.Errorf("%s was not changed and stays the Creator's", p)
		}
	}
}

func TestMotionFixShotRewritesDroppedParamsAndDrawsTheStill(t *testing.T) {
	r := newMotionAIRig(t)
	ctx := context.Background()
	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1ReplyBadParams}
	if _, err := r.desk.GenerateBeat(ctx, project, "b1", ""); err != nil {
		t.Fatal(err)
	}

	r.llm.replies[domain.PromptRoleMotionSpecBeat] = []string{b1Reply}
	capture := NewExternalAIRun(ExternalAICapture, "")
	if _, err := r.desk.FixShot(WithExternalAI(ctx, capture), project, "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("dropped params open the fix, which stops at the preview: %v", err)
	}
	asked := r.llm.asked[len(r.llm.asked)-1].System
	for _, want := range []string{
		"CHỈ SỬA shot SH-001. Các shot khác của beat trả lại y nguyên như bản đang có, kể cả params của từng hành động và extra_placements.",
		"- MS-PARAMS: SH-001 · ACT-001 (translate): AI ghi tham số sai (",
		"chỉ được dùng các tài sản của shot này: AST-A. Tài sản trong đó mà khung chưa đặt thì đặt trong extra_placements của SH-001.",
		"Mọi hành động của SH-001 có params đủ và đúng bảng tham số, kể cả hành động không bị máy kiểm báo.",
	} {
		if !strings.Contains(asked, want) {
			t.Errorf("the fix note lacks %q", want)
		}
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	var pv MotionBeatPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if len(pv.Stills) != 1 || pv.Stills[0].ShotID != "SH-001" || pv.Stills[0].StillPNGBase64 == "" || len(pv.ParamIssues) != 0 || len(pv.Checks) != 0 {
		t.Fatalf("the fix preview has the shot's still and no issue left: %+v", pv)
	}
	if len(r.board.checked) != 2 {
		t.Fatalf("two timeline-checks (first and last frame) for the fixed shot, got %d", len(r.board.checked))
	}

	paste := NewExternalAIRun(ExternalAIPaste, b1Reply).AfterPreview(raw)
	if _, err := r.desk.FixShot(WithExternalAI(ctx, paste), project, "SH-001", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.board.checked) != 2 {
		t.Fatal("applying the fix must not draw the still again")
	}
	rec, err := r.store.MotionDraft(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.ParamIssues) != 0 || !rec.Doc.Shots[0].Actions[0].HasParams() || len(rec.Doc.Shots[0].ExtraPlacements) != 1 {
		t.Fatalf("the fix stores its params and extra placement and drops the old issue: %+v %+v", rec.ParamIssues, rec.Doc.Shots[0])
	}
}
