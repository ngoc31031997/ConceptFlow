package application

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"visual/internal/domain"
)

// The variables the prompts of step 11 fill.

// conceptEntryText is the locked concept entry conceptID names, in full: term,
// how it is drawn, what it must not imply and its facts. A backdrop with no entry
// says so.
func conceptEntryText(rr domain.RepresentationRules, conceptID string) string {
	entry := func(kind, term, draw string, mustNot, facts []string) string {
		return fmt.Sprintf("%s · %s · %s\ncách vẽ: %s\nkhông được gợi ý: %s\ndữ kiện: %s", conceptID, kind, term, draw,
			orNone(strings.Join(mustNot, "; ")), orNone(strings.Join(facts, "; ")))
	}
	thing := func(kind string, items []domain.RepresentedThing) (string, bool) {
		for _, t := range items {
			if t.ConceptID == conceptID {
				return entry(kind, t.Term, t.Draw, t.MustNotImply, t.Facts), true
			}
		}
		return "", false
	}
	if conceptID == "" {
		return "(tài sản này không gắn mục khái niệm nào)"
	}
	for _, g := range []struct {
		kind  string
		items []domain.RepresentedThing
	}{{"nhân vật", rr.Characters.Items}, {"vật thể", rr.Objects}, {"điều vô hình", rr.Invisible}} {
		if text, ok := thing(g.kind, g.items); ok {
			return text
		}
	}
	for _, c := range rr.ScientificConcepts {
		if c.ConceptID == conceptID {
			return entry("khái niệm", c.Term, c.Representation, c.MustNotImply, c.Facts)
		}
	}
	return "(không có mục khái niệm " + conceptID + ")"
}

// paletteText lists the locked palette: token, role, name, colour code.
func paletteText(cs domain.ColorSystem) string {
	var lines []string
	for _, s := range cs.Palette {
		lines = append(lines, fmt.Sprintf("%s · %s · %s · %s", s.Token, s.Role, s.Name, s.Hex))
	}
	return orNone(strings.Join(lines, "\n"))
}

// planUnitBriefLine is one plan unit: id, beat, what the picture must carry and
// how it is shown.
func planUnitBriefLine(u domain.DocumentUnit) string {
	var info []string
	for _, e := range u.EssentialVisualInfo {
		info = append(info, e.Item)
	}
	return fmt.Sprintf("%s · %s · thông tin hình bắt buộc: %s · cách thể hiện: %s: %s", u.UnitID, u.BeatID,
		orNone(strings.Join(info, "; ")), u.VisualApproach.Method, u.VisualApproach.Description)
}

// documentMotifsText lists the motifs of the locked sequence: id and name.
func documentMotifsText(motifs []domain.DocumentMotif) string {
	var lines []string
	for _, m := range motifs {
		lines = append(lines, fmt.Sprintf("%s · %s", m.MotifID, m.Name))
	}
	return orNone(strings.Join(lines, "\n"))
}

// libraryText lists the approved library drawings an asset may take as its base:
// id, name, kind and tags.
func libraryText(drawings []LibraryDrawing) string {
	var lines []string
	for _, l := range drawings {
		lines = append(lines, fmt.Sprintf("%s · %s · %s · thẻ: %s", l.ID, l.Name, l.Kind, orNone(strings.Join(l.Tags, ", "))))
	}
	return orNone(strings.Join(lines, "\n"))
}

// conceptIndexText lists the locked concept entries as the asset list writer
// needs them: code, kind and term. How each is drawn goes to the asset detail
// writer, which reads the full entry of its own asset.
func conceptIndexText(rr domain.RepresentationRules) string {
	var lines []string
	thing := func(kind string, t domain.RepresentedThing) {
		lines = append(lines, fmt.Sprintf("%s · %s · %s", t.ConceptID, kind, t.Term))
	}
	for _, t := range rr.Characters.Items {
		thing("nhân vật", t)
	}
	for _, t := range rr.Objects {
		thing("vật thể", t)
	}
	for _, t := range rr.Invisible {
		thing("điều vô hình", t)
	}
	for _, c := range rr.ScientificConcepts {
		lines = append(lines, fmt.Sprintf("%s · khái niệm · %s", c.ConceptID, c.Term))
	}
	return orNone(strings.Join(lines, "\n"))
}

