package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeAnimation answers every call with err, or an empty draft state; it records the last call's arguments.
type fakeAnimation struct {
	err    error
	shot   string
	edit   application.TimelineEdit
	note   string
	docN   int
	draft  bool
	build  int
	result domain.AnimationBuildResult
	doc    domain.AnimationProduction
	model  string
	shots  []string
}

func (f *fakeAnimation) st() (*application.AnimationProductionState, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &application.AnimationProductionState{Status: application.AnimationStatusDraft}, nil
}
func (f *fakeAnimation) State(context.Context, string) (*application.AnimationProductionState, error) {
	return f.st()
}
func (f *fakeAnimation) Refresh(context.Context, string) (*application.AnimationProductionState, error) {
	return f.st()
}
func (f *fakeAnimation) EditTimeline(_ context.Context, _ string, shot string, edit application.TimelineEdit) (*application.AnimationProductionState, error) {
	f.shot, f.edit = shot, edit
	return f.st()
}
func (f *fakeAnimation) Confirm(_ context.Context, _ string, shot string) (*application.AnimationProductionState, error) {
	f.shot = shot
	return f.st()
}
func (f *fakeAnimation) Lock(_ context.Context, _ string, note string) (*application.AnimationProductionState, error) {
	f.note = note
	return f.st()
}
func (f *fakeAnimation) Unlock(context.Context, string) (*application.AnimationProductionState, error) {
	return f.st()
}
func (f *fakeAnimation) Version(_ context.Context, _ string, n int) (application.AnimationVersionDetail, error) {
	return application.AnimationVersionDetail{Version: n}, f.err
}
func (f *fakeAnimation) Document(_ context.Context, _ string, n int, draft bool) (domain.AnimationProduction, error) {
	f.docN, f.draft = n, draft
	return f.doc, f.err
}
func (f *fakeAnimation) BuildResult(_ context.Context, _ string, n int, r domain.AnimationBuildResult) error {
	f.build, f.result = n, r
	return f.err
}

func (f *fakeAnimation) Generate(_ context.Context, _ string, shot, note string) (*application.AnimationProductionState, error) {
	f.shot, f.note = shot, note
	return f.st()
}
func (f *fakeAnimation) SetModel(_ context.Context, _ string, model string) (*application.AnimationProductionState, error) {
	f.model = model
	return f.st()
}

func (f *fakeAnimation) Render(_ context.Context, _ string, shot string) (*application.AnimationProductionState, error) {
	f.shot = shot
	return f.st()
}
func (f *fakeAnimation) RenderShots(_ context.Context, _ string, shots []string) (*application.AnimationRenderState, error) {
	f.shots = shots
	st, err := f.st()
	if err != nil {
		return nil, err
	}
	return &application.AnimationRenderState{AnimationProductionState: st, Skipped: []application.RenderSkip{{ShotID: "SH-002", Code: "build_running"}}}, nil
}

func (f *fakeAnimation) CancelRender(_ context.Context, _ string, n int) (*application.AnimationProductionState, error) {
	f.build = n
	return f.st()
}

func animationRouter(f *fakeAnimation) *Router {
	return NewRouter(nil).WithAnimationProduction(f)
}

func TestAnimationTimelineRouteReadsFieldsStrictly(t *testing.T) {
	f := &fakeAnimation{}
	h := animationRouter(f).Handler()
	w := httptest.NewRecorder()
	body := `{"fields":{"tracks":[{"action_id":"ACT-001","params":{"to_position":"center"}}],"review_note":"ok"}}`
	h.ServeHTTP(w, httptest.NewRequest("PUT", "/v1/projects/p1/animation-production/shots/SH-001/timeline", strings.NewReader(body)))
	if w.Code != 200 || f.shot != "SH-001" || f.edit.Tracks == nil || (*f.edit.Tracks)[0].Params["to_position"] != "center" || *f.edit.ReviewNote != "ok" || f.edit.ExtraPlacements != nil {
		t.Fatalf("got %d %+v", w.Code, f.edit)
	}
	for _, bad := range []string{
		`{"fields":{"tracks":[{"action_id":"ACT-001","params":{},"code":"x"}]}}`,
		`{"fields":{"svg":"<svg/>"}}`,
		`{"tracks":[]}`,
		`not json`,
	} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("PUT", "/v1/projects/p1/animation-production/shots/SH-001/timeline", strings.NewReader(bad)))
		if w.Code != 400 {
			t.Errorf("%s: want 400, got %d", bad, w.Code)
		}
	}
}

