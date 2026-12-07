package domain

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestShotReviewPromptIsTheApprovedWording(t *testing.T) {
	golden, err := os.ReadFile("testdata/shot_review_prompt.golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	var got []SystemPrompt
	for _, p := range SystemPrompts() {
		if p.Role == PromptRoleShotReview {
			got = append(got, p)
		}
	}
	if len(got) != 1 || got[0].TemplateText != string(golden) || got[0].Name != SystemPromptName {
		t.Fatalf("the shipped shot_review prompt differs from the golden text (%d prompts)", len(got))
	}
}

func TestParseShotReviewReply(t *testing.T) {
	got, err := ParseShotReviewReply([]byte(`{"shot_id":"SH-001","issues":[{"severity":"major","issue":" a ","action":""}]}`), "SH-001")
	if err != nil || len(got) != 1 || got[0] != (ShotIssueInput{ShotID: "SH-001", Severity: "major", Issue: "a"}) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err = ParseShotReviewReply([]byte(`{"shot_id":"SH-001","issues":[]}`), "SH-001"); err != nil || len(got) != 0 {
		t.Fatalf("an empty list is valid: %+v %v", got, err)
	}
	for _, c := range []struct{ reply, why string }{
		{`[]`, "cannot unmarshal"},
		{`{"issues":[]}`, "thiếu shot_id"},
		{`{"shot_id":"SH-001"}`, "thiếu issues"},
		{`{"shot_id":"SH-001","issues":null}`, "thiếu issues"},
		{`{"shot_id":"SH-002","issues":[]}`, "khác shot của lượt"},
		{`{"shot_id":"SH-001","issues":[],"decision":"approve"}`, "unknown field"},
		{`{"shot_id":"SH-001","issues":[{"severity":"minor","issue":"a","action":"b","status":"closed"}]}`, "unknown field"},
		{`{"shot_id":"SH-001","issues":[{"severity":"minor","issue":"a"}]}`, "cần đủ"},
		{`{"shot_id":"SH-001","issues":[{"severity":"high","issue":"a","action":"b"}]}`, "severity"},
		{`{"shot_id":"SH-001","issues":[{"severity":"minor","issue":"  ","action":"b"}]}`, "thiếu mô tả"},
		{`{"shot_id":"SH-001","issues":[]} {}`, "dữ liệu thừa"},
		{`{"shot_id":"SH-001","issues":[]}]`, "dữ liệu thừa"},
	} {
		_, err := ParseShotReviewReply([]byte(c.reply), "SH-001")
		if !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v", c.reply, err)
		}
	}
}

func TestMeasureRulesTextFollowsTheThresholds(t *testing.T) {
	text := MeasureRulesText(MeasureThresholds{TimingToleranceFrames: 2, BlackMinSeconds: 0.25, FreezeMinSeconds: 4,
		ReadMinSeconds: 2.5, ReadWordsPerSecond: 5})
	for _, want := range []string{"RV-M-NO-VIDEO — critical", "≤ 2 khung hình", "đoạn đen ≥ 0.25 s", "đứng yên ≥ 4 s",
		"max(2.5 s; số từ ÷ 5 từ/giây)", "RV-M-TEXT-TIME — minor"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if n := len(strings.Split(text, "\n")); n != len(measureRuleActions) {
		t.Errorf("%d lines for %d rules", n, len(measureRuleActions))
	}
}
