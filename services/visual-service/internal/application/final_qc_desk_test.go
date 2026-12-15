package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// fqStore keeps step 20 in memory over locked sound-mixes and edit-manifests the test sets.
type fqStore struct {
	sounds   map[int]domain.SoundMix
	edits    map[int]domain.EditManifest
	rows     map[int]*FinalQCRecord
	measures []domain.FinalQCMeasureRun
	saves    int
	model    string
}

func (s *fqStore) FinalQCModel(context.Context, string) (string, error) { return s.model, nil }
func (s *fqStore) SetFinalQCModel(_ context.Context, _ string, model string) error {
	s.model = model
	return nil
}

func newFQStore() *fqStore {
	return &fqStore{sounds: map[int]domain.SoundMix{}, edits: map[int]domain.EditManifest{}, rows: map[int]*FinalQCRecord{}}
}

func (s *fqStore) MotionVersions(context.Context, string) ([]MotionRecord, error) {
	return []MotionRecord{{Version: 2}}, nil
}
func (s *fqStore) AnimationVersions(context.Context, string) ([]AnimationProductionRecord, error) {
	return []AnimationProductionRecord{{Version: 1}}, nil
}
func (s *fqStore) ShotReviewVersions(context.Context, string) ([]ShotReviewRecord, error) {
	return []ShotReviewRecord{{Version: 1}}, nil
}
func (s *fqStore) EditVersions(context.Context, string) ([]EditManifestRecord, error) {
	out := []EditManifestRecord{}
	for v := 1; v <= len(s.edits); v++ {
		out = append(out, EditManifestRecord{Version: v})
	}
	return out, nil
}
func (s *fqStore) EditVersion(_ context.Context, _ string, v int) (EditManifestRecord, error) {
	m, ok := s.edits[v]
	if !ok {
		return EditManifestRecord{}, domain.ErrNoVersion
	}
	return EditManifestRecord{Version: v, Doc: m}, nil
}
func (s *fqStore) SoundVersions(context.Context, string) ([]SoundMixRecord, error) {
	out := []SoundMixRecord{}
	for v := 1; v <= len(s.sounds); v++ {
		out = append(out, SoundMixRecord{Version: v})
	}
	return out, nil
}
func (s *fqStore) SoundVersion(_ context.Context, _ string, v int) (SoundMixRecord, error) {
	m, ok := s.sounds[v]
	if !ok {
		return SoundMixRecord{}, domain.ErrNoVersion
	}
	return SoundMixRecord{Version: v, Doc: m}, nil
}
func (s *fqStore) draftRow() *FinalQCRecord {
	for _, r := range s.rows {
		if r.Status == domain.FinalQCRowDraft {
			return r
		}
	}
	return nil
}
func (s *fqStore) FinalQCDraft(context.Context, string) (FinalQCRecord, error) {
	r := s.draftRow()
	if r == nil {
		return FinalQCRecord{}, domain.ErrFinalQCNoDraft
	}
	out := *r
	out.Draft = r.Draft.Copy()
	return out, nil
}
func (s *fqStore) FinalQCVersions(context.Context, string) ([]FinalQCRecord, error) {
	out := []FinalQCRecord{}
	for _, r := range s.rows {
		if r.Status == domain.FinalQCRowLocked {
			rec := FinalQCRecord{Version: r.Version, Note: r.Note, LockedAt: r.LockedAt, Status: r.Status}
			rec.Doc.Decision.Gate, rec.Doc.Decision.MachineGate = r.Doc.Decision.Gate, r.Doc.Decision.MachineGate
			out = append(out, rec)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}
func (s *fqStore) FinalQCVersion(_ context.Context, _ string, v int) (FinalQCRecord, error) {
	r, ok := s.rows[v]
	if !ok || r.Status != domain.FinalQCRowLocked {
		return FinalQCRecord{}, domain.ErrNoVersion
	}
	return *r, nil
}
func (s *fqStore) InsertFinalQCDraft(_ context.Context, rec FinalQCRecord) error {
	if s.draftRow() != nil || s.rows[rec.Version] != nil {
		return domain.ErrFinalQCDraftExists
	}
	rec.Draft.Normalize()
	rec.Revision = 0
	s.rows[rec.Version] = &rec
	return nil
}
func (s *fqStore) SaveFinalQCDraft(_ context.Context, rec FinalQCRecord) error {
	r := s.rows[rec.Version]
	if r == nil || r.Status != domain.FinalQCRowDraft || r.Revision != rec.Revision {
		return domain.ErrFinalQCDraftChanged
	}
	r.Draft, r.InputRefs, r.Revision = rec.Draft.Copy(), rec.InputRefs, r.Revision+1
	s.saves++
	return nil
}
func (s *fqStore) LockFinalQCDraft(_ context.Context, rec FinalQCRecord, doc domain.FinalQC) error {
	r := s.rows[rec.Version]
	if r == nil || r.Status != domain.FinalQCRowDraft || r.Revision != rec.Revision {
		return domain.ErrFinalQCDraftChanged
	}
	r.Status, r.Doc, r.Note, r.LockedAt, r.Revision = domain.FinalQCRowLocked, doc, rec.Note, rec.LockedAt, r.Revision+1
	return nil
}
func (s *fqStore) FinalQCMeasures(context.Context, string) ([]domain.FinalQCMeasureRun, error) {
	out := append([]domain.FinalQCMeasureRun{}, s.measures...)
	sort.Slice(out, func(i, j int) bool { return out[i].MeasureNo > out[j].MeasureNo })
	return out, nil
}
func (s *fqStore) InsertFinalQCMeasure(_ context.Context, _ string, version int, since time.Time, videoPath string, plan domain.FinalQCMeasurePlan) (domain.FinalQCMeasureRun, error) {
	if r := s.rows[version]; r == nil || r.Status != domain.FinalQCRowDraft {
		return domain.FinalQCMeasureRun{}, domain.ErrFinalQCDraftChanged
	}
	for _, m := range s.measures {
		if m.Unfinished() && m.RequestedAt.After(since) {
			return domain.FinalQCMeasureRun{}, domain.ErrFinalQCMeasureRunning
		}
	}
	m := domain.FinalQCMeasureRun{MeasureNo: len(s.measures) + 1, Version: version, Status: domain.BuildPending, VideoPath: videoPath, Plan: plan,
		RequestedAt: fqTestNow}
	s.measures = append(s.measures, m)
	return m, nil
}
func (s *fqStore) FinishFinalQCMeasure(_ context.Context, _ string, n int, result domain.FinalQCMeasureResult) error {
	for i := range s.measures {
		if s.measures[i].MeasureNo == n {
			if !s.measures[i].Unfinished() {
				return domain.ErrFinalQCMeasureFinished
			}
			at := fqTestNow
			s.measures[i].Status, s.measures[i].Measurements, s.measures[i].Error, s.measures[i].FinishedAt = result.Status, result.Measurements, result.Error, &at
			return nil
		}
	}
	return domain.ErrUnknownFinalQCMeasure
}
func (s *fqStore) CancelFinalQCMeasure(_ context.Context, _ string, n int) error {
	for i := range s.measures {
		if s.measures[i].MeasureNo == n {
			if !s.measures[i].Unfinished() {
				return domain.ErrFinalQCMeasureFinished
			}
			s.measures[i].Status = domain.BuildCancelled
			return nil
		}
	}
	return domain.ErrUnknownFinalQCMeasure
}

// fqMeasurer records the measurements handed to the orchestrator.
type fqMeasurer struct {
	sent []domain.FinalQCMeasurePlan
	nos  []int
	err  error
}

func (m *fqMeasurer) RequestFinalQCMeasure(_ context.Context, _ string, n int, plan domain.FinalQCMeasurePlan) error {
	if m.err != nil {
		return m.err
	}
	m.sent, m.nos = append(m.sent, plan), append(m.nos, n)
	return nil
}

// fqSettings answers the project settings and the video format.
type fqSettings struct {
	settings domain.PlatformSettings
	err      error
}

func (s *fqSettings) PlatformSettings(context.Context, string) (domain.PlatformSettings, error) {
	return s.settings, s.err
}
func (s *fqSettings) VideoFormat(_ context.Context, id string, _ int) (domain.VideoFormat, error) {
	return domain.VideoFormat{ID: id, Name: "Giải thích nhanh", Version: 1, MinSeconds: 180, MaxSeconds: 300}, nil
}

// fqScript is the latest locked script: one beat, two lines.
type fqScript struct{ v domain.ScriptVersion }

func (s fqScript) LatestScriptVersion(context.Context, string) (domain.ScriptVersion, error) {
	return s.v, nil
}

var fqTestNow = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

func fqTestScript(t *testing.T, version int) domain.ScriptVersion {
	t.Helper()
	parts := []domain.ScriptVersionPart{}
	for _, p := range []struct {
		key string
		v   any
	}{
		{"brief", domain.Brief{LearningObjectives: []string{"hiểu A"}}},
		{"facts", []domain.Fact{{ID: "F01", Claim: "A là thật"}}},
		{"story", map[string]domain.StoryField{"question": {Text: "vì sao?"}, "payoff": {Text: "vì A"}}},
		{"order", []string{"b1"}},
		{"beat:b1", map[string]any{"title": "Mở"}},
		{"script:b1", map[string]any{"lines": []domain.Line{{ID: "b1.1", Text: "A là thật", Facts: []string{"F01"}}, {ID: "b1.2", Text: "Vậy đó"}}}},
		{"handoff:b1", domain.Handoff{}},
		{"glossary", map[string]any{"terms": []domain.GlossaryTerm{}}},
	} {
		raw, err := json.Marshal(p.v)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		parts = append(parts, domain.ScriptVersionPart{Key: p.key, SHA: hex.EncodeToString(sum[:]), Content: raw})
	}
	return domain.ScriptVersion{ProjectID: "p1", Version: version, Parts: parts}
}

func fqTestSound(mixNo int) domain.SoundMix {
	return domain.SoundMix{VideoWithFinalAudioPath: domain.SoundMixDir(1, mixNo) + "/" + domain.SoundVideoName,
		SourceVersions: domain.SoundSourceVersions{EditManifest: 1, ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4}}
}

func fqTestMeasurements() *domain.FinalQCMeasurements {
	f := func(v float64) *float64 { return &v }
	i := func(v int) *int { return &v }
	s := func(v string) *string { return &v }
	b := func(v bool) *bool { return &v }
	return &domain.FinalQCMeasurements{
		Format: &domain.FQFormatMeasure{FormatName: s("mov,mp4"), DurationSeconds: f(240), Faststart: b(true), HasVideo: b(true), HasAudio: b(true)},
		Video: &domain.FQVideoMeasure{CodecName: s("h264"), PixFmt: s("yuv420p"), Width: i(1920), Height: i(1080), FrameRate: f(60),
			DurationSeconds: f(240), StartTime: f(0)},
		Audio:         &domain.FQAudioMeasure{CodecName: s("aac"), SampleRate: i(48000), DurationSeconds: f(240), StartTime: f(0)},
		Loudness:      &domain.FQLoudnessMeasure{IntegratedLUFS: f(-14), TruePeakDBTP: f(-1.5)},
		BlackSegments: &[]domain.FQBlackSegment{},
	}
}

// fqDesk is a desk over a video with sound-mix v1 locked.
func fqDesk(t *testing.T) (*FinalQCDesk, *fqStore, *fqMeasurer, *fqSettings) {
	t.Helper()
	store := newFQStore()
	store.sounds[1] = fqTestSound(2)
	store.edits[1] = domain.EditManifest{RenderSettings: domain.RenderSettings{Quality: "1080p60", FPS: 60},
		Timeline:  domain.EditTimeline{TotalSeconds: 240, Clips: []domain.EditClip{{ShotID: "SH-001", RecordOutSeconds: 240}}},
		Narration: domain.EditNarration{ScriptVersion: 4, Lines: []domain.EditNarrationLine{{LineID: "b1.1", StartSeconds: 1}, {LineID: "b1.2", StartSeconds: 9}}}}
	measurer := &fqMeasurer{}
	settings := &fqSettings{settings: domain.PlatformSettings{RenderQuality: "1080p60", VideoOutputMode: "long", VideoFormatID: "quick_explainer_3min"}}
	d := NewFinalQCDesk(store, fqScript{fqTestScript(t, 4)}, measurer, settings)
	d.now = func() time.Time { return fqTestNow }
	return d, store, measurer, settings
}

// fqReady creates the draft, finishes its measurement with good numbers and
// ticks every Creator item pass.
func fqReady(t *testing.T, d *FinalQCDesk, store *fqStore) *FinalQCState {
	t.Helper()
	ctx := context.Background()
	if _, err := d.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if err := d.MeasureResult(ctx, "p1", 1, domain.FinalQCMeasureResult{Status: domain.BuildReady, Measurements: fqTestMeasurements()}); err != nil {
		t.Fatal(err)
	}
	st, err := d.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range domain.FinalQCCatalog {
		if s.Kind == domain.FQKindMachine {
			continue
		}
		if st, err = d.SetItem(ctx, "p1", s.ItemID, domain.FQResultPass, "", nil, st.Revision); err != nil {
			t.Fatalf("%s: %v", s.ItemID, err)
		}
	}
	return st
}

func TestFinalQCDeskRefreshCreatesTheDraftAndMeasures(t *testing.T) {
	d, store, measurer, _ := fqDesk(t)
	ctx := context.Background()
	st, err := d.State(ctx, "p1")
	if err != nil || st.Status != FinalQCStatusEmpty || !st.CanRun || st.CanContinue || st.ContinueBlocker != domain.FQClosedNotLocked {
		t.Fatalf("empty screen %+v %v", st, err)
	}
	st, err = d.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != FinalQCStatusDraft || st.Version != 1 || len(measurer.sent) != 1 || measurer.nos[0] != 1 {
		t.Fatalf("draft v1 with one measurement sent: %+v %+v", st, measurer)
	}
	plan := measurer.sent[0]
	if plan.VideoPath != "/shared/p1/sound/v1/m2/video-with-final-audio.mp4" || plan.Black.MinSeconds != 0.1 || plan.Black.PixelThreshold != 0.1 {
		t.Errorf("plan %+v", plan)
	}
	if st.Measure == nil || st.Measure.Status != domain.BuildPending || st.Gate != domain.FQGateHold || st.CanLock {
		t.Errorf("measuring: %+v gate %s", st.Measure, st.Gate)
	}
	if _, err := d.Measure(ctx, "p1"); !errors.Is(err, domain.ErrFinalQCMeasureRunning) {
		t.Errorf("a second measurement while one runs: %v", err)
	}
	if _, err := d.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrFinalQCMeasureRunning) {
		t.Errorf("a refresh while measuring: %v", err)
	}
	if st.Inputs[0].Input != domain.FQInputSoundMix || st.Inputs[0].Version != 1 || st.Inputs[6].State != FinalQCInputLocked {
		t.Errorf("inputs %+v", st.Inputs)
	}
	if store.rows[1].InputRefs.Script != 4 || store.rows[1].InputRefs.PlatformSpec == "" {
		t.Errorf("pins %+v", store.rows[1].InputRefs)
	}
}

func TestFinalQCDeskNeedsALockedSoundMix(t *testing.T) {
	d, store, _, _ := fqDesk(t)
	delete(store.sounds, 1)
	st, err := d.State(context.Background(), "p1")
	if err != nil || st.CanRun || st.RunBlocker != domain.ErrFinalQCInputsMissing.Error() {
		t.Fatalf("screen %+v %v", st, err)
	}
	if _, err := d.Refresh(context.Background(), "p1"); !errors.Is(err, domain.ErrFinalQCInputsMissing) {
		t.Errorf("refresh: %v", err)
	}
}

func TestFinalQCDeskMeasureRequestFailureIsRecorded(t *testing.T) {
	d, store, measurer, _ := fqDesk(t)
	measurer.err = errors.New("orchestrator down")
	if _, err := d.Refresh(context.Background(), "p1"); !errors.Is(err, domain.ErrFinalQCMeasureRequestFailed) {
		t.Fatalf("refresh: %v", err)
	}
	if store.draftRow() == nil || len(store.measures) != 1 || store.measures[0].Status != domain.BuildFailed ||
		!strings.Contains(store.measures[0].Error, "orchestrator down") {
		t.Fatalf("draft kept, measurement failed: %+v", store.measures)
	}
	st, err := d.State(context.Background(), "p1")
	if err != nil || st.Gate != domain.FQGateHold {
		t.Fatal(err)
	}
	found := false
	for _, c := range st.Checks {
		found = found || (c.Code == domain.FQMeasureFailed && strings.Contains(c.Text, "orchestrator down"))
	}
	if !found {
		t.Errorf("the failure shows: %+v", st.Checks)
	}
}

func TestFinalQCDeskLockUnlockAndGate(t *testing.T) {
	d, store, _, _ := fqDesk(t)
	ctx := context.Background()
	st := fqReady(t, d, store)
	if st.Gate != domain.FQGatePass || !st.CanLock {
		t.Fatalf("gate %s blockers %v checks %+v", st.Gate, st.Blockers, st.Checks)
	}
	if _, err := d.Lock(ctx, "p1", domain.FQGateHold, ""); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Fatalf("hold is no decision to lock: %v", err)
	}
	st, err := d.Lock(ctx, "p1", domain.FQGatePass, "ok")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != FinalQCStatusLocked || !st.CanContinue || st.LockedGate != domain.FQGatePass || len(st.Versions) != 1 {
		t.Fatalf("locked screen %+v", st)
	}
	doc, err := d.Document(ctx, "p1", 0, false)
	if err != nil || doc.Status != domain.FinalQCLocked || doc.Decision.DecidedBy == nil || doc.Decision.Note != "ok" || doc.PlatformSpec.RenderQuality != "1080p60" {
		t.Fatalf("locked document %+v %v", doc.Decision, err)
	}
	report, err := d.Report(ctx, "p1", 1, false)
	if err != nil || !strings.HasPrefix(report, "# Final QC Report\nContent:\n") {
		t.Errorf("report %q %v", report, err)
	}
	if g, err := d.Gate(ctx, "p1"); err != nil || !g.Open {
		t.Errorf("step 21 opens: %+v %v", g, err)
	}
	if _, err := d.SetItem(ctx, "p1", "P-02", domain.FQResultFail, "", nil, 0); !errors.Is(err, domain.ErrFinalQCLocked) {
		t.Errorf("a write on a locked version: %v", err)
	}

	st, err = d.Unlock(ctx, "p1")
	if err != nil || st.Version != 2 || st.CanContinue || st.ContinueBlocker != domain.FQClosedReopened {
		t.Fatalf("unlock %+v %v", st, err)
	}
	if st.Document.Checklist.Picture[1].Result != domain.FQResultPass {
		t.Errorf("unlock keeps the ticks: %+v", st.Document.Checklist.Picture)
	}
	if _, err := d.Lock(ctx, "p1", domain.FQGatePass, ""); !errors.Is(err, domain.ErrNothingToLock) {
		t.Errorf("lock with nothing changed: %v", err)
	}
	if _, err := d.Unlock(ctx, "p1"); !errors.Is(err, domain.ErrFinalQCDraftExists) {
		t.Errorf("unlock with a draft: %v", err)
	}
	// A newer sound-mix after the lock closes step 21 too.
	delete(store.rows, 2)
	store.sounds[2] = fqTestSound(3)
	if g, _ := d.Gate(ctx, "p1"); g.Open || g.Reason != domain.FQClosedStaleSoundMix {
		t.Errorf("gate after a newer sound-mix: %+v", g)
	}
}

