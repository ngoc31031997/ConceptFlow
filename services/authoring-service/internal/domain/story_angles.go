package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The angle fields of the story the Creator can own: the angle (with its
// opening situation and its turn), the promise and the through-line. They are
// also the keys the locked script version stores them under.
const (
	StoryFieldAngle       = "angle"
	StoryFieldPromise     = "promise"
	StoryFieldThroughLine = "through_line"
)

// AngleFieldKeys are the angle fields recorded in a story's Creator fields.
var AngleFieldKeys = []string{StoryFieldAngle, StoryFieldPromise, StoryFieldThroughLine}

// The number of angles one proposal holds.
const (
	MinAngleOptions = 2
	MaxAngleOptions = 3
)

// MaxAngleFieldRunes is the longest text of one angle field.
const MaxAngleFieldRunes = 600

// NoAngleText is what a prompt reads when no angle is chosen.
const NoAngleText = "(chưa chọn góc)"

// ErrStoryAnglesReplyUnusable marks a model reply the angle options cannot be read from.
var ErrStoryAnglesReplyUnusable = errors.New("câu trả lời của AI không dùng được làm góc kể")

// AngleOption is one angle the AI proposes for the story: the way into the
// topic, the opening situation, the through-line, the promise to the viewer,
// the turn, and the facts it rests on most. ID is given by the code (a1, a2…).
type AngleOption struct {
	ID          string   `json:"id"`
	Angle       string   `json:"angle"`
	Hook        string   `json:"hook"`
	ThroughLine string   `json:"through_line"`
	Promise     string   `json:"promise"`
	Turn        string   `json:"turn"`
	Facts       []string `json:"facts"`
}

// AngleOptionID is the id of the option at index i of a proposal.
func AngleOptionID(i int) string { return fmt.Sprintf("a%d", i+1) }

// AngleHash identifies the story's angle fields; it is "" when none is set.
func (s StoryStructure) AngleHash() string {
	n := s.Normalized()
	fields := []string{n.Angle, n.AngleHook, n.AngleTurn, n.Promise, n.ThroughLine}
	if strings.Join(fields, "") == "" {
		return ""
	}
	raw, _ := json.Marshal(fields)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// WithAngleOf returns s with the angle fields of other.
func (s StoryStructure) WithAngleOf(other StoryStructure) StoryStructure {
	s.Angle, s.AngleHook, s.AngleTurn = other.Angle, other.AngleHook, other.AngleTurn
	s.Promise, s.ThroughLine = other.Promise, other.ThroughLine
	return s
}

// AngleSection is the chosen angle as a prompt reads it, one labelled line per
// field that is set, or NoAngleText when none is.
func (s StoryStructure) AngleSection() string {
	n := s.Normalized()
	var lines []string
	for _, line := range []struct{ label, text string }{
		{"Góc", n.Angle}, {"Tình huống mở", n.AngleHook}, {"Bước ngoặt", n.AngleTurn},
		{"Đường dây", n.ThroughLine}, {"Lời hứa", n.Promise},
	} {
		if line.text != "" {
			lines = append(lines, line.label+": "+line.text)
		}
	}
	if len(lines) == 0 {
		return NoAngleText
	}
	return strings.Join(lines, "\n")
}

// WithOption returns s with the angle fields copied from the option.
func (s StoryStructure) WithOption(o AngleOption) StoryStructure {
	s.Angle, s.AngleHook, s.AngleTurn = o.Angle, o.Hook, o.Turn
	s.Promise, s.ThroughLine = o.Promise, o.ThroughLine
	return s
}

type angleOptionWire struct {
	Angle       string   `json:"angle"`
	Hook        string   `json:"hook"`
	ThroughLine string   `json:"through_line"`
	Promise     string   `json:"promise"`
	Turn        string   `json:"turn"`
	Facts       []string `json:"facts"`
}

// ParseStoryAnglesReply reads the angle options out of the JSON object
// llm-service returned for the reply: between MinAngleOptions and
// MaxAngleOptions options, each with its five texts set and none longer than
// MaxAngleFieldRunes, citing only facts known() accepts. The ids the reply
// carries are ignored and given anew in order. Any failure is an error naming
// it, so a half-usable proposal is never stored.
func ParseStoryAnglesReply(reply string, known func(id string) bool) ([]AngleOption, error) {
	var wire struct {
		AngleOptions []angleOptionWire `json:"angle_options"`
	}
	if err := json.Unmarshal([]byte(reply), &wire); err != nil {
		return nil, fmt.Errorf("%w: khối JSON không đọc được (%v)", ErrStoryAnglesReplyUnusable, err)
	}
	if n := len(wire.AngleOptions); n < MinAngleOptions || n > MaxAngleOptions {
		return nil, fmt.Errorf("%w: cần %d đến %d phương án, AI trả %d", ErrStoryAnglesReplyUnusable, MinAngleOptions, MaxAngleOptions, n)
	}
	options := make([]AngleOption, 0, len(wire.AngleOptions))
	for i, w := range wire.AngleOptions {
		o := AngleOption{
			ID: AngleOptionID(i), Angle: strings.TrimSpace(w.Angle), Hook: strings.TrimSpace(w.Hook),
			ThroughLine: strings.TrimSpace(w.ThroughLine), Promise: strings.TrimSpace(w.Promise), Turn: strings.TrimSpace(w.Turn),
		}
		for _, field := range []struct{ name, text string }{
			{"angle", o.Angle}, {"hook", o.Hook}, {"through_line", o.ThroughLine}, {"promise", o.Promise}, {"turn", o.Turn},
		} {
			if field.text == "" {
				return nil, fmt.Errorf("%w: phương án %d thiếu %s", ErrStoryAnglesReplyUnusable, i+1, field.name)
			}
			if len([]rune(field.text)) > MaxAngleFieldRunes {
				return nil, fmt.Errorf("%w: phương án %d có %s dài quá %d ký tự", ErrStoryAnglesReplyUnusable, i+1, field.name, MaxAngleFieldRunes)
			}
		}
		refs := make([]string, 0, len(w.Facts))
		for _, raw := range w.Facts {
			id, ok := NormalizeFactID(strings.TrimSpace(raw))
			if !ok || known == nil || !known(id) {
				return nil, fmt.Errorf("%w: phương án %d trích dữ kiện %q không có trong bảng dữ kiện", ErrStoryAnglesReplyUnusable, i+1, raw)
			}
			refs = append(refs, id)
		}
		o.Facts = uniqueFacts(refs)
		options = append(options, o)
	}
	return options, nil
}

// FindAngleOption returns the option with id, and whether there is one.
func FindAngleOption(options []AngleOption, id string) (AngleOption, bool) {
	for _, o := range options {
		if o.ID == strings.TrimSpace(id) {
			return o, true
		}
	}
	return AngleOption{}, false
}
