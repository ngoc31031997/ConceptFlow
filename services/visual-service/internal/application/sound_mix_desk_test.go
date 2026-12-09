package application

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// soundFakeStore keeps step 19 in memory; locked edit-manifests and the
// library are set by the test.
type soundFakeStore struct {
	edits    map[int]domain.EditManifest
	assets   map[string]domain.AudioAsset
	rows     map[int]*SoundMixRecord
	mixes    []domain.SoundMixRun
	heldSeen []string
}

func newSoundFakeStore() *soundFakeStore {
	return &soundFakeStore{edits: map[int]domain.EditManifest{}, assets: map[string]domain.AudioAsset{}, rows: map[int]*SoundMixRecord{}}
}

func (s *soundFakeStore) MotionVersions(context.Context, string) ([]MotionRecord, error) {
	return []MotionRecord{{Version: 2}}, nil
}
func (s *soundFakeStore) AnimationVersions(context.Context, string) ([]AnimationProductionRecord, error) {
	return []AnimationProductionRecord{{Version: 1}}, nil
}
func (s *soundFakeStore) ShotReviewVersions(context.Context, string) ([]ShotReviewRecord, error) {
	return []ShotReviewRecord{{Version: 1}}, nil
}
func (s *soundFakeStore) EditVersions(context.Context, string) ([]EditManifestRecord, error) {
	out := []EditManifestRecord{}
	for v := 1; v <= len(s.edits); v++ {
		out = append(out, EditManifestRecord{Version: v})
	}
	return out, nil
}
func (s *soundFakeStore) EditVersion(_ context.Context, _ string, v int) (EditManifestRecord, error) {
	m, ok := s.edits[v]
	if !ok {
		return EditManifestRecord{}, domain.ErrNoVersion
	}
	return EditManifestRecord{Version: v, Doc: m}, nil
}
func (s *soundFakeStore) AudioAssets(_ context.Context, ids []string) (map[string]domain.AudioAsset, error) {
	out := map[string]domain.AudioAsset{}
	for _, id := range ids {
		if a, ok := s.assets[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}
func (s *soundFakeStore) draftRow() *SoundMixRecord {
	for _, r := range s.rows {
		if r.Status == domain.SoundRowDraft {
			return r
		}
	}
	return nil
}
func (s *soundFakeStore) SoundDraft(context.Context, string) (SoundMixRecord, error) {
	r := s.draftRow()
	if r == nil {
		return SoundMixRecord{}, domain.ErrSoundNoDraft
	}
	out := *r
	out.Draft = copySoundDraft(r.Draft)
	return out, nil
}
func (s *soundFakeStore) SoundVersions(context.Context, string) ([]SoundMixRecord, error) {
	out := []SoundMixRecord{}
	for _, r := range s.rows {
		if r.Status == domain.SoundRowLocked {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}
func (s *soundFakeStore) SoundVersion(_ context.Context, _ string, v int) (SoundMixRecord, error) {
	r, ok := s.rows[v]
	if !ok || r.Status != domain.SoundRowLocked {
		return SoundMixRecord{}, domain.ErrNoVersion
	}
	return *r, nil
}
func (s *soundFakeStore) InsertSoundDraft(_ context.Context, rec SoundMixRecord) error {
	if s.draftRow() != nil || s.rows[rec.Version] != nil {
		return domain.ErrSoundDraftExists
	}
	rec.Status = domain.SoundRowDraft
	s.rows[rec.Version] = &rec
	return nil
}
func (s *soundFakeStore) hold(tracks []domain.SoundTrack) map[string]domain.AudioAsset {
	ids := domain.LibraryAssetIDs(tracks)
	s.heldSeen = append(s.heldSeen, ids...)
	held, _ := s.AudioAssets(context.Background(), ids)
	return held
}
func (s *soundFakeStore) SaveSoundDraft(_ context.Context, rec SoundMixRecord, check SoundAssetCheck) error {
	r, ok := s.rows[rec.Version]
	if !ok || r.Status != domain.SoundRowDraft || r.Revision != rec.Revision {
		return domain.ErrSoundDraftChanged
	}
	held := s.hold(rec.Draft.AudioTracks)
	if check != nil {
		if err := check(held); err != nil {
			return err
		}
	}
	rec.Revision++
	rec.Status = domain.SoundRowDraft
	s.rows[rec.Version] = &rec
	return nil
}
func (s *soundFakeStore) LockSoundDraft(_ context.Context, rec SoundMixRecord, build func(map[string]domain.AudioAsset) (domain.SoundMix, error)) error {
	r, ok := s.rows[rec.Version]
	if !ok || r.Status != domain.SoundRowDraft || r.Revision != rec.Revision {
		return domain.ErrSoundDraftChanged
	}
	doc, err := build(s.hold(rec.Draft.AudioTracks))
	if err != nil {
		return err
	}
	rec.Doc, rec.Status, rec.Revision = doc, domain.SoundRowLocked, rec.Revision+1
	s.rows[rec.Version] = &rec
	return nil
}
func (s *soundFakeStore) SoundMixes(_ context.Context, _ string, v int) ([]domain.SoundMixRun, error) {
	out := []domain.SoundMixRun{}
	for i := len(s.mixes) - 1; i >= 0; i-- {
		if s.mixes[i].Version == v {
			out = append(out, s.mixes[i])
		}
	}
	return out, nil
}
func (s *soundFakeStore) InsertSoundMix(_ context.Context, _ string, v, rev int, since time.Time, mix domain.SoundMixRun,
	plan func(int) domain.SoundMixPlan) (domain.SoundMixRun, error) {
	if r := s.rows[v]; r == nil || r.Status != domain.SoundRowDraft || r.Revision != rev {
		return domain.SoundMixRun{}, domain.ErrSoundDraftChanged
	}
	for _, m := range s.mixes {
		if m.Version == v && m.Unfinished() && m.RequestedAt.After(since) {
			return domain.SoundMixRun{}, domain.ErrSoundMixRunning
		}
	}
	n := len(s.mixes) + 1
	mix.MixNo, mix.Version, mix.Status, mix.Plan, mix.RequestedAt = n, v, domain.BuildPending, plan(n), soundDeskNow
	s.mixes = append(s.mixes, mix)
	return mix, nil
}
func (s *soundFakeStore) FinishSoundMix(_ context.Context, _ string, n int, r domain.SoundMixResult) error {
	if n < 1 || n > len(s.mixes) {
		return domain.ErrUnknownSoundMix
	}
	m := &s.mixes[n-1]
	if !m.Unfinished() {
		return domain.ErrSoundMixFinished
	}
	at := soundDeskNow
	m.Status, m.FinalMixPath, m.VideoPath, m.MixProjectPath, m.VoiceStemPath, m.BedStemPath, m.Measurements, m.Error, m.FinishedAt =
		r.Status, r.FinalMixPath, r.VideoPath, r.ProjectPath, r.VoiceStemPath, r.BedStemPath, r.Measurements, r.Error, &at
	return nil
}
func (s *soundFakeStore) CancelSoundMix(_ context.Context, _ string, n int) error {
	if n < 1 || n > len(s.mixes) {
		return domain.ErrUnknownSoundMix
	}
	if !s.mixes[n-1].Unfinished() {
		return domain.ErrSoundMixFinished
	}
	s.mixes[n-1].Status = domain.BuildCancelled
	return nil
}

type soundFakeScript struct{}

func (soundFakeScript) LatestScriptVersion(context.Context, string) (domain.ScriptVersion, error) {
	return domain.ScriptVersion{Version: 4}, nil
}

type soundFakeOrchestrator struct {
	err   error
	plans map[int]domain.SoundMixPlan
}

func (o *soundFakeOrchestrator) RequestSoundMix(_ context.Context, _ string, n int, p domain.SoundMixPlan) error {
	if o.err != nil {
		return o.err
	}
	o.plans[n] = p
	return nil
}

var soundDeskNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

const soundDeskProject = "p1"

func soundDeskManifest() domain.EditManifest {
	return domain.EditManifest{PictureLockPath: "edit/v1/b1/picture-lock-v1.mp4",
		Timeline:       domain.EditTimeline{TotalSeconds: 12, Clips: []domain.EditClip{{ShotID: "SH-001", RecordOutSeconds: 12}}},
		Narration:      domain.EditNarration{VoiceoverPath: "edit/v1/b1/voiceover-v1.wav", Lines: []domain.EditNarrationLine{{LineID: "b1.1", StartSeconds: 1, DurationSeconds: 2}}},
		Build:          &domain.EditBuildInfo{TimelineHash: "t", NarrationHash: "n"},
		RenderSettings: domain.RenderSettings{FPS: 60},
		SourceVersions: domain.EditSourceVersions{ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4}}
}

func soundDeskAsset() domain.AudioAsset {
	return domain.AudioAsset{AssetID: "AUDLIB-0001", FilePath: "audio-library/AUDLIB-0001/source.wav", State: domain.AudioReady,
		NewAudioAsset: domain.NewAudioAsset{Kind: domain.AudioKindMusic, DurationSeconds: 30, SHA256: strings.Repeat("c", 64),
			AudioLicense: domain.AudioLicense{Title: "theme", LicenseRef: "LIC-1", LicenseSource: "Artlist"}}}
}

func newSoundDesk() (*SoundMixDesk, *soundFakeStore, *soundFakeOrchestrator) {
	store := newSoundFakeStore()
	orch := &soundFakeOrchestrator{plans: map[int]domain.SoundMixPlan{}}
	d := NewSoundMixDesk(store, soundFakeScript{}, orch)
	d.now = func() time.Time { return soundDeskNow }
	return d, store, orch
}

func soundGoodMeasurements() *domain.SoundMeasurements {
	f := func(v float64) *float64 { return &v }
	return &domain.SoundMeasurements{FinalMixDurationSeconds: f(12), VideoDurationSeconds: f(12), VideoAudioDurationSeconds: f(12),
		PictureLockDurationSeconds: f(12), IntegratedLUFS: f(-14), TruePeakDBTP: f(-1.5), AVOffsetSeconds: f(0),
		Clarity: &[]domain.SoundClarity{{LineID: "b1.1", StartSeconds: 1, EndSeconds: 3, VoiceLUFS: f(-16), DiffLU: f(14)}}}
}

func soundReadyResult(n int) domain.SoundMixResult {
	dir := "/shared/p1/sound/v1/m" + string(rune('0'+n))
	return domain.SoundMixResult{Status: domain.BuildReady, FinalMixPath: dir + "/final-mix.wav", VideoPath: dir + "/video-with-final-audio.mp4",
		ProjectPath: dir + "/mix-project/", VoiceStemPath: dir + "/stems/voiceover.wav", BedStemPath: dir + "/stems/bed.wav",
		Measurements: soundGoodMeasurements()}
}

func TestSoundMixDesk_InputsMissingRefusesToRun(t *testing.T) {
	d, _, _ := newSoundDesk()
	ctx := context.Background()
	st, err := d.State(ctx, soundDeskProject)
	if err != nil || st.CanRun || st.RunBlocker != domain.ErrSoundInputsMissing.Error() || st.Status != SoundStatusEmpty || st.Inputs[0].State != SoundInputMissing {
		t.Fatalf("no locked edit-manifest: %+v %v", st, err)
	}
	if _, err := d.Refresh(ctx, soundDeskProject); !errors.Is(err, domain.ErrSoundInputsMissing) {
		t.Errorf("refresh without input: %v", err)
	}
	if _, err := d.Mix(ctx, soundDeskProject, ""); !errors.Is(err, domain.ErrSoundNoDraft) {
		t.Errorf("mix without a draft: %v", err)
	}
}

func TestSoundMixDesk_FullFlowLockAndUnlock(t *testing.T) {
	d, store, orch := newSoundDesk()
	ctx := context.Background()
	store.edits[1] = soundDeskManifest()
	store.assets["AUDLIB-0001"] = soundDeskAsset()

	st, err := d.Refresh(ctx, soundDeskProject)
	if err != nil || st.Status != SoundStatusDraft || st.Version != 1 || len(st.Tracks) != 1 || st.Tracks[0].TrackID != domain.SoundVoiceTrackID {
		t.Fatalf("refresh creates draft v1 with the narration track: %+v %v", st, err)
	}
	if _, err := d.AddTrack(ctx, soundDeskProject, "AUDLIB-0001", domain.SoundTrackPatch{}, st.Revision+1); !errors.Is(err, domain.ErrSoundDraftChanged) {
		t.Errorf("an old revision: %v", err)
	}
	if _, err := d.AddTrack(ctx, soundDeskProject, "AUDLIB-0404", domain.SoundTrackPatch{}, st.Revision); !errors.Is(err, domain.ErrAudioAssetNotFound) {
		t.Errorf("an unknown file: %v", err)
	}
	st, err = d.AddTrack(ctx, soundDeskProject, "AUDLIB-0001", domain.SoundTrackPatch{}, st.Revision)
	if err != nil || len(st.Tracks) != 2 || st.Tracks[1].TrackID != "AUD-MUS-001" || st.Tracks[1].FileURL != "/v1/audio-library/AUDLIB-0001/file" ||
		st.Tracks[1].AssetStatus != domain.AudioStatusUsable || st.Tracks[1].DurationSeconds != 12 {
		t.Fatalf("add a music track: %+v %v", st.Tracks, err)
	}
	if len(store.heldSeen) == 0 || store.heldSeen[len(store.heldSeen)-1] != "AUDLIB-0001" {
		t.Errorf("the write must hold the track's library row: %v", store.heldSeen)
	}
	if findSoundCheck(st.Checks, domain.SMNoMix) == nil || !st.CanMix || st.CanLock {
		t.Fatalf("before any mix: pending, may mix, may not lock: %+v", st)
	}

	// The orchestrator refuses: the mix is recorded failed and the call is 502.
	orch.err = errors.New("down")
	if _, err := d.Mix(ctx, soundDeskProject, "đầu"); !errors.Is(err, domain.ErrSoundMixRequestFailed) {
		t.Fatalf("orchestrator down: %v", err)
	}
	st, _ = d.State(ctx, soundDeskProject)
	if st.Mix == nil || st.Mix.Status != domain.BuildFailed || findSoundCheck(st.Checks, domain.SMMixFailed) == nil {
		t.Fatalf("a refused mix shows failed: %+v", st.Mix)
	}
	orch.err = nil
	st, err = d.Mix(ctx, soundDeskProject, "")
	if err != nil || st.Mix.MixNo != 2 || st.Mix.Status != domain.BuildPending || orch.plans[2].Output.Dir != "/shared/p1/sound/v1/m2" {
		t.Fatalf("mix 2 sent: %+v %v", st.Mix, err)
	}
	if _, err := d.UpdateTrack(ctx, soundDeskProject, "AUD-MUS-001", domain.SoundTrackPatch{GainDB: soundDeskFloat(-20)}, st.Revision); !errors.Is(err, domain.ErrSoundMixRunning) {
		t.Errorf("tracks are frozen while mixing: %v", err)
	}
	if _, err := d.Mix(ctx, soundDeskProject, ""); !errors.Is(err, domain.ErrSoundMixRunning) {
		t.Errorf("a second mix: %v", err)
	}
	if err := d.MixResult(ctx, soundDeskProject, 2, soundReadyResult(2)); err != nil {
		t.Fatal(err)
	}
	if err := d.MixResult(ctx, soundDeskProject, 2, soundReadyResult(2)); !errors.Is(err, domain.ErrSoundMixFinished) {
		t.Errorf("a second result: %v", err)
	}
	st, _ = d.State(ctx, soundDeskProject)
	if st.Mix.FinalMixURL != "/v1/projects/p1/sound/v1/m2/final-mix.wav" || findSoundCheck(st.Checks, domain.SMNotReviewed) == nil || st.CanLock {
		t.Fatalf("a ready mix waits for the approval: %+v %+v", st.Mix, st.Checks)
	}
	if _, err := d.SetApproval(ctx, soundDeskProject, soundDeskInt(1), ""); !errors.Is(err, domain.ErrSoundMixNotCurrent) {
		t.Errorf("approving a failed mix: %v", err)
	}
	if _, err := d.SetApproval(ctx, soundDeskProject, soundDeskInt(7), ""); !errors.Is(err, domain.ErrUnknownSoundMix) {
		t.Errorf("approving an unknown mix: %v", err)
	}
	st, err = d.SetApproval(ctx, soundDeskProject, soundDeskInt(2), "nghe ổn")
	if err != nil || !st.CanLock {
		t.Fatalf("approved mix locks: %+v %v", st, err)
	}

	// The licence expires before the lock: the lock re-reads it and refuses.
	a := store.assets["AUDLIB-0001"]
	a.ExpiresOn = "2026-12-05"
	store.assets["AUDLIB-0001"] = a
	if _, err := d.Lock(ctx, soundDeskProject, ""); !errors.Is(err, domain.ErrSoundChecksFailed) {
		t.Errorf("an expired licence blocks the lock: %v", err)
	}
	a.ExpiresOn = ""
	store.assets["AUDLIB-0001"] = a
	st, err = d.Lock(ctx, soundDeskProject, "bản 1")
	if err != nil || st.Status != SoundStatusLocked || !st.CanContinue || st.Document.Status != domain.SoundLocked ||
		st.Document.AudioTracks[1].License == nil || st.Document.FinalMixPath != "sound/v1/m2/final-mix.wav" {
		t.Fatalf("locked: %+v %v", st, err)
	}
	if _, err := d.AddTrack(ctx, soundDeskProject, "AUDLIB-0001", domain.SoundTrackPatch{}, st.Revision); !errors.Is(err, domain.ErrSoundLocked) {
		t.Errorf("a write on a locked step: %v", err)
	}
	doc, err := d.Document(ctx, soundDeskProject, 0, false)
	if err != nil || doc.Version != 1 || doc.Approval == nil || doc.Approval.MixNo != 2 {
		t.Fatalf("latest locked document: %+v %v", doc, err)
	}

	st, err = d.Unlock(ctx, soundDeskProject)
	if err != nil || st.Status != SoundStatusDraft || st.Version != 2 || len(st.Tracks) != 2 || st.Tracks[1].License != nil ||
		st.Document.Approval != nil || findSoundCheck(st.Checks, domain.SMNoMix) == nil {
		t.Fatalf("unlock opens v2 to mix again: %+v %v", st, err)
	}
	if _, err := d.Unlock(ctx, soundDeskProject); !errors.Is(err, domain.ErrSoundDraftExists) {
		t.Errorf("a second unlock: %v", err)
	}
	st, err = d.AddTrack(ctx, soundDeskProject, "AUDLIB-0001", domain.SoundTrackPatch{}, st.Revision)
	if err != nil || st.Tracks[2].TrackID != "AUD-MUS-002" {
		t.Fatalf("a new version never gives an id twice: %+v %v", st.Tracks, err)
	}
	if _, err := d.DeleteTrack(ctx, soundDeskProject, domain.SoundVoiceTrackID, st.Revision); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("deleting the narration track: %v", err)
	}
}

func TestSoundMixDesk_AssetNotUsableAndRefresh(t *testing.T) {
	d, store, _ := newSoundDesk()
	ctx := context.Background()
	store.edits[1] = soundDeskManifest()
	a := soundDeskAsset()
	a.LicenseRef = ""
	store.assets["AUDLIB-0001"] = a
	st, _ := d.Refresh(ctx, soundDeskProject)
	if _, err := d.AddTrack(ctx, soundDeskProject, "AUDLIB-0001", domain.SoundTrackPatch{}, st.Revision); !errors.Is(err, domain.ErrSoundAssetNotUsable) {
		t.Errorf("a file without licence: %v", err)
	}
	a.LicenseRef = "LIC-1"
	store.assets["AUDLIB-0001"] = a
	st, _ = d.AddTrack(ctx, soundDeskProject, "AUDLIB-0001", domain.SoundTrackPatch{}, st.Revision)

	m2 := soundDeskManifest()
	m2.PictureLockPath, m2.Build = "edit/v2/b1/picture-lock-v2.mp4", &domain.EditBuildInfo{TimelineHash: "t2", NarrationHash: "n"}
	store.edits[2] = m2
	st, _ = d.State(ctx, soundDeskProject)
	if c := findSoundCheck(st.Checks, domain.SMInputStale); c == nil || !strings.Contains(c.Text, "Dùng v2") || st.CanMix {
		t.Fatalf("a newer edit-manifest blocks the mix: %+v", st.Checks)
	}
	st, err := d.Refresh(ctx, soundDeskProject)
	if err != nil || st.Inputs[0].Version != 2 || findSoundCheck(st.Checks, domain.SMTimingReview) == nil {
		t.Fatalf("refresh pins v2 and marks the unanchored track: %+v %v", st, err)
	}
	st, err = d.UpdateTrack(ctx, soundDeskProject, "AUD-MUS-001", domain.SoundTrackPatch{StartSeconds: soundDeskFloat(1)}, st.Revision)
	if err != nil || findSoundCheck(st.Checks, domain.SMTimingReview) != nil {
		t.Fatalf("saving the track ends its timing review: %+v %v", st, err)
	}
}

func findSoundCheck(checks []domain.SoundCheck, code string) *domain.SoundCheck {
	for i := range checks {
		if checks[i].Code == code {
			return &checks[i]
		}
	}
	return nil
}

func soundDeskFloat(v float64) *float64 { return &v }
func soundDeskInt(v int) *int           { return &v }
