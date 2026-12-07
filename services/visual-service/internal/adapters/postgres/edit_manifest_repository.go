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

// EditManifestRepository implements application.EditManifestStorePort. The
// draft and the locked versions share edit_manifest_versions (ADR-0060); each
// clip is a row of edit_timeline; every build is a row of edit_builds; the
// locked documents of steps 13, 16 and 17 are read through the shot-review
// repository.
type EditManifestRepository struct {
	*ShotReviewRepository
}

var _ application.EditManifestStorePort = (*EditManifestRepository)(nil)

// NewEditManifestRepository returns the repository over pool.
func NewEditManifestRepository(pool *pgxpool.Pool) *EditManifestRepository {
	return &EditManifestRepository{ShotReviewRepository: NewShotReviewRepository(pool)}
}

const editColumns = `version, status, doc, input_refs, revision, note, locked_at`

// scanEdit reads a version row; doc is the draft's approval or the locked
// document, depending on the row's status.
func scanEdit(row pgx.Row, projectID string) (application.EditManifestRecord, error) {
	rec := application.EditManifestRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	var target any = &rec.Draft
	if rec.Status == domain.EditRowLocked {
		target = &rec.Doc
	}
	if err := json.Unmarshal(doc, target); err != nil {
		return rec, fmt.Errorf("read edit-manifest v%d: %w", rec.Version, err)
	}
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read edit-manifest v%d input refs: %w", rec.Version, err)
	}
	return rec, nil
}