func TestAnimationErrorCodes(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{&domain.AnimationInputsMissingError{Missing: []domain.AnimationInputName{domain.ANInputAssetProduction}}, 409, "inputs_missing"},
		{domain.ErrAnimationChainOutdated, 409, "chain_outdated"},
		{domain.ErrAnimationOutputMode, 409, "output_mode_unsupported"},
		{domain.ErrAnimationLocked, 409, "animation_locked"},
		{domain.ErrAnimationNoDraft, 409, "animation_no_draft"},
		{domain.ErrAnimationDraftExists, 409, "animation_draft_exists"},
		{domain.ErrAnimationNotLocked, 409, "animation_not_locked"},
		{domain.ErrAnimationDraftChanged, 409, "draft_changed"},
		{domain.ErrTimelineIncomplete, 409, "timeline_incomplete"},
		{domain.ErrAnimationBuildRunning, 409, "build_running"},
		{domain.ErrAnimationInputsOutdated, 409, "inputs_outdated"},
		{domain.ErrAnimationShotChangedSincePreview, 409, "shot_changed_since_preview"},
		{domain.ErrAnimationShotHasNoErrors, 409, "shot_has_no_errors"},
		{&domain.UnitRunningError{Scope: application.RunScopeAnimation, Key: "SH-001"}, 409, "unit_running"},
		{context.Canceled, 409, "run_cancelled"},
		{domain.ErrUnreadableReply, 502, ""},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{domain.ErrUnknownAnimationShot, 404, ""},
		{domain.ErrRenderSettingsUnknown, 502, ""},
		{application.ErrOrchestratorFailed, 502, ""},
		{application.ErrRenderingFailed, 502, ""},
		{domain.ErrInvalidEdit, 400, ""},
		{domain.ErrShotRenderRequestFailed, 502, ""},
		{domain.ErrShotStillFailed, 502, ""},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		animationRouter(&fakeAnimation{err: c.err}).Handler().ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/inputs/refresh", nil))
		var body codedError
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != c.status || body.Code != c.code {
			t.Errorf("%v: want %d %q, got %d %q", c.err, c.status, c.code, w.Code, body.Code)
		}
	}
	w := httptest.NewRecorder()
	animationRouter(&fakeAnimation{err: &domain.AnimationLockError{Blockers: []string{"Còn 1 lỗi máy kiểm."}}}).Handler().
		ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/lock", strings.NewReader(`{"note":"x"}`)))
	var blocked lockBlockersBody
	_ = json.Unmarshal(w.Body.Bytes(), &blocked)
	if w.Code != 409 || blocked.Code != "checks_failed" || len(blocked.Blockers) != 1 {
		t.Errorf("lock blockers: %d %+v", w.Code, blocked)
	}
}

