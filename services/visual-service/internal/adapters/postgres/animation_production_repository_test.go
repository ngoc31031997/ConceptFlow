package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

// deleteAnimationRows removes every step 16 row of the test's project.
func deleteAnimationRows(t *testing.T, data *ProjectDataRepository, projectID string) {
	t.Helper()
	ctx := context.Background()
	for _, table := range []string{"animation_builds", "shot_production", "animation_production_versions"} {
		if _, err := data.pool.Exec(ctx, "DELETE FROM "+table+" WHERE project_id = $1", projectID); err != nil {
			t.Errorf("clean %s: %v", table, err)
		}
	}
}

func TestAnimationProductionRepositoryModel(t *testing.T) {
	data := openTestPool(t)
	repo := NewAnimationProductionRepository(data.pool)
	ctx := context.Background()
	const p = "test-animation-production-model"
	clean := func() {
		if _, err := data.pool.Exec(ctx, "DELETE FROM project_visual WHERE project_id = $1", p); err != nil {
			t.Errorf("clean project_visual: %v", err)
		}
	}
	clean()
	t.Cleanup(clean)

	if m, err := repo.AnimationModel(ctx, p); err != nil || m != "" {
		t.Fatalf("no row yet is the step default: %q %v", m, err)
	}
	if err := repo.SetAnimationModel(ctx, p, "deepseek-chat"); err != nil {
		t.Fatal(err)
	}
	if m, err := repo.AnimationModel(ctx, p); err != nil || m != "deepseek-chat" {
		t.Fatalf("saved model: %q %v", m, err)
	}
	if err := repo.SetAnimationModel(ctx, p, ""); err != nil {
		t.Fatal(err)
	}
	if m, err := repo.AnimationModel(ctx, p); err != nil || m != "" {
		t.Fatalf("back to the step default: %q %v", m, err)
	}
}

