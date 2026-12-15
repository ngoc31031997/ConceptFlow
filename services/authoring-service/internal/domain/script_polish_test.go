package domain

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParsePolishReplyReadsChangesAndRefusesAnUnusableReply(t *testing.T) {
	got, err := ParsePolishReply(`{"changes":[{"line_id":"b3.2","text":"Câu \"mới\".","why":"lặp ý"},{"line_id":"b6.1","text":"","why":"bỏ câu lặp"}]}`)
	if err != nil {
		t.Fatalf("ParsePolishReply: %v", err)
	}
	if len(got) != 2 || got[0].LineID != "b3.2" || got[0].Text != "Câu “mới”." || got[1].Text != "" {
		t.Errorf("changes = %+v, want two changes with the quotes cleaned", got)
	}
	if got, err := ParsePolishReply(`{"changes":[]}`); err != nil || len(got) != 0 {
		t.Errorf("an empty list is a valid reply, got %v, %v", got, err)
	}
	tooMany := make([]string, MaxPolishChanges+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf(`{"line_id":"b1.%d","text":"x","why":"y"}`, i+1)
	}
	for name, reply := range map[string]string{
		"broken json":  `{"changes":[`,
		"no array":     `{"lines":[]}`,
		"no why":       `{"changes":[{"line_id":"b1.1","text":"x"}]}`,
		"no line id":   `{"changes":[{"text":"x","why":"y"}]}`,
		"why too long": `{"changes":[{"line_id":"b1.1","text":"x","why":"` + strings.Repeat("a", MaxPolishWhyRunes+1) + `"}]}`,
		"too many":     `{"changes":[` + strings.Join(tooMany, ",") + `]}`,
	} {
		if _, err := ParsePolishReply(reply); !errors.Is(err, ErrScriptReplyUnusable) {
			t.Errorf("%s: err = %v, want ErrScriptReplyUnusable", name, err)
		}
	}
}

func polishTestBeats() []PolishBeat {
	return []PolishBeat{
		{Key: "b1", Lines: []ScriptLine{
			{ID: "b1.1", Text: "Mở đầu.", Facts: []string{"F01"}},
			{ID: "b1.2", Text: "Câu Creator viết.", Facts: []string{}, Mine: true},
			{ID: "b1.3", Text: "Câu có công thức.", Spoken: "câu có công thức đọc thành chữ", Facts: []string{}},
		}},
		{Key: "b2", Lines: []ScriptLine{
			{ID: "b2.1", Text: "Nhắc lại F01.", Facts: []string{"F01"}},
			{ID: "b2.2", Text: "Chỉ câu này nói F02.", Facts: []string{"F02"}},
		}},
		{Key: "b3", Lines: []ScriptLine{{ID: "b3.1", Text: "Câu duy nhất.", Facts: []string{}}}},
		{Key: "b4", HandEdited: true, Lines: []ScriptLine{{ID: "b4.1", Text: "Beat sửa tay từ trước.", Facts: []string{}}}},
	}
}

