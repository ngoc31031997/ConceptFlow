package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// fakeProductionStore keeps step 15's rows and the locked inputs it reads in memory.
type fakeProductionStore struct {
	concept   domain.Document
	manifests []domain.AssetManifest
	motions   []domain.MotionSpec
	reviews   []domain.AnimaticReview
	rows      []AssetProductionRecord
	lockErr   error
}

func cloneProduction(r AssetProductionRecord) AssetProductionRecord {
	raw, _ := json.Marshal(r)
	var out AssetProductionRecord
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *fakeProductionStore) Version(_ context.Context, _ string, n int) (VersionRecord, error) {
	if n != s.concept.Version {
		return VersionRecord{}, domain.ErrNoVersion
	}
	raw, _ := json.Marshal(s.concept)
	return VersionRecord{Version: n, Document: raw}, nil
}
func (s *fakeProductionStore) ManifestVersions(context.Context, string) ([]ManifestVersionRecord, error) {
	out := []ManifestVersionRecord{}
	for _, m := range s.manifests {
		out = append(out, ManifestVersionRecord{Version: m.Version})
	}
	return out, nil
}
func (s *fakeProductionStore) ManifestVersion(_ context.Context, _ string, n int) (ManifestVersionRecord, error) {
	for _, m := range s.manifests {
		if m.Version == n {
			raw, _ := json.Marshal(m)
			return ManifestVersionRecord{Version: n, Document: raw}, nil
		}
	}
	return ManifestVersionRecord{}, domain.ErrNoVersion
}
func (s *fakeProductionStore) MotionVersions(context.Context, string) ([]MotionRecord, error) {
	out := []MotionRecord{}
	for _, m := range s.motions {
		out = append(out, MotionRecord{Version: m.Version})
	}
	return out, nil
}
func (s *fakeProductionStore) MotionVersion(_ context.Context, _ string, n int) (MotionRecord, error) {
	for _, m := range s.motions {
		if m.Version == n {
			return MotionRecord{Version: n, Doc: m}, nil
		}
	}
	return MotionRecord{}, domain.ErrNoVersion
}
func (s *fakeProductionStore) AnimaticVersions(context.Context, string) ([]AnimaticRecord, error) {
	out := []AnimaticRecord{}
	for _, r := range s.reviews {
		out = append(out, AnimaticRecord{Version: r.Version})
	}
	return out, nil
}
func (s *fakeProductionStore) AnimaticVersion(_ context.Context, _ string, n int) (AnimaticRecord, error) {
	for _, r := range s.reviews {
		if r.Version == n {
			return AnimaticRecord{Version: n, Doc: r}, nil
		}
	}
	return AnimaticRecord{}, domain.ErrNoVersion
}
func (s *fakeProductionStore) ProductionDraft(context.Context, string) (AssetProductionRecord, error) {
	for _, r := range s.rows {
		if r.Status == AssetProductionRowDraft {
			return cloneProduction(r), nil
		}
	}
	return AssetProductionRecord{}, domain.ErrProductionNoDraft
}
func (s *fakeProductionStore) ProductionVersions(context.Context, string) ([]AssetProductionRecord, error) {
	out := []AssetProductionRecord{}
	for _, r := range s.rows {
		if r.Status == AssetProductionRowLocked {
			out = append(out, AssetProductionRecord{Version: r.Version, Note: r.Note, LockedAt: r.LockedAt})
		}
	}
	return out, nil
}
func (s *fakeProductionStore) ProductionVersion(_ context.Context, _ string, n int) (AssetProductionRecord, error) {
	for _, r := range s.rows {
		if r.Status == AssetProductionRowLocked && r.Version == n {
			return cloneProduction(r), nil
		}
	}
	return AssetProductionRecord{}, domain.ErrNoVersion
}
func (s *fakeProductionStore) InsertProductionDraft(_ context.Context, rec AssetProductionRecord) error {
	for _, r := range s.rows {
		if r.Status == AssetProductionRowDraft || r.Version == rec.Version {
			return domain.ErrProductionDraftExists
		}
	}
	rec.Status, rec.Revision = AssetProductionRowDraft, 0
	s.rows = append(s.rows, cloneProduction(rec))
	return nil
}
func (s *fakeProductionStore) SaveProductionDraft(_ context.Context, rec AssetProductionRecord) error {
	for i, r := range s.rows {
		if r.Status == AssetProductionRowDraft && r.Revision == rec.Revision {
			rec.Status, rec.Revision = AssetProductionRowDraft, r.Revision+1
			s.rows[i] = cloneProduction(rec)
			return nil
		}
	}
	return domain.ErrProductionDraftChanged
}
func (s *fakeProductionStore) LockProductionDraft(_ context.Context, rec AssetProductionRecord) error {
	if s.lockErr != nil {
		return s.lockErr
	}
	for i, r := range s.rows {
		if r.Status == AssetProductionRowDraft && r.Revision == rec.Revision {
			rec.Status, rec.Revision = AssetProductionRowLocked, r.Revision+1
			s.rows[i] = cloneProduction(rec)
			return nil
		}
	}
	return domain.ErrProductionDraftChanged
}

