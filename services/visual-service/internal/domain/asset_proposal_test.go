package domain

import (
	"errors"
	"strings"
	"testing"
)

func proposalTestContext() ProposalReplyContext {
	return ProposalReplyContext{
		Catalog:    AssetCatalog{Types: []AssetType{{TypeID: "device", GroupID: "prop", Kind: AssetKindProp}, {TypeID: AssetTypeComponent, GroupID: "prop", Kind: AssetKindProp}}},
		ConceptIDs: map[string]bool{"machine": true},
		Assets:     []ManifestAsset{{AssetID: "AST-MACHINE-001", Name: "Machine", States: []ManifestState{{StateID: "idle"}, {StateID: "cracked"}}}},
		ShotAssets: map[string]map[string]bool{"SH-001": {"AST-MACHINE-001": true}, "SH-002": {}},
		Previous:   []AssetProposal{{ProposalID: "PRP-001", Kind: ProposalKindState, Status: ProposalApproved, AssetID: "AST-MACHINE-001", StateID: "open"}},
	}
}

const goodAssetProposal = `{"kind":"asset","name":"Crack","concept_id":"","type":"component","parent":"AST-MACHINE-001","tier":"support","closest_view":"close","views":["front"],"related_asset_id":"AST-MACHINE-001","held_in":["cracked"],"states":[{"state_id":"shown","description":"vết nứt"}],"shots":[{"shot_id":"SH-002","state":"shown"}],"reason":"r"}`

func TestParseProposalsReply_AnEmptyListAndAWellFormedReplyAreRead(t *testing.T) {
	got, err := ParseProposalsReply([]byte(`{"proposals":[]}`), proposalTestContext())
	if err != nil || len(got) != 0 {
		t.Fatalf("an empty list is valid: %v %v", got, err)
	}
	got, err = ParseProposalsReply([]byte(`{"proposals":[`+goodAssetProposal+`]}`), proposalTestContext())
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Status != ProposalPending || got[0].Parent != "AST-MACHINE-001" || got[0].Shots[0].State != "shown" {
		t.Errorf("proposal %+v", got[0])
	}
}

