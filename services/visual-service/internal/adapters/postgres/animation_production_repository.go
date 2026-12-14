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

// AnimationProductionRepository implements application.AnimationProductionStorePort.
// The draft and the locked versions share animation_production_versions
// (ADR-0060), each version's shots are rows of shot_production and every render
// is a row of animation_builds; the locked documents of steps 13 and 15 are
// read through the asset-production repository, the locked visual concept
// from visual_concept_versions.
type AnimationProductionRepository struct {
	*AssetProductionRepository
}

var _ application.AnimationProductionStorePort = (*AnimationProductionRepository)(nil)

// NewAnimationProductionRepository returns the repository over pool.
func NewAnimationProductionRepository(pool *pgxpool.Pool) *AnimationProductionRepository {
	return &AnimationProductionRepository{AssetProductionRepository: NewAssetProductionRepository(pool)}
}

const animationColumns = `version, status, doc, input_refs, revision, note, locked_at`

// scanAnimation reads a version row; doc is the draft's render settings or the
// locked document, depending on the row's status.
func scanAnimation(row pgx.Row, projectID string) (application.AnimationProductionRecord, error) {
	rec := application.AnimationProductionRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	var target any = &rec.Draft
	if rec.Status == application.AnimationRowLocked {
		target = &rec.Doc
	}
	if err := json.Unmarshal(doc, target); err != nil {
		return rec, fmt.Errorf("read animation-production v%d: %w", rec.Version, err)
	}
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read animation-production v%d input refs: %w", rec.Version, err)
	}
	return rec, nil
}

