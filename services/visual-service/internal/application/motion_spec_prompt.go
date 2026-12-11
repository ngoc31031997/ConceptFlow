package application

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"visual/internal/domain"
)

// The variables of the motion_spec_beat prompt, built from the inputs the
// draft pins and the draft itself. An empty variable prints none; {{current}}
// with nothing written prints "(chưa có)". Seconds are written as JSON numbers
// (decimal point, no trailing zero), the way the AI must write them back.

func motionSeconds(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func motionJSONText(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(raw)
}

func linesOrNone(lines []string) string {
	if len(lines) == 0 {
		return none
	}
	return strings.Join(lines, "\n")
}

func blocksOrNone(blocks []string) string {
	if len(blocks) == 0 {
		return none
	}
	return strings.Join(blocks, "\n\n")
}

// motionVars fills every variable of the prompt for one beat of the draft.
func motionVars(rec MotionRecord, src domain.MotionSources, beat, note string) map[string]string {
	idx := rec.Doc.BeatShots(beat)
	return map[string]string{
		"motion_language": motionLanguageLines(src.Concept.MotionLanguage),
		"pace":            motionPaceText(src.Concept.MotionLanguage, beat),
		"lines":           motionLinesText(src, beat),
		"units":           motionUnitsText(src, beat),
		"assets":          motionAssetsText(src, beat),
		"shots":           motionShotsText(rec.Doc, src, beat),
		"prev_shot":       motionPrevShotText(rec.Doc, idx),
		"next_shot":       motionNextShotText(rec.Doc, src, idx),
		"current":         motionCurrentText(rec, beat, idx),
		"creator_fields":  motionCreatorFieldsText(rec, idx),
		"note":            orNone(note),
	}
}

// motionLanguageLines writes the whole motion language: its rules, then how
// characters move and the worked examples a motion writer follows.
func motionLanguageLines(m domain.MotionLanguage) string {
	out := motionLanguageRuleLines(m)
	out = appendLabelled(out, "chuyển động nhân vật", []string{m.CharacterMotion})
	out = appendLabelled(out, "ví dụ", m.Examples)
	return linesOrNone(out)
}

// motionLanguageRuleLines lists the rules of the motion language a cut is
// judged by: its principles, the transitions it prefers and what it avoids.
func motionLanguageRuleLines(m domain.MotionLanguage) []string {
	var out []string
	out = appendLabelled(out, "nguyên tắc", m.Principles)
	out = appendLabelled(out, "chuyển cảnh ưa dùng", m.PreferredTransitions)
	return appendLabelled(out, "tránh", m.Avoid)
}

// appendLabelled adds one "label: a; b" line of the non-blank items, or
// nothing when every item is blank.
func appendLabelled(out []string, label string, items []string) []string {
	var kept []string
	for _, s := range items {
		if s = strings.TrimSpace(s); s != "" {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return out
	}
	return append(out, label+": "+strings.Join(kept, "; "))
}

func motionPaceText(m domain.MotionLanguage, beat string) string {
	var out []string
	for _, p := range m.Pace {
		for _, k := range p.BeatKeys {
			if k == beat && strings.TrimSpace(p.Pace) != "" {
				out = append(out, p.Pace)
				break
			}
		}
	}
	return linesOrNone(out)
}

func motionLinesText(src domain.MotionSources, beat string) string {
	var out []string
	for _, l := range src.Lines {
		if domain.BeatOfLine(l.ID) == beat {
			out = append(out, l.ID+" — "+l.Text)
		}
	}
	return linesOrNone(out)
}

// seqItemOf returns the locked sequence's item of a plan unit.
func seqItemOf(src domain.MotionSources, unitID string) (domain.DocumentSeqItem, bool) {
	for _, it := range src.Sequence.Sequence {
		if it.UnitID == unitID {
			return it, true
		}
	}
	return domain.DocumentSeqItem{}, false
}

func seqTransitionText(t *domain.Transition) string {
	if t == nil {
		return "unit đầu video"
	}
	return t.Type + ": " + t.Description
}

func motionUnitsText(src domain.MotionSources, beat string) string {
	var out []string
	for _, u := range src.Plan.Units {
		if u.BeatID != beat {
			continue
		}
		var shots []string
		for _, s := range src.Storyboard.Shots {
			if s.UnitID == u.UnitID {
				shots = append(shots, s.ShotID)
			}
		}
		line := fmt.Sprintf("%s — narration_min_s %s — planned_s %s — shot %s", u.UnitID,
			motionSeconds(u.Duration.NarrationMinS), motionSeconds(u.Duration.PlannedS), orNone(strings.Join(shots, ", ")))
		seq := "chuỗi hình: " + none
		if it, ok := seqItemOf(src, u.UnitID); ok {
			seq = fmt.Sprintf("chuỗi hình: %s · nhịp %s (%s): %s · chuyển cảnh từ unit trước: %s",
				it.PurposeInFlow, it.Pacing.Name, it.Pacing.Tempo, it.Pacing.Description, seqTransitionText(it.TransitionFromPrevious))
		}
		out = append(out, line+"\n"+seq)
	}
	return linesOrNone(out)
}

func motionAssetsText(src domain.MotionSources, beat string) string {
	seen := map[string]bool{}
	var blocks []string
	for _, s := range src.Storyboard.Shots {
		if s.BeatID != beat {
			continue
		}
		for _, r := range s.AssetRefs {
			if seen[r.AssetID] {
				continue
			}
			seen[r.AssetID] = true
			a, ok := src.ManifestAsset(r.AssetID)
			if !ok {
				blocks = append(blocks, r.AssetID+" — không có trong asset-manifest")
				continue
			}
			parts := make([]string, 0, len(a.Parts))
			for _, p := range a.Parts {
				parts = append(parts, p.Name+" · "+p.Pivot)
			}
			states := make([]string, 0, len(a.States))
			for _, st := range a.States {
				states = append(states, st.StateID+" — "+st.Description)
			}
			blocks = append(blocks, fmt.Sprintf("%s — %s — %s/%s\nbộ phận: %s\ntrạng thái: %s",
				a.AssetID, a.Name, a.Group, a.Type, orNone(strings.Join(parts, "; ")), orNone(strings.Join(states, "; "))))
		}
	}
	return blocksOrNone(blocks)
}

func compositionText(c domain.ShotComposition) string {
	var parts []string
	place := func(what, pos, angle string) {
		if strings.TrimSpace(what) == "" {
			return
		}
		s := what
		if pos != "" {
			s += " @ " + pos
		}
		if angle != "" {
			s += " (" + angle + ")"
		}
		parts = append(parts, s)
	}
	place(c.Subject, c.SubjectPosition, c.SubjectAngle)
	place(c.MainObject, c.MainObjectPosition, c.MainObjectAngle)
	if c.CameraView != "" {
		parts = append(parts, "góc máy "+c.CameraView)
	}
	return strings.Join(parts, " · ")
}

func motionShotsText(doc domain.MotionSpec, src domain.MotionSources, beat string) string {
	var blocks []string
	for _, s := range src.Storyboard.Shots {
		if s.BeatID != beat {
			continue
		}
		lines := []string{fmt.Sprintf("%s — %s — câu %s — mục đích: %s", s.ShotID, s.UnitID, orNone(strings.Join(s.ScriptRefs, ", ")), s.ShotPurpose)}
		if c := compositionText(s.Composition); c != "" {
			lines = append(lines, "bố cục: "+c)
		}
		lines = append(lines, "hành động trong khung: "+s.ActionSummary)
		refs := make([]string, 0, len(s.AssetRefs))
		for _, r := range s.AssetRefs {
			st := r.State
			if st == "" {
				st = "—"
			}
			refs = append(refs, r.AssetID+":"+st)
		}
		lines = append(lines, "tài sản: "+orNone(strings.Join(refs, ", ")))
		var notes []string
		for _, n := range s.Notes {
			if n = strings.TrimSpace(n); n != "" {
				notes = append(notes, n)
			}
		}
		if len(notes) > 0 {
			lines = append(lines, "notes: "+strings.Join(notes, "; "))
		}
		dur := "chưa đặt"
		if i := doc.Shot(s.ShotID); i >= 0 && doc.Shots[i].DurationSeconds != 0 {
			dur = motionSeconds(doc.Shots[i].DurationSeconds)
		}
		lines = append(lines, "thời lượng hiện có: "+dur)
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return blocksOrNone(blocks)
}

func motionPrevShotText(doc domain.MotionSpec, idx []int) string {
	if len(idx) == 0 || idx[0] == 0 {
		return none
	}
	s := doc.Shots[idx[0]-1]
	if !s.HasMotion() {
		return fmt.Sprintf("%s — %s — chưa có chuyển động", s.ShotID, s.UnitID)
	}
	acts := make([]string, 0, len(s.Actions))
	for _, a := range s.Actions {
		target := a.TargetAssetID
		if a.Part != "" {
			target += "." + a.Part
		}
		acts = append(acts, fmt.Sprintf("%s %s %s %s–%s: %s", a.ActionID, a.Type, target,
			motionSeconds(a.StartTimeSeconds), motionSeconds(a.EndTimeSeconds), a.Description))
	}
	out := "chuyển cảnh ra: " + none
	if t := s.TransitionOut; t != nil {
		out = "chuyển cảnh ra: " + t.Type + " " + motionSeconds(t.DurationSeconds)
	}
	return strings.Join([]string{
		fmt.Sprintf("%s — %s — thời lượng %s", s.ShotID, s.UnitID, motionSeconds(s.DurationSeconds)),
		"trạng thái cuối: " + motionJSONText(s.EndState),
		"hành động: " + orNone(strings.Join(acts, "; ")),
		out,
	}, "\n")
}

func motionNextShotText(doc domain.MotionSpec, src domain.MotionSources, idx []int) string {
	if len(idx) == 0 || idx[len(idx)-1]+1 >= len(doc.Shots) {
		return "không có (beat cuối video)"
	}
	s := doc.Shots[idx[len(idx)-1]+1]
	trans := none
	if it, ok := seqItemOf(src, s.UnitID); ok {
		trans = seqTransitionText(it.TransitionFromPrevious)
	}
	start := "trạng thái đầu: chưa có chuyển động"
	if s.HasMotion() || len(s.StartState) > 0 {
		start = "trạng thái đầu: " + motionJSONText(s.StartState)
	}
	return strings.Join([]string{
		s.ShotID + " — " + s.UnitID,
		"chuyển cảnh từ unit trước (chuỗi hình): " + trans,
		start,
	}, "\n")
}

func motionCurrentText(rec MotionRecord, beat string, idx []int) string {
	_, hashed := rec.InputRefs.Beats[beat]
	if !hashed && !beatHasMotion(rec.Doc, beat) {
		return "(chưa có)"
	}
	shots := make([]domain.MotionProposal, 0, len(idx))
	for _, i := range idx {
		s := rec.Doc.Shots[i]
		shots = append(shots, domain.MotionProposal{ShotID: s.ShotID, IsStatic: s.IsStatic, DurationSeconds: s.DurationSeconds,
			StartState: s.StartState, Actions: s.Actions, EndState: s.EndState, NarrationSync: s.NarrationSync,
			TransitionOut: s.TransitionOut, TechnicalRisks: s.TechnicalRisks})
	}
	return motionJSONText(struct {
		Shots []domain.MotionProposal `json:"shots"`
	}{shots})
}

func motionCreatorFieldsText(rec MotionRecord, idx []int) string {
	mine := map[string]bool{}
	for _, i := range idx {
		mine[rec.Doc.Shots[i].ShotID] = true
	}
	var out []string
	for _, p := range rec.CreatorFields {
		if i := strings.IndexByte(p, '.'); i > 0 && mine[p[:i]] {
			out = append(out, p)
		}
	}
	return orNone(strings.Join(out, ", "))
}
