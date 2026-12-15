package domain

import (
	"fmt"
	"strings"
	"testing"
)

func repeatBeat(key string, n int, texts ...string) ReviewBeat {
	b := ReviewBeat{Key: key, Number: n}
	for i, t := range texts {
		b.Lines = append(b.Lines, ScriptLine{ID: fmt.Sprintf("%s.%d", key, i+1), Text: t})
	}
	return b
}

const (
	repeatTRNG    = "Muốn ngẫu nhiên thật thì phải lấy từ nhiễu vật lý, hoặc từ hiệu ứng lượng tử."
	repeatTestA   = "Đậu kiểm định thống kê chỉ nói rằng đầu ra trông ngẫu nhiên mà thôi."
	repeatTestB   = "Vượt qua kiểm định thống kê chỉ chứng tỏ đầu ra trông ngẫu nhiên."
	repeatUnrelat = "Chiếc đồng hồ cát nằm trên bàn và hạt cát rơi chậm mỗi giây một hạt."
)

func TestRepeatFindingsReportsIdenticalLineOfAnotherBeat(t *testing.T) {
	got := RepeatFindings([]ReviewBeat{repeatBeat("b10", 10, repeatUnrelat, repeatTRNG), repeatBeat("b11", 11, repeatTRNG)})
	if len(got) != 1 {
		t.Fatalf("%d findings, want 1: %+v", len(got), got)
	}
	f := got[0]
	if f.ID != "m-rep-b10.2-b11.1" || f.Group != ReviewGroupRepetition || f.Source != FindingByMachine || f.Line != "b11.1" ||
		len(f.Lines) != 2 || f.Lines[0] != "b10.2" || f.Lines[1] != "b11.1" || f.Info || f.Pass {
		t.Errorf("finding = %+v", f)
	}
	if !strings.Contains(f.Detail, "b10.2") || !strings.Contains(f.Detail, repeatTRNG) {
		t.Errorf("detail %q must name both lines and their wording", f.Detail)
	}
}

func TestRepeatFindingsIgnoresUnrelatedAndSameBeatLines(t *testing.T) {
	if got := RepeatFindings([]ReviewBeat{repeatBeat("b1", 1, repeatTRNG), repeatBeat("b2", 2, repeatUnrelat)}); len(got) != 0 {
		t.Errorf("unrelated lines gave %+v", got)
	}
	if got := RepeatFindings([]ReviewBeat{repeatBeat("b1", 1, repeatTRNG, repeatTRNG)}); len(got) != 0 {
		t.Errorf("same-beat lines gave %+v", got)
	}
}

func TestRepeatFindingsSkipsShortLines(t *testing.T) {
	short := "Đúng vậy, thế thôi."
	if got := RepeatFindings([]ReviewBeat{repeatBeat("b1", 1, short), repeatBeat("b2", 2, short)}); len(got) != 0 {
		t.Errorf("short lines gave %+v", got)
	}
}

// The reworded pair of the sample project is measured, not asserted as caught:
// the test pins the scores the thresholds are judged against.
func TestRepeatScoresOfRewordedPair(t *testing.T) {
	j, c := WordSimilarity(WordSet(repeatTestA), WordSet(repeatTestB))
	t.Logf("jaccard %.3f contain %.3f (thresholds %.2f / %.2f)", j, c, RepeatJaccard, RepeatContainment)
	caught := len(RepeatFindings([]ReviewBeat{repeatBeat("b10", 10, repeatTestA), repeatBeat("b11", 11, repeatTestB)})) == 1
	if want := j >= RepeatJaccard || c >= RepeatContainment; caught != want {
		t.Errorf("caught = %v but scores say %v", caught, want)
	}
}

func TestRepeatFindingsCapsAtTenAndCountsTheRest(t *testing.T) {
	var a, b []string
	for i := 0; i < 12; i++ {
		words := make([]string, 10)
		for k := range words {
			words[k] = fmt.Sprintf("x%dy%d", i, k)
		}
		s := strings.Join(words, " ")
		a, b = append(a, s), append(b, s)
	}
	got := RepeatFindings([]ReviewBeat{repeatBeat("b1", 1, a...), repeatBeat("b2", 2, b...)})
	if len(got) != MaxRepeatFindings+1 {
		t.Fatalf("%d findings, want %d", len(got), MaxRepeatFindings+1)
	}
	last := got[len(got)-1]
	if !last.Info || last.Group != ReviewGroupRepetition || !strings.Contains(last.Title, "2") {
		t.Errorf("last = %+v, want an info finding counting 2 more pairs", last)
	}
}

func TestMachineFindingsIncludeRepetition(t *testing.T) {
	in := ReviewInput{ResearchSkipped: true, LoSeconds: 0, HiSeconds: 9999, Beats: []ReviewBeat{repeatBeat("b1", 1, repeatTRNG), repeatBeat("b2", 2, repeatTRNG)}}
	n := 0
	for _, f := range MachineFindings(in) {
		if f.Group == ReviewGroupRepetition {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d repetition findings from MachineFindings, want 1", n)
	}
}
