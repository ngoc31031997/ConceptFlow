package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Reasons an action's params from the AI are dropped before any table rule.
const (
	paramIssueMissing   = "AI không ghi params"
	paramIssueNotObject = "params không phải object"
	paramIssueEmpty     = "params rỗng"
)

// motionReplyAction is one action as the AI writes it. It has no action_id:
// the machine numbers actions, so a reply that carries the key at all, even
// empty, is refused by the strict decoding. Params stay raw, so their content
// is read on its own (readReplyParams) and never refuses the reply.
type motionReplyAction struct {
	TargetAssetID    string          `json:"target_asset_id"`
	Type             string          `json:"type"`
	Description      string          `json:"description"`
	StartTimeSeconds float64         `json:"start_time_seconds"`
	EndTimeSeconds   float64         `json:"end_time_seconds"`
	Easing           string          `json:"easing"`
	Part             string          `json:"part"`
	ToState          string          `json:"to_state"`
	Params           json.RawMessage `json:"params"`
}

// motionReplyShot is one shot of the reply: the AI/Creator part of a shot and
// nothing the machine writes (beat, unit, frame, lines).
type motionReplyShot struct {
	ShotID          string              `json:"shot_id"`
	IsStatic        bool                `json:"is_static"`
	DurationSeconds float64             `json:"duration_seconds"`
	StartState      map[string]any      `json:"start_state"`
	Actions         []motionReplyAction `json:"actions"`
	EndState        map[string]any      `json:"end_state"`
	NarrationSync   []SyncMark          `json:"narration_sync"`
	TransitionOut   *ShotTransition     `json:"transition_out"`
	TechnicalRisks  []string            `json:"technical_risks"`
	ExtraPlacements []json.RawMessage   `json:"extra_placements"`
}

type motionReply struct {
	Shots []motionReplyShot `json:"shots"`
}

// ParseMotionReply reads the AI's reply for one beat into proposals. An
// unknown key at any level outside an action's params (action_id among them),
// a wrong type, trailing data or a reply without shots is ErrUnreadableReply,
// and so is an extra placement with both or neither of position and
// attach_to, or an attach_to side outside AttachSides.
// An action's params are read on their own: missing, null, not an object,
// empty, or not fitting the table of the action's type and part, they become
// {} and the reason goes into the proposal's ParamIssues; the reply is kept.
// Whether the proposals are exactly the beat's shots and have the right shape
// is checked when they are merged.
func ParseMotionReply(raw []byte) ([]MotionProposal, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var r motionReply
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnreadableReply, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%w: có dữ liệu thừa sau khối JSON", ErrUnreadableReply)
	}
	if len(r.Shots) == 0 {
		return nil, fmt.Errorf("%w: không có shot nào", ErrUnreadableReply)
	}
	out := make([]MotionProposal, 0, len(r.Shots))
	for _, s := range r.Shots {
		var extras []ExtraPlacement
		if s.ExtraPlacements != nil {
			extras = make([]ExtraPlacement, 0, len(s.ExtraPlacements))
		}
		for i, item := range s.ExtraPlacements {
			e, err := readReplyExtraPlacement(item, false)
			if err != nil {
				return nil, fmt.Errorf("%w: %s · extra_placements[%d]: %v", ErrUnreadableReply, s.ShotID, i, err)
			}
			extras = append(extras, e)
		}
		p := MotionProposal{ShotID: s.ShotID, IsStatic: s.IsStatic, DurationSeconds: s.DurationSeconds,
			StartState: s.StartState, EndState: s.EndState, NarrationSync: s.NarrationSync,
			TransitionOut: s.TransitionOut, TechnicalRisks: s.TechnicalRisks, ExtraPlacements: extras,
			Actions: make([]MotionAction, 0, len(s.Actions)), ParamIssues: map[int]string{}}
		for i, a := range s.Actions {
			params, why := readReplyParams(a.Params, a.Type, a.Part)
			if why != "" {
				p.ParamIssues[i] = why
			}
			p.Actions = append(p.Actions, MotionAction{TargetAssetID: a.TargetAssetID, Type: a.Type, Description: a.Description,
				StartTimeSeconds: a.StartTimeSeconds, EndTimeSeconds: a.EndTimeSeconds, Easing: a.Easing, Part: a.Part, ToState: a.ToState,
				Params: params})
		}
		out = append(out, p)
	}
	return out, nil
}

// readReplyParams reads the params the AI wrote for an action of the type and
// part. It returns them when they fit the table, else {} and why not.
func readReplyParams(raw json.RawMessage, actionType, part string) (map[string]any, string) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return map[string]any{}, paramIssueMissing
	}
	var params map[string]any
	if t[0] != '{' || json.Unmarshal(t, &params) != nil {
		return map[string]any{}, paramIssueNotObject
	}
	if len(params) == 0 {
		return map[string]any{}, paramIssueEmpty
	}
	if why := TrackParamsProblem(actionType, part, params); why != "" {
		return map[string]any{}, why
	}
	return params, ""
}
