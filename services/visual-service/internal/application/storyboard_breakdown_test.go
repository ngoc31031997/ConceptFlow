package application

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"visual/internal/domain"
)

// breakdownAssetJSON is one asset of a phase-1 reply with its breakdown.
func breakdownAssetJSON(sameAs, name, kind, tier, closest, interactions string, views ...string) string {
	concept := "astro"
	if kind == domain.AssetKindBackdrop {
		concept = ""
	}
	return fmt.Sprintf(`{"same_as":%q,"concept_id":%q,"name":%q,"type":%q,"parent":"","tier":%q,"closest_view":%q,"interactions":%s,"views":["%s"],"base_illustration_id":"","units":[]}`,
		sameAs, concept, name, typeOfKind(kind), tier, closest, interactions, strings.Join(views, `","`))
}

func TestStoryboardBreakdown_APhaseOneReplyReachesRenderingWithTargetsTurnedIntoIds(t *testing.T) {
	f := newSbFixture(t)
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		breakdownAssetJSON("", "Hand", "character", "hero", "extreme_close", `[{"verb":"grip","target":"Cup","part":"thumb"}]`, "front", "side"),
		breakdownAssetJSON("", "Cup", "prop", "support", "close", `[]`, "three_quarter")))
	st := f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	if len(st.Assets.Items) != 2 {
		t.Fatalf("assets %+v", st.Assets.Items)
	}
	hand, cup := f.rendering.assets[0], f.rendering.assets[1]
	if hand.ClosestView != "extreme_close" || len(hand.Views) != 2 || hand.Views[1] != "side" || cup.Views[0] != "three_quarter" {
		t.Errorf("closest view and views must reach rendering: %+v %+v", hand.StoryboardAsset, cup.StoryboardAsset)
	}
	if len(hand.Interactions) != 1 || hand.Interactions[0] != (domain.AssetInteraction{Verb: "grip", Target: cup.AssetID, Part: "thumb"}) {
		t.Errorf("a target written as a name is sent as the asset id: %+v", hand.Interactions)
	}
	if got := st.Assets.Items[0]; got.ClosestView != "extreme_close" || len(got.Interactions) != 1 {
		t.Errorf("the screen carries the breakdown: %+v", got)
	}
}

func TestStoryboardBreakdown_AKeptAssetCanActOnANewOneAndTheCreatorsFieldsStay(t *testing.T) {
	f := newSbFixture(t)
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		breakdownAssetJSON("", "Hand", "character", "hero", "close", `[]`, "front"),
		breakdownAssetJSON("", "Cup", "prop", "support", "medium", `[]`, "front")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	f.must(f.desk.EditAsset(f.ctx, project, "AST-CUP-001", jfields(t, map[string]any{"closest_view": "wide", "views": []string{"top"}})))
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		breakdownAssetJSON("AST-HAND-001", "Hand", "character", "hero", "close", `[{"verb":"lift","target":"Lamp","part":"palm"},{"verb":"grip","target":"Cup","part":"thumb"}]`, "front"),
		breakdownAssetJSON("AST-CUP-001", "Cup", "prop", "support", "close", `[]`, "front", "side"),
		breakdownAssetJSON("", "Lamp", "prop", "support", "medium", `[]`, "front")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	var hand, cup, lamp ProjectAsset
	for _, a := range f.rendering.assets {
		switch a.Name {
		case "Hand":
			hand = a
		case "Cup":
			cup = a
		case "Lamp":
			lamp = a
		}
	}
	if len(hand.Interactions) != 2 || hand.Interactions[0].Target != lamp.AssetID || hand.Interactions[1].Target != cup.AssetID {
		t.Errorf("a kept asset acting on a new one gets the new id: %+v", hand.Interactions)
	}
	if cup.ClosestView != "wide" || len(cup.Views) != 1 || cup.Views[0] != "top" {
		t.Errorf("closest_view and views the Creator wrote must stay: %+v", cup.StoryboardAsset)
	}
}

func TestStoryboardBreakdown_TheCreatorsInteractionsAreNotOverwrittenByAnAIRun(t *testing.T) {
	f := newSbFixture(t)
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		breakdownAssetJSON("", "Hand", "character", "hero", "close", `[]`, "front"),
		breakdownAssetJSON("", "Cup", "prop", "support", "medium", `[]`, "front")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	f.must(f.desk.EditAsset(f.ctx, project, "AST-HAND-001", jfields(t, map[string]any{
		"interactions": []domain.AssetInteraction{{Verb: "pinch", Target: "AST-CUP-001", Part: "index"}}})))
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		breakdownAssetJSON("AST-HAND-001", "Hand", "character", "hero", "close", `[{"verb":"grip","target":"Cup","part":"thumb"}]`, "front"),
		breakdownAssetJSON("AST-CUP-001", "Cup", "prop", "support", "medium", `[]`, "front")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	got := f.rendering.assets[0].Interactions
	if len(got) != 1 || got[0].Verb != "pinch" || got[0].Part != "index" {
		t.Errorf("interactions: %+v", got)
	}
}

