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

// DeliveryRecord is one row of delivery_manifest_versions. A draft row
// carries Draft; a locked row carries Doc, the whole delivery-manifest.json.
// The version listing fills only Version, Note, LockedAt and InputRefs.
type DeliveryRecord struct {
	ProjectID string
	Version   int
	Status    string
	Draft     domain.DeliveryDraft
	Doc       domain.DeliveryManifest
	InputRefs domain.DeliverySourceVersions
	Revision  int
	Note      string
	LockedAt  *time.Time
}

// DeliveryStorePort keeps step 21's versions, export log and publication log
// in visual-db and reads the locked documents of steps 15 to 19.
type DeliveryStorePort interface {
	SoundVersion(ctx context.Context, projectID string, version int) (SoundMixRecord, error)
	EditVersion(ctx context.Context, projectID string, version int) (EditManifestRecord, error)
	AnimationVersion(ctx context.Context, projectID string, version int) (AnimationProductionRecord, error)
	ProductionVersion(ctx context.Context, projectID string, version int) (AssetProductionRecord, error)
	// DeliveryDraft returns the draft, or domain.ErrDeliveryNoDraft.
	DeliveryDraft(ctx context.Context, projectID string) (DeliveryRecord, error)
	// DeliveryVersions lists the locked versions, oldest first, without documents.
	DeliveryVersions(ctx context.Context, projectID string) ([]DeliveryRecord, error)
	// DeliveryVersion returns one locked version, or domain.ErrNoVersion.
	DeliveryVersion(ctx context.Context, projectID string, version int) (DeliveryRecord, error)
	// InsertDeliveryDraft adds the draft; a second draft or a taken version is
	// domain.ErrDeliveryDraftExists.
	InsertDeliveryDraft(ctx context.Context, rec DeliveryRecord) error
	// SaveDeliveryDraft writes the draft's doc and pins if it is still at
	// rec.Revision, otherwise domain.ErrDeliveryDraftChanged.
	SaveDeliveryDraft(ctx context.Context, rec DeliveryRecord) error
	// LockDeliveryDraft turns the draft into the locked version with document
	// doc if it is still at rec.Revision, otherwise domain.ErrDeliveryDraftChanged.
	LockDeliveryDraft(ctx context.Context, rec DeliveryRecord, doc domain.DeliveryManifest) error
	// DeliveryExports returns the video's exports, newest first.
	DeliveryExports(ctx context.Context, projectID string) ([]domain.DeliveryExport, error)
	// InsertDeliveryExport adds a pending export of the draft version with the
	// next export number of the video; plan gets its output folder there. An
	// export still unfinished and requested after runningSince is
	// domain.ErrDeliveryExportRunning; no draft at version is
	// domain.ErrDeliveryDraftChanged.
	InsertDeliveryExport(ctx context.Context, projectID string, version int, runningSince time.Time, plan domain.DeliveryExportPlan,
		parts domain.DeliveryExportParts) (domain.DeliveryExport, error)
	// FinishDeliveryExport records the outcome of a pending or running export.
	// An unknown one is domain.ErrUnknownDeliveryExport; one with an outcome or
	// cancelled domain.ErrDeliveryExportFinished.
	FinishDeliveryExport(ctx context.Context, projectID string, exportNo int, result domain.DeliveryExportResult) error
	// CancelDeliveryExport marks a pending or running export cancelled;
	// otherwise domain.ErrDeliveryExportFinished, or domain.ErrUnknownDeliveryExport.
	CancelDeliveryExport(ctx context.Context, projectID string, exportNo int) error
	// DeliveryPublications returns the video's publications, newest first.
	DeliveryPublications(ctx context.Context, projectID string) ([]domain.DeliveryPublication, error)
	// InsertDeliveryPublication adds a pending publication of locked version
	// manifestVersion. A publication still unfinished is
	// domain.ErrDeliveryPublishRunning; a version that is not the latest
	// locked one, or an open draft, is domain.ErrDeliveryNotLocked.
	InsertDeliveryPublication(ctx context.Context, projectID string, manifestVersion int, req domain.DeliveryPublishRequest) (domain.DeliveryPublication, error)
	// InsertAwaitingDeliveryPublication adds a pending publication of version
	// that waits for its export (awaits_export). version must be the open
	// draft, or the latest locked version with no draft open, otherwise
	// domain.ErrDeliveryDraftChanged; a publication still unfinished is
	// domain.ErrDeliveryPublishRunning.
	InsertAwaitingDeliveryPublication(ctx context.Context, projectID string, version int, req domain.DeliveryPublishRequest) (domain.DeliveryPublication, error)
	// ClaimAwaitingDeliveryPublication clears awaits_export of a pending
	// waiting publication and reports whether it did, so it is sent once.
	ClaimAwaitingDeliveryPublication(ctx context.Context, projectID string, publishNo int) (bool, error)
	// EndAwaitingDeliveryPublications gives the waiting publications of
	// version the outcome status (domain.PublishFailed or
	// domain.PublishCancelled) with reason; it returns how many it ended.
	EndAwaitingDeliveryPublications(ctx context.Context, projectID string, version int, status, reason string) (int, error)
	// FinishDeliveryPublication records the outcome of a pending or running
	// publication, and a published outcome of a cancelled one. An unknown one
	// is domain.ErrUnknownDeliveryPublish; one with an outcome (or cancelled,
	// for a failed outcome) domain.ErrDeliveryPublishFinished.
	FinishDeliveryPublication(ctx context.Context, projectID string, publishNo int, result domain.DeliveryPublishResult) error
	// CancelDeliveryPublication marks a pending publication cancelled; a
	// running one is domain.ErrDeliveryPublishInProgress, a finished one
	// domain.ErrDeliveryPublishFinished, an unknown one domain.ErrUnknownDeliveryPublish.
	CancelDeliveryPublication(ctx context.Context, projectID string, publishNo int) error
}

// DeliveryFinalQCPort is step 20 as step 21 reads it: the gate, the locked
// documents (n = 0 is the latest; none is domain.ErrNoVersion) and the
// platform spec of the project settings now. FinalQCDesk implements it.
type DeliveryFinalQCPort interface {
	Gate(ctx context.Context, projectID string) (domain.FinalQCGateResult, error)
	Document(ctx context.Context, projectID string, n int, draft bool) (domain.FinalQC, error)
	PlatformSpec(ctx context.Context, projectID string) (domain.FinalQCPlatformSpec, error)
}

var _ DeliveryFinalQCPort = (*FinalQCDesk)(nil)

// DeliveryOrchestratorPort reads the project's content language and hands
// exports and publications to the orchestrator, which relays them to
// video-assembly and the publisher outside any saga and reports the outcomes
// back (ADR-0068). A read that got no usable answer wraps ErrOrchestratorFailed.
type DeliveryOrchestratorPort interface {
	ContentLanguage(ctx context.Context, projectID string) (string, error)
	RequestDeliveryExport(ctx context.Context, projectID string, exportNo int, plan domain.DeliveryExportPlan) error
	RequestDeliveryPublish(ctx context.Context, projectID string, p domain.DeliveryPublication) error
}

