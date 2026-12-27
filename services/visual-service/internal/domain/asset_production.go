package domain

import (
	"fmt"
	"time"
)

// Fixed values of the asset-production.json document.
const (
	AssetProductionSchemaVersion = "1.0"
	AssetProductionInProgress    = "in_progress"
	AssetProductionLocked        = "locked"
	AssetProductionFormat        = "tsx"
	AssetProductionReviewer      = "creator"
	// AssetProductionDir is the folder under /shared/{project_id}/ that holds
	// the files of every locked version.
	AssetProductionDir = "asset-production"
)

// Status of one asset of step 15.
const (
	AssetNotStarted = "not_started"
	AssetNeedsFix   = "needs_fix"
	AssetCompleted  = "completed"
)

// Values of the three check boxes of an asset card.
const (
	AssetCheckPassed  = "passed"
	AssetCheckFailed  = "failed"
	AssetCheckPending = "pending"
)

// Values rendering reports for an asset's stored code.
const (
	RenderAssetApproved = "approved"
	RenderCodeNotDrawn  = "not_drawn"
)

// AssetProductionInputName names one input of step 15.
type AssetProductionInputName string

// The inputs of step 15 in screen order. Visual concept and storyboard are read
// at the versions the pinned manifest and motion-spec pin.
const (
	APInputAssetManifest  AssetProductionInputName = "asset_manifest"
	APInputMotionSpec     AssetProductionInputName = "motion_spec"
	APInputVisualConcept  AssetProductionInputName = "visual_concept"
	APInputStoryboard     AssetProductionInputName = "storyboard"
	APInputAnimaticReview AssetProductionInputName = "animatic_review"
)

// AssetProductionInputs are the input boxes of the screen, in order.
var AssetProductionInputs = []AssetProductionInputName{APInputAssetManifest, APInputMotionSpec,
	APInputVisualConcept, APInputStoryboard, APInputAnimaticReview}

// AssetProductionPinnedInputs are the inputs the draft pins itself and that
// "Dùng v{n}" moves to the latest locked version; the other two follow them.
var AssetProductionPinnedInputs = []AssetProductionInputName{APInputAssetManifest, APInputMotionSpec, APInputAnimaticReview}

// AssetProductionInputSteps is the step of the flow that makes each input.
var AssetProductionInputSteps = map[AssetProductionInputName]int{
	APInputAssetManifest: 12, APInputMotionSpec: 13, APInputVisualConcept: 8,
	APInputStoryboard: 11, APInputAnimaticReview: 14,
}

// AssetProductionInputFiles names each input as the Creator knows it.
var AssetProductionInputFiles = map[AssetProductionInputName]string{
	APInputAssetManifest: "asset-manifest.json", APInputMotionSpec: "motion-spec.json",
	APInputVisualConcept: "visual-concept.json", APInputStoryboard: "storyboard.json",
	APInputAnimaticReview: "animatic-review.json",
}

// AssetProductionSourceVersions are the locked input versions a draft pins
// (input_refs) and a locked document records (source_versions).
type AssetProductionSourceVersions struct {
	AssetManifest  int `json:"asset_manifest"`
	MotionSpec     int `json:"motion_spec"`
	VisualConcept  int `json:"visual_concept"`
	Storyboard     int `json:"storyboard"`
	AnimaticReview int `json:"animatic_review"`
}

// Of is the version of one input.
func (v AssetProductionSourceVersions) Of(in AssetProductionInputName) int {
	switch in {
	case APInputAssetManifest:
		return v.AssetManifest
	case APInputMotionSpec:
		return v.MotionSpec
	case APInputVisualConcept:
		return v.VisualConcept
	case APInputStoryboard:
		return v.Storyboard
	case APInputAnimaticReview:
		return v.AnimaticReview
	}
	return 0
}

// AssetCompletion is the Creator's "Hoàn tất" of an asset: done at the code
// version Version.
type AssetCompletion struct {
	Version     int       `json:"version"`
	CompletedAt time.Time `json:"completed_at"`
	Note        string    `json:"note"`
}

// AssetCompletionRecord is one asset of a stored draft: only what the Creator wrote.
type AssetCompletionRecord struct {
	AssetID    string           `json:"asset_id"`
	Completion *AssetCompletion `json:"completion"`
}

// AssetProductionDraft is the doc column of a draft row.
type AssetProductionDraft struct {
	Assets []AssetCompletionRecord `json:"assets"`
}

// Completions maps each asset id to its completion; assets without one are absent.
func (d AssetProductionDraft) Completions() map[string]*AssetCompletion {
	out := map[string]*AssetCompletion{}
	for _, r := range d.Assets {
		if r.Completion != nil {
			out[r.AssetID] = r.Completion
		}
	}
	return out
}

