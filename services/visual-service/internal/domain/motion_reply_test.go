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

func TestMotionSpecBeatPromptShipsBeforeStep14WithItsVariables(t *testing.T) {
	ps := SystemPrompts()
	last := ps[len(ps)-3]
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