func (s *fakeProductionStore) locked() int {
	n := 0
	for _, r := range s.rows {
		if r.Status == AssetProductionRowLocked {
			n++
		}
	}
	return n
}

// fakeProductionRendering answers from a map of asset results and records snapshots.
type fakeProductionRendering struct {
	storyboard  domain.StoryboardDocument
	results     map[string]domain.ProductionCheckResult
	snapshotErr error
	snapshots   []int
	kits        []json.RawMessage
}

func (f *fakeProductionRendering) StoryboardVersion(_ context.Context, _ string, n int) (StoryboardVersionRecord, error) {
	raw, _ := json.Marshal(f.storyboard)
	return StoryboardVersionRecord{Version: n, Document: raw}, nil
}
func (f *fakeProductionRendering) ProductionCheck(_ context.Context, _ string, req []domain.ProductionCheckRequest, kit json.RawMessage) ([]domain.ProductionCheckResult, error) {
	f.kits = append(f.kits, kit)
	out := []domain.ProductionCheckResult{}
	for _, r := range req {
		if res, ok := f.results[r.AssetID]; ok {
			out = append(out, res)
		} else {
			out = append(out, domain.ProductionCheckResult{AssetID: r.AssetID})
		}
	}
	return out, nil
}
func (f *fakeProductionRendering) SnapshotAssets(_ context.Context, _ string, n int, assets []AssetSnapshotItem) ([]AssetSnapshotFile, error) {
	if f.snapshotErr != nil {
		return nil, f.snapshotErr
	}
	f.snapshots = append(f.snapshots, n)
	out := []AssetSnapshotFile{}
	for _, a := range assets {
		out = append(out, AssetSnapshotFile{AssetID: a.AssetID, FilePath: domain.AssetProductionFilePath(n, a.AssetID),
			PreviewPath: domain.AssetProductionPreviewPath(n, a.AssetID)})
	}
	return out, nil
}
func (f *fakeProductionRendering) AssetPreview(context.Context, string, string) ([]byte, error) {
	return []byte("png"), nil
}
func (f *fakeProductionRendering) AssetCode(_ context.Context, _ string, id string) (AssetCode, error) {
	return AssetCode{AssetID: id, Version: f.results[id].Version, Code: "<Part name=\"body\"/>"}, nil
}

