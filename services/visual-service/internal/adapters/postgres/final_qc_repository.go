package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"visual/internal/application"
	"visual/internal/domain"
)

// FinalQCRepository implements application.FinalQCStorePort. The draft and
// the locked versions share final_qc_versions (ADR-0060); every measurement
// of the final video is a row of final_qc_measures; the locked documents of
// steps 13 to 19 are read through the sound-mix repository.
type FinalQCRepository struct {
	*SoundMixRepository
}

var _ application.FinalQCStorePort = (*FinalQCRepository)(nil)

// NewFinalQCRepository returns the repository over pool.
func NewFinalQCRepository(pool *pgxpool.Pool) *FinalQCRepository {
	return &FinalQCRepository{SoundMixRepository: NewSoundMixRepository(pool)}
}

const finalQCColumns = `version, status, doc, input_refs, revision, note, locked_at`

// scanFinalQC reads a version row; doc is the draft or the locked document,
// depending on the row's status.
func scanFinalQC(row pgx.Row, projectID string) (application.FinalQCRecord, error) {
	rec := application.FinalQCRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	var target any = &rec.Draft
	if rec.Status == domain.FinalQCRowLocked {
		target = &rec.Doc
	}
	if err := json.Unmarshal(doc, target); err != nil {
		return rec, fmt.Errorf("read final-qc v%d: %w", rec.Version, err)
	}
	rec.Draft.Normalize()
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read final-qc v%d input refs: %w", rec.Version, err)
	}
	return rec, nil
}

