package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const attachedPlacement = `{"asset_id":"AST-B","attach_to":{"asset_id":"AST-A","part":"arm","side":"above"},"angle":"","state":""}`

func motionReplyWithPlacement(placement string) []byte {
	return []byte(strings.Replace(string(replyWithParams(`{"to_scale":2}`)),
		`{"asset_id":"AST-B","position":"upper_left","angle":"","state":""}`, placement, 1))
}

func TestParseMotionReplyKeepsAnAttachedPlacementAsWritten(t *testing.T) {
	ps, err := ParseMotionReply(motionReplyWithPlacement(attachedPlacement))
	if err != nil {
		t.Fatal(err)
	}
	e := ps[0].ExtraPlacements
	if len(e) != 1 || e[0].Position != "" || e[0].AttachTo == nil || *e[0].AttachTo != (ExtraAttach{AssetID: "AST-A", Part: "arm", Side: "above"}) {
		t.Fatalf("the attached placement should be read as written: %+v", e)
	}
}

func TestParseMotionReplyRefusesMalformedAttachTo(t *testing.T) {
	cases := map[string]string{
		"position and attach_to":       strings.Replace(attachedPlacement, `"angle"`, `"position":"upper_left","angle"`, 1),
		"empty position and attach_to": strings.Replace(attachedPlacement, `"angle"`, `"position":"","angle"`, 1),
		"neither":                      `{"asset_id":"AST-B","angle":"","state":""}`,
		"side outside the list":        strings.Replace(attachedPlacement, `"above"`, `"inside"`, 1),
		"unknown key in attach_to":     strings.Replace(attachedPlacement, `"side":"above"`, `"side":"above","offset":2`, 1),
		"attach_to missing a key":      strings.Replace(attachedPlacement, `"part":"arm",`, ``, 1),
		"attach_to null":               `{"asset_id":"AST-B","attach_to":null,"angle":"","state":""}`,
		"attach_to a string":           `{"asset_id":"AST-B","attach_to":"AST-A","angle":"","state":""}`,
	}
	for name, placement := range cases {
		if _, err := ParseMotionReply(motionReplyWithPlacement(placement)); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", name, err)
		}
	}
}

func TestParseShotTimelineReplyReadsAndRefusesAttachTo(t *testing.T) {
	sh, views, states := replyShot()
	at := `{"asset_id":"AST-B","attach_to":{"asset_id":"AST-A","part":"","side":"on"},"angle":"","state":"off"}`
	good := strings.Replace(goodShotReply, `{"asset_id":"AST-B","position":"upper_right","angle":"","state":"off"}`, at, 1)
	tl, err := ParseShotTimelineReply([]byte(good), sh, views, states)
	if err != nil {
		t.Fatal(err)
	}
	if e := tl.ExtraPlacements[0]; e.Position != "" || e.AttachTo == nil || e.AttachTo.AssetID != "AST-A" || e.AttachTo.Side != "on" || e.State != "off" {
		t.Fatalf("the attached placement should be stored as written: %+v", e)
	}
	r := func(old, repl string) string { return strings.Replace(good, old, repl, 1) }
	cases := map[string]string{
		"position and attach_to":   r(`"angle":""`, `"position":"upper_right","angle":""`),
		"neither":                  r(`"attach_to":{"asset_id":"AST-A","part":"","side":"on"},`, ``),
		"side outside the list":    r(`"side":"on"`, `"side":"behind"`),
		"unknown key in attach_to": r(`"side":"on"`, `"side":"on","z":1`),
		"attach_to missing part":   r(`"part":"",`, ``),
		"placement missing state":  r(`,"state":"off"`, ``),
		"attached to itself":       r(`"asset_id":"AST-A","part"`, `"asset_id":"AST-B","part"`),
		"attach_to without target": r(`"asset_id":"AST-A","part"`, `"asset_id":"","part"`),
	}
	for name, raw := range cases {
		if _, err := ParseShotTimelineReply([]byte(raw), sh, views, states); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s: want ErrUnreadableReply, got %v", name, err)
		}
	}
}

func TestExtraPlacementJSONCarriesOnlyOneOfPositionAndAttachTo(t *testing.T) {
	at, _ := json.Marshal(ExtraPlacement{AssetID: "AST-B", AttachTo: &ExtraAttach{AssetID: "AST-A", Side: "on"}})
	if string(at) != `{"asset_id":"AST-B","attach_to":{"asset_id":"AST-A","part":"","side":"on"},"angle":"","state":""}` {
		t.Errorf("attached placement JSON %s", at)
	}
	pos, _ := json.Marshal(ExtraPlacement{AssetID: "AST-B", Position: "upper_left"})
	if string(pos) != `{"asset_id":"AST-B","position":"upper_left","angle":"","state":""}` {
		t.Errorf("placement at a position JSON %s", pos)
	}
}

