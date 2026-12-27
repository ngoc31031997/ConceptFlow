package application

import (
	"fmt"
	"sort"
	"strings"

	"visual/internal/domain"
)

// The variables of the shot_timeline prompt. Every variable is filled, an
// empty one with "(không có)". Numbers are written as JSON numbers (decimal
// point), the form the parser reads back. {{stage}}, {{positions}} and
// {{param_table}} come from the domain's timeline vocabulary, the same bounds
// the parser checks.

// shotTimelineVars fills every variable of the prompt for shot sh of the draft.
func shotTimelineVars(st *AnimationProductionState, sh domain.MotionShot, note string) map[string]string {
	src := st.built.sources
	frame, _ := storyboardShot(src.Storyboard, sh.ShotID)
	assets := map[string]domain.DocumentAsset{}
	for _, a := range src.Storyboard.Assets {
		assets[a.AssetID] = a
	}
	ids := domain.ShotAssetIDs(sh, frame.AssetRefs)
	return map[string]string{
		"stage":          domain.TimelineStageText(),
		"positions":      domain.TimelinePositionsText(),
		"param_table":    domain.TimelineParamTableText(),
		"shot":           timelineShotText(sh),
		"frame":          timelineFrameText(frame, assets),
		"assets":         timelineAssetsText(ids, assets, src.AssetProduction),
		"previous_shot":  timelinePreviousText(st, sh, ids),
		"creator_fields": timelineKeptText(st.built.rows[sh.ShotID], st.keptTimelineFields(sh)),
		"note":           orNone(note),
	}
}

// stateText writes a free-form state as k=v pairs in key order.
func stateText(m map[string]any) string {
	if len(m) == 0 {
		return none
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v, ok := m[k].(string)
		if !ok {
			v = motionJSONText(m[k])
		}
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "; ")
}

func actionTarget(a domain.MotionAction) string {
	if a.Part != "" {
		return a.TargetAssetID + "." + a.Part
	}
	return a.TargetAssetID
}

func timelineShotText(sh domain.MotionShot) string {
	static := "không tĩnh"
	if sh.IsStatic {
		static = "tĩnh"
	}
	lines := []string{
		fmt.Sprintf("%s — beat %s — %s — %s s — %s", sh.ShotID, sh.BeatID, sh.UnitID, motionSeconds(sh.DurationSeconds), static),
		"trạng thái đầu: " + stateText(sh.StartState),
		"trạng thái cuối: " + stateText(sh.EndState),
	}
	if len(sh.Actions) == 0 {
		lines = append(lines, "action: "+none)
	}
	for _, a := range sh.Actions {
		toState := a.ToState
		if toState == "" {
			toState = "–"
		}
		lines = append(lines, fmt.Sprintf("%s — %s — %s — %s–%s s — %s — %s — %s", a.ActionID, a.Type, actionTarget(a),
			motionSeconds(a.StartTimeSeconds), motionSeconds(a.EndTimeSeconds), a.Easing, toState, orNone(a.Description)))
	}
	return strings.Join(lines, "\n")
}

var placementRoleNames = map[string]string{domain.PlacementSubject: "chủ thể", domain.PlacementMain: "vật chính"}

// freeFrameCells are the frame cells of the position vocabulary no placement
// of the layout takes, in vocabulary order.
func freeFrameCells(layout domain.ShotLayout) []string {
	taken := map[string]bool{}
	for _, p := range layout.Placements {
		taken[p.Position] = true
	}
	free := []string{}
	for _, pos := range domain.ShotPositions {
		if !taken[pos] {
			free = append(free, pos)
		}
	}
	return free
}

func timelineFrameText(frame domain.DocumentShot, assets map[string]domain.DocumentAsset) string {
	if frame.ShotID == "" {
		return none
	}
	layout := domain.ShotFrameLayout(frame, assets)
	lines := []string{"cỡ khung: " + orNone(layout.CameraView)}
	for _, p := range layout.Placements {
		lines = append(lines, fmt.Sprintf("%s — %s — %s — %s — %s", placementRoleNames[p.Role], p.AssetID, orNone(p.Position),
			orNone(p.Angle), orNone(p.State)))
	}
	if len(layout.Placements) == 0 {
		lines = append(lines, "tài sản đã đặt: "+none)
	}
	lines = append(lines, "ô còn trống: "+orNone(strings.Join(freeFrameCells(layout), ", ")))
	for _, l := range layout.Labels {
		lines = append(lines, fmt.Sprintf("nhãn %q bám %s", l.Text, orNone(l.Target)))
	}
	if len(layout.Labels) == 0 {
		lines = append(lines, "nhãn: "+none)
	}
	if layout.BackgroundAssetID != "" {
		lines = append(lines, "nền: "+layout.BackgroundAssetID)
	} else {
		lines = append(lines, "nền: không có tài sản nền (màu nền của khung)")
	}
	refs := make([]string, 0, len(frame.AssetRefs))
	for _, r := range frame.AssetRefs {
		state := r.State
		if state == "" {
			state = "trạng thái đầu"
		}
		refs = append(refs, fmt.Sprintf("%s (%s)", r.AssetID, state))
	}
	lines = append(lines, "tài sản của shot ở storyboard: "+orNone(strings.Join(refs, ", ")))
	return strings.Join(lines, "\n")
}

