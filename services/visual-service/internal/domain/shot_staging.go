package domain

import (
	"math"
	"sort"
)

// ExtraPlacement puts an asset the storyboard frame does not place at a free
// position of the frame vocabulary. Step 13 writes it on a motion-spec shot,
// step 16 on a shot's timeline.
type ExtraPlacement struct {
	AssetID  string `json:"asset_id"`
	Position string `json:"position"`
	Angle    string `json:"angle"`
	State    string `json:"state"`
}

// ShotStaging is one shot as the shot builder will stage it: the motion-spec
// actions, the storyboard frame's layout, and the parameters and extra
// placements written for the shot. Steps 13 and 16 run the same staging rules
// on it (StagingFindings), each filling it from its own sources.
type ShotStaging struct {
	// Shot gives the actions and their times.
	Shot MotionShot
	// Layout is the start of the shot as the storyboard frame lays it out.
	Layout ShotLayout
	// Kinds is the kind (backdrop …) of each asset of the storyboard.
	Kinds map[string]string
	// Types is the catalog type (human …) of each asset of the storyboard.
	Types map[string]string
	// Refs are the asset references of the storyboard shot.
	Refs []AssetRef
	// States are each asset's state ids in order, the first being the state
	// an asset is drawn in when nothing names one.
	States map[string][]string
	// Params returns an action's parameters, nil when it has none.
	Params func(actionID string) map[string]any
	// ExtraPlacements are the assets placed beyond the frame's own.
	ExtraPlacements []ExtraPlacement
}

// StagingRule names one staging rule.
type StagingRule string

// The staging rules, each reported by both steps at the same level.
const (
	// StagingUnsupportedBackdrop: an action moves a backdrop (error).
	StagingUnsupportedBackdrop StagingRule = "unsupported_backdrop"
	// StagingUnsupportedPartState: a state_change targets one part (error).
	StagingUnsupportedPartState StagingRule = "unsupported_part_state"
	// StagingUnsupportedPersonPart: an action moves one body part of a human
	// asset, which <Person> draws as a rig bone, not a <Part> (error).
	StagingUnsupportedPersonPart StagingRule = "unsupported_person_part"
	// StagingPlacement: an action's target is placed neither by the frame nor
	// by an extra placement (error).
	StagingPlacement StagingRule = "placement"
	// StagingPositionTaken: an extra placement takes a position another asset
	// already holds (error).
	StagingPositionTaken StagingRule = "position_taken"
	// StagingNotInShot: an extra placement names an asset outside the shot's
	// references (error).
	StagingNotInShot StagingRule = "not_in_shot"
	// StagingOverlap: two actions change the same property of the same asset
	// or part at overlapping times (error).
	StagingOverlap StagingRule = "overlap"
	// StagingOutOfFrame: a whole-asset translate leaves the asset's centre off
	// the stage without aiming off an edge (warning).
	StagingOutOfFrame StagingRule = "out_of_frame"
	// StagingStateSame: a state_change moves an asset to the state it is
	// already in (warning).
	StagingStateSame StagingRule = "state_same"
)

// Levels of a staging finding, the same strings as the check levels of
// steps 13 and 16.
const (
	StagingLevelError = "error"
	StagingLevelWarn  = "warning"
)

// StagingFacts are the values a step needs to word a staging finding; each
// rule fills the ones it names.
type StagingFacts struct {
	// AssetID is the action's target or the extra placement's asset.
	AssetID string
	// OtherAssetID is the asset already at Position (position_taken).
	OtherAssetID string
	// FirstActionID is the earlier of two overlapping actions (overlap).
	FirstActionID string
	// Part is the action's part ("" for the whole asset).
	Part string
	// Property is the property two overlapping actions both change.
	Property string
	// Position is the extra placement's position.
	Position string
	// State is the target state of a state_change (state_same).
	State string
	// X and Y are where the asset's centre ends, in stage pixels (out_of_frame).
	X, Y float64
	// From and To bound the overlap in seconds from the start of the shot.
	From, To float64
}

// StagingFinding is one staging rule a shot breaks. ActionID is "" for a
// finding about an extra placement.
type StagingFinding struct {
	Rule     StagingRule
	Level    string
	ActionID string
	Facts    StagingFacts
}

