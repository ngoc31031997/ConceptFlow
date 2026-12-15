package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"authoring/internal/domain"
)

// ErrPolishNeedsLines is returned when the whole script is read through while a beat has no dialogue.
var ErrPolishNeedsLines = errors.New("mọi beat cần có lời thoại trước khi đọc lại cả bài")

// MaxPolishPromptRunes caps the prompt of a read-through at the default
// HIVE_MAX_INPUT_CHARS. The whole script goes to the
// model in one call and is never cut short, so a script whose prompt is longer
// is refused with the reason instead.
const MaxPolishPromptRunes = 120000

// polishTemperature keeps the editor close to the wording it is given.
const polishTemperature = 0.4

// ScriptPolishPreview is what a read-through proposes, as the preview shows
// it; nothing of it is stored until the Creator applies a chosen part.
type ScriptPolishPreview struct {
	Changes []domain.PolishChange `json:"changes"`
}

// ScriptPolishSkip is a chosen change that was not applied, with why.
type ScriptPolishSkip struct {
	LineID string `json:"line_id"`
	Reason string `json:"reason"`
}

// ScriptPolishResult is what applying a read-through did.
type ScriptPolishResult struct {
	Applied int                `json:"applied"`
	Skipped []ScriptPolishSkip `json:"skipped"`
	State   ScriptState        `json:"state"`
}

// polishPath is the request path a read-through run of the project replays.
func polishPath(projectID string) string {
	return "/v1/projects/" + projectID + "/script/polish"
}

// Polish has the AI read the whole script in one call and propose changes to
// single lines, each with a reason. Every proposed change comes back, the ones
// the checks refuse marked dropped with the reason (domain.CheckPolishChanges).
// Nothing is stored: the run stops at its preview, and the Creator applies the
// changes chosen with ApplyPolish. Every beat must have dialogue.
func (uc *ScriptDeskUseCase) Polish(ctx context.Context, projectID, note string) (ScriptPolishPreview, error) {
	if err := uc.requireAI(ctx); err != nil {
		return ScriptPolishPreview{}, err
	}
	if err := checkAuthoringUnlocked(ctx, uc.locks, projectID); err != nil {
		return ScriptPolishPreview{}, err
	}
	sc, err := uc.context(ctx, projectID)
	if err != nil {
		return ScriptPolishPreview{}, err
	}
	var missing []string
	for i, b := range sc.beats {
		if len(sc.scripts[b.unit.Key].Lines) == 0 {
			missing = append(missing, fmt.Sprintf("B%d (%s)", i+1, b.unit.Key))
		}
	}
	if len(missing) > 0 {
		return ScriptPolishPreview{}, fmt.Errorf("%w: %w; beat chưa có lời thoại: %s", domain.ErrInvalidStatus, ErrPolishNeedsLines, strings.Join(missing, ", "))
	}
	system, err := uc.polishPrompt(ctx, projectID, sc, note)
	if err != nil {
		return ScriptPolishPreview{}, err
	}
	beats := polishBeats(sc.beats, sc.scripts)
	var preview ScriptPolishPreview
	err = askUntilUsable(ctx, "script polish", projectID, domain.ErrScriptReplyUnusable, func() error {
		reply, err := uc.polishChat(ctx, projectID, sc.model, system)
		if err != nil {
			return err
		}
		drafts, err := domain.ParsePolishReply(reply)
		if err != nil {
			logUnusableReply("script polish", projectID, reply, err)
			return err
		}
		preview.Changes = domain.CheckPolishChanges(drafts, beats)
		return nil
	})
	if err != nil {
		return ScriptPolishPreview{}, err
	}
	if err := stopForPreview(ctx, preview); err != nil {
		return ScriptPolishPreview{}, err
	}
	if UsingExternalAI(ctx) {
		// A pasted reply applied through the generic run apply would store
		// nothing; the chosen changes are applied through ApplyPolish.
		return ScriptPolishPreview{}, fmt.Errorf("%w: áp dụng các thay đổi đã chọn bằng nút Áp dụng của Đọc lại cả bài", domain.ErrInvalidStatus)
	}
	return preview, nil
}