// AnimationDraft returns the draft, or domain.ErrAnimationNoDraft.
func (r *AnimationProductionRepository) AnimationDraft(ctx context.Context, projectID string) (application.AnimationProductionRecord, error) {
	rec, err := scanAnimation(r.pool.QueryRow(ctx, `SELECT `+animationColumns+` FROM animation_production_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.AnimationProductionRecord{}, domain.ErrAnimationNoDraft
	}
	if err != nil {
		return application.AnimationProductionRecord{}, fmt.Errorf("read animation-production draft: %w", err)
	}
	return rec, nil
}

// AnimationVersions lists the locked versions without documents, oldest first.
func (r *AnimationProductionRepository) AnimationVersions(ctx context.Context, projectID string) ([]application.AnimationProductionRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at FROM animation_production_versions
		WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list animation-production versions: %w", err)
	}
	defer rows.Close()
	var out []application.AnimationProductionRecord
	for rows.Next() {
		rec := application.AnimationProductionRecord{ProjectID: projectID, Status: application.AnimationRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt); err != nil {
			return nil, fmt.Errorf("scan animation-production version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// AnimationVersion returns one locked version, or domain.ErrNoVersion.
func (r *AnimationProductionRepository) AnimationVersion(ctx context.Context, projectID string, version int) (application.AnimationProductionRecord, error) {
	rec, err := scanAnimation(r.pool.QueryRow(ctx, `SELECT `+animationColumns+` FROM animation_production_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.AnimationProductionRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.AnimationProductionRecord{}, fmt.Errorf("read animation-production version: %w", err)
	}
	return rec, nil
}

const shotColumns = `shot_id, position, timeline, creator_fields, input_hash, written_at, review_note, build_no, render_status,
	render_hash, shot_version, render_path, preview_path, source_project, rendered_duration_seconds, used_assets, render_error, revision`

// ShotRows returns the shot rows of a version in shot order.
func (r *AnimationProductionRepository) ShotRows(ctx context.Context, projectID string, version int) ([]domain.ShotProduction, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+shotColumns+` FROM shot_production
		WHERE project_id = $1 AND version = $2 ORDER BY position, shot_id`, projectID, version)
	if err != nil {
		return nil, fmt.Errorf("list shot rows of animation-production v%d: %w", version, err)
	}
	defer rows.Close()
	out := []domain.ShotProduction{}
	for rows.Next() {
		var s domain.ShotProduction
		var timeline, fields, used []byte
		if err := rows.Scan(&s.ShotID, &s.Position, &timeline, &fields, &s.InputHash, &s.WrittenAt, &s.ReviewNote, &s.BuildNo,
			&s.RenderStatus, &s.RenderHash, &s.ShotVersion, &s.RenderPath, &s.PreviewPath, &s.SourceProject,
			&s.RenderedDurationSeconds, &used, &s.RenderError, &s.Revision); err != nil {
			return nil, fmt.Errorf("scan shot row: %w", err)
		}
		for _, f := range []struct {
			raw    []byte
			target any
			name   string
		}{{timeline, &s.Timeline, "timeline"}, {fields, &s.CreatorFields, "creator_fields"}, {used, &s.UsedAssets, "used_assets"}} {
			if err := json.Unmarshal(f.raw, f.target); err != nil {
				return nil, fmt.Errorf("read %s of shot %s: %w", f.name, s.ShotID, err)
			}
		}
		s.Timeline = s.Timeline.Normalized()
		if s.CreatorFields == nil {
			s.CreatorFields = []string{}
		}
		if s.UsedAssets == nil {
			s.UsedAssets = []domain.UsedAsset{}
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// shotJSON is the JSON columns of a shot row.
func shotJSON(s domain.ShotProduction) (timeline, fields, used []byte, err error) {
	if timeline, err = json.Marshal(s.Timeline.Normalized()); err != nil {
		return
	}
	cf := s.CreatorFields
	if cf == nil {
		cf = []string{}
	}
	if fields, err = json.Marshal(cf); err != nil {
		return
	}
	ua := s.UsedAssets
	if ua == nil {
		ua = []domain.UsedAsset{}
	}
	used, err = json.Marshal(ua)
	return
}

// insertShotRows adds every row to a version inside tx.
func insertShotRows(ctx context.Context, tx pgx.Tx, projectID string, version int, rows []domain.ShotProduction) error {
	for _, s := range rows {
		timeline, fields, used, err := shotJSON(s)
		if err != nil {
			return err
		}
		status := s.RenderStatus
		if status == "" {
			status = domain.RenderNone
		}
		if _, err := tx.Exec(ctx, `INSERT INTO shot_production (project_id, version, shot_id, position, timeline, creator_fields,
				input_hash, written_at, review_note, build_no, render_status, render_hash, shot_version, render_path, preview_path,
				source_project, rendered_duration_seconds, used_assets, render_error, revision)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, 0)`,
			projectID, version, s.ShotID, s.Position, timeline, fields, s.InputHash, s.WrittenAt, s.ReviewNote, s.BuildNo, status,
			s.RenderHash, s.ShotVersion, s.RenderPath, s.PreviewPath, s.SourceProject, s.RenderedDurationSeconds, used, s.RenderError); err != nil {
			return fmt.Errorf("insert shot row %s: %w", s.ShotID, err)
		}
	}
	return nil
}

func animationJSON(doc any, refs domain.AnimationSourceVersions) (rawDoc, rawRefs []byte, err error) {
	if rawDoc, err = json.Marshal(doc); err != nil {
		return
	}
	rawRefs, err = json.Marshal(refs)
	return
}

// InsertAnimationDraft adds the draft and its shot rows in one transaction; the
// one-draft index or a taken version number makes it domain.ErrAnimationDraftExists.
func (r *AnimationProductionRepository) InsertAnimationDraft(ctx context.Context, rec application.AnimationProductionRecord, rows []domain.ShotProduction) error {
	doc, refs, err := animationJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin animation-production draft: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO animation_production_versions (project_id, version, status, doc, input_refs, revision)
		VALUES ($1, $2, 'draft', $3, $4, 0)`, rec.ProjectID, rec.Version, doc, refs)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrAnimationDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert animation-production draft: %w", err)
	}
	if err := insertShotRows(ctx, tx, rec.ProjectID, rec.Version, rows); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// lockDraftRow takes the draft row of version for update inside tx when its
// revision is still revision; otherwise domain.ErrAnimationDraftChanged.
func lockDraftRow(ctx context.Context, tx pgx.Tx, projectID string, version, revision int) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM animation_production_versions
		WHERE project_id = $1 AND version = $2 AND status = 'draft' AND revision = $3 FOR UPDATE`, projectID, version, revision).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrAnimationDraftChanged
	}
	if err != nil {
		return fmt.Errorf("lock animation-production draft: %w", err)
	}
	return nil
}

// RefreshAnimationDraft writes the draft's pins and render settings and makes
// its shot rows exactly rows: rows already there take the new position and
// the timeline, input hash and written time of rows (the motion-spec's
// parameters laid in), the rest of their content staying; new shots are
// inserted and shots no longer listed are removed. A row whose timeline or
// input hash changes takes a new revision, so an AI preview made on it is
// refused on apply. A row written since it was read (its revision is no
// longer the one in rows) is domain.ErrAnimationDraftChanged.
func (r *AnimationProductionRepository) RefreshAnimationDraft(ctx context.Context, rec application.AnimationProductionRecord, rows []domain.ShotProduction) error {
	doc, refs, err := animationJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin animation-production refresh: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockDraftRow(ctx, tx, rec.ProjectID, rec.Version, rec.Revision); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE animation_production_versions SET doc = $3, input_refs = $4, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2`, rec.ProjectID, rec.Version, doc, refs); err != nil {
		return fmt.Errorf("save animation-production draft: %w", err)
	}
	ids := make([]string, 0, len(rows))
	for _, s := range rows {
		ids = append(ids, s.ShotID)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM shot_production WHERE project_id = $1 AND version = $2 AND NOT (shot_id = ANY($3))`,
		rec.ProjectID, rec.Version, ids); err != nil {
		return fmt.Errorf("drop shot rows: %w", err)
	}
	fresh := []domain.ShotProduction{}
	for _, s := range rows {
		timeline, _, _, err := shotJSON(s)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE shot_production SET position = $4, timeline = $6, input_hash = $7, written_at = $8,
				revision = revision + CASE WHEN timeline = $6::jsonb AND input_hash = $7 THEN 0 ELSE 1 END, updated_at = now()
			WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND revision = $5`,
			rec.ProjectID, rec.Version, s.ShotID, s.Position, s.Revision, timeline, s.InputHash, s.WrittenAt)
		if err != nil {
			return fmt.Errorf("refresh shot row %s: %w", s.ShotID, err)
		}
		if tag.RowsAffected() > 0 {
			continue
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM shot_production WHERE project_id = $1 AND version = $2 AND shot_id = $3)`,
			rec.ProjectID, rec.Version, s.ShotID).Scan(&exists); err != nil {
			return fmt.Errorf("read shot row %s: %w", s.ShotID, err)
		}
		if exists {
			return domain.ErrAnimationDraftChanged
		}
		fresh = append(fresh, s)
	}
	if err := insertShotRows(ctx, tx, rec.ProjectID, rec.Version, fresh); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// shareDraftRow holds the version row against a concurrent lock inside tx and
