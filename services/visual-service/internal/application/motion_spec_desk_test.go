package application

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"visual/internal/domain"
)

// fakeMotionStore keeps step 13's rows and the locked documents of steps 8–12 in memory.
type fakeMotionStore struct {
	manifests []ManifestVersionRecord
	concept   VersionRecord
	plan      PlanVersionRecord
	sequence  SequenceVersionRecord
	rows      []MotionRecord
	model     string
}

func (s *fakeMotionStore) MotionModel(context.Context, string) (string, error) { return s.model, nil }
func (s *fakeMotionStore) SetMotionModel(_ context.Context, _ string, m string) error {
	s.model = m
	return nil
}

func (s *fakeMotionStore) LatestConceptVersion(context.Context, string) (VersionRecord, error) {
	return s.concept, nil
}
func (s *fakeMotionStore) Version(_ context.Context, _ string, n int) (VersionRecord, error) {
	if n != s.concept.Version {
		return VersionRecord{}, domain.ErrNoVersion
	}
	return s.concept, nil
}
func (s *fakeMotionStore) PlanVersion(_ context.Context, _ string, n int) (PlanVersionRecord, error) {
	if n != s.plan.Version {
		return PlanVersionRecord{}, domain.ErrNoVersion
	}
	return s.plan, nil
}
func (s *fakeMotionStore) SequenceVersions(context.Context, string) ([]SequenceVersionRecord, error) {
	return []SequenceVersionRecord{s.sequence}, nil
}
func (s *fakeMotionStore) SequenceVersion(context.Context, string, int) (SequenceVersionRecord, error) {
	return s.sequence, nil
}
func (s *fakeMotionStore) ManifestVersions(context.Context, string) ([]ManifestVersionRecord, error) {
	return s.manifests, nil
}
func (s *fakeMotionStore) ManifestVersion(_ context.Context, _ string, n int) (ManifestVersionRecord, error) {
	for _, m := range s.manifests {
		if m.Version == n {
			return m, nil
		}
	}
	return ManifestVersionRecord{}, domain.ErrNoVersion
}

// clone round-trips a record through JSON, as the database does.
func clone(r MotionRecord) MotionRecord {
	raw, _ := json.Marshal(r)
	var out MotionRecord
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *fakeMotionStore) MotionDraft(context.Context, string) (MotionRecord, error) {
	for _, r := range s.rows {
		if r.Status == domain.MotionRowDraft {
			return clone(r), nil
		}
	}
	return MotionRecord{}, domain.ErrMotionNoDraft
}
func (s *fakeMotionStore) MotionVersions(context.Context, string) ([]MotionRecord, error) {
	var out []MotionRecord
	for _, r := range s.rows {
		if r.Status == domain.MotionRowLocked {
			out = append(out, r)
		}
	}
	return out, nil
}
func (s *fakeMotionStore) MotionVersion(_ context.Context, _ string, n int) (MotionRecord, error) {
	for _, r := range s.rows {
		if r.Status == domain.MotionRowLocked && r.Version == n {
			return clone(r), nil
		}
	}
	return MotionRecord{}, domain.ErrNoVersion
}
func (s *fakeMotionStore) InsertMotionDraft(_ context.Context, rec MotionRecord) error {
	for _, r := range s.rows {
		if r.Status == domain.MotionRowDraft || r.Version == rec.Version {
			return domain.ErrMotionDraftExists
		}
	}
	rec.Status, rec.Revision = domain.MotionRowDraft, 0
	s.rows = append(s.rows, clone(rec))
	return nil
}
func (s *fakeMotionStore) SaveMotionDraft(_ context.Context, rec MotionRecord) (int, error) {
	for i, r := range s.rows {
		if r.Status == domain.MotionRowDraft {
			if r.Revision != rec.Revision {
				return 0, domain.ErrMotionDraftChanged
			}
			rec.Status, rec.Revision = domain.MotionRowDraft, r.Revision+1
			s.rows[i] = clone(rec)
			return rec.Revision, nil
		}
	}
	return 0, domain.ErrMotionDraftChanged
}
func (s *fakeMotionStore) LockMotionDraft(_ context.Context, rec MotionRecord) error {
	for i, r := range s.rows {
		if r.Status == domain.MotionRowDraft && r.Revision == rec.Revision {
			rec.Status = domain.MotionRowLocked
			s.rows[i] = clone(rec)
			return nil
		}
	}
	return domain.ErrMotionDraftChanged
}