// DeliveryDesk is step 21 "Xuất & bàn giao": it builds the delivery package
// plan and its texts from the locked final-qc and its chain, has
// video-assembly write the package, keeps the Creator's metadata, credits,
// captions and thumbnail, and hands the latest locked version to the
// publisher. A whole export locks its version; a change to a locked version
// opens the next draft. The AI writes the metadata and the thumbnail's image
// prompt on request. Every write, publication and release needs FinalQCGate
// open. See ADR-0060, ADR-0068 and ADR-0076.
type DeliveryDesk struct {
	store     DeliveryStorePort
	finalQC   DeliveryFinalQCPort
	authoring AuthoringInputPort
	orch      DeliveryOrchestratorPort
	limits    domain.DeliveryLimits
	timeout   time.Duration
	now       func() time.Time

	llm       LLMPort
	prompts   PromptLibraryPort
	models    ModelCatalogPort
	ai        DeliveryAIStorePort
	maxTokens int
	running   *runningSet
}

// NewDeliveryDesk wires the desk with the default limits and export timeout.
func NewDeliveryDesk(store DeliveryStorePort, finalQC DeliveryFinalQCPort, authoring AuthoringInputPort, orch DeliveryOrchestratorPort) *DeliveryDesk {
	return &DeliveryDesk{store: store, finalQC: finalQC, authoring: authoring, orch: orch, limits: domain.DefaultDeliveryLimits(),
		timeout: domain.DeliveryExportTimeout, now: time.Now}
}

// WithLimits sets the limits of the checks and of the thumbnail.
func (d *DeliveryDesk) WithLimits(l domain.DeliveryLimits) *DeliveryDesk {
	d.limits = l
	return d
}

// WithExportTimeout sets how long an export may wait for its outcome.
func (d *DeliveryDesk) WithExportTimeout(t time.Duration) *DeliveryDesk {
	d.timeout = t
	return d
}

// --- the screen ------------------------------------------------------------------------------

// Screen statuses.
const (
	DeliveryStatusEmpty  = "empty"
	DeliveryStatusDraft  = "draft"
	DeliveryStatusLocked = "locked"
)

// DeliveryGateView is FinalQCGate as the screen shows it.
type DeliveryGateView struct {
	Open           bool   `json:"open"`
	Reason         string `json:"reason"`
	FinalQCVersion int    `json:"final_qc_version"`
	FinalQCGate    string `json:"final_qc_gate"`
}

// DeliveryVideoView is the final video that passed QC, served by step 19's route.
type DeliveryVideoView struct {
	Path            string  `json:"path"`
	URL             string  `json:"url"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// DeliveryCaptionsView is the subtitles as they will be exported.
type DeliveryCaptionsView struct {
	Language string               `json:"language"`
	Cues     []domain.DeliveryCue `json:"cues"`
}

// DeliveryShotView is one shot of the pinned timeline, to pick a frame from.
type DeliveryShotView struct {
	ShotID           string  `json:"shot_id"`
	RecordInSeconds  float64 `json:"record_in_seconds"`
	RecordOutSeconds float64 `json:"record_out_seconds"`
}

// DeliveryExportView is the newest export of the version shown; one past the
// timeout with no outcome shows failed.
type DeliveryExportView struct {
	ExportNo     int        `json:"export_no"`
	Status       string     `json:"status"`
	Error        string     `json:"error"`
	RequestedAt  time.Time  `json:"requested_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	FilesURLBase string     `json:"files_url_base"`
}

// DeliveryVersionView is one locked version in the history.
type DeliveryVersionView struct {
	Version        int        `json:"version"`
	Note           string     `json:"note"`
	LockedAt       *time.Time `json:"locked_at"`
	FinalQCVersion int        `json:"final_qc_version"`
	PublishedURLs  []string   `json:"published_urls"`
}

// DeliveryState is the whole screen of step 21. FinalQCVersion is the
// final-qc the shown version pins; NewerFinalQC is a newer locked final-qc
// it could move to (0 when none). ExportBlockers say why the draft cannot be
// exported; PackageStale says the ready package was made from older data.
// CanLock is true only when a whole export of the draft was not locked when it
// finished, so the Creator can record it by hand. CanPublish is true when
// "Đăng" may be pressed now, PublishBlocker says why not otherwise;
// NeedsExport is true when pressing it exports the draft first and the
// publication waits for that export to lock its version.
type DeliveryState struct {
	Gate             DeliveryGateView             `json:"gate"`
	CanRun           bool                         `json:"can_run"`
	RunBlocker       string                       `json:"run_blocker"`
	Status           string                       `json:"status"`
	Version          int                          `json:"version"`
	Revision         int                          `json:"revision"`
	FinalQCVersion   int                          `json:"final_qc_version"`
	NewerFinalQC     int                          `json:"newer_final_qc"`
	Video            *DeliveryVideoView           `json:"video"`
	Document         *domain.DeliveryManifest     `json:"document"`
	CaptionsView     *DeliveryCaptionsView        `json:"captions_preview"`
	Shots            []DeliveryShotView           `json:"shots"`
	Export           *DeliveryExportView          `json:"export"`
	ExportBlockers   []domain.DeliveryCheck       `json:"export_blockers"`
	PackageStale     string                       `json:"package_stale"`
	CanExport        bool                         `json:"can_export"`
	CanLock          bool                         `json:"can_lock"`
	CanPublish       bool                         `json:"can_publish"`
	PublishBlocker   string                       `json:"publish_blocker"`
	NeedsExport      bool                         `json:"needs_export"`
	LockedVersion    int                          `json:"locked_version"`
	LockedAt         *time.Time                   `json:"locked_at"`
	Versions         []DeliveryVersionView        `json:"versions"`
	Publications     []domain.DeliveryPublication `json:"publications"`
	ThumbnailPrompt  string                       `json:"thumbnail_prompt"`
	MetadataRunning  bool                         `json:"metadata_running"`
	ThumbnailRunning bool                         `json:"thumbnail_running"`
	Limits           domain.DeliveryLimits        `json:"limits"`

	draft         *DeliveryRecord
	pinned        domain.DeliveryPinned
	eval          *domain.DeliveryEvaluation
	gateOpen      bool
	gateReason    string
	exportRunning bool
}

// deliveryWorld is what is locked now around step 21.
type deliveryWorld struct {
	gate          domain.FinalQCGateResult
	latestQC      *domain.FinalQC
	spec          domain.FinalQCPlatformSpec
	script        *domain.ScriptVersion
	versions      []DeliveryRecord
	draft         *DeliveryRecord
	exports       []domain.DeliveryExport
	publications  []domain.DeliveryPublication
	latestLocked  *DeliveryRecord
	latestQCNum   int
	latestScript  int
	hasDraft      bool
	gateErr       error
	versionsByNum map[int]DeliveryRecord
}

