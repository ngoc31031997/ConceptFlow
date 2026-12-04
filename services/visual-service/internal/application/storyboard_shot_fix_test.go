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

// shotFixTemplate names every variable the layout fix fills, so one the code
// forgets shows up as a leftover {{name}}.
const shotFixTemplate = "SHOT {{shot}}\nFRAME {{frame_error}}\nPROBLEMS {{problems}}\nASSETS {{assets}}\nPOSITIONS {{positions}}\nCAMERA {{camera_views}}\nNOTE {{note}}"

// shotFixPrompts serves the shipped prompts and a template for the layout fix.
type shotFixPrompts struct{ seedPrompts }

func (p shotFixPrompts) ActiveTemplate(ctx context.Context, role string) (string, error) {
	if role == domain.PromptRoleStoryboardShotFix {
		return shotFixTemplate, nil
	}
	return p.seedPrompts.ActiveTemplate(ctx, role)
}

const frameFailure = "rendering từ chối: hai đối tượng chồng lên nhau"

// newShotFixFixture is step 11 with approved assets, an approved asset list and
// VP-001 written with one shot, SH-001, whose frame drawing failed.
func newShotFixFixture(t *testing.T) *sbFixture {
	t.Helper()
	f := newSbFixture(t)
	f.desk.WithAI(NewExternalAIProvider(f.llm, f.llm), shotFixPrompts{}, sbModels{}, 1000)
	f.approvedAssets()
	f.must(f.desk.ApproveAssets(f.ctx, project))
	f.rendering.frameErr = errors.New(frameFailure)
	f.writeUnit1()
	f.rendering.frameErr, f.rendering.frames, f.llm.calls, f.llm.asked = nil, nil, nil, nil
	return f
}

func fixReply(subjectPos, camera string, refs ...string) string {
	raw, _ := json.Marshal(refs)
	return fmt.Sprintf(`{"composition":{"subject":"AST-ASTRO-001","subject_position":%q,"main_object":"","main_object_position":"","camera_view":%q},"asset_refs":%s}`,
		subjectPos, camera, raw)
}

func (f *sbFixture) snapshot() string { return fmt.Sprint(f.store.units) }

func (f *sbFixture) previewFix(reply string) (json.RawMessage, shotFixPreview) {
	f.t.Helper()
	run := NewExternalAIRun(ExternalAIPreview, reply)
	if _, err := f.desk.FixShot(WithExternalAI(f.ctx, run), project, "VP-001", "SH-001", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		f.t.Fatalf("preview mode stops once the reply is read: %v", err)
	}
	raw, ok := run.Preview()
	if !ok {
		f.t.Fatal("the preview stop keeps no preview")
	}
	var p shotFixPreview
	if err := json.Unmarshal(raw, &p); err != nil {
		f.t.Fatal(err)
	}
	return raw, p
}

func (f *sbFixture) applyFix(reply string, preview json.RawMessage) (*StoryboardScreen, error) {
	run := NewExternalAIRun(ExternalAIPaste, reply).AfterPreview(preview)
	return f.desk.FixShot(WithExternalAI(f.ctx, run), project, "VP-001", "SH-001", "")
}

func TestStoryboardShotFix_ThePreviewShowsTheLayoutBeforeAndAfterAndWritesNothing(t *testing.T) {
	f := newShotFixFixture(t)
	before := f.snapshot()
	run := NewExternalAIRun(ExternalAIPreview, fixReply("center_left", domain.CameraMedium, "AST-ASTRO-001", "AST-SPACE-001"))
	if _, err := f.desk.FixShot(WithExternalAI(f.ctx, run), project, "VP-001", "SH-001", "dời sang trái"); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("preview mode stops once the reply is read: %v", err)
	}
	raw, _ := run.Preview()
	var p shotFixPreview
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if p.Before.Composition.SubjectPosition != "lower_left" || p.After.Composition.SubjectPosition != "center_left" ||
		p.After.Composition.CameraView != domain.CameraMedium || len(p.After.AssetRefs) != 2 || len(p.CreatorKept) != 0 {
		t.Errorf("the preview holds the layout before and after: %s", raw)
	}
	if f.snapshot() != before || len(f.rendering.frames) != 0 {
		t.Error("the preview stop must store nothing and draw nothing")
	}
	prompt := f.llm.calls[0].System
	for _, want := range []string{`"shot_id":"SH-001"`, frameFailure, domain.CheckShotFrame, "AST-SPACE-001", "lower_center", "comparison", "dời sang trái"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "{{") {
		t.Errorf("every variable is filled:\n%s", prompt)
	}
	if f.llm.calls[0].Role != domain.PromptRoleStoryboardShotFix || f.llm.calls[0].Step != StoryboardStep {
		t.Errorf("call %+v", f.llm.calls[0])
	}
}

