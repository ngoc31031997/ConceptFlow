package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const findingFixComp = `{"subject":"AST-ASTRONAUT-001","subject_position":"lower_left","main_object":"AST-BLACKHOLE-001","main_object_position":"upper_right","camera_view":"wide"}`

func findingFixBody(comp string) string {
	return `{"shot_purpose":"so sánh","composition":` + comp + `,"action_summary":"hai cảnh","on_screen_text":[{"text":"Góc nhìn A","target":"AST-BLACKHOLE-001","style":"sign"}],"asset_refs":["AST-ASTRONAUT-001","AST-BLACKHOLE-001"]}`
}

func TestParseFindingFixReply(t *testing.T) {
	approved := sbApproved(astAstronaut, astBlackHole)
	got, err := ParseFindingFixReply([]byte(findingFixBody(findingFixComp)), approved)
	if err != nil {
		t.Fatalf("valid reply refused: %v", err)
	}
	want := FindingFix{
		ShotPurpose:   "so sánh",
		Composition:   ShotComposition{Subject: astAstronaut, SubjectPosition: "lower_left", MainObject: astBlackHole, MainObjectPosition: "upper_right", CameraView: "wide"},
		ActionSummary: "hai cảnh", OnScreenText: []ShotLabel{{Text: "Góc nhìn A", Target: astBlackHole, Style: LabelStyleSign}}, AssetRefs: []string{astAstronaut, astBlackHole},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	body := findingFixBody(findingFixComp)
	refused := map[string]string{
		"not json":                    `nope`,
		"unknown top-level key":       strings.Replace(body, `"shot_purpose"`, `"notes":[],"shot_purpose"`, 1),
		"unknown key in composition":  findingFixBody(strings.Replace(findingFixComp, `"camera_view"`, `"lens":"x","camera_view"`, 1)),
		"missing shot_purpose":        strings.Replace(body, `"shot_purpose":"so sánh",`, ``, 1),
		"missing composition":         `{"shot_purpose":"a","action_summary":"b","on_screen_text":[],"asset_refs":[]}`,
		"missing action_summary":      strings.Replace(body, `"action_summary":"hai cảnh",`, ``, 1),
		"missing on_screen_text":      strings.Replace(body, `"on_screen_text":[{"text":"Góc nhìn A","target":"AST-BLACKHOLE-001","style":"sign"}],`, ``, 1),
		"missing asset_refs":          strings.Replace(body, `,"asset_refs":["AST-ASTRONAUT-001","AST-BLACKHOLE-001"]`, ``, 1),
		"empty shot_purpose":          strings.Replace(body, `"so sánh"`, `" "`, 1),
		"empty action_summary":        strings.Replace(body, `"hai cảnh"`, `""`, 1),
		"empty label text":            strings.Replace(body, `"Góc nhìn A"`, `""`, 1),
		"label as a plain string":     strings.Replace(body, `[{"text":"Góc nhìn A","target":"AST-BLACKHOLE-001","style":"sign"}]`, `["Góc nhìn A"]`, 1),
		"label target not in refs":    strings.Replace(body, `"target":"AST-BLACKHOLE-001"`, `"target":"AST-SPACE-001"`, 1),
		"label style unknown":         strings.Replace(body, `"style":"sign"`, `"style":"banner"`, 1),
		"label target not drawn":      findingFixBody(strings.Replace(findingFixComp, `"main_object":"AST-BLACKHOLE-001","main_object_position":"upper_right"`, `"main_object":"","main_object_position":""`, 1)),
		"unapproved asset":            strings.Replace(body, `"AST-BLACKHOLE-001"]`, `"AST-BLACKHOLE-001","AST-GHOST-001"]`, 1),
		"position outside vocabulary": findingFixBody(strings.Replace(findingFixComp, "lower_left", "bottom", 1)),
		"camera outside vocabulary":   findingFixBody(strings.Replace(findingFixComp, "wide", "birdseye", 1)),
		"angle not in the views":      findingFixBody(strings.Replace(findingFixComp, `"camera_view"`, `"subject_angle":"top","camera_view"`, 1)),
	}
	angled, err := ParseFindingFixReply([]byte(findingFixBody(strings.Replace(findingFixComp, `"camera_view"`, `"subject_angle":"side","camera_view"`, 1))), approved)
	if err != nil || angled.Composition.SubjectAngle != "side" {
		t.Errorf("an angle among the asset's views is kept: %+v %v", angled.Composition, err)
	}
	stored := Shot{ShotID: "SH-001", Composition: want.Composition, AssetRefs: want.AssetRefs}
	if applied, _, err := ApplyFindingFix(stored, angled, nil); err != nil || applied.Composition.SubjectAngle != "side" {
		t.Errorf("applying the fix keeps its angle: %+v %v", applied.Composition, err)
	}
	for name, raw := range refused {
		if _, err := ParseFindingFixReply([]byte(raw), approved); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s must be refused as an unusable reply, got %v", name, err)
		}
	}
}

