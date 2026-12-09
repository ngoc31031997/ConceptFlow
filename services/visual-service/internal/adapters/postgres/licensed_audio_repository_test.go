package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

func TestLicensedAudioRepository(t *testing.T) {
	data := openTestPool(t)
	repo := NewLicensedAudioRepository(data.pool)
	ctx := context.Background()
	const p1, p2 = "test-licensed-audio-1", "test-licensed-audio-2"
	var ids []string
	t.Cleanup(func() {
		for _, p := range []string{p1, p2} {
			_ = data.DeleteProjectData(ctx, p)
		}
		_, _ = data.pool.Exec(ctx, "DELETE FROM licensed_audio_assets WHERE asset_id = ANY($1)", ids)
	})
	insert := func() domain.AudioAsset {
		a, err := repo.InsertAudioAsset(ctx, domain.NewAudioAsset{Kind: "music", OriginalName: "t.wav", Format: "wav",
			Codec: "pcm_s16le", SizeBytes: 10, SHA256: strings.Repeat("b", 64), DurationSeconds: 3, SampleRate: 48000, Channels: 2,
			AudioLicense: domain.AudioLicense{Title: "t", LicenseRef: "L", LicenseSource: "S", ExpiresOn: "2030-01-31"}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.AssetID)
		return a
	}

	first, second := insert(), insert()
	if first.AssetID == second.AssetID || first.State != "uploading" || first.ExpiresOn != "2030-01-31" ||
		first.FilePath != "audio-library/"+first.AssetID+"/source.wav" {
		t.Fatalf("inserted: %+v", first)
	}
	if _, err := repo.MarkAudioStored(ctx, first.AssetID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.MarkAudioStored(ctx, first.AssetID); !errors.Is(err, domain.ErrAudioNotUploading) {
		t.Errorf("stored twice: %v", err)
	}
	if _, err := repo.AbortAudioUpload(ctx, first.AssetID); !errors.Is(err, domain.ErrAudioNotUploading) {
		t.Errorf("abort a ready file: %v", err)
	}
	if path, err := repo.AbortAudioUpload(ctx, second.AssetID); err != nil || path != second.FilePath {
		t.Errorf("abort: %q %v", path, err)
	}
	if _, err := repo.MarkAudioStored(ctx, second.AssetID); !errors.Is(err, domain.ErrAudioAssetNotFound) {
		t.Errorf("an aborted row is gone: %v", err)
	}

	edited := domain.AudioLicense{Title: "new", LicenseRef: "L2", LicenseSource: "S"}
	if a, err := repo.UpdateAudioLicense(ctx, first.AssetID, edited, 0); err != nil || a.Revision != 1 || a.ExpiresOn != "" {
		t.Fatalf("update: %+v %v", a, err)
	}
	if _, err := repo.UpdateAudioLicense(ctx, first.AssetID, edited, 0); !errors.Is(err, domain.ErrAudioAssetChanged) {
		t.Errorf("old revision: %v", err)
	}

	doc := `{"approval":{"mix_no":1},"audio_tracks":[{"track_id":"AUD-VO-001","source":{"kind":"edit_manifest"}},
		{"track_id":"AUD-MUS-001","source":{"kind":"audio_library","asset_id":"` + first.AssetID + `"}}]}`
	for _, row := range []struct{ project, status string }{{p1, "locked"}, {p2, "draft"}} {
		if _, err := data.pool.Exec(ctx, `INSERT INTO sound_mix_versions (project_id, version, status, doc, input_refs)
			VALUES ($1, 1, $2, $3, '{}')`, row.project, row.status, doc); err != nil {
			t.Fatal(err)
		}
	}
	uses, err := repo.AudioUses(ctx)
	if err != nil || len(uses[first.AssetID]) != 2 {
		t.Fatalf("uses: %+v %v", uses, err)
	}
	var inUse *domain.AudioInUseError
	if _, _, err := repo.DeleteAudioAsset(ctx, first.AssetID, true); !errors.As(err, &inUse) || !inUse.Locked || inUse.UsedBy[0].ProjectID != p1 {
		t.Fatalf("a locked use blocks even a confirmed delete: %v", err)
	}
	if err := data.DeleteProjectData(ctx, p1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.DeleteAudioAsset(ctx, first.AssetID, false); !errors.As(err, &inUse) || inUse.Locked {
		t.Fatalf("a draft use asks for confirmation: %v", err)
	}
	path, removed, err := repo.DeleteAudioAsset(ctx, first.AssetID, true)
	if err != nil || path != first.FilePath || len(removed) != 1 || len(removed[0].TrackIDs) != 1 || removed[0].TrackIDs[0] != "AUD-MUS-001" {
		t.Fatalf("confirmed delete: %q %+v %v", path, removed, err)
	}
	var tracks, revision int
	var approvalNull bool
	if err := data.pool.QueryRow(ctx, `SELECT jsonb_array_length(doc->'audio_tracks'), revision, doc->'approval' = 'null'::jsonb
		FROM sound_mix_versions WHERE project_id = $1`, p2).Scan(&tracks, &revision, &approvalNull); err != nil {
		t.Fatal(err)
	}
	if tracks != 1 || revision != 1 || !approvalNull {
		t.Errorf("draft after delete: tracks %d revision %d approval null %v", tracks, revision, approvalNull)
	}
	if _, _, err := repo.DeleteAudioAsset(ctx, first.AssetID, true); !errors.Is(err, domain.ErrAudioAssetNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	list, err := repo.ListAudioAssets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a.AssetID == first.AssetID {
			t.Error("a deleted row is listed")
		}
	}
}
