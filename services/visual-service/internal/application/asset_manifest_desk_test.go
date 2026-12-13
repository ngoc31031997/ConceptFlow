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

// manifestFakeStore keeps review units and locked manifests in memory.
type manifestFakeStore struct {
	units    map[string]domain.ReviewUnit
	concept  int
	plan     int
	versions []ManifestVersionRecord
}

func newManifestFakeStore() *manifestFakeStore {
	return &manifestFakeStore{units: map[string]domain.ReviewUnit{}, concept: 1, plan: 1}
}

func (s *manifestFakeStore) ListUnits(_ context.Context, projectID, kind string) ([]domain.ReviewUnit, error) {
	var out []domain.ReviewUnit
	for _, u := range s.units {
		if u.ProjectID == projectID && u.Kind == kind {
			out = append(out, u)
		}
	}
	return out, nil
}

func (s *manifestFakeStore) SaveUnit(_ context.Context, u domain.ReviewUnit) error {
	s.units[u.ProjectID+"/"+u.Kind+"/"+u.Key] = u
	return nil
}

func (s *manifestFakeStore) LatestConceptVersion(context.Context, string) (VersionRecord, error) {
	doc := `{"color_system":{"palette":[{"token":"steel"}]},"visual_language":{"shape_rules":["round"]}}`
	return VersionRecord{Version: s.concept, Document: json.RawMessage(doc)}, nil
}

func (s *manifestFakeStore) LatestPlanVersion(context.Context, string) (PlanVersionRecord, error) {
	return PlanVersionRecord{Version: s.plan, Document: json.RawMessage(`{}`)}, nil
}

func (s *manifestFakeStore) ManifestVersions(context.Context, string) ([]ManifestVersionRecord, error) {
	out := []ManifestVersionRecord{}
	for _, v := range s.versions {
		v.Document = nil
		out = append(out, v)
	}
	return out, nil
}

func (s *manifestFakeStore) ManifestVersion(_ context.Context, _ string, version int) (ManifestVersionRecord, error) {
	for _, v := range s.versions {
		if v.Version == version {
			return v, nil
		}
	}
	return ManifestVersionRecord{}, domain.ErrNoVersion
}

func (s *manifestFakeStore) InsertManifestVersion(_ context.Context, v ManifestVersionRecord) error {
	s.versions = append(s.versions, v)
	return nil
}

// manifestFakeRendering answers as rendering would, from fixed data.
type manifestFakeRendering struct {
	storyboard *StoryboardVersionRecord
	assets     []ProjectAsset
	codes      []domain.AssetCodeCheck
}

func (r *manifestFakeRendering) ListAssets(context.Context, string) ([]ProjectAsset, error) {
	return r.assets, nil
}

func (r *manifestFakeRendering) LatestStoryboard(context.Context, string) (StoryboardVersionRecord, error) {
	if r.storyboard == nil {
		return StoryboardVersionRecord{}, domain.ErrNoVersion
	}
	return *r.storyboard, nil
}

func (r *manifestFakeRendering) AssetCodeCheck(context.Context, string) ([]domain.AssetCodeCheck, error) {
	return r.codes, nil
}

const manifestProject = "p-manifest"

// storyboardV2 is a locked 2.0 storyboard: a machine with two states and a key
// attached to it; SH-001 shows the machine idle, SH-002 asks for a state the key
// lacks.
const storyboardV2 = `{"schema_version":"2.0","assets":[
 {"asset_id":"AST-MACHINE-001","name":"Machine","kind":"prop","group":"prop","type":"device","tier":"hero",
  "visual_rule_refs":["visual_language.shape_rules"],
  "states":[{"state_id":"idle","description":"đứng yên"},{"state_id":"panel_open","description":"mở nắp"}],
  "articulation":[{"part":"gear","pivot":"center"}]},
 {"asset_id":"AST-KEY-002","name":"Key","kind":"prop","group":"prop","type":"tool","parent_asset_id":"AST-MACHINE-001",
  "visual_rule_refs":["color_system.palette"],"states":[{"state_id":"inserted","description":"cắm trong khe"}]}],
 "shots":[
 {"shot_id":"SH-001","unit_id":"VP-001","asset_refs":[{"asset_id":"AST-MACHINE-001","state":""}],"notes":[]},
 {"shot_id":"SH-002","unit_id":"VP-002","asset_refs":[{"asset_id":"AST-KEY-002","state":"inserted"},{"asset_id":"AST-MACHINE-001","state":"idle"}],
  "notes":["AST-KEY-002 cần trạng thái turned, đang dùng trạng thái inserted thay"]}]}`