// StagingFindings runs the staging rules on one shot, in this order: for each
// action the unsupported and placement rules, then the extra placements, the
// overlaps, the out-of-frame translates and the repeated states.
func StagingFindings(st ShotStaging) []StagingFinding {
	out := []StagingFinding{}
	out = append(out, actionStagingFindings(st)...)
	out = append(out, extraPlacementFindings(st)...)
	out = append(out, overlapFindings(st)...)
	out = append(out, outOfFrameFindings(st)...)
	out = append(out, stateSameFindings(st)...)
	return out
}

// actionStagingFindings: the builder can stage each action (no backdrop, no
// state_change of one part, no body part of a human asset) and its target is
// placed.
func actionStagingFindings(st ShotStaging) []StagingFinding {
	out := []StagingFinding{}
	placed := map[string]bool{}
	for _, p := range st.Layout.Placements {
		placed[p.AssetID] = true
	}
	for _, e := range st.ExtraPlacements {
		placed[e.AssetID] = true
	}
	for _, a := range st.Shot.Actions {
		backdrop := st.Kinds[a.TargetAssetID] == AssetKindBackdrop
		facts := StagingFacts{AssetID: a.TargetAssetID, Part: a.Part}
		switch {
		case backdrop:
			out = append(out, StagingFinding{Rule: StagingUnsupportedBackdrop, Level: StagingLevelError, ActionID: a.ActionID, Facts: facts})
		case a.Type == MotionActionStateChange && a.Part != "":
			out = append(out, StagingFinding{Rule: StagingUnsupportedPartState, Level: StagingLevelError, ActionID: a.ActionID, Facts: facts})
		case IsPersonBodyPartOf(st.Types[a.TargetAssetID], a.Part):
			out = append(out, StagingFinding{Rule: StagingUnsupportedPersonPart, Level: StagingLevelError, ActionID: a.ActionID, Facts: facts})
		}
		if !backdrop && !placed[a.TargetAssetID] {
			out = append(out, StagingFinding{Rule: StagingPlacement, Level: StagingLevelError, ActionID: a.ActionID, Facts: facts})
		}
	}
	return out
}

// extraPlacementFindings: an extra placement takes a free position and names
// an asset of the shot's references.
func extraPlacementFindings(st ShotStaging) []StagingFinding {
	out := []StagingFinding{}
	taken := map[string]string{}
	for _, p := range st.Layout.Placements {
		taken[p.Position] = p.AssetID
	}
	for _, e := range st.ExtraPlacements {
		if other, ok := taken[e.Position]; ok {
			out = append(out, StagingFinding{Rule: StagingPositionTaken, Level: StagingLevelError,
				Facts: StagingFacts{AssetID: e.AssetID, Position: e.Position, OtherAssetID: other}})
		} else {
			taken[e.Position] = e.AssetID
		}
		if _, ok := RefState(st.Refs, e.AssetID); !ok {
			out = append(out, StagingFinding{Rule: StagingNotInShot, Level: StagingLevelError, Facts: StagingFacts{AssetID: e.AssetID}})
		}
	}
	return out
}

// animatedProperty is the property each action type changes, as the Creator reads it.
var animatedProperty = map[string]string{
	"translate": "vị trí", "scale": "cỡ", "rotate": "góc xoay", "fade_in": "độ mờ", "fade_out": "độ mờ",
	"deform": "biến dạng", MotionActionStateChange: "trạng thái",
}

// overlapFindings: two actions never change the same property of the same
// (asset, part) at overlapping times. Actions that only touch end to end do
// not overlap. The finding is on the later action of the pair.
func overlapFindings(st ShotStaging) []StagingFinding {
	out := []StagingFinding{}
	acts := st.Shot.Actions
	for i := 0; i < len(acts); i++ {
		for j := i + 1; j < len(acts); j++ {
			a, b := acts[i], acts[j]
			prop := animatedProperty[a.Type]
			if a.TargetAssetID != b.TargetAssetID || a.Part != b.Part || prop == "" || prop != animatedProperty[b.Type] {
				continue
			}
			s, e := math.Max(a.StartTimeSeconds, b.StartTimeSeconds), math.Min(a.EndTimeSeconds, b.EndTimeSeconds)
			if s >= e {
				continue
			}
			out = append(out, StagingFinding{Rule: StagingOverlap, Level: StagingLevelError, ActionID: b.ActionID,
				Facts: StagingFacts{AssetID: a.TargetAssetID, Part: a.Part, FirstActionID: a.ActionID, Property: prop, From: s, To: e}})
		}
	}
	return out
}

