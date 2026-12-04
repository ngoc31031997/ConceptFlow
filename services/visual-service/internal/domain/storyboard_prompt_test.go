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

// promptVariables counts the {{variable}} names of the shipped prompt of a role.
func promptVariables(t *testing.T, role string) map[string]int {
	t.Helper()
	for _, p := range SystemPrompts() {
		if p.Role != role {
			continue
		}
		out := map[string]int{}
		for _, m := range regexp.MustCompile(`\{\{([a-z_]+)\}\}`).FindAllStringSubmatch(p.TemplateText, -1) {
			out[m[1]]++
		}
		return out
	}
	t.Fatalf("no shipped prompt for %s", role)
	return nil
}

func TestStoryboardWritersTakeExactlyTheVariablesTheApplicationFills(t *testing.T) {
	cases := map[string][]string{
		PromptRoleStoryboardAssets:      {"brief", "representation", "plan", "motifs", "library", "asset_types", "current_assets", "creator_fields", "note"},
		PromptRoleStoryboardAssetDetail: {"brief", "asset", "type_requirements", "concept", "palette", "visual_rules", "units", "other_assets", "current", "creator_fields", "note"},
		PromptRoleStoryboardUnit: {"brief", "composition_rules", "typography", "journey", "beat", "unit", "sequence_item", "assets", "positions",
			"camera_views", "prev_shots", "current_shots", "creator_fields", "note"},
	}
	for role, supplied := range cases {
		found := promptVariables(t, role)
		for _, v := range supplied {
			if found[v] != 1 {
				t.Errorf("%s: {{%s}} appears %d times, want once", role, v, found[v])
			}
			delete(found, v)
		}
		for v := range found {
			t.Errorf("%s asks for {{%s}} which nothing fills", role, v)
		}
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
