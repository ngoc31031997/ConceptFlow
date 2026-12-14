package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MotionSchemaVersion is the version of the motion-spec.json format every new
// draft is written in. A version locked in "1.0" keeps that number and reads
// with no parameters and no extra placements (MotionSpec.UnmarshalJSON).
const MotionSchemaVersion = "1.1"

// Document statuses of motion-spec.json: a draft is in review until locked.
const (
	MotionDocInReview = "in_review"
	MotionDocLocked   = "locked"
)

// Row statuses of motion_spec_versions.
const (
	MotionRowDraft  = "draft"
	MotionRowLocked = "locked"
)

// MotionReviewer is who locks a motion-spec.
const MotionReviewer = "creator"

// MotionInputName names one input of step 13.
type MotionInputName string

// The five inputs of step 13 and the visual plan the locked sequence was
// written from, which has no box of its own on the screen.
const (
	MotionInputStoryboard     MotionInputName = "storyboard"
	MotionInputAssetManifest  MotionInputName = "asset_manifest"
	MotionInputVisualConcept  MotionInputName = "visual_concept"
	MotionInputVisualSequence MotionInputName = "visual_sequence"
	MotionInputScript         MotionInputName = "script"
	MotionInputVisualPlan     MotionInputName = "visual_plan"
)

// MotionInputs are the five inputs the screen shows, in screen order.
var MotionInputs = []MotionInputName{MotionInputStoryboard, MotionInputAssetManifest, MotionInputVisualConcept, MotionInputVisualSequence, MotionInputScript}

// MotionInputSteps is the step of the flow that locks each input.
var MotionInputSteps = map[MotionInputName]int{
	MotionInputStoryboard: 11, MotionInputAssetManifest: 12, MotionInputVisualConcept: 8,
	MotionInputVisualSequence: 10, MotionInputScript: 7, MotionInputVisualPlan: 9,
}

// MotionInputFiles names each input as the Creator knows it.
var MotionInputFiles = map[MotionInputName]string{
	MotionInputStoryboard: "storyboard.json", MotionInputAssetManifest: "asset-manifest.json",
	MotionInputVisualConcept: "visual-concept.json", MotionInputVisualSequence: "visual-sequence.json",
	MotionInputScript: "script-final.json", MotionInputVisualPlan: "visual-plan.json",
}

// Action types, easings and transition types a motion-spec may use.
var (
	MotionActionTypes     = []string{"translate", "scale", "rotate", "fade_in", "fade_out", "deform", MotionActionStateChange}
	MotionEasings         = []string{"linear", "ease-in", "ease-out", "ease-in-out"}
	MotionTransitionTypes = []string{MotionTransitionCut, "fade", "dissolve"}
)

// MotionActionStateChange is the action type that moves an asset to another state.
const MotionActionStateChange = "state_change"

// MotionTransitionCut is the transition with no duration.
const MotionTransitionCut = "cut"

// MotionSourceVersions are the locked input versions a motion-spec reads.
type MotionSourceVersions struct {
	Storyboard     int `json:"storyboard"`
	AssetManifest  int `json:"asset_manifest"`
	VisualConcept  int `json:"visual_concept"`
	VisualSequence int `json:"visual_sequence"`
	Script         int `json:"script"`
	VisualPlan     int `json:"visual_plan"`
}

// Of returns the version of one input.
func (v MotionSourceVersions) Of(in MotionInputName) int {
	switch in {
	case MotionInputStoryboard:
		return v.Storyboard
	case MotionInputAssetManifest:
		return v.AssetManifest
	case MotionInputVisualConcept:
		return v.VisualConcept
	case MotionInputVisualSequence:
		return v.VisualSequence
	case MotionInputScript:
		return v.Script
	case MotionInputVisualPlan:
		return v.VisualPlan
	}
	return 0
}

// AllMotionInputs are the five screen inputs and the visual plan.
var AllMotionInputs = append(append([]MotionInputName{}, MotionInputs...), MotionInputVisualPlan)

// Changed lists the inputs whose version in now differs from v.
func (v MotionSourceVersions) Changed(now MotionSourceVersions) []MotionInputName {
	out := []MotionInputName{}
	for _, in := range AllMotionInputs {
		if v.Of(in) != now.Of(in) {
			out = append(out, in)
		}
	}
	return out
}

