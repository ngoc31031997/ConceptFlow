package application

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

// withParent sets the parent name of an asset of a phase-1 reply.
func withParent(asset, typeID, parent string) string {
	asset = strings.Replace(asset, `"type":"everyday_object"`, `"type":"`+typeID+`"`, 1)
	return strings.Replace(asset, `"parent":""`, `"parent":"`+parent+`"`, 1)
}

func TestAssetSpec_TheListReplyStoresTypeGroupKindAndTheParentAsAnId(t *testing.T) {
	for name, order := range map[string]bool{"parent listed first": true, "parent listed last": false} {
		t.Run(name, func(t *testing.T) {
			f := newSbFixture(t)
			astro := assetJSON("", "astro", "Astro", "character", "hero", "VP-001")
			hat := withParent(assetJSON("", "hole", "Hat", "prop", "support", "VP-001"), "component", "Astro")
			reply := assetsReply(astro, hat)
			if !order {
				reply = assetsReply(hat, astro)
			}
			f.queue(domain.PromptRoleStoryboardAssets, reply)
			f.must(f.desk.GenerateAssets(f.ctx, project, ""))
			byName := map[string]ProjectAsset{}
			for _, a := range f.rendering.assets {
				byName[a.Name] = a
			}
			h := byName["Hat"]
			if h.Type != "component" || h.Group != "prop" || h.Kind != domain.AssetKindProp || h.ParentAssetID != byName["Astro"].AssetID || h.ParentAssetID == "" {
				t.Errorf("the hat keeps its type, group, kind and the id of its parent: %+v", h)
			}
			if a := byName["Astro"]; a.Type != "mascot" || a.Group != "character" || a.Kind != domain.AssetKindCharacter || a.ParentAssetID != "" {
				t.Errorf("the astronaut: %+v", a)
			}
		})
	}
}

func TestAssetSpec_AListReplyWithABadTypeOrParentCreatesNothing(t *testing.T) {
	for name, reply := range map[string]string{
		"a type outside the catalog": assetsReply(assetJSON("", "astro", "Astro", "monster", "hero")),
		"a component with no parent": assetsReply(withParent(assetJSON("", "hole", "Hat", "prop", "support"), "component", "")),
		"a parent that is not listed": assetsReply(assetJSON("", "astro", "Astro", "character", "hero"),
			withParent(assetJSON("", "hole", "Hat", "prop", "support"), "component", "Ghost")),
	} {
		t.Run(name, func(t *testing.T) {
			f := newSbFixture(t)
			f.queue(domain.PromptRoleStoryboardAssets, reply)
			if _, err := f.desk.GenerateAssets(f.ctx, project, ""); !errors.Is(err, domain.ErrUnreadableReply) {
				t.Fatalf("want ErrUnreadableReply, got %v", err)
			}
			if len(f.rendering.assets) != 0 {
				t.Error("nothing may be created")
			}
		})
	}
}

func TestAssetSpec_ALaterListKeepsTheCreatorsTypeAndKind(t *testing.T) {
	f := newSbFixture(t)
	f.listedAssets()
	f.must(f.desk.EditAsset(f.ctx, project, "AST-ASTRO-001", jfields(t, map[string]any{"type": "device"})))
	f.queue(domain.PromptRoleStoryboardAssets, assetsReply(
		assetJSON("AST-ASTRO-001", "astro", "Astro", "character", "hero", "VP-001", "VP-002"),
		assetJSON("AST-SPACE-001", "", "Space", "backdrop", "background", "VP-002")))
	f.must(f.desk.GenerateAssets(f.ctx, project, ""))
	if a := f.rendering.assets[0]; a.Type != "device" || a.Kind != domain.AssetKindProp {
		t.Errorf("a type the Creator wrote stays, with the kind it fixes: %+v", a)
	}
}

func specDetailReply(refs, states, articulation string) string {
	return `{"detail":{"portrayal":"nhỏ bé","must_not_imply":[],"palette_tokens":["ink"],"visual_rule_refs":` + refs +
		`,"states":` + states + `,"articulation":` + articulation + `}}`
}

