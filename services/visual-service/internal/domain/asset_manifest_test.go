package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestManifestChecksReportMissingRefsAndUnusedAssets(t *testing.T) {
	assets := []ManifestAsset{
		{AssetID: "AST-A-001", Type: "device", ParentAssetID: "AST-GONE-009", VisualRuleRefs: []string{"visual_language.shape_rules", "color_system.nope"},
			Anchor: "center", Facing: "none", Render: ManifestRender{Status: AssetApproved}, UsedBy: []ManifestUse{{ShotID: "SH-001"}}},
		{AssetID: "AST-B-002", Type: "device", Anchor: "center", Facing: "none", Render: ManifestRender{Status: AssetApproved}},
	}
	codes := map[string]AssetCodeCheck{"AST-A-001": {Status: CodeOK}, "AST-B-002": {Status: CodeOK}}
	got := map[string]string{}
	for _, f := range ManifestChecks(assets, StoryboardDocument{}, codes, map[string]bool{"visual_language.shape_rules": true}) {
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
	assets := []ManifestAsset{{AssetID: "AST-A-001", Type: "device", Anchor: "center", Facing: "none", Render: ManifestRender{Status: AssetApproved}, UsedBy: []ManifestUse{{ShotID: "SH-001"}}}}
	list := ManifestChecks(assets, StoryboardDocument{}, map[string]AssetCodeCheck{}, nil)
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

// placedAsset is an approved, used asset with every field drawing and layout
// read, so a test only sees the finding it sets up.
func placedAsset(id string) ManifestAsset {
	return ManifestAsset{AssetID: id, Type: "device", Kind: "figure", Views: []string{"front"}, Anchor: "bottom_center", Facing: "right",
		Content: []AssetContent{}, Render: ManifestRender{Status: AssetApproved}, UsedBy: []ManifestUse{{ShotID: "SH-001"}}}
}

func findingsByID(list []ManifestFinding) map[string]ManifestFinding {
	out := map[string]ManifestFinding{}
	for _, f := range list {
		out[f.ID] = f
	}
	return out
}

func okCodes(ids ...string) map[string]AssetCodeCheck {
	out := map[string]AssetCodeCheck{}
	for _, id := range ids {
		out[id] = AssetCodeCheck{AssetID: id, Status: CodeOK}
	}
	return out
}

func TestManifestChecksWarnMissingSpecFields(t *testing.T) {
	plain := placedAsset("AST-A-001")
	plain.Anchor, plain.Facing = "", ""
	card := placedAsset("AST-CARD-002")
	card.Group = "infographic"
	backdrop := placedAsset("AST-BG-003")
	backdrop.Kind, backdrop.Anchor, backdrop.Facing = AssetKindBackdrop, "center", "none"
	sb := StoryboardDocument{Assets: []DocumentAsset{{AssetID: "AST-A-001", Portrayal: "một cái máy"}}}
	got := findingsByID(ManifestChecks([]ManifestAsset{plain, card, backdrop}, sb, okCodes("AST-A-001", "AST-CARD-002", "AST-BG-003"), nil))
	for id, field := range map[string]string{
		"spec_missing:AST-A-001":    "appearance, anchor, facing",
		"spec_missing:AST-CARD-002": "content",
		"spec_missing:AST-BG-003":   "backdrop_layout",
	} {
		f, ok := got[id]
		if !ok || f.Level != FindingWarning || !strings.Contains(f.Text, "thiếu "+field+";") {
			t.Errorf("finding %s must warn about %s: %+v", id, field, f)
		}
	}
	if len(got) != 3 {
		t.Errorf("only the three spec warnings are expected: %v", got)
	}
}

func TestManifestChecksAppearanceOnlyOnceTheAssetHasItsDetail(t *testing.T) {
	a := placedAsset("AST-A-001")
	list := ManifestChecks([]ManifestAsset{a}, StoryboardDocument{Assets: []DocumentAsset{{AssetID: "AST-A-001"}}}, okCodes("AST-A-001"), nil)
	if len(list) != 0 {
		t.Errorf("an asset with no portrayal yet is not asked for its appearance: %+v", list)
	}
}

func TestManifestChecksWarnScaleThatCannotBeCompared(t *testing.T) {
	hand := placedAsset("AST-HAND-001")
	hand.Scale = AssetScale{Ref: "AST-HERO-009", Ratio: 0.2}
	lever := placedAsset("AST-LEVER-002")
	lever.Scale = AssetScale{Ref: "AST-HERO-009", Ratio: 0.1}
	cup := placedAsset("AST-CUP-003")
	hero := placedAsset("AST-HERO-009")
	sb := StoryboardDocument{Assets: []DocumentAsset{
		{AssetID: "AST-HAND-001", Interactions: []AssetInteraction{{Verb: "push", Target: "AST-LEVER-002", Part: "palm"}, {Verb: "grab", Target: "AST-CUP-003", Part: "palm"}}},
	}}
	got := findingsByID(ManifestChecks([]ManifestAsset{hand, lever, cup, hero}, sb, okCodes("AST-HAND-001", "AST-LEVER-002", "AST-CUP-003", "AST-HERO-009"), nil))
	if _, ok := got["scale_not_comparable:AST-HAND-001:AST-LEVER-002"]; ok {
		t.Errorf("two assets sized against the same ref compare: %v", got)
	}
	if f, ok := got["scale_not_comparable:AST-HAND-001:AST-CUP-003"]; !ok || f.Level != FindingWarning {
		t.Errorf("an asset acting on one it cannot be compared with warns: %v", got)
	}
}

func TestManifestChecksWarnSubjectOutsideFreeZones(t *testing.T) {
	bg := placedAsset("AST-BG-001")
	bg.Kind, bg.Anchor, bg.Facing = AssetKindBackdrop, "center", "none"
	bg.Parts = []ManifestPart{{Name: "far", Pivot: "center"}}
	bg.BackdropLayout = &BackdropLayout{Layers: []BackdropLayer{{Layer: "far", Description: "núi"}}, Horizon: "low", FreeZones: []string{"center", "lower_center"}}
	man := placedAsset("AST-MAN-002")
	shot := func(id, subjectPos, objectPos string) DocumentShot {
		return DocumentShot{ShotID: id, AssetRefs: RefsOf("AST-BG-001", "AST-MAN-002"),
			Composition: ShotComposition{Subject: "AST-MAN-002", SubjectPosition: subjectPos, MainObject: "Cây", MainObjectPosition: objectPos}}
	}
	sb := StoryboardDocument{Shots: []DocumentShot{
		shot("SH-001", "center", "lower_center"),
		shot("SH-002", "upper_left", "center"),
		shot("SH-003", PositionSplitLeft, PositionSplitRight),
	}}
	got := findingsByID(ManifestChecks([]ManifestAsset{bg, man}, sb, okCodes("AST-BG-001", "AST-MAN-002"), nil))
	if f, ok := got["outside_free_zone:AST-BG-001:SH-002"]; !ok || f.Level != FindingWarning || !strings.Contains(f.Text, "AST-MAN-002 ở upper_left") {
		t.Errorf("a subject outside the free zones warns: %v", got)
	}
	for _, id := range []string{"outside_free_zone:AST-BG-001:SH-001", "outside_free_zone:AST-BG-001:SH-003"} {
		if _, ok := got[id]; ok {
			t.Errorf("%s: a frame inside the free zones, or a split frame, does not warn", id)
		}
	}
}

func TestManifestChecksWarnSlotsAndLayersWithoutParts(t *testing.T) {
	card := placedAsset("AST-CARD-001")
	card.Group = "infographic"
	card.Content = []AssetContent{{Slot: "title", Text: "Nhiệt độ"}, {Slot: "value", Text: "37°C"}}
	card.Parts = []ManifestPart{{Name: "title", Pivot: "center"}}
	bg := placedAsset("AST-BG-002")
	bg.Kind, bg.Anchor, bg.Facing = AssetKindBackdrop, "center", "none"
	bg.Parts = []ManifestPart{{Name: "far", Pivot: "center"}, {Name: "near", Pivot: "center"}}
	bg.BackdropLayout = &BackdropLayout{Layers: []BackdropLayer{{Layer: "far", Description: "núi"}, {Layer: "near", Description: "cỏ"}}, Horizon: "low"}
	codes := okCodes("AST-CARD-001")
	codes["AST-BG-002"] = AssetCodeCheck{AssetID: "AST-BG-002", Status: CodeOK, LayersMissing: []string{"near"}}
	got := findingsByID(ManifestChecks([]ManifestAsset{card, bg}, StoryboardDocument{}, codes, nil))
	if f := got["parts_mismatch:AST-CARD-001"]; f.Level != FindingWarning || !strings.Contains(f.Text, `ô chữ "value"`) || strings.Contains(f.Text, `"title"`) {
		t.Errorf("a slot without a part of its name warns: %+v", f)
	}
	if f := got["parts_mismatch:AST-BG-002"]; f.Level != FindingWarning || !strings.Contains(f.Text, `code chưa có lớp "near"`) {
		t.Errorf("a layer the code lacks warns: %+v", f)
	}
}

func TestManifestChecksWarnViewStateCellsMissing(t *testing.T) {
	lamp := placedAsset("AST-LAMP-001")
	lamp.Views = []string{"front", "side"}
	lamp.States = []ManifestState{{StateID: "off", Description: "tắt", Views: []string{"front", "side"}, UsedByShots: []string{"SH-001"}},
		{StateID: "on", Description: "sáng", Views: []string{"front"}, UsedByShots: []string{"SH-001", "SH-002"}}}
	sb := StoryboardDocument{Shots: []DocumentShot{
		{ShotID: "SH-001", AssetRefs: []AssetRef{{AssetID: "AST-LAMP-001", State: "on"}}, Composition: ShotComposition{Subject: "AST-LAMP-001", SubjectAngle: "side"}},
		{ShotID: "SH-002", AssetRefs: []AssetRef{{AssetID: "AST-LAMP-001", State: "on"}}, Composition: ShotComposition{Subject: "Người"}},
		{ShotID: "SH-003", AssetRefs: []AssetRef{{AssetID: "AST-LAMP-001", State: "off"}}, Composition: ShotComposition{Subject: "AST-LAMP-001", SubjectAngle: "side"}},
	}}
	codes := map[string]AssetCodeCheck{"AST-LAMP-001": {AssetID: "AST-LAMP-001", Status: CodeOK, PairsMissing: []ViewStatePair{{View: "side", State: "off"}}}}
	got := findingsByID(ManifestChecks([]ManifestAsset{lamp}, sb, codes, nil))
	if f, ok := got["view_state_missing:AST-LAMP-001:SH-001"]; !ok || f.Level != FindingWarning || !strings.Contains(f.Text, "ở góc side") {
		t.Errorf("a shot showing a state at a view it is not drawn from warns: %v", got)
	}
	for _, id := range []string{"view_state_missing:AST-LAMP-001:SH-002", "view_state_missing:AST-LAMP-001:SH-003"} {
		if _, ok := got[id]; ok {
			t.Errorf("%s: the first view, and the first state at any view, are always drawn", id)
		}
	}
	if f, ok := got["view_state_missing:AST-LAMP-001:code:side:off"]; !ok || f.Level != FindingWarning {
		t.Errorf("a declared cell the code lacks warns: %v", got)
	}
}

func TestBuildManifestAssetsCarriesPlacementAndExplicitStateViews(t *testing.T) {
	layout := &BackdropLayout{Layers: []BackdropLayer{{Layer: "far", Description: "núi"}}, Horizon: "low", FreeZones: []string{"center"}}
	sb := StoryboardDocument{Assets: []DocumentAsset{
		{AssetID: "AST-LAMP-001", Views: []string{"front", "side"}, Appearance: "đèn bàn", Scale: AssetScale{Ref: "AST-BG-002", Ratio: 0.3},
			Anchor: "bottom_center", Facing: "left", Content: nil,
			States: []AssetState{{StateID: "off", Description: "tắt"}, {StateID: "on", Description: "sáng", Views: []string{"side"}}}},
		{AssetID: "AST-OLD-003", Views: []string{"front", "side"}, States: []AssetState{{StateID: "a", Description: "a"}, {StateID: "b", Description: "b"}}},
		{AssetID: "AST-BG-002", Kind: AssetKindBackdrop, Views: []string{"front"}, BackdropLayout: layout},
	}}
	got := BuildManifestAssets(sb, nil)
	lamp := got[0]
	if lamp.Appearance != "đèn bàn" || lamp.Scale.Ref != "AST-BG-002" || lamp.Scale.Ratio != 0.3 || lamp.Anchor != "bottom_center" || lamp.Facing != "left" ||
		lamp.Content == nil || len(lamp.Views) != 2 {
		t.Errorf("placement fields must be carried: %+v", lamp)
	}
	if strings.Join(lamp.States[0].Views, ",") != "front,side" || strings.Join(lamp.States[1].Views, ",") != "side" {
		t.Errorf("state views must be explicit: %+v", lamp.States)
	}
	if strings.Join(got[1].States[1].Views, ",") != "front,side" {
		t.Errorf("states with no views (a storyboard locked before views) are drawn from every view: %+v", got[1].States)
	}
	if got[2].BackdropLayout == nil || got[2].BackdropLayout.FreeZones[0] != "center" {
		t.Errorf("the backdrop layout must be carried: %+v", got[2])
	}
	raw, err := json.Marshal(AssetManifest{SchemaVersion: ManifestSchemaVersion, Assets: got})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"schema_version":"1.1"`, `"views":["front","side"]`, `"appearance":"đèn bàn"`, `"scale":{"ref":"AST-BG-002","ratio":0.3}`,
		`"anchor":"bottom_center"`, `"facing":"left"`, `"content":[]`, `"backdrop_layout":null`, `"free_zones":["center"]`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("the exported manifest must hold %s: %s", key, raw)
		}
	}
}

func TestOldManifestReadsNewFieldsEmpty(t *testing.T) {
	var m AssetManifest
	raw := `{"schema_version":"1.0","assets":[{"asset_id":"AST-A-001","states":[{"state_id":"idle","description":"nghỉ","used_by_shots":[]}]}]}`
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	a := m.Assets[0]
	if a.Views == nil || a.Content == nil || a.States[0].Views == nil || a.BackdropLayout != nil || a.Scale != (AssetScale{}) || a.Anchor != "" {
		t.Errorf("a 1.0 manifest reads the new fields empty: %+v", a)
	}
	if len(a.Pairs()) != 0 {
		t.Errorf("an asset with no views declares no cell: %+v", a.Pairs())
	}
}

func TestManifestAssetPairsFollowStateViews(t *testing.T) {
	a := ManifestAsset{Views: []string{"front", "side"}, States: []ManifestState{{StateID: "off", Views: []string{"front", "side"}}, {StateID: "on", Views: []string{"side"}}}}
	got := a.Pairs()
	want := []ViewStatePair{{"front", "off"}, {"side", "off"}, {"side", "on"}}
	if len(got) != len(want) {
		t.Fatalf("pairs: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("pair %d: want %+v, got %+v", i, want[i], got[i])
		}
	}
}
