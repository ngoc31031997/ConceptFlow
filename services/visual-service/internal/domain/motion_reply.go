package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// motionReplyAction is one action as the AI writes it. It has no action_id:
// the machine numbers actions, so a reply that carries the key at all, even
// empty, is refused by the strict decoding.
type motionReplyAction struct {
	TargetAssetID    string  `json:"target_asset_id"`
	Type             string  `json:"type"`
	Description      string  `json:"description"`
	StartTimeSeconds float64 `json:"start_time_seconds"`
	EndTimeSeconds   float64 `json:"end_time_seconds"`
	Easing           string  `json:"easing"`
	Part             string  `json:"part"`
	ToState          string  `json:"to_state"`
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
}

type motionReply struct {
	Shots []motionReplyShot `json:"shots"`
}

// ParseMotionReply reads the AI's reply for one beat into proposals. An
// unknown key at any level (action_id among them), a wrong type, trailing data
// or a reply without shots is ErrUnreadableReply. Whether the proposals are
// exactly the beat's shots and have the right shape is checked when they are
// merged.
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
		p := MotionProposal{ShotID: s.ShotID, IsStatic: s.IsStatic, DurationSeconds: s.DurationSeconds,
			StartState: s.StartState, EndState: s.EndState, NarrationSync: s.NarrationSync,
			TransitionOut: s.TransitionOut, TechnicalRisks: s.TechnicalRisks, Actions: make([]MotionAction, 0, len(s.Actions))}
		for _, a := range s.Actions {
			p.Actions = append(p.Actions, MotionAction{TargetAssetID: a.TargetAssetID, Type: a.Type, Description: a.Description,
				StartTimeSeconds: a.StartTimeSeconds, EndTimeSeconds: a.EndTimeSeconds, Easing: a.Easing, Part: a.Part, ToState: a.ToState})
		}
		out = append(out, p)
	}
	return out, nil
}
