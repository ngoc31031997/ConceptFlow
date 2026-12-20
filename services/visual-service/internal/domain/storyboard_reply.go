package domain

import (
	"errors"
	"fmt"
	"strings"
)

// --- assets ------------------------------------------------------------------------

// assetReply is one asset as the AI writes it in the first phase: the frame of
// the list, no description. The id and the status are the machine's: the AI names
// an existing asset through same_as, and a reply with an asset_id key is refused.
type assetReply struct {
	SameAs             string             `json:"same_as"`
	ConceptID          string             `json:"concept_id"`
	Name               string             `json:"name"`
	Type               string             `json:"type"`
	Parent             string             `json:"parent"`
	Tier               string             `json:"tier"`
	ClosestView        string             `json:"closest_view"`
	Interactions       []AssetInteraction `json:"interactions"`
	Views              []string           `json:"views"`
	Scale              AssetScale         `json:"scale"`
	Anchor             string             `json:"anchor"`
	Facing             string             `json:"facing"`
	BaseIllustrationID string             `json:"base_illustration_id"`
	Units              []string           `json:"units"`
}

type assetsReply struct {
	Assets []assetReply `json:"assets"`
}

// AssetDraft is an asset the AI proposed in the first phase, checked, not yet
// stored. SameAs is the id of the asset it keeps or revises, empty for a new one.
// Type is the AI's; Group and Kind come from the catalog entry of that type. The
// target of an interaction and the Parent are as the AI wrote them: the name of
// another asset of the list, the id of an asset the list keeps, or "";
// Scale.Ref is written the same way. ResolveInteractionTargets, ResolveParent
// and ResolveScale turn names into asset ids once every asset has one. A reply
// without scale, anchor or facing reads them as empty.
type AssetDraft struct {
	SameAs             string             `json:"same_as"`
	ConceptID          string             `json:"concept_id"`
	Name               string             `json:"name"`
	Type               string             `json:"type"`
	Group              string             `json:"group"`
	Kind               string             `json:"kind"`
	Parent             string             `json:"parent"`
	Tier               string             `json:"tier"`
	ClosestView        string             `json:"closest_view"`
	Interactions       []AssetInteraction `json:"interactions"`
	Views              []string           `json:"views"`
	Scale              AssetScale         `json:"scale"`
	Anchor             string             `json:"anchor"`
	Facing             string             `json:"facing"`
	BaseIllustrationID string             `json:"base_illustration_id"`
	Units              []string           `json:"units"`
}

// ResolveInteractionTargets returns interactions with every target that is an
// asset name turned into the asset id idByName gives it. A target that is
// already an asset id, or "", stays. It is an error when a name has no id.
func ResolveInteractionTargets(interactions []AssetInteraction, idByName map[string]string) ([]AssetInteraction, error) {
	out := make([]AssetInteraction, 0, len(interactions))
	for _, it := range interactions {
		if it.Target != "" && !IsAssetID(it.Target) {
			id, ok := idByName[it.Target]
			if !ok {
				return nil, fmt.Errorf("thao tác %s nhắm vào «%s», không có tài sản tên này", it.Verb, it.Target)
			}
			it.Target = id
		}
		out = append(out, it)
	}
	return out, nil
}

// ResolveParent returns parent as an asset id: a name becomes the id idByName
// gives it, and an id or "" stays. It is an error when a name has no id.
func ResolveParent(parent string, idByName map[string]string) (string, error) {
	if parent == "" || IsAssetID(parent) {
		return parent, nil
	}
	id, ok := idByName[parent]
	if !ok {
		return "", fmt.Errorf("tài sản cha «%s» không có trong danh sách", parent)
	}
	return id, nil
}

// ResolveScale returns s with a ref that is an asset name turned into the
// asset id idByName gives it; an id or "" stays. It is an error when a name has
// no id.
func ResolveScale(s AssetScale, idByName map[string]string) (AssetScale, error) {
	if s.Ref == "" || IsAssetID(s.Ref) {
		return s, nil
	}
	id, ok := idByName[s.Ref]
	if !ok {
		return s, fmt.Errorf("scale.ref «%s» không có trong danh sách", s.Ref)
	}
	s.Ref = id
	return s, nil
}

