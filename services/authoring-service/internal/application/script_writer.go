package application

import (
	"context"
	"fmt"
	"strings"

	"authoring/internal/domain"
)

// scriptContext is what every AI call of the script step reads.
type scriptContext struct {
	beatContext
	beats   []storedBeat
	scripts map[string]storedScript
}

// scriptModelStep is the key of the model the Creator chose for this step: the
// script step keeps the "story" slot the earlier script step used.
const scriptModelStep = "story"

// context gathers the inputs of an AI call and refuses when the step is not
// open yet: every beat must be approved.
func (uc *ScriptDeskUseCase) context(ctx context.Context, projectID string) (scriptContext, error) {
	var sc scriptContext
	var err error
	if sc.beats, _, err = uc.beats.beats(ctx, projectID); err != nil {
		return sc, err
	}
	if !beatsApproved(sc.beats) {
		return sc, fmt.Errorf("%w: %w", domain.ErrInvalidStatus, ErrScriptNeedsBeats)
	}
	if sc.beatContext, err = uc.beats.context(ctx, projectID); err != nil {
		return sc, err
	}
	models, err := uc.units.GetAuthoringModels(ctx, projectID)
	if err != nil {
		return sc, fmt.Errorf("load authoring models: %w", err)
	}
	sc.model = models.ModelFor(scriptModelStep)
	if sc.scripts, err = uc.scripts(ctx, projectID); err != nil {
		return sc, err
	}
	return sc, nil
}

// requireAI fails unless a language model is configured.
func (uc *ScriptDeskUseCase) requireAI(ctx context.Context) error {
	return requireProvider(ctx, uc.provider)
}

// chat sends one system prompt and records the usage.
func (uc *ScriptDeskUseCase) chat(ctx context.Context, projectID, model, system string) (string, error) {
	result, err := uc.provider.Chat(ctx, ChatRequest{
		System: system, User: userTurnNudge, MaxTokens: uc.maxOutputTokens, Temperature: 0.7,
		Model: model, OnProgress: ProgressFrom(ctx),
		ProjectID:  projectID,
		Role:       string(domain.RoleScriptWriter),
		Step:       domain.UnitKindScriptBeat,
		ExpectJSON: true,
	})
	if err != nil {
		return "", err
	}
	return string(result.JSON), nil
}

// beatHeader describes one beat to the model: its place, function, length,
// goal, content and how it joins the next one.
func beatHeader(b storedBeat, number int) string {
	next := b.Next
	if next == "" {
		next = "(beat cuối của video)"
	}
	return fmt.Sprintf("%s (B%d) · %s · %s · %d giây (lời dẫn cần khoảng %d từ)\nmục tiêu: %s\ný chính (dàn ý, không phải lời dẫn): %s\nnối sang beat sau: %s",
		b.unit.Key, number, b.Fn, b.Title, b.Dur, beatWords(b.Dur), b.Goal, b.Content, next)
}

// beatText describes one beat to the model with the claims of its facts, for a
// prompt that is given the whole fact table.
func beatText(b storedBeat, number int, facts []storyFact) string {
	claims := map[string]string{}
	for _, f := range facts {
		claims[f.ID] = f.ClaimVI
	}
	used := make([]string, 0, len(b.Facts))
	for _, id := range b.Facts {
		used = append(used, id+": "+claims[id])
	}
	if len(used) == 0 {
		used = []string{"(không có)"}
	}
	return beatHeader(b, number) + "\ndữ kiện của beat:\n- " + strings.Join(used, "\n- ")
}

// writerBeatText describes the beat being written to the script writer: the
// beat with the question it leaves the viewer with. Its facts are not listed
// here because the prompt's fact block holds exactly them.
func writerBeatText(b storedBeat, number int) string {
	text := beatHeader(b, number)
	if b.ViewerQuestion != "" {
		text += "\ncâu hỏi người xem: " + b.ViewerQuestion
	}
	return text
}

// beatFacts returns the kept facts the beat cites, in the order it cites them.
func beatFacts(b storedBeat, facts []storyFact) []storyFact {
	byID := make(map[string]storyFact, len(facts))
	for _, f := range facts {
		byID[f.ID] = f
	}
	out := make([]storyFact, 0, len(b.Facts))
	for _, id := range b.Facts {
		if f, ok := byID[id]; ok {
			out = append(out, f)
		}
	}
	return out
}

