package domain

// Review of step 11, one AI turn per beat. A round covers the shots of one beat
// and replaces only that beat's findings and notes.

// ReviewBeat is a beat that has shots to review, with the keys its review is
// about: its shots, its plan units and the assets its shots use.
type ReviewBeat struct {
	Key      string
	ShotIDs  []string
	UnitIDs  []string
	AssetIDs []string
}

// ReviewBeats lists, in viewing order, the beats that have at least one shot.
func ReviewBeats(in StoryboardInput, units map[string]UnitShots) []ReviewBeat {
	var out []ReviewBeat
	for _, b := range in.Seq.Beats {
		beat := ReviewBeat{Key: b.Key}
		seen := map[string]bool{}
		for _, u := range b.Units {
			beat.UnitIDs = append(beat.UnitIDs, u.UnitID)
			for _, sh := range units[u.UnitID].Shots {
				beat.ShotIDs = append(beat.ShotIDs, sh.ShotID)
				used := append(AssetRefIDs(sh.AssetRefs), sh.Composition.Subject, sh.Composition.MainObject)
				for _, id := range used {
					if IsAssetID(id) && !seen[id] {
						seen[id] = true
						beat.AssetIDs = append(beat.AssetIDs, id)
					}
				}
			}
		}
		if len(beat.ShotIDs) > 0 {
			out = append(out, beat)
		}
	}
	return out
}

// reviewedEveryBeat reports a stored review that covered the whole storyboard at
// once: it ran, and records no beat.
func (r ReviewState) reviewedEveryBeat() bool { return r.Rounds > 0 && len(r.ReviewedBeats) == 0 }

// BeatReviewed reports whether the beat has been reviewed.
func (r ReviewState) BeatReviewed(key string) bool {
	return r.reviewedEveryBeat() || contains(r.ReviewedBeats, key)
}

// PendingReviewBeats are the keys of the beats not yet reviewed, in order.
func (r ReviewState) PendingReviewBeats(beats []ReviewBeat) []string {
	out := []string{}
	for _, b := range beats {
		if !r.BeatReviewed(b.Key) {
			out = append(out, b.Key)
		}
	}
	return out
}

// EarlierBeatAssets is the set of assets that a beat before beats[i] uses. An
// asset belongs to the review of the first beat that uses it; later beats only
// compare their shots against it.
func EarlierBeatAssets(beats []ReviewBeat, i int) map[string]bool {
	earlier := map[string]bool{}
	for _, b := range beats[:i] {
		for _, id := range b.AssetIDs {
			earlier[id] = true
		}
	}
	return earlier
}

// BeatFindings is r with only the findings the review of beats[i] answers for:
// those it raised, and those without a beat that point at one of its shots or
// units, or at an asset no earlier beat uses.
func (r ReviewState) BeatFindings(beats []ReviewBeat, i int) ReviewState {
	own := map[string]bool{}
	for _, id := range beats[i].ShotIDs {
		own[id] = true
	}
	for _, id := range beats[i].UnitIDs {
		own[id] = true
	}
	earlier := EarlierBeatAssets(beats, i)
	for _, id := range beats[i].AssetIDs {
		if !earlier[id] {
			own[id] = true
		}
	}
	out := r
	out.Findings = []Finding{}
	for _, f := range r.Findings {
		if f.Beat == beats[i].Key || (f.Beat == "" && own[f.UnitKey]) {
			out.Findings = append(out.Findings, f)
		}
	}
	return out
}

// MergeBeatReview folds the review of beats[i] into prev. The findings that beat
// answers for follow MergeReview; every other finding stays as it is. Notes are
// kept per beat and listed in beat order.
func MergeBeatReview(prev ReviewState, reply ReviewReply, beats []ReviewBeat, i int) ReviewState {
	key := beats[i].Key
	merged := MergeReview(prev.BeatFindings(beats, i), reply)
	updated := map[string]Finding{}
	for _, f := range merged.Findings {
		f.Beat = key
		updated[f.ID] = f
	}
	out := merged
	out.Findings = []Finding{}
	for _, f := range prev.Findings {
		if upd, ok := updated[f.ID]; ok {
			f = upd
			delete(updated, f.ID)
		}
		out.Findings = append(out.Findings, f)
	}
	for _, f := range merged.Findings {
		if added, ok := updated[f.ID]; ok {
			out.Findings = append(out.Findings, added)
		}
	}

	out.ReviewedBeats = append([]string{}, prev.ReviewedBeats...)
	if prev.reviewedEveryBeat() {
		for _, b := range beats {
			out.ReviewedBeats = append(out.ReviewedBeats, b.Key)
		}
	}
	if !contains(out.ReviewedBeats, key) {
		out.ReviewedBeats = append(out.ReviewedBeats, key)
	}

	out.BeatNotes = map[string][]string{}
	for k, v := range prev.BeatNotes {
		out.BeatNotes[k] = v
	}
	out.BeatNotes[key] = []string(reply.Notes)
	out.Notes = []string{}
	for _, b := range beats {
		for _, n := range out.BeatNotes[b.Key] {
			out.Notes = append(out.Notes, b.Key+" · "+n)
		}
	}
	return out
}
