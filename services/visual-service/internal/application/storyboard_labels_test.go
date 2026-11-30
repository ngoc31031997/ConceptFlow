package application

import (
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

func TestStoryboardDesk_AManualShotEditRefusesALabelThatBreaksTheRules(t *testing.T) {
	f := newSbFixture(t)
	f.approvedAssets()
	f.writeUnit1()
	label := func(target, style string) []domain.ShotLabel {
		return []domain.ShotLabel{{Text: "Góc nhìn B", Target: target, Style: style}}
	}
	for name, fields := range map[string]map[string]any{
		"a plain string":                          {"on_screen_text": []string{"Góc nhìn B"}},
		"a target that is not drawn":              {"on_screen_text": label("AST-SPACE-001", "sign")},
		"a target not in the frame":               {"on_screen_text": label("AST-GHOST-001", "sign")},
		"an unknown style":                        {"on_screen_text": label("AST-ASTRO-001", "neon")},
		"a blank text":                            {"on_screen_text": []domain.ShotLabel{{Text: " ", Target: "AST-ASTRO-001", Style: "sign"}}},
		"asset refs that drop the label's target": {"asset_refs": []string{"AST-SPACE-001"}},
	} {
		_, err := f.desk.EditShot(f.ctx, project, "VP-001", "SH-001", jfields(t, fields))
		if !errors.Is(err, domain.ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
	}
	st := f.must(f.desk.EditShot(f.ctx, project, "VP-001", "SH-001", jfields(t, map[string]any{"on_screen_text": label("AST-ASTRO-001", "print")})))
	if got := unitOf(st, "VP-001").Shots[0].OnScreenText; len(got) != 1 || got[0].Style != "print" {
		t.Errorf("a valid label is stored: %+v", got)
	}
}

func TestStoryboardDesk_AFindingFixesAShotWhoseLabelTargetIsNoLongerDrawn(t *testing.T) {
	f := newSbFixture(t)
	f.approvedAssets()
	f.writeUnit1()
	// A layout change left the label's target out of the frame: the astronaut is
	// no longer the subject.
	key := domain.UnitKindStoryboardUnit + "/VP-001"
	row := f.store.units[key]
	stored, err := domain.DecodeUnitShots(row.Content)
	if err != nil {
		t.Fatal(err)
	}
	sh := &stored.Shots[0]
	sh.Composition.Subject, sh.Composition.SubjectPosition = "AST-SPACE-001", "center"
	if domain.LabelsProblem(sh.OnScreenText, sh.Composition, sh.AssetRefs) == "" {
		t.Fatal("the fixture must leave the label without a drawn target")
	}
	if row.Content, err = stored.Encode(); err != nil {
		t.Fatal(err)
	}
	f.store.units[key] = row

	f.queue(domain.PromptRoleStoryboardReview, reviewReply(
		sbFinding("clarity", "SH-001", "shot_purpose", "mơ hồ", "Cho thấy phi hành gia")))
	f.must(f.desk.Review(f.ctx, project, "b1", ""))
	st, err := f.desk.ApplyFinding(f.ctx, project, "f1")
	if err != nil {
		t.Fatalf("a fix to the purpose must not be blocked by the label problem the shot already had: %v", err)
	}
	if got := unitOf(st, "VP-001").Shots[0].ShotPurpose; got != "Cho thấy phi hành gia" {
		t.Errorf("purpose %q", got)
	}
}

func TestStoryboardPrompt_TheReviewInputShowsEachLabelWithItsObjectAndStyle(t *testing.T) {
	f := newSbFixture(t)
	f.approvedAssets()
	f.writeUnit1()
	f.queue(domain.PromptRoleStoryboardReview, reviewReply())
	f.must(f.desk.Review(f.ctx, project, "b1", ""))
	system := f.llm.calls[len(f.llm.calls)-1].System
	if want := "«Góc nhìn A» → AST-ASTRO-001 (sign)"; !strings.Contains(system, want) {
		t.Errorf("the review prompt lacks %q", want)
	}
}
