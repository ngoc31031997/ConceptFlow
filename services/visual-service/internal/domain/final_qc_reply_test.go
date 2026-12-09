package domain

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestFinalQCContentPromptIsTheApprovedWording(t *testing.T) {
	golden, err := os.ReadFile("testdata/final_qc_content_prompt.golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	var got []SystemPrompt
	for _, p := range SystemPrompts() {
		if p.Role == PromptRoleFinalQCContent {
			got = append(got, p)
		}
	}
	if len(got) != 1 || got[0].TemplateText != string(golden) || got[0].Name != SystemPromptName {
		t.Fatalf("the shipped final_qc_content prompt differs from the golden text (%d prompts)", len(got))
	}
	for _, v := range []string{"question", "payoff", "learning_objectives", "avoid", "facts", "narration", "note"} {
		if strings.Count(got[0].TemplateText, "{{"+v+"}}") != 1 {
			t.Errorf("the prompt carries {{%s}} once", v)
		}
	}
	if strings.Count(got[0].TemplateText, "{{") != 7 {
		t.Error("the prompt has only the seven variables the desk fills")
	}
}

var (
	fqReplyLines = map[string]bool{"b1.1": true, "b1.2": true}
	fqReplyFacts = map[string]bool{"F01": true, "F02": true}
)

func TestParseFinalQCContentReply(t *testing.T) {
	got, err := ParseFinalQCContentReply([]byte(`{"central_question":{"verdict":"partial","line_ids":["b1.2"],"reason":" thiếu ý "},`+
		`"claims":[{"claim_id":"CL-01","line_ids":["b1.1"],"text":" A ","fact_ids":["F01"],"verdict":"match","reason":""},`+
		`{"claim_id":"CL-02","line_ids":["b1.1","b1.2"],"text":"B","fact_ids":["F02"],"verdict":"unsupported","reason":""},`+
		`{"claim_id":"CL-03","line_ids":[],"text":"C","fact_ids":[],"verdict":"check","reason":"lệch"}]}`), fqReplyLines, fqReplyFacts)
	if err != nil {
		t.Fatal(err)
	}
	if got.CentralQuestion.Verdict != FQQuestionPartial || got.CentralQuestion.Reason != "thiếu ý" || got.CentralQuestion.Question != "" ||
		len(got.Claims) != 3 || got.Claims[0].Text != "A" || got.Counts() != (FinalQCClaimCounts{Match: 1, Check: 1, Unsupported: 1}) {
		t.Fatalf("%+v", got)
	}
	empty, err := ParseFinalQCContentReply([]byte(`{"central_question":{"verdict":"not_answered","line_ids":[],"reason":"không câu nào"},"claims":[]}`),
		fqReplyLines, map[string]bool{})
	if err != nil || empty.Claims == nil || len(empty.Claims) != 0 {
		t.Fatalf("an empty claim list is valid: %+v %v", empty, err)
	}
	cq := `"central_question":{"verdict":"answered","line_ids":["b1.1"],"reason":""}`
	claim := func(body string) string { return `{` + cq + `,"claims":[` + body + `]}` }
	for _, c := range []struct{ reply, why string }{
		{`[]`, "cannot unmarshal"},
		{`{"claims":[]}`, "thiếu central_question"},
		{`{` + cq + `}`, "thiếu claims"},
		{`{` + cq + `,"claims":null}`, "thiếu claims"},
		{`{"central_question":{"verdict":"answered","line_ids":[]},"claims":[]}`, "cần đủ verdict, line_ids, reason"},
		{`{"central_question":{"verdict":"yes","line_ids":[],"reason":""},"claims":[]}`, "verdict lạ «yes»"},
		{`{"central_question":{"verdict":"answered","line_ids":["b9.9"],"reason":""},"claims":[]}`, "line_id b9.9"},
		{`{"central_question":{"question":"x","verdict":"answered","line_ids":[],"reason":""},"claims":[]}`, "unknown field"},
		{`{` + cq + `,"claims":[],"gate":"pass"}`, "unknown field"},
		{`{` + cq + `,"claims":[]} {}`, "dữ liệu thừa"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":["F01"],"verdict":"match","reason":"","result":"pass"}`), "unknown field"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":["F01"],"verdict":"match"}`), "claims[0] cần đủ"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":["F01"],"verdict":"wrong","reason":""}`), "claims[0]: verdict lạ «wrong»"},
		{claim(`{"claim_id":"CL-01","line_ids":["b3.1"],"text":"A","fact_ids":["F01"],"verdict":"match","reason":""}`), "line_id b3.1 không có"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":["F09"],"verdict":"check","reason":"x"}`), "claims[0]: fact_id F09 không có trong dữ kiện"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":" ","fact_ids":["F01"],"verdict":"match","reason":""}`), "text rỗng"},
		{claim(`{"claim_id":"","line_ids":["b1.1"],"text":"A","fact_ids":["F01"],"verdict":"match","reason":""}`), "claim_id rỗng"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":[],"verdict":"match","reason":""}`), "match cần ít nhất một fact_id"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":["F01"],"verdict":"match","reason":""},` +
			`{"claim_id":"CL-01","line_ids":["b1.2"],"text":"B","fact_ids":[],"verdict":"unsupported","reason":"x"}`), "claims[1]: claim_id CL-01 trùng"},
		{claim(`{"claim_id":"CL-01","line_ids":["b1.1"],"text":"A","fact_ids":["F01"],"verdict":"match","reason":"","checked":true}`), "unknown field"},
	} {
		_, err := ParseFinalQCContentReply([]byte(c.reply), fqReplyLines, fqReplyFacts)
		if !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: want ErrUnreadableReply with %q, got %v", c.reply, c.why, err)
		}
	}
}
