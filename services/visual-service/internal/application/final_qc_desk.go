package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"visual/internal/domain"
)

// RunScopeFinalQC is the running-register scope of step 20's AI content
// review; its one key is FinalQCContentKey.
const (
	RunScopeFinalQC   = "final_qc_content"
	FinalQCContentKey = "content"
)

// FinalQCRecord is one row of final_qc_versions. A draft row carries Draft; a
// locked row carries Doc, the whole final-qc.json. The version listing fills
// only Version, Note, LockedAt, Doc.Decision.Gate and Doc.Decision.MachineGate.
type FinalQCRecord struct {
	ProjectID string
	Version   int
	Status    string
	Draft     domain.FinalQCDraft
	Doc       domain.FinalQC
	InputRefs domain.FinalQCSourceVersions
	Revision  int
	Note      string
	LockedAt  *time.Time
}

// FinalQCStorePort keeps step 20's versions and measurement log in visual-db
// and reads the locked documents of steps 13 to 19.
type FinalQCStorePort interface {
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	AnimationVersions(ctx context.Context, projectID string) ([]AnimationProductionRecord, error)
	ShotReviewVersions(ctx context.Context, projectID string) ([]ShotReviewRecord, error)
	EditVersions(ctx context.Context, projectID string) ([]EditManifestRecord, error)
	EditVersion(ctx context.Context, projectID string, version int) (EditManifestRecord, error)
	SoundVersions(ctx context.Context, projectID string) ([]SoundMixRecord, error)
	SoundVersion(ctx context.Context, projectID string, version int) (SoundMixRecord, error)
	// FinalQCDraft returns the draft, or domain.ErrFinalQCNoDraft.
	FinalQCDraft(ctx context.Context, projectID string) (FinalQCRecord, error)
	// FinalQCVersions lists the locked versions, oldest first, without
	// documents except their decision gate.
	FinalQCVersions(ctx context.Context, projectID string) ([]FinalQCRecord, error)
	// FinalQCVersion returns one locked version, or domain.ErrNoVersion.
	FinalQCVersion(ctx context.Context, projectID string, version int) (FinalQCRecord, error)
	// InsertFinalQCDraft adds the draft; a second draft or a taken version is
	// domain.ErrFinalQCDraftExists.
	InsertFinalQCDraft(ctx context.Context, rec FinalQCRecord) error
	// SaveFinalQCDraft writes the draft's doc and pins if it is still at
	// rec.Revision, otherwise domain.ErrFinalQCDraftChanged.
	SaveFinalQCDraft(ctx context.Context, rec FinalQCRecord) error
	// LockFinalQCDraft turns the draft into the locked version with document
	// doc if it is still at rec.Revision, otherwise domain.ErrFinalQCDraftChanged.
	LockFinalQCDraft(ctx context.Context, rec FinalQCRecord, doc domain.FinalQC) error
	// FinalQCMeasures returns the video's measurements, newest first.
	FinalQCMeasures(ctx context.Context, projectID string) ([]domain.FinalQCMeasureRun, error)
	// InsertFinalQCMeasure adds a pending measurement of the draft version
	// with the next measurement number of the video. A measurement still
	// unfinished and requested after runningSince is
	// domain.ErrFinalQCMeasureRunning; no draft at version is
	// domain.ErrFinalQCDraftChanged.
	InsertFinalQCMeasure(ctx context.Context, projectID string, version int, runningSince time.Time, videoPath string,
		plan domain.FinalQCMeasurePlan) (domain.FinalQCMeasureRun, error)
	// FinishFinalQCMeasure records the outcome of a pending or running
	// measurement. An unknown one is domain.ErrUnknownFinalQCMeasure; one with
	// an outcome or cancelled domain.ErrFinalQCMeasureFinished.
	FinishFinalQCMeasure(ctx context.Context, projectID string, measureNo int, result domain.FinalQCMeasureResult) error
	// CancelFinalQCMeasure marks a pending or running measurement cancelled;
	// otherwise domain.ErrFinalQCMeasureFinished, or domain.ErrUnknownFinalQCMeasure.
	CancelFinalQCMeasure(ctx context.Context, projectID string, measureNo int) error
	// FinalQCModel returns the video's model of step 20; "" is the step default.
	FinalQCModel(ctx context.Context, projectID string) (string, error)
	// SetFinalQCModel saves the video's model of step 20.
	SetFinalQCModel(ctx context.Context, projectID, model string) error
}

// FinalQCMeasurePort hands a measurement of the final video to the
// orchestrator, which relays it to video-assembly outside any saga and
// reports the outcome back (ADR-0067).
type FinalQCMeasurePort interface {
	RequestFinalQCMeasure(ctx context.Context, projectID string, measureNo int, plan domain.FinalQCMeasurePlan) error
}

// FinalQCSettingsPort reads the project settings and the video format the
// platform spec is built from, at the orchestrator. A call that got no usable
// answer wraps ErrOrchestratorFailed; an unknown project is ErrProjectNotFound.
type FinalQCSettingsPort interface {
	PlatformSettings(ctx context.Context, projectID string) (domain.PlatformSettings, error)
	VideoFormat(ctx context.Context, formatID string, version int) (domain.VideoFormat, error)
}