// polishPrompt renders the read-through prompt and refuses one too long to send whole.
func (uc *ScriptDeskUseCase) polishPrompt(ctx context.Context, projectID string, sc scriptContext, note string) (string, error) {
	prompt, err := uc.prompts.GetActive(ctx, domain.RoleScriptPolish)
	if err != nil {
		return "", fmt.Errorf("load script polish prompt: %w", err)
	}
	story, err := storySummaryText(sc.storyData)
	if err != nil {
		return "", err
	}
	review, err := loadScriptReview(ctx, uc.units, projectID)
	if err != nil {
		return "", err
	}
	system := domain.RenderPromptTemplate(prompt.TemplateText, map[string]string{
		"topic":            sc.topic,
		"brief_language":   briefLanguageName(sc.language),
		"target":           sc.targetLabel,
		"brief":            sc.brief,
		"story":            story,
		"outline":          beatsText(sc.beats, "", false),
		"script":           polishScriptText(sc.beats, sc.scripts),
		"machine_findings": findingsText(polishMachineFindings(sc.beats, sc.scripts, review)),
		"open_findings":    findingsText(openAIFindings(review)),
		"redo_note":        noteText(note),
	})
	if n := len([]rune(system)); n > uc.polishPromptLimit {
		return "", fmt.Errorf("%w: bài quá dài để AI đọc một lượt (prompt %d ký tự, tối đa %d); rút gọn lời thoại hoặc sửa từng beat", domain.ErrInvalidUnitEdit, n, uc.polishPromptLimit)
	}
	return system, nil
}

// polishChat sends the read-through prompt and records the usage under its role.
func (uc *ScriptDeskUseCase) polishChat(ctx context.Context, projectID, model, system string) (string, error) {
	result, err := uc.provider.Chat(ctx, ChatRequest{
		System: system, User: userTurnNudge, MaxTokens: uc.maxOutputTokens, Temperature: polishTemperature,
		Model: model, OnProgress: ProgressFrom(ctx),
		ProjectID:  projectID,
		Role:       string(domain.RoleScriptPolish),
		Step:       domain.UnitKindScriptBeat,
		ExpectJSON: true,
	})
	if err != nil {
		return "", err
	}
	return string(result.JSON), nil
}

// polishBeats is the script in beat order as the read-through checks read it.
func polishBeats(beats []storedBeat, scripts map[string]storedScript) []domain.PolishBeat {
	out := make([]domain.PolishBeat, 0, len(beats))
	for _, b := range beats {
		s := scripts[b.unit.Key]
		out = append(out, domain.PolishBeat{Key: b.unit.Key, Lines: s.Lines, HandEdited: s.unit.HasCreatorField(scriptCreatorField)})
	}
	return out
}

