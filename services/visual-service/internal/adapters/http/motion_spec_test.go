package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeMotion answers every call with err, or an empty state; it records the last edit.
type fakeMotion struct {
	err   error
	edit  domain.ShotEdit
	shot  string
	beat  string
	note  string
	model string
	// external records whether the last GenerateBeat ran under an external-AI run.
	external bool
}

func (f *fakeMotion) st() (*application.MotionState, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &application.MotionState{Status: application.MotionStatusDraft}, nil
}
func (f *fakeMotion) State(context.Context, string) (*application.MotionState, error) { return f.st() }
func (f *fakeMotion) Impact(context.Context, string) (*application.MotionImpact, error) {
	return &application.MotionImpact{}, f.err
}
func (f *fakeMotion) Refresh(context.Context, string) (*application.MotionState, error) {
	return f.st()
}
func (f *fakeMotion) ConfirmBeat(context.Context, string, string) (*application.MotionState, error) {
	return f.st()
}
func (f *fakeMotion) UpdateShot(_ context.Context, _ string, shot string, e domain.ShotEdit) (*application.MotionState, error) {
	f.shot, f.edit = shot, e
	return f.st()
}
func (f *fakeMotion) Lock(context.Context, string, string) (*application.MotionState, error) {
	return f.st()
}
func (f *fakeMotion) Unlock(context.Context, string) (*application.MotionState, error) { return f.st() }
func (f *fakeMotion) Version(context.Context, string, int) (application.MotionVersionDetail, error) {
	return application.MotionVersionDetail{}, f.err
}
func (f *fakeMotion) Document(context.Context, string, int, bool) (domain.MotionSpec, error) {
	if f.err != nil {
		return domain.MotionSpec{}, f.err
	}
	return domain.NewMotionSpec("p1", 1), nil
}

func (f *fakeMotion) SetModel(_ context.Context, _ string, m string) (*application.MotionState, error) {
	f.model = m
	return f.st()
}
func (f *fakeMotion) GenerateBeat(ctx context.Context, _ string, beat, note string) (*application.MotionState, error) {
	f.beat, f.note, f.external = beat, note, application.UsingExternalAI(ctx)
	return f.st()
}

func (f *fakeMotion) FixShot(ctx context.Context, _ string, shot, note string) (*application.MotionState, error) {
	f.shot, f.note, f.external = shot, note, application.UsingExternalAI(ctx)
	return f.st()
}

func TestMotionShotFixPassesTheShotAndNote(t *testing.T) {
	f := &fakeMotion{}
	rec := motionCall(t, f, "POST", "/v1/projects/p1/motion-spec/shots/SH-004/fix", `{"note":"chậm hơn"}`)
	if rec.Code != 200 || f.shot != "SH-004" || f.note != "chậm hơn" {
		t.Fatalf("got %d %q %q", rec.Code, f.shot, f.note)
	}
	rec = motionCall(t, &fakeMotion{err: domain.ErrShotHasNoErrors}, "POST", "/v1/projects/p1/motion-spec/shots/SH-004/fix", `{"note":""}`)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "shot_has_no_errors") {
		t.Fatalf("a shot with nothing to fix: got %d %s", rec.Code, rec.Body.String())
	}
}

func motionCall(t *testing.T, f *fakeMotion, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewRouter(nil).WithMotionSpec(f).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestMotionRoutesAnswerCodedErrors(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{&domain.MotionInputsMissingError{Missing: []domain.MotionInputName{domain.MotionInputAssetManifest}}, 409, "inputs_missing"},
		{domain.ErrMotionLocked, 409, "motion_locked"},
		{domain.ErrMotionNoDraft, 409, "motion_no_draft"},
		{domain.ErrMotionDraftChanged, 409, "draft_changed"},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{domain.ErrInvalidEdit, 400, ""},
		{domain.ErrUnknownShot, 404, ""},
	}
	for _, c := range cases {
		rec := motionCall(t, &fakeMotion{err: c.err}, "POST", "/v1/projects/p1/motion-spec/inputs/refresh", "")
		var body codedError
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code {
			t.Fatalf("%v: want %d %q, got %d %s", c.err, c.status, c.code, rec.Code, rec.Body.String())
		}
	}
	rec := motionCall(t, &fakeMotion{err: &domain.MotionInputsMissingError{Missing: []domain.MotionInputName{domain.MotionInputAssetManifest}}}, "GET", "/v1/projects/p1/motion-spec/", "")
	if !strings.Contains(rec.Body.String(), "asset-manifest.json chưa chốt ở bước 12") {
		t.Fatalf("the message names the missing manifest: %s", rec.Body.String())
	}
}

