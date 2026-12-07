package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Keys of the shot_timeline reply: the reply carries only the parameters and
// the extra placements; every other field of a track comes from the pinned
// motion-spec.
var (
	shotReplyKeys      = []string{"extra_placements", "shot_id", "tracks"}
	shotTrackKeys      = []string{"action_id", "params"}
	shotPlacementKeys  = []string{"angle", "asset_id", "position", "state"}
	errShotReplyFormat = "reply phải là {shot_id, extra_placements, tracks}"
)

// shotReplyShape is the reply read key by key, so a missing or unknown key is
// named before the values are read.
type shotReplyShape struct {
	ShotID          json.RawMessage   `json:"shot_id"`
	ExtraPlacements []json.RawMessage `json:"extra_placements"`
	Tracks          []json.RawMessage `json:"tracks"`
}

// ParseShotTimelineReply reads the AI's timeline of shot strictly: exactly
// the keys shot_id, extra_placements and tracks; shot_id is the shot's; one
// track {action_id, params} per action of the shot, none missing, repeated or
// unknown; each extra placement exactly {asset_id, position, angle, state};
// the parameters fit the action's type and column and every placement fits
// the frame vocabulary and the asset's views and states (ValidateTimeline).
// Anything else, trailing data included, is ErrUnreadableReply, so nothing of
// a malformed reply is stored. Rule violations the checks report (a taken
// position, overlapping actions, an unsupported action) are kept.
func ParseShotTimelineReply(raw []byte, sh MotionShot, views, states map[string][]string) (ShotTimeline, error) {
	fail := func(format string, args ...any) (ShotTimeline, error) {
		return ShotTimeline{}, fmt.Errorf("%w: %s", ErrUnreadableReply, fmt.Sprintf(format, args...))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	var whole json.RawMessage
	if err := dec.Decode(&whole); err != nil {
		return fail("%v", err)
	}
	if dec.More() {
		return fail("có dữ liệu thừa sau khối JSON")
	}
	if err := replyKeysExactly(whole, shotReplyKeys); err != nil {
		return fail("%s: %v", errShotReplyFormat, err)
	}
	var shape shotReplyShape
	if err := json.Unmarshal(whole, &shape); err != nil {
		return fail("extra_placements và tracks phải là mảng")
	}
	var shotID string
	if err := json.Unmarshal(shape.ShotID, &shotID); err != nil {
		return fail("shot_id phải là chuỗi")
	}
	if shotID != sh.ShotID {
		return fail("shot_id %q khác shot đang chạy %s", shotID, sh.ShotID)
	}
	if shape.ExtraPlacements == nil {
		return fail("extra_placements phải là mảng")
	}
	if shape.Tracks == nil {
		return fail("tracks phải là mảng")
	}
	tl := ShotTimeline{ExtraPlacements: []ExtraPlacement{}, Tracks: []TimelineTrack{}}
	for i, item := range shape.ExtraPlacements {
		if err := replyKeysExactly(item, shotPlacementKeys); err != nil {
			return fail("extra_placements[%d]: %v", i, err)
		}
		var p ExtraPlacement
		if err := json.Unmarshal(item, &p); err != nil {
			return fail("extra_placements[%d]: asset_id, position, angle, state phải là chuỗi", i)
		}
		tl.ExtraPlacements = append(tl.ExtraPlacements, p)
	}
	for i, item := range shape.Tracks {
		if err := replyKeysExactly(item, shotTrackKeys); err != nil {
			return fail("tracks[%d]: %v", i, err)
		}
		var t struct {
			ActionID string         `json:"action_id"`
			Params   map[string]any `json:"params"`
		}
		if err := json.Unmarshal(item, &t); err != nil {
			return fail("tracks[%d]: action_id phải là chuỗi, params phải là object", i)
		}
		tl.Tracks = append(tl.Tracks, TimelineTrack{ActionID: t.ActionID, Params: t.Params})
	}
	if err := ValidateTimeline(sh, tl, views, states); err != nil {
		return fail("%s", strings.TrimPrefix(err.Error(), ErrInvalidEdit.Error()+": "))
	}
	written := map[string]bool{}
	for _, tr := range tl.Tracks {
		written[tr.ActionID] = true
	}
	for _, a := range sh.Actions {
		if !written[a.ActionID] {
			return fail("thiếu action %s", a.ActionID)
		}
	}
	return tl, nil
}

// replyKeysExactly fails unless raw is a JSON object with exactly the keys want
// (sorted), naming the first unknown or missing key.
func replyKeysExactly(raw []byte, want []string) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return fmt.Errorf("phải là object")
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !contains(want, k) {
			return fmt.Errorf("khoá lạ %s", k)
		}
	}
	for _, k := range want {
		if _, ok := obj[k]; !ok {
			return fmt.Errorf("thiếu %s", k)
		}
	}
	return nil
}
