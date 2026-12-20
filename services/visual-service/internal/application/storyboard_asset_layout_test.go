package application

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"visual/internal/domain"
)

// withFrame puts the scale, anchor and facing keys into an asset of a frame reply.
func withFrame(asset, scaleRef string, ratio float64, anchor, facing string) string {
	scale, _ := json.Marshal(domain.AssetScale{Ref: scaleRef, Ratio: ratio})
	return strings.Replace(asset, `"views":["front"]`, `"views":["front"],"scale":`+string(scale)+`,"anchor":"`+anchor+`","facing":"`+facing+`"`, 1)
}

// withViews sets the views of an asset of a frame reply.
func withViews(asset, views string) string {
	return strings.Replace(asset, `"views":["front"]`, `"views":`+views, 1)
}

func (f *sbFixture) asset(name string) ProjectAsset {
	f.t.Helper()
	for _, a := range f.rendering.assets {
		if a.Name == name {
			return a
		}
	}
	f.t.Fatalf("no asset %s at rendering", name)
	return ProjectAsset{}
}

func TestAssetLayout_TheFrameReplyWritesScaleAnchorAndFacingWithTheRefAsAnId(t *testing.T) {
	f := newSbFixture(t)
	// The cup is listed before the astronaut its scale compares with.
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		withFrame(assetJSON("", "astro", "Cup", "prop", "support", "VP-001"), "Astro", 0.25, "bottom_center", "none"),
		withFrame(assetJSON("", "astro", "Astro", "character", "hero", "VP-001"), "", 0, "bottom_center", "right")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	cup, astro := f.asset("Cup"), f.asset("Astro")
	if cup.Scale != (domain.AssetScale{Ref: astro.AssetID, Ratio: 0.25}) || cup.Anchor != "bottom_center" || cup.Facing != "none" {
		t.Errorf("the cup compares with the astronaut by id: %+v", cup.StoryboardAsset)
	}
	if astro.Facing != "right" || astro.Scale != (domain.AssetScale{}) {
		t.Errorf("the astronaut: %+v", astro.StoryboardAsset)
	}

	// The next frame turn shows the scale by name.
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		withFrame(assetJSON(cup.AssetID, "astro", "Cup", "prop", "support", "VP-001"), "Astro", 0.25, "bottom_center", "none"),
		withFrame(assetJSON(astro.AssetID, "astro", "Astro", "character", "hero", "VP-001"), "", 0, "bottom_center", "right")))
	f.llm.calls = nil
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	if p := f.llm.calls[0].System; !strings.Contains(p, "cỡ: 0.25 × Astro · neo: bottom_center · hướng: none") || !strings.Contains(p, "cỡ: không so · neo: bottom_center · hướng: right") {
		t.Errorf("the current assets carry scale, anchor and facing:\n%s", p)
	}
}

func TestAssetLayout_AFrameReplyWithoutTheNewKeysStillApplies(t *testing.T) {
	f := newSbFixture(t)
	f.listedAssets()
	if a := f.asset("Astro"); a.Anchor != "" || a.Scale != (domain.AssetScale{}) || a.Content == nil {
		t.Errorf("an old reply lists the asset with empty new fields: %+v", a.StoryboardAsset)
	}
}

func TestAssetLayout_AFrameReplyWithAWrongScaleChangesNothing(t *testing.T) {
	f := newSbFixture(t)
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		withFrame(assetJSON("", "astro", "Astro", "character", "hero", "VP-001"), "Ghost", 1, "bottom_center", "right")))
	if _, err := f.desk.GenerateAssets(f.ctx, project, ""); !errors.Is(err, domain.ErrUnreadableReply) || !strings.Contains(err.Error(), "Ghost") {
		t.Fatalf("want an unreadable reply naming the ref, got %v", err)
	}
	if len(f.rendering.assets) != 0 {
		t.Error("nothing may be created")
	}
}

