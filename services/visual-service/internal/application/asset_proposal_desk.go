package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"visual/internal/domain"
)

// Unit kinds of the asset proposals.
const (
	// UnitKindAssetProposal is one proposal, keyed by its id.
	UnitKindAssetProposal = "asset_manifest_proposal"
	// UnitKindAssetProposalBook holds, under domain.ReviewUnitKey, the proposal
	// counter, the storyboard version an approval reopened and the machine's
	// notes waiting for the detail pass of step 11.
	UnitKindAssetProposalBook = "asset_manifest_proposal_book"
)

// proposalsRunKey marks the proposals as being written by the AI.
const proposalsRunKey = "manifest_proposals"

// ProposalStorePort keeps the proposals in visual-db.
type ProposalStorePort interface {
	ListUnits(ctx context.Context, projectID, kind string) ([]domain.ReviewUnit, error)
	SaveUnit(ctx context.Context, u domain.ReviewUnit) error
}

// proposalBook is the content of the UnitKindAssetProposalBook unit.
type proposalBook struct {
	NextSeq int `json:"next_seq"`
	// ReopenedFrom is the locked storyboard version the last approval reopened;
	// the storyboard stays reopened while it is still the latest locked one.
	ReopenedFrom int `json:"reopened_from"`
	// DetailNotes are the machine's notes for the detail pass, by asset id.
	DetailNotes map[string]string `json:"detail_notes"`
}

// AssetProposalDesk is the proposals part of step 12: the AI proposes the assets
// or asset states the manifest lacks, the Creator drops or approves each one,
// and an approval writes it back to step 11 through step 11's own write paths,
// which reopens the storyboard and makes the manifest stale. It is a lock gate
// of the manifest and keeps the notes the detail pass of step 11 reads.
type AssetProposalDesk struct {
	store      ProposalStorePort
	storyboard *StoryboardDesk
	manifest   *AssetManifestDesk
}

var (
	_ ManifestLockGate    = (*AssetProposalDesk)(nil)
	_ ManifestStaleSource = (*AssetProposalDesk)(nil)
	_ AssetDetailNotePort = (*AssetProposalDesk)(nil)
)

// NewAssetProposalDesk wires the desk over step 11 and the manifest of step 12.
func NewAssetProposalDesk(store ProposalStorePort, storyboard *StoryboardDesk, manifest *AssetManifestDesk) *AssetProposalDesk {
	return &AssetProposalDesk{store: store, storyboard: storyboard, manifest: manifest}
}

// proposalData is the stored proposals of a video.
type proposalData struct {
	list    []domain.AssetProposal
	rows    map[string]domain.ReviewUnit
	book    proposalBook
	bookRow domain.ReviewUnit
}

func (d *AssetProposalDesk) load(ctx context.Context, projectID string) (*proposalData, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	data := &proposalData{rows: map[string]domain.ReviewUnit{}, book: proposalBook{DetailNotes: map[string]string{}},
		bookRow: domain.ReviewUnit{ProjectID: projectID, Kind: UnitKindAssetProposalBook, Key: domain.ReviewUnitKey,
			Status: domain.UnitPending, CreatorFields: []string{}, InputHashes: map[string]string{}}}
	books, err := d.store.ListUnits(ctx, projectID, UnitKindAssetProposalBook)
	if err != nil {
		return nil, err
	}
	for _, b := range books {
		if b.Key == domain.ReviewUnitKey {
			data.bookRow = b
		}
	}
	if len(data.bookRow.Content) > 0 {
		if err := json.Unmarshal(data.bookRow.Content, &data.book); err != nil {
			return nil, fmt.Errorf("đọc sổ đề xuất đã lưu: %w", err)
		}
		if data.book.DetailNotes == nil {
			data.book.DetailNotes = map[string]string{}
		}
	}
	rows, err := d.store.ListUnits(ctx, projectID, UnitKindAssetProposal)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		var p domain.AssetProposal
		if err := json.Unmarshal(r.Content, &p); err != nil {
			return nil, fmt.Errorf("đọc đề xuất %s: %w", r.Key, err)
		}
		data.rows[p.ProposalID] = r
		data.list = append(data.list, p.Normalized())
	}
	sort.Slice(data.list, func(i, j int) bool { return data.list[i].ProposalID < data.list[j].ProposalID })
	return data, nil
}

