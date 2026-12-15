package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestFinalQCRepositoryDraftMeasuresAndLock(t *testing.T) {
	data := openTestPool(t)
	repo := NewFinalQCRepository(data.pool)
	ctx := context.Background()
	const p = "test-final-qc-repository"
	clean := func() {
		if err := data.DeleteProjectData(ctx, p); err != nil {
			t.Errorf("clean: %v", err)
		}
	}
	clean()
	t.Cleanup(clean)

	if _, err := repo.FinalQCDraft(ctx, p); !errors.Is(err, domain.ErrFinalQCNoDraft) {
		t.Fatalf("no draft yet: %v", err)
	}
	spec := domain.FinalQCPlatformSpec{Platform: domain.FinalQCPlatform, RenderQuality: "1080p60", Width: 1920, Height: 1080, FPS: 60}
	refs := domain.FinalQCSourceVersions{SoundMix: 1, EditManifest: 1, ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4, PlatformSpec: spec.Hash()}
	rec := application.FinalQCRecord{ProjectID: p, Version: 1, InputRefs: refs, Draft: domain.NewFinalQCDraft(spec)}
	if err := repo.InsertFinalQCDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertFinalQCDraft(ctx, application.FinalQCRecord{ProjectID: p, Version: 2, InputRefs: refs}); !errors.Is(err, domain.ErrFinalQCDraftExists) {
		t.Errorf("a second draft: %v", err)
	}

	// Optimistic writes: the revision grows; an old one is refused.
	rec, err := repo.FinalQCDraft(ctx, p)
	if err != nil || rec.Revision != 0 || rec.Draft.Items["P-02"].Result != domain.FQResultPending || rec.Draft.PlatformSpec.Width != 1920 {
		t.Fatalf("draft %+v %v", rec, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := domain.SetFinalQCItem(&rec.Draft, "P-02", domain.FQResultPass, "ok", now); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveFinalQCDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveFinalQCDraft(ctx, rec); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("an old revision: %v", err)
	}
	rec, _ = repo.FinalQCDraft(ctx, p)
	if rec.Revision != 1 || rec.Draft.Items["P-02"].Result != domain.FQResultPass || rec.InputRefs != refs {
		t.Fatalf("saved %+v", rec)
	}

	// Measurements: one at a time, outcomes recorded once, absent fields stay absent.
	plan := domain.BuildFinalQCMeasurePlan(p, "sound/v1/m2/video-with-final-audio.mp4", domain.DefaultFinalQCThresholds())
	m1, err := repo.InsertFinalQCMeasure(ctx, p, 1, time.Now().Add(-time.Hour), "sound/v1/m2/video-with-final-audio.mp4", plan)
	if err != nil || m1.MeasureNo != 1 || m1.Status != domain.BuildPending || m1.Plan != plan {
		t.Fatalf("measurement 1: %+v %v", m1, err)
	}
	if _, err := repo.InsertFinalQCMeasure(ctx, p, 1, time.Now().Add(-time.Hour), "x", plan); !errors.Is(err, domain.ErrFinalQCMeasureRunning) {
		t.Errorf("a second measurement while one runs: %v", err)
	}
	if _, err := repo.InsertFinalQCMeasure(ctx, p, 9, time.Now().Add(-time.Hour), "x", plan); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("a measurement of a version that is not the draft: %v", err)
	}
	if err := repo.CancelFinalQCMeasure(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishFinalQCMeasure(ctx, p, 1, domain.FinalQCMeasureResult{Status: domain.BuildReady}); !errors.Is(err, domain.ErrFinalQCMeasureFinished) {
		t.Errorf("an outcome of a cancelled measurement: %v", err)
	}
	if err := repo.CancelFinalQCMeasure(ctx, p, 9); !errors.Is(err, domain.ErrUnknownFinalQCMeasure) {
		t.Errorf("an unknown measurement: %v", err)
	}
	m2, err := repo.InsertFinalQCMeasure(ctx, p, 1, time.Now().Add(-time.Hour), "sound/v1/m2/video-with-final-audio.mp4", plan)
	if err != nil || m2.MeasureNo != 2 {
		t.Fatalf("measurement 2: %+v %v", m2, err)
	}
	width, peak := 1920, -1.3
	meas := &domain.FinalQCMeasurements{Video: &domain.FQVideoMeasure{Width: &width}, Loudness: &domain.FQLoudnessMeasure{TruePeakDBTP: &peak},
		BlackSegments: &[]domain.FQBlackSegment{}}
	if err := repo.FinishFinalQCMeasure(ctx, p, 2, domain.FinalQCMeasureResult{Status: domain.BuildReady, Measurements: meas}); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishFinalQCMeasure(ctx, p, 2, domain.FinalQCMeasureResult{Status: domain.BuildFailed}); !errors.Is(err, domain.ErrFinalQCMeasureFinished) {
		t.Errorf("a second outcome: %v", err)
	}
	ms, err := repo.FinalQCMeasures(ctx, p)
	if err != nil || len(ms) != 2 || ms[0].MeasureNo != 2 || ms[0].Status != domain.BuildReady || ms[0].FinishedAt == nil ||
		*ms[0].Measurements.Video.Width != 1920 || ms[0].Measurements.Video.Height != nil || ms[0].Measurements.BlackSegments == nil ||
		len(*ms[0].Measurements.BlackSegments) != 0 || ms[0].Measurements.Format != nil || ms[1].Status != domain.BuildCancelled || ms[1].Measurements != nil {
		t.Fatalf("measurements newest first, absent stays absent: %+v %v", ms, err)
	}

	// Lock: a locked row is never written again; the listing carries the
	// Creator's gate and the machine's.
	doc := domain.FinalQC{SchemaVersion: domain.FinalQCSchemaVersion, ProjectID: p, DocumentID: domain.FinalQCDocumentID(1), VideoPath: "sound/v1/m2/video-with-final-audio.mp4",
		Decision: domain.FinalQCDecision{Gate: domain.FQGatePassWithNotes, Text: "PASS WITH NOTES"}, Version: 1, SourceVersions: refs, PlatformSpec: spec}
	at := time.Now().UTC().Truncate(time.Second)
	rec.Note, rec.LockedAt = "chốt", &at
	stale := rec
	stale.Revision = 0
	if err := repo.LockFinalQCDraft(ctx, stale, domain.LockFinalQC(doc, domain.FQGatePass, "chốt", at)); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("lock at an old revision: %v", err)
	}
	if err := repo.LockFinalQCDraft(ctx, rec, domain.LockFinalQC(doc, domain.FQGatePass, "chốt", at)); err != nil {
		t.Fatal(err)
	}
	rec.Revision++
	if err := repo.SaveFinalQCDraft(ctx, rec); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("a write on a locked version: %v", err)
	}
	if err := repo.LockFinalQCDraft(ctx, rec, doc); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("a second lock: %v", err)
	}
	if _, err := repo.InsertFinalQCMeasure(ctx, p, 1, time.Now(), "x", plan); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("a measurement of a locked version: %v", err)
	}
	versions, err := repo.FinalQCVersions(ctx, p)
	if err != nil || len(versions) != 1 || versions[0].Doc.Decision.Gate != domain.FQGatePass ||
		versions[0].Doc.Decision.MachineGate != domain.FQGatePassWithNotes || versions[0].Note != "chốt" {
		t.Fatalf("versions %+v %v", versions, err)
	}
	locked, err := repo.FinalQCVersion(ctx, p, 1)
	if err != nil || locked.Doc.Status != domain.FinalQCLocked || locked.Doc.Decision.DecidedBy == nil || locked.Doc.PlatformSpec.Width != 1920 {
		t.Fatalf("locked %+v %v", locked.Doc, err)
	}
	if _, err := repo.FinalQCVersion(ctx, p, 2); !errors.Is(err, domain.ErrNoVersion) {
		t.Errorf("unknown version: %v", err)
	}
	if _, err := repo.FinalQCDraft(ctx, p); !errors.Is(err, domain.ErrFinalQCNoDraft) {
		t.Errorf("no draft after the lock: %v", err)
	}
	if err := repo.InsertFinalQCDraft(ctx, application.FinalQCRecord{ProjectID: p, Version: 2, InputRefs: refs}); err != nil {
		t.Errorf("a new draft after the lock: %v", err)
	}

	if m, err := repo.FinalQCModel(ctx, p); err != nil || m != "" {
		t.Errorf("no model saved is the step default: %q %v", m, err)
	}
	for _, want := range []string{"deepseek-chat", ""} {
		if err := repo.SetFinalQCModel(ctx, p, want); err != nil {
			t.Fatal(err)
		}
		if m, err := repo.FinalQCModel(ctx, p); err != nil || m != want {
			t.Errorf("saved model %q, read %q %v", want, m, err)
		}
	}
}
