package application

import (
	"context"
	"errors"
	"path"
	"strings"
	"time"

	"visual/internal/domain"
)

// RunScopeShotReview is the running-register scope of step 17; its keys are shot ids.
const RunScopeShotReview = "shot_review"

// shotReviewWriteAttempts bounds how often a measurement is written again when
// the Creator wrote the draft while the shot was being measured.
const shotReviewWriteAttempts = 3

// ShotReviewRecord is one row of shot_review_versions. A draft row carries
// Draft (the shots and issues); a locked row carries Doc, the whole
// shot-review.json. ApprovedCount is filled by the version listing only.
type ShotReviewRecord struct {
	ProjectID     string
	Version       int
	Status        string
	Draft         domain.ShotReviewDraft
	Doc           domain.ShotReview
	InputRefs     domain.ShotReviewSourceVersions
	NextIssueSeq  int
	Revision      int
	Note          string
	LockedAt      *time.Time
	ApprovedCount int
}

// ShotReviewStorePort keeps step 17's versions in visual-db and reads the
// locked documents of steps 13, 15 and 16.
type ShotReviewStorePort interface {
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	MotionVersion(ctx context.Context, projectID string, version int) (MotionRecord, error)
	ProductionVersions(ctx context.Context, projectID string) ([]AssetProductionRecord, error)
	AnimationVersions(ctx context.Context, projectID string) ([]AnimationProductionRecord, error)
	AnimationVersion(ctx context.Context, projectID string, version int) (AnimationProductionRecord, error)
	// ShotReviewDraft returns the draft, or domain.ErrShotReviewNoDraft.
	ShotReviewDraft(ctx context.Context, projectID string) (ShotReviewRecord, error)
	// ShotReviewVersions lists the locked versions without documents, with
	// their approved shot counts, oldest first.
	ShotReviewVersions(ctx context.Context, projectID string) ([]ShotReviewRecord, error)
	// ShotReviewVersion returns one locked version, or domain.ErrNoVersion.
	ShotReviewVersion(ctx context.Context, projectID string, version int) (ShotReviewRecord, error)
	// InsertShotReviewDraft adds the draft; a second draft or a taken version is
	// domain.ErrShotReviewDraftExists.
	InsertShotReviewDraft(ctx context.Context, rec ShotReviewRecord) error
	// SaveShotReviewDraft writes the draft if its revision is still
	// rec.Revision; otherwise domain.ErrShotReviewDraftChanged.
	SaveShotReviewDraft(ctx context.Context, rec ShotReviewRecord) error
	// LockShotReviewDraft turns the draft into the locked version rec.Doc if its
	// revision is still rec.Revision; otherwise domain.ErrShotReviewDraftChanged.
	LockShotReviewDraft(ctx context.Context, rec ShotReviewRecord) error
	// ShotReviewModel returns the video's model of step 17; "" is the step default.
	ShotReviewModel(ctx context.Context, projectID string) (string, error)
	// SetShotReviewModel saves the video's model of step 17.
	SetShotReviewModel(ctx context.Context, projectID, model string) error
	// ConceptVersion returns one locked visual concept, or domain.ErrNoVersion.
	ConceptVersion(ctx context.Context, projectID string, version int) (VersionRecord, error)
}

// ShotReviewRenderingPort reads the locked storyboard at rendering and has it
// measure a shot's mp4.
type ShotReviewRenderingPort interface {
	// StoryboardVersion returns one locked storyboard, or domain.ErrNoVersion.
	StoryboardVersion(ctx context.Context, projectID string, version int) (StoryboardVersionRecord, error)
	// MeasureShot measures the mp4 at videoPath (absolute, under the project's
	// animation folder); rendering writes nothing and judges nothing. No usable
	// answer wraps ErrShotMeasureFailed.
	MeasureShot(ctx context.Context, projectID, videoPath string) (domain.ShotMeasurement, error)
}

// ErrShotMeasureFailed: rendering gave no usable measurement of a shot's mp4
// (no answer, a refusal, an unreadable body). It matches ErrRenderingFailed
// under errors.Is; the desk keeps its message as the shot's measure_error.
var ErrShotMeasureFailed error = renderingFailure("rendering không đo được mp4 của shot")

