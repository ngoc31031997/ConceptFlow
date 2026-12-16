package domain

import (
	"errors"
	"strings"
	"testing"
)

const motionReplyOK = `{"shots":[{"shot_id":"SH-001","is_static":false,"duration_seconds":5,"start_state":{"a_pos":"left"},
 "actions":[{"target_asset_id":"AST-A","type":"translate","description":"đi","start_time_seconds":0,"end_time_seconds":2,"easing":"linear","part":"","to_state":""}],
 "end_state":{"a_pos":"right"},"narration_sync":[{"script_ref":"b1.1","sync_point_seconds":0,"purpose":"mở"}],
 "transition_out":{"type":"cut","target_shot_id":"SH-002","duration_seconds":0,"sequence_ref":"VP-002"},"technical_risks":[]}]}`

func TestParseMotionReplyReadsTheShots(t *testing.T) {
	ps, err := ParseMotionReply([]byte(motionReplyOK))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].ShotID != "SH-001" || len(ps[0].Actions) != 1 || ps[0].Actions[0].ActionID != "" ||
		ps[0].Actions[0].TargetAssetID != "AST-A" || ps[0].TransitionOut.TargetShotID != "SH-002" || ps[0].EndState["a_pos"] != "right" {
		t.Fatalf("read %+v", ps)
	}
}

func TestParseMotionReplyRefusesWhatTheMachineWrites(t *testing.T) {
	cases := map[string]string{
		"an empty action_id":   strings.Replace(motionReplyOK, `"target_asset_id":"AST-A"`, `"action_id":"","target_asset_id":"AST-A"`, 1),
		"an action_id":         strings.Replace(motionReplyOK, `"target_asset_id":"AST-A"`, `"action_id":"ACT-001","target_asset_id":"AST-A"`, 1),
		"a beat_id":            strings.Replace(motionReplyOK, `"shot_id":"SH-001"`, `"shot_id":"SH-001","beat_id":"b1"`, 1),
		"a key in a sync mark": strings.Replace(motionReplyOK, `"purpose":"mở"`, `"purpose":"mở","x":1`, 1),
		"a top-level key":      strings.Replace(motionReplyOK, `{"shots"`, `{"note":"","shots"`, 1),
		"a wrong type":         strings.Replace(motionReplyOK, `"duration_seconds":5`, `"duration_seconds":"5"`, 1),
		"no shot":              `{"shots":[]}`,
		"trailing data":        motionReplyOK + `{}`,
	}
	for name, raw := range cases {
		if _, err := ParseMotionReply([]byte(raw)); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", name, err)
		}
	}
}

const motionReplyParams = `{"shots":[{"shot_id":"SH-001","is_static":false,"duration_seconds":5,"start_state":{},
 "actions":[{"target_asset_id":"AST-A","type":"translate","description":"đi","start_time_seconds":0,"end_time_seconds":2,"easing":"linear","part":"","to_state":"","params":{"to_position":"center_right","arc":0.2}},
  {"target_asset_id":"AST-A","type":"scale","description":"to","start_time_seconds":2,"end_time_seconds":3,"easing":"linear","part":"","to_state":"","params":PARAMS}],
 "end_state":{},"narration_sync":[],"transition_out":null,"technical_risks":[],
 "extra_placements":[{"asset_id":"AST-B","position":"upper_left","angle":"","state":""}]}]}`

func replyWithParams(params string) []byte {
	return []byte(strings.Replace(motionReplyParams, "PARAMS", params, 1))
}

func TestParseMotionReplyReadsParamsAndExtraPlacements(t *testing.T) {
	ps, err := ParseMotionReply(replyWithParams(`{"to_scale":1.5,"origin":"bottom"}`))
	if err != nil {
		t.Fatal(err)
	}
	p := ps[0]
	if p.Actions[0].Params["to_position"] != "center_right" || p.Actions[1].Params["to_scale"] != 1.5 || len(p.ParamIssues) != 0 {
		t.Fatalf("good params should be read as written: %+v", p)
	}
	if len(p.ExtraPlacements) != 1 || p.ExtraPlacements[0].Position != "upper_left" {
		t.Fatalf("extra placements should be read: %+v", p.ExtraPlacements)
	}
}

func TestParseMotionReplyDropsOnlyTheBadParamsOfOneAction(t *testing.T) {
	cases := map[string]struct{ params, why string }{
		"out of range": {`{"to_scale":12}`, "to_scale = 12 ngoài khoảng [0,05; 8]"},
		"unknown key":  {`{"to_scale":2,"speed":1}`, "khoá lạ \"speed\""},
		"wrong type":   {`{"to_scale":"2"}`, "to_scale phải là số"},
		"empty":        {`{}`, "params rỗng"},
		"not object":   {`[1,2]`, "params không phải object"},
		"null":         {`null`, "AI không ghi params"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ps, err := ParseMotionReply(replyWithParams(c.params))
			if err != nil {
				t.Fatalf("bad params should not refuse the reply: %v", err)
			}
			p := ps[0]
			if p.Actions[0].Params["to_position"] != "center_right" {
				t.Fatalf("the other action should keep its params: %+v", p.Actions[0])
			}
			if p.Actions[1].Params == nil || len(p.Actions[1].Params) != 0 {
				t.Fatalf("the bad action should have params {}: %v", p.Actions[1].Params)
			}
			if !strings.Contains(p.ParamIssues[1], c.why) {
				t.Fatalf("want reason %q, got %v", c.why, p.ParamIssues)
			}
		})
	}
	missing := strings.Replace(string(replyWithParams(`{}`)), `,"params":{}`, "", 1)
	ps, err := ParseMotionReply([]byte(missing))
	if err != nil || ps[0].ParamIssues[1] != "AI không ghi params" {
		t.Fatalf("an action with no params key should be kept with a reason: %v %v", ps, err)
	}
}

func TestParseMotionReplyRefusesBadExtraPlacements(t *testing.T) {
	cases := map[string]string{
		"unknown key in a placement":  strings.Replace(string(replyWithParams(`{"to_scale":2}`)), `"state":""}`, `"state":"","z":1}`, 1),
		"placement of the wrong type": strings.Replace(string(replyWithParams(`{"to_scale":2}`)), `"position":"upper_left"`, `"position":3`, 1),
	}
	for name, raw := range cases {
		if _, err := ParseMotionReply([]byte(raw)); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", name, err)
		}
	}
}

func TestMotionSpecBeatPromptShipsBeforeStep14WithItsVariables(t *testing.T) {
	ps := SystemPrompts()
	last := ps[len(ps)-7]
	if PromptRoleMotionSpecBeat != "motion_spec_beat" || last.Role != PromptRoleMotionSpecBeat || last.Name != SystemPromptName {
		t.Fatalf("last prompt %s %q", last.Role, last.Name)
	}
	for _, v := range []string{"motion_language", "pace", "lines", "units", "assets", "shots", "prev_shot", "next_shot", "current", "creator_fields", "note"} {
		if !strings.Contains(last.TemplateText, "{{"+v+"}}") {
			t.Errorf("the prompt lacks {{%s}}", v)
		}
	}
	if !strings.Contains(last.TemplateText, "```json") || !strings.HasPrefix(last.TemplateText, "Bạn là ĐẠO DIỄN CHUYỂN ĐỘNG") {
		t.Error("the prompt is not shipped as written")
	}
}
