package application

import (
	"encoding/json"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// The variables of the final_qc_content prompt. Every variable is filled, an
// empty one with "(không có)". All of them come from the pinned locked script
// and the Creator's note, the same inputs domain.FinalQCContentInputHash
// covers; the AI gets text only, no picture, video or sound.

// finalQCFact is one kept fact of the locked script's facts part with the
// source fields the content review compares claims against.
type finalQCFact struct {
	ID          string `json:"ID"`
	Type        string `json:"type"`
	Claim       string `json:"claim_vi"`
	SourceTitle string `json:"source_title"`
	Publisher   string `json:"publisher"`
	Year        string `json:"year"`
	Quote       string `json:"quote"`
	Confidence  string `json:"confidence"`
	Note        string `json:"note"`
}

// finalQCContentInput is what the content review reads of a locked script:
// the parts every variable is written from and the ids a reply may name.
type finalQCContentInput struct {
	script  domain.ConceptInput
	facts   []finalQCFact
	lineIDs map[string]bool
	factIDs map[string]bool
}

// newFinalQCContentInput reads the locked script v. A part that is missing or
// cannot be read is an error: authoring-service freezes every part.
func newFinalQCContentInput(v domain.ScriptVersion) (finalQCContentInput, error) {
	script, err := domain.NewConceptInput(v, nil)
	if err != nil {
		return finalQCContentInput{}, err
	}
	in := finalQCContentInput{script: script, lineIDs: map[string]bool{}, factIDs: map[string]bool{}}
	for _, p := range v.Parts {
		if p.Key != "facts" {
			continue
		}
		if err := json.Unmarshal(p.Content, &in.facts); err != nil {
			return finalQCContentInput{}, fmt.Errorf("đọc phần \"facts\" của kịch bản chốt: %w", err)
		}
	}
	for _, f := range in.facts {
		in.factIDs[f.ID] = true
	}
	for _, k := range script.BeatKeys() {
		for _, l := range script.Lines[k] {
			in.lineIDs[l.ID] = true
		}
	}
	return in, nil
}

// question is the central question the video promises to answer.
func (in finalQCContentInput) question() string {
	return strings.TrimSpace(in.script.Story["question"].Text)
}

// vars fills every variable of the prompt with the Creator's note.
func (in finalQCContentInput) vars(note string) map[string]string {
	return map[string]string{
		"question":            orNone(in.question()),
		"payoff":              orNone(strings.TrimSpace(in.script.Story["payoff"].Text)),
		"learning_objectives": orNone(bulletList(in.script.Brief.LearningObjectives)),
		"avoid":               orNone(bulletList(in.script.Brief.Avoid)),
		"facts":               in.factsText(),
		"narration":           orNone(in.narrationText()),
		"note":                orNone(strings.TrimSpace(note)),
	}
}

// bulletList writes one "- item" line per non-empty item.
func bulletList(items []string) string {
	var lines []string
	for _, it := range items {
		if it = strings.TrimSpace(it); it != "" {
			lines = append(lines, "- "+it)
		}
	}
	return strings.Join(lines, "\n")
}

// factsText writes one head line per kept fact: id, type and confidence,
// claim; then its source, quote and note on indented lines when it has them.
// A video that skipped research says so.
func (in finalQCContentInput) factsText() string {
	if len(in.facts) == 0 {
		return "(Video bỏ qua bước Nghiên cứu: không có dữ kiện.)"
	}
	var lines []string
	for _, f := range in.facts {
		label := factTypeLabels[f.Type]
		if label == "" {
			label = f.Type
		}
		if c := strings.TrimSpace(f.Confidence); c != "" {
			label += " · " + c
		}
		lines = append(lines, fmt.Sprintf("%s [%s] %s", f.ID, label, f.Claim))
		var source []string
		for _, s := range []string{f.SourceTitle, f.Publisher, f.Year} {
			if s = strings.TrimSpace(s); s != "" {
				source = append(source, s)
			}
		}
		if len(source) > 0 {
			lines = append(lines, "  nguồn: "+strings.Join(source, " · "))
		}
		if q := strings.TrimSpace(f.Quote); q != "" {
			lines = append(lines, "  trích: «"+q+"»")
		}
		if n := strings.TrimSpace(f.Note); n != "" {
			lines = append(lines, "  (ghi chú: "+n+")")
		}
	}
	return strings.Join(lines, "\n")
}

// narrationText writes the narration in play order: a "— key —" heading per
// beat, then one line per sentence with its id, the fact ids the script tied
// to it ("[]" for none) and its text.
func (in finalQCContentInput) narrationText() string {
	var lines []string
	for _, k := range in.script.BeatKeys() {
		lines = append(lines, "— "+k+" —")
		for _, l := range in.script.Lines[k] {
			lines = append(lines, fmt.Sprintf("%s [%s] %s", l.ID, strings.Join(l.Facts, ", "), l.Text))
		}
	}
	return strings.Join(lines, "\n")
}