// planIndexText is the locked plan in order as the asset list writer needs it:
// unit, beat, what the picture must carry and the name of the method that shows
// it, without the method's description.
func planIndexText(in domain.StoryboardInput) string {
	var lines []string
	for _, u := range in.Seq.Plan.Units {
		var info []string
		for _, e := range u.EssentialVisualInfo {
			info = append(info, e.Item)
		}
		lines = append(lines, fmt.Sprintf("%s · %s · thông tin hình bắt buộc: %s · kiểu thể hiện: %s", u.UnitID, u.BeatID,
			orNone(strings.Join(info, "; ")), orNone(u.VisualApproach.Method)))
	}
	return orNone(strings.Join(lines, "\n"))
}

// assetNames maps each asset id to the asset's name, which is how the AI writes
// the target of an interaction.
func assetNames(assets []ProjectAsset) map[string]string {
	out := make(map[string]string, len(assets))
	for _, a := range assets {
		out[a.AssetID] = a.Name
	}
	return out
}

// interactionsText writes the interactions of an asset for a prompt, each as
// "verb target bằng part" (no target: "verb bằng part"), separated by "; ". A
// target is written as the name of the asset it points to, the way the AI
// writes it; names maps asset ids to names and an id it does not know stays as
// it is.
func interactionsText(list []domain.AssetInteraction, names map[string]string) string {
	parts := make([]string, 0, len(list))
	for _, it := range list {
		target := it.Target
		if n, ok := names[target]; ok {
			target = n
		}
		if target == "" {
			parts = append(parts, fmt.Sprintf("%s bằng %s", it.Verb, it.Part))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s bằng %s", it.Verb, target, it.Part))
	}
	return orNone(strings.Join(parts, "; "))
}

// parentName is the name of the asset a's parent, the way the AI writes it, or
// "" when a has no parent; an id names does not know stays as it is.
func parentName(a domain.StoryboardAsset, names map[string]string) string {
	if n, ok := names[a.ParentAssetID]; ok {
		return n
	}
	return a.ParentAssetID
}

// assetFrameText is the frame of an asset as the list writer revises it: id,
// concept, name, type, kind, parent, tier, closest view, views, interactions,
// the units it appears in, and its scale, anchor and facing (placementText).
func assetFrameText(a domain.StoryboardAsset, names map[string]string) string {
	return fmt.Sprintf("%s · khái niệm %s · %s · type: %s · kind: %s · cha: %s · %s · cỡ gần nhất: %s · góc: %s · thao tác: %s · unit: %s · %s", a.AssetID, orNone(a.ConceptID),
		a.Name, orNone(a.Type), a.Kind, orNone(parentName(a, names)), a.Tier, orNone(a.ClosestView), orNone(strings.Join(a.Views, ", ")), interactionsText(a.Interactions, names),
		orNone(strings.Join(a.Units, ", ")), placementText(a, names))
}

// unset marks a field of an asset that has no value yet.
const unset = "(chưa có)"

// orUnset is s, or unset when s is empty.
func orUnset(s string) string {
	if strings.TrimSpace(s) == "" {
		return unset
	}
	return s
}

// placementText is the scale, anchor and facing of an asset for a prompt:
// "cỡ: <ratio> × <name of the ref>" (or "cỡ: không so"), "neo: <anchor>" and
// "hướng: <facing>", an empty value written as unset. The ref is written as
// the name of the asset it points to, the way the AI writes it; names maps
// asset ids to names and an id it does not know stays as it is.
func placementText(a domain.StoryboardAsset, names map[string]string) string {
	size := "cỡ: không so"
	if a.Scale.Ref != "" {
		ref := a.Scale.Ref
		if n, ok := names[ref]; ok {
			ref = n
		}
		size = fmt.Sprintf("cỡ: %s × %s", strconv.FormatFloat(a.Scale.Ratio, 'g', -1, 64), ref)
	}
	return fmt.Sprintf("%s · neo: %s · hướng: %s", size, orUnset(a.Anchor), orUnset(a.Facing))
}

// assetTypesText lists the catalog for the asset list writer: one heading line
// for each group, then a line for each of its types with its meaning, its
// drawer kind and what the type asks of the motion work.
func assetTypesText(cat domain.AssetCatalog) string {
	var sb strings.Builder
	for _, g := range cat.Groups {
		fmt.Fprintf(&sb, "Nhóm %s (%s)\n", g.Label, g.GroupID)
		for _, t := range cat.Types {
			if t.GroupID == g.GroupID {
				fmt.Fprintf(&sb, "  %s — %s — kind: %s — %s\n", t.TypeID, t.Label, t.Kind, typeAsks(t))
			}
		}
	}
	return orNone(strings.TrimSpace(sb.String()))
}

// typeAsks says what a type asks of the asset: whether moving parts must be
// declared, whether states are expected, and the layers and anchor points it
// hints at.
func typeAsks(t domain.AssetType) string {
	articulation, states := "không đòi bộ phận cử động", "không đòi trạng thái"
	if t.NeedsArticulation {
		articulation = "đòi khai bộ phận cử động"
	}
	if t.NeedsStates {
		states = "nên có trạng thái"
	}
	return fmt.Sprintf("%s; %s; lớp và điểm neo: %s", articulation, states, orNone(t.LayerHints))
}

// typeRequirementsText is the default requirements of the asset's type for the
// detail writer; an asset with no type has none.
func typeRequirementsText(a domain.StoryboardAsset, cat domain.AssetCatalog) string {
	if a.Type == "" {
		return "(tài sản này chưa có type nên không có yêu cầu mặc định của loại)"
	}
	t, ok := cat.Type(a.Type)
	if !ok {
		return fmt.Sprintf("(type %s không có trong bộ loại tài sản)", a.Type)
	}
	group := t.GroupID
	if g, found := cat.Group(t.GroupID); found {
		group = g.Label
	}
	return fmt.Sprintf("%s — %s (nhóm %s, kind %s)\n%s", t.TypeID, t.Label, group, t.Kind, typeAsks(t))
}

// ruleSummaryRunes caps the summary of one visual rule in a prompt.
const ruleSummaryRunes = 240

// visualRulesText lists the entries of the locked visual concept an asset can
// follow, one a line: the ref, then a summary of the entry.
func visualRulesText(rules []domain.VisualRule) string {
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		summary := []rune(r.Summary)
		text := string(summary)
		if len(summary) > ruleSummaryRunes {
			text = string(summary[:ruleSummaryRunes]) + "…"
		}
		lines = append(lines, fmt.Sprintf("%s — %s", r.Ref, text))
	}
	return orNone(strings.Join(lines, "\n"))
}