func productionDesk(decision string) (*AssetProductionDesk, *fakeProductionStore, *fakeProductionRendering) {
	store := &fakeProductionStore{
		concept: domain.Document{Version: 1, ColorSystem: domain.ColorSystem{Palette: []domain.Swatch{{Token: "ink"}}}},
		manifests: []domain.AssetManifest{{Version: 2, SourceVersions: domain.ManifestSourceVersions{VisualConcept: 1},
			Assets: []domain.ManifestAsset{
				{AssetID: "AST-A-001", Name: "A", PaletteTokens: []string{"ink"}, Parts: []domain.ManifestPart{{Name: "body"}},
					Render: domain.ManifestRender{CodeVersion: 2}},
				{AssetID: "AST-B-001", Name: "B", Render: domain.ManifestRender{CodeVersion: 1}},
			}}},
		motions: []domain.MotionSpec{{Version: 3, SourceVersions: domain.MotionSourceVersions{Storyboard: 4},
			Shots: []domain.MotionShot{{ShotID: "SH-001", Actions: []domain.MotionAction{
				{TargetAssetID: "AST-A-001"}, {TargetAssetID: "AST-B-001"}}}}}},
		reviews: []domain.AnimaticReview{{Version: 1, Decision: &decision, SourceVersions: domain.AnimaticSourceVersions{MotionSpec: 3}}},
	}
	rend := &fakeProductionRendering{results: map[string]domain.ProductionCheckResult{
		"AST-A-001": {AssetID: "AST-A-001", Found: true, Version: 2, AssetStatus: domain.RenderAssetApproved, CodeStatus: "ok"},
		"AST-B-001": {AssetID: "AST-B-001", Found: true, Version: 1, AssetStatus: domain.RenderAssetApproved, CodeStatus: "ok"},
	}}
	d := NewAssetProductionDesk(store, rend, fakeKits{})
	d.now = func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) }
	return d, store, rend
}

func TestAssetProductionGateNeedsApprovedAnimaticOfLatestMotion(t *testing.T) {
	ctx := context.Background()
	d, _, _ := productionDesk(domain.AnimaticRevise)
	if _, err := d.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimaticNotApproved) {
		t.Fatalf("revise decision: want ErrAnimaticNotApproved, got %v", err)
	}
	d, store, _ := productionDesk(domain.AnimaticApprove)
	store.motions = append(store.motions, domain.MotionSpec{Version: 4, SourceVersions: domain.MotionSourceVersions{Storyboard: 4}})
	if _, err := d.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimaticNotApproved) {
		t.Fatalf("animatic pins an older motion-spec: want ErrAnimaticNotApproved, got %v", err)
	}
	d, store, _ = productionDesk(domain.AnimaticApprove)
	store.reviews = nil
	var missing *domain.ProductionInputsMissingError
	if _, err := d.Refresh(ctx, "p1"); !errors.As(err, &missing) || missing.Missing[0] != domain.APInputAnimaticReview {
		t.Fatalf("no animatic-review: want inputs missing, got %v", err)
	}
	st, err := d.State(ctx, "p1")
	if err != nil || st.CanRun || st.Status != ProductionStatusEmpty || st.Inputs[4].State != ProductionInputMissing {
		t.Fatalf("screen without animatic-review: %+v, %v", st, err)
	}
}

func TestAssetProductionRefreshCreatesDraftAndKeepsCompletions(t *testing.T) {
	ctx := context.Background()
	d, store, _ := productionDesk(domain.AnimaticApprove)
	st, err := d.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != ProductionStatusDraft || st.Version != 1 || st.Total != 2 || !st.CanRun {
		t.Fatalf("new draft screen: %+v", st)
	}
	want := domain.AssetProductionSourceVersions{AssetManifest: 2, MotionSpec: 3, VisualConcept: 1, Storyboard: 4, AnimaticReview: 1}
	if store.rows[0].InputRefs != want {
		t.Fatalf("pinned refs = %+v, want %+v", store.rows[0].InputRefs, want)
	}
	if _, err := d.Complete(ctx, "p1", "AST-A-001", 2, "ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Complete(ctx, "p1", "AST-B-001", 1, ""); err != nil {
		t.Fatal(err)
	}
	// A new manifest drops AST-B-001: refresh keeps only AST-A-001's completion.
	m := store.manifests[0]
	m.Version, m.Assets = 3, m.Assets[:1]
	store.manifests = append(store.manifests, m)
	st, err = d.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Total != 1 || st.CompletedCount != 1 || st.Assets[0].Completion == nil || st.Assets[0].Completion.Note != "ok" {
		t.Fatalf("refresh did not keep the remaining completion: %+v", st.Assets)
	}
	if len(store.rows[0].Draft.Assets) != 1 {
		t.Fatalf("draft still holds a dropped asset: %+v", store.rows[0].Draft)
	}
}

