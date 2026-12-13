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

// proposalManifestStore is step 11's fake store with the locked manifests of
// step 12 kept in memory.
type proposalManifestStore struct {
	*fakeStoryboardStore
	versions []ManifestVersionRecord
}

func (s *proposalManifestStore) ManifestVersions(context.Context, string) ([]ManifestVersionRecord, error) {
	return append([]ManifestVersionRecord{}, s.versions...), nil
}

func (s *proposalManifestStore) ManifestVersion(_ context.Context, _ string, v int) (ManifestVersionRecord, error) {
	for _, r := range s.versions {
		if r.Version == v {
			return r, nil
		}
	}
	return ManifestVersionRecord{}, domain.ErrNoVersion
}

func (s *proposalManifestStore) InsertManifestVersion(_ context.Context, v ManifestVersionRecord) error {
	s.versions = append(s.versions, v)
	return nil
}

// AssetCodeCheck reports every asset of the fake rendering as drawn without errors.
func (r *fakeRendering) AssetCodeCheck(context.Context, string) ([]domain.AssetCodeCheck, error) {
	out := []domain.AssetCodeCheck{}
	for _, a := range r.assets {
		out = append(out, domain.AssetCodeCheck{AssetID: a.AssetID, Status: domain.CodeOK})
	}
	return out, nil
}

// proposalFixture is step 11 with VP-001 written and its storyboard locked,
// and step 12 built from it.
type proposalFixture struct {
	*sbFixture
	manifest  *AssetManifestDesk
	proposals *AssetProposalDesk
}

func newProposalFixture(t *testing.T) *proposalFixture {
	t.Helper()
	f := newSbFixture(t)
	f.approvedAssets()
	f.writeUnit1()
	doc := `{"schema_version":"2.0","assets":[
	 {"asset_id":"AST-ASTRO-001","concept_id":"astro","name":"Astro","kind":"prop","tier":"hero","closest_view":"close","views":["front"],"portrayal":"phi hành gia, mũ có tia sáng"},
	 {"asset_id":"AST-SPACE-001","name":"Space","kind":"backdrop","tier":"background","portrayal":"vũ trụ"}],
	 "shots":[{"shot_id":"SH-001","unit_id":"VP-001","shot_purpose":"mở","action_summary":"phi hành gia nhìn tia sáng",
	  "asset_refs":[{"asset_id":"AST-ASTRO-001","state":""},{"asset_id":"AST-SPACE-001","state":""}],"notes":[]}]}`
	f.rendering.locked = append(f.rendering.locked, StoryboardVersionRecord{ProjectID: project, Version: 1, SequenceVersion: 1,
		LockedAt: time.Unix(1_700_000_000, 0).UTC(), Document: json.RawMessage(doc)})
	manifest := NewAssetManifestDesk(&proposalManifestStore{fakeStoryboardStore: f.store}, f.rendering)
	proposals := NewAssetProposalDesk(f.store, f.desk, manifest)
	manifest.WithLockGate(proposals)
	f.desk.WithDetailNotes(proposals)
	if _, err := manifest.Rebuild(f.ctx, project); err != nil {
		t.Fatal(err)
	}
	return &proposalFixture{sbFixture: f, manifest: manifest, proposals: proposals}
}

const sparkProposal = `{"kind":"asset","name":"Spark","concept_id":"","type":"everyday_object","parent":"","tier":"support","closest_view":"medium","views":["front"],
 "related_asset_id":"AST-ASTRO-001","held_in":["portrayal"],"states":[{"state_id":"glow","description":"tia sáng loé"}],
 "shots":[{"shot_id":"SH-001","state":"glow"}],"reason":"SH-001 tả tia sáng mà mô tả của AST-ASTRO-001 đang tả lẫn."}`

const dimProposal = `{"kind":"state","asset_id":"AST-SPACE-001","state_id":"dim","description":"vũ trụ tối lại","shots":["SH-001"],"reason":"SH-001 cần nền tối."}`

func proposalsReply(items ...string) string {
	return `{"proposals":[` + strings.Join(items, ",") + `]}`
}

