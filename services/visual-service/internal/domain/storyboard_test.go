package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	astAstronaut = "AST-ASTRONAUT-001"
	astBlackHole = "AST-BLACKHOLE-001"
	astSpace     = "AST-SPACE-001"
)

func sbConcept(t *testing.T) []byte {
	t.Helper()
	return seqConcept(t, func(d *Document) {
		d.ColorSystem = ColorSystem{
			Background: "#101010",
			Palette:    []Swatch{{Token: "ink", Hex: "#FFFFFF"}, {Token: "navy", Hex: "#0F1B3D"}, {Token: "gold", Hex: "#E1AD01"}},
			Journey:    []JourneyStep{{BeatKeys: []string{"b1"}, Mood: "tò mò", BackgroundToken: "navy"}},
			Contrast:   Contrast{TextToken: "ink"},
		}
		d.RepresentationRules.Characters.Items = []RepresentedThing{{ConceptID: "astronaut", Term: "phi hành gia"}}
		d.RepresentationRules.Typography = Typography{Labels: Labels{MaxWords: 4, MinPx: 36}}
		d.VisualLanguage.CompositionRules = []string{"quy tắc một phần ba"}
	})
}

func sbSequence(t *testing.T, edit func(*SequenceDocument)) []byte {
	t.Helper()
	d := SequenceDocument{DocumentID: "visual-sequence-v1", SourceVersions: SequenceSourceVersions{Script: 2, VisualConcept: 1, VisualPlan: 1}, Sequence: []DocumentSeqItem{
		{SequenceIndex: 1, UnitID: "VP-001", BeatID: "b1", PurposeInFlow: "mở"},
		{SequenceIndex: 2, UnitID: "VP-002", BeatID: "b2", PurposeInFlow: "so sánh"},
		{SequenceIndex: 3, UnitID: "VP-003", BeatID: "b2", PurposeInFlow: "chốt"},
	}}
	if edit != nil {
		edit(&d)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func sbInput(t *testing.T, seq func(*SequenceDocument)) StoryboardInput {
	t.Helper()
	in, err := NewStoryboardInput(scriptVersion(t, nil), 1, sbConcept(t), 1, seqPlan(t, nil), 1, sbSequence(t, seq))
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func sbAssets() []StoryboardAsset {
	return []StoryboardAsset{
		{AssetID: astAstronaut, ConceptID: "astronaut", Name: "Astronaut", Kind: AssetKindCharacter, Tier: AssetTierHero, ClosestView: ShotSizeClose, Views: []string{"front", "side"}, Portrayal: "nhỏ bé", Version: 1, PreviewPath: "storyboard/assets/a/v1.png", Status: AssetApproved},
		{AssetID: astBlackHole, ConceptID: "black_hole", Name: "BlackHole", Kind: AssetKindGraphic, Tier: AssetTierSupport, ClosestView: ShotSizeMedium, Views: []string{"front"}, Portrayal: "tròn đen", Version: 1, PreviewPath: "storyboard/assets/b/v1.png", Status: AssetApproved},
		{AssetID: astSpace, Name: "Space", Kind: AssetKindBackdrop, Tier: AssetTierBackground, ClosestView: ShotSizeWide, Views: []string{"front"}, Portrayal: "nền sao", Version: 1, PreviewPath: "storyboard/assets/s/v1.png", Status: AssetApproved},
	}
}

// sbCatalog is a small asset catalog: a character that needs moving parts, props
// that need none, a graphic and a backdrop.
func sbCatalog() AssetCatalog {
	return AssetCatalog{
		Groups: []AssetGroup{{GroupID: "character", Label: "Nhân vật"}, {GroupID: "prop", Label: "Đạo cụ"}, {GroupID: "setting", Label: "Bối cảnh"}},
		Types: []AssetType{
			{TypeID: "human", GroupID: "character", Kind: AssetKindCharacter, Label: "Người", NeedsArticulation: true, NeedsStates: true, LayerHints: "xương"},
			{TypeID: "device", GroupID: "prop", Kind: AssetKindProp, Label: "Máy", NeedsArticulation: true, NeedsStates: true},
			{TypeID: "everyday_object", GroupID: "prop", Kind: AssetKindProp, Label: "Vật thường ngày"},
			{TypeID: AssetTypeComponent, GroupID: "prop", Kind: AssetKindProp, Label: "Bộ phận", NeedsStates: true},
			{TypeID: "backdrop", GroupID: "setting", Kind: AssetKindBackdrop, Label: "Phông nền"},
		},
	}
}

// sbApproved returns the assets of sbAssets with the given ids, by id.
func sbApproved(ids ...string) map[string]StoryboardAsset {
	out := map[string]StoryboardAsset{}
	for _, a := range sbAssets() {
		if contains(ids, a.AssetID) {
			out[a.AssetID] = a
		}
	}
	return out
}

func sbShot(id string, refs ...string) Shot {
	return Shot{
		ShotID: id, ScriptRefs: refs, ShotPurpose: "so sánh", ActionSummary: "phi hành gia nhìn hố đen",
		Composition:  ShotComposition{Subject: astAstronaut, SubjectPosition: "lower_left", MainObject: astBlackHole, MainObjectPosition: "upper_right", CameraView: CameraWide},
		OnScreenText: []ShotLabel{{Text: "Góc nhìn A", Target: astBlackHole, Style: LabelStyleSign}}, AssetRefs: RefsOf(astAstronaut, astBlackHole, astSpace), Notes: []string{}, Status: UnitApproved,
	}
}

// sbState is a storyboard that can lock: one approved shot per plan unit with a
// frame drawn from its current spec, and one finished review.
func sbState(t *testing.T, in StoryboardInput) StoryboardState {
	t.Helper()
	st := StoryboardState{
		ProjectID: "p", Assets: sbAssets(), Kit: json.RawMessage(`{"stroke":2}`),
		Units: map[string]UnitShots{
			"VP-001": {Shots: []Shot{sbShot("SH-001", "b1.1", "b1.2")}, NextSeq: 4},
			"VP-002": {Shots: []Shot{sbShot("SH-002", "b2.1")}, NextSeq: 4},
			"VP-003": {Shots: []Shot{sbShot("SH-003", "b2.1")}, NextSeq: 4},
		},
		Frames: map[string]DrawnFrame{},
		Review: ReviewState{Rounds: 1, Findings: []Finding{}, Checks: map[string]CheckDecision{}},
	}
	for unitID, u := range st.Units {
		for _, sh := range u.Shots {
			h, err := st.SpecHashOf(in, unitID, sh)
			if err != nil {
				t.Fatal(err)
			}
			st.Frames[sh.ShotID] = DrawnFrame{FramePath: "storyboard/" + sh.ShotID + ".png", SpecHash: h}
		}
	}
	return st
}

func TestNormalizeComposition(t *testing.T) {
	two := ShotComposition{Subject: "a", SubjectPosition: PositionSplitScreen, MainObject: "b", MainObjectPosition: PositionSplitScreen, CameraView: CameraComparison}
	got, err := NormalizeComposition(two)
	if err != nil || got.SubjectPosition != PositionSplitLeft || got.MainObjectPosition != PositionSplitRight {
		t.Fatalf("two objects take the halves: %+v %v", got, err)
	}
	onlyOneSays := ShotComposition{Subject: "a", SubjectPosition: "center", MainObject: "b", MainObjectPosition: PositionSplitScreen}
	if got, err = NormalizeComposition(onlyOneSays); err != nil || got.SubjectPosition != PositionSplitLeft {
		t.Errorf("split_screen on either object splits the frame: %+v %v", got, err)
	}
	for name, c := range map[string]ShotComposition{
		"one object":        {Subject: "a", SubjectPosition: PositionSplitScreen},
		"blank main object": {Subject: "a", SubjectPosition: PositionSplitScreen, MainObject: " ", MainObjectPosition: PositionSplitScreen},
		"no subject":        {MainObject: "b", MainObjectPosition: PositionSplitScreen},
	} {
		if _, err := NormalizeComposition(c); err == nil {
			t.Errorf("%s: split_screen needs exactly two objects", name)
		}
	}
	plain := ShotComposition{Subject: "a", SubjectPosition: "center", CameraView: CameraClose}
	if got, err = NormalizeComposition(plain); err != nil || got != plain {
		t.Errorf("another position is left alone: %+v %v", got, err)
	}
	if contains(ShotPositions, PositionSplitScreen) {
		t.Error("split_screen is not stored, so it is not in the vocabulary")
	}
	for _, p := range []string{PositionSplitLeft, PositionSplitRight, "full", "center"} {
		if !contains(ShotPositions, p) {
			t.Errorf("%s belongs to the vocabulary", p)
		}
	}
	if strings.Join(ShotCameraViews, ",") != "wide,medium,close,comparison" {
		t.Errorf("camera views: %v", ShotCameraViews)
	}
}

func TestShotIDsAreNeverReused(t *testing.T) {
	if ShotID(7) != "SH-007" || ShotSeq("SH-007") != 7 || ShotSeq("SH-7") != 0 || ShotSeq("VP-001") != 0 || ShotSeq("SH-1000") != 1000 {
		t.Error("shot ids are SH- and at least three digits")
	}
	units := map[string]UnitShots{
		"VP-001": {Shots: []Shot{{ShotID: "SH-002"}}, NextSeq: 5},
		"VP-002": {Shots: []Shot{{ShotID: "SH-009"}}, NextSeq: 2},
	}
	if got := NextShotSeq(units); got != 10 {
		t.Errorf("past the highest id and counter, got %d", got)
	}
	if got := NextShotSeq(nil); got != 1 {
		t.Errorf("a project with no shot starts at 1, got %d", got)
	}
	if got := NextShotSeq(map[string]UnitShots{"VP-001": {NextSeq: 12}}); got != 12 {
		t.Errorf("a counter ahead of the ids (deleted shots) holds, got %d", got)
	}
	if ids := SortedShotIDs(map[string]UnitShots{"a": {Shots: []Shot{{ShotID: "SH-010"}}}, "b": {Shots: []Shot{{ShotID: "SH-002"}}}}); strings.Join(ids, ",") != "SH-002,SH-010" {
		t.Errorf("number order: %v", ids)
	}
	if ShotCreatorField("SH-001", "notes") != "SH-001.notes" {
		t.Error("creator field path is <shot>.<field>")
	}
}

func TestUnitShotsCodecAndApproval(t *testing.T) {
	empty, err := DecodeUnitShots(nil)
	if err != nil || len(empty.Shots) != 0 || empty.NextSeq != 1 {
		t.Fatalf("empty content is a unit with no shot: %+v %v", empty, err)
	}
	s, err := DecodeUnitShots([]byte(`{"shots":[{"shot_id":"SH-004","script_refs":null}],"next_seq":2}`))
	if err != nil || s.NextSeq != 5 || s.Shots[0].Status != UnitPending || s.Shots[0].ScriptRefs == nil || s.Shots[0].AssetRefs == nil {
		t.Errorf("null lists become empty, status pending, counter passes the ids: %+v %v", s, err)
	}
	raw, err := s.Encode()
	if err != nil || strings.Contains(string(raw), "null") {
		t.Errorf("encoded content has no null: %s %v", raw, err)
	}
	if _, err := DecodeUnitShots([]byte(`{"shots":[],"next_seq":1,"extra":1}`)); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("unknown key in stored content: %v", err)
	}
	if _, err := DecodeShot([]byte(`{"shot_id":"SH-001","unit_id":"VP-001"}`)); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("the unit is not a shot field: %v", err)
	}
	if _, err := DecodeShot([]byte(`{"shot_purpose":3}`)); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("wrong type: %v", err)
	}
	label := func(text string) string {
		return `{"shot_id":"SH-001","composition":{"subject":"AST-ASTRONAUT-001","subject_position":"center","camera_view":"wide"},` +
			`"asset_refs":["AST-ASTRONAUT-001","AST-SPACE-001"],"on_screen_text":[` + text + `]}`
	}
	if sh, err := DecodeShot([]byte(label(`{"text":"Phi hành gia","target":"AST-ASTRONAUT-001","style":"print"}`))); err != nil ||
		!reflect.DeepEqual(sh.OnScreenText, []ShotLabel{{Text: "Phi hành gia", Target: astAstronaut, Style: LabelStylePrint}}) {
		t.Errorf("an edit with a good label is read: %+v %v", sh, err)
	}
	for name, text := range map[string]string{
		"plain string":            `"Phi hành gia"`,
		"target not in the shot":  `{"text":"Hố đen","target":"AST-BLACKHOLE-001","style":"sign"}`,
		"target not drawn":        `{"text":"Không gian","target":"AST-SPACE-001","style":"sign"}`,
		"style outside the three": `{"text":"Phi hành gia","target":"AST-ASTRONAUT-001","style":"banner"}`,
		"empty text":              `{"text":"","target":"AST-ASTRONAUT-001","style":"sign"}`,
		"unknown key":             `{"text":"A","target":"AST-ASTRONAUT-001","style":"sign","size":3}`,
	} {
		if _, err := DecodeShot([]byte(label(text))); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("an edited label with %s is refused, got %v", name, err)
		}
	}
	approved, pending := sbShot("SH-001"), sbShot("SH-002")
	pending.Status = UnitPending
	cases := []struct {
		name  string
		units []UnitShots
		unit  string
		beat  string
	}{
		{"no shot", []UnitShots{{}}, UnitPending, UnitPending},
		{"all approved", []UnitShots{{Shots: []Shot{approved}}, {Shots: []Shot{approved, approved}}}, UnitApproved, UnitApproved},
		{"one pending", []UnitShots{{Shots: []Shot{approved}}, {Shots: []Shot{approved, pending}}}, UnitApproved, UnitPending},
		{"empty beat", nil, UnitPending, UnitPending},
	}
	for _, c := range cases {
		if len(c.units) > 0 {
			if got := UnitApproval(c.units[0]); got != c.unit {
				t.Errorf("%s: first unit %s, want %s", c.name, got, c.unit)
			}
		}
		if got := BeatApproval(c.units); got != c.beat {
			t.Errorf("%s: beat %s, want %s", c.name, got, c.beat)
		}
	}
	if UnitApproval(UnitShots{Shots: []Shot{approved, pending}}) != UnitPending {
		t.Error("a unit is approved only when every shot is")
	}
}

