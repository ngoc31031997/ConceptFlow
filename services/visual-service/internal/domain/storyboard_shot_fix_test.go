package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func shotFixBody(comp, assets string) string {
	return `{"composition":` + comp + `,"asset_refs":` + assets + `}`
}

func TestParseShotFixReply(t *testing.T) {
	approved := sbApproved(astAstronaut, astBlackHole)
	comp := `{"subject":"AST-ASTRONAUT-001","subject_position":"lower_left","main_object":"AST-BLACKHOLE-001","main_object_position":"upper_right","camera_view":"wide"}`
	both := `["AST-ASTRONAUT-001","AST-BLACKHOLE-001"]`

	valid := map[string]struct {
		raw  string
		want ShotFix
	}{
		"valid layout": {shotFixBody(comp, both), ShotFix{
			Composition: ShotComposition{Subject: astAstronaut, SubjectPosition: "lower_left", MainObject: astBlackHole, MainObjectPosition: "upper_right", CameraView: "wide"},
			AssetRefs:   []string{astAstronaut, astBlackHole},
		}},
		"split_screen becomes the two halves": {
			shotFixBody(strings.NewReplacer("lower_left", "split_screen", "upper_right", "split_screen", "wide", "comparison").Replace(comp), both),
			ShotFix{
				Composition: ShotComposition{Subject: astAstronaut, SubjectPosition: "split_left", MainObject: astBlackHole, MainObjectPosition: "split_right", CameraView: "comparison"},
				AssetRefs:   []string{astAstronaut, astBlackHole},
			},
		},
		"angles among the views are kept": {
			shotFixBody(strings.Replace(comp, `"camera_view"`, `"subject_angle":"side","main_object_angle":"front","camera_view"`, 1), both),
			ShotFix{
				Composition: ShotComposition{Subject: astAstronaut, SubjectPosition: "lower_left", SubjectAngle: "side", MainObject: astBlackHole, MainObjectPosition: "upper_right", MainObjectAngle: "front", CameraView: "wide"},
				AssetRefs:   []string{astAstronaut, astBlackHole},
			},
		},
		"free-name subject needs no asset": {
			shotFixBody(`{"subject":"Người xem","subject_position":"lower_left","main_object":"","main_object_position":"","camera_view":"medium"}`, `[]`),
			ShotFix{Composition: ShotComposition{Subject: "Người xem", SubjectPosition: "lower_left", CameraView: "medium"}, AssetRefs: []string{}},
		},
	}
	for name, c := range valid {
		got, err := ParseShotFixReply([]byte(c.raw), approved)
		if err != nil {
			t.Errorf("%s: refused: %v", name, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, c.want)
		}
	}

	refused := map[string]string{
		"not json":                       `nope`,
		"unknown top-level key":          strings.Replace(shotFixBody(comp, both), `"asset_refs"`, `"notes":[],"asset_refs"`, 1),
		"unknown key in composition":     shotFixBody(strings.Replace(comp, `"camera_view"`, `"lens":"x","camera_view"`, 1), both),
		"missing composition":            `{"asset_refs":["AST-ASTRONAUT-001"]}`,
		"null composition":               `{"composition":null,"asset_refs":[]}`,
		"missing asset_refs":             `{"composition":` + comp + `}`,
		"subject and main share a place": shotFixBody(strings.Replace(comp, "upper_right", "lower_left", 1), both),
		"position outside vocabulary":    shotFixBody(strings.Replace(comp, "lower_left", "bottom", 1), both),
		"camera view outside vocabulary": shotFixBody(strings.Replace(comp, "wide", "birdseye", 1), both),
		"asset not approved":             shotFixBody(comp, `["AST-ASTRONAUT-001","AST-BLACKHOLE-001","AST-GHOST-001"]`),
		"placed asset missing from refs": shotFixBody(comp, `["AST-ASTRONAUT-001"]`),
		"split_screen with one object":   shotFixBody(`{"subject":"AST-ASTRONAUT-001","subject_position":"split_screen","main_object":"","main_object_position":"","camera_view":"comparison"}`, `["AST-ASTRONAUT-001"]`),
		"no subject":                     shotFixBody(strings.Replace(comp, `"subject":"AST-ASTRONAUT-001"`, `"subject":""`, 1), both),
		"subject angle not in its views": shotFixBody(strings.Replace(comp, `"camera_view"`, `"subject_angle":"back","camera_view"`, 1), both),
		"main angle not in its views":    shotFixBody(strings.Replace(comp, `"camera_view"`, `"main_object_angle":"side","camera_view"`, 1), both),
	}
	for name, raw := range refused {
		if _, err := ParseShotFixReply([]byte(raw), approved); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s must be refused as an unusable reply, got %v", name, err)
		}
	}
}