// currentAssetsText lists the video's assets as the list writer revises them.
func currentAssetsText(assets []ProjectAsset) string {
	if len(assets) == 0 {
		return "(chưa có)"
	}
	names := assetNames(assets)
	var lines []string
	for _, a := range assets {
		lines = append(lines, assetFrameText(a.StoryboardAsset, names))
	}
	return strings.Join(lines, "\n")
}

// typeOrKind is the type of an asset, or its kind when it has no type.
func typeOrKind(a domain.StoryboardAsset) string {
	if a.Type != "" {
		return a.Type
	}
	return a.Kind
}

// statesLineText is the states an asset can be drawn in, each as
// "state_id (góc: front, side)" with the views the state is drawn from written
// out (domain.StoryboardAsset.StateViews), separated by " | ". The shot writer
// only picks a state id that exists at the chosen view, so the drawing
// description of each state stays out of its prompt. An asset with no states
// but old expressions lists those as poses; one with neither has none.
func statesLineText(a domain.StoryboardAsset) string {
	if len(a.States) == 0 && len(a.Expressions) > 0 {
		return "biểu cảm: " + strings.Join(a.Expressions, "; ")
	}
	parts := make([]string, 0, len(a.States))
	for _, s := range a.States {
		parts = append(parts, fmt.Sprintf("%s (góc: %s)", s.StateID, orNone(strings.Join(a.StateViews(s.StateID), ", "))))
	}
	return orNone(strings.Join(parts, " | "))
}

// freeZonesText is where a backdrop keeps the frame clear for other assets:
// "vùng trống: <zones>", or none when it keeps no zone or has no layout.
func freeZonesText(a domain.StoryboardAsset) string {
	var zones []string
	if a.BackdropLayout != nil {
		zones = a.BackdropLayout.FreeZones
	}
	return "vùng trống: " + orNone(strings.Join(zones, ", "))
}