func TestFinalQCDeskCreatorOverridesTheMachine(t *testing.T) {
	d, store, _, _ := fqDesk(t)
	ctx := context.Background()
	st := fqReady(t, d, store)
	step := 18
	st, err := d.SetItem(ctx, "p1", "P-03", domain.FQResultFail, "giật", &domain.FinalQCIssueInput{Severity: domain.FQSeverityMajor,
		Issue: "SH-001 giật.", FixStep: &step}, st.Revision)
	if err != nil || st.Gate != domain.FQGateFail || !st.CanLock {
		t.Fatalf("an open major issue: the machine says fail, the Creator may still lock: %v gate %s blockers %v", err, st.Gate, st.Blockers)
	}

	st, err = d.Lock(ctx, "p1", domain.FQGatePass, "")
	if err != nil {
		t.Fatalf("the Creator locks pass over the machine's fail: %v", err)
	}
	if st.LockedGate != domain.FQGatePass || !st.CanContinue || len(st.Versions) != 1 || st.Versions[0].MachineGate != domain.FQGateFail {
		t.Fatalf("locked screen %+v versions %+v", st, st.Versions)
	}
	doc, err := d.Document(ctx, "p1", 0, false)
	if err != nil || doc.Decision.Gate != domain.FQGatePass || doc.Decision.MachineGate != domain.FQGateFail || !doc.Decision.Overridden() {
		t.Fatalf("locked decision %+v %v", doc.Decision, err)
	}

	st, err = d.Unlock(ctx, "p1")
	if err != nil || st.Gate != domain.FQGateFail || st.UnchangedGate != domain.FQGatePass {
		t.Fatalf("reopened: the machine's suggestion and the gate that changes nothing: %+v %v", st, err)
	}
	if _, err := d.Lock(ctx, "p1", domain.FQGatePass, ""); !errors.Is(err, domain.ErrNothingToLock) {
		t.Errorf("the same gate on the same content: %v", err)
	}
	st, err = d.Lock(ctx, "p1", domain.FQGateFail, "")
	if err != nil || st.LockedGate != domain.FQGateFail || st.CanContinue || st.ContinueBlocker != domain.FQClosedNotLocked {
		t.Fatalf("only the decision changed, to fail: step 21 stays closed: %+v %v", st, err)
	}
}