func TestParseProposalsReply_EveryBrokenRuleRejectsTheWholeReply(t *testing.T) {
	asset := func(old, repl string) string { return strings.Replace(goodAssetProposal, old, repl, 1) }
	for name, item := range map[string]string{
		"unknown kind":            `{"kind":"rename"}`,
		"missing key":             asset(`"reason":"r"`, `"x":"r"`),
		"name not pascal":         asset(`"name":"Crack"`, `"name":"crack_line"`),
		"name taken":              asset(`"name":"Crack"`, `"name":"machine"`),
		"unknown concept":         asset(`"concept_id":""`, `"concept_id":"ghost"`),
		"component no parent":     asset(`"parent":"AST-MACHINE-001"`, `"parent":""`),
		"unknown parent":          asset(`"parent":"AST-MACHINE-001"`, `"parent":"AST-GHOST-001"`),
		"bad tier":                asset(`"tier":"support"`, `"tier":"star"`),
		"bad view":                asset(`"views":["front"]`, `"views":["front","front"]`),
		"held_in without related": asset(`"related_asset_id":"AST-MACHINE-001"`, `"related_asset_id":""`),
		"no states":               asset(`"states":[{"state_id":"shown","description":"vết nứt"}]`, `"states":[]`),
		"shot state unknown":      asset(`"state":"shown"`, `"state":"gone"`),
		"no shots":                asset(`"shots":[{"shot_id":"SH-002","state":"shown"}]`, `"shots":[]`),
		"state exists":            `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"idle","description":"d","shots":["SH-001"],"reason":"r"}`,
		"state approved before":   `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"open","description":"d","shots":["SH-001"],"reason":"r"}`,
		"shot lacks asset":        `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"hot","description":"d","shots":["SH-002"],"reason":"r"}`,
		"state not snake":         `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"Hot","description":"d","shots":["SH-001"],"reason":"r"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseProposalsReply([]byte(`{"proposals":[`+item+`]}`), proposalTestContext()); !errors.Is(err, ErrUnreadableReply) {
				t.Errorf("want ErrUnreadableReply, got %v", err)
			}
		})
	}
	two := `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"hot","description":"d","shots":["SH-001"],"reason":"r"}`
	if _, err := ParseProposalsReply([]byte(`{"proposals":[`+two+`,`+two+`]}`), proposalTestContext()); !errors.Is(err, ErrUnreadableReply) {
		t.Errorf("two proposals of the same asset and state: want ErrUnreadableReply, got %v", err)
	}
}

func TestAssetManifestProposalsPromptShipsBeforeStep13WithItsVariables(t *testing.T) {
	ps := SystemPrompts()
	last := ps[len(ps)-6]
	if PromptRoleAssetManifestProposals != "asset_manifest_proposals" || last.Role != PromptRoleAssetManifestProposals || last.Name != SystemPromptName {
		t.Fatalf("last prompt %s", last.Role)
	}
	for _, v := range []string{"brief", "representation", "plan", "asset_types", "manifest", "shots", "checks", "previous_proposals", "note"} {
		if !strings.Contains(last.TemplateText, "{{"+v+"}}") {
			t.Errorf("the prompt lacks {{%s}}", v)
		}
	}
	if !strings.Contains(last.TemplateText, "```json") || strings.Contains(last.TemplateText, "` + \"") {
		t.Error("the json block is written as the other seeds write it")
	}
}

const placedAssetProposal = `{"kind":"asset","name":"Lever","concept_id":"","type":"device","parent":"","tier":"support","closest_view":"medium","views":["front","side"],"scale":{"ref":"AST-MACHINE-001","ratio":0.3},"anchor":"left_center","facing":"right","related_asset_id":"","held_in":[],"states":[{"state_id":"up","description":"cần gạt dựng lên","views":["front"]},{"state_id":"down","description":"cần gạt hạ xuống","views":["side"]}],"shots":[{"shot_id":"SH-001","state":"down"}],"reason":"r"}`

func placedProposalContext() ProposalReplyContext {
	ctx := proposalTestContext()
	ctx.Assets[0].Views = []string{"front", "side"}
	return ctx
}

func TestParseProposalsReply_PlacementAndStateViewsAreReadAndOptional(t *testing.T) {
	got, err := ParseProposalsReply([]byte(`{"proposals":[`+placedAssetProposal+`,{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"hot","description":"d","views":["front"],"shots":["SH-001"],"reason":"r"}]}`), placedProposalContext())
	if err != nil {
		t.Fatal(err)
	}
	a, s := got[0], got[1]
	if a.Scale != (AssetScale{Ref: "AST-MACHINE-001", Ratio: 0.3}) || a.Anchor != "left_center" || a.Facing != "right" || strings.Join(a.States[1].Views, ",") != "side" {
		t.Errorf("placement and state views of the asset proposal: %+v", a)
	}
	if strings.Join(s.Views, ",") != "front" {
		t.Errorf("views of the state proposal: %+v", s)
	}
	got, err = ParseProposalsReply([]byte(`{"proposals":[`+goodAssetProposal+`,{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"hot","description":"d","shots":["SH-001"],"reason":"r"}]}`), proposalTestContext())
	if err != nil {
		t.Fatalf("a reply without placement or state views still reads: %v", err)
	}
	if got[0].Scale != (AssetScale{}) || got[0].Anchor != "" || got[0].Facing != "" || len(got[1].Views) != 0 {
		t.Errorf("missing keys read empty: %+v", got)
	}
}

func TestParseProposalsReply_BadPlacementOrStateViewsRejectTheReply(t *testing.T) {
	asset := func(old, repl string) string { return strings.Replace(placedAssetProposal, old, repl, 1) }
	for name, item := range map[string]string{
		"anchor outside list":      asset(`"anchor":"left_center"`, `"anchor":"middle"`),
		"facing outside list":      asset(`"facing":"right"`, `"facing":"up"`),
		"ref not in manifest":      asset(`"ref":"AST-MACHINE-001"`, `"ref":"AST-GHOST-009"`),
		"ratio zero with ref":      asset(`"ratio":0.3`, `"ratio":0`),
		"ratio without ref":        asset(`{"ref":"AST-MACHINE-001","ratio":0.3}`, `{"ref":"","ratio":2}`),
		"scale unknown key":        asset(`"ratio":0.3}`, `"ratio":0.3,"unit":"cm"}`),
		"state view not of asset":  asset(`"views":["side"]}`, `"views":["back"]}`),
		"state view repeated":      asset(`"views":["side"]}`, `"views":["side","side"]}`),
		"new state view not asset": `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"hot","description":"d","views":["top"],"shots":["SH-001"],"reason":"r"}`,
		"new state view not angle": `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"hot","description":"d","views":["left"],"shots":["SH-001"],"reason":"r"}`,
		"state proposal extra key": `{"kind":"state","asset_id":"AST-MACHINE-001","state_id":"hot","description":"d","anchor":"center","shots":["SH-001"],"reason":"r"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseProposalsReply([]byte(`{"proposals":[`+item+`]}`), placedProposalContext()); !errors.Is(err, ErrUnreadableReply) {
				t.Errorf("want ErrUnreadableReply, got %v", err)
			}
		})
	}
}

func TestAssetManifestProposalsPromptAsksPlacementAndStateViews(t *testing.T) {
	for _, want := range []string{
		"các unit, cỡ tương đối, điểm neo, hướng mặt, mô tả,",
		"- scale: cỡ tương đối của tài sản mới so với một tài sản đã có, {ref, ratio}.",
		"- anchor: điểm đặt của cả hình, CHỈ một trong: bottom_center",
		"- facing: hướng mặt của tài sản ở góc đầu tiên trong views,",
		"- Mỗi trạng thái trong states, và trạng thái của đề xuất kind state, có views: các góc mà trạng thái đó cần trong các shot dùng nó, ít nhất một, không lặp, CHỈ lấy trong views của tài sản.",
		"portrayal, appearance, must_not_imply, palette_tokens, visual_rule_refs, content, backdrop_layout, units:",
		"closest_view, ref, anchor, facing, góc nhìn,",
		`"views":["front"],"scale":{"ref":"AST-...","ratio":0.5},"anchor":"bottom_center","facing":"right","related_asset_id"`,
		`"states":[{"state_id":"...","description":"...","views":["front"]}]`,
		`"description":"...","views":["front"],"shots":["SH-002"]`,
	} {
		if !strings.Contains(assetManifestProposalsVI, want) {
			t.Errorf("the proposals prompt lacks %q", want)
		}
	}
}
