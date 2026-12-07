package application

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"visual/internal/domain"
)

// EditManifestRecord is one row of edit_manifest_versions. A draft row carries
// Draft (the approval); a locked row carries Doc, the whole edit-manifest.json.
// The version listing fills only Version, Note, LockedAt and Doc.PictureLockPath.
type EditManifestRecord struct {
	ProjectID string
	Version   int
	Status    string
	Draft     domain.EditDraft
	Doc       domain.EditManifest
	InputRefs domain.EditSourceVersions
	Revision  int
	Note      string
	LockedAt  *time.Time
}

// EditManifestStorePort keeps step 18's versions, timeline rows and build log
// in visual-db and reads the locked documents of steps 13, 16 and 17.
type EditManifestStorePort interface {
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	MotionVersion(ctx context.Context, projectID string, version int) (MotionRecord, error)
	AnimationVersions(ctx context.Context, projectID string) ([]AnimationProductionRecord, error)
	AnimationVersion(ctx context.Context, projectID string, version int) (AnimationProductionRecord, error)
	ShotReviewVersions(ctx context.Context, projectID string) ([]ShotReviewRecord, error)
	ShotReviewVersion(ctx context.Context, projectID string, version int) (ShotReviewRecord, error)
	// EditDraft returns the draft, or domain.ErrEditNoDraft.
	EditDraft(ctx context.Context, projectID string) (EditManifestRecord, error)
	// EditVersions lists the locked versions, oldest first, without documents
	// except their picture_lock_path.
	EditVersions(ctx context.Context, projectID string) ([]EditManifestRecord, error)
	// EditVersion returns one locked version, or domain.ErrNoVersion.
	EditVersion(ctx context.Context, projectID string, version int) (EditManifestRecord, error)
	// TimelineRows returns the clip rows of a version in timeline order.
	TimelineRows(ctx context.Context, projectID string, version int) ([]domain.EditTimelineRow, error)
	// InsertEditDraft adds the draft and its clip rows; a second draft or a
	// taken version is domain.ErrEditDraftExists.
	InsertEditDraft(ctx context.Context, rec EditManifestRecord, rows []domain.EditTimelineRow) error
	// RefreshEditDraft writes the draft's pins and approval and makes its clip
	// rows exactly rows, if the draft is still at rec.Revision and its rows
	// still at priorRevisions; otherwise domain.ErrEditDraftChanged.
	RefreshEditDraft(ctx context.Context, rec EditManifestRecord, rows []domain.EditTimelineRow, priorRevisions map[string]int) error
	// SaveEditDraft writes the draft's approval if it is still at rec.Revision;
	// otherwise domain.ErrEditDraftChanged.
	SaveEditDraft(ctx context.Context, rec EditManifestRecord) error
	// SaveTimelineRow writes a Creator's change of one clip row if the version
	// is still a draft and the row still at row.Revision; otherwise
	// domain.ErrEditDraftChanged.
	SaveTimelineRow(ctx context.Context, projectID string, version int, row domain.EditTimelineRow) error
	// LockEditDraft turns the draft into the locked version rec.Doc if it is
	// still at rec.Revision and every clip row at rowRevisions; otherwise
	// domain.ErrEditDraftChanged.
	LockEditDraft(ctx context.Context, rec EditManifestRecord, rowRevisions map[string]int) error
	// EditBuilds returns the builds of a version, newest first.
	EditBuilds(ctx context.Context, projectID string, version int) ([]domain.EditBuild, error)
	// InsertEditBuild adds a pending build of the draft version with the next
	// build number of the video and the plan made for it. A build of the
	// version still unfinished and requested after runningSince is
	// domain.ErrEditBuildRunning; a version no longer a draft
	// domain.ErrEditDraftChanged.
	InsertEditBuild(ctx context.Context, projectID string, version int, runningSince time.Time, build domain.EditBuild,
		plan func(buildNo int) domain.PictureLockPlan) (domain.EditBuild, error)
	// FinishEditBuild records the outcome of a pending or running build (paths
	// relative to the project's shared folder). A ready outcome also marks the
	// clip rows of its version as built when the version is still a draft and
	// no newer build of it exists. An unknown build is
	// domain.ErrUnknownEditBuild; one with an outcome or cancelled
	// domain.ErrEditBuildFinished.
	FinishEditBuild(ctx context.Context, projectID string, buildNo int, result domain.EditBuildResult) error
	// CancelEditBuild marks a pending or running build cancelled; otherwise
	// domain.ErrEditBuildFinished, or domain.ErrUnknownEditBuild.
	CancelEditBuild(ctx context.Context, projectID string, buildNo int) error
}

