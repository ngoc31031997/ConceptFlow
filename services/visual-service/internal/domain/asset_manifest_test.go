package domain

import "testing"

func TestManifestChecksReportMissingRefsAndUnusedAssets(t *testing.T) {
	assets := []ManifestAsset{
		{AssetID: "AST-A-001", Type: "device", ParentAssetID: "AST-GONE-009", VisualRuleRefs: []string{"visual_language.shape_rules", "color_system.nope"},
			Render: ManifestRender{Status: AssetApproved}, UsedBy: []ManifestUse{{ShotID: "SH-001"}}},
		{AssetID: "AST-B-002", Type: "device", Render: ManifestRender{Status: AssetApproved}},
	}
	codes := map[string]AssetCodeCheck{"AST-A-001": {Status: CodeOK}, "AST-B-002": {Status: CodeOK}}
	got := map[string]string{}
	for _, f := range ManifestChecks(assets, nil, codes, map[string]bool{"visual_language.shape_rules": true}) {
		got[f.ID] = f.Level
	}
	for id, level := range map[string]string{
		"ref_missing:AST-A-001:parent":            FindingWarning,
		"ref_missing:AST-A-001:color_system.nope": FindingWarning,
		"asset_unused:AST-B-002":                  FindingWarning,
	} {
		if got[id] != level {
			t.Errorf("finding %s: want %s, got %q (all: %v)", id, level, got[id], got)
		}
	}
	if len(got) != 3 {
		t.Errorf("no other finding expected: %v", got)
	}
}

func TestManifestChecksBlockWhenRenderingGaveNoCodeCheck(t *testing.T) {
	assets := []ManifestAsset{{AssetID: "AST-A-001", Type: "device", Render: ManifestRender{Status: AssetApproved}, UsedBy: []ManifestUse{{ShotID: "SH-001"}}}}
	list := ManifestChecks(assets, nil, map[string]AssetCodeCheck{}, nil)
	if len(list) != 1 || list[0].ID != "code_incomplete:AST-A-001" || list[0].Level != FindingBlocking {
		t.Errorf("an approved asset with no code check result blocks: %+v", list)
	}
}

func TestChangedSourcesNamesEachRelockedSource(t *testing.T) {
	got := ManifestSourceVersions{1, 2, 3}.ChangedSources(ManifestSourceVersions{2, 2, 4})
	if len(got) != 2 || got[0] != "Ngôn ngữ hình ảnh v1 → v2" || got[1] != "Storyboard v3 → v4" {
		t.Errorf("changed sources: %v", got)
	}
	v, ok := ManifestSourcesFromHashes(ManifestSourceVersions{1, 2, 3}.Hashes())
	if !ok || v != (ManifestSourceVersions{1, 2, 3}) {
		t.Errorf("hashes round trip: %+v %v", v, ok)
	}
}
