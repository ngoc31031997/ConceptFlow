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

// findingFixTemplate names every variable the finding fix fills, so one the
// code forgets shows up as a leftover {{name}}.
const findingFixTemplate = "SHOT {{shot}}\nFINDING {{finding}}\nNEIGHBOURS {{neighbours}}\nASSETS {{assets}}\nPOSITIONS {{positions}}\nCAMERA {{camera_views}}\nNOTE {{note}}"

// findingFixPrompts serves the shipped prompts and a template for the finding fix.
type findingFixPrompts struct{ seedPrompts }

func (p findingFixPrompts) ActiveTemplate(ctx context.Context, role string) (string, error) {
	if role == domain.PromptRoleStoryboardFindingFix {
		return findingFixTemplate, nil
	}
	return p.seedPrompts.ActiveTemplate(ctx, role)
}

// newFindingFixFixture is step 11 with approved assets, an approved asset list,
// VP-001 written with one shot, SH-001, and a review of beat b1 that left three
// open findings: f1 on SH-001, f2 on the asset AST-ASTRO-001 and f3 on VP-001.
func newFindingFixFixture(t *testing.T) *sbFixture {
	t.Helper()
	f := newSbFixture(t)
	f.desk.WithAI(NewExternalAIProvider(f.llm, f.llm), findingFixPrompts{}, sbModels{}, 1000)
	f.approvedAssets()
	f.must(f.desk.ApproveAssets(f.ctx, project))
	f.writeUnit1()
	f.queue(domain.PromptRoleStoryboardReview, reviewReply(
		sbFinding("consistency", "SH-001", "composition", "phi hành gia lệch khỏi shot trước", ""),
		sbFinding("consistency", "AST-ASTRO-001", "portrayal", "lệch", "Phi hành gia thật"),
		sbFinding("accuracy", "VP-001", "", "sai", "")))
	f.must(f.desk.Review(f.ctx, project, "b1", ""))
	f.rendering.frames, f.llm.calls, f.llm.asked = nil, nil, nil
	return f
}

// findingFixReplyText is an AI reply that writes the five fixable fields of a
// shot: the astronaut at subjectPos over the refs.
func findingFixReplyText(purpose, subjectPos, action string, text []domain.ShotLabel, refs ...string) string {
	raw := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	return fmt.Sprintf(`{"shot_purpose":%q,"composition":{"subject":"AST-ASTRO-001","subject_position":%q,"main_object":"","main_object_position":"","camera_view":"wide"},"action_summary":%q,"on_screen_text":%s,"asset_refs":%s}`,
		purpose, subjectPos, action, raw(text), raw(refs))
}

// sameFrameReply keeps the layout and the text of the stored SH-001 and rewrites
// only its purpose and action summary.
var sameFrameReply = findingFixReplyText("mở rõ hơn", "lower_left", "cảnh mới", labelsA, "AST-ASTRO-001", "AST-SPACE-001")

// movedReply moves the astronaut to the centre left.
var movedReply = findingFixReplyText("mở", "center_left", "cảnh", labelsA, "AST-ASTRO-001", "AST-SPACE-001")

func (f *sbFixture) findingState(st *StoryboardScreen, id string) string {
	f.t.Helper()
	for _, x := range st.Review.Findings {
		if x.ID == id {
			return x.State
		}
	}
	f.t.Fatalf("no finding %s on the screen", id)
	return ""
}

func (f *sbFixture) previewFindingFix(reply string) (json.RawMessage, findingFixPreview) {
	f.t.Helper()
	run := NewExternalAIRun(ExternalAIPreview, reply)
	if _, err := f.desk.FixFinding(WithExternalAI(f.ctx, run), project, "f1", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		f.t.Fatalf("preview mode stops once the reply is read: %v", err)
	}
	raw, ok := run.Preview()
	if !ok {
		f.t.Fatal("the preview stop keeps no preview")
	}
	var p findingFixPreview
	if err := json.Unmarshal(raw, &p); err != nil {
		f.t.Fatal(err)
	}
	return raw, p
}

