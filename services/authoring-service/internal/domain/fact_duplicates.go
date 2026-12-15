package domain

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The thresholds of the probable-duplicate check between two facts of one
// question. They are deliberately low: a mark changes no data and the Creator
// decides, so catching too many is better than missing one.
const (
	// DuplicateMinWords is the fewest distinct words each of two facts must
	// have before they are compared; shorter claims say too little to match.
	DuplicateMinWords = 6
	// DuplicateJaccard is the share of all words two claims have in common
	// (shared / all different) from which they are marked as a probable pair.
	DuplicateJaccard = 0.28
	// DuplicateContainment is the share of the shorter claim's words found in
	// the other (shared / shorter) from which they are marked as a probable pair.
	DuplicateContainment = 0.80
)

// WordSet reads text as a set of words: Unicode NFKC, lower case, every
// character that is not a letter or a digit read as a space (Vietnamese marks
// are letters and stay), split on spaces, words of one character dropped.
func WordSet(text string) map[string]struct{} {
	text = strings.ToLower(norm.NFKC.String(text))
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	set := make(map[string]struct{}, len(words))
	for _, w := range words {
		if utf8.RuneCountInString(w) > 1 {
			set[w] = struct{}{}
		}
	}
	return set
}

// WordSimilarity returns the Jaccard share (shared words over all different
// words) and the containment (shared words over the shorter set) of two word
// sets; both are 0 when either set is empty.
func WordSimilarity(a, b map[string]struct{}) (jaccard, contain float64) {
	if len(a) == 0 || len(b) == 0 {
		return 0, 0
	}
	small, large := a, b
	if len(small) > len(large) {
		small, large = large, small
	}
	shared := 0
	for w := range small {
		if _, ok := large[w]; ok {
			shared++
		}
	}
	union := len(a) + len(b) - shared
	return float64(shared) / float64(union), float64(shared) / float64(len(small))
}

// ProbableDuplicates returns, for every kept fact that probably repeats an
// earlier kept fact of the same question, the code of the earlier fact it
// resembles most (the first one on a tie). Facts are compared pairwise in code
// order, never through a third fact; a dropped fact is neither compared nor
// marked, and the earlier fact of a pair is never marked. factIDs fixes the
// order, as in Coverage.
func ProbableDuplicates(factIDs []string, facts map[string]Fact) map[string]string {
	ids := append([]string(nil), factIDs...)
	sort.Slice(ids, func(i, j int) bool {
		if len(ids[i]) != len(ids[j]) {
			return len(ids[i]) < len(ids[j])
		}
		return ids[i] < ids[j]
	})
	type entry struct {
		id    string
		words map[string]struct{}
	}
	earlier := map[string][]entry{}
	out := map[string]string{}
	for _, id := range ids {
		f := facts[id]
		if !f.Keep {
			continue
		}
		words := WordSet(f.ClaimVI)
		if len(words) < DuplicateMinWords {
			continue
		}
		best, bestScore := "", -1.0
		for _, prev := range earlier[f.Question] {
			jaccard, contain := WordSimilarity(words, prev.words)
			if jaccard >= DuplicateJaccard || contain >= DuplicateContainment {
				if jaccard > bestScore {
					best, bestScore = prev.id, jaccard
				}
			}
		}
		if best != "" {
			out[id] = best
		}
		earlier[f.Question] = append(earlier[f.Question], entry{id: id, words: words})
	}
	return out
}