func TestAssetProductionCompleteRefusals(t *testing.T) {
	ctx := context.Background()
	d, store, rend := productionDesk(domain.AnimaticApprove)
	if _, err := d.Complete(ctx, "p1", "AST-A-001", 2, ""); !errors.Is(err, domain.ErrProductionNoDraft) {
		t.Fatalf("no draft: want ErrProductionNoDraft, got %v", err)
	}
	if _, err := d.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Complete(ctx, "p1", "AST-X-001", 1, ""); !errors.Is(err, domain.ErrUnknownProductionAsset) {
		t.Fatalf("unknown asset: got %v", err)
	}
	var changed *AssetChangedError
	if _, err := d.Complete(ctx, "p1", "AST-A-001", 1, ""); !errors.As(err, &changed) || changed.Assets[0].Actual != 2 {
		t.Fatalf("stale version: want AssetChangedError, got %v", err)
	}
	rend.results["AST-A-001"] = domain.ProductionCheckResult{AssetID: "AST-A-001", Found: true, Version: 2,
		AssetStatus: domain.RenderAssetApproved, CodeStatus: "has_errors", PartsMissing: []string{"body"}}
	if _, err := d.Complete(ctx, "p1", "AST-A-001", 2, ""); !errors.Is(err, domain.ErrAssetHasErrors) {
		t.Fatalf("asset with errors: want ErrAssetHasErrors, got %v", err)
	}
	if _, err := d.Uncomplete(ctx, "p1", "AST-X-001"); !errors.Is(err, domain.ErrUnknownProductionAsset) {
		t.Fatalf("uncomplete unknown asset: got %v", err)
	}
	store.rows[0].Revision = 7
	st, err := d.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	store.rows[0].Revision = 8
	if err := d.setCompletion(ctx, st, "AST-B-001", nil); !errors.Is(err, domain.ErrProductionDraftChanged) {
		t.Fatalf("write over a newer draft: want ErrProductionDraftChanged, got %v", err)
	}
}

func TestAssetProductionFixStep(t *testing.T) {
	ctx := context.Background()
	d, _, rend := productionDesk(domain.AnimaticApprove)
	if _, err := d.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	rend.results["AST-A-001"] = domain.ProductionCheckResult{AssetID: "AST-A-001", Found: true, Version: 3,
		AssetStatus: domain.RenderAssetApproved, CodeStatus: "ok"}
	rend.results["AST-B-001"] = domain.ProductionCheckResult{AssetID: "AST-B-001", Found: true, Version: 1,
		AssetStatus: domain.RenderAssetApproved, CodeStatus: "has_errors", StyleErrors: []string{"nét quá mảnh"}}
	st, err := d.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Assets[0].FixStep != ProductionFixManifest || st.Assets[1].FixStep != ProductionFixRedraw {
		t.Fatalf("fix steps = %d, %d", st.Assets[0].FixStep, st.Assets[1].FixStep)
	}
	if len(st.Assets[0].ChecksItems) == 0 || st.Assets[0].PreviewURL != "/v1/projects/p1/asset-production/assets/AST-A-001/preview" {
		t.Fatalf("asset card: %+v", st.Assets[0])
	}
}