func (f *sbFixture) applyFindingFix(reply string, preview json.RawMessage) (*StoryboardScreen, error) {
	run := NewExternalAIRun(ExternalAIPaste, reply).AfterPreview(preview)
	return f.desk.FixFinding(WithExternalAI(f.ctx, run), project, "f1", "")
}

func TestStoryboardFindingFix_ThePreviewShowsTheFieldsBeforeAndAfterAndWritesNothing(t *testing.T) {
	f := newFindingFixFixture(t)
	before := f.snapshot()
	run := NewExternalAIRun(ExternalAIPreview, movedReply)
	if _, err := f.desk.FixFinding(WithExternalAI(f.ctx, run), project, "f1", "khớp shot trước"); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("preview mode stops once the reply is read: %v", err)
	}
	raw, _ := run.Preview()
	var p findingFixPreview
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if p.FindingID != "f1" || p.ShotID != "SH-001" || p.Before.Composition.SubjectPosition != "lower_left" ||
		p.After.Composition.SubjectPosition != "center_left" || len(p.CreatorKept) != 0 ||
		len(p.Changed) != 1 || p.Changed[0] != "composition" {
		t.Errorf("the preview holds the five fields before and after and names what changes: %s", raw)
	}
	if f.snapshot() != before || len(f.rendering.frames) != 0 {
		t.Error("the preview stop must store nothing and draw nothing")
	}
	prompt := f.llm.calls[0].System
	for _, want := range []string{`"shot_id":"SH-001"`, "phi hành gia lệch khỏi shot trước", "Trường: composition",
		"Liền trước: " + none, "Liền sau: " + none, "AST-SPACE-001", "lower_center", "khớp shot trước"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "{{") {
		t.Errorf("every variable is filled:\n%s", prompt)
	}
	if f.llm.calls[0].Role != domain.PromptRoleStoryboardFindingFix || f.llm.calls[0].Step != StoryboardStep {
		t.Errorf("call %+v", f.llm.calls[0])
	}
}

func TestStoryboardFindingFix_ApplyingStoresTheShotMarksTheFindingFixedAndDrawsOnceWhenTheLayoutChanged(t *testing.T) {
	f := newFindingFixFixture(t)
	f.must(f.desk.ApproveShot(f.ctx, project, "VP-001", "SH-001"))
	preview, _ := f.previewFindingFix(movedReply)
	st := f.must(f.applyFindingFix(movedReply, preview))
	sh := unitOf(st, "VP-001").Shots[0]
	if sh.Composition.SubjectPosition != "center_left" || sh.Status != domain.UnitPending {
		t.Errorf("the fix is stored and the shot goes back to review: %+v", sh)
	}
	if len(sh.ScriptRefs) != 1 || sh.ScriptRefs[0] != "b1.1" || len(sh.CreatorFields) != 0 {
		t.Errorf("the script refs stay and no field becomes the Creator's: %+v", sh)
	}
	if got := f.findingState(st, "f1"); got != domain.FindingFixed {
		t.Errorf("the finding is fixed, got %q", got)
	}
	if got := f.findingState(st, "f2"); got != domain.FindingOpen {
		t.Errorf("the other findings stay open, got %q", got)
	}
	if len(f.rendering.frames) != 1 || f.rendering.frames[0].ShotID != "SH-001" {
		t.Fatalf("the frame of the shot is drawn exactly once: %d requests", len(f.rendering.frames))
	}
	if _, err := f.desk.FixFinding(f.ctx, project, "f1", ""); !errors.Is(err, domain.ErrFindingNotApplicable) {
		t.Errorf("a fixed finding is not fixed again: %v", err)
	}
}