// ShotReviewDesk is step 17 "Review shot & sửa": it keeps the Creator's
// decision on each shot rendered at step 16, the issues raised by the Creator,
// by the measurement of each mp4 and by the AI, the issues sent back to step 16
// to be fixed, and locks the list of approved shots for step 18. It renders
// and fixes nothing. See ADR-0060 and ADR-0064.
type ShotReviewDesk struct {
	store      ShotReviewStorePort
	rendering  ShotReviewRenderingPort
	thresholds domain.MeasureThresholds
	now        func() time.Time
	running    *runningSet
	llm        LLMPort
	prompts    PromptLibraryPort
	models     ShotReviewModelPort
	maxTokens  int
}

// NewShotReviewDesk wires the desk with the measurement thresholds.
func NewShotReviewDesk(store ShotReviewStorePort, rendering ShotReviewRenderingPort, thresholds domain.MeasureThresholds) *ShotReviewDesk {
	return &ShotReviewDesk{store: store, rendering: rendering, thresholds: thresholds, now: time.Now}
}

// WithRunRegistry shares the service's register of running AI commands.
func (d *ShotReviewDesk) WithRunRegistry(r *RunRegistry) *ShotReviewDesk {
	d.running = r.Scope(RunScopeShotReview)
	return d
}

// --- inputs ------------------------------------------------------------------------------

// shotReviewLatest is what is locked now: the latest animation-production
// (0 when none) with its document, and the latest asset-production and
// motion-spec, which the pinned chain is compared with.
type shotReviewLatest struct {
	animation       int
	doc             domain.AnimationProduction
	assetProduction int
	motion          int
}

func (l *shotReviewLatest) runBlocker() string {
	if l.animation == 0 {
		return domain.ErrShotReviewInputsMissing.Error()
	}
	return ""
}

func (d *ShotReviewDesk) latest(ctx context.Context, projectID string) (*shotReviewLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &shotReviewLatest{}
	animations, err := d.store.AnimationVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(animations); n > 0 {
		rec, err := d.store.AnimationVersion(ctx, projectID, animations[n-1].Version)
		if err != nil {
			return nil, err
		}
		l.animation, l.doc = rec.Version, rec.Doc
	}
	productions, err := d.store.ProductionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(productions); n > 0 {
		l.assetProduction = productions[n-1].Version
	}
	motions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(motions); n > 0 {
		l.motion = motions[n-1].Version
	}
	return l, nil
}

// pinFor is what the step pins on the latest animation-production: its
// version and chain, and the visual concept its storyboard pins (read at
// rendering).
func (d *ShotReviewDesk) pinFor(ctx context.Context, projectID string, l *shotReviewLatest) (domain.ShotReviewSourceVersions, error) {
	src := l.doc.SourceVersions
	refs := domain.ShotReviewSourceVersions{AnimationProduction: l.animation, MotionSpec: src.MotionSpec, Storyboard: src.Storyboard,
		AssetProduction: src.AssetProduction}
	sb, err := d.storyboard(ctx, projectID, src.Storyboard)
	if err != nil {
		return refs, err
	}
	refs.VisualConcept = sb.SourceVersions.VisualConcept
	return refs, nil
}

func (d *ShotReviewDesk) storyboard(ctx context.Context, projectID string, version int) (domain.StoryboardDocument, error) {
	var doc domain.StoryboardDocument
	rec, err := d.rendering.StoryboardVersion(ctx, projectID, version)
	if err != nil {
		return doc, err
	}
	err = decodeInput(rec.Document, &doc, "storyboard", version)
	return doc, err
}

// animationAt is the locked animation-production of version n, reusing the
// latest one when it is that version.
func (d *ShotReviewDesk) animationAt(ctx context.Context, projectID string, n int, l *shotReviewLatest) (domain.AnimationProduction, error) {
	if n == l.animation {
		return l.doc, nil
	}
	rec, err := d.store.AnimationVersion(ctx, projectID, n)
	return rec.Doc, err
}

// shotReviewSources are the pinned documents the measurement rules read.
type shotReviewSources struct {
	animation  domain.AnimationProduction
	motion     domain.MotionSpec
	storyboard domain.StoryboardDocument
}

func (d *ShotReviewDesk) sources(ctx context.Context, projectID string, refs domain.ShotReviewSourceVersions, l *shotReviewLatest) (shotReviewSources, error) {
	var src shotReviewSources
	var err error
	if src.animation, err = d.animationAt(ctx, projectID, refs.AnimationProduction, l); err != nil {
		return src, err
	}
	motion, err := d.store.MotionVersion(ctx, projectID, refs.MotionSpec)
	if err != nil {
		return src, err
	}
	src.motion = motion.Doc
	src.storyboard, err = d.storyboard(ctx, projectID, refs.Storyboard)
	return src, err
}