func TestStoryboardShotFix_ApplyingSavesTheLayoutAndDrawsTheShotOnce(t *testing.T) {
	f := newShotFixFixture(t)
	// The shot is drawn and approved, so applying the fix has to reopen it.
	f.must(f.desk.DrawFrame(f.ctx, project, "VP-001", "SH-001"))
	f.must(f.desk.ApproveShot(f.ctx, project, "VP-001", "SH-001"))
	f.rendering.frames = nil
	reply := fixReply("center_left", domain.CameraMedium, "AST-ASTRO-001", "AST-SPACE-001")
	preview, _ := f.previewFix(reply)
	st := f.must(f.applyFix(reply, preview))
	sh := unitOf(st, "VP-001").Shots[0]
	if sh.Composition.SubjectPosition != "center_left" || sh.Composition.CameraView != domain.CameraMedium || sh.Status != domain.UnitPending {
		t.Errorf("the fixed layout is stored and the shot goes back to review: %+v", sh)
	}
	if sh.ShotPurpose != "mở" || len(sh.ScriptRefs) != 1 || sh.OnScreenText[0].Text != "Góc nhìn A" {
		t.Errorf("the fields outside the layout stay: %+v", sh)
	}
	if len(f.rendering.frames) != 1 || f.rendering.frames[0].ShotID != "SH-001" {
		t.Fatalf("the frame of the shot is drawn exactly once: %d requests", len(f.rendering.frames))
	}
	if !sh.Frame.Drawn || sh.Frame.Error != "" {
		t.Errorf("the new drawing replaces the frame error: %+v", sh.Frame)
	}
}

func TestStoryboardShotFix_AReplyThatDoesNotFitWritesAndDrawsNothing(t *testing.T) {
	good := fixReply("center_left", domain.CameraWide, "AST-ASTRO-001", "AST-SPACE-001")
	cases := map[string]string{
		"an unknown key":                 strings.Replace(good, `"asset_refs"`, `"notes":[],"asset_refs"`, 1),
		"no asset_refs":                  `{"composition":{"subject":"AST-ASTRO-001","subject_position":"center","main_object":"","main_object_position":"","camera_view":"wide"}}`,
		"position outside the list":      fixReply("somewhere", domain.CameraWide, "AST-ASTRO-001"),
		"camera outside the list":        fixReply("center", "drone", "AST-ASTRO-001"),
		"an asset that is not approved":  fixReply("center", domain.CameraWide, "AST-ASTRO-001", "AST-GHOST-001"),
		"a placed asset not in the refs": fixReply("center", domain.CameraWide, "AST-SPACE-001"),
		"two things on one position": `{"composition":{"subject":"AST-ASTRO-001","subject_position":"center","main_object":"Hố đen","main_object_position":"center","camera_view":"wide"},` +
			`"asset_refs":["AST-ASTRO-001"]}`,
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			f := newShotFixFixture(t)
			before := f.snapshot()
			f.queue(domain.PromptRoleStoryboardShotFix, reply)
			if _, err := f.desk.FixShot(f.ctx, project, "VP-001", "SH-001", ""); !errors.Is(err, domain.ErrUnreadableReply) {
				t.Fatalf("want ErrUnreadableReply, got %v", err)
			}
			if f.snapshot() != before || len(f.rendering.frames) != 0 {
				t.Error("nothing may be stored or drawn")
			}
			if len(f.llm.asked) != 1 {
				t.Errorf("one model turn and no second try: %d turns", len(f.llm.asked))
			}
		})
	}
}