// MotionBeatRef is the hash of everything a beat's motion was written from, and
// when it was written.
type MotionBeatRef struct {
	Hash      string    `json:"hash"`
	WrittenAt time.Time `json:"written_at"`
}

// MotionInputRefs are the input versions a draft pins and the hash of each beat
// with motion.
type MotionInputRefs struct {
	MotionSourceVersions
	Beats map[string]MotionBeatRef `json:"beats"`
}

// MotionAction is one movement of an asset or one of its parts inside a shot,
// in seconds from the start of the shot. Part, ToState and Params extend the
// Creator's example format. Params are the shot builder's parameters for the
// action, by the table of step 16 for its type and part (ValidateTrackParams);
// an empty object means the action has none yet.
type MotionAction struct {
	ActionID         string         `json:"action_id"`
	TargetAssetID    string         `json:"target_asset_id"`
	Type             string         `json:"type"`
	Description      string         `json:"description"`
	StartTimeSeconds float64        `json:"start_time_seconds"`
	EndTimeSeconds   float64        `json:"end_time_seconds"`
	Easing           string         `json:"easing"`
	Part             string         `json:"part"`
	ToState          string         `json:"to_state"`
	Params           map[string]any `json:"params"`
}

// HasParams reports whether the action has its builder parameters.
func (a MotionAction) HasParams() bool { return len(a.Params) > 0 }

// SyncMark says the line ScriptRef starts being read SyncPointSeconds from the
// start of the shot.
type SyncMark struct {
	ScriptRef        string  `json:"script_ref"`
	SyncPointSeconds float64 `json:"sync_point_seconds"`
	Purpose          string  `json:"purpose"`
}

// ShotTransition is how a shot passes into the next one. DurationSeconds and
// SequenceRef extend the example format: SequenceRef is the next shot's unit
// when it belongs to another unit, "" inside one unit.
type ShotTransition struct {
	Type            string  `json:"type"`
	TargetShotID    string  `json:"target_shot_id"`
	DurationSeconds float64 `json:"duration_seconds"`
	SequenceRef     string  `json:"sequence_ref"`
}

// MotionShot is the motion plan of one storyboard shot. BeatID, UnitID,
// FramePath and ScriptRefs are copied by the machine from the storyboard; the
// rest is written by the AI or the Creator. StartState and EndState are flat
// key → value objects. ExtraPlacements place the assets the actions move that
// the storyboard frame does not place.
type MotionShot struct {
	ShotID          string           `json:"shot_id"`
	BeatID          string           `json:"beat_id"`
	UnitID          string           `json:"unit_id"`
	FramePath       string           `json:"frame_path"`
	ScriptRefs      []string         `json:"script_refs"`
	IsStatic        bool             `json:"is_static"`
	DurationSeconds float64          `json:"duration_seconds"`
	StartState      map[string]any   `json:"start_state"`
	Actions         []MotionAction   `json:"actions"`
	EndState        map[string]any   `json:"end_state"`
	NarrationSync   []SyncMark       `json:"narration_sync"`
	TransitionOut   *ShotTransition  `json:"transition_out"`
	TechnicalRisks  []string         `json:"technical_risks"`
	ExtraPlacements []ExtraPlacement `json:"extra_placements"`
}

// HasMotion reports whether the shot has been given motion: actions, or marked static.
func (s MotionShot) HasMotion() bool { return s.IsStatic || len(s.Actions) > 0 }

// HasAllParams reports whether every action of the shot has its parameters;
// a shot with no action has them all.
func (s MotionShot) HasAllParams() bool {
	for _, a := range s.Actions {
		if !a.HasParams() {
			return false
		}
	}
	return true
}

// Timeline is the shot's parameters and extra placements as a step 16
// timeline: one track per action that has parameters, in action order.
func (s MotionShot) Timeline() ShotTimeline {
	tl := ShotTimeline{ExtraPlacements: append([]ExtraPlacement{}, s.ExtraPlacements...), Tracks: []TimelineTrack{}}
	for _, a := range s.Actions {
		if a.HasParams() {
			tl.Tracks = append(tl.Tracks, TimelineTrack{ActionID: a.ActionID, Params: a.Params})
		}
	}
	return tl
}