// AssetsReplyContext is what the asset list reply is checked against.
type AssetsReplyContext struct {
	// Catalog is the asset types rendering offers.
	Catalog AssetCatalog
	// ConceptIDs are the concept ids of the locked visual concept's
	// representation rules.
	ConceptIDs map[string]bool
	// PlanUnits are the unit ids of the locked visual plan.
	PlanUnits map[string]bool
	// Library maps the id of every approved library drawing to its kind.
	Library map[string]string
	// Current are the ids of the assets the project has; InUse those among them
	// that shots use.
	Current map[string]bool
	InUse   map[string]bool
	// CreatorScaleRefs maps a current asset whose scale the Creator wrote to the
	// asset its scale compares with; the reply may not drop that asset while it
	// keeps the first.
	CreatorScaleRefs map[string]string
}

// ConceptIDs returns the concept ids of the representation rules: characters,
// objects, invisible things and scientific concepts.
func ConceptIDs(rr RepresentationRules) map[string]bool {
	out := map[string]bool{}
	for _, t := range rr.Characters.Items {
		out[t.ConceptID] = true
	}
	for _, t := range rr.Objects {
		out[t.ConceptID] = true
	}
	for _, t := range rr.Invisible {
		out[t.ConceptID] = true
	}
	for _, c := range rr.ScientificConcepts {
		out[c.ConceptID] = true
	}
	return out
}

// PaletteTokenSet returns the tokens of the palette.
func PaletteTokenSet(cs ColorSystem) map[string]bool {
	out := map[string]bool{}
	for _, s := range cs.Palette {
		out[s.Token] = true
	}
	return out
}