func (d *AssetProposalDesk) saveProposal(ctx context.Context, projectID string, data *proposalData, p domain.AssetProposal) error {
	raw, err := json.Marshal(p.Normalized())
	if err != nil {
		return err
	}
	row, ok := data.rows[p.ProposalID]
	if !ok {
		row = domain.ReviewUnit{ProjectID: projectID, Kind: UnitKindAssetProposal, Key: p.ProposalID, CreatorFields: []string{}, InputHashes: map[string]string{}}
	}
	row.Content, row.Status = raw, p.Status
	if err := d.store.SaveUnit(ctx, row); err != nil {
		return err
	}
	data.rows[p.ProposalID] = row
	return nil
}

func (d *AssetProposalDesk) saveBook(ctx context.Context, data *proposalData) error {
	raw, err := json.Marshal(data.book)
	if err != nil {
		return err
	}
	data.bookRow.Content = raw
	return d.store.SaveUnit(ctx, data.bookRow)
}

func (data *proposalData) find(id string) (domain.AssetProposal, error) {
	for _, p := range data.list {
		if p.ProposalID == id {
			return p, nil
		}
	}
	return domain.AssetProposal{}, domain.ErrUnknownProposal
}

func (data *proposalData) pendingCount() int {
	n := 0
	for _, p := range data.list {
		if p.Status == domain.ProposalPending {
			n++
		}
	}
	return n
}

// latestStoryboard is the version of the latest locked storyboard, 0 when none.
func (d *AssetProposalDesk) latestStoryboard(ctx context.Context, projectID string) (int, error) {
	rec, err := d.manifest.rendering.LatestStoryboard(ctx, projectID)
	if errors.Is(err, domain.ErrNoVersion) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return rec.Version, nil
}

// reopened reports whether an approval reopened the storyboard and it has not
// been locked again since.
func (d *AssetProposalDesk) reopened(ctx context.Context, projectID string, data *proposalData) (bool, error) {
	if data.book.ReopenedFrom == 0 {
		return false, nil
	}
	latest, err := d.latestStoryboard(ctx, projectID)
	if err != nil {
		return false, err
	}
	return latest == data.book.ReopenedFrom, nil
}

// --- the screen -------------------------------------------------------------------

// ProposalView is one proposal as the screen shows it.
type ProposalView struct {
	domain.AssetProposal
	StatusLabel string `json:"status_label"`
	// TypeLabel is the meaning of an asset proposal's type in the catalog.
	TypeLabel string `json:"type_label"`
	// Units are the plan units the proposal's shots belong to, in shot order.
	Units []string `json:"units"`
}

// ProposalsView is the proposals block of step 12.
type ProposalsView struct {
	Proposals    []ProposalView `json:"proposals"`
	PendingCount int            `json:"pending_count"`
	// StoryboardReopened is set while an approval has reopened the storyboard
	// and it is not locked again; ReopenedFrom is the version it reopened.
	StoryboardReopened bool `json:"storyboard_reopened"`
	ReopenedFrom       int  `json:"reopened_from"`
	// DetailNotes are the machine's notes waiting for the detail pass of step
	// 11, by asset id.
	DetailNotes map[string]string `json:"detail_notes"`
}

// List returns the proposals block.
func (d *AssetProposalDesk) List(ctx context.Context, projectID string) (*ProposalsView, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return d.view(ctx, projectID, data)
}