func TestAssetLayout_ALaterFrameKeepsTheCreatorsAnchorAndTrimsTheViewsOfStates(t *testing.T) {
	f := newSbFixture(t)
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(withViews(assetJSON("", "astro", "Astro", "character", "hero", "VP-001"), `["front","side"]`)))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	astro := f.asset("Astro")
	f.must(f.desk.EditAsset(f.ctx, project, astro.AssetID, jfields(t, map[string]any{"anchor": "top_center", "states": []map[string]any{
		{"state_id": "idle", "description": "nghỉ", "views": []string{}},
		{"state_id": "open", "description": "mở", "views": []string{"side"}},
	}})))
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		withFrame(assetJSON(astro.AssetID, "astro", "Astro", "character", "hero", "VP-001"), "", 0, "center", "left")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	got := f.asset("Astro")
	if got.Anchor != "top_center" || got.Facing != "left" {
		t.Errorf("the Creator's anchor stays, the AI's facing is written: %+v", got.StoryboardAsset)
	}
	if !reflect.DeepEqual(got.States[0].Views, []string{"front"}) || !reflect.DeepEqual(got.States[1].Views, []string{"front"}) {
		t.Errorf("the dropped view leaves the states: %+v", got.States)
	}
}

func TestAssetLayout_DroppedAssetsAreDeletedAfterThoseComparingWithThem(t *testing.T) {
	f := newSbFixture(t)
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		withFrame(assetJSON("", "astro", "Astro", "character", "hero", "VP-001"), "", 0, "bottom_center", "right"),
		withFrame(assetJSON("", "astro", "Cup", "prop", "support", "VP-001"), "Astro", 0.2, "bottom_center", "none"),
		withFrame(assetJSON("", "astro", "Hat", "prop", "support", "VP-001"), "Cup", 0.5, "bottom_center", "none")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(assetJSON("", "astro", "Moon", "prop", "support", "VP-001")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	if len(f.rendering.assets) != 1 || f.rendering.assets[0].Name != "Moon" {
		t.Errorf("every dropped asset is deleted: %+v", f.rendering.assets)
	}
}

func TestAssetLayout_TheDetailReplyWritesTheNewFieldsAndTheViewsOfStatesInFull(t *testing.T) {
	f := newSbFixture(t)
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		withViews(assetJSON("", "astro", "Astro", "character", "hero", "VP-001"), `["front","side","back"]`),
		assetJSON("", "", "Space", "backdrop", "background", "VP-001")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	f.queue(domain.PromptRoleStoryboardAssetDetail,
		`{"detail":{"portrayal":"vui","appearance":"tròn","must_not_imply":[],"palette_tokens":["ink"],"visual_rule_refs":[],`+
			`"states":[{"state_id":"idle","description":"nghỉ","views":[]},{"state_id":"wave","description":"vẫy","views":["back","side"]},{"state_id":"sit","description":"ngồi","views":[]}],`+
			`"articulation":[],"content":[],"backdrop_layout":null}}`,
		`{"detail":{"portrayal":"rộng","appearance":"trời đêm","must_not_imply":[],"palette_tokens":["navy"],"visual_rule_refs":[],`+
			`"states":[{"state_id":"idle","description":"tĩnh","views":[]}],"articulation":[{"part":"sky","pivot":"trên"},{"part":"near","pivot":"dưới"}],`+
			`"content":[],"backdrop_layout":{"layers":[{"layer":"sky","description":"sao"},{"layer":"near","description":"đá"}],"horizon":"low","free_zones":["center"]}}}`)
	st := f.writeMissingDetails()
	astro, space := f.asset("Astro"), f.asset("Space")
	if astro.Appearance != "tròn" || !reflect.DeepEqual(astro.States[0].Views, []string{"front", "side", "back"}) ||
		!reflect.DeepEqual(astro.States[1].Views, []string{"back", "side"}) || !reflect.DeepEqual(astro.States[2].Views, []string{"front"}) {
		t.Errorf("the astronaut's appearance and the views of its states: %+v", astro.StoryboardAsset)
	}
	if space.BackdropLayout == nil || space.BackdropLayout.FreeZones[0] != "center" || space.Appearance != "trời đêm" {
		t.Errorf("the backdrop's layout: %+v", space.StoryboardAsset)
	}
	for _, it := range st.Assets.Items {
		if it.SpecMissing == nil {
			t.Errorf("%s: spec_missing is a list", it.AssetID)
		}
	}
	if !reflect.DeepEqual(st.Assets.Items[0].SpecMissing, []string{domain.SpecAnchor, domain.SpecFacing}) {
		t.Errorf("the screen names what the astronaut lacks: %v", st.Assets.Items[0].SpecMissing)
	}

	// The next detail turn reads the current detail with the views the way the prompt writes them.
	f.queue(domain.PromptRoleStoryboardAssetDetail, detailReply("vui"))
	f.llm.calls = nil
	f.must(f.desk.GenerateAssetDetail(f.ctx, project, astro.AssetID, ""))
	p := f.llm.calls[0].System
	for _, want := range []string{`"appearance":"tròn"`, `{"state_id":"idle","description":"nghỉ","views":[]}`,
		`{"state_id":"wave","description":"vẫy","views":["back","side"]}`, `{"state_id":"sit","description":"ngồi","views":[]}`,
		"hình gốc: (không có) · cỡ: không so · neo: (chưa có) · hướng: (chưa có)"} {
		if !strings.Contains(p, want) {
			t.Errorf("the detail prompt lacks %s", want)
		}
	}
	if got := f.asset("Astro"); got.Appearance != "" || !reflect.DeepEqual(got.States[0].Views, []string{"front", "side", "back"}) {
		t.Errorf("a reply without the new keys still applies: %+v", got.StoryboardAsset)
	}
}

func TestAssetLayout_TheDetailTurnKeepsTheCreatorsAppearanceAndRefusesWrongContent(t *testing.T) {
	f := newSbFixture(t)
	f.listedAssets()
	f.must(f.desk.EditAsset(f.ctx, project, "AST-ASTRO-001", jfields(t, map[string]any{"appearance": "do Creator viết"})))
	f.queue(domain.PromptRoleStoryboardAssetDetail, `{"detail":{"portrayal":"vui","appearance":"AI viết","must_not_imply":[],"palette_tokens":[],"visual_rule_refs":[],`+
		`"states":[{"state_id":"idle","description":"nghỉ"}],"articulation":[]}}`)
	f.must(f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""))
	if a := f.asset("Astro"); a.Appearance != "do Creator viết" || a.Portrayal != "vui" {
		t.Errorf("the Creator's appearance stays: %+v", a.StoryboardAsset)
	}
	f.queue(domain.PromptRoleStoryboardAssetDetail, `{"detail":{"portrayal":"buồn","must_not_imply":[],"palette_tokens":[],"visual_rule_refs":[],`+
		`"states":[{"state_id":"idle","description":"nghỉ"}],"articulation":[{"part":"bar","pivot":"p"}],"content":[{"slot":"bar","text":"1"}]}}`)
	if _, err := f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""); !errors.Is(err, domain.ErrUnreadableReply) {
		t.Fatalf("content on a character is refused, got %v", err)
	}
	if f.asset("Astro").Portrayal != "vui" {
		t.Error("nothing is stored from a refused reply")
	}
}

