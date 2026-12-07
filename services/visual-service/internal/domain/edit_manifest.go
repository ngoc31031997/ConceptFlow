package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
)

// Fixed values of the edit-manifest.json document (step 18 "Dựng & compositing").
const (
	EditSchemaVersion = "1.0"
	EditInProgress    = "in_progress"
	EditLocked        = "locked"
	// EditApprover is who approves the picture lock.
	EditApprover = "creator"
	// EditDir is the folder under /shared/{project_id}/ that holds every
	// picture lock build.
	EditDir = "edit"
	// EditBuildTimeout is how long a picture lock build may wait for its
	// outcome before the screen shows it failed, unless the service is
	// configured otherwise.
	EditBuildTimeout = 30 * time.Minute
	// EditNarrationSource names the narration: the per-line voice of the
	// locked script that the animatic also plays. See ADR-0065.
	EditNarrationSource = "script_voice_lines"
)

// Row statuses of edit_manifest_versions.
const (
	EditRowDraft  = "draft"
	EditRowLocked = "locked"
)

// BuildCancelled is the status of a build the Creator dropped; its outcome is
// refused when it arrives.
const BuildCancelled = "cancelled"

// Who chose a clip's transition: copied from the motion-spec, or set at step 18.
const (
	TransitionSourceMotionSpec = "motion_spec"
	TransitionSourceCreator    = "creator"
)

// EditInputName names one input box of step 18.
type EditInputName string

// The inputs of step 18 in screen order. Only the shot-review is chosen; the
// others are read at the versions its chain pins.
const (
	EDInputShotReview          EditInputName = "shot_review"
	EDInputAnimationProduction EditInputName = "animation_production"
	EDInputMotionSpec          EditInputName = "motion_spec"
	EDInputScript              EditInputName = "script"
)

// EditInputs are the input boxes of the screen, in order.
var EditInputs = []EditInputName{EDInputShotReview, EDInputAnimationProduction, EDInputMotionSpec, EDInputScript}

// EditInputSteps is the step of the flow that makes each input.
var EditInputSteps = map[EditInputName]int{EDInputShotReview: 17, EDInputAnimationProduction: 16, EDInputMotionSpec: 13, EDInputScript: 7}

// EditInputFiles names each input as the Creator knows it.
var EditInputFiles = map[EditInputName]string{
	EDInputShotReview: "shot-review.json", EDInputAnimationProduction: "animation-production.json",
	EDInputMotionSpec: "motion-spec.json", EDInputScript: "script-final.json",
}

// EditSourceVersions are the inputs a draft pins (input_refs) and a locked
// document records (source_versions). Only ShotReview is chosen; the others
// are copied from the chain it pins. RenderSettings is the quality of the
// pinned animation-production.
type EditSourceVersions struct {
	ShotReview          int    `json:"shot_review"`
	AnimationProduction int    `json:"animation_production"`
	MotionSpec          int    `json:"motion_spec"`
	Script              int    `json:"script"`
	RenderSettings      string `json:"render_settings"`
}

// EditTransition is how a clip passes into the next one.
type EditTransition struct {
	Type            string  `json:"type"`
	DurationSeconds float64 `json:"duration_seconds"`
	TargetShotID    string  `json:"target_shot_id"`
	Source          string  `json:"source"`
}

// EditClip is one clip of the timeline: one shot of the pinned
// animation-production in motion-spec order.
type EditClip struct {
	Position         int             `json:"position"`
	ShotID           string          `json:"shot_id"`
	RenderPath       string          `json:"render_path"`
	RenderVersion    int             `json:"render_version"`
	Approved         bool            `json:"approved"`
	DurationSeconds  float64         `json:"duration_seconds"`
	SourceInSeconds  float64         `json:"source_in_seconds"`
	SourceOutSeconds float64         `json:"source_out_seconds"`
	RecordInSeconds  float64         `json:"record_in_seconds"`
	RecordOutSeconds float64         `json:"record_out_seconds"`
	TransitionOut    *EditTransition `json:"transition_out"`
}

// EditTimeline is the shot order and the transitions.
type EditTimeline struct {
	TotalSeconds float64    `json:"total_seconds"`
	Clips        []EditClip `json:"clips"`
}

