package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"visual/internal/domain"
)

// Row statuses of asset_production_versions.
const (
	AssetProductionRowDraft  = "draft"
	AssetProductionRowLocked = "locked"
)

// AssetProductionRecord is one row of asset_production_versions. A draft row
// carries Draft (only the Creator's completions); a locked row carries Doc,
// the whole asset-production.json.
type AssetProductionRecord struct {
	ProjectID string
	Version   int
	Status    string
	Draft     domain.AssetProductionDraft
	Doc       domain.AssetProduction
	InputRefs domain.AssetProductionSourceVersions
	Revision  int
	Note      string
	LockedAt  *time.Time
}

// AssetProductionStorePort keeps step 15's draft and locked versions in
// visual-db and reads the locked documents of steps 8, 12, 13 and 14.
type AssetProductionStorePort interface {
	// Version returns one locked visual concept, or domain.ErrNoVersion.
	Version(ctx context.Context, projectID string, version int) (VersionRecord, error)
	ManifestVersions(ctx context.Context, projectID string) ([]ManifestVersionRecord, error)
	ManifestVersion(ctx context.Context, projectID string, version int) (ManifestVersionRecord, error)
	MotionVersions(ctx context.Context, projectID string) ([]MotionRecord, error)
	MotionVersion(ctx context.Context, projectID string, version int) (MotionRecord, error)
	AnimaticVersions(ctx context.Context, projectID string) ([]AnimaticRecord, error)
	AnimaticVersion(ctx context.Context, projectID string, version int) (AnimaticRecord, error)
	// ProductionDraft returns the draft, or domain.ErrProductionNoDraft.
	ProductionDraft(ctx context.Context, projectID string) (AssetProductionRecord, error)
	// ProductionVersions lists the locked versions without documents, oldest first.
	ProductionVersions(ctx context.Context, projectID string) ([]AssetProductionRecord, error)
	// ProductionVersion returns one locked version, or domain.ErrNoVersion.
	ProductionVersion(ctx context.Context, projectID string, version int) (AssetProductionRecord, error)
	// InsertProductionDraft adds the draft; a second draft is domain.ErrProductionDraftExists.
	InsertProductionDraft(ctx context.Context, rec AssetProductionRecord) error
	// SaveProductionDraft writes the draft if its revision is still rec.Revision;
	// otherwise domain.ErrProductionDraftChanged.
	SaveProductionDraft(ctx context.Context, rec AssetProductionRecord) error
	// LockProductionDraft turns the draft into the locked version rec.Doc in
	// one statement if its revision is still rec.Revision; otherwise
	// domain.ErrProductionDraftChanged.
	LockProductionDraft(ctx context.Context, rec AssetProductionRecord) error
}

// AssetSnapshotItem is one asset rendering copies into a locked version's
// files, at the code version the lock saw.
type AssetSnapshotItem struct {
	AssetID string `json:"asset_id"`
	Version int    `json:"version"`
}

// AssetSnapshotFile is where rendering wrote an asset's files, relative to
// /shared/{project_id}/.
type AssetSnapshotFile struct {
	AssetID     string `json:"asset_id"`
	FilePath    string `json:"file_path"`
	PreviewPath string `json:"preview_path"`
}

// AssetVersionMismatch is an asset whose code version at rendering is not the
// one expected.
type AssetVersionMismatch struct {
	AssetID  string `json:"asset_id"`
	Expected int    `json:"expected"`
	Actual   int    `json:"actual"`
}

// AssetChangedError says which assets were redrawn since they were read. It
// matches domain.ErrAssetChanged under errors.Is.
type AssetChangedError struct {
	Assets []AssetVersionMismatch
}

func (e *AssetChangedError) Error() string {
	ids := make([]string, 0, len(e.Assets))
	for _, a := range e.Assets {
		ids = append(ids, fmt.Sprintf("%s (v%d → v%d)", a.AssetID, a.Expected, a.Actual))
	}
	return domain.ErrAssetChanged.Error() + ": " + strings.Join(ids, ", ")
}

