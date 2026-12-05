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

// AnimaticReviewRepository implements application.AnimaticStorePort. The
// draft and the locked versions share animatic_review_versions (ADR-0060);
// every build is a row of animatic_builds; the locked motion-spec and visual
// concept are read through the motion-spec repository.
type AnimaticReviewRepository struct {
	*MotionSpecRepository
}

var _ application.AnimaticStorePort = (*AnimaticReviewRepository)(nil)

// NewAnimaticReviewRepository returns the repository over pool.
func NewAnimaticReviewRepository(pool *pgxpool.Pool) *AnimaticReviewRepository {
	return &AnimaticReviewRepository{MotionSpecRepository: NewMotionSpecRepository(pool)}
}

const animaticColumns = `version, status, doc, input_refs, next_issue_seq, revision, note, locked_at`

func scanAnimatic(row pgx.Row, projectID string) (application.AnimaticRecord, error) {
	rec := application.AnimaticRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.NextIssueSeq, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	if err := json.Unmarshal(doc, &rec.Doc); err != nil {
		return rec, fmt.Errorf("read animatic-review v%d: %w", rec.Version, err)
	}
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read animatic-review v%d input refs: %w", rec.Version, err)
	}
	if rec.Doc.Issues == nil {
		rec.Doc.Issues = []domain.AnimaticIssue{}
	}
	return rec, nil
}

func animaticJSON(rec application.AnimaticRecord) (doc, refs []byte, err error) {
	if doc, err = json.Marshal(rec.Doc); err != nil {
		return
	}
	refs, err = json.Marshal(rec.InputRefs)
	return
}

