package application

import (
	"strings"
	"testing"

	"visual/internal/domain"
)

func TestMotionAssetsTextNamesPartsAndStateIDsOnly(t *testing.T) {
	src := domain.MotionSources{
		Storyboard: domain.StoryboardDocument{Shots: []domain.DocumentShot{
			{ShotID: "SH-001", BeatID: "b1", AssetRefs: []domain.AssetRef{{AssetID: "AST-A", State: "closed"}}},
			{ShotID: "SH-002", BeatID: "b1", AssetRefs: []domain.AssetRef{{AssetID: "AST-A", State: "open"}}},
			{ShotID: "SH-003", BeatID: "b2", AssetRefs: []domain.AssetRef{{AssetID: "AST-B"}}},
		}},
		Manifest: domain.AssetManifest{Version: 1, Assets: []domain.ManifestAsset{
			{
				AssetID: "AST-A", Name: "Door", Group: "prop", Type: "object", Views: []string{"front", "side"},
				Parts: []domain.ManifestPart{
					{Name: "leaf", Pivot: "Bản lề bên trái của cánh cửa"},
					{Name: "handle", Pivot: "Tâm tay nắm"},
				},
				States: []domain.ManifestState{
					{StateID: "closed", Description: "Cánh cửa đóng kín"},
					{StateID: "open", Description: "Cánh cửa mở rộng"},
				},
			},
			{AssetID: "AST-B", Name: "Lamp"},
		}},
	}

	got := motionAssetsText(src, "b1")

	want := "AST-A — Door — prop/object\nbộ phận: leaf; handle\ntrạng thái: closed; open\ngóc vẽ: front, side"
	if got != want {
		t.Fatalf("assets text:\n%s\nwant:\n%s", got, want)
	}
	for _, drawingOnly := range []string{"Bản lề", "Tâm tay nắm", "đóng kín", "mở rộng", "AST-B"} {
		if strings.Contains(got, drawingOnly) {
			t.Errorf("assets text carries %q", drawingOnly)
		}
	}
}