// MotionUnitTiming is one visual-plan unit's durations from step 9 and the sum
// of its shots.
type MotionUnitTiming struct {
	UnitID          string   `json:"unit_id"`
	BeatID          string   `json:"beat_id"`
	ShotIDs         []string `json:"shot_ids"`
	NarrationMinS   float64  `json:"narration_min_s"`
	PlannedS        float64  `json:"planned_s"`
	DurationSeconds float64  `json:"duration_seconds"`
}

// MotionTiming sums the shots' durations against step 9's plan.
type MotionTiming struct {
	TotalDurationSeconds float64            `json:"total_duration_seconds"`
	TotalPlannedSeconds  float64            `json:"total_planned_seconds"`
	Units                []MotionUnitTiming `json:"units"`
}

// MotionComment is a warning still open when the motion-spec was locked.
type MotionComment struct {
	Code   string `json:"code"`
	ShotID string `json:"shot_id"`
	Text   string `json:"text"`
}

// MotionReview is who locked the motion-spec, when, and the warnings left open.
type MotionReview struct {
	Reviewer   string          `json:"reviewer"`
	ApprovedAt *time.Time      `json:"approved_at"`
	Comments   []MotionComment `json:"comments"`
}

// MotionSpec is the motion-spec.json document.
type MotionSpec struct {
	SchemaVersion  string               `json:"schema_version"`
	ProjectID      string               `json:"project_id"`
	DocumentID     string               `json:"document_id"`
	Status         string               `json:"status"`
	Version        int                  `json:"version"`
	LockedAt       *time.Time           `json:"locked_at"`
	SourceVersions MotionSourceVersions `json:"source_versions"`
	Timing         MotionTiming         `json:"timing"`
	Shots          []MotionShot         `json:"shots"`
	Review         MotionReview         `json:"review"`
}

// UnmarshalJSON reads a motion-spec with every shot normalized, so a version
// written before actions had params and shots had extra placements reads with
// params {} and extra_placements [].
func (m *MotionSpec) UnmarshalJSON(raw []byte) error {
	type plain MotionSpec
	var p plain
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	*m = MotionSpec(p)
	for i := range m.Shots {
		m.Shots[i].Normalize()
	}
	return nil
}

// MotionDocumentID is the document id of a version.
func MotionDocumentID(version int) string { return fmt.Sprintf("motion-spec-v%d", version) }

// NewMotionSpec is an empty draft of the version.
func NewMotionSpec(projectID string, version int) MotionSpec {
	return MotionSpec{SchemaVersion: MotionSchemaVersion, ProjectID: projectID, DocumentID: MotionDocumentID(version),
		Status: MotionDocInReview, Version: version, Shots: []MotionShot{},
		Timing: MotionTiming{Units: []MotionUnitTiming{}},
		Review: MotionReview{Reviewer: MotionReviewer, Comments: []MotionComment{}}}
}

// Shot returns the index of the shot, -1 when there is none.
func (m MotionSpec) Shot(shotID string) int {
	for i, s := range m.Shots {
		if s.ShotID == shotID {
			return i
		}
	}
	return -1
}

// LinkTransitions writes the machine part of every transition from the shot
// order: target_shot_id is the next shot, sequence_ref is the next shot's unit
// when it belongs to another unit and "" inside one unit, and the last shot has
// no transition out. Kind and length stay as the AI or the Creator wrote them; a
// shot with no transition keeps none, so MS-TRANSITION still asks for one.
// Each linked transition is a new value, so shots copied from this one keep theirs.
func (m *MotionSpec) LinkTransitions() {
	last := len(m.Shots) - 1
	for i := range m.Shots {
		s := &m.Shots[i]
		if s.TransitionOut == nil {
			continue
		}
		if i == last {
			s.TransitionOut = nil
			continue
		}
		next := m.Shots[i+1]
		t := *s.TransitionOut
		t.TargetShotID, t.SequenceRef = next.ShotID, ""
		if next.UnitID != s.UnitID {
			t.SequenceRef = next.UnitID
		}
		s.TransitionOut = &t
	}
}

// BeatShots lists the indexes of the beat's shots in shot order.
func (m MotionSpec) BeatShots(beatID string) []int {
	out := []int{}
	for i, s := range m.Shots {
		if s.BeatID == beatID {
			out = append(out, i)
		}
	}
	return out
}