// FinalQCDesk is step 20 "QC cuối": it checks the final video of the locked
// sound-mix against a fixed checklist, has video-assembly measure it, keeps
// the Creator's ticks and issues, derives the gate with no AI and locks
// versions. Step 21 opens through Gate. See ADR-0060 and ADR-0067.
type FinalQCDesk struct {
	store      FinalQCStorePort
	authoring  AuthoringInputPort
	measures   FinalQCMeasurePort
	settings   FinalQCSettingsPort
	thresholds domain.FinalQCThresholds
	timeout    time.Duration
	now        func() time.Time
	running    *runningSet
	llm        LLMPort
	prompts    PromptLibraryPort
	models     FinalQCModelPort
	maxTokens  int
}

// NewFinalQCDesk wires the desk with the default limits and measurement timeout.
func NewFinalQCDesk(store FinalQCStorePort, authoring AuthoringInputPort, measures FinalQCMeasurePort, settings FinalQCSettingsPort) *FinalQCDesk {
	return &FinalQCDesk{store: store, authoring: authoring, measures: measures, settings: settings,
		thresholds: domain.DefaultFinalQCThresholds(), timeout: domain.FinalQCMeasureTimeout, now: time.Now}
}

// WithThresholds sets the limits of the machine items.
func (d *FinalQCDesk) WithThresholds(t domain.FinalQCThresholds) *FinalQCDesk {
	d.thresholds = t
	return d
}

// WithMeasureTimeout sets how long a measurement may wait for its outcome.
func (d *FinalQCDesk) WithMeasureTimeout(t time.Duration) *FinalQCDesk {
	d.timeout = t
	return d
}

// WithRunRegistry shares the service's register of running AI commands; the
// content review registers under RunScopeFinalQC.
func (d *FinalQCDesk) WithRunRegistry(r *RunRegistry) *FinalQCDesk {
	d.running = r.Scope(RunScopeFinalQC)
	return d
}

// contentRunning reports whether the AI content review of the video runs now.
func (d *FinalQCDesk) contentRunning(projectID string) bool {
	return d.running != nil && d.running.has(projectID, FinalQCContentKey)
}

// --- inputs ----------------------------------------------------------------------------------

// finalQCLatest is what is locked now: the latest sound-mix (0 when none),
// the latest versions of its chain and the latest locked script (nil when none).
type finalQCLatest struct {
	chain  domain.FinalQCChain
	script *domain.ScriptVersion
}

func (l *finalQCLatest) runBlocker() string {
	if l.chain.LatestSoundMix == 0 {
		return domain.ErrFinalQCInputsMissing.Error()
	}
	return ""
}

// scriptAt returns the latest locked script when it is version n, nil otherwise.
func (l *finalQCLatest) scriptAt(n int) *domain.ScriptVersion {
	if l.script != nil && l.script.Version == n {
		return l.script
	}
	return nil
}

func lastVersion[T any](rows []T, version func(T) int) int {
	if len(rows) == 0 {
		return 0
	}
	return version(rows[len(rows)-1])
}

func (d *FinalQCDesk) latest(ctx context.Context, projectID string) (*finalQCLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &finalQCLatest{}
	sounds, err := d.store.SoundVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	edits, err := d.store.EditVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	reviews, err := d.store.ShotReviewVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	animations, err := d.store.AnimationVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	motions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	l.chain = domain.FinalQCChain{
		LatestSoundMix:     lastVersion(sounds, func(r SoundMixRecord) int { return r.Version }),
		LatestEditManifest: lastVersion(edits, func(r EditManifestRecord) int { return r.Version }),
		LatestShotReview:   lastVersion(reviews, func(r ShotReviewRecord) int { return r.Version }),
		LatestAnimation:    lastVersion(animations, func(r AnimationProductionRecord) int { return r.Version }),
		LatestMotion:       lastVersion(motions, func(r MotionRecord) int { return r.Version }),
	}
	sv, err := d.authoring.LatestScriptVersion(ctx, projectID)
	switch {
	case err == nil:
		l.chain.LatestScript, l.script = sv.Version, &sv
	case !errors.Is(err, domain.ErrScriptNotLocked):
		return nil, err
	}
	return l, nil
}

// platformSpec builds the platform spec from the project settings now.
func (d *FinalQCDesk) platformSpec(ctx context.Context, projectID string) (domain.FinalQCPlatformSpec, error) {
	s, err := d.settings.PlatformSettings(ctx, projectID)
	if err != nil {
		return domain.FinalQCPlatformSpec{}, err
	}
	var format *domain.VideoFormat
	if s.VideoFormatID != "" {
		f, err := d.settings.VideoFormat(ctx, s.VideoFormatID, s.VideoFormatVersion)
		if err != nil {
			return domain.FinalQCPlatformSpec{}, err
		}
		format = &f
	}
	return domain.BuildFinalQCPlatformSpec(s, format, d.thresholds)
}

// PlatformSpec is the platform spec of the project settings now, built with
// step 20's limits; step 21 compares it with the one QC checked.
func (d *FinalQCDesk) PlatformSpec(ctx context.Context, projectID string) (domain.FinalQCPlatformSpec, error) {
	return d.platformSpec(ctx, projectID)
}