func TestStoryboardShotFix_GuardsRunBeforeAnyModelCall(t *testing.T) {
	f := newShotFixFixture(t)
	if _, err := f.desk.FixShot(f.ctx, project, "VP-001", "SH-099", ""); !errors.Is(err, domain.ErrUnknownShot) {
		t.Errorf("unknown shot: want ErrUnknownShot, got %v", err)
	}
	if _, err := f.desk.FixShot(f.ctx, project, "VP-099", "SH-001", ""); !errors.Is(err, domain.ErrUnknownPlanUnit) {
		t.Errorf("unknown unit: want ErrUnknownPlanUnit, got %v", err)
	}
	if _, err := f.desk.FixShot(f.ctx, project, "VP-002", "SH-001", ""); !errors.Is(err, domain.ErrUnknownShot) {
		t.Errorf("a shot of another unit: want ErrUnknownShot, got %v", err)
	}
	_, finish := f.desk.running.start(context.Background(), project, "VP-001")
	if _, err := f.desk.FixShot(f.ctx, project, "VP-001", "SH-001", ""); !errors.Is(err, domain.ErrUnitRunning) {
		t.Errorf("a run under way: want ErrUnitRunning, got %v", err)
	}
	finish()
	f.must(f.desk.UnapproveAssets(f.ctx, project))
	before := f.snapshot()
	if _, err := f.desk.FixShot(f.ctx, project, "VP-001", "SH-001", ""); !errors.Is(err, domain.ErrAssetListNotApproved) {
		t.Errorf("asset list not approved: want ErrAssetListNotApproved, got %v", err)
	}
	if len(f.llm.calls) != 0 || f.snapshot() != before || len(f.rendering.frames) != 0 {
		t.Error("a refused fix asks no model, stores nothing and draws nothing")
	}
}

func TestStoryboardShotFix_ApplyingIsRefusedWhenTheLayoutChangedAfterThePreview(t *testing.T) {
	f := newShotFixFixture(t)
	reply := fixReply("center_left", domain.CameraMedium, "AST-ASTRO-001", "AST-SPACE-001")
	preview, _ := f.previewFix(reply)
	f.must(f.desk.EditShot(f.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"composition": map[string]string{
		"subject": "AST-ASTRO-001", "subject_position": "upper_right", "main_object": "", "main_object_position": "", "camera_view": "close"}})))
	before, frames := f.snapshot(), len(f.rendering.frames)
	if _, err := f.applyFix(reply, preview); !errors.Is(err, domain.ErrShotChangedSincePreview) {
		t.Fatalf("want ErrShotChangedSincePreview, got %v", err)
	}
	if f.snapshot() != before || len(f.rendering.frames) != frames {
		t.Error("a refused apply stores nothing and draws nothing")
	}
	// A change outside the layout leaves the preview standing.
	g := newShotFixFixture(t)
	preview, _ = g.previewFix(reply)
	g.must(g.desk.EditShot(g.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"shot_purpose": "của Creator"})))
	st := g.must(g.applyFix(reply, preview))
	if sh := unitOf(st, "VP-001").Shots[0]; sh.Composition.SubjectPosition != "center_left" || sh.ShotPurpose != "của Creator" {
		t.Errorf("the fix applies over a shot whose layout did not change: %+v", sh)
	}
}

func TestStoryboardShotFix_ALayoutFieldTheCreatorWroteIsKeptAndReported(t *testing.T) {
	f := newShotFixFixture(t)
	f.must(f.desk.EditShot(f.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"composition": map[string]string{
		"subject": "AST-ASTRO-001", "subject_position": "upper_right", "main_object": "", "main_object_position": "", "camera_view": "close"}})))
	f.rendering.frames = nil
	reply := fixReply("center_left", domain.CameraMedium, "AST-ASTRO-001")
	preview, p := f.previewFix(reply)
	if len(p.CreatorKept) != 1 || p.CreatorKept[0] != "SH-001.composition" || p.After.Composition.SubjectPosition != "upper_right" || len(p.After.AssetRefs) != 1 {
		t.Errorf("the preview keeps the Creator's composition, takes the AI's asset refs and names what it kept: %+v", p)
	}
	st := f.must(f.applyFix(reply, preview))
	sh := unitOf(st, "VP-001").Shots[0]
	if sh.Composition.SubjectPosition != "upper_right" || sh.Composition.CameraView != domain.CameraClose || len(sh.AssetRefs) != 1 || sh.AssetRefs[0].AssetID != "AST-ASTRO-001" {
		t.Errorf("the Creator's composition stays and the AI's asset refs are stored: %+v", sh)
	}
	if len(f.rendering.frames) != 1 {
		t.Errorf("the frame is drawn once: %d requests", len(f.rendering.frames))
	}
}