// BeatIDs lists the beats of the shots in shot order, once each.
func (m MotionSpec) BeatIDs() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range m.Shots {
		if !seen[s.BeatID] {
			seen[s.BeatID] = true
			out = append(out, s.BeatID)
		}
	}
	return out
}

// --- the fields the AI and the Creator write --------------------------------------

// Editable fields of a shot, as the Creator's edit and the creator_fields paths name them.
const (
	ShotFieldDuration       = "duration_seconds"
	ShotFieldIsStatic       = "is_static"
	ShotFieldStartState     = "start_state"
	ShotFieldActions        = "actions"
	ShotFieldEndState       = "end_state"
	ShotFieldNarrationSync  = "narration_sync"
	ShotFieldTransitionOut  = "transition_out"
	ShotFieldTechnicalRisks = "technical_risks"
	// ShotFieldExtraPlacements is a field of its own; an action's params are
	// part of the actions field.
	ShotFieldExtraPlacements = "extra_placements"
)

// MotionShotFields are the fields of a shot the AI and the Creator write.
var MotionShotFields = []string{ShotFieldIsStatic, ShotFieldDuration, ShotFieldStartState, ShotFieldActions,
	ShotFieldEndState, ShotFieldNarrationSync, ShotFieldTransitionOut, ShotFieldTechnicalRisks, ShotFieldExtraPlacements}

// CreatorFieldPath is the creator_fields path of a shot's field (SH-001.duration_seconds).
func CreatorFieldPath(shotID, field string) string { return shotID + "." + field }

var (
	stateKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	actionIDPattern = regexp.MustCompile(`^ACT-[0-9]{3,}$`)
)

// MotionActionID is the n-th action id of a video; numbers are never reused.
func MotionActionID(n int) string { return fmt.Sprintf("ACT-%03d", n) }

func oneOf(v string, list []string) bool {
	for _, s := range list {
		if v == s {
			return true
		}
	}
	return false
}

func shapeError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidEdit, fmt.Sprintf(format, args...))
}

// Normalize turns absent lists and maps into empty ones, so the document never
// carries null where a list or object belongs. An action with no params gets
// {} on a copy of the action list, so shots sharing the list are not changed.
func (s *MotionShot) Normalize() {
	if s.ScriptRefs == nil {
		s.ScriptRefs = []string{}
	}
	if s.StartState == nil {
		s.StartState = map[string]any{}
	}
	if s.EndState == nil {
		s.EndState = map[string]any{}
	}
	if s.Actions == nil {
		s.Actions = []MotionAction{}
	}
	copied := false
	for i := range s.Actions {
		if s.Actions[i].Params != nil {
			continue
		}
		if !copied {
			s.Actions, copied = append([]MotionAction{}, s.Actions...), true
		}
		s.Actions[i].Params = map[string]any{}
	}
	if s.ExtraPlacements == nil {
		s.ExtraPlacements = []ExtraPlacement{}
	}
	if s.NarrationSync == nil {
		s.NarrationSync = []SyncMark{}
	}
	if s.TechnicalRisks == nil {
		s.TechnicalRisks = []string{}
	}
}

func validateState(where string, st map[string]any) error {
	for k, v := range st {
		if !stateKeyPattern.MatchString(k) {
			return shapeError("%s: khoá %q phải là snake_case ascii", where, k)
		}
		switch v.(type) {
		case string, float64, bool:
		default:
			return shapeError("%s.%s: giá trị phải là chuỗi, số hoặc bool", where, k)
		}
	}
	return nil
}

func validateAction(i int, a MotionAction) error {
	where := fmt.Sprintf("actions[%d]", i)
	switch {
	case a.ActionID != "" && !actionIDPattern.MatchString(a.ActionID):
		return shapeError("%s.action_id %q sai dạng ACT-nnn", where, a.ActionID)
	case strings.TrimSpace(a.TargetAssetID) == "":
		return shapeError("%s: thiếu target_asset_id", where)
	case !oneOf(a.Type, MotionActionTypes):
		return shapeError("%s.type %q không thuộc %s", where, a.Type, strings.Join(MotionActionTypes, ", "))
	case !oneOf(a.Easing, MotionEasings):
		return shapeError("%s.easing %q không thuộc %s", where, a.Easing, strings.Join(MotionEasings, ", "))
	case a.StartTimeSeconds < 0 || a.EndTimeSeconds < 0:
		return shapeError("%s: thời gian không được âm", where)
	case a.Type != MotionActionStateChange && a.ToState != "":
		return shapeError("%s: to_state chỉ dùng với state_change", where)
	case a.Type == MotionActionStateChange && strings.TrimSpace(a.ToState) == "":
		return shapeError("%s: state_change cần to_state", where)
	case a.HasParams():
		return ValidateTrackParams(where+".params", a.Type, a.Part, a.Params)
	}
	return nil
}

