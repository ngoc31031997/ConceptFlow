package domain

import (
	"reflect"
	"strings"
	"testing"
)

// templateJSON returns the JSON sample line of the shipped prompt of a role.
func templateJSON(t *testing.T, role, opening string) string {
	t.Helper()
	for _, p := range SystemPrompts() {
		if p.Role != role {
			continue
		}
		for _, line := range strings.Split(p.TemplateText, "\n") {
			if strings.HasPrefix(line, opening) {
				return line
			}
		}
	}
	t.Fatalf("no JSON sample starting %q in the prompt of %s", opening, role)
	return ""
}

// fillTemplate replaces the "..." placeholders of a sample, in order, with the
// given JSON values; every placeholder must be filled.
func fillTemplate(t *testing.T, sample string, values ...string) string {
	t.Helper()
	for _, v := range values {
		if !strings.Contains(sample, `"..."`) {
			t.Fatalf("more values than placeholders in %s", sample)
		}
		sample = strings.Replace(sample, `"..."`, v, 1)
	}
	if strings.Contains(sample, `"..."`) {
		t.Fatalf("unfilled placeholder in %s", sample)
	}
	return sample
}

func TestShotWritingTemplateParsesWithTheShotsParser(t *testing.T) {
	sample := templateJSON(t, PromptRoleStoryboardUnit, `{"shots":`)
	filled := fillTemplate(t, sample,
		`"b2.1"`, `"so sánh"`, `"`+astAstronaut+`"`, `"lower_left"`, `"front"`, `"wide"`, `"hai cảnh"`,
		`"Phi hành gia"`, `"`+astAstronaut+`"`, `"sign"`, `"`+astAstronaut+`"`, `""`)
	shots, err := ParseShotsReply([]byte(filled), ShotsReplyContext{
		UnitRefs:       []string{"b2.1"},
		ApprovedAssets: sbApproved(astAstronaut),
		Typography:     Typography{Labels: Labels{MaxWords: 3}},
	})
	if err != nil {
		t.Fatalf("the template with a valid shot is refused: %v", err)
	}
	want := []ShotLabel{{Text: "Phi hành gia", Target: astAstronaut, Style: LabelStyleSign}}
	if len(shots) != 1 || !reflect.DeepEqual(shots[0].OnScreenText, want) {
		t.Errorf("labels %+v, want %+v", shots, want)
	}
}

func TestFindingFixTemplateParsesWithTheFixParser(t *testing.T) {
	sample := templateJSON(t, PromptRoleStoryboardFindingFix, `{"shot_purpose"`)
	filled := fillTemplate(t, sample,
		`"so sánh"`, `"`+astAstronaut+`"`, `"lower_left"`, `"front"`, `"wide"`, `"hai cảnh"`,
		`"Phi hành gia"`, `"`+astAstronaut+`"`, `"sign"`, `"`+astAstronaut+`"`, `""`)
	fix, err := ParseFindingFixReply([]byte(filled), sbApproved(astAstronaut))
	if err != nil {
		t.Fatalf("the template with a valid shot is refused: %v", err)
	}
	want := []ShotLabel{{Text: "Phi hành gia", Target: astAstronaut, Style: LabelStyleSign}}
	if !reflect.DeepEqual(fix.OnScreenText, want) {
		t.Errorf("labels %+v, want %+v", fix.OnScreenText, want)
	}
}

func TestAssetListTemplateParsesWithTheAssetsParser(t *testing.T) {
	sample := templateJSON(t, PromptRoleStoryboardAssets, `{"assets":`)
	filled := fillTemplate(t, sample, `"astronaut"`, `"Astronaut"`, `"human"`, `""`, `"thumb"`)
	got, err := ParseAssetsReply([]byte(filled), AssetsReplyContext{
		Catalog:    sbCatalog(),
		ConceptIDs: map[string]bool{"astronaut": true},
		PlanUnits:  map[string]bool{"VP-001": true, "VP-002": true},
	})
	if err != nil {
		t.Fatalf("the template with valid values is refused: %v", err)
	}
	if len(got) != 1 || got[0].ClosestView != ShotSizeMedium || got[0].Interactions[0].Part != "thumb" || !reflect.DeepEqual(got[0].Views, []string{"front"}) {
		t.Errorf("the template keys are read: %+v", got)
	}
}

func TestAssetDetailTemplateParsesWithTheDetailParser(t *testing.T) {
	sample := templateJSON(t, PromptRoleStoryboardAssetDetail, `{"detail":`)
	filled := fillTemplate(t, sample, `"nhỏ bé"`, `"anh hùng"`, `"ink"`, `"visual_language.shape_rules"`, `"idle"`, `"đứng yên"`, `"thumb"`, `"gốc ngón cái"`)
	human, _ := sbCatalog().Type("human")
	d, err := ParseAssetDetailReply([]byte(filled), AssetDetailContext{Palette: map[string]bool{"ink": true},
		VisualRules: map[string]bool{"visual_language.shape_rules": true}, Type: &human, InteractionParts: []string{"thumb"}})
	if err != nil {
		t.Fatalf("the template with valid values is refused: %v", err)
	}
	want := []AssetArticulation{{Part: "thumb", Pivot: "gốc ngón cái"}}
	if !reflect.DeepEqual(d.Articulation, want) {
		t.Errorf("articulation %+v, want %+v", d.Articulation, want)
	}
}

func TestShotFixTemplateParsesWithTheShotFixParser(t *testing.T) {
	sample := templateJSON(t, PromptRoleStoryboardShotFix, `{"composition":`)
	filled := fillTemplate(t, sample,
		`"`+astAstronaut+`"`, `"lower_left"`, `"front"`, `"wide"`, `"`+astAstronaut+`"`, `""`)
	fix, err := ParseShotFixReply([]byte(filled), sbApproved(astAstronaut))
	if err != nil {
		t.Fatalf("the template with a valid layout is refused: %v", err)
	}
	if fix.Composition.SubjectAngle != "front" {
		t.Errorf("subject_angle is read: %+v", fix.Composition)
	}
}