// EditApproval records that the Creator watched build BuildNo and approved it.
type EditApproval struct {
	ApprovedBy string    `json:"approved_by"`
	ApprovedAt time.Time `json:"approved_at"`
	BuildNo    int       `json:"build_no"`
	Note       string    `json:"note"`
}

// EditNarrationLine is one line's voice file placed on the timeline. AudioPath
// is relative to the project's shared folder.
type EditNarrationLine struct {
	LineID          string  `json:"line_id"`
	ShotID          string  `json:"shot_id"`
	AudioPath       string  `json:"audio_path"`
	StartSeconds    float64 `json:"start_seconds"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// EndSeconds is when the line has been read.
func (l EditNarrationLine) EndSeconds() float64 { return l.StartSeconds + l.DurationSeconds }

// EditNarration is the official narration: the per-line voice of the script
// version the pinned motion-spec pins (ADR-0065).
type EditNarration struct {
	Source        string              `json:"source"`
	VoiceID       string              `json:"voice_id"`
	ScriptVersion int                 `json:"script_version"`
	VoiceoverPath string              `json:"voiceover_path"`
	Lines         []EditNarrationLine `json:"lines"`
}

// EditBuildInfo is the build picture_lock_path points to.
type EditBuildInfo struct {
	BuildNo         int       `json:"build_no"`
	BuiltAt         time.Time `json:"built_at"`
	DurationSeconds float64   `json:"duration_seconds"`
	TimelineHash    string    `json:"timeline_hash"`
	NarrationHash   string    `json:"narration_hash"`
	VoiceoverPath   string    `json:"voiceover_path"`
	Note            string    `json:"note"`
}

// EditManifest is the edit-manifest.json document.
type EditManifest struct {
	SchemaVersion   string             `json:"schema_version"`
	ProjectID       string             `json:"project_id"`
	DocumentID      string             `json:"document_id"`
	Status          string             `json:"status"`
	PictureLockPath string             `json:"picture_lock_path"`
	EditProjectPath string             `json:"edit_project_path"`
	Timeline        EditTimeline       `json:"timeline"`
	Approval        *EditApproval      `json:"approval"`
	Narration       EditNarration      `json:"narration"`
	Build           *EditBuildInfo     `json:"build"`
	Version         int                `json:"version"`
	LockedAt        *time.Time         `json:"locked_at"`
	SourceVersions  EditSourceVersions `json:"source_versions"`
	RenderSettings  RenderSettings     `json:"render_settings"`
}

// EditDocumentID is the document id of a version.
func EditDocumentID(version int) string { return fmt.Sprintf("edit-manifest-v%d", version) }

// EditDraft is the doc column of a draft row: the approval only. The clips
// are rows of edit_timeline; the rest is computed when the draft is read.
type EditDraft struct {
	Approval *EditApproval `json:"approval"`
}

// --- timeline rows --------------------------------------------------------------------------

// EditTimelineRow is one row of edit_timeline: one clip of one version.
// TransitionType "" means no transition (the last clip). BuiltBuildNo and
// BuiltClipHash are the clip in the latest ready build of the version that
// wrote them; Revision grows only when the Creator writes the row.
type EditTimelineRow struct {
	ShotID            string
	Position          int
	RenderPath        string
	RenderVersion     int
	DurationSeconds   float64
	SourceInSeconds   float64
	SourceOutSeconds  float64
	RecordInSeconds   float64
	RecordOutSeconds  float64
	TransitionType    string
	TransitionSeconds float64
	TransitionSource  string
	ClipHash          string
	BuiltBuildNo      *int
	BuiltClipHash     string
	Revision          int
}

// editClipKey is what a clip hash covers.
type editClipKey struct {
	ShotID            string  `json:"shot_id"`
	RenderPath        string  `json:"render_path"`
	SourceInSeconds   float64 `json:"source_in_seconds"`
	SourceOutSeconds  float64 `json:"source_out_seconds"`
	RecordInSeconds   float64 `json:"record_in_seconds"`
	TransitionType    string  `json:"transition_type"`
	TransitionSeconds float64 `json:"transition_seconds"`
}

func hashJSON(v any) string {
	raw, _ := json.Marshal(v)
	return hashText(string(raw))
}

// EditClipHash is the hash of what a clip puts on screen: its shot, render,
// in/out points, place on the timeline and transition out.
func EditClipHash(r EditTimelineRow) string {
	return hashJSON(editClipKey{ShotID: r.ShotID, RenderPath: r.RenderPath, SourceInSeconds: r.SourceInSeconds, SourceOutSeconds: r.SourceOutSeconds,
		RecordInSeconds: r.RecordInSeconds, TransitionType: r.TransitionType, TransitionSeconds: r.TransitionSeconds})
}

// EditTimelineHash is the hash of the clip hashes in order and the render settings.
func EditTimelineHash(rows []EditTimelineRow, rs RenderSettings) string {
	hashes := make([]string, 0, len(rows))
	for _, r := range rows {
		hashes = append(hashes, EditClipHash(r))
	}
	return hashJSON(struct {
		Clips          []string       `json:"clips"`
		RenderSettings RenderSettings `json:"render_settings"`
	}{hashes, rs})
}

// EditNarrationHash is the hash of the voice and every placed line (id, file,
// start) in order; it changes when a line is read again or the voice changes.
func EditNarrationHash(voiceID string, lines []EditNarrationLine) string {
	type key struct {
		LineID       string  `json:"line_id"`
		AudioPath    string  `json:"audio_path"`
		StartSeconds float64 `json:"start_seconds"`
	}
	keys := make([]key, 0, len(lines))
	for _, l := range lines {
		keys = append(keys, key{l.LineID, l.AudioPath, l.StartSeconds})
	}
	return hashJSON(struct {
		VoiceID string `json:"voice_id"`
		Lines   []key  `json:"lines"`
	}{voiceID, keys})
}

// EditTotalSeconds is the length of the timeline: the end of its last clip.
func EditTotalSeconds(rows []EditTimelineRow) float64 {
	if len(rows) == 0 {
		return 0
	}
	return rows[len(rows)-1].RecordOutSeconds
}

// EditRow returns the index of the shot's row, -1 when there is none.
func EditRow(rows []EditTimelineRow, shotID string) int {
	for i, r := range rows {
		if r.ShotID == shotID {
			return i
		}
	}
	return -1
}

// motionShotByID indexes the motion-spec's shots.
func motionShotByID(m MotionSpec) map[string]MotionShot {
	out := make(map[string]MotionShot, len(m.Shots))
	for _, s := range m.Shots {
		out[s.ShotID] = s
	}
	return out
}

// ErrEditChainBroken: the pinned animation-production has a shot the
// motion-spec it pins does not have, which a locked step 16 never allows.
var ErrEditChainBroken = errors.New("animation-production có shot không có trong motion-spec nó ghim")

// BuildEditTimeline lays the pinned animation-production's shots end to end in
// motion-spec order, each at its motion-spec length with no trim. Every
// transition comes from the motion-spec, except that a Creator's transition
// of a prior row is kept when keepCreator is set and the two clips it joins
// are still next to each other. A prior row of the same shot keeps its build
// state, and its revision grows when its clip changed.
func BuildEditTimeline(anim AnimationProduction, motion MotionSpec, prior []EditTimelineRow, keepCreator bool) ([]EditTimelineRow, error) {
	order := map[string]int{}
	for i, s := range motion.Shots {
		order[s.ShotID] = i
	}
	shots := append([]AnimationShot{}, anim.Shots...)
	for _, s := range shots {
		if _, ok := order[s.ShotID]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrEditChainBroken, s.ShotID)
		}
	}
	for i := 1; i < len(shots); i++ {
		for j := i; j > 0 && order[shots[j].ShotID] < order[shots[j-1].ShotID]; j-- {
			shots[j], shots[j-1] = shots[j-1], shots[j]
		}
	}
	priorByShot := map[string]EditTimelineRow{}
	priorNext := map[string]string{}
	for i, r := range prior {
		priorByShot[r.ShotID] = r
		if i+1 < len(prior) {
			priorNext[r.ShotID] = prior[i+1].ShotID
		}
	}
	byID := motionShotByID(motion)
	rows := make([]EditTimelineRow, 0, len(shots))
	start := 0.0
	for i, s := range shots {
		d := byID[s.ShotID].DurationSeconds
		r := EditTimelineRow{ShotID: s.ShotID, Position: i + 1, RenderPath: s.RenderPath, RenderVersion: s.Version, DurationSeconds: d,
			SourceInSeconds: 0, SourceOutSeconds: d, RecordInSeconds: round3(start), RecordOutSeconds: round3(start + d),
			TransitionSource: TransitionSourceMotionSpec}
		start += d
		last := i == len(shots)-1
		if !last {
			if t := byID[s.ShotID].TransitionOut; t != nil {
				r.TransitionType, r.TransitionSeconds = t.Type, t.DurationSeconds
			}
		}
		old, had := priorByShot[s.ShotID]
		if had && keepCreator && !last && old.TransitionSource == TransitionSourceCreator && priorNext[s.ShotID] == shots[i+1].ShotID {
			r.TransitionType, r.TransitionSeconds, r.TransitionSource = old.TransitionType, old.TransitionSeconds, TransitionSourceCreator
		}
		r.ClipHash = EditClipHash(r)
		if had {
			r.BuiltBuildNo, r.BuiltClipHash, r.Revision = old.BuiltBuildNo, old.BuiltClipHash, old.Revision
			if old.ClipHash != r.ClipHash || old.TransitionSource != r.TransitionSource || old.Position != r.Position ||
				old.RenderVersion != r.RenderVersion || old.DurationSeconds != r.DurationSeconds {
				r.Revision++
			}
		}
		rows = append(rows, r)
	}
	return rows, nil
}

// EditTransitionTypes are the transitions a clip may have.
var EditTransitionTypes = MotionTransitionTypes

// SetEditTransition gives the clip of shotID the Creator's transition. A
// type outside the list, a cut with a length, a fade or dissolve with none,
// or the last clip is ErrInvalidEdit; an unknown shot ErrUnknownEditClip. A
// transition longer than a clip it joins is kept; the checks report it.
func SetEditTransition(rows []EditTimelineRow, shotID, kind string, seconds float64) (EditTimelineRow, error) {
	i := EditRow(rows, shotID)
	if i < 0 {
		return EditTimelineRow{}, ErrUnknownEditClip
	}
	switch {
	case i == len(rows)-1:
		return EditTimelineRow{}, shapeError("%s là clip cuối, không có chuyển cảnh", shotID)
	case !oneOf(kind, EditTransitionTypes):
		return EditTimelineRow{}, shapeError("type %q không thuộc %s", kind, strings.Join(EditTransitionTypes, ", "))
	case math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0:
		return EditTimelineRow{}, shapeError("duration_seconds phải là số không âm")
	case kind == MotionTransitionCut && seconds != 0:
		return EditTimelineRow{}, shapeError("cut không có thời lượng")
	case kind != MotionTransitionCut && seconds <= 0:
		return EditTimelineRow{}, shapeError("%s cần thời lượng lớn hơn 0 s", kind)
	}
	r := rows[i]
	r.TransitionType, r.TransitionSeconds, r.TransitionSource = kind, round3(seconds), TransitionSourceCreator
	r.ClipHash = EditClipHash(r)
	return r, nil
}

// ResetEditTransition gives the clip of shotID back the transition of the
// pinned motion-spec. An unknown shot is ErrUnknownEditClip.
func ResetEditTransition(rows []EditTimelineRow, shotID string, motion MotionSpec) (EditTimelineRow, error) {
	i := EditRow(rows, shotID)
	if i < 0 {
		return EditTimelineRow{}, ErrUnknownEditClip
	}
	r := rows[i]
	r.TransitionType, r.TransitionSeconds, r.TransitionSource = "", 0, TransitionSourceMotionSpec
	if i < len(rows)-1 {
		if t := motionShotByID(motion)[shotID].TransitionOut; t != nil {
			r.TransitionType, r.TransitionSeconds = t.Type, t.DurationSeconds
		}
	}
	r.ClipHash = EditClipHash(r)
	return r, nil
}

// rowTransition is the row's transition as the document writes it; nil with none.
func rowTransition(rows []EditTimelineRow, i int) *EditTransition {
	r := rows[i]
	if r.TransitionType == "" {
		return nil
	}
	t := &EditTransition{Type: r.TransitionType, DurationSeconds: r.TransitionSeconds, Source: r.TransitionSource}
	if i+1 < len(rows) {
		t.TargetShotID = rows[i+1].ShotID
	}
	return t
}

// EditClips is the rows as the document's clips; approved names the shots the
// pinned shot-review approved.
func EditClips(rows []EditTimelineRow, approved map[string]bool) []EditClip {
	out := make([]EditClip, 0, len(rows))
	for i, r := range rows {
		out = append(out, EditClip{Position: r.Position, ShotID: r.ShotID, RenderPath: r.RenderPath, RenderVersion: r.RenderVersion,
			Approved: approved[r.ShotID], DurationSeconds: r.DurationSeconds, SourceInSeconds: r.SourceInSeconds, SourceOutSeconds: r.SourceOutSeconds,
			RecordInSeconds: r.RecordInSeconds, RecordOutSeconds: r.RecordOutSeconds, TransitionOut: rowTransition(rows, i)})
	}
	return out
}

// --- narration ------------------------------------------------------------------------------

// EditLineIDs lists the lines the timeline's clips read, in clip order, each once.
func EditLineIDs(rows []EditTimelineRow, motion MotionSpec) []string {
	byID := motionShotByID(motion)
	seen := map[string]bool{}
	out := []string{}
	for _, r := range rows {
		for _, id := range byID[r.ShotID].ScriptRefs {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// PlaceEditNarration places every line the clips read with the same rule as
// the animatic (PlaceNarration), each clip starting at its record-in point.
// It returns no line unless every line of the clips has a ready voice.
func PlaceEditNarration(projectID string, rows []EditTimelineRow, motion MotionSpec, voice VoiceReport) []EditNarrationLine {
	ids := EditLineIDs(rows, motion)
	ready := map[string]bool{}
	for _, l := range voice.Lines {
		if l.State == VoiceReady {
			ready[l.LineID] = true
		}
	}
	for _, id := range ids {
		if !ready[id] {
			return []EditNarrationLine{}
		}
	}
	byID := motionShotByID(motion)
	shots := make([]NarrationShot, 0, len(rows))
	for _, r := range rows {
		m := byID[r.ShotID]
		shots = append(shots, NarrationShot{ShotID: r.ShotID, StartSeconds: r.RecordInSeconds, ScriptRefs: m.ScriptRefs, NarrationSync: m.NarrationSync})
	}
	placed := PlaceNarration(shots, voice)
	out := make([]EditNarrationLine, 0, len(placed))
	for _, p := range placed {
		out = append(out, EditNarrationLine{LineID: p.LineID, ShotID: p.ShotID, AudioPath: ProjectRelativePath(projectID, SharedPath(projectID, p.AudioPath)),
			StartSeconds: p.StartSeconds, DurationSeconds: p.DurationSeconds})
	}
	return out
}

// --- builds ---------------------------------------------------------------------------------

// EditBuildDir is the folder of build b of version n, relative to the
// project's shared folder.
func EditBuildDir(version, buildNo int) string {
	return fmt.Sprintf("%s/v%d/b%d", EditDir, version, buildNo)
}

// EditPictureLockName is the picture lock file of version n's builds.
func EditPictureLockName(version int) string { return fmt.Sprintf("picture-lock-v%d.mp4", version) }

// EditVoiceoverName is the narration stem of version n's builds.
func EditVoiceoverName(version int) string { return fmt.Sprintf("voiceover-v%d.wav", version) }

// PictureLockOutput is where video-assembly writes a build and at what size and rate.
type PictureLockOutput struct {
	Dir       string `json:"dir"`
	VideoName string `json:"video_name"`
	VoiceName string `json:"voice_name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	FPS       int    `json:"fps"`
}

