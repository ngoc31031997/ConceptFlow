package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func sceneInput() ShotSceneInput {
	return ShotSceneInput{
		ProjectID: "p1",
		Kit:       json.RawMessage(`{"outline":2}`),
		ShotID:    "SH-005",
		Concept: Document{ColorSystem: ColorSystem{Background: "#0F1B3D", Contrast: Contrast{TextToken: "ink"},
			Palette: []Swatch{{Token: "ink", Hex: "#FAFAFA"}, {Token: "night", Hex: "#000814"}},
			Journey: []JourneyStep{{BeatKeys: []string{"B3"}, BackgroundToken: "night"}}},
			RepresentationRules: DocumentRepresentation{Typography: Typography{Labels: Labels{MinPx: 30}}}},
		Sources: AnimationSources{
			AssetProduction: AssetProduction{Assets: []ProductionAsset{
				{AssetID: "AST-BG-001", Name: "SpaceBg", Version: 2, FilePath: "asset-production/v3/AST-BG-001.tsx"},
				{AssetID: "AST-ASTRO-001", Name: "Astronaut", Version: 1, FilePath: "asset-production/v3/AST-ASTRO-001.tsx"},
				{AssetID: "AST-LABEL-001", Name: "Label", Version: 4, FilePath: "asset-production/v3/AST-LABEL-001.tsx"},
			}},
			Motion: MotionSpec{Shots: []MotionShot{{ShotID: "SH-005", DurationSeconds: 4, Actions: []MotionAction{
				{ActionID: "ACT-010", TargetAssetID: "AST-ASTRO-001", Type: "rotate", Part: "arm", StartTimeSeconds: 0, EndTimeSeconds: 2, Easing: "ease-in"},
				{ActionID: "ACT-011", TargetAssetID: "AST-LABEL-001", Type: "fade_in", StartTimeSeconds: 1, EndTimeSeconds: 2, Easing: "linear"},
				{ActionID: "ACT-012", TargetAssetID: "AST-GONE-001", Type: "fade_out", StartTimeSeconds: 2, EndTimeSeconds: 3, Easing: "linear"},
			}}}},
			Storyboard: StoryboardDocument{Version: 3,
				Assets: []DocumentAsset{{AssetID: "AST-BG-001", Kind: AssetKindBackdrop}, {AssetID: "AST-ASTRO-001", Kind: AssetKindCharacter},
					{AssetID: "AST-LABEL-001", Kind: AssetKindCharacter}},
				Shots: []DocumentShot{{ShotID: "SH-005", BeatID: "B3",
					Composition:  ShotComposition{Subject: "AST-ASTRO-001", SubjectPosition: "center", SubjectAngle: "side", CameraView: CameraWide},
					AssetRefs:    []AssetRef{{AssetID: "AST-BG-001"}, {AssetID: "AST-ASTRO-001", State: "float"}, {AssetID: "AST-LABEL-001", State: "dim"}},
					OnScreenText: []ShotLabel{{Text: "Không trọng lực", Target: "AST-ASTRO-001", Style: "callout"}}}}},
		},
		Timeline: ShotTimeline{ExtraPlacements: []ExtraPlacement{{AssetID: "AST-LABEL-001", Position: "upper_right"}},
			Tracks: []TimelineTrack{
				{ActionID: "ACT-010", Params: map[string]any{"to_degrees": 30.0}},
				{ActionID: "ACT-011", Params: map[string]any{"from_opacity": 0.0, "to_opacity": 1.0}},
				{ActionID: "ACT-012", Params: map[string]any{"to_opacity": 0.0}},
			}},
	}
}