func TestAnimationExportsJSONAndCreatorCSV(t *testing.T) {
	f := &fakeAnimation{doc: domain.AnimationProduction{DocumentID: "animation-production-v2", Shots: []domain.AnimationShot{
		{ShotID: "SH-001", AssetIDs: []string{"AST-A", "AST-B"}, RenderPath: "animation/v2/shots/SH-001_v3.mp4", Status: domain.ShotReadyForReview, ReviewNote: "chậm, rõ"},
	}}}
	h := animationRouter(f).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/projects/p1/documents/shot-status.csv?version=2", nil))
	want := "shot_id,asset_ids,render_path,status,review_note\nSH-001,AST-A;AST-B,animation/v2/shots/SH-001_v3.mp4,ready_for_review,\"chậm, rõ\"\n"
	if w.Code != 200 || w.Body.String() != want || f.docN != 2 || !strings.Contains(w.Header().Get("Content-Disposition"), "shot-status.csv") {
		t.Errorf("csv: %d %q", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/projects/p1/documents/animation-production.json?draft=true", nil))
	if w.Code != 200 || !f.draft || !strings.Contains(w.Body.String(), "animation-production-v2") {
		t.Errorf("json: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/internal/v1/visual/p1/animation-production?draft=true", nil))
	if w.Code != 400 {
		t.Errorf("the internal route serves only locked versions: %d", w.Code)
	}
	w = httptest.NewRecorder()
	animationRouter(&fakeAnimation{err: domain.ErrNoVersion}).Handler().ServeHTTP(w, httptest.NewRequest("GET", "/internal/v1/visual/p1/animation-production", nil))
	if w.Code != 404 {
		t.Errorf("nothing locked: want 404, got %d", w.Code)
	}
}

func TestAnimationBuildResultRoute(t *testing.T) {
	f := &fakeAnimation{}
	h := animationRouter(f).Handler()
	w := httptest.NewRecorder()
	body := `{"status":"ready","video_path":"/shared/p1/animation/v1/shots/SH-001_v1.mp4","duration_seconds":5,"used_assets":[{"asset_id":"AST-A","version":1}]}`
	h.ServeHTTP(w, httptest.NewRequest("POST", "/internal/v1/visual/p1/animation/builds/12/result", strings.NewReader(body)))
	if w.Code != 204 || f.build != 12 || f.result.UsedAssets[0].AssetID != "AST-A" {
		t.Errorf("result: %d %+v", w.Code, f.result)
	}
	for err, status := range map[error]int{domain.ErrUnknownAnimationBuild: 404, domain.ErrAnimationBuildFinished: 409, domain.ErrInvalidEdit: 400} {
		w = httptest.NewRecorder()
		animationRouter(&fakeAnimation{err: err}).Handler().ServeHTTP(w, httptest.NewRequest("POST", "/internal/v1/visual/p1/animation/builds/12/result", strings.NewReader(body)))
		if w.Code != status {
			t.Errorf("%v: want %d, got %d", err, status, w.Code)
		}
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/internal/v1/visual/p1/animation/builds/x/result", strings.NewReader(body)))
	if w.Code != 400 {
		t.Errorf("bad build number: %d", w.Code)
	}
}

func TestAnimationGenerateAndModelRoutes(t *testing.T) {
	f := &fakeAnimation{}
	h := animationRouter(f).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/shots/SH-002/generate", strings.NewReader(`{"note":"chậm lại"}`)))
	if w.Code != 200 || f.shot != "SH-002" || f.note != "chậm lại" {
		t.Fatalf("generate: %d %q %q", w.Code, f.shot, f.note)
	}
	w = httptest.NewRecorder()
	animationRouter(&fakeAnimation{err: domain.ErrAnimationShotHasNoErrors}).Handler().ServeHTTP(w,
		httptest.NewRequest("POST", "/v1/projects/p1/animation-production/shots/SH-002/generate", strings.NewReader(`{"note":""}`)))
	var refused codedError
	_ = json.Unmarshal(w.Body.Bytes(), &refused)
	if w.Code != 409 || refused.Code != "shot_has_no_errors" {
		t.Errorf("a shot with every parameter and no error: %d %+v", w.Code, refused)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("PUT", "/v1/projects/p1/animation-production/model", strings.NewReader(`{"model":"ollama"}`)))
	if w.Code != 200 || f.model != "ollama" {
		t.Fatalf("model: %d %q", w.Code, f.model)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("PUT", "/v1/projects/p1/animation-production/model", strings.NewReader(`not json`)))
	if w.Code != 400 {
		t.Errorf("bad model body: %d", w.Code)
	}
}

func TestAnimationRenderRoutes(t *testing.T) {
	f := &fakeAnimation{}
	h := animationRouter(f).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/shots/SH-003/render", nil))
	if w.Code != 200 || f.shot != "SH-003" {
		t.Fatalf("render one shot: %d %q", w.Code, f.shot)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/render", strings.NewReader(`{"shots":["SH-001","SH-002"]}`)))
	var body struct {
		Status  string                   `json:"status"`
		Skipped []application.RenderSkip `json:"skipped"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 200 || strings.Join(f.shots, ",") != "SH-001,SH-002" || body.Status != application.AnimationStatusDraft || len(body.Skipped) != 1 {
		t.Fatalf("render shots: %d %s", w.Code, w.Body.String())
	}
	for _, bad := range []string{`{"shots":["SH-001"],"all":true}`, `not json`, `{"shots":"SH-001"}`} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/render", strings.NewReader(bad)))
		if w.Code != 400 {
			t.Errorf("%s: want 400, got %d", bad, w.Code)
		}
	}
	w = httptest.NewRecorder()
	blocked := &domain.ShotRenderChecksError{ShotID: "SH-001", Checks: []domain.AnimationCheck{{Code: domain.ANOverlap, Level: domain.AnimationLevelError, ShotID: "SH-001"}}}
	animationRouter(&fakeAnimation{err: blocked}).Handler().ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/shots/SH-001/render", nil))
	var refused renderChecksBody
	_ = json.Unmarshal(w.Body.Bytes(), &refused)
	if w.Code != 409 || refused.Code != "checks_failed" || len(refused.Checks) != 1 || refused.Checks[0].Code != domain.ANOverlap {
		t.Errorf("render refused by checks: %d %s", w.Code, w.Body.String())
	}
}

func TestAnimationCancelRenderRoute(t *testing.T) {
	f := &fakeAnimation{}
	h := animationRouter(f).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/builds/7/cancel", nil))
	if w.Code != 200 || f.build != 7 {
		t.Fatalf("cancel render 7: %d %d", w.Code, f.build)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/builds/x/cancel", nil))
	if w.Code != 400 {
		t.Errorf("a build number that is not a number: want 400, got %d", w.Code)
	}
	for _, c := range []struct {
		err  error
		code int
	}{{domain.ErrAnimationBuildFinished, 409}, {domain.ErrUnknownAnimationBuild, 404}} {
		f.err = c.err
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/projects/p1/animation-production/builds/7/cancel", nil))
		if w.Code != c.code {
			t.Errorf("%v: want %d, got %d", c.err, c.code, w.Code)
		}
	}
}

func TestAnimationUnknownProjectAnswers404(t *testing.T) {
	w := httptest.NewRecorder()
	writeAnimation(w, nil, application.ErrProjectNotFound)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404: %s", w.Code, w.Body)
	}
}

func TestAnimationShotViewNamesWhereTheTimelineComesFrom(t *testing.T) {
	v := application.AnimationShotView{AnimationShot: domain.AnimationShot{ShotID: "SH-001"},
		ParamSources:          map[string]string{"ACT-001": application.TimelineSourceMotionSpec, "ACT-002": application.TimelineSourceCreator},
		ExtraPlacementsSource: application.TimelineSourceAI}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		ShotID                string            `json:"shot_id"`
		ParamSources          map[string]string `json:"param_sources"`
		ExtraPlacementsSource *string           `json:"extra_placements_source"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if body.ShotID != "SH-001" || body.ParamSources["ACT-001"] != "motion_spec" || body.ParamSources["ACT-002"] != "creator" ||
		body.ExtraPlacementsSource == nil || *body.ExtraPlacementsSource != "ai" {
		t.Errorf("shot view JSON %s", raw)
	}
}
