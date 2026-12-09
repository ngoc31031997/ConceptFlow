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

// SoundMixRepository implements application.SoundMixStorePort. The draft and
// the locked versions share sound_mix_versions (ADR-0060), the tracks living in
// doc->'audio_tracks'; every mix is a row of sound_mixes; the locked documents
// of steps 13 to 18 are read through the edit-manifest repository. A write of
// tracks holds every library row they use FOR SHARE in its transaction, so a
// library deletion (which takes the row FOR UPDATE) cannot slip in between.
type SoundMixRepository struct {
	*EditManifestRepository
}

var _ application.SoundMixStorePort = (*SoundMixRepository)(nil)

// NewSoundMixRepository returns the repository over pool.
func NewSoundMixRepository(pool *pgxpool.Pool) *SoundMixRepository {
	return &SoundMixRepository{EditManifestRepository: NewEditManifestRepository(pool)}
}

const soundColumns = `version, status, doc, input_refs, revision, note, locked_at`

// scanSound reads a version row; doc is the draft or the locked document,
// depending on the row's status.
func scanSound(row pgx.Row, projectID string) (application.SoundMixRecord, error) {
	rec := application.SoundMixRecord{ProjectID: projectID}
	var doc, refs []byte
	if err := row.Scan(&rec.Version, &rec.Status, &doc, &refs, &rec.Revision, &rec.Note, &rec.LockedAt); err != nil {
		return rec, err
	}
	var target any = &rec.Draft
	if rec.Status == domain.SoundRowLocked {
		target = &rec.Doc
	}
	if err := json.Unmarshal(doc, target); err != nil {
		return rec, fmt.Errorf("read sound-mix v%d: %w", rec.Version, err)
	}
	rec.Draft.Normalize()
	if err := json.Unmarshal(refs, &rec.InputRefs); err != nil {
		return rec, fmt.Errorf("read sound-mix v%d input refs: %w", rec.Version, err)
	}
	return rec, nil
}