func TestBuildShotSceneLaysTheFrameOutAsTheStoryboardDrewIt(t *testing.T) {
	sc, err := BuildShotScene(sceneInput())
	if err != nil {
		t.Fatal(err)
	}
	fr := sc.Frame
	if fr.Background != (FrameBackground{AssetID: "AST-BG-001", Color: "#000814"}) || fr.TextColor != "#FAFAFA" || fr.CameraView != CameraWide {
		t.Errorf("frame colours and backdrop follow the beat's journey step: %+v", fr)
	}
	want := []ShotFramePlacement{
		{AssetID: "AST-ASTRO-001", Role: PlacementSubject, Position: "center", Angle: "side", State: "float", Source: PlacementSourceStoryboard},
		{AssetID: "AST-LABEL-001", Position: "upper_right", State: "dim", Source: PlacementSourceTimeline},
	}
	if len(fr.Placements) != 2 || fr.Placements[0] != want[0] || fr.Placements[1] != want[1] {
		t.Errorf("placements %+v", fr.Placements)
	}
	if len(fr.OnScreenText) != 1 || fr.OnScreenText[0] != (FrameText{Text: "Không trọng lực", MinPx: 30, Target: "AST-ASTRO-001", Style: "callout"}) {
		t.Errorf("labels take the concept's min_px: %+v", fr.OnScreenText)
	}
	ids := []string{}
	for _, a := range sc.Assets {
		ids = append(ids, a.AssetID)
	}
	if strings.Join(ids, ",") != "AST-BG-001,AST-ASTRO-001,AST-LABEL-001" || sc.Assets[0].FilePath != "/shared/p1/asset-production/v3/AST-BG-001.tsx" ||
		sc.Assets[1].Name != "Astronaut" || sc.Assets[2].Version != 4 {
		t.Errorf("assets in placing order, an asset with no file left out: %+v", sc.Assets)
	}
	if len(sc.Tracks) != 3 || sc.Tracks[0].Part != "arm" || sc.Tracks[0].Easing != "ease-in" || sc.Tracks[2].TargetAssetID != "AST-GONE-001" ||
		sc.Tracks[1].Params["to_opacity"] != 1.0 {
		t.Errorf("tracks %+v", sc.Tracks)
	}
	if sc.DurationSeconds != 4 || string(sc.Kit) != `{"outline":2}` {
		t.Errorf("scene %+v", sc)
	}
}

func TestBuildShotSceneRefusals(t *testing.T) {
	in := sceneInput()
	in.Timeline.Tracks = in.Timeline.Tracks[:2]
	if _, err := BuildShotScene(in); !errors.Is(err, ErrTimelineIncomplete) || !strings.Contains(err.Error(), "ACT-012") {
		t.Errorf("an action with no parameters: %v", err)
	}
	in = sceneInput()
	in.ShotID = "SH-404"
	if _, err := BuildShotScene(in); !errors.Is(err, ErrUnknownAnimationShot) {
		t.Errorf("unknown shot: %v", err)
	}
	in = sceneInput()
	in.Sources.Storyboard.Shots = nil
	if _, err := BuildShotScene(in); err == nil || !strings.Contains(err.Error(), "storyboard v3 không có shot SH-005") {
		t.Errorf("a shot the storyboard does not have: %v", err)
	}
}

func TestBuildStoryboardStillSceneStagesLikeStep16WithStep11Code(t *testing.T) {
	in := sceneInput()
	in.Sources.Storyboard.Assets[0].Name, in.Sources.Storyboard.Assets[1].Name, in.Sources.Storyboard.Assets[2].Name = "SpaceBg", "Astronaut", "Label"
	ms := in.Sources.Motion.Shots[0]
	ms.ExtraPlacements = in.Timeline.ExtraPlacements
	for i := range ms.Actions {
		ms.Actions[i].Params = in.Timeline.Params(ms.Actions[i].ActionID)
	}
	step16, err := BuildShotScene(in)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := BuildStoryboardStillScene(ShotStageInput{Shot: ms, Frame: in.Sources.Storyboard.Shots[0], Assets: in.Sources.Storyboard.Assets,
		Concept: in.Concept, Kit: in.Kit, Timeline: ms.Timeline()})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(struct {
		F ShotFrame
		T []DocumentTrack
	}{step16.Frame, step16.Tracks})
	b, _ := json.Marshal(struct {
		F ShotFrame
		T []DocumentTrack
	}{sc.Frame, sc.Tracks})
	if string(a) != string(b) {
		t.Errorf("the step 13 still is staged like the step 16 render:\n%s\n%s", a, b)
	}
	want := []ShotAssetFile{{AssetID: "AST-BG-001", Name: "SpaceBg", Source: SceneAssetSourceStoryboard},
		{AssetID: "AST-ASTRO-001", Name: "Astronaut", Source: SceneAssetSourceStoryboard},
		{AssetID: "AST-LABEL-001", Name: "Label", Source: SceneAssetSourceStoryboard}}
	if len(sc.Assets) != len(want) {
		t.Fatalf("assets in placing order, one the storyboard does not list left out: %+v", sc.Assets)
	}
	for i := range want {
		if sc.Assets[i] != want[i] {
			t.Errorf("asset %d: %+v, want %+v", i, sc.Assets[i], want[i])
		}
	}
	raw, _ := json.Marshal(sc.Assets[0])
	if string(raw) != `{"asset_id":"AST-BG-001","name":"SpaceBg","version":0,"source":"storyboard"}` {
		t.Errorf("a step 11 asset entry has version 0, no file_path: %s", raw)
	}
	raw, _ = json.Marshal(step16.Assets[0])
	if strings.Contains(string(raw), "source") {
		t.Errorf("a step 15 file entry carries no source: %s", raw)
	}
	ms.Actions[2].Params = map[string]any{}
	if _, err := BuildStoryboardStillScene(ShotStageInput{Shot: ms, Frame: in.Sources.Storyboard.Shots[0], Timeline: ms.Timeline()}); !errors.Is(err, ErrTimelineIncomplete) {
		t.Errorf("an action with no parameters: %v", err)
	}
}