func TestStoryboardFindingFix_AFixThatLeavesTheFrameAsItIsDrawsNothing(t *testing.T) {
	f := newFindingFixFixture(t)
	preview, p := f.previewFindingFix(sameFrameReply)
	if strings.Join(p.Changed, ",") != "shot_purpose,action_summary" {
		t.Errorf("only the purpose and the action change: %v", p.Changed)
	}
	st := f.must(f.applyFindingFix(sameFrameReply, preview))
	sh := unitOf(st, "VP-001").Shots[0]
	if sh.ShotPurpose != "mở rõ hơn" || sh.ActionSummary != "cảnh mới" {
		t.Errorf("the fix is stored: %+v", sh)
	}
	if f.findingState(st, "f1") != domain.FindingFixed {
		t.Error("the finding is fixed")
	}
	if len(f.rendering.frames) != 0 {
		t.Errorf("no frame is drawn when its layout, text and assets stay: %d requests", len(f.rendering.frames))
	}
}

func TestStoryboardFindingFix_ApplyingIsRefusedWhenTheShotChangedAfterThePreview(t *testing.T) {
	f := newFindingFixFixture(t)
	preview, _ := f.previewFindingFix(movedReply)
	f.must(f.desk.EditShot(f.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"action_summary": "của Creator"})))
	before, frames := f.snapshot(), len(f.rendering.frames)
	if _, err := f.applyFindingFix(movedReply, preview); !errors.Is(err, domain.ErrShotChangedSincePreview) {
		t.Fatalf("want ErrShotChangedSincePreview, got %v", err)
	}
	if f.snapshot() != before || len(f.rendering.frames) != frames {
		t.Error("a refused apply stores nothing and draws nothing")
	}
	// A change outside the five fields leaves the preview standing.
	g := newFindingFixFixture(t)
	preview, _ = g.previewFindingFix(movedReply)
	g.must(g.desk.EditShot(g.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"notes": []string{"ghi chú"}})))
	st := g.must(g.applyFindingFix(movedReply, preview))
	if sh := unitOf(st, "VP-001").Shots[0]; sh.Composition.SubjectPosition != "center_left" || len(sh.Notes) != 1 {
		t.Errorf("the fix applies over a shot whose five fields did not change: %+v", sh)
	}
}

func TestStoryboardFindingFix_AFieldTheCreatorWroteIsKeptAndReported(t *testing.T) {
	f := newFindingFixFixture(t)
	f.must(f.desk.EditShot(f.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"shot_purpose": "của Creator"})))
	f.rendering.frames = nil
	reply := findingFixReplyText("của AI", "center_left", "cảnh", labelsA, "AST-ASTRO-001", "AST-SPACE-001")
	preview, p := f.previewFindingFix(reply)
	if len(p.CreatorKept) != 1 || p.CreatorKept[0] != "SH-001.shot_purpose" || p.After.ShotPurpose != "của Creator" {
		t.Errorf("the preview keeps the Creator's purpose and names it: %+v", p)
	}
	st := f.must(f.applyFindingFix(reply, preview))
	sh := unitOf(st, "VP-001").Shots[0]
	if sh.ShotPurpose != "của Creator" || sh.Composition.SubjectPosition != "center_left" {
		t.Errorf("the Creator's purpose stays and the AI's composition is stored: %+v", sh)
	}
}

func TestStoryboardFindingFix_AReplyThatDoesNotFitWritesAndDrawsNothing(t *testing.T) {
	cases := map[string]string{
		"an unknown key":                strings.Replace(movedReply, `"asset_refs"`, `"notes":[],"asset_refs"`, 1),
		"an asset that is not approved": findingFixReplyText("mở", "center", "cảnh", nil, "AST-ASTRO-001", "AST-GHOST-001"),
		"an empty purpose":              findingFixReplyText(" ", "center", "cảnh", nil, "AST-ASTRO-001"),
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFindingFixFixture(t)
			before := f.snapshot()
			f.queue(domain.PromptRoleStoryboardFindingFix, reply)
			if _, err := f.desk.FixFinding(f.ctx, project, "f1", ""); !errors.Is(err, domain.ErrUnreadableReply) {
				t.Fatalf("want ErrUnreadableReply, got %v", err)
			}
			if f.snapshot() != before || len(f.rendering.frames) != 0 || len(f.llm.asked) != 1 {
				t.Errorf("one model turn, nothing stored, nothing drawn (%d turns)", len(f.llm.asked))
			}
		})
	}
}

