package domain

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func apSources() AssetProductionSources {
	return AssetProductionSources{
		Manifest: AssetManifest{Version: 2, Assets: []ManifestAsset{
			{AssetID: "AST-OBS-001", Name: "Observer", Type: "human_figure", PaletteTokens: []string{"ink", "skin"}, Anchor: "bottom_center", Facing: "right",
				Parts:  []ManifestPart{{Name: "body"}, {Name: "arm_left"}},
				States: []ManifestState{{StateID: "idle", UsedByShots: []string{"SH-001"}}, {StateID: "wave"}},
				Render: ManifestRender{CodeVersion: 2}},
			{AssetID: "AST-BH-001", Name: "BlackHole", Type: "object", PaletteTokens: []string{"ink"}, Anchor: "center", Facing: "none",
				Parts: []ManifestPart{{Name: "disk"}}, Render: ManifestRender{CodeVersion: 1}},
		}},
		Motion: MotionSpec{Shots: []MotionShot{
			{ShotID: "SH-001"},
			{ShotID: "SH-002", Actions: []MotionAction{{ActionID: "ACT-004", TargetAssetID: "AST-OBS-001", Part: "arm_left", ToState: "point"}}},
			{ShotID: "SH-003", Actions: []MotionAction{{ActionID: "ACT-005", TargetAssetID: "AST-OBS-001", ToState: "idle"}}},
		}},
		Concept: Document{Version: 1, ColorSystem: ColorSystem{Palette: []Swatch{{Token: "ink"}, {Token: "skin"}}}},
		Storyboard: StoryboardDocument{Shots: []DocumentShot{
			{ShotID: "SH-001", AssetRefs: []AssetRef{{AssetID: "AST-OBS-001", State: "idle"}}},
			{ShotID: "SH-002"},
			{ShotID: "SH-003", AssetRefs: []AssetRef{{AssetID: "AST-OBS-001", State: "surprised"}, {AssetID: "AST-BH-001"}}},
		}},
	}
}

func apOK(id string, version int) ProductionCheckResult {
	return ProductionCheckResult{AssetID: id, Found: true, Version: version, AssetStatus: RenderAssetApproved, CodeStatus: "ok"}
}

func apBuild() AssetProductionBuild {
	refs := AssetProductionSourceVersions{AssetManifest: 2, MotionSpec: 2, VisualConcept: 1, Storyboard: 3, AnimaticReview: 1}
	at := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	return AssetProductionBuild{ProjectID: "p1", Version: 1, Sources: apSources(), Pinned: refs, Latest: refs,
		Results: map[string]ProductionCheckResult{"AST-OBS-001": apOK("AST-OBS-001", 2), "AST-BH-001": apOK("AST-BH-001", 1)},
		Completions: map[string]*AssetCompletion{
			"AST-OBS-001": {Version: 2, CompletedAt: at}, "AST-BH-001": {Version: 1, CompletedAt: at}}}
}

func apTexts(checks []AssetProductionCheck, code string) []string {
	out := []string{}
	for _, c := range checks {
		if c.Code == code {
			out = append(out, c.Text)
		}
	}
	return out
}

func apOnly(t *testing.T, checks []AssetProductionCheck, code string, want ...string) {
	t.Helper()
	if got := apTexts(checks, code); !(len(got) == 0 && len(want) == 0) && !reflect.DeepEqual(got, want) {
		t.Fatalf("%s texts = %q, want %q (all: %+v)", code, got, want, checks)
	}
}

func TestAssetProductionCleanBuildHasNoFindings(t *testing.T) {
	doc, checks := BuildAssetProduction(apBuild())
	if len(checks) != 0 {
		t.Fatalf("clean build reported findings: %+v", checks)
	}
	if doc.DocumentID != "asset-production-v1" || doc.Status != AssetProductionInProgress || doc.SchemaVersion != "1.0" {
		t.Fatalf("document head wrong: %+v", doc)
	}
	a := doc.Assets[0]
	if a.AssetID != "AST-OBS-001" || a.Format != "tsx" || a.FilePath != "" || a.Version != 2 ||
		!reflect.DeepEqual(a.Layers, []string{"body", "arm_left"}) || !reflect.DeepEqual(a.States, []string{"idle", "wave"}) {
		t.Fatalf("asset fields wrong: %+v", a)
	}
	if a.Status != AssetCompleted || a.Checks != (AssetChecks{AssetCheckPassed, AssetCheckPassed, AssetCheckPassed}) {
		t.Fatalf("completed asset status/checks wrong: %+v", a)
	}
}