func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// ParseAssetsReply reads the AI's asset list. The reply is unusable, and nothing
// is stored, when it has an unknown key, no asset, a concept_id outside the
// representation rules (a backdrop may have none), a unit outside the plan or
// listed twice, a base illustration that is not an approved library drawing of
// the asset's drawer kind (DrawKind), a type outside the catalog (the group and
// kind come from the type), a parent that is not the name of another asset of the
// list (named by one asset only) or the id of an asset the list keeps, that is the
// asset itself or closes a loop of parents, or a missing parent on a component, a
// tier or closest_view outside its list, views that are empty, repeated or outside the angles, an interaction
// with an unknown verb, an empty part or a target that is neither "", the name
// of another asset of the list (named by one asset only) nor the id of an asset
// the list keeps through same_as, a name that is not a PascalCase component
// name, a same_as naming no current asset or one twice, an anchor or facing
// outside its list, a scale whose ratio does not fit its ref or whose ref is
// not "", the name of another asset of the list (named by one asset only) nor
// the id of another asset the list keeps, or when it drops an asset that shots
// use or that the scale the Creator wrote on a kept asset compares with.
func ParseAssetsReply(raw []byte, ctx AssetsReplyContext) ([]AssetDraft, error) {
	var r assetsReply
	if err := decodeReply(raw, &r); err != nil {
		return nil, err
	}
	if len(r.Assets) == 0 {
		return nil, unreadable("không có tài sản nào")
	}
	out := make([]AssetDraft, 0, len(r.Assets))
	kept := map[string]bool{}
	for i, ra := range r.Assets {
		n := i + 1
		at, ok := ctx.Catalog.Type(ra.Type)
		if !ok {
			return nil, unreadable("tài sản %d có %s", n, ctx.Catalog.TypeProblem(ra.Type, ""))
		}
		if at.TypeID == AssetTypeComponent && ra.Parent == "" {
			return nil, unreadable("tài sản %d (%s) có type %s nhưng không ghi parent", n, ra.Name, AssetTypeComponent)
		}
		if ra.Parent == ra.Name {
			return nil, unreadable("tài sản %d (%s) làm cha của chính nó", n, ra.Name)
		}
		if !contains(AssetTiers, ra.Tier) {
			return nil, unreadable("tài sản %d có tier lạ «%s»", n, ra.Tier)
		}
		if !contains(ShotSizes, ra.ClosestView) {
			return nil, unreadable("tài sản %d có closest_view lạ «%s», phải là một trong: %s", n, ra.ClosestView, strings.Join(ShotSizes, ", "))
		}
		if p := viewsProblem(ra.Views); p != "" {
			return nil, unreadable("tài sản %d: %s", n, p)
		}
		for _, it := range ra.Interactions {
			if !contains(InteractionVerbs, it.Verb) {
				return nil, unreadable("tài sản %d có thao tác lạ «%s», phải là một trong: %s", n, it.Verb, strings.Join(InteractionVerbs, ", "))
			}
			if strings.TrimSpace(it.Part) == "" {
				return nil, unreadable("tài sản %d có thao tác %s không ghi bộ phận (part)", n, it.Verb)
			}
		}
		if p := ChoiceProblem("anchor", ra.Anchor, AssetAnchors); p != "" {
			return nil, unreadable("tài sản %d (%s): %s", n, ra.Name, p)
		}
		if p := ChoiceProblem("facing", ra.Facing, AssetFacings); p != "" {
			return nil, unreadable("tài sản %d (%s): %s", n, ra.Name, p)
		}
		if p := ScaleShapeProblem(ra.Scale); p != "" {
			return nil, unreadable("tài sản %d (%s): %s", n, ra.Name, p)
		}
		if !assetNamePattern.MatchString(ra.Name) {
			return nil, unreadable("tài sản %d có tên «%s» không phải tên thành phần PascalCase", n, ra.Name)
		}
		switch {
		case ra.ConceptID == "" && at.Kind == AssetKindBackdrop:
		case !ctx.ConceptIDs[ra.ConceptID]:
			return nil, unreadable("tài sản %d (%s) có concept_id lạ «%s», không có trong quy tắc thể hiện", n, ra.Name, ra.ConceptID)
		}
		seenUnit := map[string]bool{}
		for _, u := range ra.Units {
			if !ctx.PlanUnits[u] {
				return nil, unreadable("tài sản %d (%s) có unit lạ «%s», không có trong kế hoạch hình", n, ra.Name, u)
			}
			if seenUnit[u] {
				return nil, unreadable("tài sản %d (%s) ghi unit «%s» hai lần", n, ra.Name, u)
			}
			seenUnit[u] = true
		}
		if ra.BaseIllustrationID != "" {
			kind, ok := ctx.Library[ra.BaseIllustrationID]
			if !ok {
				return nil, unreadable("tài sản %d (%s) lấy hình gốc «%s» không có trong thư viện đã duyệt", n, ra.Name, ra.BaseIllustrationID)
			}
			if kind != DrawKind(at.Kind) {
				return nil, unreadable("tài sản %d (%s) là %s, vẽ bằng bộ vẽ %s, nhưng hình gốc «%s» là %s", n, ra.Name, at.Kind, DrawKind(at.Kind), ra.BaseIllustrationID, kind)
			}
		}
		if ra.SameAs != "" {
			if !ctx.Current[ra.SameAs] {
				return nil, unreadable("tài sản %d ghi same_as «%s», không có tài sản này", n, ra.SameAs)
			}
			if kept[ra.SameAs] {
				return nil, unreadable("tài sản %s được ghi hai lần", ra.SameAs)
			}
			kept[ra.SameAs] = true
		}
		out = append(out, AssetDraft{
			SameAs: ra.SameAs, ConceptID: ra.ConceptID, Name: ra.Name, Type: at.TypeID, Group: at.GroupID, Kind: at.Kind,
			Parent: ra.Parent, Tier: ra.Tier, ClosestView: ra.ClosestView, Interactions: nonNilInteractions(ra.Interactions), Views: ra.Views,
			Scale: ra.Scale, Anchor: ra.Anchor, Facing: ra.Facing, BaseIllustrationID: ra.BaseIllustrationID, Units: nonNil(ra.Units),
		})
	}
	if err := checkInteractionTargets(out, kept); err != nil {
		return nil, err
	}
	if err := checkParents(out, kept); err != nil {
		return nil, err
	}
	if err := checkScaleRefs(out, kept); err != nil {
		return nil, err
	}
	for id := range ctx.InUse {
		if ctx.Current[id] && !kept[id] {
			return nil, unreadable("bỏ mất %s, tài sản đang được shot dùng; giữ lại với same_as «%s»", id, id)
		}
	}
	for id, ref := range ctx.CreatorScaleRefs {
		if kept[id] && ctx.Current[ref] && !kept[ref] {
			return nil, unreadable("bỏ mất %s, tài sản mà cỡ Creator ghi cho %s so với; giữ lại với same_as «%s»", ref, id, ref)
		}
	}
	return out, nil
}

