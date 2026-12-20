package domain

import (
	"strings"
	"testing"
)

func motionFixtureSources() MotionSources {
	v := MotionSourceVersions{Storyboard: 1, AssetManifest: 1, VisualConcept: 1, VisualSequence: 1, Script: 1, VisualPlan: 1}
	refs := []AssetRef{{AssetID: "AST-A"}}
	frame := ShotComposition{Subject: "AST-A", SubjectPosition: "center"}
	return MotionSources{
		Versions: v,
		Storyboard: StoryboardDocument{Shots: []DocumentShot{
			{ShotID: "SH-001", UnitID: "VP-001", BeatID: "b1", ScriptRefs: []string{"b1.1"}, FramePath: "storyboard/v1/SH-001.png", AssetRefs: refs, Composition: frame},
			{ShotID: "SH-002", UnitID: "VP-001", BeatID: "b1", ScriptRefs: []string{"b1.2"}, FramePath: "storyboard/v1/SH-002.png", AssetRefs: refs, Composition: frame},
			{ShotID: "SH-003", UnitID: "VP-002", BeatID: "b2", ScriptRefs: []string{"b2.1"}, FramePath: "storyboard/v1/SH-003.png", AssetRefs: refs, Composition: frame},
		}},
		Manifest: AssetManifest{Assets: []ManifestAsset{
			{AssetID: "AST-A", Parts: []ManifestPart{{Name: "arm"}}, States: []ManifestState{{StateID: "shut"}, {StateID: "open"}}},
			{AssetID: "AST-B", Views: []string{"front", "side"}, States: []ManifestState{{StateID: "lit"}}},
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
	shots[0].Actions = []MotionAction{{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "translate", StartTimeSeconds: 0, EndTimeSeconds: 2, Easing: "linear", Part: "arm",
		Params: map[string]any{"by": map[string]any{"dx": 0.1, "dy": 0.0}}}}
	shots[0].NarrationSync = []SyncMark{{ScriptRef: "b1.1", SyncPointSeconds: 0.5}}
	shots[0].EndState = map[string]any{"pos": "mid"}
	shots[0].TransitionOut = &ShotTransition{Type: "cut", TargetShotID: "SH-002"}
	shots[1].DurationSeconds = 3
	shots[1].IsStatic = true
	shots[1].StartState = map[string]any{"pos": "mid"}
	shots[1].TransitionOut = &ShotTransition{Type: "fade", TargetShotID: "SH-003", DurationSeconds: 0.5, SequenceRef: "VP-002"}
	shots[2].DurationSeconds = 4
	shots[2].Actions = []MotionAction{{ActionID: "ACT-002", TargetAssetID: "AST-A", Type: MotionActionStateChange, StartTimeSeconds: 0, EndTimeSeconds: 1, Easing: "ease-in", ToState: "open",
		Params: map[string]any{"transition": "cut"}}}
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
		{"missing transition", MSTransition, MotionLevelError, "SH-001 · thiếu chuyển cảnh sang SH-002",
			func(in *MotionCheckInput) { in.Doc.Shots[0].TransitionOut = nil }},
		{"transition longer than the shot", MSTransition, MotionLevelError, "SH-002 · chuyển cảnh 3,5 s dài hơn shot 3 s",
			func(in *MotionCheckInput) { in.Doc.Shots[1].TransitionOut.DurationSeconds = 3.5 }},
		{"unit differs from its plan", MSDuration, MotionLevelWarn, "VP-002 · các shot dài 4,1 s, kế hoạch hình 4 s",
			func(in *MotionCheckInput) { in.Doc.Shots[2].DurationSeconds = 4.1 }},
		{"total differs from the plan", MSDuration, MotionLevelWarn, "Tổng 10,1 s, kế hoạch hình 10 s (lệch 1 %)",
			func(in *MotionCheckInput) { in.Doc.Shots[2].DurationSeconds = 4.1 }},
		{"state key changes across a cut", MSContinuity, MotionLevelWarn, "SH-001 → SH-002 · pos kết thúc ở “mid” nhưng bắt đầu ở “far”",
			func(in *MotionCheckInput) { in.Doc.Shots[1].StartState["pos"] = "far" }},
		{"params the AI wrote wrong", MSParams, MotionLevelError, "SH-001 · ACT-001 (translate): AI ghi tham số sai (to_scale = 12 ngoài khoảng [0,05; 8]), chưa có tham số. Sửa tay hoặc bấm “AI sửa shot”.",
			func(in *MotionCheckInput) {
				in.Doc.Shots[0].Actions[0].Params = map[string]any{}
				in.ParamIssues = map[string]string{"ACT-001": "to_scale = 12 ngoài khoảng [0,05; 8]"}
			}},
		{"params not written yet", MSParams, MotionLevelWarn, "SH-001 · ACT-001 (translate) chưa có tham số; bước 16 sẽ cần AI hoặc Creator điền.",
			func(in *MotionCheckInput) { in.Doc.Shots[0].Actions[0].Params = map[string]any{} }},
		{"action on a backdrop", MSUnsupported, MotionLevelError, "SH-001 · ACT-001: bộ dựng chưa làm được hành động trên nền AST-A. Đổi đích hoặc bỏ hành động.",
			func(in *MotionCheckInput) {
				in.Sources.Storyboard.Assets = []DocumentAsset{{AssetID: "AST-A", Kind: AssetKindBackdrop}}
			}},
		{"state change of one part", MSUnsupported, MotionLevelError, "SH-003 · ACT-002: bộ dựng chưa đổi trạng thái riêng một bộ phận (“arm”). Đổi sang cả tài sản hoặc bỏ hành động.",
			func(in *MotionCheckInput) { in.Doc.Shots[2].Actions[0].Part = "arm" }},
		{"body part of a human asset", MSUnsupported, MotionLevelError, "SH-001 · ACT-001: bộ dựng chưa cử động riêng bộ phận cơ thể “arm” của hình người AST-A. Đổi sang cả tài sản hoặc bỏ hành động.",
			func(in *MotionCheckInput) {
				in.Sources.Storyboard.Assets = []DocumentAsset{{AssetID: "AST-A", Kind: AssetKindCharacter, Type: AssetTypeHuman}}
			}},
		{"two actions change one property at once", MSOverlap, MotionLevelError, "SH-001 · ACT-001 và ACT-003 cùng đổi vị trí của AST-A / “arm” trong 1–2 s.",
			func(in *MotionCheckInput) {
				in.Doc.Shots[0].Actions = append(in.Doc.Shots[0].Actions, MotionAction{ActionID: "ACT-003", TargetAssetID: "AST-A", Type: "translate",
					StartTimeSeconds: 1, EndTimeSeconds: 3, Easing: "linear", Part: "arm", Params: map[string]any{"by": map[string]any{"dx": 0.0, "dy": 0.1}}})
			}},
		{"target the frame does not place", MSPlacement, MotionLevelError, "SH-001 · ACT-001 dùng AST-A, khung storyboard không đặt tài sản này. Thêm chỗ đặt cho nó, hoặc đặt nó vào bố cục ở bước 11.",
			func(in *MotionCheckInput) { in.Sources.Storyboard.Shots[0].Composition = ShotComposition{} }},
		{"extra placement on a taken position", MSPositionTaken, MotionLevelError, "SH-001 · AST-B đặt ở “center”, vị trí này đã có AST-A.",
			func(in *MotionCheckInput) {
				in.Sources.Storyboard.Shots[0].AssetRefs = []AssetRef{{AssetID: "AST-A"}, {AssetID: "AST-B"}}
				in.Doc.Shots[0].ExtraPlacements = []ExtraPlacement{{AssetID: "AST-B", Position: "center"}}
			}},
		{"extra placement of an asset outside the shot", MSPositionTaken, MotionLevelError, "SH-001 · AST-B không có trong shot ở storyboard v1.",
			func(in *MotionCheckInput) {
				in.Doc.Shots[0].ExtraPlacements = []ExtraPlacement{{AssetID: "AST-B", Position: "upper_left"}}
			}},
		{"translate ends off the stage", MSOutOfFrame, MotionLevelWarn, "SH-001 · ACT-001: tâm AST-A kết thúc ngoài khung (1640, 360).",
			func(in *MotionCheckInput) {
				in.Doc.Shots[0].Actions[0].Part = ""
				in.Doc.Shots[0].Actions[0].Params = map[string]any{"by": map[string]any{"dx": 1000.0, "dy": 0.0}}
			}},
		{"state change to the state it is in", MSStateSame, MotionLevelWarn, "SH-003 · ACT-002 đổi AST-A sang “shut”, nhưng nó đang ở trạng thái này.",
			func(in *MotionCheckInput) { in.Doc.Shots[2].Actions[0].ToState = "shut" }},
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

func TestMotionChecksSkipPlacementRulesOnShotsWithoutAllParams(t *testing.T) {
	in := motionFixture()
	in.Sources.Storyboard.Shots[0].Composition = ShotComposition{}
	in.Doc.Shots[0].Actions[0].Params = map[string]any{}
	in.Doc.Shots[0].ExtraPlacements = []ExtraPlacement{{AssetID: "AST-B", Position: "upper_left"}}
	got := MotionChecks(in)
	for _, c := range got {
		if c.ShotID == "SH-001" && (c.Code == MSPlacement || c.Code == MSPositionTaken || c.Code == MSOutOfFrame) {
			t.Fatalf("a shot missing params should leave placement rules to step 16, got %+v", c)
		}
	}
	if findCheck(got, MSParams, "SH-001 · ACT-001 (translate) chưa có tham số") == nil {
		t.Fatalf("the missing params should still be reported, got %+v", got)
	}
}

func TestMotionChecksStaticShotNeedsNoParams(t *testing.T) {
	in := motionFixture()
	in.Doc.Shots[0].IsStatic = true
	in.Doc.Shots[0].Actions[0].Params = map[string]any{}
	if f := findCheck(MotionChecks(in), MSParams, "SH-001"); f != nil {
		t.Fatalf("a static shot should not ask for params, got %+v", *f)
	}
}

func TestMotionChecksReportTheAIParamsDroppedFromAReply(t *testing.T) {
	in := motionFixture()
	reply := `{"shots":[{"shot_id":"SH-001","is_static":false,"duration_seconds":3,"start_state":{},
 "actions":[{"target_asset_id":"AST-A","type":"translate","description":"","start_time_seconds":0,"end_time_seconds":1,"easing":"linear","part":"","to_state":"","params":{"to_position":"center_right"}},
  {"target_asset_id":"AST-A","type":"scale","description":"","start_time_seconds":1,"end_time_seconds":2,"easing":"linear","part":"","to_state":"","params":{"to_scale":12}}],
 "end_state":{"pos":"mid"},"narration_sync":[{"script_ref":"b1.1","sync_point_seconds":0.5,"purpose":""}],
 "transition_out":{"type":"cut","target_shot_id":"SH-002","duration_seconds":0,"sequence_ref":""},"technical_risks":[],"extra_placements":[]}]}`
	ps, err := ParseMotionReply([]byte(reply))
	if err != nil {
		t.Fatalf("a reply with one bad params should be kept: %v", err)
	}
	merged, _, issues, _, err := MergeProposal(in.Doc.Shots[0], ps[0], nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Actions[0].Params["to_position"] != "center_right" {
		t.Fatalf("the action with good params should keep them: %+v", merged.Actions[0])
	}
	if len(merged.Actions[1].Params) != 0 || issues["ACT-011"] == "" {
		t.Fatalf("the action with bad params should have none and a reason: %+v issues %v", merged.Actions[1], issues)
	}
	in.Doc.Shots[0] = merged
	in.ParamIssues = issues
	f := findCheck(MotionChecks(in), MSParams, "SH-001 · ACT-011 (scale): AI ghi tham số sai (to_scale = 12 ngoài khoảng [0,05; 8])")
	if f == nil || f.Level != MotionLevelError {
		t.Fatalf("want an MS-PARAMS error with the reason, got %+v", f)
	}
}