// Is makes errors.Is(err, domain.ErrAssetChanged) hold.
func (e *AssetChangedError) Is(target error) bool { return target == domain.ErrAssetChanged }

// AssetCode is an asset's current code at rendering.
type AssetCode struct {
	AssetID string `json:"asset_id"`
	Version int    `json:"version"`
	Code    string `json:"code"`
}

// AssetProductionRenderingPort is what step 15 asks of rendering. A refusal
// is a *RenderingError; a call that got no answer wraps ErrRenderingFailed.
type AssetProductionRenderingPort interface {
	// StoryboardVersion returns one locked storyboard, or domain.ErrNoVersion.
	StoryboardVersion(ctx context.Context, projectID string, version int) (StoryboardVersionRecord, error)
	// ProductionCheck checks each asset's stored code; it writes nothing. With a
	// kit, rendering also renders each asset to measure whether it paints its own
	// background; without one it checks the code only.
	ProductionCheck(ctx context.Context, projectID string, assets []domain.ProductionCheckRequest, kit json.RawMessage) ([]domain.ProductionCheckResult, error)
	// SnapshotAssets copies each asset's code and preview into the files of
	// locked version n; an asset not at its version is an *AssetChangedError.
	SnapshotAssets(ctx context.Context, projectID string, version int, assets []AssetSnapshotItem) ([]AssetSnapshotFile, error)
	// AssetPreview returns the PNG of an asset's current drawing.
	AssetPreview(ctx context.Context, projectID, assetID string) ([]byte, error)
	// AssetCode returns an asset's current code and its version.
	AssetCode(ctx context.Context, projectID, assetID string) (AssetCode, error)
}

// AssetProductionDesk is step 15 "Sản xuất hình": it draws nothing and calls
// no AI. It checks each asset's code at rendering against the locked
// manifest, motion-spec, storyboard and visual concept, keeps the Creator's
// "Hoàn tất" per code version, and on lock has rendering copy every asset's
// code and preview into the version's files. See ADR-0060 and ADR-0062.
type AssetProductionDesk struct {
	store     AssetProductionStorePort
	rendering AssetProductionRenderingPort
	kits      ProjectKitPort
	now       func() time.Time
}

// NewAssetProductionDesk wires the desk.
func NewAssetProductionDesk(store AssetProductionStorePort, rendering AssetProductionRenderingPort, kits ProjectKitPort) *AssetProductionDesk {
	return &AssetProductionDesk{store: store, rendering: rendering, kits: kits, now: time.Now}
}

// --- inputs ----------------------------------------------------------------------

// productionLatest is the latest locked manifest, motion-spec and
// animatic-review, the visual concept and storyboard those pin, and whether
// step 15 may run on them.
type productionLatest struct {
	versions domain.AssetProductionSourceVersions
	missing  []domain.AssetProductionInputName
	approved bool
}

// runError is why step 15 cannot run on the latest inputs; nil when it can.
func (l *productionLatest) runError() error {
	if len(l.missing) > 0 {
		return &domain.ProductionInputsMissingError{Missing: l.missing}
	}
	if !l.approved {
		return domain.ErrAnimaticNotApproved
	}
	return nil
}

func (l *productionLatest) runBlocker() string {
	if err := l.runError(); err != nil {
		return err.Error()
	}
	return ""
}

