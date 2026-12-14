package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// fakeAnimationStore keeps step 16's rows and the locked inputs it reads in memory.
type fakeAnimationStore struct {
	motions     []domain.MotionSpec
	productions []domain.AssetProduction
	versions    []AnimationProductionRecord
	shots       map[int][]domain.ShotProduction
	builds      map[int]domain.AnimationBuild
	finished    map[int]domain.AnimationBuildResult
	model       string
	concepts    map[int]domain.Document
	now         time.Time
}

func (s *fakeAnimationStore) AnimationModel(context.Context, string) (string, error) {
	return s.model, nil
}
func (s *fakeAnimationStore) SetAnimationModel(_ context.Context, _ string, m string) error {
	s.model = m
	return nil
}

func newFakeAnimationStore() *fakeAnimationStore {
	return &fakeAnimationStore{shots: map[int][]domain.ShotProduction{}, builds: map[int]domain.AnimationBuild{}, finished: map[int]domain.AnimationBuildResult{},
		concepts: map[int]domain.Document{}}
}

func (s *fakeAnimationStore) MotionVersions(context.Context, string) ([]MotionRecord, error) {
	out := []MotionRecord{}
	for _, m := range s.motions {
		out = append(out, MotionRecord{Version: m.Version})
	}
	return out, nil
}

func (s *fakeAnimationStore) MotionVersion(_ context.Context, _ string, n int) (MotionRecord, error) {
	for _, m := range s.motions {
		if m.Version == n {
			return MotionRecord{Version: n, Doc: m}, nil
		}
	}
	return MotionRecord{}, domain.ErrNoVersion
}

func (s *fakeAnimationStore) ProductionVersions(context.Context, string) ([]AssetProductionRecord, error) {
	out := []AssetProductionRecord{}
	for _, p := range s.productions {
		out = append(out, AssetProductionRecord{Version: p.Version})
	}
	return out, nil
}

func (s *fakeAnimationStore) ProductionVersion(_ context.Context, _ string, n int) (AssetProductionRecord, error) {
	for _, p := range s.productions {
		if p.Version == n {
			return AssetProductionRecord{Version: n, Status: AssetProductionRowLocked, Doc: p}, nil
		}
	}
	return AssetProductionRecord{}, domain.ErrNoVersion
}

func (s *fakeAnimationStore) AnimationDraft(context.Context, string) (AnimationProductionRecord, error) {
	for _, r := range s.versions {
		if r.Status == AnimationRowDraft {
			return r, nil
		}
	}
	return AnimationProductionRecord{}, domain.ErrAnimationNoDraft
}

func (s *fakeAnimationStore) AnimationVersions(context.Context, string) ([]AnimationProductionRecord, error) {
	out := []AnimationProductionRecord{}
	for _, r := range s.versions {
		if r.Status == AnimationRowLocked {
			out = append(out, AnimationProductionRecord{Version: r.Version, Status: r.Status, Note: r.Note, LockedAt: r.LockedAt})
		}
	}
	return out, nil
}

func (s *fakeAnimationStore) AnimationVersion(_ context.Context, _ string, n int) (AnimationProductionRecord, error) {
	for _, r := range s.versions {
		if r.Version == n && r.Status == AnimationRowLocked {
			return r, nil
		}
	}
	return AnimationProductionRecord{}, domain.ErrNoVersion
}

func (s *fakeAnimationStore) ShotRows(_ context.Context, _ string, v int) ([]domain.ShotProduction, error) {
	return append([]domain.ShotProduction{}, s.shots[v]...), nil
}

func (s *fakeAnimationStore) InsertAnimationDraft(_ context.Context, rec AnimationProductionRecord, rows []domain.ShotProduction) error {
	for _, r := range s.versions {
		if r.Status == AnimationRowDraft || r.Version == rec.Version {
			return domain.ErrAnimationDraftExists
		}
	}
	s.versions = append(s.versions, rec)
	s.shots[rec.Version] = append([]domain.ShotProduction{}, rows...)
	return nil
}

func (s *fakeAnimationStore) draftIndex(version, revision int) int {
	for i, r := range s.versions {
		if r.Status == AnimationRowDraft && r.Version == version && r.Revision == revision {
			return i
		}
	}
	return -1
}

func (s *fakeAnimationStore) RefreshAnimationDraft(_ context.Context, rec AnimationProductionRecord, rows []domain.ShotProduction) error {
	i := s.draftIndex(rec.Version, rec.Revision)
	if i < 0 {
		return domain.ErrAnimationDraftChanged
	}
	rec.Revision++
	s.versions[i] = rec
	s.shots[rec.Version] = append([]domain.ShotProduction{}, rows...)
	return nil
}