// assetsLinesText lists assets one a line as the shot writer reads them: id,
// name, type (kind when it has none), tier, closest view, views, what they must
// not imply, colours and the ids of the states they are drawn in with their
// views; a backdrop also gives the zones it keeps clear. The long portrayal is
// left out: it is written for drawing the asset, and a unit that uses many
// assets would otherwise send tens of thousands of characters the writer does
// not need to compose a frame.
func assetsLinesText(assets []domain.StoryboardAsset) string {
	var lines []string
	for _, a := range assets {
		line := fmt.Sprintf("%s · %s · %s · %s · cỡ gần nhất: %s · góc: %s · không được gợi ý: %s · màu: %s · trạng thái có sẵn: %s", a.AssetID, a.Name, typeOrKind(a), a.Tier,
			orNone(a.ClosestView), orNone(strings.Join(a.Views, ", ")), orNone(strings.Join(a.MustNotImply, "; ")), orNone(strings.Join(a.PaletteTokens, ", ")), statesLineText(a))
		if a.Kind == domain.AssetKindBackdrop {
			line += " · " + freeZonesText(a)
		}
		lines = append(lines, line)
	}
	return orNone(strings.Join(lines, "\n"))
}

// unitAssetsText lists the approved assets as the writer of one unit's frames
// reads them. An asset the unit appears in, or one of the shot ids refs names,
// is written in full, one a line. Every other asset is only named on one closing
// line (id, name, kind, views), so the writer can still bring it in when a frame needs
// it without reading the descriptions of assets the unit does not use.
func unitAssetsText(approved []domain.StoryboardAsset, unitID string, refs []string) string {
	wanted := idSet(refs)
	var full []domain.StoryboardAsset
	var others []string
	for _, a := range approved {
		if wanted[a.AssetID] || slices.Contains(a.Units, unitID) {
			full = append(full, a)
			continue
		}
		others = append(others, fmt.Sprintf("%s · %s · %s · góc: %s", a.AssetID, a.Name, a.Kind, orNone(strings.Join(a.Views, ", "))))
	}
	text := assetsLinesText(full)
	if len(others) > 0 {
		text += "\nTài sản khác (chỉ dùng khi khung thật sự cần): " + strings.Join(others, "; ")
	}
	return text
}

// shotsAssetRefs is every asset id the shots name, in order, each once.
func shotsAssetRefs(shots ...domain.Shot) []string {
	var refs []string
	seen := map[string]bool{}
	for _, sh := range shots {
		for _, ref := range sh.AssetRefs {
			if !seen[ref.AssetID] {
				seen[ref.AssetID] = true
				refs = append(refs, ref.AssetID)
			}
		}
	}
	return refs
}

// assetsVars are the variables of the prompt that lists the video's assets.
func assetsVars(data *storyboardData, library []LibraryDrawing, note string) map[string]string {
	in := data.in
	return map[string]string{
		"brief":          briefText(in.Seq.Script.Brief),
		"representation": conceptIndexText(in.Seq.Concept.RepresentationRules.RepresentationRules),
		"plan":           planIndexText(in),
		"motifs":         documentMotifsText(in.Sequence.Motifs),
		"library":        libraryText(library),
		"asset_types":    assetTypesText(data.catalog),
		"current_assets": currentAssetsText(data.assets),
		"creator_fields": creatorFieldsText(data.listRow.CreatorFields),
		"note":           orNone(note),
	}
}

// assetDetailJSON is the detail an asset has now, as the detail writer revises
// it, in the shape of the detail it writes.
type assetDetailJSON struct {
	Portrayal      string                     `json:"portrayal"`
	Appearance     string                     `json:"appearance"`
	MustNotImply   []string                   `json:"must_not_imply"`
	PaletteTokens  []string                   `json:"palette_tokens"`
	VisualRuleRefs []string                   `json:"visual_rule_refs"`
	States         []domain.AssetState        `json:"states"`
	Expressions    []string                   `json:"expressions,omitempty"`
	Articulation   []domain.AssetArticulation `json:"articulation"`
	Content        []domain.AssetContent      `json:"content"`
	BackdropLayout *domain.BackdropLayout     `json:"backdrop_layout"`
}

