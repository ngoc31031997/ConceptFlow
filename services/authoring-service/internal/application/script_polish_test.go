package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"authoring/internal/domain"
)

// polishMarker is a phrase only the read-through prompt carries.
const polishMarker = "BIÊN TẬP VIÊN LỜI DẪN"

func polishLine(id, text string, facts ...string) domain.ScriptLine {
	if facts == nil {
		facts = []string{}
	}
	return domain.ScriptLine{ID: id, Text: text, Facts: facts}
}

// newPolishFixture writes dialogue for the three beats: b1.2 is the Creator's,
// b2.1 has its own spoken wording, F02 is said only by b2.2.
func newPolishFixture(t *testing.T) (*scriptFixture, *runsStore) {
	t.Helper()
	f := newScriptFixture(t)
	mine := polishLine("b1.2", "Câu Creator viết.")
	mine.Mine = true
	spoken := polishLine("b2.1", "Công thức D.", "F01")
	spoken.Spoken = "công thức đê"
	f.writeLines(t, "b1", domain.UnitApproved, polishLine("b1.1", "Mở đầu dài dòng.", "F01"), mine, polishLine("b1.3", "Câu ba.", "F01"))
	f.writeLines(t, "b2", domain.UnitApproved, spoken, polishLine("b2.2", "Chỉ câu này nói F02.", "F02"), polishLine("b2.3", "Như đã nói ở trên.", "F01"))
	f.writeLines(t, "b3", domain.UnitApproved, polishLine("b3.1", "Kết luận lần nữa.", "F03"), polishLine("b3.2", "Câu kết.", "F03"))
	runs := &runsStore{}
	f.uc.WithPolishRuns(runs)
	return f, runs
}

// readyPolishRun stores a ready read-through run with preview.
func readyPolishRun(t *testing.T, runs *runsStore, preview ScriptPolishPreview) string {
	t.Helper()
	raw, err := json.Marshal(preview)
	if err != nil {
		t.Fatal(err)
	}
	run, err := runs.CreateAIRun(context.Background(), AIRun{ProjectID: "p1", Path: polishPath("p1"), Status: AIRunReady, Channel: AIRunAPI, Method: "POST", Preview: raw})
	if err != nil {
		t.Fatal(err)
	}
	return run.ID
}

func TestPolishShowsTheWholeScriptAndProposesCheckedChangesWithoutStoringAnything(t *testing.T) {
	f, _ := newPolishFixture(t)
	f.llm.replies[polishMarker] = `{"changes":[` +
		`{"line_id":"b1.1","text":"Mở đầu gọn.","why":"giọng khô"},` +
		`{"line_id":"b1.2","text":"AI sửa câu Creator.","why":"lặp"},` +
		`{"line_id":"b2.2","text":"","why":"lặp"},` +
		`{"line_id":"b2.3","text":"Câu nối mới.","facts":["F02"],"why":"trả lời câu không ai hỏi"}]}`
	preview, err := f.uc.Polish(context.Background(), "p1", "bớt lặp")
	if err != nil {
		t.Fatalf("Polish: %v", err)
	}
	if len(f.llm.systems) != 1 {
		t.Fatalf("%d model calls, want one for the whole script", len(f.llm.systems))
	}
	prompt := f.llm.systems[0]
	for _, want := range []string{"b1.2 «CỦA CREATOR»: Câu Creator viết.", "b2.1: Công thức D. [F01] (đọc: công thức đê)", "b3.2: Câu kết. [F03]", "bớt lặp"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "b1.1 «CỦA CREATOR»") {
		t.Error("an AI line is marked as the Creator's")
	}
	if len(preview.Changes) != 4 {
		t.Fatalf("changes = %+v, want all four back", preview.Changes)
	}
	if c := preview.Changes[0]; c.Dropped || c.Before != "Mở đầu dài dòng." || c.After != "Mở đầu gọn." || c.Beat != "b1" {
		t.Errorf("valid edit = %+v", c)
	}
	if c := preview.Changes[1]; !c.Dropped || c.DropReason != domain.PolishDropCreatorLine {
		t.Errorf("a change of the Creator's line must be dropped, got %+v", c)
	}
	if c := preview.Changes[2]; !c.Dropped || c.DropReason != domain.PolishDropFactsOnly {
		t.Errorf("removing the only line that says F02 changes the facts and must be dropped, got %+v", c)
	}
	if c := preview.Changes[3]; c.Dropped {
		t.Errorf("an edit stays valid; the facts it sent are ignored, got %+v", c)
	}
	if s := f.script(t, "b1"); s.Lines[0].Text != "Mở đầu dài dòng." {
		t.Errorf("Polish stored a change: %+v", s.Lines[0])
	}
}