// checkScaleRefs checks the scale ref of every draft: "", the name of another
// draft that no other draft shares, or the id of another asset the list keeps.
func checkScaleRefs(drafts []AssetDraft, kept map[string]bool) error {
	names := map[string]int{}
	for _, d := range drafts {
		names[d.Name]++
	}
	for i, d := range drafts {
		r := d.Scale.Ref
		switch {
		case r == "":
		case r == d.Name || (d.SameAs != "" && r == d.SameAs):
			return unreadable("tài sản %d (%s) có scale.ref là chính nó", i+1, d.Name)
		case kept[r], names[r] == 1:
		case names[r] > 1:
			return unreadable("tài sản %d (%s) có scale.ref «%s», tên này trùng ở nhiều tài sản", i+1, d.Name, r)
		default:
			return unreadable("tài sản %d (%s) có scale.ref «%s», không phải tên một tài sản khác trong danh sách hay mã một tài sản được giữ", i+1, d.Name, r)
		}
	}
	return nil
}

// checkInteractionTargets checks the target of every interaction of the drafts:
// "", the name of a draft that no other draft shares, or the id of an asset the
// list keeps.
func checkInteractionTargets(drafts []AssetDraft, kept map[string]bool) error {
	names := map[string]int{}
	for _, d := range drafts {
		names[d.Name]++
	}
	for i, d := range drafts {
		for _, it := range d.Interactions {
			t := it.Target
			switch {
			case t == "", kept[t], names[t] == 1:
			case names[t] > 1:
				return unreadable("tài sản %d (%s) có thao tác %s nhắm vào «%s», tên này trùng ở nhiều tài sản", i+1, d.Name, it.Verb, t)
			default:
				return unreadable("tài sản %d (%s) có thao tác %s nhắm vào «%s», không phải tên một tài sản trong danh sách hay mã một tài sản được giữ", i+1, d.Name, it.Verb, t)
			}
		}
	}
	return nil
}

// checkParents checks the parent of every draft: "", the name of a draft that no
// other draft shares, or the id of an asset the list keeps; and that the parents
// of the drafts do not come back to the draft they start from.
func checkParents(drafts []AssetDraft, kept map[string]bool) error {
	names := map[string]int{}
	byName := map[string]AssetDraft{}
	for _, d := range drafts {
		names[d.Name]++
		byName[d.Name] = d
	}
	for i, d := range drafts {
		p := d.Parent
		switch {
		case p == "", kept[p], names[p] == 1:
		case names[p] > 1:
			return unreadable("tài sản %d (%s) có parent «%s», tên này trùng ở nhiều tài sản", i+1, d.Name, p)
		default:
			return unreadable("tài sản %d (%s) có parent «%s», không phải tên một tài sản trong danh sách hay mã một tài sản được giữ", i+1, d.Name, p)
		}
		seen := map[string]bool{d.Name: true}
		for p != "" && names[p] == 1 {
			if seen[p] {
				return unreadable("tài sản %d (%s) và tài sản cha của nó tạo vòng cha con", i+1, d.Name)
			}
			seen[p] = true
			p = byName[p].Parent
		}
	}
	return nil
}

// --- the detail of one asset -----------------------------------------------------