func (s *fakeAnimationStore) SaveShotRow(_ context.Context, _ string, v int, row domain.ShotProduction) error {
	draft := false
	for _, r := range s.versions {
		if r.Version == v && r.Status == AnimationRowDraft {
			draft = true
		}
	}
	if !draft {
		return domain.ErrAnimationDraftChanged
	}
	for i, r := range s.shots[v] {
		if r.ShotID == row.ShotID {
			if r.Revision != row.Revision {
				return domain.ErrAnimationDraftChanged
			}
			row.Revision++
			s.shots[v][i] = row
			return nil
		}
	}
	return domain.ErrAnimationDraftChanged
}

func (s *fakeAnimationStore) LockAnimationDraft(_ context.Context, rec AnimationProductionRecord, revisions map[string]int) error {
	i := s.draftIndex(rec.Version, rec.Revision)
	if i < 0 {
		return domain.ErrAnimationDraftChanged
	}
	for _, r := range s.shots[rec.Version] {
		if revisions[r.ShotID] != r.Revision {
			return domain.ErrAnimationDraftChanged
		}
	}
	rec.Status, rec.Revision = AnimationRowLocked, rec.Revision+1
	s.versions[i] = rec
	return nil
}

func (s *fakeAnimationStore) AnimationBuilds(_ context.Context, _ string, nos []int) (map[int]domain.AnimationBuild, error) {
	out := map[int]domain.AnimationBuild{}
	for _, n := range nos {
		if b, ok := s.builds[n]; ok {
			out[n] = b
		}
	}
	return out, nil
}

func (s *fakeAnimationStore) FinishAnimationBuild(_ context.Context, _ string, n int, result domain.AnimationBuildResult) error {
	b, ok := s.builds[n]
	if !ok {
		return domain.ErrUnknownAnimationBuild
	}
	if !b.Unfinished() {
		return domain.ErrAnimationBuildFinished
	}
	b.Status, b.Error = result.Status, result.Error
	s.builds[n] = b
	s.finished[n] = result
	if !s.isDraft(b.Version) {
		return nil
	}
	for i, r := range s.shots[b.Version] {
		if r.ShotID != b.ShotID || r.BuildNo == nil || *r.BuildNo != n {
			continue
		}
		r.RenderStatus, r.Revision = result.Status, r.Revision+1
		if result.Status == domain.BuildReady {
			r.RenderHash, r.ShotVersion, r.RenderPath, r.PreviewPath = b.RenderHash, b.ShotVersion, result.VideoPath, result.PosterPath
			r.SourceProject, r.RenderedDurationSeconds, r.RenderError = result.SourcePath, result.DurationSeconds, ""
		} else {
			r.RenderError = result.Error
		}
		s.shots[b.Version][i] = r
	}
	return nil
}

func (s *fakeAnimationStore) StartAnimationBuild(_ context.Context, _ string, n int) error {
	b, ok := s.builds[n]
	if !ok {
		return domain.ErrUnknownAnimationBuild
	}
	if !b.Unfinished() {
		return domain.ErrAnimationBuildFinished
	}
	started := s.now
	b.Status, b.StartedAt = domain.BuildRunning, &started
	s.builds[n] = b
	if !s.isDraft(b.Version) {
		return nil
	}
	for i, r := range s.shots[b.Version] {
		if r.ShotID == b.ShotID && r.BuildNo != nil && *r.BuildNo == n {
			r.RenderStatus = domain.BuildRunning
			s.shots[b.Version][i] = r
		}
	}
	return nil
}

func (s *fakeAnimationStore) CancelAnimationBuild(ctx context.Context, _ string, n int, stop func(context.Context) error) error {
	b, ok := s.builds[n]
	if !ok {
		return domain.ErrUnknownAnimationBuild
	}
	if !b.Unfinished() {
		return domain.ErrAnimationBuildFinished
	}
	if err := stop(ctx); err != nil {
		return err
	}
	b.Status = domain.BuildCancelled
	s.builds[n] = b
	if !s.isDraft(b.Version) {
		return nil
	}
	for i, r := range s.shots[b.Version] {
		if r.ShotID == b.ShotID && r.BuildNo != nil && *r.BuildNo == n {
			r.RenderStatus, r.RenderError, r.Revision = domain.BuildCancelled, "", r.Revision+1
			s.shots[b.Version][i] = r
		}
	}
	return nil
}

func (s *fakeAnimationStore) isDraft(version int) bool {
	for _, r := range s.versions {
		if r.Version == version && r.Status == AnimationRowDraft {
			return true
		}
	}
	return false
}