// fakeMotionRendering is rendering's storyboards and shot builder in memory:
// every timeline-check answers check, or fails with checkErr, and is kept.
type fakeMotionRendering struct {
	boards   []StoryboardVersionRecord
	check    domain.ShotTimelineCheckResult
	checkErr error
	checked  []domain.ShotTimelineCheckRequest
}

func (f *fakeMotionRendering) ShotTimelineCheck(_ context.Context, _ string, req domain.ShotTimelineCheckRequest) (domain.ShotTimelineCheckResult, error) {
	f.checked = append(f.checked, req)
	if f.checkErr != nil {
		return domain.ShotTimelineCheckResult{}, f.checkErr
	}
	return f.check, nil
}

func (f *fakeMotionRendering) LatestStoryboard(context.Context, string) (StoryboardVersionRecord, error) {
	if len(f.boards) == 0 {
		return StoryboardVersionRecord{}, domain.ErrNoVersion
	}
	return f.boards[len(f.boards)-1], nil
}
func (f *fakeMotionRendering) StoryboardVersion(_ context.Context, _ string, n int) (StoryboardVersionRecord, error) {
	for _, b := range f.boards {
		if b.Version == n {
			return b, nil
		}
	}
	return StoryboardVersionRecord{}, domain.ErrNoVersion
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type motionRig struct {
	desk  *MotionSpecDesk
	store *fakeMotionStore
	board *fakeMotionRendering
	reg   *RunRegistry
}

func newMotionRig(t *testing.T) *motionRig {
	t.Helper()
	refs := []domain.AssetRef{{AssetID: "AST-A"}}
	board := domain.StoryboardDocument{Version: 1, SourceVersions: domain.StoryboardSourceVersions{VisualConcept: 1},
		Assets: []domain.DocumentAsset{{AssetID: "AST-A", Name: "AssetA", Kind: domain.AssetKindCharacter}}, Shots: []domain.DocumentShot{
			{ShotID: "SH-001", UnitID: "VP-001", BeatID: "b1", ScriptRefs: []string{"b1.1", "b1.2"}, FramePath: "storyboard/v1/SH-001.png", AssetRefs: refs},
			{ShotID: "SH-002", UnitID: "VP-002", BeatID: "b2", ScriptRefs: []string{"b2.1"}, FramePath: "storyboard/v1/SH-002.png", AssetRefs: refs},
		}}
	manifest := domain.AssetManifest{Version: 1, Assets: []domain.ManifestAsset{{AssetID: "AST-A", Views: []string{"front"}, States: []domain.ManifestState{{StateID: "open"}}}}}
	plan := domain.PlanDocument{Units: []domain.DocumentUnit{
		{UnitID: "VP-001", BeatID: "b1", Duration: domain.DocumentDuration{NarrationMinS: 4, PlannedS: 5}},
		{UnitID: "VP-002", BeatID: "b2", Duration: domain.DocumentDuration{NarrationMinS: 2, PlannedS: 3}},
	}}
	store := &fakeMotionStore{
		manifests: []ManifestVersionRecord{{Version: 1, Document: mustJSON(t, manifest)}},
		concept:   VersionRecord{Version: 1, Document: mustJSON(t, domain.Document{})},
		plan:      PlanVersionRecord{Version: 1, Document: mustJSON(t, plan)},
		sequence:  SequenceVersionRecord{Version: 1, PlanVersion: 1, Document: mustJSON(t, domain.SequenceDocument{})},
	}
	rendering := &fakeMotionRendering{boards: []StoryboardVersionRecord{{Version: 1, Document: mustJSON(t, board)}},
		check: domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{}, PNGBase64: "iVBORw0KGgo="}}
	reg := NewRunRegistry(time.Second)
	desk := NewMotionSpecDesk(store, rendering, &fakeAuthoring{v: lockedScript(t, 1, "C")}, rendering, fakeKits{}).WithRunRegistry(reg)
	desk.now = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }
	return &motionRig{desk: desk, store: store, board: rendering, reg: reg}
}

func shotEdit(t *testing.T, fields map[string]any) domain.ShotEdit {
	t.Helper()
	out := domain.ShotEdit{}
	for k, v := range fields {
		out[k] = mustJSON(t, v)
	}
	return out
}

