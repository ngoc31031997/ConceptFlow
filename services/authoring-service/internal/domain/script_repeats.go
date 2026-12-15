package domain

import (
	"fmt"
	"sort"
)

// The thresholds of the repeated-sentence check between two beats of the
// script. Two lines repeat each other when they share nearly all their words;
// a line that only says a similar thing in other words is left to the AI.
const (
	// RepeatMinWords is the fewest distinct words each of two lines must have
	// before they are compared; shorter lines say too little to match.
	RepeatMinWords = 8
	// RepeatJaccard is the share of all words two lines have in common from
	// which they count as the same sentence.
	RepeatJaccard = 0.70
	// RepeatContainment is the share of the shorter line's words found in the
	// other from which they count as the same sentence.
	RepeatContainment = 0.85
	// MaxRepeatFindings caps the repetition findings of one review; the rest is
	// counted in one info finding.
	MaxRepeatFindings = 10
)

// repeatedPair is two lines of different beats that say the same sentence.
type repeatedPair struct {
	first, second ScriptLine
	jaccard       float64
}

// RepeatFindings finds sentences said again in another beat. Every line of a
// beat is compared with every line of each later beat, never with a line of
// its own beat. A pair is reported as an open repetition finding that points
// at the later line and names both ids in Lines; the strongest ten come first
// (by Jaccard share, then script order) and, when more remain, one info
// finding counts them. The check reads wording only, so it needs no model.
func RepeatFindings(beats []ReviewBeat) []ReviewFinding {
	type entry struct {
		line  ScriptLine
		words map[string]struct{}
	}
	perBeat := make([][]entry, len(beats))
	for i, b := range beats {
		for _, l := range b.Lines {
			words := WordSet(l.Text)
			if len(words) >= RepeatMinWords {
				perBeat[i] = append(perBeat[i], entry{line: l, words: words})
			}
		}
	}
	var pairs []repeatedPair
	for i := range perBeat {
		for j := i + 1; j < len(perBeat); j++ {
			for _, a := range perBeat[i] {
				for _, b := range perBeat[j] {
					jaccard, contain := WordSimilarity(a.words, b.words)
					if jaccard >= RepeatJaccard || contain >= RepeatContainment {
						pairs = append(pairs, repeatedPair{first: a.line, second: b.line, jaccard: jaccard})
					}
				}
			}
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].jaccard > pairs[j].jaccard })

	out := []ReviewFinding{}
	for i, p := range pairs {
		if i == MaxRepeatFindings {
			break
		}
		out = append(out, ReviewFinding{
			ID: "m-rep-" + p.first.ID + "-" + p.second.ID, Source: FindingByMachine, Group: ReviewGroupRepetition,
			Title:  "Hai beat nói cùng một câu",
			Detail: fmt.Sprintf("Câu %s: «%s» — câu %s: «%s».", p.first.ID, p.first.Text, p.second.ID, p.second.Text),
			Line:   p.second.ID, Lines: []string{p.first.ID, p.second.ID},
		})
	}
	if more := len(pairs) - MaxRepeatFindings; more > 0 {
		out = append(out, ReviewFinding{
			ID: "m-rep-more", Source: FindingByMachine, Group: ReviewGroupRepetition, Info: true,
			Title:  fmt.Sprintf("Còn %d cặp lặp nữa", more),
			Detail: "Sửa các cặp trên rồi tải lại để thấy phần còn lại.",
		})
	}
	return out
}