// AnimaticDraft returns the draft, or domain.ErrReviewNoDraft.
func (r *AnimaticReviewRepository) AnimaticDraft(ctx context.Context, projectID string) (application.AnimaticRecord, error) {
	rec, err := scanAnimatic(r.pool.QueryRow(ctx, `SELECT `+animaticColumns+` FROM animatic_review_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.AnimaticRecord{}, domain.ErrReviewNoDraft
	}
	if err != nil {
		return application.AnimaticRecord{}, fmt.Errorf("read animatic-review draft: %w", err)
	}
	return rec, nil
}

// AnimaticVersions lists the locked versions without documents, oldest first.
func (r *AnimaticReviewRepository) AnimaticVersions(ctx context.Context, projectID string) ([]application.AnimaticRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at FROM animatic_review_versions
		WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list animatic-review versions: %w", err)
	}
	defer rows.Close()
	var out []application.AnimaticRecord
	for rows.Next() {
		rec := application.AnimaticRecord{ProjectID: projectID, Status: domain.AnimaticRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt); err != nil {
			return nil, fmt.Errorf("scan animatic-review version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// AnimaticVersion returns one locked version, or domain.ErrNoVersion.
func (r *AnimaticReviewRepository) AnimaticVersion(ctx context.Context, projectID string, version int) (application.AnimaticRecord, error) {
	rec, err := scanAnimatic(r.pool.QueryRow(ctx, `SELECT `+animaticColumns+` FROM animatic_review_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.AnimaticRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.AnimaticRecord{}, fmt.Errorf("read animatic-review version: %w", err)
	}
	return rec, nil
}

// InsertAnimaticDraft adds the draft; the one-draft index or a taken version
// number makes it domain.ErrReviewDraftExists.
func (r *AnimaticReviewRepository) InsertAnimaticDraft(ctx context.Context, rec application.AnimaticRecord) error {
	doc, refs, err := animaticJSON(rec)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO animatic_review_versions
		(project_id, version, status, doc, input_refs, next_issue_seq, revision)
		VALUES ($1, $2, 'draft', $3, $4, $5, 0)`, rec.ProjectID, rec.Version, doc, refs, rec.NextIssueSeq)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrReviewDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert animatic-review draft: %w", err)
	}
	return nil
}

// SaveAnimaticDraft writes the draft when its revision is still rec.Revision.
func (r *AnimaticReviewRepository) SaveAnimaticDraft(ctx context.Context, rec application.AnimaticRecord) error {
	doc, refs, err := animaticJSON(rec)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE animatic_review_versions
		SET doc = $3, input_refs = $4, next_issue_seq = $5, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`,
		rec.ProjectID, rec.Revision, doc, refs, rec.NextIssueSeq)
	if err != nil {
		return fmt.Errorf("save animatic-review draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrReviewDraftChanged
	}
	return nil
}

// LockAnimaticDraft turns the draft into a locked version when its revision is
// still rec.Revision. A locked row is never written again.
func (r *AnimaticReviewRepository) LockAnimaticDraft(ctx context.Context, rec application.AnimaticRecord) error {
	doc, refs, err := animaticJSON(rec)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE animatic_review_versions
		SET status = 'locked', doc = $3, input_refs = $4, next_issue_seq = $5, note = $6,
		    locked_at = $7, locked_by = $8, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`,
		rec.ProjectID, rec.Revision, doc, refs, rec.NextIssueSeq, rec.Note, rec.LockedAt, domain.AnimaticReviewer)
	if err != nil {
		return fmt.Errorf("lock animatic-review draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrReviewDraftChanged
	}
	return nil
}

const buildColumns = `build_no, status, plan, input_refs, animatic_path, voiceover_temp_path, duration_seconds, error, requested_at, finished_at`

func scanBuild(row pgx.Row) (domain.AnimaticBuild, error) {
	var b domain.AnimaticBuild
	var plan, refs []byte
	if err := row.Scan(&b.BuildNo, &b.Status, &plan, &refs, &b.AnimaticPath, &b.VoiceoverTempPath, &b.DurationSeconds,
		&b.Error, &b.RequestedAt, &b.FinishedAt); err != nil {
		return b, err
	}
	if err := json.Unmarshal(plan, &b.Plan); err != nil {
		return b, fmt.Errorf("read animatic build %d plan: %w", b.BuildNo, err)
	}
	if err := json.Unmarshal(refs, &b.InputRefs); err != nil {
		return b, fmt.Errorf("read animatic build %d input refs: %w", b.BuildNo, err)
	}
	return b, nil
}

func buildOrUnknown(b domain.AnimaticBuild, err error) (domain.AnimaticBuild, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AnimaticBuild{}, domain.ErrUnknownBuild
	}
	if err != nil {
		return domain.AnimaticBuild{}, fmt.Errorf("read animatic build: %w", err)
	}
	return b, nil
}

// LatestAnimaticBuild returns the newest build, or domain.ErrUnknownBuild.
func (r *AnimaticReviewRepository) LatestAnimaticBuild(ctx context.Context, projectID string) (domain.AnimaticBuild, error) {
	return buildOrUnknown(scanBuild(r.pool.QueryRow(ctx, `SELECT `+buildColumns+` FROM animatic_builds
		WHERE project_id = $1 ORDER BY build_no DESC LIMIT 1`, projectID)))
}

// AnimaticBuild returns build n, or domain.ErrUnknownBuild.
func (r *AnimaticReviewRepository) AnimaticBuild(ctx context.Context, projectID string, buildNo int) (domain.AnimaticBuild, error) {
	return buildOrUnknown(scanBuild(r.pool.QueryRow(ctx, `SELECT `+buildColumns+` FROM animatic_builds
		WHERE project_id = $1 AND build_no = $2`, projectID, buildNo)))
}

// InsertAnimaticBuild adds a pending build with the next number. The number is
// taken under a per-video lock, so two builds never share one; plan makes the
// build's plan from its number, and an error from it adds nothing.
func (r *AnimaticReviewRepository) InsertAnimaticBuild(ctx context.Context, projectID string,
	plan func(buildNo int) (domain.AnimaticPlan, error), refs domain.AnimaticBuildRefs) (domain.AnimaticBuild, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.AnimaticBuild{}, fmt.Errorf("begin animatic build: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('animatic_builds:' || $1))`, projectID); err != nil {
		return domain.AnimaticBuild{}, fmt.Errorf("lock animatic builds: %w", err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(build_no), 0) + 1 FROM animatic_builds WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		return domain.AnimaticBuild{}, fmt.Errorf("next animatic build: %w", err)
	}
	p, err := plan(n)
	if err != nil {
		return domain.AnimaticBuild{}, err
	}
	rawPlan, err := json.Marshal(p)
	if err != nil {
		return domain.AnimaticBuild{}, err
	}
	rawRefs, err := json.Marshal(refs)
	if err != nil {
		return domain.AnimaticBuild{}, err
	}
	b, err := scanBuild(tx.QueryRow(ctx, `INSERT INTO animatic_builds (project_id, build_no, status, plan, input_refs)
		VALUES ($1, $2, 'pending', $3, $4) RETURNING `+buildColumns, projectID, n, rawPlan, rawRefs))
	if err != nil {
		return domain.AnimaticBuild{}, fmt.Errorf("insert animatic build: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.AnimaticBuild{}, fmt.Errorf("commit animatic build: %w", err)
	}
	return b, nil
}

// FinishAnimaticBuild records the outcome of a pending or running build.
func (r *AnimaticReviewRepository) FinishAnimaticBuild(ctx context.Context, projectID string, buildNo int, result domain.AnimaticBuildResult) error {
	tag, err := r.pool.Exec(ctx, `UPDATE animatic_builds
		SET status = $3, animatic_path = $4, voiceover_temp_path = $5, duration_seconds = $6, error = $7, finished_at = now()
		WHERE project_id = $1 AND build_no = $2 AND status IN ('pending', 'running')`,
		projectID, buildNo, result.Status, result.AnimaticPath, result.VoiceoverTempPath, result.DurationSeconds, result.Error)
	if err != nil {
		return fmt.Errorf("finish animatic build: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	if _, err := r.AnimaticBuild(ctx, projectID, buildNo); err != nil {
		return err
	}
	return domain.ErrBuildFinished
}

// AnimaticModel returns the video's model of step 14; "" when none is saved.
func (r *AnimaticReviewRepository) AnimaticModel(ctx context.Context, projectID string) (string, error) {
	var m string
	err := r.pool.QueryRow(ctx, `SELECT animatic_review_model FROM project_visual WHERE project_id = $1`, projectID).Scan(&m)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read animatic review model: %w", err)
	}
	return m, nil
}

// SetAnimaticModel saves the video's model of step 14.
func (r *AnimaticReviewRepository) SetAnimaticModel(ctx context.Context, projectID, model string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO project_visual (project_id, animatic_review_model) VALUES ($1, $2)
		ON CONFLICT (project_id) DO UPDATE SET animatic_review_model = EXCLUDED.animatic_review_model, updated_at = now()`, projectID, model)
	if err != nil {
		return fmt.Errorf("save animatic review model: %w", err)
	}
	return nil
}
