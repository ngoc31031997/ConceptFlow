package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"visual/internal/application"
	"visual/internal/domain"
)

// AssetManifestRepository implements application.ManifestStorePort. Its draft
// lives in the shared review_units table and the locked concept and plan are
// read through the sequence repository.
type AssetManifestRepository struct {
	*SequenceRepository
}

var _ application.ManifestStorePort = (*AssetManifestRepository)(nil)

// NewAssetManifestRepository returns the repository over pool.
func NewAssetManifestRepository(pool *pgxpool.Pool) *AssetManifestRepository {
	return &AssetManifestRepository{SequenceRepository: NewSequenceRepository(pool)}
}

// ManifestVersions lists the locked manifests without documents, oldest first.
func (r *AssetManifestRepository) ManifestVersions(ctx context.Context, projectID string) ([]application.ManifestVersionRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT version, concept_version, plan_version, storyboard_version, note, locked_at FROM asset_manifest_versions
		WHERE project_id = $1 ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list asset manifest versions: %w", err)
	}
	defer rows.Close()
	var out []application.ManifestVersionRecord
	for rows.Next() {
		v := application.ManifestVersionRecord{ProjectID: projectID}
		if err := rows.Scan(&v.Version, &v.ConceptVersion, &v.PlanVersion, &v.StoryboardVersion, &v.Note, &v.LockedAt); err != nil {
			return nil, fmt.Errorf("scan asset manifest version: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ManifestVersion returns one locked manifest with its document.
func (r *AssetManifestRepository) ManifestVersion(ctx context.Context, projectID string, version int) (application.ManifestVersionRecord, error) {
	v := application.ManifestVersionRecord{ProjectID: projectID, Version: version}
	err := r.pool.QueryRow(ctx, `
		SELECT concept_version, plan_version, storyboard_version, document, note, locked_at FROM asset_manifest_versions
		WHERE project_id = $1 AND version = $2`, projectID, version).
		Scan(&v.ConceptVersion, &v.PlanVersion, &v.StoryboardVersion, &v.Document, &v.Note, &v.LockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ManifestVersionRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.ManifestVersionRecord{}, fmt.Errorf("read asset manifest version: %w", err)
	}
	return v, nil
}

// InsertManifestVersion adds a locked manifest; versions are never changed.
func (r *AssetManifestRepository) InsertManifestVersion(ctx context.Context, v application.ManifestVersionRecord) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO asset_manifest_versions (project_id, version, concept_version, plan_version, storyboard_version, document, note, locked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		v.ProjectID, v.Version, v.ConceptVersion, v.PlanVersion, v.StoryboardVersion, []byte(v.Document), v.Note, v.LockedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrVersionExists
	}
	if err != nil {
		return fmt.Errorf("insert asset manifest version: %w", err)
	}
	return nil
}