// ValidateShotShape checks what the format itself forbids: values outside the
// lists, negative numbers, malformed state keys or values, params that do not
// fit the table of their action, an extra placement with no asset or a
// position outside the frame vocabulary. Whether an extra placement's angle
// and state are the asset's needs the manifest (ValidateShotStaging).
// Breaking a check rule is not a shape error; the checks report it.
func ValidateShotShape(s MotionShot) error {
	if s.DurationSeconds < 0 {
		return shapeError("duration_seconds không được âm")
	}
	if err := validateState(ShotFieldStartState, s.StartState); err != nil {
		return err
	}
	if err := validateState(ShotFieldEndState, s.EndState); err != nil {
		return err
	}
	for i, a := range s.Actions {
		if err := validateAction(i, a); err != nil {
			return err
		}
	}
	for i, m := range s.NarrationSync {
		if strings.TrimSpace(m.ScriptRef) == "" {
			return shapeError("narration_sync[%d]: thiếu script_ref", i)
		}
		if m.SyncPointSeconds < 0 {
			return shapeError("narration_sync[%d].sync_point_seconds không được âm", i)
		}
	}
	if t := s.TransitionOut; t != nil {
		switch {
		case !oneOf(t.Type, MotionTransitionTypes):
			return shapeError("transition_out.type %q không thuộc %s", t.Type, strings.Join(MotionTransitionTypes, ", "))
		case t.DurationSeconds < 0:
			return shapeError("transition_out.duration_seconds không được âm")
		case t.Type == MotionTransitionCut && t.DurationSeconds != 0:
			return shapeError("transition_out: cut có duration_seconds bằng 0")
		case t.Type != MotionTransitionCut && t.DurationSeconds <= 0:
			return shapeError("transition_out: %s cần duration_seconds lớn hơn 0", t.Type)
		case strings.TrimSpace(t.TargetShotID) == "":
			return shapeError("transition_out: thiếu target_shot_id")
		}
	}
	for i, e := range s.ExtraPlacements {
		if err := validateExtraPlacement(i, e); err != nil {
			return err
		}
	}
	return nil
}

// ValidateShotStaging checks the shot's parameters and extra placements with
// the step 16 timeline rules (ValidateTimeline): views and states are each
// asset's views and state ids at the pinned asset-manifest. An action with no
// parameters is not checked.
func ValidateShotStaging(s MotionShot, views, states map[string][]string) error {
	return ValidateTimeline(s, s.Timeline(), views, states)
}

// decodeShotField reads one field of a shot strictly into s.
func decodeShotField(s *MotionShot, field string, raw json.RawMessage) error {
	switch field {
	case ShotFieldDuration:
		return strictDecode(raw, &s.DurationSeconds)
	case ShotFieldIsStatic:
		return strictDecode(raw, &s.IsStatic)
	case ShotFieldStartState:
		s.StartState = nil
		return strictDecode(raw, &s.StartState)
	case ShotFieldEndState:
		s.EndState = nil
		return strictDecode(raw, &s.EndState)
	case ShotFieldActions:
		s.Actions = nil
		return strictDecode(raw, &s.Actions)
	case ShotFieldNarrationSync:
		s.NarrationSync = nil
		return strictDecode(raw, &s.NarrationSync)
	case ShotFieldTransitionOut:
		s.TransitionOut = nil
		return strictDecode(raw, &s.TransitionOut)
	case ShotFieldTechnicalRisks:
		s.TechnicalRisks = nil
		return strictDecode(raw, &s.TechnicalRisks)
	case ShotFieldExtraPlacements:
		s.ExtraPlacements = nil
		return strictDecode(raw, &s.ExtraPlacements)
	}
	return shapeError("không sửa được trường %q", field)
}