func TestAssetProductionUsedInFollowsShotOrder(t *testing.T) {
	src := apSources()
	if got := src.UsedIn("AST-OBS-001"); !reflect.DeepEqual(got, []string{"SH-001", "SH-002", "SH-003"}) {
		t.Fatalf("used_in = %v", got)
	}
	src.Motion.Shots = append(src.Motion.Shots, MotionShot{ShotID: "SH-009", Actions: []MotionAction{{TargetAssetID: "AST-BH-001"}}})
	if got := src.UsedIn("AST-BH-001"); !reflect.DeepEqual(got, []string{"SH-003", "SH-009"}) {
		t.Fatalf("used_in with motion-only shot = %v", got)
	}
}

func TestProductionCheckRequestsCollectPartsAndStates(t *testing.T) {
	got := ProductionCheckRequests(apSources())
	want := []ProductionCheckRequest{
		{AssetID: "AST-OBS-001", Parts: []string{"body", "arm_left"}, States: []string{"idle", "wave", "point", "surprised"}},
		{AssetID: "AST-BH-001", Parts: []string{"disk"}, States: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requests = %+v, want %+v", got, want)
	}
}

func TestAPInputStale(t *testing.T) {
	in := apBuild()
	in.Latest.MotionSpec = 3
	in.Latest.Storyboard = 9
	_, checks := BuildAssetProduction(in)
	apOnly(t, checks, APInputStale, "motion-spec.json đã có v3, bước này đang dùng v2. Bấm “Dùng v3”.")
}

func TestAPMissing(t *testing.T) {
	in := apBuild()
	in.Results["AST-OBS-001"] = ProductionCheckResult{AssetID: "AST-OBS-001"}
	r := apOK("AST-BH-001", 0)
	r.CodeStatus = RenderCodeNotDrawn
	in.Results["AST-BH-001"] = r
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APMissing, "AST-OBS-001 không còn ở bước 11.", "AST-BH-001 chưa có code.")
	apOnly(t, checks, APVersion)
	b := doc.Assets[1]
	if b.Status != AssetNeedsFix || b.Checks.AnimationReady != AssetCheckFailed || b.Checks.LayerStructure != AssetCheckPending {
		t.Fatalf("missing code asset status/checks wrong: %+v", b)
	}
	delete(in.Results, "AST-OBS-001")
	_, checks = BuildAssetProduction(in)
	if len(apTexts(checks, APMissing)) != 2 {
		t.Fatalf("an asset rendering did not answer about must be missing: %+v", checks)
	}
}

func TestAPVersion(t *testing.T) {
	in := apBuild()
	in.Results["AST-OBS-001"] = apOK("AST-OBS-001", 3)
	r := apOK("AST-BH-001", 1)
	r.AssetStatus = "drawn"
	in.Results["AST-BH-001"] = r
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APVersion,
		"AST-OBS-001 · đang là v3, asset-manifest v2 chốt ở v2. Chốt lại bước 12 (rồi 13, 14).",
		"AST-BH-001 · đã sửa ở bước 11, chưa duyệt lại.")
	if doc.Assets[0].Checks.AnimationReady != AssetCheckFailed || doc.Assets[0].Status != AssetNeedsFix {
		t.Fatalf("version error must fail animation_ready: %+v", doc.Assets[0])
	}
}

func TestAPStyle(t *testing.T) {
	in := apBuild()
	r := apOK("AST-BH-001", 1)
	r.StyleErrors = []string{"dùng màu hex #ff0000 ngoài PALETTE."}
	r.CodeStatus = "has_errors"
	in.Results["AST-BH-001"] = r
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APStyle, "AST-BH-001 · dùng màu hex #ff0000 ngoài PALETTE.")
	if doc.Assets[1].Checks.VisualConcept != AssetCheckFailed {
		t.Fatalf("style error must fail visual_concept: %+v", doc.Assets[1])
	}
}

func TestAPPalette(t *testing.T) {
	in := apBuild()
	in.Sources.Manifest.Assets[1].PaletteTokens = []string{"ink", "glow"}
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APPalette, "AST-BH-001 · màu “glow” không có trong bảng màu visual-concept v1.")
	if doc.Assets[1].Checks.VisualConcept != AssetCheckFailed || doc.Assets[0].Checks.VisualConcept != AssetCheckPassed {
		t.Fatalf("palette check boxes wrong: %+v", doc.Assets)
	}
}

