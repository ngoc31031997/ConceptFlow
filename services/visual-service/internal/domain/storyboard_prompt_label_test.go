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
		`"b2.1"`, `"so sánh"`, `"`+astAstronaut+`"`, `"lower_left"`, `"wide"`, `"hai cảnh"`,
		`"Phi hành gia"`, `"`+astAstronaut+`"`, `"sign"`, `"`+astAstronaut+`"`)
	shots, err := ParseShotsReply([]byte(filled), ShotsReplyContext{
		UnitRefs:       []string{"b2.1"},
		ApprovedAssets: map[string]bool{astAstronaut: true},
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
		`"so sánh"`, `"`+astAstronaut+`"`, `"lower_left"`, `"wide"`, `"hai cảnh"`,
		`"Phi hành gia"`, `"`+astAstronaut+`"`, `"sign"`, `"`+astAstronaut+`"`)
	fix, err := ParseFindingFixReply([]byte(filled), map[string]bool{astAstronaut: true})
	if err != nil {
		t.Fatalf("the template with a valid shot is refused: %v", err)
	}
	want := []ShotLabel{{Text: "Phi hành gia", Target: astAstronaut, Style: LabelStyleSign}}
	if !reflect.DeepEqual(fix.OnScreenText, want) {
		t.Errorf("labels %+v, want %+v", fix.OnScreenText, want)
	}
}