func TestAssetProductionLockUnlockAndNothingChanged(t *testing.T) {
	ctx := context.Background()
	d, store, rend := productionDesk(domain.AnimaticApprove)
	if _, err := d.Lock(ctx, "p1", ""); !errors.Is(err, domain.ErrProductionNoDraft) {
		t.Fatalf("lock with no draft: got %v", err)
	}
	if _, err := d.Unlock(ctx, "p1"); !errors.Is(err, domain.ErrProductionNotLocked) {
		t.Fatalf("unlock with nothing locked: got %v", err)
	}
	if _, err := d.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	var blocked *domain.ProductionLockError
	if _, err := d.Lock(ctx, "p1", ""); !errors.As(err, &blocked) || len(blocked.Blockers) == 0 {
		t.Fatalf("lock with assets not done: want ProductionLockError, got %v", err)
	}
	if len(rend.snapshots) != 0 {
		t.Fatal("a refused lock asked for a snapshot")
	}
	for id, v := range map[string]int{"AST-A-001": 2, "AST-B-001": 1} {
		if _, err := d.Complete(ctx, "p1", id, v, ""); err != nil {
			t.Fatal(err)
		}
	}
	rend.snapshotErr = &AssetChangedError{Assets: []AssetVersionMismatch{{AssetID: "AST-A-001", Expected: 2, Actual: 3}}}
	var changed *AssetChangedError
	if _, err := d.Lock(ctx, "p1", ""); !errors.As(err, &changed) || store.locked() != 0 {
		t.Fatalf("snapshot refused: want AssetChangedError and no locked row, got %v (%d locked)", err, store.locked())
	}
	rend.snapshotErr = nil
	store.lockErr = errors.New("db down")
	if _, err := d.Lock(ctx, "p1", ""); err == nil || store.locked() != 0 {
		t.Fatalf("failed write must leave no locked row: %v", err)
	}
	store.lockErr = nil
	st, err := d.Lock(ctx, "p1", "xong")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != ProductionStatusLocked || st.LockedVersion != 1 || len(st.Versions) != 1 {
		t.Fatalf("locked screen: %+v", st)
	}
	doc, err := d.Document(ctx, "p1", 0, false)
	if err != nil || doc.Status != domain.AssetProductionLocked || doc.Assets[0].FilePath != "asset-production/v1/AST-A-001.tsx" || doc.Review.ApprovedAt == nil {
		t.Fatalf("locked document: %+v, %v", doc, err)
	}
	if _, err := d.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrProductionLocked) {
		t.Fatalf("refresh while locked: got %v", err)
	}
	if _, err := d.Document(ctx, "p1", 0, true); !errors.Is(err, domain.ErrNoVersion) {
		t.Fatalf("draft export with no draft: got %v", err)
	}
	st, err = d.Unlock(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != ProductionStatusDraft || st.Version != 2 || st.CompletedCount != 2 || st.Assets[0].FilePath != "" {
		t.Fatalf("unlocked draft: %+v", st)
	}
	if _, err := d.Unlock(ctx, "p1"); !errors.Is(err, domain.ErrProductionDraftExists) {
		t.Fatalf("second unlock: got %v", err)
	}
	if _, err := d.Lock(ctx, "p1", ""); !errors.Is(err, domain.ErrNothingToLock) {
		t.Fatalf("lock with nothing changed: want ErrNothingToLock, got %v", err)
	}
	draft, err := d.Document(ctx, "p1", 0, true)
	if err != nil || draft.Version != 2 || draft.Status != domain.AssetProductionInProgress {
		t.Fatalf("draft export: %+v, %v", draft, err)
	}
	if v, err := d.Version(ctx, "p1", 1); err != nil || v.Note != "xong" {
		t.Fatalf("version 1: %+v, %v", v, err)
	}
	if _, err := d.Version(ctx, "p1", 9); !errors.Is(err, domain.ErrNoVersion) {
		t.Fatalf("unknown version: got %v", err)
	}
}