// currentDetailText is the detail the asset has, or that it has none.
func currentDetailText(a domain.StoryboardAsset) string {
	if !a.HasDetail() {
		return unset
	}
	raw, _ := json.Marshal(assetDetailJSON{Portrayal: a.Portrayal, Appearance: a.Appearance, MustNotImply: nonNilList(a.MustNotImply),
		PaletteTokens: nonNilList(a.PaletteTokens), VisualRuleRefs: nonNilList(a.VisualRuleRefs), States: promptStates(a),
		Expressions: a.Expressions, Articulation: nonNilArticulation(a.Articulation), Content: domain.NonNilContent(a.Content),
		BackdropLayout: a.BackdropLayout})
	return string(raw)
}

// promptStates is the states of an asset with their views written the way the
// detail prompt reads them: [] for the first state (drawn from every view) and
// for a state drawn from the first view only, the views in full otherwise.
func promptStates(a domain.StoryboardAsset) []domain.AssetState {
	out := make([]domain.AssetState, 0, len(a.States))
	for i, s := range a.States {
		views := a.StateViews(s.StateID)
		if i == 0 || (len(views) == 1 && views[0] == a.DefaultAngle()) {
			views = []string{}
		}
		s.Views = views
		out = append(out, s)
	}
	return out
}

// otherAssetsText lists the video's other assets: name, kind, tier and, when
// written, their colours, so a detail does not repeat another asset's colours
// or role. Their descriptions stay out: the colours and the tier are what the
// detail has to stand apart from.
func otherAssetsText(assets []ProjectAsset, exceptID string) string {
	var lines []string
	for _, a := range assets {
		if a.AssetID == exceptID {
			continue
		}
		line := fmt.Sprintf("%s · %s · %s", a.Name, a.Kind, a.Tier)
		if a.HasDetail() && len(a.PaletteTokens) > 0 {
			line += " · màu: " + strings.Join(a.PaletteTokens, ", ")
		}
		lines = append(lines, line)
	}
	return orNone(strings.Join(lines, "\n"))
}

// assetUnitsText lists the plan units an asset appears in. A figure's unit
// carries its plan line, the labels the plan puts on screen (which the shots
// draw, so the asset's fixed text leaves them out) and its script lines, which
// its expressions are drawn from. A backdrop stands behind most units and has no expressions, so its unit
// carries only its id, beat and visual approach: the scenes the backdrop has to
// hold up. A unit the plan does not have is left out.
func assetUnitsText(in domain.StoryboardInput, kind string, unitIDs []string) string {
	var blocks []string
	for _, id := range unitIDs {
		ui, ok := in.Unit(id)
		if !ok {
			continue
		}
		if kind == domain.AssetKindBackdrop {
			blocks = append(blocks, backdropUnitLine(ui.Unit))
			continue
		}
		var sb strings.Builder
		sb.WriteString(detailUnitLine(ui.Unit))
		for _, l := range ui.Lines {
			fmt.Fprintf(&sb, "\n  %s %s", l.ID, l.Text)
		}
		blocks = append(blocks, sb.String())
	}
	return orNone(strings.Join(blocks, "\n"))
}

// detailUnitLine is one unit as a figure's detail reads it: the plan line,
// then the on-screen labels of the plan joined by "; ".
func detailUnitLine(u domain.DocumentUnit) string {
	return fmt.Sprintf("%s · nhãn của kế hoạch hình: %s", planUnitBriefLine(u), orNone(strings.Join(u.OnScreenText, "; ")))
}

// backdropUnitLine is one unit as a backdrop's detail reads it: id, beat and
// visual approach.
func backdropUnitLine(u domain.DocumentUnit) string {
	return fmt.Sprintf("%s · %s · cách thể hiện: %s: %s", u.UnitID, u.BeatID, u.VisualApproach.Method, u.VisualApproach.Description)
}