func (d *AssetProposalDesk) view(ctx context.Context, projectID string, data *proposalData) (*ProposalsView, error) {
	v := &ProposalsView{Proposals: []ProposalView{}, PendingCount: data.pendingCount(), DetailNotes: data.book.DetailNotes}
	var err error
	if v.StoryboardReopened, err = d.reopened(ctx, projectID, data); err != nil {
		return nil, err
	}
	if v.StoryboardReopened {
		v.ReopenedFrom = data.book.ReopenedFrom
	}
	var catalog domain.AssetCatalog
	var units map[string]string
	if len(data.list) > 0 {
		if catalog, err = d.storyboard.rendering.AssetTypes(ctx); err != nil {
			return nil, err
		}
		src, err := d.manifest.Sources(ctx, projectID)
		if err != nil {
			return nil, err
		}
		units = map[string]string{}
		for _, sh := range src.Storyboard.Shots {
			units[sh.ShotID] = sh.UnitID
		}
	}
	for _, p := range data.list {
		pv := ProposalView{AssetProposal: p, StatusLabel: domain.ProposalStatusLabels[p.Status], Units: []string{}}
		if t, ok := catalog.Type(p.Type); ok {
			pv.TypeLabel = t.Label
		}
		for _, s := range p.Shots {
			if u := units[s.ShotID]; u != "" && !containsStr(pv.Units, u) {
				pv.Units = append(pv.Units, u)
			}
		}
		v.Proposals = append(v.Proposals, pv)
	}
	return v, nil
}

// --- the AI turn --------------------------------------------------------------------

// Generate has the AI propose the assets and states the manifest draft lacks, in
// one model turn so an AI outside the system can answer it. The draft must be
// built and current. The reply is checked whole (domain.ParseProposalsReply);
// a reply that fails any check stores nothing. The new proposals are added as
// pending; those already stored stay as they are.
func (d *AssetProposalDesk) Generate(ctx context.Context, projectID, note string) (*ProposalsView, error) {
	if err := d.storyboard.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	mdata, err := d.manifest.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if !mdata.built {
		return nil, domain.ErrManifestNotBuilt
	}
	reopened, err := d.reopened(ctx, projectID, data)
	if err != nil {
		return nil, err
	}
	if stale := mdata.staleSources(); len(stale) > 0 || reopened {
		return nil, domain.ErrManifestStale
	}
	findings, _, err := d.manifest.findings(ctx, projectID, mdata)
	if err != nil {
		return nil, err
	}
	sb, err := d.storyboard.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := d.storyboard.running.busy(projectID, proposalsRunKey); err != nil {
		return nil, err
	}
	runCtx, finish := d.storyboard.running.start(ctx, projectID, proposalsRunKey)
	defer finish()
	vars := proposalVars(sb, mdata, findings, data.list, note)
	reply, err := d.storyboard.ask(runCtx, projectID, domain.PromptRoleAssetManifestProposals, vars)
	finish()
	if err != nil {
		return nil, err
	}
	proposals, err := domain.ParseProposalsReply(reply, domain.ProposalReplyContext{Catalog: sb.catalog,
		ConceptIDs: domain.ConceptIDs(sb.in.Seq.Concept.RepresentationRules.RepresentationRules), Assets: mdata.assets,
		ShotAssets: domain.ProposalShotAssets(mdata.src.Storyboard.Shots), Previous: data.list})
	if err != nil {
		return nil, err
	}
	if err := stopForPreview(ctx, proposals); err != nil {
		return nil, err
	}
	for _, p := range proposals {
		data.book.NextSeq++
		p.ProposalID = domain.ProposalID(data.book.NextSeq)
		if err := d.saveProposal(ctx, projectID, data, p); err != nil {
			return nil, err
		}
		data.list = append(data.list, p)
	}
	if err := d.saveBook(ctx, data); err != nil {
		return nil, err
	}
	return d.view(ctx, projectID, data)
}

// --- the Creator's decisions --------------------------------------------------------

func (d *AssetProposalDesk) pending(ctx context.Context, projectID, proposalID string) (*proposalData, domain.AssetProposal, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, domain.AssetProposal{}, err
	}
	p, err := data.find(proposalID)
	if err != nil {
		return nil, domain.AssetProposal{}, err
	}
	if p.Status != domain.ProposalPending {
		return nil, domain.AssetProposal{}, fmt.Errorf("%w: %s đang %s", domain.ErrProposalNotPending, p.ProposalID, domain.ProposalStatusLabels[p.Status])
	}
	return data, p, nil
}

// Drop sets a pending proposal aside; it is not proposed again unless the
// Creator's note asks.
func (d *AssetProposalDesk) Drop(ctx context.Context, projectID, proposalID string) (*ProposalsView, error) {
	data, p, err := d.pending(ctx, projectID, proposalID)
	if err != nil {
		return nil, err
	}
	p.Status = domain.ProposalDropped
	if err := d.saveProposal(ctx, projectID, data, p); err != nil {
		return nil, err
	}
	for i := range data.list {
		if data.list[i].ProposalID == p.ProposalID {
			data.list[i] = p
		}
	}
	return d.view(ctx, projectID, data)
}