func TestApplyFindingFix(t *testing.T) {
	stored := Shot{
		ShotID: "SH-004", ScriptRefs: []string{"b2.1"}, ShotPurpose: "cũ",
		Composition:   ShotComposition{Subject: astAstronaut, SubjectPosition: "center", MainObject: astBlackHole, MainObjectPosition: "center", CameraView: "wide"},
		ActionSummary: "hành động cũ", OnScreenText: []ShotLabel{{Text: "cũ", Target: astAstronaut, Style: LabelStylePrint}}, AssetRefs: []string{astAstronaut, astBlackHole},
		Notes: []string{"tay"}, Status: UnitApproved,
	}
	fix := FindingFix{
		ShotPurpose:   "mới",
		Composition:   ShotComposition{Subject: astAstronaut, SubjectPosition: "lower_left", MainObject: astBlackHole, MainObjectPosition: "upper_right", CameraView: "wide"},
		ActionSummary: "hành động mới", OnScreenText: []ShotLabel{{Text: "mới", Target: astBlackHole, Style: LabelStyleCallout}}, AssetRefs: []string{astBlackHole, astAstronaut},
	}

	got, kept, err := ApplyFindingFix(stored, fix, nil)
	if err != nil || len(kept) != 0 {
		t.Fatalf("err %v kept %v", err, kept)
	}
	if got.ShotPurpose != "mới" || got.ActionSummary != "hành động mới" || !reflect.DeepEqual(got.OnScreenText, fix.OnScreenText) ||
		got.Composition != fix.Composition || !reflect.DeepEqual(got.AssetRefs, fix.AssetRefs) {
		t.Errorf("the five fields are not fixed: %+v", got)
	}
	if got.Status != UnitPending {
		t.Errorf("status %v, want pending", got.Status)
	}
	// Everything outside the five fields is untouched.
	back := got
	back.ShotPurpose, back.Composition, back.ActionSummary, back.OnScreenText, back.AssetRefs, back.Status =
		stored.ShotPurpose, stored.Composition, stored.ActionSummary, stored.OnScreenText, stored.AssetRefs, stored.Status
	if !reflect.DeepEqual(back, stored) {
		t.Errorf("a field outside the five changed: %+v", back)
	}

	got, kept, err = ApplyFindingFix(stored, fix, []string{"SH-004.shot_purpose", "SH-004.on_screen_text", "SH-009.action_summary"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ShotPurpose != "cũ" || !reflect.DeepEqual(got.OnScreenText, stored.OnScreenText) || got.ActionSummary != "hành động mới" {
		t.Errorf("Creator fields not kept: %+v", got)
	}
	if !reflect.DeepEqual(kept, []string{"SH-004.shot_purpose", "SH-004.on_screen_text"}) {
		t.Errorf("kept %v", kept)
	}

	// Creator's asset_refs lacks an asset the AI's composition places.
	narrow := stored
	narrow.AssetRefs = []string{astAstronaut}
	if _, _, err := ApplyFindingFix(narrow, fix, []string{"SH-004.asset_refs"}); !errors.Is(err, ErrUnreadableReply) {
		t.Errorf("want unusable fix, got %v", err)
	}

	// Creator's asset_refs lacks the target of the AI's label.
	alone := fix
	alone.Composition = ShotComposition{Subject: astAstronaut, SubjectPosition: "center", CameraView: "wide"}
	if _, _, err := ApplyFindingFix(narrow, alone, []string{"SH-004.asset_refs"}); !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), astBlackHole) {
		t.Errorf("a label whose target the kept asset_refs lacks makes the fix unusable, got %v", err)
	}
}
