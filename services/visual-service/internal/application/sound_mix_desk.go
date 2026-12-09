package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"visual/internal/domain"
)

// SoundMixRecord is one row of sound_mix_versions. A draft row carries Draft;
// a locked row carries Doc, the whole sound-mix.json. The version listing
// fills only Version, Note, LockedAt and Doc.VideoWithFinalAudioPath.
type SoundMixRecord struct {
	ProjectID string
	Version   int
	Status    string
	Draft     domain.SoundDraft
	Doc       domain.SoundMix
	InputRefs domain.SoundSourceVersions
	Revision  int
	Note      string
	LockedAt  *time.Time
}

// SoundAssetCheck runs inside the write's transaction on the library rows the
// written tracks use, each held FOR SHARE, so no deletion or licence change
// slips between the check and the write. A row that is not live is absent.
type SoundAssetCheck func(assets map[string]domain.AudioAsset) error

// SoundMixStorePort keeps step 19's versions and mix log in visual-db and
// reads the locked documents of steps 13 to 18 and the licensed library.
type SoundMixStorePort interface {
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	AnimationVersions(ctx context.Context, projectID string) ([]AnimationProductionRecord, error)
	ShotReviewVersions(ctx context.Context, projectID string) ([]ShotReviewRecord, error)
	EditVersions(ctx context.Context, projectID string) ([]EditManifestRecord, error)
	EditVersion(ctx context.Context, projectID string, version int) (EditManifestRecord, error)
	// AudioAssets returns the live library rows among ids, by id.
	AudioAssets(ctx context.Context, ids []string) (map[string]domain.AudioAsset, error)
	// SoundDraft returns the draft, or domain.ErrSoundNoDraft.
	SoundDraft(ctx context.Context, projectID string) (SoundMixRecord, error)
	// SoundVersions lists the locked versions, oldest first, without documents
	// except their video_with_final_audio_path.
	SoundVersions(ctx context.Context, projectID string) ([]SoundMixRecord, error)
	// SoundVersion returns one locked version, or domain.ErrNoVersion.
	SoundVersion(ctx context.Context, projectID string, version int) (SoundMixRecord, error)
	// InsertSoundDraft adds the draft; a second draft or a taken version is
	// domain.ErrSoundDraftExists.
	InsertSoundDraft(ctx context.Context, rec SoundMixRecord) error
	// SaveSoundDraft writes the draft's doc and pins if it is still at
	// rec.Revision (otherwise domain.ErrSoundDraftChanged), after holding every
	// library row its tracks use FOR SHARE and running check on them.
	SaveSoundDraft(ctx context.Context, rec SoundMixRecord, check SoundAssetCheck) error
	// LockSoundDraft turns the draft into the locked version if it is still
	// at rec.Revision (otherwise domain.ErrSoundDraftChanged): with every
	// library row its tracks use held FOR SHARE, build makes the locked
	// document from them, or refuses the lock with its error.
	LockSoundDraft(ctx context.Context, rec SoundMixRecord, build func(assets map[string]domain.AudioAsset) (domain.SoundMix, error)) error
	// SoundMixes returns the mixes of a version, newest first.
	SoundMixes(ctx context.Context, projectID string, version int) ([]domain.SoundMixRun, error)
	// InsertSoundMix adds a pending mix of the draft version with the next mix
	// number of the video and the plan made for it. A mix of the version still
	// unfinished and requested after runningSince is domain.ErrSoundMixRunning;
	// a draft no longer at draftRevision domain.ErrSoundDraftChanged.
	InsertSoundMix(ctx context.Context, projectID string, version, draftRevision int, runningSince time.Time, mix domain.SoundMixRun,
		plan func(mixNo int) domain.SoundMixPlan) (domain.SoundMixRun, error)
	// FinishSoundMix records the outcome of a pending or running mix (paths
	// relative to the project's shared folder). An unknown mix is
	// domain.ErrUnknownSoundMix; one with an outcome or cancelled
	// domain.ErrSoundMixFinished.
	FinishSoundMix(ctx context.Context, projectID string, mixNo int, result domain.SoundMixResult) error
	// CancelSoundMix marks a pending or running mix cancelled; otherwise
	// domain.ErrSoundMixFinished, or domain.ErrUnknownSoundMix.
	CancelSoundMix(ctx context.Context, projectID string, mixNo int) error
}

// SoundMixPort hands a mix to the orchestrator, which relays it to
// video-assembly outside any saga and reports the outcome back (ADR-0066).
type SoundMixPort interface {
	RequestSoundMix(ctx context.Context, projectID string, mixNo int, plan domain.SoundMixPlan) error
}