func TestAssetProductionOldManifestOnlyWarnsAboutMissingSpecAndLocks(t *testing.T) {
	ctx := context.Background()
	d, _, _ := productionDesk(domain.AnimaticApprove)
	st, err := d.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	spec := 0
	for _, c := range st.Checks {
		if c.Code == domain.APSpec {
			spec++
			if c.Level != domain.AssetProductionLevelWarn {
				t.Errorf("a missing spec field is a warning: %+v", c)
			}
		}
	}
	if spec != 2 || st.ErrorCount != 1 {
		t.Fatalf("a manifest locked before the new fields warns once per asset and only AP-NOT-DONE is an error: %+v", st.Checks)
	}
	for id, v := range map[string]int{"AST-A-001": 2, "AST-B-001": 1} {
		if _, err := d.Complete(ctx, "p1", id, v, ""); err != nil {
			t.Fatalf("a spec warning does not stop %s from being done: %v", id, err)
		}
	}
	if _, err := d.Lock(ctx, "p1", ""); err != nil {
		t.Fatalf("spec warnings do not stop the lock: %v", err)
	}
}

func TestAssetProductionOwnBackgroundWarnsAtStep11AndStillLocks(t *testing.T) {
	ctx := context.Background()
	d, _, rend := productionDesk(domain.AnimaticApprove)
	cov := 0.94
	a := rend.results["AST-A-001"]
	a.OwnBackground, a.Coverage = true, &cov
	rend.results["AST-A-001"] = a
	st, err := d.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(rend.kits) == 0 || !strings.Contains(string(rend.kits[0]), `"ink":"#101010"`) {
		t.Fatalf("the video's kit must be sent to rendering: %q", rend.kits)
	}
	found := 0
	for _, c := range st.Checks {
		if c.Code != domain.APOwnBackground {
			continue
		}
		found++
		if c.Level != domain.AssetProductionLevelWarn || c.AssetID != "AST-A-001" || !strings.Contains(c.Text, "94%") {
			t.Errorf("own background is a warning naming the share: %+v", c)
		}
	}
	if found != 1 {
		t.Fatalf("want one AP-OWN-BACKGROUND item, got %d: %+v", found, st.Checks)
	}
	if got := productionFixStep(domain.AssetCheckItems(st.Checks, "AST-A-001"), false); got != ProductionFixRedraw {
		t.Errorf("an asset with only this warning and others is fixed at step 11, got %d", got)
	}
	for id, v := range map[string]int{"AST-A-001": 2, "AST-B-001": 1} {
		if _, err := d.Complete(ctx, "p1", id, v, ""); err != nil {
			t.Fatalf("the warning does not stop %s from being done: %v", id, err)
		}
	}
	if _, err := d.Lock(ctx, "p1", ""); err != nil {
		t.Fatalf("the warning does not stop the lock: %v", err)
	}
}

func TestAssetProductionOwnBackgroundNotMeasuredGivesNoItem(t *testing.T) {
	d, _, rend := productionDesk(domain.AnimaticApprove)
	a := rend.results["AST-A-001"]
	a.OwnBackground = true // coverage nil: rendering did not measure it
	rend.results["AST-A-001"] = a
	st, err := d.Refresh(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Checks {
		if c.Code == domain.APOwnBackground {
			t.Fatalf("an asset not measured has no item: %+v", c)
		}
	}
}

func TestAssetProductionWithoutKitStillChecksCode(t *testing.T) {
	d, _, rend := productionDesk(domain.AnimaticApprove)
	d.kits = fakeKits{err: ErrReferenceKitMissing}
	if _, err := d.Refresh(context.Background(), "p1"); err != nil {
		t.Fatalf("a video with no kit is still checked: %v", err)
	}
	if len(rend.kits) == 0 || len(rend.kits[0]) != 0 {
		t.Fatalf("no kit is sent when the video has none: %q", rend.kits)
	}
}
