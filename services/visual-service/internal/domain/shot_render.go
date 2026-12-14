package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
)

// ShotRenderEventType is the command rendering renders one shot of step 16 on.
const ShotRenderEventType = "render_shot"

// Where a placement of a shot comes from: the approved storyboard frame, or
// the timeline's extra placements.
const (
	PlacementSourceStoryboard = "storyboard"
	PlacementSourceTimeline   = "timeline"
)

// ShotFramePlacement is one asset on the stage at the start of a shot. A
// storyboard placement has the frame's role (subject or main); an extra
// placement has no role and is drawn at the support tier. An empty angle is
// the asset's first view, an empty state its first state.
type ShotFramePlacement struct {
	AssetID  string `json:"asset_id"`
	Role     string `json:"role"`
	Position string `json:"position"`
	Angle    string `json:"angle"`
	State    string `json:"state"`
	Source   string `json:"source"`
}

// ShotFrame is the start of a shot as the storyboard frame lays it out, with
// the timeline's extra placements.
type ShotFrame struct {
	Background   FrameBackground      `json:"background"`
	CameraView   string               `json:"camera_view"`
	TextColor    string               `json:"text_color"`
	Placements   []ShotFramePlacement `json:"placements"`
	OnScreenText []FrameText          `json:"on_screen_text"`
}

// SceneAssetSourceStoryboard marks a scene asset with no file: rendering builds
// it from the asset's current code at step 11. Only its timeline-check takes it.
const SceneAssetSourceStoryboard = "storyboard"

// ShotAssetFile is an asset the shot builder imports, by its component name.
// It is either the locked step 15 file (its version and the absolute path of
// its tsx, no source), or, with Source SceneAssetSourceStoryboard, the asset's
// current step 11 code (version 0, no file path).
type ShotAssetFile struct {
	AssetID  string `json:"asset_id"`
	Name     string `json:"name"`
	Version  int    `json:"version"`
	FilePath string `json:"file_path,omitempty"`
	Source   string `json:"source,omitempty"`
}

// ShotScene is what the deterministic shot builder makes a shot from: the
// frame, the asset files, the kit and one track per motion-spec action with
// its timeline parameters. It is the common part of the render_shot command
// and of rendering's timeline-check.
type ShotScene struct {
	ShotID          string          `json:"shot_id"`
	DurationSeconds float64         `json:"duration_seconds"`
	Kit             json.RawMessage `json:"kit"`
	Frame           ShotFrame       `json:"frame"`
	Assets          []ShotAssetFile `json:"assets"`
	Tracks          []DocumentTrack `json:"tracks"`
}

// ShotRenderOutput is where and how a render_shot command writes its files.
type ShotRenderOutput struct {
	Dir    string `json:"dir"`
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	FPS    int    `json:"fps"`
	Codec  string `json:"codec"`
}

// ShotRenderCommand is the payload of the render_shot command: the scene, the
// render's numbers and its output. The orchestrator sends it to rendering as
// given.
type ShotRenderCommand struct {
	EventType   string           `json:"event_type"`
	BuildNo     int              `json:"build_no"`
	ShotVersion int              `json:"shot_version"`
	Output      ShotRenderOutput `json:"output"`
	ShotScene
}

// ShotTimelineCheckRequest is the body of rendering's timeline-check: the
// scene and the time of the still it draws.
type ShotTimelineCheckRequest struct {
	ShotScene
	StillAtSeconds float64 `json:"still_at_seconds"`
}

// ShotTimelineIssue is one thing the shot builder cannot build; ActionID is
// "" when it is about the layout or an asset.
type ShotTimelineIssue struct {
	Code     string `json:"code"`
	ActionID string `json:"action_id"`
	Text     string `json:"text"`
}

// ShotTimelineCheckResult is rendering's answer to a timeline-check: what it
// cannot build, or the still as base64 PNG when it can.
type ShotTimelineCheckResult struct {
	Errors    []ShotTimelineIssue `json:"errors"`
	PNGBase64 string              `json:"png_base64"`
}

// ShotSceneInput is what a shot's scene is built from: the pinned inputs, the
// visual concept the storyboard pins (it colours the frame and sizes the
// labels), the kit as rendering receives it and the shot's timeline.
type ShotSceneInput struct {
	ProjectID string
	Sources   AnimationSources
	Concept   Document
	Kit       json.RawMessage
	ShotID    string
	Timeline  ShotTimeline
}

