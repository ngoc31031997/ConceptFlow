package domain

import (
	"regexp"
	"strings"
	"testing"
)

// shotFixTemplate returns the shipped template of the layout-fix role.
func shotFixTemplate(t *testing.T) string {
	t.Helper()
	for _, p := range SystemPrompts() {
		if p.Role == PromptRoleStoryboardShotFix {
			if p.Name != SystemPromptName {
				t.Fatalf("name %q", p.Name)
			}
			return p.TemplateText
		}
	}
	t.Fatal("no shipped prompt for storyboard_shot_fix")
	return ""
}

func TestShotFixPromptHasExactlyTheVariablesTheApplicationFills(t *testing.T) {
	tpl := shotFixTemplate(t)
	// The variables the application passes for this role (shotFixVars).
	supplied := []string{"shot", "frame_error", "problems", "assets", "positions", "camera_views", "note"}
	found := map[string]bool{}
	for _, m := range regexp.MustCompile(`\{\{([a-z_]+)\}\}`).FindAllStringSubmatch(tpl, -1) {
		found[m[1]] = true
	}
	for _, v := range supplied {
		if !found[v] {
			t.Errorf("the template lacks {{%s}}", v)
		}
		delete(found, v)
	}
	for v := range found {
		t.Errorf("the template asks for {{%s}} which nothing fills", v)
	}
	if strings.Count(tpl, "{{") != strings.Count(tpl, "}}") || strings.Count(tpl, "{{") != len(supplied) {
		t.Errorf("each variable appears once: %d openings", strings.Count(tpl, "{{"))
	}
}

func TestFindingFixPromptHasExactlyTheVariablesTheApplicationFills(t *testing.T) {
	var tpl string
	for _, p := range SystemPrompts() {
		if p.Role == PromptRoleStoryboardFindingFix {
			if p.Name != SystemPromptName {
				t.Fatalf("name %q", p.Name)
			}
			tpl = p.TemplateText
		}
	}
	if tpl == "" {
		t.Fatal("no shipped prompt for storyboard_finding_fix")
	}
	supplied := []string{"shot", "finding", "neighbours", "assets", "positions", "camera_views", "note"}
	found := map[string]bool{}
	for _, m := range regexp.MustCompile(`\{\{([a-z_]+)\}\}`).FindAllStringSubmatch(tpl, -1) {
		found[m[1]] = true
	}
	for _, v := range supplied {
		if !found[v] {
			t.Errorf("the template lacks {{%s}}", v)
		}
		delete(found, v)
	}
	for v := range found {
		t.Errorf("the template asks for {{%s}} which nothing fills", v)
	}
	if strings.Count(tpl, "{{") != len(supplied) || strings.Count(tpl, "}}") != len(supplied) {
		t.Errorf("each variable appears once: %d openings", strings.Count(tpl, "{{"))
	}
	if !strings.Contains(tpl, "```json") {
		t.Error("the answer format is shipped as a json block")
	}
}

func TestShotFixPromptTakesTheVocabularyFromVariables(t *testing.T) {
	tpl := shotFixTemplate(t)
	words := append(append([]string{}, ShotPositions...), ShotCameraViews...)
	words = append(words, PositionSplitScreen)
	for _, w := range words {
		if strings.Contains(tpl, w) {
			t.Errorf("the vocabulary word %q is written into the text", w)
		}
	}
	if !strings.Contains(tpl, "```json") {
		t.Error("the answer format is shipped as a json block")
	}
}
