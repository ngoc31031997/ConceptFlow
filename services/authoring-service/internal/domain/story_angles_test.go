package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func knownCodes(ids ...string) func(string) bool {
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return func(id string) bool { return set[id] }
}

const anglesReply = `{"angle_options":[
{"id":"x9","angle":" Kể qua một vụ mất tiền ","hook":"Một tài khoản bị rút sạch.","through_line":"Ổ khoá","promise":"Hiểu vì sao máy không đoán bừa được.","turn":"Thủ phạm là con số mầm.","facts":["f3","F03","F07"]},
{"angle":"Kể từ trò chơi tung xúc xắc","hook":"Ván cờ tỉ phú.","through_line":"Con xúc xắc","promise":"Biết khi nào ngẫu nhiên là thật.","turn":"Máy không có xúc xắc.","facts":[]}]}`

func TestParseStoryAnglesReplyReadsTheOptionsAndGivesThemIds(t *testing.T) {
	options, err := ParseStoryAnglesReply(anglesReply, knownCodes("F03", "F07"))
	if err != nil {
		t.Fatalf("ParseStoryAnglesReply: %v", err)
	}
	if len(options) != 2 || options[0].ID != "a1" || options[1].ID != "a2" {
		t.Fatalf("options = %+v, want two options with ids a1, a2 given by the code", options)
	}
	if options[0].Angle != "Kể qua một vụ mất tiền" || options[0].Turn != "Thủ phạm là con số mầm." {
		t.Errorf("option 1 = %+v, want its texts trimmed", options[0])
	}
	if strings.Join(options[0].Facts, ",") != "F03,F07" || options[1].Facts == nil {
		t.Errorf("facts = %v / %v, want canonical distinct codes and an empty list", options[0].Facts, options[1].Facts)
	}
}

func TestParseStoryAnglesReplyRefusesAProposalItCannotUseWhole(t *testing.T) {
	one := `{"angle_options":[{"angle":"a","hook":"h","through_line":"t","promise":"p","turn":"u","facts":[]}]}`
	opt := `{"angle":"a","hook":"h","through_line":"t","promise":"p","turn":"u","facts":[]}`
	four := `{"angle_options":[` + strings.Repeat(opt+",", 3) + opt + `]}`
	missing := `{"angle_options":[` + opt + `,{"angle":"a","hook":"","through_line":"t","promise":"p","turn":"u","facts":[]}]}`
	long := `{"angle_options":[` + opt + `,{"angle":"` + strings.Repeat("x", MaxAngleFieldRunes+1) + `","hook":"h","through_line":"t","promise":"p","turn":"u","facts":[]}]}`
	unknown := `{"angle_options":[` + opt + `,{"angle":"a","hook":"h","through_line":"t","promise":"p","turn":"u","facts":["F09"]}]}`
	for name, reply := range map[string]string{
		"broken json": `{"angle_options":`, "one option": one, "four options": four,
		"empty hook": missing, "too long": long, "unknown fact": unknown,
	} {
		if _, err := ParseStoryAnglesReply(reply, knownCodes("F03")); !errors.Is(err, ErrStoryAnglesReplyUnusable) {
			t.Errorf("%s: err = %v, want ErrStoryAnglesReplyUnusable", name, err)
		}
	}
}

// A story without an angle hashes exactly as the three-field story did, so
// the units written from it do not turn stale.
func TestStoryHashWithoutAnAngleIsTheThreeFieldHash(t *testing.T) {
	s := StoryStructure{CentralQuestion: "Q", CoreAnswer: "A", NarrativeArc: []ArcBeat{{Beat: "H", Text: "t", Facts: []string{"F01"}}}}
	raw, _ := json.Marshal(struct {
		CentralQuestion string    `json:"central_question"`
		CoreAnswer      string    `json:"core_answer"`
		NarrativeArc    []ArcBeat `json:"narrative_arc"`
	}{s.CentralQuestion, s.CoreAnswer, s.NarrativeArc})
	sum := sha256.Sum256(raw)
	if got := s.Hash(); got != hex.EncodeToString(sum[:]) {
		t.Errorf("hash = %s, want the hash of the three fields alone", got)
	}
	withAngle := s
	withAngle.ThroughLine = "Ổ khoá"
	if withAngle.Hash() == s.Hash() {
		t.Error("setting an angle field must change the hash")
	}
	if s.AngleHash() != "" || withAngle.AngleHash() == "" {
		t.Errorf("angle hash = %q / %q, want empty only without an angle", s.AngleHash(), withAngle.AngleHash())
	}
}

func TestBeatFieldsCarryTheAngleOnlyWhenSet(t *testing.T) {
	s := StoryStructure{CentralQuestion: "Q", CoreAnswer: "A", NarrativeArc: []ArcBeat{{Beat: "H", Text: "t"}}}
	plain := s.BeatFields()
	if len(plain) != 3 {
		t.Fatalf("fields = %v, want only question, chain and payoff for a story without an angle", plain)
	}
	oldPart, _ := NewVersionPart(PartStory, map[string]StoryField{
		BeatFieldQuestion: plain[BeatFieldQuestion], BeatFieldChain: plain[BeatFieldChain], BeatFieldPayoff: plain[BeatFieldPayoff],
	})
	part, _ := NewVersionPart(PartStory, plain)
	if part.SHA != oldPart.SHA {
		t.Error("the story part of a story without an angle must keep its sha")
	}
	s.Angle, s.Promise, s.ThroughLine, s.AngleHook = "Góc", "Lời hứa", "Đường dây", "Tình huống"
	fields := s.BeatFields()
	if fields[StoryFieldAngle].Text != "Góc" || fields[StoryFieldPromise].Text != "Lời hứa" || fields[StoryFieldThroughLine].Text != "Đường dây" {
		t.Errorf("fields = %v, want the angle, the promise and the through-line", fields)
	}
	if len(fields) != 6 {
		t.Errorf("fields = %v, want the opening situation left out of the locked part", fields)
	}
	locked, _ := NewVersionPart(PartStory, fields)
	for _, want := range []string{`"angle":{"text":"Góc"`, `"promise":{"text":"Lời hứa"`, `"through_line":{"text":"Đường dây"`} {
		if !strings.Contains(string(locked.Content), want) {
			t.Errorf("locked story part %s, want %s", locked.Content, want)
		}
	}
}

func TestAngleSectionAndArcBeforeAngle(t *testing.T) {
	s := StoredStory{Story: StoryStructure{NarrativeArc: []ArcBeat{{Beat: "H", Text: "t"}}}}
	if got := s.Story.AngleSection(); got != NoAngleText {
		t.Errorf("section = %q, want %q without an angle", got, NoAngleText)
	}
	if s.ArcBeforeAngle() {
		t.Error("a story without an angle has no arc written before its angle")
	}
	s.Story = s.Story.WithOption(AngleOption{Angle: "Góc", Hook: "Mở", ThroughLine: "Dây", Promise: "Hứa", Turn: "Rẽ"})
	if got := s.Story.AngleSection(); got != "Góc: Góc\nTình huống mở: Mở\nBước ngoặt: Rẽ\nĐường dây: Dây\nLời hứa: Hứa" {
		t.Errorf("section = %q, want one labelled line per field", got)
	}
	if !s.ArcBeforeAngle() {
		t.Error("an arc kept while the angle changed must read as written before it")
	}
	s.ArcAngleHash = s.Story.AngleHash()
	if s.ArcBeforeAngle() {
		t.Error("an arc written with the current angle is not before it")
	}
}
