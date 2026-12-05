package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"visual/internal/domain"
)

// RunScopeAnimatic is the running-register scope of step 14; its one key is
// the AI review of the animatic.
const RunScopeAnimatic = "animatic"

const animaticReviewRunKey = "review"

// AnimaticRecord is one row of animatic_review_versions: the draft or a locked version.
type AnimaticRecord struct {
	ProjectID    string
	Version      int
	Status       string
	Doc          domain.AnimaticReview
	InputRefs    domain.AnimaticSourceVersions
	NextIssueSeq int
	Revision     int
	Note         string
	LockedAt     *time.Time
}

// AnimaticStorePort keeps step 14's draft, locked versions and builds in
// visual-db and reads the locked motion-spec and visual concept.
type AnimaticStorePort interface {
	LatestConceptVersion(ctx context.Context, projectID string) (VersionRecord, error)
	Version(ctx context.Context, projectID string, version int) (VersionRecord, error)
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	MotionVersion(ctx context.Context, projectID string, version int) (MotionRecord, error)
	// AnimaticDraft returns the draft, or domain.ErrReviewNoDraft.
	AnimaticDraft(ctx context.Context, projectID string) (AnimaticRecord, error)
	// AnimaticVersions lists the locked versions without documents, oldest first.
	AnimaticVersions(ctx context.Context, projectID string) ([]AnimaticRecord, error)
	// AnimaticVersion returns one locked version, or domain.ErrNoVersion.
	AnimaticVersion(ctx context.Context, projectID string, version int) (AnimaticRecord, error)
	// InsertAnimaticDraft adds the draft; a second draft is domain.ErrReviewDraftExists.
	InsertAnimaticDraft(ctx context.Context, rec AnimaticRecord) error
	// SaveAnimaticDraft writes the draft if its revision is still rec.Revision;
	// otherwise domain.ErrReviewDraftChanged.
	SaveAnimaticDraft(ctx context.Context, rec AnimaticRecord) error
	// LockAnimaticDraft turns the draft into a locked version if its revision is
	// still rec.Revision; otherwise domain.ErrReviewDraftChanged.
	LockAnimaticDraft(ctx context.Context, rec AnimaticRecord) error
	// LatestAnimaticBuild returns the newest build, or domain.ErrUnknownBuild.
	LatestAnimaticBuild(ctx context.Context, projectID string) (domain.AnimaticBuild, error)
	// AnimaticBuild returns build n, or domain.ErrUnknownBuild.
	AnimaticBuild(ctx context.Context, projectID string, buildNo int) (domain.AnimaticBuild, error)
	// InsertAnimaticBuild adds a pending build with the next number and returns it.
	InsertAnimaticBuild(ctx context.Context, projectID string, plan func(buildNo int) (domain.AnimaticPlan, error), refs domain.AnimaticBuildRefs) (domain.AnimaticBuild, error)
	// FinishAnimaticBuild records the outcome of a pending or running build;
	// otherwise domain.ErrBuildFinished, or domain.ErrUnknownBuild.
	FinishAnimaticBuild(ctx context.Context, projectID string, buildNo int, result domain.AnimaticBuildResult) error
	// AnimaticModel returns the video's model of step 14; "" is the step default.
	AnimaticModel(ctx context.Context, projectID string) (string, error)
	SetAnimaticModel(ctx context.Context, projectID, model string) error
}

// VoiceRequest asks authoring-service about the voice of the lines of a locked
// script: report only, read what is missing, or read every line again.
type VoiceRequest struct {
	ScriptVersion int      `json:"script_version"`
	LineIDs       []string `json:"line_ids"`
	Force         bool     `json:"force"`
	ReportOnly    bool     `json:"report_only"`
}

// AnimaticVoicePort gets the temporary voice-over read by authoring-service.
type AnimaticVoicePort interface {
	EnsureVoice(ctx context.Context, projectID string, req VoiceRequest) (domain.VoiceReport, error)
}

// AnimaticBuildPort hands a build to the orchestrator, which relays it to video-assembly.
type AnimaticBuildPort interface {
	RequestAnimatic(ctx context.Context, projectID string, buildNo int, plan domain.AnimaticPlan) error
}

