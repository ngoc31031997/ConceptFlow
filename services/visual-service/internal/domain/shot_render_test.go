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