func (d *AssetProductionDesk) latest(ctx context.Context, projectID string) (*productionLatest, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	l := &productionLatest{}
	manifests, err := d.store.ManifestVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(manifests); n > 0 {
		m, err := d.manifest(ctx, projectID, manifests[n-1].Version)
		if err != nil {
			return nil, err
		}
		l.versions.AssetManifest, l.versions.VisualConcept = m.Version, m.SourceVersions.VisualConcept
	}
	motions, err := d.store.MotionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(motions); n > 0 {
		rec, err := d.store.MotionVersion(ctx, projectID, motions[n-1].Version)
		if err != nil {
			return nil, err
		}
		l.versions.MotionSpec, l.versions.Storyboard = rec.Version, rec.Doc.SourceVersions.Storyboard
	}
	reviews, err := d.store.AnimaticVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if n := len(reviews); n > 0 {
		rec, err := d.store.AnimaticVersion(ctx, projectID, reviews[n-1].Version)
		if err != nil {
			return nil, err
		}
		l.versions.AnimaticReview = rec.Version
		l.approved = rec.Doc.Decision != nil && *rec.Doc.Decision == domain.AnimaticApprove &&
			rec.Doc.SourceVersions.MotionSpec == l.versions.MotionSpec
	}
	for _, in := range domain.AssetProductionInputs {
		if l.versions.Of(in) > 0 {
			continue
		}
		// The visual concept and storyboard are only missing on their own when
		// the manifest or motion-spec that pins them is locked.
		if (in == domain.APInputVisualConcept && l.versions.AssetManifest == 0) ||
			(in == domain.APInputStoryboard && l.versions.MotionSpec == 0) {
			continue
		}
		l.missing = append(l.missing, in)
	}
	return l, nil
}

func (d *AssetProductionDesk) manifest(ctx context.Context, projectID string, version int) (domain.AssetManifest, error) {
	var m domain.AssetManifest
	rec, err := d.store.ManifestVersion(ctx, projectID, version)
	if err != nil {
		return m, err
	}
	err = decodeInput(rec.Document, &m, "asset-manifest", version)
	return m, err
}

// sources reads every input at the versions refs pins.
func (d *AssetProductionDesk) sources(ctx context.Context, projectID string, refs domain.AssetProductionSourceVersions) (domain.AssetProductionSources, error) {
	var src domain.AssetProductionSources
	var err error
	if src.Manifest, err = d.manifest(ctx, projectID, refs.AssetManifest); err != nil {
		return src, err
	}
	motion, err := d.store.MotionVersion(ctx, projectID, refs.MotionSpec)
	if err != nil {
		return src, err
	}
	src.Motion = motion.Doc
	concept, err := d.store.Version(ctx, projectID, refs.VisualConcept)
	if err != nil {
		return src, err
	}
	if err := decodeInput(concept.Document, &src.Concept, "visual-concept", refs.VisualConcept); err != nil {
		return src, err
	}
	sb, err := d.rendering.StoryboardVersion(ctx, projectID, refs.Storyboard)
	if err != nil {
		return src, err
	}
	err = decodeInput(sb.Document, &src.Storyboard, "storyboard", refs.Storyboard)
	return src, err
}

// --- the draft ------------------------------------------------------------------------

// draft returns the draft; with none it is domain.ErrProductionLocked when a
// version is locked, domain.ErrProductionNoDraft otherwise.
func (d *AssetProductionDesk) draft(ctx context.Context, projectID string) (AssetProductionRecord, error) {
	if strings.TrimSpace(projectID) == "" {
		return AssetProductionRecord{}, ErrNoProjectID
	}
	rec, err := d.store.ProductionDraft(ctx, projectID)
	if !errors.Is(err, domain.ErrProductionNoDraft) {
		return rec, err
	}
	versions, verr := d.store.ProductionVersions(ctx, projectID)
	if verr != nil {
		return rec, verr
	}
	if len(versions) > 0 {
		return rec, domain.ErrProductionLocked
	}
	return rec, domain.ErrProductionNoDraft
}

// productionBuild is a draft built against rendering's current code.
type productionBuild struct {
	doc     domain.AssetProduction
	checks  []domain.AssetProductionCheck
	results map[string]domain.ProductionCheckResult
	sources domain.AssetProductionSources
}