// reports whether it is a draft.
func shareDraftRow(ctx context.Context, tx pgx.Tx, projectID string, version int) (bool, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM animation_production_versions WHERE project_id = $1 AND version = $2 FOR SHARE`,
		projectID, version).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read animation-production v%d: %w", version, err)
	}
	return status == application.AnimationRowDraft, nil
}

// SaveShotRow writes what the Creator or the AI writes of a shot row (timeline,
// creator fields, input hash, note) when the version is still a draft and the
// row's revision is still row.Revision.
func (r *AnimationProductionRepository) SaveShotRow(ctx context.Context, projectID string, version int, row domain.ShotProduction) error {
	timeline, fields, _, err := shotJSON(row)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin shot row write: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	draft, err := shareDraftRow(ctx, tx, projectID, version)
	if err != nil {
		return err
	}
	if !draft {
		return domain.ErrAnimationDraftChanged
	}
	tag, err := tx.Exec(ctx, `UPDATE shot_production
		SET timeline = $5, creator_fields = $6, input_hash = $7, written_at = $8, review_note = $9, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND revision = $4`,
		projectID, version, row.ShotID, row.Revision, timeline, fields, row.InputHash, row.WrittenAt, row.ReviewNote)
	if err != nil {
		return fmt.Errorf("save shot row %s: %w", row.ShotID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrAnimationDraftChanged
	}
	return tx.Commit(ctx)
}

// LockAnimationDraft turns the draft into the locked document rec.Doc when its
// revision is still rec.Revision and no shot row changed since rowRevisions was
// read. A locked row and its shot rows are never written again.
func (r *AnimationProductionRepository) LockAnimationDraft(ctx context.Context, rec application.AnimationProductionRecord, rowRevisions map[string]int) error {
	doc, refs, err := animationJSON(rec.Doc, rec.InputRefs)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin animation-production lock: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockDraftRow(ctx, tx, rec.ProjectID, rec.Version, rec.Revision); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT shot_id, revision FROM shot_production WHERE project_id = $1 AND version = $2`, rec.ProjectID, rec.Version)
	if err != nil {
		return fmt.Errorf("read shot rows: %w", err)
	}
	seen := 0
	for rows.Next() {
		var id string
		var rev int
		if err := rows.Scan(&id, &rev); err != nil {
			rows.Close()
			return fmt.Errorf("scan shot row: %w", err)
		}
		if want, ok := rowRevisions[id]; !ok || want != rev {
			rows.Close()
			return domain.ErrAnimationDraftChanged
		}
		seen++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read shot rows: %w", err)
	}
	if seen != len(rowRevisions) {
		return domain.ErrAnimationDraftChanged
	}
	if _, err := tx.Exec(ctx, `UPDATE animation_production_versions
		SET status = 'locked', doc = $3, input_refs = $4, note = $5, locked_at = $6, locked_by = $7, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2`,
		rec.ProjectID, rec.Version, doc, refs, rec.Note, rec.LockedAt, domain.AnimationReviewer); err != nil {
		return fmt.Errorf("lock animation-production draft: %w", err)
	}
	return tx.Commit(ctx)
}

