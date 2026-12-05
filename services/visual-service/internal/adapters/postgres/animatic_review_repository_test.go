package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestAnimaticReviewRepositoryDraftRevisionLockAndOneDraft(t *testing.T) {
	data := openTestPool(t)
	repo := NewAnimaticReviewRepository(data.pool)
	ctx := context.Background()
	const p = "test-animatic-review-repo"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	if _, err := repo.AnimaticDraft(ctx, p); !errors.Is(err, domain.ErrReviewNoDraft) {
		t.Fatalf("no draft yet: want ErrReviewNoDraft, got %v", err)
	}
	rec := application.AnimaticRecord{ProjectID: p, Version: 1, Doc: domain.NewAnimaticReview(p, 1), NextIssueSeq: 1,
		InputRefs: domain.AnimaticSourceVersions{MotionSpec: 2, Storyboard: 3, Script: 4, VisualConcept: 1}}
	if err := repo.InsertAnimaticDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	rec2 := rec
	rec2.Version = 2
	if err := repo.InsertAnimaticDraft(ctx, rec2); !errors.Is(err, domain.ErrReviewDraftExists) {
		t.Fatalf("a second draft: want ErrReviewDraftExists, got %v", err)
	}
	rec.Doc.Issues = []domain.AnimaticIssue{{IssueID: "ANI-001", Severity: "minor", Category: "pacing", ShotIDs: []string{"SH-001"}, Status: "open"}}
	rec.NextIssueSeq = 2
	if err := repo.SaveAnimaticDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveAnimaticDraft(ctx, rec); !errors.Is(err, domain.ErrReviewDraftChanged) {
		t.Fatalf("a stale revision: want ErrReviewDraftChanged, got %v", err)
	}
	got, err := repo.AnimaticDraft(ctx, p)
	if err != nil || got.Revision != 1 || got.NextIssueSeq != 2 || len(got.Doc.Issues) != 1 || got.InputRefs.Script != 4 {
		t.Fatalf("draft read back %+v %v", got, err)
	}
	at := time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)
	got.Note, got.LockedAt = "Duyệt tiền kỳ", &at
	if err := repo.LockAnimaticDraft(ctx, got); err != nil {
		t.Fatal(err)
	}
	versions, err := repo.AnimaticVersions(ctx, p)
	if err != nil || len(versions) != 1 || versions[0].Note != "Duyệt tiền kỳ" {
		t.Fatalf("versions %+v %v", versions, err)
	}
	if _, err := repo.AnimaticVersion(ctx, p, 9); !errors.Is(err, domain.ErrNoVersion) {
		t.Fatalf("unknown version: want ErrNoVersion, got %v", err)
	}
}

func TestAnimaticBuildsNumberInOrderAndFinishOnce(t *testing.T) {
	data := openTestPool(t)
	repo := NewAnimaticReviewRepository(data.pool)
	ctx := context.Background()
	const p = "test-animatic-builds-repo"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	if _, err := repo.LatestAnimaticBuild(ctx, p); !errors.Is(err, domain.ErrUnknownBuild) {
		t.Fatalf("no build yet: want ErrUnknownBuild, got %v", err)
	}
	planOf := func(n int) (domain.AnimaticPlan, error) {
		return domain.AnimaticPlan{Output: domain.AnimaticPlanOutput{VideoPath: domain.SharedPath(p, domain.AnimaticVideoFile(n))}}, nil
	}
	refs := domain.AnimaticBuildRefs{MotionSpec: 2, VoiceHash: "h"}
	b1, err := repo.InsertAnimaticBuild(ctx, p, planOf, refs)
	if err != nil || b1.BuildNo != 1 || b1.Status != domain.BuildPending || b1.Plan.Output.VideoPath != "/shared/"+p+"/animatic/animatic-v1.mp4" {
		t.Fatalf("first build %+v %v", b1, err)
	}
	refused := errors.New("no plan")
	if _, err := repo.InsertAnimaticBuild(ctx, p, func(int) (domain.AnimaticPlan, error) { return domain.AnimaticPlan{}, refused }, refs); !errors.Is(err, refused) {
		t.Fatalf("a plan error should add nothing, got %v", err)
	}
	b2, err := repo.InsertAnimaticBuild(ctx, p, planOf, refs)
	if err != nil || b2.BuildNo != 2 {
		t.Fatalf("second build %+v %v", b2, err)
	}
	ready := domain.AnimaticBuildResult{Status: domain.BuildReady, AnimaticPath: "/shared/x.mp4", VoiceoverTempPath: "/shared/x.wav", DurationSeconds: 8}
	if err := repo.FinishAnimaticBuild(ctx, p, 2, ready); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishAnimaticBuild(ctx, p, 2, ready); !errors.Is(err, domain.ErrBuildFinished) {
		t.Fatalf("a second outcome: want ErrBuildFinished, got %v", err)
	}
	if err := repo.FinishAnimaticBuild(ctx, p, 7, ready); !errors.Is(err, domain.ErrUnknownBuild) {
		t.Fatalf("an unknown build: want ErrUnknownBuild, got %v", err)
	}
	latest, err := repo.LatestAnimaticBuild(ctx, p)
	if err != nil || latest.BuildNo != 2 || latest.Status != domain.BuildReady || latest.FinishedAt == nil || latest.InputRefs.VoiceHash != "h" {
		t.Fatalf("latest build %+v %v", latest, err)
	}
	if err := repo.SetAnimaticModel(ctx, p, "ollama"); err != nil {
		t.Fatal(err)
	}
	if m, err := repo.AnimaticModel(ctx, p); err != nil || m != "ollama" {
		t.Fatalf("model %q %v", m, err)
	}
}
