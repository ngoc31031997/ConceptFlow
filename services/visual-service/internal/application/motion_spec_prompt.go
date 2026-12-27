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
// {{stage}}, {{positions}} and {{param_table}} are the words of step 16's
// shot_timeline prompt, and the frame of each shot is laid out by the shot
// builder's ShotFrameLayout, so both steps tell the AI the same stage.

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
		"stage":           domain.TimelineStageText(),
		"positions":       domain.TimelinePositionsText(),
		"param_table":     domain.TimelineParamTableText(),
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

// motionAssetsText is every asset of the beat's shots as the pinned
// asset-manifest has it: whether it is a backdrop, the names of its parts, its
// state ids and the views an extra placement's angle may name. Part pivots and
// state descriptions are left out: an action only names a part or a state id,
// the renderer turns a part around the pivot of the drawing, and the storyboard
// frame already says which state each shot starts in. Leaving them out keeps the
// prompt of a beat with many assets within what a chat channel accepts.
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
				parts = append(parts, p.Name)
			}
			states := make([]string, 0, len(a.States))
			for _, st := range a.States {
				states = append(states, st.StateID)
			}
			head := fmt.Sprintf("%s — %s — %s/%s", a.AssetID, a.Name, a.Group, a.Type)
			if a.Kind == domain.AssetKindBackdrop {
				head += " — nền"
			}
			block := fmt.Sprintf("%s\nbộ phận: %s\ntrạng thái: %s\ngóc vẽ: %s",
				head, orNone(strings.Join(parts, "; ")), orNone(strings.Join(states, "; ")), orNone(strings.Join(a.Views, ", ")))
			if a.Type == domain.AssetTypeHuman {
				block += "\n" + attachablePartsLine()
			}
			blocks = append(blocks, block)
		}
	}
	return blocksOrNone(blocks)
}

// compositionText writes the storyboard frame's composition on one line.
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

// motionFrameLines are the lines of a shot's storyboard frame as the shot
// builder stages it (ShotFrameLayout): the camera view, each placed asset with
// its role, position, angle and state, the free frame cells and the backdrop.
func motionFrameLines(frame domain.DocumentShot, assets map[string]domain.DocumentAsset) []string {
	layout := domain.ShotFrameLayout(frame, assets)
	lines := []string{"khung: cỡ " + orNone(layout.CameraView)}
	for _, p := range layout.Placements {
		lines = append(lines, fmt.Sprintf("đã đặt: %s — %s — %s — %s — %s", placementRoleNames[p.Role], p.AssetID, orNone(p.Position),
			orNone(p.Angle), orNone(p.State)))
	}
	if len(layout.Placements) == 0 {
		lines = append(lines, "đã đặt: "+none)
	}
	lines = append(lines, "ô còn trống: "+orNone(strings.Join(freeFrameCells(layout), ", ")))
	if layout.BackgroundAssetID != "" {
		return append(lines, "nền: "+layout.BackgroundAssetID)
	}
	return append(lines, "nền: không có tài sản nền")
}

func motionShotsText(doc domain.MotionSpec, src domain.MotionSources, beat string) string {
	assets := map[string]domain.DocumentAsset{}
	for _, a := range src.Storyboard.Assets {
		assets[a.AssetID] = a
	}
	var blocks []string
	for _, s := range src.Storyboard.Shots {
		if s.BeatID != beat {
			continue
		}
		lines := []string{fmt.Sprintf("%s — %s — câu %s — mục đích: %s", s.ShotID, s.UnitID, orNone(strings.Join(s.ScriptRefs, ", ")), s.ShotPurpose)}
		lines = append(lines, motionFrameLines(s, assets)...)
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

// motionPrevShotText is the stored motion of the shot just before the beat,
// with each action's params and the shot's extra placements.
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
		params := "(chưa có)"
		if a.HasParams() {
			params = motionJSONText(a.Params)
		}
		acts = append(acts, fmt.Sprintf("%s %s %s %s–%s: %s · params %s", a.ActionID, a.Type, actionTarget(a),
			motionSeconds(a.StartTimeSeconds), motionSeconds(a.EndTimeSeconds), a.Description, params))
	}
	extra := make([]string, 0, len(s.ExtraPlacements))
	for _, e := range s.ExtraPlacements {
		angle, state := e.Angle, e.State
		if angle == "" {
			angle = "góc đầu"
		}
		if state == "" {
			state = "trạng thái của shot"
		}
		extra = append(extra, extraPlacementText(e, angle, state))
	}
	out := "chuyển cảnh ra: " + none
	if t := s.TransitionOut; t != nil {
		out = "chuyển cảnh ra: " + t.Type + " " + motionSeconds(t.DurationSeconds)
	}
	return strings.Join([]string{
		fmt.Sprintf("%s — %s — thời lượng %s", s.ShotID, s.UnitID, motionSeconds(s.DurationSeconds)),
		"trạng thái cuối: " + motionJSONText(s.EndState),
		"hành động: " + orNone(strings.Join(acts, "; ")),
		"đặt thêm: " + orNone(strings.Join(extra, "; ")),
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
			TransitionOut: s.TransitionOut, TechnicalRisks: s.TechnicalRisks, ExtraPlacements: s.ExtraPlacements})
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

// attachSideLabels name the side of an attached asset against its target.
var attachSideLabels = map[string]string{
	"on": "đè lên", "above": "phía trên", "below": "phía dưới", "left": "bên trái", "right": "bên phải",
}

// attachablePartsLine lists the body part words a human asset accepts as the
// part of an attach_to; they only attach, the body part does not move alone.
func attachablePartsLine() string {
	return "chỗ gắn được (chỉ để gắn, không cử động riêng): " + strings.Join(domain.PersonBodyWords(), ", ")
}

// attachTargetText says what an attached placement is attached to: the part
// in quotes so it is copied character for character, or the whole target.
func attachTargetText(a *domain.ExtraAttach) string {
	what := "cả " + a.AssetID
	if a.Part != "" {
		what = "“" + a.Part + "” của " + a.AssetID
	}
	side := attachSideLabels[a.Side]
	if side == "" {
		side = a.Side
	}
	return "gắn vào " + what + ", " + side
}

// extraPlacementText writes one extra placement of a shot: its cell, or what
// it is attached to, then its angle and state.
func extraPlacementText(e domain.ExtraPlacement, angle, state string) string {
	if e.AttachTo != nil {
		return fmt.Sprintf("%s %s (%s, %s)", e.AssetID, attachTargetText(e.AttachTo), angle, state)
	}
	return fmt.Sprintf("%s @ %s (%s, %s)", e.AssetID, e.Position, angle, state)
}