// AssetDetail is what the second phase writes for one asset: how it feels and
// how it looks, what it must not imply, its colours, the entries of the visual
// concept it follows, its states with the views each is drawn from, its moving
// parts and layers, the fixed text drawn on it and, for a backdrop, its layout
// (nil when none). A reply without appearance, content, backdrop_layout or the
// views of a state reads them as empty.
type AssetDetail struct {
	Portrayal      string              `json:"portrayal"`
	Appearance     string              `json:"appearance"`
	MustNotImply   []string            `json:"must_not_imply"`
	PaletteTokens  []string            `json:"palette_tokens"`
	VisualRuleRefs []string            `json:"visual_rule_refs"`
	States         []AssetState        `json:"states"`
	Articulation   []AssetArticulation `json:"articulation"`
	Content        []AssetContent      `json:"content"`
	BackdropLayout *BackdropLayout     `json:"backdrop_layout"`
}

// AssetDetailContext is what the detail reply of one asset is checked against.
type AssetDetailContext struct {
	// Palette are the tokens of the locked palette; VisualRules the refs the
	// locked visual concept offers (StoryboardInput.VisualRuleRefs).
	Palette     map[string]bool
	VisualRules map[string]bool
	// Type is the asset's catalog entry; nil for an asset that has no type, whose
	// detail needs no state and no moving part by type.
	Type *AssetType
	// InteractionParts are the parts the asset's interactions act with; each
	// needs an articulation entry of its own.
	InteractionParts []string
	// Group and Kind are the asset's; content is only for a ContentGroups group
	// and a layout only for a backdrop. Views are the asset's views, which the
	// views of its states are taken from.
	Group string
	Kind  string
	Views []string
}

type assetDetailReply struct {
	Detail *AssetDetail `json:"detail"`
}

// ParseAssetDetailReply reads the AI's detail of one asset. The reply is
// unusable, and nothing is stored, when it has an unknown key (at any depth),
// no detail object, an empty portrayal, a palette token outside the palette, a
// visual rule ref the locked concept does not have or lists twice, no state, a
// state whose id is not snake_case, repeats or has no description, a moving part
// with an empty part or pivot, a view of a state outside the angles, repeated
// or not among the asset's views (the first state's views are not read), fixed
// text on an asset outside the content groups or with a malformed or repeated
// slot or empty text, a layout on an asset that is not a backdrop or that is
// malformed (BackdropLayoutProblem), a slot or layer with no moving part of its
// name; and, for an asset that has a type, no moving part where the type needs
// them, or an interaction part that has no moving part of its name. Every asset
// is drawn in its first state, so it needs one whatever its type. A layout
// written as {} is none.
func ParseAssetDetailReply(raw []byte, ctx AssetDetailContext) (AssetDetail, error) {
	var r assetDetailReply
	if err := decodeReply(raw, &r); err != nil {
		return AssetDetail{}, err
	}
	if r.Detail == nil {
		return AssetDetail{}, unreadable("không có khoá detail")
	}
	d := *r.Detail
	if strings.TrimSpace(d.Portrayal) == "" {
		return AssetDetail{}, unreadable("detail thiếu portrayal")
	}
	for _, t := range d.PaletteTokens {
		if !ctx.Palette[t] {
			return AssetDetail{}, unreadable("detail dùng token màu lạ «%s», không có trong bảng màu", t)
		}
	}
	if p := RuleRefsProblem(d.VisualRuleRefs, ctx.VisualRules); p != "" {
		return AssetDetail{}, unreadable("detail: %s", p)
	}
	if len(d.States) == 0 {
		return AssetDetail{}, unreadable("detail thiếu states: tài sản cần ít nhất một trạng thái")
	}
	if p := StatesProblem(d.States); p != "" {
		return AssetDetail{}, unreadable("detail: %s", p)
	}
	if p := StateViewsProblem(d.States, ctx.Views); p != "" {
		return AssetDetail{}, unreadable("detail: %s", p)
	}
	if p := ContentProblem(d.Content, ctx.Group); p != "" {
		return AssetDetail{}, unreadable("detail: %s", p)
	}
	if d.BackdropLayout != nil && d.BackdropLayout.IsEmpty() {
		d.BackdropLayout = nil
	}
	if p := BackdropLayoutProblem(d.BackdropLayout, ctx.Kind); p != "" {
		return AssetDetail{}, unreadable("detail: %s", p)
	}
	parts := map[string]bool{}
	for _, a := range d.Articulation {
		if strings.TrimSpace(a.Part) == "" || strings.TrimSpace(a.Pivot) == "" {
			return AssetDetail{}, unreadable("detail có bộ phận cử động thiếu part hoặc pivot («%s» @ «%s»)", a.Part, a.Pivot)
		}
		parts[a.Part] = true
	}
	for _, c := range d.Content {
		if !parts[c.Slot] {
			return AssetDetail{}, unreadable("detail thiếu bộ phận «%s» trong articulation: content dùng slot này", c.Slot)
		}
	}
	if d.BackdropLayout != nil {
		for _, l := range d.BackdropLayout.Layers {
			if !parts[l.Layer] {
				return AssetDetail{}, unreadable("detail thiếu bộ phận «%s» trong articulation: backdrop_layout có lớp này", l.Layer)
			}
		}
		d.BackdropLayout.FreeZones = nonNil(d.BackdropLayout.FreeZones)
	}
	if t := ctx.Type; t != nil {
		if t.NeedsArticulation && len(d.Articulation) == 0 {
			return AssetDetail{}, unreadable("detail thiếu articulation: tài sản loại %s cần bộ phận cử động", t.TypeID)
		}
		for _, part := range ctx.InteractionParts {
			if !parts[part] {
				return AssetDetail{}, unreadable("detail thiếu bộ phận «%s» trong articulation: thao tác của tài sản dùng nó", part)
			}
		}
	}
	d.MustNotImply, d.PaletteTokens, d.VisualRuleRefs = nonNil(d.MustNotImply), nonNil(d.PaletteTokens), nonNil(d.VisualRuleRefs)
	d.Appearance = strings.TrimSpace(d.Appearance)
	d.States = nonNilStates(d.States)
	for i := range d.States {
		d.States[i].Views = nonNil(d.States[i].Views)
	}
	d.Articulation = nonNilArticulation(d.Articulation)
	d.Content = NonNilContent(d.Content)
	return d, nil
}