// PictureLockTransition is how a clip passes into the next.
type PictureLockTransition struct {
	Type            string  `json:"type"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// PictureLockClip cuts [SourceIn; SourceOut) of a shot's mp4 and puts it at RecordIn.
type PictureLockClip struct {
	ShotID           string                 `json:"shot_id"`
	VideoPath        string                 `json:"video_path"`
	SourceInSeconds  float64                `json:"source_in_seconds"`
	SourceOutSeconds float64                `json:"source_out_seconds"`
	RecordInSeconds  float64                `json:"record_in_seconds"`
	TransitionOut    *PictureLockTransition `json:"transition_out"`
}

// PictureLockLine starts a line's voice file StartSeconds into the picture lock.
type PictureLockLine struct {
	LineID       string  `json:"line_id"`
	AudioPath    string  `json:"audio_path"`
	StartSeconds float64 `json:"start_seconds"`
}

// PictureLockNarration is the voice track of the build.
type PictureLockNarration struct {
	Lines []PictureLockLine `json:"lines"`
}

// PictureLockPlan is what video-assembly builds, exactly (the payload of
// assemble_picture_lock without event_type and build_no). Paths are absolute.
// See ADR-0065.
type PictureLockPlan struct {
	Output    PictureLockOutput    `json:"output"`
	Clips     []PictureLockClip    `json:"clips"`
	Narration PictureLockNarration `json:"narration"`
}

// BuildPictureLockPlan is the plan of build buildNo of version n from the
// timeline rows, the render settings and the placed narration.
func BuildPictureLockPlan(projectID string, version, buildNo int, rows []EditTimelineRow, rs RenderSettings, lines []EditNarrationLine) PictureLockPlan {
	p := PictureLockPlan{
		Output: PictureLockOutput{Dir: SharedPath(projectID, EditBuildDir(version, buildNo)), VideoName: EditPictureLockName(version),
			VoiceName: EditVoiceoverName(version), Width: rs.Width, Height: rs.Height, FPS: rs.FPS},
		Clips: make([]PictureLockClip, 0, len(rows)), Narration: PictureLockNarration{Lines: make([]PictureLockLine, 0, len(lines))},
	}
	for _, r := range rows {
		c := PictureLockClip{ShotID: r.ShotID, VideoPath: SharedPath(projectID, r.RenderPath), SourceInSeconds: r.SourceInSeconds,
			SourceOutSeconds: r.SourceOutSeconds, RecordInSeconds: r.RecordInSeconds}
		if r.TransitionType != "" {
			c.TransitionOut = &PictureLockTransition{Type: r.TransitionType, DurationSeconds: r.TransitionSeconds}
		}
		p.Clips = append(p.Clips, c)
	}
	for _, l := range lines {
		p.Narration.Lines = append(p.Narration.Lines, PictureLockLine{LineID: l.LineID, AudioPath: SharedPath(projectID, l.AudioPath), StartSeconds: l.StartSeconds})
	}
	return p
}

// PlanClipHashes is the clip hash of every clip of a build's plan, by shot:
// what that build put on screen for each clip.
func PlanClipHashes(projectID string, p PictureLockPlan) map[string]string {
	out := make(map[string]string, len(p.Clips))
	for _, c := range p.Clips {
		r := EditTimelineRow{ShotID: c.ShotID, RenderPath: ProjectRelativePath(projectID, c.VideoPath), SourceInSeconds: c.SourceInSeconds,
			SourceOutSeconds: c.SourceOutSeconds, RecordInSeconds: c.RecordInSeconds}
		if c.TransitionOut != nil {
			r.TransitionType, r.TransitionSeconds = c.TransitionOut.Type, c.TransitionOut.DurationSeconds
		}
		out[c.ShotID] = EditClipHash(r)
	}
	return out
}

// EditBuild is one row of edit_builds. Paths are relative to the project's
// shared folder.
type EditBuild struct {
	BuildNo         int             `json:"build_no"`
	Version         int             `json:"version"`
	Status          string          `json:"status"`
	Plan            PictureLockPlan `json:"plan"`
	TimelineHash    string          `json:"timeline_hash"`
	NarrationHash   string          `json:"narration_hash"`
	PictureLockPath string          `json:"picture_lock_path"`
	EditProjectPath string          `json:"edit_project_path"`
	VoiceoverPath   string          `json:"voiceover_path"`
	DurationSeconds float64         `json:"duration_seconds"`
	Note            string          `json:"note"`
	Error           string          `json:"error"`
	RequestedAt     time.Time       `json:"requested_at"`
	FinishedAt      *time.Time      `json:"finished_at"`
}

// Unfinished reports whether the build has no outcome yet.
func (b EditBuild) Unfinished() bool { return b.Status == BuildPending || b.Status == BuildRunning }

// TimedOut reports whether an unfinished build waited longer than timeout.
func (b EditBuild) TimedOut(now time.Time, timeout time.Duration) bool {
	return b.Unfinished() && now.Sub(b.RequestedAt) > timeout
}

// Running reports whether the build still waits for its outcome in time.
func (b EditBuild) Running(now time.Time, timeout time.Duration) bool {
	return b.Unfinished() && !b.TimedOut(now, timeout)
}

// EditBuildResult is the outcome video-assembly reported for a build,
// relayed by the orchestrator. Paths are absolute under /shared/{project_id}/edit/.
type EditBuildResult struct {
	Status          string  `json:"status"`
	VideoPath       string  `json:"video_path"`
	VoicePath       string  `json:"voice_path"`
	ProjectPath     string  `json:"project_path"`
	DurationSeconds float64 `json:"duration_seconds"`
	Error           string  `json:"error"`
}

// Validate checks a result is ready with its three paths under the project's
// edit folder and a length, or failed. It is ErrInvalidEdit otherwise.
func (r EditBuildResult) Validate(projectID string) error {
	switch r.Status {
	case BuildReady:
		if r.DurationSeconds <= 0 || math.IsNaN(r.DurationSeconds) || math.IsInf(r.DurationSeconds, 0) {
			return shapeError("bản dựng xong cần duration_seconds > 0")
		}
		root := path.Join(SharedRoot, projectID, EditDir) + "/"
		for _, f := range []struct{ name, value string }{{"video_path", r.VideoPath}, {"voice_path", r.VoicePath}, {"project_path", r.ProjectPath}} {
			p := strings.TrimSuffix(f.value, "/")
			if p == "" || path.Clean(p) != p || !strings.HasPrefix(p, root) {
				return shapeError("%s %q phải là đường dẫn dưới %s", f.name, f.value, root)
			}
		}
	case BuildFailed:
	default:
		return shapeError("status %q phải là ready hoặc failed", r.Status)
	}
	return nil
}

// Relative is the result with its paths relative to the project's shared
// folder; the edit project folder keeps a trailing slash.
func (r EditBuildResult) Relative(projectID string) EditBuildResult {
	if r.Status != BuildReady {
		return r
	}
	r.VideoPath = ProjectRelativePath(projectID, r.VideoPath)
	r.VoicePath = ProjectRelativePath(projectID, r.VoicePath)
	r.ProjectPath = ProjectRelativePath(projectID, strings.TrimSuffix(r.ProjectPath, "/")) + "/"
	return r
}

// --- the document ---------------------------------------------------------------------------

// EditDocInput is what the document is made from: the draft's or a locked
// version's pins, rows and approval, the shots the pinned shot-review
// approved, the narration placed now, and the build picture_lock_path points
// to (nil when none).
type EditDocInput struct {
	ProjectID      string
	Version        int
	Refs           EditSourceVersions
	RenderSettings RenderSettings
	Rows           []EditTimelineRow
	Approved       map[string]bool
	VoiceID        string
	Lines          []EditNarrationLine
	Build          *EditBuild
	Approval       *EditApproval
}

// BuildEditManifest is the document of a draft, as it would be locked.
func BuildEditManifest(in EditDocInput) EditManifest {
	lines := in.Lines
	if lines == nil {
		lines = []EditNarrationLine{}
	}
	doc := EditManifest{SchemaVersion: EditSchemaVersion, ProjectID: in.ProjectID, DocumentID: EditDocumentID(in.Version), Status: EditInProgress,
		Timeline: EditTimeline{TotalSeconds: EditTotalSeconds(in.Rows), Clips: EditClips(in.Rows, in.Approved)},
		Narration: EditNarration{Source: EditNarrationSource, VoiceID: in.VoiceID, ScriptVersion: in.Refs.Script,
			Lines: append([]EditNarrationLine{}, lines...)},
		Version: in.Version, SourceVersions: in.Refs, RenderSettings: in.RenderSettings}
	if in.Approval != nil {
		a := *in.Approval
		doc.Approval = &a
	}
	if b := in.Build; b != nil {
		builtAt := b.RequestedAt
		if b.FinishedAt != nil {
			builtAt = *b.FinishedAt
		}
		doc.PictureLockPath, doc.EditProjectPath, doc.Narration.VoiceoverPath = b.PictureLockPath, b.EditProjectPath, b.VoiceoverPath
		doc.Build = &EditBuildInfo{BuildNo: b.BuildNo, BuiltAt: builtAt, DurationSeconds: b.DurationSeconds, TimelineHash: b.TimelineHash,
			NarrationHash: b.NarrationHash, VoiceoverPath: b.VoiceoverPath, Note: b.Note}
	}
	return doc
}

// LockEditManifest turns a built draft into the locked document.
func LockEditManifest(doc EditManifest, at time.Time) EditManifest {
	out := doc
	out.Status = EditLocked
	t := at
	out.LockedAt = &t
	return out
}

// SameEditManifest reports whether a draft's document equals a locked version
// on what the lock compares: the picture lock, the pins and every clip's
// transition.
func SameEditManifest(draft, locked EditManifest) bool {
	if draft.PictureLockPath != locked.PictureLockPath || draft.SourceVersions != locked.SourceVersions ||
		len(draft.Timeline.Clips) != len(locked.Timeline.Clips) {
		return false
	}
	for i, c := range draft.Timeline.Clips {
		a, b := c.TransitionOut, locked.Timeline.Clips[i].TransitionOut
		if c.ShotID != locked.Timeline.Clips[i].ShotID || (a == nil) != (b == nil) || (a != nil && *a != *b) {
			return false
		}
	}
	return true
}

// viSec writes seconds with a decimal comma and at most three decimals (0,25; 12).
func viSec(v float64) string {
	return strings.Replace(strconv.FormatFloat(round3(v), 'f', -1, 64), ".", ",", 1)
}

// --- errors ---------------------------------------------------------------------------------

// Errors of step 18 "Dựng & compositing".
var (
	// ErrEditInputsMissing: no shot-review is locked yet.
	ErrEditInputsMissing = errors.New("Chưa chạy được: shot-review.json chưa chốt ở bước 17.")
	// ErrEditLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrEditLocked = errors.New("edit-manifest đang ở bản chốt; mở khoá để sửa")
	// ErrEditNoDraft: the step has no draft yet.
	ErrEditNoDraft = errors.New("edit-manifest chưa có bản nháp")
	// ErrEditDraftExists: an unlock was asked while a draft already exists.
	ErrEditDraftExists = errors.New("đã có bản nháp edit-manifest")
	// ErrEditNotLocked: an unlock was asked before any version was locked.
	ErrEditNotLocked = errors.New("edit-manifest chưa có bản chốt")
	// ErrEditDraftChanged: the draft or a clip row was written by another request since it was read.
	ErrEditDraftChanged = errors.New("bản nháp edit-manifest vừa được ghi ở request khác; tải lại rồi làm lại")
	// ErrEditChecksFailed: a build or a lock was refused while checks or blockers remain.
	ErrEditChecksFailed = errors.New("chưa làm được vì máy kiểm còn lỗi")
	// ErrEditBuildRunning: a picture lock build has not finished yet.
	ErrEditBuildRunning = errors.New("picture lock đang dựng; chờ bản dựng này xong hoặc huỷ")
	// ErrEditBuildFinished: the build already has its outcome or was cancelled.
	ErrEditBuildFinished = errors.New("bản dựng picture lock đã có kết quả hoặc đã huỷ")
	// ErrEditBuildNotCurrent: the approved build is not the latest valid ready build.
	ErrEditBuildNotCurrent = errors.New("bản dựng này không phải picture lock hợp lệ mới nhất")
	// ErrEditBuildRequestFailed: the build could not be handed to the orchestrator.
	ErrEditBuildRequestFailed = errors.New("không gửi được lệnh dựng picture lock")
	// ErrUnknownEditClip: the timeline has no clip of this shot.
	ErrUnknownEditClip = errors.New("không có clip của shot này trên timeline")
	// ErrUnknownEditBuild: the video has no picture lock build with this number.
	ErrUnknownEditBuild = errors.New("không có bản dựng picture lock này")
)

// EditBuildChecksError refuses a build while checks that block building
// remain; it carries them. It matches ErrEditChecksFailed under errors.Is.
type EditBuildChecksError struct {
	Checks []EditCheck
}

func (e *EditBuildChecksError) Error() string {
	texts := make([]string, 0, len(e.Checks))
	for _, c := range e.Checks {
		texts = append(texts, c.Text)
	}
	return "Chưa dựng được picture lock: " + strings.Join(texts, " ")
}

// Is makes errors.Is(err, ErrEditChecksFailed) hold.
func (e *EditBuildChecksError) Is(target error) bool { return target == ErrEditChecksFailed }

// EditLockError lists the reasons a lock was refused. It matches
// ErrEditChecksFailed under errors.Is.
type EditLockError struct {
	Blockers []string
}

func (e *EditLockError) Error() string {
	return "chưa chốt được edit-manifest: " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrEditChecksFailed) hold.
func (e *EditLockError) Is(target error) bool { return target == ErrEditChecksFailed }
