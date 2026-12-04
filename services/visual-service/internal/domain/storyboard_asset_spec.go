package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The richer description of an asset: its type from rendering's catalog, the
// asset it is attached to, the entries of the locked visual concept it follows
// and the states it is drawn in. Rendering owns the catalog; visual-service reads
// it (GET /v1/asset-types) and never keeps a copy.

// AssetTypeComponent is the type of an asset that is a part attached to another
// asset; it always names that asset as its parent.
const AssetTypeComponent = "component"

// AssetGroup is one group of the asset types.
type AssetGroup struct {
	GroupID string `json:"group_id"`
	Label   string `json:"label"`
}

// AssetType is one type of asset with its default requirements. Kind is the
// drawer kind of the type; NeedsArticulation says an asset of this type declares
// its moving parts before it is drawn, NeedsStates that it is expected to have
// states, and LayerHints is a short hint about the layers and anchor points the
// type needs.
type AssetType struct {
	TypeID            string `json:"type_id"`
	GroupID           string `json:"group_id"`
	Kind              string `json:"kind"`
	Label             string `json:"label"`
	NeedsArticulation bool   `json:"needs_articulation"`
	NeedsStates       bool   `json:"needs_states"`
	LayerHints        string `json:"layer_hints"`
}

// AssetCatalog is the groups and types rendering offers.
type AssetCatalog struct {
	Groups []AssetGroup `json:"groups"`
	Types  []AssetType  `json:"types"`
}

// Type returns the type with id typeID.
func (c AssetCatalog) Type(typeID string) (AssetType, bool) {
	for _, t := range c.Types {
		if t.TypeID == typeID {
			return t, true
		}
	}
	return AssetType{}, false
}

// Group returns the group with id groupID.
func (c AssetCatalog) Group(groupID string) (AssetGroup, bool) {
	for _, g := range c.Groups {
		if g.GroupID == groupID {
			return g, true
		}
	}
	return AssetGroup{}, false
}

// TypeIDs lists the type ids in catalog order.
func (c AssetCatalog) TypeIDs() []string {
	out := make([]string, 0, len(c.Types))
	for _, t := range c.Types {
		out = append(out, t.TypeID)
	}
	return out
}

// TypeProblem describes what is wrong with the type typeID of an asset of kind
// kind (kind may be "" when the caller has none to compare), or returns "": a
// type outside the catalog, or a kind that is not the type's own.
func (c AssetCatalog) TypeProblem(typeID, kind string) string {
	t, ok := c.Type(typeID)
	switch {
	case !ok:
		return fmt.Sprintf("type «%s» không thuộc bộ loại tài sản (%s)", typeID, strings.Join(c.TypeIDs(), ", "))
	case kind != "" && kind != t.Kind:
		return fmt.Sprintf("kind «%s» không khớp type «%s» (kind của type là %s)", kind, typeID, t.Kind)
	}
	return ""
}

// stateIDPattern is a state id: ASCII snake_case.
var stateIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

// AssetState is one visible state of an asset: a short id and a sentence saying
// how the asset looks in it. The first state of an asset is its default.
type AssetState struct {
	StateID     string `json:"state_id"`
	Description string `json:"description"`
}

// StatesProblem describes what is wrong with a list of states, or returns "":
// an id that is not ASCII snake_case, an id listed twice, or an empty
// description.
func StatesProblem(states []AssetState) string {
	seen := map[string]bool{}
	for _, s := range states {
		switch {
		case !stateIDPattern.MatchString(s.StateID):
			return fmt.Sprintf("state_id «%s» phải là chữ thường tiếng Anh không dấu nối bằng gạch dưới", s.StateID)
		case seen[s.StateID]:
			return fmt.Sprintf("state_id «%s» bị ghi hai lần", s.StateID)
		case strings.TrimSpace(s.Description) == "":
			return fmt.Sprintf("trạng thái «%s» thiếu description", s.StateID)
		}
		seen[s.StateID] = true
	}
	return ""
}

// StateIDs lists the state ids of the asset in order.
func (a StoryboardAsset) StateIDs() []string {
	out := make([]string, 0, len(a.States))
	for _, s := range a.States {
		out = append(out, s.StateID)
	}
	return out
}

// HasState reports whether the asset has a state with id stateID.
func (a StoryboardAsset) HasState(stateID string) bool {
	for _, s := range a.States {
		if s.StateID == stateID {
			return true
		}
	}
	return false
}

// JoinStates renders states on one line for a prompt, each as
// "state_id — description", separated by " | ", or "" when there is none.
func JoinStates(list []AssetState) string {
	parts := make([]string, 0, len(list))
	for _, s := range list {
		parts = append(parts, fmt.Sprintf("%s — %s", s.StateID, s.Description))
	}
	return strings.Join(parts, " | ")
}