// --- the shots of one unit -------------------------------------------------------------

// shotReply is one shot as the AI writes it. The id, the unit, the beat and the
// status are the machine's.
type shotReply struct {
	ScriptRefs    []string        `json:"script_refs"`
	ShotPurpose   string          `json:"shot_purpose"`
	Composition   ShotComposition `json:"composition"`
	ActionSummary string          `json:"action_summary"`
	OnScreenText  []ShotLabel     `json:"on_screen_text"`
	AssetRefs     []AssetRef      `json:"asset_refs"`
	Notes         []string        `json:"notes"`
}

type shotsReply struct {
	Shots []shotReply `json:"shots"`
}

// ShotsReplyContext is what the reply for one unit is checked against.
type ShotsReplyContext struct {
	// UnitRefs are the script line ids of the unit.
	UnitRefs []string
	// ApprovedAssets are the approved assets by id.
	ApprovedAssets map[string]StoryboardAsset
	// Typography holds the word limit of on-screen text.
	Typography Typography
}

// ParseShotsReply reads the AI's shots of one unit and returns them without ids,
// pending, with split_screen turned into the two halves of a split frame. The
// reply is unusable, and nothing is stored, when it has an unknown key or no
// shot; a shot covers no line, a line outside the unit, or leaves a line of the
// unit with no shot; names an asset that is not approved or names one with two
// different states (an exact repeat is dropped), gives an asset a state it does not have or none when it has states (an asset
// with no states takes ""); has a position or camera view outside the vocabularies, a split_screen without exactly two
// objects, an asset id as subject that asset_refs lacks, or an angle outside the
// views of the asset it is set for; or has an on-screen
// label that is not a {text, target, style} object, has empty text, a target
// that is not drawn in the frame or a style outside sign, print and callout.
func ParseShotsReply(raw []byte, ctx ShotsReplyContext) ([]Shot, error) {
	var r shotsReply
	if err := decodeReply(raw, &r); err != nil {
		return nil, err
	}
	if len(r.Shots) == 0 {
		return nil, unreadable("không có shot nào")
	}
	covered := map[string]bool{}
	out := make([]Shot, 0, len(r.Shots))
	for i, rs := range r.Shots {
		n := i + 1
		if len(rs.ScriptRefs) == 0 {
			return nil, unreadable("shot %d không phủ câu nào", n)
		}
		for _, ref := range rs.ScriptRefs {
			if !contains(ctx.UnitRefs, ref) {
				return nil, unreadable("shot %d phủ câu «%s» không thuộc unit", n, ref)
			}
			covered[ref] = true
		}
		if strings.TrimSpace(rs.ShotPurpose) == "" || strings.TrimSpace(rs.ActionSummary) == "" {
			return nil, unreadable("shot %d thiếu shot_purpose hoặc action_summary", n)
		}
		comp, refs, err := checkShotLayout(rs.Composition, rs.AssetRefs, ctx.ApprovedAssets)
		if err != nil {
			return nil, unreadable("shot %d: %v", n, err)
		}
		if p := LabelsProblem(rs.OnScreenText, comp, refs); p != "" {
			return nil, unreadable("shot %d: %s", n, p)
		}
		sh := Shot{ScriptRefs: rs.ScriptRefs, ShotPurpose: rs.ShotPurpose, Composition: comp, ActionSummary: rs.ActionSummary,
			OnScreenText: rs.OnScreenText, AssetRefs: refs, Notes: rs.Notes, Status: UnitPending}
		sh.normalize()
		out = append(out, sh)
	}
	var missing []string
	for _, ref := range ctx.UnitRefs {
		if !covered[ref] {
			missing = append(missing, ref)
		}
	}
	if len(missing) > 0 {
		return nil, unreadable("các shot không phủ câu %s của unit", strings.Join(missing, ", "))
	}
	return out, nil
}