// storyboardV1 is a storyboard locked before 2.0: plain asset ids as refs and
// assets with no type or states.
const storyboardV1 = `{"schema_version":"1.0","assets":[{"asset_id":"AST-TUBE-001","name":"Tube","kind":"prop","tier":"hero"}],
 "shots":[{"shot_id":"SH-001","unit_id":"VP-001","asset_refs":["AST-TUBE-001"],"notes":[]}]}`

func approvedAsset(id string, version int) ProjectAsset {
	return ProjectAsset{StoryboardAsset: domain.StoryboardAsset{AssetID: id, Version: version, Status: domain.AssetApproved,
		PaletteTokens: []string{"steel"}, MustNotImply: []string{"weapon"}}}
}

func newManifestFixture(doc string) (*AssetManifestDesk, *manifestFakeStore, *manifestFakeRendering) {
	store := newManifestFakeStore()
	rend := &manifestFakeRendering{
		storyboard: &StoryboardVersionRecord{Version: 1, Document: json.RawMessage(doc)},
		assets:     []ProjectAsset{approvedAsset("AST-MACHINE-001", 3), approvedAsset("AST-KEY-002", 1)},
		codes: []domain.AssetCodeCheck{
			{AssetID: "AST-MACHINE-001", Status: domain.CodeOK, Parts: domain.CodeCount{Found: 1, Required: 1}, States: domain.CodeCount{Found: 2, Required: 2}},
			{AssetID: "AST-KEY-002", Status: domain.CodeOK, States: domain.CodeCount{Found: 1, Required: 1}},
		},
	}
	desk := NewAssetManifestDesk(store, rend)
	desk.now = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }
	return desk, store, rend
}

func findingIDs(st *ManifestState) map[string]ManifestFindingView {
	out := map[string]ManifestFindingView{}
	for _, f := range st.Findings {
		out[f.ID] = f
	}
	return out
}

