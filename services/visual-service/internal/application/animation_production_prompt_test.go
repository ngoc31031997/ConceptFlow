package application

import (
	"strings"
	"testing"

	"visual/internal/domain"
)

func TestTimelineAssetsTextListsAttachableBodyPartsOnlyForHumanAssets(t *testing.T) {
	assets := map[string]domain.DocumentAsset{
		"AST-H": {AssetID: "AST-H", Name: "Teacher", Type: domain.AssetTypeHuman, Kind: "character"},
		"AST-O": {AssetID: "AST-O", Name: "Door", Type: "object", Kind: "prop"},
	}
	blocks := strings.Split(timelineAssetsText([]string{"AST-H", "AST-O"}, assets, domain.AssetProduction{}), "\n\n")
	line := "chỗ gắn được (chỉ để gắn, không cử động riêng): " + strings.Join(domain.PersonBodyWords(), ", ")
	if len(blocks) != 2 || !strings.HasSuffix(blocks[0], "\n"+line) || strings.Contains(blocks[1], "chỗ gắn được") {
		t.Errorf("blocks:\n%q", blocks)
	}
}
