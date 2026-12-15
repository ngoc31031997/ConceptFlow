package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const beatsReply = `{"beats":[{"key":"","fn":"Hook","title":"Quả sung","goal":"Gây tò mò","content":"Mở từ đĩa sung","facts":["f1"," F02 ","F1"],"dur":18,"next":"Zoom vào"},{"key":"b7","fn":"Payoff","title":"Ai nuôi ai","goal":"Trả lời","content":"Hai loài nương nhau","facts":[],"dur":30,"next":""}]}`

func TestParseBeatsReplyReadsBeatsInOrder(t *testing.T) {
	drafts, err := ParseBeatsReply(beatsReply, knownFacts("F01", "F02"))
	if err != nil {
		t.Fatalf("ParseBeatsReply: %v", err)
	}
	if len(drafts) != 2 || drafts[0].Key != "" || drafts[1].Key != "b7" {
		t.Fatalf("drafts = %+v, want two beats keyed \"\" and b7", drafts)
	}
	if got := strings.Join(drafts[0].Facts, ","); got != "F01,F02" {
		t.Errorf("facts = %q, want F01,F02 (normalised, each once)", got)
	}
}

func TestParseBeatsReplyRejectsUnusableReplies(t *testing.T) {
	cases := map[string]string{
		"no json":          "xin lỗi",
		"broken json":      `{"beats":[`,
		"no beats":         `{"beats":[]}`,
		"unknown function": strings.Replace(beatsReply, `"Hook"`, `"Mở bài"`, 1),
		"unknown fact":     strings.Replace(beatsReply, `" F02 "`, `"F09"`, 1),
		"bad key":          strings.Replace(beatsReply, `"b7"`, `"x7"`, 1),
		"missing goal":     strings.Replace(beatsReply, `"goal":"Gây tò mò"`, `"goal":""`, 1),
		"too short":        strings.Replace(beatsReply, `"dur":18`, `"dur":2`, 1),
		"chinese goal":     strings.Replace(beatsReply, `"goal":"Gây tò mò"`, `"goal":"回答开场问题"`, 1),
		"mixed title":      strings.Replace(beatsReply, `"title":"Quả sung"`, `"title":"Kết局"`, 1),
		"japanese content": strings.Replace(beatsReply, `"content":"Mở từ đĩa sung"`, `"content":"ひらがな"`, 1),
		"korean next":      strings.Replace(beatsReply, `"next":"Zoom vào"`, `"next":"다음"`, 1),
	}
	for name, reply := range cases {
		if _, err := ParseBeatsReply(reply, knownFacts("F01", "F02")); !errors.Is(err, ErrBeatReplyUnusable) {
			t.Errorf("%s: err = %v, want ErrBeatReplyUnusable", name, err)
		}
	}
}

func TestParseBeatsReplyRejectsRepeatedKeys(t *testing.T) {
	reply := strings.Replace(beatsReply, `"key":""`, `"key":"b7"`, 1)
	if _, err := ParseBeatsReply(reply, knownFacts("F01", "F02")); !errors.Is(err, ErrBeatReplyUnusable) {
		t.Errorf("err = %v, want a repeated key to be refused", err)
	}
}

func TestBeatKeyFollowsSequence(t *testing.T) {
	if BeatKey(3) != "b3" || !IsBeatKey("b12") || IsBeatKey("b0") || IsBeatKey("b") || IsBeatKey("c1") || IsBeatKey("b1x") {
		t.Error("BeatKey and IsBeatKey disagree about the form b1, b2...")
	}
}

func TestCheckBeatSheetFlagsWhatIsOff(t *testing.T) {
	beats := []Beat{
		{Fn: "Hook", Goal: "a", Dur: 25, Facts: []string{"F01"}},
		{Fn: "Cao trào", Goal: "", Dur: 100, Facts: []string{}},
	}
	checks := CheckBeatSheet(beats, []string{"F01", "F02"}, 240, 300, "4–5 phút")
	want := []bool{false, false, false, false, false}
	for i, c := range checks {
		if c.OK != want[i] {
			t.Errorf("check %d (%q) ok = %v, want %v", i, c.Text, c.OK, want[i])
		}
	}
	if !strings.Contains(checks[2].Text, "thiếu F02") || !strings.Contains(checks[0].Text, "2:05") {
		t.Errorf("texts = %q / %q, want the total and the missing fact named", checks[0].Text, checks[2].Text)
	}
}

func TestCheckBeatSheetPassesAGoodSheet(t *testing.T) {
	beats := []Beat{
		{Fn: "Hook", Goal: "a", Dur: 20, Facts: []string{"F01"}},
		{Fn: "Payoff", Goal: "b", Dur: 230, Facts: []string{"F02"}},
	}
	for _, c := range CheckBeatSheet(beats, []string{"F01", "F02"}, 240, 300, "4–5 phút") {
		if !c.OK {
			t.Errorf("check %q failed on a good sheet", c.Text)
		}
	}
}

func TestBeatSheetRoleIsShippedAndTakesItsValues(t *testing.T) {
	out := RenderPromptTemplate(seededText(t, RoleBeatSheet), map[string]string{
		"topic": "ĐỀ-TÀI", "brief_language": "tiếng Việt", "target": "4–5 phút", "brief": "BRIEF",
		"story": "STORY", "facts": "FACTS", "current_beats": "b1 (B1)", "kept_beats": "- b1: goal", "redo_note": "GHI-CHÚ",
		"task": BeatTaskAdd("b1", "b2"),
	})
	if strings.Contains(out, "{{") {
		t.Errorf("an unfilled placeholder is left in the beat prompt: %q", out[strings.Index(out, "{{"):])
	}
	for _, want := range []string{"ĐỀ-TÀI", "4–5 phút", "GHI-CHÚ", "giữa beat b1 và beat b2", `{"beats"`} {
		if !strings.Contains(out, want) {
			t.Errorf("beat prompt lacks %q", want)
		}
	}
	if !strings.Contains(BeatTaskAdd("b3", ""), "cuối sau beat b3") || !strings.Contains(BeatTaskRedo("b2"), "khoá b2") {
		t.Error("the add-last and redo tasks must name their beats")
	}
}

