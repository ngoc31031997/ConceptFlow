package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func editTestRows() []domain.EditTimelineRow {
	rows := []domain.EditTimelineRow{
		{ShotID: "SH-001", Position: 1, RenderPath: "animation/v1/shots/SH-001_v2.mp4", RenderVersion: 2, DurationSeconds: 5, SourceOutSeconds: 5,
			RecordOutSeconds: 5, TransitionType: "fade", TransitionSeconds: 0.5, TransitionSource: domain.TransitionSourceMotionSpec},
		{ShotID: "SH-002", Position: 2, RenderPath: "animation/v1/shots/SH-002_v1.mp4", RenderVersion: 1, DurationSeconds: 7, SourceOutSeconds: 7,
			RecordInSeconds: 5, RecordOutSeconds: 12, TransitionSource: domain.TransitionSourceMotionSpec},
	}
	for i := range rows {
		rows[i].ClipHash = domain.EditClipHash(rows[i])
	}
	return rows
}

func TestEditManifestRepositoryDraftRowsBuildsAndLock(t *testing.T) {
	data := openTestPool(t)
	repo := NewEditManifestRepository(data.pool)
	ctx := context.Background()
	const p = "test-edit-manifest-repository"
	clean := func() {
		if err := data.DeleteProjectData(ctx, p); err != nil {
			t.Errorf("clean: %v", err)
		}
	}
	clean()
	t.Cleanup(clean)

	if _, err := repo.EditDraft(ctx, p); !errors.Is(err, domain.ErrEditNoDraft) {
		t.Fatalf("no draft yet: %v", err)
	}
	refs := domain.EditSourceVersions{ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4, RenderSettings: "1080p60"}
	rec := application.EditManifestRecord{ProjectID: p, Version: 1, InputRefs: refs}
	if err := repo.InsertEditDraft(ctx, rec, editTestRows()); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertEditDraft(ctx, application.EditManifestRecord{ProjectID: p, Version: 2, InputRefs: refs}, nil); !errors.Is(err, domain.ErrEditDraftExists) {
		t.Errorf("a second draft: %v", err)
	}
	rows, err := repo.TimelineRows(ctx, p, 1)
	if err != nil || len(rows) != 2 || rows[0].TransitionType != "fade" || rows[1].TransitionType != "" || rows[1].RecordInSeconds != 5 || rows[0].ClipHash == "" {
		t.Fatalf("rows read back, NULL transition as none: %+v %v", rows, err)
	}

	// A Creator write bumps the row's revision only, and only at the right revision.
	edited, _ := domain.SetEditTransition(rows, "SH-001", "dissolve", 1)
	if err := repo.SaveTimelineRow(ctx, p, 1, edited); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveTimelineRow(ctx, p, 1, edited); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("an old row revision: %v", err)
	}
	rows, _ = repo.TimelineRows(ctx, p, 1)
	if rows[0].Revision != 1 || rows[0].TransitionType != "dissolve" || rows[0].TransitionSource != domain.TransitionSourceCreator {
		t.Fatalf("saved row: %+v", rows[0])
	}

	// Builds: one at a time; a result marks the rows built without touching revisions.
	plan := func(n int) domain.PictureLockPlan {
		return domain.BuildPictureLockPlan(p, 1, n, rows, domain.RenderSettings{Width: 1920, Height: 1080, FPS: 60}, nil)
	}
	b, err := repo.InsertEditBuild(ctx, p, 1, time.Now().Add(-time.Hour), domain.EditBuild{TimelineHash: "t", NarrationHash: "n", Note: "đầu"}, plan)
	if err != nil || b.BuildNo != 1 || b.Status != domain.BuildPending || b.Plan.Output.Dir != "/shared/"+p+"/edit/v1/b1" {
		t.Fatalf("build 1: %+v %v", b, err)
	}
	if _, err := repo.InsertEditBuild(ctx, p, 1, time.Now().Add(-time.Hour), domain.EditBuild{}, plan); !errors.Is(err, domain.ErrEditBuildRunning) {
		t.Errorf("a second build while one runs: %v", err)
	}
	if err := repo.CancelEditBuild(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishEditBuild(ctx, p, 1, domain.EditBuildResult{Status: domain.BuildFailed}); !errors.Is(err, domain.ErrEditBuildFinished) {
		t.Errorf("result of a cancelled build: %v", err)
	}
	if err := repo.CancelEditBuild(ctx, p, 9); !errors.Is(err, domain.ErrUnknownEditBuild) {
		t.Errorf("cancel unknown: %v", err)
	}
	b2, err := repo.InsertEditBuild(ctx, p, 1, time.Now().Add(-time.Hour), domain.EditBuild{TimelineHash: "t", NarrationHash: "n"}, plan)
	if err != nil || b2.BuildNo != 2 {
		t.Fatalf("build 2: %+v %v", b2, err)
	}
	ready := domain.EditBuildResult{Status: domain.BuildReady, VideoPath: "edit/v1/b2/picture-lock-v1.mp4", VoicePath: "edit/v1/b2/voiceover-v1.wav",
		ProjectPath: "edit/v1/b2/edit-project/", DurationSeconds: 12}
	if err := repo.FinishEditBuild(ctx, p, 2, ready); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishEditBuild(ctx, p, 2, ready); !errors.Is(err, domain.ErrEditBuildFinished) {
		t.Errorf("a second result: %v", err)
	}
	if err := repo.FinishEditBuild(ctx, p, 99, ready); !errors.Is(err, domain.ErrUnknownEditBuild) {
		t.Errorf("unknown build: %v", err)
	}
	rows, _ = repo.TimelineRows(ctx, p, 1)
	if rows[0].BuiltBuildNo == nil || *rows[0].BuiltBuildNo != 2 || rows[0].BuiltClipHash != rows[0].ClipHash || rows[0].Revision != 1 {
		t.Errorf("rows marked built by b2 without a revision change: %+v", rows[0])
	}
	builds, err := repo.EditBuilds(ctx, p, 1)
	if err != nil || len(builds) != 2 || builds[0].BuildNo != 2 || builds[0].PictureLockPath != ready.VideoPath || builds[0].EditProjectPath != ready.ProjectPath ||
		builds[1].Status != domain.BuildCancelled || builds[0].Note != "" || builds[1].Note != "đầu" {
		t.Fatalf("build log newest first: %+v %v", builds, err)
	}

	// Approval write and refresh are guarded by the draft revision and row revisions.
	draft, _ := repo.EditDraft(ctx, p)
	draft.Draft.Approval = &domain.EditApproval{ApprovedBy: "creator", ApprovedAt: time.Now().UTC(), BuildNo: 2}
	if err := repo.SaveEditDraft(ctx, draft); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveEditDraft(ctx, draft); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("an old draft revision: %v", err)
	}
	draft, _ = repo.EditDraft(ctx, p)
	if draft.Draft.Approval == nil || draft.Draft.Approval.BuildNo != 2 || draft.Revision != 1 {
		t.Fatalf("approval saved: %+v", draft)
	}
	if err := repo.RefreshEditDraft(ctx, draft, rows, map[string]int{"SH-001": 0, "SH-002": 0}); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("refresh over a row written meanwhile: %v", err)
	}

	// Lock, then nothing is written again.
	doc := domain.EditManifest{SchemaVersion: "1.0", ProjectID: p, Version: 1, Status: domain.EditLocked, PictureLockPath: ready.VideoPath, SourceVersions: refs}
	at := time.Now().UTC()
	draft.Doc, draft.Note, draft.LockedAt = doc, "chốt", &at
	revs := map[string]int{"SH-001": 1, "SH-002": 0}
	if err := repo.LockEditDraft(ctx, draft, map[string]int{"SH-001": 0, "SH-002": 0}); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("lock over a changed row: %v", err)
	}
	if err := repo.LockEditDraft(ctx, draft, revs); err != nil {
		t.Fatal(err)
	}
	if err := repo.LockEditDraft(ctx, draft, revs); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("a locked row is never written again: %v", err)
	}
	if err := repo.SaveTimelineRow(ctx, p, 1, rows[1]); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("a row of a locked version is never written again: %v", err)
	}
	if _, err := repo.InsertEditBuild(ctx, p, 1, time.Now(), domain.EditBuild{}, plan); !errors.Is(err, domain.ErrEditDraftChanged) {
		t.Errorf("no build of a locked version: %v", err)
	}
	versions, err := repo.EditVersions(ctx, p)
	if err != nil || len(versions) != 1 || versions[0].Doc.PictureLockPath != ready.VideoPath || versions[0].Note != "chốt" {
		t.Fatalf("versions: %+v %v", versions, err)
	}
	v1, err := repo.EditVersion(ctx, p, 1)
	if err != nil || v1.Doc.PictureLockPath != ready.VideoPath || v1.InputRefs != refs {
		t.Fatalf("locked v1: %+v %v", v1, err)
	}
	if _, err := repo.EditVersion(ctx, p, 2); !errors.Is(err, domain.ErrNoVersion) {
		t.Errorf("v2: %v", err)
	}
	var lockedBy string
	if err := data.pool.QueryRow(ctx, `SELECT locked_by FROM edit_manifest_versions WHERE project_id = $1 AND version = 1`, p).Scan(&lockedBy); err != nil || lockedBy != "creator" {
		t.Errorf("locked_by %q %v", lockedBy, err)
	}

	// A new draft v2 with fresh rows; a refresh replaces its rows.
	if err := repo.InsertEditDraft(ctx, application.EditManifestRecord{ProjectID: p, Version: 2, InputRefs: refs}, editTestRows()); err != nil {
		t.Fatal(err)
	}
	d2, _ := repo.EditDraft(ctx, p)
	if err := repo.RefreshEditDraft(ctx, d2, editTestRows()[:1], map[string]int{"SH-001": 0, "SH-002": 0}); err != nil {
		t.Fatal(err)
	}
	if rows, _ := repo.TimelineRows(ctx, p, 2); len(rows) != 1 {
		t.Errorf("refresh makes the rows exactly the given ones: %+v", rows)
	}
	if rows, _ := repo.TimelineRows(ctx, p, 1); len(rows) != 2 {
		t.Errorf("rows of v1 stay: %+v", rows)
	}
}