func TestAssetSpec_ADetailReplyStoresTheRuleRefsAndStates(t *testing.T) {
	f := newSbFixture(t)
	f.listedAssets()
	f.queue(domain.PromptRoleStoryboardAssetDetail, specDetailReply(`["color_system.palette","representation_rules.characters.astro"]`,
		`[{"state_id":"idle","description":"đứng yên"},{"state_id":"waving","description":"giơ tay"}]`, `[]`))
	st := f.must(f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""))
	got := st.Assets.Items[0]
	if len(got.VisualRuleRefs) != 2 || got.VisualRuleRefs[1] != "representation_rules.characters.astro" || len(got.States) != 2 || got.States[1].StateID != "waving" {
		t.Errorf("the rule refs and the states reach rendering: %+v", got)
	}
	prompt := f.llm.calls[0].System
	for _, want := range []string{"color_system.palette", "representation_rules.characters.astro", "mascot — Nhân vật hoá", "nên có trạng thái"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the detail prompt lacks %q", want)
		}
	}
}

func TestAssetSpec_ADetailReplyThatDoesNotFitTheTypeChangesNothing(t *testing.T) {
	idle := `[{"state_id":"idle","description":"nghỉ"}]`
	for name, reply := range map[string]string{
		"a rule ref the concept lacks": specDetailReply(`["visual_language.nope"]`, idle, `[]`),
		"no state for a typed asset":   specDetailReply(`[]`, `[]`, `[]`),
		"a state id that is not snake": specDetailReply(`[]`, `[{"state_id":"Đứng","description":"x"}]`, `[]`),
		"the old expressions key":      strings.Replace(specDetailReply(`[]`, idle, `[]`), `"states"`, `"expressions":["x"],"states"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			f := newSbFixture(t)
			f.listedAssets()
			f.queue(domain.PromptRoleStoryboardAssetDetail, reply)
			if _, err := f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""); !errors.Is(err, domain.ErrUnreadableReply) {
				t.Fatalf("want ErrUnreadableReply, got %v", err)
			}
			if f.rendering.assets[0].HasDetail() {
				t.Error("nothing may be stored")
			}
		})
	}
}

func TestAssetSpec_ADeviceNeedsItsMovingPartsAndEveryInteractionPart(t *testing.T) {
	f := newSbFixture(t)
	f.listedAssets()
	f.must(f.desk.EditAsset(f.ctx, project, "AST-ASTRO-001", jfields(t, map[string]any{"type": "device",
		"interactions": []domain.AssetInteraction{{Verb: "press", Part: "button"}}})))
	idle := `[{"state_id":"idle","description":"nghỉ"}]`
	f.queue(domain.PromptRoleStoryboardAssetDetail, specDetailReply(`[]`, idle, `[]`))
	if _, err := f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""); err == nil || !errors.Is(err, domain.ErrUnreadableReply) || !strings.Contains(err.Error(), "articulation") {
		t.Errorf("a device with no moving part is a read error naming articulation, got %v", err)
	}
	f.queue(domain.PromptRoleStoryboardAssetDetail, specDetailReply(`[]`, idle, `[{"part":"lid","pivot":"bản lề"}]`))
	if _, err := f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""); err == nil || !strings.Contains(err.Error(), "«button»") {
		t.Errorf("an interaction part with no moving part is a read error, got %v", err)
	}
	f.queue(domain.PromptRoleStoryboardAssetDetail, specDetailReply(`[]`, idle, `[{"part":"button","pivot":"đáy nút"}]`))
	st := f.must(f.desk.GenerateAssetDetail(f.ctx, project, "AST-ASTRO-001", ""))
	if got := st.Assets.Items[0].Articulation; len(got) != 1 || got[0].Part != "button" {
		t.Errorf("articulation: %+v", got)
	}
}

// statedAssets puts the approved astronaut and space at rendering and gives the
// astronaut two states.
func (f *sbFixture) statedAssets() (astro, space string) {
	f.t.Helper()
	astro, space = f.approvedAssets()
	f.rendering.assets[0].States = []domain.AssetState{{StateID: "idle", Description: "đứng yên"}, {StateID: "waving", Description: "giơ tay"}}
	f.rendering.assets[0].Units = []string{"VP-001"}
	return astro, space
}

func refsReply(refs string) string {
	return shotsReply(strings.Replace(shotJSON([]string{"b1.1"}, labelsA, "mở"), `"asset_refs":["AST-ASTRO-001","AST-SPACE-001"]`, `"asset_refs":`+refs, 1))
}

func TestAssetSpec_AShotWritesTheStateOfEachAssetAndTheFrameCarriesIt(t *testing.T) {
	f := newSbFixture(t)
	f.statedAssets()
	f.queue(domain.PromptRoleStoryboardUnit, refsReply(`[{"asset_id":"AST-ASTRO-001","state":"waving"},{"asset_id":"AST-SPACE-001","state":""}]`))
	st := f.must(f.desk.GenerateUnit(f.ctx, project, "VP-001", ""))
	sh := unitOf(st, "VP-001").Shots[0]
	if len(sh.AssetRefs) != 2 || sh.AssetRefs[0].State != "waving" {
		t.Fatalf("the shot keeps the state: %+v", sh.AssetRefs)
	}
	if len(f.rendering.frames) == 0 {
		t.Fatal("the frame was not drawn")
	}
	p := f.rendering.frames[len(f.rendering.frames)-1].Placements
	if len(p) != 1 || p[0].AssetID != "AST-ASTRO-001" || p[0].State != "waving" {
		t.Errorf("the placement of the astronaut carries its state: %+v", p)
	}
	prompt := f.llm.calls[0].System
	if !strings.Contains(prompt, "trạng thái có sẵn: idle — đứng yên (góc: front) | waving — giơ tay (góc: front)") {
		t.Errorf("the unit prompt lists the states of the asset:\n%s", prompt)
	}
}

func TestAssetSpec_AShotReplyWithAMissingOrUnknownStateIsRefusedAndNotSaved(t *testing.T) {
	for name, c := range map[string]struct{ refs, msg string }{
		"no state in the object":       {`[{"asset_id":"AST-ASTRO-001"},{"asset_id":"AST-SPACE-001","state":""}]`, "phải ghi state"},
		"a plain id for such an asset": {`["AST-ASTRO-001","AST-SPACE-001"]`, "phải ghi state"},
		"a state the asset lacks":      {`[{"asset_id":"AST-ASTRO-001","state":"flying"},{"asset_id":"AST-SPACE-001","state":""}]`, "không có trạng thái «flying»"},
		"a state for a plain asset":    {`[{"asset_id":"AST-ASTRO-001","state":"idle"},{"asset_id":"AST-SPACE-001","state":"open"}]`, "không có trạng thái nào"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSbFixture(t)
			f.statedAssets()
			f.queue(domain.PromptRoleStoryboardUnit, refsReply(c.refs))
			if _, err := f.desk.GenerateUnit(f.ctx, project, "VP-001", ""); !errors.Is(err, domain.ErrUnreadableReply) || !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("want a read error containing %q, got %v", c.msg, err)
			}
			if len(f.store.units) != 0 || len(f.rendering.frames) != 0 {
				t.Errorf("nothing may be saved or drawn: %d units, %d frames", len(f.store.units), len(f.rendering.frames))
			}
		})
	}
}

func TestAssetSpec_TheCreatorsEditsAreCheckedAgainstTheCatalogAndTheStates(t *testing.T) {
	f := newSbFixture(t)
	f.listedAssets()
	for name, in := range map[string]map[string]any{
		"a type outside the catalog":        {"name": "Bad", "type": "robot"},
		"a kind that is not the type's":     {"name": "Bad", "type": "device", "kind": "backdrop"},
		"a parent that is not an asset":     {"name": "Bad", "parent_asset_id": "AST-GHOST-001"},
		"a rule ref the concept lacks":      {"name": "Bad", "visual_rule_refs": []string{"visual_language.nope"}},
		"a state id that is not snake_case": {"name": "Bad", "states": []domain.AssetState{{StateID: "Mở", Description: "x"}}},
		"a state twice":                     {"name": "Bad", "states": []domain.AssetState{{StateID: "a", Description: "x"}, {StateID: "a", Description: "y"}}},
		"a group the machine derives":       {"name": "Bad", "group": "prop"},
	} {
		before := len(f.rendering.assets)
		if _, err := f.desk.AddAsset(f.ctx, project, jfields(t, in)); !errors.Is(err, domain.ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
		if len(f.rendering.assets) != before {
			t.Errorf("%s: rendering must not be asked", name)
		}
	}
	st := f.must(f.desk.AddAsset(f.ctx, project, jfields(t, map[string]any{"name": "Gear", "concept_id": "hole", "type": "device",
		"parent_asset_id": "AST-ASTRO-001", "visual_rule_refs": []string{"color_system.palette"},
		"states": []domain.AssetState{{StateID: "off", Description: "tắt"}}})))
	gear := st.Assets.Items[len(st.Assets.Items)-1]
	if gear.Type != "device" || gear.Group != "prop" || gear.Kind != domain.AssetKindProp || gear.ParentAssetID != "AST-ASTRO-001" || len(gear.States) != 1 {
		t.Errorf("a typed asset takes its group and kind from the type: %+v", gear)
	}
	if _, err := f.desk.EditAsset(f.ctx, project, "AST-ASTRO-001", jfields(t, map[string]any{"parent_asset_id": gear.AssetID})); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("two assets that are each other's parent: want ErrInvalidEdit, got %v", err)
	}
	if _, err := f.desk.EditAsset(f.ctx, project, gear.AssetID, jfields(t, map[string]any{"parent_asset_id": gear.AssetID})); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("an asset as its own parent: want ErrInvalidEdit, got %v", err)
	}
}

func TestAssetSpec_AShotEditedByTheCreatorMayNotNameAStateTheAssetLacks(t *testing.T) {
	f := newSbFixture(t)
	f.statedAssets()
	f.queue(domain.PromptRoleStoryboardUnit, refsReply(`[{"asset_id":"AST-ASTRO-001","state":"idle"},{"asset_id":"AST-SPACE-001","state":""}]`))
	st := f.must(f.desk.GenerateUnit(f.ctx, project, "VP-001", ""))
	shotID := unitOf(st, "VP-001").Shots[0].ShotID
	bad := map[string]any{"asset_refs": []domain.AssetRef{{AssetID: "AST-ASTRO-001", State: "flying"}, {AssetID: "AST-SPACE-001"}}}
	if _, err := f.desk.EditShot(f.ctx, project, "VP-001", shotID, jfields(t, bad)); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Fatalf("want ErrInvalidEdit, got %v", err)
	}
	good := map[string]any{"asset_refs": []domain.AssetRef{{AssetID: "AST-ASTRO-001", State: "waving"}, {AssetID: "AST-SPACE-001"}}}
	st = f.must(f.desk.EditShot(f.ctx, project, "VP-001", shotID, jfields(t, good)))
	if got := unitOf(st, "VP-001").Shots[0].AssetRefs[0].State; got != "waving" {
		t.Errorf("the Creator's state is kept: %q", got)
	}
}

func TestAssetSpec_TheMachineChecksFlagAStateAnAssetLostAndATypeTheCatalogLost(t *testing.T) {
	f := newSbFixture(t)
	f.statedAssets()
	f.queue(domain.PromptRoleStoryboardUnit, refsReply(`[{"asset_id":"AST-ASTRO-001","state":"waving"},{"asset_id":"AST-SPACE-001","state":""}]`))
	f.must(f.desk.GenerateUnit(f.ctx, project, "VP-001", ""))
	f.rendering.assets[0].States = []domain.AssetState{{StateID: "idle", Description: "đứng yên"}}
	f.rendering.assets[0].Type, f.rendering.assets[0].Kind = "robot", domain.AssetKindProp
	st := f.must(f.desk.State(f.ctx, project))
	checks := map[string]CheckView{}
	for _, c := range st.Checks {
		checks[c.ID] = c
	}
	if c := checks[domain.CheckShotState]; c.OK || !strings.Contains(c.Detail, "«waving»") {
		t.Errorf("a shot naming a state the asset no longer has fails m-shot-state: %+v", c)
	}
	if c := checks[domain.CheckAssetSpec]; c.OK || !strings.Contains(c.Detail, "type «robot»") {
		t.Errorf("a type outside the catalog fails m-asset-spec: %+v", c)
	}
}

func TestAssetSpec_AStoryboardLockedBeforeStatesStillReadsAndShows(t *testing.T) {
	f := newSbFixture(t)
	f.approvedAssets()
	oldShots := `{"shots":[{"shot_id":"SH-001","script_refs":["b1.1"],"shot_purpose":"mở","composition":{"subject":"AST-ASTRO-001","subject_position":"lower_left","main_object":"","main_object_position":"","camera_view":"wide"},` +
		`"action_summary":"cảnh","on_screen_text":[],"asset_refs":["AST-ASTRO-001","AST-SPACE-001"],"notes":[],"status":"pending"}],"next_seq":2}`
	f.store.units[domain.UnitKindStoryboardUnit+"/VP-001"] = domain.ReviewUnit{ProjectID: project, Kind: domain.UnitKindStoryboardUnit, Key: "VP-001",
		Status: domain.UnitPending, Content: json.RawMessage(oldShots), CreatorFields: []string{}, InputHashes: map[string]string{}}
	oldDoc := `{"schema_version":"1.0","project_id":"p","document_id":"storyboard-v1","status":"locked","version":1,"assets":[{"asset_id":"AST-ASTRO-001","name":"Astro","kind":"prop","tier":"hero","closest_view":"close","views":["front"],"portrayal":"x"}],` +
		`"shots":[{"shot_id":"SH-001","unit_id":"VP-001","beat_id":"b1","script_refs":["b1.1"],"frame_path":"storyboard/v1/SH-001.png","shot_purpose":"mở","composition":{"subject":"AST-ASTRO-001","subject_position":"lower_left","main_object":"","main_object_position":"","camera_view":"wide"},"action_summary":"cảnh","on_screen_text":[],"asset_refs":["AST-ASTRO-001"],"notes":[]}],"notes":[],"review":{"reviewer":"creator","comments":[]}}`
	f.rendering.locked = []StoryboardVersionRecord{{ProjectID: project, Version: 1, SequenceVersion: 1, Document: json.RawMessage(oldDoc)}}
	st := f.must(f.desk.State(f.ctx, project))
	if st.LockedVersion != 1 {
		t.Errorf("the old locked version is read: %d", st.LockedVersion)
	}
	sh := unitOf(st, "VP-001").Shots[0]
	if len(sh.AssetRefs) != 2 || sh.AssetRefs[0].AssetID != "AST-ASTRO-001" || sh.AssetRefs[0].State != "" {
		t.Errorf("an old shot shows its assets with no state: %+v", sh.AssetRefs)
	}
	for _, p := range sh.Problems {
		if p.Check == domain.CheckShotState {
			t.Errorf("an old shot has no state problem: %+v", p)
		}
	}
	doc, err := f.desk.LatestDocument(f.ctx, project)
	if err != nil || !strings.Contains(string(doc), `"asset_refs":["AST-ASTRO-001"]`) {
		t.Errorf("the locked document is served as it was written: %s %v", doc, err)
	}
}

func TestAssetSpec_ThePromptVariablesShowTheCatalogTheRequirementsAndTheRules(t *testing.T) {
	cat := testCatalog()
	types := assetTypesText(cat)
	for _, want := range []string{"Nhóm Nhân vật (character)", "human — Người — kind: character — đòi khai bộ phận cử động", "backdrop — Phông nền — kind: backdrop", "lớp và điểm neo: xương"} {
		if !strings.Contains(types, want) {
			t.Errorf("the type list lacks %q:\n%s", want, types)
		}
	}
	device := domain.StoryboardAsset{Type: "device"}
	if got := typeRequirementsText(device, cat); !strings.Contains(got, "device — Máy (nhóm Đạo cụ, kind prop)") || !strings.Contains(got, "đòi khai bộ phận cử động") {
		t.Errorf("the requirements of a device: %s", got)
	}
	if got := typeRequirementsText(domain.StoryboardAsset{}, cat); !strings.Contains(got, "chưa có type") {
		t.Errorf("an asset with no type has no default requirements: %s", got)
	}
	long := strings.Repeat("a", 500)
	if got := visualRulesText([]domain.VisualRule{{Ref: "visual_language.shape_rules", Summary: long}}); !strings.HasPrefix(got, "visual_language.shape_rules — a") || len([]rune(got)) > 300 {
		t.Errorf("a long rule is cut: %d runes", len([]rune(got)))
	}
	line := assetsLinesText([]domain.StoryboardAsset{{AssetID: "AST-A-001", Name: "A", Type: "device", Kind: "prop", Tier: "hero", Portrayal: "p",
		States: []domain.AssetState{{StateID: "on", Description: "bật"}}}, {AssetID: "AST-B-001", Name: "B", Kind: "prop", Tier: "hero", Portrayal: "p", Expressions: []string{"vui"}}})
	if !strings.Contains(line, "AST-A-001 · A · device ·") || !strings.Contains(line, "trạng thái có sẵn: on — bật") || !strings.Contains(line, "AST-B-001 · B · prop ·") || !strings.Contains(line, "trạng thái có sẵn: biểu cảm: vui") {
		t.Errorf("the asset lines show the type, the states and old expressions:\n%s", line)
	}
}