// measureContext is what the rules compare shot shotID's measurement with.
func (s shotReviewSources) measureContext(shotID string) domain.ShotMeasureContext {
	c := domain.ShotMeasureContext{RenderSettings: s.animation.RenderSettings, Labels: []domain.ShotLabel{}}
	for _, sh := range s.animation.Shots {
		if sh.ShotID == shotID {
			c.Shot = sh
		}
	}
	for _, sh := range s.motion.Shots {
		if sh.ShotID == shotID {
			c.Motion = sh
		}
	}
	for _, sh := range s.storyboard.Shots {
		if sh.ShotID == shotID && sh.OnScreenText != nil {
			c.Labels = sh.OnScreenText
		}
	}
	return c
}

// --- the draft ---------------------------------------------------------------------------

// draft returns the draft; with none it is domain.ErrShotReviewLocked when a
// version is locked, domain.ErrShotReviewNoDraft otherwise.
func (d *ShotReviewDesk) draft(ctx context.Context, projectID string) (ShotReviewRecord, error) {
	if strings.TrimSpace(projectID) == "" {
		return ShotReviewRecord{}, ErrNoProjectID
	}
	rec, err := d.store.ShotReviewDraft(ctx, projectID)
	if !errors.Is(err, domain.ErrShotReviewNoDraft) {
		rec.Draft = rec.Draft.Normalized()
		return rec, err
	}
	versions, verr := d.store.ShotReviewVersions(ctx, projectID)
	if verr != nil {
		return rec, verr
	}
	if len(versions) > 0 {
		return rec, domain.ErrShotReviewLocked
	}
	return rec, domain.ErrShotReviewNoDraft
}

// runningShots lists the shots an AI turn of step 17 is reviewing now.
func (d *ShotReviewDesk) runningShots(projectID string) []domain.UnitRunningError {
	out := []domain.UnitRunningError{}
	if d.running == nil {
		return out
	}
	for _, w := range d.running.reg.List(projectID) {
		if w.Scope == RunScopeShotReview {
			out = append(out, domain.UnitRunningError{Scope: w.Scope, Key: w.Key, RunID: w.RunID, StartedAt: w.StartedAt})
		}
	}
	return out
}

// --- the screen ---------------------------------------------------------------------------

// ShotReviewInputView is one input box of the screen.
type ShotReviewInputView struct {
	Input         domain.ShotReviewInputName `json:"input"`
	File          string                     `json:"file"`
	Step          int                        `json:"step"`
	Version       int                        `json:"version"`
	LatestVersion int                        `json:"latest_version"`
	State         string                     `json:"state"`
}

// Input box states.
const (
	ShotReviewInputLocked  = "locked"
	ShotReviewInputMissing = "missing"
	ShotReviewInputStale   = "stale"
)

// Screen statuses.
const (
	ShotReviewStatusEmpty  = "empty"
	ShotReviewStatusDraft  = "draft"
	ShotReviewStatusLocked = "locked"
)

// ShotReviewShotView is one shot card: the document's shot with its length,
// whether it is static, where its files are served, the render a newer locked
// animation-production has for it (nil when none), its unclosed issues and
// whether "Duyệt" is allowed.
type ShotReviewShotView struct {
	domain.ReviewShot
	DurationSeconds    float64  `json:"duration_seconds"`
	IsStatic           bool     `json:"is_static"`
	VideoURL           string   `json:"video_url"`
	PreviewURL         string   `json:"preview_url"`
	NewerRenderVersion *int     `json:"newer_render_version"`
	OpenIssueIDs       []string `json:"open_issue_ids"`
	CanApprove         bool     `json:"can_approve"`
}

// ShotReviewVersionView is one locked version in the history.
type ShotReviewVersionView struct {
	Version       int        `json:"version"`
	Note          string     `json:"note"`
	LockedAt      *time.Time `json:"locked_at"`
	ApprovedCount int        `json:"approved_count"`
}

