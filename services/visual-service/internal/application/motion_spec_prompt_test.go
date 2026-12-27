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

func TestMotionAssetsTextListsAttachableBodyPartsOnlyForHumanAssets(t *testing.T) {
	src := domain.MotionSources{
		Storyboard: domain.StoryboardDocument{Shots: []domain.DocumentShot{
			{ShotID: "SH-001", BeatID: "b1", AssetRefs: []domain.AssetRef{{AssetID: "AST-H"}, {AssetID: "AST-O"}}},
		}},
		Manifest: domain.AssetManifest{Version: 1, Assets: []domain.ManifestAsset{
			{AssetID: "AST-H", Name: "Teacher", Group: "character", Type: domain.AssetTypeHuman},
			{AssetID: "AST-O", Name: "Door", Group: "prop", Type: "object"},
		}},
	}
	blocks := strings.Split(motionAssetsText(src, "b1"), "\n\n")
	line := "chỗ gắn được (chỉ để gắn, không cử động riêng): " + strings.Join(domain.PersonBodyWords(), ", ")
	if len(blocks) != 2 || !strings.HasSuffix(blocks[0], "\n"+line) {
		t.Errorf("human block should end with the attachable line:\n%s", blocks[0])
	}
	if !strings.HasPrefix(line, "chỗ gắn được (chỉ để gắn, không cử động riêng): head, neck, face,") || strings.Contains(blocks[1], "chỗ gắn được") {
		t.Errorf("line %q / non-human block %q", line, blocks[1])
	}
}

func TestExtraPlacementTextSaysWhatAnAttachedAssetIsAttachedTo(t *testing.T) {
	cases := []struct {
		e    domain.ExtraPlacement
		want string
	}{
		{domain.ExtraPlacement{AssetID: "AST-B", Position: "upper_left"}, "AST-B @ upper_left (góc đầu, trạng thái của shot)"},
		{domain.ExtraPlacement{AssetID: "AST-B", AttachTo: &domain.ExtraAttach{AssetID: "AST-A", Part: "arm", Side: "above"}},
			"AST-B gắn vào “arm” của AST-A, phía trên (góc đầu, trạng thái của shot)"},
		{domain.ExtraPlacement{AssetID: "AST-B", AttachTo: &domain.ExtraAttach{AssetID: "AST-A", Side: "left"}},
			"AST-B gắn vào cả AST-A, bên trái (góc đầu, trạng thái của shot)"},
		{domain.ExtraPlacement{AssetID: "AST-B", AttachTo: &domain.ExtraAttach{AssetID: "AST-A", Part: "arm", Side: "on"}},
			"AST-B gắn vào “arm” của AST-A, đè lên (góc đầu, trạng thái của shot)"},
	}
	for _, c := range cases {
		if got := extraPlacementText(c.e, "góc đầu", "trạng thái của shot"); got != c.want {
			t.Errorf("got %q want %q", got, c.want)
		}
	}
}
