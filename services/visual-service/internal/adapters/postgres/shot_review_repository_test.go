package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestShotReviewRepositoryDraftLockAndModel(t *testing.T) {
	data := openTestPool(t)
	repo := NewShotReviewRepository(data.pool)
	ctx := context.Background()
	const p = "test-shot-review-repository"
	clean := func() {
		for _, table := range []string{"shot_review_versions", "project_visual"} {
			if _, err := data.pool.Exec(ctx, "DELETE FROM "+table+" WHERE project_id = $1", p); err != nil {
				t.Errorf("clean %s: %v", table, err)
			}
		}
	}
	clean()
	t.Cleanup(clean)

	if _, err := repo.ShotReviewDraft(ctx, p); !errors.Is(err, domain.ErrShotReviewNoDraft) {
		t.Fatalf("no draft yet: %v", err)
	}
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	draft := domain.ShotReviewDraft{}.Normalized()
	draft.Repin([]domain.AnimationShot{{ShotID: "SH-001", Version: 1, RenderPath: "animation/v1/shots/SH-001_v1.mp4"}}, at)
	seq := 1
	if _, err := draft.AddIssue(domain.ShotIssueInput{ShotID: "SH-001", Severity: "minor", Issue: "x", Action: "y"}, domain.IssueSourceCreator, &seq, at); err != nil {
		t.Fatal(err)
	}
	refs := domain.ShotReviewSourceVersions{AnimationProduction: 1, MotionSpec: 2, Storyboard: 3, VisualConcept: 4, AssetProduction: 1}
	rec := application.ShotReviewRecord{ProjectID: p, Version: 1, Status: domain.ShotReviewRowDraft, Draft: draft, InputRefs: refs, NextIssueSeq: seq}
	if err := repo.InsertShotReviewDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertShotReviewDraft(ctx, application.ShotReviewRecord{ProjectID: p, Version: 2, InputRefs: refs}); !errors.Is(err, domain.ErrShotReviewDraftExists) {
		t.Errorf("a second draft: %v", err)
	}
	got, err := repo.ShotReviewDraft(ctx, p)
	if err != nil || got.Revision != 0 || got.NextIssueSeq != 2 || got.InputRefs != refs || len(got.Draft.Issues) != 1 ||
		got.Draft.Issues[0].IssueID != "SR-001" || got.Draft.Shots[0].Decision != domain.ShotPending || !got.Draft.Issues[0].CreatedAt.Equal(at) {
		t.Fatalf("read draft: %+v %v", got, err)
	}

	if err := got.Draft.SetDecision("SH-001", domain.ShotApprove, "", at); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveShotReviewDraft(ctx, got); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveShotReviewDraft(ctx, got); !errors.Is(err, domain.ErrShotReviewDraftChanged) {
		t.Errorf("a write on an old revision: %v", err)
	}
	got, err = repo.ShotReviewDraft(ctx, p)
	if err != nil || got.Revision != 1 || got.Draft.Shots[0].Decision != domain.ShotApprove {
		t.Fatalf("saved: %+v %v", got, err)
	}

	got.Note, got.LockedAt = "xong", &at
	got.Doc = domain.LockShotReview(domain.BuildShotReview(p, 1, refs, got.Draft), at, "xong")
	if err := repo.LockShotReviewDraft(ctx, got); err != nil {
		t.Fatal(err)
	}
	if err := repo.LockShotReviewDraft(ctx, got); !errors.Is(err, domain.ErrShotReviewDraftChanged) {
		t.Errorf("a locked row is never written again: %v", err)
	}
	if err := repo.SaveShotReviewDraft(ctx, got); !errors.Is(err, domain.ErrShotReviewDraftChanged) {
		t.Errorf("save after lock: %v", err)
	}
	var lockedBy string
	if err := data.pool.QueryRow(ctx, `SELECT locked_by FROM shot_review_versions WHERE project_id = $1 AND version = 1`, p).Scan(&lockedBy); err != nil || lockedBy != "creator" {
		t.Errorf("locked_by %q %v", lockedBy, err)
	}
	versions, err := repo.ShotReviewVersions(ctx, p)
	if err != nil || len(versions) != 1 || versions[0].Version != 1 || versions[0].Note != "xong" || versions[0].ApprovedCount != 1 {
		t.Fatalf("versions: %+v %v", versions, err)
	}
	v, err := repo.ShotReviewVersion(ctx, p, 1)
	if err != nil || v.Doc.Status != domain.ShotReviewLocked || v.Doc.ApprovalSummary == nil || v.Doc.ApprovalSummary.ApprovedShots[0] != "SH-001" ||
		v.NextIssueSeq != 2 || v.InputRefs != refs {
		t.Fatalf("locked version: %+v %v", v, err)
	}
	if _, err := repo.ShotReviewVersion(ctx, p, 2); !errors.Is(err, domain.ErrNoVersion) {
		t.Errorf("unknown version: %v", err)
	}
	if err := repo.InsertShotReviewDraft(ctx, application.ShotReviewRecord{ProjectID: p, Version: 1, InputRefs: refs}); !errors.Is(err, domain.ErrShotReviewDraftExists) {
		t.Errorf("a taken version number: %v", err)
	}
	if err := repo.InsertShotReviewDraft(ctx, application.ShotReviewRecord{ProjectID: p, Version: 2, InputRefs: refs, NextIssueSeq: 2}); err != nil {
		t.Errorf("unlock opens v2: %v", err)
	}

	if m, err := repo.ShotReviewModel(ctx, p); err != nil || m != "" {
		t.Fatalf("no model yet: %q %v", m, err)
	}
	if err := repo.SetShotReviewModel(ctx, p, "deepseek-chat"); err != nil {
		t.Fatal(err)
	}
	if m, err := repo.ShotReviewModel(ctx, p); err != nil || m != "deepseek-chat" {
		t.Errorf("saved model: %q %v", m, err)
	}
}
