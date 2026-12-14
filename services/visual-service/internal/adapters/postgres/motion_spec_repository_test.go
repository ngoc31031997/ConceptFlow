package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestMotionSpecRepositoryDraftRevisionLockAndOneDraft(t *testing.T) {
	data := openTestPool(t)
	repo := NewMotionSpecRepository(data.pool)
	ctx := context.Background()
	const p = "test-motion-spec-repo"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	if _, err := repo.MotionDraft(ctx, p); !errors.Is(err, domain.ErrMotionNoDraft) {
		t.Fatalf("no draft yet: want ErrMotionNoDraft, got %v", err)
	}
	rec := application.MotionRecord{ProjectID: p, Version: 1, Doc: domain.NewMotionSpec(p, 1), NextActionSeq: 1,
		InputRefs: domain.MotionInputRefs{Beats: map[string]domain.MotionBeatRef{}}}
	if err := repo.InsertMotionDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	rec2 := rec
	rec2.Version = 2
	if err := repo.InsertMotionDraft(ctx, rec2); !errors.Is(err, domain.ErrMotionDraftExists) {
		t.Fatalf("a second draft: want ErrMotionDraftExists, got %v", err)
	}
	if got, err := repo.MotionDraft(ctx, p); err != nil || got.ParamIssues == nil || len(got.ParamIssues) != 0 {
		t.Fatalf("a new draft has no param issues: %+v %v", got.ParamIssues, err)
	}
	rec.CreatorFields = []string{"SH-001.duration_seconds"}
	rec.ParamIssues = map[string]string{"ACT-001": "AI không ghi params"}
	rev, err := repo.SaveMotionDraft(ctx, rec)
	if err != nil || rev != 1 {
		t.Fatalf("first save: rev %d %v", rev, err)
	}
	if _, err := repo.SaveMotionDraft(ctx, rec); !errors.Is(err, domain.ErrMotionDraftChanged) {
		t.Fatalf("a stale revision: want ErrMotionDraftChanged, got %v", err)
	}
	got, err := repo.MotionDraft(ctx, p)
	if err != nil || got.Revision != 1 || len(got.CreatorFields) != 1 || got.ParamIssues["ACT-001"] != "AI không ghi params" {
		t.Fatalf("the saved draft: %+v %v", got, err)
	}
	at := time.Now().UTC()
	got.LockedAt, got.Note = &at, "n"
	if err := repo.LockMotionDraft(ctx, got); err != nil {
		t.Fatal(err)
	}
	list, err := repo.MotionVersions(ctx, p)
	if err != nil || len(list) != 1 || list[0].Version != 1 {
		t.Fatalf("one locked version: %+v %v", list, err)
	}
	if _, err := repo.MotionVersion(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.MotionDraft(ctx, p); !errors.Is(err, domain.ErrMotionNoDraft) {
		t.Fatalf("after the lock there is no draft, got %v", err)
	}
}

func TestMotionSpecRepositoryModelIsTheVideosOwn(t *testing.T) {
	data := openTestPool(t)
	repo := NewMotionSpecRepository(data.pool)
	ctx := context.Background()
	const p = "test-motion-spec-model"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	if m, err := repo.MotionModel(ctx, p); err != nil || m != "" {
		t.Fatalf("a video with no model of its own: %q %v", m, err)
	}
	if err := repo.SetSequenceModel(ctx, p, "ollama"); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetMotionModel(ctx, p, "deepseek-chat"); err != nil {
		t.Fatal(err)
	}
	if m, _ := repo.MotionModel(ctx, p); m != "deepseek-chat" {
		t.Errorf("the motion model is its own, got %q", m)
	}
	if m, _ := repo.SequenceModel(ctx, p); m != "ollama" {
		t.Errorf("saving the motion model must not touch the sequence model, got %q", m)
	}
}