func timelineAssetsText(ids []string, assets map[string]domain.DocumentAsset, prod domain.AssetProduction) string {
	produced := map[string]domain.ProductionAsset{}
	for _, a := range prod.Assets {
		produced[a.AssetID] = a
	}
	blocks := make([]string, 0, len(ids))
	for _, id := range ids {
		a, p := assets[id], produced[id]
		name := p.Name
		if name == "" {
			name = a.Name
		}
		head := fmt.Sprintf("%s — %s — %s/%s — %s", id, orNone(name), orNone(a.Type), orNone(a.Kind), orNone(a.Tier))
		if a.Kind == domain.AssetKindBackdrop {
			head += " — nền"
		}
		parts := make([]string, 0, len(a.Articulation))
		for _, ar := range a.Articulation {
			parts = append(parts, fmt.Sprintf("%s (%s)", ar.Part, orNone(ar.Pivot)))
		}
		states := p.States
		if len(states) == 0 {
			for _, s := range a.States {
				states = append(states, s.StateID)
			}
		}
		block := []string{head,
			"bộ phận: " + orNone(strings.Join(parts, ", ")),
			"trạng thái: " + orNone(strings.Join(states, ", ")),
			"góc vẽ: " + orNone(strings.Join(a.Views, ", ")),
		}
		if a.Type == domain.AssetTypeHuman {
			block = append(block, attachablePartsLine())
		}
		blocks = append(blocks, strings.Join(block, "\n"))
	}
	return blocksOrNone(blocks)
}

// timelinePreviousText is the saved parameters of the shot just before sh in
// the motion-spec, for the assets sh also has.
func timelinePreviousText(st *AnimationProductionState, sh domain.MotionShot, ids []string) string {
	shots := st.built.sources.Motion.Shots
	var prev *domain.MotionShot
	for i := range shots {
		if shots[i].ShotID == sh.ShotID {
			if i > 0 {
				prev = &shots[i-1]
			}
			break
		}
	}
	if prev == nil {
		return none
	}
	shared := map[string]bool{}
	for _, id := range ids {
		shared[id] = true
	}
	row := st.built.rows[prev.ShotID]
	var lines []string
	for _, a := range prev.Actions {
		params := row.Timeline.Params(a.ActionID)
		if params == nil || !shared[a.TargetAssetID] {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s — %s — %s — %s — %s–%s s — %s", prev.ShotID, a.ActionID, a.Type, actionTarget(a),
			motionSeconds(a.StartTimeSeconds), motionSeconds(a.EndTimeSeconds), motionJSONText(params)))
	}
	for _, e := range row.Timeline.ExtraPlacements {
		if shared[e.AssetID] {
			label := "đặt thêm"
			if e.AttachTo != nil {
				label += " gắn vào " + e.AttachTo.AssetID
			}
			lines = append(lines, fmt.Sprintf("%s — %s — %s — %s", prev.ShotID, label, e.AssetID, motionJSONText(e)))
		}
	}
	return linesOrNone(lines)
}

// timelineKeptText names each timeline field the AI turn keeps (the
// Creator's and, on a turn that only fills what is missing, the ones step 13
// wrote) with its value now.
func timelineKeptText(row domain.ShotProduction, fields []string) string {
	var lines []string
	for _, f := range fields {
		switch {
		case f == creatorFieldExtraPlacements:
			lines = append(lines, f+" = "+motionJSONText(row.Timeline.Normalized().ExtraPlacements))
		case strings.HasSuffix(f, creatorFieldParamsSuffix):
			if params := row.Timeline.Params(strings.TrimSuffix(f, creatorFieldParamsSuffix)); params != nil {
				lines = append(lines, f+" = "+motionJSONText(params))
			}
		}
	}
	return linesOrNone(lines)
}
