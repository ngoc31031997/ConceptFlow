package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"visual/internal/domain"
)

// RunScopeMotion is the running-register scope of step 13; its keys are beat ids.
const RunScopeMotion = "motion"

// MotionRecord is one row of motion_spec_versions: the draft or a locked
// version. ParamIssues holds, by action id, why the AI's params of an action of
// the draft were dropped; it only names actions that still have no params. It
// also keeps, by shot, the staging build issues rendering found drawing the
// shot as it stands (domain.RecordShotBuildIssues).
type MotionRecord struct {
	ProjectID     string
	Version       int
	Status        string
	Doc           domain.MotionSpec
	InputRefs     domain.MotionInputRefs
	CreatorFields []string
	NextActionSeq int
	Revision      int
	Note          string
	LockedAt      *time.Time
	ParamIssues   map[string]string
}

// MotionStorePort keeps step 13's draft and locked versions in visual-db and
// reads the locked documents of steps 8, 9, 10 and 12.
type MotionStorePort interface {
	LatestConceptVersion(ctx context.Context, projectID string) (VersionRecord, error)
	// Version returns one locked visual concept, or domain.ErrNoVersion.
	Version(ctx context.Context, projectID string, version int) (VersionRecord, error)
	PlanVersion(ctx context.Context, projectID string, version int) (PlanVersionRecord, error)
	SequenceVersions(ctx context.Context, projectID string) ([]SequenceVersionRecord, error)
	SequenceVersion(ctx context.Context, projectID string, version int) (SequenceVersionRecord, error)
	ManifestVersions(ctx context.Context, projectID string) ([]ManifestVersionRecord, error)
	ManifestVersion(ctx context.Context, projectID string, version int) (ManifestVersionRecord, error)
	// MotionDraft returns the draft, or domain.ErrMotionNoDraft.
	MotionDraft(ctx context.Context, projectID string) (MotionRecord, error)
	// MotionVersions lists the locked versions, oldest first.
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	// MotionVersion returns one locked version, or domain.ErrNoVersion.
	MotionVersion(ctx context.Context, projectID string, version int) (MotionRecord, error)
	// InsertMotionDraft adds the draft; a second draft is domain.ErrMotionDraftExists.
	InsertMotionDraft(ctx context.Context, rec MotionRecord) error
	// SaveMotionDraft writes the draft if its revision is still rec.Revision and
	// returns the new revision; otherwise domain.ErrMotionDraftChanged.
	SaveMotionDraft(ctx context.Context, rec MotionRecord) (int, error)
	// LockMotionDraft turns the draft into a locked version if its revision is
	// still rec.Revision; otherwise domain.ErrMotionDraftChanged.
	LockMotionDraft(ctx context.Context, rec MotionRecord) error
	// MotionModel returns the video's model of step 13; "" is the step default.
	MotionModel(ctx context.Context, projectID string) (string, error)
	SetMotionModel(ctx context.Context, projectID, model string) error
}

// MotionRenderingPort reads the locked storyboards of step 11 from rendering.
type MotionRenderingPort interface {
	LatestStoryboard(ctx context.Context, projectID string) (StoryboardVersionRecord, error)
	StoryboardVersion(ctx context.Context, projectID string, version int) (StoryboardVersionRecord, error)
}

// ShotStillPort has rendering's shot builder check a shot's scene and draw one
// still of it; rendering writes nothing. No usable answer wraps
// ErrTimelineCheckFailed.
type ShotStillPort interface {
	ShotTimelineCheck(ctx context.Context, projectID string, req domain.ShotTimelineCheckRequest) (domain.ShotTimelineCheckResult, error)
}

// MotionSpecDesk is step 13 "Thiết kế chuyển động": it keeps the motion-spec
// draft over the pinned inputs, checks it with no AI, takes the Creator's edits
// and the AI's applied proposals, and locks versions. See ADR-0060.
type MotionSpecDesk struct {
	store     MotionStorePort
	rendering MotionRenderingPort
	authoring AuthoringInputPort
	stills    ShotStillPort
	kits      ProjectKitPort
	running   *runningSet
	now       func() time.Time

	// The AI side; unset until WithAI, and then the AI routes fail with
	// ErrLLMNotConfigured.
	llm       LLMPort
	prompts   PromptLibraryPort
	models    ModelCatalogPort
	maxTokens int
}

// NewMotionSpecDesk wires the desk. stills draws the first and last frame of each shot of
// a preview, with the video's drawing kit read from kits.
func NewMotionSpecDesk(store MotionStorePort, rendering MotionRenderingPort, authoring AuthoringInputPort, stills ShotStillPort, kits ProjectKitPort) *MotionSpecDesk {
	return &MotionSpecDesk{store: store, rendering: rendering, authoring: authoring, stills: stills, kits: kits, now: time.Now}
}

// WithRunRegistry shares the service's register of running AI commands.
func (d *MotionSpecDesk) WithRunRegistry(r *RunRegistry) *MotionSpecDesk {
	d.running = r.Scope(RunScopeMotion)
	return d
}

func (d *MotionSpecDesk) beatRunning(projectID, beat string) bool {
	return d.running != nil && d.running.has(projectID, beat)
}

func (d *MotionSpecDesk) beatBusy(projectID string, beats ...string) error {
	if d.running == nil {
		return nil
	}
	return d.running.busy(projectID, beats...)
}

// --- inputs ----------------------------------------------------------------------

// motionLatest is the latest locked version of every input, with the records
// already read so loading them again costs nothing.
type motionLatest struct {
	versions   domain.MotionSourceVersions
	missing    []domain.MotionInputName
	storyboard StoryboardVersionRecord
	script     domain.ScriptVersion
}

