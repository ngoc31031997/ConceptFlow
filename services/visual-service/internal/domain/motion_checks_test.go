package domain

import (
	"strings"
	"testing"
)

func motionFixtureSources() MotionSources {
	v := MotionSourceVersions{Storyboard: 1, AssetManifest: 1, VisualConcept: 1, VisualSequence: 1, Script: 1, VisualPlan: 1}
	refs := []AssetRef{{AssetID: "AST-A"}}
	return MotionSources{
		Versions: v,
		Storyboard: StoryboardDocument{Shots: []DocumentShot{
			{ShotID: "SH-001", UnitID: "VP-001", BeatID: "b1", ScriptRefs: []string{"b1.1"}, FramePath: "storyboard/v1/SH-001.png", AssetRefs: refs},
			{ShotID: "SH-002", UnitID: "VP-001", BeatID: "b1", ScriptRefs: []string{"b1.2"}, FramePath: "storyboard/v1/SH-002.png", AssetRefs: refs},
			{ShotID: "SH-003", UnitID: "VP-002", BeatID: "b2", ScriptRefs: []string{"b2.1"}, FramePath: "storyboard/v1/SH-003.png", AssetRefs: refs},
		}},
		Manifest: AssetManifest{Assets: []ManifestAsset{
			{AssetID: "AST-A", Parts: []ManifestPart{{Name: "arm"}}, States: []ManifestState{{StateID: "open"}}},
			{AssetID: "AST-B"},
		}},
		Plan: PlanDocument{Units: []DocumentUnit{
			{UnitID: "VP-001", BeatID: "b1", Duration: DocumentDuration{NarrationMinS: 5, PlannedS: 6}},
			{UnitID: "VP-002", BeatID: "b2", Duration: DocumentDuration{NarrationMinS: 3, PlannedS: 4}},
		}},
		Lines: []Line{{ID: "b1.1", Text: "một"}, {ID: "b1.2", Text: "hai"}, {ID: "b2.1", Text: "ba"}},
	}
}

// motionFixture is a draft that passes every check.
func motionFixture() MotionCheckInput {
	src := motionFixtureSources()
	shots := BuildMotionShots(src, nil)
	shots[0].DurationSeconds = 3
	shots[0].Actions = []MotionAction{{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "translate", StartTimeSeconds: 0, EndTimeSeconds: 2, Easing: "linear", Part: "arm"}}
	shots[0].NarrationSync = []SyncMark{{ScriptRef: "b1.1", SyncPointSeconds: 0.5}}
	shots[0].EndState = map[string]any{"pos": "mid"}
	shots[0].TransitionOut = &ShotTransition{Type: "cut", TargetShotID: "SH-002"}
	shots[1].DurationSeconds = 3
	shots[1].IsStatic = true
	shots[1].StartState = map[string]any{"pos": "mid"}
	shots[1].TransitionOut = &ShotTransition{Type: "fade", TargetShotID: "SH-003", DurationSeconds: 0.5, SequenceRef: "VP-002"}
	shots[2].DurationSeconds = 4
	shots[2].Actions = []MotionAction{{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: MotionActionStateChange, StartTimeSeconds: 0, EndTimeSeconds: 1, Easing: "ease-in", ToState: "open"}}
	doc := NewMotionSpec("p", 1)
	doc.Shots = shots
	refs := MotionInputRefs{MotionSourceVersions: src.Versions, Beats: map[string]MotionBeatRef{
		"b1": {Hash: src.BeatHash("b1")}, "b2": {Hash: src.BeatHash("b2")}}}
	return MotionCheckInput{Sources: src, Doc: doc, Refs: refs, Latest: src.Versions}
}

func findCheck(checks []MotionCheck, code, text string) *MotionCheck {
	for i := range checks {
		if checks[i].Code == code && strings.Contains(checks[i].Text, text) {
			return &checks[i]
		}
	}
	return nil
}

func TestMotionChecksPassACleanDraft(t *testing.T) {
	if got := MotionChecks(motionFixture()); len(got) != 0 {
		t.Fatalf("a clean draft should have no finding, got %+v", got)
	}
}