// pinned reads the locked sound-mix of the pins and the edit-manifest it was built from.
func (d *FinalQCDesk) pinned(ctx context.Context, projectID string, refs domain.FinalQCSourceVersions) (domain.SoundMix, domain.EditManifest, error) {
	sound, err := d.store.SoundVersion(ctx, projectID, refs.SoundMix)
	if err != nil {
		return domain.SoundMix{}, domain.EditManifest{}, err
	}
	edit, err := d.store.EditVersion(ctx, projectID, sound.Doc.SourceVersions.EditManifest)
	if err != nil {
		return domain.SoundMix{}, domain.EditManifest{}, err
	}
	return sound.Doc, edit.Doc, nil
}

// --- the screen ------------------------------------------------------------------------------

// FinalQCInputView is one input box of the screen.
type FinalQCInputView struct {
	Input         domain.FinalQCInputName `json:"input"`
	File          string                  `json:"file"`
	Step          int                     `json:"step"`
	Version       int                     `json:"version"`
	LatestVersion int                     `json:"latest_version"`
	State         string                  `json:"state"`
}

// Input box states and screen statuses.
const (
	FinalQCInputLocked  = "locked"
	FinalQCInputMissing = "missing"
	FinalQCInputStale   = "stale"
	FinalQCStatusEmpty  = "empty"
	FinalQCStatusDraft  = "draft"
	FinalQCStatusLocked = "locked"
)

