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

// MotionSpecRepository implements application.MotionStorePort. The draft and
// the locked versions share motion_spec_versions (ADR-0060); the locked
// documents of steps 8 to 12 are read through the asset manifest repository.
type MotionSpecRepository struct {
	*AssetManifestRepository
}

var _ application.MotionStorePort = (*MotionSpecRepository)(nil)

// NewMotionSpecRepository returns the repository over pool.
func NewMotionSpecRepository(pool *pgxpool.Pool) *MotionSpecRepository {
	return &MotionSpecRepository{AssetManifestRepository: NewAssetManifestRepository(pool)}
}

const motionColumns = `version, status, doc, input_refs, creator_fields, next_action_seq, revision, note, locked_at, param_issues`

func scanMotion(row pgx.Row, projectID string) (application.MotionRecord, error) {
	rec := application.MotionRecord{ProjectID: projectID}
	var doc, refs, fields, issues []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &fields, &rec.NextActionSeq, &rec.Revision, &rec.Note, &rec.LockedAt, &issues); err != nil {
		return rec, err
	}
	if err := json.Unmarshal(doc, &rec.Doc); err != nil {
		return rec, fmt.Errorf("read motion-spec v%d: %w", rec.Version, err)
	}
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read motion-spec v%d input refs: %w", rec.Version, err)
	}
	if err := json.Unmarshal(fields, &rec.CreatorFields); err != nil {
		return rec, fmt.Errorf("read motion-spec v%d creator fields: %w", rec.Version, err)
	}
	if err := json.Unmarshal(issues, &rec.ParamIssues); err != nil {
		return rec, fmt.Errorf("read motion-spec v%d param issues: %w", rec.Version, err)
	}
	return rec, nil
}

func motionJSON(rec application.MotionRecord) (doc, refs, fields, issues []byte, err error) {
	if doc, err = json.Marshal(rec.Doc); err != nil {
		return
	}
	if refs, err = json.Marshal(rec.InputRefs); err != nil {
		return
	}
	cf := rec.CreatorFields
	if cf == nil {
		cf = []string{}
	}
	if fields, err = json.Marshal(cf); err != nil {
		return
	}
	pi := rec.ParamIssues
	if pi == nil {
		pi = map[string]string{}
	}
	issues, err = json.Marshal(pi)
	return
}

// MotionDraft returns the draft, or domain.ErrMotionNoDraft.
func (r *MotionSpecRepository) MotionDraft(ctx context.Context, projectID string) (application.MotionRecord, error) {
	rec, err := scanMotion(r.pool.QueryRow(ctx, `SELECT `+motionColumns+` FROM motion_spec_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.MotionRecord{}, domain.ErrMotionNoDraft
	}
	if err != nil {
		return application.MotionRecord{}, fmt.Errorf("read motion-spec draft: %w", err)
	}
	return rec, nil
}

// MotionVersions lists the locked versions without documents, oldest first.
func (r *MotionSpecRepository) MotionVersions(ctx context.Context, projectID string) ([]application.MotionRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at FROM motion_spec_versions
		WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list motion-spec versions: %w", err)
	}
	defer rows.Close()
	var out []application.MotionRecord
	for rows.Next() {
		rec := application.MotionRecord{ProjectID: projectID, Status: domain.MotionRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt); err != nil {
			return nil, fmt.Errorf("scan motion-spec version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// MotionVersion returns one locked version, or domain.ErrNoVersion.
func (r *MotionSpecRepository) MotionVersion(ctx context.Context, projectID string, version int) (application.MotionRecord, error) {
	rec, err := scanMotion(r.pool.QueryRow(ctx, `SELECT `+motionColumns+` FROM motion_spec_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.MotionRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.MotionRecord{}, fmt.Errorf("read motion-spec version: %w", err)
	}
	return rec, nil
}

// InsertMotionDraft adds the draft; the one-draft index or a taken version
// number makes it domain.ErrMotionDraftExists.
func (r *MotionSpecRepository) InsertMotionDraft(ctx context.Context, rec application.MotionRecord) error {
	doc, refs, fields, issues, err := motionJSON(rec)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO motion_spec_versions
		(project_id, version, status, doc, input_refs, creator_fields, next_action_seq, revision, param_issues)
		VALUES ($1, $2, 'draft', $3, $4, $5, $6, 0, $7)`, rec.ProjectID, rec.Version, doc, refs, fields, rec.NextActionSeq, issues)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrMotionDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert motion-spec draft: %w", err)
	}
	return nil
}

// SaveMotionDraft writes the draft when its revision is still rec.Revision and
// returns the new revision.
func (r *MotionSpecRepository) SaveMotionDraft(ctx context.Context, rec application.MotionRecord) (int, error) {
	doc, refs, fields, issues, err := motionJSON(rec)
	if err != nil {
		return 0, err
	}
	var rev int
	err = r.pool.QueryRow(ctx, `UPDATE motion_spec_versions
		SET doc = $3, input_refs = $4, creator_fields = $5, next_action_seq = $6, param_issues = $7, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2 RETURNING revision`,
		rec.ProjectID, rec.Revision, doc, refs, fields, rec.NextActionSeq, issues).Scan(&rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrMotionDraftChanged
	}
	if err != nil {
		return 0, fmt.Errorf("save motion-spec draft: %w", err)
	}
	return rev, nil
}

// LockMotionDraft turns the draft into a locked version when its revision is
// still rec.Revision. A locked row is never written again.
func (r *MotionSpecRepository) LockMotionDraft(ctx context.Context, rec application.MotionRecord) error {
	doc, refs, fields, issues, err := motionJSON(rec)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE motion_spec_versions
		SET status = 'locked', doc = $3, input_refs = $4, creator_fields = $5, next_action_seq = $6, note = $7,
		    locked_at = $8, locked_by = $9, param_issues = $10, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`,
		rec.ProjectID, rec.Revision, doc, refs, fields, rec.NextActionSeq, rec.Note, rec.LockedAt, domain.MotionReviewer, issues)
	if err != nil {
		return fmt.Errorf("lock motion-spec draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrMotionDraftChanged
	}
	return nil
}

// MotionModel returns the video's model of step 13; "" when none is saved.
func (r *MotionSpecRepository) MotionModel(ctx context.Context, projectID string) (string, error) {
	var m string
	err := r.pool.QueryRow(ctx, `SELECT motion_model FROM project_visual WHERE project_id = $1`, projectID).Scan(&m)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read motion model: %w", err)
	}
	return m, nil
}

// SetMotionModel saves the video's model of step 13.
func (r *MotionSpecRepository) SetMotionModel(ctx context.Context, projectID, model string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO project_visual (project_id, motion_model) VALUES ($1, $2)
		ON CONFLICT (project_id) DO UPDATE SET motion_model = EXCLUDED.motion_model, updated_at = now()`, projectID, model)
	if err != nil {
		return fmt.Errorf("save motion model: %w", err)
	}
	return nil
}