// animationBuildColumns are read from animation_builds aliased b; the last one
// counts the unfinished renders of every project requested before a pending one.
const animationBuildColumns = `b.build_no, b.version, b.shot_id, b.shot_version, b.render_hash, b.request, b.status, b.render_path,
	b.preview_path, b.source_project, b.duration_seconds, b.used_assets, b.error, b.requested_at, b.started_at, b.finished_at,
	CASE WHEN b.status = 'pending' THEN (SELECT count(*) FROM animation_builds o
		WHERE o.status IN ('pending', 'running') AND o.requested_at < b.requested_at) ELSE 0 END`

func scanAnimationBuild(row pgx.Row) (domain.AnimationBuild, error) {
	var b domain.AnimationBuild
	var used []byte
	if err := row.Scan(&b.BuildNo, &b.Version, &b.ShotID, &b.ShotVersion, &b.RenderHash, &b.Request, &b.Status, &b.RenderPath,
		&b.PreviewPath, &b.SourceProject, &b.DurationSeconds, &used, &b.Error, &b.RequestedAt, &b.StartedAt, &b.FinishedAt, &b.QueueAhead); err != nil {
		return b, err
	}
	if err := json.Unmarshal(used, &b.UsedAssets); err != nil {
		return b, fmt.Errorf("read used_assets of shot render %d: %w", b.BuildNo, err)
	}
	return b, nil
}

// AnimationBuilds returns the shot renders with the given numbers.
func (r *AnimationProductionRepository) AnimationBuilds(ctx context.Context, projectID string, buildNos []int) (map[int]domain.AnimationBuild, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+animationBuildColumns+` FROM animation_builds b
		WHERE b.project_id = $1 AND b.build_no = ANY($2)`, projectID, buildNos)
	if err != nil {
		return nil, fmt.Errorf("list shot renders: %w", err)
	}
	defer rows.Close()
	out := map[int]domain.AnimationBuild{}
	for rows.Next() {
		b, err := scanAnimationBuild(rows)
		if err != nil {
			return nil, fmt.Errorf("scan shot render: %w", err)
		}
		out[b.BuildNo] = b
	}
	return out, rows.Err()
}