func (s *fakeAnimationStore) InsertAnimationBuild(_ context.Context, _ string, version int, row domain.ShotProduction, renderHash string,
	plan func(buildNo, shotVersion int) (json.RawMessage, error)) (domain.AnimationBuild, error) {
	if !s.isDraft(version) {
		return domain.AnimationBuild{}, domain.ErrAnimationDraftChanged
	}
	buildNo, shotVersion := 1, 1
	for _, b := range s.builds {
		if b.BuildNo >= buildNo {
			buildNo = b.BuildNo + 1
		}
		if b.ShotID == row.ShotID && b.ShotVersion >= shotVersion {
			shotVersion = b.ShotVersion + 1
		}
	}
	for i, r := range s.shots[version] {
		if r.ShotID != row.ShotID {
			continue
		}
		if r.Revision != row.Revision {
			return domain.AnimationBuild{}, domain.ErrAnimationDraftChanged
		}
		request, err := plan(buildNo, shotVersion)
		if err != nil {
			return domain.AnimationBuild{}, err
		}
		n := buildNo
		r.BuildNo, r.RenderStatus, r.RenderError, r.Revision = &n, domain.BuildPending, "", r.Revision+1
		s.shots[version][i] = r
		b := domain.AnimationBuild{BuildNo: buildNo, Version: version, ShotID: row.ShotID, ShotVersion: shotVersion, RenderHash: renderHash,
			Request: request, Status: domain.BuildPending, UsedAssets: []domain.UsedAsset{}, RequestedAt: s.now}
		s.builds[buildNo] = b
		return b, nil
	}
	return domain.AnimationBuild{}, domain.ErrAnimationDraftChanged
}

func (s *fakeAnimationStore) ConceptVersion(_ context.Context, _ string, n int) (VersionRecord, error) {
	doc, ok := s.concepts[n]
	if !ok {
		return VersionRecord{}, domain.ErrNoVersion
	}
	raw, err := json.Marshal(doc)
	return VersionRecord{Version: n, Document: raw}, err
}

// fakeAnimationRendering serves the locked storyboard, answers every
// timeline-check with check (or checkErr), recording the requests, and records
// every stopped render (or refuses the stop with cancelErr).
type fakeAnimationRendering struct {
	storyboard domain.StoryboardDocument
	check      domain.ShotTimelineCheckResult
	checkErr   error
	checked    []domain.ShotTimelineCheckRequest
	cancelErr  error
	cancelled  []int
}

func (f *fakeAnimationRendering) StoryboardVersion(_ context.Context, _ string, n int) (StoryboardVersionRecord, error) {
	if n != f.storyboard.Version {
		return StoryboardVersionRecord{}, domain.ErrNoVersion
	}
	raw, err := json.Marshal(f.storyboard)
	return StoryboardVersionRecord{Version: n, Document: raw}, err
}

func (f *fakeAnimationRendering) CancelShotRender(_ context.Context, _ string, buildNo int) error {
	if f.cancelErr != nil {
		return f.cancelErr
	}
	f.cancelled = append(f.cancelled, buildNo)
	return nil
}

func (f *fakeAnimationRendering) ShotTimelineCheck(_ context.Context, _ string, req domain.ShotTimelineCheckRequest) (domain.ShotTimelineCheckResult, error) {
	f.checked = append(f.checked, req)
	return f.check, f.checkErr
}

// fakeShotRenders records every render_shot handed to the orchestrator, or refuses them with err.
type fakeShotRenders struct {
	err  error
	sent map[int]json.RawMessage
}

func (f *fakeShotRenders) RequestShotRender(_ context.Context, _ string, buildNo int, plan json.RawMessage) error {
	if f.err != nil {
		return f.err
	}
	f.sent[buildNo] = plan
	return nil
}

type fakeAnimationKits struct{ err error }

func (f fakeAnimationKits) KitOfProject(context.Context, string) (ReferenceKitResult, error) {
	return ReferenceKitResult{RefID: "ref-1", Kit: domain.ReferenceKit{Outline: 2}}, f.err
}

type fakeProjectSettings struct {
	settings domain.ProjectSettings
	err      error
}

func (f *fakeProjectSettings) ProjectSettings(context.Context, string) (domain.ProjectSettings, error) {
	return f.settings, f.err
}

type animationDeskFixture struct {
	desk      *AnimationProductionDesk
	store     *fakeAnimationStore
	settings  *fakeProjectSettings
	rendering *fakeAnimationRendering
	renders   *fakeShotRenders
}