// ImpactAsset is an asset an approval sends to drawing: a new one to draw
// (AssetID empty until it is created) or an existing one to draw again.
type ImpactAsset struct {
	AssetID string `json:"asset_id"`
	Name    string `json:"name"`
	// Action is "draw" for a new asset and "redraw" for an existing one.
	Action string `json:"action"`
	Why    string `json:"why"`
}

// ImpactShot is a shot an approval changes and sends back to draft.
type ImpactShot struct {
	ShotID string `json:"shot_id"`
	UnitID string `json:"unit_id"`
	Change string `json:"change"`
}

// Impact actions of an asset.
const (
	ImpactDraw   = "draw"
	ImpactRedraw = "redraw"
)

// ProposalImpact is what approving a proposal does, shown before the Creator
// approves it.
type ProposalImpact struct {
	ProposalID   string        `json:"proposal_id"`
	Assets       []ImpactAsset `json:"assets"`
	ShotsToDraft []ImpactShot  `json:"shots_to_draft"`
	// StoryboardReopened is always true: the storyboard has to be locked again
	// from StoryboardVersion; ManifestStale says the manifest is rebuilt after.
	StoryboardReopened bool `json:"storyboard_reopened"`
	StoryboardVersion  int  `json:"storyboard_version"`
	ManifestStale      bool `json:"manifest_stale"`
}

// approvalPlan is an approval checked against step 11 as it is now, before
// anything is written.
type approvalPlan struct {
	sb      *storyboardData
	current ProjectAsset
	related *ProjectAsset
	// shots by plan unit, in plan order.
	units   []string
	byUnit  map[string][]domain.ProposalShot
	unitOf  map[string]string
	impact  ProposalImpact
	version int
}