// AssetChecks are the three boxes of an asset card.
type AssetChecks struct {
	VisualConcept  string `json:"visual_concept"`
	LayerStructure string `json:"layer_structure"`
	AnimationReady string `json:"animation_ready"`
}

// ProductionAsset is one asset of asset-production.json.
type ProductionAsset struct {
	AssetID     string           `json:"asset_id"`
	Name        string           `json:"name"`
	Type        string           `json:"type"`
	FilePath    string           `json:"file_path"`
	PreviewPath string           `json:"preview_path"`
	Format      string           `json:"format"`
	Version     int              `json:"version"`
	Layers      []string         `json:"layers"`
	States      []string         `json:"states"`
	UsedIn      []string         `json:"used_in"`
	Status      string           `json:"status"`
	Checks      AssetChecks      `json:"checks"`
	Completion  *AssetCompletion `json:"completion"`
}

// AssetProductionComment is a warning still open when the document was locked.
type AssetProductionComment struct {
	Code    string `json:"code"`
	AssetID string `json:"asset_id"`
	Text    string `json:"text"`
}

// AssetProductionReview is who locked the document, when, and the warnings left open.
type AssetProductionReview struct {
	Reviewer   string                   `json:"reviewer"`
	ApprovedAt *time.Time               `json:"approved_at"`
	Comments   []AssetProductionComment `json:"comments"`
}

// AssetProduction is the asset-production.json document.
type AssetProduction struct {
	SchemaVersion  string                        `json:"schema_version"`
	ProjectID      string                        `json:"project_id"`
	DocumentID     string                        `json:"document_id"`
	Status         string                        `json:"status"`
	Version        int                           `json:"version"`
	LockedAt       *time.Time                    `json:"locked_at"`
	SourceVersions AssetProductionSourceVersions `json:"source_versions"`
	Assets         []ProductionAsset             `json:"assets"`
	Review         AssetProductionReview         `json:"review"`
}

// AssetProductionDocumentID is the document id of a version.
func AssetProductionDocumentID(version int) string {
	return fmt.Sprintf("asset-production-v%d", version)
}

// AssetProductionFilePath is where a locked version keeps an asset's code,
// relative to /shared/{project_id}/.
func AssetProductionFilePath(version int, assetID string) string {
	return fmt.Sprintf("%s/v%d/%s.tsx", AssetProductionDir, version, assetID)
}

// AssetProductionPreviewPath is where a locked version keeps an asset's
// preview image, relative to /shared/{project_id}/.
func AssetProductionPreviewPath(version int, assetID string) string {
	return fmt.Sprintf("%s/v%d/%s.png", AssetProductionDir, version, assetID)
}

// ProductionCheckRequest is one asset of the body sent to rendering's
// production-check: every Part and state the code must have, and the view ×
// state cells the manifest declares. Pairs is left out for an asset that
// declares none (a manifest locked before views existed): rendering then does
// not check cells.
type ProductionCheckRequest struct {
	AssetID string          `json:"asset_id"`
	Parts   []string        `json:"parts"`
	States  []string        `json:"states"`
	Pairs   []ViewStatePair `json:"pairs,omitempty"`
}

// ProductionCheckResult is rendering's answer about one asset's stored code.
// When Found is false the other fields are empty.
type ProductionCheckResult struct {
	AssetID       string   `json:"asset_id"`
	Found         bool     `json:"found"`
	Version       int      `json:"version"`
	AssetStatus   string   `json:"asset_status"`
	CodeStatus    string   `json:"code_status"`
	StyleErrors   []string `json:"style_errors"`
	PartsMissing  []string `json:"parts_missing"`
	StatesMissing []string `json:"states_missing"`
	// PairsMissing are the declared view × state cells the code has no branch
	// for; a warning.
	PairsMissing []ViewStatePair `json:"pairs_missing"`
	// OwnBackground is true when the asset paints its own panel over (almost)
	// all of its box; Coverage is the opaque share of that box, 0..1. Coverage
	// is nil when rendering did not measure the asset (no kit sent, no code, or
	// code that fails), and then OwnBackground is false.
	OwnBackground bool     `json:"own_background"`
	Coverage      *float64 `json:"coverage"`
}

// hasCode reports whether rendering holds code for the asset.
func (r ProductionCheckResult) hasCode() bool {
	return r.Found && r.CodeStatus != RenderCodeNotDrawn
}

// AssetProductionSources are the locked inputs the document is built from: the
// pinned manifest and motion-spec, and the visual concept and storyboard at the
// versions they pin.
type AssetProductionSources struct {
	Manifest   AssetManifest
	Motion     MotionSpec
	Concept    Document
	Storyboard StoryboardDocument
}

// portrayal is the portrayal of the asset in the pinned storyboard, "" when
// it has none or the storyboard does not hold it.
func (s AssetProductionSources) portrayal(assetID string) string {
	for _, a := range s.Storyboard.Assets {
		if a.AssetID == assetID {
			return a.Portrayal
		}
	}
	return ""
}

