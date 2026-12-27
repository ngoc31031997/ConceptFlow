package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"

	"visual/internal/domain"
)

// Row statuses of animation_production_versions.
const (
	AnimationRowDraft  = "draft"
	AnimationRowLocked = "locked"
)

// ErrOrchestratorFailed: the orchestrator did not answer or answered something unreadable.
var ErrOrchestratorFailed = errors.New("orchestrator không trả lời")

// ErrProjectNotFound: the orchestrator has no project with this id.
var ErrProjectNotFound = errors.New("không có dự án này")

// AnimationProductionRecord is one row of animation_production_versions. A
// draft row carries Draft (only the pinned render settings; its shots live in
// shot_production); a locked row carries Doc, the whole
// animation-production.json.
type AnimationProductionRecord struct {
	ProjectID string
	Version   int
	Status    string
	Draft     domain.AnimationProductionDraft
	Doc       domain.AnimationProduction
	InputRefs domain.AnimationSourceVersions
	Revision  int
	Note      string
	LockedAt  *time.Time
}

// AnimationProductionStorePort keeps step 16's versions, shot rows and render
// log in visual-db and reads the locked documents of steps 13 and 15.
type AnimationProductionStorePort interface {
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	MotionVersion(ctx context.Context, projectID string, version int) (MotionRecord, error)
	ProductionVersions(ctx context.Context, projectID string) ([]AssetProductionRecord, error)
	ProductionVersion(ctx context.Context, projectID string, version int) (AssetProductionRecord, error)
	// AnimationDraft returns the draft, or domain.ErrAnimationNoDraft.
	AnimationDraft(ctx context.Context, projectID string) (AnimationProductionRecord, error)
	// AnimationVersions lists the locked versions without documents, oldest first.
	AnimationVersions(ctx context.Context, projectID string) ([]AnimationProductionRecord, error)
	// AnimationVersion returns one locked version, or domain.ErrNoVersion.
	AnimationVersion(ctx context.Context, projectID string, version int) (AnimationProductionRecord, error)
	// ShotRows returns the shot rows of a version in shot order.
	ShotRows(ctx context.Context, projectID string, version int) ([]domain.ShotProduction, error)
	// InsertAnimationDraft adds the draft and its shot rows; a second draft is
	// domain.ErrAnimationDraftExists.
	InsertAnimationDraft(ctx context.Context, rec AnimationProductionRecord, rows []domain.ShotProduction) error
	// RefreshAnimationDraft writes the draft's pins and makes its shot rows
	// exactly rows (rows already there keep everything but their position) if
	// its revision is still rec.Revision; otherwise domain.ErrAnimationDraftChanged.
	RefreshAnimationDraft(ctx context.Context, rec AnimationProductionRecord, rows []domain.ShotProduction) error
	// SaveShotRow writes one shot row of the draft version if the version is
	// still a draft and the row's revision is still row.Revision; otherwise
	// domain.ErrAnimationDraftChanged.
	SaveShotRow(ctx context.Context, projectID string, version int, row domain.ShotProduction) error
	// LockAnimationDraft turns the draft into the locked version rec.Doc in one
	// transaction if its revision is still rec.Revision and every shot row is
	// still at the revision in rowRevisions; otherwise domain.ErrAnimationDraftChanged.
	LockAnimationDraft(ctx context.Context, rec AnimationProductionRecord, rowRevisions map[string]int) error
	// AnimationBuilds returns the shot renders with the given numbers.
	AnimationBuilds(ctx context.Context, projectID string, buildNos []int) (map[int]domain.AnimationBuild, error)
	// InsertAnimationBuild adds a pending render of row's shot with the next
	// build number of the video and the shot's next version, stores the command
	// plan makes for those numbers and points the row at the render, if the
	// version is still a draft and the row is still at row.Revision; otherwise
	// domain.ErrAnimationDraftChanged.
	InsertAnimationBuild(ctx context.Context, projectID string, version int, row domain.ShotProduction, renderHash string,
		plan func(buildNo, shotVersion int) (json.RawMessage, error)) (domain.AnimationBuild, error)
	// ConceptVersion returns one locked visual concept, or domain.ErrNoVersion.
	ConceptVersion(ctx context.Context, projectID string, version int) (VersionRecord, error)
	// AnimationModel returns the video's model of step 16; "" is the step default.
	AnimationModel(ctx context.Context, projectID string) (string, error)
	// SetAnimationModel saves the video's model of step 16.
	SetAnimationModel(ctx context.Context, projectID, model string) error
	// FinishAnimationBuild records a render's outcome (paths relative to the
	// project's shared folder) and copies it into the shot row when the row
	// belongs to a draft and still points at this render. An unknown render is
	// domain.ErrUnknownAnimationBuild, one with an outcome domain.ErrAnimationBuildFinished.
	FinishAnimationBuild(ctx context.Context, projectID string, buildNo int, result domain.AnimationBuildResult) error
	// StartAnimationBuild marks a render running from now, when rendering
	// began building it, and the shot row that points at it too. A render
	// already running starts again (rendering builds it again after a
	// restart). An unknown render is domain.ErrUnknownAnimationBuild, one with
	// an outcome domain.ErrAnimationBuildFinished.
	StartAnimationBuild(ctx context.Context, projectID string, buildNo int) error
	// CancelAnimationBuild marks a pending or running render cancelled, and
	// the draft shot row that points at it too, so the outcome rendering
	// reports later is refused. stop runs while the render's row is locked,
	// before anything is written: its error leaves the render as it was and
	// is returned. An unknown render is domain.ErrUnknownAnimationBuild, one
	// with an outcome domain.ErrAnimationBuildFinished.
	CancelAnimationBuild(ctx context.Context, projectID string, buildNo int, stop func(context.Context) error) error
}

