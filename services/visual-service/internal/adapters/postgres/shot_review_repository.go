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

// ShotReviewRepository implements application.ShotReviewStorePort. The draft
// and the locked versions share shot_review_versions (ADR-0060); the locked
// documents of steps 13, 15 and 16 are read through the animation-production
// repository.
type ShotReviewRepository struct {
	*AnimationProductionRepository
}

var _ application.ShotReviewStorePort = (*ShotReviewRepository)(nil)

// NewShotReviewRepository returns the repository over pool.
func NewShotReviewRepository(pool *pgxpool.Pool) *ShotReviewRepository {
	return &ShotReviewRepository{AnimationProductionRepository: NewAnimationProductionRepository(pool)}
}

const shotReviewColumns = `version, status, doc, input_refs, next_issue_seq, revision, note, locked_at`

// scanShotReview reads a version row; doc is the draft's shots and issues or
// the locked document, depending on the row's status.
func scanShotReview(row pgx.Row, projectID string) (application.ShotReviewRecord, error) {
	rec := application.ShotReviewRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.NextIssueSeq, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	var target any = &rec.Draft
	if rec.Status == domain.ShotReviewRowLocked {
		target = &rec.Doc
	}
	if err := json.Unmarshal(doc, target); err != nil {
		return rec, fmt.Errorf("read shot-review v%d: %w", rec.Version, err)
	}
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read shot-review v%d input refs: %w", rec.Version, err)
	}
	rec.Draft = rec.Draft.Normalized()
	return rec, nil
}

func shotReviewJSON(doc any, refs domain.ShotReviewSourceVersions) (rawDoc, rawRefs []byte, err error) {
	if rawDoc, err = json.Marshal(doc); err != nil {
		return
	}
	rawRefs, err = json.Marshal(refs)
	return
}

// ShotReviewDraft returns the draft, or domain.ErrShotReviewNoDraft.
func (r *ShotReviewRepository) ShotReviewDraft(ctx context.Context, projectID string) (application.ShotReviewRecord, error) {
	rec, err := scanShotReview(r.pool.QueryRow(ctx, `SELECT `+shotReviewColumns+` FROM shot_review_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ShotReviewRecord{}, domain.ErrShotReviewNoDraft
	}
	if err != nil {
		return application.ShotReviewRecord{}, fmt.Errorf("read shot-review draft: %w", err)
	}
	return rec, nil
}

// ShotReviewVersions lists the locked versions without documents, with the
// number of approved shots of each, oldest first.
func (r *ShotReviewRepository) ShotReviewVersions(ctx context.Context, projectID string) ([]application.ShotReviewRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at,
			COALESCE(jsonb_array_length(doc->'approval_summary'->'approved_shots'), 0)
		FROM shot_review_versions WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list shot-review versions: %w", err)
	}
	defer rows.Close()
	var out []application.ShotReviewRecord
	for rows.Next() {
		rec := application.ShotReviewRecord{ProjectID: projectID, Status: domain.ShotReviewRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt, &rec.ApprovedCount); err != nil {
			return nil, fmt.Errorf("scan shot-review version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ShotReviewVersion returns one locked version, or domain.ErrNoVersion.
func (r *ShotReviewRepository) ShotReviewVersion(ctx context.Context, projectID string, version int) (application.ShotReviewRecord, error) {
	rec, err := scanShotReview(r.pool.QueryRow(ctx, `SELECT `+shotReviewColumns+` FROM shot_review_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ShotReviewRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.ShotReviewRecord{}, fmt.Errorf("read shot-review version: %w", err)
	}
	return rec, nil
}

// InsertShotReviewDraft adds the draft; the one-draft index or a taken version
// number makes it domain.ErrShotReviewDraftExists.
func (r *ShotReviewRepository) InsertShotReviewDraft(ctx context.Context, rec application.ShotReviewRecord) error {
	doc, refs, err := shotReviewJSON(rec.Draft.Normalized(), rec.InputRefs)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO shot_review_versions
		(project_id, version, status, doc, input_refs, next_issue_seq, revision)
		VALUES ($1, $2, 'draft', $3, $4, $5, 0)`, rec.ProjectID, rec.Version, doc, refs, rec.NextIssueSeq)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrShotReviewDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert shot-review draft: %w", err)
	}
	return nil
}

// SaveShotReviewDraft writes the draft when its revision is still rec.Revision.
func (r *ShotReviewRepository) SaveShotReviewDraft(ctx context.Context, rec application.ShotReviewRecord) error {
	doc, refs, err := shotReviewJSON(rec.Draft.Normalized(), rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE shot_review_versions
		SET doc = $3, input_refs = $4, next_issue_seq = $5, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`,
		rec.ProjectID, rec.Revision, doc, refs, rec.NextIssueSeq)
	if err != nil {
		return fmt.Errorf("save shot-review draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrShotReviewDraftChanged
	}
	return nil
}

// LockShotReviewDraft turns the draft into a locked version holding rec.Doc
// when its revision is still rec.Revision. A locked row is never written again.
func (r *ShotReviewRepository) LockShotReviewDraft(ctx context.Context, rec application.ShotReviewRecord) error {
	doc, refs, err := shotReviewJSON(rec.Doc, rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE shot_review_versions
		SET status = 'locked', doc = $3, input_refs = $4, next_issue_seq = $5, note = $6,
		    locked_at = $7, locked_by = $8, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`,
		rec.ProjectID, rec.Revision, doc, refs, rec.NextIssueSeq, rec.Note, rec.LockedAt, domain.ShotReviewer)
	if err != nil {
		return fmt.Errorf("lock shot-review draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrShotReviewDraftChanged
	}
	return nil
}

// ShotReviewModel returns the video's model of step 17; "" when none is saved.
func (r *ShotReviewRepository) ShotReviewModel(ctx context.Context, projectID string) (string, error) {
	var m string
	err := r.pool.QueryRow(ctx, `SELECT shot_review_model FROM project_visual WHERE project_id = $1`, projectID).Scan(&m)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read shot review model: %w", err)
	}
	return m, nil
}

// SetShotReviewModel saves the video's model of step 17.
func (r *ShotReviewRepository) SetShotReviewModel(ctx context.Context, projectID, model string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO project_visual (project_id, shot_review_model) VALUES ($1, $2)
		ON CONFLICT (project_id) DO UPDATE SET shot_review_model = EXCLUDED.shot_review_model, updated_at = now()`, projectID, model)
	if err != nil {
		return fmt.Errorf("save shot review model: %w", err)
	}
	return nil
}
