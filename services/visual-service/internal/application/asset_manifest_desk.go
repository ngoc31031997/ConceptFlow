package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"visual/internal/domain"
)

// Unit kinds of the asset manifest.
const (
	// UnitKindManifestAsset is one asset of the manifest draft, keyed by asset id.
	UnitKindManifestAsset = "asset_manifest"
	// UnitKindManifestReview holds, under domain.ReviewUnitKey, the asset order
	// of the draft and the warnings the Creator accepted; its input hashes are
	// the source versions the draft was built from.
	UnitKindManifestReview = "asset_manifest_review"
)

// ManifestVersionRecord is one locked version of a video's asset manifest.
type ManifestVersionRecord struct {
	ProjectID         string          `json:"-"`
	Version           int             `json:"version"`
	ConceptVersion    int             `json:"concept_version"`
	PlanVersion       int             `json:"plan_version"`
	StoryboardVersion int             `json:"storyboard_version"`
	Document          json.RawMessage `json:"document,omitempty"`
	Note              string          `json:"note"`
	LockedAt          time.Time       `json:"locked_at"`
}

// ManifestStorePort keeps the asset manifest's draft and locked versions in
// visual-db and reads the locked visual concept and plan.
type ManifestStorePort interface {
	ListUnits(ctx context.Context, projectID, kind string) ([]domain.ReviewUnit, error)
	SaveUnit(ctx context.Context, u domain.ReviewUnit) error
	// LatestConceptVersion returns the latest locked visual concept, or domain.ErrNoVersion.
	LatestConceptVersion(ctx context.Context, projectID string) (VersionRecord, error)
	// LatestPlanVersion returns the latest locked visual plan, or domain.ErrNoVersion.
	LatestPlanVersion(ctx context.Context, projectID string) (PlanVersionRecord, error)
	// ManifestVersions lists the locked manifests without documents, oldest first.
	ManifestVersions(ctx context.Context, projectID string) ([]ManifestVersionRecord, error)
	// ManifestVersion returns one locked manifest with its document, or domain.ErrNoVersion.
	ManifestVersion(ctx context.Context, projectID string, version int) (ManifestVersionRecord, error)
	// InsertManifestVersion adds a version; a taken number is domain.ErrVersionExists.
	InsertManifestVersion(ctx context.Context, v ManifestVersionRecord) error
}

// ManifestRenderingPort is what the asset manifest reads from rendering. A
// refusal is a *RenderingError; a call that got no answer wraps ErrRenderingFailed.
type ManifestRenderingPort interface {
	ListAssets(ctx context.Context, projectID string) ([]ProjectAsset, error)
	// LatestStoryboard returns the latest locked storyboard, or domain.ErrNoVersion.
	LatestStoryboard(ctx context.Context, projectID string) (StoryboardVersionRecord, error)
	// AssetCodeCheck checks the stored code of every asset against its parts and states.
	AssetCodeCheck(ctx context.Context, projectID string) ([]domain.AssetCodeCheck, error)
}

// ManifestLockGate is a further condition of the lock, such as proposals still
// waiting for the Creator. It returns the reasons that stop the lock, none when
// the lock may go on.
type ManifestLockGate interface {
	ManifestLockBlockers(ctx context.Context, projectID string) ([]string, error)
}

// ManifestStaleSource is a lock gate that can also make a built draft stale
// before its sources are locked again, such as a storyboard reopened at step 11
// and not locked yet. It returns why the draft is stale, none when it is not.
type ManifestStaleSource interface {
	ManifestStaleReasons(ctx context.Context, projectID string) ([]string, error)
}

// AssetManifestDesk is step 12 "Thiết kế tài nguyên": it builds the asset
// manifest from the locked storyboard, the video's assets at rendering and the
// locked visual concept and plan, checks it with no AI, keeps the Creator's
// acceptance of warnings and locks versions.
type AssetManifestDesk struct {
	store     ManifestStorePort
	rendering ManifestRenderingPort
	gates     []ManifestLockGate
	now       func() time.Time
}