// SoundMixDesk is step 19 "Âm thanh & mix": it lays music and sound effects
// from the licensed library under the narration of the locked picture lock,
// has video-assembly mix and measure them, checks everything with no AI,
// keeps the Creator's approval of a mix and locks versions. See ADR-0060 and
// ADR-0066.
type SoundMixDesk struct {
	store      SoundMixStorePort
	authoring  AuthoringInputPort
	mixes      SoundMixPort
	thresholds domain.SoundThresholds
	timeout    time.Duration
	now        func() time.Time
}

// NewSoundMixDesk wires the desk with the default limits and mix timeout.
func NewSoundMixDesk(store SoundMixStorePort, authoring AuthoringInputPort, mixes SoundMixPort) *SoundMixDesk {
	return &SoundMixDesk{store: store, authoring: authoring, mixes: mixes, thresholds: domain.DefaultSoundThresholds(),
		timeout: domain.SoundMixTimeout, now: time.Now}
}

// WithThresholds sets the limits of the measurement and licence rules.
func (d *SoundMixDesk) WithThresholds(t domain.SoundThresholds) *SoundMixDesk {
	d.thresholds = t
	return d
}

// WithMixTimeout sets how long a mix may wait for its outcome.
func (d *SoundMixDesk) WithMixTimeout(t time.Duration) *SoundMixDesk {
	d.timeout = t
	return d
}

// --- inputs ----------------------------------------------------------------------------------

// soundLatest is what is locked now: the latest edit-manifest with its
// document (0 when none), and the latest shot-review, animation-production,
// motion-spec and script.
type soundLatest struct {
	edit     int
	manifest domain.EditManifest
	chain    domain.SoundChain
}

func (l *soundLatest) runBlocker() string {
	if l.edit == 0 {
		return domain.ErrSoundInputsMissing.Error()
	}
	return ""
}

