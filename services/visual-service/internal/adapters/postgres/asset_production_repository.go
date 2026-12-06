package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"visual/internal/application"
	"visual/internal/domain"
)

// AssetProductionRepository implements application.AssetProductionStorePort.
// The draft and the locked versions share asset_production_versions
// (ADR-0060); the locked documents of steps 8 to 14 are read through the
// animatic-review repository.
type AssetProductionRepository struct {
	*AnimaticReviewRepository
}

var _ application.AssetProductionStorePort = (*AssetProductionRepository)(nil)

// NewAssetProductionRepository returns the repository over pool.
func NewAssetProductionRepository(pool *pgxpool.Pool) *AssetProductionRepository {
	return &AssetProductionRepository{AnimaticReviewRepository: NewAnimaticReviewRepository(pool)}
}

const productionColumns = `version, status, doc, input_refs, revision, note, locked_at`

// scanProduction reads a row; doc is the draft's completions or the locked
// document, depending on the row's status.
func scanProduction(row pgx.Row, projectID string) (application.AssetProductionRecord, error) {
	rec := application.AssetProductionRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	var target any = &rec.Draft
	if rec.Status == application.AssetProductionRowLocked {
		target = &rec.Doc
	}
	if err := json.Unmarshal(doc, target); err != nil {
		return rec, fmt.Errorf("read asset-production v%d: %w", rec.Version, err)
	}
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read asset-production v%d input refs: %w", rec.Version, err)
	}
	if rec.Draft.Assets == nil {
		rec.Draft.Assets = []domain.AssetCompletionRecord{}
	}
	return rec, nil
}

func productionJSON(doc any, refs domain.AssetProductionSourceVersions) (rawDoc, rawRefs []byte, err error) {
	if rawDoc, err = json.Marshal(doc); err != nil {
		return
	}
	rawRefs, err = json.Marshal(refs)
	return
}

func draftDoc(rec application.AssetProductionRecord) domain.AssetProductionDraft {
	d := rec.Draft
	if d.Assets == nil {
		d.Assets = []domain.AssetCompletionRecord{}
	}
	return d
}

// ProductionDraft returns the draft, or domain.ErrProductionNoDraft.
func (r *AssetProductionRepository) ProductionDraft(ctx context.Context, projectID string) (application.AssetProductionRecord, error) {
	rec, err := scanProduction(r.pool.QueryRow(ctx, `SELECT `+productionColumns+` FROM asset_production_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.AssetProductionRecord{}, domain.ErrProductionNoDraft
	}
	if err != nil {
		return application.AssetProductionRecord{}, fmt.Errorf("read asset-production draft: %w", err)
	}
	return rec, nil
}

// ProductionVersions lists the locked versions without documents, oldest first.
func (r *AssetProductionRepository) ProductionVersions(ctx context.Context, projectID string) ([]application.AssetProductionRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at FROM asset_production_versions
		WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list asset-production versions: %w", err)
	}
	defer rows.Close()
	var out []application.AssetProductionRecord
	for rows.Next() {
		rec := application.AssetProductionRecord{ProjectID: projectID, Status: application.AssetProductionRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt); err != nil {
			return nil, fmt.Errorf("scan asset-production version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ProductionVersion returns one locked version, or domain.ErrNoVersion.
func (r *AssetProductionRepository) ProductionVersion(ctx context.Context, projectID string, version int) (application.AssetProductionRecord, error) {
	rec, err := scanProduction(r.pool.QueryRow(ctx, `SELECT `+productionColumns+` FROM asset_production_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.AssetProductionRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.AssetProductionRecord{}, fmt.Errorf("read asset-production version: %w", err)
	}
	return rec, nil
}

// InsertProductionDraft adds the draft; the one-draft index or a taken version
// number makes it domain.ErrProductionDraftExists.
func (r *AssetProductionRepository) InsertProductionDraft(ctx context.Context, rec application.AssetProductionRecord) error {
	doc, refs, err := productionJSON(draftDoc(rec), rec.InputRefs)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO asset_production_versions (project_id, version, status, doc, input_refs, revision)
		VALUES ($1, $2, 'draft', $3, $4, 0)`, rec.ProjectID, rec.Version, doc, refs)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrProductionDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert asset-production draft: %w", err)
	}
	return nil
}

// SaveProductionDraft writes the draft's completions and pins when its
// revision is still rec.Revision.
func (r *AssetProductionRepository) SaveProductionDraft(ctx context.Context, rec application.AssetProductionRecord) error {
	doc, refs, err := productionJSON(draftDoc(rec), rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE asset_production_versions
		SET doc = $3, input_refs = $4, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`, rec.ProjectID, rec.Revision, doc, refs)
	if err != nil {
		return fmt.Errorf("save asset-production draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrProductionDraftChanged
	}
	return nil
}

// LockProductionDraft turns the draft into the locked document rec.Doc in one
// statement when its revision is still rec.Revision. A locked row is never
// written again.
func (r *AssetProductionRepository) LockProductionDraft(ctx context.Context, rec application.AssetProductionRecord) error {
	doc, refs, err := productionJSON(rec.Doc, rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE asset_production_versions
		SET status = 'locked', doc = $3, input_refs = $4, note = $5, locked_at = $6, locked_by = $7,
		    revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`,
		rec.ProjectID, rec.Revision, doc, refs, rec.Note, rec.LockedAt, domain.AssetProductionReviewer)
	if err != nil {
		return fmt.Errorf("lock asset-production draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrProductionDraftChanged
	}
	return nil
}