// shotOrder is every shot id in story order: the storyboard's, then any shot
// only the motion-spec has.
func (s AssetProductionSources) shotOrder() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, sh := range s.Storyboard.Shots {
		if !seen[sh.ShotID] {
			seen[sh.ShotID] = true
			out = append(out, sh.ShotID)
		}
	}
	for _, sh := range s.Motion.Shots {
		if !seen[sh.ShotID] {
			seen[sh.ShotID] = true
			out = append(out, sh.ShotID)
		}
	}
	return out
}

// UsedIn is the shots that show the asset in the storyboard or move it in the
// motion-spec, in story order.
func (s AssetProductionSources) UsedIn(assetID string) []string {
	uses := map[string]bool{}
	for _, sh := range s.Storyboard.Shots {
		for _, r := range sh.AssetRefs {
			if r.AssetID == assetID {
				uses[sh.ShotID] = true
			}
		}
	}
	for _, sh := range s.Motion.Shots {
		for _, a := range sh.Actions {
			if a.TargetAssetID == assetID {
				uses[sh.ShotID] = true
			}
		}
	}
	out := []string{}
	for _, id := range s.shotOrder() {
		if uses[id] {
			out = append(out, id)
		}
	}
	return out
}

// RequiredStates is every state the asset's code must have, deduplicated in
// this order: the manifest's states, the motion-spec's to_state, the
// storyboard's asset_refs state. Empty states are skipped.
func (s AssetProductionSources) RequiredStates(a ManifestAsset) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(st string) {
		if st != "" && !seen[st] {
			seen[st] = true
			out = append(out, st)
		}
	}
	for _, st := range a.States {
		add(st.StateID)
	}
	for _, sh := range s.Motion.Shots {
		for _, act := range sh.Actions {
			if act.TargetAssetID == a.AssetID {
				add(act.ToState)
			}
		}
	}
	for _, sh := range s.Storyboard.Shots {
		for _, r := range sh.AssetRefs {
			if r.AssetID == a.AssetID {
				add(r.State)
			}
		}
	}
	return out
}

// ProductionCheckRequests is the body of rendering's production-check: one
// entry per manifest asset, in manifest order.
func ProductionCheckRequests(src AssetProductionSources) []ProductionCheckRequest {
	out := make([]ProductionCheckRequest, 0, len(src.Manifest.Assets))
	for _, a := range src.Manifest.Assets {
		req := ProductionCheckRequest{AssetID: a.AssetID, Parts: partNames(a), States: src.RequiredStates(a)}
		if pairs := a.Pairs(); len(pairs) > 0 {
			req.Pairs = pairs
		}
		out = append(out, req)
	}
	return out
}

func partNames(a ManifestAsset) []string {
	out := make([]string, 0, len(a.Parts))
	for _, p := range a.Parts {
		out = append(out, p.Name)
	}
	return out
}

func stateIDs(a ManifestAsset) []string {
	out := make([]string, 0, len(a.States))
	for _, s := range a.States {
		out = append(out, s.StateID)
	}
	return out
}

// AssetProductionBuild is what the screen and the lock build the document from.
type AssetProductionBuild struct {
	ProjectID   string
	Version     int
	Sources     AssetProductionSources
	Pinned      AssetProductionSourceVersions
	Latest      AssetProductionSourceVersions
	Results     map[string]ProductionCheckResult
	Completions map[string]*AssetCompletion
}

// BuildAssetProduction runs the checks and builds the draft document: assets
// in manifest order with their status and check boxes, empty file paths, no
// review yet. It returns the document and every check item.
func BuildAssetProduction(in AssetProductionBuild) (AssetProduction, []AssetProductionCheck) {
	checks := AssetProductionChecks(in)
	errs := assetErrorCodes(checks)
	doc := AssetProduction{SchemaVersion: AssetProductionSchemaVersion, ProjectID: in.ProjectID,
		DocumentID: AssetProductionDocumentID(in.Version), Status: AssetProductionInProgress, Version: in.Version,
		SourceVersions: in.Pinned, Assets: []ProductionAsset{},
		Review: AssetProductionReview{Reviewer: AssetProductionReviewer, Comments: []AssetProductionComment{}}}
	for _, a := range in.Sources.Manifest.Assets {
		res := in.Results[a.AssetID]
		pa := ProductionAsset{AssetID: a.AssetID, Name: a.Name, Type: a.Type, Format: AssetProductionFormat,
			Version: res.Version, Layers: partNames(a), States: stateIDs(a), UsedIn: in.Sources.UsedIn(a.AssetID),
			Completion: in.Completions[a.AssetID]}
		pa.Status = assetStatus(pa, errs[a.AssetID])
		pa.Checks = assetChecks(pa.Status, errs[a.AssetID], res.hasCode())
		doc.Assets = append(doc.Assets, pa)
	}
	return doc, checks
}