func (d *MotionSpecDesk) latest(ctx context.Context, projectID string) (*motionLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &motionLatest{missing: []domain.MotionInputName{}}
	miss := func(in domain.MotionInputName, err error, notLocked error) error {
		if errors.Is(err, notLocked) {
			l.missing = append(l.missing, in)
			return nil
		}
		return err
	}
	sb, err := d.rendering.LatestStoryboard(ctx, projectID)
	if err == nil {
		l.storyboard, l.versions.Storyboard = sb, sb.Version
	} else if err := miss(domain.MotionInputStoryboard, err, domain.ErrNoVersion); err != nil {
		return nil, err
	}
	manifests, err := d.store.ManifestVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(manifests); n > 0 {
		l.versions.AssetManifest = manifests[n-1].Version
	} else {
		l.missing = append(l.missing, domain.MotionInputAssetManifest)
	}
	cv, err := d.store.LatestConceptVersion(ctx, projectID)
	if err == nil {
		l.versions.VisualConcept = cv.Version
	} else if err := miss(domain.MotionInputVisualConcept, err, domain.ErrNoVersion); err != nil {
		return nil, err
	}
	seqs, err := d.store.SequenceVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(seqs); n > 0 {
		l.versions.VisualSequence, l.versions.VisualPlan = seqs[n-1].Version, seqs[n-1].PlanVersion
	} else {
		l.missing = append(l.missing, domain.MotionInputVisualSequence)
	}
	sv, err := d.authoring.LatestScriptVersion(ctx, projectID)
	if err == nil {
		l.script, l.versions.Script = sv, sv.Version
	} else if err := miss(domain.MotionInputScript, err, domain.ErrScriptNotLocked); err != nil {
		return nil, err
	}
	// Keep the screen order of the inputs in the missing list.
	order := map[domain.MotionInputName]int{}
	for i, in := range domain.MotionInputs {
		order[in] = i
	}
	sort.SliceStable(l.missing, func(i, j int) bool { return order[l.missing[i]] < order[l.missing[j]] })
	return l, nil
}

func (l *motionLatest) requireAll() error {
	if len(l.missing) > 0 {
		return &domain.MotionInputsMissingError{Missing: l.missing}
	}
	return nil
}

func decodeInput(raw []byte, out any, what string, version int) error {
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("đọc %s v%d: %w", what, version, err)
	}
	return nil
}

// sources reads every input at the version v pins. authoring-service serves
// only the latest locked script, so the lines always come from it.
func (d *MotionSpecDesk) sources(ctx context.Context, projectID string, v domain.MotionSourceVersions, l *motionLatest) (domain.MotionSources, error) {
	src := domain.MotionSources{Versions: v}
	sb := l.storyboard
	if sb.Version != v.Storyboard {
		var err error
		if sb, err = d.rendering.StoryboardVersion(ctx, projectID, v.Storyboard); err != nil {
			return src, err
		}
	}
	if err := decodeInput(sb.Document, &src.Storyboard, "storyboard", v.Storyboard); err != nil {
		return src, err
	}
	mv, err := d.store.ManifestVersion(ctx, projectID, v.AssetManifest)
	if err != nil {
		return src, err
	}
	if err := decodeInput(mv.Document, &src.Manifest, "asset-manifest", v.AssetManifest); err != nil {
		return src, err
	}
	cv, err := d.store.Version(ctx, projectID, v.VisualConcept)
	if err != nil {
		return src, err
	}
	if err := decodeInput(cv.Document, &src.Concept, "ngôn ngữ hình ảnh", v.VisualConcept); err != nil {
		return src, err
	}
	qv, err := d.store.SequenceVersion(ctx, projectID, v.VisualSequence)
	if err != nil {
		return src, err
	}
	if err := decodeInput(qv.Document, &src.Sequence, "chuỗi hình", v.VisualSequence); err != nil {
		return src, err
	}
	pv, err := d.store.PlanVersion(ctx, projectID, v.VisualPlan)
	if err != nil {
		return src, err
	}
	if err := decodeInput(pv.Document, &src.Plan, "kế hoạch hình", v.VisualPlan); err != nil {
		return src, err
	}
	script, err := domain.NewConceptInput(l.script, nil)
	if err != nil {
		return src, err
	}
	for _, b := range script.Beats {
		src.Lines = append(src.Lines, script.Lines[b.Key]...)
	}
	return src, nil
}

// --- the draft ------------------------------------------------------------------------

// draft returns the draft; with none it is domain.ErrMotionLocked when a version
// is locked, domain.ErrMotionNoDraft otherwise.
func (d *MotionSpecDesk) draft(ctx context.Context, projectID string) (MotionRecord, error) {
	rec, err := d.store.MotionDraft(ctx, projectID)
	if !errors.Is(err, domain.ErrMotionNoDraft) {
		return rec, err
	}
	versions, verr := d.store.MotionVersions(ctx, projectID)
	if verr != nil {
		return rec, verr
	}
	if len(versions) > 0 {
		return rec, domain.ErrMotionLocked
	}
	return rec, domain.ErrMotionNoDraft
}

