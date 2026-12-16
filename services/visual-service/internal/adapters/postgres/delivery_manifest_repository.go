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

// DeliveryRepository implements application.DeliveryStorePort. The draft and
// the locked versions share delivery_manifest_versions (ADR-0060); every
// export is a row of delivery_exports and every publication a row of
// delivery_publishes; the locked documents of steps 15 to 19 are read through
// the final-qc repository's chain.
type DeliveryRepository struct {
	*FinalQCRepository
}

var _ application.DeliveryStorePort = (*DeliveryRepository)(nil)

// NewDeliveryRepository returns the repository over pool.
func NewDeliveryRepository(pool *pgxpool.Pool) *DeliveryRepository {
	return &DeliveryRepository{FinalQCRepository: NewFinalQCRepository(pool)}
}

const deliveryColumns = `version, status, doc, input_refs, revision, note, locked_at`

// scanDelivery reads a version row; doc is the draft or the locked document,
// depending on the row's status.
func scanDelivery(row pgx.Row, projectID string) (application.DeliveryRecord, error) {
	rec := application.DeliveryRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	var target any = &rec.Draft
	if rec.Status == domain.DeliveryRowLocked {
		target = &rec.Doc
	}
	if err := json.Unmarshal(doc, target); err != nil {
		return rec, fmt.Errorf("read delivery-manifest v%d: %w", rec.Version, err)
	}
	rec.Draft.Normalize()
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read delivery-manifest v%d input refs: %w", rec.Version, err)
	}
	return rec, nil
}