func TestCheckPolishChangesKeepsValidChangesAndDropsTheRestWithAReason(t *testing.T) {
	drafts := []PolishChangeDraft{
		{LineID: "b1.1", Text: "Mở đầu gọn hơn.", Why: "giọng"},
		{LineID: "b9.9", Text: "Câu ma.", Why: "x"},
		{LineID: "b1.2", Text: "AI sửa câu Creator.", Why: "x"},
		{LineID: "b1.1", Text: "Lần hai.", Why: "x"},
		{LineID: "b2.1", Text: "  Nhắc lại   F01. ", Why: "x"},
		{LineID: "b2.2", Text: "", Why: "lặp"},
		{LineID: "b3.1", Text: "", Why: "lặp"},
		{LineID: "b1.3", Text: "Chữ mới.", Why: "x"},
		{LineID: "b4.1", Text: "Sửa beat cũ.", Why: "x"},
		{LineID: "b2.1", Text: strings.Repeat("a", MaxLineRunes+1), Why: "x"},
	}
	got := CheckPolishChanges(drafts, polishTestBeats())
	want := []struct {
		dropped bool
		reason  string
	}{
		{false, ""},
		{true, PolishDropUnknownLine},
		{true, PolishDropCreatorLine},
		{true, PolishDropDuplicate},
		{true, PolishDropUnchanged},
		{true, PolishDropFactsOnly},
		{true, PolishDropLastLine},
		{true, PolishDropSpoken},
		{true, PolishDropCreatorLine},
		{true, PolishDropDuplicate},
	}
	if len(got) != len(want) {
		t.Fatalf("%d changes, want every draft back (%d)", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Dropped != w.dropped || got[i].DropReason != w.reason {
			t.Errorf("change %d (%s): dropped=%v reason=%q, want dropped=%v reason=%q", i, got[i].LineID, got[i].Dropped, got[i].DropReason, w.dropped, w.reason)
		}
	}
	if got[0].Beat != "b1" || got[0].Before != "Mở đầu." || got[0].After != "Mở đầu gọn hơn." || got[0].Action != PolishActionEdit {
		t.Errorf("first change = %+v, want the before and after wording of b1.1", got[0])
	}
	if got[1].Beat != "b9" {
		t.Errorf("an unknown line still names its beat key, got %q", got[1].Beat)
	}
	if got[5].Action != PolishActionRemove {
		t.Errorf("an empty text is a removal, got %q", got[5].Action)
	}
}

func TestCheckPolishChangesRefusesTwoRemovalsThatTogetherDropAFact(t *testing.T) {
	got := CheckPolishChanges([]PolishChangeDraft{
		{LineID: "b1.1", Text: "", Why: "lặp"},
		{LineID: "b2.1", Text: "", Why: "lặp"},
	}, polishTestBeats())
	if got[0].Dropped {
		t.Errorf("the first removal leaves F01 in b2.1 and is kept, got %+v", got[0])
	}
	if !got[1].Dropped || got[1].DropReason != PolishDropFactsOnly {
		t.Errorf("the second removal would drop the last mention of F01, got %+v", got[1])
	}
}

func TestCheckPolishChangesAcceptsASpokenLineWithANewSpokenWordingAndAnOverlongTextIsDropped(t *testing.T) {
	got := CheckPolishChanges([]PolishChangeDraft{
		{LineID: "b1.3", Text: "Chữ mới.", Spoken: "chữ mới đọc", Why: "x"},
		{LineID: "b2.2", Text: strings.Repeat("a", MaxLineRunes+1), Why: "x"},
	}, polishTestBeats())
	if got[0].Dropped {
		t.Errorf("a line with its own spoken wording may change with a new one, got %+v", got[0])
	}
	if !got[1].Dropped || !strings.Contains(got[1].DropReason, "tối đa") {
		t.Errorf("a text over the line limit is dropped with the limit, got %+v", got[1])
	}
}

func TestCreatorLinesCountsEveryLineOfAnUnmarkedHandEditedBeat(t *testing.T) {
	s := ScriptBeat{Lines: []ScriptLine{{ID: "b1.1"}, {ID: "b1.2"}}}
	if got := s.CreatorLines(false); len(got) != 0 {
		t.Errorf("an AI beat has no Creator lines, got %v", got)
	}
	if got := s.CreatorLines(true); !got["b1.1"] || !got["b1.2"] {
		t.Errorf("a hand-edited beat without marks is all the Creator's, got %v", got)
	}
	s.Lines[1].Mine = true
	if got := s.CreatorLines(true); got["b1.1"] || !got["b1.2"] {
		t.Errorf("once a line is marked only marked lines count, got %v", got)
	}
	u := ScriptBeat{Lines: []ScriptLine{{ID: "b1.1"}, {ID: "b1.2"}}}
	u.ClaimUnmarkedLines(true)
	if !u.Lines[0].Mine || !u.Lines[1].Mine {
		t.Errorf("claiming an unmarked hand-edited beat marks every line, got %+v", u.Lines)
	}
}