func TestFinalQCDeskIssuesAndRefusals(t *testing.T) {
	d, store, _, _ := fqDesk(t)
	ctx := context.Background()
	st := fqReady(t, d, store)
	step := 18
	st, err := d.SetItem(ctx, "p1", "P-03", domain.FQResultFail, "giật", &domain.FinalQCIssueInput{Severity: domain.FQSeverityMinor,
		Issue: "SH-001 giật.", FixStep: &step}, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if st.Gate != domain.FQGateFail || len(st.Document.Issues) != 1 || st.Document.Issues[0].Group != domain.FQGroupPicture {
		t.Fatalf("a failed item with its issue: gate %s issues %+v", st.Gate, st.Document.Issues)
	}
	id := st.Document.Issues[0].IssueID
	if _, err := d.AcceptIssue(ctx, "p1", id, "", st.Revision); !errors.Is(err, domain.ErrFinalQCNoteRequired) {
		t.Errorf("accept without a note: %v", err)
	}
	if _, err := d.AcceptIssue(ctx, "p1", id, "ok", st.Revision-1); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("an old revision: %v", err)
	}
	st, err = d.AcceptIssue(ctx, "p1", id, "Chấp nhận cho bản đầu.", st.Revision)
	if err != nil || st.Gate != domain.FQGatePassWithNotes {
		t.Fatalf("accepted: %v gate %s", err, st.Gate)
	}
	if _, err := d.Lock(ctx, "p1", "ok", ""); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("an unknown gate: %v", err)
	}
	if _, err := d.SetItem(ctx, "p1", "T-01", domain.FQResultPass, "", nil, st.Revision); !errors.Is(err, domain.ErrFinalQCMachineItem) {
		t.Errorf("tick a machine item: %v", err)
	}
	if _, err := d.SetItem(ctx, "p1", "X-1", domain.FQResultPass, "", nil, st.Revision); !errors.Is(err, domain.ErrUnknownFinalQCItem) {
		t.Errorf("unknown item: %v", err)
	}
	if _, err := d.DeleteIssue(ctx, "p1", "QC-ISSUE-999", st.Revision); !errors.Is(err, domain.ErrUnknownFinalQCIssue) {
		t.Errorf("unknown issue: %v", err)
	}
	// A measurement that fails a machine item raises a machine issue on the next read.
	if _, err := d.Measure(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	m := fqTestMeasurements()
	tp := -0.2
	m.Loudness.TruePeakDBTP = &tp
	if err := d.MeasureResult(ctx, "p1", 2, domain.FinalQCMeasureResult{Status: domain.BuildReady, Measurements: m}); err != nil {
		t.Fatal(err)
	}
	if err := d.MeasureResult(ctx, "p1", 2, domain.FinalQCMeasureResult{Status: domain.BuildReady}); !errors.Is(err, domain.ErrFinalQCMeasureFinished) {
		t.Errorf("a second outcome: %v", err)
	}
	if err := d.MeasureResult(ctx, "p1", 9, domain.FinalQCMeasureResult{Status: domain.BuildFailed}); !errors.Is(err, domain.ErrUnknownFinalQCMeasure) {
		t.Errorf("an unknown measurement: %v", err)
	}
	saves := store.saves
	st, err = d.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	var machine *domain.FinalQCIssue
	for i, is := range st.Document.Issues {
		if is.Source == domain.FQSourceMachine {
			machine = &st.Document.Issues[i]
		}
	}
	if machine == nil || machine.Severity != domain.FQSeverityMajor || st.Gate != domain.FQGateFail || store.saves != saves+1 {
		t.Fatalf("machine issue saved on read: %+v gate %s saves %d", machine, st.Gate, store.saves-saves)
	}
	if _, err := d.DeleteIssue(ctx, "p1", machine.IssueID, st.Revision); !errors.Is(err, domain.ErrFinalQCMachineIssue) {
		t.Errorf("delete a machine issue: %v", err)
	}
	if again, _ := d.State(ctx, "p1"); again.Revision != st.Revision || store.saves != saves+1 {
		t.Error("a read with nothing to bring in line writes nothing")
	}
	// The Creator accepts the failed machine item, then takes the acceptance back.
	if _, err := d.AcceptItem(ctx, "p1", "P-02", "ok", st.Revision); !errors.Is(err, domain.ErrFinalQCNotMachineItem) {
		t.Errorf("accept a creator item: %v", err)
	}
	if _, err := d.AcceptItem(ctx, "p1", "X-1", "ok", st.Revision); !errors.Is(err, domain.ErrUnknownFinalQCItem) {
		t.Errorf("accept an unknown item: %v", err)
	}
	if _, err := d.AcceptItem(ctx, "p1", "A-02", "ok", st.Revision-1); !errors.Is(err, domain.ErrFinalQCDraftChanged) {
		t.Errorf("accept on an old revision: %v", err)
	}
	st, err = d.AcceptItem(ctx, "p1", "A-02", "Nghe thử không méo.", st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if a02, _ := st.Document.Checklist.Item("A-02"); a02.Result != domain.FQResultAccepted || st.Gate != domain.FQGatePassWithNotes {
		t.Fatalf("accepted A-02 %+v gate %s", a02, st.Gate)
	}
	st, err = d.UnacceptItem(ctx, "p1", "A-02", st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if a02, _ := st.Document.Checklist.Item("A-02"); a02.Result != domain.FQResultFail || st.Gate != domain.FQGateFail {
		t.Errorf("unaccepted A-02 %+v gate %s", a02, st.Gate)
	}
}

func TestFinalQCDeskRefreshToANewVideo(t *testing.T) {
	d, store, measurer, settings := fqDesk(t)
	ctx := context.Background()
	st := fqReady(t, d, store)
	store.sounds[2] = fqTestSound(5)
	st, err := d.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Inputs[0].State != FinalQCInputStale || st.Gate != domain.FQGateHold {
		t.Fatalf("a newer sound-mix: %+v gate %s", st.Inputs[0], st.Gate)
	}
	if _, err := d.SetItem(ctx, "p1", "P-02", domain.FQResultPass, "", nil, st.Revision); !errors.Is(err, domain.ErrFinalQCInputsOutdated) {
		t.Errorf("tick while the inputs are outdated: %v", err)
	}
	if _, err := d.Measure(ctx, "p1"); !errors.Is(err, domain.ErrFinalQCInputsOutdated) {
		t.Errorf("measure while the inputs are outdated: %v", err)
	}
	st, err = d.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(measurer.sent) != 2 || !strings.HasSuffix(measurer.sent[1].VideoPath, "/sound/v1/m5/video-with-final-audio.mp4") {
		t.Fatalf("a new video is measured: %+v", measurer.sent)
	}
	if p := st.Document.Checklist.Picture[1]; p.Result != domain.FQResultPending || st.Gate != domain.FQGateHold {
		t.Errorf("a new video sends the ticks back to pending: %+v", p)
	}
	// Only the settings change: no measurement, a stale spec until refreshed.
	if err := d.MeasureResult(ctx, "p1", 2, domain.FinalQCMeasureResult{Status: domain.BuildReady, Measurements: fqTestMeasurements()}); err != nil {
		t.Fatal(err)
	}
	settings.settings.RenderQuality = "720p30"
	st, err = d.State(ctx, "p1")
	if err != nil || st.Inputs[6].State != FinalQCInputStale {
		t.Fatalf("stale spec %+v %v", st.Inputs, err)
	}
	if _, err := d.Refresh(ctx, "p1"); err != nil || len(measurer.sent) != 2 {
		t.Fatalf("a settings refresh measures nothing: %v %d", err, len(measurer.sent))
	}
	st, _ = d.State(ctx, "p1")
	if st.PlatformSpec.RenderQuality != "720p30" || st.Inputs[6].State != FinalQCInputLocked {
		t.Errorf("new spec pinned %+v", st.PlatformSpec)
	}
}

func TestFinalQCDeskOrchestratorFailureOnRead(t *testing.T) {
	d, _, _, settings := fqDesk(t)
	settings.err = ErrOrchestratorFailed
	if _, err := d.State(context.Background(), "p1"); !errors.Is(err, ErrOrchestratorFailed) {
		t.Errorf("a read with no settings: %v", err)
	}
	settings.err = nil
	settings.settings.RenderQuality = "8k"
	if _, err := d.State(context.Background(), "p1"); !errors.Is(err, domain.ErrRenderSettingsUnknown) {
		t.Errorf("an unknown render quality: %v", err)
	}
}

func TestFinalQCDeskContentRunBlocksTheLock(t *testing.T) {
	d, store, _, _ := fqDesk(t)
	reg := NewRunRegistry(time.Second)
	d.WithRunRegistry(reg)
	fqReady(t, d, store)
	_, done := d.running.start(context.Background(), "p1", FinalQCContentKey)
	st, err := d.State(context.Background(), "p1")
	if err != nil || !st.ContentRunning || st.CanLock {
		t.Fatalf("content running: %+v %v", st.Blockers, err)
	}
	done()
}
