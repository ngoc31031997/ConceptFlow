package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

const dlProject = "test-delivery"

// dlMemStore keeps step 21 in memory over locked documents the test sets.
type dlMemStore struct {
	sounds  map[int]domain.SoundMix
	edits   map[int]domain.EditManifest
	anims   map[int]domain.AnimationProduction
	assets  map[int]domain.AssetProduction
	rows    map[int]*DeliveryRecord
	exports []domain.DeliveryExport
	pubs    []domain.DeliveryPublication
}

func (s *dlMemStore) SoundVersion(_ context.Context, _ string, v int) (SoundMixRecord, error) {
	d, ok := s.sounds[v]
	if !ok {
		return SoundMixRecord{}, domain.ErrNoVersion
	}
	return SoundMixRecord{Version: v, Doc: d}, nil
}
func (s *dlMemStore) EditVersion(_ context.Context, _ string, v int) (EditManifestRecord, error) {
	d, ok := s.edits[v]
	if !ok {
		return EditManifestRecord{}, domain.ErrNoVersion
	}
	return EditManifestRecord{Version: v, Doc: d}, nil
}
func (s *dlMemStore) AnimationVersion(_ context.Context, _ string, v int) (AnimationProductionRecord, error) {
	d, ok := s.anims[v]
	if !ok {
		return AnimationProductionRecord{}, domain.ErrNoVersion
	}
	return AnimationProductionRecord{Version: v, Doc: d}, nil
}
func (s *dlMemStore) ProductionVersion(_ context.Context, _ string, v int) (AssetProductionRecord, error) {
	d, ok := s.assets[v]
	if !ok {
		return AssetProductionRecord{}, domain.ErrNoVersion
	}
	return AssetProductionRecord{Version: v, Doc: d}, nil
}
func (s *dlMemStore) draftRow() *DeliveryRecord {
	for _, r := range s.rows {
		if r.Status == domain.DeliveryRowDraft {
			return r
		}
	}
	return nil
}
func (s *dlMemStore) DeliveryDraft(context.Context, string) (DeliveryRecord, error) {
	r := s.draftRow()
	if r == nil {
		return DeliveryRecord{}, domain.ErrDeliveryNoDraft
	}
	out := *r
	out.Draft = r.Draft.Copy()
	return out, nil
}
func (s *dlMemStore) DeliveryVersions(context.Context, string) ([]DeliveryRecord, error) {
	out := []DeliveryRecord{}
	for _, r := range s.rows {
		if r.Status == domain.DeliveryRowLocked {
			out = append(out, DeliveryRecord{Version: r.Version, Note: r.Note, LockedAt: r.LockedAt, InputRefs: r.InputRefs, Status: r.Status})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}
func (s *dlMemStore) DeliveryVersion(_ context.Context, _ string, v int) (DeliveryRecord, error) {
	r, ok := s.rows[v]
	if !ok || r.Status != domain.DeliveryRowLocked {
		return DeliveryRecord{}, domain.ErrNoVersion
	}
	return *r, nil
}
func (s *dlMemStore) InsertDeliveryDraft(_ context.Context, rec DeliveryRecord) error {
	if s.draftRow() != nil || s.rows[rec.Version] != nil {
		return domain.ErrDeliveryDraftExists
	}
	rec.Draft.Normalize()
	rec.Revision = 0
	s.rows[rec.Version] = &rec
	return nil
}
func (s *dlMemStore) SaveDeliveryDraft(_ context.Context, rec DeliveryRecord) error {
	r := s.rows[rec.Version]
	if r == nil || r.Status != domain.DeliveryRowDraft || r.Revision != rec.Revision {
		return domain.ErrDeliveryDraftChanged
	}
	r.Draft, r.InputRefs, r.Revision = rec.Draft.Copy(), rec.InputRefs, r.Revision+1
	return nil
}
func (s *dlMemStore) LockDeliveryDraft(_ context.Context, rec DeliveryRecord, doc domain.DeliveryManifest) error {
	r := s.rows[rec.Version]
	if r == nil || r.Status != domain.DeliveryRowDraft || r.Revision != rec.Revision {
		return domain.ErrDeliveryDraftChanged
	}
	r.Status, r.Doc, r.Note, r.LockedAt, r.Revision = domain.DeliveryRowLocked, doc, rec.Note, rec.LockedAt, r.Revision+1
	return nil
}
func (s *dlMemStore) DeliveryExports(context.Context, string) ([]domain.DeliveryExport, error) {
	out := append([]domain.DeliveryExport{}, s.exports...)
	sort.Slice(out, func(i, j int) bool { return out[i].ExportNo > out[j].ExportNo })
	return out, nil
}
func (s *dlMemStore) InsertDeliveryExport(_ context.Context, projectID string, version int, since time.Time, plan domain.DeliveryExportPlan,
	parts domain.DeliveryExportParts) (domain.DeliveryExport, error) {
	if r := s.rows[version]; r == nil || r.Status != domain.DeliveryRowDraft {
		return domain.DeliveryExport{}, domain.ErrDeliveryDraftChanged
	}
	for _, e := range s.exports {
		if e.Unfinished() && e.RequestedAt.After(since) {
			return domain.DeliveryExport{}, domain.ErrDeliveryExportRunning
		}
	}
	n := len(s.exports) + 1
	e := domain.DeliveryExport{ExportNo: n, Version: version, Status: domain.BuildPending, Plan: plan.WithOutput(projectID, version, n),
		ExportHash: parts.Hash(), Parts: parts, Dir: domain.DeliveryExportDir(version, n), RequestedAt: time.Now()}
	s.exports = append(s.exports, e)
	return e, nil
}
func (s *dlMemStore) FinishDeliveryExport(_ context.Context, _ string, n int, res domain.DeliveryExportResult) error {
	for i := range s.exports {
		if s.exports[i].ExportNo != n {
			continue
		}
		if !s.exports[i].Unfinished() {
			return domain.ErrDeliveryExportFinished
		}
		now := time.Now()
		s.exports[i].Status, s.exports[i].Error, s.exports[i].FinishedAt = res.Status, res.Error, &now
		if res.Status == domain.BuildReady {
			r := res
			s.exports[i].Result = &r
		}
		return nil
	}
	return domain.ErrUnknownDeliveryExport
}
func (s *dlMemStore) CancelDeliveryExport(_ context.Context, _ string, n int) error {
	for i := range s.exports {
		if s.exports[i].ExportNo == n {
			if !s.exports[i].Unfinished() {
				return domain.ErrDeliveryExportFinished
			}
			s.exports[i].Status = domain.BuildCancelled
			return nil
		}
	}
	return domain.ErrUnknownDeliveryExport
}
func (s *dlMemStore) DeliveryPublications(context.Context, string) ([]domain.DeliveryPublication, error) {
	out := append([]domain.DeliveryPublication{}, s.pubs...)
	sort.Slice(out, func(i, j int) bool { return out[i].PublishNo > out[j].PublishNo })
	return out, nil
}
func (s *dlMemStore) InsertDeliveryPublication(_ context.Context, _ string, v int, req domain.DeliveryPublishRequest) (domain.DeliveryPublication, error) {
	for _, p := range s.pubs {
		if p.Unfinished() {
			return domain.DeliveryPublication{}, domain.ErrDeliveryPublishRunning
		}
	}
	p := domain.DeliveryPublication{PublishNo: len(s.pubs) + 1, ManifestVersion: v, OutputID: req.OutputID, ChannelID: req.ChannelID,
		Visibility: req.Visibility, PublishAt: req.PublishAt, Status: domain.PublishPending}
	s.pubs = append(s.pubs, p)
	return p, nil
}
func (s *dlMemStore) InsertAwaitingDeliveryPublication(_ context.Context, _ string, v int, req domain.DeliveryPublishRequest) (domain.DeliveryPublication, error) {
	r := s.rows[v]
	latest := 0
	for n, row := range s.rows {
		if row.Status == domain.DeliveryRowLocked && n > latest {
			latest = n
		}
	}
	draft := s.draftRow()
	if r == nil || (r.Status != domain.DeliveryRowDraft && (draft != nil || v != latest)) {
		return domain.DeliveryPublication{}, domain.ErrDeliveryDraftChanged
	}
	p, err := s.InsertDeliveryPublication(context.Background(), "", v, req)
	if err != nil {
		return p, err
	}
	s.pubs[len(s.pubs)-1].AwaitsExport = true
	return s.pubs[len(s.pubs)-1], nil
}
func (s *dlMemStore) ClaimAwaitingDeliveryPublication(_ context.Context, _ string, n int) (bool, error) {
	for i := range s.pubs {
		if s.pubs[i].PublishNo == n && s.pubs[i].Waiting() {
			s.pubs[i].AwaitsExport = false
			return true, nil
		}
	}
	return false, nil
}
func (s *dlMemStore) EndAwaitingDeliveryPublications(_ context.Context, _ string, v int, status, reason string) (int, error) {
	ended := 0
	for i := range s.pubs {
		if s.pubs[i].ManifestVersion == v && s.pubs[i].Waiting() {
			s.pubs[i].Status, s.pubs[i].Error, s.pubs[i].AwaitsExport = status, reason, false
			ended++
		}
	}
	return ended, nil
}
func (s *dlMemStore) FinishDeliveryPublication(_ context.Context, _ string, n int, res domain.DeliveryPublishResult) error {
	for i := range s.pubs {
		if s.pubs[i].PublishNo == n {
			p := &s.pubs[i]
			if !p.Unfinished() && !(p.Status == domain.PublishCancelled && res.Status == domain.PublishPublished) {
				return domain.ErrDeliveryPublishFinished
			}
			p.Status, p.YoutubeVideoURL, p.CaptionStatus, p.Error = res.Status, res.YoutubeVideoURL, res.CaptionStatus, res.Error
			return nil
		}
	}
	return domain.ErrUnknownDeliveryPublish
}
func (s *dlMemStore) CancelDeliveryPublication(_ context.Context, _ string, n int) error {
	for i := range s.pubs {
		if s.pubs[i].PublishNo == n {
			switch s.pubs[i].Status {
			case domain.PublishPending:
				s.pubs[i].Status, s.pubs[i].AwaitsExport = domain.PublishCancelled, false
				return nil
			case domain.PublishRunning:
				return domain.ErrDeliveryPublishInProgress
			}
			return domain.ErrDeliveryPublishFinished
		}
	}
	return domain.ErrUnknownDeliveryPublish
}

// dlFinalQC is step 20 as the test sets it.
type dlFinalQC struct {
	gate domain.FinalQCGateResult
	docs map[int]domain.FinalQC
	spec domain.FinalQCPlatformSpec
}

func (f *dlFinalQC) Gate(context.Context, string) (domain.FinalQCGateResult, error) {
	return f.gate, nil
}
func (f *dlFinalQC) Document(_ context.Context, _ string, n int, _ bool) (domain.FinalQC, error) {
	if n == 0 {
		n = len(f.docs)
	}
	d, ok := f.docs[n]
	if !ok {
		return domain.FinalQC{}, domain.ErrNoVersion
	}
	return d, nil
}
func (f *dlFinalQC) PlatformSpec(context.Context, string) (domain.FinalQCPlatformSpec, error) {
	return f.spec, nil
}

// dlScript is authoring with one locked script v4.
type dlScript struct{ v domain.ScriptVersion }

func (a dlScript) LatestScriptVersion(context.Context, string) (domain.ScriptVersion, error) {
	return a.v, nil
}

// dlOrch records what the desk handed to the orchestrator.
type dlOrch struct {
	exports []domain.DeliveryExportPlan
	pubs    []domain.DeliveryPublication
	fail    error
}

func (o *dlOrch) ContentLanguage(context.Context, string) (string, error) { return "vi", nil }
func (o *dlOrch) RequestDeliveryExport(_ context.Context, _ string, _ int, plan domain.DeliveryExportPlan) error {
	if o.fail != nil {
		return o.fail
	}
	o.exports = append(o.exports, plan)
	return nil
}
func (o *dlOrch) RequestDeliveryPublish(_ context.Context, _ string, p domain.DeliveryPublication) error {
	if o.fail != nil {
		return o.fail
	}
	o.pubs = append(o.pubs, p)
	return nil
}

func dlPart(t *testing.T, key string, v any) domain.ScriptVersionPart {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return domain.ScriptVersionPart{Key: key, Content: raw}
}

type dlWorld struct {
	desk  *DeliveryDesk
	store *dlMemStore
	qc    *dlFinalQC
	orch  *dlOrch
	now   time.Time
}

func newDLWorld(t *testing.T) *dlWorld {
	t.Helper()
	spec, err := domain.BuildFinalQCPlatformSpec(domain.PlatformSettings{RenderQuality: "1080p60", VideoOutputMode: "long"}, nil, domain.DefaultFinalQCThresholds())
	if err != nil {
		t.Fatal(err)
	}
	dur := 20.0
	qc := domain.FinalQC{Version: 1, VideoPath: "sound/v1/m2/video-with-final-audio.mp4", PlatformSpec: spec, Decision: domain.FinalQCDecision{Gate: domain.FQGatePass},
		SourceVersions: domain.FinalQCSourceVersions{SoundMix: 1, EditManifest: 1, ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4, PlatformSpec: spec.Hash()},
		Measurements:   &domain.FinalQCMeasured{FinalQCMeasurements: domain.FinalQCMeasurements{Format: &domain.FQFormatMeasure{DurationSeconds: &dur}}}}
	expires := "2027-06-01"
	store := &dlMemStore{rows: map[int]*DeliveryRecord{},
		sounds: map[int]domain.SoundMix{1: {FinalMixPath: "sound/v1/m2/final-mix.wav", VideoWithFinalAudioPath: qc.VideoPath,
			Mix: &domain.SoundMixInfo{MixProjectPath: "sound/v1/m2/mix-project/", Stems: domain.SoundStems{Voiceover: "sound/v1/m2/stems/voiceover.wav", Bed: "sound/v1/m2/stems/bed.wav"}},
			AudioTracks: []domain.SoundTrack{{TrackID: "AUD-MUS-001", Type: domain.SoundTrackMusic, LicenseRef: "LIC-1",
				Source:  domain.SoundTrackSource{Kind: domain.SoundSourceLibrary, AssetID: "AUDLIB-0001", FilePath: "audio-library/AUDLIB-0001/source.wav"},
				License: &domain.SoundLicense{Title: "Theme", LicenseSource: "Artlist", ExpiresOn: &expires}}}}},
		edits: map[int]domain.EditManifest{1: {EditProjectPath: "edit/v1/b3/edit-project/", Build: &domain.EditBuildInfo{DurationSeconds: dur},
			Timeline:  domain.EditTimeline{TotalSeconds: dur, Clips: []domain.EditClip{{ShotID: "SH-001", RenderPath: "animation/v1/shots/SH-001_v2.mp4", RecordOutSeconds: 20}}},
			Narration: domain.EditNarration{VoiceID: "vi-VN-HoaiMyNeural", Lines: []domain.EditNarrationLine{{LineID: "b1.1", StartSeconds: 0.5, DurationSeconds: 3.2}}}}},
		anims:  map[int]domain.AnimationProduction{1: {SourceVersions: domain.AnimationSourceVersions{AssetProduction: 1}}},
		assets: map[int]domain.AssetProduction{1: {Assets: []domain.ProductionAsset{{AssetID: "AST-1", FilePath: "asset-production/v1/AST-1.tsx"}}}},
	}
	script := domain.ScriptVersion{Version: 4, Parts: []domain.ScriptVersionPart{
		dlPart(t, "brief", domain.Brief{Audience: "học sinh"}), dlPart(t, "facts", []domain.Fact{}),
		dlPart(t, "story", map[string]domain.StoryField{"question": {Text: "Hố đen là gì?"}, "payoff": {Text: "Vùng hút mọi thứ."}}),
		dlPart(t, "order", []string{"b1"}), dlPart(t, "beat:b1", domain.Beat{Title: "Mở"}),
		dlPart(t, "script:b1", map[string]any{"lines": []domain.Line{{ID: "b1.1", Text: "Hố đen là gì?"}}}),
		dlPart(t, "handoff:b1", domain.Handoff{}), dlPart(t, "glossary", map[string]any{"terms": []any{}}),
	}}
	qcPort := &dlFinalQC{gate: domain.FinalQCGateResult{Open: true}, docs: map[int]domain.FinalQC{1: qc}, spec: spec}
	orch := &dlOrch{}
	w := &dlWorld{store: store, qc: qcPort, orch: orch, now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	w.desk = NewDeliveryDesk(store, qcPort, dlScript{script}, orch)
	w.desk.now = func() time.Time { return w.now }
	return w
}

// readyResult is a whole package for the newest export: every file of its plan.
func (w *dlWorld) readyResult() (domain.DeliveryExport, domain.DeliveryExportResult) {
	e := w.store.exports[len(w.store.exports)-1]
	dir := e.Plan.Output.Dir
	sha := func(s string) string { return strings.Repeat(fmt.Sprintf("%x", len(s)%16), 64) }
	files := []domain.DeliveryResultFile{{Path: dir + "/final-video.mp4", SHA256: sha("m"), SizeBytes: 100}}
	for _, c := range e.Plan.Copies {
		files = append(files, domain.DeliveryResultFile{Path: dir + "/" + c.To, SHA256: sha(c.To), SizeBytes: 1})
	}
	for _, x := range e.Plan.Texts {
		files = append(files, domain.DeliveryResultFile{Path: dir + "/" + x.To, SHA256: sha(x.To), SizeBytes: 1})
	}
	files = append(files, domain.DeliveryResultFile{Path: dir + "/publishing/thumbnail.png", SHA256: sha("t"), SizeBytes: 1000},
		domain.DeliveryResultFile{Path: dir + "/checksums.sha256", SHA256: sha("c"), SizeBytes: 10})
	return e, domain.DeliveryExportResult{Status: domain.BuildReady, Dir: dir, Files: files, ChecksumsPath: dir + "/checksums.sha256",
		Zip:          &domain.DeliveryResultFile{Path: dir + "/" + e.Plan.Output.ZipName, SHA256: sha("z"), SizeBytes: 500},
		Thumbnail:    &domain.DeliveryResultThumbnail{Path: dir + "/publishing/thumbnail.png", Width: 1280, Height: 720, Format: "png", SizeBytes: 1000},
		SourceSHA256: sha("m"), Verified: true}
}

// reportReady reports the newest export ready with every file of its plan.
func (w *dlWorld) reportReady(t *testing.T) {
	t.Helper()
	e, res := w.readyResult()
	if err := w.desk.ExportResult(context.Background(), dlProject, e.ExportNo, res); err != nil {
		t.Fatal(err)
	}
}

func TestDeliveryDeskGateClosedBlocksEveryWrite(t *testing.T) {
	w := newDLWorld(t)
	ctx := context.Background()
	w.qc.gate = domain.FinalQCGateResult{Reason: domain.FQClosedNotLocked}
	st, err := w.desk.State(ctx, dlProject)
	if err != nil || st.CanRun || !strings.Contains(st.RunBlocker, "final-qc.json chưa chốt") || st.Status != DeliveryStatusEmpty {
		t.Fatalf("closed gate screen %+v %v", st, err)
	}
	var closed *domain.FinalQCNotPassedError
	if _, err := w.desk.Refresh(ctx, dlProject); !errors.As(err, &closed) || closed.Reason != domain.FQClosedNotLocked {
		t.Fatalf("refresh with a closed gate: %v", err)
	}
	w.qc.gate = domain.FinalQCGateResult{Open: true}
	if _, err := w.desk.Refresh(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	w.qc.gate = domain.FinalQCGateResult{Reason: domain.FQClosedReopened}
	for name, call := range map[string]func() error{
		"metadata": func() error {
			_, err := w.desk.SetMetadata(ctx, dlProject, domain.DeliveryMetadataPatch{}, 0)
			return err
		},
		"export": func() error { _, err := w.desk.Export(ctx, dlProject); return err },
		"lock":   func() error { _, err := w.desk.Lock(ctx, dlProject, ""); return err },
		"publish": func() error {
			_, err := w.desk.Publish(ctx, dlProject, domain.DeliveryPublishRequest{OutputID: "youtube", Visibility: "public"})
			return err
		},
		"release": func() error { _, err := w.desk.Release(ctx, dlProject, 1, "youtube"); return err },
	} {
		if err := call(); !errors.As(err, &closed) || closed.Reason != domain.FQClosedReopened {
			t.Errorf("%s with QC reopened: %v", name, err)
		}
	}
}

func TestDeliveryDeskExportIsTheLockThenPublish(t *testing.T) {
	w := newDLWorld(t)
	ctx := context.Background()
	st, err := w.desk.Refresh(ctx, dlProject)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != DeliveryStatusDraft || st.Document.Metadata.Title != "Hố đen là gì?" || !st.CanExport || len(st.ExportBlockers) != 0 ||
		!st.CanPublish || !st.NeedsExport {
		t.Fatalf("new draft %+v", st)
	}
	// An empty title is what YouTube refuses: the export says so.
	empty := ""
	if st, err = w.desk.SetMetadata(ctx, dlProject, domain.DeliveryMetadataPatch{Title: &empty}, st.Revision); err != nil || st.CanExport {
		t.Fatalf("empty title %v %+v", err, st)
	}
	var refused *domain.DeliveryChecksError
	if _, err := w.desk.Export(ctx, dlProject); !errors.As(err, &refused) || refused.Checks[0].Code != domain.DLMetaTitle {
		t.Fatalf("export with an empty title: %v", err)
	}
	title := "Hố đen là gì?"
	if _, err := w.desk.SetMetadata(ctx, dlProject, domain.DeliveryMetadataPatch{Title: &title}, 99); !errors.Is(err, domain.ErrDeliveryDraftChanged) {
		t.Errorf("an old revision: %v", err)
	}
	if st, err = w.desk.SetMetadata(ctx, dlProject, domain.DeliveryMetadataPatch{Title: &title}, st.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := w.desk.Lock(ctx, dlProject, ""); !errors.Is(err, domain.ErrDeliveryNothingExported) {
		t.Errorf("lock with nothing exported: %v", err)
	}
	if st, err = w.desk.Export(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	if len(w.orch.exports) != 1 || w.orch.exports[0].Output.Dir != "/shared/"+dlProject+"/delivery/v1/e1" || st.Export.Status != domain.BuildPending ||
		st.Export.FilesURLBase != "/v1/projects/"+dlProject+"/delivery/v1/e1/" {
		t.Fatalf("export sent %+v, view %+v", w.orch.exports, st.Export)
	}
	if _, err := w.desk.Export(ctx, dlProject); !errors.Is(err, domain.ErrDeliveryExportRunning) {
		t.Errorf("a second export while one runs: %v", err)
	}
	if _, err := w.desk.SetMetadata(ctx, dlProject, domain.DeliveryMetadataPatch{Title: &title}, st.Revision); !errors.Is(err, domain.ErrDeliveryExportRunning) {
		t.Errorf("a change while exporting: %v", err)
	}

	// A whole package is the delivery version: no separate lock.
	w.reportReady(t)
	if err := w.desk.ExportResult(ctx, dlProject, 1, domain.DeliveryExportResult{Status: domain.BuildFailed}); !errors.Is(err, domain.ErrDeliveryExportFinished) {
		t.Errorf("a second outcome: %v", err)
	}
	if st, err = w.desk.State(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	if st.Status != DeliveryStatusLocked || st.LockedVersion != 1 || st.Document.ReleaseStatus.Text != "Approved after final QC." || !st.CanPublish || st.CanLock {
		t.Fatalf("after the export %+v %s", st.Document.ReleaseStatus, st.PublishBlocker)
	}
	if st.CaptionsView == nil || len(st.CaptionsView.Cues) != 1 || st.CaptionsView.Cues[0].Text != "Hố đen là gì?" || len(st.Shots) != 1 {
		t.Errorf("the delivered version shows its subtitles and shots: %+v %+v", st.CaptionsView, st.Shots)
	}

	rel, err := w.desk.Release(ctx, dlProject, 1, "youtube")
	if err != nil || rel.VideoPath != "/shared/"+dlProject+"/delivery/v1/e1/final-video.mp4" || rel.CaptionPath != "/shared/"+dlProject+"/delivery/v1/e1/subtitles/vi-VN.srt" ||
		rel.CaptionLanguage != "vi" || rel.VideoSHA256 == "" || rel.Title != "Hố đen là gì?" {
		t.Fatalf("release %+v %v", rel, err)
	}
	if _, err := w.desk.Release(ctx, dlProject, 1, "shorts"); !errors.Is(err, domain.ErrUnknownDeliveryOutput) {
		t.Errorf("unknown output: %v", err)
	}
	if _, err := w.desk.Release(ctx, dlProject, 2, "youtube"); !errors.Is(err, domain.ErrDeliveryNotLocked) {
		t.Errorf("a version that is not the latest: %v", err)
	}
	// A licence date passing does not hold the release back.
	w.now = time.Date(2027, 6, 2, 0, 0, 0, 0, time.UTC)
	if _, err := w.desk.Release(ctx, dlProject, 1, "youtube"); err != nil {
		t.Errorf("release after the licence date: %v", err)
	}
	w.now = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	pub := domain.DeliveryPublishRequest{OutputID: "youtube", Visibility: "public"}
	if _, err := w.desk.Publish(ctx, dlProject, pub); err != nil {
		t.Fatal(err)
	}
	if len(w.orch.pubs) != 1 || w.orch.pubs[0].ManifestVersion != 1 {
		t.Fatalf("publication sent %+v", w.orch.pubs)
	}
	if _, err := w.desk.Publish(ctx, dlProject, pub); !errors.Is(err, domain.ErrDeliveryPublishRunning) {
		t.Errorf("a second publication while one runs: %v", err)
	}
	other := "Tiêu đề mới"
	if _, err := w.desk.SetMetadata(ctx, dlProject, domain.DeliveryMetadataPatch{Title: &other}, st.Revision); !errors.Is(err, domain.ErrDeliveryPublishRunning) {
		t.Errorf("a change while publishing: %v", err)
	}
	if err := w.desk.PublishResult(ctx, dlProject, 1, domain.DeliveryPublishResult{Status: domain.PublishPublished, YoutubeVideoURL: "https://youtu.be/x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.desk.Publish(ctx, dlProject, pub); !errors.Is(err, domain.ErrDeliveryRepublishNotConfirmed) {
		t.Errorf("republish without confirmation: %v", err)
	}
	pub.ConfirmRepublish = true
	if _, err := w.desk.Publish(ctx, dlProject, pub); err != nil {
		t.Errorf("confirmed republish: %v", err)
	}
	if _, err := w.desk.CancelPublish(ctx, dlProject, 2); err != nil {
		t.Errorf("cancel a pending publication: %v", err)
	}
	if err := w.desk.PublishResult(ctx, dlProject, 2, domain.DeliveryPublishResult{Status: domain.PublishPublished, YoutubeVideoURL: "https://youtu.be/y"}); err != nil {
		t.Errorf("a published outcome of a cancelled publication is kept: %v", err)
	}

	// A change after the export opens draft v2 from v1; v1 and its record stay.
	if st, err = w.desk.SetMetadata(ctx, dlProject, domain.DeliveryMetadataPatch{Title: &other}, st.Revision); err != nil {
		t.Fatalf("a change on the delivered version: %v", err)
	}
	if st.Status != DeliveryStatusDraft || st.Version != 2 || st.Document.Metadata.Title != other || st.LockedVersion != 1 ||
		!st.CanPublish || !st.NeedsExport {
		t.Fatalf("next draft %+v", st)
	}
	if len(st.Publications) != 2 || st.Versions[0].PublishedURLs[0] == "" {
		t.Errorf("publications after the change %+v %+v", st.Publications, st.Versions)
	}
	if _, err := w.desk.Release(ctx, dlProject, 1, "youtube"); !errors.Is(err, domain.ErrDeliveryUnexported) {
		t.Errorf("release with a change not exported: %v", err)
	}
	md, err := w.desk.Markdown(ctx, dlProject, 1, false)
	if err != nil || !strings.Contains(md, "Published:\n- #2 youtube https://youtu.be/y\n- #1 youtube https://youtu.be/x") {
		t.Errorf("markdown %v\n%s", err, md)
	}

	// Exporting the change makes v2 the delivery version.
	if _, err := w.desk.Export(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	w.reportReady(t)
	if st, _ = w.desk.State(ctx, dlProject); st.Status != DeliveryStatusLocked || st.LockedVersion != 2 || !st.CanPublish {
		t.Fatalf("v2 after its export %+v", st)
	}
}

func TestDeliveryDeskIncompletePackageIsAFailedExport(t *testing.T) {
	w := newDLWorld(t)
	ctx := context.Background()
	if _, err := w.desk.Refresh(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	if _, err := w.desk.Export(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	e, res := w.readyResult()
	res.Files = res.Files[:1]
	if err := w.desk.ExportResult(ctx, dlProject, e.ExportNo, res); err != nil {
		t.Fatal(err)
	}
	st, _ := w.desk.State(ctx, dlProject)
	if st.Status != DeliveryStatusDraft || st.Export.Status != domain.BuildFailed || !strings.Contains(st.Export.Error, "Gói không trọn vẹn: gói thiếu") ||
		!st.CanPublish || !st.NeedsExport || !st.CanExport {
		t.Fatalf("incomplete package %+v", st.Export)
	}
}

func TestDeliveryDeskExportWhoseLockFailedCanBeRecorded(t *testing.T) {
	w := newDLWorld(t)
	ctx := context.Background()
	if _, err := w.desk.Refresh(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	if _, err := w.desk.Export(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	// The gate closes while the package is written: the export is kept, the version is not written.
	w.qc.gate = domain.FinalQCGateResult{Reason: domain.FQClosedReopened}
	e, res := w.readyResult()
	var closed *domain.FinalQCNotPassedError
	if err := w.desk.ExportResult(ctx, dlProject, e.ExportNo, res); !errors.As(err, &closed) || !strings.Contains(err.Error(), "lượt xuất #1 xong") {
		t.Fatalf("lock with the gate closed: %v", err)
	}
	w.qc.gate = domain.FinalQCGateResult{Open: true}
	st, _ := w.desk.State(ctx, dlProject)
	if st.Status != DeliveryStatusDraft || !st.CanLock || w.store.exports[0].Status != domain.BuildReady {
		t.Fatalf("an export not yet the delivery %+v", st)
	}
	if st, err := w.desk.Lock(ctx, dlProject, ""); err != nil || st.Status != DeliveryStatusLocked || st.CanLock || !st.CanPublish {
		t.Fatalf("record it %v %+v", err, st)
	}
}

func TestDeliveryDeskExportRequestFailureIsRecorded(t *testing.T) {
	w := newDLWorld(t)
	ctx := context.Background()
	if _, err := w.desk.Refresh(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	w.orch.fail = errors.New("trả 500")
	if _, err := w.desk.Export(ctx, dlProject); !errors.Is(err, domain.ErrDeliveryExportRequestFailed) {
		t.Fatalf("export with the orchestrator down: %v", err)
	}
	st, _ := w.desk.State(ctx, dlProject)
	if st.Export.Status != domain.BuildFailed || !strings.Contains(st.Export.Error, "trả 500") || !st.CanExport {
		t.Errorf("failed export %+v", st.Export)
	}
}

func TestDeliveryDeskRefreshNeedsInputs(t *testing.T) {
	w := newDLWorld(t)
	delete(w.store.assets, 1)
	if _, err := w.desk.Refresh(context.Background(), dlProject); !errors.Is(err, domain.ErrNoVersion) || !strings.Contains(err.Error(), "asset-production v1") {
		t.Errorf("refresh with a missing pinned document: %v", err)
	}
	w = newDLWorld(t)
	w.qc.docs = map[int]domain.FinalQC{}
	var closed *domain.FinalQCNotPassedError
	if _, err := w.desk.Refresh(context.Background(), dlProject); !errors.As(err, &closed) {
		t.Errorf("refresh with no locked final-qc: %v", err)
	}
}