func (f *proposalFixture) generate(items ...string) *ProposalsView {
	f.t.Helper()
	f.queue(domain.PromptRoleAssetManifestProposals, proposalsReply(items...))
	v, err := f.proposals.Generate(f.ctx, project, "")
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func findProjectAsset(assets []ProjectAsset, id string) *ProjectAsset {
	for i := range assets {
		if assets[i].AssetID == id {
			return &assets[i]
		}
	}
	return nil
}

func TestAssetProposals_TheAIReadsTheManifestAndItsProposalsWaitForTheCreator(t *testing.T) {
	f := newProposalFixture(t)
	v := f.generate(sparkProposal, dimProposal)
	if len(v.Proposals) != 2 || v.PendingCount != 2 || v.Proposals[0].ProposalID != "PRP-001" || v.Proposals[1].ProposalID != "PRP-002" {
		t.Fatalf("two pending proposals are stored with ids: %+v", v)
	}
	if v.Proposals[0].TypeLabel != "Vật thường ngày" || len(v.Proposals[0].Units) != 1 || v.Proposals[0].Units[0] != "VP-001" {
		t.Errorf("the card shows the type meaning and the units: %+v", v.Proposals[0])
	}
	prompt := f.llm.calls[len(f.llm.calls)-1].System
	for _, want := range []string{"AST-ASTRO-001 — Astro — chưa có loại", "mô tả: phi hành gia, mũ có tia sáng", "SH-001 — VP-001 — mở",
		"tài sản: AST-ASTRO-001:—, AST-SPACE-001:—", "everyday_object"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the proposals prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "{{") {
		t.Errorf("every variable of the prompt is filled")
	}
	st, err := f.manifest.State(f.ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.CanLock || !strings.Contains(strings.Join(st.Blockers, " "), "2 đề xuất chờ xét") {
		t.Errorf("pending proposals stop the lock: %v", st.Blockers)
	}
	f.generate(`{"kind":"state","asset_id":"AST-SPACE-001","state_id":"bright","description":"sáng","shots":["SH-001"],"reason":"r"}`)
	prompt = f.llm.calls[len(f.llm.calls)-1].System
	if !strings.Contains(prompt, "PRP-001 — asset — Spark — chờ xét") || !strings.Contains(prompt, "PRP-002 — state — AST-SPACE-001:dim — chờ xét") {
		t.Errorf("the next turn sees the stored proposals")
	}
}

func TestAssetProposals_AReplyNamingWhatDoesNotExistIsRejectedAndNothingIsSaved(t *testing.T) {
	for name, item := range map[string]string{
		"unknown asset": `{"kind":"state","asset_id":"AST-GHOST-001","state_id":"dim","description":"d","shots":["SH-001"],"reason":"r"}`,
		"unknown shot":  `{"kind":"state","asset_id":"AST-SPACE-001","state_id":"dim","description":"d","shots":["SH-404"],"reason":"r"}`,
		"unknown type":  strings.Replace(sparkProposal, "everyday_object", "spaceship", 1),
		"unknown state": strings.Replace(sparkProposal, `"held_in":["portrayal"]`, `"held_in":["sleeping"]`, 1),
		"extra key":     strings.Replace(dimProposal, `"reason"`, `"status":"pending","reason"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			f := newProposalFixture(t)
			f.queue(domain.PromptRoleAssetManifestProposals, proposalsReply(dimProposal, item))
			if _, err := f.proposals.Generate(f.ctx, project, ""); !errors.Is(err, domain.ErrUnreadableReply) {
				t.Fatalf("want ErrUnreadableReply, got %v", err)
			}
			v, err := f.proposals.List(f.ctx, project)
			if err != nil {
				t.Fatal(err)
			}
			if len(v.Proposals) != 0 {
				t.Errorf("a rejected reply stores nothing: %+v", v.Proposals)
			}
		})
	}
}

func TestAssetProposals_ApprovingWritesBackToStep11ReopensTheStoryboardAndStalesTheManifest(t *testing.T) {
	f := newProposalFixture(t)
	f.generate(sparkProposal, dimProposal)
	f.must(f.desk.ApproveShot(f.ctx, project, "VP-001", "SH-001"))

	impact, err := f.proposals.Impact(f.ctx, project, "PRP-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(impact.Assets) != 2 || impact.Assets[0].Action != ImpactDraw || impact.Assets[1].AssetID != "AST-ASTRO-001" ||
		impact.Assets[1].Action != ImpactRedraw || len(impact.ShotsToDraft) != 1 || !impact.StoryboardReopened || impact.StoryboardVersion != 1 {
		t.Errorf("impact %+v", impact)
	}
	if len(f.rendering.assets) != 2 {
		t.Fatalf("the impact writes nothing")
	}

	v, err := f.proposals.Approve(f.ctx, project, "PRP-001")
	if err != nil {
		t.Fatal(err)
	}
	spark := findProjectAsset(f.rendering.assets, "AST-SPARK-001")
	if spark == nil || spark.Status != domain.AssetPlanned || spark.Type != "everyday_object" || spark.Group != "prop" ||
		len(spark.States) != 1 || spark.States[0].StateID != "glow" || len(spark.Units) != 1 || spark.Units[0] != "VP-001" {
		t.Fatalf("the new asset is created planned with its frame and states: %+v", spark)
	}
	if v.Proposals[0].Status != domain.ProposalApproved || v.Proposals[0].CreatedAssetID != "AST-SPARK-001" || !v.StoryboardReopened ||
		v.DetailNotes["AST-ASTRO-001"] != "gỡ Spark (AST-SPARK-001) khỏi portrayal" {
		t.Errorf("view %+v", v)
	}
	sc := f.must(f.desk.State(f.ctx, project))
	sh := unitOf(sc, "VP-001").Shots[0]
	if sh.Status != domain.UnitPending || len(sh.AssetRefs) != 3 || sh.AssetRefs[2] != (domain.AssetRef{AssetID: "AST-SPARK-001", State: "glow"}) {
		t.Errorf("the shot takes the new asset and goes back to draft: %+v", sh)
	}
	if !containsStr(sh.CreatorFields, "asset_refs") {
		t.Errorf("the shot's asset_refs become the Creator's: %v", sh.CreatorFields)
	}
	for _, a := range sc.Assets.Items {
		if a.AssetID == "AST-SPARK-001" && !containsStr(a.CreatorFields, "states") {
			t.Errorf("the approved states are the Creator's, so the detail pass keeps them: %v", a.CreatorFields)
		}
	}
	st, err := f.manifest.State(f.ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Stale || st.CanLock || !strings.Contains(strings.Join(st.StaleSources, " "), "Storyboard v1 mở lại") {
		t.Errorf("the manifest is stale while the storyboard is reopened: stale=%v sources=%v", st.Stale, st.StaleSources)
	}
	if _, err := f.proposals.Generate(f.ctx, project, ""); !errors.Is(err, domain.ErrManifestStale) {
		t.Errorf("no proposals from a stale manifest: got %v", err)
	}
	if _, err := f.proposals.Approve(f.ctx, project, "PRP-001"); !errors.Is(err, domain.ErrProposalNotPending) {
		t.Errorf("an approved proposal is not approved twice: got %v", err)
	}

	if _, err := f.proposals.Approve(f.ctx, project, "PRP-002"); err != nil {
		t.Fatal(err)
	}
	space := findProjectAsset(f.rendering.assets, "AST-SPACE-001")
	if space.Status != domain.AssetPlanned || len(space.States) != 1 || space.States[0].StateID != "dim" {
		t.Errorf("the state is added and the asset goes back to planned: %+v", space)
	}
	sc = f.must(f.desk.State(f.ctx, project))
	if ref := unitOf(sc, "VP-001").Shots[0].AssetRefs[1]; ref != (domain.AssetRef{AssetID: "AST-SPACE-001", State: "dim"}) {
		t.Errorf("the shot moves to the new state: %+v", ref)
	}

	f.queue(domain.PromptRoleStoryboardAssetDetail, specDetailReply(`[]`, `[{"state_id":"idle","description":"nghỉ"}]`, `[]`))
	f.must(f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", "giữ màu"))
	if prompt := f.llm.calls[len(f.llm.calls)-1].System; !strings.Contains(prompt, "gỡ Spark (AST-SPARK-001) khỏi portrayal\ngiữ màu") {
		t.Errorf("the detail pass reads the machine's note before the Creator's")
	}
	v, err = f.proposals.List(f.ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.DetailNotes) != 0 {
		t.Errorf("the note is cleared once the detail is stored: %v", v.DetailNotes)
	}
}

func TestAssetProposals_DropSetsAProposalAsideAndAnOutdatedOneWritesNothing(t *testing.T) {
	f := newProposalFixture(t)
	f.generate(sparkProposal, dimProposal)
	v, err := f.proposals.Drop(f.ctx, project, "PRP-002")
	if err != nil {
		t.Fatal(err)
	}
	if v.Proposals[1].Status != domain.ProposalDropped || v.PendingCount != 1 {
		t.Errorf("view %+v", v)
	}
	if _, err := f.proposals.Drop(f.ctx, project, "PRP-404"); !errors.Is(err, domain.ErrUnknownProposal) {
		t.Errorf("want ErrUnknownProposal, got %v", err)
	}
	f.must(f.desk.AddAsset(f.ctx, project, jfields(t, map[string]any{"name": "Spark", "type": "everyday_object"})))
	before := len(f.rendering.assets)
	if _, err := f.proposals.Approve(f.ctx, project, "PRP-001"); !errors.Is(err, domain.ErrProposalOutdated) {
		t.Fatalf("a name taken at step 11 since makes the proposal outdated: got %v", err)
	}
	if len(f.rendering.assets) != before {
		t.Errorf("an outdated proposal writes nothing")
	}
}

const leverProposal = `{"kind":"asset","name":"Lever","concept_id":"","type":"everyday_object","parent":"","tier":"support","closest_view":"medium","views":["front","side"],
 "scale":{"ref":"AST-ASTRO-001","ratio":0.4},"anchor":"bottom_center","facing":"left","related_asset_id":"","held_in":[],
 "states":[{"state_id":"rest","description":"cần gạt dựng","views":["front"]},{"state_id":"pulled","description":"cần gạt kéo xuống","views":["side"]}],
 "shots":[{"shot_id":"SH-001","state":"pulled"}],"reason":"SH-001 tả phi hành gia kéo cần gạt."}`

func TestAssetProposals_ApprovingCarriesPlacementAndStateViewsToStep11(t *testing.T) {
	f := newProposalFixture(t)
	f.generate(leverProposal, `{"kind":"state","asset_id":"AST-ASTRO-001","state_id":"wave","description":"vẫy tay","views":["front"],"shots":["SH-001"],"reason":"SH-001 cần vẫy tay."}`)
	prompt := f.llm.calls[len(f.llm.calls)-1].System
	if !strings.Contains(prompt, "unit: VP-001 — cỡ: không so — neo: "+none+" — hướng: "+none) {
		t.Errorf("the manifest lines of the prompt carry scale, anchor and facing")
	}
	if _, err := f.proposals.Approve(f.ctx, project, "PRP-001"); err != nil {
		t.Fatal(err)
	}
	lever := findProjectAsset(f.rendering.assets, "AST-LEVER-001")
	if lever == nil || lever.Scale != (domain.AssetScale{Ref: "AST-ASTRO-001", Ratio: 0.4}) || lever.Anchor != "bottom_center" || lever.Facing != "left" {
		t.Fatalf("the new asset is created with its placement: %+v", lever)
	}
	if len(lever.States) != 2 || strings.Join(lever.States[0].Views, ",") != "front,side" || strings.Join(lever.States[1].Views, ",") != "side" {
		t.Errorf("the states keep their views, the first state at every view: %+v", lever.States)
	}
	if lever.Content == nil || lever.BackdropLayout != nil {
		t.Errorf("a new asset has no fixed text and no layout: %+v", lever.StoryboardAsset)
	}
	if _, err := f.proposals.Approve(f.ctx, project, "PRP-002"); err != nil {
		t.Fatal(err)
	}
	astro := findProjectAsset(f.rendering.assets, "AST-ASTRO-001")
	last := astro.States[len(astro.States)-1]
	if last.StateID != "wave" || strings.Join(last.Views, ",") != "front" {
		t.Errorf("the new state keeps its views: %+v", astro.States)
	}
}