// assetDetailVars are the variables of the prompt that writes one asset's detail.
func assetDetailVars(data *storyboardData, a ProjectAsset, creatorFields []string, note string) map[string]string {
	in := data.in
	base := a.BaseIllustrationID
	names := assetNames(data.assets)
	return map[string]string{
		"brief": briefText(in.Seq.Script.Brief),
		"asset": fmt.Sprintf("%s · khái niệm %s · %s · nhóm: %s · type: %s · kind: %s · cha: %s · %s · cỡ gần nhất: %s · thao tác: %s · góc: %s · hình gốc: %s · %s", a.AssetID, orNone(a.ConceptID),
			a.Name, orNone(a.Group), orNone(a.Type), a.Kind, orNone(parentName(a.StoryboardAsset, names)), a.Tier, orNone(a.ClosestView), interactionsText(a.Interactions, names), orNone(strings.Join(a.Views, ", ")), orNone(base),
			placementText(a.StoryboardAsset, names)),
		"type_requirements": typeRequirementsText(a.StoryboardAsset, data.catalog),
		"concept":           conceptEntryText(in.Seq.Concept.RepresentationRules.RepresentationRules, a.ConceptID),
		"palette":           paletteText(in.Seq.Concept.ColorSystem),
		"visual_rules":      visualRulesText(in.VisualRules()),
		"units":             assetUnitsText(in, a.Kind, a.Units),
		"other_assets":      otherAssetsText(data.assets, a.AssetID),
		"current":           currentDetailText(a.StoryboardAsset),
		"creator_fields":    creatorFieldsText(creatorFields),
		"note":              orNone(note),
	}
}

// typographyText is the locked rules for on-screen text.
func typographyText(t domain.Typography) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Số từ tối đa một dòng: %d\n", t.Labels.MaxWords)
	fmt.Fprintf(&sb, "Cỡ chữ nhỏ nhất: %d px\n", t.Labels.MinPx)
	if strings.TrimSpace(t.Labels.When) != "" {
		fmt.Fprintf(&sb, "Khi nào dùng chữ: %s\n", t.Labels.When)
	}
	if strings.TrimSpace(t.LabelStyle) != "" {
		fmt.Fprintf(&sb, "Kiểu nhãn: %s\n", t.LabelStyle)
	}
	return strings.TrimSpace(sb.String())
}

// journeyText is the colour mood of the unit's beat.
func journeyText(ui domain.UnitInput) string {
	if ui.Journey == nil {
		return "Màu nền: " + orNone(ui.BackgroundColor)
	}
	return fmt.Sprintf("Tâm trạng: %s · màu nền %s (%s) · token nhấn: %s", ui.Journey.Mood, orNone(ui.BackgroundColor),
		orNone(ui.Journey.BackgroundToken), orNone(ui.Journey.AccentToken))
}

// shotsJSONText is shots without their status, one a line, or none.
func shotsJSONText(shots []domain.Shot, missing string) string {
	if len(shots) == 0 {
		return missing
	}
	var lines []string
	for _, sh := range shots {
		sh.Status = ""
		raw, _ := json.Marshal(sh)
		lines = append(lines, string(raw))
	}
	return strings.Join(lines, "\n")
}

// positionsText lists the positions the writer may use; split_screen is the
// way to ask for a split frame.
func positionsText() string {
	return strings.Join(domain.ShotPositions, ", ") + ", " + domain.PositionSplitScreen +
		" (khung chia đôi: cần đúng hai đối tượng, đối tượng chính ở nửa trái và vật chính ở nửa phải)"
}

// unitVars are the variables of the prompt that writes one unit's shots.
func unitVars(data *storyboardData, unitID string, prev []domain.Shot, hasPrev bool, creatorFields []string, note string) (map[string]string, error) {
	in := data.in
	ui, ok := in.Unit(unitID)
	if !ok {
		return nil, domain.ErrUnknownPlanUnit
	}
	item := ui.Item
	item.Status = ""
	rawItem, _ := json.Marshal(item)
	var approved []domain.StoryboardAsset
	for _, a := range data.assets {
		if a.Status == domain.AssetApproved {
			approved = append(approved, a.StoryboardAsset)
		}
	}
	prevMissing := "(không có: unit đang viết là unit đầu video)"
	if hasPrev {
		prevMissing = "(unit liền trước chưa có shot)"
	}
	cur := data.units[unitID]
	vars := map[string]string{
		"brief":             briefText(in.Seq.Script.Brief),
		"composition_rules": orNone(strings.Join(ui.CompositionRules, "\n")),
		"typography":        typographyText(ui.Typography),
		"journey":           journeyText(ui),
		"beat":              beatLine(ui.Beat.Beat),
		"unit":              unitDetailText(in.Seq, ui.Unit),
		"sequence_item":     string(rawItem),
		"assets":            unitAssetsText(approved, unitID, shotsAssetRefs(cur.Shots...)),
		"positions":         positionsText(),
		"camera_views":      strings.Join(domain.ShotCameraViews, ", "),
		"prev_shots":        shotsJSONText(prev, prevMissing),
		"current_shots":     shotsJSONText(cur.Shots, "(chưa có)"),
		"creator_fields":    none,
		"note":              orNone(note),
	}
	if len(cur.Shots) > 0 {
		vars["creator_fields"] = creatorFieldsText(creatorFields)
	}
	return vars, nil
}