// NewAssetManifestDesk wires the desk.
func NewAssetManifestDesk(store ManifestStorePort, rendering ManifestRenderingPort) *AssetManifestDesk {
	return &AssetManifestDesk{store: store, rendering: rendering, now: time.Now}
}

// WithLockGate adds a condition the lock must also meet.
func (d *AssetManifestDesk) WithLockGate(g ManifestLockGate) *AssetManifestDesk {
	d.gates = append(d.gates, g)
	return d
}

// manifestReview is the content of the UnitKindManifestReview unit.
type manifestReview struct {
	AssetIDs []string                        `json:"asset_ids"`
	Accepted map[string]domain.CheckDecision `json:"accepted"`
}

// ManifestSources is everything the manifest is built from, as locked now.
type ManifestSources struct {
	Versions   domain.ManifestSourceVersions
	Storyboard domain.StoryboardDocument
	Concept    domain.Document
	Assets     []ProjectAsset
}

// manifestData is everything one request works on.
type manifestData struct {
	src       ManifestSources
	built     bool
	builtFrom domain.ManifestSourceVersions
	assets    []domain.ManifestAsset
	review    manifestReview
	revUnit   domain.ReviewUnit
}

// Sources reads the latest locked visual concept, plan and storyboard and the
// video's assets at rendering. Missing locks are domain.ErrConceptNotLocked,
// domain.ErrPlanNotLocked and domain.ErrStoryboardNotLocked.
func (d *AssetManifestDesk) Sources(ctx context.Context, projectID string) (ManifestSources, error) {
	if strings.TrimSpace(projectID) == "" {
		return ManifestSources{}, ErrNoProjectID
	}
	cv, err := d.store.LatestConceptVersion(ctx, projectID)
	if errors.Is(err, domain.ErrNoVersion) {
		return ManifestSources{}, domain.ErrConceptNotLocked
	}
	if err != nil {
		return ManifestSources{}, err
	}
	pv, err := d.store.LatestPlanVersion(ctx, projectID)
	if errors.Is(err, domain.ErrNoVersion) {
		return ManifestSources{}, domain.ErrPlanNotLocked
	}
	if err != nil {
		return ManifestSources{}, err
	}
	sv, err := d.rendering.LatestStoryboard(ctx, projectID)
	if errors.Is(err, domain.ErrNoVersion) {
		return ManifestSources{}, domain.ErrStoryboardNotLocked
	}
	if err != nil {
		return ManifestSources{}, err
	}
	src := ManifestSources{Versions: domain.ManifestSourceVersions{VisualConcept: cv.Version, VisualPlan: pv.Version, Storyboard: sv.Version}}
	if err := json.Unmarshal(cv.Document, &src.Concept); err != nil {
		return ManifestSources{}, fmt.Errorf("đọc ngôn ngữ hình ảnh đã chốt v%d: %w", cv.Version, err)
	}
	if err := json.Unmarshal(sv.Document, &src.Storyboard); err != nil {
		return ManifestSources{}, fmt.Errorf("đọc storyboard đã chốt v%d: %w", sv.Version, err)
	}
	if src.Assets, err = d.rendering.ListAssets(ctx, projectID); err != nil {
		return ManifestSources{}, err
	}
	return src, nil
}