func TestStoryboardBreakdown_ACreatorAssetGetsTheDefaultsAndABadBreakdownIs400(t *testing.T) {
	f := newSbFixture(t)
	st := f.must(f.desk.AddAsset(f.ctx, project, jfields(t, map[string]any{"concept_id": "astro", "name": "Astro", "tier": "hero"})))
	got := st.Assets.Items[0]
	if got.Kind != domain.AssetKindProp || got.ClosestView != domain.ShotSizeClose || len(got.Views) != 1 || got.Views[0] != "front" {
		t.Errorf("a hand-added asset is a prop, close for a hero, seen from the front: %+v", got)
	}
	st = f.must(f.desk.AddAsset(f.ctx, project, jfields(t, map[string]any{"name": "Rock", "tier": "background"})))
	if st.Assets.Items[1].ClosestView != domain.ShotSizeWide {
		t.Errorf("a background asset defaults to wide: %q", st.Assets.Items[1].ClosestView)
	}
	bad := map[string]map[string]any{
		"kind figure":       {"name": "Bad", "kind": "figure"},
		"closest_view":      {"name": "Bad", "closest_view": "huge"},
		"unknown verb":      {"name": "Bad", "interactions": []domain.AssetInteraction{{Verb: "hug", Target: "", Part: "arm"}}},
		"target not an id":  {"name": "Bad", "interactions": []domain.AssetInteraction{{Verb: "grip", Target: "Cup", Part: "arm"}}},
		"target no asset":   {"name": "Bad", "interactions": []domain.AssetInteraction{{Verb: "grip", Target: "AST-NOPE-001", Part: "arm"}}},
		"empty part":        {"name": "Bad", "interactions": []domain.AssetInteraction{{Verb: "grip", Target: "", Part: " "}}},
		"empty views":       {"name": "Bad", "views": []string{}},
		"unknown view":      {"name": "Bad", "views": []string{"left"}},
		"repeated view":     {"name": "Bad", "views": []string{"front", "front"}},
		"empty pivot":       {"name": "Bad", "articulation": []domain.AssetArticulation{{Part: "thumb", Pivot: ""}}},
		"unknown field now": {"name": "Bad", "detail_level": "rich"},
	}
	for name, fields := range bad {
		t.Run(name, func(t *testing.T) {
			before := len(f.rendering.assets)
			if _, err := f.desk.AddAsset(f.ctx, project, jfields(t, fields)); !errors.Is(err, domain.ErrInvalidEdit) {
				t.Fatalf("want ErrInvalidEdit, got %v", err)
			}
			if len(f.rendering.assets) != before {
				t.Error("rendering must not be asked")
			}
		})
	}
	ok := map[string]any{"name": "Cup", "interactions": []domain.AssetInteraction{{Verb: "grip", Target: got.AssetID, Part: "thumb"}},
		"articulation": []domain.AssetArticulation{{Part: "thumb", Pivot: "gốc ngón cái"}}, "views": []string{"front", "top"}}
	st = f.must(f.desk.AddAsset(f.ctx, project, jfields(t, ok)))
	cup := st.Assets.Items[2]
	if len(cup.Interactions) != 1 || len(cup.Articulation) != 1 || len(cup.Views) != 2 || !containsStr(cup.CreatorFields, "interactions") {
		t.Errorf("the Creator's breakdown is kept: %+v", cup)
	}
}

func TestStoryboardBreakdown_APhaseTwoReplyWritesTheArticulationAndKeepsTheCreators(t *testing.T) {
	f := newSbFixture(t)
	f.listedAssets()
	reply := `{"detail":{"portrayal":"bàn tay","must_not_imply":[],"palette_tokens":["ink"],"visual_rule_refs":[],"states":[{"state_id":"idle","description":"nắm"}],"articulation":[{"part":"thumb","pivot":"gốc ngón cái"}]}}`
	f.queue(domain.PromptRoleStoryboardAssetDetail, reply)
	st := f.must(f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""))
	if got := st.Assets.Items[0].Articulation; len(got) != 1 || got[0].Part != "thumb" || got[0].Pivot != "gốc ngón cái" {
		t.Fatalf("articulation reaches rendering: %+v", got)
	}
	f.must(f.desk.EditAsset(f.ctx, project, "AST-ASTRO-001", jfields(t, map[string]any{"articulation": []domain.AssetArticulation{{Part: "lid", Pivot: "bản lề"}}})))
	f.queue(domain.PromptRoleStoryboardAssetDetail, reply)
	st = f.must(f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""))
	if got := st.Assets.Items[0].Articulation; len(got) != 1 || got[0].Part != "lid" {
		t.Errorf("an articulation the Creator wrote stays: %+v", got)
	}
}