// EditBuildPort hands a picture lock build to the orchestrator, which relays it
// to video-assembly outside any saga and reports the outcome back (ADR-0065).
type EditBuildPort interface {
	RequestPictureLock(ctx context.Context, projectID string, buildNo int, plan domain.PictureLockPlan) error
}

// EditManifestDesk is step 18 "Dựng & compositing": it lays the shots
// approved at step 17 on a timeline fixed by the motion-spec, lets the Creator
// change the transitions, gets the narration read (the per-line voice of the
// pinned script), has video-assembly build the picture lock, keeps the
// Creator's approval of a build, checks everything with no AI, and locks
// versions. See ADR-0060 and ADR-0065.
type EditManifestDesk struct {
	store     EditManifestStorePort
	authoring AuthoringInputPort
	voice     AnimaticVoicePort
	builds    EditBuildPort
	timeout   time.Duration
	now       func() time.Time
}

// NewEditManifestDesk wires the desk with the default build timeout.
func NewEditManifestDesk(store EditManifestStorePort, authoring AuthoringInputPort, voice AnimaticVoicePort, builds EditBuildPort) *EditManifestDesk {
	return &EditManifestDesk{store: store, authoring: authoring, voice: voice, builds: builds, timeout: domain.EditBuildTimeout, now: time.Now}
}

// WithBuildTimeout sets how long a build may wait for its outcome.
func (d *EditManifestDesk) WithBuildTimeout(t time.Duration) *EditManifestDesk {
	d.timeout = t
	return d
}

// --- inputs ----------------------------------------------------------------------------------

// editLatest is what is locked now: the latest shot-review with its document
// (0 when none), and the latest animation-production, motion-spec and script.
type editLatest struct {
	shotReview int
	review     domain.ShotReview
	animation  int
	motion     int
	script     int
}

func (l *editLatest) chain() domain.EditChain {
	return domain.EditChain{LatestShotReview: l.shotReview, LatestAnimation: l.animation, LatestMotion: l.motion, LatestScript: l.script}
}

func (l *editLatest) runBlocker() string {
	if l.shotReview == 0 {
		return domain.ErrEditInputsMissing.Error()
	}
	return ""
}

func (d *EditManifestDesk) latest(ctx context.Context, projectID string) (*editLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &editLatest{}
	reviews, err := d.store.ShotReviewVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(reviews); n > 0 {
		rec, err := d.store.ShotReviewVersion(ctx, projectID, reviews[n-1].Version)
		if err != nil {
			return nil, err
		}
		l.shotReview, l.review = rec.Version, rec.Doc
	}
	animations, err := d.store.AnimationVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(animations); n > 0 {
		l.animation = animations[n-1].Version
	}
	motions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(motions); n > 0 {
		l.motion = motions[n-1].Version
	}
	sv, err := d.authoring.LatestScriptVersion(ctx, projectID)
	switch {
	case err == nil:
		l.script = sv.Version
	case !errors.Is(err, domain.ErrScriptNotLocked):
		return nil, err
	}
	return l, nil
}

// editSources are the pinned documents: the shot-review, the
// animation-production it reviewed and the motion-spec that one renders.
type editSources struct {
	review    domain.ShotReview
	animation domain.AnimationProduction
	motion    domain.MotionSpec
}

func (s editSources) approved() map[string]bool {
	out := map[string]bool{}
	if s.review.ApprovalSummary != nil {
		for _, id := range s.review.ApprovalSummary.ApprovedShots {
			out[id] = true
		}
	}
	return out
}

// sourcesOf reads the chain the shot-review of version n pins and the pins it
// makes; review is that shot-review's document.
func (d *EditManifestDesk) sourcesOf(ctx context.Context, projectID string, n int, review *domain.ShotReview) (editSources, domain.EditSourceVersions, error) {
	var src editSources
	var refs domain.EditSourceVersions
	if review != nil {
		src.review = *review
	} else {
		rec, err := d.store.ShotReviewVersion(ctx, projectID, n)
		if err != nil {
			return src, refs, err
		}
		src.review = rec.Doc
	}
	anim, err := d.store.AnimationVersion(ctx, projectID, src.review.SourceVersions.AnimationProduction)
	if err != nil {
		return src, refs, err
	}
	src.animation = anim.Doc
	motion, err := d.store.MotionVersion(ctx, projectID, anim.Doc.SourceVersions.MotionSpec)
	if err != nil {
		return src, refs, err
	}
	src.motion = motion.Doc
	refs = domain.EditSourceVersions{ShotReview: n, AnimationProduction: anim.Version, MotionSpec: motion.Version,
		Script: motion.Doc.SourceVersions.Script, RenderSettings: anim.Doc.RenderSettings.Quality}
	return src, refs, nil
}