// BuildShotScene builds the scene of one shot for step 16: the stage of
// buildShotStage with the motion-spec's shot and the timeline's parameters,
// and as assets the stage's and the actions' targets that have a locked step
// 15 file, in placing order. It is ErrUnknownAnimationShot for a shot not in
// the pinned motion-spec, an error for a shot the storyboard does not have,
// and ErrTimelineIncomplete while an action of a moving shot has no
// parameters.
func BuildShotScene(in ShotSceneInput) (ShotScene, error) {
	ms, ok := motionShot(in.Sources.Motion, in.ShotID)
	if !ok {
		return ShotScene{}, ErrUnknownAnimationShot
	}
	frame, ok := storyboardShot(in.Sources.Storyboard, in.ShotID)
	if !ok {
		return ShotScene{}, fmt.Errorf("storyboard v%d không có shot %s", in.Sources.Storyboard.Version, in.ShotID)
	}
	scene, err := buildShotStage(ShotStageInput{Shot: ms, Frame: frame, Assets: in.Sources.Storyboard.Assets, Concept: in.Concept,
		Kit: in.Kit, Timeline: in.Timeline})
	if err != nil {
		return ShotScene{}, err
	}
	scene.Assets = shotAssetFiles(in.ProjectID, in.Sources.AssetProduction, scene.Frame, ms)
	return scene, nil
}

// ShotStageInput is what the stage of one shot is built from: the motion-spec
// shot (its actions and duration), its storyboard frame, the storyboard's
// assets, the visual concept the storyboard pins (it colours the frame and
// sizes the labels), the kit as rendering receives it and the parameters and
// extra placements of the shot.
type ShotStageInput struct {
	Shot     MotionShot
	Frame    DocumentShot
	Assets   []DocumentAsset
	Concept  Document
	Kit      json.RawMessage
	Timeline ShotTimeline
}

// BuildStoryboardStillScene builds the scene of one shot of a step 13 preview,
// with the shot's own parameters and extra placements: the stage of
// buildShotStage, and as assets the stage's and the actions' targets as
// entries with source SceneAssetSourceStoryboard, named by the storyboard's
// asset, so rendering draws them from their current step 11 code. An asset
// the storyboard does not list is left out; rendering names it
// asset_file_missing. It is ErrTimelineIncomplete while an action has no
// parameters.
func BuildStoryboardStillScene(in ShotStageInput) (ShotScene, error) {
	scene, err := buildShotStage(in)
	if err != nil {
		return ShotScene{}, err
	}
	names := map[string]string{}
	for _, a := range in.Assets {
		names[a.AssetID] = a.Name
	}
	scene.Assets = []ShotAssetFile{}
	for _, id := range sceneAssetIDs(scene.Frame, in.Shot) {
		if name, ok := names[id]; ok {
			scene.Assets = append(scene.Assets, ShotAssetFile{AssetID: id, Name: name, Source: SceneAssetSourceStoryboard})
		}
	}
	return scene, nil
}

// buildShotStage builds the scene of a shot without its assets. The frame is
// laid out as the locked storyboard frame was drawn (ShotFrameLayout,
// coloured like BuildFrameSpec), the extra placements follow it; the tracks
// are the shot's actions in order with their parameters. Steps 13 and 16 both
// stage a shot with it. It is ErrTimelineIncomplete while an action has no
// parameters.
func buildShotStage(in ShotStageInput) (ShotScene, error) {
	ms, frame := in.Shot, in.Frame
	tl := in.Timeline.Normalized()
	tracks := make([]DocumentTrack, 0, len(ms.Actions))
	for _, a := range ms.Actions {
		params := tl.Params(a.ActionID)
		if params == nil {
			return ShotScene{}, fmt.Errorf("%w: %s · %s", ErrTimelineIncomplete, ms.ShotID, a.ActionID)
		}
		tracks = append(tracks, DocumentTrack{ActionID: a.ActionID, TargetAssetID: a.TargetAssetID, Part: a.Part, Type: a.Type,
			StartTimeSeconds: a.StartTimeSeconds, EndTimeSeconds: a.EndTimeSeconds, Easing: a.Easing, ToState: a.ToState, Params: params})
	}
	assets := map[string]DocumentAsset{}
	for _, a := range in.Assets {
		assets[a.AssetID] = a
	}
	layout := ShotFrameLayout(frame, assets)
	background, text, _ := FrameColors(in.Concept.ColorSystem, frame.BeatID)
	scene := ShotScene{ShotID: ms.ShotID, DurationSeconds: ms.DurationSeconds, Kit: in.Kit, Tracks: tracks, Assets: []ShotAssetFile{},
		Frame: ShotFrame{Background: FrameBackground{AssetID: layout.BackgroundAssetID, Color: background}, CameraView: layout.CameraView,
			TextColor: text, Placements: []ShotFramePlacement{}, OnScreenText: []FrameText{}}}
	for _, p := range layout.Placements {
		scene.Frame.Placements = append(scene.Frame.Placements, ShotFramePlacement{AssetID: p.AssetID, Role: p.Role, Position: p.Position,
			Angle: p.Angle, State: p.State, Source: PlacementSourceStoryboard})
	}
	for _, e := range tl.ExtraPlacements {
		state := e.State
		if state == "" {
			state, _ = RefState(frame.AssetRefs, e.AssetID)
		}
		scene.Frame.Placements = append(scene.Frame.Placements, ShotFramePlacement{AssetID: e.AssetID, Position: e.Position,
			Angle: e.Angle, State: state, Source: PlacementSourceTimeline})
	}
	minPx := in.Concept.RepresentationRules.Typography.Labels.MinPx
	for _, l := range layout.Labels {
		scene.Frame.OnScreenText = append(scene.Frame.OnScreenText, FrameText{Text: l.Text, MinPx: minPx, Target: l.Target, Style: l.Style})
	}
	return scene, nil
}