func TestRebuildCompilesAssetsFromTheLockedStoryboard(t *testing.T) {
	desk, _, _ := newManifestFixture(storyboardV2)
	ctx := context.Background()
	st, err := desk.State(ctx, manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	if st.Built || st.CanLock {
		t.Fatalf("before the first build the manifest is not built and cannot lock: %+v", st)
	}
	if st, err = desk.Rebuild(ctx, manifestProject); err != nil {
		t.Fatal(err)
	}
	if !st.Built || len(st.Assets) != 2 {
		t.Fatalf("the build holds both storyboard assets: %+v", st)
	}
	m := st.Assets[0]
	if m.AssetID != "AST-MACHINE-001" || m.Type != "device" || m.Render.Format != "tsx-kit" || m.Render.CodeVersion != 3 || m.Render.Status != domain.AssetApproved {
		t.Errorf("asset header and render: %+v", m.ManifestAsset)
	}
	if len(m.Parts) != 1 || m.Parts[0].Name != "gear" || m.Parts[0].Pivot != "center" {
		t.Errorf("parts come from the articulation with their pivots: %+v", m.Parts)
	}
	if len(m.PaletteTokens) != 1 || m.PaletteTokens[0] != "steel" || len(m.MustNotImply) != 1 {
		t.Errorf("palette and must_not_imply come from rendering's assets: %+v", m.ManifestAsset)
	}
	if got := m.States[0].UsedByShots; len(got) != 2 || got[0] != "SH-001" || got[1] != "SH-002" {
		t.Errorf("a shot naming no state uses the first state: idle used by %v", got)
	}
	if len(m.UsedBy) != 2 || m.UsedBy[0] != (domain.ManifestUse{ShotID: "SH-001", UnitID: "VP-001", State: "idle"}) {
		t.Errorf("used_by: %+v", m.UsedBy)
	}
	if m.Code == nil || m.Code.Parts.Required != 1 {
		t.Errorf("the asset carries rendering's code check: %+v", m.Code)
	}
	if st.BuiltFrom == nil || *st.BuiltFrom != (domain.ManifestSourceVersions{VisualConcept: 1, VisualPlan: 1, Storyboard: 1}) {
		t.Errorf("built_from: %+v", st.BuiltFrom)
	}
	f := findingIDs(st)
	if _, ok := f["state_unused:AST-MACHINE-001:panel_open"]; !ok {
		t.Errorf("a state no shot uses is a warning: %+v", st.Findings)
	}
	if g, ok := f["shot_state_missing:AST-KEY-002:SH-002"]; !ok || g.Level != domain.FindingWarning {
		t.Errorf("a shot note asking for a missing state is a warning: %+v", st.Findings)
	}
	if st.BlockingCount != 0 || !st.CanLock {
		t.Errorf("warnings alone do not stop the lock: %+v", st.Blockers)
	}
}

func TestLockIsRefusedWhileABlockingFindingIsOpen(t *testing.T) {
	desk, store, rend := newManifestFixture(storyboardV2)
	ctx := context.Background()
	rend.codes[0] = domain.AssetCodeCheck{AssetID: "AST-MACHINE-001", Status: domain.CodeOK,
		Parts: domain.CodeCount{Found: 1, Required: 1}, States: domain.CodeCount{Found: 1, Required: 2}}
	rend.assets[1].Status = domain.AssetDrawn
	st, err := desk.Rebuild(ctx, manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	f := findingIDs(st)
	if g := f["code_incomplete:AST-MACHINE-001"]; g.Level != domain.FindingBlocking || !strings.Contains(g.Text, "nhánh trạng thái 1/2") {
		t.Errorf("code missing a state branch is blocking: %+v", st.Findings)
	}
	if g := f["drawing_not_approved:AST-KEY-002"]; g.Level != domain.FindingBlocking {
		t.Errorf("an unapproved drawing is blocking: %+v", st.Findings)
	}
	if _, err := desk.AcceptFinding(ctx, manifestProject, "code_incomplete:AST-MACHINE-001"); !errors.Is(err, domain.ErrFindingBlocking) {
		t.Errorf("a blocking finding cannot be accepted, got %v", err)
	}
	if _, err := desk.Lock(ctx, manifestProject, ""); !errors.Is(err, domain.ErrLockNotReady) {
		t.Fatalf("lock with blocking findings: want ErrLockNotReady, got %v", err)
	}
	if len(store.versions) != 0 {
		t.Fatalf("a refused lock stores nothing")
	}
}

func TestLockAcceptedWarningsAndRefuseTheSameAgain(t *testing.T) {
	desk, store, _ := newManifestFixture(storyboardV2)
	ctx := context.Background()
	if _, err := desk.Rebuild(ctx, manifestProject); err != nil {
		t.Fatal(err)
	}
	st, err := desk.AcceptFinding(ctx, manifestProject, "state_unused:AST-MACHINE-001:panel_open")
	if err != nil {
		t.Fatal(err)
	}
	if f := findingIDs(st)["state_unused:AST-MACHINE-001:panel_open"]; !f.Accepted {
		t.Errorf("the warning reads as accepted: %+v", f)
	}
	if st, err = desk.Lock(ctx, manifestProject, ""); err != nil {
		t.Fatal(err)
	}
	if st.LockedVersion != 1 || len(store.versions) != 1 || store.versions[0].StoryboardVersion != 1 {
		t.Fatalf("lock stores v1: %+v", store.versions)
	}
	var doc domain.AssetManifest
	if err := json.Unmarshal(store.versions[0].Document, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != domain.ManifestSchemaVersion || doc.DocumentID != "asset-manifest-v1" || doc.Status != "locked" || len(doc.Assets) != 2 {
		t.Errorf("locked document header: %+v", doc)
	}
	if len(doc.Review.Comments) != 1 {
		t.Errorf("the accepted warning is kept in the review: %+v", doc.Review)
	}
	if _, err := desk.Lock(ctx, manifestProject, ""); !errors.Is(err, domain.ErrNothingToLock) {
		t.Errorf("locking the same manifest again: want ErrNothingToLock, got %v", err)
	}
}

func TestAcceptAllWarningsLeavesBlockingFindingsOpen(t *testing.T) {
	desk, _, rend := newManifestFixture(storyboardV2)
	ctx := context.Background()
	rend.assets[1].Status = domain.AssetDrawn
	built, err := desk.Rebuild(ctx, manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	if built.WarningCount == 0 || built.BlockingCount == 0 {
		t.Fatalf("the fixture needs both levels: %+v", built.Findings)
	}
	st, err := desk.AcceptAllWarnings(ctx, manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	if st.AcceptedCount != st.WarningCount {
		t.Errorf("every warning is accepted: %d of %d", st.AcceptedCount, st.WarningCount)
	}
	for _, f := range st.Findings {
		if f.Level == domain.FindingBlocking && f.Accepted {
			t.Errorf("a blocking finding stays open: %+v", f)
		}
	}
}

func TestStoryboardRelockMakesTheManifestStaleNamingTheSource(t *testing.T) {
	desk, _, rend := newManifestFixture(storyboardV2)
	ctx := context.Background()
	if _, err := desk.Rebuild(ctx, manifestProject); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Lock(ctx, manifestProject, ""); err != nil {
		t.Fatal(err)
	}
	rend.storyboard = &StoryboardVersionRecord{Version: 2, Document: json.RawMessage(storyboardV2)}
	st, err := desk.State(ctx, manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	want := "Storyboard v1 → v2"
	if !st.Stale || len(st.StaleSources) != 1 || st.StaleSources[0] != want {
		t.Errorf("the draft is stale naming the storyboard: %+v", st.StaleSources)
	}
	if !st.LockedStale || len(st.LockedStaleSources) != 1 || st.LockedStaleSources[0] != want {
		t.Errorf("the locked version is stale naming the storyboard: %+v", st.LockedStaleSources)
	}
	if _, err := desk.Lock(ctx, manifestProject, ""); !errors.Is(err, domain.ErrLockNotReady) {
		t.Errorf("a stale draft cannot lock, got %v", err)
	}
	if st, err = desk.Rebuild(ctx, manifestProject); err != nil {
		t.Fatal(err)
	}
	if st.Stale || !st.CanLock {
		t.Errorf("after a rebuild the draft is current and can lock as v2: %+v", st.Blockers)
	}
}

func TestLockIsRefusedWithoutALockedStoryboard(t *testing.T) {
	desk, _, rend := newManifestFixture(storyboardV2)
	rend.storyboard = nil
	if _, err := desk.Lock(context.Background(), manifestProject, ""); !errors.Is(err, domain.ErrStoryboardNotLocked) {
		t.Errorf("want ErrStoryboardNotLocked, got %v", err)
	}
}

func TestAnOldStoryboardBuildsWithWarningsOnly(t *testing.T) {
	desk, _, rend := newManifestFixture(storyboardV1)
	rend.assets = []ProjectAsset{approvedAsset("AST-TUBE-001", 1)}
	rend.codes = []domain.AssetCodeCheck{{AssetID: "AST-TUBE-001", Status: domain.CodeOK}}
	st, err := desk.Rebuild(context.Background(), manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Assets) != 1 || len(st.Assets[0].UsedBy) != 1 || st.Assets[0].UsedBy[0].State != "" {
		t.Fatalf("a plain asset id ref is a use with no state: %+v", st.Assets)
	}
	f, ok := findingIDs(st)["no_type_or_states:AST-TUBE-001"]
	if !ok || f.Level != domain.FindingWarning || !strings.Contains(f.Text, "chưa có loại và trạng thái") {
		t.Errorf("an asset with no type or states is a warning: %+v", st.Findings)
	}
	if st.BlockingCount != 0 || !st.CanLock {
		t.Errorf("an old storyboard never blocks the lock: %+v", st.Blockers)
	}
}

type fakeLockGate []string

func (g fakeLockGate) ManifestLockBlockers(context.Context, string) ([]string, error) { return g, nil }

func TestALockGateStopsTheLock(t *testing.T) {
	desk, _, _ := newManifestFixture(storyboardV2)
	desk.WithLockGate(fakeLockGate{"Còn 1 đề xuất chờ xét."})
	ctx := context.Background()
	st, err := desk.Rebuild(ctx, manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	if st.CanLock || st.Blockers[len(st.Blockers)-1] != "Còn 1 đề xuất chờ xét." {
		t.Errorf("the gate's reason blocks the lock: %+v", st.Blockers)
	}
}

func TestOldStoryboardOnlyWarnsAboutMissingSpecAndStillLocks(t *testing.T) {
	desk, _, _ := newManifestFixture(storyboardV2)
	st, err := desk.Rebuild(context.Background(), manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	f := findingIDs(st)
	for _, id := range []string{"spec_missing:AST-MACHINE-001", "spec_missing:AST-KEY-002"} {
		if g, ok := f[id]; !ok || g.Level != domain.FindingWarning || g.Label != domain.ManifestCheckLabels[domain.ManifestCheckSpecMissing] {
			t.Errorf("%s: an asset locked before the new fields gets a labelled warning: %+v", id, g)
		}
	}
	if st.BlockingCount != 0 || !st.CanLock {
		t.Errorf("missing spec fields never stop the lock: %v", st.Blockers)
	}
}

// storyboardV21 is a storyboard locked with the fields drawing and layout
// read: a lamp with a two-view state matrix over a backdrop.
const storyboardV21 = `{"schema_version":"2.1","assets":[
 {"asset_id":"AST-MACHINE-001","name":"Machine","kind":"prop","group":"prop","type":"device","tier":"hero","views":["front","side"],
  "appearance":"hộp kim loại","scale":{"ref":"AST-KEY-002","ratio":4},"anchor":"bottom_center","facing":"left","content":[],"backdrop_layout":null,
  "states":[{"state_id":"idle","description":"đứng yên","views":["front","side"]},{"state_id":"panel_open","description":"mở nắp","views":["side"]}],
  "articulation":[{"part":"gear","pivot":"center"}],"portrayal":"một cỗ máy"},
 {"asset_id":"AST-KEY-002","name":"Key","kind":"backdrop","group":"place","type":"tool","views":["front"],"anchor":"center","facing":"none","content":[],
  "backdrop_layout":{"layers":[{"layer":"far","description":"tường"}],"horizon":"low","free_zones":["center"]},
  "states":[{"state_id":"inserted","description":"cắm trong khe","views":["front"]}]}],
 "shots":[
 {"shot_id":"SH-001","unit_id":"VP-001","asset_refs":[{"asset_id":"AST-MACHINE-001","state":"panel_open"},{"asset_id":"AST-KEY-002","state":""}],
  "composition":{"subject":"AST-MACHINE-001","subject_position":"center","subject_angle":"side"},"notes":[]}]}`

func TestLockedManifestExportsPlacementAndStateViews(t *testing.T) {
	desk, store, _ := newManifestFixture(storyboardV21)
	ctx := context.Background()
	st, err := desk.Rebuild(ctx, manifestProject)
	if err != nil {
		t.Fatal(err)
	}
	if !st.CanLock {
		t.Fatalf("the manifest can lock: %v", st.Blockers)
	}
	if _, err := desk.Lock(ctx, manifestProject, ""); err != nil {
		t.Fatal(err)
	}
	raw := string(store.versions[0].Document)
	for _, want := range []string{`"schema_version":"1.1"`, `"views":["front","side"]`, `"appearance":"hộp kim loại"`, `"scale":{"ref":"AST-KEY-002","ratio":4}`,
		`"anchor":"bottom_center"`, `"facing":"left"`, `"content":[]`, `"backdrop_layout":null`,
		`"backdrop_layout":{"layers":[{"layer":"far","description":"tường"}],"horizon":"low","free_zones":["center"]}`,
		`{"state_id":"panel_open","description":"mở nắp","views":["side"],"used_by_shots":["SH-001"]}`} {
		if !strings.Contains(raw, want) {
			t.Errorf("the exported asset-manifest.json lacks %s: %s", want, raw)
		}
	}
}