// sortedActions is the shot's actions that keep accepts, in time order.
func sortedActions(ms MotionShot, keep func(MotionAction) bool) []MotionAction {
	out := []MotionAction{}
	for _, a := range ms.Actions {
		if keep(a) {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartTimeSeconds < out[j].StartTimeSeconds })
	return out
}

// stagingParams returns an action's parameters, nil when the staging has none.
func stagingParams(st ShotStaging, actionID string) map[string]any {
	if st.Params == nil {
		return nil
	}
	return st.Params(actionID)
}

// startPositions is where each placed asset's centre is at the start of the
// shot, in stage pixels.
func startPositions(st ShotStaging) map[string][2]float64 {
	out := map[string][2]float64{}
	put := func(assetID, pos string) {
		if p, ok := stagePositions[pos]; ok {
			out[assetID] = [2]float64{p[0] * AnimationStageWidth, p[1] * AnimationStageHeight}
		}
	}
	for _, p := range st.Layout.Placements {
		put(p.AssetID, p.Position)
	}
	for _, e := range st.ExtraPlacements {
		if _, ok := out[e.AssetID]; !ok {
			put(e.AssetID, e.Position)
		}
	}
	return out
}

// outOfFrameFindings: after each whole-asset translate the asset's centre is
// on the stage, unless the translate sends it off an edge on purpose. After
// an off-stage target the centre is unknown until the next to_position.
func outOfFrameFindings(st ShotStaging) []StagingFinding {
	out := []StagingFinding{}
	centres := startPositions(st)
	for _, a := range sortedActions(st.Shot, func(a MotionAction) bool { return a.Type == "translate" && a.Part == "" }) {
		params := stagingParams(st, a.ActionID)
		if params == nil {
			continue
		}
		if to, ok := params["to_position"].(string); ok {
			if p, inFrame := stagePositions[to]; inFrame {
				centres[a.TargetAssetID] = [2]float64{p[0] * AnimationStageWidth, p[1] * AnimationStageHeight}
			} else {
				delete(centres, a.TargetAssetID)
			}
			continue
		}
		by, _ := params["by"].(map[string]any)
		c, known := centres[a.TargetAssetID]
		dx, okX := by["dx"].(float64)
		dy, okY := by["dy"].(float64)
		if !known || !okX || !okY {
			continue
		}
		c = [2]float64{c[0] + dx, c[1] + dy}
		centres[a.TargetAssetID] = c
		if c[0] < 0 || c[0] > AnimationStageWidth || c[1] < 0 || c[1] > AnimationStageHeight {
			out = append(out, StagingFinding{Rule: StagingOutOfFrame, Level: StagingLevelWarn, ActionID: a.ActionID,
				Facts: StagingFacts{AssetID: a.TargetAssetID, X: c[0], Y: c[1]}})
		}
	}
	return out
}

// startState is the state an asset is drawn in at the start of the shot: the
// state the frame or the extra placement gives it, then the state of its
// reference, then its first state.
func startState(st ShotStaging, assetID string) string {
	for _, p := range st.Layout.Placements {
		if p.AssetID == assetID && p.State != "" {
			return p.State
		}
	}
	for _, e := range st.ExtraPlacements {
		if e.AssetID == assetID && e.State != "" {
			return e.State
		}
	}
	if s, ok := RefState(st.Refs, assetID); ok && s != "" {
		return s
	}
	if states := st.States[assetID]; len(states) > 0 {
		return states[0]
	}
	return ""
}

// stateSameFindings: a state_change moves the asset to a state it is not
// already in.
func stateSameFindings(st ShotStaging) []StagingFinding {
	out := []StagingFinding{}
	current := map[string]string{}
	for _, a := range sortedActions(st.Shot, func(a MotionAction) bool { return a.Type == MotionActionStateChange && a.Part == "" }) {
		state, ok := current[a.TargetAssetID]
		if !ok {
			state = startState(st, a.TargetAssetID)
		}
		if a.ToState != "" && a.ToState == state {
			out = append(out, StagingFinding{Rule: StagingStateSame, Level: StagingLevelWarn, ActionID: a.ActionID,
				Facts: StagingFacts{AssetID: a.TargetAssetID, State: a.ToState}})
		}
		current[a.TargetAssetID] = a.ToState
	}
	return out
}