// beatFactsText is the fact block of a script call: only the facts of the beat
// being written, with their use in the story.
func beatFactsText(b storedBeat, facts []storyFact) string {
	own := beatFacts(b, facts)
	if len(own) == 0 {
		return "(beat này không dùng dữ kiện nào)"
	}
	return factsText(own)
}

// storySummaryText is the story as a script call reads it: the central
// question, the core answer, the angle, the through-line and the promise, each
// on its own line when set. The arc is left out, since the beat outline already
// carries where the story goes, and so are the fact codes of the answer: a
// script call cites only the facts of its own beat.
func storySummaryText(s domain.StoryStructure) (string, error) {
	n := s.Normalized()
	answer, _, err := domain.ParseRefLine(n.CoreAnswer, nil)
	if err != nil {
		return "", fmt.Errorf("read core answer: %w", err)
	}
	lines := make([]string, 0, 5)
	for _, l := range []struct{ label, text string }{
		{domain.StoryFieldLabel(domain.StoryFieldCentralQuestion), n.CentralQuestion},
		{domain.StoryFieldLabel(domain.StoryFieldCoreAnswer), answer},
		{"Góc kể", n.Angle}, {"Đường dây", n.ThroughLine}, {"Lời hứa", n.Promise},
	} {
		if l.text != "" {
			lines = append(lines, l.label+": "+l.text)
		}
	}
	if len(lines) == 0 {
		return "(chưa có câu chuyện)", nil
	}
	return strings.Join(lines, "\n"), nil
}

// beatWords is how many spoken words fit a beat of dur seconds, at about 2.3 words a second.
func beatWords(dur int) int {
	return dur * 23 / 10
}

// neighbourText shows the dialogue of the beat next to the one being written.
func neighbourText(sc scriptContext, at int) string {
	if at < 0 || at >= len(sc.beats) {
		return "(không có beat ở phía này)"
	}
	s, ok := sc.scripts[sc.beats[at].unit.Key]
	if !ok || len(s.Lines) == 0 {
		return "(beat này chưa có lời thoại)"
	}
	return linesText(s.Lines)
}

// writerValues are the values of the script prompt for one task about the
// beat at index at. The context is kept to what that beat needs: its own
// facts, a summary of the story, the outline of every beat without their fact
// codes, and the dialogue of the two beats beside it.
func writerValues(sc scriptContext, at int, task, note string) (map[string]string, error) {
	story, err := storySummaryText(sc.storyData)
	if err != nil {
		return nil, err
	}
	b := sc.beats[at]
	current := "(chưa có)"
	if s, ok := sc.scripts[b.unit.Key]; ok {
		current = linesText(s.Lines)
	}
	return map[string]string{
		"topic":          sc.topic,
		"brief_language": briefLanguageName(sc.language),
		"target":         sc.targetLabel,
		"brief":          sc.brief,
		"story":          story,
		"facts":          beatFactsText(b, sc.facts),
		"outline":        beatsText(sc.beats, "", false),
		"beat":           writerBeatText(b, at+1),
		"previous":       neighbourText(sc, at-1),
		"following":      neighbourText(sc, at+1),
		"current_lines":  current,
		"redo_note":      noteText(note),
		"task":           task,
	}, nil
}

// run renders the script prompt for one task about the beat at index at and returns the model's reply.
func (uc *ScriptDeskUseCase) run(ctx context.Context, projectID string, sc scriptContext, at int, task, note string) (string, error) {
	prompt, err := uc.prompts.GetActive(ctx, domain.RoleScriptWriter)
	if err != nil {
		return "", fmt.Errorf("load script writer prompt: %w", err)
	}
	values, err := writerValues(sc, at, task, note)
	if err != nil {
		return "", err
	}
	system := domain.RenderPromptTemplate(prompt.TemplateText, values)
	return uc.chat(ctx, projectID, sc.model, system)
}

// writeLines turns the lines the AI wrote into stored lines numbered from next.
func writeLines(beatKey string, drafts []domain.ScriptLineDraft, next int) domain.ScriptBeat {
	out := domain.ScriptBeat{Lines: make([]domain.ScriptLine, 0, len(drafts)), NextSeq: next}
	for _, d := range drafts {
		out.Lines = append(out.Lines, domain.ScriptLine{ID: domain.ScriptLineID(beatKey, out.NextSeq), Text: d.Text, Spoken: d.Spoken, Facts: d.Facts})
		out.NextSeq++
	}
	return out
}