func (d *SoundMixDesk) latest(ctx context.Context, projectID string) (*soundLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &soundLatest{}
	edits, err := d.store.EditVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(edits); n > 0 {
		rec, err := d.store.EditVersion(ctx, projectID, edits[n-1].Version)
		if err != nil {
			return nil, err
		}
		l.edit, l.manifest = rec.Version, rec.Doc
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
	l.chain = domain.SoundChain{LatestEditManifest: l.edit}
	if n := len(reviews); n > 0 {
		l.chain.LatestShotReview = reviews[n-1].Version
	}
	if n := len(animations); n > 0 {
		l.chain.LatestAnimation = animations[n-1].Version
	}
	if n := len(motions); n > 0 {
		l.chain.LatestMotion = motions[n-1].Version
	}
	sv, err := d.authoring.LatestScriptVersion(ctx, projectID)
	switch {
	case err == nil:
		l.chain.LatestScript = sv.Version
	case !errors.Is(err, domain.ErrScriptNotLocked):
		return nil, err
	}
	return l, nil
}

// manifest reads the locked edit-manifest of version n, from l when it is the latest.
func (d *SoundMixDesk) manifest(ctx context.Context, projectID string, n int, l *soundLatest) (domain.EditManifest, error) {
	if n == l.edit {
		return l.manifest, nil
	}
	rec, err := d.store.EditVersion(ctx, projectID, n)
	return rec.Doc, err
}

// --- the screen ------------------------------------------------------------------------------

// SoundInputView is one input box of the screen.
type SoundInputView struct {
	Input         domain.SoundInputName `json:"input"`
	File          string                `json:"file"`
	Step          int                   `json:"step"`
	Version       int                   `json:"version"`
	LatestVersion int                   `json:"latest_version"`
	State         string                `json:"state"`
}

// Input box states and screen statuses.
const (
	SoundInputLocked  = "locked"
	SoundInputMissing = "missing"
	SoundInputStale   = "stale"
	SoundStatusEmpty  = "empty"
	SoundStatusDraft  = "draft"
	SoundStatusLocked = "locked"
)

// SoundPictureView is the pinned picture lock.
type SoundPictureView struct {
	Path            string  `json:"path"`
	URL             string  `json:"url"`
	DurationSeconds float64 `json:"duration_seconds"`
	FPS             int     `json:"fps"`
}

// SoundTrackView is a track with where its file is served, the library
// status of that file ("" for the narration) and where it ends.
type SoundTrackView struct {
	domain.SoundTrack
	FileURL     string  `json:"file_url"`
	AssetStatus string  `json:"asset_status"`
	EndSeconds  float64 `json:"end_seconds"`
}

// SoundMixView is the newest mix of the shown version; a mix past the
// timeout with no outcome shows failed.
type SoundMixView struct {
	MixNo        int                       `json:"mix_no"`
	Status       string                    `json:"status"`
	Error        string                    `json:"error"`
	Note         string                    `json:"note"`
	RequestedAt  time.Time                 `json:"requested_at"`
	FinishedAt   *time.Time                `json:"finished_at"`
	FinalMixURL  string                    `json:"final_mix_url"`
	VideoURL     string                    `json:"video_url"`
	Measurements *domain.SoundMeasurements `json:"measurements"`
}

// SoundVersionView is one locked version in the history.
type SoundVersionView struct {
	Version                 int        `json:"version"`
	Note                    string     `json:"note"`
	LockedAt                *time.Time `json:"locked_at"`
	VideoWithFinalAudioPath string     `json:"video_with_final_audio_path"`
}

// SoundMixState is the whole screen of step 19.
type SoundMixState struct {
	Inputs         []SoundInputView         `json:"inputs"`
	CanRun         bool                     `json:"can_run"`
	RunBlocker     string                   `json:"run_blocker"`
	Status         string                   `json:"status"`
	Version        int                      `json:"version"`
	Revision       int                      `json:"revision"`
	PictureLock    *SoundPictureView        `json:"picture_lock"`
	NarrationLines []domain.SoundMixWindow  `json:"narration_lines"`
	Tracks         []SoundTrackView         `json:"tracks"`
	MixSettings    *domain.SoundMixSettings `json:"mix_settings"`
	Mix            *SoundMixView            `json:"mix"`
	Document       *domain.SoundMix         `json:"document"`
	Checks         []domain.SoundCheck      `json:"checks"`
	ErrorCount     int                      `json:"error_count"`
	PendingCount   int                      `json:"pending_count"`
	WarningCount   int                      `json:"warning_count"`
	Blockers       []string                 `json:"blockers"`
	CanMix         bool                     `json:"can_mix"`
	CanLock        bool                     `json:"can_lock"`
	CanContinue    bool                     `json:"can_continue"`
	LockedVersion  int                      `json:"locked_version"`
	LockedAt       *time.Time               `json:"locked_at"`
	Versions       []SoundVersionView       `json:"versions"`
	Thresholds     domain.SoundThresholds   `json:"thresholds"`

	draft      *SoundMixRecord
	manifest   domain.EditManifest
	assets     map[string]domain.AudioAsset
	mixState   domain.SoundMixState
	mixRunning bool
	nothing    bool
}

// SoundAssetDeleted is the asset status of a track whose library file was deleted.
const SoundAssetDeleted = "deleted"

// soundFileURL is where api-gateway serves a library file.
func soundFileURL(assetID string) string { return "/v1/audio-library/" + assetID + "/file" }

// State returns the screen.
func (d *SoundMixDesk) State(ctx context.Context, projectID string) (*SoundMixState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.SoundVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &SoundMixState{Inputs: []SoundInputView{}, NarrationLines: []domain.SoundMixWindow{}, Tracks: []SoundTrackView{},
		Checks: []domain.SoundCheck{}, Blockers: []string{}, Versions: []SoundVersionView{}, Status: SoundStatusEmpty,
		RunBlocker: l.runBlocker(), Thresholds: d.thresholds}
	st.CanRun = st.RunBlocker == ""
	var previous *SoundMixRecord
	for i, v := range versions {
		st.Versions = append(st.Versions, SoundVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt,
			VideoWithFinalAudioPath: v.Doc.VideoWithFinalAudioPath})
		if i == len(versions)-1 {
			rec, err := d.store.SoundVersion(ctx, projectID, v.Version)
			if err != nil {
				return nil, err
			}
			previous = &rec
			st.LockedVersion, st.LockedAt, st.CanContinue = rec.Version, rec.LockedAt, true
		}
	}
	draft, err := d.store.SoundDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrSoundNoDraft) {
		return nil, err
	}
	var shown domain.SoundSourceVersions
	switch {
	case hasDraft:
		shown = draft.InputRefs
	case previous != nil:
		shown = previous.InputRefs
	case l.edit > 0:
		shown = domain.SoundRefsOf(l.edit, l.manifest)
	}
	st.Inputs = soundInputViews(shown, l.chain)
	if !hasDraft {
		st.Blockers, _ = domain.SoundLockBlockers(domain.SoundLockState{})
		if previous == nil {
			return st, nil
		}
		doc := previous.Doc
		m, err := d.manifest(ctx, projectID, previous.InputRefs.EditManifest, l)
		if err != nil {
			return nil, err
		}
		assets, err := d.store.AudioAssets(ctx, domain.LibraryAssetIDs(doc.AudioTracks))
		if err != nil {
			return nil, err
		}
		mixes, err := d.store.SoundMixes(ctx, projectID, previous.Version)
		if err != nil {
			return nil, err
		}
		settings := doc.MixSettings
		st.Status, st.Version, st.Document, st.MixSettings = SoundStatusLocked, previous.Version, &doc, &settings
		d.fillShared(st, projectID, m, doc.AudioTracks, assets, mixes)
		return st, nil
	}

	m, err := d.manifest(ctx, projectID, draft.InputRefs.EditManifest, l)
	if err != nil {
		return nil, err
	}
	draft.Draft.Normalize()
	assets, err := d.store.AudioAssets(ctx, domain.LibraryAssetIDs(draft.Draft.AudioTracks))
	if err != nil {
		return nil, err
	}
	mixes, err := d.store.SoundMixes(ctx, projectID, draft.Version)
	if err != nil {
		return nil, err
	}
	in := domain.SoundCheckInput{ProjectID: projectID, Version: draft.Version, Refs: draft.InputRefs, Chain: l.chain, Manifest: m,
		Draft: draft.Draft, Assets: assets, Mixes: mixes, Thresholds: d.thresholds, Now: d.now(), Timeout: d.timeout}
	st.mixState = in.MixState()
	doc := domain.BuildSoundMix(domain.SoundDocInput{ProjectID: projectID, Version: draft.Version, Refs: draft.InputRefs, Manifest: m,
		Draft: draft.Draft, Assets: assets, Mix: st.mixState.LatestReady})
	settings := draft.Draft.MixSettings
	st.Status, st.Version, st.Revision, st.Document, st.MixSettings = SoundStatusDraft, draft.Version, draft.Revision, &doc, &settings
	st.draft, st.manifest, st.assets = &draft, m, assets
	d.fillShared(st, projectID, m, doc.AudioTracks, assets, mixes)
	for _, r := range mixes {
		if r.Running(d.now(), d.timeout) {
			st.mixRunning = true
		}
	}
	st.Checks = domain.SoundChecks(in)
	st.ErrorCount, st.PendingCount, st.WarningCount = domain.SoundCounts(st.Checks)
	st.CanMix = st.RunBlocker == "" && !st.mixRunning && len(domain.SoundMixBlockers(st.Checks)) == 0
	lockState := domain.SoundLockState{Draft: &doc, RunBlocker: st.RunBlocker, Checks: st.Checks, MixRunning: st.mixRunning}
	if previous != nil {
		lockState.Previous = &previous.Doc
	}
	st.Blockers, st.nothing = domain.SoundLockBlockers(lockState)
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