func TestStoryboardFindingFix_GuardsRunBeforeAnyModelCall(t *testing.T) {
	f := newFindingFixFixture(t)
	before := f.snapshot()
	if _, err := f.desk.FixFinding(f.ctx, project, "f9", ""); !errors.Is(err, domain.ErrUnknownFinding) {
		t.Errorf("unknown finding: want ErrUnknownFinding, got %v", err)
	}
	if _, err := f.desk.FixFinding(f.ctx, project, "f2", ""); !errors.Is(err, domain.ErrFindingNotApplicable) {
		t.Errorf("a finding on an asset: want ErrFindingNotApplicable, got %v", err)
	}
	if _, err := f.desk.FixFinding(f.ctx, project, "f3", ""); !errors.Is(err, domain.ErrFindingNotApplicable) {
		t.Errorf("a finding on a unit: want ErrFindingNotApplicable, got %v", err)
	}
	_, finish := f.desk.running.start(context.Background(), project, "VP-001")
	if _, err := f.desk.FixFinding(f.ctx, project, "f1", ""); !errors.Is(err, domain.ErrUnitRunning) {
		t.Errorf("a run under way: want ErrUnitRunning, got %v", err)
	}
	finish()
	if len(f.llm.calls) != 0 || f.snapshot() != before {
		t.Error("a refused fix asks no model and stores nothing")
	}
	f.must(f.desk.AcceptFinding(f.ctx, project, "f1", "cố ý"))
	if _, err := f.desk.FixFinding(f.ctx, project, "f1", ""); !errors.Is(err, domain.ErrFindingNotApplicable) {
		t.Errorf("an accepted finding: want ErrFindingNotApplicable, got %v", err)
	}
	g := newFindingFixFixture(t)
	g.must(g.desk.UnapproveAssets(g.ctx, project))
	if _, err := g.desk.FixFinding(g.ctx, project, "f1", ""); !errors.Is(err, domain.ErrAssetListNotApproved) {
		t.Errorf("asset list not approved: want ErrAssetListNotApproved, got %v", err)
	}
	if len(f.llm.calls) != 0 || len(g.llm.calls) != 0 || len(f.rendering.frames) != 0 || len(g.rendering.frames) != 0 {
		t.Error("a refused fix asks no model and draws nothing")
	}
}

func TestStoryboardFindingFix_TheNeighboursAreTheShotsOnEitherSideInTheUnit(t *testing.T) {
	u := domain.UnitShots{Shots: []domain.Shot{{ShotID: "SH-001"}, {ShotID: "SH-002"}, {ShotID: "SH-003"}}}
	mid := neighboursText(u, 1)
	if !strings.Contains(mid, `Liền trước: {"shot_id":"SH-001"`) || !strings.Contains(mid, `Liền sau: {"shot_id":"SH-003"`) {
		t.Errorf("the middle shot has both neighbours:\n%s", mid)
	}
	if first := neighboursText(u, 0); !strings.Contains(first, "Liền trước: "+none) || !strings.Contains(first, `"SH-002"`) {
		t.Errorf("the first shot has no shot before it:\n%s", first)
	}
	if last := neighboursText(u, 2); !strings.Contains(last, "Liền sau: "+none) || !strings.Contains(last, `"SH-002"`) {
		t.Errorf("the last shot has no shot after it:\n%s", last)
	}
}

func TestStoryboardFindingFix_TheShippedPromptAsksForEveryVariableTheCodeFills(t *testing.T) {
	tpl, err := seedPrompts{}.ActiveTemplate(context.Background(), domain.PromptRoleStoryboardFindingFix)
	if err != nil {
		t.Fatal(err)
	}
	f := newFindingFixFixture(t)
	data, err := f.desk.load(f.ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	vars := findingFixVars(data.units["VP-001"], "VP-001", 0, data.review.Findings[0], nil, "")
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