func (d *AssetManifestDesk) load(ctx context.Context, projectID string) (*manifestData, error) {
	src, err := d.Sources(ctx, projectID)
	if err != nil {
		return nil, err
	}
	data := &manifestData{src: src, review: manifestReview{AssetIDs: []string{}, Accepted: map[string]domain.CheckDecision{}},
		revUnit: domain.ReviewUnit{ProjectID: projectID, Kind: UnitKindManifestReview, Key: domain.ReviewUnitKey,
			Status: domain.UnitPending, CreatorFields: []string{}, InputHashes: map[string]string{}}}
	revs, err := d.store.ListUnits(ctx, projectID, UnitKindManifestReview)
	if err != nil {
		return nil, err
	}
	for _, u := range revs {
		if u.Key == domain.ReviewUnitKey {
			data.revUnit = u
		}
	}
	if len(data.revUnit.Content) > 0 && string(data.revUnit.Content) != "{}" {
		if err := json.Unmarshal(data.revUnit.Content, &data.review); err != nil {
			return nil, fmt.Errorf("đọc rà soát asset-manifest đã lưu: %w", err)
		}
		if data.review.Accepted == nil {
			data.review.Accepted = map[string]domain.CheckDecision{}
		}
	}
	data.builtFrom, data.built = domain.ManifestSourcesFromHashes(data.revUnit.InputHashes)
	if !data.built {
		return data, nil
	}
	rows, err := d.store.ListUnits(ctx, projectID, UnitKindManifestAsset)
	if err != nil {
		return nil, err
	}
	byKey := map[string]domain.ReviewUnit{}
	for _, r := range rows {
		byKey[r.Key] = r
	}
	for _, id := range data.review.AssetIDs {
		r, ok := byKey[id]
		if !ok {
			return nil, fmt.Errorf("bản nháp asset-manifest thiếu tài sản %s", id)
		}
		var a domain.ManifestAsset
		if err := json.Unmarshal(r.Content, &a); err != nil {
			return nil, fmt.Errorf("đọc tài sản %s của asset-manifest: %w", id, err)
		}
		data.assets = append(data.assets, a)
	}
	data.refreshRender()
	return data, nil
}

// assetFacts are the video's assets at rendering, by id.
func (src ManifestSources) assetFacts() map[string]domain.ProjectAssetFacts {
	out := map[string]domain.ProjectAssetFacts{}
	for _, a := range src.Assets {
		out[a.AssetID] = domain.ProjectAssetFacts{PaletteTokens: a.PaletteTokens, MustNotImply: a.MustNotImply, CodeVersion: a.Version, Status: a.Status}
	}
	return out
}

// refreshRender sets each draft asset's render to how rendering holds it now: an
// asset is redrawn and approved at step 11 without the storyboard moving on.
func (data *manifestData) refreshRender() {
	facts := data.src.assetFacts()
	for i := range data.assets {
		a := &data.assets[i]
		if f, ok := facts[a.AssetID]; ok {
			a.Render.CodeVersion, a.Render.Status = f.CodeVersion, f.Status
		} else {
			a.Render.CodeVersion, a.Render.Status = 0, domain.ManifestRenderMissing
		}
	}
}

// staleSources names the sources locked again since the draft was built.
func (data *manifestData) staleSources() []string {
	if !data.built {
		return []string{}
	}
	return data.builtFrom.ChangedSources(data.src.Versions)
}

// --- the screen -----------------------------------------------------------------

// ManifestFindingView is one finding as the screen shows it.
type ManifestFindingView struct {
	domain.ManifestFinding
	Label    string `json:"label"`
	Accepted bool   `json:"accepted"`
	Why      string `json:"why"`
}

// ManifestAssetView is one asset of the draft with its code check and findings.
type ManifestAssetView struct {
	domain.ManifestAsset
	Code     *domain.AssetCodeCheck `json:"code"`
	Findings []ManifestFindingView  `json:"findings"`
}