// newAnimationDesk has asset-production v1 locked over motion-spec v2 (SH-001
// moves AST-A, SH-002 is static) and storyboard v3 (over visual concept v5), a
// picked kit and a 16:9 project at 1080p60.
func newAnimationDesk() animationDeskFixture {
	store := newFakeAnimationStore()
	store.motions = []domain.MotionSpec{{Version: 2, Shots: []domain.MotionShot{
		{ShotID: "SH-001", DurationSeconds: 5, Actions: []domain.MotionAction{
			{ActionID: "ACT-001", TargetAssetID: "AST-A", Type: "translate", StartTimeSeconds: 0, EndTimeSeconds: 3, Easing: "linear"}}},
		{ShotID: "SH-002", DurationSeconds: 2, IsStatic: true},
	}}}
	store.productions = []domain.AssetProduction{{Version: 1, SourceVersions: domain.AssetProductionSourceVersions{AssetManifest: 4, MotionSpec: 2, Storyboard: 3},
		Assets: []domain.ProductionAsset{{AssetID: "AST-A", Name: "AstA", Version: 1, FilePath: "asset-production/v1/AST-A.tsx", States: []string{"idle"}}}}}
	store.concepts[5] = domain.Document{ColorSystem: domain.ColorSystem{Background: "#0F1B3D",
		Palette: []domain.Swatch{{Token: "ink", Hex: "#FFFFFF"}, {Token: "deep", Hex: "#101010"}}, Contrast: domain.Contrast{TextToken: "ink"},
		Journey: []domain.JourneyStep{{BeatKeys: []string{"B2"}, BackgroundToken: "deep"}}},
		RepresentationRules: domain.DocumentRepresentation{Typography: domain.Typography{Labels: domain.Labels{MinPx: 28}}}}
	sb := domain.StoryboardDocument{Version: 3, SourceVersions: domain.StoryboardSourceVersions{VisualConcept: 5},
		Assets: []domain.DocumentAsset{{AssetID: "AST-A", Kind: domain.AssetKindCharacter, Views: []string{"front"}}},
		Shots: []domain.DocumentShot{
			{ShotID: "SH-001", BeatID: "B1", Composition: domain.ShotComposition{Subject: "AST-A", SubjectPosition: "lower_left", CameraView: domain.CameraWide},
				AssetRefs: []domain.AssetRef{{AssetID: "AST-A", State: "idle"}}, OnScreenText: []domain.ShotLabel{{Text: "Phi hành gia", Target: "AST-A", Style: "callout"}}},
			{ShotID: "SH-002", Composition: domain.ShotComposition{Subject: "AST-A", SubjectPosition: "center", CameraView: domain.CameraWide},
				AssetRefs: []domain.AssetRef{{AssetID: "AST-A"}}},
		}}
	settings := &fakeProjectSettings{settings: domain.ProjectSettings{RenderQuality: "1080p60", VideoOutputMode: domain.VideoOutputLong}}
	rendering := &fakeAnimationRendering{storyboard: sb, check: domain.ShotTimelineCheckResult{Errors: []domain.ShotTimelineIssue{}, PNGBase64: "iVBORw0KGgo="}}
	renders := &fakeShotRenders{sent: map[int]json.RawMessage{}}
	desk := NewAnimationProductionDesk(store, rendering, fakeAnimationKits{}, settings, renders)
	desk.now = func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) }
	store.now = desk.now()
	return animationDeskFixture{desk: desk, store: store, settings: settings, rendering: rendering, renders: renders}
}

func tracks(params map[string]any) *[]domain.TimelineTrack {
	return &[]domain.TimelineTrack{{ActionID: "ACT-001", Params: params}}
}

// renderAll gives every draft shot a ready render of what it is now, the way a
// render result would.
func (f animationDeskFixture) renderAll(t *testing.T, st *AnimationProductionState) {
	t.Helper()
	v := st.draft.Version
	for i, r := range f.store.shots[v] {
		r.RenderStatus, r.RenderHash, r.ShotVersion = domain.BuildReady, st.built.RenderHashes[r.ShotID], i+1
		r.RenderPath = "animation/v1/shots/" + r.ShotID + "_v1.mp4"
		r.PreviewPath = "animation/v1/shots/" + r.ShotID + "_v1.png"
		for _, sh := range st.built.sources.Motion.Shots {
			if sh.ShotID == r.ShotID {
				r.RenderedDurationSeconds = sh.DurationSeconds
			}
		}
		f.store.shots[v][i] = r
	}
}