// plan checks the proposal against step 11 as it is now: the assets and shots
// it names must still be there, a new name must be free and a new state must
// not exist yet. A proposal that no longer fits is domain.ErrProposalOutdated.
func (d *AssetProposalDesk) plan(ctx context.Context, projectID string, p domain.AssetProposal) (*approvalPlan, error) {
	sb, err := d.storyboard.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	version, err := d.latestStoryboard(ctx, projectID)
	if err != nil {
		return nil, err
	}
	pl := &approvalPlan{sb: sb, byUnit: map[string][]domain.ProposalShot{}, unitOf: map[string]string{}, version: version,
		impact: ProposalImpact{ProposalID: p.ProposalID, Assets: []ImpactAsset{}, ShotsToDraft: []ImpactShot{},
			StoryboardReopened: true, StoryboardVersion: version, ManifestStale: true}}
	outdated := func(format string, a ...any) error {
		return fmt.Errorf("%w: %s", domain.ErrProposalOutdated, fmt.Sprintf(format, a...))
	}
	for _, s := range p.Shots {
		unitID, at, ok := sb.shotUnit(s.ShotID)
		if !ok {
			return nil, outdated("shot %s không còn ở bước 11", s.ShotID)
		}
		pl.unitOf[s.ShotID] = unitID
		if p.Kind == domain.ProposalKindState && !refsName(sb.units[unitID].Shots[at].AssetRefs, p.AssetID) {
			return nil, outdated("shot %s không còn dùng %s", s.ShotID, p.AssetID)
		}
		if _, seen := pl.byUnit[unitID]; !seen {
			pl.units = append(pl.units, unitID)
		}
		pl.byUnit[unitID] = append(pl.byUnit[unitID], s)
	}
	pl.units = sb.inPlanOrder(pl.units)
	switch p.Kind {
	case domain.ProposalKindAsset:
		for _, a := range sb.assets {
			if strings.EqualFold(a.Name, p.Name) {
				return nil, outdated("đã có tài sản tên %s (%s)", p.Name, a.AssetID)
			}
		}
		if p.Parent != "" {
			if _, ok := sb.findAsset(p.Parent); !ok {
				return nil, outdated("tài sản cha %s không còn", p.Parent)
			}
		}
		pl.impact.Assets = append(pl.impact.Assets, ImpactAsset{Name: p.Name, Action: ImpactDraw,
			Why: "tài sản mới: chạy lượt mô tả chi tiết ở bước 11 rồi vẽ"})
		if p.RelatedAssetID != "" {
			rel, ok := sb.findAsset(p.RelatedAssetID)
			if !ok {
				return nil, outdated("tài sản liên quan %s không còn", p.RelatedAssetID)
			}
			for _, h := range p.HeldIn {
				if h != domain.ProposalHeldInPortrayal && !hasState(rel.States, h) {
					return nil, outdated("%s không còn trạng thái %s", rel.AssetID, h)
				}
			}
			pl.related = &rel
			pl.impact.Assets = append(pl.impact.Assets, ImpactAsset{AssetID: rel.AssetID, Name: rel.Name, Action: ImpactRedraw,
				Why: detailNoteText(p.Name, p.HeldIn)})
		}
		for _, s := range p.Shots {
			pl.impact.ShotsToDraft = append(pl.impact.ShotsToDraft, ImpactShot{ShotID: s.ShotID, UnitID: pl.unitOf[s.ShotID],
				Change: fmt.Sprintf("thêm %s:%s", p.Name, s.State)})
		}
	case domain.ProposalKindState:
		cur, ok := sb.findAsset(p.AssetID)
		if !ok {
			return nil, outdated("tài sản %s không còn", p.AssetID)
		}
		if hasState(cur.States, p.StateID) {
			return nil, outdated("%s đã có trạng thái %s", p.AssetID, p.StateID)
		}
		pl.current = cur
		pl.impact.Assets = append(pl.impact.Assets, ImpactAsset{AssetID: cur.AssetID, Name: cur.Name, Action: ImpactRedraw,
			Why: fmt.Sprintf("thêm trạng thái %s: vẽ lại nhánh trạng thái", p.StateID)})
		for _, s := range p.Shots {
			pl.impact.ShotsToDraft = append(pl.impact.ShotsToDraft, ImpactShot{ShotID: s.ShotID, UnitID: pl.unitOf[s.ShotID],
				Change: fmt.Sprintf("%s đổi sang trạng thái %s", p.AssetID, p.StateID)})
		}
	}
	return pl, nil
}

// Impact says what approving a pending proposal would do, writing nothing.
func (d *AssetProposalDesk) Impact(ctx context.Context, projectID, proposalID string) (*ProposalImpact, error) {
	_, p, err := d.pending(ctx, projectID, proposalID)
	if err != nil {
		return nil, err
	}
	pl, err := d.plan(ctx, projectID, p)
	if err != nil {
		return nil, err
	}
	return &pl.impact, nil
}

// Approve writes a pending proposal back to step 11 at once, through step 11's
// own write paths. An asset proposal creates a planned asset at rendering with
// its frame and states (its states count as the Creator's, so the detail pass
// keeps them), adds it to the listed shots in their states and, when another
// asset described it, leaves that asset a note for its detail pass. A state
// proposal adds the state to the asset (rendering sends it back to planned) and
// moves the listed shots to it. Every changed shot goes back to draft, the
// asset list leaves its approval, the storyboard is reopened and the manifest
// is stale until the storyboard is locked again. The proposal is checked
// against step 11 first; a refusal of rendering part-way leaves what was
// already written as it is.
func (d *AssetProposalDesk) Approve(ctx context.Context, projectID, proposalID string) (*ProposalsView, error) {
	data, p, err := d.pending(ctx, projectID, proposalID)
	if err != nil {
		return nil, err
	}
	pl, err := d.plan(ctx, projectID, p)
	if err != nil {
		return nil, err
	}
	sb := pl.sb
	var assetID string
	switch p.Kind {
	case domain.ProposalKindAsset:
		if assetID, err = d.createAsset(ctx, projectID, pl, p); err != nil {
			return nil, err
		}
		if pl.related != nil {
			if err := d.storyboard.saveAssetList(ctx, sb, sb.listEntries(pl.related.AssetID, domain.UnitPending), sb.listRow.CreatorFields); err != nil {
				return nil, err
			}
			data.book.DetailNotes[pl.related.AssetID] = joinNotes(data.book.DetailNotes[pl.related.AssetID], detailNoteText(p.Name+" ("+assetID+")", p.HeldIn))
		}
	case domain.ProposalKindState:
		assetID = p.AssetID
		if err := d.addState(ctx, projectID, pl, p); err != nil {
			return nil, err
		}
	}
	if err := d.moveShots(ctx, projectID, pl, assetID); err != nil {
		return nil, err
	}
	p.Status, p.CreatedAssetID = domain.ProposalApproved, ""
	if p.Kind == domain.ProposalKindAsset {
		p.CreatedAssetID = assetID
	}
	if err := d.saveProposal(ctx, projectID, data, p); err != nil {
		return nil, err
	}
	for i := range data.list {
		if data.list[i].ProposalID == p.ProposalID {
			data.list[i] = p
		}
	}
	data.book.ReopenedFrom = pl.version
	if err := d.saveBook(ctx, data); err != nil {
		return nil, err
	}
	return d.view(ctx, projectID, data)
}