// InsertAnimationBuild adds a pending render of row's shot in one
// transaction: the next build number of the video, the shot's next version
// across the video (never reused), the command plan makes for those two
// numbers, and the shot row pointed at it. Numbers are handed out under a
// per-video advisory lock. The version must still be a draft and the row
// still at row.Revision; otherwise domain.ErrAnimationDraftChanged.
func (r *AnimationProductionRepository) InsertAnimationBuild(ctx context.Context, projectID string, version int, row domain.ShotProduction,
	renderHash string, plan func(buildNo, shotVersion int) (json.RawMessage, error)) (domain.AnimationBuild, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.AnimationBuild{}, fmt.Errorf("begin shot render: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	draft, err := shareDraftRow(ctx, tx, projectID, version)
	if err != nil {
		return domain.AnimationBuild{}, err
	}
	if !draft {
		return domain.AnimationBuild{}, domain.ErrAnimationDraftChanged
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('animation_builds:' || $1))`, projectID); err != nil {
		return domain.AnimationBuild{}, fmt.Errorf("lock shot renders: %w", err)
	}
	var buildNo, shotVersion int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(build_no), 0) + 1,
			COALESCE(MAX(shot_version) FILTER (WHERE shot_id = $2), 0) + 1
		FROM animation_builds WHERE project_id = $1`, projectID, row.ShotID).Scan(&buildNo, &shotVersion); err != nil {
		return domain.AnimationBuild{}, fmt.Errorf("next shot render: %w", err)
	}
	request, err := plan(buildNo, shotVersion)
	if err != nil {
		return domain.AnimationBuild{}, err
	}
	tag, err := tx.Exec(ctx, `UPDATE shot_production
		SET build_no = $5, render_status = 'pending', render_error = '', revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND revision = $4`,
		projectID, version, row.ShotID, row.Revision, buildNo)
	if err != nil {
		return domain.AnimationBuild{}, fmt.Errorf("point shot row %s at render %d: %w", row.ShotID, buildNo, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.AnimationBuild{}, domain.ErrAnimationDraftChanged
	}
	b, err := scanAnimationBuild(tx.QueryRow(ctx, `INSERT INTO animation_builds AS b (project_id, build_no, version, shot_id, shot_version, render_hash, request, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending') RETURNING `+animationBuildColumns,
		projectID, buildNo, version, row.ShotID, shotVersion, renderHash, request))
	if err != nil {
		return domain.AnimationBuild{}, fmt.Errorf("insert shot render %d: %w", buildNo, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.AnimationBuild{}, fmt.Errorf("commit shot render %d: %w", buildNo, err)
	}
	return b, nil
}

// ConceptVersion returns one locked visual concept with its document, or
// domain.ErrNoVersion.
func (r *AnimationProductionRepository) ConceptVersion(ctx context.Context, projectID string, version int) (application.VersionRecord, error) {
	v := application.VersionRecord{ProjectID: projectID, Version: version}
	err := r.pool.QueryRow(ctx, `SELECT script_version, document, note, locked_at FROM visual_concept_versions
		WHERE project_id = $1 AND version = $2`, projectID, version).Scan(&v.ScriptVersion, &v.Document, &v.Note, &v.LockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.VersionRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.VersionRecord{}, fmt.Errorf("read visual concept v%d: %w", version, err)
	}
	return v, nil
}

// FinishAnimationBuild records render buildNo's outcome and, when the shot row
// of a draft version still points at it, copies it there: a ready render
// becomes the row's last ready render, a failed one its latest failure.
func (r *AnimationProductionRepository) FinishAnimationBuild(ctx context.Context, projectID string, buildNo int, result domain.AnimationBuildResult) error {
	used, err := json.Marshal(result.UsedAssets)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin shot render result: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var version, shotVersion int
	var shotID, status, renderHash string
	err = tx.QueryRow(ctx, `SELECT version, shot_id, shot_version, status, render_hash FROM animation_builds
		WHERE project_id = $1 AND build_no = $2 FOR UPDATE`, projectID, buildNo).Scan(&version, &shotID, &shotVersion, &status, &renderHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownAnimationBuild
	}
	if err != nil {
		return fmt.Errorf("read shot render %d: %w", buildNo, err)
	}
	if status != domain.BuildPending && status != domain.BuildRunning {
		return domain.ErrAnimationBuildFinished
	}
	if _, err := tx.Exec(ctx, `UPDATE animation_builds
		SET status = $3, render_path = $4, preview_path = $5, source_project = $6, duration_seconds = $7, used_assets = $8, error = $9, finished_at = now()
		WHERE project_id = $1 AND build_no = $2`, projectID, buildNo, result.Status, result.VideoPath, result.PosterPath, result.SourcePath,
		result.DurationSeconds, used, result.Error); err != nil {
		return fmt.Errorf("finish shot render %d: %w", buildNo, err)
	}
	draft, err := shareDraftRow(ctx, tx, projectID, version)
	if err != nil {
		return err
	}
	if draft {
		if err := copyBuildToShot(ctx, tx, projectID, version, shotID, buildNo, shotVersion, renderHash, used, result); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// StartAnimationBuild marks render buildNo running from now and the shot row
// of a draft that points at it too. Its revision is left alone: starting a
// render changes nothing the Creator edits.
func (r *AnimationProductionRepository) StartAnimationBuild(ctx context.Context, projectID string, buildNo int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin shot render start: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var version int
	var shotID, status string
	err = tx.QueryRow(ctx, `SELECT version, shot_id, status FROM animation_builds
		WHERE project_id = $1 AND build_no = $2 FOR UPDATE`, projectID, buildNo).Scan(&version, &shotID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownAnimationBuild
	}
	if err != nil {
		return fmt.Errorf("read shot render %d: %w", buildNo, err)
	}
	if status != domain.BuildPending && status != domain.BuildRunning {
		return domain.ErrAnimationBuildFinished
	}
	if _, err := tx.Exec(ctx, `UPDATE animation_builds SET status = 'running', started_at = now()
		WHERE project_id = $1 AND build_no = $2`, projectID, buildNo); err != nil {
		return fmt.Errorf("start shot render %d: %w", buildNo, err)
	}
	draft, err := shareDraftRow(ctx, tx, projectID, version)
	if err != nil {
		return err
	}
	if draft {
		if _, err := tx.Exec(ctx, `UPDATE shot_production SET render_status = 'running', updated_at = now()
			WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND build_no = $4`,
			projectID, version, shotID, buildNo); err != nil {
			return fmt.Errorf("mark %s rendering: %w", shotID, err)
		}
	}
	return tx.Commit(ctx)
}

// CancelAnimationBuild marks render buildNo cancelled when it has no outcome
// yet, and the shot row of a draft that still points at it too; the row keeps
// its last ready render. stop runs while the render's row is locked, so an
// outcome rendering reports meanwhile waits and then finds it cancelled.
func (r *AnimationProductionRepository) CancelAnimationBuild(ctx context.Context, projectID string, buildNo int, stop func(context.Context) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin shot render cancel: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var version int
	var shotID, status string
	err = tx.QueryRow(ctx, `SELECT version, shot_id, status FROM animation_builds
		WHERE project_id = $1 AND build_no = $2 FOR UPDATE`, projectID, buildNo).Scan(&version, &shotID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownAnimationBuild
	}
	if err != nil {
		return fmt.Errorf("read shot render %d: %w", buildNo, err)
	}
	if status != domain.BuildPending && status != domain.BuildRunning {
		return domain.ErrAnimationBuildFinished
	}
	if err := stop(ctx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE animation_builds SET status = 'cancelled', finished_at = now()
		WHERE project_id = $1 AND build_no = $2`, projectID, buildNo); err != nil {
		return fmt.Errorf("cancel shot render %d: %w", buildNo, err)
	}
	draft, err := shareDraftRow(ctx, tx, projectID, version)
	if err != nil {
		return err
	}
	if draft {
		if _, err := tx.Exec(ctx, `UPDATE shot_production
			SET render_status = 'cancelled', render_error = '', revision = revision + 1, updated_at = now()
			WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND build_no = $4`,
			projectID, version, shotID, buildNo); err != nil {
			return fmt.Errorf("mark %s render cancelled: %w", shotID, err)
		}
	}
	return tx.Commit(ctx)
}

func copyBuildToShot(ctx context.Context, tx pgx.Tx, projectID string, version int, shotID string, buildNo, shotVersion int,
	renderHash string, used []byte, result domain.AnimationBuildResult) error {
	var err error
	if result.Status == domain.BuildReady {
		_, err = tx.Exec(ctx, `UPDATE shot_production
			SET render_status = 'ready', render_hash = $5, shot_version = $6, render_path = $7, preview_path = $8, source_project = $9,
			    rendered_duration_seconds = $10, used_assets = $11, render_error = '', revision = revision + 1, updated_at = now()
			WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND build_no = $4`,
			projectID, version, shotID, buildNo, renderHash, shotVersion, result.VideoPath, result.PosterPath, result.SourcePath,
			result.DurationSeconds, used)
	} else {
		_, err = tx.Exec(ctx, `UPDATE shot_production
			SET render_status = 'failed', render_error = $5, revision = revision + 1, updated_at = now()
			WHERE project_id = $1 AND version = $2 AND shot_id = $3 AND build_no = $4`,
			projectID, version, shotID, buildNo, result.Error)
	}
	if err != nil {
		return fmt.Errorf("copy shot render %d to %s: %w", buildNo, shotID, err)
	}
	return nil
}

// AnimationModel returns the video's model of step 16; "" when none is saved.
func (r *AnimationProductionRepository) AnimationModel(ctx context.Context, projectID string) (string, error) {
	var m string
	err := r.pool.QueryRow(ctx, `SELECT animation_model FROM project_visual WHERE project_id = $1`, projectID).Scan(&m)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read animation model: %w", err)
	}
	return m, nil
}

// SetAnimationModel saves the video's model of step 16.
func (r *AnimationProductionRepository) SetAnimationModel(ctx context.Context, projectID, model string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO project_visual (project_id, animation_model) VALUES ($1, $2)
		ON CONFLICT (project_id) DO UPDATE SET animation_model = EXCLUDED.animation_model, updated_at = now()`, projectID, model)
	if err != nil {
		return fmt.Errorf("save animation model: %w", err)
	}
	return nil
}
