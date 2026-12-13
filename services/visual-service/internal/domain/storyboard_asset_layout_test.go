package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// frameAsset is one asset of a frame reply with the given extra keys after views.
func frameAsset(sameAs, name, typeID, extra string) string {
	concept := `"astronaut"`
	if typeID == "backdrop" {
		concept = `""`
	}
	return `{"same_as":"` + sameAs + `","concept_id":` + concept + `,"name":"` + name + `","type":"` + typeID +
		`","parent":"","tier":"support","closest_view":"medium","interactions":[],"views":["front"]` + extra +
		`,"base_illustration_id":"","units":["VP-001"]}`
}

func frameCtx() AssetsReplyContext {
	return AssetsReplyContext{Catalog: sbCatalog(), ConceptIDs: map[string]bool{"astronaut": true}, PlanUnits: map[string]bool{"VP-001": true},
		Current: map[string]bool{"AST-ASTRO-001": true, "AST-HAT-001": true}}
}

func TestAssetsReply_ReadsScaleAnchorAndFacing(t *testing.T) {
	raw := `{"assets":[` + frameAsset("", "Astro", "human", `,"scale":{"ref":"","ratio":0},"anchor":"bottom_center","facing":"right"`) + `,` +
		frameAsset("", "Cup", "everyday_object", `,"scale":{"ref":"Astro","ratio":0.2},"anchor":"center","facing":"none"`) + `]}`
	got, err := ParseAssetsReply([]byte(raw), frameCtx())
	if err != nil {
		t.Fatalf("a valid reply is refused: %v", err)
	}
	if got[0].Anchor != "bottom_center" || got[0].Facing != "right" || got[1].Scale != (AssetScale{Ref: "Astro", Ratio: 0.2}) {
		t.Errorf("the new keys are read: %+v", got)
	}
	resolved, err := ResolveScale(got[1].Scale, map[string]string{"Astro": "AST-ASTRO-002"})
	if err != nil || resolved.Ref != "AST-ASTRO-002" {
		t.Errorf("a scale ref name becomes an id: %+v %v", resolved, err)
	}
}

func TestAssetsReply_AReplyWithoutTheNewKeysStillApplies(t *testing.T) {
	got, err := ParseAssetsReply([]byte(`{"assets":[`+frameAsset("", "Astro", "human", "")+`]}`), frameCtx())
	if err != nil {
		t.Fatalf("an old reply is refused: %v", err)
	}
	if got[0].Scale != (AssetScale{}) || got[0].Anchor != "" || got[0].Facing != "" {
		t.Errorf("missing keys read as empty: %+v", got[0])
	}
}

func TestAssetsReply_WrongScaleAnchorOrFacingIsRefused(t *testing.T) {
	astro := frameAsset("", "Astro", "human", "")
	for name, tc := range map[string]struct{ reply, want string }{
		"an anchor outside the list":    {frameAsset("", "Cup", "everyday_object", `,"anchor":"floor"`), "anchor «floor»"},
		"a facing outside the list":     {frameAsset("", "Cup", "everyday_object", `,"facing":"up"`), "facing «up»"},
		"a ref with no ratio":           {frameAsset("", "Cup", "everyday_object", `,"scale":{"ref":"Astro","ratio":0}`), "scale.ratio phải là số dương"},
		"a ratio with no ref":           {frameAsset("", "Cup", "everyday_object", `,"scale":{"ref":"","ratio":2}`), "scale.ratio phải là 0"},
		"a ref to itself":               {frameAsset("", "Cup", "everyday_object", `,"scale":{"ref":"Cup","ratio":1}`), "là chính nó"},
		"a ref that is not in the list": {frameAsset("", "Cup", "everyday_object", `,"scale":{"ref":"Ghost","ratio":1}`), "không phải tên một tài sản khác"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseAssetsReply([]byte(`{"assets":[`+astro+`,`+tc.reply+`]}`), frameCtx())
			if !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an unreadable reply about %q, got %v", tc.want, err)
			}
		})
	}
}

func TestAssetsReply_DroppingTheAssetACreatorScaleComparesWithIsRefused(t *testing.T) {
	ctx := frameCtx()
	ctx.CreatorScaleRefs = map[string]string{"AST-HAT-001": "AST-ASTRO-001"}
	raw := `{"assets":[` + frameAsset("AST-HAT-001", "Hat", "everyday_object", "") + `]}`
	if _, err := ParseAssetsReply([]byte(raw), ctx); !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), "AST-ASTRO-001") {
		t.Fatalf("want the dropped scale ref refused, got %v", err)
	}
	raw = `{"assets":[` + frameAsset("AST-HAT-001", "Hat", "everyday_object", `,"scale":{"ref":"AST-ASTRO-001","ratio":0.3}`) + `,` +
		frameAsset("AST-ASTRO-001", "Astro", "human", "") + `]}`
	if _, err := ParseAssetsReply([]byte(raw), ctx); err != nil {
		t.Fatalf("keeping it, and naming a kept asset by id, is fine: %v", err)
	}
}