func TestAPPart(t *testing.T) {
	in := apBuild()
	r := apOK("AST-OBS-001", 2)
	r.PartsMissing = []string{"arm_left", "body"}
	in.Results["AST-OBS-001"] = r
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APPart,
		"AST-OBS-001 · code thiếu Part “arm_left” (manifest có; ACT-004 ở SH-002 cần).",
		"AST-OBS-001 · code thiếu Part “body”.")
	if doc.Assets[0].Checks.LayerStructure != AssetCheckFailed || doc.Assets[0].Checks.AnimationReady != AssetCheckPassed {
		t.Fatalf("part error boxes wrong: %+v", doc.Assets[0].Checks)
	}
}

func TestAPState(t *testing.T) {
	in := apBuild()
	r := apOK("AST-OBS-001", 2)
	r.StatesMissing = []string{"surprised", "point", "idle", "wave"}
	in.Results["AST-OBS-001"] = r
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APState,
		"AST-OBS-001 · code thiếu state “surprised” (SH-003 dùng).",
		"AST-OBS-001 · code thiếu state “point” (SH-002 dùng).",
		"AST-OBS-001 · code thiếu state “idle” (SH-001 dùng).",
		"AST-OBS-001 · code thiếu state “wave”.")
	if doc.Assets[0].Checks.AnimationReady != AssetCheckFailed {
		t.Fatalf("state error must fail animation_ready: %+v", doc.Assets[0].Checks)
	}
}

func TestAPNotDone(t *testing.T) {
	in := apBuild()
	in.Completions = map[string]*AssetCompletion{}
	_, checks := BuildAssetProduction(in)
	apOnly(t, checks, APNotDone, "2 tài nguyên chưa hoàn tất: AST-OBS-001, AST-BH-001.")

	for _, id := range []string{"AST-A-001", "AST-A-002", "AST-A-003"} {
		in.Sources.Manifest.Assets = append(in.Sources.Manifest.Assets, ManifestAsset{AssetID: id})
		in.Results[id] = apOK(id, 0)
	}
	_, checks = BuildAssetProduction(in)
	apOnly(t, checks, APNotDone, "5 tài nguyên chưa hoàn tất: AST-OBS-001, AST-BH-001, AST-A-001 và 2 tài nguyên khác.")
}

func TestAPUnused(t *testing.T) {
	in := apBuild()
	in.Sources.Manifest.Assets = append(in.Sources.Manifest.Assets, ManifestAsset{AssetID: "AST-X-001", Anchor: "center", Facing: "none"})
	in.Results["AST-X-001"] = apOK("AST-X-001", 0)
	in.Completions["AST-X-001"] = &AssetCompletion{Version: 0}
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APUnused, "AST-X-001 có trong manifest nhưng không shot nào của motion-spec dùng.")
	if AssetProductionErrorCount(checks) != 0 || AssetProductionWarningCount(checks) != 1 {
		t.Fatalf("unused must be a warning only: %+v", checks)
	}
	if doc.Assets[2].Status != AssetCompleted || len(doc.Assets[2].UsedIn) != 0 {
		t.Fatalf("a warning must not block completion: %+v", doc.Assets[2])
	}
}

func TestAssetStatusCompletionAtOldVersionIsNotStarted(t *testing.T) {
	in := apBuild()
	in.Completions["AST-OBS-001"] = &AssetCompletion{Version: 1}
	in.Sources.Manifest.Assets[0].Render.CodeVersion = 2
	doc, checks := BuildAssetProduction(in)
	a := doc.Assets[0]
	if a.Status != AssetNotStarted || a.Checks.VisualConcept != AssetCheckPending || a.Completion.Version != 1 {
		t.Fatalf("completion at old version must be not_started with pending visual_concept: %+v", a)
	}
	apOnly(t, checks, APNotDone, "1 tài nguyên chưa hoàn tất: AST-OBS-001.")
}

