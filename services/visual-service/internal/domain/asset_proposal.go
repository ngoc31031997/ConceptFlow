package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Errors of the asset proposals.
var (
	// ErrUnknownProposal: the video has no proposal with this id.
	ErrUnknownProposal = errors.New("không có đề xuất này")
	// ErrProposalNotPending: only a proposal waiting for the Creator can be
	// approved or dropped.
	ErrProposalNotPending = errors.New("đề xuất đã được xét")
	// ErrProposalOutdated: step 11 changed since the proposal was made and it no
	// longer fits; nothing was written.
	ErrProposalOutdated = errors.New("bước 11 đã đổi, đề xuất không còn khớp")
	// ErrManifestStale: the manifest draft is older than its sources.
	ErrManifestStale = errors.New("asset-manifest là bản cũ: chốt lại storyboard và dựng lại manifest trước")
)

// Kinds of an asset proposal.
const (
	// ProposalKindAsset is a new asset.
	ProposalKindAsset = "asset"
	// ProposalKindState is a new state of an existing asset.
	ProposalKindState = "state"
)

// Statuses of an asset proposal.
const (
	ProposalPending  = "pending"
	ProposalApproved = "approved"
	ProposalDropped  = "dropped"
)

// ProposalStatusLabels names each status for the prompt and the screen.
var ProposalStatusLabels = map[string]string{
	ProposalPending:  "chờ xét",
	ProposalApproved: "đã duyệt",
	ProposalDropped:  "đã bỏ",
}

// ProposalHeldInPortrayal is the held_in entry that says the related asset
// describes the proposed thing in its portrayal rather than in a state.
const ProposalHeldInPortrayal = "portrayal"

// ProposalShot is one shot a proposal changes: for an asset proposal the state
// the new asset takes in it; for a state proposal State is the proposal's state.
type ProposalShot struct {
	ShotID string `json:"shot_id"`
	State  string `json:"state"`
}