// createAsset creates the new asset of an asset proposal at rendering, planned,
// with the step-11 frame and placement, the states with the views each is
// drawn from and the units of its shots.
func (d *AssetProposalDesk) createAsset(ctx context.Context, projectID string, pl *approvalPlan, p domain.AssetProposal) (string, error) {
	sb := pl.sb
	in := AssetInput{ConceptID: p.ConceptID, Name: p.Name, Type: p.Type, ParentAssetID: p.Parent, Tier: p.Tier,
		ClosestView: p.ClosestView, Views: append([]string{}, p.Views...), States: nonNilStates(domain.ExplicitStates(p.States, p.Views)),
		Scale: p.Scale, Anchor: p.Anchor, Facing: p.Facing, Content: []domain.AssetContent{},
		VisualRuleRefs: []string{}, Interactions: []domain.AssetInteraction{}, MustNotImply: []string{}, PaletteTokens: []string{},
		Expressions: []string{}, Articulation: []domain.AssetArticulation{}, Units: append([]string{}, pl.units...), ToLibrary: true}
	if err := applyAssetType(&in, false, sb.catalog); err != nil {
		return "", err
	}
	if err := checkAssetInput(in, sb.assets, "", sb.in.VisualRuleRefs()); err != nil {
		return "", err
	}
	created, err := d.storyboard.rendering.CreateAsset(ctx, projectID, in)
	if err != nil {
		return "", err
	}
	sb.assets = append(sb.assets, created)
	fields := sb.listRow.AddCreatorFields(shotFieldPaths(created.AssetID, []string{"states"})...)
	if err := d.storyboard.saveAssetList(ctx, sb, sb.listEntries(created.AssetID, domain.UnitPending), fields); err != nil {
		return "", err
	}
	return created.AssetID, nil
}

// addState adds the new state of a state proposal, with the views it is drawn
// from, to the asset at rendering; its states become the Creator's.
func (d *AssetProposalDesk) addState(ctx context.Context, projectID string, pl *approvalPlan, p domain.AssetProposal) error {
	sb := pl.sb
	in := AssetInputOf(pl.current)
	in.States = append(append([]domain.AssetState{}, in.States...), domain.AssetState{StateID: p.StateID, Description: p.Description, Views: p.Views})
	if err := checkAssetInput(in, sb.assets, p.AssetID, sb.in.VisualRuleRefs()); err != nil {
		return err
	}
	updated, err := d.storyboard.rendering.UpdateAsset(ctx, projectID, p.AssetID, in)
	if err != nil {
		return err
	}
	for i := range sb.assets {
		if sb.assets[i].AssetID == p.AssetID {
			sb.assets[i] = updated
		}
	}
	fields := sb.listRow.AddCreatorFields(shotFieldPaths(p.AssetID, []string{"states"})...)
	return d.storyboard.saveAssetList(ctx, sb, sb.listEntries(p.AssetID, domain.UnitPending), fields)
}