func TestPolishStopsAtThePreviewInARun(t *testing.T) {
	f, _ := newPolishFixture(t)
	f.llm.replies[polishMarker] = `{"changes":[{"line_id":"b1.1","text":"Mở đầu gọn.","why":"giọng"}]}`
	run := NewExternalAIRun(ExternalAIPreview, "")
	ctx := WithExternalAI(context.Background(), run)
	// The fake provider answers directly, so the preview point is reached as with a pasted reply.
	if _, err := f.uc.Polish(ctx, "p1", ""); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("err = %v, want the run to stop at its preview", err)
	}
	raw, ok := run.Preview()
	if !ok || !strings.Contains(string(raw), `"after":"Mở đầu gọn."`) {
		t.Errorf("preview = %s, want the change", raw)
	}
}

func TestPolishRefusesWhileABeatHasNoDialogue(t *testing.T) {
	f := newScriptFixture(t)
	f.writeLines(t, "b1", domain.UnitPending, polishLine("b1.1", "Một.", "F01"))
	f.writeLines(t, "b2", domain.UnitPending, polishLine("b2.1", "Hai.", "F02"))
	_, err := f.uc.Polish(context.Background(), "p1", "")
	if !errors.Is(err, domain.ErrInvalidStatus) || !errors.Is(err, ErrPolishNeedsLines) || !strings.Contains(err.Error(), "B3 (b3)") {
		t.Errorf("err = %v, want a conflict naming the beat without dialogue", err)
	}
	if len(f.llm.systems) != 0 {
		t.Error("the model was asked although a beat has no dialogue")
	}
}

func TestPolishRefusesAScriptTooLongToReadInOneCall(t *testing.T) {
	f, _ := newPolishFixture(t)
	f.uc.polishPromptLimit = 500
	_, err := f.uc.Polish(context.Background(), "p1", "")
	if !errors.Is(err, domain.ErrInvalidUnitEdit) || !strings.Contains(err.Error(), "quá dài") {
		t.Errorf("err = %v, want a bad request saying the script is too long", err)
	}
	if len(f.llm.systems) != 0 {
		t.Error("a prompt over the limit was sent")
	}
}

func fiveChanges() ScriptPolishPreview {
	return ScriptPolishPreview{Changes: []domain.PolishChange{
		{LineID: "b1.1", Beat: "b1", Before: "Mở đầu dài dòng.", After: "Mở đầu gọn.", Why: "giọng", Action: domain.PolishActionEdit},
		{LineID: "b1.3", Beat: "b1", Before: "Câu ba.", After: "Câu ba mới.", Why: "lặp", Action: domain.PolishActionEdit},
		{LineID: "b2.1", Beat: "b2", Before: "Công thức D.", After: "Công thức đê.", Spoken: "công thức đê mới", Why: "thuật ngữ", Action: domain.PolishActionEdit},
		{LineID: "b2.3", Beat: "b2", Before: "Như đã nói ở trên.", Why: "lặp", Action: domain.PolishActionRemove},
		{LineID: "b3.1", Beat: "b3", Before: "Kết luận lần nữa.", After: "Một kết luận.", Why: "lặp", Action: domain.PolishActionEdit},
		{LineID: "b1.2", Beat: "b1", Before: "Câu Creator viết.", After: "x", Why: "y", Action: domain.PolishActionEdit, Dropped: true, DropReason: domain.PolishDropCreatorLine},
	}}
}