// AnimaticReviewDesk is step 14 "Animatic & duyệt tiền kỳ": it gets the
// temporary voice-over read, has the animatic built from the locked
// motion-spec, keeps the review's issues and decision, checks it with no AI,
// and locks versions. See ADR-0060 and ADR-0061.
type AnimaticReviewDesk struct {
	store     AnimaticStorePort
	rendering MotionRenderingPort
	authoring AuthoringInputPort
	voice     AnimaticVoicePort
	builds    AnimaticBuildPort
	running   *runningSet
	now       func() time.Time

	llm       LLMPort
	prompts   PromptLibraryPort
	models    ModelCatalogPort
	maxTokens int
}

// NewAnimaticReviewDesk wires the desk.
func NewAnimaticReviewDesk(store AnimaticStorePort, rendering MotionRenderingPort, authoring AuthoringInputPort,
	voice AnimaticVoicePort, builds AnimaticBuildPort) *AnimaticReviewDesk {
	return &AnimaticReviewDesk{store: store, rendering: rendering, authoring: authoring, voice: voice, builds: builds, now: time.Now}
}

// WithRunRegistry shares the service's register of running AI commands.
func (d *AnimaticReviewDesk) WithRunRegistry(r *RunRegistry) *AnimaticReviewDesk {
	d.running = r.Scope(RunScopeAnimatic)
	return d
}

func (d *AnimaticReviewDesk) reviewRunning(projectID string) bool {
	return d.running != nil && d.running.has(projectID, animaticReviewRunKey)
}

// --- inputs ----------------------------------------------------------------------

// animaticLatest is the latest locked motion-spec and visual concept, and the
// storyboard and script that motion-spec was written from.
type animaticLatest struct {
	versions domain.AnimaticSourceVersions
	motion   *MotionRecord
	// storyboard and script are the latest locked versions upstream, shown so
	// the Creator sees that step 13 is behind them.
	storyboard int
	script     int
}

func (d *AnimaticReviewDesk) latest(ctx context.Context, projectID string) (*animaticLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &animaticLatest{}
	motions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(motions); n > 0 {
		rec, err := d.store.MotionVersion(ctx, projectID, motions[n-1].Version)
		if err != nil {
			return nil, err
		}
		l.motion = &rec
		l.versions.MotionSpec = rec.Version
		l.versions.Storyboard, l.versions.Script = rec.Doc.SourceVersions.Storyboard, rec.Doc.SourceVersions.Script
	}
	cv, err := d.store.LatestConceptVersion(ctx, projectID)
	if err == nil {
		l.versions.VisualConcept = cv.Version
	} else if !errors.Is(err, domain.ErrNoVersion) {
		return nil, err
	}
	if sb, err := d.rendering.LatestStoryboard(ctx, projectID); err == nil {
		l.storyboard = sb.Version
	} else if !errors.Is(err, domain.ErrNoVersion) {
		return nil, err
	}
	if sv, err := d.authoring.LatestScriptVersion(ctx, projectID); err == nil {
		l.script = sv.Version
	} else if !errors.Is(err, domain.ErrScriptNotLocked) {
		return nil, err
	}
	return l, nil
}

func (l *animaticLatest) requireMotion() error {
	if l.motion == nil {
		return domain.ErrReviewInputsMissing
	}
	return nil
}

// stale reports whether the draft pins an older motion-spec or visual concept than the latest.
func (l *animaticLatest) stale(pinned domain.AnimaticSourceVersions) bool {
	return pinned.MotionSpec != l.versions.MotionSpec || pinned.VisualConcept != l.versions.VisualConcept
}

// pinnedMotion reads the motion-spec version the draft pins.
func (d *AnimaticReviewDesk) pinnedMotion(ctx context.Context, projectID string, v int, l *animaticLatest) (domain.MotionSpec, error) {
	if l.motion != nil && l.motion.Version == v {
		return l.motion.Doc, nil
	}
	rec, err := d.store.MotionVersion(ctx, projectID, v)
	return rec.Doc, err
}

// voiceReport asks authoring-service where the voice of every line stands, without asking for any reading.
func (d *AnimaticReviewDesk) voiceReport(ctx context.Context, projectID string, motion domain.MotionSpec, scriptVersion int) (domain.VoiceReport, error) {
	ids := domain.AnimaticLineIDs(motion)
	if len(ids) == 0 {
		return domain.VoiceReport{Lines: []domain.VoiceLineState{}}, nil
	}
	return d.voice.EnsureVoice(ctx, projectID, VoiceRequest{ScriptVersion: scriptVersion, LineIDs: ids, ReportOnly: true})
}