func TestAnimationRefreshGate(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	f.store.productions = nil
	if _, err := f.desk.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimationInputsMissing) || !strings.Contains(err.Error(), "asset-production.json chưa chốt ở bước 15") {
		t.Errorf("no asset-production: %v", err)
	}
	st, err := f.desk.State(ctx, "p1")
	if err != nil || st.CanRun || st.Status != AnimationStatusEmpty || st.Inputs[0].State != AnimationInputMissing {
		t.Errorf("screen without asset-production: %+v %v", st, err)
	}

	f = newAnimationDesk()
	f.store.motions = append(f.store.motions, domain.MotionSpec{Version: 3})
	if _, err := f.desk.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimationChainOutdated) {
		t.Errorf("newer motion-spec: %v", err)
	}

	f = newAnimationDesk()
	f.settings.settings.VideoOutputMode = "short"
	if _, err := f.desk.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimationOutputMode) {
		t.Errorf("vertical video: %v", err)
	}

	f = newAnimationDesk()
	f.settings.settings.RenderQuality = "8k120"
	if _, err := f.desk.State(ctx, "p1"); !errors.Is(err, domain.ErrRenderSettingsUnknown) {
		t.Errorf("unknown quality: %v", err)
	}

	f = newAnimationDesk()
	f.settings.err = ErrOrchestratorFailed
	if _, err := f.desk.State(ctx, "p1"); !errors.Is(err, ErrOrchestratorFailed) {
		t.Errorf("orchestrator down: %v", err)
	}

	f = newAnimationDesk()
	f.desk.kits = fakeAnimationKits{err: ErrNoReferencePicked}
	if _, err := f.desk.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimationInputsMissing) || !strings.Contains(err.Error(), "kit tham chiếu") {
		t.Errorf("no kit: %v", err)
	}
}

func TestAnimationRefreshCreatesDraftWithOneRowPerShot(t *testing.T) {
	f := newAnimationDesk()
	st, err := f.desk.Refresh(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != AnimationStatusDraft || st.Version != 1 || len(st.Shots) != 2 || st.RenderSettings.Width != 1920 {
		t.Fatalf("draft: %+v", st)
	}
	refs := f.store.versions[0].InputRefs
	if refs.AssetProduction != 1 || refs.MotionSpec != 2 || refs.Storyboard != 3 || refs.AssetManifest != 4 || refs.KitHash == "" || refs.RenderSettings != "1080p60" {
		t.Errorf("input refs: %+v", refs)
	}
	if st.Shots[0].Status != domain.ShotNotStarted || st.Shots[1].Status != domain.ShotTimelineReady {
		t.Errorf("statuses: %s %s", st.Shots[0].Status, st.Shots[1].Status)
	}
}

func TestAnimationEditTimelineAndConfirm(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.desk.Confirm(ctx, "p1", "SH-001"); !errors.Is(err, domain.ErrTimelineIncomplete) {
		t.Errorf("confirm without parameters: %v", err)
	}
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center", "code": "x"})}); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("unknown key: %v", err)
	}
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-404", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center"})}); !errors.Is(err, domain.ErrUnknownAnimationShot) {
		t.Errorf("unknown shot: %v", err)
	}
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{}); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("empty edit: %v", err)
	}
	note := "chậm lại"
	st, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center"}), ReviewNote: &note})
	if err != nil {
		t.Fatal(err)
	}
	sh := st.Shots[0]
	if sh.Status != domain.ShotTimelineReady || sh.ReviewNote != note || strings.Join(sh.CreatorFields, ",") != "ACT-001.params,review_note" {
		t.Errorf("after edit: %+v", sh)
	}
	row := f.store.shots[1][0]
	if row.InputHash != st.built.InputHashes["SH-001"] || row.WrittenAt == nil {
		t.Errorf("an edited timeline takes the current input hash: %+v", row)
	}
	if _, err := f.desk.Confirm(ctx, "p1", "SH-001"); err != nil {
		t.Errorf("confirm: %v", err)
	}
}

