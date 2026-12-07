package domain

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestShotTimelinePromptShipsWordForWordAsApproved(t *testing.T) {
	golden, err := os.ReadFile("testdata/shot_timeline_prompt.golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	ps := SystemPrompts()
	last := ps[len(ps)-1]
	if PromptRoleShotTimeline != "shot_timeline" || last.Role != PromptRoleShotTimeline || last.Name != SystemPromptName {
		t.Fatalf("last prompt %s %q", last.Role, last.Name)
	}
	if last.TemplateText != string(golden) {
		t.Error("the shot_timeline seed differs from the approved wording")
	}
	for _, v := range []string{"stage", "positions", "param_table", "shot", "frame", "assets", "previous_shot", "creator_fields", "note"} {
		if strings.Count(last.TemplateText, "{{"+v+"}}") != 1 {
			t.Errorf("the prompt should carry {{%s}} once", v)
		}
	}
}

// The bounds and directions must stay equal to the shot builder's
// (services/rendering/domain/shot_timeline.py).
func TestTimelineVocabularyMatchesTheShotBuilder(t *testing.T) {
	if AnimationStageWidth != 1280 || AnimationStageHeight != 720 || maxArc != 0.5 || minWholeScale != 0.05 || maxWholeScale != 8 ||
		minPartScale != 0.1 || maxPartScale != 4 || maxDegrees != 720 || maxDeformAmount != 0.5 || maxPartTranslateK != 1 {
		t.Fatal("a bound differs from rendering's shot_timeline.py")
	}
	keys := []string{}
	for _, s := range SignConventions {
		keys = append(keys, s.Key)
	}
	if strings.Join(keys, ",") != "dx,dy,to_degrees,arc,squash_stretch.amount,skew_x.amount,skew_y.amount" {
		t.Errorf("sign convention keys %v", keys)
	}
	if !strings.Contains(SignConventions[1].Text, "dương = xuống dưới") || !strings.Contains(SignConventions[2].Text, "chiều kim đồng hồ") ||
		!strings.Contains(SignConventions[3].Text, "dương = đường đi vồng lên") || !strings.Contains(SignConventions[4].Text, "dương = giãn dọc") {
		t.Error("sign conventions differ from rendering's SIGN_CONVENTIONS")
	}
	if got := TimelineStageText(); got != "sân khấu 1280 × 720 đơn vị; gốc ở góc trên bên trái; x tăng sang phải, y tăng xuống dưới" {
		t.Errorf("stage %q", got)
	}
	pos := TimelinePositionsText()
	if !strings.HasPrefix(pos, "ô khung: upper_left, upper_center") || !strings.HasSuffix(pos, "off_left, off_right, off_top, off_bottom") {
		t.Errorf("positions %q", pos)
	}
	table := TimelineParamTableText()
	for _, want := range []string{
		"|dx| ≤ 1280, |dy| ≤ 720", "arc (số, [-0.5; 0.5], tuỳ chọn, mặc định 0", "to_scale (số, [0.05; 8]", "to_scale (số, [0.1; 4]",
		"to_degrees (số, [-720; 720]", "amount (số, [-0.5; 0.5], khác 0", "mỗi số [-1; 1]", "transition (chuỗi: cut, crossfade",
		"- bộ phận: không hỗ trợ (máy kiểm báo AN-UNSUPPORTED)", "- arc: dương = đường đi vồng lên",
	} {
		if !strings.Contains(table, want) {
			t.Errorf("the parameter table lacks %q", want)
		}
	}
	if strings.Contains(table, ",5") {
		t.Error("numbers of the table are JSON numbers")
	}
}

func replyShot() (MotionShot, map[string][]string, map[string][]string) {
	sh := MotionShot{ShotID: "SH-002", Actions: []MotionAction{
		{ActionID: "ACT-003", TargetAssetID: "AST-A", Type: "translate"},
		{ActionID: "ACT-004", TargetAssetID: "AST-B", Type: MotionActionStateChange, ToState: "on"},
		{ActionID: "ACT-005", TargetAssetID: "AST-A", Part: "arm", Type: "rotate"},
	}}
	return sh, map[string][]string{"AST-B": {"front", "side"}}, map[string][]string{"AST-B": {"off", "on"}}
}

const goodShotReply = `{"shot_id":"SH-002","extra_placements":[{"asset_id":"AST-B","position":"upper_right","angle":"","state":"off"}],` +
	`"tracks":[{"action_id":"ACT-003","params":{"to_position":"center","arc":0}},{"action_id":"ACT-004","params":{"transition":"crossfade"}},` +
	`{"action_id":"ACT-005","params":{"to_degrees":-30}}]}`

func TestParseShotTimelineReplyReadsAWellFormedReply(t *testing.T) {
	sh, views, states := replyShot()
	tl, err := ParseShotTimelineReply([]byte(goodShotReply), sh, views, states)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Tracks) != 3 || tl.Params("ACT-005")["to_degrees"] != -30.0 || tl.ExtraPlacements[0].State != "off" {
		t.Errorf("timeline %+v", tl)
	}
	// A taken position is a check finding, not a malformed reply.
	taken := strings.Replace(goodShotReply, `"upper_right"`, `"center"`, 1)
	if _, err := ParseShotTimelineReply([]byte(taken), sh, views, states); err != nil {
		t.Errorf("a rule violation is kept for the checks: %v", err)
	}
	static := MotionShot{ShotID: "SH-009", IsStatic: true}
	if tl, err := ParseShotTimelineReply([]byte(`{"shot_id":"SH-009","extra_placements":[],"tracks":[]}`), static, nil, nil); err != nil || tl.Tracks == nil {
		t.Errorf("static shot: %+v %v", tl, err)
	}
}

