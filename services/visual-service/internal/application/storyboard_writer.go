package application

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"visual/internal/domain"
)

// assetsRunKey marks the asset list as being written by the AI.
const assetsRunKey = "assets"

// aiReady fails with ErrLLMNotConfigured when the desk has no AI wired in.
func (d *StoryboardDesk) aiReady() error {
	if d.llm == nil || d.prompts == nil || d.models == nil {
		return ErrLLMNotConfigured
	}
	return nil
}

// modelFor is the model the video's step 11 runs on.
func (d *StoryboardDesk) modelFor(ctx context.Context, projectID string) (string, error) {
	m, err := d.store.StoryboardModel(ctx, projectID)
	if err != nil || m != "" {
		return m, err
	}
	return d.models.StepDefaultModel(ctx, StoryboardStep)
}

// SetModel saves the model the video's step 11 runs on; "" is the step default.
func (d *StoryboardDesk) SetModel(ctx context.Context, projectID, model string) (*StoryboardScreen, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	model = strings.TrimSpace(model)
	if model != "" {
		models, err := d.models.Models(ctx)
		if err != nil {
			return nil, err
		}
		found := false
		for _, m := range models {
			found = found || m.ID == model
		}
		if !found {
			return nil, ErrUnknownModel
		}
	}
	if err := d.store.SetStoryboardModel(ctx, projectID, model); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// ask runs one turn of role on the template's variables and returns the JSON
// object of the reply.
func (d *StoryboardDesk) ask(ctx context.Context, projectID, role string, vars map[string]string) (json.RawMessage, error) {
	model, err := d.modelFor(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return askJSON(ctx, d.llm, d.prompts, askCall{ProjectID: projectID, Role: role, Step: StoryboardStep, Model: model, MaxTokens: d.maxTokens}, vars)
}

// --- the asset list -------------------------------------------------------------

// GenerateAssets has the AI list the video's assets (the first phase: which
// assets, their type, parent, tier, base drawing and units, no description) from the
// locked concept, plan and sequence, in one model turn so an AI outside the
// system can answer it. An asset the AI keeps through same_as is revised and one
// it leaves out is deleted; the fields the Creator wrote stay. The reply is checked whole before
// rendering is asked to change anything; rendering's own refusal part-way leaves
// the assets already changed as they are.
func (d *StoryboardDesk) GenerateAssets(ctx context.Context, projectID, note string) (*StoryboardScreen, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := d.running.busy(projectID, assetsRunKey); err != nil {
		return nil, err
	}
	library, err := d.rendering.ApprovedLibrary(ctx)
	if err != nil {
		return nil, err
	}
	runCtx, finish := d.running.start(ctx, projectID, assetsRunKey)
	defer finish()
	reply, err := d.ask(runCtx, projectID, domain.PromptRoleStoryboardAssets, assetsVars(data, library, note))
	finish()
	if err != nil {
		return nil, err
	}
	pc := domain.AssetsReplyContext{Catalog: data.catalog, ConceptIDs: domain.ConceptIDs(data.in.Seq.Concept.RepresentationRules.RepresentationRules),
		PlanUnits: map[string]bool{}, Library: map[string]string{}, Current: map[string]bool{}, InUse: map[string]bool{}, CreatorScaleRefs: map[string]string{}}
	for _, id := range data.in.UnitIDs() {
		pc.PlanUnits[id] = true
	}
	for _, l := range library {
		pc.Library[l.ID] = l.Kind
	}
	for _, a := range data.assets {
		pc.Current[a.AssetID] = true
		if a.Scale.Ref != "" && creatorHas(data.listRow, a.AssetID, "scale") {
			pc.CreatorScaleRefs[a.AssetID] = a.Scale.Ref
		}
	}
	for id, users := range data.assetUsers() {
		if len(users) > 0 {
			pc.InUse[id] = true
		}
	}
	drafts, err := domain.ParseAssetsReply(reply, pc)
	if err != nil {
		return nil, err
	}
	if err := stopForPreview(ctx, drafts); err != nil {
		return nil, err
	}
	if err := d.applyAssetDrafts(ctx, data, projectID, drafts); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// applyAssetDrafts makes rendering's assets what the AI listed. An asset the AI
// revised keeps the fields the Creator wrote and its library settings; one whose
// fields would not change is not sent, so an approved drawing is not reopened.
// An interaction names its target, the asset its parent and its scale the asset
// it compares with by name; the name becomes an asset id once the asset it
// names has one, so an asset that names a new asset is written after the new
// assets are created. Assets the AI left out are deleted last, each after the
// assets whose scale compares with it.
func (d *StoryboardDesk) applyAssetDrafts(ctx context.Context, data *storyboardData, projectID string, drafts []domain.AssetDraft) error {
	idByName := map[string]string{}
	for _, dr := range drafts {
		if dr.SameAs != "" {
			idByName[dr.Name] = dr.SameAs
		}
	}
	// later holds what is written after every new asset has an id.
	type later struct {
		id string
		in AssetInput
		dr domain.AssetDraft
		// cur is what rendering holds now; nil for a new asset.
		cur *AssetInput
	}
	// resolved writes the interactions, the parent and the scale of dr into in
	// as asset ids, except those the Creator wrote; assetID is "" for a new
	// asset.
	resolved := func(in AssetInput, dr domain.AssetDraft, assetID string) (AssetInput, error) {
		interactions, err := domain.ResolveInteractionTargets(dr.Interactions, idByName)
		if err != nil {
			return in, err
		}
		parent, err := domain.ResolveParent(dr.Parent, idByName)
		if err != nil {
			return in, err
		}
		scale, err := domain.ResolveScale(dr.Scale, idByName)
		if err != nil {
			return in, err
		}
		if assetID == "" || !creatorHas(data.listRow, assetID, "interactions") {
			in.Interactions = interactions
		}
		if assetID == "" || !creatorHas(data.listRow, assetID, "parent_asset_id") {
			in.ParentAssetID = parent
		}
		if assetID == "" || !creatorHas(data.listRow, assetID, "scale") {
			in.Scale = scale
		}
		return in, nil
	}
	var pending []later
	kept := map[string]bool{}
	for _, dr := range drafts {
		if dr.SameAs == "" {
			continue
		}
		kept[dr.SameAs] = true
		cur, _ := data.findAsset(dr.SameAs)
		before := AssetInputOf(cur)
		in := reviseAsset(data, before, dr, dr.SameAs)
		in, err := resolved(in, dr, dr.SameAs)
		if err != nil {
			pending = append(pending, later{id: dr.SameAs, in: in, dr: dr, cur: &before})
			continue
		}
		if reflect.DeepEqual(in, before) {
			continue
		}
		if _, err := d.rendering.UpdateAsset(ctx, projectID, dr.SameAs, in); err != nil {
			return fmt.Errorf("%s: %w", dr.SameAs, err)
		}
	}
	for _, dr := range drafts {
		if dr.SameAs != "" {
			continue
		}
		in := AssetInput{ConceptID: dr.ConceptID, Name: dr.Name, Kind: dr.Kind, Group: dr.Group, Type: dr.Type, Tier: dr.Tier,
			ClosestView: dr.ClosestView, Interactions: []domain.AssetInteraction{}, Views: dr.Views, Articulation: []domain.AssetArticulation{},
			Anchor: dr.Anchor, Facing: dr.Facing, Content: []domain.AssetContent{},
			VisualRuleRefs: []string{}, States: []domain.AssetState{}, MustNotImply: []string{}, PaletteTokens: []string{}, Expressions: []string{},
			BaseIllustrationID: dr.BaseIllustrationID, Units: dr.Units, ToLibrary: true}
		in, rerr := resolved(in, dr, "")
		created, err := d.rendering.CreateAsset(ctx, projectID, in)
		if err != nil {
			return fmt.Errorf("%s: %w", dr.Name, err)
		}
		idByName[dr.Name] = created.AssetID
		if rerr != nil {
			pending = append(pending, later{id: created.AssetID, in: in, dr: dr})
		}
	}
	for _, p := range pending {
		assetID := p.id
		if p.cur == nil {
			assetID = ""
		}
		in, err := resolved(p.in, p.dr, assetID)
		if err != nil {
			return fmt.Errorf("%s: %w", p.id, err)
		}
		if p.cur != nil && reflect.DeepEqual(in, *p.cur) {
			continue
		}
		if p.cur == nil && reflect.DeepEqual(in, p.in) {
			continue
		}
		if _, err := d.rendering.UpdateAsset(ctx, projectID, p.id, in); err != nil {
			return fmt.Errorf("%s: %w", p.id, err)
		}
	}
	creator := []string{}
	var dropped []ProjectAsset
	for _, a := range data.assets {
		if kept[a.AssetID] {
			creator = append(creator, fieldPaths(data.listRow, a.AssetID)...)
			continue
		}
		dropped = append(dropped, a)
	}
	if err := d.deleteDropped(ctx, projectID, dropped); err != nil {
		return err
	}
	// Whatever the AI changed goes back to review, and the list is read anew from
	// rendering on the next screen.
	data.assets = nil
	return d.saveAssetList(ctx, data, []domain.AssetEntry{}, creator)
}

// deleteDropped deletes the assets the AI left out. Rendering refuses to delete
// an asset another asset's scale compares with, so an asset goes only once no
// asset still to delete compares with it; when the scales of the dropped assets
// close a loop, the scale of one of them is cleared first.
func (d *StoryboardDesk) deleteDropped(ctx context.Context, projectID string, dropped []ProjectAsset) error {
	for len(dropped) > 0 {
		refd := map[string]bool{}
		for _, a := range dropped {
			refd[a.Scale.Ref] = true
		}
		at := slices.IndexFunc(dropped, func(a ProjectAsset) bool { return !refd[a.AssetID] })
		if at < 0 {
			loose := dropped[0]
			in := AssetInputOf(loose)
			in.Scale = domain.AssetScale{}
			if _, err := d.rendering.UpdateAsset(ctx, projectID, loose.AssetID, in); err != nil {
				return fmt.Errorf("%s: %w", loose.AssetID, err)
			}
			dropped[0].Scale = domain.AssetScale{}
			continue
		}
		if err := d.rendering.DeleteAsset(ctx, projectID, dropped[at].AssetID); err != nil {
			return fmt.Errorf("%s: %w", dropped[at].AssetID, err)
		}
		dropped = slices.Delete(dropped, at, at+1)
	}
	return nil
}

// reviseAsset is in with the frame fields of the AI's draft written over every
// one the Creator did not write. The interactions, the parent and the scale are
// left to the caller, which resolves the names they carry. The views of the
// states follow the asset's views (domain.ExplicitStates), so a view the AI
// took away leaves no state drawn from it.
func reviseAsset(data *storyboardData, in AssetInput, dr domain.AssetDraft, assetID string) AssetInput {
	put := func(field string, set func()) {
		if !creatorHas(data.listRow, assetID, field) {
			set()
		}
	}
	put("concept_id", func() { in.ConceptID = dr.ConceptID })
	put("name", func() { in.Name = dr.Name })
	// A kind the Creator wrote stands: the AI's type then only applies when it
	// has that kind.
	put("type", func() {
		if !creatorHas(data.listRow, assetID, "kind") || dr.Kind == in.Kind {
			in.Type, in.Group, in.Kind = dr.Type, dr.Group, dr.Kind
		}
	})
	put("tier", func() { in.Tier = dr.Tier })
	put("closest_view", func() { in.ClosestView = dr.ClosestView })
	put("views", func() { in.Views = dr.Views })
	put("anchor", func() { in.Anchor = dr.Anchor })
	put("facing", func() { in.Facing = dr.Facing })
	in.States = nonNilStates(domain.ExplicitStates(in.States, in.Views))
	put("base_illustration_id", func() { in.BaseIllustrationID = dr.BaseIllustrationID })
	put("units", func() { in.Units = dr.Units })
	return in
}

// creatorHas reports whether the Creator wrote field of the asset.
func creatorHas(row domain.ReviewUnit, assetID, field string) bool {
	return containsStr(unitCreatorFields(row, assetID), field)
}

// --- the detail of an asset -------------------------------------------------------

// detailFields are the fields of an asset the detail writer writes.
var detailFields = []string{"portrayal", "appearance", "must_not_imply", "palette_tokens", "visual_rule_refs", "states", "articulation", "content", "backdrop_layout"}

// writeAssetDetail has the AI write the detail of one asset from its concept
// entry, the palette, the units it appears in and a summary of the other assets,
// then stores it at rendering once the answer is in and fits. The detail fields
// the Creator wrote stay; the asset leaves the approved list and, when it was
// drawn, goes back to planned at rendering.
func (d *StoryboardDesk) writeAssetDetail(ctx context.Context, projectID string, data *storyboardData, assetID, note string) error {
	cur, ok := data.findAsset(assetID)
	if !ok {
		return domain.ErrUnknownAsset
	}
	creatorFields := unitCreatorFields(data.listRow, assetID)
	machineNote := ""
	if d.detailNotes != nil {
		var err error
		if machineNote, err = d.detailNotes.AssetDetailNote(ctx, projectID, assetID); err != nil {
			return err
		}
		note = joinNotes(machineNote, note)
	}
	reply, err := d.ask(ctx, projectID, domain.PromptRoleStoryboardAssetDetail, assetDetailVars(data, cur, creatorFields, note))
	if err != nil {
		return err
	}
	dctx := domain.AssetDetailContext{Palette: domain.PaletteTokenSet(data.in.Seq.Concept.ColorSystem), VisualRules: data.in.VisualRuleRefs(),
		Group: cur.Group, Kind: cur.Kind, Views: cur.Views}
	if t, ok := data.catalog.Type(cur.Type); ok {
		dctx.Type = &t
	}
	for _, it := range cur.Interactions {
		dctx.InteractionParts = append(dctx.InteractionParts, it.Part)
	}
	detail, err := domain.ParseAssetDetailReply(reply, dctx)
	if err != nil {
		return err
	}
	if err := stopForPreview(ctx, detail); err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, f := range creatorFields {
		kept[f] = containsStr(detailFields, f)
	}
	// A portrayal the Creator emptied is not text to keep.
	if strings.TrimSpace(cur.Portrayal) == "" {
		kept["portrayal"] = false
	}
	in := AssetInputOf(cur)
	if !kept["portrayal"] {
		in.Portrayal = detail.Portrayal
	}
	if !kept["must_not_imply"] {
		in.MustNotImply = detail.MustNotImply
	}
	if !kept["palette_tokens"] {
		in.PaletteTokens = detail.PaletteTokens
	}
	if !kept["visual_rule_refs"] {
		in.VisualRuleRefs = detail.VisualRuleRefs
	}
	if !kept["states"] {
		in.States = nonNilStates(domain.ExplicitStates(detail.States, in.Views))
	}
	if !kept["articulation"] {
		in.Articulation = nonNilArticulation(detail.Articulation)
	}
	if !kept["appearance"] {
		in.Appearance = detail.Appearance
	}
	if !kept["content"] {
		in.Content = domain.NonNilContent(detail.Content)
	}
	if !kept["backdrop_layout"] {
		in.BackdropLayout = detail.BackdropLayout
	}
	updated := cur
	if !reflect.DeepEqual(in, AssetInputOf(cur)) {
		if updated, err = d.rendering.UpdateAsset(ctx, projectID, assetID, in); err != nil {
			return fmt.Errorf("%s: %w", assetID, err)
		}
		for i := range data.assets {
			if data.assets[i].AssetID == assetID {
				data.assets[i] = updated
			}
		}
		if err := d.saveAssetList(ctx, data, data.listEntries(assetID, domain.UnitPending), data.listRow.CreatorFields); err != nil {
			return err
		}
	}
	if machineNote != "" {
		return d.detailNotes.ClearAssetDetailNote(ctx, projectID, assetID)
	}
	return nil
}

// joinNotes puts the machine's note for an asset before the Creator's note.
func joinNotes(machine, creator string) string {
	machine, creator = strings.TrimSpace(machine), strings.TrimSpace(creator)
	switch {
	case machine == "":
		return creator
	case creator == "":
		return machine
	}
	return machine + "\n" + creator
}

// GenerateAssetDetail has the AI write the detail of one asset, with the
// Creator's note. It runs one model turn, so an AI outside the system can answer
// it.
func (d *StoryboardDesk) GenerateAssetDetail(ctx context.Context, projectID, assetID, note string) (*StoryboardScreen, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if _, ok := data.findAsset(assetID); !ok {
		return nil, domain.ErrUnknownAsset
	}
	if err := d.running.busy(projectID, assetsRunKey, assetID); err != nil {
		return nil, err
	}
	runCtx, finish := d.running.start(ctx, projectID, assetID)
	defer finish()
	err = d.writeAssetDetail(runCtx, projectID, data, assetID, note)
	finish()
	if err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// GenerateAllAssetDetails has the AI write the detail of every asset that has
// none, one model turn per asset in list order, each reading the details written
// before it. A failure stops the run; the details already written stay.
func (d *StoryboardDesk) GenerateAllAssetDetails(ctx context.Context, projectID, note string) (*StoryboardScreen, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := d.running.busy(projectID, assetsRunKey); err != nil {
		return nil, err
	}
	var todo []string
	for _, a := range data.assets {
		if err := d.running.busy(projectID, a.AssetID); err != nil {
			return nil, err
		}
		if !a.HasDetail() {
			todo = append(todo, a.AssetID)
		}
	}
	runCtx, finish := d.running.start(ctx, projectID, todo...)
	defer finish()
	for _, id := range todo {
		if err := d.writeAssetDetail(runCtx, projectID, data, id, note); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		d.running.done(projectID, id)
	}
	return d.State(ctx, projectID)
}

// fieldPaths are the Creator's field paths of id in row.
func fieldPaths(row domain.ReviewUnit, id string) []string {
	var out []string
	for _, f := range row.CreatorFields {
		if strings.HasPrefix(f, id+".") {
			out = append(out, f)
		}
	}
	return out
}

// --- the shots of a unit --------------------------------------------------------

// assetsReady fails with ErrAssetsMissing, naming what is not ready, unless the
// video has assets and every one is approved: shots are written only over
// drawings that exist.
func (data *storyboardData) assetsReady() error {
	if len(data.assets) == 0 {
		return fmt.Errorf("%w: chưa có tài sản nào", domain.ErrAssetsMissing)
	}
	var notReady []string
	for _, a := range data.assets {
		if a.Status != domain.AssetApproved {
			notReady = append(notReady, fmt.Sprintf("%s (%s)", a.AssetID, a.Status))
		}
	}
	if len(notReady) > 0 {
		return fmt.Errorf("%w: %s", domain.ErrAssetsMissing, strings.Join(notReady, ", "))
	}
	return nil
}

// previousShots are the shots of the plan unit before unitID; false for the
// first unit of the video.
func (data *storyboardData) previousShots(unitID string) ([]domain.Shot, bool) {
	at := unitPosition(data.in.Seq, unitID)
	if at <= 0 {
		return nil, false
	}
	return data.units[data.in.Seq.Plan.Units[at-1].UnitID].Shots, true
}

// writeUnit has the AI write the shots of one unit, reading the shots of the
// unit before it, stores them once the answer is in and fits, and draws their
// frames. The fields the Creator wrote in a shot stay and every shot goes back to
// review.
func (d *StoryboardDesk) writeUnit(ctx context.Context, projectID string, data *storyboardData, unitID, note string) error {
	ui, ok := data.in.Unit(unitID)
	if !ok {
		return domain.ErrUnknownPlanUnit
	}
	row := data.rows[unitID]
	prev, hasPrev := data.previousShots(unitID)
	vars, err := unitVars(data, unitID, prev, hasPrev, row.CreatorFields, note)
	if err != nil {
		return err
	}
	reply, err := d.ask(ctx, projectID, domain.PromptRoleStoryboardUnit, vars)
	if err != nil {
		return err
	}
	approved := map[string]domain.StoryboardAsset{}
	for _, a := range data.assets {
		if a.Status == domain.AssetApproved {
			approved[a.AssetID] = a.StoryboardAsset
		}
	}
	fresh, err := domain.ParseShotsReply(reply, domain.ShotsReplyContext{UnitRefs: ui.Unit.ScriptRefs, ApprovedAssets: approved, Typography: ui.Typography})
	if err != nil {
		return err
	}
	old := data.units[unitID]
	merged, kept, err := domain.MergeShots(fresh, old, row.CreatorFields, domain.NextShotSeq(data.units))
	if err != nil {
		return err
	}
	if err := stopForPreview(ctx, merged.Shots); err != nil {
		return err
	}
	merged.Frames = map[string]domain.DrawnFrame{}
	for _, sh := range merged.Shots {
		if fr, ok := old.Frames[sh.ShotID]; ok {
			merged.Frames[sh.ShotID] = fr
		}
	}
	if len(old.Shots) > 0 {
		row.RedoCount++
		data.rows[unitID] = row
	}
	if err := d.saveUnit(ctx, data, projectID, unitID, merged, kept, true); err != nil {
		return err
	}
	ids := make([]string, 0, len(merged.Shots))
	for _, sh := range merged.Shots {
		ids = append(ids, sh.ShotID)
	}
	return d.drawFrames(ctx, data, projectID, unitID, ids...)
}

// GenerateUnit has the AI write or rewrite the shots of one unit, with the
// Creator's note. It runs one model turn, so an AI outside the system can answer
// it.
func (d *StoryboardDesk) GenerateUnit(ctx context.Context, projectID, unitID, note string) (*StoryboardScreen, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := data.planUnit(unitID); err != nil {
		return nil, err
	}
	if err := data.assetsReady(); err != nil {
		return nil, err
	}
	if err := d.running.busy(projectID, unitID); err != nil {
		return nil, err
	}
	runCtx, finish := d.running.start(ctx, projectID, unitID)
	defer finish()
	err = d.writeUnit(runCtx, projectID, data, unitID, note)
	finish()
	if err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Review has the AI review one beat of the storyboard in one turn. A later
// review of the beat compares with its earlier findings: those the AI no longer
// reports are fixed, new ones are added. The findings of other beats stay.
func (d *StoryboardDesk) Review(ctx context.Context, projectID, beatID, note string) (*StoryboardScreen, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := d.running.busy(projectID, domain.ReviewUnitKey); err != nil {
		return nil, err
	}
	if _, ok := data.in.Seq.Beat(beatID); !ok {
		return nil, domain.ErrUnknownPlanBeat
	}
	beats := domain.ReviewBeats(data.in, data.units)
	i := slices.IndexFunc(beats, func(b domain.ReviewBeat) bool { return b.Key == beatID })
	if i < 0 {
		return nil, fmt.Errorf("%w: beat %s chưa có shot nào để rà soát", domain.ErrUnitNotWritten, beatID)
	}
	scope := data.review.BeatFindings(beats, i)
	vars := reviewVars(data, projectID, beats, i, scope, note)
	runCtx, finish := d.running.start(ctx, projectID, domain.ReviewUnitKey)
	defer finish()
	reply, err := d.ask(runCtx, projectID, domain.PromptRoleStoryboardReview, vars)
	finish()
	if err != nil {
		return nil, err
	}
	parsed, err := domain.ParseStoryboardReviewReply(reply, scope, idSet(beats[i].ShotIDs), idSet(beats[i].UnitIDs), idSet(beats[i].AssetIDs))
	if err != nil {
		return nil, err
	}
	if err := stopForPreview(ctx, parsed); err != nil {
		return nil, err
	}
	data.review = domain.MergeBeatReview(data.review, parsed, beats, i)
	if err := d.saveReview(ctx, data); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// idSet is the set of ids.
func idSet(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}