// writeBeat has the AI write the dialogue of the beat at index at and stores
// it as a pending unit. old is the stored dialogue being replaced, if any: its
// line numbers are not reused.
func (uc *ScriptDeskUseCase) writeBeat(ctx context.Context, projectID string, sc scriptContext, at int, task, note string, old *storedScript) (domain.ReviewUnit, error) {
	reply, err := uc.run(ctx, projectID, sc, at, task, note)
	if err != nil {
		return domain.ReviewUnit{}, err
	}
	drafts, err := domain.ParseScriptReply(reply, factKnownTo(sc.facts))
	if err != nil {
		return domain.ReviewUnit{}, err
	}
	key := sc.beats[at].unit.Key
	next := 1
	unit := domain.ReviewUnit{Status: domain.UnitPending, CreatorFields: []string{}}
	if old != nil {
		next, unit.RedoCount = old.NextSeq, old.unit.RedoCount+1
	}
	script := writeLines(key, drafts, next)
	if err := script.Validate(factKnownTo(sc.facts)); err != nil {
		return domain.ReviewUnit{}, fmt.Errorf("%w: %v", domain.ErrScriptReplyUnusable, err)
	}
	if err := stopForPreview(ctx, script); err != nil {
		return domain.ReviewUnit{}, err
	}
	sha, err := uc.units.UnitSHA(ctx, projectID, domain.UnitKindBeat, key)
	if err != nil {
		return domain.ReviewUnit{}, err
	}
	unit.InputRef, unit.InputSHA = domain.UnitKindBeat+":"+key, sha
	return uc.saveScript(ctx, projectID, key, script, unit)
}

// Generate has the AI write the dialogue of the beats that have none, one beat
// after another, each reading the beats around it. With beatKey set it writes
// only that beat, which must have no dialogue yet. A beat whose reply cannot
// be read stores nothing and stops the run; beats already written stay.
func (uc *ScriptDeskUseCase) Generate(ctx context.Context, projectID, beatKey, note string) error {
	if err := uc.requireAI(ctx); err != nil {
		return err
	}
	if err := checkAuthoringUnlocked(ctx, uc.locks, projectID); err != nil {
		return err
	}
	sc, err := uc.context(ctx, projectID)
	if err != nil {
		return err
	}
	var todo []int
	for i, b := range sc.beats {
		has := len(sc.scripts[b.unit.Key].Lines) > 0
		switch {
		case beatKey == "" && !has:
			todo = append(todo, i)
		case beatKey == b.unit.Key && has:
			return ErrScriptBeatHasLines
		case beatKey == b.unit.Key:
			todo = append(todo, i)
		}
	}
	if beatKey != "" && len(todo) == 0 {
		return domain.ErrUnitNotFound
	}
	for _, at := range todo {
		unit, err := uc.writeBeat(ctx, projectID, sc, at, domain.ScriptTaskWrite(), note, nil)
		if err != nil {
			return fmt.Errorf("beat %s: %w", sc.beats[at].unit.Key, err)
		}
		s, err := readScriptBeat(unit)
		if err != nil {
			return fmt.Errorf("beat %s: %w", sc.beats[at].unit.Key, err)
		}
		sc.scripts[unit.Key] = storedScript{unit: unit, ScriptBeat: s}
	}
	return nil
}

