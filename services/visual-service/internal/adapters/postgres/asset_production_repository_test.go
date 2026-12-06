package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestAssetProductionRepositoryDraftRevisionLockAndOneDraft(t *testing.T) {
	data := openTestPool(t)
	repo := NewAssetProductionRepository(data.pool)
	ctx := context.Background()
	const p = "test-asset-production-repo"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	if _, err := repo.ProductionDraft(ctx, p); !errors.Is(err, domain.ErrProductionNoDraft) {
		t.Fatalf("no draft yet: want ErrProductionNoDraft, got %v", err)
	}
	refs := domain.AssetProductionSourceVersions{AssetManifest: 2, MotionSpec: 3, VisualConcept: 1, Storyboard: 4, AnimaticReview: 1}
	rec := application.AssetProductionRecord{ProjectID: p, Version: 1, InputRefs: refs}
	if err := repo.InsertProductionDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	rec2 := rec
	rec2.Version = 2
	if err := repo.InsertProductionDraft(ctx, rec2); !errors.Is(err, domain.ErrProductionDraftExists) {
		t.Fatalf("a second draft: want ErrProductionDraftExists, got %v", err)
	}
	at := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	rec.Draft.Assets = []domain.AssetCompletionRecord{{AssetID: "AST-A-001", Completion: &domain.AssetCompletion{Version: 2, CompletedAt: at, Note: "ok"}}}
	if err := repo.SaveProductionDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveProductionDraft(ctx, rec); !errors.Is(err, domain.ErrProductionDraftChanged) {
		t.Fatalf("a stale revision: want ErrProductionDraftChanged, got %v", err)
	}
	got, err := repo.ProductionDraft(ctx, p)
	if err != nil || got.Revision != 1 || got.InputRefs != refs || got.Draft.Completions()["AST-A-001"].Note != "ok" {
		t.Fatalf("draft read back: %+v, %v", got, err)
	}

	doc := domain.AssetProduction{SchemaVersion: "1.0", ProjectID: p, Version: 1, Status: domain.AssetProductionLocked,
		Assets: []domain.ProductionAsset{{AssetID: "AST-A-001", FilePath: domain.AssetProductionFilePath(1, "AST-A-001")}}}
	got.Doc, got.Note, got.LockedAt = doc, "xong", &at
	stale := got
	stale.Revision = 0
	if err := repo.LockProductionDraft(ctx, stale); !errors.Is(err, domain.ErrProductionDraftChanged) {
		t.Fatalf("lock over a stale revision: want ErrProductionDraftChanged, got %v", err)
	}
	if err := repo.LockProductionDraft(ctx, got); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ProductionDraft(ctx, p); !errors.Is(err, domain.ErrProductionNoDraft) {
		t.Fatalf("after lock: want no draft, got %v", err)
	}
	versions, err := repo.ProductionVersions(ctx, p)
	if err != nil || len(versions) != 1 || versions[0].Note != "xong" {
		t.Fatalf("versions: %+v, %v", versions, err)
	}
	locked, err := repo.ProductionVersion(ctx, p, 1)
	if err != nil || locked.Doc.Assets[0].FilePath != "asset-production/v1/AST-A-001.tsx" || locked.InputRefs != refs {
		t.Fatalf("locked version: %+v, %v", locked, err)
	}
	if _, err := repo.ProductionVersion(ctx, p, 9); !errors.Is(err, domain.ErrNoVersion) {
		t.Fatalf("unknown version: want ErrNoVersion, got %v", err)
	}
	if err := data.DeleteProjectData(ctx, p); err != nil {
		t.Fatal(err)
	}
	if v, _ := repo.ProductionVersions(ctx, p); len(v) != 0 {
		t.Fatalf("project delete left rows: %+v", v)
	}
}