func TestAnimationProductionRepositoryInsertBuildNumbersAndConcept(t *testing.T) {
	data := openTestPool(t)
	repo := NewAnimationProductionRepository(data.pool)
	ctx := context.Background()
	const p = "test-animation-production-builds"
	cleanConcept := func() {
		if _, err := data.pool.Exec(ctx, "DELETE FROM visual_concept_versions WHERE project_id = $1", p); err != nil {
			t.Errorf("clean visual_concept_versions: %v", err)
		}
	}
	deleteAnimationRows(t, data, p)
	cleanConcept()
	t.Cleanup(func() {
		deleteAnimationRows(t, data, p)
		cleanConcept()
	})

	if _, err := repo.ConceptVersion(ctx, p, 5); !errors.Is(err, domain.ErrNoVersion) {
		t.Fatalf("no concept yet: %v", err)
	}
	if _, err := data.pool.Exec(ctx, `INSERT INTO visual_concept_versions (project_id, version, script_version, document, note, locked_at)
		VALUES ($1, 5, 2, '{"color_system":{"background":"#0F1B3D"}}', '', now())`, p); err != nil {
		t.Fatal(err)
	}
	cv, err := repo.ConceptVersion(ctx, p, 5)
	if err != nil || cv.Version != 5 || !strings.Contains(string(cv.Document), "#0F1B3D") {
		t.Fatalf("concept v5: %+v %v", cv, err)
	}

	rs, _ := domain.RenderSettingsFor("720p30")
	rec := application.AnimationProductionRecord{ProjectID: p, Version: 1, Draft: domain.AnimationProductionDraft{RenderSettings: rs},
		InputRefs: domain.AnimationSourceVersions{AssetProduction: 1, MotionSpec: 2, Storyboard: 3, AssetManifest: 1, KitHash: "k", RenderSettings: "720p30"}}
	if err := repo.InsertAnimationDraft(ctx, rec, []domain.ShotProduction{domain.NewShotProduction("SH-001", 0), domain.NewShotProduction("SH-002", 1)}); err != nil {
		t.Fatal(err)
	}
	insert := func(shotID string) (domain.AnimationBuild, error) {
		rows, err := repo.ShotRows(ctx, p, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.ShotID == shotID {
				return repo.InsertAnimationBuild(ctx, p, 1, r, "rh-"+shotID, func(n, k int) (json.RawMessage, error) {
					return json.Marshal(map[string]any{"build_no": n, "shot_id": shotID, "shot_version": k})
				})
			}
		}
		t.Fatalf("no row %s", shotID)
		return domain.AnimationBuild{}, nil
	}
	first, err := insert("SH-001")
	if err != nil || first.BuildNo != 1 || first.ShotVersion != 1 || first.Status != domain.BuildPending || first.RenderHash != "rh-SH-001" {
		t.Fatalf("first build: %+v %v", first, err)
	}
	var req map[string]any
	if err := json.Unmarshal(first.Request, &req); err != nil || req["build_no"] != 1.0 || req["shot_version"] != 1.0 {
		t.Fatalf("the request carries the numbers handed out: %s %v", first.Request, err)
	}
	other, err := insert("SH-002")
	if err != nil || other.BuildNo != 2 || other.ShotVersion != 1 {
		t.Fatalf("build numbers count per video, shot versions per shot: %+v %v", other, err)
	}
	again, err := insert("SH-001")
	if err != nil || again.BuildNo != 3 || again.ShotVersion != 2 {
		t.Fatalf("the shot's next render takes its next version: %+v %v", again, err)
	}
	rows, _ := repo.ShotRows(ctx, p, 1)
	if rows[0].BuildNo == nil || *rows[0].BuildNo != 3 || rows[0].RenderStatus != domain.BuildPending || rows[0].Revision != 2 {
		t.Fatalf("the row points at its latest render: %+v", rows[0])
	}
	stale := rows[0]
	stale.Revision--
	if _, err := repo.InsertAnimationBuild(ctx, p, 1, stale, "x", func(n, k int) (json.RawMessage, error) { return json.RawMessage(`{}`), nil }); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Fatalf("a row read before another write: %v", err)
	}
	planErr := errors.New("scene")
	if _, err := repo.InsertAnimationBuild(ctx, p, 1, rows[0], "x", func(n, k int) (json.RawMessage, error) { return nil, planErr }); !errors.Is(err, planErr) {
		t.Fatalf("a plan error rolls back: %v", err)
	}
	builds, err := repo.AnimationBuilds(ctx, p, []int{1, 2, 3, 4})
	if err != nil || len(builds) != 3 {
		t.Fatalf("exactly three builds were recorded: %+v %v", builds, err)
	}
	if builds[1].QueueAhead != 0 || builds[2].QueueAhead != 1 || builds[3].QueueAhead != 2 {
		t.Errorf("a pending render counts the unfinished renders requested before it: %d %d %d",
			builds[1].QueueAhead, builds[2].QueueAhead, builds[3].QueueAhead)
	}
	if err := repo.StartAnimationBuild(ctx, p, 2); err != nil {
		t.Fatal(err)
	}
	builds, _ = repo.AnimationBuilds(ctx, p, []int{2, 3})
	if b := builds[2]; b.Status != domain.BuildRunning || b.StartedAt == nil || b.QueueAhead != 0 {
		t.Errorf("a started render runs from its start time: %+v", b)
	}
	if builds[3].QueueAhead != 2 {
		t.Errorf("a running render still counts ahead of a pending one: %d", builds[3].QueueAhead)
	}
	rows, _ = repo.ShotRows(ctx, p, 1)
	if rows[1].RenderStatus != domain.BuildRunning || rows[1].Revision != 1 {
		t.Errorf("the row of a started render follows it without a new revision: %+v", rows[1])
	}
	if err := repo.StartAnimationBuild(ctx, p, 2); err != nil {
		t.Errorf("a running render starts again after a rendering restart: %v", err)
	}
	if err := repo.StartAnimationBuild(ctx, p, 99); !errors.Is(err, domain.ErrUnknownAnimationBuild) {
		t.Errorf("starting an unknown render: %v", err)
	}
	if err := repo.FinishAnimationBuild(ctx, p, 1, domain.AnimationBuildResult{Status: domain.BuildReady, VideoPath: "animation/v1/shots/SH-001_v1.mp4",
		PosterPath: "animation/v1/shots/SH-001_v1.png", SourcePath: "animation/v1/shots/SH-001_v1.json", DurationSeconds: 5, UsedAssets: []domain.UsedAsset{}}); err != nil {
		t.Fatal(err)
	}
	rows, _ = repo.ShotRows(ctx, p, 1)
	if rows[0].RenderStatus != domain.BuildPending || rows[0].RenderPath != "" {
		t.Errorf("a late result of an older render is only logged: %+v", rows[0])
	}
}