// polishScriptText shows the whole script to the editor, beat by beat: each
// line with its id, the mark «CỦA CREATOR» on a line the Creator wrote, its
// fact codes and the wording the voice reads when the line has its own.
func polishScriptText(beats []storedBeat, scripts map[string]storedScript) string {
	var sb strings.Builder
	for i, b := range beats {
		s := scripts[b.unit.Key]
		creator := s.CreatorLines(s.unit.HasCreatorField(scriptCreatorField))
		fmt.Fprintf(&sb, "%s (B%d) · %s · %s · mục tiêu: %s\n", b.unit.Key, i+1, b.Fn, b.Title, b.Goal)
		for _, l := range s.Lines {
			mark, facts, spoken := "", "", ""
			if creator[l.ID] {
				mark = " «CỦA CREATOR»"
			}
			if len(l.Facts) > 0 {
				facts = " [" + strings.Join(l.Facts, ", ") + "]"
			}
			if sp := strings.TrimSpace(l.Spoken); sp != "" {
				spoken = " (đọc: " + sp + ")"
			}
			fmt.Fprintf(&sb, "  %s%s: %s%s%s\n", l.ID, mark, l.Text, facts, spoken)
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// loadScriptReview reads the review of the lock step; an empty review when there is none yet.
func loadScriptReview(ctx context.Context, units StepUnitStorePort, projectID string) (domain.ScriptReview, error) {
	u, err := units.GetUnit(ctx, projectID, domain.UnitKindScriptReview, domain.ScriptReviewUnitKey)
	if errors.Is(err, domain.ErrUnitNotFound) {
		return domain.ScriptReview{}.Normalized(), nil
	}
	if err != nil {
		return domain.ScriptReview{}, err
	}
	var r domain.ScriptReview
	if err := json.Unmarshal(u.Content, &r); err != nil {
		return domain.ScriptReview{}, fmt.Errorf("read stored script review: %w", err)
	}
	return r.Normalized(), nil
}

// polishMachineFindings are the open machine findings a change of one line can
// deal with: those about a line, leaving out the ones fixed at the research
// step and the ones the Creator accepted.
func polishMachineFindings(beats []storedBeat, scripts map[string]storedScript, review domain.ScriptReview) []domain.ReviewFinding {
	in := domain.ReviewInput{ResearchSkipped: true}
	for i, b := range beats {
		in.Beats = append(in.Beats, domain.ReviewBeat{Key: b.unit.Key, Number: i + 1, Lines: scripts[b.unit.Key].Lines})
	}
	var out []domain.ReviewFinding
	for _, f := range domain.MachineFindings(in) {
		if f.Line != "" && !f.Research && review.StateOf(f) == domain.FindingOpen {
			out = append(out, f)
		}
	}
	return out
}

// openAIFindings are the AI findings of the last review still open.
func openAIFindings(review domain.ScriptReview) []domain.ReviewFinding {
	var out []domain.ReviewFinding
	for _, f := range review.Findings {
		if review.StateOf(f) == domain.FindingOpen {
			out = append(out, f)
		}
	}
	return out
}

// findingsText lists findings as "id [group] title — detail (câu line)", or "(không có)".
func findingsText(findings []domain.ReviewFinding) string {
	if len(findings) == 0 {
		return "(không có)"
	}
	rows := make([]string, 0, len(findings))
	for _, f := range findings {
		row := fmt.Sprintf("%s [%s] %s — %s", f.ID, f.Group, f.Title, f.Detail)
		if f.Line != "" {
			row += " (câu " + f.Line + ")"
		}
		rows = append(rows, row)
	}
	return strings.Join(rows, "\n")
}

// ApplyPolish applies the changes of a read-through run the Creator chose by
// line id. The run must be a ready read-through run of the project
// (domain.ErrInvalidStatus otherwise); lineIDs must name changes of its
// preview the checks did not drop (domain.ErrInvalidUnitEdit otherwise). A
// chosen line whose wording changed since the AI read it, or that the checks
// now refuse (it became the Creator's, say), is skipped with the reason. Each
// changed beat is stored like a hand edit, back to review, so its handoff note
// turns stale and the voice files of its changed lines no longer count; unlike
// a hand edit the lines are not marked the Creator's, since the AI wrote them.
// The run is then marked applied.
func (uc *ScriptDeskUseCase) ApplyPolish(ctx context.Context, projectID, runID string, lineIDs []string) (ScriptPolishResult, error) {
	if uc.polishRuns == nil {
		return ScriptPolishResult{}, errors.New("script polish runs are not wired")
	}
	if err := checkAuthoringUnlocked(ctx, uc.locks, projectID); err != nil {
		return ScriptPolishResult{}, err
	}
	run, preview, err := uc.readyPolishRun(ctx, projectID, runID)
	if err != nil {
		return ScriptPolishResult{}, err
	}
	chosen, err := chosenChanges(preview, lineIDs)
	if err != nil {
		return ScriptPolishResult{}, err
	}
	beats, _, err := uc.beats.beats(ctx, projectID)
	if err != nil {
		return ScriptPolishResult{}, err
	}
	scripts, err := uc.scripts(ctx, projectID)
	if err != nil {
		return ScriptPolishResult{}, err
	}
	facts, err := loadKeptFacts(ctx, uc.units, projectID)
	if err != nil {
		return ScriptPolishResult{}, err
	}

	result := ScriptPolishResult{Skipped: []ScriptPolishSkip{}}
	current := map[string]string{}
	for _, s := range scripts {
		for _, l := range s.Lines {
			current[l.ID] = l.Text
		}
	}
	var drafts []domain.PolishChangeDraft
	for _, c := range chosen {
		text, ok := current[c.LineID]
		switch {
		case !ok:
			result.Skipped = append(result.Skipped, ScriptPolishSkip{LineID: c.LineID, Reason: "câu không còn trong bài"})
		case text != c.Before:
			result.Skipped = append(result.Skipped, ScriptPolishSkip{LineID: c.LineID, Reason: "câu đã đổi từ lúc AI đọc"})
		default:
			drafts = append(drafts, domain.PolishChangeDraft{LineID: c.LineID, Text: c.After, Spoken: c.Spoken, Why: c.Why})
		}
	}
	changed := map[string]domain.ScriptBeat{}
	var order []string
	for _, c := range domain.CheckPolishChanges(drafts, polishBeats(beats, scripts)) {
		if c.Dropped {
			result.Skipped = append(result.Skipped, ScriptPolishSkip{LineID: c.LineID, Reason: c.DropReason})
			continue
		}
		script, seen := changed[c.Beat]
		if !seen {
			script = scripts[c.Beat].ScriptBeat
			script.Lines = append([]domain.ScriptLine(nil), script.Lines...)
			order = append(order, c.Beat)
		}
		if changed[c.Beat], err = applyPolishChange(script, c); err != nil {
			return ScriptPolishResult{}, err
		}
		result.Applied++
	}
	for _, key := range order {
		if err := changed[key].Validate(factKnownTo(facts)); err != nil {
			return ScriptPolishResult{}, fmt.Errorf("%w: beat %s: %v", domain.ErrInvalidUnitEdit, key, err)
		}
	}
	for _, key := range order {
		unit := scripts[key].unit
		unit.Status = domain.UnitPending
		if _, err := uc.saveScript(ctx, projectID, key, changed[key], unit); err != nil {
			return ScriptPolishResult{}, fmt.Errorf("save beat %s: %w", key, err)
		}
	}
	run.Status, run.Error = AIRunApplied, ""
	if err := uc.polishRuns.SaveAIRun(ctx, run); err != nil {
		return ScriptPolishResult{}, fmt.Errorf("mark polish run applied: %w", err)
	}
	if result.State, err = uc.State(ctx, projectID); err != nil {
		return ScriptPolishResult{}, err
	}
	return result, nil
}

// readyPolishRun returns the run with its preview when it is a ready
// read-through run of the project.
func (uc *ScriptDeskUseCase) readyPolishRun(ctx context.Context, projectID, runID string) (AIRun, ScriptPolishPreview, error) {
	run, err := uc.polishRuns.AIRun(ctx, projectID, strings.TrimSpace(runID))
	if errors.Is(err, ErrUnknownAIRun) {
		return AIRun{}, ScriptPolishPreview{}, fmt.Errorf("%w: %w", domain.ErrInvalidStatus, ErrUnknownAIRun)
	}
	if err != nil {
		return AIRun{}, ScriptPolishPreview{}, err
	}
	if run.Path != polishPath(projectID) {
		return AIRun{}, ScriptPolishPreview{}, fmt.Errorf("%w: lượt chạy này không phải lượt đọc lại cả bài", domain.ErrInvalidStatus)
	}
	if run.Status != AIRunReady {
		return AIRun{}, ScriptPolishPreview{}, fmt.Errorf("%w: chỉ áp dụng được lượt đã đọc xong (lượt đang %s)", domain.ErrInvalidStatus, run.Status)
	}
	var preview ScriptPolishPreview
	if err := json.Unmarshal(run.Preview, &preview); err != nil {
		return AIRun{}, ScriptPolishPreview{}, fmt.Errorf("read polish preview: %w", err)
	}
	return run, preview, nil
}

// chosenChanges returns the changes of preview named by lineIDs, in the order
// of the preview. Every id must name a change the checks did not drop.
func chosenChanges(preview ScriptPolishPreview, lineIDs []string) ([]domain.PolishChange, error) {
	if len(lineIDs) == 0 {
		return nil, fmt.Errorf("%w: chưa chọn thay đổi nào", domain.ErrInvalidUnitEdit)
	}
	offered := map[string]bool{}
	for _, c := range preview.Changes {
		if !c.Dropped {
			offered[c.LineID] = true
		}
	}
	want := map[string]bool{}
	for _, id := range lineIDs {
		id = strings.TrimSpace(id)
		if !offered[id] {
			return nil, fmt.Errorf("%w: câu %s không có trong các thay đổi AI đề xuất", domain.ErrInvalidUnitEdit, id)
		}
		want[id] = true
	}
	var out []domain.PolishChange
	for _, c := range preview.Changes {
		if !c.Dropped && want[c.LineID] {
			out = append(out, c)
			delete(want, c.LineID)
		}
	}
	return out, nil
}

// applyPolishChange edits or removes one line of script; its fact codes and
// its Creator mark stay as they are.
func applyPolishChange(script domain.ScriptBeat, c domain.PolishChange) (domain.ScriptBeat, error) {
	at := lineIndex(script.Lines, c.LineID)
	if at < 0 {
		return script, fmt.Errorf("apply polish change: line %s is not in beat %s", c.LineID, c.Beat)
	}
	if c.Action == domain.PolishActionRemove {
		script.Lines = append(script.Lines[:at:at], script.Lines[at+1:]...)
		return script, nil
	}
	script.Lines[at].Text = c.After
	if c.Spoken != "" {
		script.Lines[at].Spoken = c.Spoken
	}
	return script, nil
}