// ShotReviewState is the whole screen of step 17.
type ShotReviewState struct {
	Inputs        []ShotReviewInputView    `json:"inputs"`
	CanRun        bool                     `json:"can_run"`
	RunBlocker    string                   `json:"run_blocker"`
	Status        string                   `json:"status"`
	Version       int                      `json:"version"`
	Revision      int                      `json:"revision"`
	Document      *domain.ShotReview       `json:"document"`
	Shots         []ShotReviewShotView     `json:"shots"`
	Checks        []domain.ShotReviewCheck `json:"checks"`
	ErrorCount    int                      `json:"error_count"`
	PendingCount  int                      `json:"pending_count"`
	WarningCount  int                      `json:"warning_count"`
	Blockers      []string                 `json:"blockers"`
	CanLock       bool                     `json:"can_lock"`
	CanContinue   bool                     `json:"can_continue"`
	ReviewRunning []string                 `json:"review_running"`
	LockedVersion int                      `json:"locked_version"`
	LockedAt      *time.Time               `json:"locked_at"`
	Versions      []ShotReviewVersionView  `json:"versions"`
	// Model is the video's model ("" is DefaultModel); Channel is how the
	// step's AI turn runs unless the Creator picks another for one run.
	Model        string        `json:"model"`
	DefaultModel string        `json:"default_model"`
	Models       []ModelOption `json:"models"`
	Channel      string        `json:"channel"`

	draft       *ShotReviewRecord
	nothingOnly bool
}

// State returns the screen. It measures nothing.
func (d *ShotReviewDesk) State(ctx context.Context, projectID string) (*ShotReviewState, error) {
	st, err := d.screen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := d.withModels(ctx, projectID, st); err != nil {
		return nil, err
	}
	return st, nil
}

// screen is the screen without the AI's models and channel.
func (d *ShotReviewDesk) screen(ctx context.Context, projectID string) (*ShotReviewState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.ShotReviewVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &ShotReviewState{Inputs: []ShotReviewInputView{}, Shots: []ShotReviewShotView{}, Checks: []domain.ShotReviewCheck{},
		Blockers: []string{}, ReviewRunning: []string{}, Versions: []ShotReviewVersionView{}, Status: ShotReviewStatusEmpty,
		Models:     []ModelOption{},
		RunBlocker: l.runBlocker()}
	st.CanRun = st.RunBlocker == ""
	for _, w := range d.runningShots(projectID) {
		st.ReviewRunning = append(st.ReviewRunning, w.Key)
	}
	var previous *ShotReviewRecord
	for i, v := range versions {
		st.Versions = append(st.Versions, ShotReviewVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt, ApprovedCount: v.ApprovedCount})
		if i == len(versions)-1 {
			rec, err := d.store.ShotReviewVersion(ctx, projectID, v.Version)
			if err != nil {
				return nil, err
			}
			previous = &rec
			st.LockedVersion, st.LockedAt = rec.Version, rec.LockedAt
			st.CanContinue = rec.Doc.ApprovalSummary != nil && len(rec.Doc.ApprovalSummary.ApprovedShots) > 0
		}
	}
	draft, err := d.store.ShotReviewDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrShotReviewNoDraft) {
		return nil, err
	}
	var shown domain.ShotReviewSourceVersions
	switch {
	case hasDraft:
		shown = draft.InputRefs
	case previous != nil:
		shown = previous.InputRefs
	case l.animation > 0:
		if shown, err = d.pinFor(ctx, projectID, l); err != nil {
			return nil, err
		}
	}
	st.Inputs = shotReviewInputViews(shown, l)

	if !hasDraft {
		st.Blockers, _ = domain.ShotReviewLockBlockers(domain.ShotReviewLockState{})
		if previous == nil {
			return st, nil
		}
		st.Status, st.Version = ShotReviewStatusLocked, previous.Version
		doc := previous.Doc
		st.Document = &doc
		pinned, err := d.animationAt(ctx, projectID, previous.InputRefs.AnimationProduction, l)
		if err != nil {
			return nil, err
		}
		st.setShots(projectID, domain.ShotReviewDraft{Shots: doc.Shots, Issues: doc.Issues}.Normalized(), pinned, l)
		return st, nil
	}
	draft.Draft = draft.Draft.Normalized()
	pinned, err := d.animationAt(ctx, projectID, draft.InputRefs.AnimationProduction, l)
	if err != nil {
		return nil, err
	}
	doc := domain.BuildShotReview(projectID, draft.Version, draft.InputRefs, draft.Draft)
	st.Status, st.Version, st.Revision, st.Document, st.draft = ShotReviewStatusDraft, draft.Version, draft.Revision, &doc, &draft
	st.setShots(projectID, draft.Draft, pinned, l)
	pinnedShots := make([]string, 0, len(pinned.Shots))
	for _, s := range pinned.Shots {
		pinnedShots = append(pinnedShots, s.ShotID)
	}
	st.Checks = domain.ShotReviewChecks(domain.ShotReviewCheckInput{Draft: draft.Draft, Pinned: draft.InputRefs, PinnedShots: pinnedShots,
		Chain: domain.ShotReviewChain{LatestAnimation: l.animation, PinnedAssetProduction: draft.InputRefs.AssetProduction,
			LatestAssetProduction: l.assetProduction, PinnedMotionSpec: draft.InputRefs.MotionSpec, LatestMotionSpec: l.motion}})
	st.ErrorCount, st.PendingCount, st.WarningCount = domain.ShotReviewCounts(st.Checks)
	lockState := domain.ShotReviewLockState{Draft: &draft.Draft, Refs: draft.InputRefs, RunBlocker: st.RunBlocker, Checks: st.Checks,
		AIRunning: len(st.ReviewRunning)}
	if previous != nil {
		lockState.Previous = &previous.Doc
	}
	st.Blockers, st.nothingOnly = domain.ShotReviewLockBlockers(lockState)
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