func shotFixReq(note string) AIRunRequest {
	body, _ := json.Marshal(map[string]string{"note": note})
	return AIRunRequest{Method: "POST", Path: "/v1/projects/" + project + "/storyboard/units/VP-001/shots/SH-001/fix", Body: string(body)}
}

func TestStoryboardShotFix_ARunAppliesThePreviewedFixOnlyWhileTheLayoutStands(t *testing.T) {
	f := newShotFixFixture(t)
	runs, _ := newRuns(f)
	reply := fixReply("center_left", domain.CameraMedium, "AST-ASTRO-001", "AST-SPACE-001")
	run, err := runs.Start(f.ctx, project, "Sửa bố cục SH-001", shotFixReq("ghi chú"), AIRunManual)
	if err != nil {
		t.Fatal(err)
	}
	if run, err = runs.Reply(f.ctx, project, run.ID, reply); err != nil || run.Status != AIRunReady {
		t.Fatalf("the reply is read into a preview: %+v %v", run, err)
	}
	f.must(f.desk.EditShot(f.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"composition": map[string]string{
		"subject": "AST-ASTRO-001", "subject_position": "upper_right", "main_object": "", "main_object_position": "", "camera_view": "close"}})))
	before, frames := f.snapshot(), len(f.rendering.frames)
	run, _, err = runs.Apply(f.ctx, project, run.ID)
	if err == nil || run.Status != AIRunUnreadable || !strings.Contains(run.Error, domain.ErrShotChangedSincePreview.Error()) {
		t.Fatalf("a fix of a layout that changed since its preview is refused: %+v %v", run, err)
	}
	if f.snapshot() != before || len(f.rendering.frames) != frames {
		t.Error("a refused apply stores nothing and draws nothing")
	}
	// A new run over the layout as it is now applies; the Creator's composition
	// stays and the AI's asset refs drop the backdrop.
	run, err = runs.Start(f.ctx, project, "Sửa bố cục SH-001", shotFixReq(""), AIRunManual)
	if err != nil {
		t.Fatal(err)
	}
	if run, err = runs.Reply(f.ctx, project, run.ID, fixReply("center_left", domain.CameraMedium, "AST-ASTRO-001")); err != nil || run.Status != AIRunReady {
		t.Fatalf("the reply is read into a preview: %+v %v", run, err)
	}
	f.rendering.frames = nil
	run, _, err = runs.Apply(f.ctx, project, run.ID)
	if err != nil || run.Status != AIRunApplied || len(f.rendering.frames) != 1 {
		t.Fatalf("the fix applies and draws the frame once: %+v %v (%d draws)", run, err, len(f.rendering.frames))
	}
}

func TestStoryboardShotFix_TheShippedPromptAsksForEveryVariableTheCodeFills(t *testing.T) {
	tpl, err := seedPrompts{}.ActiveTemplate(context.Background(), domain.PromptRoleStoryboardShotFix)
	if err != nil {
		t.Fatal(err)
	}
	f := newShotFixFixture(t)
	data, err := f.desk.load(f.ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	vars := shotFixVars(data, project, "VP-001", data.units["VP-001"].Shots[0], nil, "")
	out := renderTemplate(tpl, vars)
	if strings.Contains(out, "{{") {
		t.Errorf("a variable is left unfilled:\n%s", out)
	}
	for name := range vars {
		if !strings.Contains(tpl, "{{"+name+"}}") {
			t.Errorf("the code fills {{%s}} but the shipped prompt does not use it", name)
		}
	}
}
