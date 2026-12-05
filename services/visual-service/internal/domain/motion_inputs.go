package domain

import (
	"encoding/json"
	"sort"
)

// MotionSources are the five locked inputs of step 13 and the visual plan the
// locked sequence was written from, as one draft reads them.
type MotionSources struct {
	Versions   MotionSourceVersions
	Storyboard StoryboardDocument
	Manifest   AssetManifest
	Concept    Document
	Sequence   SequenceDocument
	Plan       PlanDocument
	// Lines are the locked script's lines in script order.
	Lines []Line
}

// LineOrder is the place of each line id in the script.
func (src MotionSources) LineOrder() map[string]int {
	out := make(map[string]int, len(src.Lines))
	for i, l := range src.Lines {
		out[l.ID] = i
	}
	return out
}

// ManifestAsset returns the manifest's asset by id.
func (src MotionSources) ManifestAsset(id string) (ManifestAsset, bool) {
	for _, a := range src.Manifest.Assets {
		if a.AssetID == id {
			return a, true
		}
	}
	return ManifestAsset{}, false
}

// BeatIDs lists the storyboard's beats in shot order, once each.
func (src MotionSources) BeatIDs() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range src.Storyboard.Shots {
		if !seen[s.BeatID] {
			seen[s.BeatID] = true
			out = append(out, s.BeatID)
		}
	}
	return out
}

// beatHashInput is everything a beat's motion is written from.
type beatHashInput struct {
	Shots    []DocumentShot    `json:"shots"`
	Assets   []beatHashAsset   `json:"assets"`
	Lines    []Line            `json:"lines"`
	Sequence []DocumentSeqItem `json:"sequence"`
	Pace     []string          `json:"pace"`
	Units    []beatHashUnit    `json:"units"`
}

type beatHashAsset struct {
	AssetID string   `json:"asset_id"`
	Parts   []string `json:"parts"`
	States  []string `json:"states"`
}

type beatHashUnit struct {
	UnitID        string  `json:"unit_id"`
	NarrationMinS float64 `json:"narration_min_s"`
	PlannedS      float64 `json:"planned_s"`
}

// BeatHash is the hash of what the beat's motion reads: its storyboard shots
// (without the frame path, which moves with every storyboard version), the
// manifest parts and states of the assets they use, its lines, the sequence
// items of its units and of the first unit of the next beat, its pace and its
// units' durations from step 9.
func (src MotionSources) BeatHash(beatID string) string {
	in := beatHashInput{Shots: []DocumentShot{}, Assets: []beatHashAsset{}, Lines: []Line{}, Sequence: []DocumentSeqItem{}, Pace: []string{}, Units: []beatHashUnit{}}
	used := map[string]bool{}
	for _, s := range src.Storyboard.Shots {
		if s.BeatID != beatID {
			continue
		}
		s.FramePath = ""
		in.Shots = append(in.Shots, s)
		for _, r := range s.AssetRefs {
			used[r.AssetID] = true
		}
	}
	ids := make([]string, 0, len(used))
	for id := range used {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		h := beatHashAsset{AssetID: id, Parts: []string{}, States: []string{}}
		if a, ok := src.ManifestAsset(id); ok {
			for _, p := range a.Parts {
				h.Parts = append(h.Parts, p.Name)
			}
			for _, st := range a.States {
				h.States = append(h.States, st.StateID)
			}
		}
		in.Assets = append(in.Assets, h)
	}
	for _, l := range src.Lines {
		if BeatOfLine(l.ID) == beatID {
			in.Lines = append(in.Lines, l)
		}
	}
	for i, it := range src.Sequence.Sequence {
		if it.BeatID == beatID {
			in.Sequence = append(in.Sequence, it)
			if i+1 < len(src.Sequence.Sequence) && src.Sequence.Sequence[i+1].BeatID != beatID {
				in.Sequence = append(in.Sequence, src.Sequence.Sequence[i+1])
			}
		}
	}
	for _, p := range src.Concept.MotionLanguage.Pace {
		for _, k := range p.BeatKeys {
			if k == beatID {
				in.Pace = append(in.Pace, p.Pace)
			}
		}
	}
	for _, u := range src.Plan.Units {
		if u.BeatID == beatID {
			in.Units = append(in.Units, beatHashUnit{UnitID: u.UnitID, NarrationMinS: u.Duration.NarrationMinS, PlannedS: u.Duration.PlannedS})
		}
	}
	raw, _ := json.Marshal(in)
	return hashText(string(raw))
}

// unitShotCount counts the storyboard's shots of each unit.
func (src MotionSources) unitShotCount() map[string]int {
	out := map[string]int{}
	for _, s := range src.Storyboard.Shots {
		out[s.UnitID]++
	}
	return out
}

// planUnit returns the plan's unit by id.
func (src MotionSources) planUnit(id string) (DocumentUnit, bool) {
	for _, u := range src.Plan.Units {
		if u.UnitID == id {
			return u, true
		}
	}
	return DocumentUnit{}, false
}

// BuildMotionShots lays the shots out as the storyboard has them, keeping the
// AI and Creator part of every existing shot that is still there and copying the
// machine part (beat, unit, frame, lines) again. A new shot of a unit that has
// only that shot is given the unit's planned duration from step 9; a new shot
// of a unit with several shots starts at 0 until the AI or the Creator sets it.
func BuildMotionShots(src MotionSources, existing []MotionShot) []MotionShot {
	byID := map[string]MotionShot{}
	for _, s := range existing {
		byID[s.ShotID] = s
	}
	counts := src.unitShotCount()
	out := make([]MotionShot, 0, len(src.Storyboard.Shots))
	for _, sb := range src.Storyboard.Shots {
		s, ok := byID[sb.ShotID]
		if !ok {
			s = MotionShot{ShotID: sb.ShotID}
			if u, found := src.planUnit(sb.UnitID); found && counts[sb.UnitID] == 1 {
				s.DurationSeconds = u.Duration.PlannedS
			}
		}
		s.BeatID, s.UnitID, s.FramePath = sb.BeatID, sb.UnitID, sb.FramePath
		s.ScriptRefs = append([]string{}, sb.ScriptRefs...)
		s.Normalize()
		out = append(out, s)
	}
	return out
}

// BuildMotionTiming sums each unit's shots against its durations from step 9.
// Every plan unit is listed in plan order, with the shots the motion-spec has
// for it.
func BuildMotionTiming(src MotionSources, shots []MotionShot) MotionTiming {
	t := MotionTiming{Units: []MotionUnitTiming{}}
	byUnit := map[string]*MotionUnitTiming{}
	for _, u := range src.Plan.Units {
		t.Units = append(t.Units, MotionUnitTiming{UnitID: u.UnitID, BeatID: u.BeatID, ShotIDs: []string{},
			NarrationMinS: u.Duration.NarrationMinS, PlannedS: u.Duration.PlannedS})
		t.TotalPlannedSeconds += u.Duration.PlannedS
	}
	for i := range t.Units {
		byUnit[t.Units[i].UnitID] = &t.Units[i]
	}
	for _, s := range shots {
		t.TotalDurationSeconds += s.DurationSeconds
		if u, ok := byUnit[s.UnitID]; ok {
			u.ShotIDs = append(u.ShotIDs, s.ShotID)
			u.DurationSeconds += s.DurationSeconds
		}
	}
	for i := range t.Units {
		t.Units[i].DurationSeconds = Round1(t.Units[i].DurationSeconds)
	}
	t.TotalDurationSeconds, t.TotalPlannedSeconds = Round1(t.TotalDurationSeconds), Round1(t.TotalPlannedSeconds)
	return t
}