// fillShared fills what a draft and a locked version show alike: the picture
// lock, the reading windows, the tracks and the newest mix.
func (d *SoundMixDesk) fillShared(st *SoundMixState, projectID string, m domain.EditManifest, tracks []domain.SoundTrack,
	assets map[string]domain.AudioAsset, mixes []domain.SoundMixRun) {
	st.PictureLock = &SoundPictureView{Path: m.PictureLockPath, URL: editFileURL(projectID, m.PictureLockPath),
		DurationSeconds: m.Timeline.TotalSeconds, FPS: m.RenderSettings.FPS}
	st.NarrationLines = domain.NarrationWindows(m)
	for _, t := range tracks {
		v := SoundTrackView{SoundTrack: t, EndSeconds: t.EndSeconds()}
		switch {
		case t.FromLibrary():
			v.FileURL = soundFileURL(t.Source.AssetID)
			v.AssetStatus = SoundAssetDeleted
			if a, ok := assets[t.Source.AssetID]; ok {
				v.AssetStatus = a.Status(d.now())
			}
		case t.Source.FilePath != "":
			v.FileURL = editFileURL(projectID, t.Source.FilePath)
		}
		st.Tracks = append(st.Tracks, v)
	}
	st.Mix = d.mixView(projectID, mixes)
}