// ManifestState is the whole screen of step 12.
type ManifestState struct {
	// Sources are the locked versions the step reads now.
	Sources domain.ManifestSourceVersions `json:"sources"`
	// Built is false until the manifest is built once; BuiltFrom is what it was
	// built from.
	Built     bool                           `json:"built"`
	BuiltFrom *domain.ManifestSourceVersions `json:"built_from"`
	// Stale is set when a source was locked again after the build;
	// StaleSources names each one with its old and new version.
	Stale         bool                    `json:"stale"`
	StaleSources  []string                `json:"stale_sources"`
	Assets        []ManifestAssetView     `json:"assets"`
	Findings      []ManifestFindingView   `json:"findings"`
	BlockingCount int                     `json:"blocking_count"`
	WarningCount  int                     `json:"warning_count"`
	AcceptedCount int                     `json:"accepted_count"`
	Blockers      []string                `json:"blockers"`
	CanLock       bool                    `json:"can_lock"`
	Versions      []ManifestVersionRecord `json:"versions"`
	LockedVersion int                     `json:"locked_version"`
	NextVersion   int                     `json:"next_version"`
	// LockedStale is set when a source was locked again after the latest locked
	// manifest; LockedStaleSources names each one.
	LockedStale        bool     `json:"locked_stale"`
	LockedStaleSources []string `json:"locked_stale_sources"`

	nothingNew bool
}

// State returns the screen.
func (d *AssetManifestDesk) State(ctx context.Context, projectID string) (*ManifestState, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return d.state(ctx, projectID, data)
}

