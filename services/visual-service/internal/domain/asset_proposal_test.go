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
	last := ps[len(ps)-5]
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
