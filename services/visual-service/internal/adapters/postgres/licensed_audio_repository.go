package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"visual/internal/application"
	"visual/internal/domain"
)

// LicensedAudioRepository implements application.AudioLibraryPort over
// licensed_audio_assets. A file is in use when a sound_mix_versions row has an
// element of doc->'audio_tracks' whose source.asset_id is its id. A writer of
// such a track has to hold the asset row FOR SHARE in its transaction, so a
// deletion cannot slip between the check and the write.
type LicensedAudioRepository struct {
	pool *pgxpool.Pool
}

var _ application.AudioLibraryPort = (*LicensedAudioRepository)(nil)

// NewLicensedAudioRepository returns the repository over pool.
func NewLicensedAudioRepository(pool *pgxpool.Pool) *LicensedAudioRepository {
	return &LicensedAudioRepository{pool: pool}
}

const audioColumns = `asset_id, kind, title, file_path, original_name, format, codec, size_bytes, sha256,
	duration_seconds, sample_rate, channels, license_ref, license_source, license_url,
	COALESCE(to_char(expires_on, 'YYYY-MM-DD'), ''), conditions, requires_attribution, attribution_text,
	state, revision, created_at, updated_at`

func scanAudio(row pgx.Row) (domain.AudioAsset, error) {
	var a domain.AudioAsset
	err := row.Scan(&a.AssetID, &a.Kind, &a.Title, &a.FilePath, &a.OriginalName, &a.Format, &a.Codec, &a.SizeBytes, &a.SHA256,
		&a.DurationSeconds, &a.SampleRate, &a.Channels, &a.LicenseRef, &a.LicenseSource, &a.LicenseURL,
		&a.ExpiresOn, &a.Conditions, &a.RequiresAttribution, &a.AttributionText,
		&a.State, &a.Revision, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

// InsertAudioAsset adds an uploading row under the next AUDLIB id.
func (r *LicensedAudioRepository) InsertAudioAsset(ctx context.Context, in domain.NewAudioAsset) (domain.AudioAsset, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.AudioAsset{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var n int
	if err := tx.QueryRow(ctx, `INSERT INTO audio_library_seq (id, last) VALUES (TRUE, 1)
		ON CONFLICT (id) DO UPDATE SET last = audio_library_seq.last + 1 RETURNING last`).Scan(&n); err != nil {
		return domain.AudioAsset{}, fmt.Errorf("next audio id: %w", err)
	}
	id := domain.AudioAssetID(n)
	asset, err := scanAudio(tx.QueryRow(ctx, `INSERT INTO licensed_audio_assets (asset_id, kind, title, file_path,
			original_name, format, codec, size_bytes, sha256, duration_seconds, sample_rate, channels,
			license_ref, license_source, license_url, expires_on, conditions, requires_attribution, attribution_text, state)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,NULLIF($16,'')::date,$17,$18,$19,'uploading')
		RETURNING `+audioColumns,
		id, in.Kind, in.Title, domain.AudioFilePath(id, in.Format), in.OriginalName, in.Format, in.Codec, in.SizeBytes,
		in.SHA256, in.DurationSeconds, in.SampleRate, in.Channels, in.LicenseRef, in.LicenseSource, in.LicenseURL,
		in.ExpiresOn, in.Conditions, in.RequiresAttribution, in.AttributionText))
	if err != nil {
		return domain.AudioAsset{}, fmt.Errorf("insert audio asset: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.AudioAsset{}, fmt.Errorf("commit: %w", err)
	}
	return asset, nil
}

// missingOr returns ErrAudioAssetNotFound when no live row has the id, and
// otherwise when the row exists but did not match the write.
func (r *LicensedAudioRepository) missingOr(ctx context.Context, assetID string, otherwise error) error {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM licensed_audio_assets
		WHERE asset_id = $1 AND deleted_at IS NULL)`, assetID).Scan(&exists); err != nil {
		return fmt.Errorf("read audio asset: %w", err)
	}
	if !exists {
		return domain.ErrAudioAssetNotFound
	}
	return otherwise
}

// MarkAudioStored turns an uploading row ready.
func (r *LicensedAudioRepository) MarkAudioStored(ctx context.Context, assetID string) (domain.AudioAsset, error) {
	asset, err := scanAudio(r.pool.QueryRow(ctx, `UPDATE licensed_audio_assets SET state = 'ready', updated_at = now()
		WHERE asset_id = $1 AND state = 'uploading' AND deleted_at IS NULL RETURNING `+audioColumns, assetID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AudioAsset{}, r.missingOr(ctx, assetID, domain.ErrAudioNotUploading)
	}
	if err != nil {
		return domain.AudioAsset{}, fmt.Errorf("mark audio stored: %w", err)
	}
	return asset, nil
}

// ListAudioAssets returns the live rows, oldest first.
func (r *LicensedAudioRepository) ListAudioAssets(ctx context.Context) ([]domain.AudioAsset, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+audioColumns+` FROM licensed_audio_assets
		WHERE deleted_at IS NULL ORDER BY created_at, asset_id`)
	if err != nil {
		return nil, fmt.Errorf("list audio assets: %w", err)
	}
	defer rows.Close()
	var out []domain.AudioAsset
	for rows.Next() {
		a, err := scanAudio(rows)
		if err != nil {
			return nil, fmt.Errorf("read audio asset: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AudioUses returns, per asset id, the sound-mix versions that use it.
func (r *LicensedAudioRepository) AudioUses(ctx context.Context) (map[string][]domain.AudioUse, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT t->'source'->>'asset_id', v.project_id, v.version, v.status
		FROM sound_mix_versions v, jsonb_array_elements(COALESCE(v.doc->'audio_tracks', '[]'::jsonb)) t
		WHERE t->'source'->>'asset_id' IS NOT NULL
		ORDER BY 1, 2, 3`)
	if err != nil {
		return nil, fmt.Errorf("list audio uses: %w", err)
	}
	defer rows.Close()
	out := map[string][]domain.AudioUse{}
	for rows.Next() {
		var id string
		var use domain.AudioUse
		if err := rows.Scan(&id, &use.ProjectID, &use.Version, &use.Status); err != nil {
			return nil, fmt.Errorf("read audio use: %w", err)
		}
		out[id] = append(out[id], use)
	}
	return out, rows.Err()
}

// UpdateAudioLicense writes the title and licence of a row at revision.
func (r *LicensedAudioRepository) UpdateAudioLicense(ctx context.Context, assetID string, l domain.AudioLicense, revision int) (domain.AudioAsset, error) {
	asset, err := scanAudio(r.pool.QueryRow(ctx, `UPDATE licensed_audio_assets SET title = $3, license_ref = $4,
			license_source = $5, license_url = $6, expires_on = NULLIF($7,'')::date, conditions = $8,
			requires_attribution = $9, attribution_text = $10, revision = revision + 1, updated_at = now()
		WHERE asset_id = $1 AND revision = $2 AND deleted_at IS NULL RETURNING `+audioColumns,
		assetID, revision, l.Title, l.LicenseRef, l.LicenseSource, l.LicenseURL, l.ExpiresOn, l.Conditions,
		l.RequiresAttribution, l.AttributionText))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AudioAsset{}, r.missingOr(ctx, assetID, domain.ErrAudioAssetChanged)
	}
	if err != nil {
		return domain.AudioAsset{}, fmt.Errorf("update audio licence: %w", err)
	}
	return asset, nil
}

// audioUseRow is one sound-mix row that uses a file, with the ids of the tracks made from it.
type audioUseRow struct {
	use      domain.AudioUse
	trackIDs []string
}

// lockAudioUses reads and locks the sound-mix rows that use assetID, so a draft
// cannot be locked between the check and the removal of its tracks. The
// containment test is served by the GIN index on doc.
func lockAudioUses(ctx context.Context, tx pgx.Tx, assetID string) ([]audioUseRow, error) {
	rows, err := tx.Query(ctx, `SELECT v.project_id, v.version, v.status,
			ARRAY(SELECT t->>'track_id' FROM jsonb_array_elements(v.doc->'audio_tracks') t
				WHERE t->'source'->>'asset_id' = $1)
		FROM sound_mix_versions v
		WHERE v.doc @> jsonb_build_object('audio_tracks',
			jsonb_build_array(jsonb_build_object('source', jsonb_build_object('asset_id', $1::text))))
		ORDER BY v.project_id, v.version FOR UPDATE`, assetID)
	if err != nil {
		return nil, fmt.Errorf("find audio uses: %w", err)
	}
	defer rows.Close()
	var out []audioUseRow
	for rows.Next() {
		var u audioUseRow
		if err := rows.Scan(&u.use.ProjectID, &u.use.Version, &u.use.Status, &u.trackIDs); err != nil {
			return nil, fmt.Errorf("read audio use: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// DeleteAudioAsset soft deletes a row; see application.AudioLibraryPort.
func (r *LicensedAudioRepository) DeleteAudioAsset(ctx context.Context, assetID string, confirm bool) (string, []domain.AudioDraftRemoval, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var path string
	err = tx.QueryRow(ctx, `SELECT file_path FROM licensed_audio_assets
		WHERE asset_id = $1 AND deleted_at IS NULL FOR UPDATE`, assetID).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, domain.ErrAudioAssetNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("lock audio asset: %w", err)
	}

	uses, err := lockAudioUses(ctx, tx, assetID)
	if err != nil {
		return "", nil, err
	}
	var all, locked []domain.AudioUse
	for _, u := range uses {
		all = append(all, u.use)
		if u.use.Status == "locked" {
			locked = append(locked, u.use)
		}
	}
	if len(locked) > 0 {
		return "", nil, &domain.AudioInUseError{Locked: true, UsedBy: locked}
	}
	if len(all) > 0 && !confirm {
		return "", nil, &domain.AudioInUseError{UsedBy: all}
	}

	var removed []domain.AudioDraftRemoval
	for _, u := range uses {
		if _, err := tx.Exec(ctx, `UPDATE sound_mix_versions SET
				doc = jsonb_set(jsonb_set(doc, '{audio_tracks}', COALESCE((
					SELECT jsonb_agg(t ORDER BY n) FROM jsonb_array_elements(doc->'audio_tracks') WITH ORDINALITY AS e(t, n)
					WHERE t->'source'->>'asset_id' IS DISTINCT FROM $3), '[]'::jsonb)), '{approval}', 'null'::jsonb),
				revision = revision + 1, updated_at = now()
			WHERE project_id = $1 AND version = $2`, u.use.ProjectID, u.use.Version, assetID); err != nil {
			return "", nil, fmt.Errorf("remove tracks from draft: %w", err)
		}
		removed = append(removed, domain.AudioDraftRemoval{ProjectID: u.use.ProjectID, Version: u.use.Version, TrackIDs: u.trackIDs})
	}
	if _, err := tx.Exec(ctx, `UPDATE licensed_audio_assets SET deleted_at = now(), updated_at = now()
		WHERE asset_id = $1`, assetID); err != nil {
		return "", nil, fmt.Errorf("delete audio asset: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", nil, fmt.Errorf("commit: %w", err)
	}
	return path, removed, nil
}

// AbortAudioUpload removes the row of an upload that did not finish.
func (r *LicensedAudioRepository) AbortAudioUpload(ctx context.Context, assetID string) (string, error) {
	var path string
	err := r.pool.QueryRow(ctx, `DELETE FROM licensed_audio_assets
		WHERE asset_id = $1 AND state = 'uploading' AND deleted_at IS NULL RETURNING file_path`, assetID).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", r.missingOr(ctx, assetID, domain.ErrAudioNotUploading)
	}
	if err != nil {
		return "", fmt.Errorf("abort audio upload: %w", err)
	}
	return path, nil
}