// FinalQCVideoView is the final video under check, served by step 19's route.
type FinalQCVideoView struct {
	Path            string  `json:"path"`
	URL             string  `json:"url"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// FinalQCMeasureView is the newest measurement of the video; one past the
// timeout with no outcome shows failed.
type FinalQCMeasureView struct {
	MeasureNo   int        `json:"measure_no"`
	Status      string     `json:"status"`
	Error       string     `json:"error"`
	RequestedAt time.Time  `json:"requested_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

// FinalQCVersionView is one locked version in the history: the Creator's gate
// and the machine's suggestion ("" on a version locked without one).
type FinalQCVersionView struct {
	Version     int        `json:"version"`
	Gate        string     `json:"gate"`
	MachineGate string     `json:"machine_gate"`
	Note        string     `json:"note"`
	LockedAt    *time.Time `json:"locked_at"`
}

// FinalQCState is the whole screen of step 20.
type FinalQCState struct {
	Inputs         []FinalQCInputView          `json:"inputs"`
	CanRun         bool                        `json:"can_run"`
	RunBlocker     string                      `json:"run_blocker"`
	Status         string                      `json:"status"`
	Version        int                         `json:"version"`
	Revision       int                         `json:"revision"`
	Video          *FinalQCVideoView           `json:"video"`
	PlatformSpec   *domain.FinalQCPlatformSpec `json:"platform_spec"`
	Document       *domain.FinalQC             `json:"document"`
	Measure        *FinalQCMeasureView         `json:"measure"`
	ContentRunning bool                        `json:"content_running"`
	Checks         []domain.FinalQCCheck       `json:"checks"`
	ErrorCount     int                         `json:"error_count"`
	PendingCount   int                         `json:"pending_count"`
	WarningCount   int                         `json:"warning_count"`
	Blockers       []string                    `json:"blockers"`
	// Gate is the machine's suggestion on a draft and the Creator's decision
	// on a locked version. UnchangedGate is, when the draft equals the latest
	// locked version on everything but the gate, that version's gate: locking
	// it again changes nothing.
	Gate            string                   `json:"gate"`
	UnchangedGate   string                   `json:"unchanged_gate"`
	CanLock         bool                     `json:"can_lock"`
	CanContinue     bool                     `json:"can_continue"`
	ContinueBlocker string                   `json:"continue_blocker"`
	LockedVersion   int                      `json:"locked_version"`
	LockedAt        *time.Time               `json:"locked_at"`
	LockedGate      string                   `json:"locked_gate"`
	Versions        []FinalQCVersionView     `json:"versions"`
	Thresholds      domain.FinalQCThresholds `json:"thresholds"`
	// Model is the video's model of the AI content review ("" is
	// DefaultModel); Channel is how the step's AI turn runs.
	Model        string        `json:"model"`
	DefaultModel string        `json:"default_model"`
	Models       []ModelOption `json:"models"`
	Channel      string        `json:"channel"`

	draft          *FinalQCRecord
	latest         *finalQCLatest
	sound          domain.SoundMix
	manifest       domain.EditManifest
	eval           *domain.FinalQCEvaluation
	measureRunning bool
	previous       *FinalQCRecord
}

// State returns the screen. The machine issues of the draft are brought in
// line with the rules and saved when they moved.
func (d *FinalQCDesk) State(ctx context.Context, projectID string) (*FinalQCState, error) {
	for attempt := 0; ; attempt++ {
		st, err := d.screen(ctx, projectID)
		if err != nil {
			return nil, err
		}
		if st.eval == nil || !st.eval.Changed {
			return st, nil
		}
		rec := *st.draft
		rec.Draft = st.eval.Draft
		err = d.store.SaveFinalQCDraft(ctx, rec)
		switch {
		case err == nil:
		case errors.Is(err, domain.ErrFinalQCDraftChanged) && attempt == 0:
		default:
			return nil, err
		}
		if attempt > 0 {
			return d.screen(ctx, projectID)
		}
	}
}

// screen reads everything and evaluates the draft without writing.
func (d *FinalQCDesk) screen(ctx context.Context, projectID string) (*FinalQCState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	spec, err := d.platformSpec(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.FinalQCVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &FinalQCState{Inputs: []FinalQCInputView{}, Checks: []domain.FinalQCCheck{}, Blockers: []string{}, Versions: []FinalQCVersionView{},
		Status: FinalQCStatusEmpty, RunBlocker: l.runBlocker(), Thresholds: d.thresholds, latest: l, PlatformSpec: &spec,
		ContentRunning: d.contentRunning(projectID), Models: []ModelOption{}}
	st.CanRun = st.RunBlocker == ""
	if err := d.withModels(ctx, projectID, st); err != nil {
		return nil, err
	}
	var previous *FinalQCRecord
	for i, v := range versions {
		st.Versions = append(st.Versions, FinalQCVersionView{Version: v.Version, Gate: v.Doc.Decision.Gate, MachineGate: v.Doc.Decision.MachineGate,
			Note: v.Note, LockedAt: v.LockedAt})
		if i == len(versions)-1 {
			rec, err := d.store.FinalQCVersion(ctx, projectID, v.Version)
			if err != nil {
				return nil, err
			}
			previous = &rec
			st.LockedVersion, st.LockedAt, st.LockedGate = rec.Version, rec.LockedAt, rec.Doc.Decision.Gate
		}
	}
	draft, err := d.store.FinalQCDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrFinalQCNoDraft) {
		return nil, err
	}
	gateIn := domain.FinalQCGateInput{HasDraft: hasDraft, Chain: l.chain}
	if previous != nil {
		gateIn.Latest = &previous.Doc
	}
	gate := domain.FinalQCGate(gateIn)
	st.CanContinue, st.ContinueBlocker = gate.Open, gate.Reason
	measures, err := d.store.FinalQCMeasures(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st.Measure = d.measureView(measures)

	var shown *domain.FinalQCSourceVersions
	switch {
	case hasDraft:
		shown = &draft.InputRefs
	case previous != nil:
		shown = &previous.InputRefs
	case l.chain.LatestSoundMix > 0:
		sound, err := d.store.SoundVersion(ctx, projectID, l.chain.LatestSoundMix)
		if err != nil {
			return nil, err
		}
		refs := domain.FinalQCRefsOf(l.chain.LatestSoundMix, sound.Doc, spec.Hash())
		shown = &refs
	}
	st.Inputs = finalQCInputViews(shown, l.chain, spec.Hash())

	if !hasDraft {
		st.Blockers = domain.FinalQCLockBlockers(domain.FinalQCLockState{})
		if previous == nil {
			return st, nil
		}
		doc := previous.Doc
		st.Status, st.Version, st.Document, st.Gate = FinalQCStatusLocked, previous.Version, &doc, doc.Decision.Gate
		pinnedSpec := doc.PlatformSpec
		st.PlatformSpec = &pinnedSpec
		st.Video = &FinalQCVideoView{Path: doc.VideoPath, URL: editFileURL(projectID, doc.VideoPath)}
		if m := doc.Measurements; m != nil && m.Format != nil && m.Format.DurationSeconds != nil {
			st.Video.DurationSeconds = *m.Format.DurationSeconds
		}
		return st, nil
	}

	draft.Draft.Normalize()
	sound, manifest, err := d.pinned(ctx, projectID, draft.InputRefs)
	if err != nil {
		return nil, err
	}
	in := domain.FinalQCCheckInput{ProjectID: projectID, Version: draft.Version, Refs: draft.InputRefs, Chain: l.chain, SoundMix: sound,
		Manifest: manifest, Script: l.scriptAt(draft.InputRefs.Script), CurrentSpec: spec, Draft: draft.Draft, Measures: measures,
		Thresholds: d.thresholds, Now: d.now(), Timeout: d.timeout}
	ev := domain.EvaluateFinalQC(in)
	doc := ev.Doc
	pinnedSpec := draft.Draft.PlatformSpec
	st.Status, st.Version, st.Revision, st.Document, st.Gate, st.PlatformSpec = FinalQCStatusDraft, draft.Version, draft.Revision, &doc, ev.Gate, &pinnedSpec
	st.draft, st.sound, st.manifest, st.eval, st.measureRunning = &draft, sound, manifest, &ev, ev.MeasureRunning
	st.Video = &FinalQCVideoView{Path: sound.VideoWithFinalAudioPath, URL: editFileURL(projectID, sound.VideoWithFinalAudioPath),
		DurationSeconds: manifest.Timeline.TotalSeconds}
	st.Checks = ev.Checks
	st.ErrorCount, st.PendingCount, st.WarningCount = domain.FinalQCCounts(st.Checks)
	st.Blockers = domain.FinalQCLockBlockers(domain.FinalQCLockState{Doc: &doc, MeasureRunning: ev.MeasureRunning, ContentRunning: st.ContentRunning})
	st.CanLock = len(st.Blockers) == 0
	if previous != nil {
		st.previous = previous
		if domain.SameFinalQCContent(doc, previous.Doc) {
			st.UnchangedGate = previous.Doc.Decision.Gate
		}
	}
	return st, nil
}

// finalQCInputViews is the screen's input boxes for the shown pins; a box is
// stale when a newer version than the pinned one is locked, the platform
// spec when the settings changed since it was pinned.
func finalQCInputViews(shown *domain.FinalQCSourceVersions, chain domain.FinalQCChain, specHash string) []FinalQCInputView {
	var refs domain.FinalQCSourceVersions
	if shown != nil {
		refs = *shown
	}
	out := make([]FinalQCInputView, 0, len(domain.FinalQCInputs))
	for _, in := range domain.FinalQCInputs {
		v := FinalQCInputView{Input: in, File: domain.FinalQCInputFiles[in], Step: domain.FinalQCInputSteps[in], State: FinalQCInputLocked}
		switch in {
		case domain.FQInputSoundMix:
			v.Version, v.LatestVersion = refs.SoundMix, chain.LatestSoundMix
		case domain.FQInputEditManifest:
			v.Version, v.LatestVersion = refs.EditManifest, chain.LatestEditManifest
		case domain.FQInputShotReview:
			v.Version, v.LatestVersion = refs.ShotReview, chain.LatestShotReview
		case domain.FQInputAnimationProduction:
			v.Version, v.LatestVersion = refs.AnimationProduction, chain.LatestAnimation
		case domain.FQInputMotionSpec:
			v.Version, v.LatestVersion = refs.MotionSpec, chain.LatestMotion
		case domain.FQInputScript:
			v.Version, v.LatestVersion = refs.Script, chain.LatestScript
		case domain.FQInputPlatformSpec:
			switch {
			case refs.PlatformSpec == "":
				v.State = FinalQCInputMissing
			case refs.PlatformSpec != specHash:
				v.State = FinalQCInputStale
			}
			out = append(out, v)
			continue
		}
		switch {
		case v.Version == 0:
			v.State = FinalQCInputMissing
		case v.LatestVersion > v.Version:
			v.State = FinalQCInputStale
		}
		out = append(out, v)
	}
	return out
}

func (d *FinalQCDesk) measureView(measures []domain.FinalQCMeasureRun) *FinalQCMeasureView {
	if len(measures) == 0 {
		return nil
	}
	r := measures[0]
	v := &FinalQCMeasureView{MeasureNo: r.MeasureNo, Status: r.Status, Error: r.Error, RequestedAt: r.RequestedAt, FinishedAt: r.FinishedAt}
	if r.TimedOut(d.now(), d.timeout) {
		v.Status, v.Error = domain.BuildFailed, domain.FinalQCMeasureTimeoutMessage(d.timeout)
	}
	return v
}

// inputsOutdated reports whether the sound-mix or its chain has a newer locked version than the pins.
func inputsOutdated(checks []domain.FinalQCCheck) bool {
	for _, c := range checks {
		if c.Code == domain.FQInputStale || c.Code == domain.FQChain {
			return true
		}
	}
	return false
}

// draftScreen returns the screen when it shows a draft; with none it is
// domain.ErrFinalQCLocked when a version is locked, domain.ErrFinalQCNoDraft otherwise.
func (d *FinalQCDesk) draftScreen(ctx context.Context, projectID string) (*FinalQCState, error) {
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft == nil {
		if st.LockedVersion > 0 {
			return nil, domain.ErrFinalQCLocked
		}
		return nil, domain.ErrFinalQCNoDraft
	}
	return st, nil
}

// writable returns the screen for a Creator's write on the draft at
// revision: it refuses when the draft moved on and while the sound-mix or its
// chain has a newer locked version.
func (d *FinalQCDesk) writable(ctx context.Context, projectID string, revision int) (*FinalQCState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft.Revision != revision {
		return nil, domain.ErrFinalQCDraftChanged
	}
	if inputsOutdated(st.Checks) {
		return nil, domain.ErrFinalQCInputsOutdated
	}
	return st, nil
}

// save writes the draft rec and returns the screen.
func (d *FinalQCDesk) save(ctx context.Context, projectID string, rec FinalQCRecord) (*FinalQCState, error) {
	if err := d.store.SaveFinalQCDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// --- commands --------------------------------------------------------------------------------

// Refresh pins the latest locked sound-mix, its chain and the platform spec
// now. With no version yet it creates draft v1; otherwise the draft moves to
// the new pin (domain.RefreshFinalQCDraft). When the final video is new, a
// measurement is sent. It is domain.ErrFinalQCInputsMissing with no locked
// sound-mix, domain.ErrFinalQCLocked when a version is locked and no draft is
// open, domain.ErrFinalQCMeasureRunning while a measurement runs, and
// domain.ErrFinalQCMeasureRequestFailed (with the draft saved and the
// measurement recorded failed) when the orchestrator does not take the measurement.
func (d *FinalQCDesk) Refresh(ctx context.Context, projectID string) (*FinalQCState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if l.chain.LatestSoundMix == 0 {
		return nil, domain.ErrFinalQCInputsMissing
	}
	spec, err := d.platformSpec(ctx, projectID)
	if err != nil {
		return nil, err
	}
	sound, err := d.store.SoundVersion(ctx, projectID, l.chain.LatestSoundMix)
	if err != nil {
		return nil, err
	}
	refs := domain.FinalQCRefsOf(l.chain.LatestSoundMix, sound.Doc, spec.Hash())
	st, err := d.draftScreen(ctx, projectID)
	if errors.Is(err, domain.ErrFinalQCNoDraft) {
		rec := FinalQCRecord{ProjectID: projectID, Version: 1, Status: domain.FinalQCRowDraft, InputRefs: refs, Draft: domain.NewFinalQCDraft(spec)}
		if err := d.store.InsertFinalQCDraft(ctx, rec); err != nil {
			return nil, err
		}
		return d.sendMeasure(ctx, projectID, 1, sound.Doc.VideoWithFinalAudioPath)
	}
	if err != nil {
		return nil, err
	}
	if st.measureRunning {
		return nil, domain.ErrFinalQCMeasureRunning
	}
	rec := *st.draft
	videoChanged := st.sound.VideoWithFinalAudioPath != sound.Doc.VideoWithFinalAudioPath
	rec.Draft = domain.RefreshFinalQCDraft(rec.Draft, videoChanged, spec, d.now().UTC())
	rec.InputRefs = refs
	if err := d.store.SaveFinalQCDraft(ctx, rec); err != nil {
		return nil, err
	}
	if !videoChanged {
		return d.State(ctx, projectID)
	}
	return d.sendMeasure(ctx, projectID, rec.Version, sound.Doc.VideoWithFinalAudioPath)
}

// Measure sends a new measurement of the pinned final video. It is
// domain.ErrFinalQCMeasureRunning while one runs,
// domain.ErrFinalQCInputsOutdated while the sound-mix or its chain has a
// newer locked version, and domain.ErrFinalQCMeasureRequestFailed (with the
// measurement recorded failed) when the orchestrator does not take it.
func (d *FinalQCDesk) Measure(ctx context.Context, projectID string) (*FinalQCState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.measureRunning {
		return nil, domain.ErrFinalQCMeasureRunning
	}
	if inputsOutdated(st.Checks) {
		return nil, domain.ErrFinalQCInputsOutdated
	}
	return d.sendMeasure(ctx, projectID, st.draft.Version, st.sound.VideoWithFinalAudioPath)
}

// sendMeasure records a pending measurement of videoPath for the draft
// version and hands it to the orchestrator.
func (d *FinalQCDesk) sendMeasure(ctx context.Context, projectID string, version int, videoPath string) (*FinalQCState, error) {
	if strings.TrimSpace(videoPath) == "" {
		return nil, fmt.Errorf("%w: sound-mix chốt không có video_with_final_audio_path", domain.ErrFinalQCInputsMissing)
	}
	plan := domain.BuildFinalQCMeasurePlan(projectID, videoPath, d.thresholds)
	run, err := d.store.InsertFinalQCMeasure(ctx, projectID, version, d.now().Add(-d.timeout), videoPath, plan)
	if err != nil {
		return nil, err
	}
	if err := d.measures.RequestFinalQCMeasure(ctx, projectID, run.MeasureNo, run.Plan); err != nil {
		reason := "Không gửi được lệnh đo: " + err.Error()
		if ferr := d.store.FinishFinalQCMeasure(ctx, projectID, run.MeasureNo, domain.FinalQCMeasureResult{Status: domain.BuildFailed, Error: reason}); ferr != nil {
			return nil, fmt.Errorf("%w: %v (và không ghi được lỗi vào lượt đo: %v)", domain.ErrFinalQCMeasureRequestFailed, err, ferr)
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrFinalQCMeasureRequestFailed, err)
	}
	return d.State(ctx, projectID)
}

// CancelMeasure drops a pending or running measurement; its outcome is
// refused when it arrives. video-assembly is not stopped.
func (d *FinalQCDesk) CancelMeasure(ctx context.Context, projectID string, measureNo int) (*FinalQCState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if err := d.store.CancelFinalQCMeasure(ctx, projectID, measureNo); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// MeasureResult records the outcome video-assembly reported for a measurement.
func (d *FinalQCDesk) MeasureResult(ctx context.Context, projectID string, measureNo int, result domain.FinalQCMeasureResult) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	if err := result.Validate(); err != nil {
		return err
	}
	if result.Status == domain.BuildFailed {
		result.Measurements = nil
	}
	return d.store.FinishFinalQCMeasure(ctx, projectID, measureNo, result)
}

// SetItem writes the Creator's result and note on an ai or creator item; a
// fail with issue also raises a Creator issue linked to the item.
func (d *FinalQCDesk) SetItem(ctx context.Context, projectID, itemID, result, note string, issue *domain.FinalQCIssueInput, revision int) (*FinalQCState, error) {
	spec, ok := domain.FinalQCItemSpecOf(itemID)
	if !ok {
		return nil, domain.ErrUnknownFinalQCItem
	}
	if issue != nil && result != domain.FQResultFail {
		return nil, fmt.Errorf("%w: issue chỉ đi kèm result fail", domain.ErrInvalidEdit)
	}
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := rec.Draft.Copy()
	now := d.now().UTC()
	if err := domain.SetFinalQCItem(&draft, itemID, result, note, now); err != nil {
		return nil, err
	}
	if issue != nil {
		in := *issue
		item := itemID
		in.ItemID, in.Group = &item, spec.Group
		is, err := domain.NewCreatorIssue(&draft, in, st.manifest, now)
		if err != nil {
			return nil, err
		}
		draft.Issues = append(draft.Issues, is)
	}
	rec.Draft = draft
	return d.save(ctx, projectID, rec)
}

// AddIssue records a Creator issue.
func (d *FinalQCDesk) AddIssue(ctx context.Context, projectID string, in domain.FinalQCIssueInput, revision int) (*FinalQCState, error) {
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := rec.Draft.Copy()
	is, err := domain.NewCreatorIssue(&draft, in, st.manifest, d.now().UTC())
	if err != nil {
		return nil, err
	}
	draft.Issues = append(draft.Issues, is)
	rec.Draft = draft
	return d.save(ctx, projectID, rec)
}

// UpdateIssue writes the Creator's change on an issue (domain.EditFinalQCIssue).
func (d *FinalQCDesk) UpdateIssue(ctx context.Context, projectID, issueID string, p domain.FinalQCIssuePatch, revision int) (*FinalQCState, error) {
	return d.changeIssue(ctx, projectID, issueID, revision, func(is domain.FinalQCIssue, m domain.EditManifest, now time.Time) (domain.FinalQCIssue, error) {
		return domain.EditFinalQCIssue(is, p, m, now)
	})
}

// AcceptIssue accepts an issue, of any severity, with the Creator's note.
func (d *FinalQCDesk) AcceptIssue(ctx context.Context, projectID, issueID, note string, revision int) (*FinalQCState, error) {
	return d.changeIssue(ctx, projectID, issueID, revision, func(is domain.FinalQCIssue, _ domain.EditManifest, now time.Time) (domain.FinalQCIssue, error) {
		return domain.AcceptFinalQCIssue(is, note, now)
	})
}

// AcceptItem accepts, with the Creator's note, a machine item the checklist
// shows failing now (domain.AcceptFinalQCMachineItem).
func (d *FinalQCDesk) AcceptItem(ctx context.Context, projectID, itemID, note string, revision int) (*FinalQCState, error) {
	return d.changeMachineItem(ctx, projectID, itemID, revision, func(draft *domain.FinalQCDraft, it domain.FinalQCItem, now time.Time) error {
		return domain.AcceptFinalQCMachineItem(draft, it, note, now)
	})
}

// UnacceptItem takes back the Creator's acceptance of a machine item
// (domain.UnacceptFinalQCMachineItem).
func (d *FinalQCDesk) UnacceptItem(ctx context.Context, projectID, itemID string, revision int) (*FinalQCState, error) {
	return d.changeMachineItem(ctx, projectID, itemID, revision, domain.UnacceptFinalQCMachineItem)
}

// changeMachineItem runs change on a copy of the draft with the item as the
// checklist of the screen shows it now, then saves the draft.
func (d *FinalQCDesk) changeMachineItem(ctx context.Context, projectID, itemID string, revision int,
	change func(*domain.FinalQCDraft, domain.FinalQCItem, time.Time) error) (*FinalQCState, error) {
	if _, ok := domain.FinalQCItemSpecOf(itemID); !ok {
		return nil, domain.ErrUnknownFinalQCItem
	}
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	it, ok := st.Document.Checklist.Item(itemID)
	if !ok {
		return nil, domain.ErrUnknownFinalQCItem
	}
	rec := *st.draft
	draft := rec.Draft.Copy()
	if err := change(&draft, it, d.now().UTC()); err != nil {
		return nil, err
	}
	rec.Draft = draft
	return d.save(ctx, projectID, rec)
}

func (d *FinalQCDesk) changeIssue(ctx context.Context, projectID, issueID string, revision int,
	change func(domain.FinalQCIssue, domain.EditManifest, time.Time) (domain.FinalQCIssue, error)) (*FinalQCState, error) {
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := rec.Draft.Copy()
	i := domain.FinalQCIssueIndex(draft.Issues, issueID)
	if i < 0 {
		return nil, domain.ErrUnknownFinalQCIssue
	}
	is, err := change(draft.Issues[i], st.manifest, d.now().UTC())
	if err != nil {
		return nil, err
	}
	draft.Issues[i] = is
	rec.Draft = draft
	return d.save(ctx, projectID, rec)
}

// DeleteIssue removes a Creator issue; a machine issue is domain.ErrFinalQCMachineIssue.
func (d *FinalQCDesk) DeleteIssue(ctx context.Context, projectID, issueID string, revision int) (*FinalQCState, error) {
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := rec.Draft.Copy()
	i := domain.FinalQCIssueIndex(draft.Issues, issueID)
	if i < 0 {
		return nil, domain.ErrUnknownFinalQCIssue
	}
	if draft.Issues[i].Source == domain.FQSourceMachine {
		return nil, domain.ErrFinalQCMachineIssue
	}
	draft.Issues = append(draft.Issues[:i], draft.Issues[i+1:]...)
	rec.Draft = draft
	return d.save(ctx, projectID, rec)
}

// Lock writes the draft, read afresh (licence expiry included, as of now), as
// the locked document with the Creator's gate, whatever the machine
// suggests: pass, pass_with_notes or fail, else domain.ErrInvalidEdit. A
// measure or AI review still running is a *domain.FinalQCLockError; the same
// content and gate as the latest locked version is domain.ErrNothingToLock.
// See ADR-0073.
func (d *FinalQCDesk) Lock(ctx context.Context, projectID, gate, note string) (*FinalQCState, error) {
	if err := domain.ValidFinalQCDecision(gate); err != nil {
		return nil, err
	}
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.CanLock {
		return nil, &domain.FinalQCLockError{Blockers: st.Blockers}
	}
	at := d.now().UTC()
	rec := *st.draft
	rec.Note, rec.LockedAt = clipNote(note), &at
	doc := domain.LockFinalQC(*st.Document, gate, rec.Note, at)
	if st.previous != nil && domain.SameFinalQC(doc, st.previous.Doc) {
		return nil, domain.ErrNothingToLock
	}
	if err := d.store.LockFinalQCDraft(ctx, rec, doc); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Unlock opens draft version+1 from the latest locked version, copying its
// pins, the Creator's results, the issues, the content review and the issue
// numbering. Step 21 closes until the next lock. It is
// domain.ErrFinalQCDraftExists with a draft, domain.ErrFinalQCNotLocked with
// no locked version.
func (d *FinalQCDesk) Unlock(ctx context.Context, projectID string) (*FinalQCState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.FinalQCDraft(ctx, projectID); err == nil {
		return nil, domain.ErrFinalQCDraftExists
	} else if !errors.Is(err, domain.ErrFinalQCNoDraft) {
		return nil, err
	}
	versions, err := d.store.FinalQCVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrFinalQCNotLocked
	}
	locked, err := d.store.FinalQCVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	rec := FinalQCRecord{ProjectID: projectID, Version: locked.Version + 1, Status: domain.FinalQCRowDraft, InputRefs: locked.InputRefs,
		Draft: finalQCDraftOf(locked.Doc)}
	if err := d.store.InsertFinalQCDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// finalQCDraftOf is the draft a locked document reopens as.
func finalQCDraftOf(doc domain.FinalQC) domain.FinalQCDraft {
	draft := domain.FinalQCDraft{Items: map[string]domain.FinalQCItemState{}, Issues: append([]domain.FinalQCIssue{}, doc.Issues...),
		ContentReview: doc.ContentReview, PlatformSpec: doc.PlatformSpec}
	for _, it := range doc.Checklist.All() {
		if it.Kind == domain.FQKindMachine {
			continue
		}
		result := it.Result
		if result == domain.FQResultAccepted {
			result = domain.FQResultFail
		}
		draft.Items[it.ItemID] = domain.FinalQCItemState{Result: result, Note: it.Note, CheckedAt: it.CheckedAt}
	}
	for _, is := range doc.Issues {
		var n int
		if _, err := fmt.Sscanf(strings.TrimPrefix(is.IssueID, domain.FinalQCIssuePrefix), "%d", &n); err == nil && n > draft.NextIssueSeq {
			draft.NextIssueSeq = n
		}
	}
	draft.Normalize()
	return draft
}

// FinalQCVersionDetail is one locked version with its document.
type FinalQCVersionDetail struct {
	Version   int                          `json:"version"`
	Status    string                       `json:"status"`
	Note      string                       `json:"note"`
	LockedAt  *time.Time                   `json:"locked_at"`
	InputRefs domain.FinalQCSourceVersions `json:"input_refs"`
	Document  domain.FinalQC               `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *FinalQCDesk) Version(ctx context.Context, projectID string, version int) (FinalQCVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return FinalQCVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.FinalQCVersion(ctx, projectID, version)
	if err != nil {
		return FinalQCVersionDetail{}, err
	}
	return FinalQCVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt, InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns final-qc.json: the draft as it would be locked when draft
// is set, locked version n when n > 0, the latest locked version otherwise.
// Nothing there is domain.ErrNoVersion.
func (d *FinalQCDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.FinalQC, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.FinalQC{}, ErrNoProjectID
	}
	if draft {
		st, err := d.State(ctx, projectID)
		if err != nil {
			return domain.FinalQC{}, err
		}
		if st.draft == nil {
			return domain.FinalQC{}, domain.ErrNoVersion
		}
		return *st.Document, nil
	}
	if n <= 0 {
		versions, err := d.store.FinalQCVersions(ctx, projectID)
		if err != nil {
			return domain.FinalQC{}, err
		}
		if len(versions) == 0 {
			return domain.FinalQC{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.FinalQCVersion(ctx, projectID, n)
	return rec.Doc, err
}

// Report returns final-qc-report.md of the same document Document returns.
func (d *FinalQCDesk) Report(ctx context.Context, projectID string, n int, draft bool) (string, error) {
	doc, err := d.Document(ctx, projectID, n, draft)
	if err != nil {
		return "", err
	}
	return domain.FinalQCReport(doc), nil
}

// Gate says whether step 21 may run (domain.FinalQCGate). It reads only
// visual-db and the latest locked script, so step 21 can call it at its entry.
func (d *FinalQCDesk) Gate(ctx context.Context, projectID string) (domain.FinalQCGateResult, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return domain.FinalQCGateResult{}, err
	}
	in := domain.FinalQCGateInput{Chain: l.chain}
	if _, err := d.store.FinalQCDraft(ctx, projectID); err == nil {
		in.HasDraft = true
	} else if !errors.Is(err, domain.ErrFinalQCNoDraft) {
		return domain.FinalQCGateResult{}, err
	}
	versions, err := d.store.FinalQCVersions(ctx, projectID)
	if err != nil {
		return domain.FinalQCGateResult{}, err
	}
	if len(versions) > 0 {
		rec, err := d.store.FinalQCVersion(ctx, projectID, versions[len(versions)-1].Version)
		if err != nil {
			return domain.FinalQCGateResult{}, err
		}
		in.Latest = &rec.Doc
	}
	return domain.FinalQCGate(in), nil
}