// AnimationRenderingPort reads the locked storyboard at rendering, has its
// shot builder check a shot's scene, and stops a shot render.
type AnimationRenderingPort interface {
	// StoryboardVersion returns one locked storyboard, or domain.ErrNoVersion.
	StoryboardVersion(ctx context.Context, projectID string, version int) (StoryboardVersionRecord, error)
	// ShotTimelineCheck has the shot builder check a scene and draw one still;
	// rendering writes nothing. No usable answer wraps ErrTimelineCheckFailed.
	ShotTimelineCheck(ctx context.Context, projectID string, req domain.ShotTimelineCheckRequest) (domain.ShotTimelineCheckResult, error)
	// CancelShotRender has rendering stop shot render buildNo if it is being
	// built, or drop it when its turn comes. No usable answer wraps
	// ErrShotRenderStopFailed.
	CancelShotRender(ctx context.Context, projectID string, buildNo int) error
}

// ErrShotRenderStopFailed: rendering did not take the order to stop a shot
// render. It matches ErrRenderingFailed under errors.Is (502).
var ErrShotRenderStopFailed error = renderingFailure("rendering không nhận lệnh dừng bản render")

// ErrTimelineCheckFailed: rendering's timeline-check gave no usable answer
// (no answer, a status other than 200, an unreadable body). It matches
// ErrRenderingFailed under errors.Is, so it answers 502 like every rendering
// failure, with its own message.
var ErrTimelineCheckFailed error = renderingFailure("rendering không kiểm được timeline của shot")

// renderingFailure is a rendering failure with its own message.
type renderingFailure string

func (e renderingFailure) Error() string { return string(e) }

// Is makes errors.Is(err, ErrRenderingFailed) hold.
func (e renderingFailure) Is(target error) bool { return target == ErrRenderingFailed }

// ShotRenderPort hands a render_shot command to the orchestrator, which relays
// it to rendering outside any saga and reports the outcome back (see ADR-0061).
type ShotRenderPort interface {
	RequestShotRender(ctx context.Context, projectID string, buildNo int, plan json.RawMessage) error
}

// AnimationKitPort reads the reference kit the video picked.
type AnimationKitPort interface {
	KitOfProject(ctx context.Context, projectID string) (ReferenceKitResult, error)
}

// ProjectSettingsPort reads the project's settings at the orchestrator. A call
// that got no usable answer wraps ErrOrchestratorFailed; a project the
// orchestrator does not have is ErrProjectNotFound.
type ProjectSettingsPort interface {
	ProjectSettings(ctx context.Context, projectID string) (domain.ProjectSettings, error)
}

// AnimationProductionDesk is step 16 "Sản xuất animation": it keeps each
// shot's timeline (the parameters of the motion-spec's actions), checks it
// against the locked asset-production, motion-spec and storyboard, records
// each shot's renders and locks the list of rendered shots for step 17. It
// draws nothing. See ADR-0060 and ADR-0063.
type AnimationProductionDesk struct {
	store        AnimationProductionStorePort
	rendering    AnimationRenderingPort
	kits         AnimationKitPort
	settings     ProjectSettingsPort
	renders      ShotRenderPort
	now          func() time.Time
	buildTimeout time.Duration
	running      *runningSet

	llm       LLMPort
	prompts   PromptLibraryPort
	models    ModelCatalogPort
	maxTokens int
}

// NewAnimationProductionDesk wires the desk with the default render timeout.
func NewAnimationProductionDesk(store AnimationProductionStorePort, rendering AnimationRenderingPort, kits AnimationKitPort,
	settings ProjectSettingsPort, renders ShotRenderPort) *AnimationProductionDesk {
	return &AnimationProductionDesk{store: store, rendering: rendering, kits: kits, settings: settings, renders: renders, now: time.Now,
		buildTimeout: domain.AnimationBuildTimeout}
}

// WithBuildTimeout sets how long a shot render may wait for its outcome
// before it shows as failed.
func (d *AnimationProductionDesk) WithBuildTimeout(timeout time.Duration) *AnimationProductionDesk {
	d.buildTimeout = timeout
	return d
}

// --- inputs ------------------------------------------------------------------------------

// animationLatest is what step 16 would pin now and whether it may run on it.
type animationLatest struct {
	// versions are the latest locked asset-production with the motion-spec,
	// storyboard and manifest it pins, the kit's hash and the render quality.
	versions       domain.AnimationSourceVersions
	latestMotion   int
	renderSettings domain.RenderSettings
	outputMode     string
	missing        []domain.AnimationInputName
}

func (l *animationLatest) runError() error {
	switch {
	case len(l.missing) > 0:
		return &domain.AnimationInputsMissingError{Missing: l.missing}
	case l.latestMotion > l.versions.MotionSpec:
		return domain.ErrAnimationChainOutdated
	case l.outputMode != domain.VideoOutputLong:
		return domain.ErrAnimationOutputMode
	}
	return nil
}

func (l *animationLatest) runBlocker() string {
	if err := l.runError(); err != nil {
		return err.Error()
	}
	return ""
}

func (l *animationLatest) domainLatest() domain.AnimationLatest {
	return domain.AnimationLatest{AssetProduction: l.versions.AssetProduction, MotionSpec: l.latestMotion,
		KitHash: l.versions.KitHash, RenderQuality: l.versions.RenderSettings, OutputMode: l.outputMode}
}