// finish recomputes the machine part of the document from the pinned inputs
// and keeps only the param issues of actions that still have no params and
// the staging build issues of shots that did not change since drawn.
func finish(rec *MotionRecord, src domain.MotionSources) {
	rec.Doc.SourceVersions = rec.InputRefs.MotionSourceVersions
	rec.Doc.LinkTransitions()
	rec.Doc.Timing = domain.BuildMotionTiming(src, rec.Doc.Shots)
	if rec.InputRefs.Beats == nil {
		rec.InputRefs.Beats = map[string]domain.MotionBeatRef{}
	}
	if rec.CreatorFields == nil {
		rec.CreatorFields = []string{}
	}
	rec.ParamIssues = openParamIssues(rec.Doc, rec.ParamIssues, rec.InputRefs.MotionSourceVersions)
}

// openParamIssues is a copy of issues with only the actions of doc that still
// have no params and the staging build issues still recorded against their
// shot as it stands at the pinned versions v.
func openParamIssues(doc domain.MotionSpec, issues map[string]string, v domain.MotionSourceVersions) map[string]string {
	out := map[string]string{}
	if len(issues) == 0 {
		return out
	}
	for _, s := range doc.Shots {
		if found := domain.ShotBuildIssues(issues, s, v); len(found) > 0 {
			out = domain.RecordShotBuildIssues(out, s, v, found)
		}
		for _, a := range s.Actions {
			if why, ok := issues[a.ActionID]; ok && !a.HasParams() {
				out[a.ActionID] = why
			}
		}
	}
	return out
}

// checkInput is what the checks read for the draft rec over the pinned inputs.
func checkInput(rec MotionRecord, src domain.MotionSources, latest domain.MotionSourceVersions) domain.MotionCheckInput {
	return domain.MotionCheckInput{Sources: src, Doc: rec.Doc, Refs: rec.InputRefs, Latest: latest, ParamIssues: rec.ParamIssues}
}

func (d *MotionSpecDesk) save(ctx context.Context, rec MotionRecord, src domain.MotionSources) error {
	finish(&rec, src)
	_, err := d.store.SaveMotionDraft(ctx, rec)
	return err
}

// --- the screen -----------------------------------------------------------------------

// MotionInputView is one input box of the screen.
type MotionInputView struct {
	Input         domain.MotionInputName `json:"input"`
	File          string                 `json:"file"`
	Step          int                    `json:"step"`
	Version       int                    `json:"version"`
	LatestVersion int                    `json:"latest_version"`
	State         string                 `json:"state"`
}

// MotionShotView is one shot with the Creator's fields and its findings.
type MotionShotView struct {
	domain.MotionShot
	CreatorFields []string             `json:"creator_fields"`
	Checks        []domain.MotionCheck `json:"checks"`
	// ShotAssetIDs are the assets the storyboard puts in this shot, the ones its
	// actions may move (MS-ASSET-REF); empty on a locked version shown read-only.
	ShotAssetIDs []string `json:"shot_asset_ids"`
}

// MotionBeatView is one beat of the screen: empty, applied, stale or running.
type MotionBeatView struct {
	BeatID string           `json:"beat_id"`
	State  string           `json:"state"`
	Shots  []MotionShotView `json:"shots"`
}

// MotionVersionView is one locked version in the history.
type MotionVersionView struct {
	Version  int        `json:"version"`
	Note     string     `json:"note"`
	LockedAt *time.Time `json:"locked_at"`
}

// MotionState is the whole screen of step 13.
type MotionState struct {
	Inputs        []MotionInputView    `json:"inputs"`
	CanRun        bool                 `json:"can_run"`
	RunBlocker    string               `json:"run_blocker"`
	Status        string               `json:"status"`
	Version       int                  `json:"version"`
	Revision      int                  `json:"revision"`
	Beats         []MotionBeatView     `json:"beats"`
	Timing        *domain.MotionTiming `json:"timing"`
	Checks        []domain.MotionCheck `json:"checks"`
	ErrorCount    int                  `json:"error_count"`
	WarningCount  int                  `json:"warning_count"`
	Blockers      []string             `json:"blockers"`
	CanLock       bool                 `json:"can_lock"`
	LockedVersion int                  `json:"locked_version"`
	LockedAt      *time.Time           `json:"locked_at"`
	Versions      []MotionVersionView  `json:"versions"`
	// Model is the model the video's step 13 runs on; "" is the step default.
	Model        string        `json:"model"`
	DefaultModel string        `json:"default_model"`
	Models       []ModelOption `json:"models"`

	nothingNew bool
}

// Beat states of the screen.
const (
	MotionBeatEmpty   = "empty"
	MotionBeatApplied = "applied"
	MotionBeatStale   = "stale"
	MotionBeatRunning = "running"
)

// Screen statuses.
const (
	MotionStatusEmpty  = "empty"
	MotionStatusDraft  = "draft"
	MotionStatusLocked = "locked"
)

// State returns the screen.
func (d *MotionSpecDesk) State(ctx context.Context, projectID string) (*MotionState, error) {
	st, err := d.screen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return d.withModels(ctx, projectID, st)
}