// DeliveryDraft returns the draft, or domain.ErrDeliveryNoDraft.
func (r *DeliveryRepository) DeliveryDraft(ctx context.Context, projectID string) (application.DeliveryRecord, error) {
	rec, err := scanDelivery(r.pool.QueryRow(ctx, `SELECT `+deliveryColumns+` FROM delivery_manifest_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.DeliveryRecord{}, domain.ErrDeliveryNoDraft
	}
	if err != nil {
		return application.DeliveryRecord{}, fmt.Errorf("read delivery-manifest draft: %w", err)
	}
	return rec, nil
}

// DeliveryVersions lists the locked versions with their pins, oldest first.
func (r *DeliveryRepository) DeliveryVersions(ctx context.Context, projectID string) ([]application.DeliveryRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at, input_refs
		FROM delivery_manifest_versions WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list delivery-manifest versions: %w", err)
	}
	defer rows.Close()
	var out []application.DeliveryRecord
	for rows.Next() {
		rec := application.DeliveryRecord{ProjectID: projectID, Status: domain.DeliveryRowLocked}
		var refs []byte
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt, &refs); err != nil {
			return nil, fmt.Errorf("scan delivery-manifest version: %w", err)
		}
		if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
			return nil, fmt.Errorf("read delivery-manifest v%d input refs: %w", rec.Version, err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeliveryVersion returns one locked version, or domain.ErrNoVersion.
func (r *DeliveryRepository) DeliveryVersion(ctx context.Context, projectID string, version int) (application.DeliveryRecord, error) {
	rec, err := scanDelivery(r.pool.QueryRow(ctx, `SELECT `+deliveryColumns+` FROM delivery_manifest_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.DeliveryRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.DeliveryRecord{}, fmt.Errorf("read delivery-manifest version: %w", err)
	}
	return rec, nil
}

// InsertDeliveryDraft adds the draft; the one-draft index or a taken version
// number makes it domain.ErrDeliveryDraftExists.
func (r *DeliveryRepository) InsertDeliveryDraft(ctx context.Context, rec application.DeliveryRecord) error {
	rec.Draft.Normalize()
	doc, refs, err := jsonPair(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO delivery_manifest_versions (project_id, version, status, doc, input_refs, revision)
		VALUES ($1, $2, 'draft', $3, $4, 0)`, rec.ProjectID, rec.Version, doc, refs)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrDeliveryDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert delivery-manifest draft: %w", err)
	}
	return nil
}

// SaveDeliveryDraft writes the draft's doc and pins when its revision is
// still rec.Revision; the row's revision then grows by one.
func (r *DeliveryRepository) SaveDeliveryDraft(ctx context.Context, rec application.DeliveryRecord) error {
	rec.Draft.Normalize()
	doc, refs, err := jsonPair(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE delivery_manifest_versions SET doc = $4, input_refs = $5, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2 AND status = 'draft' AND revision = $3`, rec.ProjectID, rec.Version, rec.Revision, doc, refs)
	if err != nil {
		return fmt.Errorf("save delivery-manifest draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrDeliveryDraftChanged
	}
	return nil
}

// LockDeliveryDraft turns the draft into the locked document when its
// revision is still rec.Revision. A locked row is never written again.
func (r *DeliveryRepository) LockDeliveryDraft(ctx context.Context, rec application.DeliveryRecord, locked domain.DeliveryManifest) error {
	doc, refs, err := jsonPair(locked, rec.InputRefs)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE delivery_manifest_versions
		SET status = 'locked', doc = $4, input_refs = $5, note = $6, locked_at = $7, locked_by = $8, revision = revision + 1, updated_at = now()
		WHERE project_id = $1 AND version = $2 AND status = 'draft' AND revision = $3`,
		rec.ProjectID, rec.Version, rec.Revision, doc, refs, rec.Note, rec.LockedAt, domain.DeliveryApprover)
	if err != nil {
		return fmt.Errorf("lock delivery-manifest draft: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrDeliveryDraftChanged
	}
	return nil
}

func jsonPair(a, b any) (rawA, rawB []byte, err error) {
	if rawA, err = json.Marshal(a); err != nil {
		return
	}
	rawB, err = json.Marshal(b)
	return
}

// --- exports ---------------------------------------------------------------------------------

const deliveryExportColumns = `export_no, version, status, plan, export_hash, export_parts, dir, result, error, requested_at, finished_at`

func scanDeliveryExport(row pgx.Row) (domain.DeliveryExport, error) {
	var e domain.DeliveryExport
	var plan, parts, result []byte
	if err := row.Scan(&e.ExportNo, &e.Version, &e.Status, &plan, &e.ExportHash, &parts, &e.Dir, &result, &e.Error, &e.RequestedAt, &e.FinishedAt); err != nil {
		return e, err
	}
	if err := json.Unmarshal(plan, &e.Plan); err != nil {
		return e, fmt.Errorf("read plan of export %d: %w", e.ExportNo, err)
	}
	if err := json.Unmarshal(parts, &e.Parts); err != nil {
		return e, fmt.Errorf("read parts of export %d: %w", e.ExportNo, err)
	}
	if result != nil {
		e.Result = &domain.DeliveryExportResult{}
		if err := json.Unmarshal(result, e.Result); err != nil {
			return e, fmt.Errorf("read result of export %d: %w", e.ExportNo, err)
		}
	}
	return e, nil
}

// DeliveryExports returns the video's exports, newest first.
func (r *DeliveryRepository) DeliveryExports(ctx context.Context, projectID string) ([]domain.DeliveryExport, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+deliveryExportColumns+` FROM delivery_exports WHERE project_id = $1 ORDER BY export_no DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list delivery exports: %w", err)
	}
	defer rows.Close()
	out := []domain.DeliveryExport{}
	for rows.Next() {
		e, err := scanDeliveryExport(rows)
		if err != nil {
			return nil, fmt.Errorf("scan delivery export: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// InsertDeliveryExport adds a pending export in one transaction: the version
// must still be the draft (held FOR SHARE) and no export of the video may be
// unfinished since runningSince; the number is handed out under a per-video
// advisory lock and the plan gets the export's folder and zip name.
func (r *DeliveryRepository) InsertDeliveryExport(ctx context.Context, projectID string, version int, runningSince time.Time,
	plan domain.DeliveryExportPlan, parts domain.DeliveryExportParts) (domain.DeliveryExport, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.DeliveryExport{}, fmt.Errorf("begin delivery export: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var one int
	err = tx.QueryRow(ctx, `SELECT 1 FROM delivery_manifest_versions WHERE project_id = $1 AND version = $2 AND status = 'draft' FOR SHARE`,
		projectID, version).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.DeliveryExport{}, domain.ErrDeliveryDraftChanged
	}
	if err != nil {
		return domain.DeliveryExport{}, fmt.Errorf("read delivery-manifest draft: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('delivery_exports:' || $1))`, projectID); err != nil {
		return domain.DeliveryExport{}, fmt.Errorf("lock delivery exports: %w", err)
	}
	var running bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delivery_exports WHERE project_id = $1
			AND status IN ('pending', 'running') AND requested_at > $2)`, projectID, runningSince).Scan(&running); err != nil {
		return domain.DeliveryExport{}, fmt.Errorf("read running delivery exports: %w", err)
	}
	if running {
		return domain.DeliveryExport{}, domain.ErrDeliveryExportRunning
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(export_no), 0) + 1 FROM delivery_exports WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		return domain.DeliveryExport{}, fmt.Errorf("next delivery export: %w", err)
	}
	plan = plan.WithOutput(projectID, version, n)
	rawPlan, rawParts, err := jsonPair(plan, parts)
	if err != nil {
		return domain.DeliveryExport{}, err
	}
	e, err := scanDeliveryExport(tx.QueryRow(ctx, `INSERT INTO delivery_exports (project_id, export_no, version, status, plan, export_hash, export_parts, dir)
		VALUES ($1, $2, $3, 'pending', $4, $5, $6, $7) RETURNING `+deliveryExportColumns,
		projectID, n, version, rawPlan, parts.Hash(), rawParts, domain.DeliveryExportDir(version, n)))
	if err != nil {
		return domain.DeliveryExport{}, fmt.Errorf("insert delivery export %d: %w", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.DeliveryExport{}, fmt.Errorf("commit delivery export %d: %w", n, err)
	}
	return e, nil
}

// FinishDeliveryExport records export exportNo's outcome.
func (r *DeliveryRepository) FinishDeliveryExport(ctx context.Context, projectID string, exportNo int, result domain.DeliveryExportResult) error {
	var raw []byte
	if result.Status == domain.BuildReady {
		b, err := json.Marshal(result)
		if err != nil {
			return err
		}
		raw = b
	}
	tag, err := r.pool.Exec(ctx, `UPDATE delivery_exports SET status = $3, result = $4, error = $5, finished_at = now()
		WHERE project_id = $1 AND export_no = $2 AND status IN ('pending', 'running')`, projectID, exportNo, result.Status, raw, result.Error)
	if err != nil {
		return fmt.Errorf("finish delivery export %d: %w", exportNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.rowMissingOrFinished(ctx, `SELECT 1 FROM delivery_exports WHERE project_id = $1 AND export_no = $2`, projectID, exportNo,
		domain.ErrUnknownDeliveryExport, domain.ErrDeliveryExportFinished)
}

// CancelDeliveryExport marks a pending or running export cancelled.
func (r *DeliveryRepository) CancelDeliveryExport(ctx context.Context, projectID string, exportNo int) error {
	tag, err := r.pool.Exec(ctx, `UPDATE delivery_exports SET status = 'cancelled', finished_at = now()
		WHERE project_id = $1 AND export_no = $2 AND status IN ('pending', 'running')`, projectID, exportNo)
	if err != nil {
		return fmt.Errorf("cancel delivery export %d: %w", exportNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.rowMissingOrFinished(ctx, `SELECT 1 FROM delivery_exports WHERE project_id = $1 AND export_no = $2`, projectID, exportNo,
		domain.ErrUnknownDeliveryExport, domain.ErrDeliveryExportFinished)
}

// rowMissingOrFinished tells an unknown row (missing) from one that already
// has its outcome (finished).
func (r *DeliveryRepository) rowMissingOrFinished(ctx context.Context, query, projectID string, n int, missing, finished error) error {
	var one int
	err := r.pool.QueryRow(ctx, query, projectID, n).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return fmt.Errorf("read row %d: %w", n, err)
	}
	return finished
}

// --- publications ----------------------------------------------------------------------------

const deliveryPublishColumns = `publish_no, manifest_version, output_id, channel_id, visibility, publish_at, status, youtube_video_url,
	caption_status, error, requested_at, finished_at, awaits_export`

func scanDeliveryPublish(row pgx.Row) (domain.DeliveryPublication, error) {
	var p domain.DeliveryPublication
	err := row.Scan(&p.PublishNo, &p.ManifestVersion, &p.OutputID, &p.ChannelID, &p.Visibility, &p.PublishAt, &p.Status, &p.YoutubeVideoURL,
		&p.CaptionStatus, &p.Error, &p.RequestedAt, &p.FinishedAt, &p.AwaitsExport)
	return p, err
}

// DeliveryPublications returns the video's publications, newest first.
func (r *DeliveryRepository) DeliveryPublications(ctx context.Context, projectID string) ([]domain.DeliveryPublication, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+deliveryPublishColumns+` FROM delivery_publishes WHERE project_id = $1 ORDER BY publish_no DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list delivery publications: %w", err)
	}
	defer rows.Close()
	out := []domain.DeliveryPublication{}
	for rows.Next() {
		p, err := scanDeliveryPublish(rows)
		if err != nil {
			return nil, fmt.Errorf("scan delivery publication: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// InsertDeliveryPublication adds a pending publication in one transaction,
// under a per-video advisory lock: manifestVersion must be the latest locked
// version and no draft may be open, and no publication may be unfinished.
func (r *DeliveryRepository) InsertDeliveryPublication(ctx context.Context, projectID string, manifestVersion int,
	req domain.DeliveryPublishRequest) (domain.DeliveryPublication, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("begin delivery publication: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('delivery_publishes:' || $1))`, projectID); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("lock delivery publications: %w", err)
	}
	var latest int
	var draft bool
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version) FILTER (WHERE status = 'locked'), 0), COALESCE(bool_or(status = 'draft'), false)
		FROM delivery_manifest_versions WHERE project_id = $1`, projectID).Scan(&latest, &draft); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("read delivery-manifest versions: %w", err)
	}
	if draft || latest != manifestVersion {
		return domain.DeliveryPublication{}, domain.ErrDeliveryNotLocked
	}
	var running bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delivery_publishes WHERE project_id = $1 AND status IN ('pending', 'running'))`,
		projectID).Scan(&running); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("read running delivery publications: %w", err)
	}
	if running {
		return domain.DeliveryPublication{}, domain.ErrDeliveryPublishRunning
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(publish_no), 0) + 1 FROM delivery_publishes WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("next delivery publication: %w", err)
	}
	p, err := scanDeliveryPublish(tx.QueryRow(ctx, `INSERT INTO delivery_publishes (project_id, publish_no, manifest_version, output_id, channel_id,
		visibility, publish_at, status) VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending') RETURNING `+deliveryPublishColumns,
		projectID, n, manifestVersion, req.OutputID, req.ChannelID, req.Visibility, req.PublishAt))
	if err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("insert delivery publication %d: %w", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("commit delivery publication %d: %w", n, err)
	}
	return p, nil
}

// InsertAwaitingDeliveryPublication adds a pending publication of version
// that waits for its export, in one transaction under the same advisory lock
// as InsertDeliveryPublication: version must be the open draft, or the
// latest locked version with no draft open (its export locked it meanwhile),
// otherwise domain.ErrDeliveryDraftChanged; no publication may be unfinished.
func (r *DeliveryRepository) InsertAwaitingDeliveryPublication(ctx context.Context, projectID string, version int,
	req domain.DeliveryPublishRequest) (domain.DeliveryPublication, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("begin awaiting delivery publication: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('delivery_publishes:' || $1))`, projectID); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("lock delivery publications: %w", err)
	}
	var latest, draft int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version) FILTER (WHERE status = 'locked'), 0), COALESCE(MAX(version) FILTER (WHERE status = 'draft'), 0)
		FROM delivery_manifest_versions WHERE project_id = $1`, projectID).Scan(&latest, &draft); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("read delivery-manifest versions: %w", err)
	}
	if version != draft && (draft != 0 || version != latest) {
		return domain.DeliveryPublication{}, domain.ErrDeliveryDraftChanged
	}
	var running bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delivery_publishes WHERE project_id = $1 AND status IN ('pending', 'running'))`,
		projectID).Scan(&running); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("read running delivery publications: %w", err)
	}
	if running {
		return domain.DeliveryPublication{}, domain.ErrDeliveryPublishRunning
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(publish_no), 0) + 1 FROM delivery_publishes WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("next delivery publication: %w", err)
	}
	p, err := scanDeliveryPublish(tx.QueryRow(ctx, `INSERT INTO delivery_publishes (project_id, publish_no, manifest_version, output_id, channel_id,
		visibility, publish_at, status, awaits_export) VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending', true) RETURNING `+deliveryPublishColumns,
		projectID, n, version, req.OutputID, req.ChannelID, req.Visibility, req.PublishAt))
	if err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("insert awaiting delivery publication %d: %w", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.DeliveryPublication{}, fmt.Errorf("commit awaiting delivery publication %d: %w", n, err)
	}
	return p, nil
}