func TestDecodeUnitShots_StoredLabels(t *testing.T) {
	old, err := DecodeUnitShots([]byte(`{"shots":[{"shot_id":"SH-001","on_screen_text":["Góc nhìn A","Góc nhìn B"]}],"next_seq":2}`))
	if err != nil {
		t.Fatalf("on-screen text stored as plain strings still reads: %v", err)
	}
	if got := old.Shots[0].OnScreenText; got == nil || len(got) != 0 {
		t.Errorf("plain string lines read as no label: %#v", got)
	}
	raw, err := old.Encode()
	if err != nil || !strings.Contains(string(raw), `"on_screen_text":[]`) {
		t.Errorf("the shot is stored back with an empty label list: %s %v", raw, err)
	}
	labels, err := DecodeUnitShots([]byte(`{"shots":[{"shot_id":"SH-001","asset_refs":["AST-ASTRONAUT-001"],"on_screen_text":[{"text":"Phi hành gia","target":"AST-ASTRONAUT-001","style":"callout"}]}],"next_seq":2}`))
	if err != nil || !reflect.DeepEqual(labels.Shots[0].OnScreenText, []ShotLabel{{Text: "Phi hành gia", Target: astAstronaut, Style: LabelStyleCallout}}) {
		t.Errorf("stored labels read back: %+v %v", labels, err)
	}
	if _, err := DecodeUnitShots([]byte(`{"shots":[{"shot_id":"SH-001","on_screen_text":[{"text":"A","size":3}]}],"next_seq":2}`)); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("a stored label with an unknown key is an error: %v", err)
	}
	if _, err := DecodeUnitShots([]byte(`{"shots":[{"shot_id":"SH-001","bogus":1}],"next_seq":2}`)); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("an unknown key in a stored shot is an error: %v", err)
	}
}

func TestAssetListCodec(t *testing.T) {
	l, err := DecodeAssetList([]byte(`{}`))
	if err != nil || l.NextSeq != 1 || l.AllApproved() {
		t.Fatalf("empty list: %+v %v", l, err)
	}
	l.Assets = []AssetEntry{{AssetID: astAstronaut, Status: UnitApproved}, {AssetID: astSpace, Status: UnitPending}}
	if l.AllApproved() || l.Index(astSpace) != 1 || l.Index("AST-X-001") != -1 {
		t.Error("a list is approved only when every asset is")
	}
	l.Assets[1].Status = UnitApproved
	raw, err := l.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeAssetList(raw)
	if err != nil || !back.AllApproved() {
		t.Errorf("round trip: %+v %v", back, err)
	}
	if _, err := DecodeAssetList([]byte(`{"assets":[],"x":1}`)); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("unknown key: %v", err)
	}
	for id, ok := range map[string]bool{astAstronaut: true, "AST-A-B-012": true, "AST-astro-001": false, "AST-ASTRO": false, "SH-001": false} {
		if IsAssetID(id) != ok {
			t.Errorf("IsAssetID(%q) = %v", id, !ok)
		}
	}
}

func TestStoryboardInput_OutdatedWhenAStepUnderTheSequenceMovedOn(t *testing.T) {
	if in := sbInput(t, nil); len(in.Outdated) != 0 || in.SourceVersions() != (StoryboardSourceVersions{Script: 2, VisualConcept: 1, VisualPlan: 1, VisualSequence: 1}) {
		t.Fatalf("a sequence written from the latest steps is current: %v %+v", in.Outdated, in.SourceVersions())
	}
	cases := map[string]func(*SequenceDocument){
		"script":  func(d *SequenceDocument) { d.SourceVersions.Script = 1 },
		"concept": func(d *SequenceDocument) { d.SourceVersions.VisualConcept = 0 },
		"plan":    func(d *SequenceDocument) { d.SourceVersions.VisualPlan = 0 },
	}
	for name, edit := range cases {
		if in := sbInput(t, edit); len(in.Outdated) != 1 {
			t.Errorf("%s: want one reason, got %v", name, in.Outdated)
		}
	}
	if _, err := NewStoryboardInput(scriptVersion(t, nil), 1, sbConcept(t), 1, seqPlan(t, nil), 1, []byte(`{`)); err == nil {
		t.Error("an unreadable sequence document is an error")
	}
}

func TestStoryboardInput_UnitCarriesWhatTheWriterReads(t *testing.T) {
	in := sbInput(t, nil)
	if strings.Join(in.UnitIDs(), ",") != "VP-001,VP-002,VP-003" {
		t.Fatalf("plan order: %v", in.UnitIDs())
	}
	u, ok := in.Unit("VP-001")
	if !ok || u.Item.PurposeInFlow != "mở" || len(u.Lines) != 2 || u.Lines[1].ID != "b1.2" || u.Beat.Fn != "Hook" {
		t.Fatalf("plan unit, sequence item, lines and beat: %+v", u)
	}
	if u.Journey == nil || u.Journey.Mood != "tò mò" || u.BackgroundColor != "#0F1B3D" || u.TextColor != "#FFFFFF" {
		t.Errorf("the journey of the beat sets the background: %+v", u)
	}
	if u.Typography.Labels.MaxWords != 4 || u.Typography.Labels.MinPx != 36 || len(u.CompositionRules) != 1 {
		t.Errorf("typography and composition rules: %+v", u)
	}
	if v, _ := in.Unit("VP-002"); v.Journey != nil || v.BackgroundColor != "#101010" {
		t.Errorf("a beat with no journey step takes the system background: %+v", v)
	}
	if _, ok := in.Unit("VP-009"); ok {
		t.Error("a unit the plan lacks has no input")
	}
	noItem := sbInput(t, func(d *SequenceDocument) { d.Sequence = d.Sequence[:2] })
	if _, ok := noItem.Unit("VP-003"); ok {
		t.Error("a unit the sequence lacks has no input")
	}
}

func TestStoryboardInput_UnitStaleOnlyOnWhatChanged(t *testing.T) {
	assets := map[string]StoryboardAsset{}
	for _, a := range sbAssets() {
		assets[a.AssetID] = a
	}
	shots := []Shot{sbShot("SH-001", "b1.1", "b1.2")}
	in := sbInput(t, nil)
	stored := in.UnitHashes("VP-002", shots, assets)
	if len(stored) != 4 {
		t.Fatalf("one hash per source: %v", stored)
	}
	if got := in.UnitStaleSources("VP-002", stored, shots, assets); len(got) != 0 {
		t.Fatalf("nothing changed: %v", got)
	}
	cases := []struct {
		name string
		in   StoryboardInput
		edit func(map[string]StoryboardAsset)
		want string
	}{
		{"sequence item", sbInput(t, func(d *SequenceDocument) { d.Sequence[1].PurposeInFlow = "khác" }), nil, StoryboardSourceSeq},
		{"plan unit", func() StoryboardInput {
			i, _ := NewStoryboardInput(scriptVersion(t, nil), 1, sbConcept(t), 1, seqPlan(t, func(p *PlanDocument) { p.Units[1].CommunicationGoal = "khác" }), 1, sbSequence(t, nil))
			return i
		}(), nil, StoryboardSourcePlan},
		{"script line", func() StoryboardInput {
			i, _ := NewStoryboardInput(scriptVersion(t, func(m map[string]any) {
				m["script:b2"] = map[string]any{"lines": []Line{{ID: "b2.1", Text: "Câu khác"}}}
			}), 1, sbConcept(t), 1, seqPlan(t, nil), 1, sbSequence(t, nil))
			return i
		}(), nil, StoryboardSourceScript},
		{"asset version", in, func(m map[string]StoryboardAsset) { a := m[astAstronaut]; a.Version = 2; m[astAstronaut] = a }, StoryboardSourceAssets},
	}
	for _, c := range cases {
		a := map[string]StoryboardAsset{}
		for k, v := range assets {
			a[k] = v
		}
		if c.edit != nil {
			c.edit(a)
		}
		if got := c.in.UnitStaleSources("VP-002", stored, shots, a); strings.Join(got, ",") != c.want {
			t.Errorf("%s: want only %s stale, got %v", c.name, c.want, got)
		}
	}
	other := in.UnitHashes("VP-001", shots, assets)
	if got := in.UnitStaleSources("VP-001", other, shots, assets); len(got) != 0 {
		t.Errorf("a unit is not stale for a sibling's change: %v", got)
	}
}