func TestMotionShotFieldReadsOlderExtraPlacementsAndAttachTo(t *testing.T) {
	var s MotionShot
	old := `[{"asset_id":"AST-B","position":"upper_left","angle":"","state":""}]`
	if err := decodeShotField(&s, ShotFieldExtraPlacements, json.RawMessage(old)); err != nil {
		t.Fatal(err)
	}
	if len(s.ExtraPlacements) != 1 || s.ExtraPlacements[0].Position != "upper_left" || s.ExtraPlacements[0].AttachTo != nil {
		t.Fatalf("an older placement should read as before: %+v", s.ExtraPlacements)
	}
	if err := validateExtraPlacement(0, s.ExtraPlacements[0]); err != nil {
		t.Errorf("an older placement stays valid: %v", err)
	}
	bad := ExtraPlacement{AssetID: "AST-B", Position: "upper_left", AttachTo: &ExtraAttach{AssetID: "AST-A", Side: "on"}}
	if err := validateExtraPlacement(0, bad); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("both position and attach_to should be refused: %v", err)
	}
	if err := validateExtraPlacement(0, ExtraPlacement{AssetID: "AST-B"}); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("neither position nor attach_to should be refused: %v", err)
	}
}

// attachStaging is a shot whose frame places AST-A; AST-B and AST-C are
// referenced only. AST-A has the <Part> arm.
func attachStaging(extras ...ExtraPlacement) ShotStaging {
	return ShotStaging{
		Layout:          ShotLayout{Placements: []ShotPlacement{{AssetID: "AST-A", Position: "center"}}},
		Types:           map[string]string{},
		Refs:            []AssetRef{{AssetID: "AST-A"}, {AssetID: "AST-B"}, {AssetID: "AST-C"}},
		Parts:           map[string][]string{"AST-A": {"arm"}},
		ExtraPlacements: extras,
	}
}

func stagingRules(st ShotStaging) []StagingRule {
	out := []StagingRule{}
	for _, f := range StagingFindings(st) {
		out = append(out, f.Rule)
	}
	return out
}

func TestStagingAttachRules(t *testing.T) {
	attach := func(asset, target, part string) ExtraPlacement {
		return ExtraPlacement{AssetID: asset, AttachTo: &ExtraAttach{AssetID: target, Part: part, Side: "above"}}
	}
	cases := []struct {
		name string
		st   ShotStaging
		want []StagingRule
	}{
		{"attached to a placed asset's part", attachStaging(attach("AST-B", "AST-A", "arm")), []StagingRule{}},
		{"attached to the whole placed asset", attachStaging(attach("AST-B", "AST-A", "")), []StagingRule{}},
		{"attached to an asset placed at a position",
			attachStaging(ExtraPlacement{AssetID: "AST-C", Position: "upper_left"}, attach("AST-B", "AST-C", "")), []StagingRule{}},
		{"two attached to one asset share its position",
			attachStaging(attach("AST-B", "AST-A", ""), attach("AST-C", "AST-A", "arm")), []StagingRule{}},
		{"target not placed", attachStaging(attach("AST-B", "AST-C", "")), []StagingRule{StagingAttachTarget}},
		{"chain", attachStaging(attach("AST-B", "AST-A", ""), attach("AST-C", "AST-B", "")), []StagingRule{StagingAttachChain}},
		{"part the target lacks", attachStaging(attach("AST-B", "AST-A", "leg")), []StagingRule{StagingAttachPart}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := stagingRules(c.st)
			if strings.Join(rulesText(got), ",") != strings.Join(rulesText(c.want), ",") {
				t.Fatalf("want %v, got %v", c.want, got)
			}
		})
	}
}

func TestStagingAttachAcceptsBodyPartsOfHumanTargetsOnly(t *testing.T) {
	st := attachStaging(ExtraPlacement{AssetID: "AST-B", AttachTo: &ExtraAttach{AssetID: "AST-A", Part: "left_foot", Side: "below"}})
	if got := stagingRules(st); len(got) != 1 || got[0] != StagingAttachPart {
		t.Fatalf("a body word on a non-human target is not a part: %v", got)
	}
	st.Types["AST-A"] = AssetTypeHuman
	if got := stagingRules(st); len(got) != 0 {
		t.Fatalf("a body word on a human target is a part: %v", got)
	}
	st.ExtraPlacements[0].AttachTo.Part = "jetpack"
	if got := stagingRules(st); len(got) != 1 || got[0] != StagingAttachPart {
		t.Fatalf("a word outside the body words on a human target is not a part: %v", got)
	}
	f := StagingFindings(st)[0]
	if f.Level != StagingLevelError || f.Facts.AssetID != "AST-B" || f.Facts.TargetAssetID != "AST-A" || f.Facts.Part != "jetpack" {
		t.Errorf("finding facts %+v", f)
	}
}