// ShotEdit is the Creator's edit of one shot: the raw JSON of each field sent.
type ShotEdit map[string]json.RawMessage

// ApplyShotEdit writes the edit into the shot. Every field sent replaces the
// stored one, is read strictly (unknown key, wrong type, value outside its
// list, params that do not fit their action) and becomes the Creator's. A new
// action without action_id gets the next number from nextSeq; an action_id the
// shot does not have, or one given twice, is refused. An action whose type or
// part changes while it is sent with its stored params loses them (params {}),
// since they belong to the old type; params sent new are checked against the
// new type. It returns the shot, the fields written (sorted) and the next free
// action number.
func ApplyShotEdit(s MotionShot, edit ShotEdit, nextSeq int) (MotionShot, []string, int, error) {
	if len(edit) == 0 {
		return s, nil, nextSeq, shapeError("không có trường nào để sửa")
	}
	known := map[string]MotionAction{}
	for _, a := range s.Actions {
		known[a.ActionID] = a
	}
	keys := make([]string, 0, len(edit))
	for k := range edit {
		if !oneOf(k, MotionShotFields) {
			return s, nil, nextSeq, shapeError("không sửa được trường %q", k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := decodeShotField(&s, k, edit[k]); err != nil {
			return s, nil, nextSeq, fmt.Errorf("%s: %w", k, err)
		}
	}
	s.Normalize()
	if _, ok := edit[ShotFieldActions]; ok {
		dropStaleParams(s.Actions, known)
	}
	if err := ValidateShotShape(s); err != nil {
		return s, nil, nextSeq, err
	}
	if _, ok := edit[ShotFieldActions]; ok {
		seen := map[string]bool{}
		for i := range s.Actions {
			id := s.Actions[i].ActionID
			_, isKnown := known[id]
			switch {
			case id == "":
				s.Actions[i].ActionID = MotionActionID(nextSeq)
				nextSeq++
			case !isKnown:
				return s, nil, nextSeq, shapeError("actions[%d]: shot không có hành động %s", i, id)
			case seen[id]:
				return s, nil, nextSeq, shapeError("actions[%d]: %s có hai lần", i, id)
			}
			seen[s.Actions[i].ActionID] = true
		}
	}
	return s, keys, nextSeq, nil
}

// dropStaleParams empties the params of every edited action whose type or
// part differs from the stored action of the same id while its params are the
// stored ones.
func dropStaleParams(actions []MotionAction, stored map[string]MotionAction) {
	for i := range actions {
		a := &actions[i]
		old, ok := stored[a.ActionID]
		if !ok || a.ActionID == "" || (old.Type == a.Type && old.Part == a.Part) || !sameParams(old.Params, a.Params) {
			continue
		}
		a.Params = map[string]any{}
	}
}

// sameParams reports whether two parameter sets are equal, nil being {}.
func sameParams(a, b map[string]any) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	return reflect.DeepEqual(a, b)
}

// MotionProposal is the AI's proposal for one shot: the same fields as a shot's
// AI/Creator part, with no action ids. ParamIssues holds, by index in Actions,
// why the params the AI wrote for an action were dropped; that action has
// params {}. It stays out of the JSON, which the prompt shows the AI as the
// shots' current motion.
type MotionProposal struct {
	ShotID          string           `json:"shot_id"`
	IsStatic        bool             `json:"is_static"`
	DurationSeconds float64          `json:"duration_seconds"`
	StartState      map[string]any   `json:"start_state"`
	Actions         []MotionAction   `json:"actions"`
	EndState        map[string]any   `json:"end_state"`
	NarrationSync   []SyncMark       `json:"narration_sync"`
	TransitionOut   *ShotTransition  `json:"transition_out"`
	TechnicalRisks  []string         `json:"technical_risks"`
	ExtraPlacements []ExtraPlacement `json:"extra_placements"`
	ParamIssues     map[int]string   `json:"-"`
}

// MergeProposal writes the AI's proposal for a shot over the stored shot. A
// field the Creator wrote (kept) stays as it is, an action's params going with
// the actions field; every action the AI writes gets a new number from
// nextSeq. A proposal with an action id or a shape error is refused with
// ErrInvalidEdit. It returns the merged shot, the fields kept for the
// Creator, the proposal's param issues by the new action ids (empty when the
// actions were kept) and the next free number.
func MergeProposal(stored MotionShot, p MotionProposal, kept map[string]bool, nextSeq int) (MotionShot, []string, map[string]string, int, error) {
	for i, a := range p.Actions {
		if a.ActionID != "" {
			return stored, nil, nil, nextSeq, shapeError("actions[%d]: AI không được ghi action_id", i)
		}
	}
	cand := stored
	cand.IsStatic, cand.DurationSeconds, cand.StartState, cand.Actions = p.IsStatic, p.DurationSeconds, p.StartState, p.Actions
	cand.EndState, cand.NarrationSync, cand.TransitionOut, cand.TechnicalRisks = p.EndState, p.NarrationSync, p.TransitionOut, p.TechnicalRisks
	cand.ExtraPlacements = p.ExtraPlacements
	cand.Normalize()
	if err := ValidateShotShape(cand); err != nil {
		return stored, nil, nil, nextSeq, err
	}
	out := stored
	keptList := []string{}
	issues := map[string]string{}
	take := func(field string, apply func()) {
		if kept[field] {
			keptList = append(keptList, field)
			return
		}
		apply()
	}
	take(ShotFieldIsStatic, func() { out.IsStatic = cand.IsStatic })
	take(ShotFieldDuration, func() { out.DurationSeconds = cand.DurationSeconds })
	take(ShotFieldStartState, func() { out.StartState = cand.StartState })
	take(ShotFieldActions, func() {
		out.Actions = make([]MotionAction, len(cand.Actions))
		for i, a := range cand.Actions {
			a.ActionID = MotionActionID(nextSeq)
			nextSeq++
			out.Actions[i] = a
			if why, ok := p.ParamIssues[i]; ok {
				issues[a.ActionID] = why
			}
		}
	})
	take(ShotFieldEndState, func() { out.EndState = cand.EndState })
	take(ShotFieldNarrationSync, func() { out.NarrationSync = cand.NarrationSync })
	take(ShotFieldTransitionOut, func() { out.TransitionOut = cand.TransitionOut })
	take(ShotFieldTechnicalRisks, func() { out.TechnicalRisks = cand.TechnicalRisks })
	take(ShotFieldExtraPlacements, func() { out.ExtraPlacements = cand.ExtraPlacements })
	out.Normalize()
	return out, keptList, issues, nextSeq, nil
}

// ChangedShotFields is the fields of MotionShotFields whose value differs
// between the two shots; actions compare with their params. Action ids are not
// compared: a rewrite numbers its actions anew even when they say the same.
func ChangedShotFields(a, b MotionShot) []string {
	a.Normalize()
	b.Normalize()
	av, bv := shotFieldValues(a), shotFieldValues(b)
	var out []string
	for _, f := range MotionShotFields {
		if !reflect.DeepEqual(av[f], bv[f]) {
			out = append(out, f)
		}
	}
	return out
}

func shotFieldValues(s MotionShot) map[string]any {
	actions := make([]MotionAction, len(s.Actions))
	for i, a := range s.Actions {
		a.ActionID = ""
		actions[i] = a
	}
	return map[string]any{
		ShotFieldIsStatic:        s.IsStatic,
		ShotFieldDuration:        s.DurationSeconds,
		ShotFieldStartState:      s.StartState,
		ShotFieldActions:         actions,
		ShotFieldEndState:        s.EndState,
		ShotFieldNarrationSync:   s.NarrationSync,
		ShotFieldTransitionOut:   s.TransitionOut,
		ShotFieldTechnicalRisks:  s.TechnicalRisks,
		ShotFieldExtraPlacements: s.ExtraPlacements,
	}
}

// viSeconds writes seconds with a decimal comma and at most one decimal (8,6; 8).
func viSeconds(v float64) string {
	return strings.Replace(strconv.FormatFloat(Round1(v), 'f', -1, 64), ".", ",", 1)
}

// viValue writes a state value as the Creator reads it.
func viValue(v any) string {
	switch t := v.(type) {
	case float64:
		return strings.Replace(strconv.FormatFloat(t, 'f', -1, 64), ".", ",", 1)
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}