func (d *MotionSpecDesk) screen(ctx context.Context, projectID string) (*MotionState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &MotionState{Inputs: []MotionInputView{}, Beats: []MotionBeatView{}, Checks: []domain.MotionCheck{},
		Blockers: []string{}, Versions: []MotionVersionView{}, Status: MotionStatusEmpty}
	for _, v := range versions {
		st.Versions = append(st.Versions, MotionVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt})
	}
	var latestLocked *MotionRecord
	if n := len(versions); n > 0 {
		rec, err := d.store.MotionVersion(ctx, projectID, versions[n-1].Version)
		if err != nil {
			return nil, err
		}
		latestLocked = &rec
		st.LockedVersion, st.LockedAt = rec.Version, rec.LockedAt
	}
	draft, err := d.store.MotionDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrMotionNoDraft) {
		return nil, err
	}
	missing := map[domain.MotionInputName]bool{}
	for _, in := range l.missing {
		missing[in] = true
	}
	shown := l.versions
	if hasDraft {
		shown = draft.InputRefs.MotionSourceVersions
	} else if latestLocked != nil {
		shown = latestLocked.InputRefs.MotionSourceVersions
	}
	stale := false
	for _, in := range domain.MotionInputs {
		v := MotionInputView{Input: in, File: domain.MotionInputFiles[in], Step: domain.MotionInputSteps[in],
			Version: shown.Of(in), LatestVersion: l.versions.Of(in), State: "locked"}
		switch {
		case missing[in]:
			v.State = "missing"
		case v.Version != v.LatestVersion:
			v.State = "stale"
			stale = true
		}
		st.Inputs = append(st.Inputs, v)
	}
	switch {
	case len(l.missing) > 0:
		st.RunBlocker = (&domain.MotionInputsMissingError{Missing: l.missing}).Error()
	case hasDraft && stale:
		st.RunBlocker = domain.ErrMotionInputsOutdated.Error()
	case !hasDraft && latestLocked != nil:
		st.RunBlocker = domain.ErrMotionLocked.Error()
	}
	st.CanRun = st.RunBlocker == ""

	if !hasDraft {
		st.Blockers = append(st.Blockers, "Chưa có bản nháp motion-spec.")
		if latestLocked != nil {
			st.Status, st.Version = MotionStatusLocked, latestLocked.Version
			st.Beats = beatViews(latestLocked.Doc, nil, nil, nil, func(string) string { return MotionBeatApplied })
			t := latestLocked.Doc.Timing
			st.Timing = &t
		}
		return st, nil
	}
	st.Status, st.Version, st.Revision = MotionStatusDraft, draft.Version, draft.Revision
	src, err := d.sources(ctx, projectID, draft.InputRefs.MotionSourceVersions, l)
	if err != nil {
		return nil, err
	}
	finish(&draft, src)
	st.Checks = domain.MotionChecks(checkInput(draft, src, l.versions))
	st.ErrorCount = domain.MotionErrorCount(st.Checks)
	st.WarningCount = len(st.Checks) - st.ErrorCount
	timing := draft.Doc.Timing
	st.Timing = &timing
	beatState := func(beat string) string {
		switch ref, ok := draft.InputRefs.Beats[beat]; {
		case d.beatRunning(projectID, beat):
			return MotionBeatRunning
		case !beatHasMotion(draft.Doc, beat):
			return MotionBeatEmpty
		case ok && ref.Hash != src.BeatHash(beat):
			return MotionBeatStale
		}
		return MotionBeatApplied
	}
	st.Beats = beatViews(draft.Doc, storyboardAssetIDs(src), draft.CreatorFields, st.Checks, beatState)

	if len(l.missing) > 0 {
		st.Blockers = append(st.Blockers, st.RunBlocker)
	}
	if st.ErrorCount > 0 {
		st.Blockers = append(st.Blockers, fmt.Sprintf("Còn %d lỗi máy kiểm.", st.ErrorCount))
	}
	for _, b := range st.Beats {
		if b.State == MotionBeatRunning {
			st.Blockers = append(st.Blockers, fmt.Sprintf("Beat %s đang chạy AI.", b.BeatID))
		}
	}
	if latestLocked != nil && sameMotionContent(latestLocked.Doc, draft.Doc) {
		st.nothingNew = true
		st.Blockers = append(st.Blockers, fmt.Sprintf("Không có thay đổi so với v%d.", latestLocked.Version))
	}
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

func beatHasMotion(doc domain.MotionSpec, beat string) bool {
	for _, i := range doc.BeatShots(beat) {
		if doc.Shots[i].HasMotion() {
			return true
		}
	}
	return false
}

// storyboardAssetIDs maps each storyboard shot to the ids of the assets it holds.
func storyboardAssetIDs(src domain.MotionSources) map[string][]string {
	out := map[string][]string{}
	for _, sb := range src.Storyboard.Shots {
		ids := make([]string, 0, len(sb.AssetRefs))
		for _, r := range sb.AssetRefs {
			ids = append(ids, r.AssetID)
		}
		out[sb.ShotID] = ids
	}
	return out
}

func beatViews(doc domain.MotionSpec, shotAssets map[string][]string, creatorFields []string, checks []domain.MotionCheck, state func(string) string) []MotionBeatView {
	perShot := map[string][]domain.MotionCheck{}
	for _, c := range checks {
		if c.ShotID != "" {
			perShot[c.ShotID] = append(perShot[c.ShotID], c)
		}
	}
	fields := map[string][]string{}
	for _, p := range creatorFields {
		if i := strings.IndexByte(p, '.'); i > 0 {
			fields[p[:i]] = append(fields[p[:i]], p[i+1:])
		}
	}
	out := []MotionBeatView{}
	for _, b := range doc.BeatIDs() {
		bv := MotionBeatView{BeatID: b, State: state(b), Shots: []MotionShotView{}}
		for _, i := range doc.BeatShots(b) {
			s := doc.Shots[i]
			sv := MotionShotView{MotionShot: s, CreatorFields: fields[s.ShotID], Checks: perShot[s.ShotID], ShotAssetIDs: shotAssets[s.ShotID]}
			if sv.CreatorFields == nil {
				sv.CreatorFields = []string{}
			}
			if sv.Checks == nil {
				sv.Checks = []domain.MotionCheck{}
			}
			if sv.ShotAssetIDs == nil {
				sv.ShotAssetIDs = []string{}
			}
			bv.Shots = append(bv.Shots, sv)
		}
		out = append(out, bv)
	}
	return out
}