// soundInputViews is the screen's input boxes for the shown pins; a box is
// stale when a newer version than the pinned one is locked.
func soundInputViews(shown domain.SoundSourceVersions, chain domain.SoundChain) []SoundInputView {
	out := make([]SoundInputView, 0, len(domain.SoundInputs))
	for _, in := range domain.SoundInputs {
		v := SoundInputView{Input: in, File: domain.SoundInputFiles[in], Step: domain.SoundInputSteps[in], State: SoundInputLocked}
		switch in {
		case domain.SMInputEditManifest:
			v.Version, v.LatestVersion = shown.EditManifest, chain.LatestEditManifest
		case domain.SMInputShotReview:
			v.Version, v.LatestVersion = shown.ShotReview, chain.LatestShotReview
		case domain.SMInputAnimationProduction:
			v.Version, v.LatestVersion = shown.AnimationProduction, chain.LatestAnimation
		case domain.SMInputMotionSpec:
			v.Version, v.LatestVersion = shown.MotionSpec, chain.LatestMotion
		case domain.SMInputScript:
			v.Version, v.LatestVersion = shown.Script, chain.LatestScript
		}
		switch {
		case v.Version == 0:
			v.State = SoundInputMissing
		case v.LatestVersion > v.Version:
			v.State = SoundInputStale
		}
		out = append(out, v)
	}
	return out
}

func (d *SoundMixDesk) mixView(projectID string, mixes []domain.SoundMixRun) *SoundMixView {
	if len(mixes) == 0 {
		return nil
	}
	r := mixes[0]
	v := &SoundMixView{MixNo: r.MixNo, Status: r.Status, Error: r.Error, Note: r.Note, RequestedAt: r.RequestedAt, FinishedAt: r.FinishedAt,
		Measurements: r.Measurements}
	if r.TimedOut(d.now(), d.timeout) {
		v.Status, v.Error = domain.BuildFailed, domain.SoundTimeoutMessage(d.timeout)
	}
	if r.Status == domain.BuildReady {
		v.FinalMixURL, v.VideoURL = editFileURL(projectID, r.FinalMixPath), editFileURL(projectID, r.VideoPath)
	}
	return v
}

// draftScreen returns the screen when it shows a draft; with none it is
// domain.ErrSoundLocked when a version is locked, domain.ErrSoundNoDraft otherwise.
func (d *SoundMixDesk) draftScreen(ctx context.Context, projectID string) (*SoundMixState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft == nil {
		if st.LockedVersion > 0 {
			return nil, domain.ErrSoundLocked
		}
		return nil, domain.ErrSoundNoDraft
	}
	return st, nil
}

// writable returns the screen for a Creator's write on the draft at revision:
// it refuses while a mix runs and when the draft moved on.
func (d *SoundMixDesk) writable(ctx context.Context, projectID string, revision int) (*SoundMixState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.mixRunning {
		return nil, domain.ErrSoundMixRunning
	}
	if st.draft.Revision != revision {
		return nil, domain.ErrSoundDraftChanged
	}
	return st, nil
}

// --- commands --------------------------------------------------------------------------------

