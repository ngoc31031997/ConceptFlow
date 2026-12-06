package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestBuildMotionShotsSuggestsPlannedDurationOnlyForOneShotUnits(t *testing.T) {
	shots := BuildMotionShots(motionFixtureSources(), nil)
	if len(shots) != 3 {
		t.Fatalf("want one motion shot per storyboard shot, got %d", len(shots))
	}
	if shots[0].DurationSeconds != 0 || shots[1].DurationSeconds != 0 {
		t.Fatalf("shots of a unit with several shots start at 0, got %v %v", shots[0].DurationSeconds, shots[1].DurationSeconds)
	}
	if shots[2].DurationSeconds != 4 {
		t.Fatalf("the only shot of a unit takes the unit's planned_s, got %v", shots[2].DurationSeconds)
	}
	if shots[0].FramePath != "storyboard/v1/SH-001.png" || shots[0].BeatID != "b1" || shots[0].ScriptRefs[0] != "b1.1" {
		t.Fatalf("machine fields should be copied from the storyboard: %+v", shots[0])
	}
}

func TestBuildMotionShotsKeepsWrittenShotsAndDropsRemovedOnes(t *testing.T) {
	src := motionFixtureSources()
	old := []MotionShot{{ShotID: "SH-001", DurationSeconds: 2.5, IsStatic: true, FramePath: "old"}, {ShotID: "SH-099", IsStatic: true}}
	shots := BuildMotionShots(src, old)
	if shots[0].DurationSeconds != 2.5 || !shots[0].IsStatic || shots[0].FramePath != "storyboard/v1/SH-001.png" {
		t.Fatalf("an existing shot keeps its motion and gets the new frame: %+v", shots[0])
	}
	for _, s := range shots {
		if s.ShotID == "SH-099" {
			t.Fatal("a shot no longer in the storyboard should be dropped")
		}
	}
}

func TestBuildMotionTimingSumsUnitsAgainstTheirPlan(t *testing.T) {
	in := motionFixture()
	tm := BuildMotionTiming(in.Sources, in.Doc.Shots)
	if tm.TotalDurationSeconds != 10 || tm.TotalPlannedSeconds != 10 {
		t.Fatalf("totals: %+v", tm)
	}
	if u := tm.Units[0]; u.DurationSeconds != 6 || len(u.ShotIDs) != 2 || u.NarrationMinS != 5 || u.PlannedS != 6 {
		t.Fatalf("unit VP-001: %+v", u)
	}
}

func TestBeatHashIgnoresFramePathButFollowsPlanDurations(t *testing.T) {
	src := motionFixtureSources()
	h := src.BeatHash("b1")
	src.Storyboard.Shots[0].FramePath = "storyboard/v2/SH-001.png"
	if src.BeatHash("b1") != h {
		t.Fatal("a new frame path alone should not make the beat stale")
	}
	src.Plan.Units[0].Duration.PlannedS = 7
	if src.BeatHash("b1") == h {
		t.Fatal("a retimed unit should make the beat stale")
	}
	if src.BeatHash("b2") != motionFixtureSources().BeatHash("b2") {
		t.Fatal("another beat's change should not move this beat's hash")
	}
}

func edit(t *testing.T, fields map[string]any) ShotEdit {
	t.Helper()
	out := ShotEdit{}
	for k, v := range fields {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out[k] = raw
	}
	return out
}

func TestApplyShotEditNumbersNewActionsAndReturnsTheFields(t *testing.T) {
	shot := motionFixture().Doc.Shots[0]
	got, fields, next, err := ApplyShotEdit(shot, edit(t, map[string]any{
		"duration_seconds": 4.0,
		"actions": []map[string]any{
			{"action_id": "ACT-001", "target_asset_id": "AST-A", "type": "translate", "description": "", "start_time_seconds": 0, "end_time_seconds": 1, "easing": "linear", "part": "", "to_state": ""},
			{"target_asset_id": "AST-A", "type": "scale", "description": "lớn dần", "start_time_seconds": 1, "end_time_seconds": 2, "easing": "ease-out", "part": "", "to_state": ""},
		},
	}), 7)
	if err != nil {
		t.Fatal(err)
	}
	if got.DurationSeconds != 4 || got.Actions[1].ActionID != "ACT-007" || next != 8 {
		t.Fatalf("the new action should get ACT-007: %+v next %d", got.Actions, next)
	}
	if len(fields) != 2 || fields[0] != "actions" || fields[1] != "duration_seconds" {
		t.Fatalf("fields written: %v", fields)
	}
}

