package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"authoring/internal/domain"
)

const storyAnglesReply = `{"angle_options":[
{"angle":"Kể qua đĩa sung trên bàn","hook":"Bổ đôi quả sung thấy xác ong.","through_line":"Quả sung bổ đôi","promise":"Hiểu vì sao ăn sung không ăn ong.","turn":"Ong không bị nuốt mà được tiêu hoá.","facts":["F02"]},
{"angle":"Kể từ một ngộ nhận","hook":"Nhiều người nghĩ sung là quả.","through_line":"Chùm hoa kín","promise":"Biết sung thật ra là hoa.","turn":"Hoa nằm bên trong.","facts":["F01"]}]}`

// proposeAngles runs ProposeAngles with the angles reply and returns the result.
func (f *storyFixture) proposeAngles(t *testing.T, note string) domain.StoredStory {
	t.Helper()
	f.llm.reply = storyAnglesReply
	s, err := f.uc.ProposeAngles(context.Background(), "p1", note)
	if err != nil {
		t.Fatalf("ProposeAngles: %v", err)
	}
	return s
}

func TestProposeAnglesStoresTheOptionsOnly(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	fact, _ := f.store.GetResearchFact(context.Background(), "p1", "F02")
	fact.Fact.Use = domain.FactUseCase
	_ = f.store.SaveResearchFact(context.Background(), "p1", fact)
	f.generate(t, "")
	if _, err := f.uc.Approve(context.Background(), "p1"); err != nil {
		t.Fatal(err)
	}
	approved := *f.store.story

	s := f.proposeAngles(t, "vui hơn")
	if len(s.AngleOptions) != 2 || s.AngleOptions[0].ID != "a1" || s.AngleOptions[1].Facts[0] != "F01" {
		t.Fatalf("options = %+v, want the two options of the reply", s.AngleOptions)
	}
	if s.Status != domain.StoryApproved || s.Story.Hash() != approved.Story.Hash() || s.Story.Angle != "" {
		t.Errorf("status=%s angle=%q, want the approval and the story untouched by a proposal", s.Status, s.Story.Angle)
	}
	prompt := f.llm.systems[len(f.llm.systems)-1]
	for _, want := range []string{"F02 [fact · case", "F01 [fact · explain", domain.NoAngleText, "vui hơn", "Học sinh cấp 3", "HAI ĐẾN BA GÓC KỂ"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the angles prompt must carry %q", want)
		}
	}
	if strings.Contains(prompt, "{{") {
		t.Errorf("the angles prompt has an unfilled placeholder: %s", prompt)
	}
}

func TestProposeAnglesBeforeAnyStoryCreatesOneStampedWithItsInputs(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	s := f.proposeAngles(t, "")
	if s.Status != domain.StoryPending || s.BriefHash != f.approved.brief.Hash() || s.ResearchHash == "" || len(s.AngleOptions) != 2 {
		t.Errorf("story = %+v, want a pending story holding the options and stamped with its inputs", s)
	}
	state, _ := f.uc.State(context.Background(), "p1")
	if state.BriefStale || state.ResearchStale {
		t.Error("a story created by a proposal must not report its inputs changed")
	}
}

func TestProposeAnglesInPreviewModeStopsBeforeStoring(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	f.llm.reply = storyAnglesReply
	run := NewExternalAIRun(ExternalAIPreview, "")
	_, err := f.uc.ProposeAngles(WithExternalAI(context.Background(), run), "p1", "")
	if !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("err = %v, want ErrExternalAIPreviewReady", err)
	}
	preview, ok := run.Preview()
	if !ok {
		t.Fatal("no preview was kept")
	}
	var got struct {
		AngleOptions []domain.AngleOption `json:"angle_options"`
	}
	if err := json.Unmarshal(preview, &got); err != nil || len(got.AngleOptions) != 2 || got.AngleOptions[1].ID != "a2" {
		t.Errorf("preview = %s err=%v, want the two options with their ids", preview, err)
	}
	if f.store.story != nil {
		t.Error("a story was stored in preview mode")
	}
	paste := NewExternalAIRun(ExternalAIPaste, storyAnglesReply)
	if _, err := f.uc.ProposeAngles(WithExternalAI(context.Background(), paste), "p1", ""); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if f.store.story == nil || len(f.store.story.AngleOptions) != 2 {
		t.Error("applying the run must store the options")
	}
}