// findings runs the checks on the draft; nothing is run before the first build.
func (d *AssetManifestDesk) findings(ctx context.Context, projectID string, data *manifestData) ([]domain.ManifestFinding, map[string]domain.AssetCodeCheck, error) {
	codes := map[string]domain.AssetCodeCheck{}
	if !data.built {
		return []domain.ManifestFinding{}, codes, nil
	}
	list, err := d.rendering.AssetCodeCheck(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range list {
		codes[c.AssetID] = c
	}
	return domain.ManifestChecks(data.assets, data.src.Storyboard.Shots, codes, domain.ConceptVisualRuleRefs(data.src.Concept)), codes, nil
}

func (d *AssetManifestDesk) state(ctx context.Context, projectID string, data *manifestData) (*ManifestState, error) {
	st := &ManifestState{Sources: data.src.Versions, Built: data.built, StaleSources: data.staleSources(),
		Assets: []ManifestAssetView{}, Findings: []ManifestFindingView{}, Blockers: []string{}, LockedStaleSources: []string{}}
	if data.built {
		from := data.builtFrom
		st.BuiltFrom = &from
	}
	if data.built {
		for _, g := range d.gates {
			src, ok := g.(ManifestStaleSource)
			if !ok {
				continue
			}
			more, err := src.ManifestStaleReasons(ctx, projectID)
			if err != nil {
				return nil, err
			}
			st.StaleSources = append(st.StaleSources, more...)
		}
	}
	st.Stale = len(st.StaleSources) > 0
	findings, codes, err := d.findings(ctx, projectID, data)
	if err != nil {
		return nil, err
	}
	perAsset := map[string][]ManifestFindingView{}
	for _, f := range findings {
		fv := ManifestFindingView{ManifestFinding: f, Label: domain.ManifestCheckLabels[f.Check]}
		if dec, ok := data.review.Accepted[f.ID]; ok && f.Level == domain.FindingWarning && dec.Fingerprint == domain.Fingerprint(f.Text) {
			fv.Accepted, fv.Why = true, dec.Why
			st.AcceptedCount++
		}
		if f.Level == domain.FindingBlocking {
			st.BlockingCount++
		} else {
			st.WarningCount++
		}
		st.Findings = append(st.Findings, fv)
		perAsset[f.AssetID] = append(perAsset[f.AssetID], fv)
	}
	for _, a := range data.assets {
		av := ManifestAssetView{ManifestAsset: a, Findings: perAsset[a.AssetID]}
		if av.Findings == nil {
			av.Findings = []ManifestFindingView{}
		}
		if c, ok := codes[a.AssetID]; ok {
			c := c
			av.Code = &c
		}
		st.Assets = append(st.Assets, av)
	}

	versions, err := d.store.ManifestVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st.Versions = versions
	if st.Versions == nil {
		st.Versions = []ManifestVersionRecord{}
	}
	st.NextVersion = 1
	var latest *domain.AssetManifest
	if n := len(versions); n > 0 {
		st.LockedVersion = versions[n-1].Version
		st.NextVersion = st.LockedVersion + 1
		rec, err := d.store.ManifestVersion(ctx, projectID, st.LockedVersion)
		if err != nil {
			return nil, err
		}
		var doc domain.AssetManifest
		if err := json.Unmarshal(rec.Document, &doc); err != nil {
			return nil, fmt.Errorf("đọc asset-manifest đã chốt v%d: %w", st.LockedVersion, err)
		}
		latest = &doc
		st.LockedStaleSources = doc.SourceVersions.ChangedSources(data.src.Versions)
		st.LockedStale = len(st.LockedStaleSources) > 0
	}

	switch {
	case !data.built:
		st.Blockers = append(st.Blockers, "Chưa dựng asset-manifest.")
	case st.Stale:
		st.Blockers = append(st.Blockers, "Asset-manifest là bản cũ ("+strings.Join(st.StaleSources, ", ")+"): dựng lại manifest.")
	}
	if st.BlockingCount > 0 {
		st.Blockers = append(st.Blockers, fmt.Sprintf("Còn %d lỗi chặn cần sửa ở bước 11.", st.BlockingCount))
	}
	for _, g := range d.gates {
		more, err := g.ManifestLockBlockers(ctx, projectID)
		if err != nil {
			return nil, err
		}
		st.Blockers = append(st.Blockers, more...)
	}
	if latest != nil && data.built && !st.Stale {
		draft := domain.BuildAssetManifest(projectID, st.NextVersion, time.Time{}, data.src.Versions, data.assets, nil, nil)
		if st.nothingNew = domain.SameManifestContent(*latest, draft); st.nothingNew {
			st.Blockers = append(st.Blockers, fmt.Sprintf("Không có thay đổi so với v%d.", st.LockedVersion))
		}
	}
	st.CanLock = len(st.Blockers) == 0
	return st, nil
}

// --- commands ---------------------------------------------------------------------

// Rebuild builds the draft again from the sources as locked now, with no AI.
// The Creator's accepted warnings are kept; each stays accepted while its text
// is the same.
func (d *AssetManifestDesk) Rebuild(ctx context.Context, projectID string) (*ManifestState, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	assets := domain.BuildManifestAssets(data.src.Storyboard, data.src.assetFacts())
	hashes := data.src.Versions.Hashes()
	ids := make([]string, 0, len(assets))
	for _, a := range assets {
		raw, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		if err := d.store.SaveUnit(ctx, domain.ReviewUnit{ProjectID: projectID, Kind: UnitKindManifestAsset, Key: a.AssetID,
			Status: domain.UnitPending, Content: raw, CreatorFields: []string{}, InputHashes: hashes}); err != nil {
			return nil, err
		}
		ids = append(ids, a.AssetID)
	}
	data.review.AssetIDs = ids
	rev := data.revUnit
	rev.InputHashes = hashes
	if rev.Content, err = json.Marshal(data.review); err != nil {
		return nil, err
	}
	if err := d.store.SaveUnit(ctx, rev); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// AcceptFinding records the Creator's acceptance of a warning. A blocking
// finding is domain.ErrFindingBlocking; an id no finding has now is
// domain.ErrUnknownFinding.
func (d *AssetManifestDesk) AcceptFinding(ctx context.Context, projectID, findingID string) (*ManifestState, error) {
	return d.accept(ctx, projectID, func(findings []domain.ManifestFinding) ([]domain.ManifestFinding, error) {
		for _, f := range findings {
			if f.ID != findingID {
				continue
			}
			if f.Level == domain.FindingBlocking {
				return nil, domain.ErrFindingBlocking
			}
			return []domain.ManifestFinding{f}, nil
		}
		return nil, domain.ErrUnknownFinding
	})
}

// AcceptAllWarnings records the Creator's acceptance of every warning the draft
// has now, in one save. Blocking findings stay open.
func (d *AssetManifestDesk) AcceptAllWarnings(ctx context.Context, projectID string) (*ManifestState, error) {
	return d.accept(ctx, projectID, func(findings []domain.ManifestFinding) ([]domain.ManifestFinding, error) {
		var warnings []domain.ManifestFinding
		for _, f := range findings {
			if f.Level == domain.FindingWarning {
				warnings = append(warnings, f)
			}
		}
		return warnings, nil
	})
}

// accept runs the checks on the built draft and stores an acceptance of each
// warning pick returns, tied to the warning's text as it reads now.
func (d *AssetManifestDesk) accept(ctx context.Context, projectID string, pick func([]domain.ManifestFinding) ([]domain.ManifestFinding, error)) (*ManifestState, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !data.built {
		return nil, domain.ErrManifestNotBuilt
	}
	findings, _, err := d.findings(ctx, projectID, data)
	if err != nil {
		return nil, err
	}
	picked, err := pick(findings)
	if err != nil {
		return nil, err
	}
	for _, f := range picked {
		data.review.Accepted[f.ID] = domain.CheckDecision{Fingerprint: domain.Fingerprint(f.Text)}
	}
	rev := data.revUnit
	if rev.Content, err = json.Marshal(data.review); err != nil {
		return nil, err
	}
	if err := d.store.SaveUnit(ctx, rev); err != nil {
		return nil, err
	}
	return d.state(ctx, projectID, data)
}

// Lock freezes the draft into a new locked version. It is domain.ErrLockNotReady,
// naming every reason, while the draft is missing or stale, a blocking finding
// is open or a lock gate refuses; domain.ErrNothingToLock when the draft is the
// latest locked version.
func (d *AssetManifestDesk) Lock(ctx context.Context, projectID, note string) (*ManifestState, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st, err := d.state(ctx, projectID, data)
	if err != nil {
		return nil, err
	}
	if !st.CanLock {
		if st.nothingNew && len(st.Blockers) == 1 {
			return nil, domain.ErrNothingToLock
		}
		return nil, fmt.Errorf("%w: %s", domain.ErrLockNotReady, strings.Join(st.Blockers, " "))
	}
	note = strings.TrimSpace(note)
	if r := []rune(note); len(r) > MaxLockNoteRunes {
		note = string(r[:MaxLockNoteRunes])
	}
	if note == "" {
		note = "Chốt lần đầu"
		if st.LockedVersion > 0 {
			note = fmt.Sprintf("Chốt lại từ storyboard v%d", data.src.Versions.Storyboard)
		}
	}
	findings := make([]domain.ManifestFinding, 0, len(st.Findings))
	for _, f := range st.Findings {
		findings = append(findings, f.ManifestFinding)
	}
	lockedAt := d.now().UTC()
	doc := domain.BuildAssetManifest(projectID, st.NextVersion, lockedAt, data.src.Versions, data.assets, data.review.Accepted, findings)
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	v := data.src.Versions
	if err := d.store.InsertManifestVersion(ctx, ManifestVersionRecord{ProjectID: projectID, Version: st.NextVersion,
		ConceptVersion: v.VisualConcept, PlanVersion: v.VisualPlan, StoryboardVersion: v.Storyboard,
		Document: raw, Note: note, LockedAt: lockedAt}); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Version returns a locked version with its document.
func (d *AssetManifestDesk) Version(ctx context.Context, projectID string, version int) (ManifestVersionRecord, error) {
	if strings.TrimSpace(projectID) == "" {
		return ManifestVersionRecord{}, ErrNoProjectID
	}
	return d.store.ManifestVersion(ctx, projectID, version)
}

// LatestDocument returns the latest locked manifest document for a later step,
// or domain.ErrNoVersion.
func (d *AssetManifestDesk) LatestDocument(ctx context.Context, projectID string) (json.RawMessage, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	versions, err := d.store.ManifestVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, domain.ErrNoVersion
	}
	v, err := d.store.ManifestVersion(ctx, projectID, versions[len(versions)-1].Version)
	if err != nil {
		return nil, err
	}
	return v.Document, nil
}