func nonNilStates(l []AssetState) []AssetState {
	if l == nil {
		return []AssetState{}
	}
	return l
}

// AssetRef is an asset a shot uses and the state it is in. State is the id of
// one of the asset's states; empty means the asset's first state, or that the
// asset has no states.
type AssetRef struct {
	AssetID string `json:"asset_id"`
	State   string `json:"state"`
}

// String renders the reference for a prompt: the asset id, then the state in
// brackets when there is one.
func (r AssetRef) String() string {
	if r.State == "" {
		return r.AssetID
	}
	return fmt.Sprintf("%s [%s]", r.AssetID, r.State)
}

// UnmarshalJSON reads a reference in either form: the object {asset_id, state},
// or a plain asset id string, which is the same reference with no state. An
// object with another key is refused.
func (r *AssetRef) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if string(raw) == "null" {
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var id string
		if err := json.Unmarshal(raw, &id); err != nil {
			return err
		}
		*r = AssetRef{AssetID: id}
		return nil
	}
	type plain AssetRef
	var p plain
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return err
	}
	*r = AssetRef(p)
	return nil
}

// AssetRefIDs lists the asset ids of refs in order.
func AssetRefIDs(refs []AssetRef) []string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		out = append(out, r.AssetID)
	}
	return out
}

// hasRef reports whether refs names the asset id.
func hasRef(refs []AssetRef, id string) bool {
	for _, r := range refs {
		if r.AssetID == id {
			return true
		}
	}
	return false
}

// RefState returns the state refs gives asset id and whether refs names it.
func RefState(refs []AssetRef, id string) (string, bool) {
	for _, r := range refs {
		if r.AssetID == id {
			return r.State, true
		}
	}
	return "", false
}

func nonNilRefs(l []AssetRef) []AssetRef {
	if l == nil {
		return []AssetRef{}
	}
	return l
}

// RefsOf builds references with no state from asset ids.
func RefsOf(ids ...string) []AssetRef {
	out := make([]AssetRef, 0, len(ids))
	for _, id := range ids {
		out = append(out, AssetRef{AssetID: id})
	}
	return out
}

// refStateProblem describes what is wrong with the state a shot gives one asset,
// or returns "". strict is for a reply the AI wrote, where an asset that has
// states must be given one; a stored shot may leave the state empty, which means
// the asset's first state.
func refStateProblem(ref AssetRef, a StoryboardAsset, strict bool) string {
	switch {
	case ref.State == "" && (!strict || len(a.States) == 0):
		return ""
	case len(a.States) == 0:
		return fmt.Sprintf("tài sản «%s» không có trạng thái nào mà asset_refs ghi state «%s»", ref.AssetID, ref.State)
	case ref.State == "":
		return fmt.Sprintf("tài sản «%s» có trạng thái nên asset_refs phải ghi state, một trong: %s", ref.AssetID, strings.Join(a.StateIDs(), ", "))
	case !a.HasState(ref.State):
		return fmt.Sprintf("tài sản «%s» không có trạng thái «%s» (có: %s)", ref.AssetID, ref.State, strings.Join(a.StateIDs(), ", "))
	}
	return ""
}

// RefsStateProblem describes what is wrong with the states a stored list of
// references gives the assets it names, or returns "": a state the asset does not
// have. An empty state is the asset's first state and always fits; an asset that
// is not in assets is left to the check of the assets a shot uses.
func RefsStateProblem(refs []AssetRef, assets map[string]StoryboardAsset) string {
	for _, ref := range refs {
		if a, ok := assets[ref.AssetID]; ok {
			if p := refStateProblem(ref, a, false); p != "" {
				return p
			}
		}
	}
	return ""
}

// VisualRule is one entry of the locked visual concept an asset can follow: a
// key path into the document and a summary of what the entry says.
type VisualRule struct {
	Ref     string
	Summary string
}

// visualLanguageRules are the rule lists of the visual language an asset's look
// follows; the composition rules shape frames, not assets, and are left out.
var visualLanguageRules = []string{"shape_rules", "line_rules", "lighting_rules", "depth_rules", "surface_rules", "layout_rules"}