func TestProposeAnglesStoresNothingFromAnUnusableReplyOrAClosedStep(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	f.llm.reply = `{"angle_options":[{"angle":"a","hook":"h","through_line":"t","promise":"p","turn":"u","facts":["F04"]},{"angle":"a","hook":"h","through_line":"t","promise":"p","turn":"u","facts":[]}]}`
	if _, err := f.uc.ProposeAngles(context.Background(), "p1", ""); !errors.Is(err, domain.ErrStoryAnglesReplyUnusable) {
		t.Errorf("err = %v, want a dropped fact refused", err)
	}
	f.standing.resolved = false
	if _, err := f.uc.ProposeAngles(context.Background(), "p1", ""); !errors.Is(err, ErrStoryNeedsResearch) || !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("err = %v, want the research step required", err)
	}
	if f.store.story != nil {
		t.Error("nothing may be stored")
	}
}

func TestChooseAngleCopiesTheOptionAndSendsAnApprovedStoryBack(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	f.generate(t, "")
	f.proposeAngles(t, "")
	if _, err := f.uc.Approve(context.Background(), "p1"); err != nil {
		t.Fatal(err)
	}
	arc := f.store.story.Story.NarrativeArc
	s, err := f.uc.ChooseAngle(context.Background(), "p1", AngleChoice{Option: "a2"})
	if err != nil {
		t.Fatalf("ChooseAngle: %v", err)
	}
	if s.Story.Angle != "Kể từ một ngộ nhận" || s.Story.AngleHook != "Nhiều người nghĩ sung là quả." || s.Story.AngleTurn != "Hoa nằm bên trong." ||
		s.Story.Promise != "Biết sung thật ra là hoa." || s.Story.ThroughLine != "Chùm hoa kín" {
		t.Errorf("story = %+v, want the five fields of option a2", s.Story)
	}
	for _, key := range domain.AngleFieldKeys {
		if !s.HasCreatorField(key) {
			t.Errorf("creator fields = %v, want %s owned", s.CreatorFields, key)
		}
	}
	if s.Status != domain.StoryPending || !domain.ArcEqual(s.Story.NarrativeArc, arc) || !s.ArcBeforeAngle() {
		t.Errorf("status=%s arcBefore=%v, want a pending story keeping its arc, flagged as written before the angle", s.Status, s.ArcBeforeAngle())
	}
	if _, err := f.uc.Approve(context.Background(), "p1"); err != nil {
		t.Fatal(err)
	}
	if s, _ := f.uc.ChooseAngle(context.Background(), "p1", AngleChoice{Option: "a2"}); s.Status != domain.StoryApproved {
		t.Error("choosing the angle already in use changes nothing and keeps the approval")
	}
}

func TestStoryFrameWritesTheArcFromTheChosenAngleAndKeepsIt(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	f.proposeAngles(t, "")
	if _, err := f.uc.ChooseAngle(context.Background(), "p1", AngleChoice{Option: "a1"}); err != nil {
		t.Fatal(err)
	}
	f.llm.reply = storyReplyFull
	s := f.generate(t, "")
	prompt := f.llm.systems[len(f.llm.systems)-1]
	for _, want := range []string{"Góc: Kể qua đĩa sung trên bàn", "Tình huống mở: Bổ đôi quả sung thấy xác ong.", "Bước ngoặt: Ong không bị nuốt", "Đường dây: Quả sung bổ đôi", "Lời hứa: Hiểu vì sao", "LUẬT VỀ GÓC KỂ"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the story prompt must carry %q", want)
		}
	}
	if strings.Contains(prompt, "{{") {
		t.Errorf("the story prompt has an unfilled placeholder: %s", prompt)
	}
	if s.Story.Angle != "Kể qua đĩa sung trên bàn" || s.Story.ThroughLine != "Quả sung bổ đôi" || len(s.AngleOptions) != 2 {
		t.Errorf("story = %+v, want the chosen angle and the options kept by the AI's arc", s.Story)
	}
	if s.ArcBeforeAngle() {
		t.Error("an arc written from the chosen angle is not before it")
	}
}

