package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func soundTestAudio(t *testing.T, lib *LicensedAudioRepository) domain.AudioAsset {
	t.Helper()
	ctx := context.Background()
	a, err := lib.InsertAudioAsset(ctx, domain.NewAudioAsset{Kind: domain.AudioKindMusic, OriginalName: "theme.wav", Format: "wav", Codec: "pcm_s16le",
		SizeBytes: 10, SHA256: strings.Repeat("b", 64), DurationSeconds: 60, SampleRate: 48000, Channels: 2,
		AudioLicense: domain.AudioLicense{Title: "theme", LicenseRef: "LIC-1", LicenseSource: "Artlist"}})
	if err != nil {
		t.Fatal(err)
	}
	if a, err = lib.MarkAudioStored(ctx, a.AssetID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := lib.pool.Exec(ctx, `DELETE FROM licensed_audio_assets WHERE asset_id = $1`, a.AssetID); err != nil {
			t.Errorf("clean audio asset: %v", err)
		}
	})
	return a
}

func TestSoundMixRepositoryDraftMixesAndLock(t *testing.T) {
	data := openTestPool(t)
	repo := NewSoundMixRepository(data.pool)
	lib := NewLicensedAudioRepository(data.pool)
	ctx := context.Background()
	const p = "test-sound-mix-repository"
	clean := func() {
		if err := data.DeleteProjectData(ctx, p); err != nil {
			t.Errorf("clean: %v", err)
		}
	}
	clean()
	t.Cleanup(clean)
	asset := soundTestAudio(t, lib)

	if _, err := repo.SoundDraft(ctx, p); !errors.Is(err, domain.ErrSoundNoDraft) {
		t.Fatalf("no draft yet: %v", err)
	}
	m := domain.EditManifest{PictureLockPath: "edit/v1/b1/picture-lock-v1.mp4", Timeline: domain.EditTimeline{TotalSeconds: 12},
		Narration: domain.EditNarration{VoiceoverPath: "edit/v1/b1/voiceover-v1.wav"}, RenderSettings: domain.RenderSettings{FPS: 60}}
	refs := domain.SoundRefsOf(1, m)
	rec := application.SoundMixRecord{ProjectID: p, Version: 1, InputRefs: refs, Draft: domain.NewSoundDraft(1, m)}
	if err := repo.InsertSoundDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertSoundDraft(ctx, application.SoundMixRecord{ProjectID: p, Version: 2, InputRefs: refs}); !errors.Is(err, domain.ErrSoundDraftExists) {
		t.Errorf("a second draft: %v", err)
	}

	// A track write holds the library row and sees it; an old revision is refused.
	rec, _ = repo.SoundDraft(ctx, p)
	tr, err := domain.NewLibraryTrack(&rec.Draft, asset, m, domain.SoundTrackPatch{})
	if err != nil {
		t.Fatal(err)
	}
	rec.Draft.AudioTracks = append(rec.Draft.AudioTracks, tr)
	var seen map[string]domain.AudioAsset
	if err := repo.SaveSoundDraft(ctx, rec, func(held map[string]domain.AudioAsset) error { seen = held; return nil }); err != nil {
		t.Fatal(err)
	}
	if seen[asset.AssetID].LicenseRef != "LIC-1" {
		t.Errorf("the write must hold the track's library row, got %+v", seen)
	}
	if err := repo.SaveSoundDraft(ctx, rec, nil); !errors.Is(err, domain.ErrSoundDraftChanged) {
		t.Errorf("an old revision: %v", err)
	}
	rec, _ = repo.SoundDraft(ctx, p)
	if rec.Revision != 1 || len(rec.Draft.AudioTracks) != 2 || rec.Draft.NextTrackSeq[domain.AudioKindMusic] != 1 {
		t.Fatalf("saved draft: %+v", rec)
	}
	refused := errors.New("refused")
	if err := repo.SaveSoundDraft(ctx, rec, func(map[string]domain.AudioAsset) error { return refused }); !errors.Is(err, refused) {
		t.Errorf("a check error stops the write: %v", err)
	}

	// The library sees the draft use, and refuses to delete without confirm.
	uses, err := lib.AudioUses(ctx)
	if err != nil || len(uses[asset.AssetID]) != 1 || uses[asset.AssetID][0].Status != domain.SoundRowDraft {
		t.Fatalf("library use of the draft: %+v %v", uses, err)
	}
	var inUse *domain.AudioInUseError
	if _, _, err := lib.DeleteAudioAsset(ctx, asset.AssetID, false); !errors.As(err, &inUse) || inUse.Locked {
		t.Errorf("delete of a file a draft uses needs confirm: %v", err)
	}

	// Mixes: one at a time, a stale draft revision refused, outcomes recorded once.
	plan := func(n int) domain.SoundMixPlan {
		return domain.BuildSoundMixPlan(p, 1, n, m, rec.Draft.AudioTracks, rec.Draft.MixSettings)
	}
	if _, err := repo.InsertSoundMix(ctx, p, 1, 0, time.Now().Add(-time.Hour), domain.SoundMixRun{MixHash: "h"}, plan); !errors.Is(err, domain.ErrSoundDraftChanged) {
		t.Errorf("a mix of an old draft revision: %v", err)
	}
	m1, err := repo.InsertSoundMix(ctx, p, 1, rec.Revision, time.Now().Add(-time.Hour), domain.SoundMixRun{MixHash: "h", Note: "đầu"}, plan)
	if err != nil || m1.MixNo != 1 || m1.Status != domain.BuildPending || m1.Plan.Output.Dir != "/shared/"+p+"/sound/v1/m1" {
		t.Fatalf("mix 1: %+v %v", m1, err)
	}
	if _, err := repo.InsertSoundMix(ctx, p, 1, rec.Revision, time.Now().Add(-time.Hour), domain.SoundMixRun{}, plan); !errors.Is(err, domain.ErrSoundMixRunning) {
		t.Errorf("a second mix while one runs: %v", err)
	}
	if err := repo.CancelSoundMix(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishSoundMix(ctx, p, 1, domain.SoundMixResult{Status: domain.BuildReady}); !errors.Is(err, domain.ErrSoundMixFinished) {
		t.Errorf("a result of a cancelled mix: %v", err)
	}
	if err := repo.FinishSoundMix(ctx, p, 9, domain.SoundMixResult{Status: domain.BuildFailed}); !errors.Is(err, domain.ErrUnknownSoundMix) {
		t.Errorf("an unknown mix: %v", err)
	}
	m2, err := repo.InsertSoundMix(ctx, p, 1, rec.Revision, time.Now().Add(-time.Hour), domain.SoundMixRun{MixHash: "h"}, plan)
	if err != nil || m2.MixNo != 2 {
		t.Fatalf("mix 2: %+v %v", m2, err)
	}
	meas := &domain.SoundMeasurements{IntegratedLUFS: soundFloat(-14.1), Clarity: &[]domain.SoundClarity{}}
	if err := repo.FinishSoundMix(ctx, p, 2, domain.SoundMixResult{Status: domain.BuildReady, FinalMixPath: "sound/v1/m2/final-mix.wav",
		VideoPath: "sound/v1/m2/video-with-final-audio.mp4", ProjectPath: "sound/v1/m2/mix-project/", Measurements: meas}); err != nil {
		t.Fatal(err)
	}
	mixes, err := repo.SoundMixes(ctx, p, 1)
	if err != nil || len(mixes) != 2 || mixes[0].MixNo != 2 || mixes[0].Status != domain.BuildReady || mixes[0].FinishedAt == nil ||
		mixes[0].Measurements == nil || *mixes[0].Measurements.IntegratedLUFS != -14.1 || mixes[0].Measurements.Clarity == nil ||
		mixes[0].Measurements.TruePeakDBTP != nil || mixes[1].Status != domain.BuildCancelled {
		t.Fatalf("mixes newest first, absent measurements stay absent: %+v %v", mixes, err)
	}

	// Lock: build sees the held rows; a refusal keeps the draft; a locked row is never written again.
	lockErr := &domain.SoundLockError{Blockers: []string{"x"}}
	if err := repo.LockSoundDraft(ctx, rec, func(map[string]domain.AudioAsset) (domain.SoundMix, error) { return domain.SoundMix{}, lockErr }); !errors.Is(err, domain.ErrSoundChecksFailed) {
		t.Errorf("a refused lock: %v", err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	rec.Note, rec.LockedAt = "chốt", &at
	if err := repo.LockSoundDraft(ctx, rec, func(held map[string]domain.AudioAsset) (domain.SoundMix, error) {
		doc := domain.BuildSoundMix(domain.SoundDocInput{ProjectID: p, Version: 1, Refs: refs, Manifest: m, Draft: rec.Draft, Assets: held, Mix: &mixes[0]})
		return domain.LockSoundMix(doc, at, held)
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveSoundDraft(ctx, rec, nil); !errors.Is(err, domain.ErrSoundDraftChanged) {
		t.Errorf("a write on a locked version: %v", err)
	}
	rec.Revision++
	if err := repo.SaveSoundDraft(ctx, rec, nil); !errors.Is(err, domain.ErrSoundDraftChanged) {
		t.Errorf("a write on a locked version at its new revision: %v", err)
	}
	if _, err := repo.InsertSoundMix(ctx, p, 1, rec.Revision, time.Now(), domain.SoundMixRun{}, plan); !errors.Is(err, domain.ErrSoundDraftChanged) {
		t.Errorf("a mix of a locked version: %v", err)
	}
	versions, err := repo.SoundVersions(ctx, p)
	if err != nil || len(versions) != 1 || versions[0].Doc.VideoWithFinalAudioPath != "sound/v1/m2/video-with-final-audio.mp4" || versions[0].Note != "chốt" {
		t.Fatalf("versions: %+v %v", versions, err)
	}
	locked, err := repo.SoundVersion(ctx, p, 1)
	if err != nil || locked.Doc.Status != domain.SoundLocked || locked.Doc.AudioTracks[1].License == nil || locked.Doc.AudioTracks[1].License.Title != "theme" {
		t.Fatalf("locked document with licence snapshot: %+v %v", locked.Doc, err)
	}
	if _, err := repo.SoundVersion(ctx, p, 2); !errors.Is(err, domain.ErrNoVersion) {
		t.Errorf("unknown version: %v", err)
	}
	if _, _, err := lib.DeleteAudioAsset(ctx, asset.AssetID, true); !errors.As(err, &inUse) || !inUse.Locked {
		t.Errorf("a file of a locked version is never deleted: %v", err)
	}
}

func soundFloat(v float64) *float64 { return &v }