// setShots fills the shot cards from the review's shots and issues and the
// pinned animation-production.
func (st *ShotReviewState) setShots(projectID string, review domain.ShotReviewDraft, pinned domain.AnimationProduction, l *shotReviewLatest) {
	pinnedShots := map[string]domain.AnimationShot{}
	for _, s := range pinned.Shots {
		pinnedShots[s.ShotID] = s
	}
	newer := map[string]domain.AnimationShot{}
	if l.animation > pinned.Version {
		for _, s := range l.doc.Shots {
			newer[s.ShotID] = s
		}
	}
	st.Shots = make([]ShotReviewShotView, 0, len(review.Shots))
	for _, s := range review.Shots {
		v := ShotReviewShotView{ReviewShot: s, OpenIssueIDs: review.UnclosedIssueIDs(s.ShotID), CanApprove: review.CanApprove(s.ShotID)}
		if a, ok := pinnedShots[s.ShotID]; ok {
			v.DurationSeconds, v.IsStatic = a.DurationSeconds, a.IsStatic
			if a.PreviewPath != "" {
				v.PreviewURL = animationFileURL(projectID, a.PreviewPath)
			}
		}
		if s.RenderPath != "" {
			v.VideoURL = animationFileURL(projectID, s.RenderPath)
		}
		if n, ok := newer[s.ShotID]; ok && (n.Version != s.RenderVersion || n.RenderPath != s.RenderPath) {
			k := n.Version
			v.NewerRenderVersion = &k
		}
		st.Shots = append(st.Shots, v)
	}
}

// shotReviewInputViews is the screen's input boxes for the shown pins. The
// motion-spec is stale when a newer one is locked than the chain pins (step 16
// must lock again); the storyboard when the latest animation-production pins
// a newer one; the visual concept is known only through the pinned storyboard.
func shotReviewInputViews(shown domain.ShotReviewSourceVersions, l *shotReviewLatest) []ShotReviewInputView {
	out := make([]ShotReviewInputView, 0, len(domain.ShotReviewInputs))
	for _, in := range domain.ShotReviewInputs {
		v := ShotReviewInputView{Input: in, File: domain.ShotReviewInputFiles[in], Step: domain.ShotReviewInputSteps[in], State: ShotReviewInputLocked}
		switch in {
		case domain.SRInputAnimationProduction:
			v.Version, v.LatestVersion = shown.AnimationProduction, l.animation
		case domain.SRInputMotionSpec:
			v.Version, v.LatestVersion = shown.MotionSpec, l.motion
		case domain.SRInputStoryboard:
			v.Version, v.LatestVersion = shown.Storyboard, l.doc.SourceVersions.Storyboard
		case domain.SRInputVisualConcept:
			v.Version, v.LatestVersion = shown.VisualConcept, shown.VisualConcept
		}
		switch {
		case v.Version == 0:
			v.State = ShotReviewInputMissing
		case v.LatestVersion > v.Version:
			v.State = ShotReviewInputStale
		}
		out = append(out, v)
	}
	return out
}

// --- commands ------------------------------------------------------------------------------