// FinalQCDraft returns the draft, or domain.ErrFinalQCNoDraft.
func (r *FinalQCRepository) FinalQCDraft(ctx context.Context, projectID string) (application.FinalQCRecord, error) {
	rec, err := scanFinalQC(r.pool.QueryRow(ctx, `SELECT `+finalQCColumns+` FROM final_qc_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.FinalQCRecord{}, domain.ErrFinalQCNoDraft
	}
	if err != nil {
		return application.FinalQCRecord{}, fmt.Errorf("read final-qc draft: %w", err)
	}
	return rec, nil
}

// FinalQCVersions lists the locked versions with the Creator's gate and the
// machine's suggested gate, oldest first.
func (r *FinalQCRepository) FinalQCVersions(ctx context.Context, projectID string) ([]application.FinalQCRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at, COALESCE(doc->'decision'->>'gate', ''),
		COALESCE(doc->'decision'->>'machine_gate', '')
		FROM final_qc_versions WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list final-qc versions: %w", err)
	}
	defer rows.Close()
	var out []application.FinalQCRecord
	for rows.Next() {
		rec := application.FinalQCRecord{ProjectID: projectID, Status: domain.FinalQCRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt, &rec.Doc.Decision.Gate, &rec.Doc.Decision.MachineGate); err != nil {
			return nil, fmt.Errorf("scan final-qc version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// FinalQCVersion returns one locked version, or domain.ErrNoVersion.
func (r *FinalQCRepository) FinalQCVersion(ctx context.Context, projectID string, version int) (application.FinalQCRecord, error) {
	rec, err := scanFinalQC(r.pool.QueryRow(ctx, `SELECT `+finalQCColumns+` FROM final_qc_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.FinalQCRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.FinalQCRecord{}, fmt.Errorf("read final-qc version: %w", err)
	}
	return rec, nil
}

func finalQCJSON(doc any, refs domain.FinalQCSourceVersions) (rawDoc, rawRefs []byte, err error) {
	if rawDoc, err = json.Marshal(doc); err != nil {
		return
	}
	rawRefs, err = json.Marshal(refs)
	return
}

// InsertFinalQCDraft adds the draft; the one-draft index or a taken version
// number makes it domain.ErrFinalQCDraftExists.
func (r *FinalQCRepository) InsertFinalQCDraft(ctx context.Context, rec application.FinalQCRecord) error {
	rec.Draft.Normalize()
	doc, refs, err := finalQCJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO final_qc_versions (project_id, version, status, doc, input_refs, revision)
		VALUES ($1, $2, 'draft', $3, $4, 0)`, rec.ProjectID, rec.Version, doc, refs)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrFinalQCDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert final-qc draft: %w", err)
	}
	return nil
}

// SaveFinalQCDraft writes the draft's doc and pins when its revision is still
// rec.Revision; the row's revision then grows by one.
func (r *FinalQCRepository) SaveFinalQCDraft(ctx context.Context, rec application.FinalQCRecord) error {
	rec.Draft.Normalize()
	doc, refs, err := finalQCJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE final_qc_versions SET doc = $4, input_refs = $5, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2 AND status = 'draft' AND revision = $3`, rec.ProjectID, rec.Version, rec.Revision, doc, refs)
	if err != nil {
		return fmt.Errorf("save final-qc draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrFinalQCDraftChanged
	}
	return nil
}

// LockFinalQCDraft turns the draft into the locked document doc when its
// revision is still rec.Revision. A locked row is never written again.
func (r *FinalQCRepository) LockFinalQCDraft(ctx context.Context, rec application.FinalQCRecord, locked domain.FinalQC) error {
	doc, refs, err := finalQCJSON(locked, rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE final_qc_versions
		SET status = 'locked', doc = $4, input_refs = $5, note = $6, locked_at = $7, locked_by = $8, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2 AND status = 'draft' AND revision = $3`,
		rec.ProjectID, rec.Version, rec.Revision, doc, refs, rec.Note, rec.LockedAt, domain.FinalQCApprover)
	if err != nil {
		return fmt.Errorf("lock final-qc draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrFinalQCDraftChanged
	}
	return nil
}

const finalQCMeasureColumns = `measure_no, version, status, video_path, plan, measurements, error, requested_at, finished_at`

func scanFinalQCMeasure(row pgx.Row) (domain.FinalQCMeasureRun, error) {
	var m domain.FinalQCMeasureRun
	var plan, measurements []byte
	if err := row.Scan(&m.MeasureNo, &m.Version, &m.Status, &m.VideoPath, &plan, &measurements, &m.Error, &m.RequestedAt, &m.FinishedAt); err != nil {
		return m, err
	}
	if err := json.Unmarshal(plan, &m.Plan); err != nil {
		return m, fmt.Errorf("read plan of measurement %d: %w", m.MeasureNo, err)
	}
	if measurements != nil {
		m.Measurements = &domain.FinalQCMeasurements{}
		if err := json.Unmarshal(measurements, m.Measurements); err != nil {
			return m, fmt.Errorf("read measurements of measurement %d: %w", m.MeasureNo, err)
		}
	}
	return m, nil
}

// FinalQCMeasures returns the video's measurements, newest first.
func (r *FinalQCRepository) FinalQCMeasures(ctx context.Context, projectID string) ([]domain.FinalQCMeasureRun, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+finalQCMeasureColumns+` FROM final_qc_measures
		WHERE project_id = $1 ORDER BY measure_no DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list final-qc measurements: %w", err)
	}
	defer rows.Close()
	out := []domain.FinalQCMeasureRun{}
	for rows.Next() {
		m, err := scanFinalQCMeasure(rows)
		if err != nil {
			return nil, fmt.Errorf("scan final-qc measurement: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// InsertFinalQCMeasure adds a pending measurement in one transaction: the
// version must still be the draft (held FOR SHARE) and no measurement of the
// video may be unfinished since runningSince; the number is handed out under
// a per-video advisory lock.
func (r *FinalQCRepository) InsertFinalQCMeasure(ctx context.Context, projectID string, version int, runningSince time.Time, videoPath string,
	plan domain.FinalQCMeasurePlan) (domain.FinalQCMeasureRun, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.FinalQCMeasureRun{}, fmt.Errorf("begin final-qc measurement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var one int
	err = tx.QueryRow(ctx, `SELECT 1 FROM final_qc_versions WHERE project_id = $1 AND version = $2 AND status = 'draft' FOR SHARE`,
		projectID, version).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.FinalQCMeasureRun{}, domain.ErrFinalQCDraftChanged
	}
	if err != nil {
		return domain.FinalQCMeasureRun{}, fmt.Errorf("read final-qc draft: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('final_qc_measures:' || $1))`, projectID); err != nil {
		return domain.FinalQCMeasureRun{}, fmt.Errorf("lock final-qc measurements: %w", err)
	}
	var running bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM final_qc_measures WHERE project_id = $1
			AND status IN ('pending', 'running') AND requested_at > $2)`, projectID, runningSince).Scan(&running); err != nil {
		return domain.FinalQCMeasureRun{}, fmt.Errorf("read running final-qc measurements: %w", err)
	}
	if running {
		return domain.FinalQCMeasureRun{}, domain.ErrFinalQCMeasureRunning
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(measure_no), 0) + 1 FROM final_qc_measures WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		return domain.FinalQCMeasureRun{}, fmt.Errorf("next final-qc measurement: %w", err)
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return domain.FinalQCMeasureRun{}, err
	}
	m, err := scanFinalQCMeasure(tx.QueryRow(ctx, `INSERT INTO final_qc_measures (project_id, measure_no, version, status, video_path, plan)
		VALUES ($1, $2, $3, 'pending', $4, $5) RETURNING `+finalQCMeasureColumns, projectID, n, version, videoPath, raw))
	if err != nil {
		return domain.FinalQCMeasureRun{}, fmt.Errorf("insert final-qc measurement %d: %w", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.FinalQCMeasureRun{}, fmt.Errorf("commit final-qc measurement %d: %w", n, err)
	}
	return m, nil
}

// FinishFinalQCMeasure records measurement measureNo's outcome.
func (r *FinalQCRepository) FinishFinalQCMeasure(ctx context.Context, projectID string, measureNo int, result domain.FinalQCMeasureResult) error {
	var measurements []byte
	if result.Measurements != nil {
		raw, err := json.Marshal(result.Measurements)
		if err != nil {
			return err
		}
		measurements = raw
	}
	tag, err := r.pool.Exec(ctx, `UPDATE final_qc_measures SET status = $3, measurements = $4, error = $5, finished_at = now()
		WHERE project_id = $1 AND measure_no = $2 AND status IN ('pending', 'running')`,
		projectID, measureNo, result.Status, measurements, result.Error)
	if err != nil {
		return fmt.Errorf("finish final-qc measurement %d: %w", measureNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.measureMissingOrFinished(ctx, projectID, measureNo)
}

// CancelFinalQCMeasure marks a pending or running measurement cancelled.
func (r *FinalQCRepository) CancelFinalQCMeasure(ctx context.Context, projectID string, measureNo int) error {
	tag, err := r.pool.Exec(ctx, `UPDATE final_qc_measures SET status = 'cancelled', finished_at = now()
		WHERE project_id = $1 AND measure_no = $2 AND status IN ('pending', 'running')`, projectID, measureNo)
	if err != nil {
		return fmt.Errorf("cancel final-qc measurement %d: %w", measureNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.measureMissingOrFinished(ctx, projectID, measureNo)
}

// measureMissingOrFinished tells an unknown measurement from one that already has its outcome.
func (r *FinalQCRepository) measureMissingOrFinished(ctx context.Context, projectID string, measureNo int) error {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM final_qc_measures WHERE project_id = $1 AND measure_no = $2`, projectID, measureNo).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownFinalQCMeasure
	}
	if err != nil {
		return fmt.Errorf("read final-qc measurement %d: %w", measureNo, err)
	}
	return domain.ErrFinalQCMeasureFinished
}

// FinalQCModel returns the video's model of step 20; "" when none is saved.
func (r *FinalQCRepository) FinalQCModel(ctx context.Context, projectID string) (string, error) {
	var m string
	err := r.pool.QueryRow(ctx, `SELECT final_qc_model FROM project_visual WHERE project_id = $1`, projectID).Scan(&m)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read final-qc model: %w", err)
	}
	return m, nil
}

// SetFinalQCModel saves the video's model of step 20.
func (r *FinalQCRepository) SetFinalQCModel(ctx context.Context, projectID, model string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO project_visual (project_id, final_qc_model) VALUES ($1, $2)
		ON CONFLICT (project_id) DO UPDATE SET final_qc_model = EXCLUDED.final_qc_model, updated_at = now()`, projectID, model)
	if err != nil {
		return fmt.Errorf("save final-qc model: %w", err)
	}
	return nil
}