// sources reads the documents the pins name.
func (d *EditManifestDesk) sources(ctx context.Context, projectID string, refs domain.EditSourceVersions, l *editLatest) (editSources, error) {
	var review *domain.ShotReview
	if refs.ShotReview == l.shotReview {
		review = &l.review
	}
	src, _, err := d.sourcesOf(ctx, projectID, refs.ShotReview, review)
	return src, err
}

// voiceReport asks authoring-service where the voice of every line stands,
// without asking for any reading.
func (d *EditManifestDesk) voiceReport(ctx context.Context, projectID string, ids []string, scriptVersion int) (domain.VoiceReport, error) {
	if len(ids) == 0 {
		return domain.VoiceReport{Lines: []domain.VoiceLineState{}}, nil
	}
	return d.voice.EnsureVoice(ctx, projectID, VoiceRequest{ScriptVersion: scriptVersion, LineIDs: ids, ReportOnly: true})
}

// --- the draft -------------------------------------------------------------------------------

// draft returns the draft; with none it is domain.ErrEditLocked when a version
// is locked, domain.ErrEditNoDraft otherwise.
func (d *EditManifestDesk) draft(ctx context.Context, projectID string) (EditManifestRecord, error) {
	if strings.TrimSpace(projectID) == "" {
		return EditManifestRecord{}, ErrNoProjectID
	}
	rec, err := d.store.EditDraft(ctx, projectID)
	if !errors.Is(err, domain.ErrEditNoDraft) {
		return rec, err
	}
	versions, verr := d.store.EditVersions(ctx, projectID)
	if verr != nil {
		return rec, verr
	}
	if len(versions) > 0 {
		return rec, domain.ErrEditLocked
	}
	return rec, domain.ErrEditNoDraft
}

// --- the screen ------------------------------------------------------------------------------

// EditInputView is one input box of the screen.
type EditInputView struct {
	Input         domain.EditInputName `json:"input"`
	File          string               `json:"file"`
	Step          int                  `json:"step"`
	Version       int                  `json:"version"`
	LatestVersion int                  `json:"latest_version"`
	State         string               `json:"state"`
}

// Input box states.
const (
	EditInputLocked  = "locked"
	EditInputMissing = "missing"
	EditInputStale   = "stale"
)

// Narration states: every line read, some still being read, some not read.
const (
	EditNarrationReady   = "ready"
	EditNarrationReading = "reading"
	EditNarrationMissing = "missing"
)

// Build states of a clip: never in a ready build of the version, in the
// latest one as it is now, or changed since.
const (
	ClipBuiltNone    = "none"
	ClipBuiltCurrent = "current"
	ClipBuiltChanged = "changed"
)

// Screen statuses.
const (
	EditStatusEmpty  = "empty"
	EditStatusDraft  = "draft"
	EditStatusLocked = "locked"
)

// EditNarrationState is where the reading of the clips' lines stands.
type EditNarrationState struct {
	State      string                  `json:"state"`
	LinesReady int                     `json:"lines_ready"`
	LinesTotal int                     `json:"lines_total"`
	VoiceID    string                  `json:"voice_id"`
	Lines      []domain.VoiceLineState `json:"lines"`
}

// EditClipView is one clip of the timeline: the document's clip with its row
// revision, where its shot video is served, whether it is in the latest ready
// build, and the transition the pinned motion-spec gives it (nil when none).
type EditClipView struct {
	domain.EditClip
	Revision             int                    `json:"revision"`
	VideoURL             string                 `json:"video_url"`
	Built                string                 `json:"built"`
	MotionSpecTransition *domain.EditTransition `json:"motion_spec_transition"`
}