// assetStatus applies the status rule: errors → needs_fix; done at the
// current version → completed; otherwise not_started.
func assetStatus(a ProductionAsset, errs map[string]bool) string {
	switch {
	case len(errs) > 0:
		return AssetNeedsFix
	case a.Completion != nil && a.Completion.Version == a.Version:
		return AssetCompleted
	}
	return AssetNotStarted
}

func assetChecks(status string, errs map[string]bool, hasCode bool) AssetChecks {
	c := AssetChecks{VisualConcept: AssetCheckPending, LayerStructure: AssetCheckPassed, AnimationReady: AssetCheckPassed}
	switch {
	case errs[APStyle] || errs[APPalette]:
		c.VisualConcept = AssetCheckFailed
	case status == AssetCompleted:
		c.VisualConcept = AssetCheckPassed
	}
	switch {
	case errs[APPart]:
		c.LayerStructure = AssetCheckFailed
	case !hasCode:
		c.LayerStructure = AssetCheckPending
	}
	if errs[APState] || errs[APVersion] || errs[APMissing] {
		c.AnimationReady = AssetCheckFailed
	}
	return c
}

// LockAssetProduction turns a built draft into the locked document: status
// locked, the snapshot's file paths, the lock time and the remaining warnings
// as review comments.
func LockAssetProduction(doc AssetProduction, checks []AssetProductionCheck, lockedAt time.Time) AssetProduction {
	out := doc
	out.Status = AssetProductionLocked
	t := lockedAt
	out.LockedAt = &t
	out.Assets = make([]ProductionAsset, len(doc.Assets))
	for i, a := range doc.Assets {
		a.FilePath = AssetProductionFilePath(doc.Version, a.AssetID)
		a.PreviewPath = AssetProductionPreviewPath(doc.Version, a.AssetID)
		out.Assets[i] = a
	}
	comments := []AssetProductionComment{}
	for _, c := range checks {
		if c.Level == AssetProductionLevelWarn {
			comments = append(comments, AssetProductionComment{Code: c.Code, AssetID: c.AssetID, Text: c.Text})
		}
	}
	out.Review = AssetProductionReview{Reviewer: AssetProductionReviewer, ApprovedAt: &t, Comments: comments}
	return out
}

// DraftOf is the stored draft of a document: each asset's completion, in order.
func DraftOf(doc AssetProduction) AssetProductionDraft {
	d := AssetProductionDraft{Assets: make([]AssetCompletionRecord, 0, len(doc.Assets))}
	for _, a := range doc.Assets {
		d.Assets = append(d.Assets, AssetCompletionRecord{AssetID: a.AssetID, Completion: a.Completion})
	}
	return d
}

// SameAssetProduction reports whether a draft equals a locked version on what
// the lock compares: the input versions, and each asset's code version and
// completion (version and note).
func SameAssetProduction(draft, locked AssetProduction) bool {
	if draft.SourceVersions != locked.SourceVersions || len(draft.Assets) != len(locked.Assets) {
		return false
	}
	for i, a := range draft.Assets {
		b := locked.Assets[i]
		if a.AssetID != b.AssetID || a.Version != b.Version || !sameCompletion(a.Completion, b.Completion) {
			return false
		}
	}
	return true
}

func sameCompletion(a, b *AssetCompletion) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Version == b.Version && a.Note == b.Note && a.CompletedAt.Equal(b.CompletedAt)
}

// AssetProductionLockState is what decides whether the draft can be locked.
// RunBlocker is the reason the step cannot run ("" when the inputs are all
// locked and the animatic gate is passed). Previous is the latest locked
// version, nil when none.
type AssetProductionLockState struct {
	Draft      *AssetProduction
	RunBlocker string
	Checks     []AssetProductionCheck
	Previous   *AssetProduction
}

// AssetProductionLockBlockers lists every reason the draft cannot be locked;
// empty means it can. The second value is true when the only reason is that
// nothing changed since the previous lock.
func AssetProductionLockBlockers(s AssetProductionLockState) ([]string, bool) {
	out := []string{}
	if s.Draft == nil {
		return append(out, "Chưa có bản nháp asset-production."), false
	}
	if s.RunBlocker != "" {
		out = append(out, s.RunBlocker)
	}
	if n := AssetProductionErrorCount(s.Checks); n > 0 {
		out = append(out, fmt.Sprintf("Còn %s lỗi máy kiểm.", viCount(n)))
	}
	if s.Previous != nil && SameAssetProduction(*s.Draft, *s.Previous) {
		out = append(out, fmt.Sprintf("Không có thay đổi so với v%d.", s.Previous.Version))
		return out, len(out) == 1
	}
	return out, false
}