func detailWith(extra, states, articulation string) string {
	return `{"detail":{"portrayal":"vui","must_not_imply":[],"palette_tokens":[],"visual_rule_refs":[],"states":` + states +
		`,"articulation":` + articulation + extra + `}}`
}

const twoStates = `[{"state_id":"idle","description":"nghỉ","views":[]},{"state_id":"open","description":"mở","views":["side"]}]`

func TestAssetDetailReply_ReadsAppearanceContentLayoutAndStateViews(t *testing.T) {
	chart := AssetDetailContext{Group: "infographic", Kind: AssetKindGraphic, Views: []string{"front", "side"}}
	d, err := ParseAssetDetailReply([]byte(detailWith(`,"appearance":" cột đứng ","content":[{"slot":"bar_1","text":"10 km"}],"backdrop_layout":null`,
		twoStates, `[{"part":"bar_1","pivot":"chân cột"}]`)), chart)
	if err != nil {
		t.Fatalf("a valid detail is refused: %v", err)
	}
	if d.Appearance != "cột đứng" || !reflect.DeepEqual(d.Content, []AssetContent{{Slot: "bar_1", Text: "10 km"}}) || d.BackdropLayout != nil ||
		!reflect.DeepEqual(d.States[1].Views, []string{"side"}) {
		t.Errorf("the new keys are read: %+v", d)
	}

	backdrop := AssetDetailContext{Kind: AssetKindBackdrop, Views: []string{"front"}}
	layout := `,"backdrop_layout":{"layers":[{"layer":"sky","description":"trời"},{"layer":"near","description":"cỏ"}],"horizon":"low","free_zones":["center","lower_left"]}`
	d, err = ParseAssetDetailReply([]byte(detailWith(layout, `[{"state_id":"idle","description":"nghỉ"}]`,
		`[{"part":"sky","pivot":"trên"},{"part":"near","pivot":"dưới"}]`)), backdrop)
	if err != nil {
		t.Fatalf("a valid backdrop detail is refused: %v", err)
	}
	if d.BackdropLayout == nil || d.BackdropLayout.Horizon != "low" || len(d.BackdropLayout.Layers) != 2 || d.BackdropLayout.FreeZones[1] != "lower_left" {
		t.Errorf("the layout is read: %+v", d.BackdropLayout)
	}
	d, err = ParseAssetDetailReply([]byte(detailWith(`,"backdrop_layout":{}`, `[{"state_id":"idle","description":"nghỉ"}]`, `[]`)), backdrop)
	if err != nil || d.BackdropLayout != nil {
		t.Errorf("an empty layout object is no layout: %+v %v", d.BackdropLayout, err)
	}
}

func TestAssetDetailReply_AReplyWithoutTheNewKeysStillApplies(t *testing.T) {
	d, err := ParseAssetDetailReply([]byte(detailWith("", `[{"state_id":"idle","description":"nghỉ"}]`, `[]`)),
		AssetDetailContext{Kind: AssetKindProp, Views: []string{"front"}})
	if err != nil {
		t.Fatalf("an old reply is refused: %v", err)
	}
	if d.Appearance != "" || len(d.Content) != 0 || d.Content == nil || d.BackdropLayout != nil || d.States[0].Views == nil {
		t.Errorf("missing keys read as empty: %+v", d)
	}
}

func TestAssetDetailReply_WrongNewValuesAreRefused(t *testing.T) {
	prop := AssetDetailContext{Group: "prop", Kind: AssetKindProp, Views: []string{"front", "side"}}
	chart := AssetDetailContext{Group: "infographic", Kind: AssetKindGraphic, Views: []string{"front"}}
	backdrop := AssetDetailContext{Kind: AssetKindBackdrop, Views: []string{"front"}}
	idle := `[{"state_id":"idle","description":"nghỉ"}]`
	for name, tc := range map[string]struct {
		reply string
		ctx   AssetDetailContext
		want  string
	}{
		"content on a prop":             {detailWith(`,"content":[{"slot":"a","text":"x"}]`, idle, `[{"part":"a","pivot":"p"}]`), prop, "content chỉ dùng"},
		"a slot that is not snake_case": {detailWith(`,"content":[{"slot":"Bar 1","text":"x"}]`, idle, `[]`), chart, "slot «Bar 1»"},
		"a slot with no moving part":    {detailWith(`,"content":[{"slot":"bar_1","text":"x"}]`, idle, `[]`), chart, "thiếu bộ phận «bar_1»"},
		"a layout on a prop": {detailWith(`,"backdrop_layout":{"layers":[{"layer":"far","description":"núi"}],"horizon":"low","free_zones":[]}`, idle,
			`[{"part":"far","pivot":"p"}]`), prop, "backdrop_layout chỉ dùng"},
		"a layer outside the four": {detailWith(`,"backdrop_layout":{"layers":[{"layer":"ground","description":"đất"}],"horizon":"low","free_zones":[]}`, idle,
			`[{"part":"ground","pivot":"p"}]`), backdrop, "lớp phông «ground»"},
		"a horizon outside the list": {detailWith(`,"backdrop_layout":{"layers":[{"layer":"far","description":"núi"}],"horizon":"top","free_zones":[]}`, idle,
			`[{"part":"far","pivot":"p"}]`), backdrop, "horizon «top»"},
		"a free zone outside the grid": {detailWith(`,"backdrop_layout":{"layers":[{"layer":"far","description":"núi"}],"horizon":"low","free_zones":["full"]}`, idle,
			`[{"part":"far","pivot":"p"}]`), backdrop, "vùng trống «full»"},
		"a layer with no moving part": {detailWith(`,"backdrop_layout":{"layers":[{"layer":"far","description":"núi"}],"horizon":"low","free_zones":[]}`, idle,
			`[]`), backdrop, "thiếu bộ phận «far»"},
		"a state view the asset lacks": {detailWith("", `[{"state_id":"idle","description":"nghỉ"},{"state_id":"open","description":"mở","views":["back"]}]`, `[]`),
			prop, "không nằm trong views"},
		"a state view outside the angles": {detailWith("", `[{"state_id":"idle","description":"nghỉ"},{"state_id":"open","description":"mở","views":["left"]}]`, `[]`),
			prop, "góc lạ «left»"},
		"a state view twice": {detailWith("", `[{"state_id":"idle","description":"nghỉ"},{"state_id":"open","description":"mở","views":["side","side"]}]`, `[]`),
			prop, "hai lần"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseAssetDetailReply([]byte(tc.reply), tc.ctx)
			if !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an unreadable reply about %q, got %v", tc.want, err)
			}
		})
	}
}