func TestMotionChecksReportEachRule(t *testing.T) {
	cases := []struct {
		name, code, level, text string
		mutate                  func(in *MotionCheckInput)
	}{
		{"input locked again", MSInputStale, MotionLevelError, "asset-manifest.json đã có v2, bước này đang dùng v1",
			func(in *MotionCheckInput) { in.Latest.AssetManifest = 2 }},
		{"beat written from old inputs", MSBeatStale, MotionLevelError, "Beat b1 viết từ input cũ",
			func(in *MotionCheckInput) { in.Refs.Beats["b1"] = MotionBeatRef{Hash: "old"} }},
		{"shot with no motion", MSCoverage, MotionLevelError, "SH-002 của storyboard v1 chưa có chuyển động",
			func(in *MotionCheckInput) {
				in.Doc.Shots[1].IsStatic = false
				delete(in.Refs.Beats, "b1")
			}},
		{"shot no longer in storyboard", MSCoverage, MotionLevelError, "SH-009 không còn trong storyboard v1",
			func(in *MotionCheckInput) {
				extra := in.Doc.Shots[2]
				extra.ShotID = "SH-009"
				in.Doc.Shots[2].TransitionOut = &ShotTransition{Type: "cut", TargetShotID: "SH-009"}
				in.Doc.Shots = append(in.Doc.Shots, extra)
			}},
		{"zero duration", MSDurationValue, MotionLevelError, "SH-003 · thời lượng phải lớn hơn 0 s",
			func(in *MotionCheckInput) { in.Doc.Shots[2].DurationSeconds = 0 }},
		{"unit shorter than its narration", MSNarrationFit, MotionLevelError, "VP-001 · các shot dài 4,5 s, ngắn hơn lời đọc tối thiểu 5 s",
			func(in *MotionCheckInput) { in.Doc.Shots[1].DurationSeconds = 1.5 }},
		{"action past the shot", MSTimeRange, MotionLevelError, "SH-001 · ACT-001 kết thúc 3,5 s, vượt thời lượng 3 s",
			func(in *MotionCheckInput) { in.Doc.Shots[0].Actions[0].EndTimeSeconds = 3.5 }},
		{"action ending before it starts", MSTimeRange, MotionLevelError, "SH-001 · ACT-001 bắt đầu 2 s, không trước lúc kết thúc 1 s",
			func(in *MotionCheckInput) {
				in.Doc.Shots[0].Actions[0].StartTimeSeconds, in.Doc.Shots[0].Actions[0].EndTimeSeconds = 2, 1
			}},
		{"static shot with actions", MSStatic, MotionLevelError, "SH-001 · shot tĩnh không được có hành động",
			func(in *MotionCheckInput) { in.Doc.Shots[0].IsStatic = true }},
		{"moving shot with no action", MSStatic, MotionLevelError, "SH-003 · chưa có hành động",
			func(in *MotionCheckInput) {
				in.Doc.Shots[2].Actions = []MotionAction{}
				in.Doc.Shots[2].IsStatic = false
				in.Doc.Shots[2].StartState = map[string]any{"x": 1.0}
			}},
		{"asset not in the manifest", MSAssetRef, MotionLevelError, "SH-001 · ACT-001 dùng AST-Z, không có trong asset-manifest v1",
			func(in *MotionCheckInput) { in.Doc.Shots[0].Actions[0].TargetAssetID = "AST-Z" }},
		{"asset not in the storyboard shot", MSAssetRef, MotionLevelError, "SH-001 · ACT-001 dùng AST-B, không có trong shot ở storyboard v1",
			func(in *MotionCheckInput) {
				in.Doc.Shots[0].Actions[0].TargetAssetID = "AST-B"
				in.Doc.Shots[0].Actions[0].Part = ""
			}},
		{"unknown part", MSAssetPart, MotionLevelError, "SH-001 · ACT-001 cử động bộ phận “leg”, AST-A không có bộ phận này",
			func(in *MotionCheckInput) { in.Doc.Shots[0].Actions[0].Part = "leg" }},
		{"unknown target state", MSAssetState, MotionLevelError, "SH-003 · ACT-002 “closed” không có trong state của AST-A",
			func(in *MotionCheckInput) { in.Doc.Shots[2].Actions[0].ToState = "closed" }},
		{"line not in the script", MSScriptRef, MotionLevelError, "SH-001 · b9.9 không có trong script-final v1",
			func(in *MotionCheckInput) { in.Doc.Shots[0].NarrationSync[0].ScriptRef = "b9.9" }},
		{"line of another shot", MSScriptRef, MotionLevelError, "SH-001 · b1.2 không thuộc lời đọc của shot (b1.1)",
			func(in *MotionCheckInput) { in.Doc.Shots[0].NarrationSync[0].ScriptRef = "b1.2" }},
		{"sync point past the shot", MSSyncRange, MotionLevelError, "SH-001 · mốc b1.1 @ 3 s nằm ngoài thời lượng 3 s",
			func(in *MotionCheckInput) { in.Doc.Shots[0].NarrationSync[0].SyncPointSeconds = 3 }},
		{"sync points out of line order", MSSyncOrder, MotionLevelError, "SH-001 · b1.2 @ 0,2 s đứng trước b1.1 @ 0,5 s",
			func(in *MotionCheckInput) {
				in.Doc.Shots[0].ScriptRefs = []string{"b1.1", "b1.2"}
				in.Doc.Shots[0].NarrationSync = append(in.Doc.Shots[0].NarrationSync, SyncMark{ScriptRef: "b1.2", SyncPointSeconds: 0.2})
			}},
		{"transition to the wrong shot", MSTransition, MotionLevelError, "SH-001 · chuyển cảnh trỏ SH-003, shot kế tiếp là SH-002",
			func(in *MotionCheckInput) { in.Doc.Shots[0].TransitionOut.TargetShotID = "SH-003" }},
		{"missing transition", MSTransition, MotionLevelError, "SH-001 · thiếu chuyển cảnh sang SH-002",
			func(in *MotionCheckInput) { in.Doc.Shots[0].TransitionOut = nil }},
		{"transition out of the last shot", MSTransition, MotionLevelError, "SH-003 là shot cuối",
			func(in *MotionCheckInput) {
				in.Doc.Shots[2].TransitionOut = &ShotTransition{Type: "cut", TargetShotID: "SH-001"}
			}},
		{"unit boundary without sequence_ref", MSTransition, MotionLevelError, "SH-002 · chuyển sang unit VP-002, phải ghi sequence_ref VP-002",
			func(in *MotionCheckInput) { in.Doc.Shots[1].TransitionOut.SequenceRef = "" }},
		{"sequence_ref inside one unit", MSTransition, MotionLevelError, "SH-001 · chuyển cảnh trong cùng unit",
			func(in *MotionCheckInput) { in.Doc.Shots[0].TransitionOut.SequenceRef = "VP-001" }},
		{"transition longer than the shot", MSTransition, MotionLevelError, "SH-002 · chuyển cảnh 3,5 s dài hơn shot 3 s",
			func(in *MotionCheckInput) { in.Doc.Shots[1].TransitionOut.DurationSeconds = 3.5 }},
		{"unit differs from its plan", MSDuration, MotionLevelWarn, "VP-002 · các shot dài 4,1 s, kế hoạch hình 4 s",
			func(in *MotionCheckInput) { in.Doc.Shots[2].DurationSeconds = 4.1 }},
		{"total differs from the plan", MSDuration, MotionLevelWarn, "Tổng 10,1 s, kế hoạch hình 10 s (lệch 1 %)",
			func(in *MotionCheckInput) { in.Doc.Shots[2].DurationSeconds = 4.1 }},
		{"state key changes across a cut", MSContinuity, MotionLevelWarn, "SH-001 → SH-002 · pos kết thúc ở “mid” nhưng bắt đầu ở “far”",
			func(in *MotionCheckInput) { in.Doc.Shots[1].StartState["pos"] = "far" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := motionFixture()
			c.mutate(&in)
			got := MotionChecks(in)
			f := findCheck(got, c.code, c.text)
			if f == nil {
				t.Fatalf("want %s %q, got %+v", c.code, c.text, got)
			}
			if f.Level != c.level {
				t.Fatalf("%s should be %s, got %s", c.code, c.level, f.Level)
			}
		})
	}
}

func TestMotionChecksSkipShotRulesOnShotsNeverWritten(t *testing.T) {
	in := motionFixture()
	in.Doc.Shots[2] = MotionShot{ShotID: "SH-003", BeatID: "b2", UnitID: "VP-002", ScriptRefs: []string{"b2.1"}}
	in.Doc.Shots[2].Normalize()
	delete(in.Refs.Beats, "b2")
	for _, c := range MotionChecks(in) {
		if c.ShotID == "SH-003" && c.Code != MSCoverage {
			t.Fatalf("a shot with no motion should only report coverage, got %+v", c)
		}
	}
}

func TestMotionErrorCountCountsOnlyErrors(t *testing.T) {
	got := MotionErrorCount([]MotionCheck{{Level: MotionLevelError}, {Level: MotionLevelWarn}, {Level: MotionLevelError}})
	if got != 2 {
		t.Fatalf("want 2 errors, got %d", got)
	}
}
