package application

import (
	"fmt"
	"strings"

	"visual/internal/domain"
)

// defaultClosestView is the closest view an asset of the tier gets when the
// Creator names none: a hero is shown up close, a supporting asset at medium
// range and a background asset wide.
func defaultClosestView(tier string) string {
	switch tier {
	case domain.AssetTierHero:
		return domain.ShotSizeClose
	case domain.AssetTierBackground:
		return domain.ShotSizeWide
	}
	return domain.ShotSizeMedium
}

// applyAssetType makes the kind and group of in follow its type. An asset with
// no type has no group. It refuses a type outside the catalog, and a kind the
// Creator wrote (kindWritten) that is not the kind of the type.
func applyAssetType(in *AssetInput, kindWritten bool, catalog domain.AssetCatalog) error {
	if in.Type == "" {
		in.Group = ""
		return nil
	}
	t, ok := catalog.Type(in.Type)
	switch {
	case !ok:
		return fmt.Errorf("%w: %s", domain.ErrInvalidEdit, catalog.TypeProblem(in.Type, ""))
	case kindWritten && in.Kind != t.Kind:
		return fmt.Errorf("%w: %s", domain.ErrInvalidEdit, catalog.TypeProblem(in.Type, in.Kind))
	}
	in.Kind, in.Group = t.Kind, t.GroupID
	return nil
}

// checkAssetInput refuses an asset the Creator wrote when its kind, closest
// view, interactions, views, articulation, parent, visual rule refs or states
// are outside what rendering takes: a kind or closest view that is not in its
// vocabulary, an interaction with an unknown verb, an empty part or a target
// that is neither "" nor an asset of the project, views that are empty, unknown
// or repeated, a moving part without a name or a pivot, a parent that is not
// another asset of the project or closes a loop of parents (selfID is the asset
// being written, "" for a new one), a visual rule ref outside validRules,
// states that are malformed or repeated or that take a view the asset does not
// have, an anchor or facing outside its list, a scale whose ratio does not fit
// its ref or whose ref is not another asset of the project, fixed text that the
// asset's group does not take or that is malformed, and a layout on an asset
// that is not a backdrop or that is malformed.
func checkAssetInput(in AssetInput, assets []ProjectAsset, selfID string, validRules map[string]bool) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: %s", domain.ErrInvalidEdit, fmt.Sprintf(format, a...))
	}
	if !containsStr(domain.AssetKinds, in.Kind) {
		return bad("kind «%s» phải là một trong: %s", in.Kind, strings.Join(domain.AssetKinds, ", "))
	}
	if !containsStr(domain.ShotSizes, in.ClosestView) {
		return bad("closest_view «%s» phải là một trong: %s", in.ClosestView, strings.Join(domain.ShotSizes, ", "))
	}
	ids := map[string]bool{}
	for _, a := range assets {
		ids[a.AssetID] = true
	}
	for _, it := range in.Interactions {
		if !containsStr(domain.InteractionVerbs, it.Verb) {
			return bad("thao tác có verb lạ «%s», phải là một trong: %s", it.Verb, strings.Join(domain.InteractionVerbs, ", "))
		}
		if it.Target != "" && !ids[it.Target] {
			return bad("thao tác %s nhắm vào «%s», không phải mã tài sản của dự án", it.Verb, it.Target)
		}
		if strings.TrimSpace(it.Part) == "" {
			return bad("thao tác %s thiếu part", it.Verb)
		}
	}
	if p := domain.ViewsProblem(in.Views); p != "" {
		return bad("%s", p)
	}
	for _, a := range in.Articulation {
		if strings.TrimSpace(a.Part) == "" || strings.TrimSpace(a.Pivot) == "" {
			return bad("mỗi bộ phận cử động cần part và pivot không trống")
		}
	}
	if in.ParentAssetID != "" {
		if err := checkParent(in.ParentAssetID, selfID, assets); err != nil {
			return bad("%v", err)
		}
	}
	if p := domain.RuleRefsProblem(in.VisualRuleRefs, validRules); p != "" {
		return bad("%s", p)
	}
	if p := domain.StatesProblem(in.States); p != "" {
		return bad("%s", p)
	}
	if p := domain.StateViewsProblem(in.States, in.Views); p != "" {
		return bad("%s", p)
	}
	if p := domain.ChoiceProblem("anchor", in.Anchor, domain.AssetAnchors); p != "" {
		return bad("%s", p)
	}
	if p := domain.ChoiceProblem("facing", in.Facing, domain.AssetFacings); p != "" {
		return bad("%s", p)
	}
	if p := domain.ScaleShapeProblem(in.Scale); p != "" {
		return bad("%s", p)
	}
	if ref := in.Scale.Ref; ref != "" && (ref == selfID || !ids[ref]) {
		return bad("scale.ref «%s» không phải mã một tài sản khác của dự án", ref)
	}
	if p := domain.ContentProblem(in.Content, in.Group); p != "" {
		return bad("%s", p)
	}
	if p := domain.BackdropLayoutProblem(in.BackdropLayout, in.Kind); p != "" {
		return bad("%s", p)
	}
	return nil
}

// checkParent refuses a parent that is not an asset of the project other than
// selfID, or whose own parents lead back to selfID.
func checkParent(parentID, selfID string, assets []ProjectAsset) error {
	byID := make(map[string]ProjectAsset, len(assets))
	for _, a := range assets {
		byID[a.AssetID] = a
	}
	if _, ok := byID[parentID]; !ok {
		return fmt.Errorf("parent_asset_id «%s» không phải mã tài sản của dự án", parentID)
	}
	if selfID == "" {
		return nil
	}
	seen := map[string]bool{}
	for id := parentID; id != ""; id = byID[id].ParentAssetID {
		if id == selfID {
			return fmt.Errorf("parent_asset_id «%s» tạo vòng cha con với %s", parentID, selfID)
		}
		if seen[id] {
			return nil
		}
		seen[id] = true
	}
	return nil
}

// checkShotStates refuses a shot whose asset references give an asset a state it
// does not have. An empty state is the asset's first state.
func checkShotStates(refs []domain.AssetRef, assets []ProjectAsset) error {
	byID := make(map[string]domain.StoryboardAsset, len(assets))
	for _, a := range assets {
		byID[a.AssetID] = a.StoryboardAsset
	}
	if p := domain.RefsStateProblem(refs, byID); p != "" {
		return fmt.Errorf("%w: %s", domain.ErrInvalidEdit, p)
	}
	return nil
}

// checkShotAngles refuses a composition whose subject or main object angle is
// outside the angle vocabulary or is not one of the views of the asset it is
// set for. An angle set for a free name (not an asset) only has to be in the
// vocabulary.
func checkShotAngles(c domain.ShotComposition, assets []ProjectAsset) error {
	for _, p := range []struct{ ref, angle, label string }{
		{c.Subject, c.SubjectAngle, "subject_angle"},
		{c.MainObject, c.MainObjectAngle, "main_object_angle"},
	} {
		if p.angle == "" {
			continue
		}
		if !containsStr(domain.AssetAngles, p.angle) {
			return fmt.Errorf("%w: %s «%s» phải là một trong: %s", domain.ErrInvalidEdit, p.label, p.angle, strings.Join(domain.AssetAngles, ", "))
		}
		for _, a := range assets {
			if a.AssetID == p.ref && !containsStr(a.Views, p.angle) {
				return fmt.Errorf("%w: %s «%s» không có trong views của %s (%s)", domain.ErrInvalidEdit, p.label, p.angle, p.ref, strings.Join(a.Views, ", "))
			}
		}
	}
	return nil
}