// EditDraft returns the draft, or domain.ErrEditNoDraft.
func (r *EditManifestRepository) EditDraft(ctx context.Context, projectID string) (application.EditManifestRecord, error) {
	rec, err := scanEdit(r.pool.QueryRow(ctx, `SELECT `+editColumns+` FROM edit_manifest_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.EditManifestRecord{}, domain.ErrEditNoDraft
	}
	if err != nil {
		return application.EditManifestRecord{}, fmt.Errorf("read edit-manifest draft: %w", err)
	}
	return rec, nil
}

// EditVersions lists the locked versions with their picture lock path, oldest first.
func (r *EditManifestRepository) EditVersions(ctx context.Context, projectID string) ([]application.EditManifestRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at, COALESCE(doc->>'picture_lock_path', '')
		FROM edit_manifest_versions WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list edit-manifest versions: %w", err)
	}
	defer rows.Close()
	var out []application.EditManifestRecord
	for rows.Next() {
		rec := application.EditManifestRecord{ProjectID: projectID, Status: domain.EditRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt, &rec.Doc.PictureLockPath); err != nil {
			return nil, fmt.Errorf("scan edit-manifest version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// EditVersion returns one locked version, or domain.ErrNoVersion.
func (r *EditManifestRepository) EditVersion(ctx context.Context, projectID string, version int) (application.EditManifestRecord, error) {
	rec, err := scanEdit(r.pool.QueryRow(ctx, `SELECT `+editColumns+` FROM edit_manifest_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.EditManifestRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.EditManifestRecord{}, fmt.Errorf("read edit-manifest version: %w", err)
	}
	return rec, nil
}

const timelineColumns = `shot_id, position, render_path, render_version, duration_seconds, source_in_seconds, source_out_seconds,
	record_in_seconds, record_out_seconds, transition_type, transition_seconds, transition_source, clip_hash, built_build_no,
	built_clip_hash, revision`

// TimelineRows returns the clip rows of a version in timeline order.
func (r *EditManifestRepository) TimelineRows(ctx context.Context, projectID string, version int) ([]domain.EditTimelineRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+timelineColumns+` FROM edit_timeline
		WHERE project_id = $1 AND version = $2 ORDER BY position, shot_id`, projectID, version)
	if err != nil {
		return nil, fmt.Errorf("list clip rows of edit-manifest v%d: %w", version, err)
	}
	defer rows.Close()
	out := []domain.EditTimelineRow{}
	for rows.Next() {
		var c domain.EditTimelineRow
		var kind *string
		if err := rows.Scan(&c.ShotID, &c.Position, &c.RenderPath, &c.RenderVersion, &c.DurationSeconds, &c.SourceInSeconds,
			&c.SourceOutSeconds, &c.RecordInSeconds, &c.RecordOutSeconds, &kind, &c.TransitionSeconds, &c.TransitionSource,
			&c.ClipHash, &c.BuiltBuildNo, &c.BuiltClipHash, &c.Revision); err != nil {
			return nil, fmt.Errorf("scan clip row: %w", err)
		}
		if kind != nil {
			c.TransitionType = *kind
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// nullableType is the transition type as the column keeps it: NULL for none.
func nullableType(kind string) *string {
	if kind == "" {
		return nil
	}
	return &kind
}

// insertTimelineRows adds every row to a version inside tx with its revision.
func insertTimelineRows(ctx context.Context, tx pgx.Tx, projectID string, version int, rows []domain.EditTimelineRow) error {
	for _, c := range rows {
		if _, err := tx.Exec(ctx, `INSERT INTO edit_timeline (project_id, version, shot_id, position, render_path, render_version,
				duration_seconds, source_in_seconds, source_out_seconds, record_in_seconds, record_out_seconds, transition_type,
				transition_seconds, transition_source, clip_hash, built_build_no, built_clip_hash, revision)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
			projectID, version, c.ShotID, c.Position, c.RenderPath, c.RenderVersion, c.DurationSeconds, c.SourceInSeconds,
			c.SourceOutSeconds, c.RecordInSeconds, c.RecordOutSeconds, nullableType(c.TransitionType), c.TransitionSeconds,
			c.TransitionSource, c.ClipHash, c.BuiltBuildNo, c.BuiltClipHash, c.Revision); err != nil {
			return fmt.Errorf("insert clip row %s: %w", c.ShotID, err)
		}
	}
	return nil
}

func editJSON(doc any, refs domain.EditSourceVersions) (rawDoc, rawRefs []byte, err error) {
	if rawDoc, err = json.Marshal(doc); err != nil {
		return
	}
	rawRefs, err = json.Marshal(refs)
	return
}

// InsertEditDraft adds the draft and its clip rows in one transaction; the
// one-draft index or a taken version number makes it domain.ErrEditDraftExists.
func (r *EditManifestRepository) InsertEditDraft(ctx context.Context, rec application.EditManifestRecord, rows []domain.EditTimelineRow) error {
	doc, refs, err := editJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin edit-manifest draft: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO edit_manifest_versions (project_id, version, status, doc, input_refs, revision)
		VALUES ($1, $2, 'draft', $3, $4, 0)`, rec.ProjectID, rec.Version, doc, refs)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrEditDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert edit-manifest draft: %w", err)
	}
	if err := insertTimelineRows(ctx, tx, rec.ProjectID, rec.Version, rows); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// lockEditDraftRow takes the draft row of version for update inside tx when
// its revision is still revision; otherwise domain.ErrEditDraftChanged.
func lockEditDraftRow(ctx context.Context, tx pgx.Tx, projectID string, version, revision int) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM edit_manifest_versions
		WHERE project_id = $1 AND version = $2 AND status = 'draft' AND revision = $3 FOR UPDATE`, projectID, version, revision).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrEditDraftChanged
	}
	if err != nil {
		return fmt.Errorf("lock edit-manifest draft: %w", err)
	}
	return nil
}

// sameRowRevisions checks inside tx that the version's clip rows are exactly
// the ones in revisions, each at its revision; otherwise domain.ErrEditDraftChanged.
func sameRowRevisions(ctx context.Context, tx pgx.Tx, projectID string, version int, revisions map[string]int) error {
	rows, err := tx.Query(ctx, `SELECT shot_id, revision FROM edit_timeline WHERE project_id = $1 AND version = $2`, projectID, version)
	if err != nil {
		return fmt.Errorf("read clip rows: %w", err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var id string
		var rev int
		if err := rows.Scan(&id, &rev); err != nil {
			return fmt.Errorf("scan clip row: %w", err)
		}
		if want, ok := revisions[id]; !ok || want != rev {
			return domain.ErrEditDraftChanged
		}
		seen++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read clip rows: %w", err)
	}
	if seen != len(revisions) {
		return domain.ErrEditDraftChanged
	}
	return nil
}

// RefreshEditDraft writes the draft's pins and approval and replaces its clip
// rows with rows, when the draft and its rows are still as read.
func (r *EditManifestRepository) RefreshEditDraft(ctx context.Context, rec application.EditManifestRecord, rows []domain.EditTimelineRow, priorRevisions map[string]int) error {
	doc, refs, err := editJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin edit-manifest refresh: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockEditDraftRow(ctx, tx, rec.ProjectID, rec.Version, rec.Revision); err != nil {
		return err
	}
	if err := sameRowRevisions(ctx, tx, rec.ProjectID, rec.Version, priorRevisions); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE edit_manifest_versions SET doc = $3, input_refs = $4, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2`, rec.ProjectID, rec.Version, doc, refs); err != nil {
		return fmt.Errorf("save edit-manifest draft: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM edit_timeline WHERE project_id = $1 AND version = $2`, rec.ProjectID, rec.Version); err != nil {
		return fmt.Errorf("drop clip rows: %w", err)
	}
	if err := insertTimelineRows(ctx, tx, rec.ProjectID, rec.Version, rows); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SaveEditDraft writes the draft's approval when its revision is still rec.Revision.
func (r *EditManifestRepository) SaveEditDraft(ctx context.Context, rec application.EditManifestRecord) error {
	doc, refs, err := editJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE edit_manifest_versions SET doc = $3, input_refs = $4, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND status = 'draft' AND revision = $2`, rec.ProjectID, rec.Revision, doc, refs)
	if err != nil {
		return fmt.Errorf("save edit-manifest draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrEditDraftChanged
	}
	return nil
}

// editVersionIsDraft holds the version row against a concurrent lock inside tx
// and reports whether it is a draft.
func editVersionIsDraft(ctx context.Context, tx pgx.Tx, projectID string, version int) (bool, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM edit_manifest_versions WHERE project_id = $1 AND version = $2 FOR SHARE`,
		projectID, version).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read edit-manifest v%d: %w", version, err)
	}
	return status == domain.EditRowDraft, nil
}

// SaveTimelineRow writes a clip row's transition and clip hash when the
// version is still a draft and the row's revision is still row.Revision.
func (r *EditManifestRepository) SaveTimelineRow(ctx context.Context, projectID string, version int, row domain.EditTimelineRow) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin clip row write: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	draft, err := editVersionIsDraft(ctx, tx, projectID, version)
	if err != nil {
		return err
	}
	if !draft {
		return domain.ErrEditDraftChanged
	}
	tag, err := tx.Exec(ctx, `UPDATE edit_timeline
		SET transition_type = $5, transition_seconds = $6, transition_source = $7, clip_hash = $8, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND revision = $4`,
		projectID, version, row.ShotID, row.Revision, nullableType(row.TransitionType), row.TransitionSeconds, row.TransitionSource, row.ClipHash)
	if err != nil {
		return fmt.Errorf("save clip row %s: %w", row.ShotID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrEditDraftChanged
	}
	return tx.Commit(ctx)
}

// LockEditDraft turns the draft into the locked document rec.Doc when its
// revision is still rec.Revision and no clip row changed since rowRevisions
// was read. A locked row and its clip rows are never written again.
func (r *EditManifestRepository) LockEditDraft(ctx context.Context, rec application.EditManifestRecord, rowRevisions map[string]int) error {
	doc, refs, err := editJSON(rec.Doc, rec.InputRefs)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin edit-manifest lock: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockEditDraftRow(ctx, tx, rec.ProjectID, rec.Version, rec.Revision); err != nil {
		return err
	}
	if err := sameRowRevisions(ctx, tx, rec.ProjectID, rec.Version, rowRevisions); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE edit_manifest_versions
		SET status = 'locked', doc = $3, input_refs = $4, note = $5, locked_at = $6, locked_by = $7, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2`,
		rec.ProjectID, rec.Version, doc, refs, rec.Note, rec.LockedAt, domain.EditApprover); err != nil {
		return fmt.Errorf("lock edit-manifest draft: %w", err)
	}
	return tx.Commit(ctx)
}

const editBuildColumns = `build_no, version, status, plan, timeline_hash, narration_hash, picture_lock_path, edit_project_path,
	voiceover_path, duration_seconds, note, error, requested_at, finished_at`

func scanEditBuild(row pgx.Row) (domain.EditBuild, error) {
	var b domain.EditBuild
	var plan []byte
	if err := row.Scan(&b.BuildNo, &b.Version, &b.Status, &plan, &b.TimelineHash, &b.NarrationHash, &b.PictureLockPath,
		&b.EditProjectPath, &b.VoiceoverPath, &b.DurationSeconds, &b.Note, &b.Error, &b.RequestedAt, &b.FinishedAt); err != nil {
		return b, err
	}
	if err := json.Unmarshal(plan, &b.Plan); err != nil {
		return b, fmt.Errorf("read plan of picture lock build %d: %w", b.BuildNo, err)
	}
	return b, nil
}

// EditBuilds returns the builds of a version, newest first.
func (r *EditManifestRepository) EditBuilds(ctx context.Context, projectID string, version int) ([]domain.EditBuild, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+editBuildColumns+` FROM edit_builds
		WHERE project_id = $1 AND version = $2 ORDER BY build_no DESC`, projectID, version)
	if err != nil {
		return nil, fmt.Errorf("list picture lock builds: %w", err)
	}
	defer rows.Close()
	out := []domain.EditBuild{}
	for rows.Next() {
		b, err := scanEditBuild(rows)
		if err != nil {
			return nil, fmt.Errorf("scan picture lock build: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// InsertEditBuild adds a pending build in one transaction: the version must
// still be a draft with no build unfinished since runningSince; the number is
// handed out under a per-video advisory lock, and plan makes the command for it.
func (r *EditManifestRepository) InsertEditBuild(ctx context.Context, projectID string, version int, runningSince time.Time,
	build domain.EditBuild, plan func(buildNo int) domain.PictureLockPlan) (domain.EditBuild, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.EditBuild{}, fmt.Errorf("begin picture lock build: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	draft, err := editVersionIsDraft(ctx, tx, projectID, version)
	if err != nil {
		return domain.EditBuild{}, err
	}
	if !draft {
		return domain.EditBuild{}, domain.ErrEditDraftChanged
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('edit_builds:' || $1))`, projectID); err != nil {
		return domain.EditBuild{}, fmt.Errorf("lock picture lock builds: %w", err)
	}
	var running bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM edit_builds WHERE project_id = $1 AND version = $2
			AND status IN ('pending', 'running') AND requested_at > $3)`, projectID, version, runningSince).Scan(&running); err != nil {
		return domain.EditBuild{}, fmt.Errorf("read running picture lock builds: %w", err)
	}
	if running {
		return domain.EditBuild{}, domain.ErrEditBuildRunning
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(build_no), 0) + 1 FROM edit_builds WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		return domain.EditBuild{}, fmt.Errorf("next picture lock build: %w", err)
	}
	raw, err := json.Marshal(plan(n))
	if err != nil {
		return domain.EditBuild{}, err
	}
	b, err := scanEditBuild(tx.QueryRow(ctx, `INSERT INTO edit_builds (project_id, build_no, version, status, plan, timeline_hash, narration_hash, note)
		VALUES ($1, $2, $3, 'pending', $4, $5, $6, $7) RETURNING `+editBuildColumns,
		projectID, n, version, raw, build.TimelineHash, build.NarrationHash, build.Note))
	if err != nil {
		return domain.EditBuild{}, fmt.Errorf("insert picture lock build %d: %w", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.EditBuild{}, fmt.Errorf("commit picture lock build %d: %w", n, err)
	}
	return b, nil
}

// FinishEditBuild records build buildNo's outcome. A ready build marks the
// clip rows of its version as built (built_build_no, and the clip hash its
// plan had) when the version is still a draft and no newer build of it
// exists; the rows' revisions do not change.
func (r *EditManifestRepository) FinishEditBuild(ctx context.Context, projectID string, buildNo int, result domain.EditBuildResult) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin picture lock result: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	b, err := scanEditBuild(tx.QueryRow(ctx, `SELECT `+editBuildColumns+` FROM edit_builds
		WHERE project_id = $1 AND build_no = $2 FOR UPDATE`, projectID, buildNo))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownEditBuild
	}
	if err != nil {
		return fmt.Errorf("read picture lock build %d: %w", buildNo, err)
	}
	if !b.Unfinished() {
		return domain.ErrEditBuildFinished
	}
	if _, err := tx.Exec(ctx, `UPDATE edit_builds
		SET status = $3, picture_lock_path = $4, voiceover_path = $5, edit_project_path = $6, duration_seconds = $7, error = $8, finished_at = now()
		WHERE project_id = $1 AND build_no = $2`, projectID, buildNo, result.Status, result.VideoPath, result.VoicePath, result.ProjectPath,
		result.DurationSeconds, result.Error); err != nil {
		return fmt.Errorf("finish picture lock build %d: %w", buildNo, err)
	}
	if result.Status == domain.BuildReady {
		if err := markBuilt(ctx, tx, projectID, b); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// markBuilt writes build b into the clip rows of its version inside tx, when
// that version is a draft and b is its newest build.
func markBuilt(ctx context.Context, tx pgx.Tx, projectID string, b domain.EditBuild) error {
	draft, err := editVersionIsDraft(ctx, tx, projectID, b.Version)
	if err != nil || !draft {
		return err
	}
	var newer bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM edit_builds WHERE project_id = $1 AND version = $2 AND build_no > $3)`,
		projectID, b.Version, b.BuildNo).Scan(&newer); err != nil {
		return fmt.Errorf("read newer picture lock builds: %w", err)
	}
	if newer {
		return nil
	}
	for shotID, hash := range domain.PlanClipHashes(projectID, b.Plan) {
		if _, err := tx.Exec(ctx, `UPDATE edit_timeline SET built_build_no = $4, built_clip_hash = $5, updated_at = now()
			WHERE project_id = $1 AND version = $2 AND shot_id = $3`, projectID, b.Version, shotID, b.BuildNo, hash); err != nil {
			return fmt.Errorf("mark clip %s built by %d: %w", shotID, b.BuildNo, err)
		}
	}
	return nil
}

// CancelEditBuild marks a pending or running build cancelled.
func (r *EditManifestRepository) CancelEditBuild(ctx context.Context, projectID string, buildNo int) error {
	tag, err := r.pool.Exec(ctx, `UPDATE edit_builds SET status = 'cancelled', finished_at = now()
		WHERE project_id = $1 AND build_no = $2 AND status IN ('pending', 'running')`, projectID, buildNo)
	if err != nil {
		return fmt.Errorf("cancel picture lock build %d: %w", buildNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var one int
	err = r.pool.QueryRow(ctx, `SELECT 1 FROM edit_builds WHERE project_id = $1 AND build_no = $2`, projectID, buildNo).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownEditBuild
	}
	if err != nil {
		return fmt.Errorf("read picture lock build %d: %w", buildNo, err)
	}
	return domain.ErrEditBuildFinished
}