func TestAnimationLockFreezesTheVersionAndUnlockCopiesItsShots(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	st, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center"})})
	if err != nil {
		t.Fatal(err)
	}
	var lockErr *domain.AnimationLockError
	if _, err := f.desk.Lock(ctx, "p1", ""); !errors.As(err, &lockErr) {
		t.Fatalf("unrendered shots block the lock: %v", err)
	}
	f.renderAll(t, st)
	st, err = f.desk.Lock(ctx, "p1", "bản đầu")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != AnimationStatusLocked || st.LockedVersion != 1 {
		t.Fatalf("locked: %+v", st)
	}
	doc, err := f.desk.Document(ctx, "p1", 0, false)
	if err != nil || doc.Status != domain.AnimationLocked || doc.Shots[0].RenderPath == "" {
		t.Fatalf("locked document: %+v %v", doc, err)
	}
	// A locked version cannot be edited: there is no draft to write to.
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "upper_left"})}); !errors.Is(err, domain.ErrAnimationLocked) {
		t.Errorf("edit of a locked version: %v", err)
	}
	if err := f.store.SaveShotRow(ctx, "p1", 1, f.store.shots[1][0]); !errors.Is(err, domain.ErrAnimationDraftChanged) {
		t.Errorf("the store refuses a row of a locked version: %v", err)
	}
	if _, err := f.desk.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimationLocked) {
		t.Errorf("refresh of a locked version: %v", err)
	}
	st, err = f.desk.Unlock(ctx, "p1")
	if err != nil || st.Status != AnimationStatusDraft || st.Version != 2 {
		t.Fatalf("unlock: %+v %v", st, err)
	}
	if got := f.store.shots[2][0]; got.RenderPath != "animation/v1/shots/SH-001_v1.mp4" || got.Timeline.Params("ACT-001") == nil {
		t.Errorf("unlock copies the shot rows: %+v", got)
	}
	if _, err := f.desk.Unlock(ctx, "p1"); !errors.Is(err, domain.ErrAnimationDraftExists) {
		t.Errorf("second unlock: %v", err)
	}
	if _, err := f.desk.Lock(ctx, "p1", ""); !errors.Is(err, domain.ErrNothingToLock) {
		t.Errorf("lock with no change: %v", err)
	}
}

func TestAnimationUnlockNeedsALockedVersion(t *testing.T) {
	f := newAnimationDesk()
	if _, err := f.desk.Unlock(context.Background(), "p1"); !errors.Is(err, domain.ErrAnimationNotLocked) {
		t.Errorf("unlock with nothing locked: %v", err)
	}
}

func TestAnimationEditRefusedWhileTheShotRenders(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	n := 3
	row := f.store.shots[1][0]
	row.BuildNo, row.RenderStatus = &n, domain.BuildRunning
	f.store.shots[1][0] = row
	f.store.builds[n] = domain.AnimationBuild{BuildNo: n, ShotID: "SH-001", Status: domain.BuildRunning, RequestedAt: f.desk.now().Add(-time.Minute)}
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center"})}); !errors.Is(err, domain.ErrAnimationBuildRunning) {
		t.Errorf("timeline edit while rendering: %v", err)
	}
	note := "ok"
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{ReviewNote: &note}); err != nil {
		t.Errorf("a note can be written while rendering: %v", err)
	}
	if _, err := f.desk.Refresh(ctx, "p1"); !errors.Is(err, domain.ErrAnimationBuildRunning) {
		t.Errorf("refresh while rendering: %v", err)
	}
	st, err := f.desk.State(ctx, "p1")
	if err != nil || st.Shots[0].Build == nil || st.Shots[0].Build.Status != domain.BuildRunning || st.Shots[0].Status != domain.ShotRendering {
		t.Fatalf("screen while rendering: %+v %v", st.Shots[0], err)
	}
	f.desk.now = func() time.Time { return time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC) }
	st, _ = f.desk.State(ctx, "p1")
	if st.Shots[0].Build.Status != domain.BuildFailed || st.Shots[0].Status != domain.ShotNeedsFix {
		t.Errorf("past the timeout the render shows failed: %+v", st.Shots[0])
	}
}

func TestAnimationBuildResultStoresRelativePaths(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	f.store.builds[4] = domain.AnimationBuild{BuildNo: 4, Status: domain.BuildPending}
	f.store.builds[5] = domain.AnimationBuild{BuildNo: 5, Status: domain.BuildPending}
	res := domain.AnimationBuildResult{Status: domain.BuildReady, VideoPath: "/shared/p1/animation/v1/shots/SH-001_v1.mp4",
		PosterPath: "/shared/p1/animation/v1/shots/SH-001_v1.png", SourcePath: "/shared/p1/animation/v1/shots/SH-001_v1.json", DurationSeconds: 5}
	if err := f.desk.BuildResult(ctx, "p1", 4, res); err != nil {
		t.Fatal(err)
	}
	if got := f.store.finished[4]; got.VideoPath != "animation/v1/shots/SH-001_v1.mp4" || got.SourcePath != "animation/v1/shots/SH-001_v1.json" || got.UsedAssets == nil {
		t.Errorf("stored: %+v", got)
	}
	if err := f.desk.BuildResult(ctx, "p1", 4, res); !errors.Is(err, domain.ErrAnimationBuildFinished) {
		t.Errorf("second result: %v", err)
	}
	if err := f.desk.BuildResult(ctx, "p1", 5, domain.AnimationBuildResult{Status: domain.BuildFailed}); err != nil || f.store.finished[5].Error != renderNoReason {
		t.Errorf("failed with no reason: %+v %v", f.store.finished[5], err)
	}
	if err := f.desk.BuildResult(ctx, "p1", 99, res); !errors.Is(err, domain.ErrUnknownAnimationBuild) {
		t.Errorf("unknown build: %v", err)
	}
	if err := f.desk.BuildResult(ctx, "p1", 4, domain.AnimationBuildResult{Status: domain.BuildReady}); !errors.Is(err, domain.ErrInvalidEdit) {
		t.Errorf("ready without files: %v", err)
	}
}