func TestAssetLayout_TheDetailUnitsCarryThePlanLabels(t *testing.T) {
	f := newSbFixture(t)
	plan := domain.PlanDocument{DocumentID: "visual-plan-v1", SourceVersions: domain.PlanSourceVersions{Script: 2, VisualConcept: 1}, Units: []domain.DocumentUnit{
		{UnitID: "VP-001", Order: 1, BeatID: "b1", ScriptRefs: []string{"b1.1"}, CommunicationGoal: "mở", OnScreenText: []string{"10 km", "Tầng mây"}},
		{UnitID: "VP-002", Order: 2, BeatID: "b1", ScriptRefs: []string{"b1.2", "b1.3"}, CommunicationGoal: "giữa"},
		{UnitID: "VP-003", Order: 3, BeatID: "b2", ScriptRefs: []string{"b2.1"}, CommunicationGoal: "đóng"},
	}}
	raw, _ := json.Marshal(plan)
	f.store.plans[0].Document = raw
	f.listedAssets()
	f.queue(domain.PromptRoleStoryboardAssetDetail, detailReply("vui"))
	f.must(f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""))
	p := f.llm.calls[0].System
	if !strings.Contains(p, "nhãn của kế hoạch hình: 10 km; Tầng mây") || !strings.Contains(p, "nhãn của kế hoạch hình: (không có)") {
		t.Errorf("each unit of the detail carries its plan labels:\n%s", p)
	}
}