// writeBothShots gives both shots motion that passes every check.
func (r *motionRig) writeBothShots(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, map[string]any{
		"actions":        []map[string]any{{"target_asset_id": "AST-A", "type": "translate", "description": "đi", "start_time_seconds": 0, "end_time_seconds": 2, "easing": "linear", "part": "", "to_state": ""}},
		"transition_out": map[string]any{"type": "cut", "target_shot_id": "SH-002", "duration_seconds": 0, "sequence_ref": "VP-002"},
		"end_state":      map[string]any{"pos": "mid"},
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.desk.UpdateShot(ctx, project, "SH-002", shotEdit(t, map[string]any{
		"is_static": true, "start_state": map[string]any{"pos": "far"},
	})); err != nil {
		t.Fatal(err)
	}
}

func TestMotionRefusesToStartWithoutALockedAssetManifest(t *testing.T) {
	r := newMotionRig(t)
	r.store.manifests = nil
	_, err := r.desk.Refresh(context.Background(), project)
	var missing *domain.MotionInputsMissingError
	if !errors.As(err, &missing) || !errors.Is(err, domain.ErrMotionInputsMissing) {
		t.Fatalf("want MotionInputsMissingError, got %v", err)
	}
	if err.Error() != "Chưa chạy được: asset-manifest.json chưa chốt ở bước 12." {
		t.Fatalf("the error should name the file and step, got %q", err.Error())
	}
	st, err := r.desk.State(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	if st.CanRun || st.Inputs[1].State != "missing" || st.RunBlocker == "" {
		t.Fatalf("the screen should show the manifest missing: %+v", st.Inputs)
	}
}

func TestMotionRefreshCreatesTheDraftFromTheStoryboard(t *testing.T) {
	r := newMotionRig(t)
	st, err := r.desk.Refresh(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != MotionStatusDraft || st.Version != 1 || len(st.Beats) != 2 {
		t.Fatalf("a first draft over both beats: %+v", st)
	}
	if d := st.Beats[0].Shots[0].DurationSeconds; d != 5 {
		t.Fatalf("a one-shot unit should start at its planned_s, got %v", d)
	}
	if st.CanLock || st.ErrorCount == 0 {
		t.Fatal("a draft with no motion must not lock")
	}
}

func TestMotionEditLockUnlockCycle(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	r.writeBothShots(t)
	st, err := r.desk.State(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.ErrorCount != 0 || !st.CanLock {
		t.Fatalf("both shots written should lock: %+v %v", st.Checks, st.Blockers)
	}
	if st.Beats[0].Shots[0].Actions[0].ActionID != "ACT-001" || len(st.Beats[0].Shots[0].CreatorFields) != 3 {
		t.Fatalf("the action is numbered and the fields are the Creator's: %+v", st.Beats[0].Shots[0])
	}
	st, err = r.desk.Lock(ctx, project, "")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != MotionStatusLocked || st.LockedVersion != 1 {
		t.Fatalf("locked v1: %+v", st)
	}
	doc, err := r.desk.Document(ctx, project, 0, false)
	if err != nil || doc.Status != domain.MotionDocLocked || doc.Review.ApprovedAt == nil {
		t.Fatalf("the locked document: %+v %v", doc, err)
	}
	// The action was written by hand without params, so MS-PARAMS warns too.
	if c := doc.Review.Comments; len(c) != 2 || c[0].Code != domain.MSParams || c[1].Code != domain.MSContinuity {
		t.Fatalf("open warnings go into review.comments: %+v", c)
	}
	if _, err := r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, map[string]any{"duration_seconds": 6})); !errors.Is(err, domain.ErrMotionLocked) {
		t.Fatalf("editing a locked spec: want ErrMotionLocked, got %v", err)
	}
	if _, err := r.desk.Unlock(ctx, project); err != nil {
		t.Fatal(err)
	}
	if _, err := r.desk.Unlock(ctx, project); !errors.Is(err, domain.ErrMotionDraftExists) {
		t.Fatalf("a second unlock: want ErrMotionDraftExists, got %v", err)
	}
	if _, err := r.desk.Lock(ctx, project, ""); !errors.Is(err, domain.ErrNothingToLock) {
		t.Fatalf("locking an unchanged copy: want ErrNothingToLock, got %v", err)
	}
	draft, err := r.desk.Document(ctx, project, 0, true)
	if err != nil || draft.Version != 2 || draft.Status != domain.MotionDocInReview {
		t.Fatalf("the unlocked draft is v2 in review: %+v %v", draft, err)
	}
}

func TestMotionStateLinksTransitionsAndListsTheShotAssets(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	r.writeBothShots(t)
	if _, err := r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, map[string]any{
		"transition_out": map[string]any{"type": "fade", "target_shot_id": "SH-009", "duration_seconds": 0.5, "sequence_ref": ""},
	})); err != nil {
		t.Fatal(err)
	}
	st, err := r.desk.State(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Checks {
		if c.Code == domain.MSTransition {
			t.Fatalf("a transition with a wrong target and sequence_ref is linked by the machine, not reported: %+v", c)
		}
	}
	tr := st.Beats[0].Shots[0].TransitionOut
	if tr == nil || tr.TargetShotID != "SH-002" || tr.SequenceRef != "VP-002" || tr.Type != "fade" {
		t.Fatalf("the transition should point to SH-002 with sequence_ref VP-002 and keep its kind: %+v", tr)
	}
	if ids := st.Beats[0].Shots[0].ShotAssetIDs; len(ids) != 1 || ids[0] != "AST-A" {
		t.Fatalf("the shot view should list the storyboard assets of the shot, got %v", ids)
	}
}

func TestMotionLockIsRefusedWithEveryBlocker(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	_, err := r.desk.Lock(ctx, project, "")
	var blocked *domain.MotionLockError
	if !errors.As(err, &blocked) || len(blocked.Blockers) == 0 {
		t.Fatalf("want MotionLockError with blockers, got %v", err)
	}
}

func TestMotionRefreshAfterANewManifestMarksTheInputStale(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	r.writeBothShots(t)
	m2 := r.store.manifests[0]
	m2.Version = 2
	r.store.manifests = append(r.store.manifests, m2)
	st, err := r.desk.State(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.CanRun || st.CanLock || st.Inputs[1].State != "stale" {
		t.Fatalf("a newer manifest blocks running and locking: %+v", st.Inputs)
	}
	imp, err := r.desk.Impact(ctx, project)
	if err != nil || len(imp.Changes) != 1 || imp.Changes[0].To != 2 {
		t.Fatalf("impact names the manifest: %+v %v", imp, err)
	}
	st, err = r.desk.Refresh(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Inputs[1].Version != 2 || st.ErrorCount != 0 {
		t.Fatalf("after refresh the draft pins v2 and keeps the motion: %+v %+v", st.Inputs, st.Checks)
	}
}

func TestMotionApplyBeatMergesAndRefusesAfterAChange(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	st, err := r.desk.Refresh(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	proposal := []domain.MotionProposal{{ShotID: "SH-002", IsStatic: true, DurationSeconds: 3}}
	pv, err := r.desk.PreviewBeat(ctx, project, "b2", proposal)
	if err != nil || len(pv.Shots) != 1 || pv.Revision != st.Revision {
		t.Fatalf("preview of b2: %+v %v", pv, err)
	}
	if _, err := r.desk.PreviewBeat(ctx, project, "b2", nil); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Fatalf("a proposal missing the beat's shots: want ErrInvalidEdit, got %v", err)
	}
	if _, err := r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, map[string]any{"duration_seconds": 5})); err != nil {
		t.Fatal(err)
	}
	if _, err := r.desk.ApplyBeat(ctx, project, "b2", proposal, pv.Revision); !errors.Is(err, domain.ErrMotionShotChanged) {
		t.Fatalf("applying after an edit: want ErrMotionShotChanged, got %v", err)
	}
	st, err = r.desk.State(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	st, err = r.desk.ApplyBeat(ctx, project, "b2", proposal, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Beats[1].Shots[0].IsStatic || st.Beats[1].State != MotionBeatApplied {
		t.Fatalf("b2 applied: %+v", st.Beats[1])
	}
}

func TestMotionBeatRunningBlocksEditsAndLock(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	_, finish := r.reg.Scope(RunScopeMotion).start(ctx, project, "b1")
	defer finish()
	if _, err := r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, map[string]any{"duration_seconds": 5})); !errors.Is(err, domain.ErrUnitRunning) {
		t.Fatalf("editing a running beat: want ErrUnitRunning, got %v", err)
	}
	st, err := r.desk.State(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Beats[0].State != MotionBeatRunning {
		t.Fatalf("b1 should read as running, got %s", st.Beats[0].State)
	}
}

func TestMotionConfirmBeat(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	if _, err := r.desk.ConfirmBeat(ctx, project, "b1"); !errors.Is(err, domain.ErrBeatHasNoMotion) {
		t.Fatalf("confirming an empty beat: want ErrBeatHasNoMotion, got %v", err)
	}
	if _, err := r.desk.ConfirmBeat(ctx, project, "b9"); !errors.Is(err, domain.ErrUnknownMotionBeat) {
		t.Fatalf("an unknown beat: want ErrUnknownMotionBeat, got %v", err)
	}
	r.writeBothShots(t)
	if _, err := r.desk.ConfirmBeat(ctx, project, "b1"); err != nil {
		t.Fatal(err)
	}
}

func TestMotionUpdateShotTakesParamsAndExtraPlacements(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	action := func(params map[string]any) []map[string]any {
		return []map[string]any{{"target_asset_id": "AST-A", "type": "translate", "description": "đi", "start_time_seconds": 0, "end_time_seconds": 2,
			"easing": "linear", "part": "", "to_state": "", "params": params}}
	}
	place := func(position, angle, state string) []map[string]any {
		return []map[string]any{{"asset_id": "AST-A", "position": position, "angle": angle, "state": state}}
	}
	st, err := r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, map[string]any{
		"actions":          action(map[string]any{"to_position": "center_right", "arc": 0}),
		"extra_placements": place("center", "front", "open"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	sh := st.Beats[0].Shots[0]
	if sh.Actions[0].Params["to_position"] != "center_right" || len(sh.ExtraPlacements) != 1 || sh.ExtraPlacements[0].Angle != "front" {
		t.Fatalf("params and extra placements are stored: %+v", sh)
	}
	if !slices.Contains(sh.CreatorFields, domain.ShotFieldExtraPlacements) || !slices.Contains(sh.CreatorFields, domain.ShotFieldActions) {
		t.Fatalf("both fields become the Creator's: %v", sh.CreatorFields)
	}
	rev := st.Revision
	for name, fields := range map[string]map[string]any{
		"params out of the table":                {"actions": action(map[string]any{"to_position": "center_right", "arc": 9})},
		"an unknown params key":                  {"actions": action(map[string]any{"to_position": "center_right", "speed": 2})},
		"a position outside the frame cells":     {"extra_placements": place("off_left", "", "")},
		"an angle the manifest does not have":    {"extra_placements": place("center", "back", "")},
		"a state the manifest does not have":     {"extra_placements": place("center", "", "closed")},
		"an extra placement with no asset":       {"extra_placements": []map[string]any{{"asset_id": "", "position": "center", "angle": "", "state": ""}}},
		"an unknown key in an extra placement":   {"extra_placements": []map[string]any{{"asset_id": "AST-A", "position": "center", "angle": "", "state": "", "x": 1}}},
		"extra placements that are not an array": {"extra_placements": "center"},
		"params that are not an object": {"actions": []map[string]any{{"target_asset_id": "AST-A", "type": "translate", "description": "đi",
			"start_time_seconds": 0, "end_time_seconds": 2, "easing": "linear", "part": "", "to_state": "", "params": "x"}}},
	} {
		if _, err := r.desk.UpdateShot(ctx, project, "SH-001", shotEdit(t, fields)); !errors.Is(err, domain.ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
	}
	after, err := r.store.MotionDraft(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != rev {
		t.Fatal("a refused edit stores nothing")
	}
}

func TestMotionUnlockFromA10VersionOpensA11Draft(t *testing.T) {
	r := newMotionRig(t)
	ctx := context.Background()
	if _, err := r.desk.Refresh(ctx, project); err != nil {
		t.Fatal(err)
	}
	r.writeBothShots(t)
	if _, err := r.desk.Lock(ctx, project, ""); err != nil {
		t.Fatal(err)
	}
	// Rewrite the locked row as a "1.0" version stored before params existed.
	for i, row := range r.store.rows {
		if row.Status != domain.MotionRowLocked {
			continue
		}
		raw, err := json.Marshal(row.Doc)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		doc["schema_version"] = "1.0"
		for _, sh := range doc["shots"].([]any) {
			shot := sh.(map[string]any)
			delete(shot, "extra_placements")
			for _, a := range shot["actions"].([]any) {
				delete(a.(map[string]any), "params")
			}
		}
		if err := json.Unmarshal(mustJSON(t, doc), &r.store.rows[i].Doc); err != nil {
			t.Fatal(err)
		}
	}
	st, err := r.desk.Unlock(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := r.store.MotionDraft(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Doc.SchemaVersion != domain.MotionSchemaVersion || draft.ParamIssues == nil || len(draft.ParamIssues) != 0 {
		t.Fatalf("the draft opened from a 1.0 version is a 1.1 draft with no param issue: %q %+v", draft.Doc.SchemaVersion, draft.ParamIssues)
	}
	sh := draft.Doc.Shots[0]
	if sh.Actions[0].Params == nil || len(sh.Actions[0].Params) != 0 || sh.ExtraPlacements == nil {
		t.Fatalf("a 1.0 shot reads with params {} and extra_placements []: %+v", sh)
	}
	for _, c := range st.Checks {
		if c.Code == domain.MSParams && c.Level == domain.MotionLevelError {
			t.Fatalf("an action of a reopened 1.0 version without params is not an error: %+v", c)
		}
	}
}