// Suggest asks the AI for one replacement sentence for a flagged line (kind
// "line") or for the first line of a beat that joins badly with the beat
// before it (kind "join"). It stores nothing: the Creator applies the text
// with an ordinary edit of the line.
func (uc *ScriptDeskUseCase) Suggest(ctx context.Context, projectID, kind, lineID string) (string, error) {
	if err := uc.requireAI(ctx); err != nil {
		return "", err
	}
	beatKey, ok := domain.ScriptLineBeat(lineID)
	if !ok {
		return "", fmt.Errorf("%w: %q không phải mã câu", domain.ErrInvalidUnitEdit, lineID)
	}
	sc, err := uc.context(ctx, projectID)
	if err != nil {
		return "", err
	}
	at := beatIndex(sc.beats, beatKey)
	script, has := sc.scripts[beatKey]
	if at < 0 || !has {
		return "", domain.ErrUnitNotFound
	}
	li := lineIndex(script.Lines, lineID)
	if li < 0 {
		return "", domain.ErrUnitNotFound
	}
	var task string
	switch kind {
	case "line":
		flag := domain.FlagLine(script.Lines[li].SpokenText())
		if flag == nil {
			return "", ErrScriptLineNotFlagged
		}
		task = domain.ScriptTaskLine(lineID, flag.Kind+": "+flag.Msg)
	case "join":
		if li != 0 || at == 0 {
			return "", fmt.Errorf("%w: chỉ câu đầu của beat sau mới có chỗ nối", domain.ErrInvalidUnitEdit)
		}
		prev := sc.scripts[sc.beats[at-1].unit.Key]
		if len(prev.Lines) == 0 {
			return "", ErrScriptLineNotFlagged
		}
		j := domain.FlagJoin(prev.Lines[len(prev.Lines)-1].SpokenText(), script.Lines[0].SpokenText())
		if j == nil {
			return "", ErrScriptLineNotFlagged
		}
		task = domain.ScriptTaskJoin(lineID, j.Msg)
	default:
		return "", fmt.Errorf("%w: kind phải là line hoặc join", domain.ErrInvalidUnitEdit)
	}
	reply, err := uc.run(ctx, projectID, sc, at, task, "")
	if err != nil {
		return "", err
	}
	text, err := domain.ParseLineSuggestion(reply)
	if err != nil {
		return "", err
	}
	if err := stopForPreview(ctx, map[string]string{"text": text}); err != nil {
		return "", err
	}
	return text, nil
}

// Speak sends the lines to be read in the project's voice. A line that
// already has a file for its current wording and voice is left alone, so a
// repeat request costs nothing; the others wait for the voice service and
// show up as ready in State once it answers.
func (uc *ScriptDeskUseCase) Speak(ctx context.Context, projectID string, lineIDs []string) error {
	if uc.voices == nil || uc.dispatcher == nil {
		return ErrVoiceNotConfigured
	}
	if len(lineIDs) == 0 {
		return fmt.Errorf("%w: chưa nêu câu nào để đọc", domain.ErrInvalidUnitEdit)
	}
	scripts, err := uc.scripts(ctx, projectID)
	if err != nil {
		return err
	}
	text := map[string]string{}
	for _, s := range scripts {
		for _, l := range s.Lines {
			text[l.ID] = l.SpokenText()
		}
	}
	voiceID, lang, err := uc.voiceOf(ctx, projectID)
	if err != nil {
		return err
	}
	rows, err := uc.voices.ListVoiceLines(ctx, projectID)
	if err != nil {
		return err
	}
	byLine := map[string]domain.VoiceLine{}
	for _, r := range rows {
		byLine[r.LineID] = r
	}
	var asked []string
	for _, id := range lineIDs {
		t, ok := text[id]
		if !ok {
			return fmt.Errorf("%w: không có câu %s", domain.ErrInvalidUnitEdit, id)
		}
		if row, ok := byLine[id]; ok && audioIsCurrent(row, t, voiceID) {
			if row.Status == domain.VoiceLineReady {
				continue
			}
			if row.Status == domain.VoiceLineRunning && uc.now().Sub(row.RequestedAt) < voiceRetryAfter {
				continue
			}
		}
		line := domain.VoiceLine{
			ProjectID: projectID, LineID: id, Text: strings.TrimSpace(t), TextSHA: domain.LineTextSHA(t),
			VoiceID: voiceID, Language: string(lang), Status: domain.VoiceLinePending,
		}
		if err := uc.voices.RequestVoiceLine(ctx, line); err != nil {
			return err
		}
		asked = append(asked, id)
	}
	if len(asked) == 0 {
		return nil
	}
	if err := uc.dispatcher.DispatchDraftVoice(ctx, projectID); err != nil {
		if markErr := uc.voices.FailVoiceLines(ctx, projectID, asked, "không gửi được lệnh đọc giọng: "+err.Error()); markErr != nil {
			return fmt.Errorf("gửi lệnh đọc giọng: %w (và không ghi được lỗi vào các câu: %v)", err, markErr)
		}
		return fmt.Errorf("gửi lệnh đọc giọng: %w", err)
	}
	return nil
}