func TestApplyShotFix(t *testing.T) {
	stored := Shot{
		ShotID: "SH-004", ScriptRefs: []string{"b2.1"}, ShotPurpose: "so sánh",
		Composition:   ShotComposition{Subject: astAstronaut, SubjectPosition: "center", MainObject: astBlackHole, MainObjectPosition: "center", CameraView: "wide"},
		ActionSummary: "hai cảnh", OnScreenText: []ShotLabel{{Text: "Góc nhìn A", Target: astBlackHole, Style: LabelStyleSign}}, AssetRefs: []string{astAstronaut, astBlackHole},
		Notes: []string{"tay"}, Status: UnitApproved,
	}
	fixedComp := ShotComposition{Subject: astAstronaut, SubjectPosition: "lower_left", MainObject: astBlackHole, MainObjectPosition: "upper_right", CameraView: "wide"}
	fix := ShotFix{Composition: fixedComp, AssetRefs: []string{astBlackHole, astAstronaut}}

	cases := map[string]struct {
		creatorFields []string
		fix           ShotFix
		wantComp      ShotComposition
		wantRefs      []string
		wantKept      []string
		wantErr       bool
	}{
		"only the layout changes": {
			creatorFields: []string{"SH-004.shot_purpose", "SH-004.notes", "SH-009.composition"},
			fix:           fix, wantComp: fixedComp, wantRefs: fix.AssetRefs, wantKept: []string{},
		},
		"the Creator's composition stands": {
			creatorFields: []string{"SH-004.composition"},
			fix:           fix, wantComp: stored.Composition, wantRefs: fix.AssetRefs, wantKept: []string{"SH-004.composition"},
		},
		"the Creator's asset_refs stand": {
			creatorFields: []string{"SH-004.asset_refs"},
			fix:           fix, wantComp: fixedComp, wantRefs: stored.AssetRefs, wantKept: []string{"SH-004.asset_refs"},
		},
		"the Creator's composition and the AI's refs do not fit": {
			creatorFields: []string{"SH-004.composition"},
			fix:           ShotFix{Composition: ShotComposition{Subject: "Người xem", SubjectPosition: "center", CameraView: "medium"}, AssetRefs: []string{}},
			wantErr:       true,
		},
	}
	for name, c := range cases {
		got, kept, err := ApplyShotFix(stored, c.fix, c.creatorFields)
		if c.wantErr {
			if !errors.Is(err, ErrUnreadableReply) {
				t.Errorf("%s: must be refused as unusable, got %v", name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: refused: %v", name, err)
			continue
		}
		want := stored
		want.Composition, want.AssetRefs, want.Status = c.wantComp, c.wantRefs, UnitPending
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: only the layout changes and the shot goes back to pending:\n got %+v\nwant %+v", name, got, want)
		}
		if !reflect.DeepEqual(kept, c.wantKept) {
			t.Errorf("%s: kept Creator fields %v, want %v", name, kept, c.wantKept)
		}
	}
}

func TestApplyShotFix_KeepsTheAnglesOfTheFix(t *testing.T) {
	stored := sbShot("SH-001", "b1.1")
	fix := ShotFix{Composition: stored.Composition, AssetRefs: stored.AssetRefs}
	fix.Composition.SubjectAngle, fix.Composition.MainObjectAngle = "side", "front"
	got, _, err := ApplyShotFix(stored, fix, nil)
	if err != nil || got.Composition.SubjectAngle != "side" || got.Composition.MainObjectAngle != "front" {
		t.Errorf("both angles of the fix are stored: %+v %v", got.Composition, err)
	}
	stored.Composition.SubjectAngle = "front"
	kept, creator, err := ApplyShotFix(stored, fix, []string{"SH-001.composition"})
	if err != nil || kept.Composition.SubjectAngle != "front" || len(creator) != 1 {
		t.Errorf("a composition the Creator wrote keeps its angle: %+v %v %v", kept.Composition, creator, err)
	}
}