// checkShotLayout checks the layout of a shot as the AI wrote it and returns the
// composition with split_screen turned into the two halves of a split frame,
// and the asset references with exact repeats (same asset and same state)
// dropped, since a repeat says nothing new. It is an error when asset_refs names
// an asset that is not approved or names one with two different states (a frame
// shows each asset in one state), gives an asset a state it does not have, or
// none although the asset has states (refStateProblem), the composition is outside the vocabularies or misses a part (see
// compositionProblems), split_screen lacks two objects, an asset id placed as
// subject or main object is missing from asset_refs, or an angle is not one of
// the views of the asset it is set for (anglesProblems). A free name (a
// character that is not an asset) needs no asset reference.
func checkShotLayout(c ShotComposition, assetRefs []AssetRef, approved map[string]StoryboardAsset) (ShotComposition, []AssetRef, error) {
	stateOf := map[string]string{}
	refs := make([]AssetRef, 0, len(assetRefs))
	for _, ref := range assetRefs {
		a, ok := approved[ref.AssetID]
		if !ok {
			return c, nil, fmt.Errorf("dùng tài sản «%s» không có trong danh sách đã duyệt", ref.AssetID)
		}
		if state, seen := stateOf[ref.AssetID]; seen {
			if state == ref.State {
				continue
			}
			return c, nil, fmt.Errorf("asset_refs ghi tài sản «%s» hai lần, mỗi tài sản chỉ một trạng thái trong một khung", ref.AssetID)
		}
		stateOf[ref.AssetID] = ref.State
		if p := refStateProblem(ref, a, true); p != "" {
			return c, nil, errors.New(p)
		}
		refs = append(refs, ref)
	}
	comp, err := NormalizeComposition(c)
	if err != nil {
		return c, nil, err
	}
	if bad := compositionProblems(comp); len(bad) > 0 {
		return c, nil, errors.New(bad[0])
	}
	if missing := placedAssetMissing(comp, refs); missing != "" {
		return c, nil, fmt.Errorf("đặt %s vào bố cục nhưng asset_refs không có nó", missing)
	}
	if bad := anglesProblems(comp, approved); len(bad) > 0 {
		return c, nil, errors.New(bad[0])
	}
	return comp, refs, nil
}

