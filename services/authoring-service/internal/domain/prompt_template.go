package domain

import "strings"

// PromptRole identifies which step of the authoring pipeline a prompt
// drives.
//
// Không có vai trò Script Reviewer. Cột review_content và những dòng prompt
// cũ trong DB được giữ nguyên — không gì đọc chúng, và xoá dữ liệu của Creator
// để dọn dẹp là cái giá không đáng.
type PromptRole string

const (
	// The idea step's writer: turns a topic into the creative brief. Filled by
	// the brief use case with the brief's own values (the Creator's note, the
	// fields the Creator wrote).
	RoleCreativeBrief PromptRole = "creative_brief"

	// The research step's question writer: turns the approved brief into the
	// questions to research. Filled by the research use case.
	RoleResearchQuestions PromptRole = "research_questions"

	// The text the Creator copies into an outside research tool. Filled by the
	// research use case with the brief and the questions.
	RoleResearchPrompt PromptRole = "research_prompt"

	// The story step's writer of the story structure. Filled by the story use
	// case with the brief, the chosen angle and the facts.
	RoleStoryFrame PromptRole = "story_frame"

	// The story step's proposer of two or three angles to tell the story from;
	// filled by the story use case with the brief, the facts and the angle
	// already chosen.
	RoleStoryAngles PromptRole = "story_angles"

	// The beat sheet step's writer of the beats; filled by the beat use case
	// with the story, the facts and the Creator's choices.
	RoleBeatSheet PromptRole = "beat_sheet"

	// The script step's writer of a beat's dialogue; filled by the script use
	// case with the beat, its neighbours and the Creator's choices.
	RoleScriptWriter PromptRole = "script_writer"

	// The script step's editor that reads the whole script once and proposes
	// changes to single lines; filled by the script use case with the script,
	// the beat outline and the open findings.
	RoleScriptPolish PromptRole = "script_polish"

	// The lock step's reviewer of the whole script and writer of a beat's
	// handoff note; filled by the script lock use case.
	RoleScriptReview  PromptRole = "script_review"
	RoleScriptHandoff PromptRole = "script_handoff"

	// The idea step's writer of the central question, why it is interesting
	// and what is and is not known; filled by the idea use case.
	RoleIdea PromptRole = "idea"

	// The first step's writer of the idea from the text the Creator typed, and
	// the reviewer that reads the idea before the Creator approves it.
	RoleProjectIdea       PromptRole = "project_idea"
	RoleProjectIdeaReview PromptRole = "project_idea_review"

	// The second step's writer of the brief from the approved idea, and the
	// reviewer that reads the brief before the Creator approves it.
	RoleProjectBrief       PromptRole = "project_brief"
	RoleProjectBriefReview PromptRole = "project_brief_review"
)

// PromptTemplate is one role/language's editable prompt text.
//
// Text lives in Postgres, not in web-gui source, so an editor can fix wording
// without a frontend rebuild/deploy. Placeholders are plain `{{name}}` tokens
// substituted with strings.ReplaceAll — no templating engine was already in
// use anywhere in this Go codebase, so introducing text/template for 4 rows
// would be more machinery than the problem needs.
type PromptTemplate struct {
	Role         PromptRole `json:"role"`
	Language     string     `json:"language"` // "vi" | "en"
	TemplateText string     `json:"template_text"`
	Version      int        `json:"version"`
	UpdatedAt    string     `json:"updated_at,omitempty"` // RFC3339, set by the repository
}

// noValuePrefixes start the parenthesised text a prompt variable holds when it
// has nothing to say ("(không có)", "(chưa có)", "(chưa có beat nào)"); an
// optional section whose variable holds one (or is blank) is left out.
var noValuePrefixes = []string{"(không có", "(chưa có"}

// holdsNothing reports whether a prompt variable's value is blank or one of the
// single-line parenthesised "nothing here" texts.
func holdsNothing(value string) bool {
	v := strings.TrimSpace(value)
	if v == "" {
		return true
	}
	for _, prefix := range noValuePrefixes {
		if strings.HasPrefix(v, prefix) && strings.HasSuffix(v, ")") && !strings.Contains(v, "\n") {
			return true
		}
	}
	return false
}

// RenderPromptTemplate fills a prompt template. A section wrapped in
// {{#name}} ... {{/name}} is kept, without the markers, only when values[name]
// holds something (see holdsNothing); otherwise the whole
// section is dropped, so a prompt never carries a heading with nothing under
// it. The remaining {{name}} placeholders are then replaced by plain string
// substitution; one with no entry in values is left as-is, which surfaces
// missing data instead of silently deleting the token.
func RenderPromptTemplate(templateText string, values map[string]string) string {
	out := templateText
	for key, value := range values {
		open, closing := "{{#"+key+"}}", "{{/"+key+"}}"
		for {
			start := strings.Index(out, open)
			if start < 0 {
				break
			}
			end := strings.Index(out[start:], closing)
			if end < 0 {
				break
			}
			end += start
			body := ""
			if !holdsNothing(value) {
				body = out[start+len(open) : end]
			}
			out = out[:start] + body + out[end+len(closing):]
		}
	}
	for key, value := range values {
		out = strings.ReplaceAll(out, "{{"+key+"}}", value)
	}
	return out
}

// Prompt is one row of the prompt library: a named wording for one
// pipeline role. Each role owns a list of these.
//
// Exactly one row per role is active at a time and is what the pipeline
// renders. The row with IsSystem set ships in the binary — seeded on every
// start, read-only to everyone. Any other row was written by a Creator, who
// may edit, delete and activate it. There is no version: a Creator's copy is
// theirs, and the shipped row is simply whatever this binary carries.
//
// No language either. Prompts are written in Vietnamese, and a prompt that
// needs the narration in another language says so in its own text.
type Prompt struct {
	ID           string     `json:"id"`
	Role         PromptRole `json:"role"`
	Name         string     `json:"name"`
	TemplateText string     `json:"template_text"`
	IsSystem     bool       `json:"is_system"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    string     `json:"created_at"`
	UpdatedAt    string     `json:"updated_at"`
}

// SystemPromptID is the fixed id of a role's shipped row, so seeding can
// upsert it in place across restarts.
func SystemPromptID(role PromptRole) string { return "system-" + string(role) }

// SystemPromptName is what the shipped row is called in the admin list.
const SystemPromptName = "Mặc định của hệ thống"

// SystemPrompts returns the shipped rows: one per role, Vietnamese wording.
func SystemPrompts() []Prompt {
	var out []Prompt
	for _, t := range DefaultPromptTemplates() {
		if t.Language != "vi" {
			continue
		}
		out = append(out, Prompt{
			ID: SystemPromptID(t.Role), Role: t.Role, Name: SystemPromptName,
			TemplateText: t.TemplateText, IsSystem: true,
		})
	}
	return out
}