// world reads the gate, the latest locked final-qc and script, the platform
// spec now and the step's own rows.
func (d *DeliveryDesk) world(ctx context.Context, projectID string) (*deliveryWorld, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	w := &deliveryWorld{versionsByNum: map[int]DeliveryRecord{}}
	var err error
	if w.gate, err = d.finalQC.Gate(ctx, projectID); err != nil {
		return nil, err
	}
	if !w.gate.Open {
		w.gateErr = &domain.FinalQCNotPassedError{Reason: w.gate.Reason}
	}
	qc, err := d.finalQC.Document(ctx, projectID, 0, false)
	switch {
	case err == nil:
		w.latestQC, w.latestQCNum = &qc, qc.Version
	case !errors.Is(err, domain.ErrNoVersion):
		return nil, err
	}
	if w.spec, err = d.finalQC.PlatformSpec(ctx, projectID); err != nil {
		return nil, err
	}
	sv, err := d.authoring.LatestScriptVersion(ctx, projectID)
	switch {
	case err == nil:
		w.script, w.latestScript = &sv, sv.Version
	case !errors.Is(err, domain.ErrScriptNotLocked):
		return nil, err
	}
	if w.versions, err = d.store.DeliveryVersions(ctx, projectID); err != nil {
		return nil, err
	}
	for _, v := range w.versions {
		w.versionsByNum[v.Version] = v
	}
	if n := len(w.versions); n > 0 {
		rec, err := d.store.DeliveryVersion(ctx, projectID, w.versions[n-1].Version)
		if err != nil {
			return nil, err
		}
		w.latestLocked = &rec
	}
	draft, err := d.store.DeliveryDraft(ctx, projectID)
	switch {
	case err == nil:
		w.draft, w.hasDraft = &draft, true
	case !errors.Is(err, domain.ErrDeliveryNoDraft):
		return nil, err
	}
	if w.exports, err = d.store.DeliveryExports(ctx, projectID); err != nil {
		return nil, err
	}
	if w.publications, err = d.store.DeliveryPublications(ctx, projectID); err != nil {
		return nil, err
	}
	settled, err := d.settleWaiting(ctx, projectID, w)
	if err != nil {
		return nil, err
	}
	if settled {
		if w.publications, err = d.store.DeliveryPublications(ctx, projectID); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// pinned reads the documents a draft's pins name.
func (d *DeliveryDesk) pinned(ctx context.Context, projectID string, refs domain.DeliverySourceVersions) (domain.DeliveryPinned, error) {
	var p domain.DeliveryPinned
	qc, err := d.finalQC.Document(ctx, projectID, refs.FinalQC, false)
	if err != nil {
		return p, fmt.Errorf("đọc final-qc v%d: %w", refs.FinalQC, err)
	}
	sound, err := d.store.SoundVersion(ctx, projectID, refs.SoundMix)
	if err != nil {
		return p, fmt.Errorf("đọc sound-mix v%d: %w", refs.SoundMix, err)
	}
	edit, err := d.store.EditVersion(ctx, projectID, refs.EditManifest)
	if err != nil {
		return p, fmt.Errorf("đọc edit-manifest v%d: %w", refs.EditManifest, err)
	}
	asset, err := d.store.ProductionVersion(ctx, projectID, refs.AssetProduction)
	if err != nil {
		return p, fmt.Errorf("đọc asset-production v%d: %w", refs.AssetProduction, err)
	}
	return domain.DeliveryPinned{FinalQC: qc, SoundMix: sound.Doc, Manifest: edit.Doc, AssetProduction: asset.Doc}, nil
}

// pinnedScript is the pinned locked script when it is the latest one and can
// be read; nil otherwise, which keeps the draft from being exported since its
// subtitles would have no text.
func pinnedScript(w *deliveryWorld, version int) *domain.ConceptInput {
	if w.script == nil || w.script.Version != version {
		return nil
	}
	in, err := domain.NewConceptInput(*w.script, nil)
	if err != nil {
		return nil
	}
	return &in
}

// exportsOf are the exports of manifest version n, newest first.
func exportsOf(all []domain.DeliveryExport, version int) []domain.DeliveryExport {
	out := []domain.DeliveryExport{}
	for _, e := range all {
		if e.Version == version {
			out = append(out, e)
		}
	}
	return out
}

// State returns the screen.
func (d *DeliveryDesk) State(ctx context.Context, projectID string) (*DeliveryState, error) {
	w, err := d.world(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return d.screen(ctx, projectID, w)
}

func (d *DeliveryDesk) screen(ctx context.Context, projectID string, w *deliveryWorld) (*DeliveryState, error) {
	st := &DeliveryState{Shots: []DeliveryShotView{}, ExportBlockers: []domain.DeliveryCheck{}, Versions: []DeliveryVersionView{},
		Publications: w.publications, Status: DeliveryStatusEmpty, Limits: d.limits, gateOpen: w.gate.Open, gateReason: w.gate.Reason}
	if st.Publications == nil {
		st.Publications = []domain.DeliveryPublication{}
	}
	st.Gate = DeliveryGateView{Open: w.gate.Open, Reason: w.gate.Reason}
	if w.latestQC != nil {
		st.Gate.FinalQCVersion, st.Gate.FinalQCGate = w.latestQC.Version, w.latestQC.Decision.Gate
	}
	st.CanRun = w.gate.Open
	if !w.gate.Open {
		st.RunBlocker = domain.DeliveryGateText(w.gate.Reason)
	}
	if err := d.withAI(ctx, projectID, st); err != nil {
		return nil, err
	}
	for _, v := range w.versions {
		urls := []string{}
		for _, p := range w.publications {
			if p.ManifestVersion == v.Version && p.Status == domain.PublishPublished {
				urls = append(urls, p.YoutubeVideoURL)
			}
		}
		st.Versions = append(st.Versions, DeliveryVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt,
			FinalQCVersion: v.InputRefs.FinalQC, PublishedURLs: urls})
	}
	if w.latestLocked != nil {
		st.LockedVersion, st.LockedAt = w.latestLocked.Version, w.latestLocked.LockedAt
	}
	if blocker := d.publishBlocker(w); blocker != nil {
		st.PublishBlocker = blocker.Error()
	} else {
		st.CanPublish = true
	}

	if !w.hasDraft {
		if w.latestLocked == nil {
			return st, nil
		}
		locked := w.latestLocked
		doc := locked.Doc
		st.Status, st.Version, st.Document = DeliveryStatusLocked, doc.Version, &doc
		st.FinalQCVersion, st.NewerFinalQC = locked.InputRefs.FinalQC, newerFinalQC(w, locked.InputRefs.FinalQC)
		st.Video = &DeliveryVideoView{Path: doc.FinalMaster.Source.Path, URL: editFileURL(projectID, doc.FinalMaster.Source.Path),
			DurationSeconds: doc.FinalMaster.DurationSeconds}
		st.Export = d.exportView(projectID, exportsOf(w.exports, doc.Version))
		// The subtitles and shots of the delivered version, so a change of them starts from what
		// went out (it opens the next draft).
		pinned, err := d.pinned(ctx, projectID, locked.InputRefs)
		if err != nil {
			return nil, err
		}
		ev := domain.EvaluateDelivery(domain.DeliveryCheckInput{ProjectID: projectID, Version: doc.Version, Refs: locked.InputRefs, Gate: w.gate,
			Pinned: pinned, Script: pinnedScript(w, locked.InputRefs.Script), Draft: domain.DeliveryDraftOf(doc), Limits: d.limits, Now: d.now(),
			Timeout: d.timeout})
		d.fillMedia(st, locked.InputRefs, pinned, ev)
		return st, nil
	}

	rec := *w.draft
	rec.Draft.Normalize()
	pinned, err := d.pinned(ctx, projectID, rec.InputRefs)
	if err != nil {
		return nil, err
	}
	exports := exportsOf(w.exports, rec.Version)
	ev := domain.EvaluateDelivery(domain.DeliveryCheckInput{ProjectID: projectID, Version: rec.Version, Refs: rec.InputRefs, Gate: w.gate,
		Pinned: pinned, Script: pinnedScript(w, rec.InputRefs.Script), Draft: rec.Draft, Exports: exports, Limits: d.limits, Now: d.now(),
		Timeout: d.timeout})
	doc := ev.Doc
	st.Status, st.Version, st.Revision, st.Document = DeliveryStatusDraft, rec.Version, rec.Revision, &doc
	st.FinalQCVersion, st.NewerFinalQC = rec.InputRefs.FinalQC, newerFinalQC(w, rec.InputRefs.FinalQC)
	st.draft, st.pinned, st.eval, st.exportRunning = &rec, pinned, &ev, ev.ExportRunning
	st.Video = &DeliveryVideoView{Path: pinned.FinalQC.VideoPath, URL: editFileURL(projectID, pinned.FinalQC.VideoPath), DurationSeconds: pinned.DurationSeconds()}
	d.fillMedia(st, rec.InputRefs, pinned, ev)
	st.Export = d.exportView(projectID, exports)
	st.ExportBlockers, st.PackageStale = ev.Blockers, ev.StaleText
	st.CanExport = w.gate.Open && len(ev.Blockers) == 0 && !ev.ExportRunning
	st.CanLock = w.gate.Open && ev.Current != nil && !ev.ExportRunning
	// With a draft open, "Đăng" exports it first (Publish); it can when the export could start now.
	st.CanPublish, st.PublishBlocker = false, ""
	switch {
	case w.gateErr != nil:
		st.PublishBlocker = w.gateErr.Error()
	case publicationUnfinished(w.publications):
		st.PublishBlocker = domain.ErrDeliveryPublishRunning.Error()
	case ev.ExportRunning:
		st.PublishBlocker = domain.ErrDeliveryExportRunning.Error()
	case len(ev.Blockers) > 0:
		st.PublishBlocker = (&domain.DeliveryChecksError{Checks: ev.Blockers}).Error()
	default:
		st.CanPublish, st.NeedsExport = true, true
	}
	return st, nil
}

// fillMedia puts the subtitle cues and the shots of the pinned edit on the screen.
func (d *DeliveryDesk) fillMedia(st *DeliveryState, refs domain.DeliverySourceVersions, pinned domain.DeliveryPinned, ev domain.DeliveryEvaluation) {
	lang, _ := domain.DeliveryCaptionLanguage(refs.ContentLanguage)
	st.CaptionsView = &DeliveryCaptionsView{Language: lang, Cues: ev.Cues}
	for _, c := range pinned.Manifest.Timeline.Clips {
		st.Shots = append(st.Shots, DeliveryShotView{ShotID: c.ShotID, RecordInSeconds: c.RecordInSeconds, RecordOutSeconds: c.RecordOutSeconds})
	}
}

// newerFinalQC is the latest locked final-qc when it is newer than pinned, 0 otherwise.
func newerFinalQC(w *deliveryWorld, pinned int) int {
	if w.latestQCNum > pinned {
		return w.latestQCNum
	}
	return 0
}

func (d *DeliveryDesk) exportView(projectID string, exports []domain.DeliveryExport) *DeliveryExportView {
	if len(exports) == 0 {
		return nil
	}
	e := exports[0]
	v := &DeliveryExportView{ExportNo: e.ExportNo, Status: e.Status, Error: e.Error, RequestedAt: e.RequestedAt, FinishedAt: e.FinishedAt,
		FilesURLBase: fmt.Sprintf("/v1/projects/%s/%s/", url.PathEscape(projectID), domain.DeliveryExportDir(e.Version, e.ExportNo))}
	if e.TimedOut(d.now(), d.timeout) {
		v.Status, v.Error = domain.BuildFailed, domain.DeliveryExportTimeoutMessage(d.timeout)
	}
	return v
}

// --- writes ----------------------------------------------------------------------------------

// draftScreen returns the screen when FinalQCGate is open and it shows a
// draft, domain.ErrDeliveryNoDraft when there is none.
func (d *DeliveryDesk) draftScreen(ctx context.Context, projectID string) (*DeliveryState, error) {
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.gateOpen {
		return nil, &domain.FinalQCNotPassedError{Reason: st.gateReason}
	}
	if st.draft == nil {
		return nil, domain.ErrDeliveryNoDraft
	}
	return st, nil
}

// editable returns the draft screen for a change. With no draft and a locked
// version it first opens the next draft from that version (openNextDraft);
// the revision is then not compared, since the change was made on the locked
// version the Creator saw. A nil revision is never compared. A change is
// refused while an export runs, so a finished export always matches the draft.
func (d *DeliveryDesk) editable(ctx context.Context, projectID string, revision *int) (*DeliveryState, error) {
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.gateOpen {
		return nil, &domain.FinalQCNotPassedError{Reason: st.gateReason}
	}
	if st.draft == nil {
		if st.LockedVersion == 0 {
			return nil, domain.ErrDeliveryNoDraft
		}
		if err := d.openNextDraft(ctx, projectID); err != nil {
			return nil, err
		}
		return d.draftScreen(ctx, projectID)
	}
	if st.exportRunning {
		return nil, domain.ErrDeliveryExportRunning
	}
	if revision != nil && st.draft.Revision != *revision {
		return nil, domain.ErrDeliveryDraftChanged
	}
	return st, nil
}

// openNextDraft opens draft version+1 from the latest locked version: its
// pins, metadata, credits, caption edits, thumbnail and platform choice. The
// locked version, its package and its publications are kept. It is
// domain.ErrDeliveryPublishRunning while a publication has no outcome; a
// draft opened meanwhile by another request is used as it is.
func (d *DeliveryDesk) openNextDraft(ctx context.Context, projectID string) error {
	w, err := d.world(ctx, projectID)
	if err != nil {
		return err
	}
	if w.hasDraft {
		return nil
	}
	if w.latestLocked == nil {
		return domain.ErrDeliveryNoDraft
	}
	for _, p := range w.publications {
		if p.Unfinished() {
			return domain.ErrDeliveryPublishRunning
		}
	}
	locked := w.latestLocked
	rec := DeliveryRecord{ProjectID: projectID, Version: locked.Version + 1, Status: domain.DeliveryRowDraft, InputRefs: locked.InputRefs,
		Draft: domain.DeliveryDraftOf(locked.Doc)}
	if err := d.store.InsertDeliveryDraft(ctx, rec); err != nil && !errors.Is(err, domain.ErrDeliveryDraftExists) {
		return err
	}
	return nil
}

// save writes the draft rec and returns the screen.
func (d *DeliveryDesk) save(ctx context.Context, projectID string, rec DeliveryRecord) (*DeliveryState, error) {
	if err := d.store.SaveDeliveryDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// change applies a write on a copy of the draft at revision (nil: whatever
// revision it is at) and saves it.
func (d *DeliveryDesk) change(ctx context.Context, projectID string, revision *int,
	write func(st *DeliveryState, draft *domain.DeliveryDraft) error) (*DeliveryState, error) {
	st, err := d.editable(ctx, projectID, revision)
	if err != nil {
		return nil, err
	}
	rec := *st.draft
	draft := rec.Draft.Copy()
	if err := write(st, &draft); err != nil {
		return nil, err
	}
	rec.Draft = draft
	return d.save(ctx, projectID, rec)
}

// Refresh pins the latest locked final-qc, its chain, the platform spec it
// checked and the project's content language. With no version yet it
// creates draft v1 (domain.NewDeliveryDraft); with only a locked version it
// opens the next draft from it first; the draft then moves to the new pin
// (domain.RefreshDeliveryDraft). It needs FinalQCGate open and is
// domain.ErrDeliveryExportRunning while an export runs.
func (d *DeliveryDesk) Refresh(ctx context.Context, projectID string) (*DeliveryState, error) {
	w, err := d.world(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if w.gateErr != nil {
		return nil, w.gateErr
	}
	if w.latestQC == nil {
		return nil, &domain.FinalQCNotPassedError{Reason: domain.FQClosedNotLocked}
	}
	if !w.hasDraft && w.latestLocked != nil {
		if err := d.openNextDraft(ctx, projectID); err != nil {
			return nil, err
		}
		if w, err = d.world(ctx, projectID); err != nil {
			return nil, err
		}
	}
	lang, err := d.orch.ContentLanguage(ctx, projectID)
	if err != nil {
		return nil, err
	}
	animation, err := d.store.AnimationVersion(ctx, projectID, w.latestQC.SourceVersions.AnimationProduction)
	if err != nil {
		return nil, fmt.Errorf("đọc animation-production v%d: %w", w.latestQC.SourceVersions.AnimationProduction, err)
	}
	refs := domain.DeliveryRefsOf(w.latestQC.Version, *w.latestQC, animation.Doc.SourceVersions.AssetProduction, lang)
	pinned, err := d.pinned(ctx, projectID, refs)
	if err != nil {
		return nil, err
	}
	if !w.hasDraft {
		rec := DeliveryRecord{ProjectID: projectID, Version: 1, Status: domain.DeliveryRowDraft, InputRefs: refs,
			Draft: domain.NewDeliveryDraft(pinnedScript(w, refs.Script), lang, pinned)}
		if err := d.store.InsertDeliveryDraft(ctx, rec); err != nil {
			return nil, err
		}
		return d.State(ctx, projectID)
	}
	for _, e := range exportsOf(w.exports, w.draft.Version) {
		if e.Running(d.now(), d.timeout) {
			return nil, domain.ErrDeliveryExportRunning
		}
	}
	rec := *w.draft
	videoChanged := pinned.FinalQC.VideoPath != "" && rec.InputRefs.FinalQC != refs.FinalQC
	if videoChanged {
		old, err := d.finalQC.Document(ctx, projectID, rec.InputRefs.FinalQC, false)
		if err != nil {
			return nil, fmt.Errorf("đọc final-qc v%d: %w", rec.InputRefs.FinalQC, err)
		}
		videoChanged = old.VideoPath != pinned.FinalQC.VideoPath
	}
	rec.Draft = domain.RefreshDeliveryDraft(rec.Draft, videoChanged, lang, pinned)
	rec.InputRefs = refs
	return d.save(ctx, projectID, rec)
}

// SetMetadata writes the Creator's metadata change.
func (d *DeliveryDesk) SetMetadata(ctx context.Context, projectID string, p domain.DeliveryMetadataPatch, revision int) (*DeliveryState, error) {
	return d.change(ctx, projectID, &revision, func(_ *DeliveryState, draft *domain.DeliveryDraft) error {
		return domain.ApplyDeliveryMetadata(draft, p, d.limits)
	})
}

// SetCredits replaces the Creator's extra credit lines.
func (d *DeliveryDesk) SetCredits(ctx context.Context, projectID string, lines []string, revision int) (*DeliveryState, error) {
	return d.change(ctx, projectID, &revision, func(_ *DeliveryState, draft *domain.DeliveryDraft) error {
		return domain.SetDeliveryCreditLines(draft, lines, d.limits)
	})
}

// SetCaption writes the Creator's text of a narration line; nil drops the edit.
func (d *DeliveryDesk) SetCaption(ctx context.Context, projectID, lineID string, text *string, revision int) (*DeliveryState, error) {
	return d.change(ctx, projectID, &revision, func(st *DeliveryState, draft *domain.DeliveryDraft) error {
		return domain.SetDeliveryCaption(draft, st.pinned.Manifest, lineID, text)
	})
}

// SetThumbnail writes the Creator's thumbnail choice.
func (d *DeliveryDesk) SetThumbnail(ctx context.Context, projectID string, in domain.DeliveryThumbnailInput, revision int) (*DeliveryState, error) {
	return d.change(ctx, projectID, &revision, func(st *DeliveryState, draft *domain.DeliveryDraft) error {
		return domain.SetDeliveryThumbnail(draft, projectID, in, st.pinned, d.now().UTC())
	})
}

// SetOutputs writes the platform choice and the zip switch.
func (d *DeliveryDesk) SetOutputs(ctx context.Context, projectID string, outputs map[string]bool, zip *bool, revision int) (*DeliveryState, error) {
	return d.change(ctx, projectID, &revision, func(_ *DeliveryState, draft *domain.DeliveryDraft) error {
		return domain.SetDeliveryOutputs(draft, outputs, zip)
	})
}

// Export records a pending export of the draft and hands it to the
// orchestrator; the export locks the draft when it comes back whole
// (ExportResult). It is a *domain.DeliveryChecksError while something would
// break the package or the upload, domain.ErrDeliveryExportRunning while one
// runs, and domain.ErrDeliveryExportRequestFailed (with the export recorded
// failed) when the orchestrator does not take it.
func (d *DeliveryDesk) Export(ctx context.Context, projectID string) (*DeliveryState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.exportRunning {
		return nil, domain.ErrDeliveryExportRunning
	}
	if len(st.eval.Blockers) > 0 {
		return nil, &domain.DeliveryChecksError{Checks: st.eval.Blockers}
	}
	e, err := d.store.InsertDeliveryExport(ctx, projectID, st.draft.Version, d.now().Add(-d.timeout), st.eval.Plan, st.eval.Parts)
	if err != nil {
		return nil, err
	}
	if err := d.orch.RequestDeliveryExport(ctx, projectID, e.ExportNo, e.Plan); err != nil {
		reason := "Không gửi được lệnh xuất: " + err.Error()
		if ferr := d.store.FinishDeliveryExport(ctx, projectID, e.ExportNo, domain.DeliveryExportResult{Status: domain.BuildFailed, Error: reason}); ferr != nil {
			return nil, fmt.Errorf("%w: %v (và không ghi được lỗi vào lượt xuất: %v)", domain.ErrDeliveryExportRequestFailed, err, ferr)
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrDeliveryExportRequestFailed, err)
	}
	return d.State(ctx, projectID)
}

// CancelExport drops a pending or running export; its outcome is refused
// when it arrives. video-assembly is not stopped. The publications waiting
// for an export of that version are cancelled with it.
func (d *DeliveryDesk) CancelExport(ctx context.Context, projectID string, exportNo int) (*DeliveryState, error) {
	if err := d.gateOpen(ctx, projectID); err != nil {
		return nil, err
	}
	exports, err := d.store.DeliveryExports(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := d.store.CancelDeliveryExport(ctx, projectID, exportNo); err != nil {
		return nil, err
	}
	if version := exportVersion(exports, exportNo); version > 0 {
		if _, err := d.store.EndAwaitingDeliveryPublications(ctx, projectID, version, domain.PublishCancelled, deliveryWaitCancelledText); err != nil {
			return nil, err
		}
	}
	return d.State(ctx, projectID)
}

// exportVersion is the manifest version of export exportNo, 0 when unknown.
func exportVersion(exports []domain.DeliveryExport, exportNo int) int {
	for _, e := range exports {
		if e.ExportNo == exportNo {
			return e.Version
		}
	}
	return 0
}

// ExportResult records the outcome video-assembly reported for an export. A
// ready result that is not a whole package (domain.DeliveryExportProblems) is
// recorded as failed with the reasons. A whole one locks the draft it was
// made from, which hands the publications waiting for it to the publisher
// (Lock); when that lock fails the export stays recorded, the waiting
// publications fail, the error is returned and the screen offers to record
// it by hand (CanLock, Lock). A failed export fails the publications waiting
// for it.
func (d *DeliveryDesk) ExportResult(ctx context.Context, projectID string, exportNo int, result domain.DeliveryExportResult) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	res, err := result.Normalize(projectID)
	if err != nil {
		return err
	}
	exports, err := d.store.DeliveryExports(ctx, projectID)
	if err != nil {
		return err
	}
	if res.Status == domain.BuildReady {
		for _, e := range exports {
			if e.ExportNo != exportNo {
				continue
			}
			if problems := domain.DeliveryExportProblems(projectID, e, res, e.Plan.Master.From); len(problems) > 0 {
				res = domain.DeliveryExportResult{Status: domain.BuildFailed, Error: "Gói không trọn vẹn: " + strings.Join(problems, "; ")}
			}
		}
	}
	if err := d.store.FinishDeliveryExport(ctx, projectID, exportNo, res); err != nil {
		return err
	}
	version := exportVersion(exports, exportNo)
	if res.Status != domain.BuildReady {
		if version > 0 {
			if _, err := d.store.EndAwaitingDeliveryPublications(ctx, projectID, version, domain.PublishFailed, deliveryWaitFailedText(res.Error)); err != nil {
				return err
			}
		}
		return nil
	}
	if _, err := d.Lock(ctx, projectID, ""); err != nil {
		lockErr := fmt.Errorf("lượt xuất #%d xong nhưng chưa ghi được bản bàn giao: %w", exportNo, err)
		if version > 0 {
			if _, ferr := d.store.EndAwaitingDeliveryPublications(ctx, projectID, version, domain.PublishFailed,
				deliveryWaitFailedText(lockErr.Error())); ferr != nil {
				return fmt.Errorf("%w (và không ghi được lỗi vào lượt đăng chờ gói: %v)", lockErr, ferr)
			}
		}
		return lockErr
	}
	return nil
}

// Lock writes the locked document built from the draft and its current
// export: the export ExportResult just recorded, or one whose lock failed
// then. It is domain.ErrDeliveryExportRunning while an export runs and
// domain.ErrDeliveryNothingExported when the draft has no whole export of its
// current data. The publications waiting for that version are then handed to
// the publisher (sendWaiting).
func (d *DeliveryDesk) Lock(ctx context.Context, projectID, note string) (*DeliveryState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.exportRunning {
		return nil, domain.ErrDeliveryExportRunning
	}
	if !st.CanLock {
		return nil, domain.ErrDeliveryNothingExported
	}
	at := d.now().UTC()
	rec := *st.draft
	rec.Note, rec.LockedAt = clipNote(note), &at
	doc := domain.LockDelivery(*st.Document, at)
	if err := d.store.LockDeliveryDraft(ctx, rec, doc); err != nil {
		return nil, err
	}
	pubs, err := d.store.DeliveryPublications(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, p := range pubs {
		if p.Waiting() && p.ManifestVersion == rec.Version {
			if err := d.sendWaiting(ctx, projectID, p); err != nil {
				return nil, err
			}
		}
	}
	return d.State(ctx, projectID)
}

// gateOpen is nil when FinalQCGate is open, a *domain.FinalQCNotPassedError otherwise.
func (d *DeliveryDesk) gateOpen(ctx context.Context, projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	g, err := d.finalQC.Gate(ctx, projectID)
	if err != nil {
		return err
	}
	if !g.Open {
		return &domain.FinalQCNotPassedError{Reason: g.Reason}
	}
	return nil
}

// --- publication -----------------------------------------------------------------------------

// publishBlocker is why the latest locked version cannot be published now,
// nil when it can.
func (d *DeliveryDesk) publishBlocker(w *deliveryWorld) error {
	if _, err := d.releasable(w, 0); err != nil {
		return err
	}
	for _, p := range w.publications {
		if p.Unfinished() {
			return domain.ErrDeliveryPublishRunning
		}
	}
	return nil
}

// releasable returns locked version n (0 is the latest) when it may be
// released now: FinalQCGate open (*domain.FinalQCNotPassedError), a package
// exported (domain.ErrDeliveryNotLocked), no change made after it
// (domain.ErrDeliveryUnexported), and n the latest locked version
// (domain.ErrDeliveryNotLocked).
func (d *DeliveryDesk) releasable(w *deliveryWorld, n int) (*DeliveryRecord, error) {
	if w.gateErr != nil {
		return nil, w.gateErr
	}
	if w.latestLocked == nil || (n > 0 && n != w.latestLocked.Version) {
		return nil, domain.ErrDeliveryNotLocked
	}
	if w.hasDraft {
		return nil, domain.ErrDeliveryUnexported
	}
	return w.latestLocked, nil
}

// selectedOutput reports whether the locked document selected output id.
func selectedOutput(doc domain.DeliveryManifest, id string) bool {
	for _, o := range doc.PlatformOutputs {
		if o.OutputID == id && o.Selected {
			return true
		}
	}
	return false
}

// publicationUnfinished reports whether a publication has no outcome yet.
func publicationUnfinished(pubs []domain.DeliveryPublication) bool {
	for _, p := range pubs {
		if p.Unfinished() {
			return true
		}
	}
	return false
}

// publishRules refuses a publication while another has no outcome
// (domain.ErrDeliveryPublishRunning) and a second publication after one
// published that the Creator did not confirm (domain.ErrDeliveryRepublishNotConfirmed).
func publishRules(w *deliveryWorld, req domain.DeliveryPublishRequest) error {
	if publicationUnfinished(w.publications) {
		return domain.ErrDeliveryPublishRunning
	}
	if domain.DeliveryPublishedBefore(w.publications) && !req.ConfirmRepublish {
		return domain.ErrDeliveryRepublishNotConfirmed
	}
	return nil
}

// Publish publishes the video. With the latest locked version releasable it
// records a pending publication of it and hands it to the orchestrator. With
// a draft open instead (nothing exported yet, or a change after the delivery
// version) it exports the draft first (publishAfterExport). A bad request or
// an output the locked version did not select is domain.ErrInvalidEdit; the
// other release rules are those of releasable and publishRules; it is
// domain.ErrDeliveryPublishRequestFailed (with the publication recorded
// failed) when the orchestrator does not take it.
func (d *DeliveryDesk) Publish(ctx context.Context, projectID string, req domain.DeliveryPublishRequest) (*DeliveryState, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	w, err := d.world(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rec, err := d.releasable(w, 0)
	if err != nil {
		if w.hasDraft && (errors.Is(err, domain.ErrDeliveryUnexported) || errors.Is(err, domain.ErrDeliveryNotLocked)) {
			return d.publishAfterExport(ctx, projectID, w, req)
		}
		return nil, err
	}
	if !selectedOutput(rec.Doc, req.OutputID) {
		return nil, fmt.Errorf("%w: bản chốt v%d không chọn nền tảng %s", domain.ErrInvalidEdit, rec.Version, req.OutputID)
	}
	if err := publishRules(w, req); err != nil {
		return nil, err
	}
	p, err := d.store.InsertDeliveryPublication(ctx, projectID, rec.Version, req)
	if err != nil {
		return nil, err
	}
	if err := d.orch.RequestDeliveryPublish(ctx, projectID, p); err != nil {
		reason := "Không gửi được lệnh đăng: " + err.Error()
		if ferr := d.store.FinishDeliveryPublication(ctx, projectID, p.PublishNo, domain.DeliveryPublishResult{Status: domain.PublishFailed, Error: reason}); ferr != nil {
			return nil, fmt.Errorf("%w: %v (và không ghi được lỗi vào lượt đăng: %v)", domain.ErrDeliveryPublishRequestFailed, err, ferr)
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrDeliveryPublishRequestFailed, err)
	}
	return d.State(ctx, projectID)
}

// publishAfterExport publishes draft w.draft through its export: the draft
// is made to select req.OutputID (its other choices and the zip kept), an
// export of it is requested unless one already runs, and a pending
// publication of the draft version that waits for it is recorded. The
// orchestrator gets the publication only when that export locks the version
// (Lock); a failed, cancelled or timed-out export ends it (ExportResult,
// CancelExport, settleWaiting). It is a *domain.DeliveryChecksError while
// something would break the package, and carries Export's errors otherwise;
// a refused export records no publication.
func (d *DeliveryDesk) publishAfterExport(ctx context.Context, projectID string, w *deliveryWorld,
	req domain.DeliveryPublishRequest) (*DeliveryState, error) {
	if err := publishRules(w, req); err != nil {
		return nil, err
	}
	draft := w.draft.Draft.Copy()
	draft.Normalize()
	if !draft.PlatformOutputs[req.OutputID] {
		if _, err := d.change(ctx, projectID, nil, func(_ *DeliveryState, dr *domain.DeliveryDraft) error {
			return domain.SetDeliveryOutputs(dr, map[string]bool{req.OutputID: true}, nil)
		}); err != nil {
			return nil, err
		}
	}
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.exportRunning {
		if len(st.eval.Blockers) > 0 {
			return nil, &domain.DeliveryChecksError{Checks: st.eval.Blockers}
		}
		if _, err := d.Export(ctx, projectID); err != nil {
			return nil, err
		}
	}
	if _, err := d.store.InsertAwaitingDeliveryPublication(ctx, projectID, st.draft.Version, req); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Reasons a publication waiting for its export ends with.
const (
	deliveryWaitTimedOutText  = "Xuất gói không xong trong thời hạn"
	deliveryWaitCancelledText = "Đã huỷ lượt xuất gói nên không đăng"
)

// deliveryWaitFailedText is the reason of a publication whose export failed.
func deliveryWaitFailedText(reason string) string {
	if strings.TrimSpace(reason) == "" {
		reason = "không rõ lý do"
	}
	return "Xuất gói lỗi: " + reason
}

// sendWaiting hands waiting publication p to the orchestrator once its
// version is locked. Only the caller that clears its wait sends it, so it is
// sent once; when the orchestrator does not take it, it is recorded failed.
// Only a store error is returned.
func (d *DeliveryDesk) sendWaiting(ctx context.Context, projectID string, p domain.DeliveryPublication) error {
	claimed, err := d.store.ClaimAwaitingDeliveryPublication(ctx, projectID, p.PublishNo)
	if err != nil || !claimed {
		return err
	}
	p.AwaitsExport = false
	if err := d.orch.RequestDeliveryPublish(ctx, projectID, p); err != nil {
		reason := "Không gửi được lệnh đăng: " + err.Error()
		if ferr := d.store.FinishDeliveryPublication(ctx, projectID, p.PublishNo, domain.DeliveryPublishResult{Status: domain.PublishFailed, Error: reason}); ferr != nil {
			return fmt.Errorf("%w: %v (và không ghi được lỗi vào lượt đăng #%d: %v)", domain.ErrDeliveryPublishRequestFailed, err, p.PublishNo, ferr)
		}
	}
	return nil
}

// settleWaiting moves on the publications waiting for an export, so none
// stays pending for ever: one whose version is now the delivery version is
// sent (sendWaiting); one whose export failed, was cancelled, or did not
// lock its version within the export timeout ends with the reason
// (waitOutcome). It reports whether it changed any.
func (d *DeliveryDesk) settleWaiting(ctx context.Context, projectID string, w *deliveryWorld) (bool, error) {
	changed := false
	for _, p := range w.publications {
		if !p.Waiting() {
			continue
		}
		if w.latestLocked != nil && !w.hasDraft && w.latestLocked.Version == p.ManifestVersion {
			if err := d.sendWaiting(ctx, projectID, p); err != nil {
				return changed, err
			}
			changed = true
			continue
		}
		status, reason := d.waitOutcome(w, p.ManifestVersion)
		if status == "" {
			continue
		}
		if _, err := d.store.EndAwaitingDeliveryPublications(ctx, projectID, p.ManifestVersion, status, reason); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// waitOutcome is how a publication waiting for an export of version ends
// now, judged by the newest export of that version; "" while it may still
// lock the version.
func (d *DeliveryDesk) waitOutcome(w *deliveryWorld, version int) (status, reason string) {
	if _, locked := w.versionsByNum[version]; locked {
		return domain.PublishFailed, deliveryWaitFailedText(domain.ErrDeliveryNotLocked.Error())
	}
	exports := exportsOf(w.exports, version)
	if len(exports) == 0 {
		return domain.PublishFailed, deliveryWaitFailedText(fmt.Sprintf("bản v%d không có lượt xuất nào", version))
	}
	e, now := exports[0], d.now()
	switch {
	case e.Running(now, d.timeout):
		return "", ""
	case e.Status == domain.BuildCancelled:
		return domain.PublishCancelled, deliveryWaitCancelledText
	case e.Status == domain.BuildFailed:
		return domain.PublishFailed, deliveryWaitFailedText(e.Error)
	case now.Sub(e.RequestedAt) > d.timeout:
		return domain.PublishFailed, deliveryWaitTimedOutText
	}
	return "", ""
}

// CancelPublish drops a publication that has not reached the publisher, a
// publication waiting for its export included; that export keeps running
// and still locks its version.
func (d *DeliveryDesk) CancelPublish(ctx context.Context, projectID string, publishNo int) (*DeliveryState, error) {
	if err := d.gateOpen(ctx, projectID); err != nil {
		return nil, err
	}
	if err := d.store.CancelDeliveryPublication(ctx, projectID, publishNo); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// PublishResult records the outcome the publisher reported for a publication.
func (d *DeliveryDesk) PublishResult(ctx context.Context, projectID string, publishNo int, result domain.DeliveryPublishResult) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrNoProjectID
	}
	if err := result.Validate(); err != nil {
		return err
	}
	return d.store.FinishDeliveryPublication(ctx, projectID, publishNo, result)
}

// Release is what the publisher uploads for locked version n and output id,
// checked again at the time of the call (releasable). An output the version
// did not select is domain.ErrUnknownDeliveryOutput.
func (d *DeliveryDesk) Release(ctx context.Context, projectID string, n int, outputID string) (domain.DeliveryRelease, error) {
	w, err := d.world(ctx, projectID)
	if err != nil {
		return domain.DeliveryRelease{}, err
	}
	rec, err := d.releasable(w, n)
	if err != nil {
		return domain.DeliveryRelease{}, err
	}
	doc := rec.Doc
	if !selectedOutput(doc, outputID) || len(doc.Captions) == 0 {
		return domain.DeliveryRelease{}, domain.ErrUnknownDeliveryOutput
	}
	abs := func(p string) string { return domain.SharedPath(projectID, p) }
	c := doc.Captions[0]
	return domain.DeliveryRelease{ManifestVersion: doc.Version, OutputID: outputID,
		VideoPath: abs(doc.FinalMaster.Path), VideoSHA256: doc.FinalMaster.SHA256,
		ThumbnailPath: abs(doc.Publishing.Thumbnail.Path), ThumbnailSHA256: doc.Publishing.Thumbnail.SHA256,
		CaptionPath: abs(c.Path), CaptionSHA256: c.SHA256, CaptionLanguage: rec.InputRefs.ContentLanguage,
		Title: strings.TrimSpace(doc.Metadata.Title), Description: domain.DeliveryDescriptionFinal(doc.Metadata, doc.Credits),
		Tags: append([]string{}, doc.Metadata.Tags...)}, nil
}

// --- reads -----------------------------------------------------------------------------------

// DeliveryVersionDetail is one locked version with its document and publications.
type DeliveryVersionDetail struct {
	Version      int                           `json:"version"`
	Status       string                        `json:"status"`
	Note         string                        `json:"note"`
	LockedAt     *time.Time                    `json:"locked_at"`
	InputRefs    domain.DeliverySourceVersions `json:"input_refs"`
	Document     domain.DeliveryManifest       `json:"document"`
	Publications []domain.DeliveryPublication  `json:"publications"`
}

// publicationsOf are the publications of manifest version n, newest first.
func publicationsOf(all []domain.DeliveryPublication, version int) []domain.DeliveryPublication {
	out := []domain.DeliveryPublication{}
	for _, p := range all {
		if p.ManifestVersion == version {
			out = append(out, p)
		}
	}
	return out
}

// Version returns a locked version with its publications, or domain.ErrNoVersion.
func (d *DeliveryDesk) Version(ctx context.Context, projectID string, version int) (DeliveryVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return DeliveryVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.DeliveryVersion(ctx, projectID, version)
	if err != nil {
		return DeliveryVersionDetail{}, err
	}
	pubs, err := d.store.DeliveryPublications(ctx, projectID)
	if err != nil {
		return DeliveryVersionDetail{}, err
	}
	return DeliveryVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt, InputRefs: rec.InputRefs,
		Document: rec.Doc, Publications: publicationsOf(pubs, rec.Version)}, nil
}

// Document returns delivery-manifest.json and the publications of its
// version: the draft as it would be locked when draft is set, locked version
// n when n > 0, the latest locked version otherwise. Nothing there is
// domain.ErrNoVersion.
func (d *DeliveryDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.DeliveryManifest, []domain.DeliveryPublication, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.DeliveryManifest{}, nil, ErrNoProjectID
	}
	if draft {
		st, err := d.State(ctx, projectID)
		if err != nil {
			return domain.DeliveryManifest{}, nil, err
		}
		if st.draft == nil {
			return domain.DeliveryManifest{}, nil, domain.ErrNoVersion
		}
		return *st.Document, []domain.DeliveryPublication{}, nil
	}
	if n <= 0 {
		versions, err := d.store.DeliveryVersions(ctx, projectID)
		if err != nil {
			return domain.DeliveryManifest{}, nil, err
		}
		if len(versions) == 0 {
			return domain.DeliveryManifest{}, nil, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.DeliveryVersion(ctx, projectID, n)
	if err != nil {
		return domain.DeliveryManifest{}, nil, err
	}
	pubs, err := d.store.DeliveryPublications(ctx, projectID)
	if err != nil {
		return domain.DeliveryManifest{}, nil, err
	}
	return rec.Doc, publicationsOf(pubs, rec.Version), nil
}

// Markdown returns delivery-manifest.md of the same document Document returns.
func (d *DeliveryDesk) Markdown(ctx context.Context, projectID string, n int, draft bool) (string, error) {
	doc, pubs, err := d.Document(ctx, projectID, n, draft)
	if err != nil {
		return "", err
	}
	return domain.DeliveryMarkdown(doc, pubs), nil
}

// DeliveryExportFiles lists what api-gateway may serve of one export: its
// files and checksums.sha256 and zip, paths relative to the export folder.
type DeliveryExportFiles struct {
	Version       int                     `json:"version"`
	ExportNo      int                     `json:"export_no"`
	Dir           string                  `json:"dir"`
	Files         []DeliveryExportFileRow `json:"files"`
	ChecksumsPath string                  `json:"checksums_path"`
	ZipPath       string                  `json:"zip_path"`
}

// DeliveryExportFileRow is one servable file of an export.
type DeliveryExportFileRow struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
}

// ExportFiles lists the files of ready export e; an unknown or unfinished
// export is domain.ErrUnknownDeliveryExport.
func (d *DeliveryDesk) ExportFiles(ctx context.Context, projectID string, exportNo int) (DeliveryExportFiles, error) {
	if strings.TrimSpace(projectID) == "" {
		return DeliveryExportFiles{}, ErrNoProjectID
	}
	exports, err := d.store.DeliveryExports(ctx, projectID)
	if err != nil {
		return DeliveryExportFiles{}, err
	}
	for _, e := range exports {
		if e.ExportNo != exportNo {
			continue
		}
		if e.Status != domain.BuildReady || e.Result == nil {
			break
		}
		res := e.Result
		dir := res.Dir + "/"
		out := DeliveryExportFiles{Version: e.Version, ExportNo: e.ExportNo, Dir: res.Dir, Files: []DeliveryExportFileRow{},
			ChecksumsPath: strings.TrimPrefix(res.ChecksumsPath, dir)}
		for _, f := range res.Files {
			out.Files = append(out.Files, DeliveryExportFileRow{Path: strings.TrimPrefix(f.Path, dir), SizeBytes: f.SizeBytes})
		}
		if res.Zip != nil {
			out.ZipPath = strings.TrimPrefix(res.Zip.Path, dir)
		}
		return out, nil
	}
	return DeliveryExportFiles{}, domain.ErrUnknownDeliveryExport
}