func TestAssetStatusErrorsWinOverCompletion(t *testing.T) {
	in := apBuild()
	in.Sources.Manifest.Assets[0].PaletteTokens = []string{"glow"}
	doc, checks := BuildAssetProduction(in)
	if doc.Assets[0].Status != AssetNeedsFix {
		t.Fatalf("asset with errors must be needs_fix: %+v", doc.Assets[0])
	}
	if !AssetHasBlockingErrors(checks, "AST-OBS-001") || AssetHasBlockingErrors(checks, "AST-BH-001") {
		t.Fatalf("blocking errors wrong: %+v", checks)
	}
	if n := len(AssetCheckItems(checks, "AST-OBS-001")); n != 1 {
		t.Fatalf("asset items = %d, want 1", n)
	}
}

func TestLockAssetProductionFillsPathsAndWarnings(t *testing.T) {
	in := apBuild()
	in.Version = 2
	in.Sources.Manifest.Assets = append(in.Sources.Manifest.Assets, ManifestAsset{AssetID: "AST-X-001", Anchor: "center", Facing: "none"})
	in.Results["AST-X-001"] = apOK("AST-X-001", 0)
	in.Completions["AST-X-001"] = &AssetCompletion{}
	doc, checks := BuildAssetProduction(in)
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	locked := LockAssetProduction(doc, checks, at)
	if locked.Status != AssetProductionLocked || !locked.LockedAt.Equal(at) || !locked.Review.ApprovedAt.Equal(at) {
		t.Fatalf("lock head wrong: %+v", locked)
	}
	if a := locked.Assets[0]; a.FilePath != "asset-production/v2/AST-OBS-001.tsx" || a.PreviewPath != "asset-production/v2/AST-OBS-001.png" {
		t.Fatalf("paths wrong: %+v", a)
	}
	if doc.Assets[0].FilePath != "" {
		t.Fatal("lock must not change the draft document")
	}
	want := []AssetProductionComment{{Code: APUnused, AssetID: "AST-X-001", Text: "AST-X-001 có trong manifest nhưng không shot nào của motion-spec dùng."}}
	if !reflect.DeepEqual(locked.Review.Comments, want) {
		t.Fatalf("comments = %+v", locked.Review.Comments)
	}
}

func TestAssetProductionLockBlockers(t *testing.T) {
	in := apBuild()
	doc, checks := BuildAssetProduction(in)

	if b, _ := AssetProductionLockBlockers(AssetProductionLockState{}); !reflect.DeepEqual(b, []string{"Chưa có bản nháp asset-production."}) {
		t.Fatalf("no draft blockers = %v", b)
	}
	if b, _ := AssetProductionLockBlockers(AssetProductionLockState{Draft: &doc, Checks: checks}); len(b) != 0 {
		t.Fatalf("clean draft must lock: %v", b)
	}
	prev := LockAssetProduction(doc, checks, time.Now())
	b, nothing := AssetProductionLockBlockers(AssetProductionLockState{Draft: &doc, Checks: checks, Previous: &prev})
	if !nothing || !reflect.DeepEqual(b, []string{"Không có thay đổi so với v1."}) {
		t.Fatalf("unchanged draft blockers = %v, %v", b, nothing)
	}

	in.Version = 2
	in.Completions = map[string]*AssetCompletion{}
	in.Latest.AssetManifest = 3
	doc2, checks2 := BuildAssetProduction(in)
	b, nothing = AssetProductionLockBlockers(AssetProductionLockState{Draft: &doc2, Checks: checks2, Previous: &prev, RunBlocker: "gate"})
	if nothing || len(b) != 2 || b[0] != "gate" || b[1] != "Còn 2 lỗi máy kiểm." {
		t.Fatalf("blockers = %v", b)
	}
}

func TestSameAssetProductionComparesVersionsCompletionAndInputs(t *testing.T) {
	doc, _ := BuildAssetProduction(apBuild())
	other := doc
	other.Assets = append([]ProductionAsset{}, doc.Assets...)
	if !SameAssetProduction(doc, other) {
		t.Fatal("identical documents must be the same")
	}
	other.Assets[0].Version = 9
	if SameAssetProduction(doc, other) {
		t.Fatal("a code version change must differ")
	}
	other.Assets[0] = doc.Assets[0]
	other.Assets[0].Completion = &AssetCompletion{Version: 2, Note: "khác"}
	if SameAssetProduction(doc, other) {
		t.Fatal("a completion change must differ")
	}
	other.Assets[0] = doc.Assets[0]
	other.SourceVersions.Storyboard = 4
	if SameAssetProduction(doc, other) {
		t.Fatal("an input change must differ")
	}
}