func TestStoryboardBreakdown_ThePromptsCarryTheBreakdown(t *testing.T) {
	cup := ProjectAsset{StoryboardAsset: domain.StoryboardAsset{AssetID: "AST-CUP-001", Name: "Cup", Kind: domain.AssetKindProp, Tier: "support",
		ClosestView: "close", Views: []string{"three_quarter"}}}
	hand := ProjectAsset{StoryboardAsset: domain.StoryboardAsset{AssetID: "AST-HAND-001", ConceptID: "hand", Name: "Hand", Kind: domain.AssetKindCharacter, Tier: "hero",
		ClosestView: "extreme_close", Views: []string{"front", "side"},
		Interactions: []domain.AssetInteraction{{Verb: "grip", Target: "AST-CUP-001", Part: "thumb"}, {Verb: "point", Part: "index"}},
		Articulation: []domain.AssetArticulation{{Part: "thumb", Pivot: "gốc ngón cái"}}}}
	if got := currentAssetsText([]ProjectAsset{hand, cup}); !strings.Contains(got,
		"cỡ gần nhất: extreme_close · góc: front, side · thao tác: grip Cup bằng thumb; point bằng index · unit:") {
		t.Errorf("current assets show the target by name:\n%s", got)
	}
	data := &storyboardData{assets: []ProjectAsset{hand, cup}}
	data.in = domain.StoryboardInput{}
	vars := assetDetailVars(data, hand, nil, "")
	want := "AST-HAND-001 · khái niệm hand · Hand · nhóm: (không có) · type: (không có) · kind: character · cha: (không có) · hero · cỡ gần nhất: extreme_close · thao tác: grip Cup bằng thumb; point bằng index · góc: front, side · hình gốc: (không có) · cỡ: không so · neo: (chưa có) · hướng: (chưa có)"
	if vars["asset"] != want {
		t.Errorf("asset line:\n got %s\nwant %s", vars["asset"], want)
	}
	if got := assetDetailVars(data, cup, nil, "")["asset"]; !strings.Contains(got, "thao tác: (không có)") {
		t.Errorf("an asset with no interaction says so: %s", got)
	}
	if got := currentDetailText(hand.StoryboardAsset); got != "(chưa có)" {
		t.Errorf("no portrayal, no detail: %s", got)
	}
	hand.Portrayal = "bàn tay"
	if got := currentDetailText(hand.StoryboardAsset); !strings.Contains(got, `"articulation":[{"part":"thumb","pivot":"gốc ngón cái"}]`) {
		t.Errorf("the current detail shows the articulation: %s", got)
	}
}

func TestStoryboardBreakdown_AShotAngleOutsideTheViewsIs400AndACloserShotWarns(t *testing.T) {
	f := newSbFixture(t)
	astro, _ := f.approvedAssets()
	st := f.writeUnit1()
	shotID := unitOf(st, "VP-001").Shots[0].ShotID
	comp := func(angle string, camera string) map[string]any {
		return map[string]any{"composition": map[string]any{"subject": astro, "subject_position": "lower_left", "subject_angle": angle,
			"main_object": "", "main_object_position": "", "camera_view": camera}}
	}
	if _, err := f.desk.EditShot(f.ctx, project, "VP-001", shotID, jfields(t, comp("side", "wide"))); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("an angle the asset has no view for: want ErrInvalidEdit, got %v", err)
	}
	if _, err := f.desk.EditShot(f.ctx, project, "VP-001", shotID, jfields(t, comp("left", "wide"))); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("an angle outside the vocabulary: want ErrInvalidEdit, got %v", err)
	}
	f.must(f.desk.EditShot(f.ctx, project, "VP-001", shotID, jfields(t, comp("front", "wide"))))
	f.must(f.desk.EditAsset(f.ctx, project, astro, jfields(t, map[string]any{"closest_view": "medium"})))
	st = f.must(f.desk.EditShot(f.ctx, project, "VP-001", shotID, jfields(t, comp("front", "close"))))
	var warned bool
	for _, p := range unitOf(st, "VP-001").Shots[0].Problems {
		warned = warned || p.Check == domain.CheckAssetClosestView
	}
	if !warned {
		t.Errorf("a hero brought to close while its closest view is medium must warn: %+v", unitOf(st, "VP-001").Shots[0].Problems)
	}
}