func (d *AnimationProductionDesk) latest(ctx context.Context, projectID string) (*animationLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &animationLatest{}
	productions, err := d.store.ProductionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(productions); n > 0 {
		rec, err := d.store.ProductionVersion(ctx, projectID, productions[n-1].Version)
		if err != nil {
			return nil, err
		}
		src := rec.Doc.SourceVersions
		l.versions.AssetProduction, l.versions.MotionSpec = rec.Version, src.MotionSpec
		l.versions.Storyboard, l.versions.AssetManifest = src.Storyboard, src.AssetManifest
	} else {
		l.missing = append(l.missing, domain.ANInputAssetProduction)
	}
	motions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(motions); n > 0 {
		l.latestMotion = motions[n-1].Version
	}
	kit, err := d.kit(ctx, projectID)
	switch {
	case errors.Is(err, ErrNoReferencePicked) || errors.Is(err, ErrReferenceKitMissing):
		l.missing = append(l.missing, domain.ANInputKit)
	case err != nil:
		return nil, err
	default:
		l.versions.KitHash = domain.KitHash(kit)
	}
	settings, err := d.settings.ProjectSettings(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if l.renderSettings, err = domain.RenderSettingsFor(settings.RenderQuality); err != nil {
		return nil, err
	}
	l.versions.RenderSettings, l.outputMode = settings.RenderQuality, settings.VideoOutputMode
	return l, nil
}

// kit is the JSON of the kit the video picked, as the shot builder receives it.
func (d *AnimationProductionDesk) kit(ctx context.Context, projectID string) (json.RawMessage, error) {
	res, err := d.kits.KitOfProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(res.Kit)
}

// sources reads every input at the versions refs pins.
func (d *AnimationProductionDesk) sources(ctx context.Context, projectID string, refs domain.AnimationSourceVersions) (domain.AnimationSources, error) {
	var src domain.AnimationSources
	prod, err := d.store.ProductionVersion(ctx, projectID, refs.AssetProduction)
	if err != nil {
		return src, err
	}
	src.AssetProduction = prod.Doc
	motion, err := d.store.MotionVersion(ctx, projectID, refs.MotionSpec)
	if err != nil {
		return src, err
	}
	src.Motion = motion.Doc
	sb, err := d.rendering.StoryboardVersion(ctx, projectID, refs.Storyboard)
	if err != nil {
		return src, err
	}
	err = decodeInput(sb.Document, &src.Storyboard, "storyboard", refs.Storyboard)
	return src, err
}

// --- the draft ---------------------------------------------------------------------------

// draft returns the draft; with none it is domain.ErrAnimationLocked when a
// version is locked, domain.ErrAnimationNoDraft otherwise.
func (d *AnimationProductionDesk) draft(ctx context.Context, projectID string) (AnimationProductionRecord, error) {
	if strings.TrimSpace(projectID) == "" {
		return AnimationProductionRecord{}, ErrNoProjectID
	}
	rec, err := d.store.AnimationDraft(ctx, projectID)
	if !errors.Is(err, domain.ErrAnimationNoDraft) {
		return rec, err
	}
	versions, verr := d.store.AnimationVersions(ctx, projectID)
	if verr != nil {
		return rec, verr
	}
	if len(versions) > 0 {
		return rec, domain.ErrAnimationLocked
	}
	return rec, domain.ErrAnimationNoDraft
}

// animationBuild is a draft built against its pinned inputs.
type animationBuild struct {
	domain.AnimationBuilt
	sources domain.AnimationSources
	rows    map[string]domain.ShotProduction
	builds  map[int]domain.AnimationBuild
}

// build reads the pinned inputs, the shot rows and their latest renders, and
// builds the draft document.
func (d *AnimationProductionDesk) build(ctx context.Context, rec AnimationProductionRecord, l *animationLatest) (*animationBuild, error) {
	src, err := d.sources(ctx, rec.ProjectID, rec.InputRefs)
	if err != nil {
		return nil, err
	}
	list, err := d.store.ShotRows(ctx, rec.ProjectID, rec.Version)
	if err != nil {
		return nil, err
	}
	rows := make(map[string]domain.ShotProduction, len(list))
	buildNos := []int{}
	for _, r := range list {
		rows[r.ShotID] = r
		if r.BuildNo != nil {
			buildNos = append(buildNos, *r.BuildNo)
		}
	}
	builds := map[int]domain.AnimationBuild{}
	if len(buildNos) > 0 {
		if builds, err = d.store.AnimationBuilds(ctx, rec.ProjectID, buildNos); err != nil {
			return nil, err
		}
	}
	built := domain.BuildAnimationProduction(domain.AnimationBuildInput{ProjectID: rec.ProjectID, Version: rec.Version, Sources: src,
		Pinned: rec.InputRefs, Latest: l.domainLatest(), RenderSettings: rec.Draft.RenderSettings, Rows: rows, Builds: builds,
		Now: d.now().UTC(), BuildTimeout: d.buildTimeout})
	return &animationBuild{AnimationBuilt: built, sources: src, rows: rows, builds: builds}, nil
}

// --- the screen ---------------------------------------------------------------------------

// AnimationInputView is one input box of the screen. Version and LatestVersion
// are the document versions; the kit and the render settings have none and
// show Value and LatestValue (the kit's hash, the render quality) instead.
type AnimationInputView struct {
	Input         domain.AnimationInputName `json:"input"`
	File          string                    `json:"file"`
	Step          int                       `json:"step"`
	Version       int                       `json:"version"`
	LatestVersion int                       `json:"latest_version"`
	Value         string                    `json:"value"`
	LatestValue   string                    `json:"latest_value"`
	State         string                    `json:"state"`
}

// Input box states.
const (
	AnimationInputLocked  = "locked"
	AnimationInputMissing = "missing"
	AnimationInputStale   = "stale"
)

// Screen statuses.
const (
	AnimationStatusEmpty  = "empty"
	AnimationStatusDraft  = "draft"
	AnimationStatusLocked = "locked"
)

// Steps the "Sửa ở bước …" button of a shot leads to.
const (
	AnimationFixStoryboard = 11
	AnimationFixMotion     = 13
	AnimationFixAssets     = 15
)

// animationFixSteps is the step that fixes each check code fixed elsewhere.
var animationFixSteps = map[string]int{
	domain.ANUnsupported: AnimationFixMotion, domain.ANOverlap: AnimationFixMotion, domain.ANAttach: AnimationFixMotion,
	domain.ANPlacementOverlap: AnimationFixMotion, domain.ANAttachPart: AnimationFixMotion,
	domain.ANPlacement: AnimationFixStoryboard, domain.ANRenderFailed: AnimationFixAssets,
}

// AnimationBuildView is a shot's latest render; a render past the timeout
// with no outcome shows as failed.
type AnimationBuildView struct {
	BuildNo     int        `json:"build_no"`
	Status      string     `json:"status"`
	RequestedAt time.Time  `json:"requested_at"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	// QueueAhead is how many shot renders wait or run ahead of a pending one.
	QueueAhead int `json:"queue_ahead"`
}

// AnimationShotView is one row of the shot table: the document's shot, which
// fields the Creator wrote, where each action's parameters and the extra
// placements come from, its check items, its latest render, where its files
// are served and which step fixes it (nil when it is fixed here).
// ParamSources holds one TimelineSource per action that has parameters;
// ExtraPlacementsSource is "" when the shot has no extra placement. A locked
// version shows both empty: the locked document does not keep which fields
// the Creator wrote.
type AnimationShotView struct {
	domain.AnimationShot
	CreatorFields         []string                `json:"creator_fields"`
	ParamSources          map[string]string       `json:"param_sources"`
	ExtraPlacementsSource string                  `json:"extra_placements_source"`
	Checks                []domain.AnimationCheck `json:"checks"`
	Build                 *AnimationBuildView     `json:"build"`
	VideoURL              string                  `json:"video_url"`
	PreviewURL            string                  `json:"preview_url"`
	FixStep               *int                    `json:"fix_step"`
}

// AnimationVersionView is one locked version in the history.
type AnimationVersionView struct {
	Version  int        `json:"version"`
	Note     string     `json:"note"`
	LockedAt *time.Time `json:"locked_at"`
}

// AnimationProductionState is the whole screen of step 16.
type AnimationProductionState struct {
	Inputs         []AnimationInputView    `json:"inputs"`
	CanRun         bool                    `json:"can_run"`
	RunBlocker     string                  `json:"run_blocker"`
	RenderSettings *domain.RenderSettings  `json:"render_settings"`
	Status         string                  `json:"status"`
	Version        int                     `json:"version"`
	Revision       int                     `json:"revision"`
	Shots          []AnimationShotView     `json:"shots"`
	RenderedCount  int                     `json:"rendered_count"`
	Total          int                     `json:"total"`
	Checks         []domain.AnimationCheck `json:"checks"`
	ErrorCount     int                     `json:"error_count"`
	WarningCount   int                     `json:"warning_count"`
	Blockers       []string                `json:"blockers"`
	CanLock        bool                    `json:"can_lock"`
	LockedVersion  int                     `json:"locked_version"`
	LockedAt       *time.Time              `json:"locked_at"`
	Versions       []AnimationVersionView  `json:"versions"`
	Model          string                  `json:"model"`
	DefaultModel   string                  `json:"default_model"`
	Models         []ModelOption           `json:"models"`

	draft       *AnimationProductionRecord
	built       *animationBuild
	latest      *animationLatest
	nothingOnly bool
}

// State returns the screen.
func (d *AnimationProductionDesk) State(ctx context.Context, projectID string) (*AnimationProductionState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.AnimationVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &AnimationProductionState{Inputs: []AnimationInputView{}, Shots: []AnimationShotView{}, Checks: []domain.AnimationCheck{},
		Blockers: []string{}, Versions: []AnimationVersionView{}, Status: AnimationStatusEmpty, RunBlocker: l.runBlocker(),
		Models: []ModelOption{}, latest: l}
	if err := d.withModels(ctx, projectID, st); err != nil {
		return nil, err
	}
	st.CanRun = st.RunBlocker == ""
	var previous *AnimationProductionRecord
	for i, v := range versions {
		st.Versions = append(st.Versions, AnimationVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt})
		if i == len(versions)-1 {
			rec, err := d.store.AnimationVersion(ctx, projectID, v.Version)
			if err != nil {
				return nil, err
			}
			previous = &rec
			st.LockedVersion, st.LockedAt = rec.Version, rec.LockedAt
		}
	}
	draft, err := d.store.AnimationDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrAnimationNoDraft) {
		return nil, err
	}
	shown := l.versions
	switch {
	case hasDraft:
		shown = draft.InputRefs
	case previous != nil:
		shown = previous.InputRefs
	}
	st.Inputs = animationInputViews(shown, l)

	if !hasDraft {
		st.Blockers, _ = domain.AnimationLockBlockers(domain.AnimationLockState{})
		if previous != nil {
			st.Status, st.Version = AnimationStatusLocked, previous.Version
			rs := previous.Doc.RenderSettings
			st.RenderSettings = &rs
			st.setShots(projectID, previous.Doc, nil, nil, nil, nil, nil)
		}
		return st, nil
	}
	b, err := d.build(ctx, draft, l)
	if err != nil {
		return nil, err
	}
	st.Status, st.Version, st.Revision = AnimationStatusDraft, draft.Version, draft.Revision
	rs := draft.Draft.RenderSettings
	st.RenderSettings = &rs
	st.draft, st.built = &draft, b
	st.setShots(projectID, b.Doc, b.Checks, b.rows, b.builds, b.sources.Motion.Shots, d.buildFailedAfter())
	st.Checks = b.Checks
	st.ErrorCount = domain.AnimationErrorCount(b.Checks)
	st.WarningCount = domain.AnimationWarningCount(b.Checks)
	lockState := domain.AnimationLockState{Draft: &b.Doc, RunBlocker: st.RunBlocker, Checks: b.Checks, AIRunning: d.aiRunningShots(projectID)}
	if previous != nil {
		lockState.Previous = &previous.Doc
	}
	st.Blockers, st.nothingOnly = domain.AnimationLockBlockers(lockState)
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

// buildFailedAfter reports whether an unfinished build has waited past the timeout.
func (d *AnimationProductionDesk) buildFailedAfter() func(domain.AnimationBuild) bool {
	now := d.now().UTC()
	return func(b domain.AnimationBuild) bool { return b.TimedOut(now, d.buildTimeout) }
}

// setShots fills the shot table from a document. checks, rows, builds and
// motion (the pinned motion-spec's shots) are nil for a locked document, which
// is shown as it was locked.
func (st *AnimationProductionState) setShots(projectID string, doc domain.AnimationProduction, checks []domain.AnimationCheck,
	rows map[string]domain.ShotProduction, builds map[int]domain.AnimationBuild, motion []domain.MotionShot,
	timedOut func(domain.AnimationBuild) bool) {
	motionShots := make(map[string]domain.MotionShot, len(motion))
	for _, sh := range motion {
		motionShots[sh.ShotID] = sh
	}
	st.Shots = make([]AnimationShotView, 0, len(doc.Shots))
	for _, s := range doc.Shots {
		items := domain.ShotChecks(checks, s.ShotID)
		v := AnimationShotView{AnimationShot: s, CreatorFields: []string{}, ParamSources: map[string]string{}, Checks: items,
			FixStep: animationFixStep(items)}
		if row, ok := rows[s.ShotID]; ok {
			v.CreatorFields = append(v.CreatorFields, row.CreatorFields...)
			v.ParamSources, v.ExtraPlacementsSource = timelineSources(row, motionShots[s.ShotID])
			if row.BuildNo != nil {
				if b, ok := builds[*row.BuildNo]; ok {
					status := b.Status
					if timedOut(b) {
						status = domain.BuildFailed
					}
					v.Build = &AnimationBuildView{BuildNo: b.BuildNo, Status: status, RequestedAt: b.RequestedAt, StartedAt: b.StartedAt,
						FinishedAt: b.FinishedAt, QueueAhead: b.QueueAhead}
				}
			}
		}
		if s.RenderPath != "" {
			v.VideoURL = animationFileURL(projectID, s.RenderPath)
			v.PreviewURL = animationFileURL(projectID, s.PreviewPath)
		}
		if s.Status == domain.ShotReadyForReview {
			st.RenderedCount++
		}
		st.Shots = append(st.Shots, v)
	}
	st.Total = len(doc.Shots)
}

// animationFixStep is the step of the shot's first error fixed elsewhere, nil
// when every error is fixed at step 16.
func animationFixStep(items []domain.AnimationCheck) *int {
	for _, c := range items {
		if step, ok := animationFixSteps[c.Code]; ok && c.Level == domain.AnimationLevelError {
			return &step
		}
	}
	return nil
}

// animationFileURL is where api-gateway serves a file of animation/ for the project.
func animationFileURL(projectID, rel string) string {
	return "/v1/projects/" + url.PathEscape(projectID) + "/" + rel
}

// animationInputViews is the screen's input boxes for the shown pins. A
// document box with no version to show is missing. With no asset-production to
// pin a motion-spec, its box shows the latest locked one; the storyboard is
// known only through that pin.
func animationInputViews(shown domain.AnimationSourceVersions, l *animationLatest) []AnimationInputView {
	missing := map[domain.AnimationInputName]bool{}
	for _, in := range l.missing {
		missing[in] = true
	}
	out := make([]AnimationInputView, 0, len(domain.AnimationInputs))
	for _, in := range domain.AnimationInputs {
		v := AnimationInputView{Input: in, File: domain.AnimationInputFiles[in], Step: domain.AnimationInputSteps[in], State: AnimationInputLocked}
		stale, absent := false, missing[in]
		switch in {
		case domain.ANInputAssetProduction:
			v.Version, v.LatestVersion = shown.AssetProduction, l.versions.AssetProduction
			stale = v.Version != v.LatestVersion
		case domain.ANInputMotionSpec:
			v.Version, v.LatestVersion = shown.MotionSpec, l.latestMotion
			if v.Version == 0 {
				v.Version = l.latestMotion
			}
			stale = v.Version != v.LatestVersion
			absent = absent || v.Version == 0
		case domain.ANInputStoryboard:
			v.Version, v.LatestVersion = shown.Storyboard, l.versions.Storyboard
			stale = v.Version != v.LatestVersion
			absent = absent || v.Version == 0
		case domain.ANInputKit:
			v.Value, v.LatestValue = shown.KitHash, l.versions.KitHash
			stale = v.Value != v.LatestValue
		case domain.ANInputRenderSettings:
			v.Value, v.LatestValue = shown.RenderSettings, l.versions.RenderSettings
			stale = v.Value != v.LatestValue
		}
		switch {
		case absent:
			v.State = AnimationInputMissing
		case stale:
			v.State = AnimationInputStale
		}
		out = append(out, v)
	}
	return out
}

// --- commands ------------------------------------------------------------------------------

// runningShot reports whether a row's latest render still has no outcome
// within the timeout.
func (d *AnimationProductionDesk) runningShot(b *animationBuild, shotID string) bool {
	row, ok := b.rows[shotID]
	if !ok || row.BuildNo == nil {
		return false
	}
	build, ok := b.builds[*row.BuildNo]
	return ok && build.Unfinished() && !build.TimedOut(d.now().UTC(), d.buildTimeout)
}

// Refresh pins the draft to the latest inputs. With no row yet it creates
// draft v1 with one shot row per motion-spec shot; otherwise it adds and drops
// shot rows to follow the motion-spec and keeps the timeline, note and renders
// of the shots that stay. Every row then takes the parameters and extra
// placements step 13 wrote (see withMotionParams). It is the run error when
// the step cannot run,
// domain.ErrAnimationLocked when a version is locked and no draft is open,
// domain.ErrAnimationBuildRunning while a shot render has no outcome.
func (d *AnimationProductionDesk) Refresh(ctx context.Context, projectID string) (*AnimationProductionState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := l.runError(); err != nil {
		return nil, err
	}
	pinned, err := d.sources(ctx, projectID, l.versions)
	if err != nil {
		return nil, err
	}
	hashes := domain.BuildAnimationProduction(domain.AnimationBuildInput{ProjectID: projectID, Sources: pinned, Pinned: l.versions,
		Latest: l.domainLatest(), RenderSettings: l.renderSettings, Now: d.now().UTC(), BuildTimeout: d.buildTimeout}).InputHashes
	at := d.now().UTC()
	rec, err := d.draft(ctx, projectID)
	switch {
	case errors.Is(err, domain.ErrAnimationNoDraft):
		rec = AnimationProductionRecord{ProjectID: projectID, Version: 1, Status: AnimationRowDraft, InputRefs: l.versions,
			Draft: domain.AnimationProductionDraft{RenderSettings: l.renderSettings}}
		if err := d.store.InsertAnimationDraft(ctx, rec, shotRowsFor(pinned.Motion, nil, hashes, at)); err != nil {
			return nil, err
		}
		return d.State(ctx, projectID)
	case err != nil:
		return nil, err
	}
	b, err := d.build(ctx, rec, l)
	if err != nil {
		return nil, err
	}
	for id := range b.rows {
		if d.runningShot(b, id) {
			return nil, domain.ErrAnimationBuildRunning
		}
	}
	rec.InputRefs, rec.Draft.RenderSettings = l.versions, l.renderSettings
	if err := d.store.RefreshAnimationDraft(ctx, rec, shotRowsFor(pinned.Motion, b.rows, hashes, at)); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// shotRowsFor is one row per motion-spec shot in its order: the existing row
// when there is one, a new one otherwise, with the motion-spec's parameters
// laid in. hashes are the shots' input hashes at the pinned inputs; at is when
// a row whose timeline comes whole from the motion-spec is written.
func shotRowsFor(motion domain.MotionSpec, existing map[string]domain.ShotProduction, hashes map[string]string,
	at time.Time) []domain.ShotProduction {
	out := make([]domain.ShotProduction, 0, len(motion.Shots))
	for i, sh := range motion.Shots {
		row, ok := existing[sh.ShotID]
		if !ok {
			row = domain.NewShotProduction(sh.ShotID, i)
		}
		row.Position = i
		out = append(out, withMotionParams(row, sh, hashes[sh.ShotID], at))
	}
	return out
}

// withMotionParams lays the parameters and extra placements step 13 wrote for
// shot sh into its row. An action's parameters replace the track's unless the
// Creator wrote that track here; an action without parameters leaves its
// track as it is. The extra placements are the motion-spec's when the shot
// was written at step 13 (an action has parameters or it places an asset) and
// the Creator did not write them here. A row whose timeline then comes whole
// from the motion-spec is written against inputHash, the shot as pinned now,
// so it needs no AI turn and no confirmation; any other row keeps its hash.
func withMotionParams(row domain.ShotProduction, sh domain.MotionShot, inputHash string, at time.Time) domain.ShotProduction {
	tl := row.Timeline.Normalized()
	tracks := append([]domain.TimelineTrack{}, tl.Tracks...)
	whole := len(sh.Actions) > 0 && sh.HasAllParams()
	writtenAtStep13 := len(sh.ExtraPlacements) > 0
	for _, a := range sh.Actions {
		if !a.HasParams() {
			continue
		}
		writtenAtStep13 = true
		if hasField(row.CreatorFields, a.ActionID+creatorFieldParamsSuffix) {
			whole = false
			continue
		}
		tracks = withTrackParams(tracks, a.ActionID, a.Params)
	}
	switch {
	case hasField(row.CreatorFields, creatorFieldExtraPlacements):
		whole = false
	case writtenAtStep13:
		tl.ExtraPlacements = append([]domain.ExtraPlacement{}, sh.ExtraPlacements...)
	}
	tl.Tracks = tracks
	if whole {
		tl.Tracks = sh.Timeline().Tracks
	}
	row.Timeline = tl
	if whole && inputHash != "" && row.InputHash != inputHash {
		row.InputHash, row.WrittenAt = inputHash, &at
	}
	return row
}

// withTrackParams sets the parameters of action actionID's track, adding the
// track when there is none.
func withTrackParams(tracks []domain.TimelineTrack, actionID string, params map[string]any) []domain.TimelineTrack {
	for i := range tracks {
		if tracks[i].ActionID == actionID {
			tracks[i].Params = params
			return tracks
		}
	}
	return append(tracks, domain.TimelineTrack{ActionID: actionID, Params: params})
}

// Sources of a timeline field on the screen.
const (
	// TimelineSourceMotionSpec: the value is the one step 13 wrote in the pinned motion-spec.
	TimelineSourceMotionSpec = "motion_spec"
	// TimelineSourceCreator: the Creator wrote the field at this step.
	TimelineSourceCreator = "creator"
	// TimelineSourceAI: the step's AI turn wrote the value.
	TimelineSourceAI = "ai"
)

// timelineSources says where each action's parameters and the extra
// placements of a row come from, by comparing values (nothing stores it): the
// Creator's when the field is a Creator field, the motion-spec's when it
// equals the value of pinned shot sh, the AI's otherwise. Actions without
// parameters are left out; no extra placement is "".
func timelineSources(row domain.ShotProduction, sh domain.MotionShot) (map[string]string, string) {
	motionParams := map[string]map[string]any{}
	for _, a := range sh.Actions {
		motionParams[a.ActionID] = a.Params
	}
	params := map[string]string{}
	for _, tr := range row.Timeline.Tracks {
		if tr.Params == nil {
			continue
		}
		switch mp, ok := motionParams[tr.ActionID]; {
		case hasField(row.CreatorFields, tr.ActionID+creatorFieldParamsSuffix):
			params[tr.ActionID] = TimelineSourceCreator
		case ok && len(mp) > 0 && reflect.DeepEqual(mp, tr.Params):
			params[tr.ActionID] = TimelineSourceMotionSpec
		default:
			params[tr.ActionID] = TimelineSourceAI
		}
	}
	extra := row.Timeline.ExtraPlacements
	switch {
	case len(extra) == 0:
		return params, ""
	case hasField(row.CreatorFields, creatorFieldExtraPlacements):
		return params, TimelineSourceCreator
	case reflect.DeepEqual(extra, sh.ExtraPlacements):
		return params, TimelineSourceMotionSpec
	}
	return params, TimelineSourceAI
}

// hasField reports whether f is one of the row's Creator fields.
func hasField(fields []string, f string) bool {
	for _, x := range fields {
		if x == f {
			return true
		}
	}
	return false
}

// draftScreen returns the screen when it shows a draft, or why there is none.
func (d *AnimationProductionDesk) draftScreen(ctx context.Context, projectID string) (*AnimationProductionState, error) {
	if _, err := d.draft(ctx, projectID); err != nil {
		return nil, err
	}
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft == nil {
		// The draft was locked between the two reads.
		return nil, domain.ErrAnimationDraftChanged
	}
	return st, nil
}

// motionShot returns the pinned motion-spec's shot.
func (st *AnimationProductionState) motionShot(shotID string) (domain.MotionShot, bool) {
	for _, sh := range st.built.sources.Motion.Shots {
		if sh.ShotID == shotID {
			return sh, true
		}
	}
	return domain.MotionShot{}, false
}

// TimelineEdit is the Creator's edit of one shot: each field sent replaces the
// stored one whole and becomes the Creator's.
type TimelineEdit struct {
	Tracks          *[]domain.TimelineTrack  `json:"tracks"`
	ExtraPlacements *[]domain.ExtraPlacement `json:"extra_placements"`
	ReviewNote      *string                  `json:"review_note"`
}

// Creator field names of a shot row.
const (
	creatorFieldExtraPlacements = "extra_placements"
	creatorFieldReviewNote      = "review_note"
	creatorFieldParamsSuffix    = ".params"
)

// EditTimeline writes the Creator's edit of a shot. A new timeline is checked
// for shape (domain.ErrInvalidEdit) and takes the shot's current input hash.
// It is domain.ErrUnknownAnimationShot for a shot not in the pinned
// motion-spec, domain.ErrAnimationBuildRunning when the timeline changes while
// the shot renders, domain.ErrAnimationDraftChanged when the row was written
// in between.
func (d *AnimationProductionDesk) EditTimeline(ctx context.Context, projectID, shotID string, edit TimelineEdit) (*AnimationProductionState, error) {
	if edit.Tracks == nil && edit.ExtraPlacements == nil && edit.ReviewNote == nil {
		return nil, shapeEditError("fields phải có ít nhất một trong tracks, extra_placements, review_note")
	}
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	sh, ok := st.motionShot(shotID)
	if !ok {
		return nil, domain.ErrUnknownAnimationShot
	}
	row := st.built.rows[shotID]
	timelineChanged := edit.Tracks != nil || edit.ExtraPlacements != nil
	if timelineChanged && d.runningShot(st.built, shotID) {
		return nil, domain.ErrAnimationBuildRunning
	}
	tl := row.Timeline.Normalized()
	fields := append([]string{}, row.CreatorFields...)
	if edit.Tracks != nil {
		tl.Tracks = append([]domain.TimelineTrack{}, *edit.Tracks...)
		for _, tr := range tl.Tracks {
			fields = addField(fields, tr.ActionID+creatorFieldParamsSuffix)
		}
	}
	if edit.ExtraPlacements != nil {
		tl.ExtraPlacements = append([]domain.ExtraPlacement{}, *edit.ExtraPlacements...)
		fields = addField(fields, creatorFieldExtraPlacements)
	}
	if timelineChanged {
		views, states := st.built.assetVocabulary()
		if err := domain.ValidateTimeline(sh, tl, views, states); err != nil {
			return nil, err
		}
		at := d.now().UTC()
		row.Timeline, row.InputHash, row.WrittenAt = tl, st.built.InputHashes[shotID], &at
	}
	if edit.ReviewNote != nil {
		row.ReviewNote = clipNote(*edit.ReviewNote)
		fields = addField(fields, creatorFieldReviewNote)
	}
	row.CreatorFields = fields
	if err := d.store.SaveShotRow(ctx, projectID, st.draft.Version, row); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

func shapeEditError(msg string) error { return fmt.Errorf("%w: %s", domain.ErrInvalidEdit, msg) }

func addField(fields []string, f string) []string {
	if hasField(fields, f) {
		return fields
	}
	return append(fields, f)
}

// assetVocabulary is each asset's views (from the storyboard) and states (from
// the asset-production code).
func (b *animationBuild) assetVocabulary() (views, states map[string][]string) {
	views, states = map[string][]string{}, map[string][]string{}
	for _, a := range b.sources.Storyboard.Assets {
		views[a.AssetID] = a.Views
	}
	for _, a := range b.sources.AssetProduction.Assets {
		states[a.AssetID] = a.States
	}
	return views, states
}

// Confirm keeps the shot's timeline as written against what the shot is now:
// it takes the current input hash. It is domain.ErrTimelineIncomplete while an
// action of a moving shot has no parameters.
func (d *AnimationProductionDesk) Confirm(ctx context.Context, projectID, shotID string) (*AnimationProductionState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	sh, ok := st.motionShot(shotID)
	if !ok {
		return nil, domain.ErrUnknownAnimationShot
	}
	row := st.built.rows[shotID]
	if !sh.IsStatic {
		for _, a := range sh.Actions {
			if row.Timeline.Params(a.ActionID) == nil {
				return nil, domain.ErrTimelineIncomplete
			}
		}
	}
	at := d.now().UTC()
	row.InputHash, row.WrittenAt = st.built.InputHashes[shotID], &at
	if err := d.store.SaveShotRow(ctx, projectID, st.draft.Version, row); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Lock checks the draft on a fresh read and writes the locked document built
// from its shot rows in one transaction. Blockers are a
// *domain.AnimationLockError, or domain.ErrNothingToLock when the only one is
// that nothing changed. No file is copied: every render already has its own
// file name.
func (d *AnimationProductionDesk) Lock(ctx context.Context, projectID, note string) (*AnimationProductionState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.CanLock {
		if st.nothingOnly {
			return nil, domain.ErrNothingToLock
		}
		return nil, &domain.AnimationLockError{Blockers: st.Blockers}
	}
	at := d.now().UTC()
	rec := *st.draft
	rec.Doc = domain.LockAnimationProduction(st.built.Doc, st.built.Checks, at)
	rec.Note, rec.LockedAt = clipNote(note), &at
	revisions := make(map[string]int, len(st.built.rows))
	for id, r := range st.built.rows {
		revisions[id] = r.Revision
	}
	if err := d.store.LockAnimationDraft(ctx, rec, revisions); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Unlock opens draft version+1 from the latest locked version, copying its
// pins, render settings and every shot row (timeline, note, renders). It is
// domain.ErrAnimationDraftExists with a draft, domain.ErrAnimationNotLocked
// with no locked version.
func (d *AnimationProductionDesk) Unlock(ctx context.Context, projectID string) (*AnimationProductionState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.AnimationDraft(ctx, projectID); err == nil {
		return nil, domain.ErrAnimationDraftExists
	} else if !errors.Is(err, domain.ErrAnimationNoDraft) {
		return nil, err
	}
	versions, err := d.store.AnimationVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrAnimationNotLocked
	}
	locked, err := d.store.AnimationVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	rows, err := d.store.ShotRows(ctx, projectID, locked.Version)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Revision = 0
	}
	rec := AnimationProductionRecord{ProjectID: projectID, Version: locked.Version + 1, Status: AnimationRowDraft,
		Draft: domain.AnimationProductionDraft{RenderSettings: locked.Doc.RenderSettings}, InputRefs: locked.InputRefs}
	if err := d.store.InsertAnimationDraft(ctx, rec, rows); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// AnimationVersionDetail is one locked version with its document.
type AnimationVersionDetail struct {
	Version   int                            `json:"version"`
	Status    string                         `json:"status"`
	Note      string                         `json:"note"`
	LockedAt  *time.Time                     `json:"locked_at"`
	InputRefs domain.AnimationSourceVersions `json:"input_refs"`
	Document  domain.AnimationProduction     `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *AnimationProductionDesk) Version(ctx context.Context, projectID string, version int) (AnimationVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return AnimationVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.AnimationVersion(ctx, projectID, version)
	if err != nil {
		return AnimationVersionDetail{}, err
	}
	return AnimationVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt,
		InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns animation-production.json: the draft built in full when
// draft is set, locked version n when n > 0, the latest locked version
// otherwise. Nothing there is domain.ErrNoVersion.
func (d *AnimationProductionDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.AnimationProduction, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.AnimationProduction{}, ErrNoProjectID
	}
	if draft {
		rec, err := d.store.AnimationDraft(ctx, projectID)
		if errors.Is(err, domain.ErrAnimationNoDraft) {
			return domain.AnimationProduction{}, domain.ErrNoVersion
		}
		if err != nil {
			return domain.AnimationProduction{}, err
		}
		l, err := d.latest(ctx, projectID)
		if err != nil {
			return domain.AnimationProduction{}, err
		}
		b, err := d.build(ctx, rec, l)
		if err != nil {
			return domain.AnimationProduction{}, err
		}
		return b.Doc, nil
	}
	if n <= 0 {
		versions, err := d.store.AnimationVersions(ctx, projectID)
		if err != nil {
			return domain.AnimationProduction{}, err
		}
		if len(versions) == 0 {
			return domain.AnimationProduction{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.AnimationVersion(ctx, projectID, n)
	return rec.Doc, err
}

// renderNoReason is the error kept for a failed render rendering gave no reason for.
const renderNoReason = "rendering không báo lý do"

// BuildResult records what the orchestrator relays about shot render n: that
// rendering started it (running), or its outcome, whose paths are stored
// relative to the project's shared folder. A result that is not ready with its
// files under animation/ and a length, failed or running is
// domain.ErrInvalidEdit.
func (d *AnimationProductionDesk) BuildResult(ctx context.Context, projectID string, buildNo int, result domain.AnimationBuildResult) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	if err := result.Validate(projectID); err != nil {
		return err
	}
	if result.Status == domain.BuildRunning {
		return d.store.StartAnimationBuild(ctx, projectID, buildNo)
	}
	if result.Status == domain.BuildFailed && strings.TrimSpace(result.Error) == "" {
		result.Error = renderNoReason
	}
	if result.UsedAssets == nil {
		result.UsedAssets = []domain.UsedAsset{}
	}
	result.VideoPath = domain.ProjectRelativePath(projectID, result.VideoPath)
	result.PosterPath = domain.ProjectRelativePath(projectID, result.PosterPath)
	result.SourcePath = domain.ProjectRelativePath(projectID, result.SourcePath)
	return d.store.FinishAnimationBuild(ctx, projectID, buildNo, result)
}