func TestApplyPolishEditsExactlyTheChosenLinesAndMarksTheRunApplied(t *testing.T) {
	f, runs := newPolishFixture(t)
	runID := readyPolishRun(t, runs, fiveChanges())
	before := map[string]domain.ScriptBeat{"b1": f.script(t, "b1"), "b2": f.script(t, "b2"), "b3": f.script(t, "b3")}

	res, err := f.uc.ApplyPolish(context.Background(), "p1", runID, []string{"b2.3", "b1.1"})
	if err != nil {
		t.Fatalf("ApplyPolish: %v", err)
	}
	if res.Applied != 2 || len(res.Skipped) != 0 {
		t.Errorf("result = %+v, want two applied and none skipped", res)
	}
	b1, b2, b3 := f.script(t, "b1"), f.script(t, "b2"), f.script(t, "b3")
	if b1.Lines[0].Text != "Mở đầu gọn." || strings.Join(b1.Lines[0].Facts, ",") != "F01" || b1.Lines[0].Mine {
		t.Errorf("b1.1 = %+v, want the new wording, its fact kept and no Creator mark", b1.Lines[0])
	}
	if b1.Lines[2].Text != before["b1"].Lines[2].Text || b1.Lines[1].Text != before["b1"].Lines[1].Text {
		t.Errorf("b1 lines not chosen changed: %+v", b1.Lines)
	}
	if len(b2.Lines) != 2 || lineIndex(b2.Lines, "b2.3") >= 0 || b2.Lines[0].Text != before["b2"].Lines[0].Text {
		t.Errorf("b2 = %+v, want only b2.3 removed", b2.Lines)
	}
	if b3.Lines[0].Text != before["b3"].Lines[0].Text {
		t.Errorf("b3.1 changed although it was not chosen: %+v", b3.Lines[0])
	}
	for _, key := range []string{"b1", "b2"} {
		u, err := f.beat.units.GetUnit(context.Background(), "p1", domain.UnitKindScriptBeat, key)
		if err != nil {
			t.Fatal(err)
		}
		if u.Status != domain.UnitPending || u.HasCreatorField(scriptCreatorField) {
			t.Errorf("%s: status %s creator fields %v, want back to review and not the Creator's", key, u.Status, u.CreatorFields)
		}
	}
	if u, _ := f.beat.units.GetUnit(context.Background(), "p1", domain.UnitKindScriptBeat, "b3"); u.Status != domain.UnitApproved {
		t.Errorf("b3 untouched should stay approved, got %s", u.Status)
	}
	run, _ := runs.AIRun(context.Background(), "p1", runID)
	if run.Status != AIRunApplied {
		t.Errorf("run status %s, want applied", run.Status)
	}
	if len(res.State.Beats) != 3 {
		t.Errorf("result carries the script screen, got %d beats", len(res.State.Beats))
	}

	if _, err := f.uc.ApplyPolish(context.Background(), "p1", runID, []string{"b1.3"}); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("applying a run twice: err = %v, want a conflict", err)
	}
}

func TestApplyPolishSetsTheNewSpokenWording(t *testing.T) {
	f, runs := newPolishFixture(t)
	runID := readyPolishRun(t, runs, fiveChanges())
	if _, err := f.uc.ApplyPolish(context.Background(), "p1", runID, []string{"b2.1"}); err != nil {
		t.Fatal(err)
	}
	if l := f.script(t, "b2").Lines[0]; l.Text != "Công thức đê." || l.Spoken != "công thức đê mới" || strings.Join(l.Facts, ",") != "F01" {
		t.Errorf("b2.1 = %+v, want the new text and spoken wording with its fact", l)
	}
}

func TestApplyPolishSkipsALineChangedSinceTheReadAndALineNowTheCreators(t *testing.T) {
	f, runs := newPolishFixture(t)
	runID := readyPolishRun(t, runs, fiveChanges())
	kind := f.uc.ScriptUnitKind()
	if _, err := kind.Edit(context.Background(), "p1", "b1", map[string]string{"line:b1.1": "Creator viết lại."}); err != nil {
		t.Fatal(err)
	}
	if _, err := kind.Edit(context.Background(), "p1", "b3", map[string]string{"spoken:b3.1": "kết luận lần nữa"}); err != nil {
		t.Fatal(err)
	}
	res, err := f.uc.ApplyPolish(context.Background(), "p1", runID, []string{"b1.1", "b1.3", "b3.1"})
	if err != nil {
		t.Fatalf("ApplyPolish: %v", err)
	}
	if res.Applied != 1 || len(res.Skipped) != 2 {
		t.Fatalf("result = %+v, want one applied and two skipped", res)
	}
	reasons := map[string]string{}
	for _, s := range res.Skipped {
		reasons[s.LineID] = s.Reason
	}
	if reasons["b1.1"] != "câu đã đổi từ lúc AI đọc" || reasons["b3.1"] != domain.PolishDropCreatorLine {
		t.Errorf("skipped = %v", reasons)
	}
	if l := f.script(t, "b1").Lines[0]; l.Text != "Creator viết lại." {
		t.Errorf("the Creator's edit was overwritten: %+v", l)
	}
	if l := f.script(t, "b3").Lines[0]; l.Text != "Kết luận lần nữa." {
		t.Errorf("a line the Creator now owns was changed: %+v", l)
	}
}