// AssetProposal is one proposal of step 12, as stored. The fields of the other
// kind stay empty.
type AssetProposal struct {
	ProposalID string `json:"proposal_id"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	// Asset kind: the step-11 frame of the new asset and its states.
	Name        string `json:"name"`
	ConceptID   string `json:"concept_id"`
	Type        string `json:"type"`
	Parent      string `json:"parent"`
	Tier        string `json:"tier"`
	ClosestView string `json:"closest_view"`
	// Views are, for an asset proposal, the views of the new asset and, for a
	// state proposal, the views the new state is drawn from (empty: the
	// asset's first view only).
	Views []string `json:"views"`
	// Scale, Anchor and Facing place the new asset; a proposal made before they
	// existed, or a reply without them, has them empty.
	Scale          AssetScale   `json:"scale"`
	Anchor         string       `json:"anchor"`
	Facing         string       `json:"facing"`
	RelatedAssetID string       `json:"related_asset_id"`
	HeldIn         []string     `json:"held_in"`
	States         []AssetState `json:"states"`
	// State kind: the existing asset and its new state.
	AssetID     string `json:"asset_id"`
	StateID     string `json:"state_id"`
	Description string `json:"description"`
	// Both kinds.
	Shots  []ProposalShot `json:"shots"`
	Reason string         `json:"reason"`
	// CreatedAssetID is the asset an approved asset proposal created.
	CreatedAssetID string `json:"created_asset_id"`
}

// Target names what the proposal adds: the new asset's name, or asset:state.
func (p AssetProposal) Target() string {
	if p.Kind == ProposalKindAsset {
		return p.Name
	}
	return p.AssetID + ":" + p.StateID
}

// ShotIDs are the ids of the proposal's shots in their order.
func (p AssetProposal) ShotIDs() []string {
	out := make([]string, 0, len(p.Shots))
	for _, s := range p.Shots {
		out = append(out, s.ShotID)
	}
	return out
}

// Normalized has every list non-nil, so the JSON has [] and never null.
func (p AssetProposal) Normalized() AssetProposal {
	if p.Views == nil {
		p.Views = []string{}
	}
	if p.HeldIn == nil {
		p.HeldIn = []string{}
	}
	if p.States == nil {
		p.States = []AssetState{}
	}
	if p.Shots == nil {
		p.Shots = []ProposalShot{}
	}
	return p
}

// ProposalReplyContext is what a proposals reply is checked against: the asset
// catalog, the concept ids of the locked visual concept, the manifest's assets,
// the asset ids each locked shot names and the proposals already stored.
type ProposalReplyContext struct {
	Catalog    AssetCatalog
	ConceptIDs map[string]bool
	Assets     []ManifestAsset
	ShotAssets map[string]map[string]bool
	Previous   []AssetProposal
}

// The keys each kind of proposal in the reply must have, and the keys it may
// leave out: a reply written before the placement of the new asset and the
// views of states existed still reads, with those fields empty.
var (
	assetProposalKeys = []string{"kind", "name", "concept_id", "type", "parent", "tier", "closest_view", "views",
		"related_asset_id", "held_in", "states", "shots", "reason"}
	assetProposalOptionalKeys = []string{"scale", "anchor", "facing"}
	stateProposalKeys         = []string{"kind", "asset_id", "state_id", "description", "shots", "reason"}
	stateProposalOptionalKeys = []string{"views"}
)

type assetProposalReply struct {
	Kind           string         `json:"kind"`
	Name           string         `json:"name"`
	ConceptID      string         `json:"concept_id"`
	Type           string         `json:"type"`
	Parent         string         `json:"parent"`
	Tier           string         `json:"tier"`
	ClosestView    string         `json:"closest_view"`
	Views          []string       `json:"views"`
	Scale          AssetScale     `json:"scale"`
	Anchor         string         `json:"anchor"`
	Facing         string         `json:"facing"`
	RelatedAssetID string         `json:"related_asset_id"`
	HeldIn         []string       `json:"held_in"`
	States         []AssetState   `json:"states"`
	Shots          []ProposalShot `json:"shots"`
	Reason         string         `json:"reason"`
}

type stateProposalReply struct {
	Kind        string   `json:"kind"`
	AssetID     string   `json:"asset_id"`
	StateID     string   `json:"state_id"`
	Description string   `json:"description"`
	Views       []string `json:"views"`
	Shots       []string `json:"shots"`
	Reason      string   `json:"reason"`
}

// ParseProposalsReply reads the AI's proposals strictly. The whole reply is
// ErrUnreadableReply, naming the proposal and the field, when any proposal has
// an unknown kind, keys other than those of its kind, or names an asset, state,
// shot, concept or type that does not exist, repeats a name or an
// (asset, state) pair, or breaks the shape the prompt asks for. An empty list
// is a valid reply. The proposals come back pending and without ids.
func ParseProposalsReply(raw []byte, ctx ProposalReplyContext) ([]AssetProposal, error) {
	var r struct {
		Proposals []json.RawMessage `json:"proposals"`
	}
	if err := decodeReply(raw, &r); err != nil {
		return nil, err
	}
	if r.Proposals == nil {
		return nil, unreadable("thiếu khoá proposals")
	}
	p := newProposalParser(ctx)
	out := make([]AssetProposal, 0, len(r.Proposals))
	for i, item := range r.Proposals {
		prop, err := p.parse(i+1, item)
		if err != nil {
			return nil, err
		}
		out = append(out, prop.Normalized())
	}
	return out, nil
}

type proposalParser struct {
	ctx    ProposalReplyContext
	assets map[string]ManifestAsset
	names  map[string]bool
	pairs  map[string]bool
}

func newProposalParser(ctx ProposalReplyContext) *proposalParser {
	p := &proposalParser{ctx: ctx, assets: map[string]ManifestAsset{}, names: map[string]bool{}, pairs: map[string]bool{}}
	for _, a := range ctx.Assets {
		p.assets[a.AssetID] = a
		p.names[strings.ToLower(a.Name)] = true
	}
	for _, prev := range ctx.Previous {
		switch {
		case prev.Kind == ProposalKindAsset && prev.Status == ProposalPending:
			p.names[strings.ToLower(prev.Name)] = true
		case prev.Kind == ProposalKindState && prev.Status != ProposalDropped:
			p.pairs[prev.AssetID+":"+prev.StateID] = true
		}
	}
	return p
}

func (p *proposalParser) parse(n int, item json.RawMessage) (AssetProposal, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(item, &keys); err != nil {
		return AssetProposal{}, unreadable("đề xuất %d không phải object JSON", n)
	}
	var kind string
	if err := json.Unmarshal(keys["kind"], &kind); err != nil {
		return AssetProposal{}, unreadable("đề xuất %d thiếu kind", n)
	}
	switch kind {
	case ProposalKindAsset:
		if err := exactKeys(n, keys, assetProposalKeys, assetProposalOptionalKeys); err != nil {
			return AssetProposal{}, err
		}
		var r assetProposalReply
		if err := decodeProposal(n, item, &r); err != nil {
			return AssetProposal{}, err
		}
		return p.asset(n, r)
	case ProposalKindState:
		if err := exactKeys(n, keys, stateProposalKeys, stateProposalOptionalKeys); err != nil {
			return AssetProposal{}, err
		}
		var r stateProposalReply
		if err := decodeProposal(n, item, &r); err != nil {
			return AssetProposal{}, err
		}
		return p.state(n, r)
	}
	return AssetProposal{}, unreadable("đề xuất %d có kind lạ «%s», phải là asset hoặc state", n, kind)
}

// exactKeys refuses a proposal that lacks a key of want or has a key that is
// neither in want nor in optional.
func exactKeys(n int, keys map[string]json.RawMessage, want, optional []string) error {
	var missing, extra []string
	for _, k := range want {
		if _, ok := keys[k]; !ok {
			missing = append(missing, k)
		}
	}
	for k := range keys {
		if !contains(want, k) && !contains(optional, k) {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	switch {
	case len(missing) > 0:
		return unreadable("đề xuất %d thiếu khoá %s", n, strings.Join(missing, ", "))
	case len(extra) > 0:
		return unreadable("đề xuất %d có khoá thừa %s", n, strings.Join(extra, ", "))
	}
	return nil
}

func decodeProposal(n int, raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return unreadable("đề xuất %d: %v", n, err)
	}
	return nil
}

func (p *proposalParser) asset(n int, r assetProposalReply) (AssetProposal, error) {
	bad := func(format string, a ...any) error {
		return unreadable("đề xuất %d (asset %s): %s", n, r.Name, fmt.Sprintf(format, a...))
	}
	if !assetNamePattern.MatchString(r.Name) {
		return AssetProposal{}, bad("name «%s» không phải tên thành phần PascalCase", r.Name)
	}
	if p.names[strings.ToLower(r.Name)] {
		return AssetProposal{}, bad("name «%s» trùng tài sản đã có hoặc đề xuất khác", r.Name)
	}
	if r.ConceptID != "" && !p.ctx.ConceptIDs[r.ConceptID] {
		return AssetProposal{}, bad("concept_id «%s» không có trong ngôn ngữ hình ảnh đã chốt", r.ConceptID)
	}
	if _, ok := p.ctx.Catalog.Type(r.Type); !ok {
		return AssetProposal{}, bad("%s", p.ctx.Catalog.TypeProblem(r.Type, ""))
	}
	if r.Parent != "" {
		if _, ok := p.assets[r.Parent]; !ok {
			return AssetProposal{}, bad("parent «%s» không có trong manifest", r.Parent)
		}
	}
	if r.Type == AssetTypeComponent && r.Parent == "" {
		return AssetProposal{}, bad("type %s phải có parent", AssetTypeComponent)
	}
	if !contains(AssetTiers, r.Tier) {
		return AssetProposal{}, bad("tier lạ «%s», phải là một trong: %s", r.Tier, strings.Join(AssetTiers, ", "))
	}
	if !contains(ShotSizes, r.ClosestView) {
		return AssetProposal{}, bad("closest_view lạ «%s», phải là một trong: %s", r.ClosestView, strings.Join(ShotSizes, ", "))
	}
	if pr := viewsProblem(r.Views); pr != "" {
		return AssetProposal{}, bad("%s", pr)
	}
	if pr := p.placementProblem(r); pr != "" {
		return AssetProposal{}, bad("%s", pr)
	}
	if err := p.heldIn(r, bad); err != nil {
		return AssetProposal{}, err
	}
	if len(r.States) == 0 {
		return AssetProposal{}, bad("states rỗng, cần ít nhất một trạng thái")
	}
	if pr := StatesProblem(r.States); pr != "" {
		return AssetProposal{}, bad("%s", pr)
	}
	if pr := StateViewsProblem(r.States, r.Views); pr != "" {
		return AssetProposal{}, bad("%s", pr)
	}
	stateIDs := map[string]bool{}
	for _, s := range r.States {
		stateIDs[s.StateID] = true
	}
	if len(r.Shots) == 0 {
		return AssetProposal{}, bad("shots rỗng, cần ít nhất một shot")
	}
	seen := map[string]bool{}
	for _, s := range r.Shots {
		switch {
		case p.ctx.ShotAssets[s.ShotID] == nil:
			return AssetProposal{}, bad("shot «%s» không có trong storyboard đã chốt", s.ShotID)
		case seen[s.ShotID]:
			return AssetProposal{}, bad("shot «%s» ghi hai lần", s.ShotID)
		case !stateIDs[s.State]:
			return AssetProposal{}, bad("shot %s dùng trạng thái «%s» không có trong states của đề xuất", s.ShotID, s.State)
		}
		seen[s.ShotID] = true
	}
	if strings.TrimSpace(r.Reason) == "" {
		return AssetProposal{}, bad("reason rỗng")
	}
	p.names[strings.ToLower(r.Name)] = true
	return AssetProposal{Kind: ProposalKindAsset, Status: ProposalPending, Name: r.Name, ConceptID: r.ConceptID, Type: r.Type,
		Parent: r.Parent, Tier: r.Tier, ClosestView: r.ClosestView, Views: r.Views, Scale: r.Scale, Anchor: r.Anchor, Facing: r.Facing,
		RelatedAssetID: r.RelatedAssetID, HeldIn: r.HeldIn, States: r.States, Shots: r.Shots, Reason: strings.TrimSpace(r.Reason)}, nil
}

// placementProblem describes what is wrong with the scale, anchor and facing
// of an asset proposal, or returns "": an anchor or facing outside its list, a
// ratio that does not fit its ref, or a ref that is not an asset of the
// manifest (a proposal is approved or dropped on its own, so it never sizes
// itself against another proposal).
func (p *proposalParser) placementProblem(r assetProposalReply) string {
	if pr := ChoiceProblem("anchor", r.Anchor, AssetAnchors); pr != "" {
		return pr
	}
	if pr := ChoiceProblem("facing", r.Facing, AssetFacings); pr != "" {
		return pr
	}
	if pr := ScaleShapeProblem(r.Scale); pr != "" {
		return pr
	}
	if r.Scale.Ref != "" {
		if _, ok := p.assets[r.Scale.Ref]; !ok {
			return fmt.Sprintf("scale.ref «%s» không có trong manifest", r.Scale.Ref)
		}
	}
	return ""
}

func (p *proposalParser) heldIn(r assetProposalReply, bad func(string, ...any) error) error {
	if r.RelatedAssetID == "" {
		if len(r.HeldIn) > 0 {
			return bad("held_in phải rỗng khi related_asset_id rỗng")
		}
		return nil
	}
	related, ok := p.assets[r.RelatedAssetID]
	if !ok {
		return bad("related_asset_id «%s» không có trong manifest", r.RelatedAssetID)
	}
	if len(r.HeldIn) == 0 {
		return bad("held_in rỗng, cần chỗ %s đang tả lẫn", r.RelatedAssetID)
	}
	seen := map[string]bool{}
	for _, h := range r.HeldIn {
		switch {
		case seen[h]:
			return bad("held_in ghi «%s» hai lần", h)
		case h != ProposalHeldInPortrayal && !manifestHasState(related, h):
			return bad("held_in «%s» không phải portrayal hay trạng thái của %s", h, r.RelatedAssetID)
		}
		seen[h] = true
	}
	return nil
}

func (p *proposalParser) state(n int, r stateProposalReply) (AssetProposal, error) {
	bad := func(format string, a ...any) error {
		return unreadable("đề xuất %d (state %s:%s): %s", n, r.AssetID, r.StateID, fmt.Sprintf(format, a...))
	}
	a, ok := p.assets[r.AssetID]
	if !ok {
		return AssetProposal{}, bad("asset_id «%s» không có trong manifest", r.AssetID)
	}
	if !stateIDPattern.MatchString(r.StateID) {
		return AssetProposal{}, bad("state_id «%s» phải là chữ thường tiếng Anh không dấu nối bằng gạch dưới", r.StateID)
	}
	if manifestHasState(a, r.StateID) {
		return AssetProposal{}, bad("%s đã có trạng thái «%s»", r.AssetID, r.StateID)
	}
	if p.pairs[r.AssetID+":"+r.StateID] {
		return AssetProposal{}, bad("trùng đề xuất khác cho cùng tài sản và trạng thái")
	}
	if strings.TrimSpace(r.Description) == "" {
		return AssetProposal{}, bad("description rỗng")
	}
	if pr := newStateViewsProblem(r, a); pr != "" {
		return AssetProposal{}, bad("%s", pr)
	}
	if len(r.Shots) == 0 {
		return AssetProposal{}, bad("shots rỗng, cần ít nhất một shot")
	}
	shots := make([]ProposalShot, 0, len(r.Shots))
	seen := map[string]bool{}
	for _, id := range r.Shots {
		refs := p.ctx.ShotAssets[id]
		switch {
		case refs == nil:
			return AssetProposal{}, bad("shot «%s» không có trong storyboard đã chốt", id)
		case seen[id]:
			return AssetProposal{}, bad("shot «%s» ghi hai lần", id)
		case !refs[r.AssetID]:
			return AssetProposal{}, bad("shot %s không có %s trong asset_refs", id, r.AssetID)
		}
		seen[id] = true
		shots = append(shots, ProposalShot{ShotID: id, State: r.StateID})
	}
	if strings.TrimSpace(r.Reason) == "" {
		return AssetProposal{}, bad("reason rỗng")
	}
	p.pairs[r.AssetID+":"+r.StateID] = true
	return AssetProposal{Kind: ProposalKindState, Status: ProposalPending, AssetID: r.AssetID, StateID: r.StateID,
		Description: strings.TrimSpace(r.Description), Views: r.Views, Shots: shots, Reason: strings.TrimSpace(r.Reason)}, nil
}

// newStateViewsProblem describes what is wrong with the views of a state
// proposal's new state, or returns "": a view outside the angles or listed
// twice, or one the asset does not have. The asset's views are those of the
// manifest; a manifest built before it carried views is not checked against
// them here, and the asset write at approval refuses such a view.
func newStateViewsProblem(r stateProposalReply, a ManifestAsset) string {
	state := []AssetState{{StateID: r.StateID, Description: r.Description, Views: r.Views}}
	if pr := StatesProblem(state); pr != "" {
		return pr
	}
	if len(a.Views) == 0 {
		return ""
	}
	return StateViewsProblem(append([]AssetState{{}}, state...), a.Views)
}

// ProposalShotAssets is, for each shot of a locked storyboard, the set of asset
// ids it names; a shot with no asset has an empty, non-nil set.
func ProposalShotAssets(shots []DocumentShot) map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(shots))
	for _, sh := range shots {
		set := map[string]bool{}
		for _, ref := range sh.AssetRefs {
			set[ref.AssetID] = true
		}
		out[sh.ShotID] = set
	}
	return out
}

// ProposalID is the id of the n-th proposal of a video; numbers are never reused.
func ProposalID(n int) string { return fmt.Sprintf("PRP-%03d", n) }