func TestAnimationInputsWithoutADocumentAreMissing(t *testing.T) {
	for _, withMotion := range []bool{false, true} {
		f := newAnimationDesk()
		f.store.productions = nil
		if !withMotion {
			f.store.motions = nil
		}
		st, err := f.desk.State(context.Background(), "p1")
		if err != nil {
			t.Fatal(err)
		}
		boxes := map[domain.AnimationInputName]AnimationInputView{}
		for _, in := range st.Inputs {
			boxes[in.Input] = in
		}
		for _, name := range []domain.AnimationInputName{domain.ANInputAssetProduction, domain.ANInputStoryboard} {
			if got := boxes[name]; got.State != AnimationInputMissing || got.Version != 0 {
				t.Errorf("motion=%v: %s is %s v%d, want missing v0", withMotion, name, got.State, got.Version)
			}
		}
		wantState, wantVersion := AnimationInputMissing, 0
		if withMotion {
			wantState, wantVersion = AnimationInputLocked, 2
		}
		if got := boxes[domain.ANInputMotionSpec]; got.State != wantState || got.Version != wantVersion {
			t.Errorf("motion=%v: motion_spec is %s v%d, want %s v%d", withMotion, got.State, got.Version, wantState, wantVersion)
		}
	}
}

func TestAnimationRefreshTakesStep13sParametersSoTheShotIsReady(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	step13 := map[string]any{"to_position": "center"}
	f.store.motions[0].Shots[0].Actions[0].Params = step13
	st, err := f.desk.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	row := f.store.shots[1][0]
	if row.Timeline.Params("ACT-001")["to_position"] != "center" || row.InputHash != st.built.InputHashes["SH-001"] || row.WrittenAt == nil {
		t.Fatalf("the row takes step 13's parameters and the current input hash: %+v", row)
	}
	for _, sh := range st.Shots {
		if sh.Status != domain.ShotTimelineReady {
			t.Errorf("%s: %s, want timeline_ready without an AI turn", sh.ShotID, sh.Status)
		}
		for _, c := range sh.Checks {
			if c.Level == domain.AnimationLevelError && c.Code != domain.ANNotRendered {
				t.Errorf("%s: unexpected error %s %s", sh.ShotID, c.Code, c.Text)
			}
		}
	}
	if st.Shots[0].ParamSources["ACT-001"] != TimelineSourceMotionSpec || st.Shots[0].ExtraPlacementsSource != "" {
		t.Errorf("sources: %+v %q", st.Shots[0].ParamSources, st.Shots[0].ExtraPlacementsSource)
	}
	if len(st.Shots[1].ParamSources) != 0 || st.Shots[1].ParamSources == nil {
		t.Errorf("a static shot has no parameter source: %+v", st.Shots[1].ParamSources)
	}

	// Step 13 writes new parameters: a refresh replaces them and keeps the shot ready.
	f.store.motions[0].Shots[0].Actions[0].Params = map[string]any{"to_position": "upper_right"}
	st, err = f.desk.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	row = f.store.shots[1][0]
	if row.Timeline.Params("ACT-001")["to_position"] != "upper_right" || row.InputHash != st.built.InputHashes["SH-001"] ||
		st.Shots[0].Status != domain.ShotTimelineReady {
		t.Errorf("after step 13 changed: %+v %s %+v", row, st.Shots[0].Status, st.Shots[0].Checks)
	}
}

func TestAnimationRefreshKeepsTheCreatorsParametersAndFlagsTheChange(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "upper_left"})}); err != nil {
		t.Fatal(err)
	}
	written := f.store.shots[1][0].InputHash
	f.store.motions[0].Shots[0].Actions[0].Params = map[string]any{"to_position": "center"}
	st, err := f.desk.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	row := f.store.shots[1][0]
	if row.Timeline.Params("ACT-001")["to_position"] != "upper_left" || row.InputHash != written {
		t.Errorf("the Creator's parameters and hash stay: %+v", row)
	}
	if st.Shots[0].ParamSources["ACT-001"] != TimelineSourceCreator {
		t.Errorf("source: %+v", st.Shots[0].ParamSources)
	}
	stale := false
	for _, c := range st.Shots[0].Checks {
		stale = stale || (c.Code == domain.ANTimelineStale && strings.Contains(c.Text, "action ở bước 13"))
	}
	if !stale {
		t.Errorf("a step 13 change over the Creator's parameters is flagged: %+v", st.Shots[0].Checks)
	}
}