func TestStoryFrameWithoutAnAngleSaysNoneIsChosen(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	f.generate(t, "")
	if !strings.Contains(f.llm.systems[0], domain.NoAngleText) {
		t.Error("the story prompt must say no angle is chosen")
	}
}

func TestChooseAngleByHandEditsOnlyTheFieldsSent(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	f.proposeAngles(t, "")
	if _, err := f.uc.ChooseAngle(context.Background(), "p1", AngleChoice{Option: "a1"}); err != nil {
		t.Fatal(err)
	}
	s, err := f.uc.ChooseAngle(context.Background(), "p1", AngleChoice{Promise: ptr(" Lời hứa mới "), ThroughLine: ptr("")})
	if err != nil {
		t.Fatalf("ChooseAngle: %v", err)
	}
	if s.Story.Promise != "Lời hứa mới" || s.Story.ThroughLine != "" || s.Story.Angle != "Kể qua đĩa sung trên bàn" {
		t.Errorf("story = %+v, want the promise changed, the through-line cleared, the angle kept", s.Story)
	}
	if s.HasCreatorField(domain.StoryFieldThroughLine) || !s.HasCreatorField(domain.StoryFieldPromise) {
		t.Errorf("creator fields = %v, want the cleared through-line no longer owned", s.CreatorFields)
	}
}

func TestChooseAngleRefusesWhatItCannotStore(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	if _, err := f.uc.ChooseAngle(context.Background(), "p1", AngleChoice{Option: "a1"}); !errors.Is(err, ErrAngleOptionNotFound) {
		t.Errorf("err = %v, want an option that was never proposed not found", err)
	}
	f.proposeAngles(t, "")
	before := *f.store.story
	for name, choice := range map[string]AngleChoice{
		"both forms": {Option: "a1", Angle: ptr("x")},
		"nothing":    {},
		"too long":   {Angle: ptr(strings.Repeat("x", domain.MaxAngleFieldRunes+1))},
	} {
		if _, err := f.uc.ChooseAngle(context.Background(), "p1", choice); !errors.Is(err, domain.ErrInvalidUnitEdit) {
			t.Errorf("%s: err = %v, want the choice refused", name, err)
		}
	}
	if _, err := f.uc.ChooseAngle(context.Background(), "p1", AngleChoice{Option: "a9"}); !errors.Is(err, ErrAngleOptionNotFound) {
		t.Errorf("err = %v, want an unknown option not found", err)
	}
	if f.store.story.Story.Hash() != before.Story.Hash() {
		t.Error("a refused choice changed the story")
	}
}

func TestStoryWithoutAnAngleStillApprovesWithItsHashUnchanged(t *testing.T) {
	f := newStoryFixture()
	f.open(t)
	old := domain.StoredStory{
		ProjectID: "p1", Status: domain.StoryPending, CreatorFields: []string{},
		Story: domain.StoryStructure{CentralQuestion: "Q", CoreAnswer: "A", NarrativeArc: []domain.ArcBeat{
			{Beat: "Hook", Text: "1", Facts: []string{}}, {Beat: "Giữa", Text: "2", Facts: []string{"F01"}}, {Beat: "Payoff", Text: "3", Facts: []string{}},
		}},
	}
	f.store.story = &old
	hashBefore := old.Story.Hash()
	if _, err := f.uc.Approve(context.Background(), "p1"); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	_, hash, ok, err := f.uc.ApprovedStory(context.Background(), "p1")
	if err != nil || !ok || hash != hashBefore {
		t.Errorf("ok=%v hash=%s err=%v, want the approved story with its hash unchanged", ok, hash, err)
	}
	state, _ := f.uc.State(context.Background(), "p1")
	if state.Story.ArcBeforeAngle() {
		t.Error("an old story without an angle must not be flagged as written before one")
	}
}