func TestStagingAttachedPlacementTakesNoPositionAndStillNeedsTheShot(t *testing.T) {
	st := attachStaging(ExtraPlacement{AssetID: "AST-Z", AttachTo: &ExtraAttach{AssetID: "AST-A", Side: "on"}})
	if got := stagingRules(st); len(got) != 1 || got[0] != StagingNotInShot {
		t.Fatalf("an attached asset outside the shot is reported, never a taken position: %v", got)
	}
}

func rulesText(rules []StagingRule) []string {
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		out = append(out, string(r))
	}
	return out
}

func TestMotionChecksWordTheAttachRules(t *testing.T) {
	cases := []struct {
		name, text string
		extras     []ExtraPlacement
	}{
		{"target not placed", "SH-001 · AST-B gắn vào AST-C, nhưng shot không đặt AST-C.",
			[]ExtraPlacement{{AssetID: "AST-B", AttachTo: &ExtraAttach{AssetID: "AST-C", Side: "on"}}}},
		{"chain", "SH-001 · AST-C gắn vào AST-B, mà AST-B cũng đang gắn vào tài sản khác.",
			[]ExtraPlacement{{AssetID: "AST-B", AttachTo: &ExtraAttach{AssetID: "AST-A", Side: "on"}}, {AssetID: "AST-C", AttachTo: &ExtraAttach{AssetID: "AST-B", Side: "left"}}}},
		{"unknown part", "SH-001 · AST-B gắn vào bộ phận “leg” của AST-A, nhưng AST-A không có bộ phận này.",
			[]ExtraPlacement{{AssetID: "AST-B", AttachTo: &ExtraAttach{AssetID: "AST-A", Part: "leg", Side: "above"}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := motionFixture()
			in.Sources.Storyboard.Shots[0].AssetRefs = []AssetRef{{AssetID: "AST-A"}, {AssetID: "AST-B"}, {AssetID: "AST-C"}}
			in.Doc.Shots[0].ExtraPlacements = c.extras
			got := MotionChecks(in)
			f := findCheck(got, MSAttach, c.text)
			if f == nil || f.Level != MotionLevelError {
				t.Fatalf("want error %s %q, got %+v", MSAttach, c.text, got)
			}
		})
	}
	in := motionFixture()
	in.Sources.Storyboard.Shots[0].AssetRefs = []AssetRef{{AssetID: "AST-A"}, {AssetID: "AST-B"}}
	in.Doc.Shots[0].ExtraPlacements = []ExtraPlacement{{AssetID: "AST-B", AttachTo: &ExtraAttach{AssetID: "AST-A", Part: "arm", Side: "above"}}}
	in.Refs.Beats["b1"] = MotionBeatRef{Hash: in.Sources.BeatHash("b1")}
	if got := MotionChecks(in); len(got) != 0 {
		t.Fatalf("an attachment to a part of a placed asset is clean, got %+v", got)
	}
}

func TestAnimationAttachChecks(t *testing.T) {
	setExtras := func(in AnimationBuildInput, extras ...ExtraPlacement) AnimationBuildInput {
		row := in.Rows["SH-001"]
		row.Timeline.ExtraPlacements = extras
		in.Rows["SH-001"] = row
		return in
	}
	in := animFixture()
	in.Sources.AssetProduction.Assets[0].Layers = []string{"arm"}
	ok := setExtras(in, ExtraPlacement{AssetID: "AST-C", AttachTo: &ExtraAttach{AssetID: "AST-A", Part: "arm", Side: "above"}})
	wantNone(t, checksOf(ok, ANAttach))
	wantOne(t, checksOf(ok, ANExtraPlacement), AnimationLevelWarn, "timeline gắn nó phía trên AST-A / “arm”")

	bad := setExtras(in, ExtraPlacement{AssetID: "AST-C", AttachTo: &ExtraAttach{AssetID: "AST-A", Part: "tail", Side: "on"}})
	wantOne(t, checksOf(bad, ANAttach), AnimationLevelError, "SH-001 · AST-C gắn vào bộ phận “tail” của AST-A, nhưng AST-A không có bộ phận này.")

	human := setExtras(in, ExtraPlacement{AssetID: "AST-C", AttachTo: &ExtraAttach{AssetID: "AST-A", Part: "head", Side: "above"}})
	human.Sources.Storyboard.Assets[0].Type = AssetTypeHuman
	wantNone(t, checksOf(human, ANAttach))

	chain := setExtras(in, ExtraPlacement{AssetID: "AST-C", AttachTo: &ExtraAttach{AssetID: "AST-A", Side: "on"}},
		ExtraPlacement{AssetID: "AST-BG", AttachTo: &ExtraAttach{AssetID: "AST-C", Side: "on"}})
	wantOne(t, checksOf(chain, ANAttach), AnimationLevelError, "AST-BG gắn vào AST-C, mà AST-C cũng đang gắn vào tài sản khác")
}