// placedAssetMissing returns the first asset id the composition places as
// subject or main object that assetRefs lacks, or "".
func placedAssetMissing(c ShotComposition, assetRefs []AssetRef) string {
	for _, name := range []string{c.Subject, c.MainObject} {
		if IsAssetID(name) && !hasRef(assetRefs, name) {
			return name
		}
	}
	return ""
}

// MergeShots puts the AI's shots in place of the unit's stored ones. The AI names
// no shot ids, so shots match by place: the n-th new shot takes the id and the
// fields the Creator wrote in the n-th stored one, and shots past the stored ones
// take the next numbers from nextSeq, the project's counter. A stored shot the
// new list has no place for goes, and its number is not given again; it is an
// error to drop one the Creator edited. Every shot goes back to review. It returns
// the merged unit with its counter and the Creator's fields that still stand.
func MergeShots(fresh []Shot, old UnitShots, creatorFields []string, nextSeq int) (UnitShots, []string, error) {
	if nextSeq < 1 {
		nextSeq = 1
	}
	out := UnitShots{Shots: make([]Shot, 0, len(fresh)), NextSeq: nextSeq}
	kept := []string{}
	for i, sh := range fresh {
		if i < len(old.Shots) {
			o := old.Shots[i]
			sh.ShotID = o.ShotID
			for _, f := range fieldsOfUnit(creatorFields, o.ShotID) {
				switch f {
				case "script_refs":
					sh.ScriptRefs = o.ScriptRefs
				case "shot_purpose":
					sh.ShotPurpose = o.ShotPurpose
				case "composition":
					sh.Composition = o.Composition
				case "action_summary":
					sh.ActionSummary = o.ActionSummary
				case "on_screen_text":
					sh.OnScreenText = o.OnScreenText
				case "asset_refs":
					sh.AssetRefs = o.AssetRefs
				case "notes":
					sh.Notes = o.Notes
				default:
					continue
				}
				kept = append(kept, ShotCreatorField(o.ShotID, f))
			}
		} else {
			sh.ShotID = ShotID(out.NextSeq)
			out.NextSeq++
		}
		sh.Status = UnitPending
		sh.normalize()
		out.Shots = append(out.Shots, sh)
	}
	for _, o := range old.Shots[min(len(fresh), len(old.Shots)):] {
		if len(fieldsOfUnit(creatorFields, o.ShotID)) > 0 {
			return UnitShots{}, nil, unreadable("bỏ mất %s, shot Creator đã sửa tay; viết đủ số shot để giữ lại nó", o.ShotID)
		}
	}
	for _, sh := range out.Shots {
		if n := ShotSeq(sh.ShotID); n >= out.NextSeq {
			out.NextSeq = n + 1
		}
	}
	if old.NextSeq > out.NextSeq {
		out.NextSeq = old.NextSeq
	}
	return out, kept, nil
}

// --- review --------------------------------------------------------------------------

// ParseStoryboardReviewReply reads the AI's review of the storyboard. A finding
// names a shot, a unit of the plan or an asset, and a field the Creator can write
// in a shot or an asset; a unit has no field of its own.
func ParseStoryboardReviewReply(raw []byte, prev ReviewState, shotIDs, unitIDs, assetIDs map[string]bool) (ReviewReply, error) {
	return parseReviewReply(raw, prev, func(f ReviewReplyItem) string {
		var fields []string
		switch {
		case shotIDs[f.UnitKey]:
			fields = ShotEditableFields
		case assetIDs[f.UnitKey]:
			fields = AssetEditableFields
		case unitIDs[f.UnitKey]:
		default:
			return "nói về shot, unit hay tài sản lạ «" + f.UnitKey + "»"
		}
		if f.Field != "" && !contains(fields, f.Field) {
			return "nói về trường lạ «" + f.Field + "»"
		}
		return ""
	})
}