// EditBuildView is the newest build of the shown version; a build past the
// timeout with no outcome shows failed.
type EditBuildView struct {
	BuildNo         int        `json:"build_no"`
	Status          string     `json:"status"`
	Error           string     `json:"error"`
	Note            string     `json:"note"`
	RequestedAt     time.Time  `json:"requested_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	PictureLockURL  string     `json:"picture_lock_url"`
	VoiceoverURL    string     `json:"voiceover_url"`
	DurationSeconds float64    `json:"duration_seconds"`
}

// EditVersionView is one locked version in the history.
type EditVersionView struct {
	Version         int        `json:"version"`
	Note            string     `json:"note"`
	LockedAt        *time.Time `json:"locked_at"`
	PictureLockPath string     `json:"picture_lock_path"`
}

// EditManifestState is the whole screen of step 18.
type EditManifestState struct {
	Inputs         []EditInputView       `json:"inputs"`
	NarrationState EditNarrationState    `json:"narration_state"`
	CanRun         bool                  `json:"can_run"`
	RunBlocker     string                `json:"run_blocker"`
	Status         string                `json:"status"`
	Version        int                   `json:"version"`
	Revision       int                   `json:"revision"`
	RenderSettings domain.RenderSettings `json:"render_settings"`
	Document       *domain.EditManifest  `json:"document"`
	Clips          []EditClipView        `json:"clips"`
	Build          *EditBuildView        `json:"build"`
	Checks         []domain.EditCheck    `json:"checks"`
	ErrorCount     int                   `json:"error_count"`
	PendingCount   int                   `json:"pending_count"`
	WarningCount   int                   `json:"warning_count"`
	Blockers       []string              `json:"blockers"`
	CanBuild       bool                  `json:"can_build"`
	CanLock        bool                  `json:"can_lock"`
	CanContinue    bool                  `json:"can_continue"`
	LockedVersion  int                   `json:"locked_version"`
	LockedAt       *time.Time            `json:"locked_at"`
	Versions       []EditVersionView     `json:"versions"`

	draft        *EditManifestRecord
	rows         []domain.EditTimelineRow
	lines        []domain.EditNarrationLine
	buildState   domain.EditBuildState
	buildRunning bool
	nothingOnly  bool
}

// editFileURL is where api-gateway serves a file kept under the project's
// shared folder (rel is relative to it).
func editFileURL(projectID, rel string) string {
	return "/v1/projects/" + url.PathEscape(projectID) + "/" + rel
}

// State returns the screen; it asks authoring-service where the narration
// stands and reads nothing aloud.
func (d *EditManifestDesk) State(ctx context.Context, projectID string) (*EditManifestState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.EditVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &EditManifestState{Inputs: []EditInputView{}, Clips: []EditClipView{}, Checks: []domain.EditCheck{}, Blockers: []string{},
		Versions: []EditVersionView{}, Status: EditStatusEmpty, RunBlocker: l.runBlocker(),
		NarrationState: EditNarrationState{State: EditNarrationMissing, Lines: []domain.VoiceLineState{}}}
	st.CanRun = st.RunBlocker == ""
	var previous *EditManifestRecord
	for i, v := range versions {
		st.Versions = append(st.Versions, EditVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt, PictureLockPath: v.Doc.PictureLockPath})
		if i == len(versions)-1 {
			rec, err := d.store.EditVersion(ctx, projectID, v.Version)
			if err != nil {
				return nil, err
			}
			previous = &rec
			st.LockedVersion, st.LockedAt, st.CanContinue = rec.Version, rec.LockedAt, true
		}
	}
	draft, err := d.store.EditDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrEditNoDraft) {
		return nil, err
	}

	var shown domain.EditSourceVersions
	var src editSources
	var rows []domain.EditTimelineRow
	switch {
	case hasDraft:
		shown = draft.InputRefs
		if rows, err = d.store.TimelineRows(ctx, projectID, draft.Version); err != nil {
			return nil, err
		}
	case previous != nil:
		shown = previous.InputRefs
		if rows, err = d.store.TimelineRows(ctx, projectID, previous.Version); err != nil {
			return nil, err
		}
	case l.shotReview > 0:
		if src, shown, err = d.sourcesOf(ctx, projectID, l.shotReview, &l.review); err != nil {
			return nil, err
		}
		if rows, err = domain.BuildEditTimeline(src.animation, src.motion, nil, false); err != nil {
			return nil, err
		}
	}
	st.Inputs = editInputViews(shown, l)
	if shown.ShotReview == 0 {
		st.Blockers, _ = domain.EditLockBlockers(domain.EditLockState{})
		return st, nil
	}
	if hasDraft || previous != nil {
		if src, err = d.sources(ctx, projectID, shown, l); err != nil {
			return nil, err
		}
	}
	st.RenderSettings = src.animation.RenderSettings
	ids := domain.EditLineIDs(rows, src.motion)
	voice, err := d.voiceReport(ctx, projectID, ids, shown.Script)
	if err != nil {
		return nil, err
	}
	st.NarrationState = narrationState(voice, len(ids))
	lines := domain.PlaceEditNarration(projectID, rows, src.motion, voice)

	if !hasDraft {
		st.Blockers, _ = domain.EditLockBlockers(domain.EditLockState{})
		if previous == nil {
			return st, nil
		}
		doc := previous.Doc
		st.Status, st.Version, st.Document = EditStatusLocked, previous.Version, &doc
		st.Clips = editClipViews(projectID, doc.Timeline.Clips, rows, src.motion)
		builds, err := d.store.EditBuilds(ctx, projectID, previous.Version)
		if err != nil {
			return nil, err
		}
		st.Build = d.buildView(projectID, builds)
		return st, nil
	}

	builds, err := d.store.EditBuilds(ctx, projectID, draft.Version)
	if err != nil {
		return nil, err
	}
	in := domain.EditCheckInput{ProjectID: projectID, Version: draft.Version, Refs: draft.InputRefs, Chain: l.chain(), Rows: rows,
		Approved: src.approved(), Motion: src.motion, LineIDs: ids, Voice: voice, Lines: lines, RenderSettings: src.animation.RenderSettings,
		Builds: builds, Approval: draft.Draft.Approval, Now: d.now(), Timeout: d.timeout}
	st.buildState = in.BuildState()
	doc := domain.BuildEditManifest(domain.EditDocInput{ProjectID: projectID, Version: draft.Version, Refs: draft.InputRefs,
		RenderSettings: src.animation.RenderSettings, Rows: rows, Approved: src.approved(), VoiceID: voice.VoiceID, Lines: lines,
		Build: st.buildState.LatestReady, Approval: draft.Draft.Approval})
	st.Status, st.Version, st.Revision, st.Document = EditStatusDraft, draft.Version, draft.Revision, &doc
	st.draft, st.rows, st.lines = &draft, rows, lines
	st.Clips = editClipViews(projectID, doc.Timeline.Clips, rows, src.motion)
	st.Build = d.buildView(projectID, builds)
	for _, b := range builds {
		if b.Running(d.now(), d.timeout) {
			st.buildRunning = true
		}
	}
	st.Checks = domain.EditChecks(in)
	st.ErrorCount, st.PendingCount, st.WarningCount = domain.EditCounts(st.Checks)
	st.CanBuild = st.RunBlocker == "" && !st.buildRunning && len(domain.EditBuildBlockers(st.Checks)) == 0
	lockState := domain.EditLockState{Draft: &doc, RunBlocker: st.RunBlocker, Checks: st.Checks, BuildRunning: st.buildRunning}
	if previous != nil {
		lockState.Previous = &previous.Doc
	}
	st.Blockers, st.nothingOnly = domain.EditLockBlockers(lockState)
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

func narrationState(voice domain.VoiceReport, total int) EditNarrationState {
	lines := voice.Lines
	if lines == nil {
		lines = []domain.VoiceLineState{}
	}
	ns := EditNarrationState{State: EditNarrationMissing, LinesReady: voice.Ready(), LinesTotal: total, VoiceID: voice.VoiceID, Lines: lines}
	switch {
	case ns.LinesReady == total:
		ns.State = EditNarrationReady
	case voice.Reading() > 0:
		ns.State = EditNarrationReading
	}
	return ns
}

// editInputViews is the screen's input boxes for the shown pins; a box is
// stale when a newer version than the pinned chain holds is locked.
func editInputViews(shown domain.EditSourceVersions, l *editLatest) []EditInputView {
	out := make([]EditInputView, 0, len(domain.EditInputs))
	for _, in := range domain.EditInputs {
		v := EditInputView{Input: in, File: domain.EditInputFiles[in], Step: domain.EditInputSteps[in], State: EditInputLocked}
		switch in {
		case domain.EDInputShotReview:
			v.Version, v.LatestVersion = shown.ShotReview, l.shotReview
		case domain.EDInputAnimationProduction:
			v.Version, v.LatestVersion = shown.AnimationProduction, l.animation
		case domain.EDInputMotionSpec:
			v.Version, v.LatestVersion = shown.MotionSpec, l.motion
		case domain.EDInputScript:
			v.Version, v.LatestVersion = shown.Script, l.script
		}
		switch {
		case v.Version == 0:
			v.State = EditInputMissing
		case v.LatestVersion > v.Version:
			v.State = EditInputStale
		}
		out = append(out, v)
	}
	return out
}

// editClipViews adds to each clip its row's revision and build state, its
// video URL and the motion-spec's transition.
func editClipViews(projectID string, clips []domain.EditClip, rows []domain.EditTimelineRow, motion domain.MotionSpec) []EditClipView {
	byShot := map[string]domain.EditTimelineRow{}
	for _, r := range rows {
		byShot[r.ShotID] = r
	}
	shots := map[string]domain.MotionShot{}
	for _, s := range motion.Shots {
		shots[s.ShotID] = s
	}
	out := make([]EditClipView, 0, len(clips))
	for i, c := range clips {
		v := EditClipView{EditClip: c, Built: ClipBuiltNone}
		if r, ok := byShot[c.ShotID]; ok {
			v.Revision = r.Revision
			if r.BuiltBuildNo != nil {
				v.Built = ClipBuiltChanged
				if r.BuiltClipHash == r.ClipHash {
					v.Built = ClipBuiltCurrent
				}
			}
		}
		if c.RenderPath != "" {
			v.VideoURL = editFileURL(projectID, c.RenderPath)
		}
		if t := shots[c.ShotID].TransitionOut; t != nil && i < len(clips)-1 {
			v.MotionSpecTransition = &domain.EditTransition{Type: t.Type, DurationSeconds: t.DurationSeconds, TargetShotID: clips[i+1].ShotID,
				Source: domain.TransitionSourceMotionSpec}
		}
		out = append(out, v)
	}
	return out
}

func (d *EditManifestDesk) buildView(projectID string, builds []domain.EditBuild) *EditBuildView {
	if len(builds) == 0 {
		return nil
	}
	b := builds[0]
	v := &EditBuildView{BuildNo: b.BuildNo, Status: b.Status, Error: b.Error, Note: b.Note, RequestedAt: b.RequestedAt,
		FinishedAt: b.FinishedAt, DurationSeconds: b.DurationSeconds}
	if b.TimedOut(d.now(), d.timeout) {
		v.Status, v.Error = domain.BuildFailed, domain.EditTimeoutMessage(d.timeout)
	}
	if b.Status == domain.BuildReady {
		v.PictureLockURL, v.VoiceoverURL = editFileURL(projectID, b.PictureLockPath), editFileURL(projectID, b.VoiceoverPath)
	}
	return v
}

// draftScreen returns the screen when it shows a draft, or why there is none.
func (d *EditManifestDesk) draftScreen(ctx context.Context, projectID string) (*EditManifestState, error) {
	if _, err := d.draft(ctx, projectID); err != nil {
		return nil, err
	}
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft == nil {
		// The draft was locked between the two reads.
		return nil, domain.ErrEditDraftChanged
	}
	return st, nil
}

// --- commands --------------------------------------------------------------------------------

// Refresh pins the latest locked shot-review and the chain it pins. With no
// version yet it creates draft v1; otherwise the clip rows follow the new
// pins (domain.BuildEditTimeline), a Creator's transitions kept when
// keepTransitions and its two clips are still next to each other, and the
// approval is dropped. It is domain.ErrEditInputsMissing with no locked
// shot-review, domain.ErrEditLocked when a version is locked and no draft is
// open, and domain.ErrEditBuildRunning while a build of the draft runs.
func (d *EditManifestDesk) Refresh(ctx context.Context, projectID string, keepTransitions bool) (*EditManifestState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if l.shotReview == 0 {
		return nil, domain.ErrEditInputsMissing
	}
	rec, err := d.draft(ctx, projectID)
	creating := errors.Is(err, domain.ErrEditNoDraft)
	if err != nil && !creating {
		return nil, err
	}
	src, refs, err := d.sourcesOf(ctx, projectID, l.shotReview, &l.review)
	if err != nil {
		return nil, err
	}
	if creating {
		rows, err := domain.BuildEditTimeline(src.animation, src.motion, nil, false)
		if err != nil {
			return nil, err
		}
		rec = EditManifestRecord{ProjectID: projectID, Version: 1, Status: domain.EditRowDraft, InputRefs: refs}
		if err := d.store.InsertEditDraft(ctx, rec, rows); err != nil {
			return nil, err
		}
		return d.State(ctx, projectID)
	}
	if err := d.refuseWhileBuilding(ctx, projectID, rec.Version); err != nil {
		return nil, err
	}
	prior, err := d.store.TimelineRows(ctx, projectID, rec.Version)
	if err != nil {
		return nil, err
	}
	rows, err := domain.BuildEditTimeline(src.animation, src.motion, prior, keepTransitions)
	if err != nil {
		return nil, err
	}
	rec.InputRefs, rec.Draft.Approval = refs, nil
	if err := d.store.RefreshEditDraft(ctx, rec, rows, rowRevisions(prior)); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

func rowRevisions(rows []domain.EditTimelineRow) map[string]int {
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		out[r.ShotID] = r.Revision
	}
	return out
}

// refuseWhileBuilding is domain.ErrEditBuildRunning while a build of the
// version waits for its outcome in time.
func (d *EditManifestDesk) refuseWhileBuilding(ctx context.Context, projectID string, version int) error {
	builds, err := d.store.EditBuilds(ctx, projectID, version)
	if err != nil {
		return err
	}
	for _, b := range builds {
		if b.Running(d.now(), d.timeout) {
			return domain.ErrEditBuildRunning
		}
	}
	return nil
}

// editRow reads the draft and the clip row of shotID for a Creator's write at
// revision; it refuses while a build runs.
func (d *EditManifestDesk) editRow(ctx context.Context, projectID, shotID string, revision int) (EditManifestRecord, []domain.EditTimelineRow, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return rec, nil, err
	}
	rows, err := d.store.TimelineRows(ctx, projectID, rec.Version)
	if err != nil {
		return rec, nil, err
	}
	i := domain.EditRow(rows, shotID)
	if i < 0 {
		return rec, nil, domain.ErrUnknownEditClip
	}
	if err := d.refuseWhileBuilding(ctx, projectID, rec.Version); err != nil {
		return rec, nil, err
	}
	if rows[i].Revision != revision {
		return rec, nil, domain.ErrEditDraftChanged
	}
	return rec, rows, nil
}

// SetTransition gives a clip the Creator's transition (kind and length).
func (d *EditManifestDesk) SetTransition(ctx context.Context, projectID, shotID, kind string, seconds float64, revision int) (*EditManifestState, error) {
	rec, rows, err := d.editRow(ctx, projectID, shotID, revision)
	if err != nil {
		return nil, err
	}
	row, err := domain.SetEditTransition(rows, shotID, kind, seconds)
	if err != nil {
		return nil, err
	}
	if err := d.store.SaveTimelineRow(ctx, projectID, rec.Version, row); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// ResetTransition gives a clip back the pinned motion-spec's transition.
func (d *EditManifestDesk) ResetTransition(ctx context.Context, projectID, shotID string, revision int) (*EditManifestState, error) {
	rec, rows, err := d.editRow(ctx, projectID, shotID, revision)
	if err != nil {
		return nil, err
	}
	motion, err := d.store.MotionVersion(ctx, projectID, rec.InputRefs.MotionSpec)
	if err != nil {
		return nil, err
	}
	row, err := domain.ResetEditTransition(rows, shotID, motion.Doc)
	if err != nil {
		return nil, err
	}
	if err := d.store.SaveTimelineRow(ctx, projectID, rec.Version, row); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Narration asks authoring-service to read every line of the clips without a
// current voice file of the pinned script, or with force every line again.
func (d *EditManifestDesk) Narration(ctx context.Context, projectID string, force bool) (*EditManifestState, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := d.store.TimelineRows(ctx, projectID, rec.Version)
	if err != nil {
		return nil, err
	}
	motion, err := d.store.MotionVersion(ctx, projectID, rec.InputRefs.MotionSpec)
	if err != nil {
		return nil, err
	}
	if ids := domain.EditLineIDs(rows, motion.Doc); len(ids) > 0 {
		if _, err := d.voice.EnsureVoice(ctx, projectID, VoiceRequest{ScriptVersion: rec.InputRefs.Script, LineIDs: ids, Force: force}); err != nil {
			return nil, err
		}
	}
	return d.State(ctx, projectID)
}

// Build plans the picture lock of the timeline now and hands it to the
// orchestrator. It is domain.ErrEditBuildRunning while another build runs, a
// *domain.EditBuildChecksError while checks that block building remain, and
// domain.ErrEditBuildRequestFailed (with the build recorded failed) when the
// orchestrator does not take it.
func (d *EditManifestDesk) Build(ctx context.Context, projectID, note string) (*EditManifestState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.buildRunning {
		return nil, domain.ErrEditBuildRunning
	}
	if blocking := domain.EditBuildBlockers(st.Checks); len(blocking) > 0 {
		return nil, &domain.EditBuildChecksError{Checks: blocking}
	}
	if st.RunBlocker != "" {
		return nil, domain.ErrEditInputsMissing
	}
	version, rows, lines, rs := st.draft.Version, st.rows, st.lines, st.RenderSettings
	pending := domain.EditBuild{TimelineHash: st.buildState.TimelineHash, NarrationHash: st.buildState.NarrationHash, Note: clipNote(note)}
	build, err := d.store.InsertEditBuild(ctx, projectID, version, d.now().Add(-d.timeout), pending, func(n int) domain.PictureLockPlan {
		return domain.BuildPictureLockPlan(projectID, version, n, rows, rs, lines)
	})
	if err != nil {
		return nil, err
	}
	if err := d.builds.RequestPictureLock(ctx, projectID, build.BuildNo, build.Plan); err != nil {
		reason := "Không gửi được lệnh dựng: " + err.Error()
		if ferr := d.store.FinishEditBuild(ctx, projectID, build.BuildNo, domain.EditBuildResult{Status: domain.BuildFailed, Error: reason}); ferr != nil {
			return nil, fmt.Errorf("%w: %v (và không ghi được lỗi vào bản dựng: %v)", domain.ErrEditBuildRequestFailed, err, ferr)
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrEditBuildRequestFailed, err)
	}
	return d.State(ctx, projectID)
}

// CancelBuild drops a pending or running build; its outcome is refused when it
// arrives. video-assembly is not stopped.
func (d *EditManifestDesk) CancelBuild(ctx context.Context, projectID string, buildNo int) (*EditManifestState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if err := d.store.CancelEditBuild(ctx, projectID, buildNo); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// BuildResult records the outcome video-assembly reported for a build.
func (d *EditManifestDesk) BuildResult(ctx context.Context, projectID string, buildNo int, result domain.EditBuildResult) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	if err := result.Validate(projectID); err != nil {
		return err
	}
	return d.store.FinishEditBuild(ctx, projectID, buildNo, result.Relative(projectID))
}

// SetApproval records that the Creator watched build buildNo and approves it,
// or with nil withdraws the approval. A build of the video the draft does not
// have is domain.ErrUnknownEditBuild; any build but the draft's current one
// (the latest ready build of the timeline now) domain.ErrEditBuildNotCurrent.
func (d *EditManifestDesk) SetApproval(ctx context.Context, projectID string, buildNo *int, note string) (*EditManifestState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	if buildNo == nil {
		rec.Draft.Approval = nil
	} else {
		builds, err := d.store.EditBuilds(ctx, projectID, rec.Version)
		if err != nil {
			return nil, err
		}
		known := false
		for _, b := range builds {
			known = known || b.BuildNo == *buildNo
		}
		if !known {
			return nil, domain.ErrUnknownEditBuild
		}
		if c := st.buildState.Current; c == nil || c.BuildNo != *buildNo {
			return nil, domain.ErrEditBuildNotCurrent
		}
		rec.Draft.Approval = &domain.EditApproval{ApprovedBy: domain.EditApprover, ApprovedAt: d.now().UTC(), BuildNo: *buildNo, Note: clipNote(note)}
	}
	if err := d.store.SaveEditDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Lock checks the draft on a fresh read and writes the locked document from
// the clip rows, the current build and the approval. Blockers are a
// *domain.EditLockError, or domain.ErrNothingToLock when the only one is that
// nothing changed.
func (d *EditManifestDesk) Lock(ctx context.Context, projectID, note string) (*EditManifestState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.CanLock {
		if st.nothingOnly {
			return nil, domain.ErrNothingToLock
		}
		return nil, &domain.EditLockError{Blockers: st.Blockers}
	}
	at := d.now().UTC()
	rec := *st.draft
	rec.Note, rec.LockedAt = clipNote(note), &at
	rec.Doc = domain.LockEditManifest(*st.Document, at)
	if err := d.store.LockEditDraft(ctx, rec, rowRevisions(st.rows)); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Unlock opens draft version+1 from the latest locked version, copying its
// pins and clip rows (with the Creator's transitions); the approval is empty
// and nothing counts as built, since a build belongs to one version. It is
// domain.ErrEditDraftExists with a draft, domain.ErrEditNotLocked with no
// locked version.
func (d *EditManifestDesk) Unlock(ctx context.Context, projectID string) (*EditManifestState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.EditDraft(ctx, projectID); err == nil {
		return nil, domain.ErrEditDraftExists
	} else if !errors.Is(err, domain.ErrEditNoDraft) {
		return nil, err
	}
	versions, err := d.store.EditVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrEditNotLocked
	}
	locked, err := d.store.EditVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	rows, err := d.store.TimelineRows(ctx, projectID, locked.Version)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].BuiltBuildNo, rows[i].BuiltClipHash, rows[i].Revision = nil, "", 0
	}
	rec := EditManifestRecord{ProjectID: projectID, Version: locked.Version + 1, Status: domain.EditRowDraft, InputRefs: locked.InputRefs}
	if err := d.store.InsertEditDraft(ctx, rec, rows); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// EditVersionDetail is one locked version with its document.
type EditVersionDetail struct {
	Version   int                       `json:"version"`
	Status    string                    `json:"status"`
	Note      string                    `json:"note"`
	LockedAt  *time.Time                `json:"locked_at"`
	InputRefs domain.EditSourceVersions `json:"input_refs"`
	Document  domain.EditManifest       `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *EditManifestDesk) Version(ctx context.Context, projectID string, version int) (EditVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return EditVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.EditVersion(ctx, projectID, version)
	if err != nil {
		return EditVersionDetail{}, err
	}
	return EditVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt, InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns edit-manifest.json: the draft as it would be locked when
// draft is set, locked version n when n > 0, the latest locked version
// otherwise. Nothing there is domain.ErrNoVersion.
func (d *EditManifestDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.EditManifest, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.EditManifest{}, ErrNoProjectID
	}
	if draft {
		if _, err := d.store.EditDraft(ctx, projectID); errors.Is(err, domain.ErrEditNoDraft) {
			return domain.EditManifest{}, domain.ErrNoVersion
		} else if err != nil {
			return domain.EditManifest{}, err
		}
		st, err := d.State(ctx, projectID)
		if err != nil {
			return domain.EditManifest{}, err
		}
		if st.draft == nil {
			return domain.EditManifest{}, domain.ErrNoVersion
		}
		return *st.Document, nil
	}
	if n <= 0 {
		versions, err := d.store.EditVersions(ctx, projectID)
		if err != nil {
			return domain.EditManifest{}, err
		}
		if len(versions) == 0 {
			return domain.EditManifest{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.EditVersion(ctx, projectID, n)
	return rec.Doc, err
}