func TestBuildFrameSpecAndStale(t *testing.T) {
	in := sbInput(t, nil)
	ui, _ := in.Unit("VP-001")
	assets := map[string]StoryboardAsset{}
	for _, a := range sbAssets() {
		assets[a.AssetID] = a
	}
	sh := sbShot("SH-001", "b1.1")
	spec, err := BuildFrameSpec("p", sh, ui, assets, json.RawMessage(`{"k":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Size != (FrameSize{W: 1280, H: 720}) || spec.Background.AssetID != astSpace || spec.Background.Color != "#0F1B3D" || spec.TextColor != "#FFFFFF" || spec.CameraView != CameraWide {
		t.Errorf("size, backdrop, colours, camera: %+v", spec)
	}
	if len(spec.Placements) != 2 || spec.Placements[0] != (FramePlacement{AssetID: astAstronaut, Role: "subject", Position: "lower_left", Version: 1}) || spec.Placements[1].Role != "main" || spec.Placements[1].Position != "upper_right" {
		t.Errorf("subject and main object are placed: %+v", spec.Placements)
	}
	if len(spec.OnScreenText) != 1 || spec.OnScreenText[0] != (FrameText{Text: "Góc nhìn A", MinPx: 36, Target: astBlackHole, Style: LabelStyleSign}) {
		t.Errorf("the label with its target and style, at the concept's size: %+v", spec.OnScreenText)
	}
	raw, _ := json.Marshal(spec)
	if strings.Contains(string(raw), "version") {
		t.Errorf("the asset version is not sent to rendering: %s", raw)
	}

	free := sh
	free.Composition.Subject = "con ong"
	if s, err := BuildFrameSpec("p", free, ui, assets, nil); err != nil || len(s.Placements) != 1 {
		t.Errorf("a free-name subject is not drawn: %+v %v", s, err)
	}
	missing := sh
	missing.AssetRefs = RefsOf("AST-NOPE-001")
	if _, err := BuildFrameSpec("p", missing, ui, assets, nil); err == nil {
		t.Error("an unknown asset cannot be placed")
	}

	base := SpecHash(spec)
	twin, _ := BuildFrameSpec("p", func() Shot { s := sh; s.ShotID = "SH-009"; return s }(), ui, assets, json.RawMessage(`{"k":1}`))
	if SpecHash(twin) != base {
		t.Error("two shots with the same look share a spec hash")
	}
	edits := map[string]func(*Shot, map[string]StoryboardAsset){
		"label text":    func(s *Shot, _ map[string]StoryboardAsset) { s.OnScreenText[0].Text = "Khác" },
		"label target":  func(s *Shot, _ map[string]StoryboardAsset) { s.OnScreenText[0].Target = astAstronaut },
		"label style":   func(s *Shot, _ map[string]StoryboardAsset) { s.OnScreenText[0].Style = LabelStyleCallout },
		"position":      func(s *Shot, _ map[string]StoryboardAsset) { s.Composition.SubjectPosition = "center" },
		"camera":        func(s *Shot, _ map[string]StoryboardAsset) { s.Composition.CameraView = CameraClose },
		"asset version": func(_ *Shot, a map[string]StoryboardAsset) { x := a[astBlackHole]; x.Version = 2; a[astBlackHole] = x },
		"backdrop":      func(_ *Shot, a map[string]StoryboardAsset) { x := a[astSpace]; x.Version = 3; a[astSpace] = x },
	}
	for name, edit := range edits {
		s, a := sh, map[string]StoryboardAsset{}
		s.OnScreenText = append([]ShotLabel{}, sh.OnScreenText...)
		for k, v := range assets {
			a[k] = v
		}
		edit(&s, a)
		changed, err := BuildFrameSpec("p", s, ui, a, json.RawMessage(`{"k":1}`))
		if err != nil || SpecHash(changed) == base {
			t.Errorf("%s changes the spec hash (err %v)", name, err)
		}
	}
	colour := spec
	colour.TextColor = "#000000"
	if SpecHash(colour) == base {
		t.Error("the text colour changes the spec hash")
	}
	size := spec
	bigger := spec.OnScreenText[0]
	bigger.MinPx += 4
	size.OnScreenText = []FrameText{bigger}
	if SpecHash(size) == base {
		t.Error("the min_px of a label changes the spec hash")
	}
	if kitChanged, _ := BuildFrameSpec("p", sh, ui, assets, json.RawMessage(`{"k":2}`)); SpecHash(kitChanged) == base {
		t.Error("the kit changes the spec hash")
	}

	f := DrawnFrame{FramePath: "storyboard/SH-001.png", SpecHash: base}
	if !f.Drawn() || f.Stale(base) || !f.Stale("other") || (DrawnFrame{}).Drawn() || (DrawnFrame{SpecHash: "x"}).Stale("y") {
		t.Error("a frame is stale when drawn from another spec; no image is not stale, it is missing")
	}
}

func sbShotContext(in StoryboardInput, st StoryboardState, unitID string, sh Shot) ShotContext {
	return st.ShotContextFor(in, unitID, sh)
}

func TestCheckShot(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	good := st.Units["VP-001"].Shots[0]
	if p := CheckShot(good, sbShotContext(in, st, "VP-001", good)); len(p) != 0 {
		t.Fatalf("a valid shot passes: %v", p)
	}
	cases := []struct {
		name  string
		unit  string
		edit  func(*Shot)
		stage func(*StoryboardState)
		check string
		text  string
	}{
		{"unit not in the plan", "VP-099", nil, nil, CheckShotUnit, "không có trong kế hoạch"},
		{"no script ref", "VP-001", func(s *Shot) { s.ScriptRefs = nil }, nil, CheckShotScript, "chưa phủ câu nào"},
		{"script ref of another unit", "VP-001", func(s *Shot) { s.ScriptRefs = []string{"b2.1"} }, nil, CheckShotScript, "b2.1"},
		{"unknown asset", "VP-001", func(s *Shot) { s.AssetRefs = RefsOf("AST-NOPE-001") }, nil, CheckShotAssets, "không có"},
		{"asset not approved", "VP-001", nil, func(s *StoryboardState) { s.Assets[0].Status = AssetDrawn }, CheckShotAssets, "chưa duyệt"},
		{"position outside the vocabulary", "VP-001", func(s *Shot) { s.Composition.SubjectPosition = "split_screen" }, nil, CheckShotEnum, "vị trí"},
		{"camera outside the vocabulary", "VP-001", func(s *Shot) { s.Composition.CameraView = "dutch" }, nil, CheckShotEnum, "góc máy"},
		{"no subject", "VP-001", func(s *Shot) { s.Composition.Subject = "" }, nil, CheckShotEnum, "subject"},
		{"main object without position", "VP-001", func(s *Shot) { s.Composition.MainObjectPosition = "" }, nil, CheckShotEnum, "vị trí của vật chính"},
		{"position without main object", "VP-001", func(s *Shot) { s.Composition.MainObject = "" }, nil, CheckShotEnum, "không có vật chính"},
		{"angle outside the vocabulary", "VP-001", func(s *Shot) { s.Composition.SubjectAngle = "below" }, nil, CheckShotEnum, "góc nhìn của đối tượng chính"},
		{"main object angle without main object", "VP-001", func(s *Shot) {
			s.Composition.MainObject, s.Composition.MainObjectPosition, s.Composition.MainObjectAngle = "", "", "front"
		}, nil, CheckShotEnum, "góc nhìn của vật chính nhưng không có vật chính"},
		{"subject angle not in the asset's views", "VP-001", func(s *Shot) { s.Composition.SubjectAngle = "back" }, nil, CheckShotAngle, "subject_angle «back» không có trong views của AST-ASTRONAUT-001"},
		{"main object angle not in the asset's views", "VP-001", func(s *Shot) { s.Composition.MainObjectAngle = "side" }, nil, CheckShotAngle, "main_object_angle «side»"},
		{"blank label", "VP-001", func(s *Shot) { s.OnScreenText = []ShotLabel{{Text: " ", Target: astBlackHole, Style: LabelStyleSign}} }, nil, CheckShotText, "trống"},
		{"label target not in asset refs", "VP-001", func(s *Shot) {
			s.OnScreenText = []ShotLabel{{Text: "Hố đen", Target: "AST-NOPE-001", Style: LabelStyleSign}}
		}, nil, CheckShotText, "AST-NOPE-001"},
		{"label target in asset refs but not drawn", "VP-001", func(s *Shot) {
			s.OnScreenText = []ShotLabel{{Text: "Không gian", Target: astSpace, Style: LabelStyleSign}}
		}, nil, CheckShotText, "không phải subject hay main_object"},
		{"label target no longer drawn after a layout fix", "VP-001", func(s *Shot) {
			fixed, _, err := ApplyShotFix(*s, ShotFix{
				Composition: ShotComposition{Subject: astAstronaut, SubjectPosition: "center", CameraView: CameraWide},
				AssetRefs:   s.AssetRefs,
			}, nil)
			if err != nil {
				t.Fatalf("the layout fix applies: %v", err)
			}
			*s = fixed
		}, nil, CheckShotText, astBlackHole},
		{"label style unknown", "VP-001", func(s *Shot) {
			s.OnScreenText = []ShotLabel{{Text: "Hố đen", Target: astBlackHole, Style: "banner"}}
		}, nil, CheckShotText, "banner"},
		{"no frame", "VP-001", nil, func(s *StoryboardState) { delete(s.Frames, "SH-001") }, CheckShotFrame, "chưa có ảnh khung"},
		{"stale frame", "VP-001", nil, func(s *StoryboardState) {
			s.Frames["SH-001"] = DrawnFrame{FramePath: "x.png", SpecHash: "old"}
		}, CheckShotFrame, "cũ"},
	}
	for _, c := range cases {
		s := sbState(t, in)
		if c.stage != nil {
			c.stage(&s)
		}
		sh := good
		if c.edit != nil {
			c.edit(&sh)
		}
		var found []string
		for _, p := range CheckShot(sh, sbShotContext(in, s, c.unit, sh)) {
			if p.Check == c.check {
				found = append(found, p.Detail)
			}
		}
		if !strings.Contains(strings.Join(found, "|"), c.text) {
			t.Errorf("%s: want a %s problem about %q, got %v", c.name, c.check, c.text, found)
		}
	}
	long := good
	long.OnScreenText = []ShotLabel{{Text: "một hai ba bốn năm sáu bảy tám chín mười", Target: astBlackHole, Style: LabelStyleCallout}}
	for _, p := range CheckShot(long, sbShotContext(in, st, "VP-001", long)) {
		if p.Check == CheckShotText {
			t.Errorf("a long line is wrapped when drawn, not rejected: %v", p)
		}
	}
	if got := ShotChecksBlocking(good, sbShotContext(in, st, "VP-001", good)); len(got) != 0 {
		t.Errorf("no blockers: %v", got)
	}
}

func TestStoryboardChecks_BlockingAndWarnings(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	byID := func(cs []MachineCheck) map[string]MachineCheck {
		m := map[string]MachineCheck{}
		for _, c := range cs {
			m[c.ID] = c
		}
		return m
	}
	checks := StoryboardChecks(in, st)
	if len(checks) != 13 {
		t.Fatalf("eight blocking checks and five warnings, got %d", len(checks))
	}
	for _, c := range checks {
		if !c.OK || c.Detail != "" {
			t.Errorf("a ready storyboard passes %s: %+v", c.ID, c)
		}
	}
	for _, id := range []string{CheckShotUnit, CheckShotScript, CheckShotAssets, CheckShotEnum, CheckShotAngle, CheckShotText, CheckShotFrame} {
		if !IsBlockingCheck(id) {
			t.Errorf("%s blocks", id)
		}
	}
	for _, id := range []string{CheckAssetUnused, CheckUnitCover, CheckAssetCount, CheckAssetClosestView} {
		if IsBlockingCheck(id) {
			t.Errorf("%s only warns", id)
		}
	}

	// A unit with no shot, an unused asset and an asset used by one shot warn.
	warn := sbState(t, in)
	delete(warn.Units, "VP-003")
	two := warn.Units["VP-002"]
	two.Shots[0].AssetRefs = RefsOf(astAstronaut, astBlackHole)
	one := warn.Units["VP-001"]
	one.Shots[0].AssetRefs = RefsOf(astAstronaut, astBlackHole)
	warn.Units["VP-001"], warn.Units["VP-002"] = one, two
	for unitID, u := range warn.Units {
		h, err := warn.SpecHashOf(in, unitID, u.Shots[0])
		if err != nil {
			t.Fatal(err)
		}
		warn.Frames[u.Shots[0].ShotID] = DrawnFrame{FramePath: "x.png", SpecHash: h}
	}
	warn.Assets = append(warn.Assets, StoryboardAsset{AssetID: "AST-LAB-001", Name: "Lab", Kind: AssetKindBackdrop, Tier: AssetTierBackground, Status: AssetApproved})
	warn.Assets = append(warn.Assets, StoryboardAsset{AssetID: "AST-DRAFT-001", Name: "Draft", Kind: AssetKindProp, Tier: AssetTierSupport, Status: AssetDrawn})
	m := byID(StoryboardChecks(in, warn))
	if c := m[CheckUnitCover]; c.OK || !strings.Contains(c.Detail, "VP-003") {
		t.Errorf("m-unit-cover names the unit: %+v", c)
	}
	if c := m[CheckAssetUnused]; c.OK || !strings.Contains(c.Detail, "AST-LAB-001") || strings.Contains(c.Detail, "AST-DRAFT-001") {
		t.Errorf("m-asset-unused lists approved assets no shot uses (the drawn one is not yet part of the cast): %+v", c)
	}
	if !m[CheckShotFrame].OK {
		t.Errorf("a missing unit does not break the frame check: %+v", m[CheckShotFrame])
	}

	// Blocking failures name the shot and aggregate.
	bad := sbState(t, in)
	u := bad.Units["VP-001"]
	u.Shots[0].ScriptRefs = []string{"b1.1"}
	u.Shots[0].OnScreenText = []ShotLabel{{Text: " ", Target: astBlackHole, Style: LabelStyleSign}}
	bad.Units["VP-001"] = u
	bad.Units["VP-099"] = UnitShots{Shots: []Shot{sbShot("SH-050", "b1.1")}}
	m = byID(StoryboardChecks(in, bad))
	if c := m[CheckShotScript]; c.OK || !strings.Contains(c.Detail, "VP-001: câu b1.2 chưa có shot nào phủ") {
		t.Errorf("a line no shot covers fails m-shot-script: %+v", c)
	}
	if c := m[CheckShotText]; c.OK || !strings.Contains(c.Detail, "SH-001") {
		t.Errorf("m-shot-text names the shot: %+v", c)
	}
	if c := m[CheckShotUnit]; c.OK || !strings.Contains(c.Detail, "SH-050") {
		t.Errorf("a shot of a unit the plan lacks fails m-shot-unit: %+v", c)
	}
}

func TestParseAssetsReply(t *testing.T) {
	ctx := AssetsReplyContext{
		Catalog:    sbCatalog(),
		ConceptIDs: map[string]bool{"astronaut": true, "black_hole": true},
		PlanUnits:  map[string]bool{"VP-001": true, "VP-002": true},
		Library:    map[string]string{"ILL-7": DrawKindFigure, "ILL-8": DrawKindBackdrop},
		Current:    map[string]bool{astAstronaut: true, astBlackHole: true},
		InUse:      map[string]bool{astAstronaut: true},
	}
	asset := func(extra string) string {
		return `{"same_as":"","concept_id":"astronaut","name":"Astronaut","type":"human","parent":"","tier":"hero","closest_view":"close","interactions":[{"verb":"grip","target":"","part":"tay phải"}],"views":["front","side"],"base_illustration_id":"","units":["VP-001","VP-002"]` + extra + `}`
	}
	good := `{"assets":[` + asset("") + `]}`
	fresh := ctx
	fresh.InUse = nil
	got, err := ParseAssetsReply([]byte(good), fresh)
	if err != nil || len(got) != 1 || got[0].Name != "Astronaut" || len(got[0].Units) != 2 || got[0].Units[1] != "VP-002" {
		t.Fatalf("a valid reply: %+v %v", got, err)
	}
	if got, err := ParseAssetsReply([]byte(`{"assets":[{"same_as":"AST-ASTRONAUT-001","concept_id":"","name":"Space","type":"backdrop","parent":"","tier":"background","closest_view":"wide","interactions":null,"views":["front"],"base_illustration_id":"ILL-8","units":null}]}`), ctx); err != nil || got[0].SameAs != astAstronaut || got[0].Units == nil {
		t.Errorf("a backdrop needs no concept, may keep an asset, take a library backdrop and appear in no unit: %+v %v", got, err)
	}
	r := strings.NewReplacer
	cases := map[string]string{
		"not json":                 `nope`,
		"unknown key":              `{"assets":[` + asset("") + `],"extra":1}`,
		"asset_id key":             `{"assets":[` + asset(`,"asset_id":"AST-X-001"`) + `]}`,
		"detail key":               `{"assets":[` + asset(`,"portrayal":"nhỏ bé"`) + `]}`,
		"palette key":              `{"assets":[` + asset(`,"palette_tokens":[]`) + `]}`,
		"no asset":                 `{"assets":[]}`,
		"type outside the catalog": `{"assets":[` + r(`"type":"human"`, `"type":"figure"`).Replace(asset("")) + `]}`,
		"no type":                  `{"assets":[` + r(`"type":"human",`, ``).Replace(asset("")) + `]}`,
		"kind key":                 `{"assets":[` + asset(`,"kind":"character"`) + `]}`,
		"group key":                `{"assets":[` + asset(`,"group":"character"`) + `]}`,
		"component without parent": `{"assets":[` + r(`"type":"human"`, `"type":"component"`).Replace(asset("")) + `]}`,
		"parent of no asset":       `{"assets":[` + r(`"parent":""`, `"parent":"Ghost"`).Replace(asset("")) + `]}`,
		"parent is itself":         `{"assets":[` + r(`"parent":""`, `"parent":"Astronaut"`).Replace(asset("")) + `]}`,
		"parent id not kept":       `{"assets":[` + r(`"parent":""`, `"parent":"AST-BLACKHOLE-009"`).Replace(asset("")) + `]}`,
		"bad tier":                 `{"assets":[` + r(`"tier":"hero"`, `"tier":"star"`).Replace(asset("")) + `]}`,
		"bad name":                 `{"assets":[` + r(`"name":"Astronaut"`, `"name":"astro naut"`).Replace(asset("")) + `]}`,
		"concept not in rules":     `{"assets":[` + r(`"concept_id":"astronaut"`, `"concept_id":"rocket"`).Replace(asset("")) + `]}`,
		"figure without concept":   `{"assets":[` + r(`"concept_id":"astronaut"`, `"concept_id":""`).Replace(asset("")) + `]}`,
		"unit not in the plan":     `{"assets":[` + r(`"VP-002"`, `"VP-099"`).Replace(asset("")) + `]}`,
		"unit twice":               `{"assets":[` + r(`"VP-002"`, `"VP-001"`).Replace(asset("")) + `]}`,
		"units not an array":       `{"assets":[` + r(`["VP-001","VP-002"]`, `"VP-001"`).Replace(asset("")) + `]}`,
		"base not in library":      `{"assets":[` + r(`"base_illustration_id":""`, `"base_illustration_id":"ILL-1"`).Replace(asset("")) + `]}`,
		"base of another kind":     `{"assets":[` + r(`"base_illustration_id":""`, `"base_illustration_id":"ILL-8"`).Replace(asset("")) + `]}`,
		"same_as of no asset":      `{"assets":[` + r(`"same_as":""`, `"same_as":"AST-X-009"`).Replace(asset("")) + `]}`,
		"same_as twice":            `{"assets":[` + r(`"same_as":""`, `"same_as":"AST-ASTRONAUT-001"`).Replace(asset("")) + `,` + r(`"same_as":""`, `"same_as":"AST-ASTRONAUT-001"`).Replace(asset("")) + `]}`,
		"drops an asset in use":    `{"assets":[` + r(`"concept_id":"astronaut"`, `"concept_id":"black_hole"`).Replace(r(`"same_as":""`, `"same_as":"AST-BLACKHOLE-001"`).Replace(asset(""))) + `]}`,
		"asset list not an array":  `{"assets":{}}`,
		"articulation key":         `{"assets":[` + asset(`,"articulation":[]`) + `]}`,
		"bad closest_view":         `{"assets":[` + r(`"closest_view":"close"`, `"closest_view":"macro"`).Replace(asset("")) + `]}`,
		"no closest_view":          `{"assets":[` + r(`"closest_view":"close",`, ``).Replace(asset("")) + `]}`,
		"no views":                 `{"assets":[` + r(`"views":["front","side"]`, `"views":[]`).Replace(asset("")) + `]}`,
		"view twice":               `{"assets":[` + r(`"views":["front","side"]`, `"views":["front","front"]`).Replace(asset("")) + `]}`,
		"bad view":                 `{"assets":[` + r(`"views":["front","side"]`, `"views":["front","isometric"]`).Replace(asset("")) + `]}`,
		"bad verb":                 `{"assets":[` + r(`"verb":"grip"`, `"verb":"hug"`).Replace(asset("")) + `]}`,
		"empty part":               `{"assets":[` + r(`"part":"tay phải"`, `"part":" "`).Replace(asset("")) + `]}`,
		"interaction unknown key":  `{"assets":[` + r(`"part":"tay phải"`, `"part":"tay phải","force":1`).Replace(asset("")) + `]}`,
		"target of no asset":       `{"assets":[` + r(`"target":""`, `"target":"Cup"`).Replace(asset("")) + `]}`,
		"target id not kept":       `{"assets":[` + r(`"target":""`, `"target":"AST-BLACKHOLE-001"`).Replace(asset("")) + `]}`,
		"target name twice": `{"assets":[` + r(`"target":""`, `"target":"Cup"`).Replace(asset("")) + `,` +
			r(`"name":"Astronaut"`, `"name":"Cup"`, `"interactions":[{"verb":"grip","target":"","part":"tay phải"}]`, `"interactions":[]`).Replace(asset("")) + `,` +
			r(`"name":"Astronaut"`, `"name":"Cup"`, `"interactions":[{"verb":"grip","target":"","part":"tay phải"}]`, `"interactions":[]`).Replace(asset("")) + `]}`,
	}
	for name, raw := range cases {
		_, err := ParseAssetsReply([]byte(raw), ctx)
		if !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s must be refused, got %v", name, err)
		}
	}
	if _, err := ParseAssetsReply([]byte(cases["bad verb"]), ctx); err == nil || !strings.Contains(err.Error(), "thao tác lạ «hug»") {
		t.Errorf("an unknown verb is named in Vietnamese: %v", err)
	}
	if _, err := ParseAssetsReply([]byte(cases["bad view"]), ctx); err == nil || !strings.Contains(err.Error(), "views có góc lạ «isometric»") {
		t.Errorf("an unknown view is named in Vietnamese: %v", err)
	}

	// A target is the name of another asset of the list or the id of a kept one.
	cup := r(`"name":"Astronaut"`, `"name":"Cup"`, `"type":"human"`, `"type":"everyday_object"`, `"tier":"hero"`, `"tier":"support"`,
		`"interactions":[{"verb":"grip","target":"","part":"tay phải"}]`, `"interactions":null`, `"base_illustration_id":""`, `"base_illustration_id":"ILL-7"`).Replace(asset(""))
	byName := `{"assets":[` + r(`"target":""`, `"target":"Cup"`).Replace(asset("")) + `,` + cup + `]}`
	got, err = ParseAssetsReply([]byte(byName), fresh)
	if err != nil || len(got) != 2 {
		t.Fatalf("a target naming another asset of the list: %+v %v", got, err)
	}
	if want := []AssetInteraction{{Verb: "grip", Target: "Cup", Part: "tay phải"}}; !reflect.DeepEqual(got[0].Interactions, want) || got[0].ClosestView != ShotSizeClose ||
		!reflect.DeepEqual(got[0].Views, []string{"front", "side"}) {
		t.Errorf("the breakdown is kept as written: %+v", got[0])
	}
	if got[1].Interactions == nil || len(got[1].Interactions) != 0 || got[1].Kind != AssetKindProp {
		t.Errorf("null interactions become an empty list, a prop takes a figure drawing: %+v", got[1])
	}
	byID := `{"assets":[` + r(`"target":""`, `"target":"AST-BLACKHOLE-001"`).Replace(asset("")) + `,` +
		r(`"same_as":""`, `"same_as":"AST-BLACKHOLE-001"`, `"name":"Astronaut"`, `"name":"BlackHole"`, `"concept_id":"astronaut"`, `"concept_id":"black_hole"`).Replace(asset("")) + `]}`
	if got, err := ParseAssetsReply([]byte(byID), fresh); err != nil || got[0].Interactions[0].Target != astBlackHole {
		t.Errorf("a target naming a kept asset by id: %+v %v", got, err)
	}
	// The type fixes the group and the kind; a parent is a name of the list.
	if got[1].Type != "everyday_object" || got[1].Group != "prop" {
		t.Errorf("the group and the kind come from the type: %+v", got[1])
	}
	withParent := `{"assets":[` + r(`"type":"human"`, `"type":"component"`, `"parent":""`, `"parent":"Cup"`).Replace(asset("")) + `,` + cup + `]}`
	if got, err := ParseAssetsReply([]byte(withParent), fresh); err != nil || got[0].Parent != "Cup" || got[0].Kind != AssetKindProp || got[0].Group != "prop" {
		t.Errorf("a component names its parent by name: %+v %v", got, err)
	}
	loop := `{"assets":[` + r(`"type":"human"`, `"type":"component"`, `"parent":""`, `"parent":"Cup"`).Replace(asset("")) + `,` +
		r(`"name":"Astronaut"`, `"name":"Cup"`, `"type":"human"`, `"type":"component"`, `"parent":""`, `"parent":"Astronaut"`, `"concept_id":"astronaut"`, `"concept_id":"black_hole"`).Replace(asset("")) + `]}`
	if _, err := ParseAssetsReply([]byte(loop), fresh); err == nil || !strings.Contains(err.Error(), "vòng cha con") {
		t.Errorf("two assets that are each other's parent are refused as a loop: %v", err)
	}
	if _, err := ParseAssetsReply([]byte(cases["type outside the catalog"]), ctx); err == nil || !strings.Contains(err.Error(), "type «figure» không thuộc bộ loại tài sản") {
		t.Errorf("an unknown type is named in Vietnamese: %v", err)
	}
	dropUnused := strings.Replace(good, `"same_as":""`, `"same_as":"AST-ASTRONAUT-001"`, 1)
	if _, err := ParseAssetsReply([]byte(dropUnused), ctx); err != nil {
		t.Errorf("dropping an asset no shot uses is fine: %v", err)
	}
}

func TestParseAssetDetailReply(t *testing.T) {
	palette := map[string]bool{"ink": true, "gold": true}
	rules := map[string]bool{"visual_language.shape_rules": true, "color_system.palette": true}
	plain := AssetDetailContext{Palette: palette, VisualRules: rules}
	good := `{"detail":{"portrayal":"nhỏ bé","must_not_imply":["anh hùng"],"palette_tokens":["ink"],"visual_rule_refs":["visual_language.shape_rules"],"states":[{"state_id":"idle","description":"đứng yên"}]}}`
	d, err := ParseAssetDetailReply([]byte(good), plain)
	if err != nil || d.Portrayal != "nhỏ bé" || len(d.PaletteTokens) != 1 || d.States[0].StateID != "idle" || d.VisualRuleRefs[0] != "visual_language.shape_rules" {
		t.Fatalf("a valid reply: %+v %v", d, err)
	}
	d, err = ParseAssetDetailReply([]byte(`{"detail":{"portrayal":"nền","must_not_imply":null,"palette_tokens":null,"visual_rule_refs":null,"states":[{"state_id":"idle","description":"yên"}],"articulation":null}}`), plain)
	if err != nil || d.MustNotImply == nil || d.PaletteTokens == nil || d.VisualRuleRefs == nil || d.States == nil || d.Articulation == nil {
		t.Errorf("null lists become empty ones: %+v %v", d, err)
	}
	moving := `{"detail":{"portrayal":"bàn tay","must_not_imply":[],"palette_tokens":[],"visual_rule_refs":[],"states":[{"state_id":"grip","description":"nắm cốc"}],"articulation":[{"part":"ngón cái","pivot":"gốc ngón cái"}]}}`
	d, err = ParseAssetDetailReply([]byte(moving), plain)
	if want := []AssetArticulation{{Part: "ngón cái", Pivot: "gốc ngón cái"}}; err != nil || !reflect.DeepEqual(d.Articulation, want) {
		t.Errorf("the moving parts are read: %+v %v", d, err)
	}
	cases := map[string]string{
		"ref outside the concept": strings.Replace(moving, `"visual_rule_refs":[]`, `"visual_rule_refs":["visual_language.nope"]`, 1),
		"ref twice":               strings.Replace(moving, `"visual_rule_refs":[]`, `"visual_rule_refs":["color_system.palette","color_system.palette"]`, 1),
		"state id not snake":      strings.Replace(moving, `"state_id":"grip"`, `"state_id":"Nắm"`, 1),
		"state twice":             strings.Replace(moving, `"states":[{"state_id":"grip","description":"nắm cốc"}]`, `"states":[{"state_id":"grip","description":"a"},{"state_id":"grip","description":"b"}]`, 1),
		"state without text":      strings.Replace(moving, `"description":"nắm cốc"`, `"description":" "`, 1),
		"expressions key":         strings.Replace(moving, `"states"`, `"expressions":["x"],"states"`, 1),
		"empty pivot":             strings.Replace(moving, `"gốc ngón cái"`, `" "`, 1),
		"empty part":              strings.Replace(moving, `"part":"ngón cái"`, `"part":""`, 1),
		"articulation unknown":    strings.Replace(moving, `"pivot"`, `"angle":"x","pivot"`, 1),
		"frame field views":       strings.Replace(moving, `"articulation"`, `"views":["front"],"articulation"`, 1),
		"not json":                `nope`,
		"no detail":               `{}`,
		"null detail":             `{"detail":null}`,
		"unknown key":             `{"detail":{"portrayal":"x","must_not_imply":[],"palette_tokens":[],"states":[]},"extra":1}`,
		"unknown key inside":      `{"detail":{"portrayal":"x","must_not_imply":[],"palette_tokens":[],"states":[],"tier":"hero"}}`,
		"frame field":             `{"detail":{"portrayal":"x","name":"Astro"}}`,
		"empty portrayal":         `{"detail":{"portrayal":"  ","must_not_imply":[],"palette_tokens":[],"states":[]}}`,
		"token not in palette":    `{"detail":{"portrayal":"x","must_not_imply":[],"palette_tokens":["neon"],"states":[]}}`,
		"list not an array":       `{"detail":{"portrayal":"x","must_not_imply":"a","palette_tokens":[],"states":[]}}`,
		"no state":                strings.Replace(moving, `[{"state_id":"grip","description":"nắm cốc"}]`, `[]`, 1),
		"null states":             strings.Replace(moving, `[{"state_id":"grip","description":"nắm cốc"}]`, `null`, 1),
	}
	for name, raw := range cases {
		if _, err := ParseAssetDetailReply([]byte(raw), plain); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s must be refused, got %v", name, err)
		}
	}
}

func TestParseAssetDetailReplyByType(t *testing.T) {
	device, _ := sbCatalog().Type("device")
	object, _ := sbCatalog().Type("everyday_object")
	ctx := func(at AssetType, parts ...string) AssetDetailContext {
		return AssetDetailContext{Palette: map[string]bool{}, VisualRules: map[string]bool{}, Type: &at, InteractionParts: parts}
	}
	detail := func(states, articulation string) []byte {
		return []byte(`{"detail":{"portrayal":"x","must_not_imply":[],"palette_tokens":[],"visual_rule_refs":[],"states":` + states + `,"articulation":` + articulation + `}}`)
	}
	one := `[{"state_id":"idle","description":"nghỉ"}]`
	arm := `[{"part":"lid","pivot":"bản lề"}]`
	if _, err := ParseAssetDetailReply(detail(one, arm), ctx(device, "lid")); err != nil {
		t.Errorf("a device with a state, a moving part and the part its interaction uses is read: %v", err)
	}
	for name, c := range map[string]struct {
		raw []byte
		ctx AssetDetailContext
		msg string
	}{
		"a typed asset with no state":      {detail(`[]`, arm), ctx(device, "lid"), "thiếu states"},
		"a device with no moving part":     {detail(one, `[]`), ctx(device), "thiếu articulation"},
		"an interaction part not declared": {detail(one, arm), ctx(device, "button"), "thiếu bộ phận «button»"},
		"an object with no state":          {detail(`[]`, `[]`), ctx(object), "thiếu states"},
	} {
		if _, err := ParseAssetDetailReply(c.raw, c.ctx); !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: want a read error naming %q, got %v", name, c.msg, err)
		}
	}
	if d, err := ParseAssetDetailReply(detail(`[]`, `[]`), ctx(object)); err == nil {
		t.Errorf("states are required for a typed asset, got %+v", d)
	}
	untyped := AssetDetailContext{Palette: map[string]bool{}, VisualRules: map[string]bool{}}
	if _, err := ParseAssetDetailReply(detail(`[]`, `[]`), untyped); !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), "thiếu states") {
		t.Errorf("an asset with no type still needs a state, got %v", err)
	}
	if _, err := ParseAssetDetailReply(detail(one, `[]`), untyped); err != nil {
		t.Errorf("an asset with no type needs no moving part: %v", err)
	}
}

func TestStoryboardAssetHasDetailOnlyWithAPortrayal(t *testing.T) {
	if (StoryboardAsset{}).HasDetail() || (StoryboardAsset{Portrayal: "  "}).HasDetail() || !(StoryboardAsset{Portrayal: "x"}).HasDetail() {
		t.Error("has detail means a non-blank portrayal")
	}
}

func TestParseShotsReply(t *testing.T) {
	ctx := ShotsReplyContext{
		UnitRefs:       []string{"b2.1", "b2.2"},
		ApprovedAssets: sbApproved(astAstronaut, astBlackHole),
		Typography:     Typography{Labels: Labels{MaxWords: 3}},
	}
	body := func(refs, comp, text, assets string) string {
		return `{"shots":[{"script_refs":` + refs + `,"shot_purpose":"so sánh","composition":` + comp + `,"action_summary":"hai cảnh","on_screen_text":` + text + `,"asset_refs":` + assets + `,"notes":[]}]}`
	}
	comp := `{"subject":"AST-ASTRONAUT-001","subject_position":"lower_left","main_object":"","main_object_position":"","camera_view":"wide"}`
	assets := `["AST-ASTRONAUT-001"]`
	label := `[{"text":"Góc nhìn A","target":"AST-ASTRONAUT-001","style":"sign"}]`
	got, err := ParseShotsReply([]byte(body(`["b2.1","b2.2"]`, comp, label, assets)), ctx)
	if err != nil || len(got) != 1 || got[0].ShotID != "" || got[0].Status != UnitPending || got[0].Notes == nil {
		t.Fatalf("a valid reply, shots without ids and pending: %+v %v", got, err)
	}
	if want := []ShotLabel{{Text: "Góc nhìn A", Target: astAstronaut, Style: LabelStyleSign}}; !reflect.DeepEqual(got[0].OnScreenText, want) {
		t.Errorf("the label is read with its target and style: %+v", got[0].OnScreenText)
	}
	split := `{"subject":"AST-ASTRONAUT-001","subject_position":"split_screen","main_object":"AST-BLACKHOLE-001","main_object_position":"split_screen","camera_view":"comparison"}`
	got, err = ParseShotsReply([]byte(body(`["b2.1","b2.2"]`, split, `[]`, `["AST-ASTRONAUT-001","AST-BLACKHOLE-001"]`)), ctx)
	if err != nil || got[0].Composition.SubjectPosition != "split_left" || got[0].Composition.MainObjectPosition != "split_right" {
		t.Errorf("split_screen with two objects becomes the two halves: %+v %v", got, err)
	}
	twoShots := `{"shots":[` + strings.TrimSuffix(strings.TrimPrefix(body(`["b2.1"]`, comp, `[]`, assets), `{"shots":[`), `]}`) + `,` +
		strings.TrimSuffix(strings.TrimPrefix(body(`["b2.2"]`, comp, `[]`, assets), `{"shots":[`), `]}`) + `]}`
	if got, err := ParseShotsReply([]byte(twoShots), ctx); err != nil || len(got) != 2 {
		t.Errorf("shots that together cover the unit: %+v %v", got, err)
	}
	cases := map[string]string{
		"not json":                  `nope`,
		"unknown key":               `{"shots":[],"extra":1}`,
		"shot_id key":               strings.Replace(body(`["b2.1","b2.2"]`, comp, `[]`, assets), `"script_refs"`, `"shot_id":"SH-001","script_refs"`, 1),
		"unit_id key":               strings.Replace(body(`["b2.1","b2.2"]`, comp, `[]`, assets), `"script_refs"`, `"unit_id":"VP-002","script_refs"`, 1),
		"unknown key in comp":       body(`["b2.1","b2.2"]`, strings.Replace(comp, `"camera_view"`, `"lens":"x","camera_view"`, 1), `[]`, assets),
		"no shot":                   `{"shots":[]}`,
		"no script refs":            body(`[]`, comp, `[]`, assets),
		"ref outside the unit":      body(`["b2.1","b2.2","b1.1"]`, comp, `[]`, assets),
		"line not covered":          body(`["b2.1"]`, comp, `[]`, assets),
		"asset not approved":        body(`["b2.1","b2.2"]`, comp, `[]`, `["AST-ASTRONAUT-001","AST-GHOST-001"]`),
		"bad position":              body(`["b2.1","b2.2"]`, strings.Replace(comp, "lower_left", "bottom", 1), `[]`, assets),
		"bad camera":                body(`["b2.1","b2.2"]`, strings.Replace(comp, "wide", "birdseye", 1), `[]`, assets),
		"split_screen one object":   body(`["b2.1","b2.2"]`, strings.Replace(comp, "lower_left", "split_screen", 1), `[]`, assets),
		"asset subject not in refs": body(`["b2.1","b2.2"]`, comp, `[]`, `[]`),
		"blank label text":          body(`["b2.1","b2.2"]`, comp, `[{"text":" ","target":"AST-ASTRONAUT-001","style":"sign"}]`, assets),
		"label as a plain string":   body(`["b2.1","b2.2"]`, comp, `["Góc nhìn A"]`, assets),
		"label target not in refs":  body(`["b2.1","b2.2"]`, comp, `[{"text":"Hố đen","target":"AST-BLACKHOLE-001","style":"sign"}]`, assets),
		"label target not drawn":    body(`["b2.1","b2.2"]`, comp, `[{"text":"Hố đen","target":"AST-BLACKHOLE-001","style":"sign"}]`, `["AST-ASTRONAUT-001","AST-BLACKHOLE-001"]`),
		"label style unknown":       body(`["b2.1","b2.2"]`, comp, `[{"text":"Hố đen","target":"AST-ASTRONAUT-001","style":"banner"}]`, assets),
		"label unknown key":         body(`["b2.1","b2.2"]`, comp, `[{"text":"A","target":"AST-ASTRONAUT-001","style":"sign","x":1}]`, assets),
		"no purpose":                strings.Replace(body(`["b2.1","b2.2"]`, comp, `[]`, assets), `"so sánh"`, `""`, 1),
		"angle not in the views":    body(`["b2.1","b2.2"]`, strings.Replace(comp, `"camera_view"`, `"subject_angle":"back","camera_view"`, 1), `[]`, assets),
		"angle outside the angles":  body(`["b2.1","b2.2"]`, strings.Replace(comp, `"camera_view"`, `"subject_angle":"below","camera_view"`, 1), `[]`, assets),
	}
	angled := body(`["b2.1","b2.2"]`, strings.Replace(comp, `"camera_view"`, `"subject_angle":"side","camera_view"`, 1), `[]`, assets)
	if got, err := ParseShotsReply([]byte(angled), ctx); err != nil || got[0].Composition.SubjectAngle != "side" {
		t.Errorf("an angle among the asset's views is kept: %+v %v", got, err)
	}
	for name, raw := range cases {
		if _, err := ParseShotsReply([]byte(raw), ctx); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s must be refused, got %v", name, err)
		}
	}
}

func TestMergeShots_KeepsIdsAndCreatorFieldsByPlaceAndNeverReusesNumbers(t *testing.T) {
	old := UnitShots{NextSeq: 6, Shots: []Shot{
		{ShotID: "SH-003", ShotPurpose: "cũ 1", ActionSummary: "cũ a", Status: UnitApproved, Notes: []string{"tay"}},
		{ShotID: "SH-004", ShotPurpose: "cũ 2", Status: UnitApproved},
		{ShotID: "SH-005", ShotPurpose: "cũ 3", Status: UnitApproved},
	}}
	fresh := func(n int) []Shot {
		out := make([]Shot, n)
		for i := range out {
			out[i] = Shot{ShotPurpose: "mới", ActionSummary: "mới", Status: UnitPending}
		}
		return out
	}
	fields := []string{"SH-003.shot_purpose", "SH-003.notes", "SH-004.bogus", "SH-009.notes"}
	got, kept, err := MergeShots(fresh(4), old, fields, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Shots) != 4 || got.Shots[0].ShotID != "SH-003" || got.Shots[2].ShotID != "SH-005" || got.Shots[3].ShotID != "SH-006" || got.NextSeq != 7 {
		t.Errorf("the n-th shot keeps the n-th id, extra ones take the next numbers: %+v", got)
	}
	if got.Shots[0].ShotPurpose != "cũ 1" || got.Shots[0].ActionSummary != "mới" || len(got.Shots[0].Notes) != 1 || got.Shots[1].ShotPurpose != "mới" {
		t.Errorf("only the Creator's fields stand: %+v", got.Shots[:2])
	}
	if strings.Join(kept, ",") != "SH-003.shot_purpose,SH-003.notes" {
		t.Errorf("kept fields: %v", kept)
	}
	for _, sh := range got.Shots {
		if sh.Status != UnitPending {
			t.Errorf("every shot goes back to review: %+v", sh)
		}
	}
	shrunk, _, err := MergeShots(fresh(2), old, nil, 6)
	if err != nil || len(shrunk.Shots) != 2 || shrunk.NextSeq != 6 {
		t.Errorf("fewer shots drop the last ones and the counter holds: %+v %v", shrunk, err)
	}
	if again, _, _ := MergeShots(fresh(4), UnitShots{Shots: shrunk.Shots, NextSeq: shrunk.NextSeq}, nil, shrunk.NextSeq); again.Shots[2].ShotID != "SH-006" {
		t.Errorf("a dropped number is not given again: %+v", again.Shots)
	}
	if _, _, err := MergeShots(fresh(1), old, []string{"SH-005.notes"}, 6); !errors.Is(err, ErrUnreadableReply) {
		t.Errorf("dropping a shot the Creator edited is refused: %v", err)
	}
	if first, _, err := MergeShots(fresh(2), UnitShots{}, nil, 0); err != nil || first.Shots[0].ShotID != "SH-001" || first.Shots[1].ShotID != "SH-002" || first.NextSeq != 3 {
		t.Errorf("a first write numbers from the counter: %+v %v", first, err)
	}
}

func TestParseStoryboardReviewReply(t *testing.T) {
	shots := map[string]bool{"SH-001": true}
	units := map[string]bool{"VP-001": true}
	assets := map[string]bool{astAstronaut: true}
	item := func(key, field string) string {
		return `{"findings":[{"group":"clarity","unit_key":"` + key + `","field":"` + field + `","text":"vấn đề","detail":"d","fix":"","same_as":""}],"notes":["ổn"]}`
	}
	for _, ok := range [][2]string{{"SH-001", "shot_purpose"}, {"SH-001", "composition"}, {"SH-001", ""}, {"VP-001", ""}, {astAstronaut, "portrayal"}} {
		if r, err := ParseStoryboardReviewReply([]byte(item(ok[0], ok[1])), ReviewState{}, shots, units, assets); err != nil || len(r.Findings) != 1 {
			t.Errorf("%v must be accepted: %v", ok, err)
		}
	}
	for _, bad := range [][2]string{{"SH-009", ""}, {"MOTIF-01", ""}, {"SH-001", "portrayal"}, {astAstronaut, "action_summary"}, {"VP-001", "notes"}} {
		if _, err := ParseStoryboardReviewReply([]byte(item(bad[0], bad[1])), ReviewState{}, shots, units, assets); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%v must be refused: %v", bad, err)
		}
	}
	badGroup := strings.Replace(item("SH-001", ""), "clarity", "style", 1)
	if _, err := ParseStoryboardReviewReply([]byte(badGroup), ReviewState{}, shots, units, assets); !errors.Is(err, ErrUnreadableReply) {
		t.Errorf("a group outside the four: %v", err)
	}
}

func TestStoryboardLockBlockersAndDocument(t *testing.T) {
	in := sbInput(t, nil)
	at := time.Unix(1_700_000_000, 0).UTC()
	st := sbState(t, in)
	if b := StoryboardLockBlockers(in, st); len(b) != 0 {
		t.Fatalf("a ready storyboard has no blocker: %v", b)
	}
	cases := []struct {
		name string
		edit func(*StoryboardInput, *StoryboardState)
		want string
	}{
		{"outdated steps", func(i *StoryboardInput, _ *StoryboardState) { i.Outdated = []string{"kịch bản đổi"} }, "đã cũ"},
		{"asset not approved", func(_ *StoryboardInput, s *StoryboardState) { s.Assets[2].Status = AssetDrawn }, "1 tài sản chưa duyệt (" + astSpace + ")"},
		{"unit without shot", func(_ *StoryboardInput, s *StoryboardState) { delete(s.Units, "VP-003") }, "1 unit chưa có shot (VP-003)"},
		{"shot not approved", func(_ *StoryboardInput, s *StoryboardState) { u := s.Units["VP-002"]; u.Shots[0].Status = UnitPending }, "1 shot chưa duyệt (SH-002)"},
		{"frame stale", func(_ *StoryboardInput, s *StoryboardState) {
			s.Frames["SH-003"] = DrawnFrame{FramePath: "x.png", SpecHash: "old"}
		}, "ảnh khung cũ"},
		{"frame missing", func(_ *StoryboardInput, s *StoryboardState) { delete(s.Frames, "SH-001") }, "chưa có ảnh khung"},
		{"warning not accepted", func(_ *StoryboardInput, s *StoryboardState) {
			s.Assets = append(s.Assets, StoryboardAsset{AssetID: "AST-LAB-001", Kind: AssetKindBackdrop, Tier: AssetTierBackground, Status: AssetApproved})
		}, "1 mục chưa đạt (AST-LAB-001)"},
	}
	for _, c := range cases {
		i, s := sbInput(t, nil), sbState(t, in)
		c.edit(&i, &s)
		b := strings.Join(StoryboardLockBlockers(i, s), "|")
		if !strings.Contains(b, c.want) {
			t.Errorf("%s: want a blocker %q, got %q", c.name, c.want, b)
		}
		if _, err := BuildStoryboardDocument("p", 1, at, i, s); !errors.Is(err, ErrLockNotReady) {
			t.Errorf("%s: cannot lock, got %v", c.name, err)
		}
	}

	// The AI review only warns: never reviewed or a finding open still locks.
	unreviewed := sbState(t, in)
	unreviewed.Review.Rounds = 0
	unreviewed.Review.Findings = []Finding{{ID: "f1", State: FindingOpen}}
	if b := StoryboardLockBlockers(in, unreviewed); len(b) != 0 {
		t.Errorf("the AI review does not block: %v", b)
	}
	if w := strings.Join(StoryboardLockWarnings(in, unreviewed), "|"); w != "AI chưa rà soát storyboard này.|Còn 1 vấn đề rà soát chưa xử lý." {
		t.Errorf("warnings %q", w)
	}
	if _, err := BuildStoryboardDocument("p", 1, at, in, unreviewed); err != nil {
		t.Errorf("an unreviewed storyboard locks: %v", err)
	}
	if w := StoryboardLockWarnings(in, st); len(w) != 0 {
		t.Errorf("a reviewed storyboard has no warning: %v", w)
	}

	// An accepted warning does not block; an accepted blocking check still does.
	warn := sbState(t, in)
	warn.Assets = append(warn.Assets, StoryboardAsset{AssetID: "AST-LAB-001", Name: "Lab", Kind: AssetKindBackdrop, Tier: AssetTierBackground, Status: AssetApproved})
	var unused MachineCheck
	for _, c := range StoryboardChecks(in, warn) {
		if c.ID == CheckAssetUnused {
			unused = c
		}
	}
	warn.Review.Checks[CheckAssetUnused] = CheckDecision{Why: "để dành", Fingerprint: Fingerprint(unused.Detail)}
	if b := StoryboardLockBlockers(in, warn); len(b) != 0 {
		t.Errorf("an accepted warning lets the storyboard lock: %v", b)
	}
	stale := sbState(t, in)
	delete(stale.Frames, "SH-001")
	stale.Review.Checks[CheckShotFrame] = CheckDecision{Why: "kệ", Fingerprint: Fingerprint("SH-001 chưa có ảnh khung")}
	if b := StoryboardLockBlockers(in, stale); len(b) == 0 {
		t.Error("a blocking check cannot be accepted")
	}

	doc, err := BuildStoryboardDocument("p", 2, at, in, func() StoryboardState {
		s := sbState(t, in)
		s.Review.Notes = []string{"liền mạch"}
		s.Review.Findings = []Finding{{ID: "f1", Group: "clarity", Text: "chữ dài", State: FindingFixed}}
		// Shot ids out of order inside a unit sort by number; units keep sequence order.
		s.Units["VP-002"] = UnitShots{Shots: []Shot{sbShot("SH-020", "b2.1"), sbShot("SH-010", "b2.1")}}
		for _, id := range []string{"SH-020", "SH-010"} {
			s.Frames[id] = s.Frames["SH-002"]
		}
		return s
	}())
	if err != nil {
		t.Fatal(err)
	}
	if doc.DocumentID != "storyboard-v2" || doc.Status != "locked" || doc.Version != 2 || doc.SchemaVersion != StoryboardSchemaVersion ||
		doc.SourceVersions != (StoryboardSourceVersions{Script: 2, VisualConcept: 1, VisualPlan: 1, VisualSequence: 1}) {
		t.Errorf("ids, status and sources: %+v", doc)
	}
	var order []string
	for _, sh := range doc.Shots {
		order = append(order, sh.ShotID+"@"+sh.UnitID+"/"+sh.BeatID)
	}
	if strings.Join(order, " ") != "SH-001@VP-001/b1 SH-010@VP-002/b2 SH-020@VP-002/b2 SH-003@VP-003/b2" {
		t.Errorf("shots follow the sequence, then shot number: %v", order)
	}
	if doc.Shots[0].FramePath != "storyboard/v2/SH-001.png" || len(doc.Assets) != 3 || doc.Assets[0].PreviewPath == "" {
		t.Errorf("frame path of the version and assets: %+v %+v", doc.Shots[0], doc.Assets)
	}
	if len(doc.Notes) != 1 || len(doc.Review.Comments) != 1 || doc.Review.Comments[0].Decision != FindingFixed {
		t.Errorf("review notes and comments: %+v", doc)
	}
	raw, err := json.Marshal(doc)
	// A backdrop_layout of null is how an asset with no layout is written.
	if err != nil || strings.Contains(strings.ReplaceAll(string(raw), `"backdrop_layout":null`, ""), "null") {
		t.Errorf("no null in the document but an empty backdrop_layout: %s %v", raw, err)
	}

	// Locking twice without a change is nothing to lock; any change is one.
	same, _ := BuildStoryboardDocument("p", 1, at, in, st)
	next, _ := BuildStoryboardDocument("p", 2, at.Add(time.Hour), in, st)
	if !SameStoryboardContent(same, next) {
		t.Error("the same storyboard in another version is the same content")
	}
	changed := sbState(t, in)
	u := changed.Units["VP-001"]
	u.Shots[0].ShotPurpose = "đổi"
	changed.Units["VP-001"] = u
	diff, _ := BuildStoryboardDocument("p", 2, at, in, changed)
	if SameStoryboardContent(same, diff) {
		t.Error("an edited shot is a change")
	}
	redrawn := sbState(t, in)
	redrawn.Assets[0].PreviewPath = "storyboard/assets/a/v2.png"
	diff, _ = BuildStoryboardDocument("p", 2, at, in, redrawn)
	if SameStoryboardContent(same, diff) {
		t.Error("a redrawn asset is a change")
	}
}

func TestStoryboardPromptsShipWithTheOtherSteps(t *testing.T) {
	ps := SystemPrompts()
	if len(ps) != 29 {
		t.Fatalf("%d prompts", len(ps))
	}
	want := map[string][]string{
		PromptRoleStoryboardAssets:      {"brief", "representation", "plan", "motifs", "library", "asset_types", "current_assets", "creator_fields", "note"},
		PromptRoleStoryboardAssetDetail: {"brief", "asset", "type_requirements", "concept", "palette", "visual_rules", "units", "other_assets", "current", "creator_fields", "note"},
		PromptRoleStoryboardUnit: {"brief", "composition_rules", "typography", "journey", "beat", "unit", "sequence_item", "assets", "positions",
			"camera_views", "prev_shots", "current_shots", "creator_fields", "note"},
		PromptRoleStoryboardReview:  {"brief", "composition_rules", "do_not_use", "plan", "sequence", "assets", "shots", "checks", "previous_findings", "scope", "note"},
		PromptRoleStoryboardShotFix: {"shot", "frame_error", "problems", "assets", "positions", "camera_views", "note"},
	}
	if PromptRoleStoryboardAssets != "storyboard_assets" || PromptRoleStoryboardAssetDetail != "storyboard_asset_detail" || PromptRoleStoryboardUnit != "storyboard_unit" || PromptRoleStoryboardShotFix != "storyboard_shot_fix" || PromptRoleStoryboardReview != "storyboard_review" {
		t.Error("role names")
	}
	vars := regexp.MustCompile(`\{\{([a-z_]+)\}\}`)
	for i, role := range []string{PromptRoleStoryboardAssets, PromptRoleStoryboardAssetDetail, PromptRoleStoryboardUnit, PromptRoleStoryboardShotFix, PromptRoleStoryboardReview} {
		p := ps[15+i]
		if p.Role != role || p.Name != SystemPromptName || !strings.Contains(p.TemplateText, "```json") {
			t.Fatalf("%d: %s is not shipped as written", 15+i, p.Role)
		}
		got := map[string]bool{}
		for _, m := range vars.FindAllStringSubmatch(p.TemplateText, -1) {
			got[m[1]] = true
		}
		if len(got) != len(want[role]) {
			t.Errorf("%s fills %v, want %v", role, got, want[role])
		}
		for _, v := range want[role] {
			if !got[v] {
				t.Errorf("%s lacks the variable {{%s}}", role, v)
			}
		}
	}
}

