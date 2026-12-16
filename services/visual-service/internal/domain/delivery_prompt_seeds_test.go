package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestDeliveryPromptsAreSeeded(t *testing.T) {
	want := map[string][]string{
		PromptRoleDeliveryMetadata: {"{{question}}", "{{narration}}", "{{title_max_chars}}", "{{note}}"},
		PromptRoleThumbnailDesign:  {"{{title}}", "{{description}}", "{{visual_style}}", "{{audience}}", "{{note}}", "neon glow"},
	}
	for _, p := range SystemPrompts() {
		vars, ok := want[p.Role]
		if !ok {
			continue
		}
		for _, v := range vars {
			if !strings.Contains(p.TemplateText, v) {
				t.Errorf("%s lacks %s", p.Role, v)
			}
		}
		delete(want, p.Role)
	}
	if len(want) != 0 {
		t.Errorf("prompts not seeded: %v", want)
	}
}

func TestParseDeliveryMetadataReply(t *testing.T) {
	got, err := ParseDeliveryMetadataReply([]byte(`{"title":"  Hố đen là gì? ","description":" Mô tả. ","tags":["#hố đen"," ","vũ trụ"]}`))
	if err != nil || got.Title != "Hố đen là gì?" || got.Description != "Mô tả." || strings.Join(got.Tags, "|") != "hố đen|vũ trụ" {
		t.Fatalf("parse %+v %v", got, err)
	}
	for name, raw := range map[string]string{
		"not json":    "Tiêu đề: Hố đen",
		"empty title": `{"title":" ","description":"x","tags":[]}`,
		"extra key":   `{"title":"a","description":"x","tags":[],"thumbnail":"y"}`,
	} {
		if _, err := ParseDeliveryMetadataReply([]byte(raw)); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseThumbnailPromptReply(t *testing.T) {
	got, err := ParseThumbnailPromptReply("```text\nA black hole on the left, no text\n```")
	if err != nil || got != "A black hole on the left, no text" {
		t.Fatalf("fenced reply %q %v", got, err)
	}
	if got, _ := ParseThumbnailPromptReply("  A comet.\nSecond line. "); got != "A comet.\nSecond line." {
		t.Errorf("plain reply %q", got)
	}
	for _, raw := range []string{"", "   ", "```\n```"} {
		if _, err := ParseThumbnailPromptReply(raw); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%q: %v", raw, err)
		}
	}
}