func TestAnimationProductionRepositoryDraftRowsLockAndBuilds(t *testing.T) {
	data := openTestPool(t)
	repo := NewAnimationProductionRepository(data.pool)
	ctx := context.Background()
	const p = "test-animation-production-repo"
	deleteAnimationRows(t, data, p)
	t.Cleanup(func() { deleteAnimationRows(t, data, p) })

	if _, err := repo.AnimationDraft(ctx, p); !errors.Is(err, domain.ErrAnimationNoDraft) {
		t.Fatalf("no draft yet: %v", err)
	}
	rs, _ := domain.RenderSettingsFor("720p30")
	rec := application.AnimationProductionRecord{ProjectID: p, Version: 1, Draft: domain.AnimationProductionDraft{RenderSettings: rs},
		InputRefs: domain.AnimationSourceVersions{AssetProduction: 1, MotionSpec: 2, Storyboard: 3, AssetManifest: 1, KitHash: "k", RenderSettings: "720p30"}}
	rows := []domain.ShotProduction{domain.NewShotProduction("SH-001", 0), domain.NewShotProduction("SH-002", 1)}
	if err := repo.InsertAnimationDraft(ctx, rec, rows); err != nil {
		t.Fatal(err)
	}
	again := rec
	again.Version = 2
	if err := repo.InsertAnimationDraft(ctx, again, nil); !errors.Is(err, domain.ErrAnimationDraftExists) {
		t.Fatalf("second draft: %v", err)
	}
	draft, err := repo.AnimationDraft(ctx, p)
	if err != nil || draft.Draft.RenderSettings.Width != 1280 || draft.InputRefs.KitHash != "k" {
		t.Fatalf("draft read back: %+v %v", draft, err)
	}

	// Refresh drops SH-002, keeps SH-001 and adds SH-003.
	got, _ := repo.ShotRows(ctx, p, 1)
	one := got[0]
	one.Timeline.Tracks = []domain.TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "center"}}}
	one.CreatorFields, one.InputHash = []string{"ACT-001.params"}, "a.b.c"
	if err := repo.SaveShotRow(ctx, p, 1, one); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveShotRow(ctx, p, 1, one); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Fatalf("stale row revision: %v", err)
	}
	keep, _ := repo.ShotRows(ctx, p, 1)
	moved := keep[0]
	moved.Position = 1
	if err := repo.RefreshAnimationDraft(ctx, draft, []domain.ShotProduction{domain.NewShotProduction("SH-003", 0), moved}); err != nil {
		t.Fatal(err)
	}
	if err := repo.RefreshAnimationDraft(ctx, draft, nil); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Fatalf("stale draft revision: %v", err)
	}
	got, _ = repo.ShotRows(ctx, p, 1)
	if len(got) != 2 || got[0].ShotID != "SH-003" || got[1].ShotID != "SH-001" || got[1].Timeline.Params("ACT-001") == nil || got[1].InputHash != "a.b.c" ||
		got[1].Revision != moved.Revision {
		t.Fatalf("after refresh: %+v (kept %+v)", got, keep)
	}

	// Refresh writes the motion-spec's parameters into a row and gives it a new
	// revision; a row read before that is refused.
	draft, _ = repo.AnimationDraft(ctx, p)
	stepped := got[1]
	stepped.Timeline.Tracks = []domain.TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "upper_left"}}}
	written := time.Now().UTC().Truncate(time.Microsecond)
	stepped.InputHash, stepped.WrittenAt = "d.e.f", &written
	if err := repo.RefreshAnimationDraft(ctx, draft, []domain.ShotProduction{got[0], stepped}); err != nil {
		t.Fatal(err)
	}
	after, _ := repo.ShotRows(ctx, p, 1)
	if after[1].Timeline.Params("ACT-001")["to_position"] != "upper_left" || after[1].InputHash != "d.e.f" || after[1].WrittenAt == nil ||
		!after[1].WrittenAt.Equal(written) || after[1].Revision != stepped.Revision+1 || after[0].Revision != got[0].Revision {
		t.Fatalf("refresh with step 13 parameters: %+v", after)
	}
	draft, _ = repo.AnimationDraft(ctx, p)
	if err := repo.RefreshAnimationDraft(ctx, draft, []domain.ShotProduction{got[0], stepped}); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Fatalf("a row read before the last write: %v", err)
	}
	draft, _ = repo.AnimationDraft(ctx, p)
	got = after

	// A render result reaches the row that points at it.
	n := 41
	if _, err := data.pool.Exec(ctx, `INSERT INTO animation_builds (project_id, build_no, version, shot_id, shot_version, render_hash, request, status)
		VALUES ($1, $2, 1, 'SH-001', 1, 'rh', '{}', 'pending')`, p, n); err != nil {
		t.Fatal(err)
	}
	if _, err := data.pool.Exec(ctx, `UPDATE shot_production SET build_no = $2, render_status = 'pending' WHERE project_id = $1 AND shot_id = 'SH-001'`, p, n); err != nil {
		t.Fatal(err)
	}
	res := domain.AnimationBuildResult{Status: domain.BuildReady, VideoPath: "animation/v1/shots/SH-001_v1.mp4", PosterPath: "animation/v1/shots/SH-001_v1.png",
		SourcePath: "animation/v1/shots/SH-001_v1.json", DurationSeconds: 5, UsedAssets: []domain.UsedAsset{{AssetID: "AST-A", Version: 1}}}
	if err := repo.FinishAnimationBuild(ctx, p, n, res); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishAnimationBuild(ctx, p, n, res); !errors.Is(err, domain.ErrAnimationBuildFinished) {
		t.Fatalf("second result: %v", err)
	}
	if err := repo.FinishAnimationBuild(ctx, p, 999, res); !errors.Is(err, domain.ErrUnknownAnimationBuild) {
		t.Fatalf("unknown build: %v", err)
	}
	builds, err := repo.AnimationBuilds(ctx, p, []int{n})
	if err != nil || builds[n].Status != domain.BuildReady || builds[n].FinishedAt == nil || builds[n].UsedAssets[0].AssetID != "AST-A" {
		t.Fatalf("build: %+v %v", builds[n], err)
	}
	got, _ = repo.ShotRows(ctx, p, 1)
	if got[1].RenderStatus != domain.BuildReady || got[1].RenderHash != "rh" || got[1].ShotVersion != 1 || got[1].RenderPath != res.VideoPath || got[1].RenderedDurationSeconds != 5 {
		t.Fatalf("row after result: %+v", got[1])
	}

	// Lock refuses a row read before the result, then locks.
	draft, _ = repo.AnimationDraft(ctx, p)
	at := time.Now().UTC().Truncate(time.Microsecond)
	locking := draft
	locking.Doc = domain.AnimationProduction{SchemaVersion: "1.0", ProjectID: p, Status: domain.AnimationLocked, Version: 1, LockedAt: &at}
	locking.LockedAt, locking.Note = &at, "v1"
	if err := repo.LockAnimationDraft(ctx, locking, map[string]int{"SH-003": got[0].Revision, "SH-001": got[1].Revision - 1}); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Fatalf("lock over a changed row: %v", err)
	}
	if err := repo.LockAnimationDraft(ctx, locking, map[string]int{"SH-003": got[0].Revision, "SH-001": got[1].Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AnimationDraft(ctx, p); !errors.Is(err, domain.ErrAnimationNoDraft) {
		t.Fatalf("no draft after lock: %v", err)
	}
	locked, err := repo.AnimationVersion(ctx, p, 1)
	if err != nil || locked.Doc.Status != domain.AnimationLocked || locked.Note != "v1" {
		t.Fatalf("locked: %+v %v", locked, err)
	}
	if err := repo.SaveShotRow(ctx, p, 1, got[1]); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Fatalf("a row of a locked version is never written: %v", err)
	}
	if err := repo.LockAnimationDraft(ctx, locking, nil); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Fatalf("a locked version is never locked again: %v", err)
	}
	versions, err := repo.AnimationVersions(ctx, p)
	if err != nil || len(versions) != 1 {
		t.Fatalf("versions: %+v %v", versions, err)
	}
}
