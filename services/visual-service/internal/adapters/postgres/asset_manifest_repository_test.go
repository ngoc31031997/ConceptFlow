package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestAssetManifestRepositoryKeepsLockedVersions(t *testing.T) {
	data := openTestPool(t)
	repo := NewAssetManifestRepository(data.pool)
	ctx := context.Background()
	const p = "test-asset-manifest-repo"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	if _, err := repo.ManifestVersion(ctx, p, 1); !errors.Is(err, domain.ErrNoVersion) {
		t.Fatalf("a video with no locked manifest: want ErrNoVersion, got %v", err)
	}
	rec := application.ManifestVersionRecord{ProjectID: p, Version: 1, ConceptVersion: 2, PlanVersion: 3, StoryboardVersion: 4,
		Document: []byte(`{"document_id":"asset-manifest-v1"}`), Note: "n", LockedAt: time.Now()}
	if err := repo.InsertManifestVersion(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertManifestVersion(ctx, rec); !errors.Is(err, domain.ErrVersionExists) {
		t.Fatalf("a taken version number: want ErrVersionExists, got %v", err)
	}
	list, err := repo.ManifestVersions(ctx, p)
	if err != nil || len(list) != 1 || list[0].StoryboardVersion != 4 || list[0].Document != nil {
		t.Fatalf("the version list without documents: %+v %v", list, err)
	}
	got, err := repo.ManifestVersion(ctx, p, 1)
	if err != nil || got.PlanVersion != 3 || string(got.Document) != `{"document_id": "asset-manifest-v1"}` {
		t.Fatalf("the locked version with its document: %+v %v", got, err)
	}
}