func TestApplyShotEditRefusesBadShapes(t *testing.T) {
	shot := motionFixture().Doc.Shots[0]
	act := func(m map[string]any) map[string]any {
		base := map[string]any{"target_asset_id": "AST-A", "type": "translate", "description": "", "start_time_seconds": 0, "end_time_seconds": 1, "easing": "linear", "part": "", "to_state": ""}
		for k, v := range m {
			base[k] = v
		}
		return base
	}
	cases := map[string]map[string]any{
		"unknown field":               {"constraints": []string{}},
		"unknown key in an action":    {"actions": []map[string]any{act(map[string]any{"speed": 2})}},
		"type outside the list":       {"actions": []map[string]any{act(map[string]any{"type": "spin"})}},
		"easing outside the list":     {"actions": []map[string]any{act(map[string]any{"easing": "bounce"})}},
		"to_state on another type":    {"actions": []map[string]any{act(map[string]any{"to_state": "open"})}},
		"state_change without target": {"actions": []map[string]any{act(map[string]any{"type": "state_change"})}},
		"negative time":               {"actions": []map[string]any{act(map[string]any{"start_time_seconds": -1})}},
		"forged action id":            {"actions": []map[string]any{act(map[string]any{"action_id": "ACT-900"})}},
		"negative duration":           {"duration_seconds": -1},
		"wrong type":                  {"duration_seconds": "5"},
		"state key not snake_case":    {"start_state": map[string]any{"Pos": "far"}},
		"state value not scalar":      {"end_state": map[string]any{"pos": []int{1}}},
		"cut with a duration":         {"transition_out": map[string]any{"type": "cut", "target_shot_id": "SH-002", "duration_seconds": 1, "sequence_ref": ""}},
		"fade with no duration":       {"transition_out": map[string]any{"type": "fade", "target_shot_id": "SH-002", "duration_seconds": 0, "sequence_ref": ""}},
		"transition type unknown":     {"transition_out": map[string]any{"type": "wipe", "target_shot_id": "SH-002", "duration_seconds": 0, "sequence_ref": ""}},
		"sync point negative":         {"narration_sync": []map[string]any{{"script_ref": "b1.1", "sync_point_seconds": -1, "purpose": ""}}},
	}
	for name, fields := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, _, err := ApplyShotEdit(shot, edit(t, fields), 1); !errors.Is(err, ErrInvalidEdit) {
				t.Fatalf("want ErrInvalidEdit, got %v", err)
			}
		})
	}
}

func TestMergeProposalKeepsCreatorFieldsAndRenumbersActions(t *testing.T) {
	stored := motionFixture().Doc.Shots[0]
	p := MotionProposal{ShotID: "SH-001", DurationSeconds: 9, StartState: map[string]any{"pos": "far"},
		Actions: []MotionAction{{TargetAssetID: "AST-A", Type: "rotate", StartTimeSeconds: 0, EndTimeSeconds: 1, Easing: "linear"}}}
	got, kept, next, err := MergeProposal(stored, p, map[string]bool{ShotFieldDuration: true}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got.DurationSeconds != 3 || len(kept) != 1 || kept[0] != ShotFieldDuration {
		t.Fatalf("the Creator's duration should stay: %v kept %v", got.DurationSeconds, kept)
	}
	if got.Actions[0].ActionID != "ACT-005" || next != 6 || got.StartState["pos"] != "far" {
		t.Fatalf("AI fields should be taken with new action ids: %+v", got)
	}
	p.Actions[0].ActionID = "ACT-001"
	if _, _, _, err := MergeProposal(stored, p, nil, 5); !errors.Is(err, ErrInvalidEdit) {
		t.Fatalf("an AI action id should be refused, got %v", err)
	}
}

func TestMotionInputsMissingErrorNamesFileAndStep(t *testing.T) {
	err := &MotionInputsMissingError{Missing: []MotionInputName{MotionInputAssetManifest}}
	if !errors.Is(err, ErrMotionInputsMissing) || err.Error() != "Chưa chạy được: asset-manifest.json chưa chốt ở bước 12." {
		t.Fatalf("got %q", err.Error())
	}
}

func TestLinkTransitionsWritesTargetAndSequenceRefFromShotOrder(t *testing.T) {
	doc := NewMotionSpec("p", 1)
	ai := &ShotTransition{Type: "fade", TargetShotID: "SH-009", DurationSeconds: 0.5, SequenceRef: "VP-001"}
	doc.Shots = []MotionShot{
		{ShotID: "SH-001", UnitID: "VP-001", TransitionOut: ai},
		{ShotID: "SH-002", UnitID: "VP-001", TransitionOut: &ShotTransition{Type: "cut"}},
		{ShotID: "SH-003", UnitID: "VP-002"},
		{ShotID: "SH-004", UnitID: "VP-002", TransitionOut: &ShotTransition{Type: "cut", TargetShotID: "SH-001"}},
	}
	doc.LinkTransitions()

	first := doc.Shots[0].TransitionOut
	if first.TargetShotID != "SH-002" || first.SequenceRef != "" || first.Type != "fade" || first.DurationSeconds != 0.5 {
		t.Fatalf("transition inside one unit: want SH-002, no sequence_ref, kind and length kept; got %+v", *first)
	}
	if ai.TargetShotID != "SH-009" {
		t.Fatalf("linking changed the transition value another shot copy points to: %+v", *ai)
	}
	if second := doc.Shots[1].TransitionOut; second.TargetShotID != "SH-003" || second.SequenceRef != "VP-002" {
		t.Fatalf("transition across units: want SH-003 with sequence_ref VP-002, got %+v", *second)
	}
	if doc.Shots[2].TransitionOut != nil {
		t.Fatalf("a shot without a transition must stay without one, got %+v", *doc.Shots[2].TransitionOut)
	}
	if doc.Shots[3].TransitionOut != nil {
		t.Fatalf("the last shot must have no transition out, got %+v", *doc.Shots[3].TransitionOut)
	}
}