// Refresh pins the draft to the latest locked animation-production. With no
// row yet it creates draft v1 with every shot pending; otherwise shots follow
// the new animation-production (domain.ShotReviewDraft.Repin). Then every shot
// whose render has no measurement is measured, one after the other. It is
// domain.ErrShotReviewInputsMissing with no locked animation-production,
// domain.ErrShotReviewLocked when a version is locked and no draft is open, and
// a *domain.UnitRunningError while an AI turn of the step runs.
func (d *ShotReviewDesk) Refresh(ctx context.Context, projectID string) (*ShotReviewState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if l.animation == 0 {
		return nil, domain.ErrShotReviewInputsMissing
	}
	if running := d.runningShots(projectID); len(running) > 0 {
		busy := running[0]
		return nil, &busy
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil && !errors.Is(err, domain.ErrShotReviewNoDraft) {
		return nil, err
	}
	refs, perr := d.pinFor(ctx, projectID, l)
	if perr != nil {
		return nil, perr
	}
	at := d.now().UTC()
	if errors.Is(err, domain.ErrShotReviewNoDraft) {
		rec = ShotReviewRecord{ProjectID: projectID, Version: 1, Status: domain.ShotReviewRowDraft, InputRefs: refs, NextIssueSeq: 1,
			Draft: domain.ShotReviewDraft{}.Normalized()}
		rec.Draft.Repin(l.doc.Shots, at)
		if err := d.store.InsertShotReviewDraft(ctx, rec); err != nil {
			return nil, err
		}
	} else {
		rec.InputRefs = refs
		rec.Draft.Repin(l.doc.Shots, at)
		if err := d.store.SaveShotReviewDraft(ctx, rec); err != nil {
			return nil, err
		}
	}
	if err := d.measureUnmeasured(ctx, projectID, l); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// measureUnmeasured measures every shot of the draft whose render has no
// measurement yet.
func (d *ShotReviewDesk) measureUnmeasured(ctx context.Context, projectID string, l *shotReviewLatest) error {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return err
	}
	var src *shotReviewSources
	for _, s := range rec.Draft.Shots {
		if !s.NeedsMeasure() {
			continue
		}
		if src == nil {
			loaded, err := d.sources(ctx, projectID, rec.InputRefs, l)
			if err != nil {
				return err
			}
			src = &loaded
		}
		if err := d.measureShot(ctx, projectID, rec.InputRefs, *src, s); err != nil {
			return err
		}
	}
	return nil
}

// measureShot has rendering measure the shot's render and records the
// measurement and the issues it raises, or the failure as the shot's
// measure_error. The draft is read again before writing, so a Creator's edit
// made meanwhile is kept; a draft that pins another animation-production by
// then drops the measurement.
func (d *ShotReviewDesk) measureShot(ctx context.Context, projectID string, refs domain.ShotReviewSourceVersions, src shotReviewSources, s domain.ReviewShot) error {
	video := path.Join(domain.SharedRoot, projectID, s.RenderPath)
	m, merr := d.rendering.MeasureShot(ctx, projectID, video)
	if merr != nil && !errors.Is(merr, ErrRenderingFailed) {
		return merr
	}
	at := d.now().UTC()
	return d.writeMachine(ctx, projectID, func(rec *ShotReviewRecord) bool {
		if rec.InputRefs.AnimationProduction != refs.AnimationProduction {
			return false
		}
		if merr != nil {
			return rec.Draft.RecordMeasureError(s.ShotID, s.RenderVersion, merr.Error())
		}
		measure := domain.NewShotMeasure(m, s.RenderVersion, at)
		findings := domain.MeasureFindings(src.measureContext(s.ShotID), measure, d.thresholds)
		return rec.Draft.RecordMeasure(s.ShotID, measure, findings, &rec.NextIssueSeq, at)
	})
}

// writeMachine applies a machine write to a fresh read of the draft and saves
// it, reading again when another request wrote the draft in between. change
// returns false when there is nothing to write.
func (d *ShotReviewDesk) writeMachine(ctx context.Context, projectID string, change func(rec *ShotReviewRecord) bool) error {
	for attempt := 0; attempt < shotReviewWriteAttempts; attempt++ {
		rec, err := d.draft(ctx, projectID)
		if err != nil {
			return err
		}
		if !change(&rec) {
			return nil
		}
		err = d.store.SaveShotReviewDraft(ctx, rec)
		if !errors.Is(err, domain.ErrShotReviewDraftChanged) {
			return err
		}
	}
	return domain.ErrShotReviewDraftChanged
}

// edit applies a Creator's change to the draft read at revision and saves it.
// Another revision is domain.ErrShotReviewDraftChanged.
func (d *ShotReviewDesk) edit(ctx context.Context, projectID string, revision int, change func(rec *ShotReviewRecord) error) (*ShotReviewState, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != revision {
		return nil, domain.ErrShotReviewDraftChanged
	}
	if err := change(&rec); err != nil {
		return nil, err
	}
	if err := d.store.SaveShotReviewDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Measure measures the shot's current render again ("Đo lại") and records the
// result as Refresh does. A rendering failure is kept as the shot's
// measure_error, not returned.
func (d *ShotReviewDesk) Measure(ctx context.Context, projectID, shotID string, revision int) (*ShotReviewState, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != revision {
		return nil, domain.ErrShotReviewDraftChanged
	}
	i := rec.Draft.Shot(shotID)
	if i < 0 {
		return nil, domain.ErrUnknownReviewShot
	}
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	src, err := d.sources(ctx, projectID, rec.InputRefs, l)
	if err != nil {
		return nil, err
	}
	if err := d.measureShot(ctx, projectID, rec.InputRefs, src, rec.Draft.Shots[i]); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// SetDecision records the Creator's decision on a shot's current render.
func (d *ShotReviewDesk) SetDecision(ctx context.Context, projectID, shotID, decision, note string, revision int) (*ShotReviewState, error) {
	return d.edit(ctx, projectID, revision, func(rec *ShotReviewRecord) error {
		return rec.Draft.SetDecision(shotID, decision, note, d.now().UTC())
	})
}

// AddIssue adds the Creator's issue with the next SR-nnn id.
func (d *ShotReviewDesk) AddIssue(ctx context.Context, projectID string, in domain.ShotIssueInput, revision int) (*ShotReviewState, error) {
	return d.edit(ctx, projectID, revision, func(rec *ShotReviewRecord) error {
		_, err := rec.Draft.AddIssue(in, domain.IssueSourceCreator, &rec.NextIssueSeq, d.now().UTC())
		return err
	})
}

// EditIssue changes fields of an issue.
func (d *ShotReviewDesk) EditIssue(ctx context.Context, projectID, issueID string, e domain.ShotIssueEdit, revision int) (*ShotReviewState, error) {
	return d.edit(ctx, projectID, revision, func(rec *ShotReviewRecord) error {
		return rec.Draft.EditIssue(issueID, e, d.now().UTC())
	})
}

// CloseIssue marks an issue as dealt with.
func (d *ShotReviewDesk) CloseIssue(ctx context.Context, projectID, issueID, note string, revision int) (*ShotReviewState, error) {
	return d.edit(ctx, projectID, revision, func(rec *ShotReviewRecord) error {
		return rec.Draft.CloseIssue(issueID, note, d.now().UTC())
	})
}

// ReopenIssue opens an issue again.
func (d *ShotReviewDesk) ReopenIssue(ctx context.Context, projectID, issueID, note string, revision int) (*ShotReviewState, error) {
	return d.edit(ctx, projectID, revision, func(rec *ShotReviewRecord) error {
		return rec.Draft.ReopenIssue(issueID, note, d.now().UTC())
	})
}

// DeleteIssue removes an open issue never sent to step 16. revision nil skips
// the revision check; the write is still refused if the draft changed since
// it was read here.
func (d *ShotReviewDesk) DeleteIssue(ctx context.Context, projectID, issueID string, revision *int) (*ShotReviewState, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	r := rec.Revision
	if revision != nil {
		r = *revision
	}
	return d.edit(ctx, projectID, r, func(rec *ShotReviewRecord) error {
		return rec.Draft.DeleteIssue(issueID)
	})
}

// ShotFix is where the screen goes after issues were sent to be fixed: step
// 16 at the shot, with the note filled in.
type ShotFix struct {
	Step   int    `json:"step"`
	ShotID string `json:"shot_id"`
	Note   string `json:"note"`
}

// ShotFixResult is the screen after a fix request and where to fix the shot.
type ShotFixResult struct {
	State *ShotReviewState `json:"state"`
	Fix   ShotFix          `json:"fix"`
}

// RequestFix marks issues of a shot as being fixed at step 16 with the note.
// Nothing is written to step 16.
func (d *ShotReviewDesk) RequestFix(ctx context.Context, projectID, shotID string, issueIDs []string, note string, revision int) (*ShotFixResult, error) {
	st, err := d.edit(ctx, projectID, revision, func(rec *ShotReviewRecord) error {
		return rec.Draft.RequestFix(shotID, issueIDs, note, d.now().UTC())
	})
	if err != nil {
		return nil, err
	}
	return &ShotFixResult{State: st, Fix: ShotFix{Step: domain.ShotReviewFixStep, ShotID: shotID, Note: strings.TrimSpace(note)}}, nil
}

// draftScreen returns the screen when it shows a draft, or why there is none.
func (d *ShotReviewDesk) draftScreen(ctx context.Context, projectID string) (*ShotReviewState, error) {
	if _, err := d.draft(ctx, projectID); err != nil {
		return nil, err
	}
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft == nil {
		// The draft was locked between the two reads.
		return nil, domain.ErrShotReviewDraftChanged
	}
	return st, nil
}

// Lock checks the draft on a fresh read and writes the locked document with
// the approval summary signed by the Creator. Blockers are a
// *domain.ShotReviewLockError, or domain.ErrNothingToLock when the only one is
// that nothing changed.
func (d *ShotReviewDesk) Lock(ctx context.Context, projectID, note string) (*ShotReviewState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.CanLock {
		if st.nothingOnly {
			return nil, domain.ErrNothingToLock
		}
		return nil, &domain.ShotReviewLockError{Blockers: st.Blockers}
	}
	at := d.now().UTC()
	rec := *st.draft
	rec.Note, rec.LockedAt = clipNote(note), &at
	rec.Doc = domain.LockShotReview(domain.BuildShotReview(projectID, rec.Version, rec.InputRefs, rec.Draft), at, rec.Note)
	if err := d.store.LockShotReviewDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Unlock opens draft version+1 from the latest locked version, copying its
// pins, shots (with their measurements) and issues (with their history). It
// is domain.ErrShotReviewDraftExists with a draft, domain.ErrShotReviewNotLocked
// with no locked version.
func (d *ShotReviewDesk) Unlock(ctx context.Context, projectID string) (*ShotReviewState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.ShotReviewDraft(ctx, projectID); err == nil {
		return nil, domain.ErrShotReviewDraftExists
	} else if !errors.Is(err, domain.ErrShotReviewNoDraft) {
		return nil, err
	}
	versions, err := d.store.ShotReviewVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrShotReviewNotLocked
	}
	locked, err := d.store.ShotReviewVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	rec := ShotReviewRecord{ProjectID: projectID, Version: locked.Version + 1, Status: domain.ShotReviewRowDraft, InputRefs: locked.InputRefs,
		NextIssueSeq: locked.NextIssueSeq, Draft: domain.ShotReviewDraft{Shots: locked.Doc.Shots, Issues: locked.Doc.Issues}.Normalized()}
	if err := d.store.InsertShotReviewDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// ShotReviewVersionDetail is one locked version with its document.
type ShotReviewVersionDetail struct {
	Version   int                             `json:"version"`
	Status    string                          `json:"status"`
	Note      string                          `json:"note"`
	LockedAt  *time.Time                      `json:"locked_at"`
	InputRefs domain.ShotReviewSourceVersions `json:"input_refs"`
	Document  domain.ShotReview               `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *ShotReviewDesk) Version(ctx context.Context, projectID string, version int) (ShotReviewVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return ShotReviewVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.ShotReviewVersion(ctx, projectID, version)
	if err != nil {
		return ShotReviewVersionDetail{}, err
	}
	return ShotReviewVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt,
		InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns shot-review.json: the draft with its approval summary
// computed now when draft is set, locked version n when n > 0, the latest
// locked version otherwise. Nothing there is domain.ErrNoVersion.
func (d *ShotReviewDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.ShotReview, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.ShotReview{}, ErrNoProjectID
	}
	if draft {
		rec, err := d.store.ShotReviewDraft(ctx, projectID)
		if errors.Is(err, domain.ErrShotReviewNoDraft) {
			return domain.ShotReview{}, domain.ErrNoVersion
		}
		if err != nil {
			return domain.ShotReview{}, err
		}
		return domain.BuildShotReview(projectID, rec.Version, rec.InputRefs, rec.Draft), nil
	}
	if n <= 0 {
		versions, err := d.store.ShotReviewVersions(ctx, projectID)
		if err != nil {
			return domain.ShotReview{}, err
		}
		if len(versions) == 0 {
			return domain.ShotReview{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.ShotReviewVersion(ctx, projectID, n)
	return rec.Doc, err
}