// sceneAssetIDs is the backdrop, every placement and every action's target of
// a shot, once each in that order: the assets its scene imports.
func sceneAssetIDs(frame ShotFrame, ms MotionShot) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	add(frame.Background.AssetID)
	for _, p := range frame.Placements {
		add(p.AssetID)
	}
	for _, a := range ms.Actions {
		add(a.TargetAssetID)
	}
	return out
}

// shotAssetFiles lists the locked step 15 file of each asset of
// sceneAssetIDs. An asset with no file is left out; rendering names it
// asset_file_missing.
func shotAssetFiles(projectID string, prod AssetProduction, frame ShotFrame, ms MotionShot) []ShotAssetFile {
	files := map[string]ProductionAsset{}
	for _, a := range prod.Assets {
		files[a.AssetID] = a
	}
	out := []ShotAssetFile{}
	for _, id := range sceneAssetIDs(frame, ms) {
		if a, ok := files[id]; ok && a.FilePath != "" {
			out = append(out, ShotAssetFile{AssetID: id, Name: a.Name, Version: a.Version, FilePath: path.Join(SharedRoot, projectID, a.FilePath)})
		}
	}
	return out
}

func motionShot(m MotionSpec, shotID string) (MotionShot, bool) {
	for _, sh := range m.Shots {
		if sh.ShotID == shotID {
			return sh, true
		}
	}
	return MotionShot{}, false
}

func storyboardShot(sb StoryboardDocument, shotID string) (DocumentShot, bool) {
	for _, sh := range sb.Shots {
		if sh.ShotID == shotID {
			return sh, true
		}
	}
	return DocumentShot{}, false
}

// ShotRenderDir is the absolute folder of the renders of draft version n.
func ShotRenderDir(projectID string, version int) string {
	return path.Join(SharedRoot, projectID, AnimationDir, fmt.Sprintf("v%d", version), "shots")
}

// ShotRenderName is the file name, without extension, of render k of a shot.
func ShotRenderName(shotID string, shotVersion int) string {
	return fmt.Sprintf("%s_v%d", shotID, shotVersion)
}

// NewShotRenderCommand is the render_shot payload of render buildNo: version
// shotVersion of the scene's shot, written into the renders folder of draft
// version at the render settings.
func NewShotRenderCommand(projectID string, version, buildNo, shotVersion int, rs RenderSettings, scene ShotScene) ShotRenderCommand {
	return ShotRenderCommand{EventType: ShotRenderEventType, BuildNo: buildNo, ShotVersion: shotVersion, ShotScene: scene,
		Output: ShotRenderOutput{Dir: ShotRenderDir(projectID, version), Name: ShotRenderName(scene.ShotID, shotVersion),
			Width: rs.Width, Height: rs.Height, FPS: rs.FPS, Codec: rs.Codec}}
}

// renderBlockingCodes are the check errors that keep a shot from being sent
// to render: what is drawn would not be what the step shows.
var renderBlockingCodes = []string{ANTimelineStale, ANUnsupported, ANPlacement, ANPositionTaken, ANOverlap}

// RenderBlockingChecks is the shot's check errors that keep it from rendering.
func RenderBlockingChecks(checks []AnimationCheck, shotID string) []AnimationCheck {
	out := []AnimationCheck{}
	for _, c := range ShotChecks(checks, shotID) {
		if c.Level == AnimationLevelError && contains(renderBlockingCodes, c.Code) {
			out = append(out, c)
		}
	}
	return out
}

// Errors of a shot render.
var (
	// ErrShotRenderRequestFailed: the orchestrator did not take a render_shot; the render is recorded failed.
	ErrShotRenderRequestFailed = errors.New("không gửi được lệnh render shot")
	// ErrShotStillFailed: rendering found nothing wrong with a previewed timeline yet gave no still.
	ErrShotStillFailed = errors.New("rendering không dựng được ảnh xem trước của shot")
)

// ShotRenderChecksError refuses a render while the shot has check errors that
// block it. It matches ErrAnimationChecksFailed under errors.Is.
type ShotRenderChecksError struct {
	ShotID string
	Checks []AnimationCheck
}

func (e *ShotRenderChecksError) Error() string {
	return fmt.Sprintf("%s còn lỗi máy kiểm chặn render", e.ShotID)
}

// Is makes errors.Is(err, ErrAnimationChecksFailed) hold.
func (e *ShotRenderChecksError) Is(target error) bool { return target == ErrAnimationChecksFailed }
