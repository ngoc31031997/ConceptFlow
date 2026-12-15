package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Limits of one read-through of the whole script.
const (
	// MaxPolishChanges is the most line changes one reply may propose.
	MaxPolishChanges = 40
	// MaxPolishWhyRunes is the longest the reason of one change may be.
	MaxPolishWhyRunes = 300
)

// What a proposed change does to its line.
const (
	PolishActionEdit   = "edit"
	PolishActionRemove = "remove"
)

// Reasons a proposed change is dropped; the Creator reads them in the preview.
const (
	PolishDropUnknownLine = "AI nhắc tới câu không có"
	PolishDropCreatorLine = "câu của Creator, không đổi"
	PolishDropDuplicate   = "câu này đã có một thay đổi ở trên"
	PolishDropUnchanged   = "không đổi gì"
	PolishDropFactsOnly   = "câu này giữ dữ kiện mà không câu nào khác nhắc"
	PolishDropLastLine    = "beat phải còn ít nhất một câu"
	PolishDropSpoken      = "câu có lời đọc riêng"
)

// PolishChangeDraft is one change as the AI proposed it. An empty Text removes
// the line; Spoken is the wording the voice reads, "" when the AI gave none.
// A change never carries fact codes: the line keeps its own.
type PolishChangeDraft struct {
	LineID string
	Text   string
	Spoken string
	Why    string
}

// PolishChange is one proposed change as the preview shows it: the line's
// wording before and after, and, for a change the checks refused, why.
type PolishChange struct {
	LineID     string `json:"line_id"`
	Beat       string `json:"beat"`
	Before     string `json:"before"`
	After      string `json:"after"`
	Spoken     string `json:"spoken"`
	Why        string `json:"why"`
	Action     string `json:"action"`
	Dropped    bool   `json:"dropped"`
	DropReason string `json:"drop_reason"`
}

// PolishBeat is one beat's dialogue as the checks read it. HandEdited says the
// beat's unit names "lines" among the Creator's fields (see CreatorLines).
type PolishBeat struct {
	Key        string
	Lines      []ScriptLine
	HandEdited bool
}