func TestAnimationRefreshOfAnOldMotionSpecKeepsTheAIsParameters(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	ai := f.store.shots[1][0]
	ai.Timeline.Tracks = []domain.TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "upper_left"}}}
	ai.InputHash = "a.b.c"
	f.store.shots[1][0] = ai
	st, err := f.desk.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	row := f.store.shots[1][0]
	if row.Timeline.Params("ACT-001")["to_position"] != "upper_left" || row.InputHash != "a.b.c" {
		t.Errorf("an action without step 13 parameters leaves the row as it is: %+v", row)
	}
	if st.Shots[0].ParamSources["ACT-001"] != TimelineSourceAI {
		t.Errorf("source: %+v", st.Shots[0].ParamSources)
	}

	// The same motion-spec on a fresh draft: the shot waits for its AI turn.
	f = newAnimationDesk()
	st, err = f.desk.Refresh(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	missing := false
	for _, c := range st.Shots[0].Checks {
		missing = missing || c.Code == domain.ANParams
	}
	if st.Shots[0].Status != domain.ShotNotStarted || !missing || f.store.shots[1][0].InputHash != "" {
		t.Errorf("old motion-spec shot: %s %+v %+v", st.Shots[0].Status, st.Shots[0].Checks, f.store.shots[1][0])
	}
}

func TestWithMotionParamsReplacesTheAIsButNotTheCreatorsFields(t *testing.T) {
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	extra := []domain.ExtraPlacement{{AssetID: "AST-B", Position: "upper_right"}}
	sh := domain.MotionShot{ShotID: "SH-001", ExtraPlacements: extra, Actions: []domain.MotionAction{
		{ActionID: "ACT-001", Type: "translate", Params: map[string]any{"to_position": "center"}},
		{ActionID: "ACT-002", Type: "translate", Params: map[string]any{"to_position": "upper_left"}},
	}}
	row := domain.NewShotProduction("SH-001", 0)
	row.Timeline.Tracks = []domain.TimelineTrack{{ActionID: "ACT-001", Params: map[string]any{"to_position": "lower_right"}},
		{ActionID: "ACT-002", Params: map[string]any{"to_position": "full"}}}
	row.CreatorFields, row.InputHash = []string{"ACT-002.params"}, "old"

	got := withMotionParams(row, sh, "now", at)
	if got.Timeline.Params("ACT-001")["to_position"] != "center" || got.Timeline.Params("ACT-002")["to_position"] != "full" ||
		len(got.Timeline.ExtraPlacements) != 1 || got.InputHash != "old" || got.WrittenAt != nil {
		t.Errorf("the AI's track and the placements follow step 13, the Creator's track and the hash stay: %+v", got)
	}
	params, extraSource := timelineSources(got, sh)
	if params["ACT-001"] != TimelineSourceMotionSpec || params["ACT-002"] != TimelineSourceCreator || extraSource != TimelineSourceMotionSpec {
		t.Errorf("sources %+v %q", params, extraSource)
	}

	row.CreatorFields = []string{"extra_placements"}
	row.Timeline.ExtraPlacements = []domain.ExtraPlacement{{AssetID: "AST-B", Position: "lower_right"}}
	got = withMotionParams(row, sh, "now", at)
	if got.Timeline.ExtraPlacements[0].Position != "lower_right" || got.InputHash != "old" {
		t.Errorf("the Creator's placements stay and keep the row's hash: %+v", got)
	}
	if _, extraSource = timelineSources(got, sh); extraSource != TimelineSourceCreator {
		t.Errorf("extra placements source %q", extraSource)
	}

	row.CreatorFields = []string{"review_note"}
	got = withMotionParams(row, sh, "now", at)
	if got.InputHash != "now" || got.WrittenAt == nil || !got.WrittenAt.Equal(at) || len(got.Timeline.Tracks) != 2 {
		t.Errorf("a timeline wholly from step 13 is written against the current hash: %+v", got)
	}
	row.Timeline.ExtraPlacements = []domain.ExtraPlacement{{AssetID: "AST-B", Position: "lower_right"}}
	row.CreatorFields = nil
	if _, extraSource = timelineSources(row, sh); extraSource != TimelineSourceAI {
		t.Errorf("placements that differ from step 13's are the AI's: %q", extraSource)
	}
}