func TestAppendGroupedNamesThreeIdsAndCount(t *testing.T) {
	ids := make([]string, 67)
	for i := range ids {
		ids[i] = fmt.Sprintf("VP-%03d", i+1)
	}
	cases := []struct {
		name  string
		what  string
		noun  string
		items []string
		want  []string
	}{
		{"67 units without shot", "unit chưa có shot", "unit", ids, []string{"67 unit chưa có shot (VP-001, VP-002, VP-003 và 64 unit khác)"}},
		{"three shots", "shot chưa duyệt", "shot", ids[:3], []string{"3 shot chưa duyệt (VP-001, VP-002, VP-003)"}},
		{"67 assets", "tài sản chưa duyệt", "tài sản", ids, []string{"67 tài sản chưa duyệt (VP-001, VP-002, VP-003 và 64 tài sản khác)"}},
		{"check items", "Mỗi shot có ảnh khung", "mục", ids, []string{"Mỗi shot có ảnh khung: 67 mục chưa đạt (VP-001, VP-002, VP-003 và 64 mục khác)"}},
		{"none", "shot chưa duyệt", "shot", nil, nil},
	}
	for _, c := range cases {
		got := appendGrouped(nil, c.what, c.noun, c.items)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestStoryboardLockBlockersGroupManyUnitsWithoutShots(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	for _, id := range in.UnitIDs() {
		delete(st.Units, id)
	}
	b := StoryboardLockBlockers(in, st)
	n := 0
	for _, m := range b {
		if strings.HasPrefix(m, "Unit ") {
			t.Errorf("one blocker per unit: %q", m)
		}
		if strings.Contains(m, "unit chưa có shot") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("want exactly one grouped no-shot blocker, got %d in %q", n, b)
	}
	if len(b) > 8 {
		t.Errorf("blockers list must stay short, got %d: %q", len(b), b)
	}
}

func TestCompositionProblems_SubjectAndMainShareAPosition(t *testing.T) {
	c := ShotComposition{Subject: astAstronaut, SubjectPosition: "center_left", MainObject: astBlackHole,
		MainObjectPosition: "center_left", CameraView: "medium"}
	bad := compositionProblems(c)
	if len(bad) != 1 || !strings.Contains(bad[0], "cùng một vị trí") {
		t.Fatalf("want one same-position problem, got %v", bad)
	}
	c.MainObjectPosition = "center_right"
	if bad := compositionProblems(c); len(bad) != 0 {
		t.Fatalf("distinct positions must pass, got %v", bad)
	}
}

func TestPlacedShotSize(t *testing.T) {
	for _, c := range []struct{ camera, tier, want string }{
		{CameraWide, AssetTierHero, ShotSizeWide},
		{CameraWide, AssetTierSupport, ShotSizeExtremeWide},
		{CameraMedium, AssetTierHero, ShotSizeMedium},
		{CameraMedium, AssetTierBackground, ShotSizeWide},
		{CameraClose, AssetTierHero, ShotSizeClose},
		{CameraClose, AssetTierSupport, ShotSizeMedium},
		{CameraComparison, AssetTierHero, ShotSizeMedium},
		{CameraComparison, AssetTierBackground, ShotSizeWide},
		{"dutch", AssetTierHero, ""},
	} {
		if got := PlacedShotSize(c.camera, c.tier); got != c.want {
			t.Errorf("%s × %s: want %q, got %q", c.camera, c.tier, c.want, got)
		}
	}
}

// sbRedraw records a frame drawn from the current spec of every shot of st.
func sbRedraw(t *testing.T, in StoryboardInput, st StoryboardState) {
	t.Helper()
	for unitID, u := range st.Units {
		for _, sh := range u.Shots {
			h, err := st.SpecHashOf(in, unitID, sh)
			if err != nil {
				t.Fatal(err)
			}
			st.Frames[sh.ShotID] = DrawnFrame{FramePath: "storyboard/" + sh.ShotID + ".png", SpecHash: h}
		}
	}
}

func TestShotWarnings_AnAssetBroughtCloserThanItsClosestViewWarnsWithoutBlocking(t *testing.T) {
	in := sbInput(t, nil)
	st := sbState(t, in)
	st.Assets[0].ClosestView = ShotSizeWide // the hero astronaut
	u := st.Units["VP-001"]
	u.Shots[0].Composition.CameraView = CameraClose
	st.Units["VP-001"] = u
	sbRedraw(t, in, st)
	sh := st.Units["VP-001"].Shots[0]
	ctx := sbShotContext(in, st, "VP-001", sh)

	warns := ShotWarnings(sh, ctx)
	if len(warns) != 1 || warns[0].Check != CheckAssetClosestView || !strings.Contains(warns[0].Detail, "SH-001 đưa AST-ASTRONAUT-001 (hero) vào cỡ close, gần hơn cỡ cảnh gần nhất wide") {
		t.Fatalf("a close shot of a hero whose closest view is wide warns once (the support black hole steps out to medium, its own closest view): %+v", warns)
	}
	if p := CheckShot(sh, ctx); len(p) != 0 {
		t.Errorf("the warning is not a shot problem: %+v", p)
	}
	if got := ShotChecksBlocking(sh, ctx); len(got) != 0 {
		t.Errorf("the warning does not block approving the shot: %v", got)
	}
	var check MachineCheck
	for _, c := range StoryboardChecks(in, st) {
		if c.ID == CheckAssetClosestView {
			check = c
		}
	}
	if check.OK || !strings.Contains(check.Detail, "SH-001") || IsBlockingCheck(check.ID) {
		t.Errorf("the storyboard checks carry the warning as a non-blocking check: %+v", check)
	}
	if got := StoryboardLockBlockers(in, st); len(got) != 0 {
		t.Errorf("the warning does not block locking: %v", got)
	}

	st.Assets[1].ClosestView = ShotSizeWide // the support black hole
	if warns := ShotWarnings(sh, sbShotContext(in, st, "VP-001", sh)); len(warns) != 2 || !strings.Contains(warns[1].Detail, "AST-BLACKHOLE-001 (support) vào cỡ medium") {
		t.Errorf("a support asset steps one size out before comparing: %+v", warns)
	}
	sh.Composition.CameraView = CameraWide
	if warns := ShotWarnings(sh, sbShotContext(in, st, "VP-001", sh)); len(warns) != 0 {
		t.Errorf("a shot at or farther than the closest view does not warn: %+v", warns)
	}
	sh.Composition.CameraView = CameraClose
	sh.AssetRefs = RefsOf(astSpace)
	sh.Composition.Subject, sh.Composition.MainObject, sh.Composition.MainObjectPosition = astSpace, "", ""
	sh.OnScreenText = nil
	st.Assets[2].ClosestView = ShotSizeExtremeWide
	if warns := ShotWarnings(sh, sbShotContext(in, st, "VP-001", sh)); len(warns) != 0 {
		t.Errorf("a backdrop is not placed, so it does not warn: %+v", warns)
	}
}

func TestBuildFrameSpec_SendsTheAngleTheShotNames(t *testing.T) {
	in := sbInput(t, nil)
	ui, _ := in.Unit("VP-001")
	assets := sbApproved(astAstronaut, astBlackHole, astSpace)
	sh := sbShot("SH-001", "b1.1")
	plain, err := BuildFrameSpec("p", sh, ui, assets, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(plain)
	if strings.Contains(string(raw), `"angle"`) {
		t.Errorf("a placement with no angle sends none, rendering draws the first view: %s", raw)
	}
	sh.Composition.SubjectAngle = "side"
	angled, err := BuildFrameSpec("p", sh, ui, assets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if angled.Placements[0].Angle != "side" || angled.Placements[1].Angle != "" {
		t.Errorf("the subject is drawn from its angle: %+v", angled.Placements)
	}
	if SpecHash(plain) == SpecHash(angled) {
		t.Error("the angle changes the spec hash")
	}
}

func TestShotCompositionAnglesRoundTrip(t *testing.T) {
	sh := sbShot("SH-001", "b1.1")
	raw, _ := json.Marshal(sh)
	if strings.Contains(string(raw), "angle") {
		t.Errorf("a shot with no angle stores none: %s", raw)
	}
	sh.Composition.SubjectAngle, sh.Composition.MainObjectAngle = "side", "front"
	raw, _ = json.Marshal(sh)
	back, err := DecodeShot(raw)
	if err != nil || back.Composition.SubjectAngle != "side" || back.Composition.MainObjectAngle != "front" {
		t.Errorf("both angles are stored and read back: %+v %v", back.Composition, err)
	}
}

func TestResolveInteractionTargets(t *testing.T) {
	got, err := ResolveInteractionTargets([]AssetInteraction{
		{Verb: "grip", Target: "Cup", Part: "ngón cái"}, {Verb: "point", Target: "", Part: "ngón trỏ"}, {Verb: "push", Target: astBlackHole, Part: "lòng bàn tay"},
	}, map[string]string{"Cup": "AST-CUP-001"})
	want := []AssetInteraction{{Verb: "grip", Target: "AST-CUP-001", Part: "ngón cái"}, {Verb: "point", Target: "", Part: "ngón trỏ"}, {Verb: "push", Target: astBlackHole, Part: "lòng bàn tay"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("names become asset ids, ids and empty targets stay: %+v %v", got, err)
	}
	if _, err := ResolveInteractionTargets([]AssetInteraction{{Verb: "grip", Target: "Ghost", Part: "tay"}}, map[string]string{}); err == nil {
		t.Error("a name with no id is an error")
	}
}

func TestStoryboardAssetBreakdown(t *testing.T) {
	a := StoryboardAsset{ClosestView: ShotSizeClose, Views: []string{"three_quarter", "front"},
		Interactions: []AssetInteraction{{Verb: "grip", Target: "AST-CUP-001", Part: "ngón cái"}, {Verb: "point", Part: "ngón trỏ"}},
		Articulation: []AssetArticulation{{Part: "ngón cái", Pivot: "gốc ngón cái"}}}
	if a.DefaultAngle() != "three_quarter" || (StoryboardAsset{}).DefaultAngle() != "" {
		t.Error("the default angle is the first view")
	}
	want := "cỡ cảnh gần nhất: close · góc: three_quarter, front · thao tác: grip → AST-CUP-001 (ngón cái) | point → — (ngón trỏ) · bộ phận cử động: ngón cái @ gốc ngón cái"
	if got := a.BreakdownLine(); got != want {
		t.Errorf("breakdown line:\n got %s\nwant %s", got, want)
	}
	if got := (StoryboardAsset{}).BreakdownLine(); got != "cỡ cảnh gần nhất: — · góc: — · thao tác: — · bộ phận cử động: —" {
		t.Errorf("an empty breakdown: %s", got)
	}
	if DrawKind(AssetKindBackdrop) != DrawKindBackdrop || DrawKind(AssetKindCharacter) != DrawKindFigure || DrawKind(AssetKindProp) != DrawKindFigure || DrawKind(AssetKindGraphic) != DrawKindFigure {
		t.Error("a backdrop is drawn as a backdrop, every other kind as a figure")
	}
}