// moveShots gives every shot of the plan assetID in its state and sends it back
// to draft; asset_refs becomes a field the Creator wrote.
func (d *AssetProposalDesk) moveShots(ctx context.Context, projectID string, pl *approvalPlan, assetID string) error {
	sb := pl.sb
	for _, unitID := range pl.units {
		u := sb.units[unitID]
		shots := append([]domain.Shot{}, u.Shots...)
		var paths []string
		for _, ps := range pl.byUnit[unitID] {
			at := u.Index(ps.ShotID)
			sh := shots[at]
			sh.AssetRefs = withRef(sh.AssetRefs, assetID, ps.State)
			sh.Status = domain.UnitPending
			if err := checkShotStates(sh.AssetRefs, sb.assets); err != nil {
				return fmt.Errorf("%s: %w", ps.ShotID, err)
			}
			shots[at] = sh
			paths = append(paths, shotFieldPaths(ps.ShotID, []string{"asset_refs"})...)
		}
		u.Shots = shots
		row := sb.rows[unitID]
		if err := d.storyboard.saveUnit(ctx, sb, projectID, unitID, u, row.AddCreatorFields(paths...), false); err != nil {
			return err
		}
	}
	return nil
}

// withRef sets the state of assetID in refs, adding the asset when refs lacks it.
func withRef(refs []domain.AssetRef, assetID, state string) []domain.AssetRef {
	out := append([]domain.AssetRef{}, refs...)
	for i := range out {
		if out[i].AssetID == assetID {
			out[i].State = state
			return out
		}
	}
	return append(out, domain.AssetRef{AssetID: assetID, State: state})
}

func refsName(refs []domain.AssetRef, assetID string) bool {
	for _, r := range refs {
		if r.AssetID == assetID {
			return true
		}
	}
	return false
}

func hasState(states []domain.AssetState, id string) bool {
	for _, s := range states {
		if s.StateID == id {
			return true
		}
	}
	return false
}

// detailNoteText is the machine's note to an asset that described a thing now
// split out as its own asset.
func detailNoteText(newAsset string, heldIn []string) string {
	return fmt.Sprintf("gỡ %s khỏi %s", newAsset, strings.Join(heldIn, ", "))
}

// --- the gate of the manifest and the notes of step 11 ------------------------------

// ManifestLockBlockers stops the lock while proposals wait for the Creator or an
// asset still waits for the detail pass an approval asked for.
func (d *AssetProposalDesk) ManifestLockBlockers(ctx context.Context, projectID string) ([]string, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	if n := data.pendingCount(); n > 0 {
		out = append(out, fmt.Sprintf("Còn %d đề xuất chờ xét: duyệt hoặc bỏ từng đề xuất.", n))
	}
	if len(data.book.DetailNotes) > 0 {
		ids := make([]string, 0, len(data.book.DetailNotes))
		for id := range data.book.DetailNotes {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		out = append(out, fmt.Sprintf("%s chờ chạy lại lượt mô tả chi tiết ở bước 11 để gỡ phần đã tách thành tài sản riêng.", strings.Join(ids, ", ")))
	}
	return out, nil
}

// ManifestStaleReasons makes the manifest stale while an approval has the
// storyboard reopened.
func (d *AssetProposalDesk) ManifestStaleReasons(ctx context.Context, projectID string) ([]string, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	reopened, err := d.reopened(ctx, projectID, data)
	if err != nil || !reopened {
		return []string{}, err
	}
	return []string{fmt.Sprintf("Storyboard v%d mở lại sau khi duyệt đề xuất: chốt lại ở bước 11", data.book.ReopenedFrom)}, nil
}

// AssetDetailNote returns the machine's note waiting for the asset's detail pass.
func (d *AssetProposalDesk) AssetDetailNote(ctx context.Context, projectID, assetID string) (string, error) {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return "", err
	}
	return data.book.DetailNotes[assetID], nil
}

// ClearAssetDetailNote drops the asset's note once its detail pass is stored.
func (d *AssetProposalDesk) ClearAssetDetailNote(ctx context.Context, projectID, assetID string) error {
	data, err := d.load(ctx, projectID)
	if err != nil {
		return err
	}
	if _, ok := data.book.DetailNotes[assetID]; !ok {
		return nil
	}
	delete(data.book.DetailNotes, assetID)
	return d.saveBook(ctx, data)
}