func TestApplyPolishRefusesABadRunOrABadChoice(t *testing.T) {
	f, runs := newPolishFixture(t)
	runID := readyPolishRun(t, runs, fiveChanges())
	ctx := context.Background()
	if _, err := f.uc.ApplyPolish(ctx, "p1", "run-404", []string{"b1.1"}); !errors.Is(err, domain.ErrInvalidStatus) || !errors.Is(err, ErrUnknownAIRun) {
		t.Errorf("unknown run: err = %v, want a conflict", err)
	}
	other, err := runs.CreateAIRun(ctx, AIRun{ProjectID: "p1", Path: "/v1/projects/p1/script/generate", Status: AIRunReady, Preview: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.uc.ApplyPolish(ctx, "p1", other.ID, []string{"b1.1"}); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("a run of another request: err = %v, want a conflict", err)
	}
	for name, ids := range map[string][]string{
		"no line":         nil,
		"not in preview":  {"b3.2"},
		"dropped change":  {"b1.2"},
		"one bad of many": {"b1.1", "b9.1"},
	} {
		if _, err := f.uc.ApplyPolish(ctx, "p1", runID, ids); !errors.Is(err, domain.ErrInvalidUnitEdit) {
			t.Errorf("%s: err = %v, want a bad request", name, err)
		}
	}
	if s := f.script(t, "b1"); s.Lines[0].Text != "Mở đầu dài dòng." {
		t.Errorf("a refused apply stored a change: %+v", s.Lines[0])
	}
	if run, _ := runs.AIRun(ctx, "p1", runID); run.Status != AIRunReady {
		t.Errorf("a refused apply changed the run to %s", run.Status)
	}
}

func TestHandEditMarksOnlyTheEditedLineAndKeepsAnOlderHandEditTheCreators(t *testing.T) {
	f := newScriptFixture(t)
	ctx := context.Background()
	f.writeLines(t, "b1", domain.UnitPending, polishLine("b1.1", "Một.", "F01"), polishLine("b1.2", "Hai.", "F01"))
	kind := f.uc.ScriptUnitKind()
	if _, err := kind.Edit(ctx, "p1", "b1", map[string]string{"line:b1.2": "Hai sửa tay.", "add:b1.2": "Ba thêm tay."}); err != nil {
		t.Fatal(err)
	}
	s := f.script(t, "b1")
	if s.Lines[0].Mine || !s.Lines[1].Mine || !s.Lines[2].Mine {
		t.Errorf("lines = %+v, want only the edited and the added line marked", s.Lines)
	}
	if _, err := kind.Edit(ctx, "p1", "b1", map[string]string{"facts:b1.1": "F01, F02"}); err != nil {
		t.Fatal(err)
	}
	if f.script(t, "b1").Lines[0].Mine {
		t.Error("editing only the fact codes marked the wording as the Creator's")
	}

	// A beat edited by hand before lines were marked one by one: every line stays the Creator's.
	legacy := domain.ScriptBeat{Lines: []domain.ScriptLine{polishLine("b2.1", "Cũ một.", "F02"), polishLine("b2.2", "Cũ hai.", "F02")}, NextSeq: 3}
	if _, err := f.uc.saveScript(ctx, "p1", "b2", legacy, domain.ReviewUnit{Status: domain.UnitPending, CreatorFields: []string{scriptCreatorField}, InputRef: "beat:b2"}); err != nil {
		t.Fatal(err)
	}
	state, err := f.uc.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if l := state.Beats[1].Lines; !l[0].Mine || !l[1].Mine {
		t.Errorf("screen lines = %+v, want every line of the older hand edit shown as the Creator's", l)
	}
	if _, err := kind.Edit(ctx, "p1", "b2", map[string]string{"line:b2.1": "Cũ một sửa."}); err != nil {
		t.Fatal(err)
	}
	if l := f.script(t, "b2").Lines; !l[0].Mine || !l[1].Mine {
		t.Errorf("lines = %+v, want the older hand edit kept as the Creator's", l)
	}
}

func TestReplaceMarksTheReplacedLinesAsTheCreators(t *testing.T) {
	f := newScriptFixture(t)
	f.writeLines(t, "b1", domain.UnitPending, polishLine("b1.1", "TRNG chậm."), polishLine("b1.2", "Không liên quan."))
	if _, err := f.uc.Replace(context.Background(), "p1", ScriptReplaceRequest{Find: "TRNG", Replace: "bộ sinh", Field: ScriptReplaceText, Apply: true}); err != nil {
		t.Fatal(err)
	}
	if l := f.script(t, "b1").Lines; !l[0].Mine || l[1].Mine {
		t.Errorf("lines = %+v, want only the replaced line marked", l)
	}
}

func TestAIRewriteOfABeatClearsTheCreatorMarks(t *testing.T) {
	f := newScriptFixture(t)
	mine := polishLine("b1.1", "Creator.", "F01")
	mine.Mine = true
	f.writeLines(t, "b1", domain.UnitPending, mine)
	f.llm.replies[scriptRedo] = scriptReply("AI viết lại.")
	if _, err := f.uc.ScriptUnitKind().Redo(context.Background(), "p1", "b1", "viết lại"); err != nil {
		t.Fatal(err)
	}
	if l := f.script(t, "b1").Lines; len(l) != 1 || l[0].Mine {
		t.Errorf("lines = %+v, want the rewritten line unmarked", l)
	}
}