// reviewVars are the variables of the prompt that reviews beats[i]: what is
// locked for that beat, the assets its shots use, its shots with their script
// lines, and the shot just before it for comparison. scope holds the earlier
// findings the beat answers for.
func reviewVars(data *storyboardData, projectID string, beats []domain.ReviewBeat, i int, scope domain.ReviewState, note string) map[string]string {
	in, beat := data.in, beats[i]
	var plan, sequence []string
	for _, id := range beat.UnitIDs {
		ui, ok := in.Unit(id)
		if !ok {
			continue
		}
		plan = append(plan, planUnitBriefLine(ui.Unit))
		sequence = append(sequence, reviewSequenceLine(ui.Item))
	}
	used := idSet(beat.AssetIDs)
	var assets []domain.StoryboardAsset
	for _, a := range data.domainAssets() {
		if used[a.AssetID] {
			assets = append(assets, a)
		}
	}
	earlier := domain.EarlierBeatAssets(beats, i)
	scopeText := fmt.Sprintf("Beat %s · rà soát các shot %s và các tài sản được liệt kê.", beat.Key, strings.Join(beat.ShotIDs, ", "))
	var shots []string
	if i > 0 {
		// beats holds only beats with shots, so the one before ends with a shot.
		prev := beats[i-1]
		id := prev.ShotIDs[len(prev.ShotIDs)-1]
		scopeText += " Shot " + id + " chỉ để đối chiếu."
		shots = reviewShotBlocks(data, prev.UnitIDs, map[string]bool{id: true}, " · chỉ để đối chiếu")
	}
	shots = append(shots, reviewShotBlocks(data, beat.UnitIDs, idSet(beat.ShotIDs), "")...)
	for _, a := range assets {
		if earlier[a.AssetID] {
			scopeText += " " + reviewedAssetScope
			break
		}
	}
	return map[string]string{
		"brief":             briefText(in.Seq.Script.Brief),
		"composition_rules": orNone(strings.Join(in.Seq.Concept.VisualLanguage.CompositionRules, "\n")),
		"do_not_use":        forbiddenText(in.Seq.Concept.DoNotUse),
		"plan":              orNone(strings.Join(plan, "\n")),
		"sequence":          orNone(strings.Join(sequence, "\n")),
		"assets":            reviewAssetsText(assets, earlier),
		"shots":             orNone(strings.Join(shots, "\n")),
		"checks":            storyboardChecksText(domain.StoryboardChecks(in, data.checkState(projectID))),
		"previous_findings": planPreviousFindings(scope),
		"scope":             scopeText,
		"note":              orNone(note),
	}
}

// forbiddenText lists what the video does not use, without the reasons.
func forbiddenText(items []domain.Forbidden) string {
	var lines []string
	for _, f := range items {
		lines = append(lines, "- "+f.Text)
	}
	return orNone(strings.Join(lines, "\n"))
}

// reviewSequenceLine is one unit of the locked sequence as the reviewer needs
// it: pace, kind of transition and motifs, without the descriptions.
func reviewSequenceLine(it domain.DocumentSeqItem) string {
	transition := none
	if t := it.TransitionFromPrevious; t != nil {
		transition = t.Type
		if t.ViaMotif != "" {
			transition += " (qua " + t.ViaMotif + ")"
		}
	}
	return fmt.Sprintf("%s · nhịp: %s, %s · chuyển: %s · motif: %s", it.UnitID, it.Pacing.Name, it.Pacing.Tempo,
		transition, orNone(strings.Join(it.MotifRefs, ", ")))
}

