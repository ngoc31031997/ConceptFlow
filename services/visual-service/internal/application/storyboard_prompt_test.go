package application

import (
	"strings"
	"testing"

	"visual/internal/domain"
)

func TestConceptIndexTextLeavesOutHowEachIsDrawn(t *testing.T) {
	rr := domain.RepresentationRules{
		Objects:            []domain.RepresentedThing{{ConceptID: "seed", Term: "hạt giống", Draw: "chiếc chìa khoá steel_gear"}},
		ScientificConcepts: []domain.ScientificConcept{{ConceptID: "entropy", Term: "entropy", Representation: "đồng hồ đo"}},
	}
	got := conceptIndexText(rr)
	want := "seed · vật thể · hạt giống\nentropy · khái niệm · entropy"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPlanIndexTextKeepsTheMethodNameOnly(t *testing.T) {
	var in domain.StoryboardInput
	in.Seq.Plan.Units = []domain.DocumentUnit{{
		UnitID: "VP-001", BeatID: "B1",
		EssentialVisualInfo: []domain.EssentialInfo{{Item: "bàn tay"}, {Item: "con xúc xắc"}},
		VisualApproach:      domain.VisualApproach{Method: "diagram", Description: "mô tả dài về cách dựng hình"},
	}}
	got := planIndexText(in)
	want := "VP-001 · B1 · thông tin hình bắt buộc: bàn tay; con xúc xắc · kiểu thể hiện: diagram"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if strings.Contains(got, "mô tả dài") {
		t.Fatal("the method description must not reach the asset list prompt")
	}
}

func TestUnitAssetsTextWritesInFullOnlyTheAssetsTheUnitOrItsShotsUse(t *testing.T) {
	approved := []domain.StoryboardAsset{
		{AssetID: "AST-HAND-001", Name: "Hand", Kind: domain.AssetKindProp, Tier: "hero", ClosestView: "close", Views: []string{"front", "side"}, Portrayal: "bàn tay thăm dò", Units: []string{"VP-001", "VP-002"}},
		{AssetID: "AST-LAB-001", Name: "Lab", Kind: domain.AssetKindBackdrop, Tier: "background", ClosestView: "wide", Views: []string{"front"}, Portrayal: "bàn thí nghiệm", Units: []string{"VP-003"}},
		{AssetID: "AST-LOCK-001", Name: "Lock", Kind: domain.AssetKindProp, Tier: "support", ClosestView: "medium", Views: []string{"front"}, Portrayal: "ổ khoá nứt", Units: []string{"VP-009"}},
	}
	got := unitAssetsText(approved, "VP-002", []string{"AST-LAB-001"})
	for _, want := range []string{"AST-HAND-001 · Hand · prop · hero · cỡ gần nhất: close · góc: front, side · không được gợi ý:", "AST-LAB-001 · Lab · backdrop · background · cỡ gần nhất: wide · góc: front · không được gợi ý:",
		"Tài sản khác (chỉ dùng khi khung thật sự cần): AST-LOCK-001 · Lock · prop · góc: front"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "ổ khoá nứt") {
		t.Errorf("an asset the unit and its shots do not use is named without its description:\n%s", got)
	}
}

func TestUnitAssetsTextHasNoOthersLineWhenTheUnitUsesEveryAsset(t *testing.T) {
	approved := []domain.StoryboardAsset{{AssetID: "AST-HAND-001", Name: "Hand", Kind: domain.AssetKindProp, Tier: "hero", Units: []string{"VP-001"}}}
	if got := unitAssetsText(approved, "VP-001", nil); strings.Contains(got, "Tài sản khác") {
		t.Errorf("no other assets, no closing line: %q", got)
	}
}