// ClaimAwaitingDeliveryPublication clears awaits_export of publication
// publishNo when it is still pending and waiting; it reports whether it did,
// so only one caller hands the publication to the publisher.
func (r *DeliveryRepository) ClaimAwaitingDeliveryPublication(ctx context.Context, projectID string, publishNo int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE delivery_publishes SET awaits_export = false
		WHERE project_id = $1 AND publish_no = $2 AND status = 'pending' AND awaits_export`, projectID, publishNo)
	if err != nil {
		return false, fmt.Errorf("claim awaiting delivery publication %d: %w", publishNo, err)
	}
	return tag.RowsAffected() > 0, nil
}

// EndAwaitingDeliveryPublications gives the pending publications of version
// that still wait for their export the outcome status (failed or cancelled)
// with reason, and returns how many it ended.
func (r *DeliveryRepository) EndAwaitingDeliveryPublications(ctx context.Context, projectID string, version int, status, reason string) (int, error) {
	if status != domain.PublishFailed && status != domain.PublishCancelled {
		return 0, fmt.Errorf("end awaiting delivery publications: status %q is neither failed nor cancelled", status)
	}
	tag, err := r.pool.Exec(ctx, `UPDATE delivery_publishes SET status = $3, error = $4, awaits_export = false, finished_at = now()
		WHERE project_id = $1 AND manifest_version = $2 AND status = 'pending' AND awaits_export`, projectID, version, status, reason)
	if err != nil {
		return 0, fmt.Errorf("end awaiting delivery publications of v%d: %w", version, err)
	}
	return int(tag.RowsAffected()), nil
}

// FinishDeliveryPublication records publication publishNo's outcome. A
// published outcome of a cancelled publication is still recorded: the video
// is public on the channel.
func (r *DeliveryRepository) FinishDeliveryPublication(ctx context.Context, projectID string, publishNo int, result domain.DeliveryPublishResult) error {
	allowed := `status IN ('pending', 'running')`
	if result.Status == domain.PublishPublished {
		allowed = `status IN ('pending', 'running', 'cancelled')`
	}
	tag, err := r.pool.Exec(ctx, `UPDATE delivery_publishes SET status = $3, youtube_video_url = $4, caption_status = $5, error = $6, finished_at = now()
		WHERE project_id = $1 AND publish_no = $2 AND `+allowed, projectID, publishNo, result.Status, result.YoutubeVideoURL, result.CaptionStatus, result.Error)
	if err != nil {
		return fmt.Errorf("finish delivery publication %d: %w", publishNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.rowMissingOrFinished(ctx, `SELECT 1 FROM delivery_publishes WHERE project_id = $1 AND publish_no = $2`, projectID, publishNo,
		domain.ErrUnknownDeliveryPublish, domain.ErrDeliveryPublishFinished)
}

// CancelDeliveryPublication marks a pending publication cancelled. The
// subquery of RETURNING reads the statement's snapshot, so it returns the
// status the row had before the update, which tells the outcome apart.
func (r *DeliveryRepository) CancelDeliveryPublication(ctx context.Context, projectID string, publishNo int) error {
	var status string
	err := r.pool.QueryRow(ctx, `UPDATE delivery_publishes SET status = CASE WHEN status = 'pending' THEN 'cancelled' ELSE status END,
		finished_at = CASE WHEN status = 'pending' THEN now() ELSE finished_at END,
		awaits_export = CASE WHEN status = 'pending' THEN false ELSE awaits_export END
		WHERE project_id = $1 AND publish_no = $2 RETURNING (SELECT status FROM delivery_publishes WHERE project_id = $1 AND publish_no = $2)`,
		projectID, publishNo).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownDeliveryPublish
	}
	if err != nil {
		return fmt.Errorf("cancel delivery publication %d: %w", publishNo, err)
	}
	switch status {
	case domain.PublishPending:
		return nil
	case domain.PublishRunning:
		return domain.ErrDeliveryPublishInProgress
	}
	return domain.ErrDeliveryPublishFinished
}

var _ application.DeliveryAIStorePort = (*DeliveryRepository)(nil)

// DeliveryThumbnailPrompt returns the video's thumbnail image prompt; "" when none.
func (r *DeliveryRepository) DeliveryThumbnailPrompt(ctx context.Context, projectID string) (string, error) {
	var p string
	err := r.pool.QueryRow(ctx, `SELECT delivery_thumbnail_prompt FROM project_visual WHERE project_id = $1`, projectID).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read thumbnail prompt: %w", err)
	}
	return p, nil
}

// SetDeliveryThumbnailPrompt saves the video's thumbnail image prompt.
func (r *DeliveryRepository) SetDeliveryThumbnailPrompt(ctx context.Context, projectID, prompt string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO project_visual (project_id, delivery_thumbnail_prompt) VALUES ($1, $2)
		ON CONFLICT (project_id) DO UPDATE SET delivery_thumbnail_prompt = EXCLUDED.delivery_thumbnail_prompt, updated_at = now()`,
		projectID, prompt)
	if err != nil {
		return fmt.Errorf("save thumbnail prompt: %w", err)
	}
	return nil
}