// --- the draft ------------------------------------------------------------------------

func (d *AnimaticReviewDesk) draft(ctx context.Context, projectID string) (AnimaticRecord, error) {
	rec, err := d.store.AnimaticDraft(ctx, projectID)
	if !errors.Is(err, domain.ErrReviewNoDraft) {
		return rec, err
	}
	versions, verr := d.store.AnimaticVersions(ctx, projectID)
	if verr != nil {
		return rec, verr
	}
	if len(versions) > 0 {
		return rec, domain.ErrReviewLocked
	}
	return rec, domain.ErrReviewNoDraft
}

// save writes the draft with the machine part of the document recomputed.
func (d *AnimaticReviewDesk) save(ctx context.Context, rec AnimaticRecord) error {
	rec.Doc.SourceVersions = rec.InputRefs
	if rec.Doc.Issues == nil {
		rec.Doc.Issues = []domain.AnimaticIssue{}
	}
	return d.store.SaveAnimaticDraft(ctx, rec)
}

// --- the screen -----------------------------------------------------------------------

// AnimaticInputView is one input box of the screen. The voice-over box adds
// how many lines have a voice file and the voice they are read with.
type AnimaticInputView struct {
	Input         domain.AnimaticInputName `json:"input"`
	File          string                   `json:"file"`
	Step          int                      `json:"step"`
	Version       int                      `json:"version"`
	LatestVersion int                      `json:"latest_version"`
	State         string                   `json:"state"`
	LinesReady    *int                     `json:"lines_ready,omitempty"`
	LinesTotal    *int                     `json:"lines_total,omitempty"`
	VoiceID       string                   `json:"voice_id,omitempty"`
}

// Input box states. The voice-over box is ready, reading or missing.
const (
	AnimaticInputLocked  = "locked"
	AnimaticInputMissing = "missing"
	AnimaticInputStale   = "stale"
	AnimaticVoiceReady   = "ready"
	AnimaticVoiceReading = "reading"
)