func TestParseShotTimelineReplyRefusesEveryMalformedReply(t *testing.T) {
	sh, views, states := replyShot()
	r := func(old, repl string) string { return strings.Replace(goodShotReply, old, repl, 1) }
	cases := map[string]string{
		"not json":              `xin chào`,
		"trailing data":         goodShotReply + ` {"x":1}`,
		"code at the top":       r(`{"shot_id"`, `{"code":"<svg/>","shot_id"`),
		"svg in a track":        r(`{"action_id":"ACT-004",`, `{"svg":"<svg/>","action_id":"ACT-004",`),
		"timing in a track":     r(`{"action_id":"ACT-004",`, `{"easing":"linear","action_id":"ACT-004",`),
		"type in params":        r(`{"transition":"crossfade"}`, `{"transition":"crossfade","type":"fade_in"}`),
		"other shot":            r(`"SH-002"`, `"SH-003"`),
		"shot id a number":      r(`"SH-002"`, `2`),
		"missing action":        r(`,{"action_id":"ACT-005","params":{"to_degrees":-30}}`, ``),
		"unknown action":        r(`"ACT-005"`, `"ACT-099"`),
		"action twice":          r(`"ACT-005","params":{"to_degrees":-30}`, `"ACT-003","params":{"to_position":"center"}`),
		"to_position and by":    r(`"to_position":"center"`, `"to_position":"center","by":{"dx":1,"dy":1}`),
		"out of range":          r(`-30`, `-900`),
		"number as string":      r(`-30`, `"-30"`),
		"null params":           r(`{"to_degrees":-30}`, `null`),
		"off-stage placement":   r(`"upper_right"`, `"off_left"`),
		"unknown angle":         r(`"angle":""`, `"angle":"back"`),
		"unknown state":         r(`"state":"off"`, `"state":"broken"`),
		"placement missing key": r(`,"state":"off"`, ``),
		"placement extra key":   r(`"state":"off"`, `"state":"off","role":"support"`),
		"no extra_placements":   r(`"extra_placements":[{"asset_id":"AST-B","position":"upper_right","angle":"","state":"off"}],`, ``),
		"null tracks":           `{"shot_id":"SH-002","extra_placements":[],"tracks":null}`,
	}
	for name, raw := range cases {
		if _, err := ParseShotTimelineReply([]byte(raw), sh, views, states); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", name, err)
		}
	}
	_, err := ParseShotTimelineReply([]byte(r(`,{"action_id":"ACT-005","params":{"to_degrees":-30}}`, ``)), sh, views, states)
	if err == nil || !strings.Contains(err.Error(), "thiếu action ACT-005") {
		t.Errorf("the reason names the missing action: %v", err)
	}
}