func TestShotRenderCommandOutput(t *testing.T) {
	rs, _ := RenderSettingsFor("720p30")
	cmd := NewShotRenderCommand("p1", 2, 12, 3, rs, ShotScene{ShotID: "SH-001"})
	want := ShotRenderOutput{Dir: "/shared/p1/animation/v2/shots", Name: "SH-001_v3", Width: 1280, Height: 720, FPS: 30, Codec: "h264"}
	if cmd.Output != want || cmd.EventType != "render_shot" || cmd.BuildNo != 12 || cmd.ShotVersion != 3 {
		t.Errorf("command %+v", cmd)
	}
	raw, _ := json.Marshal(ShotTimelineCheckRequest{ShotScene: ShotScene{ShotID: "SH-001"}, StillAtSeconds: 2})
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	if body["shot_id"] != "SH-001" || body["still_at_seconds"] != 2.0 || body["output"] != nil {
		t.Errorf("timeline-check body is the scene flattened with still_at_seconds: %s", raw)
	}
}

func TestFrameColors(t *testing.T) {
	cs := ColorSystem{Background: "#111111", Contrast: Contrast{TextToken: "ink"}, Palette: []Swatch{{Token: "ink", Hex: "#EEEEEE"}},
		Journey: []JourneyStep{{BeatKeys: []string{"B1"}, BackgroundToken: "missing"}}}
	bg, text, journey := FrameColors(cs, "B1")
	if bg != "#111111" || text != "#EEEEEE" || journey == nil {
		t.Errorf("a journey token the palette lacks keeps the concept background: %q %q %v", bg, text, journey)
	}
	if _, _, journey := FrameColors(cs, "B9"); journey != nil {
		t.Error("a beat with no journey step has none")
	}
}

func TestBuildShotSceneSendsAnAttachedPlacementWithItsRatio(t *testing.T) {
	in := sceneInput()
	in.Sources.Storyboard.Assets[2].Scale = AssetScale{Ref: "AST-ASTRO-001", Ratio: 0.25}
	in.Timeline.ExtraPlacements = []ExtraPlacement{{AssetID: "AST-LABEL-001", AttachTo: &ExtraAttach{AssetID: "AST-ASTRO-001", Part: "arm", Side: "above"}}}
	sc, err := BuildShotScene(in)
	if err != nil {
		t.Fatal(err)
	}
	got := sc.Frame.Placements[1]
	want := ShotPlacementAttach{AssetID: "AST-ASTRO-001", Part: "arm", Side: "above", Ratio: 0.25}
	if got.Position != "" || got.Attach == nil || *got.Attach != want || got.State != "dim" {
		t.Errorf("attached placement %+v / %+v", got, got.Attach)
	}

	in.Sources.Storyboard.Assets[2].Scale = AssetScale{Ref: "AST-BG-001", Ratio: 0.25}
	sc, err = BuildShotScene(in)
	if err != nil {
		t.Fatal(err)
	}
	if r := sc.Frame.Placements[1].Attach.Ratio; r != 0 {
		t.Errorf("a scale against another asset gives ratio 0, got %v", r)
	}
	raw, _ := json.Marshal(sc.Frame.Placements[0])
	if strings.Contains(string(raw), "attach") {
		t.Errorf("a placement at a position carries no attach: %s", raw)
	}
}