// AudioAssets returns the live library rows among ids.
func (r *SoundMixRepository) AudioAssets(ctx context.Context, ids []string) (map[string]domain.AudioAsset, error) {
	out := map[string]domain.AudioAsset{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT `+audioColumns+` FROM licensed_audio_assets
		WHERE asset_id = ANY($1) AND deleted_at IS NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("read audio assets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanAudio(rows)
		if err != nil {
			return nil, fmt.Errorf("read audio asset: %w", err)
		}
		out[a.AssetID] = a
	}
	return out, rows.Err()
}

// SoundDraft returns the draft, or domain.ErrSoundNoDraft.
func (r *SoundMixRepository) SoundDraft(ctx context.Context, projectID string) (application.SoundMixRecord, error) {
	rec, err := scanSound(r.pool.QueryRow(ctx, `SELECT `+soundColumns+` FROM sound_mix_versions
		WHERE project_id = $1 AND status = 'draft'`, projectID), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.SoundMixRecord{}, domain.ErrSoundNoDraft
	}
	if err != nil {
		return application.SoundMixRecord{}, fmt.Errorf("read sound-mix draft: %w", err)
	}
	return rec, nil
}

// SoundVersions lists the locked versions with their final video path, oldest first.
func (r *SoundMixRepository) SoundVersions(ctx context.Context, projectID string) ([]application.SoundMixRecord, error) {
	rows, err := r.pool.Query(ctx, `SELECT version, note, locked_at, COALESCE(doc->>'video_with_final_audio_path', '')
		FROM sound_mix_versions WHERE project_id = $1 AND status = 'locked' ORDER BY version`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list sound-mix versions: %w", err)
	}
	defer rows.Close()
	var out []application.SoundMixRecord
	for rows.Next() {
		rec := application.SoundMixRecord{ProjectID: projectID, Status: domain.SoundRowLocked}
		if err := rows.Scan(&rec.Version, &rec.Note, &rec.LockedAt, &rec.Doc.VideoWithFinalAudioPath); err != nil {
			return nil, fmt.Errorf("scan sound-mix version: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// SoundVersion returns one locked version, or domain.ErrNoVersion.
func (r *SoundMixRepository) SoundVersion(ctx context.Context, projectID string, version int) (application.SoundMixRecord, error) {
	rec, err := scanSound(r.pool.QueryRow(ctx, `SELECT `+soundColumns+` FROM sound_mix_versions
		WHERE project_id = $1 AND version = $2 AND status = 'locked'`, projectID, version), projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.SoundMixRecord{}, domain.ErrNoVersion
	}
	if err != nil {
		return application.SoundMixRecord{}, fmt.Errorf("read sound-mix version: %w", err)
	}
	return rec, nil
}

func soundJSON(doc any, refs domain.SoundSourceVersions) (rawDoc, rawRefs []byte, err error) {
	if rawDoc, err = json.Marshal(doc); err != nil {
		return
	}
	rawRefs, err = json.Marshal(refs)
	return
}

// InsertSoundDraft adds the draft; the one-draft index or a taken version
// number makes it domain.ErrSoundDraftExists.
func (r *SoundMixRepository) InsertSoundDraft(ctx context.Context, rec application.SoundMixRecord) error {
	rec.Draft.Normalize()
	doc, refs, err := soundJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO sound_mix_versions (project_id, version, status, doc, input_refs, revision)
		VALUES ($1, $2, 'draft', $3, $4, 0)`, rec.ProjectID, rec.Version, doc, refs)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrSoundDraftExists
	}
	if err != nil {
		return fmt.Errorf("insert sound-mix draft: %w", err)
	}
	return nil
}

// lockSoundDraftRow takes the draft row of version for update inside tx when
// its revision is still revision; otherwise domain.ErrSoundDraftChanged.
func lockSoundDraftRow(ctx context.Context, tx pgx.Tx, projectID string, version, revision int) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM sound_mix_versions
		WHERE project_id = $1 AND version = $2 AND status = 'draft' AND revision = $3 FOR UPDATE`, projectID, version, revision).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrSoundDraftChanged
	}
	if err != nil {
		return fmt.Errorf("lock sound-mix draft: %w", err)
	}
	return nil
}

// holdAudioAssets takes every live library row of ids FOR SHARE inside tx, one
// by one in id order, and returns them; a row that is not live is absent.
func holdAudioAssets(ctx context.Context, tx pgx.Tx, ids []string) (map[string]domain.AudioAsset, error) {
	out := map[string]domain.AudioAsset{}
	for _, id := range ids {
		a, err := scanAudio(tx.QueryRow(ctx, `SELECT `+audioColumns+` FROM licensed_audio_assets
			WHERE asset_id = $1 AND deleted_at IS NULL FOR SHARE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("hold audio asset %s: %w", id, err)
		}
		out[id] = a
	}
	return out, nil
}

// writeSoundDraft runs a draft write in one transaction: the draft row at
// rec.Revision for update, the library rows of tracks held FOR SHARE, then
// write with them.
func (r *SoundMixRepository) writeSoundDraft(ctx context.Context, rec application.SoundMixRecord, tracks []domain.SoundTrack,
	write func(tx pgx.Tx, held map[string]domain.AudioAsset) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin sound-mix write: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockSoundDraftRow(ctx, tx, rec.ProjectID, rec.Version, rec.Revision); err != nil {
		return err
	}
	held, err := holdAudioAssets(ctx, tx, domain.LibraryAssetIDs(tracks))
	if err != nil {
		return err
	}
	if err := write(tx, held); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SaveSoundDraft writes the draft's doc and pins when its revision is still
// rec.Revision and check accepts the library rows its tracks use.
func (r *SoundMixRepository) SaveSoundDraft(ctx context.Context, rec application.SoundMixRecord, check application.SoundAssetCheck) error {
	rec.Draft.Normalize()
	doc, refs, err := soundJSON(rec.Draft, rec.InputRefs)
	if err != nil {
		return err
	}
	return r.writeSoundDraft(ctx, rec, rec.Draft.AudioTracks, func(tx pgx.Tx, held map[string]domain.AudioAsset) error {
		if check != nil {
			if err := check(held); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE sound_mix_versions SET doc = $3, input_refs = $4, revision = revision + 1, updated_at = now()
			WHERE project_id = $1 AND version = $2`, rec.ProjectID, rec.Version, doc, refs); err != nil {
			return fmt.Errorf("save sound-mix draft: %w", err)
		}
		return nil
	})
}

// LockSoundDraft turns the draft into the locked document build makes from
// the held library rows. A locked row is never written again.
func (r *SoundMixRepository) LockSoundDraft(ctx context.Context, rec application.SoundMixRecord,
	build func(map[string]domain.AudioAsset) (domain.SoundMix, error)) error {
	return r.writeSoundDraft(ctx, rec, rec.Draft.AudioTracks, func(tx pgx.Tx, held map[string]domain.AudioAsset) error {
		locked, err := build(held)
		if err != nil {
			return err
		}
		doc, refs, err := soundJSON(locked, rec.InputRefs)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sound_mix_versions
			SET status = 'locked', doc = $3, input_refs = $4, note = $5, locked_at = $6, locked_by = $7, revision = revision + 1, updated_at = now()
			WHERE project_id = $1 AND version = $2`,
			rec.ProjectID, rec.Version, doc, refs, rec.Note, rec.LockedAt, domain.SoundApprover); err != nil {
			return fmt.Errorf("lock sound-mix draft: %w", err)
		}
		return nil
	})
}

const soundMixColumns = `mix_no, version, status, plan, mix_hash, final_mix_path, video_path, mix_project_path, voice_stem_path,
	bed_stem_path, measurements, note, error, requested_at, finished_at`

func scanSoundMix(row pgx.Row) (domain.SoundMixRun, error) {
	var m domain.SoundMixRun
	var plan, measurements []byte
	if err := row.Scan(&m.MixNo, &m.Version, &m.Status, &plan, &m.MixHash, &m.FinalMixPath, &m.VideoPath, &m.MixProjectPath,
		&m.VoiceStemPath, &m.BedStemPath, &measurements, &m.Note, &m.Error, &m.RequestedAt, &m.FinishedAt); err != nil {
		return m, err
	}
	if err := json.Unmarshal(plan, &m.Plan); err != nil {
		return m, fmt.Errorf("read plan of mix %d: %w", m.MixNo, err)
	}
	if measurements != nil {
		m.Measurements = &domain.SoundMeasurements{}
		if err := json.Unmarshal(measurements, m.Measurements); err != nil {
			return m, fmt.Errorf("read measurements of mix %d: %w", m.MixNo, err)
		}
	}
	return m, nil
}

// SoundMixes returns the mixes of a version, newest first.
func (r *SoundMixRepository) SoundMixes(ctx context.Context, projectID string, version int) ([]domain.SoundMixRun, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+soundMixColumns+` FROM sound_mixes
		WHERE project_id = $1 AND version = $2 ORDER BY mix_no DESC`, projectID, version)
	if err != nil {
		return nil, fmt.Errorf("list mixes: %w", err)
	}
	defer rows.Close()
	out := []domain.SoundMixRun{}
	for rows.Next() {
		m, err := scanSoundMix(rows)
		if err != nil {
			return nil, fmt.Errorf("scan mix: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// InsertSoundMix adds a pending mix in one transaction: the version must still
// be the draft at draftRevision (held FOR SHARE) with no mix unfinished since
// runningSince; the number is handed out under a per-video advisory lock, and
// plan makes the command for it.
func (r *SoundMixRepository) InsertSoundMix(ctx context.Context, projectID string, version, draftRevision int, runningSince time.Time,
	mix domain.SoundMixRun, plan func(mixNo int) domain.SoundMixPlan) (domain.SoundMixRun, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.SoundMixRun{}, fmt.Errorf("begin mix: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var one int
	err = tx.QueryRow(ctx, `SELECT 1 FROM sound_mix_versions WHERE project_id = $1 AND version = $2 AND status = 'draft'
		AND revision = $3 FOR SHARE`, projectID, version, draftRevision).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SoundMixRun{}, domain.ErrSoundDraftChanged
	}
	if err != nil {
		return domain.SoundMixRun{}, fmt.Errorf("read sound-mix draft: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('sound_mixes:' || $1))`, projectID); err != nil {
		return domain.SoundMixRun{}, fmt.Errorf("lock mixes: %w", err)
	}
	var running bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sound_mixes WHERE project_id = $1 AND version = $2
			AND status IN ('pending', 'running') AND requested_at > $3)`, projectID, version, runningSince).Scan(&running); err != nil {
		return domain.SoundMixRun{}, fmt.Errorf("read running mixes: %w", err)
	}
	if running {
		return domain.SoundMixRun{}, domain.ErrSoundMixRunning
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(mix_no), 0) + 1 FROM sound_mixes WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		return domain.SoundMixRun{}, fmt.Errorf("next mix: %w", err)
	}
	raw, err := json.Marshal(plan(n))
	if err != nil {
		return domain.SoundMixRun{}, err
	}
	m, err := scanSoundMix(tx.QueryRow(ctx, `INSERT INTO sound_mixes (project_id, mix_no, version, status, plan, mix_hash, note)
		VALUES ($1, $2, $3, 'pending', $4, $5, $6) RETURNING `+soundMixColumns,
		projectID, n, version, raw, mix.MixHash, mix.Note))
	if err != nil {
		return domain.SoundMixRun{}, fmt.Errorf("insert mix %d: %w", n, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.SoundMixRun{}, fmt.Errorf("commit mix %d: %w", n, err)
	}
	return m, nil
}

// FinishSoundMix records mix mixNo's outcome.
func (r *SoundMixRepository) FinishSoundMix(ctx context.Context, projectID string, mixNo int, result domain.SoundMixResult) error {
	var measurements []byte
	if result.Measurements != nil {
		raw, err := json.Marshal(result.Measurements)
		if err != nil {
			return err
		}
		measurements = raw
	}
	tag, err := r.pool.Exec(ctx, `UPDATE sound_mixes
		SET status = $3, final_mix_path = $4, video_path = $5, mix_project_path = $6, voice_stem_path = $7, bed_stem_path = $8,
			measurements = $9, error = $10, finished_at = now()
		WHERE project_id = $1 AND mix_no = $2 AND status IN ('pending', 'running')`,
		projectID, mixNo, result.Status, result.FinalMixPath, result.VideoPath, result.ProjectPath, result.VoiceStemPath,
		result.BedStemPath, measurements, result.Error)
	if err != nil {
		return fmt.Errorf("finish mix %d: %w", mixNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.mixMissingOrFinished(ctx, projectID, mixNo)
}

// CancelSoundMix marks a pending or running mix cancelled.
func (r *SoundMixRepository) CancelSoundMix(ctx context.Context, projectID string, mixNo int) error {
	tag, err := r.pool.Exec(ctx, `UPDATE sound_mixes SET status = 'cancelled', finished_at = now()
		WHERE project_id = $1 AND mix_no = $2 AND status IN ('pending', 'running')`, projectID, mixNo)
	if err != nil {
		return fmt.Errorf("cancel mix %d: %w", mixNo, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.mixMissingOrFinished(ctx, projectID, mixNo)
}

// mixMissingOrFinished tells an unknown mix from one that already has its outcome.
func (r *SoundMixRepository) mixMissingOrFinished(ctx context.Context, projectID string, mixNo int) error {
	var one int
	err := r.pool.QueryRow(ctx, `SELECT 1 FROM sound_mixes WHERE project_id = $1 AND mix_no = $2`, projectID, mixNo).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnknownSoundMix
	}
	if err != nil {
		return fmt.Errorf("read mix %d: %w", mixNo, err)
	}
	return domain.ErrSoundMixFinished
}