func TestMotionLockRefusalListsBlockers(t *testing.T) {
	rec := motionCall(t, &fakeMotion{err: &domain.MotionLockError{Blockers: []string{"Còn 2 lỗi máy kiểm."}}}, "POST", "/v1/projects/p1/motion-spec/lock", `{"note":""}`)
	var body lockBlockersBody
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 409 || body.Code != "checks_failed" || len(body.Blockers) != 1 {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestMotionShotEditPassesTheFields(t *testing.T) {
	f := &fakeMotion{}
	rec := motionCall(t, f, "PUT", "/v1/projects/p1/motion-spec/shots/SH-001", `{"fields":{"duration_seconds":4.5}}`)
	if rec.Code != 200 || f.shot != "SH-001" || string(f.edit["duration_seconds"]) != "4.5" {
		t.Fatalf("got %d %s %+v", rec.Code, f.shot, f.edit)
	}
	if rec := motionCall(t, f, "PUT", "/v1/projects/p1/motion-spec/shots/SH-001", `{`); rec.Code != 400 {
		t.Fatalf("a broken body: want 400, got %d", rec.Code)
	}
}

func TestMotionExportIsADownload(t *testing.T) {
	rec := motionCall(t, &fakeMotion{}, "GET", "/v1/projects/p1/documents/motion-spec.json?draft=true", "")
	if rec.Code != 200 || rec.Header().Get("Content-Disposition") != `attachment; filename="motion-spec.json"` {
		t.Fatalf("got %d %v", rec.Code, rec.Header())
	}
	if rec := motionCall(t, &fakeMotion{err: domain.ErrNoVersion}, "GET", "/internal/v1/visual/p1/motion-spec", ""); rec.Code != 404 {
		t.Fatalf("no locked version: want 404, got %d", rec.Code)
	}
	if rec := motionCall(t, &fakeMotion{}, "GET", "/v1/projects/p1/documents/motion-spec.json?version=x", ""); rec.Code != 400 {
		t.Fatalf("a bad version: want 400, got %d", rec.Code)
	}
}

func TestMotionGenerateAndModelRoutes(t *testing.T) {
	f := &fakeMotion{}
	if rec := motionCall(t, f, "POST", "/v1/projects/p1/motion-spec/beats/b2/generate", `{"note":"chậm lại"}`); rec.Code != 200 || f.beat != "b2" || f.note != "chậm lại" {
		t.Fatalf("generate: %d %s %q", rec.Code, f.beat, f.note)
	}
	if rec := motionCall(t, f, "PUT", "/v1/projects/p1/motion-spec/model", `{"model":"ollama"}`); rec.Code != 200 || f.model != "ollama" {
		t.Fatalf("model: %d %q", rec.Code, f.model)
	}
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrMotionInputsOutdated, 409, "inputs_outdated"},
		{domain.ErrMotionShotChanged, 409, "shot_changed_since_preview"},
		{&domain.UnitRunningError{Scope: application.RunScopeMotion, Key: "b2"}, 409, "unit_running"},
		{domain.ErrUnknownMotionBeat, 404, ""},
		{domain.ErrUnreadableReply, 502, ""},
	}
	for _, c := range cases {
		rec := motionCall(t, &fakeMotion{err: c.err}, "POST", "/v1/projects/p1/motion-spec/beats/b2/generate", `{"note":""}`)
		var body codedError
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code {
			t.Errorf("%v: want %d %q, got %d %s", c.err, c.status, c.code, rec.Code, rec.Body.String())
		}
	}
}

func TestMotionGenerateServesThePromptToAnExternalAI(t *testing.T) {
	f := &fakeMotion{}
	h := NewRouter(nil).WithMotionSpec(f).Handler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/projects/p1/motion-spec/beats/b1/generate", strings.NewReader(`{"note":""}`))
	req.Header.Set(externalAIHeader, string(application.ExternalAIPrompt))
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !f.external {
		t.Fatalf("the generate route runs under the external-AI middleware: %d %v %s", rec.Code, f.external, rec.Body.String())
	}
}

func TestMotionShotEditPassesParamsAndExtraPlacements(t *testing.T) {
	f := &fakeMotion{}
	body := `{"fields":{"actions":[{"action_id":"ACT-001","target_asset_id":"AST-A","type":"translate","description":"đi","start_time_seconds":0,` +
		`"end_time_seconds":2,"easing":"linear","part":"","to_state":"","params":{"to_position":"center","arc":0}}],` +
		`"extra_placements":[{"asset_id":"AST-A","position":"center_left","angle":"","state":""}]}}`
	rec := motionCall(t, f, "PUT", "/v1/projects/p1/motion-spec/shots/SH-001", body)
	if rec.Code != 200 || !strings.Contains(string(f.edit["actions"]), `"params":{"to_position":"center","arc":0}`) ||
		string(f.edit["extra_placements"]) != `[{"asset_id":"AST-A","position":"center_left","angle":"","state":""}]` {
		t.Fatalf("the fields reach the desk as sent: %d %+v", rec.Code, f.edit)
	}
	shapeErr := fmt.Errorf("%w: extra_placements[0].angle \"back\" không phải góc của AST-A", domain.ErrInvalidEdit)
	rec = motionCall(t, &fakeMotion{err: shapeErr}, "PUT", "/v1/projects/p1/motion-spec/shots/SH-001", body)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "không phải góc của AST-A") {
		t.Fatalf("a shape error of params or extra placements is 400 with its reason: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMotionGenerateAnswers502WhenRenderingDrawsNoStill(t *testing.T) {
	err := fmt.Errorf("%w của SH-001: %v", application.ErrMotionStillFailed, application.ErrTimelineCheckFailed)
	rec := motionCall(t, &fakeMotion{err: err}, "POST", "/v1/projects/p1/motion-spec/beats/b1/generate", `{"note":""}`)
	if rec.Code != 502 || !strings.Contains(rec.Body.String(), "rendering không dựng được ảnh khung đầu hoặc khung cuối của SH-001") {
		t.Fatalf("no still is a clear 502: %d %s", rec.Code, rec.Body.String())
	}
	rec = motionCall(t, &fakeMotion{err: err}, "POST", "/v1/projects/p1/motion-spec/shots/SH-001/fix", `{"note":""}`)
	if rec.Code != 502 {
		t.Fatalf("no still in a shot fix is 502 too: %d %s", rec.Code, rec.Body.String())
	}
}
