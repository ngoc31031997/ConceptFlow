package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Fixed values of the animation-production.json document (step 16).
const (
	AnimationSchemaVersion = "1.0"
	AnimationInProgress    = "in_progress"
	AnimationLocked        = "locked"
	AnimationReviewer      = "creator"
	// AnimationDir is the folder under /shared/{project_id}/ that holds every
	// rendered shot.
	AnimationDir = "animation"
	// AnimationBuildTimeout is how long a shot render may run at rendering,
	// counted from when rendering started it, before the screen shows it
	// failed, unless the service is configured otherwise. It outlasts
	// rendering's own 30-minute limit on one shot, so the reason rendering
	// reports arrives first. A render still waiting in rendering's queue never
	// times out.
	AnimationBuildTimeout = 35 * time.Minute
	// AnimationStageWidth and AnimationStageHeight are the stage every
	// coordinate of a timeline is written on: the storyboard frame.
	AnimationStageWidth  = FrameWidth
	AnimationStageHeight = FrameHeight
)

// Status of one shot of step 16, in the order the status rule tries them last
// to first.
const (
	ShotNotStarted     = "not_started"
	ShotTimelineReady  = "timeline_ready"
	ShotRendering      = "rendering"
	ShotReadyForReview = "ready_for_review"
	ShotNeedsFix       = "needs_fix"
)

// RenderNone is the render status of a shot that was never sent to render; the
// other values are those of a build (BuildPending, BuildRunning, BuildReady,
// BuildFailed, BuildCancelled).
const RenderNone = "none"

// VideoOutputLong is the project output mode step 16 can build: the 16:9
// long-form video, the shape of the storyboard frames.
const VideoOutputLong = "long"

// Render container and codec of every shot.
const (
	AnimationContainer = "mp4"
	AnimationCodec     = "h264"
)

// ProjectSettings is what step 16 reads of the project at the orchestrator.
type ProjectSettings struct {
	RenderQuality   string
	VideoOutputMode string
}