// VisualRules lists the entries of the locked visual concept an asset can name
// in visual_rule_refs: each non-empty rule list of the visual language
// (visual_language.shape_rules, ...), the palette and contrast of the colour
// system (color_system.palette, color_system.contrast) and every entry of the
// representation rules (representation_rules.characters.<concept_id>,
// representation_rules.objects.<concept_id>,
// representation_rules.invisible.<concept_id>,
// representation_rules.scientific_concepts.<concept_id>).
func (in StoryboardInput) VisualRules() []VisualRule {
	doc := in.Seq.Concept
	var out []VisualRule
	add := func(ref, summary string) { out = append(out, VisualRule{Ref: ref, Summary: summary}) }
	vl := map[string][]string{
		"shape_rules": doc.VisualLanguage.ShapeRules, "line_rules": doc.VisualLanguage.LineRules,
		"lighting_rules": doc.VisualLanguage.LightingRules, "depth_rules": doc.VisualLanguage.DepthRules,
		"surface_rules": doc.VisualLanguage.SurfaceRules, "layout_rules": doc.VisualLanguage.LayoutRules,
	}
	for _, name := range visualLanguageRules {
		if len(vl[name]) > 0 {
			add("visual_language."+name, strings.Join(vl[name], "; "))
		}
	}
	cs := doc.ColorSystem
	if len(cs.Palette) > 0 {
		tokens := make([]string, 0, len(cs.Palette))
		for _, s := range cs.Palette {
			tokens = append(tokens, s.Token)
		}
		add("color_system.palette", "token: "+strings.Join(tokens, ", "))
	}
	if cs.Contrast.SubjectVsBg != "" {
		add("color_system.contrast", cs.Contrast.SubjectVsBg)
	}
	rr := doc.RepresentationRules.RepresentationRules
	for _, t := range rr.Characters.Items {
		add("representation_rules.characters."+t.ConceptID, t.Term+": "+t.Draw)
	}
	for _, t := range rr.Objects {
		add("representation_rules.objects."+t.ConceptID, t.Term+": "+t.Draw)
	}
	for _, t := range rr.Invisible {
		add("representation_rules.invisible."+t.ConceptID, t.Term+": "+t.Draw)
	}
	for _, c := range rr.ScientificConcepts {
		add("representation_rules.scientific_concepts."+c.ConceptID, c.Term+": "+c.Representation)
	}
	return out
}

// VisualRuleRefs is the set of refs VisualRules lists.
func (in StoryboardInput) VisualRuleRefs() map[string]bool {
	out := map[string]bool{}
	for _, r := range in.VisualRules() {
		out[r.Ref] = true
	}
	return out
}

// RuleRefsProblem describes what is wrong with a list of visual rule refs, or
// returns "": a ref that is not in valid, or a ref listed twice.
func RuleRefsProblem(refs []string, valid map[string]bool) string {
	seen := map[string]bool{}
	for _, r := range refs {
		switch {
		case !valid[r]:
			return fmt.Sprintf("visual_rule_refs có mục lạ «%s», không có trong ngôn ngữ hình ảnh đã chốt", r)
		case seen[r]:
			return fmt.Sprintf("visual_rule_refs ghi mục «%s» hai lần", r)
		}
		seen[r] = true
	}
	return ""
}

// AssetSpecProblems lists what is wrong with the richer description of the
// assets: a type outside the catalog or whose kind is not the asset's, a parent
// that is not an asset of the video (or the asset itself, or a loop of parents),
// and a visual rule ref the locked concept does not have. An asset without a type
// is not checked against the catalog. Each line names the asset.
func AssetSpecProblems(assets []StoryboardAsset, catalog AssetCatalog, validRules map[string]bool) []string {
	byID := make(map[string]StoryboardAsset, len(assets))
	for _, a := range assets {
		byID[a.AssetID] = a
	}
	var out []string
	for _, a := range assets {
		if a.Type != "" {
			if p := catalog.TypeProblem(a.Type, a.Kind); p != "" {
				out = append(out, fmt.Sprintf("%s: %s", a.AssetID, p))
			}
		}
		if a.ParentAssetID != "" {
			if p := parentProblem(a, byID); p != "" {
				out = append(out, fmt.Sprintf("%s: %s", a.AssetID, p))
			}
		}
		if p := RuleRefsProblem(a.VisualRuleRefs, validRules); p != "" {
			out = append(out, fmt.Sprintf("%s: %s", a.AssetID, p))
		}
	}
	sort.Strings(out)
	return out
}

// parentProblem describes what is wrong with the parent of a: not an asset of
// the video, the asset itself, or a chain of parents that comes back to a.
func parentProblem(a StoryboardAsset, byID map[string]StoryboardAsset) string {
	if a.ParentAssetID == a.AssetID {
		return "tài sản cha là chính nó"
	}
	if _, ok := byID[a.ParentAssetID]; !ok {
		return fmt.Sprintf("tài sản cha «%s» không có trong video", a.ParentAssetID)
	}
	seen := map[string]bool{a.AssetID: true}
	for cur := byID[a.ParentAssetID]; ; cur = byID[cur.ParentAssetID] {
		if seen[cur.AssetID] {
			return "tài sản cha tạo vòng cha con"
		}
		seen[cur.AssetID] = true
		if _, ok := byID[cur.ParentAssetID]; !ok {
			return ""
		}
	}
}