func TestDraftOfKeepsCompletions(t *testing.T) {
	doc, _ := BuildAssetProduction(apBuild())
	d := DraftOf(doc)
	if len(d.Assets) != 2 || d.Completions()["AST-BH-001"].Version != 1 {
		t.Fatalf("draft = %+v", d)
	}
}

func TestProductionErrorsMessages(t *testing.T) {
	e := &ProductionInputsMissingError{Missing: []AssetProductionInputName{APInputMotionSpec}}
	if e.Error() != "Chưa chạy được: motion-spec.json chưa chốt ở bước 13." {
		t.Fatalf("missing input text = %q", e.Error())
	}
	le := &ProductionLockError{Blockers: []string{"a"}}
	if !strings.HasPrefix(le.Error(), ErrProductionChecksFailed.Error()) || !le.Is(ErrProductionChecksFailed) {
		t.Fatalf("lock error wrong: %v", le)
	}
}

func TestViCount(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1250: "1.250", 1234567: "1.234.567"} {
		if got := viCount(n); got != want {
			t.Fatalf("viCount(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestAPSpecWarnsMissingFieldsWithoutBlocking(t *testing.T) {
	in := apBuild()
	in.Sources.Manifest.Assets[0].Anchor, in.Sources.Manifest.Assets[0].Facing = "", ""
	in.Sources.Storyboard.Assets = []DocumentAsset{{AssetID: "AST-OBS-001", Portrayal: "một người đứng xem"}}
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APSpec, "AST-OBS-001 · thiếu appearance, anchor, facing; chạy lại AI chi tiết ở bước 11 hoặc sửa tay.")
	if AssetProductionErrorCount(checks) != 0 || AssetHasBlockingErrors(checks, "AST-OBS-001") {
		t.Fatalf("missing fields must be a warning only: %+v", checks)
	}
	if doc.Assets[0].Status != AssetCompleted || doc.Assets[0].Checks != (AssetChecks{VisualConcept: AssetCheckPassed, LayerStructure: AssetCheckPassed, AnimationReady: AssetCheckPassed}) {
		t.Fatalf("a spec warning must not block completion or fail the checks: %+v", doc.Assets[0])
	}
}

func TestAPViewStateWarnsCodeAndShotCells(t *testing.T) {
	in := apBuild()
	obs := &in.Sources.Manifest.Assets[0]
	obs.Views = []string{"front", "side"}
	obs.States[0].Views = []string{"front", "side"}
	obs.States[1].Views = []string{"front"}
	in.Sources.Storyboard.Shots = append(in.Sources.Storyboard.Shots, DocumentShot{ShotID: "SH-004",
		AssetRefs: []AssetRef{{AssetID: "AST-OBS-001", State: "wave"}}, Composition: ShotComposition{Subject: "AST-OBS-001", SubjectAngle: "side"}})
	res := in.Results["AST-OBS-001"]
	res.PairsMissing = []ViewStatePair{{View: "side", State: "idle"}}
	in.Results["AST-OBS-001"] = res
	doc, checks := BuildAssetProduction(in)
	apOnly(t, checks, APViewState,
		"AST-OBS-001 · code thiếu trạng thái “idle” ở góc side.",
		"AST-OBS-001 · SH-004 dùng trạng thái “wave” ở góc side, trạng thái này không khai ở góc đó.")
	if AssetProductionErrorCount(checks) != 0 || doc.Assets[0].Status != AssetCompleted {
		t.Fatalf("view × state gaps must be warnings only: %+v", checks)
	}
}

func TestProductionCheckRequestsSendDeclaredCells(t *testing.T) {
	src := apSources()
	src.Manifest.Assets[0].Views = []string{"front", "side"}
	src.Manifest.Assets[0].States[0].Views = []string{"front", "side"}
	src.Manifest.Assets[0].States[1].Views = []string{"side"}
	reqs := ProductionCheckRequests(src)
	want := []ViewStatePair{{"front", "idle"}, {"side", "idle"}, {"side", "wave"}}
	if !reflect.DeepEqual(reqs[0].Pairs, want) {
		t.Fatalf("pairs = %+v, want %+v", reqs[0].Pairs, want)
	}
	if reqs[1].Pairs != nil {
		t.Fatalf("an asset with no views (old manifest) sends no pairs: %+v", reqs[1].Pairs)
	}
}