// sameMotionContent reports whether two documents pin the same inputs and hold
// the same shots.
func sameMotionContent(a, b domain.MotionSpec) bool {
	ka, errA := json.Marshal(struct {
		V domain.MotionSourceVersions
		S []domain.MotionShot
	}{a.SourceVersions, a.Shots})
	kb, errB := json.Marshal(struct {
		V domain.MotionSourceVersions
		S []domain.MotionShot
	}{b.SourceVersions, b.Shots})
	return errA == nil && errB == nil && bytes.Equal(ka, kb)
}

// --- commands -------------------------------------------------------------------------

// Refresh pins every input to its latest locked version and lays the shots out
// as the new storyboard has them, keeping the AI's and the Creator's data of
// every shot still there. With no version at all it creates draft v1. A missing
// input is a *domain.MotionInputsMissingError; with no draft and a locked
// version it is domain.ErrMotionLocked.
func (d *MotionSpecDesk) Refresh(ctx context.Context, projectID string) (*MotionState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := l.requireAll(); err != nil {
		return nil, err
	}
	rec, err := d.draft(ctx, projectID)
	creating := errors.Is(err, domain.ErrMotionNoDraft)
	if err != nil && !creating {
		return nil, err
	}
	src, err := d.sources(ctx, projectID, l.versions, l)
	if err != nil {
		return nil, err
	}
	if creating {
		rec = MotionRecord{ProjectID: projectID, Version: 1, Status: domain.MotionRowDraft, Doc: domain.NewMotionSpec(projectID, 1),
			CreatorFields: []string{}, NextActionSeq: 1}
	}
	rec.InputRefs.MotionSourceVersions = l.versions
	rec.Doc.Shots = domain.BuildMotionShots(src, rec.Doc.Shots)
	present := map[string]bool{}
	for _, s := range rec.Doc.Shots {
		present[s.ShotID] = true
	}
	kept := []string{}
	for _, p := range rec.CreatorFields {
		if i := strings.IndexByte(p, '.'); i > 0 && present[p[:i]] {
			kept = append(kept, p)
		}
	}
	rec.CreatorFields = kept
	beats := map[string]bool{}
	for _, b := range rec.Doc.BeatIDs() {
		beats[b] = true
	}
	for b := range rec.InputRefs.Beats {
		if !beats[b] {
			delete(rec.InputRefs.Beats, b)
		}
	}
	finish(&rec, src)
	if creating {
		if err := d.store.InsertMotionDraft(ctx, rec); err != nil {
			return nil, err
		}
	} else if _, err := d.store.SaveMotionDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// MotionInputChange is one input whose latest locked version differs from the pinned one.
type MotionInputChange struct {
	Input domain.MotionInputName `json:"input"`
	From  int                    `json:"from"`
	To    int                    `json:"to"`
}

// MotionUnitRetimed is a unit whose durations from step 9 differ in the new plan.
type MotionUnitRetimed struct {
	UnitID            string  `json:"unit_id"`
	FromPlannedS      float64 `json:"from_planned_s"`
	ToPlannedS        float64 `json:"to_planned_s"`
	FromNarrationMinS float64 `json:"from_narration_min_s"`
	ToNarrationMinS   float64 `json:"to_narration_min_s"`
}

// MotionImpact is what using the latest inputs would change.
type MotionImpact struct {
	Changes      []MotionInputChange `json:"changes"`
	Beats        []string            `json:"beats"`
	ShotsAdded   []string            `json:"shots_added"`
	ShotsRemoved []string            `json:"shots_removed"`
	UnitsRetimed []MotionUnitRetimed `json:"units_retimed"`
}

// Impact tells what a refresh would change: the inputs, the beats whose hash
// moves, the shots added and removed and the units step 9 retimed.
func (d *MotionSpecDesk) Impact(ctx context.Context, projectID string) (*MotionImpact, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := l.requireAll(); err != nil {
		return nil, err
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	pinned := rec.InputRefs.MotionSourceVersions
	out := &MotionImpact{Changes: []MotionInputChange{}, Beats: []string{}, ShotsAdded: []string{}, ShotsRemoved: []string{}, UnitsRetimed: []MotionUnitRetimed{}}
	for _, in := range pinned.Changed(l.versions) {
		out.Changes = append(out.Changes, MotionInputChange{Input: in, From: pinned.Of(in), To: l.versions.Of(in)})
	}
	if len(out.Changes) == 0 {
		return out, nil
	}
	oldSrc, err := d.sources(ctx, projectID, pinned, l)
	if err != nil {
		return nil, err
	}
	newSrc, err := d.sources(ctx, projectID, l.versions, l)
	if err != nil {
		return nil, err
	}
	for _, b := range newSrc.BeatIDs() {
		if ref, ok := rec.InputRefs.Beats[b]; ok && ref.Hash != newSrc.BeatHash(b) {
			out.Beats = append(out.Beats, b)
		}
	}
	oldShots, newShots := map[string]bool{}, map[string]bool{}
	for _, s := range oldSrc.Storyboard.Shots {
		oldShots[s.ShotID] = true
	}
	for _, s := range newSrc.Storyboard.Shots {
		newShots[s.ShotID] = true
		if !oldShots[s.ShotID] {
			out.ShotsAdded = append(out.ShotsAdded, s.ShotID)
		}
	}
	for _, s := range oldSrc.Storyboard.Shots {
		if !newShots[s.ShotID] {
			out.ShotsRemoved = append(out.ShotsRemoved, s.ShotID)
		}
	}
	oldUnits := map[string]domain.DocumentDuration{}
	for _, u := range oldSrc.Plan.Units {
		oldUnits[u.UnitID] = u.Duration
	}
	for _, u := range newSrc.Plan.Units {
		o, ok := oldUnits[u.UnitID]
		if !ok || o.PlannedS != u.Duration.PlannedS || o.NarrationMinS != u.Duration.NarrationMinS {
			out.UnitsRetimed = append(out.UnitsRetimed, MotionUnitRetimed{UnitID: u.UnitID, FromPlannedS: o.PlannedS, ToPlannedS: u.Duration.PlannedS,
				FromNarrationMinS: o.NarrationMinS, ToNarrationMinS: u.Duration.NarrationMinS})
		}
	}
	return out, nil
}

// pinnedDraft reads the draft and its pinned inputs.
func (d *MotionSpecDesk) pinnedDraft(ctx context.Context, projectID string) (MotionRecord, domain.MotionSources, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return MotionRecord{}, domain.MotionSources{}, err
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return MotionRecord{}, domain.MotionSources{}, err
	}
	if l.script.Version == 0 {
		return MotionRecord{}, domain.MotionSources{}, &domain.MotionInputsMissingError{Missing: l.missing}
	}
	src, err := d.sources(ctx, projectID, rec.InputRefs.MotionSourceVersions, l)
	if err != nil {
		return MotionRecord{}, domain.MotionSources{}, err
	}
	finish(&rec, src)
	return rec, src, nil
}

// ConfirmBeat records that the Creator checked a stale beat still fits: the
// beat takes the hash of its inputs now.
func (d *MotionSpecDesk) ConfirmBeat(ctx context.Context, projectID, beat string) (*MotionState, error) {
	rec, src, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(rec.Doc.BeatShots(beat)) == 0 {
		return nil, domain.ErrUnknownMotionBeat
	}
	if !beatHasMotion(rec.Doc, beat) {
		return nil, domain.ErrBeatHasNoMotion
	}
	if err := d.beatBusy(projectID, beat); err != nil {
		return nil, err
	}
	rec.InputRefs.Beats[beat] = domain.MotionBeatRef{Hash: src.BeatHash(beat), WrittenAt: d.now().UTC()}
	if err := d.save(ctx, rec, src); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// UpdateShot writes the Creator's edit of a shot. Each field sent replaces the
// stored one and becomes the Creator's; a beat with no hash yet takes the hash
// of its inputs now. Params and extra placements are checked with the step 16
// timeline rules against the pinned asset-manifest; breaking them is
// domain.ErrInvalidEdit.
func (d *MotionSpecDesk) UpdateShot(ctx context.Context, projectID, shotID string, edit domain.ShotEdit) (*MotionState, error) {
	rec, src, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	i := rec.Doc.Shot(shotID)
	if i < 0 {
		return nil, domain.ErrUnknownShot
	}
	beat := rec.Doc.Shots[i].BeatID
	if err := d.beatBusy(projectID, beat); err != nil {
		return nil, err
	}
	shot, fields, next, err := domain.ApplyShotEdit(rec.Doc.Shots[i], edit, rec.NextActionSeq)
	if err != nil {
		return nil, err
	}
	views, states := src.AssetViewsAndStates()
	if err := domain.ValidateShotStaging(shot, views, states); err != nil {
		return nil, err
	}
	rec.Doc.Shots[i], rec.NextActionSeq = shot, next
	rec.CreatorFields = addCreatorFields(rec.CreatorFields, shotID, fields)
	if _, ok := rec.InputRefs.Beats[beat]; !ok {
		rec.InputRefs.Beats[beat] = domain.MotionBeatRef{Hash: src.BeatHash(beat), WrittenAt: d.now().UTC()}
	}
	if err := d.save(ctx, rec, src); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

func addCreatorFields(list []string, shotID string, fields []string) []string {
	have := map[string]bool{}
	for _, p := range list {
		have[p] = true
	}
	for _, f := range fields {
		p := domain.CreatorFieldPath(shotID, f)
		if !have[p] {
			have[p] = true
			list = append(list, p)
		}
	}
	sort.Strings(list)
	return list
}

// MotionBeatPreview is what applying the AI's proposal for a beat would store:
// the merged shots, the checks of the beat's shots, the Creator's fields it
// keeps (a beat run) or replaces (a shot fix), by shot id, the param issues of
// the shots' actions, the first and last frame of each shot (Stills; an AI run that
// stores at once or applies a preview draws none) and the draft revision the
// preview was made on.
type MotionBeatPreview struct {
	BeatID          string               `json:"beat_id"`
	Shots           []domain.MotionShot  `json:"shots"`
	Checks          []domain.MotionCheck `json:"checks"`
	CreatorKept     map[string][]string  `json:"creator_kept"`
	CreatorReplaced map[string][]string  `json:"creator_replaced,omitempty"`
	ParamIssues     map[string]string    `json:"param_issues"`
	Stills          []MotionShotStill    `json:"stills"`
	Revision        int                  `json:"revision"`
}

// newMotionPreview is the preview of the shots at idx of the merged draft,
// with the checks for which keep holds.
func newMotionPreview(merged MotionRecord, beat string, idx []int, checks []domain.MotionCheck, keep func(domain.MotionCheck) bool, revision int) *MotionBeatPreview {
	out := &MotionBeatPreview{BeatID: beat, Shots: []domain.MotionShot{}, Checks: []domain.MotionCheck{}, CreatorKept: map[string][]string{},
		ParamIssues: map[string]string{}, Stills: []MotionShotStill{}, Revision: revision}
	for _, i := range idx {
		s := merged.Doc.Shots[i]
		out.Shots = append(out.Shots, s)
		for _, a := range s.Actions {
			if why, ok := merged.ParamIssues[a.ActionID]; ok {
				out.ParamIssues[a.ActionID] = why
			}
		}
	}
	for _, c := range checks {
		if keep(c) {
			out.Checks = append(out.Checks, c)
		}
	}
	return out
}

// mergeBeat merges the proposals into a copy of the draft.
func (d *MotionSpecDesk) mergeBeat(rec MotionRecord, src domain.MotionSources, beat string, proposals []domain.MotionProposal) (MotionRecord, map[string][]string, error) {
	idx := rec.Doc.BeatShots(beat)
	if len(idx) == 0 {
		return rec, nil, domain.ErrUnknownMotionBeat
	}
	byID := map[string]domain.MotionProposal{}
	for _, p := range proposals {
		if _, dup := byID[p.ShotID]; dup {
			return rec, nil, fmt.Errorf("%w: %s có hai lần", domain.ErrInvalidEdit, p.ShotID)
		}
		byID[p.ShotID] = p
	}
	if len(byID) != len(idx) {
		return rec, nil, fmt.Errorf("%w: đề xuất phải có đúng các shot của beat %s", domain.ErrInvalidEdit, beat)
	}
	rec, kept, err := mergeShots(rec, src, idx, byID)
	if err != nil {
		return rec, nil, err
	}
	rec.InputRefs.Beats = copyBeatRefs(rec.InputRefs.Beats)
	rec.InputRefs.Beats[beat] = domain.MotionBeatRef{Hash: src.BeatHash(beat), WrittenAt: d.now().UTC()}
	finish(&rec, src)
	return rec, kept, nil
}

// mergeShots merges into a copy of the draft's shots the proposal of each shot
// at idx, keeping the fields the Creator edited, and returns the kept fields by
// shot id. The param issues of the proposals join a copy of the draft's. A
// merged shot whose params or extra placements break the step 16 timeline
// rules at the pinned asset-manifest is domain.ErrInvalidEdit.
func mergeShots(rec MotionRecord, src domain.MotionSources, idx []int, byID map[string]domain.MotionProposal) (MotionRecord, map[string][]string, error) {
	creator := map[string]map[string]bool{}
	for _, p := range rec.CreatorFields {
		if i := strings.IndexByte(p, '.'); i > 0 {
			if creator[p[:i]] == nil {
				creator[p[:i]] = map[string]bool{}
			}
			creator[p[:i]][p[i+1:]] = true
		}
	}
	shots := append([]domain.MotionShot{}, rec.Doc.Shots...)
	issues := map[string]string{}
	for id, why := range rec.ParamIssues {
		issues[id] = why
	}
	views, states := src.AssetViewsAndStates()
	kept := map[string][]string{}
	next := rec.NextActionSeq
	for _, i := range idx {
		p, ok := byID[shots[i].ShotID]
		if !ok {
			return rec, nil, fmt.Errorf("%w: đề xuất thiếu %s", domain.ErrInvalidEdit, shots[i].ShotID)
		}
		merged, k, dropped, n, err := domain.MergeProposal(shots[i], p, creator[shots[i].ShotID], next)
		if err != nil {
			return rec, nil, fmt.Errorf("%s: %w", shots[i].ShotID, err)
		}
		if err := domain.ValidateShotStaging(merged, views, states); err != nil {
			return rec, nil, fmt.Errorf("%s: %w", shots[i].ShotID, err)
		}
		for id, why := range dropped {
			issues[id] = why
		}
		shots[i], next = merged, n
		kept[merged.ShotID] = k
	}
	rec.Doc.Shots, rec.NextActionSeq, rec.ParamIssues = shots, next, issues
	return rec, kept, nil
}

func copyBeatRefs(m map[string]domain.MotionBeatRef) map[string]domain.MotionBeatRef {
	out := make(map[string]domain.MotionBeatRef, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// PreviewBeat merges the AI's proposal for the beat's shots into the draft
// without storing it, and draws the first and last frame of each of the beat's shots. A
// proposal that is not exactly the beat's shots, carries an action id or
// breaks the format is domain.ErrInvalidEdit.
func (d *MotionSpecDesk) PreviewBeat(ctx context.Context, projectID, beat string, proposals []domain.MotionProposal) (*MotionBeatPreview, error) {
	return d.previewBeat(ctx, projectID, beat, proposals, true)
}

// previewBeat is PreviewBeat; the stills are drawn only when withStills holds.
func (d *MotionSpecDesk) previewBeat(ctx context.Context, projectID, beat string, proposals []domain.MotionProposal, withStills bool) (*MotionBeatPreview, error) {
	rec, src, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	merged, kept, err := d.mergeBeat(rec, src, beat, proposals)
	if err != nil {
		return nil, err
	}
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	idx := merged.Doc.BeatShots(beat)
	var stills []MotionShotStill
	if withStills {
		if stills, err = d.drawAndRecordStills(ctx, projectID, src, &merged, idx); err != nil {
			return nil, err
		}
	}
	checks := domain.MotionChecks(checkInput(merged, src, l.versions))
	out := newMotionPreview(merged, beat, idx, checks, func(c domain.MotionCheck) bool { return c.BeatID == beat }, rec.Revision)
	out.CreatorKept = kept
	if withStills {
		out.Stills = stills
	}
	return out, nil
}

// ApplyBeat stores the AI's proposal for the beat's shots, merged as
// PreviewBeat shows it, and gives the beat the hash of its inputs now. Under a
// paste run it also keeps the staging build issues the applied preview's
// stills found (recordPreviewedStills). When the
// draft changed after the preview (revision differs) nothing is written and it
// is domain.ErrMotionShotChanged.
func (d *MotionSpecDesk) ApplyBeat(ctx context.Context, projectID, beat string, proposals []domain.MotionProposal, revision int) (*MotionState, error) {
	rec, src, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != revision {
		return nil, domain.ErrMotionShotChanged
	}
	merged, _, err := d.mergeBeat(rec, src, beat, proposals)
	if err != nil {
		return nil, err
	}
	if err := recordPreviewedStills(ctx, &merged); err != nil {
		return nil, err
	}
	if _, err := d.store.SaveMotionDraft(ctx, merged); errors.Is(err, domain.ErrMotionDraftChanged) {
		return nil, domain.ErrMotionShotChanged
	} else if err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Lock turns the draft into a locked version: the warnings still open go into
// review.comments. It is a *domain.MotionLockError naming every blocker, or
// domain.ErrNothingToLock when the draft is the latest locked version.
func (d *MotionSpecDesk) Lock(ctx context.Context, projectID, note string) (*MotionState, error) {
	st, err := d.screen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.Status != MotionStatusDraft {
		if st.Status == MotionStatusLocked {
			return nil, domain.ErrMotionLocked
		}
		return nil, domain.ErrMotionNoDraft
	}
	if !st.CanLock {
		if st.nothingNew && len(st.Blockers) == 1 {
			return nil, domain.ErrNothingToLock
		}
		return nil, &domain.MotionLockError{Blockers: st.Blockers}
	}
	rec, src, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != st.Revision {
		return nil, domain.ErrMotionDraftChanged
	}
	note = strings.TrimSpace(note)
	if r := []rune(note); len(r) > MaxLockNoteRunes {
		note = string(r[:MaxLockNoteRunes])
	}
	if note == "" {
		note = "Chốt lần đầu"
		if st.LockedVersion > 0 {
			note = fmt.Sprintf("Chốt lại từ storyboard v%d", src.Versions.Storyboard)
		}
	}
	at := d.now().UTC()
	rec.Note, rec.LockedAt = note, &at
	rec.Doc.Status, rec.Doc.LockedAt = domain.MotionDocLocked, &at
	rec.Doc.Review = domain.MotionReview{Reviewer: domain.MotionReviewer, ApprovedAt: &at, Comments: []domain.MotionComment{}}
	for _, c := range st.Checks {
		if c.Level == domain.MotionLevelWarn {
			rec.Doc.Review.Comments = append(rec.Doc.Review.Comments, domain.MotionComment{Code: c.Code, ShotID: c.ShotID, Text: c.Text})
		}
	}
	if err := d.store.LockMotionDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Unlock opens draft version+1 as a copy of the latest locked version, in the
// current schema version (a "1.0" version reads with params {} and
// extra_placements [], MotionSpec.UnmarshalJSON). It is
// domain.ErrMotionDraftExists with a draft, domain.ErrMotionNotLocked with no
// locked version.
func (d *MotionSpecDesk) Unlock(ctx context.Context, projectID string) (*MotionState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.MotionDraft(ctx, projectID); err == nil {
		return nil, domain.ErrMotionDraftExists
	} else if !errors.Is(err, domain.ErrMotionNoDraft) {
		return nil, err
	}
	versions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrMotionNotLocked
	}
	rec, err := d.store.MotionVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	rec.Version++
	rec.Status, rec.Note, rec.LockedAt, rec.Revision, rec.ParamIssues = domain.MotionRowDraft, "", nil, 0, map[string]string{}
	rec.Doc.SchemaVersion = domain.MotionSchemaVersion
	rec.Doc.Version, rec.Doc.DocumentID, rec.Doc.Status, rec.Doc.LockedAt = rec.Version, domain.MotionDocumentID(rec.Version), domain.MotionDocInReview, nil
	rec.Doc.Review = domain.MotionReview{Reviewer: domain.MotionReviewer, Comments: []domain.MotionComment{}}
	if err := d.store.InsertMotionDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// MotionVersionDetail is one stored version with its document.
type MotionVersionDetail struct {
	Version   int                    `json:"version"`
	Status    string                 `json:"status"`
	Note      string                 `json:"note"`
	LockedAt  *time.Time             `json:"locked_at"`
	InputRefs domain.MotionInputRefs `json:"input_refs"`
	Document  domain.MotionSpec      `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *MotionSpecDesk) Version(ctx context.Context, projectID string, version int) (MotionVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return MotionVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.MotionVersion(ctx, projectID, version)
	if err != nil {
		return MotionVersionDetail{}, err
	}
	return MotionVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt, InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns motion-spec.json: the draft when draft is set, locked
// version n when n > 0, the latest locked version otherwise. Nothing there is
// domain.ErrNoVersion.
func (d *MotionSpecDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.MotionSpec, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.MotionSpec{}, ErrNoProjectID
	}
	if draft {
		rec, err := d.store.MotionDraft(ctx, projectID)
		if errors.Is(err, domain.ErrMotionNoDraft) {
			return domain.MotionSpec{}, domain.ErrNoVersion
		}
		return rec.Doc, err
	}
	if n <= 0 {
		versions, err := d.store.MotionVersions(ctx, projectID)
		if err != nil {
			return domain.MotionSpec{}, err
		}
		if len(versions) == 0 {
			return domain.MotionSpec{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.MotionVersion(ctx, projectID, n)
	return rec.Doc, err
}