func TestParseRenderRejectionReadsTheStagingIssues(t *testing.T) {
	msg := "timeline của SH-001 còn lỗi: placement_overlap: extra_placements: AST-B đặt thêm che 31% hình AST-A ở đầu shot " +
		"(tính theo hộp nhỏ hơn; tối đa 25%); chọn ô khác cho AST-B; " +
		"placement_overlap: extra_placements: AST-C đặt thêm bị các hình AST-A, AST-D che 40% (tối đa 25%) ở đầu shot; chọn ô khác hay gắn vào tài sản (attach_to); " +
		"attach_part_missing: extra_placements: attach_to gắn vào bộ phận “head” của AST-A, nhưng AST-A không vẽ ra bộ phận này ở đầu shot"
	issues, other := ParseRenderRejection(msg)
	if other || len(issues) != 3 {
		t.Fatalf("three staging issues and nothing else: %v %+v", other, issues)
	}
	if i := issues[0]; i.Code != BuildIssuePlacementOverlap || i.AssetID != "AST-B" || i.OtherAssetID != "AST-A" || i.Share == nil || *i.Share != 0.31 ||
		!strings.HasSuffix(i.Text, "chọn ô khác cho AST-B") {
		t.Errorf("pair overlap %+v", i)
	}
	if i := issues[1]; i.AssetID != "AST-C" || i.OtherAssetID != "AST-A+AST-D" || i.Share == nil || *i.Share != 0.4 {
		t.Errorf("union overlap %+v", i)
	}
	if i := issues[2]; i.Code != BuildIssueAttachPartMissing || i.AssetID != "AST-A" || i.Part != "head" {
		t.Errorf("missing part %+v", i)
	}
	if w := StagingIssueWords("SH-001", issues[1], nil); !strings.Contains(w, "AST-A, AST-D") || !strings.Contains(w, "40%") {
		t.Errorf("union words %q", w)
	}
	extras := []ExtraPlacement{{AssetID: "AST-ARROW", AttachTo: &ExtraAttach{AssetID: "AST-A", Part: "head", Side: "on"}}}
	if w := StagingIssueWords("SH-001", issues[2], extras); !strings.Contains(w, "AST-ARROW gắn vào bộ phận “head” của AST-A") {
		t.Errorf("missing part words name the attached asset: %q", w)
	}

	if issues, other := ParseRenderRejection("timeline của SH-001 còn lỗi: params_invalid (ACT-001): to_position lạ"); len(issues) != 0 || !other {
		t.Errorf("another code is other: %+v %v", issues, other)
	}
	if issues, other := ParseRenderRejection("ffmpeg chết"); len(issues) != 0 || !other {
		t.Errorf("a failure that is not a rejected timeline is other: %+v %v", issues, other)
	}
}

func TestRenderBlockingChecksIncludeAttachAndStagingBuildIssues(t *testing.T) {
	checks := []AnimationCheck{
		{Code: ANAttach, Level: AnimationLevelError, ShotID: "SH-001"},
		{Code: ANPlacementOverlap, Level: AnimationLevelError, ShotID: "SH-001"},
		{Code: ANAttachPart, Level: AnimationLevelError, ShotID: "SH-001"},
		{Code: ANRenderFailed, Level: AnimationLevelError, ShotID: "SH-001"},
	}
	if got := RenderBlockingChecks(checks, "SH-001"); len(got) != 3 {
		t.Errorf("attach and staging build errors block a render, a render failure does not: %+v", got)
	}
}

func TestAnAttachedAssetStartsAtItsTargetsCentre(t *testing.T) {
	st := ShotStaging{
		Shot: MotionShot{ShotID: "SH-001", Actions: []MotionAction{{ActionID: "ACT-001", TargetAssetID: "AST-B", Type: "translate",
			StartTimeSeconds: 0, EndTimeSeconds: 1}}},
		Layout:          ShotLayout{Placements: []ShotPlacement{{AssetID: "AST-A", Position: "center"}}},
		ExtraPlacements: []ExtraPlacement{{AssetID: "AST-B", AttachTo: &ExtraAttach{AssetID: "AST-A", Side: "on"}}},
		Params: func(string) map[string]any {
			return map[string]any{"by": map[string]any{"dx": 2000.0, "dy": 0.0}}
		},
	}
	got := outOfFrameFindings(st)
	if len(got) != 1 || got[0].Facts.AssetID != "AST-B" || got[0].Facts.X != AnimationStageWidth/2+2000 {
		t.Errorf("the attached asset moves from its target's centre: %+v", got)
	}
}