func TestExplicitStates_FollowTheAssetsViews(t *testing.T) {
	states := []AssetState{{StateID: "idle", Views: []string{}}, {StateID: "open", Views: []string{}},
		{StateID: "lid", Views: []string{"back", "side"}}, {StateID: "gone", Views: []string{"back"}}}
	got := ExplicitStates(states, []string{"front", "side"})
	want := [][]string{{"front", "side"}, {"front"}, {"side"}, {"front"}}
	for i, s := range got {
		if !reflect.DeepEqual(s.Views, want[i]) {
			t.Errorf("state %s views %v, want %v", s.StateID, s.Views, want[i])
		}
	}
}

func TestStateViews_ALockedStoryboardWithoutViewsHasEveryStateAtEveryView(t *testing.T) {
	old := StoryboardAsset{Views: []string{"front", "side"}, States: []AssetState{{StateID: "idle"}, {StateID: "open"}}}
	if got := old.StateViews("open"); !reflect.DeepEqual(got, []string{"front", "side"}) {
		t.Errorf("old states are drawn from every view: %v", got)
	}
	cur := StoryboardAsset{Views: []string{"front", "side"}, States: []AssetState{{StateID: "idle", Views: []string{"front"}}, {StateID: "open"}}}
	if got := cur.StateViews("idle"); !reflect.DeepEqual(got, []string{"front", "side"}) {
		t.Errorf("the first state is drawn from every view: %v", got)
	}
	if got := cur.StateViews("open"); !reflect.DeepEqual(got, []string{"front"}) {
		t.Errorf("a state with no views is drawn from the first view: %v", got)
	}
}

func TestAssetSpecMissing_ListsWhatDrawingAndLayoutLack(t *testing.T) {
	for name, tc := range map[string]struct {
		a    StoryboardAsset
		want []string
	}{
		"a listed figure":                {StoryboardAsset{Kind: AssetKindCharacter, Group: "character"}, []string{SpecAnchor, SpecFacing}},
		"a figure with detail":           {StoryboardAsset{Kind: AssetKindCharacter, Portrayal: "vui", Anchor: "center", Facing: "left"}, []string{SpecAppearance}},
		"a chart without text":           {StoryboardAsset{Kind: AssetKindGraphic, Group: "interface", Anchor: "center", Facing: "none"}, []string{SpecContent}},
		"a backdrop without layout":      {StoryboardAsset{Kind: AssetKindBackdrop, Anchor: "center", Facing: "none"}, []string{SpecBackdropLayout}},
		"a complete asset with no scale": {StoryboardAsset{Kind: AssetKindProp, Portrayal: "p", Appearance: "a", Anchor: "center", Facing: "left"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := AssetSpecMissing(tc.a); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("missing %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLockedStoryboardDocumentCarriesTheLayoutFields(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	st.AssetTypes = sbCatalog()
	st.Assets = sbStatedAssets()
	st.Assets[0].Appearance, st.Assets[0].Anchor, st.Assets[0].Facing = "tròn", "bottom_center", "right"
	st.Assets[0].Scale = AssetScale{Ref: st.Assets[1].AssetID, Ratio: 2}
	doc, err := BuildStoryboardDocument("p", 1, time.Unix(1_700_000_000, 0).UTC(), in, st)
	if err != nil {
		t.Fatalf("a ready storyboard locks: %v", err)
	}
	a := doc.Assets[0]
	if doc.SchemaVersion != "2.1" || a.Appearance != "tròn" || a.Anchor != "bottom_center" || a.Facing != "right" || a.Scale.Ratio != 2 || a.Content == nil {
		t.Errorf("the document carries the layout fields: %+v", a)
	}
}