// build reads the pinned inputs, asks rendering to check every asset's code and
// builds the draft document.
func (d *AssetProductionDesk) build(ctx context.Context, rec AssetProductionRecord, l *productionLatest) (*productionBuild, error) {
	src, err := d.sources(ctx, rec.ProjectID, rec.InputRefs)
	if err != nil {
		return nil, err
	}
	kit, err := d.kit(ctx, rec.ProjectID)
	if err != nil {
		return nil, err
	}
	answers, err := d.rendering.ProductionCheck(ctx, rec.ProjectID, domain.ProductionCheckRequests(src), kit)
	if err != nil {
		return nil, err
	}
	results := make(map[string]domain.ProductionCheckResult, len(answers))
	for _, a := range answers {
		results[a.AssetID] = a
	}
	doc, checks := domain.BuildAssetProduction(domain.AssetProductionBuild{ProjectID: rec.ProjectID, Version: rec.Version,
		Sources: src, Pinned: rec.InputRefs, Latest: l.versions, Results: results, Completions: rec.Draft.Completions()})
	return &productionBuild{doc: doc, checks: checks, results: results, sources: src}, nil
}

// kit reads the drawing kit of the style the video picked, which rendering
// needs to render each asset. A video with no style or kit gets nil: the code
// is still checked, only the own-background measure is skipped.
func (d *AssetProductionDesk) kit(ctx context.Context, projectID string) (json.RawMessage, error) {
	res, err := d.kits.KitOfProject(ctx, projectID)
	if errors.Is(err, ErrNoReferencePicked) || errors.Is(err, ErrReferenceKitMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(res.Kit)
}

// --- the screen -----------------------------------------------------------------------

// AssetProductionInputView is one input box of the screen.
type AssetProductionInputView struct {
	Input         domain.AssetProductionInputName `json:"input"`
	File          string                          `json:"file"`
	Step          int                             `json:"step"`
	Version       int                             `json:"version"`
	LatestVersion int                             `json:"latest_version"`
	State         string                          `json:"state"`
}

// Input box states.
const (
	ProductionInputLocked  = "locked"
	ProductionInputMissing = "missing"
	ProductionInputStale   = "stale"
)

// Steps the "Sửa ở bước …" button of an asset card leads to: step 11 redraws
// the code, step 12 locks the manifest again over a newer code version.
const (
	ProductionFixRedraw   = 11
	ProductionFixManifest = 12
)

// AssetProductionAssetView is one asset card: the document's asset, its check
// items, where its current preview is served and which step fixes it.
type AssetProductionAssetView struct {
	domain.ProductionAsset
	ChecksItems []domain.AssetProductionCheck `json:"checks_items"`
	PreviewURL  string                        `json:"preview_url"`
	FixStep     int                           `json:"fix_step"`
}

// AssetProductionVersionView is one locked version in the history.
type AssetProductionVersionView struct {
	Version  int        `json:"version"`
	Note     string     `json:"note"`
	LockedAt *time.Time `json:"locked_at"`
}

// AssetProductionState is the whole screen of step 15.
type AssetProductionState struct {
	Inputs         []AssetProductionInputView    `json:"inputs"`
	CanRun         bool                          `json:"can_run"`
	RunBlocker     string                        `json:"run_blocker"`
	Status         string                        `json:"status"`
	Version        int                           `json:"version"`
	Revision       int                           `json:"revision"`
	Assets         []AssetProductionAssetView    `json:"assets"`
	CompletedCount int                           `json:"completed_count"`
	Total          int                           `json:"total"`
	Checks         []domain.AssetProductionCheck `json:"checks"`
	ErrorCount     int                           `json:"error_count"`
	WarningCount   int                           `json:"warning_count"`
	Blockers       []string                      `json:"blockers"`
	CanLock        bool                          `json:"can_lock"`
	LockedVersion  int                           `json:"locked_version"`
	LockedAt       *time.Time                    `json:"locked_at"`
	Versions       []AssetProductionVersionView  `json:"versions"`

	draft       *AssetProductionRecord
	built       *productionBuild
	nothingOnly bool
}

// Screen statuses.
const (
	ProductionStatusEmpty  = "empty"
	ProductionStatusDraft  = "draft"
	ProductionStatusLocked = "locked"
)

// State returns the screen, with every asset's code read again at rendering.
func (d *AssetProductionDesk) State(ctx context.Context, projectID string) (*AssetProductionState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	versions, err := d.store.ProductionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st := &AssetProductionState{Inputs: []AssetProductionInputView{}, Assets: []AssetProductionAssetView{},
		Checks: []domain.AssetProductionCheck{}, Blockers: []string{}, Versions: []AssetProductionVersionView{},
		Status: ProductionStatusEmpty, RunBlocker: l.runBlocker()}
	st.CanRun = st.RunBlocker == ""
	var previous *AssetProductionRecord
	for i, v := range versions {
		st.Versions = append(st.Versions, AssetProductionVersionView{Version: v.Version, Note: v.Note, LockedAt: v.LockedAt})
		if i == len(versions)-1 {
			rec, err := d.store.ProductionVersion(ctx, projectID, v.Version)
			if err != nil {
				return nil, err
			}
			previous = &rec
			st.LockedVersion, st.LockedAt = rec.Version, rec.LockedAt
		}
	}
	draft, err := d.store.ProductionDraft(ctx, projectID)
	hasDraft := err == nil
	if err != nil && !errors.Is(err, domain.ErrProductionNoDraft) {
		return nil, err
	}

	shown := l.versions
	switch {
	case hasDraft:
		shown = draft.InputRefs
	case previous != nil:
		shown = previous.InputRefs
	}
	st.Inputs = productionInputViews(shown, l)

	if !hasDraft {
		st.Blockers, _ = domain.AssetProductionLockBlockers(domain.AssetProductionLockState{})
		if previous != nil {
			st.Status, st.Version = ProductionStatusLocked, previous.Version
			st.setAssets(projectID, previous.Doc, nil, nil, domain.AssetManifest{})
		}
		return st, nil
	}
	b, err := d.build(ctx, draft, l)
	if err != nil {
		return nil, err
	}
	st.Status, st.Version, st.Revision = ProductionStatusDraft, draft.Version, draft.Revision
	st.draft, st.built = &draft, b
	st.setAssets(projectID, b.doc, b.checks, b.results, b.sources.Manifest)
	st.Checks = b.checks
	st.ErrorCount = domain.AssetProductionErrorCount(b.checks)
	st.WarningCount = domain.AssetProductionWarningCount(b.checks)
	lockState := domain.AssetProductionLockState{Draft: &b.doc, RunBlocker: st.RunBlocker, Checks: b.checks}
	if previous != nil {
		lockState.Previous = &previous.Doc
	}
	st.Blockers, st.nothingOnly = domain.AssetProductionLockBlockers(lockState)
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

// setAssets fills the asset cards and counts from a document. checks and
// results are nil for a locked document, which is shown as it was locked.
func (st *AssetProductionState) setAssets(projectID string, doc domain.AssetProduction, checks []domain.AssetProductionCheck,
	results map[string]domain.ProductionCheckResult, manifest domain.AssetManifest) {
	codeVersions := map[string]int{}
	for _, a := range manifest.Assets {
		codeVersions[a.AssetID] = a.Render.CodeVersion
	}
	st.Assets = make([]AssetProductionAssetView, 0, len(doc.Assets))
	for _, a := range doc.Assets {
		items := domain.AssetCheckItems(checks, a.AssetID)
		if items == nil {
			items = []domain.AssetProductionCheck{}
		}
		res, checked := results[a.AssetID]
		v := AssetProductionAssetView{ProductionAsset: a, ChecksItems: items, PreviewURL: productionPreviewURL(projectID, a.AssetID),
			FixStep: productionFixStep(items, checked && res.Found && res.Version != codeVersions[a.AssetID])}
		st.Assets = append(st.Assets, v)
		if a.Status == domain.AssetCompleted {
			st.CompletedCount++
		}
	}
	st.Total = len(doc.Assets)
}

// productionFixStep is 12 when the asset's only errors are AP-VERSION and its
// code is at another version than the manifest locked (no drawing needed,
// only locking step 12 again); 11 otherwise.
func productionFixStep(items []domain.AssetProductionCheck, versionMismatch bool) int {
	if !versionMismatch {
		return ProductionFixRedraw
	}
	for _, c := range items {
		if c.Level == domain.AssetProductionLevelError && c.Code != domain.APVersion {
			return ProductionFixRedraw
		}
	}
	return ProductionFixManifest
}

func productionPreviewURL(projectID, assetID string) string {
	return "/v1/projects/" + url.PathEscape(projectID) + "/asset-production/assets/" + url.PathEscape(assetID) + "/preview"
}

func productionInputViews(shown domain.AssetProductionSourceVersions, l *productionLatest) []AssetProductionInputView {
	out := make([]AssetProductionInputView, 0, len(domain.AssetProductionInputs))
	for _, in := range domain.AssetProductionInputs {
		v := AssetProductionInputView{Input: in, File: domain.AssetProductionInputFiles[in], Step: domain.AssetProductionInputSteps[in],
			Version: shown.Of(in), LatestVersion: l.versions.Of(in), State: ProductionInputLocked}
		switch {
		case v.LatestVersion == 0:
			v.State = ProductionInputMissing
		case v.Version != v.LatestVersion:
			v.State = ProductionInputStale
		}
		out = append(out, v)
	}
	return out
}

// --- commands ---------------------------------------------------------------------------

// Refresh pins the draft to the latest locked inputs. With no row yet it
// creates draft v1; it keeps the completions of assets still in the manifest.
// It is a *domain.ProductionInputsMissingError or domain.ErrAnimaticNotApproved
// when the step cannot run, domain.ErrProductionLocked when a version is
// locked and no draft is open.
func (d *AssetProductionDesk) Refresh(ctx context.Context, projectID string) (*AssetProductionState, error) {
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := l.runError(); err != nil {
		return nil, err
	}
	rec, err := d.draft(ctx, projectID)
	switch {
	case errors.Is(err, domain.ErrProductionNoDraft):
		rec = AssetProductionRecord{ProjectID: projectID, Version: 1, Status: AssetProductionRowDraft, InputRefs: l.versions,
			Draft: domain.AssetProductionDraft{Assets: []domain.AssetCompletionRecord{}}}
		if err := d.store.InsertProductionDraft(ctx, rec); err != nil {
			return nil, err
		}
		return d.State(ctx, projectID)
	case err != nil:
		return nil, err
	}
	m, err := d.manifest(ctx, projectID, l.versions.AssetManifest)
	if err != nil {
		return nil, err
	}
	kept := map[string]bool{}
	for _, a := range m.Assets {
		kept[a.AssetID] = true
	}
	assets := []domain.AssetCompletionRecord{}
	for _, r := range rec.Draft.Assets {
		if kept[r.AssetID] {
			assets = append(assets, r)
		}
	}
	rec.Draft.Assets, rec.InputRefs = assets, l.versions
	if err := d.store.SaveProductionDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// draftScreen returns the screen when it shows a draft, or why there is none.
func (d *AssetProductionDesk) draftScreen(ctx context.Context, projectID string) (*AssetProductionState, error) {
	if _, err := d.draft(ctx, projectID); err != nil {
		return nil, err
	}
	st, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft == nil {
		// The draft was locked between the two reads.
		return nil, domain.ErrProductionDraftChanged
	}
	return st, nil
}

func (st *AssetProductionState) asset(assetID string) (domain.ProductionAsset, bool) {
	for _, a := range st.built.doc.Assets {
		if a.AssetID == assetID {
			return a, true
		}
	}
	return domain.ProductionAsset{}, false
}

// setCompletion writes one asset's completion (nil removes it) into the draft
// as it was read for the screen, so a write in between is domain.ErrProductionDraftChanged.
func (d *AssetProductionDesk) setCompletion(ctx context.Context, st *AssetProductionState, assetID string, c *domain.AssetCompletion) error {
	rec := *st.draft
	assets := make([]domain.AssetCompletionRecord, 0, len(st.built.doc.Assets))
	for _, a := range st.built.doc.Assets {
		completion := a.Completion
		if a.AssetID == assetID {
			completion = c
		}
		if completion != nil {
			assets = append(assets, domain.AssetCompletionRecord{AssetID: a.AssetID, Completion: completion})
		}
	}
	rec.Draft.Assets = assets
	return d.store.SaveProductionDraft(ctx, rec)
}

// Complete marks an asset done at code version version. It is
// domain.ErrUnknownProductionAsset for an asset not in the pinned manifest, an
// *AssetChangedError when rendering's code is at another version,
// domain.ErrAssetHasErrors while the asset has check errors.
func (d *AssetProductionDesk) Complete(ctx context.Context, projectID, assetID string, version int, note string) (*AssetProductionState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	a, ok := st.asset(assetID)
	if !ok {
		return nil, domain.ErrUnknownProductionAsset
	}
	if a.Version != version {
		return nil, &AssetChangedError{Assets: []AssetVersionMismatch{{AssetID: assetID, Expected: version, Actual: a.Version}}}
	}
	if domain.AssetHasBlockingErrors(st.built.checks, assetID) {
		return nil, domain.ErrAssetHasErrors
	}
	c := &domain.AssetCompletion{Version: version, CompletedAt: d.now().UTC(), Note: clipNote(note)}
	if err := d.setCompletion(ctx, st, assetID, c); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Uncomplete removes an asset's completion.
func (d *AssetProductionDesk) Uncomplete(ctx context.Context, projectID, assetID string) (*AssetProductionState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if _, ok := st.asset(assetID); !ok {
		return nil, domain.ErrUnknownProductionAsset
	}
	if err := d.setCompletion(ctx, st, assetID, nil); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

func clipNote(note string) string {
	note = strings.TrimSpace(note)
	if r := []rune(note); len(r) > MaxLockNoteRunes {
		note = string(r[:MaxLockNoteRunes])
	}
	return note
}

// Preview returns the PNG of an asset's current drawing at rendering.
func (d *AssetProductionDesk) Preview(ctx context.Context, projectID, assetID string) ([]byte, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	return d.rendering.AssetPreview(ctx, projectID, assetID)
}

// Code returns an asset's current code and version at rendering.
func (d *AssetProductionDesk) Code(ctx context.Context, projectID, assetID string) (AssetCode, error) {
	if strings.TrimSpace(projectID) == "" {
		return AssetCode{}, ErrNoProjectID
	}
	return d.rendering.AssetCode(ctx, projectID, assetID)
}

// Lock checks the draft on a fresh read, has rendering copy every asset's
// code and preview into asset-production/v{n}/, then writes the locked
// document in one statement. Blockers are a *domain.ProductionLockError, or
// domain.ErrNothingToLock when the only one is that nothing changed; an asset
// redrawn since the read is the snapshot's *AssetChangedError. When the write
// fails after the snapshot, no locked row points at the files, and the next
// lock of the same number replaces them.
func (d *AssetProductionDesk) Lock(ctx context.Context, projectID, note string) (*AssetProductionState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !st.CanLock {
		if st.nothingOnly {
			return nil, domain.ErrNothingToLock
		}
		return nil, &domain.ProductionLockError{Blockers: st.Blockers}
	}
	doc := st.built.doc
	items := make([]AssetSnapshotItem, 0, len(doc.Assets))
	for _, a := range doc.Assets {
		items = append(items, AssetSnapshotItem{AssetID: a.AssetID, Version: a.Version})
	}
	files, err := d.rendering.SnapshotAssets(ctx, projectID, doc.Version, items)
	if err != nil {
		return nil, err
	}
	if err := checkSnapshotFiles(doc, files); err != nil {
		return nil, err
	}
	at := d.now().UTC()
	rec := *st.draft
	rec.Doc = domain.LockAssetProduction(doc, st.built.checks, at)
	rec.Note, rec.LockedAt = clipNote(note), &at
	if err := d.store.LockProductionDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// checkSnapshotFiles makes sure rendering wrote every asset of the document
// where the locked document will say its files are.
func checkSnapshotFiles(doc domain.AssetProduction, files []AssetSnapshotFile) error {
	got := make(map[string]AssetSnapshotFile, len(files))
	for _, f := range files {
		got[f.AssetID] = f
	}
	for _, a := range doc.Assets {
		f, ok := got[a.AssetID]
		if !ok || f.FilePath != domain.AssetProductionFilePath(doc.Version, a.AssetID) ||
			f.PreviewPath != domain.AssetProductionPreviewPath(doc.Version, a.AssetID) {
			return fmt.Errorf("%w: bộ file v%d của %s không đúng chỗ (%q, %q)", ErrRenderingFailed, doc.Version, a.AssetID, f.FilePath, f.PreviewPath)
		}
	}
	return nil
}

// Unlock opens draft version+1 from the latest locked version, keeping each
// asset's completion and the pinned inputs; the files stay with the locked
// version. It is domain.ErrProductionDraftExists with a draft,
// domain.ErrProductionNotLocked with no locked version.
func (d *AssetProductionDesk) Unlock(ctx context.Context, projectID string) (*AssetProductionState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if _, err := d.store.ProductionDraft(ctx, projectID); err == nil {
		return nil, domain.ErrProductionDraftExists
	} else if !errors.Is(err, domain.ErrProductionNoDraft) {
		return nil, err
	}
	versions, err := d.store.ProductionVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrProductionNotLocked
	}
	locked, err := d.store.ProductionVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	rec := AssetProductionRecord{ProjectID: projectID, Version: locked.Version + 1, Status: AssetProductionRowDraft,
		Draft: domain.DraftOf(locked.Doc), InputRefs: locked.InputRefs}
	if err := d.store.InsertProductionDraft(ctx, rec); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// AssetProductionVersionDetail is one locked version with its document.
type AssetProductionVersionDetail struct {
	Version   int                                  `json:"version"`
	Status    string                               `json:"status"`
	Note      string                               `json:"note"`
	LockedAt  *time.Time                           `json:"locked_at"`
	InputRefs domain.AssetProductionSourceVersions `json:"input_refs"`
	Document  domain.AssetProduction               `json:"document"`
}

// Version returns a locked version, or domain.ErrNoVersion.
func (d *AssetProductionDesk) Version(ctx context.Context, projectID string, version int) (AssetProductionVersionDetail, error) {
	if strings.TrimSpace(projectID) == "" {
		return AssetProductionVersionDetail{}, ErrNoProjectID
	}
	rec, err := d.store.ProductionVersion(ctx, projectID, version)
	if err != nil {
		return AssetProductionVersionDetail{}, err
	}
	return AssetProductionVersionDetail{Version: rec.Version, Status: rec.Status, Note: rec.Note, LockedAt: rec.LockedAt,
		InputRefs: rec.InputRefs, Document: rec.Doc}, nil
}

// Document returns asset-production.json: the draft built in full against
// rendering's current code when draft is set, locked version n when n > 0,
// the latest locked version otherwise. Nothing there is domain.ErrNoVersion.
func (d *AssetProductionDesk) Document(ctx context.Context, projectID string, n int, draft bool) (domain.AssetProduction, error) {
	if strings.TrimSpace(projectID) == "" {
		return domain.AssetProduction{}, ErrNoProjectID
	}
	if draft {
		rec, err := d.store.ProductionDraft(ctx, projectID)
		if errors.Is(err, domain.ErrProductionNoDraft) {
			return domain.AssetProduction{}, domain.ErrNoVersion
		}
		if err != nil {
			return domain.AssetProduction{}, err
		}
		l, err := d.latest(ctx, projectID)
		if err != nil {
			return domain.AssetProduction{}, err
		}
		b, err := d.build(ctx, rec, l)
		if err != nil {
			return domain.AssetProduction{}, err
		}
		return b.doc, nil
	}
	if n <= 0 {
		versions, err := d.store.ProductionVersions(ctx, projectID)
		if err != nil {
			return domain.AssetProduction{}, err
		}
		if len(versions) == 0 {
			return domain.AssetProduction{}, domain.ErrNoVersion
		}
		n = versions[len(versions)-1].Version
	}
	rec, err := d.store.ProductionVersion(ctx, projectID, n)
	return rec.Doc, err
}
