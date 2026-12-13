package domain

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// sbStatedAssets is sbAssets with states on the astronaut: idle and waving.
func sbStatedAssets() []StoryboardAsset {
	assets := sbAssets()
	assets[0].States = []AssetState{{StateID: "idle", Description: "đứng yên"}, {StateID: "waving", Description: "giơ tay"}}
	return assets
}

func sbStatedApproved(ids ...string) map[string]StoryboardAsset {
	out := map[string]StoryboardAsset{}
	for _, a := range sbStatedAssets() {
		if contains(ids, a.AssetID) {
			out[a.AssetID] = a
		}
	}
	return out
}

func TestAssetRefReadsBothFormsAndWritesTheObject(t *testing.T) {
	var refs []AssetRef
	if err := json.Unmarshal([]byte(`["AST-A-001",{"asset_id":"AST-B-001","state":"open"},{"asset_id":"AST-C-001"}]`), &refs); err != nil {
		t.Fatalf("both forms are read: %v", err)
	}
	want := []AssetRef{{AssetID: "AST-A-001"}, {AssetID: "AST-B-001", State: "open"}, {AssetID: "AST-C-001"}}
	if !reflect.DeepEqual(refs, want) {
		t.Errorf("refs %+v, want %+v", refs, want)
	}
	raw, _ := json.Marshal(refs[0])
	if string(raw) != `{"asset_id":"AST-A-001","state":""}` {
		t.Errorf("a reference is written as an object: %s", raw)
	}
	for name, bad := range map[string]string{
		"object with another key": `[{"asset_id":"AST-A-001","state":"x","mood":1}]`,
		"a number":                `[3]`,
		"state not a string":      `[{"asset_id":"AST-A-001","state":3}]`,
	} {
		if err := json.Unmarshal([]byte(bad), &refs); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

func TestStoredShotsWithPlainAssetRefsStillRead(t *testing.T) {
	u, err := DecodeUnitShots([]byte(`{"shots":[{"shot_id":"SH-001","script_refs":["b1.1"],"asset_refs":["AST-ASTRONAUT-001","AST-SPACE-001"]}],"next_seq":2}`))
	if err != nil {
		t.Fatalf("a unit stored before states existed is read: %v", err)
	}
	if got := u.Shots[0].AssetRefs; !reflect.DeepEqual(got, RefsOf(astAstronaut, astSpace)) {
		t.Errorf("plain ids read as references with no state: %+v", got)
	}
	again, err := u.Encode()
	if err != nil || !strings.Contains(string(again), `"asset_refs":[{"asset_id":"AST-ASTRONAUT-001","state":""}`) {
		t.Errorf("a unit read from the old form is written in the new one: %s %v", again, err)
	}
}

func TestParseShotsReplyChecksTheStateOfEveryAsset(t *testing.T) {
	ctx := ShotsReplyContext{UnitRefs: []string{"b2.1"}, ApprovedAssets: sbStatedApproved(astAstronaut, astBlackHole),
		Typography: Typography{Labels: Labels{MaxWords: 3}}}
	comp := `{"subject":"AST-ASTRONAUT-001","subject_position":"lower_left","main_object":"","main_object_position":"","camera_view":"wide"}`
	body := func(refs string) []byte {
		return []byte(`{"shots":[{"script_refs":["b2.1"],"shot_purpose":"so sánh","composition":` + comp + `,"action_summary":"vẫy","on_screen_text":[],"asset_refs":` + refs + `,"notes":[]}]}`)
	}
	got, err := ParseShotsReply(body(`[{"asset_id":"AST-ASTRONAUT-001","state":"waving"},{"asset_id":"AST-BLACKHOLE-001","state":""}]`), ctx)
	if err != nil || got[0].AssetRefs[0].State != "waving" || got[0].AssetRefs[1].State != "" {
		t.Fatalf("a state of the asset, and none for an asset with no states: %+v %v", got, err)
	}
	for name, c := range map[string]struct{ refs, msg string }{
		"a state the asset lacks":      {`[{"asset_id":"AST-ASTRONAUT-001","state":"flying"}]`, "không có trạng thái «flying» (có: idle, waving)"},
		"no state for an asset with":   {`[{"asset_id":"AST-ASTRONAUT-001","state":""}]`, "phải ghi state, một trong: idle, waving"},
		"no state in the object":       {`[{"asset_id":"AST-ASTRONAUT-001"}]`, "phải ghi state"},
		"a plain id for such an asset": {`["AST-ASTRONAUT-001"]`, "phải ghi state"},
		"a state for an asset with none": {`[{"asset_id":"AST-ASTRONAUT-001","state":"idle"},{"asset_id":"AST-BLACKHOLE-001","state":"open"}]`,
			"không có trạng thái nào mà asset_refs ghi state «open»"},
		"one asset twice": {`[{"asset_id":"AST-ASTRONAUT-001","state":"idle"},{"asset_id":"AST-ASTRONAUT-001","state":"waving"}]`, "hai lần"},
	} {
		if _, err := ParseShotsReply(body(c.refs), ctx); !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: want a read error containing %q, got %v", name, c.msg, err)
		}
	}
}

func TestLayoutFixesCheckTheStateToo(t *testing.T) {
	approved := sbStatedApproved(astAstronaut)
	comp := `{"subject":"AST-ASTRONAUT-001","subject_position":"lower_left","main_object":"","main_object_position":"","camera_view":"wide"}`
	fix, err := ParseShotFixReply([]byte(`{"composition":`+comp+`,"asset_refs":[{"asset_id":"AST-ASTRONAUT-001","state":"idle"}]}`), approved)
	if err != nil || fix.AssetRefs[0].State != "idle" {
		t.Fatalf("a layout fix keeps the state: %+v %v", fix, err)
	}
	if _, err := ParseShotFixReply([]byte(`{"composition":`+comp+`,"asset_refs":[{"asset_id":"AST-ASTRONAUT-001","state":"gone"}]}`), approved); !errors.Is(err, ErrUnreadableReply) {
		t.Errorf("a layout fix with a state the asset lacks is refused: %v", err)
	}
	finding := `{"shot_purpose":"a","composition":` + comp + `,"action_summary":"b","on_screen_text":[],"asset_refs":[{"asset_id":"AST-ASTRONAUT-001","state":"gone"}]}`
	if _, err := ParseFindingFixReply([]byte(finding), approved); !errors.Is(err, ErrUnreadableReply) {
		t.Errorf("a finding fix with a state the asset lacks is refused: %v", err)
	}
}

func TestCheckShotStateOfAStoredShot(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	st.Assets = sbStatedAssets()
	st.Units["VP-001"] = UnitShots{NextSeq: 4, Shots: []Shot{func() Shot {
		sh := sbShot("SH-001", "b1.1", "b1.2")
		sh.AssetRefs = []AssetRef{{AssetID: astAstronaut, State: "flying"}, {AssetID: astBlackHole}, {AssetID: astSpace}}
		return sh
	}()}}
	var got MachineCheck
	for _, c := range StoryboardChecks(in, st) {
		if c.ID == CheckShotState {
			got = c
		}
	}
	if got.OK || !strings.Contains(got.Detail, "SH-001") || !strings.Contains(got.Detail, "«flying»") {
		t.Errorf("a stored shot naming a state the asset lacks fails m-shot-state: %+v", got)
	}
	if !IsBlockingCheck(CheckShotState) {
		t.Error("m-shot-state blocks approving and locking")
	}
	// An empty state is the asset's first state: it needs no state to be named.
	sh := sbShot("SH-001", "b1.1")
	sh.AssetRefs = RefsOf(astAstronaut, astBlackHole, astSpace)
	for _, p := range CheckShot(sh, ShotContext{UnitExists: true, UnitRefs: []string{"b1.1"}, Assets: map[string]StoryboardAsset{
		astAstronaut: sbStatedAssets()[0], astBlackHole: sbAssets()[1], astSpace: sbAssets()[2]}}) {
		if p.Check == CheckShotState {
			t.Errorf("a stored shot with an empty state is fine: %+v", p)
		}
	}
}

func TestAssetSpecChecksTypeParentAndRuleRefs(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	st.AssetTypes = sbCatalog()
	specCheck := func(assets []StoryboardAsset) MachineCheck {
		st.Assets = assets
		for _, c := range StoryboardChecks(in, st) {
			if c.ID == CheckAssetSpec {
				return c
			}
		}
		t.Fatal("no m-asset-spec check")
		return MachineCheck{}
	}
	valid := sbAssets()
	valid[0].Type, valid[0].Group, valid[0].VisualRuleRefs = "human", "character", []string{"color_system.palette", "representation_rules.characters.astronaut"}
	valid[1].Type, valid[1].Kind, valid[1].ParentAssetID = AssetTypeComponent, AssetKindProp, astAstronaut
	if c := specCheck(valid); !c.OK {
		t.Fatalf("typed assets with a real parent and real rule refs pass: %+v", c)
	}
	mutate := func(edit func(a []StoryboardAsset)) MachineCheck {
		a := sbAssets()
		copy(a, valid)
		edit(a)
		return specCheck(a)
	}
	for name, c := range map[string]struct {
		edit func([]StoryboardAsset)
		msg  string
	}{
		"a type outside the catalog":  {func(a []StoryboardAsset) { a[0].Type = "robot" }, "type «robot» không thuộc bộ loại tài sản"},
		"a kind that is not the type": {func(a []StoryboardAsset) { a[0].Kind = AssetKindProp }, "kind «prop» không khớp type «human»"},
		"a parent that is missing":    {func(a []StoryboardAsset) { a[1].ParentAssetID = "AST-GHOST-001" }, "tài sản cha «AST-GHOST-001» không có trong video"},
		"its own parent":              {func(a []StoryboardAsset) { a[1].ParentAssetID = astBlackHole }, "tài sản cha là chính nó"},
		"a loop of parents":           {func(a []StoryboardAsset) { a[0].ParentAssetID = astBlackHole }, "vòng cha con"},
		"a rule ref the concept lacks": {func(a []StoryboardAsset) { a[0].VisualRuleRefs = []string{"visual_language.nope"} },
			"mục lạ «visual_language.nope»"},
	} {
		got := mutate(c.edit)
		if got.OK || !strings.Contains(got.Detail, c.msg) {
			t.Errorf("%s: want m-asset-spec to fail with %q, got %+v", name, c.msg, got)
		}
	}
	if IsBlockingCheck(CheckAssetSpec) {
		t.Error("m-asset-spec is a warning the Creator can accept")
	}
	// An asset with no type is not checked against the catalog: an earlier storyboard has none.
	if c := specCheck(sbAssets()); !c.OK {
		t.Errorf("assets with no type, parent or refs pass: %+v", c)
	}
}

func TestVisualRulesListWhatAnAssetCanFollow(t *testing.T) {
	in := sbInput(t, func(*SequenceDocument) {})
	refs := in.VisualRuleRefs()
	for _, want := range []string{"color_system.palette", "representation_rules.characters.astronaut"} {
		if !refs[want] {
			t.Errorf("the rules list lacks %s: %v", want, refs)
		}
	}
	if refs["visual_language.composition_rules"] {
		t.Error("composition rules shape frames, not assets")
	}
}

func TestFrameSpecCarriesTheStateOfEachPlacement(t *testing.T) {
	in := sbInput(t, nil)
	ui, _ := in.Unit("VP-001")
	assets := map[string]StoryboardAsset{}
	for _, a := range sbStatedAssets() {
		assets[a.AssetID] = a
	}
	sh := sbShot("SH-001", "b1.1")
	sh.AssetRefs = []AssetRef{{AssetID: astAstronaut, State: "waving"}, {AssetID: astBlackHole}, {AssetID: astSpace}}
	spec, err := BuildFrameSpec("p", sh, ui, assets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Placements[0].State != "waving" || spec.Placements[1].State != "" {
		t.Errorf("the state of each placed asset rides on its placement: %+v", spec.Placements)
	}
	raw, _ := json.Marshal(spec.Placements)
	if strings.Count(string(raw), `"state"`) != 1 {
		t.Errorf("a placement with no state sends no state key: %s", raw)
	}
	other := sh
	other.AssetRefs = []AssetRef{{AssetID: astAstronaut, State: "idle"}, {AssetID: astBlackHole}, {AssetID: astSpace}}
	spec2, _ := BuildFrameSpec("p", other, ui, assets, nil)
	if SpecHash(spec) == SpecHash(spec2) {
		t.Error("a frame drawn in another state is a different frame")
	}
	plain := sbShot("SH-001", "b1.1")
	s1, _ := BuildFrameSpec("p", plain, ui, assets, nil)
	plain.AssetRefs = RefsOf(astAstronaut, astBlackHole, astSpace)
	s2, _ := BuildFrameSpec("p", plain, ui, assets, nil)
	if SpecHash(s1) != SpecHash(s2) {
		t.Error("a shot with no state hashes as before")
	}
}

func TestLockedStoryboardDocumentCarriesTheAssetSpecAndReadsOldOnes(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	st.AssetTypes = sbCatalog()
	st.Assets = sbStatedAssets()
	st.Assets[0].Type, st.Assets[0].Group = "human", "character"
	st.Assets[0].VisualRuleRefs = []string{"color_system.palette"}
	st.Assets[1].Type, st.Assets[1].Group, st.Assets[1].ParentAssetID = AssetTypeComponent, "prop", astAstronaut
	st.Assets[1].Kind = AssetKindProp
	doc, err := BuildStoryboardDocument("p", 1, time.Unix(1_700_000_000, 0).UTC(), in, st)
	if err != nil {
		t.Fatalf("a ready storyboard locks: %v", err)
	}
	if doc.SchemaVersion != StoryboardSchemaVersion || doc.Assets[0].Type != "human" || doc.Assets[0].States[1].StateID != "waving" ||
		doc.Assets[1].ParentAssetID != astAstronaut || doc.Assets[0].VisualRuleRefs[0] != "color_system.palette" || doc.Shots[0].AssetRefs[0].AssetID != astAstronaut {
		t.Errorf("the document carries type, parent, rule refs, states and asset_refs objects: %+v", doc)
	}
	old := `{"schema_version":"1.0","project_id":"p","document_id":"storyboard-v1","status":"locked","version":1,
	 "assets":[{"asset_id":"AST-ASTRONAUT-001","concept_id":"astronaut","name":"Astronaut","kind":"character","tier":"hero","closest_view":"close","interactions":[],"views":["front"],"articulation":[],"detail_level":"rich","portrayal":"x","preview_path":"a.png"}],
	 "shots":[{"shot_id":"SH-001","unit_id":"VP-001","beat_id":"b1","script_refs":["b1.1"],"frame_path":"storyboard/v1/SH-001.png","shot_purpose":"a","composition":{"subject":"AST-ASTRONAUT-001","subject_position":"center","main_object":"","main_object_position":"","camera_view":"wide"},"action_summary":"b","on_screen_text":[],"asset_refs":["AST-ASTRONAUT-001"],"notes":[]}],
	 "notes":[],"review":{"reviewer":"creator","comments":[]}}`
	var read StoryboardDocument
	if err := json.Unmarshal([]byte(old), &read); err != nil {
		t.Fatalf("a storyboard locked before states existed is read: %v", err)
	}
	if read.Assets[0].Type != "" || len(read.Assets[0].States) != 0 || !reflect.DeepEqual(read.Shots[0].AssetRefs, RefsOf(astAstronaut)) {
		t.Errorf("the old document reads with the new fields empty: %+v", read)
	}
}