// ParsePolishReply reads the changes out of a model reply {"changes":[...]}.
// A reply without the changes array, a change without line_id or why, a why
// over MaxPolishWhyRunes or more than MaxPolishChanges changes cannot be used
// and wraps ErrScriptReplyUnusable. An empty array is a valid reply: the AI
// found nothing to change.
func ParsePolishReply(reply string) ([]PolishChangeDraft, error) {
	var wire struct {
		Changes *[]struct {
			LineID string `json:"line_id"`
			Text   string `json:"text"`
			Spoken string `json:"spoken"`
			Why    string `json:"why"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(reply), &wire); err != nil {
		return nil, fmt.Errorf("%w: khối JSON không đọc được (%v)", ErrScriptReplyUnusable, err)
	}
	if wire.Changes == nil {
		return nil, fmt.Errorf("%w: không có mảng changes", ErrScriptReplyUnusable)
	}
	if len(*wire.Changes) > MaxPolishChanges {
		return nil, fmt.Errorf("%w: nhiều hơn %d thay đổi", ErrScriptReplyUnusable, MaxPolishChanges)
	}
	out := make([]PolishChangeDraft, 0, len(*wire.Changes))
	for i, w := range *wire.Changes {
		d := PolishChangeDraft{
			LineID: strings.TrimSpace(w.LineID),
			Text:   SanitizeIdeaText(w.Text),
			Spoken: SanitizeIdeaText(w.Spoken),
			Why:    SanitizeIdeaText(w.Why),
		}
		switch {
		case d.LineID == "":
			return nil, fmt.Errorf("%w: thay đổi thứ %d thiếu line_id", ErrScriptReplyUnusable, i+1)
		case d.Why == "":
			return nil, fmt.Errorf("%w: thay đổi thứ %d thiếu why", ErrScriptReplyUnusable, i+1)
		case len([]rune(d.Why)) > MaxPolishWhyRunes:
			return nil, fmt.Errorf("%w: lý do của thay đổi thứ %d dài quá %d ký tự", ErrScriptReplyUnusable, i+1, MaxPolishWhyRunes)
		}
		out = append(out, d)
	}
	return out, nil
}

// polishLine is a line of the script with what the checks need to know about it.
type polishLine struct {
	ScriptLine
	beat    string
	creator bool
}

// CheckPolishChanges runs the checks of a read-through over drafts against the
// script as it stands, in order, and returns every draft as a change, the
// refused ones marked Dropped with the reason. It is the one check of both the
// preview and the apply. Each change is checked against the script as the
// changes accepted before it leave it, so two removals cannot together drop
// the last mention of a fact or the last line of a beat. The rules, in order:
// the line must exist; a line of the Creator is never changed; a line is
// changed once; the new wording must differ from the old; a removal keeps
// every fact of the line said elsewhere and one line in the beat; a line with
// a wording of its own for the voice is only edited with a new one; the new
// wording passes the checks of a hand edit. Fact codes are never part of a
// change, so a line keeps its own.
func CheckPolishChanges(drafts []PolishChangeDraft, beats []PolishBeat) []PolishChange {
	lines := map[string]polishLine{}
	linesLeft := map[string]int{}
	factUses := map[string]int{}
	for _, b := range beats {
		creator := ScriptBeat{Lines: b.Lines}.CreatorLines(b.HandEdited)
		linesLeft[b.Key] = len(b.Lines)
		for _, l := range b.Lines {
			lines[l.ID] = polishLine{ScriptLine: l, beat: b.Key, creator: creator[l.ID]}
			for _, id := range l.Facts {
				factUses[id]++
			}
		}
	}
	seen := map[string]bool{}
	out := make([]PolishChange, 0, len(drafts))
	for _, d := range drafts {
		c := PolishChange{LineID: d.LineID, After: d.Text, Spoken: d.Spoken, Why: d.Why, Action: PolishActionEdit}
		if d.Text == "" {
			c.Action = PolishActionRemove
		}
		line, known := lines[d.LineID]
		if known {
			c.Beat, c.Before = line.beat, line.Text
		} else if beat, ok := ScriptLineBeat(d.LineID); ok {
			c.Beat = beat
		}
		reason := polishDropReason(d, line, known, seen[d.LineID], linesLeft, factUses)
		seen[d.LineID] = true
		if reason != "" {
			c.Dropped, c.DropReason = true, reason
			out = append(out, c)
			continue
		}
		if c.Action == PolishActionRemove {
			linesLeft[line.beat]--
			for _, id := range line.Facts {
				factUses[id]--
			}
		}
		out = append(out, c)
	}
	return out
}

// polishDropReason is why draft d about line cannot be applied, or "".
func polishDropReason(d PolishChangeDraft, line polishLine, known, repeated bool, linesLeft map[string]int, factUses map[string]int) string {
	switch {
	case !known:
		return PolishDropUnknownLine
	case line.creator:
		return PolishDropCreatorLine
	case repeated:
		return PolishDropDuplicate
	}
	if d.Text == "" {
		if linesLeft[line.beat] <= 1 {
			return PolishDropLastLine
		}
		for _, id := range line.Facts {
			if factUses[id] <= 1 {
				return PolishDropFactsOnly
			}
		}
		return ""
	}
	if sameWording(d.Text, line.Text) && (d.Spoken == "" || sameWording(d.Spoken, line.Spoken)) {
		return PolishDropUnchanged
	}
	if strings.TrimSpace(line.Spoken) != "" && d.Spoken == "" {
		return PolishDropSpoken
	}
	if err := ValidateLineText(d.Text); err != nil {
		return err.Error()
	}
	if err := ValidateSpokenText(d.Spoken); err != nil {
		return err.Error()
	}
	return ""
}

// sameWording compares two wordings with their spacing evened out.
func sameWording(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}
