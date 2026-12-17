package domain

import (
	"strings"
	"testing"
)

var optionalSectionVars = []string{
	"current_idea", "current_brief", "current_story", "current_beats",
	"kept_fields", "kept_beats", "kept_questions", "redo_note",
}

func TestShippedPromptsDropEmptyOptionalSectionsAndLeaveNoMarkers(t *testing.T) {
	empty := map[string]string{}
	for _, v := range optionalSectionVars {
		empty[v] = "(không có)"
	}
	for _, tpl := range DefaultPromptTemplates() {
		out := RenderPromptTemplate(tpl.TemplateText, empty)
		if strings.Contains(out, "{{#") || strings.Contains(out, "{{/") {
			t.Errorf("%s: a section marker is left in the rendered prompt", tpl.Role)
		}
		for _, heading := range []string{"CREATOR ĐÃ KHÓA", "CREATOR ĐÃ VIẾT", "CREATOR ĐÃ GIỮ LẠI", "GHI CHÚ CỦA CREATOR CHO LẦN VIẾT NÀY", "HIỆN CÓ"} {
			if strings.Contains(out, "## "+heading) || strings.Contains(out, "## CÁC Ô "+heading) {
				t.Errorf("%s: the empty section %q is still in the prompt", tpl.Role, heading)
			}
		}
	}
}

func TestProjectBriefPromptKeepsTheLockedSectionWhenFieldsAreLocked(t *testing.T) {
	out := RenderPromptTemplate(seededText(t, RoleProjectBrief), map[string]string{
		"kept_fields": "- tone: Tò mò", "redo_note": "(không có)", "current_brief": "(chưa có)",
	})
	if !strings.Contains(out, "## CÁC Ô CREATOR ĐÃ KHÓA") || !strings.Contains(out, "- tone: Tò mò") {
		t.Errorf("the locked section is missing although a field is locked")
	}
	if strings.Contains(out, "GHI CHÚ CỦA CREATOR CHO LẦN VIẾT NÀY") {
		t.Errorf("the note section is present although there is no note")
	}
}

func TestRenderPromptTemplateDropsAnOptionalSectionWithNothingInIt(t *testing.T) {
	tpl := "A\n{{#kept}}## KHÓA\n{{kept}}\nGiữ nguyên.\n{{/kept}}B"
	for _, empty := range []string{"", "  \n", "(không có)"} {
		if got := RenderPromptTemplate(tpl, map[string]string{"kept": empty}); got != "A\nB" {
			t.Errorf("value %q: got %q, want the section dropped", empty, got)
		}
	}
}

func TestRenderPromptTemplateKeepsAnOptionalSectionWithAValue(t *testing.T) {
	tpl := "A\n{{#kept}}## KHÓA\n{{kept}}\nGiữ nguyên.\n{{/kept}}B"
	got := RenderPromptTemplate(tpl, map[string]string{"kept": "- scope: x"})
	if want := "A\n## KHÓA\n- scope: x\nGiữ nguyên.\nB"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderPromptTemplateHandlesSeveralOptionalSections(t *testing.T) {
	tpl := "{{#a}}[{{a}}]{{/a}}{{#b}}[{{b}}]{{/b}}{{#a}}<{{a}}>{{/a}}"
	got := RenderPromptTemplate(tpl, map[string]string{"a": "1", "b": "(không có)"})
	if got != "[1]<1>" {
		t.Errorf("got %q, want %q", got, "[1]<1>")
	}
}

func TestRenderPromptTemplateTreatsParenthesisedNothingTextsAsEmpty(t *testing.T) {
	tpl := "{{#x}}[{{x}}]{{/x}}"
	for _, empty := range []string{"(chưa có)", "(chưa có beat nào)", "(không có)"} {
		if got := RenderPromptTemplate(tpl, map[string]string{"x": empty}); got != "" {
			t.Errorf("value %q: got %q, want the section dropped", empty, got)
		}
	}
	real := "(chưa có gì)\ndòng thật"
	if got := RenderPromptTemplate(tpl, map[string]string{"x": real}); got == "" {
		t.Errorf("a multi-line value that starts with parentheses was dropped")
	}
}

func TestRenderPromptTemplateLeavesTemplatesWithoutMarkersAsBefore(t *testing.T) {
	got := RenderPromptTemplate("x {{kept}} y {{other}}", map[string]string{"kept": "(không có)"})
	if got != "x (không có) y {{other}}" {
		t.Errorf("got %q", got)
	}
}