// AnimaticBuildView is the newest build: its number, status, error and times.
type AnimaticBuildView struct {
	BuildNo     int        `json:"build_no"`
	Status      string     `json:"status"`
	Error       string     `json:"error"`
	RequestedAt time.Time  `json:"requested_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

// AnimaticVersionView is one locked version in the history.
type AnimaticVersionView struct {
	Version  int        `json:"version"`
	Note     string     `json:"note"`
	LockedAt *time.Time `json:"locked_at"`
	Decision *string    `json:"decision"`
}

// AnimaticState is the whole screen of step 14.
type AnimaticState struct {
	Inputs        []AnimaticInputView    `json:"inputs"`
	CanBuild      bool                   `json:"can_build"`
	BuildBlocker  string                 `json:"build_blocker"`
	Build         *AnimaticBuildView     `json:"build"`
	Status        string                 `json:"status"`
	Version       int                    `json:"version"`
	Revision      int                    `json:"revision"`
	Document      *domain.AnimaticReview `json:"document"`
	Checks        []domain.AnimaticCheck `json:"checks"`
	ErrorCount    int                    `json:"error_count"`
	WarningCount  int                    `json:"warning_count"`
	Blockers      []string               `json:"blockers"`
	CanLock       bool                   `json:"can_lock"`
	CanContinue   bool                   `json:"can_continue"`
	ReviewRunning bool                   `json:"review_running"`
	LockedVersion int                    `json:"locked_version"`
	LockedAt      *time.Time             `json:"locked_at"`
	Versions      []AnimaticVersionView  `json:"versions"`
	Model         string                 `json:"model"`
	DefaultModel  string                 `json:"default_model"`
	Models        []ModelOption          `json:"models"`

	nothingNew bool
}

// Screen statuses.
const (
	AnimaticStatusEmpty  = "empty"
	AnimaticStatusDraft  = "draft"
	AnimaticStatusLocked = "locked"
)

// State returns the screen.
func (d *AnimaticReviewDesk) State(ctx context.Context, projectID string) (*AnimaticState, error) {
	st, err := d.screen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return d.withModels(ctx, projectID, st)
}

func (d *AnimaticReviewDesk) latestBuild(ctx context.Context, projectID string) (*domain.AnimaticBuild, error) {
	b, err := d.store.LatestAnimaticBuild(ctx, projectID)
	if errors.Is(err, domain.ErrUnknownBuild) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (d *AnimaticReviewDesk) buildView(b *domain.AnimaticBuild) *AnimaticBuildView {
	if b == nil {
		return nil
	}
	v := &AnimaticBuildView{BuildNo: b.BuildNo, Status: b.Status, Error: b.Error, RequestedAt: b.RequestedAt, FinishedAt: b.FinishedAt}
	if b.TimedOut(d.now()) {
		v.Status = domain.BuildFailed
		v.Error = fmt.Sprintf("Không nhận được kết quả dựng sau %d phút. Dựng lại.", int(domain.AnimaticBuildTimeout.Minutes()))
	}
	return v
}

func (d *AnimaticReviewDesk) screen(ctx context.Context, projectID string) (*AnimaticState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.AnimaticVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &AnimaticState{Inputs: []AnimaticInputView{}, Checks: []domain.AnimaticCheck{}, Blockers: []string{},
		Versions: []AnimaticVersionView{}, Status: AnimaticStatusEmpty, Models: []ModelOption{}}
	var latestLocked *AnimaticRecord
	for i, v := range versions {
		view := AnimaticVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt}
		if i == len(versions)-1 {
			rec, err := d.store.AnimaticVersion(ctx, projectID, v.Version)
			if err != nil {
				return nil, err
			}
			latestLocked = &rec
			view.Decision = rec.Doc.Decision
			st.LockedVersion, st.LockedAt = rec.Version, rec.LockedAt
			st.CanContinue = rec.Doc.Decision != nil && *rec.Doc.Decision == domain.AnimaticApprove
		}
		st.Versions = append(st.Versions, view)
	}
	draft, err := d.store.AnimaticDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrReviewNoDraft) {
		return nil, err
	}
	build, err := d.latestBuild(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st.Build = d.buildView(build)
	st.ReviewRunning = d.reviewRunning(projectID)

	shown := l.versions
	switch {
	case hasDraft:
		shown = draft.InputRefs
	case latestLocked != nil:
		shown = latestLocked.InputRefs
	}
	var voice domain.VoiceReport
	var motion domain.MotionSpec
	if shown.MotionSpec > 0 {
		if motion, err = d.pinnedMotion(ctx, projectID, shown.MotionSpec, l); err != nil {
			return nil, err
		}
		if voice, err = d.voiceReport(ctx, projectID, motion, shown.Script); err != nil {
			return nil, err
		}
	}
	st.Inputs = inputViews(shown, l, voice)

	switch {
	case l.motion == nil:
		st.BuildBlocker = domain.ErrReviewInputsMissing.Error()
	case !hasDraft && latestLocked != nil:
		st.BuildBlocker = domain.ErrReviewLocked.Error()
	case !hasDraft:
		st.BuildBlocker = domain.ErrReviewNoDraft.Error()
	case l.stale(draft.InputRefs):
		st.BuildBlocker = domain.ErrReviewInputsOutdated.Error()
	case build != nil && build.Running(d.now()):
		st.BuildBlocker = domain.ErrBuildRunning.Error()
	case voice.Ready() != len(voice.Lines):
		st.BuildBlocker = (&domain.VoiceNotReadyError{Lines: notReadyLines(voice)}).Error()
	}
	st.CanBuild = st.BuildBlocker == ""

	if !hasDraft {
		st.Blockers = append(st.Blockers, "Chưa có bản nháp animatic-review.")
		if latestLocked != nil {
			doc := latestLocked.Doc
			st.Status, st.Version, st.Document = AnimaticStatusLocked, latestLocked.Version, &doc
		}
		return st, nil
	}
	st.Status, st.Version, st.Revision = AnimaticStatusDraft, draft.Version, draft.Revision
	doc := draft.Doc
	st.Document = &doc
	used, err := d.usedBuild(ctx, projectID, draft.Doc)
	if err != nil {
		return nil, err
	}
	st.Checks = domain.AnimaticChecks(domain.AnimaticCheckInput{Doc: draft.Doc, Pinned: draft.InputRefs, Latest: l.versions,
		Motion: motion, Build: used, VoiceHash: voice.Hash()})
	st.ErrorCount = domain.AnimaticErrorCount(st.Checks)
	st.WarningCount = len(st.Checks) - st.ErrorCount
	if l.motion == nil {
		st.Blockers = append(st.Blockers, domain.ErrReviewInputsMissing.Error())
	}
	if st.ErrorCount > 0 {
		st.Blockers = append(st.Blockers, fmt.Sprintf("Còn %d lỗi máy kiểm.", st.ErrorCount))
	}
	if build != nil && build.Running(d.now()) {
		st.Blockers = append(st.Blockers, "Animatic đang dựng.")
	}
	if st.ReviewRunning {
		st.Blockers = append(st.Blockers, "AI đang rà animatic.")
	}
	if latestLocked != nil && sameAnimaticContent(latestLocked.Doc, draft.Doc) {
		st.nothingNew = true
		st.Blockers = append(st.Blockers, fmt.Sprintf("Không có thay đổi so với v%d.", latestLocked.Version))
	}
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

// usedBuild is the build the draft's animatic came from; nil with no animatic.
func (d *AnimaticReviewDesk) usedBuild(ctx context.Context, projectID string, doc domain.AnimaticReview) (*domain.AnimaticBuild, error) {
	if doc.Animatic == nil {
		return nil, nil
	}
	b, err := d.store.AnimaticBuild(ctx, projectID, doc.Animatic.BuildNo)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func notReadyLines(v domain.VoiceReport) []string {
	out := []string{}
	for _, l := range v.Lines {
		if l.State != domain.VoiceReady {
			out = append(out, l.LineID)
		}
	}
	return out
}

func inputViews(shown domain.AnimaticSourceVersions, l *animaticLatest, voice domain.VoiceReport) []AnimaticInputView {
	box := func(in domain.AnimaticInputName, version, latest int) AnimaticInputView {
		v := AnimaticInputView{Input: in, File: domain.AnimaticInputFiles[in], Step: domain.AnimaticInputSteps[in],
			Version: version, LatestVersion: latest, State: AnimaticInputLocked}
		switch {
		case latest == 0:
			v.State = AnimaticInputMissing
		case version != latest:
			v.State = AnimaticInputStale
		}
		return v
	}
	out := []AnimaticInputView{
		box(domain.AnimaticInputMotionSpec, shown.MotionSpec, l.versions.MotionSpec),
		box(domain.AnimaticInputStoryboard, shown.Storyboard, l.storyboard),
		box(domain.AnimaticInputScript, shown.Script, l.script),
		box(domain.AnimaticInputVisualConcept, shown.VisualConcept, l.versions.VisualConcept),
	}
	ready, total := voice.Ready(), len(voice.Lines)
	vo := AnimaticInputView{Input: domain.AnimaticInputVoiceover, File: domain.AnimaticInputFiles[domain.AnimaticInputVoiceover],
		Step: domain.AnimaticInputSteps[domain.AnimaticInputVoiceover], LinesReady: &ready, LinesTotal: &total, VoiceID: voice.VoiceID,
		State: AnimaticInputMissing}
	switch {
	case total > 0 && ready == total:
		vo.State = AnimaticVoiceReady
	case voice.Reading() > 0:
		vo.State = AnimaticVoiceReading
	}
	return append(out, vo)
}

// sameAnimaticContent reports whether two documents pin the same inputs and
// hold the same animatic, issues and decision.
func sameAnimaticContent(a, b domain.AnimaticReview) bool {
	key := func(r domain.AnimaticReview) ([]byte, error) {
		return json.Marshal(struct {
			V domain.AnimaticSourceVersions
			A *domain.AnimaticInfo
			I []domain.AnimaticIssue
			D *string
		}{r.SourceVersions, r.Animatic, r.Issues, r.Decision})
	}
	ka, errA := key(a)
	kb, errB := key(b)
	return errA == nil && errB == nil && bytes.Equal(ka, kb)
}

// --- commands -------------------------------------------------------------------------

// Refresh pins the latest locked motion-spec (with the storyboard and script it
// was written from) and visual concept. With no version at all it creates
// draft v1. Issues, the animatic and the decision are kept. It is
// domain.ErrReviewInputsMissing with no locked motion-spec, and
// domain.ErrReviewLocked with no draft and a locked version.
func (d *AnimaticReviewDesk) Refresh(ctx context.Context, projectID string) (*AnimaticState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := l.requireMotion(); err != nil {
		return nil, err
	}
	rec, err := d.draft(ctx, projectID)
	creating := errors.Is(err, domain.ErrReviewNoDraft)
	if err != nil && !creating {
		return nil, err
	}
	if creating {
		rec = AnimaticRecord{ProjectID: projectID, Version: 1, Status: domain.AnimaticRowDraft,
			Doc: domain.NewAnimaticReview(projectID, 1), NextIssueSeq: 1}
	}
	rec.InputRefs = l.versions
	rec.Doc.SourceVersions = l.versions
	if creating {
		if err := d.store.InsertAnimaticDraft(ctx, rec); err != nil {
			return nil, err
		}
	} else if err := d.save(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// pinnedDraft reads the draft, the latest versions and the motion-spec it pins.
func (d *AnimaticReviewDesk) pinnedDraft(ctx context.Context, projectID string) (AnimaticRecord, *animaticLatest, domain.MotionSpec, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return AnimaticRecord{}, nil, domain.MotionSpec{}, err
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return AnimaticRecord{}, nil, domain.MotionSpec{}, err
	}
	motion, err := d.pinnedMotion(ctx, projectID, rec.InputRefs.MotionSpec, l)
	if err != nil {
		return AnimaticRecord{}, nil, domain.MotionSpec{}, err
	}
	return rec, l, motion, nil
}

// Voice asks authoring-service to read the lines without a current voice file
// or, with force, every line again.
func (d *AnimaticReviewDesk) Voice(ctx context.Context, projectID string, force bool) (*AnimaticState, error) {
	rec, _, motion, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if ids := domain.AnimaticLineIDs(motion); len(ids) > 0 {
		req := VoiceRequest{ScriptVersion: rec.InputRefs.Script, LineIDs: ids, Force: force}
		if _, err := d.voice.EnsureVoice(ctx, projectID, req); err != nil {
			return nil, err
		}
	}
	return d.State(ctx, projectID)
}

// Build plans an animatic from the pinned motion-spec and the ready voice-over
// and hands it to the orchestrator. It is domain.ErrReviewInputsOutdated when
// an input moved on, domain.ErrBuildRunning while a build waits for its
// outcome, a *domain.VoiceNotReadyError or *domain.FramesMissingError when the
// plan cannot be made, and domain.ErrBuildRequestFailed (with the build
// recorded failed) when the orchestrator does not take it.
func (d *AnimaticReviewDesk) Build(ctx context.Context, projectID string) (*AnimaticState, error) {
	rec, l, motion, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := l.requireMotion(); err != nil {
		return nil, err
	}
	if l.stale(rec.InputRefs) {
		return nil, domain.ErrReviewInputsOutdated
	}
	if b, err := d.latestBuild(ctx, projectID); err != nil {
		return nil, err
	} else if b != nil && b.Running(d.now()) {
		return nil, domain.ErrBuildRunning
	}
	voice, err := d.voiceReport(ctx, projectID, motion, rec.InputRefs.Script)
	if err != nil {
		return nil, err
	}
	refs := domain.AnimaticBuildRefs{MotionSpec: rec.InputRefs.MotionSpec, Storyboard: rec.InputRefs.Storyboard,
		Script: rec.InputRefs.Script, VoiceHash: voice.Hash(), VoiceID: voice.VoiceID}
	build, err := d.store.InsertAnimaticBuild(ctx, projectID, func(n int) (domain.AnimaticPlan, error) {
		return domain.BuildAnimaticPlan(projectID, n, motion, voice)
	}, refs)
	if err != nil {
		return nil, err
	}
	if err := d.builds.RequestAnimatic(ctx, projectID, build.BuildNo, build.Plan); err != nil {
		reason := "Không gửi được lệnh dựng: " + err.Error()
		if ferr := d.store.FinishAnimaticBuild(ctx, projectID, build.BuildNo, domain.AnimaticBuildResult{Status: domain.BuildFailed, Error: reason}); ferr != nil {
			return nil, fmt.Errorf("%w: %v (và không ghi được lỗi vào bản dựng: %v)", domain.ErrBuildRequestFailed, err, ferr)
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrBuildRequestFailed, err)
	}
	return d.State(ctx, projectID)
}

// maxDraftWrites bounds the retries of a write that races other writes of the draft.
const maxDraftWrites = 3

// BuildResult records the outcome video-assembly reported for a build. A ready
// build becomes the draft's animatic (its summary is kept) when there is a
// draft; with none the outcome is only recorded on the build.
func (d *AnimaticReviewDesk) BuildResult(ctx context.Context, projectID string, buildNo int, result domain.AnimaticBuildResult) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	if err := result.Validate(); err != nil {
		return err
	}
	if err := d.store.FinishAnimaticBuild(ctx, projectID, buildNo, result); err != nil {
		return err
	}
	if result.Status != domain.BuildReady {
		return nil
	}
	build, err := d.store.AnimaticBuild(ctx, projectID, buildNo)
	if err != nil {
		return err
	}
	target := 0.0
	if mv, err := d.store.MotionVersion(ctx, projectID, build.InputRefs.MotionSpec); err == nil {
		target = mv.Doc.Timing.TotalPlannedSeconds
	} else if !errors.Is(err, domain.ErrNoVersion) {
		return err
	}
	builtAt := d.now().UTC()
	if build.FinishedAt != nil {
		builtAt = *build.FinishedAt
	}
	for attempt := 0; attempt < maxDraftWrites; attempt++ {
		rec, err := d.store.AnimaticDraft(ctx, projectID)
		if errors.Is(err, domain.ErrReviewNoDraft) {
			return nil
		}
		if err != nil {
			return err
		}
		summary := ""
		if rec.Doc.Animatic != nil {
			summary = rec.Doc.Animatic.Summary
		}
		rec.Doc.Animatic = &domain.AnimaticInfo{
			AnimaticPath: domain.ProjectRelativePath(projectID, result.AnimaticPath), VoiceoverTempPath: domain.ProjectRelativePath(projectID, result.VoiceoverTempPath),
			DurationSeconds: result.DurationSeconds, TargetDurationSeconds: target, BuiltAt: builtAt, BuildNo: buildNo,
			VoiceID: build.InputRefs.VoiceID, Shots: build.Plan.Spans(), Summary: summary,
		}
		err = d.save(ctx, rec)
		if !errors.Is(err, domain.ErrReviewDraftChanged) {
			return err
		}
	}
	return domain.ErrReviewDraftChanged
}

// UpdateSummary writes the Creator's summary of the animatic.
func (d *AnimaticReviewDesk) UpdateSummary(ctx context.Context, projectID, summary string) (*AnimaticState, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Doc.Animatic == nil {
		return nil, domain.ErrNoAnimatic
	}
	rec.Doc.Animatic.Summary = strings.TrimSpace(summary)
	if err := d.save(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// AddIssue adds the Creator's issue with the next ANI number, open.
func (d *AnimaticReviewDesk) AddIssue(ctx context.Context, projectID string, in domain.AnimaticIssueInput) (*AnimaticState, error) {
	if err := in.Validate(false); err != nil {
		return nil, err
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rec.Doc.Issues = append(rec.Doc.Issues, in.Issue(domain.AnimaticIssueID(rec.NextIssueSeq), domain.IssueSourceCreator, domain.IssueOpen))
	rec.NextIssueSeq++
	if err := d.save(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// UpdateIssue replaces an issue's fields and status; its id and source stay.
func (d *AnimaticReviewDesk) UpdateIssue(ctx context.Context, projectID, issueID string, in domain.AnimaticIssueInput, status string) (*AnimaticState, error) {
	if err := in.Validate(false); err != nil {
		return nil, err
	}
	if status != domain.IssueOpen && status != domain.IssueResolved {
		return nil, fmt.Errorf("%w: status %q phải là open hoặc resolved", domain.ErrInvalidEdit, status)
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	i := rec.Doc.Issue(issueID)
	if i < 0 {
		return nil, domain.ErrUnknownIssue
	}
	rec.Doc.Issues[i] = in.Issue(issueID, rec.Doc.Issues[i].Source, status)
	if err := d.save(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// DeleteIssue removes an issue; its number is not given out again.
func (d *AnimaticReviewDesk) DeleteIssue(ctx context.Context, projectID, issueID string) (*AnimaticState, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	i := rec.Doc.Issue(issueID)
	if i < 0 {
		return nil, domain.ErrUnknownIssue
	}
	rec.Doc.Issues = append(rec.Doc.Issues[:i], rec.Doc.Issues[i+1:]...)
	if err := d.save(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// SetDecision records approve or revise; "" clears the decision.
func (d *AnimaticReviewDesk) SetDecision(ctx context.Context, projectID, decision string) (*AnimaticState, error) {
	var value *string
	switch decision {
	case "":
	case domain.AnimaticApprove, domain.AnimaticRevise:
		value = &decision
	default:
		return nil, fmt.Errorf("%w: decision %q phải là approve hoặc revise", domain.ErrInvalidEdit, decision)
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rec.Doc.Decision = value
	if err := d.save(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Lock turns the draft into a locked version with its approval. It is a
// *domain.AnimaticLockError naming every blocker, or domain.ErrNothingToLock
// when the draft is the latest locked version.
func (d *AnimaticReviewDesk) Lock(ctx context.Context, projectID, note string) (*AnimaticState, error) {
	st, err := d.screen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.Status != AnimaticStatusDraft {
		if st.Status == AnimaticStatusLocked {
			return nil, domain.ErrReviewLocked
		}
		return nil, domain.ErrReviewNoDraft
	}
	if !st.CanLock {
		if st.nothingNew && len(st.Blockers) == 1 {
			return nil, domain.ErrNothingToLock
		}
		return nil, &domain.AnimaticLockError{Blockers: st.Blockers}
	}
	rec, err := d.store.AnimaticDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != st.Revision {
		return nil, domain.ErrReviewDraftChanged
	}
	note = strings.TrimSpace(note)
	if r := []rune(note); len(r) > MaxLockNoteRunes {
		note = string(r[:MaxLockNoteRunes])
	}
	if note == "" {
		note = "Cần sửa"
		if *rec.Doc.Decision == domain.AnimaticApprove {
			note = "Duyệt tiền kỳ"
		}
	}
	at := d.now().UTC()
	rec.Note, rec.LockedAt = note, &at
	rec.Doc.Status, rec.Doc.LockedAt = domain.AnimaticDocLocked, &at
	rec.Doc.SourceVersions = rec.InputRefs
	rec.Doc.Approval = &domain.AnimaticApproval{ApprovedBy: domain.AnimaticReviewer, ApprovedAt: at, Note: note}
	if err := d.store.LockAnimaticDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Unlock opens draft version+1 as a copy of the latest locked version, with no
// decision and no approval. It is domain.ErrReviewDraftExists with a draft,
// domain.ErrReviewNotLocked with no locked version.
func (d *AnimaticReviewDesk) Unlock(ctx context.Context, projectID string) (*AnimaticState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.AnimaticDraft(ctx, projectID); err == nil {
		return nil, domain.ErrReviewDraftExists
	} else if !errors.Is(err, domain.ErrReviewNoDraft) {
		return nil, err
	}
	versions, err := d.store.AnimaticVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrReviewNotLocked
	}
	rec, err := d.store.AnimaticVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	rec.Version++
	rec.Status, rec.Note, rec.LockedAt, rec.Revision = domain.AnimaticRowDraft, "", nil, 0
	rec.Doc.Version, rec.Doc.DocumentID, rec.Doc.Status, rec.Doc.LockedAt = rec.Version, domain.AnimaticDocumentID(rec.Version), domain.AnimaticDocInReview, nil
	rec.Doc.Decision, rec.Doc.Approval = nil, nil
	if err := d.store.InsertAnimaticDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// AnimaticVersionDetail is one stored version with its document.
type AnimaticVersionDetail struct {
	Version   int                           `json:"version"`
	Status    string                        `json:"status"`
	Note      string                        `json:"note"`
	LockedAt  *time.Time                    `json:"locked_at"`
	InputRefs domain.AnimaticSourceVersions `json:"input_refs"`
	Document  domain.AnimaticReview         `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *AnimaticReviewDesk) Version(ctx context.Context, projectID string, version int) (AnimaticVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return AnimaticVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.AnimaticVersion(ctx, projectID, version)
	if err != nil {
		return AnimaticVersionDetail{}, err
	}
	return AnimaticVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt, InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns animatic-review.json: the draft when draft is set, locked
// version n when n > 0, the latest locked version otherwise. Nothing there is
// domain.ErrNoVersion.
func (d *AnimaticReviewDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.AnimaticReview, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.AnimaticReview{}, ErrNoProjectID
	}
	if draft {
		rec, err := d.store.AnimaticDraft(ctx, projectID)
		if errors.Is(err, domain.ErrReviewNoDraft) {
			return domain.AnimaticReview{}, domain.ErrNoVersion
		}
		return rec.Doc, err
	}
	if n <= 0 {
		versions, err := d.store.AnimaticVersions(ctx, projectID)
		if err != nil {
			return domain.AnimaticReview{}, err
		}
		if len(versions) == 0 {
			return domain.AnimaticReview{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.AnimaticVersion(ctx, projectID, n)
	return rec.Doc, err
}