func TestParseBeatsReplyReadsTheViewerQuestionWhenGiven(t *testing.T) {
	reply := strings.Replace(beatsReply, `"next":"Zoom vào"`, `"next":"Zoom vào","viewer_question":"  Con ong vào đó làm gì? "`, 1)
	drafts, err := ParseBeatsReply(reply, knownFacts("F01", "F02"))
	if err != nil {
		t.Fatalf("ParseBeatsReply: %v", err)
	}
	if drafts[0].ViewerQuestion != "Con ong vào đó làm gì?" || drafts[1].ViewerQuestion != "" {
		t.Errorf("viewer questions = %q / %q, want the trimmed one and an empty one for the beat without it", drafts[0].ViewerQuestion, drafts[1].ViewerQuestion)
	}
	long := strings.Replace(beatsReply, `"next":"Zoom vào"`, `"next":"Zoom vào","viewer_question":"`+strings.Repeat("ô", MaxViewerQuestionRunes+1)+`"`, 1)
	if _, err := ParseBeatsReply(long, knownFacts("F01", "F02")); !errors.Is(err, ErrBeatReplyUnusable) {
		t.Errorf("err = %v, want a viewer question over %d characters refused", err, MaxViewerQuestionRunes)
	}
	foreign := strings.Replace(beatsReply, `"next":"Zoom vào"`, `"next":"Zoom vào","viewer_question":"蜜蜂?"`, 1)
	if _, err := ParseBeatsReply(foreign, knownFacts("F01", "F02")); !errors.Is(err, ErrBeatReplyUnusable) {
		t.Errorf("err = %v, want a viewer question in Han refused", err)
	}
}

// A beat without a viewer question marshals as it did before the field
// existed, so a locked version's beat part keeps its hash.
func TestBeatWithoutViewerQuestionMarshalsAsBefore(t *testing.T) {
	b := Beat{Fn: "Hook", Title: "T", Goal: "G", Content: "C", Facts: []string{}, Dur: 15, Next: "N", Step: "S"}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "viewer_question") {
		t.Errorf("json = %s, want no viewer_question key for an empty one", raw)
	}
	b.ViewerQuestion = "Rồi sao?"
	if raw, _ = json.Marshal(b); !strings.Contains(string(raw), `"viewer_question":"Rồi sao?"`) {
		t.Errorf("json = %s, want the viewer question once set", raw)
	}
}

func TestCheckBeatStoryFlagsPlainExplainRunsEchoesAndARepeatedAnswer(t *testing.T) {
	mech := func(facts ...string) Beat {
		return Beat{Fn: "Giải thích cơ chế", Goal: "Giải thích", Content: "Một bước của cơ chế " + strings.Join(facts, " "), Facts: facts, Dur: 20}
	}
	answer := "Hai loài sống nhờ nhau suốt hàng triệu năm tiến hoá"
	beats := []Beat{
		{Fn: "Hook", Goal: "Gây tò mò", Content: "Một quả sung trên bàn", Dur: 15},
		mech("F01"), mech("F02"), mech("F03"),
		{Fn: "Cao trào", Goal: "Trả lời", Content: answer, Dur: 30},
		{Fn: "Payoff", Goal: "Trả lời", Content: answer, Dur: 30},
	}
	uses := map[string]FactUse{"F01": FactUseExplain, "F02": FactUseExplain}
	checks := CheckBeatStory(beats, uses, answer)
	if len(checks) != 3 {
		t.Fatalf("checks = %+v, want three", checks)
	}
	for i, c := range checks {
		if c.OK {
			t.Errorf("check %d (%q) passed, want it flagged", i, c.Text)
		}
	}
	if !strings.Contains(checks[0].Text, "B2–B4") || !strings.Contains(checks[1].Text, "B5 giống B6") || !strings.Contains(checks[2].Text, "B5, B6") {
		t.Errorf("texts = %q / %q / %q, want the beats named", checks[0].Text, checks[1].Text, checks[2].Text)
	}

	uses["F02"] = FactUseCase
	beats[4] = Beat{Fn: "Cao trào", Goal: "Đổi cách nhìn", Content: "Hoá ra con ong không phải nạn nhân mà là người làm vườn", Dur: 30}
	for _, c := range CheckBeatStory(beats, uses, answer) {
		if !c.OK {
			t.Errorf("check %q failed once a case breaks the run, the climax turns and only the payoff answers", c.Text)
		}
	}
	for _, c := range CheckBeatStory(beats[:1], nil, "") {
		if !c.OK {
			t.Errorf("check %q failed on a sheet with nothing to flag", c.Text)
		}
	}
}

func TestBeatSheetPromptAsksForTheViewerQuestion(t *testing.T) {
	task := BeatTaskWrite("b2", 2, 3, Beat{Fn: "Hook", Facts: []string{"F01"}, Step: "S"}, 240, 300, 15, 2)
	out := RenderPromptTemplate(seededText(t, RoleBeatSheet), map[string]string{"task": task})
	for _, want := range []string{`"viewer_question":"..."`, "LUẬT VỀ MẠCH BEAT", `"next", "viewer_question"`, "trả lời câu hỏi người xem của beat liền trước"} {
		if !strings.Contains(out, want) {
			t.Errorf("beat prompt lacks %q", want)
		}
	}
}