// reviewedAssetMark tags the line of an asset an earlier beat already reviewed.
const reviewedAssetMark = "đã rà ở beat trước"

// reviewedAssetScope tells the reviewer that assets tagged reviewedAssetMark are
// only there to check the shots against.
const reviewedAssetScope = "Tài sản ghi «" + reviewedAssetMark + "» chỉ để đối chiếu: không nêu vấn đề của chính tài sản đó."

// reviewAssetsText lists assets one a line: id, name, type (kind when it has
// none), tier, portrayal, what it must not suggest, its colours and its states.
// An asset in earlier was reviewed with the first beat that uses it, so its line
// keeps only what the shots are checked against (what it must not suggest, its
// colours, its state ids) and drops the portrayal and the state descriptions:
// a closing beat that brings back most assets would otherwise resend them all.
func reviewAssetsText(assets []domain.StoryboardAsset, earlier map[string]bool) string {
	var lines []string
	for _, a := range assets {
		if earlier[a.AssetID] {
			lines = append(lines, fmt.Sprintf("%s · %s · %s · %s · %s · không được gợi ý: %s · màu: %s · trạng thái: %s", a.AssetID, a.Name, typeOrKind(a), a.Tier,
				reviewedAssetMark, orNone(strings.Join(a.MustNotImply, "; ")), orNone(strings.Join(a.PaletteTokens, ", ")), orNone(strings.Join(a.StateIDs(), ", "))))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s · %s · %s · %s · %s · không được gợi ý: %s · màu: %s · trạng thái: %s", a.AssetID, a.Name, typeOrKind(a), a.Tier,
			a.Portrayal, orNone(strings.Join(a.MustNotImply, "; ")), orNone(strings.Join(a.PaletteTokens, ", ")), orNone(domain.JoinStates(a.States))))
	}
	return orNone(strings.Join(lines, "\n"))
}

// reviewShotBlocks is one block for each wanted shot of the units, in viewing
// order: purpose, frame, action, on-screen text, assets and the script lines the
// shot covers. mark follows the shot id.
func reviewShotBlocks(data *storyboardData, unitIDs []string, wanted map[string]bool, mark string) []string {
	var blocks []string
	for _, unitID := range unitIDs {
		ui, ok := data.in.Unit(unitID)
		if !ok {
			continue
		}
		said := map[string]string{}
		for _, l := range ui.Lines {
			said[l.ID] = l.Text
		}
		for _, sh := range data.units[unitID].Shots {
			if !wanted[sh.ShotID] {
				continue
			}
			c := sh.Composition
			var sb strings.Builder
			fmt.Fprintf(&sb, "%s%s · %s · mục đích: %s", sh.ShotID, mark, unitID, sh.ShotPurpose)
			fmt.Fprintf(&sb, "\n  khung: góc máy %s; chủ thể %s @ %s; vật chính %s @ %s", c.CameraView,
				orNone(c.Subject), orNone(c.SubjectPosition), orNone(c.MainObject), orNone(c.MainObjectPosition))
			fmt.Fprintf(&sb, "\n  hành động: %s", sh.ActionSummary)
			fmt.Fprintf(&sb, "\n  chữ: %s", orNone(domain.JoinLabels(sh.OnScreenText)))
			refs := make([]string, 0, len(sh.AssetRefs))
			for _, r := range sh.AssetRefs {
				refs = append(refs, r.String())
			}
			fmt.Fprintf(&sb, "\n  tài sản: %s", orNone(strings.Join(refs, ", ")))
			for _, ref := range sh.ScriptRefs {
				fmt.Fprintf(&sb, "\n  lời thoại %s: %s", ref, orNone(said[ref]))
			}
			blocks = append(blocks, sb.String())
		}
	}
	return blocks
}

// storyboardChecksText lists what the machine already checked.
func storyboardChecksText(checks []domain.MachineCheck) string {
	var lines []string
	for _, c := range checks {
		state := "đạt"
		if !c.OK {
			state = "chưa đạt"
		}
		line := fmt.Sprintf("- [%s] %s", state, c.Label)
		if c.Detail != "" {
			line += ": " + c.Detail
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