func TestAssetLayout_TheCreatorsWrongValuesAreRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		id     string
		fields map[string]any
	}{
		"an anchor outside the list":   {"AST-ASTRO-001", map[string]any{"anchor": "floor"}},
		"a facing outside the list":    {"AST-ASTRO-001", map[string]any{"facing": "up"}},
		"a scale ref that is no asset": {"AST-ASTRO-001", map[string]any{"scale": map[string]any{"ref": "AST-GHOST-001", "ratio": 1}}},
		"a scale ref to itself":        {"AST-ASTRO-001", map[string]any{"scale": map[string]any{"ref": "AST-ASTRO-001", "ratio": 1}}},
		"a scale ref with no ratio":    {"AST-ASTRO-001", map[string]any{"scale": map[string]any{"ref": "AST-SPACE-001", "ratio": 0}}},
		"content on a character":       {"AST-ASTRO-001", map[string]any{"content": []map[string]any{{"slot": "a", "text": "x"}}}},
		"a layout on a character": {"AST-ASTRO-001", map[string]any{"backdrop_layout": map[string]any{
			"layers": []map[string]any{{"layer": "far", "description": "núi"}}, "horizon": "low", "free_zones": []string{}}}},
		"an empty layout on a backdrop": {"AST-SPACE-001", map[string]any{"backdrop_layout": map[string]any{}}},
		"a state view the asset lacks": {"AST-ASTRO-001", map[string]any{"states": []map[string]any{
			{"state_id": "idle", "description": "nghỉ"}, {"state_id": "open", "description": "mở", "views": []string{"side"}}}}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSbFixture(t)
			f.listedAssets()
			if _, err := f.desk.EditAsset(f.ctx, project, tc.id, jfields(t, tc.fields)); !errors.Is(err, domain.ErrInvalidEdit) {
				t.Fatalf("want ErrInvalidEdit, got %v", err)
			}
		})
	}
	f := newSbFixture(t)
	f.listedAssets()
	st := f.must(f.desk.EditAsset(f.ctx, project, "AST-ASTRO-001", jfields(t, map[string]any{
		"scale": map[string]any{"ref": "AST-SPACE-001", "ratio": 0.5}, "anchor": "center", "facing": "viewer"})))
	if a := st.Assets.Items[0]; a.Scale.Ref != "AST-SPACE-001" || a.Facing != "viewer" || !containsStr(a.CreatorFields, "scale") {
		t.Errorf("valid new fields are written and kept as the Creator's: %+v", a)
	}
}

func TestAssetLayout_TheShotPromptListsTheViewsOfStatesAndTheFreeZones(t *testing.T) {
	line := assetsLinesText([]domain.StoryboardAsset{
		{AssetID: "AST-A-001", Name: "A", Kind: domain.AssetKindProp, Tier: "hero", Views: []string{"front", "side"}, Portrayal: "mô tả để vẽ",
			MustNotImply: []string{"vật rắn"}, States: []domain.AssetState{{StateID: "idle", Description: "nghỉ", Views: []string{"front", "side"}}, {StateID: "open", Description: "mở", Views: []string{"side"}}}},
		{AssetID: "AST-B-001", Name: "B", Kind: domain.AssetKindBackdrop, Tier: "background", Views: []string{"front"},
			BackdropLayout: &domain.BackdropLayout{Layers: []domain.BackdropLayer{{Layer: "far", Description: "núi"}}, Horizon: "low", FreeZones: []string{"center", "lower_left"}}},
		{AssetID: "AST-C-001", Name: "C", Kind: domain.AssetKindBackdrop, Tier: "background", Views: []string{"front"}},
	})
	for _, want := range []string{"idle (góc: front, side) | open (góc: side)", "vùng trống: center, lower_left", "vùng trống: (không có)"} {
		if !strings.Contains(line, want) {
			t.Errorf("the asset lines lack %q:\n%s", want, line)
		}
	}
	if strings.Count(line, "vùng trống") != 2 {
		t.Errorf("only backdrops give free zones:\n%s", line)
	}
	for _, drawingOnly := range []string{"mô tả để vẽ", "nghỉ", "mở"} {
		if strings.Contains(line, drawingOnly) {
			t.Errorf("the shot prompt carries the drawing text %q of an asset or state:\n%s", drawingOnly, line)
		}
	}
	if !strings.Contains(line, "không được gợi ý: vật rắn") {
		t.Errorf("the shot prompt keeps what an asset must not imply:\n%s", line)
	}
}
