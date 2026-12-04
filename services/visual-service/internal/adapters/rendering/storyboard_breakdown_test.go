package rendering

import (
	"context"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestStoryboardClient_AnAssetBreakdownGoesToRenderingAndComesBack(t *testing.T) {
	ctx := context.Background()
	asset := `{"asset_id":"AST-HAND-001","concept_id":"hand","name":"Hand","kind":"character","tier":"hero","closest_view":"extreme_close",` +
		`"interactions":[{"verb":"grip","target":"AST-CUP-001","part":"thumb"}],"views":["front","side"],` +
		`"articulation":[{"part":"thumb","pivot":"gốc ngón cái"}],"detail_level":"rich","status":"planned"}`
	c, rec := fakeRendering(t, 201, asset)
	in := application.AssetInput{Name: "Hand", Kind: "character", Tier: "hero", ClosestView: "extreme_close",
		Interactions: []domain.AssetInteraction{{Verb: "grip", Target: "AST-CUP-001", Part: "thumb"}}, Views: []string{"front", "side"},
		Articulation: []domain.AssetArticulation{{Part: "thumb", Pivot: "gốc ngón cái"}}}
	got, err := c.CreateAsset(ctx, "p1", in)
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{
		"closest_view": `"extreme_close"`,
		"views":        `["front","side"]`,
		"interactions": `[{"verb":"grip","target":"AST-CUP-001","part":"thumb"}]`,
		"articulation": `[{"part":"thumb","pivot":"gốc ngón cái"}]`,
	} {
		if string(rec.body[field]) != want {
			t.Errorf("%s sent as %s, want %s", field, rec.body[field], want)
		}
	}
	if got.ClosestView != "extreme_close" || got.DetailLevel != "rich" || len(got.Views) != 2 || got.Interactions[0].Target != "AST-CUP-001" ||
		got.Articulation[0].Pivot != "gốc ngón cái" || got.Kind != "character" {
		t.Errorf("read back %+v", got.StoryboardAsset)
	}
	c, rec = fakeRendering(t, 200, asset)
	if _, err := c.UpdateAsset(ctx, "p1", "AST-HAND-001", application.AssetInputOf(got)); err != nil {
		t.Fatal(err)
	}
	if string(rec.body["closest_view"]) != `"extreme_close"` || string(rec.body["views"]) != `["front","side"]` {
		t.Errorf("an update that leaves the asset as it is sends the breakdown back: %v", rec.body)
	}
	if _, sent := rec.body["detail_level"]; sent {
		t.Error("detail_level is rendering's to compute and is never sent")
	}
}