// RenderSettings is the size, frame rate and encoding every shot is rendered at,
// computed from the project's render quality.
type RenderSettings struct {
	Quality   string `json:"quality"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	FPS       int    `json:"fps"`
	Container string `json:"container"`
	Codec     string `json:"codec"`
}

// renderQualities maps a project's render quality to width, height and fps.
var renderQualities = map[string][3]int{
	"480p15":  {854, 480, 15},
	"720p30":  {1280, 720, 30},
	"1080p60": {1920, 1080, 60},
	"4k60":    {3840, 2160, 60},
}

// RenderSettingsFor computes the render settings of a render quality; an
// unknown quality is ErrRenderSettingsUnknown.
func RenderSettingsFor(quality string) (RenderSettings, error) {
	v, ok := renderQualities[quality]
	if !ok {
		return RenderSettings{}, fmt.Errorf("%w (%q)", ErrRenderSettingsUnknown, quality)
	}
	return RenderSettings{Quality: quality, Width: v[0], Height: v[1], FPS: v[2], Container: AnimationContainer, Codec: AnimationCodec}, nil
}

// AnimationInputName names one input box of step 16.
type AnimationInputName string

// The inputs of step 16 in screen order. motion-spec and storyboard are read
// at the versions the pinned asset-production pins.
const (
	ANInputAssetProduction AnimationInputName = "asset_production"
	ANInputMotionSpec      AnimationInputName = "motion_spec"
	ANInputStoryboard      AnimationInputName = "storyboard"
	ANInputKit             AnimationInputName = "kit"
	ANInputRenderSettings  AnimationInputName = "render_settings"
)

// AnimationInputs are the input boxes of the screen, in order.
var AnimationInputs = []AnimationInputName{ANInputAssetProduction, ANInputMotionSpec, ANInputStoryboard, ANInputKit, ANInputRenderSettings}

// AnimationInputSteps is the step of the flow that makes each input; the kit is
// picked with the visual concept and the render settings live in the project
// settings (0).
var AnimationInputSteps = map[AnimationInputName]int{
	ANInputAssetProduction: 15, ANInputMotionSpec: 13, ANInputStoryboard: 11, ANInputKit: 8, ANInputRenderSettings: 0,
}

// AnimationInputFiles names each input as the Creator knows it.
var AnimationInputFiles = map[AnimationInputName]string{
	ANInputAssetProduction: "asset-production.json", ANInputMotionSpec: "motion-spec.json", ANInputStoryboard: "storyboard.json",
	ANInputKit: "kit tham chiếu", ANInputRenderSettings: "cài đặt render",
}

// AnimationSourceVersions are the inputs a draft pins (input_refs) and a locked
// document records (source_versions).
type AnimationSourceVersions struct {
	AssetProduction int    `json:"asset_production"`
	MotionSpec      int    `json:"motion_spec"`
	Storyboard      int    `json:"storyboard"`
	AssetManifest   int    `json:"asset_manifest"`
	KitHash         string `json:"kit_hash"`
	RenderSettings  string `json:"render_settings"`
}

// AnimationProductionDraft is the doc column of a draft row; the shots live in
// shot_production.
type AnimationProductionDraft struct {
	RenderSettings RenderSettings `json:"render_settings"`
}

// TimelineTrack is the parameters written for one action of the motion-spec.
type TimelineTrack struct {
	ActionID string         `json:"action_id"`
	Params   map[string]any `json:"params"`
}

// ShotTimeline is what the AI or the Creator writes for one shot: the tracks'
// parameters and the extra placements. Everything else is copied from the
// pinned motion-spec and storyboard.
type ShotTimeline struct {
	ExtraPlacements []ExtraPlacement `json:"extra_placements"`
	Tracks          []TimelineTrack  `json:"tracks"`
}

// Normalized returns the timeline with empty lists instead of nil.
func (t ShotTimeline) Normalized() ShotTimeline {
	if t.ExtraPlacements == nil {
		t.ExtraPlacements = []ExtraPlacement{}
	}
	if t.Tracks == nil {
		t.Tracks = []TimelineTrack{}
	}
	return t
}

// Params returns the parameters written for an action, nil when none.
func (t ShotTimeline) Params(actionID string) map[string]any {
	for _, tr := range t.Tracks {
		if tr.ActionID == actionID {
			return tr.Params
		}
	}
	return nil
}

// UsedAsset is an asset the shot builder imported, at its asset-production version.
type UsedAsset struct {
	AssetID string `json:"asset_id"`
	Version int    `json:"version"`
}

// ShotProduction is one row of shot_production: one shot of one version. The
// render fields describe the shot's last ready render; BuildNo and
// RenderStatus describe its latest build, RenderError the latest failure.
type ShotProduction struct {
	ShotID                  string
	Position                int
	Timeline                ShotTimeline
	CreatorFields           []string
	InputHash               string
	WrittenAt               *time.Time
	ReviewNote              string
	BuildNo                 *int
	RenderStatus            string
	RenderHash              string
	ShotVersion             int
	RenderPath              string
	PreviewPath             string
	SourceProject           string
	RenderedDurationSeconds float64
	UsedAssets              []UsedAsset
	RenderError             string
	Revision                int
}

// NewShotProduction is the row of a shot that has nothing written yet.
func NewShotProduction(shotID string, position int) ShotProduction {
	return ShotProduction{ShotID: shotID, Position: position, Timeline: ShotTimeline{}.Normalized(),
		CreatorFields: []string{}, RenderStatus: RenderNone, UsedAssets: []UsedAsset{}}
}

// HasRender reports whether the shot has a ready render.
func (s ShotProduction) HasRender() bool { return s.ShotVersion > 0 && s.RenderPath != "" }

// AnimationBuild is one row of animation_builds: one render of one shot.
type AnimationBuild struct {
	BuildNo         int
	Version         int
	ShotID          string
	ShotVersion     int
	RenderHash      string
	Request         json.RawMessage
	Status          string
	RenderPath      string
	PreviewPath     string
	SourceProject   string
	DurationSeconds float64
	UsedAssets      []UsedAsset
	Error           string
	RequestedAt     time.Time
	// StartedAt is when rendering began building it; nil while it waits in
	// rendering's queue.
	StartedAt  *time.Time
	FinishedAt *time.Time
	// QueueAhead counts the unfinished shot renders of every project that
	// were requested before this one, while it is pending; 0 otherwise.
	QueueAhead int
}

// Unfinished reports whether the build has no outcome yet.
func (b AnimationBuild) Unfinished() bool {
	return b.Status == BuildPending || b.Status == BuildRunning
}

// TimedOut reports whether a running build has run longer than timeout since
// rendering started it. A pending build only waits its turn in rendering's
// queue and never times out.
func (b AnimationBuild) TimedOut(now time.Time, timeout time.Duration) bool {
	if b.Status != BuildRunning {
		return false
	}
	started := b.RequestedAt
	if b.StartedAt != nil {
		started = *b.StartedAt
	}
	return now.Sub(started) > timeout
}

// AnimationBuildResult is the outcome rendering reported for a shot render,
// relayed by the orchestrator. Paths are absolute under /shared/{project_id}/animation/.
type AnimationBuildResult struct {
	Status          string      `json:"status"`
	VideoPath       string      `json:"video_path"`
	PosterPath      string      `json:"poster_path"`
	SourcePath      string      `json:"source_path"`
	DurationSeconds float64     `json:"duration_seconds"`
	UsedAssets      []UsedAsset `json:"used_assets"`
	Error           string      `json:"error"`
}

// Validate checks a result is ready with its three files under the project's
// animation folder and a length, failed, or running (rendering started the
// build). It is ErrInvalidEdit otherwise.
func (r AnimationBuildResult) Validate(projectID string) error {
	switch r.Status {
	case BuildReady:
		if r.DurationSeconds <= 0 {
			return shapeError("bản render xong cần duration_seconds > 0")
		}
		root := path.Join(SharedRoot, projectID, AnimationDir) + "/"
		for name, p := range map[string]string{"video_path": r.VideoPath, "poster_path": r.PosterPath, "source_path": r.SourcePath} {
			if p == "" || path.Clean(p) != p || !strings.HasPrefix(p, root) {
				return shapeError("%s %q phải là đường dẫn dưới %s", name, p, root)
			}
		}
	case BuildFailed, BuildRunning:
	default:
		return shapeError("status %q phải là ready, failed hoặc running", r.Status)
	}
	return nil
}

// DocumentTrack is one track of a shot's timeline in the document: the
// motion-spec action and its parameters.
type DocumentTrack struct {
	ActionID         string         `json:"action_id"`
	TargetAssetID    string         `json:"target_asset_id"`
	Part             string         `json:"part"`
	Type             string         `json:"type"`
	StartTimeSeconds float64        `json:"start_time_seconds"`
	EndTimeSeconds   float64        `json:"end_time_seconds"`
	Easing           string         `json:"easing"`
	ToState          string         `json:"to_state"`
	Params           map[string]any `json:"params"`
}

// DocumentTimeline is a shot's timeline in the document.
type DocumentTimeline struct {
	ExtraPlacements []ExtraPlacement `json:"extra_placements"`
	Tracks          []DocumentTrack  `json:"tracks"`
}

// AnimationShot is one shot of animation-production.json. The first five
// fields are the Creator's shot-status.csv columns.
type AnimationShot struct {
	ShotID                  string           `json:"shot_id"`
	AssetIDs                []string         `json:"asset_ids"`
	RenderPath              string           `json:"render_path"`
	Status                  string           `json:"status"`
	ReviewNote              string           `json:"review_note"`
	Version                 int              `json:"version"`
	PreviewPath             string           `json:"preview_path"`
	SourceProject           string           `json:"source_project"`
	IsStatic                bool             `json:"is_static"`
	DurationSeconds         float64          `json:"duration_seconds"`
	RenderedDurationSeconds float64          `json:"rendered_duration_seconds"`
	UsedAssets              []UsedAsset      `json:"used_assets"`
	Timeline                DocumentTimeline `json:"timeline"`
	Error                   string           `json:"error"`
}

// AnimationComment is a warning still open when the document was locked.
type AnimationComment struct {
	Code   string `json:"code"`
	ShotID string `json:"shot_id"`
	Text   string `json:"text"`
}

// AnimationReview is who locked the document, when, and the warnings left open.
type AnimationReview struct {
	Reviewer   string             `json:"reviewer"`
	ApprovedAt *time.Time         `json:"approved_at"`
	Comments   []AnimationComment `json:"comments"`
}

// AnimationProduction is the animation-production.json document.
type AnimationProduction struct {
	SchemaVersion  string                  `json:"schema_version"`
	ProjectID      string                  `json:"project_id"`
	DocumentID     string                  `json:"document_id"`
	Status         string                  `json:"status"`
	Version        int                     `json:"version"`
	LockedAt       *time.Time              `json:"locked_at"`
	SourceVersions AnimationSourceVersions `json:"source_versions"`
	RenderSettings RenderSettings          `json:"render_settings"`
	Shots          []AnimationShot         `json:"shots"`
	Review         AnimationReview         `json:"review"`
}

// AnimationDocumentID is the document id of a version.
func AnimationDocumentID(version int) string { return fmt.Sprintf("animation-production-v%d", version) }

// ShotStatusCSVHeader is the header of shot-status.csv, the Creator's template.
var ShotStatusCSVHeader = []string{"shot_id", "asset_ids", "render_path", "status", "review_note"}

// ShotStatusCSVRows is the document's shots as rows of shot-status.csv, asset
// ids joined with ";".
func ShotStatusCSVRows(doc AnimationProduction) [][]string {
	out := make([][]string, 0, len(doc.Shots))
	for _, s := range doc.Shots {
		out = append(out, []string{s.ShotID, strings.Join(s.AssetIDs, ";"), s.RenderPath, s.Status, s.ReviewNote})
	}
	return out
}

// --- frame layout --------------------------------------------------------------------

// Placement roles of step 16: the frame's subject and main object, and the
// support role of an extra placement.
const PlacementSupport = "support"

// ShotPlacement is one asset placed at the start of a shot.
type ShotPlacement struct {
	AssetID  string
	Role     string
	Position string
	Angle    string
	State    string
}

// ShotLayout is the start of a shot as the storyboard frame lays it out.
type ShotLayout struct {
	BackgroundAssetID string
	CameraView        string
	Placements        []ShotPlacement
	Labels            []ShotLabel
}

// ShotFrameLayout lays a locked storyboard shot out as the frame was drawn: the
// first backdrop among the references fills the background, a subject or main
// object that is an asset of the references and not a backdrop is placed.
func ShotFrameLayout(sh DocumentShot, assets map[string]DocumentAsset) ShotLayout {
	l := ShotLayout{CameraView: sh.Composition.CameraView, Placements: []ShotPlacement{}, Labels: sh.OnScreenText}
	if l.Labels == nil {
		l.Labels = []ShotLabel{}
	}
	for _, ref := range sh.AssetRefs {
		if a, ok := assets[ref.AssetID]; ok && a.Kind == AssetKindBackdrop {
			l.BackgroundAssetID = ref.AssetID
			break
		}
	}
	for _, p := range []struct{ ref, pos, angle, role string }{
		{sh.Composition.Subject, sh.Composition.SubjectPosition, sh.Composition.SubjectAngle, PlacementSubject},
		{sh.Composition.MainObject, sh.Composition.MainObjectPosition, sh.Composition.MainObjectAngle, PlacementMain},
	} {
		state, named := RefState(sh.AssetRefs, p.ref)
		if p.ref == "" || !named || assets[p.ref].Kind == AssetKindBackdrop {
			continue
		}
		l.Placements = append(l.Placements, ShotPlacement{AssetID: p.ref, Role: p.role, Position: p.pos, Angle: p.angle, State: state})
	}
	return l
}

// stagePositions is the centre of each frame position as a share of the
// stage, the same table as rendering's frame host.
var stagePositions = map[string][2]float64{
	"upper_left": {1.0 / 6, 1.0 / 6}, "upper_center": {0.5, 1.0 / 6}, "upper_right": {5.0 / 6, 1.0 / 6},
	"center_left": {1.0 / 6, 0.5}, "center": {0.5, 0.5}, "center_right": {5.0 / 6, 0.5},
	"lower_left": {1.0 / 6, 5.0 / 6}, "lower_center": {0.5, 5.0 / 6}, "lower_right": {5.0 / 6, 5.0 / 6},
	PositionSplitLeft: {0.25, 0.5}, PositionSplitRight: {0.75, 0.5}, "full": {0.5, 0.5},
}

// Targets of a translate just outside one edge of the stage.
var offStagePositions = []string{"off_left", "off_right", "off_top", "off_bottom"}

// --- hashes ---------------------------------------------------------------------------

// Parts of a shot's input hash, named as the Creator reads them.
const (
	inputPartActions = "action ở bước 13"
	inputPartFrame   = "khung ở bước 11"
	inputPartAssets  = "tài nguyên ở bước 15"
)

var inputHashParts = []string{inputPartActions, inputPartFrame, inputPartAssets}

// shortHash is the first 16 hex characters of the SHA-256 of v's JSON.
func shortHash(v any) string {
	raw, _ := json.Marshal(v)
	return hashText(string(raw))[:16]
}

// ShotInputHash is the hash of what a shot's timeline is written against, in
// three dot-separated parts so a change can be named: the shot's actions
// without their description (with the parameters step 13 wrote and the shot's
// extra placements), the frame layout with the step 8–10 versions that colour
// it, and the asset-production version of every asset of the shot. Empty
// parameters and no extra placements stay out of the hashed JSON, so a shot
// without them hashes as it did before motion-specs carried them.
func ShotInputHash(sh MotionShot, layout ShotLayout, frameSources StoryboardSourceVersions, assetIDs []string, versions map[string]int) string {
	type action struct {
		ActionID, TargetAssetID, Type string
		Start, End                    float64
		Easing, Part, ToState         string
		Params                        map[string]any `json:",omitempty"`
	}
	actions := make([]action, 0, len(sh.Actions))
	for _, a := range sh.Actions {
		actions = append(actions, action{a.ActionID, a.TargetAssetID, a.Type, a.StartTimeSeconds, a.EndTimeSeconds, a.Easing, a.Part, a.ToState, a.Params})
	}
	var actionPart any = actions
	if len(sh.ExtraPlacements) > 0 {
		actionPart = struct {
			Actions         []action
			ExtraPlacements []ExtraPlacement
		}{actions, sh.ExtraPlacements}
	}
	frame := struct {
		Layout  ShotLayout
		Sources StoryboardSourceVersions
	}{layout, frameSources}
	ids := append([]string{}, assetIDs...)
	sort.Strings(ids)
	assets := make([]UsedAsset, 0, len(ids))
	for _, id := range ids {
		assets = append(assets, UsedAsset{AssetID: id, Version: versions[id]})
	}
	return strings.Join([]string{shortHash(actionPart), shortHash(frame), shortHash(assets)}, ".")
}

// changedInputParts names the parts of an input hash that differ, in order.
func changedInputParts(written, current string) []string {
	a, b := strings.Split(written, "."), strings.Split(current, ".")
	if len(a) != len(inputHashParts) || len(b) != len(inputHashParts) {
		return append([]string{}, inputHashParts...)
	}
	out := []string{}
	for i, name := range inputHashParts {
		if a[i] != b[i] {
			out = append(out, name)
		}
	}
	return out
}

// ShotRenderHash is the hash of everything a render of the shot is made from:
// its input hash, its timeline, the render settings and the kit.
func ShotRenderHash(inputHash string, tl ShotTimeline, rs RenderSettings, kitHash string) string {
	raw, _ := json.Marshal(struct {
		InputHash string
		Timeline  ShotTimeline
		Settings  RenderSettings
		KitHash   string
	}{inputHash, tl.Normalized(), rs, kitHash})
	return hashText(string(raw))
}

// KitHash is the hash of a reference kit as it is sent to the shot builder.
func KitHash(kit json.RawMessage) string { return hashText(string(kit)) }

// --- timeline shape -------------------------------------------------------------------

// Bounds of the timeline parameters.
const (
	maxArc            = 0.5
	minWholeScale     = 0.05
	maxWholeScale     = 8
	minPartScale      = 0.1
	maxPartScale      = 4
	maxDegrees        = 720
	maxDeformAmount   = 0.5
	maxPartTranslateK = 1
)

var (
	transformOrigins = []string{"center", "top", "bottom"}
	deformModes      = []string{"squash_stretch", "skew_x", "skew_y"}
	stateTransitions = []string{"cut", "crossfade"}
)

// paramReader checks one action's parameters against the table of its type.
// It keeps the first problem found: path names the nested object it is in
// ("" at the top, " · by" inside by) and msg says what is wrong.
type paramReader struct {
	path   string
	params map[string]any
	msg    string
	at     string
}

func (p *paramReader) fail(format string, args ...any) {
	if p.msg == "" {
		p.msg, p.at = fmt.Sprintf(format, args...), p.path
	}
}

// onlyKeys fails when params has a key outside allowed.
func (p *paramReader) onlyKeys(allowed ...string) {
	keys := make([]string, 0, len(p.params))
	for k := range p.params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !contains(allowed, k) {
			p.fail("khoá lạ %q (chỉ nhận %s)", k, strings.Join(allowed, ", "))
		}
	}
}

func (p *paramReader) has(key string) bool { _, ok := p.params[key]; return ok }

// number reads a required (or present optional) number within [lo, hi].
func (p *paramReader) number(key string, lo, hi float64, required bool) (float64, bool) {
	v, ok := p.params[key]
	if !ok {
		if required {
			p.fail("thiếu %s", key)
		}
		return 0, false
	}
	f, isNum := v.(float64)
	if !isNum {
		p.fail("%s phải là số", key)
		return 0, false
	}
	if f < lo || f > hi {
		p.fail("%s = %s ngoài khoảng [%s; %s]", key, viNumber(f), viNumber(lo), viNumber(hi))
		return 0, false
	}
	return f, true
}

// word reads a required (or present optional) string from a closed list.
func (p *paramReader) word(key string, list []string, required bool) {
	v, ok := p.params[key]
	if !ok {
		if required {
			p.fail("thiếu %s", key)
		}
		return
	}
	s, isStr := v.(string)
	if !isStr || !oneOf(s, list) {
		p.fail("%s phải thuộc %s", key, strings.Join(list, ", "))
	}
}

// by reads the {dx, dy} offset, each within its bound.
func (p *paramReader) by(maxX, maxY float64) {
	obj, ok := p.params["by"].(map[string]any)
	if !ok {
		p.fail("by phải là object {dx, dy}")
		return
	}
	inner := paramReader{path: p.path + " · by", params: obj}
	inner.onlyKeys("dx", "dy")
	inner.number("dx", -maxX, maxX, true)
	inner.number("dy", -maxY, maxY, true)
	if inner.msg != "" && p.msg == "" {
		p.msg, p.at = inner.msg, inner.at
	}
}

// ValidateTrackParams checks the parameters of one action against the table of
// its type, for the whole asset (part "") or one of its parts. A missing or
// unknown key, a wrong type or a value out of range is ErrInvalidEdit, its
// text led by where.
func ValidateTrackParams(where, actionType, part string, params map[string]any) error {
	if params == nil {
		return shapeError("%s: thiếu params", where)
	}
	if at, msg := trackParamsProblem(actionType, part, params); msg != "" {
		return shapeError("%s%s: %s", where, at, msg)
	}
	return nil
}

// TrackParamsProblem says in words why params do not fit the table of the
// action's type and part ("to_scale = 12 ngoài khoảng [0,05; 8]", "by · dx =
// …"), "" when they fit. It applies the rules of ValidateTrackParams.
func TrackParamsProblem(actionType, part string, params map[string]any) string {
	if params == nil {
		return "thiếu params"
	}
	at, msg := trackParamsProblem(actionType, part, params)
	if msg == "" {
		return ""
	}
	if at = strings.TrimPrefix(at, " · "); at != "" {
		return at + " · " + msg
	}
	return msg
}

// trackParamsProblem checks params against the table of the action's type and
// part and returns the first problem: the nested object it is in and what is
// wrong; msg is "" when the parameters fit.
func trackParamsProblem(actionType, part string, params map[string]any) (at, msg string) {
	p := &paramReader{params: params}
	whole := part == ""
	switch actionType {
	case "translate":
		if !whole {
			p.onlyKeys("by")
			p.by(maxPartTranslateK, maxPartTranslateK)
			break
		}
		p.onlyKeys("to_position", "by", "arc")
		switch {
		case p.has("to_position") == p.has("by"):
			p.fail("cần đúng một trong to_position, by")
		case p.has("to_position"):
			p.word("to_position", append(append([]string{}, ShotPositions...), offStagePositions...), true)
		default:
			p.by(AnimationStageWidth, AnimationStageHeight)
		}
		p.number("arc", -maxArc, maxArc, false)
	case "scale":
		if whole {
			p.onlyKeys("to_scale", "origin")
			p.number("to_scale", minWholeScale, maxWholeScale, true)
			p.word("origin", transformOrigins, false)
		} else {
			p.onlyKeys("to_scale")
			p.number("to_scale", minPartScale, maxPartScale, true)
		}
	case "rotate":
		if whole {
			p.onlyKeys("to_degrees", "origin")
			p.word("origin", transformOrigins, false)
		} else {
			p.onlyKeys("to_degrees")
		}
		p.number("to_degrees", -maxDegrees, maxDegrees, true)
	case "fade_in":
		p.onlyKeys("from_opacity", "to_opacity")
		from, ok1 := p.number("from_opacity", 0, 1, true)
		to, ok2 := p.number("to_opacity", 0, 1, true)
		if ok1 && ok2 && from >= to {
			p.fail("from_opacity phải nhỏ hơn to_opacity")
		}
	case "fade_out":
		p.onlyKeys("to_opacity")
		p.number("to_opacity", 0, 1, true)
	case "deform":
		if whole {
			p.onlyKeys("mode", "amount", "origin", "hold")
			p.word("origin", transformOrigins, false)
		} else {
			p.onlyKeys("mode", "amount", "hold")
		}
		p.word("mode", deformModes, true)
		if amount, ok := p.number("amount", -maxDeformAmount, maxDeformAmount, true); ok && amount == 0 {
			p.fail("amount phải khác 0")
		}
		if v, ok := params["hold"]; !ok {
			p.fail("thiếu hold")
		} else if _, isBool := v.(bool); !isBool {
			p.fail("hold phải là true hoặc false")
		}
	case MotionActionStateChange:
		p.onlyKeys("transition")
		p.word("transition", stateTransitions, true)
	default:
		p.fail("loại action %q không có bảng tham số", actionType)
	}
	return p.at, p.msg
}

// ValidateTimeline checks a timeline's shape against the shot: every track
// names an action of the shot once and its parameters fit the action's type;
// every extra placement names an asset, a frame position, and an angle and a
// state the asset has (or "" for its first). views and states are each asset's
// views and state ids. Rule violations that are not about shape are left to
// the checks.
func ValidateTimeline(sh MotionShot, tl ShotTimeline, views, states map[string][]string) error {
	actions := map[string]MotionAction{}
	for _, a := range sh.Actions {
		actions[a.ActionID] = a
	}
	seen := map[string]bool{}
	for i, tr := range tl.Tracks {
		a, ok := actions[tr.ActionID]
		if !ok {
			return shapeError("tracks[%d].action_id %q không phải action của %s", i, tr.ActionID, sh.ShotID)
		}
		if seen[tr.ActionID] {
			return shapeError("tracks có %s hai lần", tr.ActionID)
		}
		seen[tr.ActionID] = true
		if err := ValidateTrackParams(fmt.Sprintf("%s · %s", sh.ShotID, tr.ActionID), a.Type, a.Part, tr.Params); err != nil {
			return err
		}
	}
	for i, e := range tl.ExtraPlacements {
		if err := validateExtraPlacement(i, e); err != nil {
			return err
		}
		if err := validateExtraPlacementAsset(i, e, views, states); err != nil {
			return err
		}
	}
	return nil
}

// validateExtraPlacement checks what an extra placement's shape needs on its
// own: an asset id and exactly one of a position of the frame vocabulary and
// an attach_to naming another asset and a side of AttachSides.
func validateExtraPlacement(i int, e ExtraPlacement) error {
	switch {
	case strings.TrimSpace(e.AssetID) == "":
		return shapeError("extra_placements[%d] thiếu asset_id", i)
	case e.AttachTo != nil && e.Position != "":
		return shapeError("extra_placements[%d] chỉ ghi một trong position và attach_to", i)
	case e.AttachTo == nil && e.Position == "":
		return shapeError("extra_placements[%d] thiếu position hoặc attach_to", i)
	case e.AttachTo == nil && !oneOf(e.Position, ShotPositions):
		return shapeError("extra_placements[%d].position %q không thuộc %s", i, e.Position, strings.Join(ShotPositions, ", "))
	case e.AttachTo == nil:
		return nil
	case strings.TrimSpace(e.AttachTo.AssetID) == "":
		return shapeError("extra_placements[%d].attach_to thiếu asset_id", i)
	case e.AttachTo.AssetID == e.AssetID:
		return shapeError("extra_placements[%d]: %s không gắn được vào chính nó", i, e.AssetID)
	case !oneOf(e.AttachTo.Side, AttachSides):
		return shapeError("extra_placements[%d].attach_to.side %q không thuộc %s", i, e.AttachTo.Side, strings.Join(AttachSides, ", "))
	}
	return nil
}

// validateExtraPlacementAsset checks an extra placement's angle and state
// against the asset's views and states; "" names the asset's first one.
func validateExtraPlacementAsset(i int, e ExtraPlacement, views, states map[string][]string) error {
	switch {
	case e.Angle != "" && !contains(views[e.AssetID], e.Angle):
		return shapeError("extra_placements[%d].angle %q không phải góc của %s", i, e.Angle, e.AssetID)
	case e.State != "" && !contains(states[e.AssetID], e.State):
		return shapeError("extra_placements[%d].state %q không phải trạng thái của %s", i, e.State, e.AssetID)
	}
	return nil
}

// --- the document and its checks ---------------------------------------------------------

// Check codes of step 16.
const (
	ANInputStale     = "AN-INPUT-STALE"
	ANChain          = "AN-CHAIN"
	ANAspect         = "AN-ASPECT"
	ANParams         = "AN-PARAMS"
	ANTimelineStale  = "AN-TIMELINE-STALE"
	ANUnsupported    = "AN-UNSUPPORTED"
	ANPlacement      = "AN-PLACEMENT"
	ANPositionTaken  = "AN-POSITION-TAKEN"
	ANOverlap        = "AN-OVERLAP"
	ANNotRendered    = "AN-NOT-RENDERED"
	ANRenderFailed   = "AN-RENDER-FAILED"
	ANRenderDuration = "AN-RENDER-DURATION"
	ANExtraPlacement = "AN-EXTRA-PLACEMENT"
	ANOutOfFrame     = "AN-OUT-OF-FRAME"
	ANStateSame      = "AN-STATE-SAME"
	ANAttach         = "AN-ATTACH"
	// ANPlacementOverlap: drawing the shot found an extra placement covering,
	// or covered by, other assets past the builder's limit.
	ANPlacementOverlap = "AN-PLACEMENT-OVERLAP"
	// ANAttachPart: drawing the shot found an attached placement on a part
	// its target does not draw.
	ANAttachPart = "AN-ATTACH-PART"
)

// Levels of a step 16 check: an error blocks the lock, a warning does not.
const (
	AnimationLevelError = "error"
	AnimationLevelWarn  = "warning"
)

// notYetDoneCodes are the errors that say a shot is not finished rather than
// wrong; they do not make it needs_fix.
var notYetDoneCodes = []string{ANParams, ANNotRendered}

// AnimationCheck is one finding of the step 16 checks. ShotID and ActionID are
// "" for findings about the whole step or the whole shot.
type AnimationCheck struct {
	Code     string `json:"code"`
	Level    string `json:"level"`
	ShotID   string `json:"shot_id"`
	ActionID string `json:"action_id"`
	Text     string `json:"text"`
}

// AnimationSources are the locked inputs the document is built from: the
// pinned asset-production and the motion-spec and storyboard it pins.
type AnimationSources struct {
	AssetProduction AssetProduction
	Motion          MotionSpec
	Storyboard      StoryboardDocument
}

// AnimationLatest is what is current now: the latest locked asset-production
// and motion-spec, the kit's hash, the render quality and the output mode.
type AnimationLatest struct {
	AssetProduction int
	MotionSpec      int
	KitHash         string
	RenderQuality   string
	OutputMode      string
}

// AnimationBuildInput is what the screen and the lock build the document from.
// Builds holds the latest build of each shot, by build number.
type AnimationBuildInput struct {
	ProjectID      string
	Version        int
	Sources        AnimationSources
	Pinned         AnimationSourceVersions
	Latest         AnimationLatest
	RenderSettings RenderSettings
	Rows           map[string]ShotProduction
	Builds         map[int]AnimationBuild
	Now            time.Time
	BuildTimeout   time.Duration
}

// AnimationBuilt is a built draft: the document, every check item and each
// shot's current input and render hashes.
type AnimationBuilt struct {
	Doc          AnimationProduction
	Checks       []AnimationCheck
	InputHashes  map[string]string
	RenderHashes map[string]string
}

// shotScene is one shot with everything its checks read.
type shotScene struct {
	motion     MotionShot
	layout     ShotLayout
	kinds      map[string]string
	types      map[string]string
	refs       []AssetRef
	states     map[string][]string
	parts      map[string][]string
	row        ShotProduction
	build      *AnimationBuild
	inputHash  string
	renderHash string
}

// BuildAnimationProduction runs the checks and builds the draft document: one
// shot per motion-spec shot in its order, with its timeline, its last ready
// render and its status. No review yet.
func BuildAnimationProduction(in AnimationBuildInput) AnimationBuilt {
	out := AnimationBuilt{Checks: stepChecks(in), InputHashes: map[string]string{}, RenderHashes: map[string]string{}}
	doc := AnimationProduction{SchemaVersion: AnimationSchemaVersion, ProjectID: in.ProjectID, DocumentID: AnimationDocumentID(in.Version),
		Status: AnimationInProgress, Version: in.Version, SourceVersions: in.Pinned, RenderSettings: in.RenderSettings,
		Shots: []AnimationShot{}, Review: AnimationReview{Reviewer: AnimationReviewer, Comments: []AnimationComment{}}}
	for _, sc := range shotScenes(in) {
		checks := shotChecks(in, sc)
		out.Checks = append(out.Checks, checks...)
		out.InputHashes[sc.motion.ShotID], out.RenderHashes[sc.motion.ShotID] = sc.inputHash, sc.renderHash
		doc.Shots = append(doc.Shots, documentShot(in, sc, checks))
	}
	out.Doc = doc
	return out
}

// shotScenes pairs every motion-spec shot with its frame, its row and its
// latest build, and computes its hashes.
func shotScenes(in AnimationBuildInput) []shotScene {
	assets := map[string]DocumentAsset{}
	kinds := map[string]string{}
	types := map[string]string{}
	for _, a := range in.Sources.Storyboard.Assets {
		assets[a.AssetID] = a
		kinds[a.AssetID], types[a.AssetID] = a.Kind, a.Type
	}
	frames := map[string]DocumentShot{}
	for _, sh := range in.Sources.Storyboard.Shots {
		frames[sh.ShotID] = sh
	}
	states := map[string][]string{}
	parts := map[string][]string{}
	versions := map[string]int{}
	for _, a := range in.Sources.AssetProduction.Assets {
		states[a.AssetID] = a.States
		parts[a.AssetID] = a.Layers
		versions[a.AssetID] = a.Version
	}
	out := make([]shotScene, 0, len(in.Sources.Motion.Shots))
	for _, ms := range in.Sources.Motion.Shots {
		frame := frames[ms.ShotID]
		sc := shotScene{motion: ms, layout: ShotFrameLayout(frame, assets), kinds: kinds, types: types, refs: frame.AssetRefs, states: states, parts: parts}
		row, ok := in.Rows[ms.ShotID]
		if !ok {
			row = NewShotProduction(ms.ShotID, len(out))
		}
		sc.row = row
		if row.BuildNo != nil {
			if b, ok := in.Builds[*row.BuildNo]; ok {
				sc.build = &b
			}
		}
		sc.inputHash = ShotInputHash(ms, sc.layout, in.Sources.Storyboard.SourceVersions, shotAssetIDs(ms, frame.AssetRefs), versions)
		sc.renderHash = ShotRenderHash(sc.inputHash, row.Timeline, in.RenderSettings, in.Pinned.KitHash)
		out = append(out, sc)
	}
	return out
}

// ShotAssetIDs is every asset the shot names: its storyboard references, then
// the targets of its actions.
func ShotAssetIDs(ms MotionShot, refs []AssetRef) []string { return shotAssetIDs(ms, refs) }

// shotAssetIDs is every asset the shot names: its references, then the
// targets of its actions.
func shotAssetIDs(ms MotionShot, refs []AssetRef) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, r := range refs {
		if !seen[r.AssetID] {
			seen[r.AssetID] = true
			out = append(out, r.AssetID)
		}
	}
	for _, a := range ms.Actions {
		if !seen[a.TargetAssetID] {
			seen[a.TargetAssetID] = true
			out = append(out, a.TargetAssetID)
		}
	}
	return out
}

// stepChecks are the findings about the whole step: stale inputs, the
// motion-spec chain and the output shape.
func stepChecks(in AnimationBuildInput) []AnimationCheck {
	out := []AnimationCheck{}
	stale := func(text string) {
		out = append(out, AnimationCheck{Code: ANInputStale, Level: AnimationLevelError, Text: text})
	}
	if m, n := in.Latest.AssetProduction, in.Pinned.AssetProduction; m > n {
		stale(fmt.Sprintf("%s đã có v%d, bước này đang dùng v%d. Bấm “Dùng v%d”.", AnimationInputFiles[ANInputAssetProduction], m, n, m))
	}
	if in.Latest.KitHash != "" && in.Latest.KitHash != in.Pinned.KitHash {
		stale("Kit tham chiếu đã đổi sau khi bước này ghim. Bấm “Dùng bản mới” rồi render lại.")
	}
	if in.Latest.RenderQuality != "" && in.Latest.RenderQuality != in.Pinned.RenderSettings {
		stale(fmt.Sprintf("Cài đặt render đã đổi (%s → %s). Bấm “Dùng bản mới” rồi render lại.", in.Pinned.RenderSettings, in.Latest.RenderQuality))
	}
	if m, n := in.Latest.MotionSpec, in.Pinned.MotionSpec; m > n {
		out = append(out, AnimationCheck{Code: ANChain, Level: AnimationLevelError,
			Text: fmt.Sprintf("motion-spec.json đã có v%d, asset-production v%d chốt theo v%d. Duyệt lại bước 14 rồi chốt lại bước 15.", m, in.Pinned.AssetProduction, n)})
	}
	if in.Latest.OutputMode != VideoOutputLong {
		out = append(out, AnimationCheck{Code: ANAspect, Level: AnimationLevelError, Text: ErrAnimationOutputMode.Error()})
	}
	return out
}

// shotChecks runs every rule about one shot, in the contract's order.
func shotChecks(in AnimationBuildInput, sc shotScene) []AnimationCheck {
	id := sc.motion.ShotID
	out := []AnimationCheck{}
	add := func(code, level, actionID, text string) {
		out = append(out, AnimationCheck{Code: code, Level: level, ShotID: id, ActionID: actionID, Text: text})
	}
	if !sc.motion.IsStatic {
		for _, a := range sc.motion.Actions {
			if sc.row.Timeline.Params(a.ActionID) == nil {
				add(ANParams, AnimationLevelError, a.ActionID, fmt.Sprintf("%s · %s (%s) chưa có tham số. Bấm “Tạo timeline” hoặc “Sửa”.", id, a.ActionID, a.Type))
			}
		}
	}
	if sc.row.InputHash != "" && sc.row.InputHash != sc.inputHash {
		add(ANTimelineStale, AnimationLevelError, "", fmt.Sprintf("%s · timeline viết khi %s khác bây giờ. Tạo lại hoặc xác nhận vẫn hợp.",
			id, strings.Join(changedInputParts(sc.row.InputHash, sc.inputHash), ", ")))
	}
	// Out-of-frame and repeated-state findings follow the render and extra
	// placement items, so a shot's list reads in the contract's order.
	late := []AnimationCheck{}
	for _, f := range StagingFindings(sc.staging()) {
		c := animationStagingCheck(f, id, in.Pinned.Storyboard)
		if f.Rule == StagingOutOfFrame || f.Rule == StagingStateSame {
			late = append(late, c)
			continue
		}
		out = append(out, c)
	}
	out = append(out, renderChecks(in, sc)...)
	for _, e := range sc.row.Timeline.ExtraPlacements {
		if e.AttachTo != nil {
			add(ANExtraPlacement, AnimationLevelWarn, "", fmt.Sprintf("%s · %s không có trong khung storyboard; timeline gắn nó %s %s%s.",
				id, e.AssetID, attachSideWords[e.AttachTo.Side], e.AttachTo.AssetID, partSuffix(e.AttachTo.Part)))
			continue
		}
		add(ANExtraPlacement, AnimationLevelWarn, "", fmt.Sprintf("%s · %s không có trong khung storyboard; timeline đặt nó ở “%s”.", id, e.AssetID, e.Position))
	}
	return append(out, late...)
}

// staging is the shot as the builder stages it with the row's timeline and
// the asset-production states.
func (sc shotScene) staging() ShotStaging {
	return ShotStaging{Shot: sc.motion, Layout: sc.layout, Kinds: sc.kinds, Types: sc.types, Refs: sc.refs, States: sc.states, Parts: sc.parts,
		Params: sc.row.Timeline.Params, ExtraPlacements: sc.row.Timeline.ExtraPlacements}
}

// animationStagingCheck words a staging finding as a step 16 item: the
// AN-* code of its rule at the finding's level. storyboardVersion is the
// pinned storyboard the shot's references come from.
func animationStagingCheck(f StagingFinding, shotID string, storyboardVersion int) AnimationCheck {
	c := AnimationCheck{Level: f.Level, ShotID: shotID, ActionID: f.ActionID}
	x := f.Facts
	switch f.Rule {
	case StagingUnsupportedBackdrop:
		c.Code = ANUnsupported
		c.Text = fmt.Sprintf("%s · %s: bộ dựng chưa làm được hành động trên nền %s. Sửa action ở bước 13.", shotID, f.ActionID, x.AssetID)
	case StagingUnsupportedPartState:
		c.Code = ANUnsupported
		c.Text = fmt.Sprintf("%s · %s: bộ dựng chưa đổi trạng thái riêng một bộ phận (“%s”). Sửa action ở bước 13.", shotID, f.ActionID, x.Part)
	case StagingUnsupportedPersonPart:
		c.Code = ANUnsupported
		c.Text = fmt.Sprintf("%s · %s: bộ dựng chưa cử động riêng bộ phận cơ thể “%s” của hình người %s. Sửa action ở bước 13.", shotID, f.ActionID, x.Part, x.AssetID)
	case StagingPlacement:
		c.Code = ANPlacement
		c.Text = fmt.Sprintf("%s · %s dùng %s, khung storyboard không đặt tài sản này. Thêm vị trí cho nó trong timeline, hoặc đặt nó vào bố cục ở bước 11.", shotID, f.ActionID, x.AssetID)
	case StagingPositionTaken:
		c.Code = ANPositionTaken
		c.Text = fmt.Sprintf("%s · %s đặt ở “%s”, vị trí này đã có %s.", shotID, x.AssetID, x.Position, x.OtherAssetID)
	case StagingNotInShot:
		c.Code = ANPositionTaken
		c.Text = fmt.Sprintf("%s · %s không có trong shot ở storyboard v%d.", shotID, x.AssetID, storyboardVersion)
	case StagingAttachTarget:
		c.Code = ANAttach
		c.Text = fmt.Sprintf("%s · %s gắn vào %s, nhưng shot không đặt %s. Gắn vào tài sản có trong khung, hoặc đặt nó vào một vị trí. Sửa ở bước 13.", shotID, x.AssetID, x.TargetAssetID, x.TargetAssetID)
	case StagingAttachChain:
		c.Code = ANAttach
		c.Text = fmt.Sprintf("%s · %s gắn vào %s, mà %s cũng đang gắn vào tài sản khác. Gắn thẳng vào tài sản được đặt trong khung. Sửa ở bước 13.", shotID, x.AssetID, x.TargetAssetID, x.TargetAssetID)
	case StagingAttachPart:
		c.Code = ANAttach
		c.Text = fmt.Sprintf("%s · %s gắn vào bộ phận “%s” của %s, nhưng %s không có bộ phận này. Chọn một bộ phận của nó hoặc để trống để gắn vào cả tài sản. Sửa ở bước 13.", shotID, x.AssetID, x.Part, x.TargetAssetID, x.TargetAssetID)
	case StagingOverlap:
		c.Code = ANOverlap
		c.Text = fmt.Sprintf("%s · %s và %s cùng đổi %s của %s%s trong %s–%s s.", shotID, x.FirstActionID, f.ActionID, x.Property, x.AssetID, partSuffix(x.Part), viSeconds(x.From), viSeconds(x.To))
	case StagingOutOfFrame:
		c.Code = ANOutOfFrame
		c.Text = fmt.Sprintf("%s · %s: tâm %s kết thúc ngoài khung (%s, %s).", shotID, f.ActionID, x.AssetID, viNumber(x.X), viNumber(x.Y))
	case StagingStateSame:
		c.Code = ANStateSame
		c.Text = fmt.Sprintf("%s · %s đổi %s sang “%s”, nhưng nó đang ở trạng thái này.", shotID, f.ActionID, x.AssetID, x.State)
	default:
		panic(fmt.Sprintf("staging rule %q has no step 16 wording", f.Rule))
	}
	return c
}

// attachSideWords say where an attached asset sits against its target, as the
// Creator reads it.
var attachSideWords = map[string]string{
	"on": "lên", "above": "phía trên", "below": "phía dưới", "left": "bên trái", "right": "bên phải",
}

// partSuffix names a part after its asset (" / “arm”"), "" for the whole asset.
func partSuffix(part string) string {
	if part == "" {
		return ""
	}
	return fmt.Sprintf(" / “%s”", part)
}

// renderChecks: the shot has a ready render of what it is now, its latest
// render did not fail, and the file is as long as the motion-spec says.
func renderChecks(in AnimationBuildInput, sc shotScene) []AnimationCheck {
	id := sc.motion.ShotID
	out := []AnimationCheck{}
	add := func(code, text string) {
		out = append(out, AnimationCheck{Code: code, Level: AnimationLevelError, ShotID: id, Text: text})
	}
	current := sc.row.HasRender() && sc.row.RenderHash == sc.renderHash
	switch {
	case !sc.row.HasRender():
		add(ANNotRendered, fmt.Sprintf("%s chưa render.", id))
	case !current:
		add(ANNotRendered, fmt.Sprintf("%s · bản render v%d cũ hơn timeline hoặc cài đặt hiện tại. Bấm “Render lại”.", id, sc.row.ShotVersion))
	}
	if failed, why := latestBuildFailed(in, sc); failed {
		k := sc.row.ShotVersion
		if sc.build != nil {
			k = sc.build.ShotVersion
		}
		staging, other := failedRenderStaging(sc, why)
		out = append(out, AnimationStagingBuildChecks(id, staging, sc.row.Timeline.ExtraPlacements)...)
		if other || len(staging) == 0 {
			add(ANRenderFailed, fmt.Sprintf("%s · render v%d lỗi: %s.", id, k, strings.TrimSuffix(why, ".")))
		}
	}
	if current && in.RenderSettings.FPS > 0 {
		frame := 1 / float64(in.RenderSettings.FPS)
		// A hair of slack absorbs float rounding at exactly one frame.
		if math.Abs(sc.row.RenderedDurationSeconds-sc.motion.DurationSeconds) > frame+1e-9 {
			add(ANRenderDuration, fmt.Sprintf("%s · mp4 dài %s s, motion-spec %s s, lệch hơn một khung hình.", id,
				viNumber(sc.row.RenderedDurationSeconds), viNumber(sc.motion.DurationSeconds)))
		}
	}
	return out
}

// failedRenderStaging is the staging build issues a failed render reports
// (ParseRenderRejection) while the shot still has the render's inputs, so
// rendering it again would fail the same way; other reports whether the
// failure holds anything else. Once the inputs or the timeline changed, the
// failure is only an AN-RENDER-FAILED.
func failedRenderStaging(sc shotScene, why string) ([]ShotTimelineIssue, bool) {
	if sc.build == nil || sc.build.RenderHash != sc.renderHash || sc.build.Status != BuildFailed {
		return nil, true
	}
	return ParseRenderRejection(why)
}

// AnimationStagingBuildChecks are the step 16 errors of the staging build
// issues rendering found drawing shot shotID (AN-PLACEMENT-OVERLAP,
// AN-ATTACH-PART, fixed at step 13); extras are the shot's extra
// placements. Other issues are left out.
func AnimationStagingBuildChecks(shotID string, issues []ShotTimelineIssue, extras []ExtraPlacement) []AnimationCheck {
	out := []AnimationCheck{}
	for _, issue := range issues {
		code := ANPlacementOverlap
		switch issue.Code {
		case BuildIssuePlacementOverlap:
		case BuildIssueAttachPartMissing:
			code = ANAttachPart
		default:
			continue
		}
		out = append(out, AnimationCheck{Code: code, Level: AnimationLevelError, ShotID: shotID,
			Text: StagingIssueWords(shotID, issue, extras) + " Sửa ở bước 13."})
	}
	return out
}

// latestBuildFailed reports whether the shot's latest render failed or waited
// past the timeout, and why.
func latestBuildFailed(in AnimationBuildInput, sc shotScene) (bool, string) {
	if sc.build != nil && sc.build.TimedOut(in.Now, in.BuildTimeout) {
		return true, fmt.Sprintf("đang dựng quá %d phút mà rendering không báo kết quả", int(in.BuildTimeout.Minutes()))
	}
	if sc.row.RenderStatus == BuildFailed {
		return true, sc.row.RenderError
	}
	return false, ""
}

// shotRendering reports whether the shot's latest render is still running.
func shotRendering(in AnimationBuildInput, sc shotScene) bool {
	return sc.build != nil && sc.build.Unfinished() && !sc.build.TimedOut(in.Now, in.BuildTimeout)
}

// shotStatus applies the status rule in order: rendering, needs_fix,
// ready_for_review, timeline_ready, not_started.
func shotStatus(in AnimationBuildInput, sc shotScene, checks []AnimationCheck) string {
	if shotRendering(in, sc) {
		return ShotRendering
	}
	if failed, _ := latestBuildFailed(in, sc); failed {
		return ShotNeedsFix
	}
	for _, c := range checks {
		if c.Level == AnimationLevelError && !contains(notYetDoneCodes, c.Code) {
			return ShotNeedsFix
		}
	}
	if sc.row.HasRender() && sc.row.RenderHash == sc.renderHash {
		return ShotReadyForReview
	}
	for _, a := range sc.motion.Actions {
		if !sc.motion.IsStatic && sc.row.Timeline.Params(a.ActionID) == nil {
			return ShotNotStarted
		}
	}
	return ShotTimelineReady
}

// documentShot is one shot of the document.
func documentShot(in AnimationBuildInput, sc shotScene, checks []AnimationCheck) AnimationShot {
	tl := sc.row.Timeline.Normalized()
	s := AnimationShot{ShotID: sc.motion.ShotID, Status: shotStatus(in, sc, checks), ReviewNote: sc.row.ReviewNote,
		IsStatic: sc.motion.IsStatic, DurationSeconds: sc.motion.DurationSeconds, UsedAssets: []UsedAsset{},
		Timeline: DocumentTimeline{ExtraPlacements: tl.ExtraPlacements, Tracks: []DocumentTrack{}}}
	for _, a := range sc.motion.Actions {
		s.Timeline.Tracks = append(s.Timeline.Tracks, DocumentTrack{ActionID: a.ActionID, TargetAssetID: a.TargetAssetID, Part: a.Part,
			Type: a.Type, StartTimeSeconds: a.StartTimeSeconds, EndTimeSeconds: a.EndTimeSeconds, Easing: a.Easing, ToState: a.ToState,
			Params: tl.Params(a.ActionID)})
	}
	if failed, why := latestBuildFailed(in, sc); failed {
		s.Error = why
	}
	if sc.row.HasRender() {
		s.RenderPath, s.PreviewPath, s.SourceProject = sc.row.RenderPath, sc.row.PreviewPath, sc.row.SourceProject
		s.Version, s.RenderedDurationSeconds = sc.row.ShotVersion, sc.row.RenderedDurationSeconds
		s.UsedAssets = append(s.UsedAssets, sc.row.UsedAssets...)
	}
	s.AssetIDs = shotImports(sc, s.UsedAssets)
	return s
}

// shotImports is the assets the builder imports for the shot in placing
// order: those of the render once there is one, else the backdrop, the frame's
// placements, the extra placements and the actions' targets.
func shotImports(sc shotScene, used []UsedAsset) []string {
	out := []string{}
	if len(used) > 0 {
		for _, u := range used {
			out = append(out, u.AssetID)
		}
		return out
	}
	seen := map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	add(sc.layout.BackgroundAssetID)
	for _, p := range sc.layout.Placements {
		add(p.AssetID)
	}
	for _, e := range sc.row.Timeline.ExtraPlacements {
		add(e.AssetID)
	}
	for _, a := range sc.motion.Actions {
		add(a.TargetAssetID)
	}
	return out
}

// AnimationErrorCount counts the errors among checks.
func AnimationErrorCount(checks []AnimationCheck) int {
	n := 0
	for _, c := range checks {
		if c.Level == AnimationLevelError {
			n++
		}
	}
	return n
}

// AnimationWarningCount counts the warnings among checks.
func AnimationWarningCount(checks []AnimationCheck) int {
	return len(checks) - AnimationErrorCount(checks)
}

// ShotChecks is the items of one shot.
func ShotChecks(checks []AnimationCheck, shotID string) []AnimationCheck {
	out := []AnimationCheck{}
	for _, c := range checks {
		if c.ShotID == shotID {
			out = append(out, c)
		}
	}
	return out
}

// LockAnimationProduction turns a built draft into the locked document: status
// locked, the lock time and the remaining warnings as review comments.
func LockAnimationProduction(doc AnimationProduction, checks []AnimationCheck, lockedAt time.Time) AnimationProduction {
	out := doc
	out.Status = AnimationLocked
	t := lockedAt
	out.LockedAt = &t
	comments := []AnimationComment{}
	for _, c := range checks {
		if c.Level == AnimationLevelWarn {
			comments = append(comments, AnimationComment{Code: c.Code, ShotID: c.ShotID, Text: c.Text})
		}
	}
	out.Review = AnimationReview{Reviewer: AnimationReviewer, ApprovedAt: &t, Comments: comments}
	return out
}

// SameAnimationProduction reports whether a draft equals a locked version on
// what the lock compares: the pinned inputs, and each shot's render version
// and review note.
func SameAnimationProduction(draft, locked AnimationProduction) bool {
	if draft.SourceVersions != locked.SourceVersions || len(draft.Shots) != len(locked.Shots) {
		return false
	}
	for i, s := range draft.Shots {
		o := locked.Shots[i]
		if s.ShotID != o.ShotID || s.Version != o.Version || s.ReviewNote != o.ReviewNote {
			return false
		}
	}
	return true
}

// AnimationLockState is what decides whether the draft can be locked.
// RunBlocker is why the step cannot run ("" when it can); AIRunning counts the
// shots an AI turn is writing now; Previous is the latest locked version, nil
// when none.
type AnimationLockState struct {
	Draft      *AnimationProduction
	RunBlocker string
	Checks     []AnimationCheck
	AIRunning  int
	Previous   *AnimationProduction
}

// AnimationLockBlockers lists every reason the draft cannot be locked; empty
// means it can. The second value is true when the only reason is that nothing
// changed since the previous lock.
func AnimationLockBlockers(s AnimationLockState) ([]string, bool) {
	out := []string{}
	if s.Draft == nil {
		return append(out, "Chưa có bản nháp animation-production."), false
	}
	if s.RunBlocker != "" {
		out = append(out, s.RunBlocker)
	}
	if n := AnimationErrorCount(s.Checks); n > 0 {
		out = append(out, fmt.Sprintf("Còn %s lỗi máy kiểm.", viCount(n)))
	}
	rendering := 0
	for _, sh := range s.Draft.Shots {
		if sh.Status == ShotRendering {
			rendering++
		}
	}
	if rendering > 0 {
		out = append(out, fmt.Sprintf("Còn %s shot đang render.", viCount(rendering)))
	}
	if s.AIRunning > 0 {
		out = append(out, fmt.Sprintf("Còn %s shot đang chạy lượt AI.", viCount(s.AIRunning)))
	}
	if s.Previous != nil && SameAnimationProduction(*s.Draft, *s.Previous) {
		out = append(out, fmt.Sprintf("Không có thay đổi so với v%d.", s.Previous.Version))
		return out, len(out) == 1
	}
	return out, false
}

// viNumber writes a number with a decimal comma and at most two decimals (5,02; 640).
func viNumber(v float64) string {
	return strings.Replace(strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64), ".", ",", 1)
}

// --- errors -----------------------------------------------------------------------------

// Errors of step 16 "Sản xuất animation".
var (
	// ErrAnimationInputsMissing is matched by every AnimationInputsMissingError.
	ErrAnimationInputsMissing = errors.New("thiếu input của animation-production")
	// ErrAnimationChainOutdated: the motion-spec has a locked version newer than the one asset-production pins.
	ErrAnimationChainOutdated = errors.New("Chưa chạy được: motion-spec.json có bản chốt mới hơn bản asset-production ghim. Duyệt lại bước 14 rồi chốt lại bước 15.")
	// ErrAnimationOutputMode: the project produces a vertical video.
	ErrAnimationOutputMode = errors.New("Dự án xuất video dọc; bước 16 hiện chỉ dựng được khung ngang 16:9 của storyboard.")
	// ErrRenderSettingsUnknown: the orchestrator gave a render quality step 16 has no settings for.
	ErrRenderSettingsUnknown = errors.New("orchestrator trả cài đặt render lạ")
	// ErrAnimationLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrAnimationLocked = errors.New("animation-production đang ở bản chốt; mở khoá để sửa")
	// ErrAnimationNoDraft: the step has no draft yet.
	ErrAnimationNoDraft = errors.New("animation-production chưa có bản nháp")
	// ErrAnimationDraftExists: an unlock was asked while a draft already exists.
	ErrAnimationDraftExists = errors.New("đã có bản nháp animation-production")
	// ErrAnimationNotLocked: an unlock was asked before any version was locked.
	ErrAnimationNotLocked = errors.New("animation-production chưa có bản chốt")
	// ErrAnimationDraftChanged: the draft or the shot row was written by another request since it was read.
	ErrAnimationDraftChanged = errors.New("dòng shot vừa được ghi ở request khác; tải lại rồi làm lại")
	// ErrAnimationChecksFailed: the lock was refused while blockers remain.
	ErrAnimationChecksFailed = errors.New("chưa chốt được animation-production")
	// ErrTimelineIncomplete: an action of the shot has no parameters yet.
	ErrTimelineIncomplete = errors.New("timeline còn action chưa có tham số")
	// ErrAnimationBuildRunning: a render of the shot (or of the draft) has no outcome yet.
	ErrAnimationBuildRunning = errors.New("shot đang có bản render chưa xong")
	// ErrAnimationInputsOutdated: the draft pins older inputs than the latest; refresh it first.
	ErrAnimationInputsOutdated = errors.New("bản nháp đang ghim input cũ; cập nhật input rồi chạy lại")
	// ErrAnimationShotChangedSincePreview: the shot row was written after the AI's preview.
	ErrAnimationShotChangedSincePreview = errors.New("shot đã đổi sau khi xem trước; chạy lại lượt AI của shot")
	// ErrAnimationShotHasNoErrors: every action of the shot has its parameters
	// and no check error but "not rendered" is left, so an AI turn has nothing to write.
	ErrAnimationShotHasNoErrors = errors.New("shot đã đủ tham số và không có lỗi; không cần lượt AI. Bấm “Render” để dựng shot")
	// ErrUnknownAnimationShot: the shot is not in the pinned motion-spec.
	ErrUnknownAnimationShot = errors.New("không có shot này trong motion-spec")
	// ErrUnknownAnimationBuild: the video has no shot render with this number.
	ErrUnknownAnimationBuild = errors.New("không có bản render shot này")
	// ErrAnimationBuildFinished: the shot render already has its outcome.
	ErrAnimationBuildFinished = errors.New("bản render shot đã có kết quả")
)

// AnimationInputsMissingError says which inputs of step 16 are missing. It
// matches ErrAnimationInputsMissing under errors.Is.
type AnimationInputsMissingError struct {
	// Missing lists the inputs in screen order.
	Missing []AnimationInputName
}

func (e *AnimationInputsMissingError) Error() string {
	parts := make([]string, 0, len(e.Missing))
	for _, in := range e.Missing {
		if in == ANInputKit {
			parts = append(parts, fmt.Sprintf("%s chưa có ở bước %d", AnimationInputFiles[in], AnimationInputSteps[in]))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s chưa chốt ở bước %d", AnimationInputFiles[in], AnimationInputSteps[in]))
	}
	return "Chưa chạy được: " + strings.Join(parts, "; ") + "."
}

// Is makes errors.Is(err, ErrAnimationInputsMissing) hold.
func (e *AnimationInputsMissingError) Is(target error) bool {
	return target == ErrAnimationInputsMissing
}

// AnimationLockError lists the reasons a lock was refused. It matches
// ErrAnimationChecksFailed under errors.Is.
type AnimationLockError struct {
	Blockers []string
}

func (e *AnimationLockError) Error() string {
	return ErrAnimationChecksFailed.Error() + ": " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrAnimationChecksFailed) hold.
func (e *AnimationLockError) Is(target error) bool { return target == ErrAnimationChecksFailed }