// Refresh pins the latest locked edit-manifest and the chain it was built
// from. With no version yet it creates draft v1 with the narration track and
// the default settings; otherwise the draft follows the new picture lock
// (domain.RefreshSoundDraft) and the approval is dropped. It is
// domain.ErrSoundInputsMissing with no locked edit-manifest,
// domain.ErrSoundLocked when a version is locked and no draft is open, and
// domain.ErrSoundMixRunning while a mix runs.
func (d *SoundMixDesk) Refresh(ctx context.Context, projectID string) (*SoundMixState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if l.edit == 0 {
		return nil, domain.ErrSoundInputsMissing
	}
	st, err := d.draftScreen(ctx, projectID)
	if errors.Is(err, domain.ErrSoundNoDraft) {
		rec := SoundMixRecord{ProjectID: projectID, Version: 1, Status: domain.SoundRowDraft, InputRefs: domain.SoundRefsOf(l.edit, l.manifest),
			Draft: domain.NewSoundDraft(l.edit, l.manifest)}
		if err := d.store.InsertSoundDraft(ctx, rec); err != nil {
			return nil, err
		}
		return d.State(ctx, projectID)
	}
	if err != nil {
		return nil, err
	}
	if st.mixRunning {
		return nil, domain.ErrSoundMixRunning
	}
	rec := *st.draft
	rec.Draft = domain.RefreshSoundDraft(rec.Draft, rec.InputRefs.EditManifest, st.manifest, l.edit, l.manifest)
	rec.InputRefs = domain.SoundRefsOf(l.edit, l.manifest)
	if err := d.store.SaveSoundDraft(ctx, rec, nil); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// AddTrack makes a track from a usable library file. An unknown file is
// domain.ErrAudioAssetNotFound, a file that is not usable
// domain.ErrSoundAssetNotUsable (also when it stops being usable before the
// write), values wrong whatever the timeline domain.ErrInvalidEdit.
func (d *SoundMixDesk) AddTrack(ctx context.Context, projectID, assetID string, p domain.SoundTrackPatch, revision int) (*SoundMixState, error) {
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	assets, err := d.store.AudioAssets(ctx, []string{assetID})
	if err != nil {
		return nil, err
	}
	asset, ok := assets[assetID]
	if !ok {
		return nil, domain.ErrAudioAssetNotFound
	}
	if asset.Status(d.now()) != domain.AudioStatusUsable {
		return nil, domain.ErrSoundAssetNotUsable
	}
	rec := *st.draft
	draft := copySoundDraft(rec.Draft)
	t, err := domain.NewLibraryTrack(&draft, asset, st.manifest, p)
	if err != nil {
		return nil, err
	}
	draft.AudioTracks = append(draft.AudioTracks, t)
	rec.Draft = draft
	check := func(held map[string]domain.AudioAsset) error {
		a, ok := held[assetID]
		if !ok {
			return domain.ErrAudioAssetNotFound
		}
		if a.Status(d.now()) != domain.AudioStatusUsable {
			return domain.ErrSoundAssetNotUsable
		}
		return nil
	}
	if err := d.store.SaveSoundDraft(ctx, rec, check); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// copySoundDraft copies the draft's lists and maps so a change does not touch the read one.
func copySoundDraft(in domain.SoundDraft) domain.SoundDraft {
	in.Normalize()
	out := in
	out.AudioTracks = append([]domain.SoundTrack{}, in.AudioTracks...)
	out.NextTrackSeq = map[string]int{}
	for k, v := range in.NextTrackSeq {
		out.NextTrackSeq[k] = v
	}
	out.TimingReview = map[string]int{}
	for k, v := range in.TimingReview {
		out.TimingReview[k] = v
	}
	return out
}

// requireLive is the check of a write that keeps library tracks: every file
// they use must still be in the library.
func requireLive(ids []string) SoundAssetCheck {
	return func(held map[string]domain.AudioAsset) error {
		for _, id := range ids {
			if _, ok := held[id]; !ok {
				return fmt.Errorf("%w: %s", domain.ErrAudioAssetNotFound, id)
			}
		}
		return nil
	}
}

// UpdateTrack writes the Creator's change on a track; the narration track
// takes only a gain. A save of a track ends its timing review.
func (d *SoundMixDesk) UpdateTrack(ctx context.Context, projectID, trackID string, p domain.SoundTrackPatch, revision int) (*SoundMixState, error) {
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := copySoundDraft(rec.Draft)
	i := domain.SoundTrackIndex(draft.AudioTracks, trackID)
	if i < 0 {
		return nil, domain.ErrUnknownSoundTrack
	}
	t, err := domain.UpdateSoundTrack(draft.AudioTracks[i], st.manifest, p)
	if err != nil {
		return nil, err
	}
	draft.AudioTracks[i] = t
	delete(draft.TimingReview, trackID)
	rec.Draft = draft
	var ids []string
	if t.FromLibrary() {
		ids = []string{t.Source.AssetID}
	}
	if err := d.store.SaveSoundDraft(ctx, rec, requireLive(ids)); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// DeleteTrack removes a music or sound effect track; the narration track is
// domain.ErrSoundVoiceTrack.
func (d *SoundMixDesk) DeleteTrack(ctx context.Context, projectID, trackID string, revision int) (*SoundMixState, error) {
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := copySoundDraft(rec.Draft)
	i := domain.SoundTrackIndex(draft.AudioTracks, trackID)
	if i < 0 {
		return nil, domain.ErrUnknownSoundTrack
	}
	if draft.AudioTracks[i].Type == domain.SoundTrackVoiceover {
		return nil, domain.ErrSoundVoiceTrack
	}
	draft.AudioTracks = append(draft.AudioTracks[:i], draft.AudioTracks[i+1:]...)
	delete(draft.TimingReview, trackID)
	rec.Draft = draft
	if err := d.store.SaveSoundDraft(ctx, rec, nil); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// UpdateSettings writes a partial change of the mix settings; a value out of
// its limits is domain.ErrInvalidEdit.
func (d *SoundMixDesk) UpdateSettings(ctx context.Context, projectID string, p domain.SoundMixSettingsPatch, revision int) (*SoundMixState, error) {
	st, err := d.writable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := copySoundDraft(rec.Draft)
	s, err := p.Apply(draft.MixSettings)
	if err != nil {
		return nil, err
	}
	draft.MixSettings = s
	rec.Draft = draft
	if err := d.store.SaveSoundDraft(ctx, rec, nil); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Mix plans the mix of the draft now and hands it to the orchestrator. It is
// domain.ErrSoundMixRunning while another mix runs, a
// *domain.SoundMixChecksError while checks that block mixing remain, and
// domain.ErrSoundMixRequestFailed (with the mix recorded failed) when the
// orchestrator does not take it.
func (d *SoundMixDesk) Mix(ctx context.Context, projectID, note string) (*SoundMixState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.mixRunning {
		return nil, domain.ErrSoundMixRunning
	}
	if blocking := domain.SoundMixBlockers(st.Checks); len(blocking) > 0 {
		return nil, &domain.SoundMixChecksError{Checks: blocking}
	}
	if st.RunBlocker != "" {
		return nil, domain.ErrSoundInputsMissing
	}
	rec, m := *st.draft, st.manifest
	pending := domain.SoundMixRun{MixHash: st.mixState.MixHash, Note: clipNote(note)}
	run, err := d.store.InsertSoundMix(ctx, projectID, rec.Version, rec.Revision, d.now().Add(-d.timeout), pending, func(n int) domain.SoundMixPlan {
		return domain.BuildSoundMixPlan(projectID, rec.Version, n, m, rec.Draft.AudioTracks, rec.Draft.MixSettings)
	})
	if err != nil {
		return nil, err
	}
	if err := d.mixes.RequestSoundMix(ctx, projectID, run.MixNo, run.Plan); err != nil {
		reason := "Không gửi được lệnh mix: " + err.Error()
		if ferr := d.store.FinishSoundMix(ctx, projectID, run.MixNo, domain.SoundMixResult{Status: domain.BuildFailed, Error: reason}); ferr != nil {
			return nil, fmt.Errorf("%w: %v (và không ghi được lỗi vào bản mix: %v)", domain.ErrSoundMixRequestFailed, err, ferr)
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrSoundMixRequestFailed, err)
	}
	return d.State(ctx, projectID)
}

// CancelMix drops a pending or running mix; its outcome is refused when it
// arrives. video-assembly is not stopped.
func (d *SoundMixDesk) CancelMix(ctx context.Context, projectID string, mixNo int) (*SoundMixState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if err := d.store.CancelSoundMix(ctx, projectID, mixNo); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// MixResult records the outcome video-assembly reported for a mix.
func (d *SoundMixDesk) MixResult(ctx context.Context, projectID string, mixNo int, result domain.SoundMixResult) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	if err := result.Validate(projectID); err != nil {
		return err
	}
	return d.store.FinishSoundMix(ctx, projectID, mixNo, result.Relative(projectID))
}

// SetApproval records that the Creator listened to mix mixNo and approves it,
// or with nil withdraws the approval. A mix the draft does not have is
// domain.ErrUnknownSoundMix; any mix but the draft's current one
// domain.ErrSoundMixNotCurrent.
func (d *SoundMixDesk) SetApproval(ctx context.Context, projectID string, mixNo *int, note string) (*SoundMixState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := copySoundDraft(rec.Draft)
	if mixNo == nil {
		draft.Approval = nil
	} else {
		mixes, err := d.store.SoundMixes(ctx, projectID, rec.Version)
		if err != nil {
			return nil, err
		}
		known := false
		for _, r := range mixes {
			known = known || r.MixNo == *mixNo
		}
		if !known {
			return nil, domain.ErrUnknownSoundMix
		}
		if c := st.mixState.Current; c == nil || c.MixNo != *mixNo {
			return nil, domain.ErrSoundMixNotCurrent
		}
		draft.Approval = &domain.SoundApproval{ApprovedBy: domain.SoundApprover, ApprovedAt: d.now().UTC(), MixNo: *mixNo, Note: clipNote(note)}
	}
	rec.Draft = draft
	if err := d.store.SaveSoundDraft(ctx, rec, nil); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Lock checks the draft on a fresh read (licence expiry included, as of now)
// and writes the locked document with every library track's licence as the
// library has it, re-checked inside the write with the rows held. Blockers
// are a *domain.SoundLockError, or domain.ErrNothingToLock when the only one
// is that nothing changed.
func (d *SoundMixDesk) Lock(ctx context.Context, projectID, note string) (*SoundMixState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.CanLock {
		if st.nothing {
			return nil, domain.ErrNothingToLock
		}
		return nil, &domain.SoundLockError{Blockers: st.Blockers}
	}
	at := d.now().UTC()
	rec := *st.draft
	rec.Note, rec.LockedAt = clipNote(note), &at
	draftDoc := *st.Document
	build := func(held map[string]domain.AudioAsset) (domain.SoundMix, error) {
		blockers := []string{}
		for _, t := range draftDoc.AudioTracks {
			if t.FromLibrary() {
				a, ok := held[t.Source.AssetID]
				blockers = append(blockers, domain.LicenseProblems(t.TrackID, t.Source.AssetID, a, ok, at)...)
			}
		}
		if len(blockers) > 0 {
			return domain.SoundMix{}, &domain.SoundLockError{Blockers: blockers}
		}
		return domain.LockSoundMix(draftDoc, at, held)
	}
	if err := d.store.LockSoundDraft(ctx, rec, build); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Unlock opens draft version+1 from the latest locked version, copying its
// pins, tracks (without the licence snapshots), settings and track numbering;
// the approval is empty and the draft must be mixed again, since a mix
// belongs to one version. It is domain.ErrSoundDraftExists with a draft,
// domain.ErrSoundNotLocked with no locked version.
func (d *SoundMixDesk) Unlock(ctx context.Context, projectID string) (*SoundMixState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.SoundDraft(ctx, projectID); err == nil {
		return nil, domain.ErrSoundDraftExists
	} else if !errors.Is(err, domain.ErrSoundNoDraft) {
		return nil, err
	}
	versions, err := d.store.SoundVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrSoundNotLocked
	}
	locked, err := d.store.SoundVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	draft := domain.SoundDraft{MixSettings: locked.Doc.MixSettings, NextTrackSeq: soundTrackSeq(locked.Doc.AudioTracks)}
	for _, t := range locked.Doc.AudioTracks {
		t.License = nil
		draft.AudioTracks = append(draft.AudioTracks, t)
	}
	draft.Normalize()
	rec := SoundMixRecord{ProjectID: projectID, Version: locked.Version + 1, Status: domain.SoundRowDraft, InputRefs: locked.InputRefs, Draft: draft}
	if err := d.store.InsertSoundDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// soundTrackSeq is the highest track number in use per type, read from the
// track ids of a locked document, so a new version does not give an id twice.
func soundTrackSeq(tracks []domain.SoundTrack) map[string]int {
	out := map[string]int{}
	for _, t := range tracks {
		var n int
		if i := strings.LastIndex(t.TrackID, "-"); i >= 0 {
			if _, err := fmt.Sscanf(t.TrackID[i+1:], "%d", &n); err == nil && n > out[t.Type] && t.Type != domain.SoundTrackVoiceover {
				out[t.Type] = n
			}
		}
	}
	return out
}

// SoundVersionDetail is one locked version with its document.
type SoundVersionDetail struct {
	Version   int                        `json:"version"`
	Status    string                     `json:"status"`
	Note      string                     `json:"note"`
	LockedAt  *time.Time                 `json:"locked_at"`
	InputRefs domain.SoundSourceVersions `json:"input_refs"`
	Document  domain.SoundMix            `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *SoundMixDesk) Version(ctx context.Context, projectID string, version int) (SoundVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return SoundVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.SoundVersion(ctx, projectID, version)
	if err != nil {
		return SoundVersionDetail{}, err
	}
	return SoundVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt, InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns sound-mix.json: the draft as it would be locked when draft
// is set, locked version n when n > 0, the latest locked version otherwise.
// Nothing there is domain.ErrNoVersion.
func (d *SoundMixDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.SoundMix, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.SoundMix{}, ErrNoProjectID
	}
	if draft {
		st, err := d.State(ctx, projectID)
		if err != nil {
			return domain.SoundMix{}, err
		}
		if st.draft == nil {
			return domain.SoundMix{}, domain.ErrNoVersion
		}
		return *st.Document, nil
	}
	if n <= 0 {
		versions, err := d.store.SoundVersions(ctx, projectID)
		if err != nil {
			return domain.SoundMix{}, err
		}
		if len(versions) == 0 {
			return domain.SoundMix{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.SoundVersion(ctx, projectID, n)
	return rec.Doc, err
}
