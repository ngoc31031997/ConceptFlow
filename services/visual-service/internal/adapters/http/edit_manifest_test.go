package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeEdit answers every call with err, or a draft screen; it records the
// last call and its arguments.
type fakeEdit struct {
	err     error
	call    string
	args    string
	buildNo *int
	result  domain.EditBuildResult
	docN    int
	draft   bool
}

func (f *fakeEdit) st(call, args string) (*application.EditManifestState, error) {
	f.call, f.args = call, args
	if f.err != nil {
		return nil, f.err
	}
	return &application.EditManifestState{Status: application.EditStatusDraft}, nil
}
func (f *fakeEdit) State(context.Context, string) (*application.EditManifestState, error) {
	return f.st("state", "")
}
func (f *fakeEdit) Refresh(_ context.Context, _ string, keep bool) (*application.EditManifestState, error) {
	return f.st("refresh", fmt.Sprint(keep))
}
func (f *fakeEdit) SetTransition(_ context.Context, _, shot, kind string, d float64, rev int) (*application.EditManifestState, error) {
	return f.st("transition", fmt.Sprintf("%s %s %g %d", shot, kind, d, rev))
}
func (f *fakeEdit) ResetTransition(_ context.Context, _, shot string, rev int) (*application.EditManifestState, error) {
	return f.st("reset", fmt.Sprintf("%s %d", shot, rev))
}
func (f *fakeEdit) Narration(_ context.Context, _ string, force bool) (*application.EditManifestState, error) {
	return f.st("narration", fmt.Sprint(force))
}
func (f *fakeEdit) Build(_ context.Context, _, note string) (*application.EditManifestState, error) {
	return f.st("build", note)
}
func (f *fakeEdit) CancelBuild(_ context.Context, _ string, n int) (*application.EditManifestState, error) {
	return f.st("cancel", fmt.Sprint(n))
}
func (f *fakeEdit) BuildResult(_ context.Context, _ string, n int, r domain.EditBuildResult) error {
	f.call, f.args, f.result = "result", fmt.Sprint(n), r
	return f.err
}
func (f *fakeEdit) SetApproval(_ context.Context, _ string, n *int, note string) (*application.EditManifestState, error) {
	f.buildNo = n
	return f.st("approval", note)
}
func (f *fakeEdit) Lock(_ context.Context, _, note string) (*application.EditManifestState, error) {
	return f.st("lock", note)
}
func (f *fakeEdit) Unlock(context.Context, string) (*application.EditManifestState, error) {
	return f.st("unlock", "")
}
func (f *fakeEdit) Version(_ context.Context, _ string, n int) (application.EditVersionDetail, error) {
	f.call = "version"
	return application.EditVersionDetail{Version: n}, f.err
}
func (f *fakeEdit) Document(_ context.Context, _ string, n int, draft bool) (domain.EditManifest, error) {
	f.call, f.docN, f.draft = "document", n, draft
	return domain.EditManifest{SchemaVersion: "1.0", Version: 1}, f.err
}

func editServer(f *fakeEdit) http.Handler { return NewRouter(nil).WithEditManifest(f).Handler() }

func TestEditRoutesReadTheirBodies(t *testing.T) {
	const base = "/v1/projects/p1/edit-manifest"
	for _, c := range []struct {
		method, path, body, call, args string
	}{
		{"GET", base + "/", "", "state", ""},
		{"POST", base + "/inputs/refresh", "", "refresh", "true"},
		{"POST", base + "/inputs/refresh", `{"keep_transitions":false}`, "refresh", "false"},
		{"PUT", base + "/clips/SH-001/transition", `{"type":"dissolve","duration_seconds":1.5,"revision":2}`, "transition", "SH-001 dissolve 1.5 2"},
		{"POST", base + "/clips/SH-001/transition/reset", `{"revision":2}`, "reset", "SH-001 2"},
		{"POST", base + "/narration", `{"force":true}`, "narration", "true"},
		{"POST", base + "/narration", "", "narration", "false"},
		{"POST", base + "/build", `{"note":"n"}`, "build", "n"},
		{"POST", base + "/builds/3/cancel", "", "cancel", "3"},
		{"PUT", base + "/approval", `{"build_no":3,"note":"ok"}`, "approval", "ok"},
		{"POST", base + "/lock", `{"note":"x"}`, "lock", "x"},
		{"POST", base + "/unlock", "", "unlock", ""},
	} {
		f := &fakeEdit{}
		rec := call(editServer(f), c.method, c.path, c.body)
		if rec.Code != http.StatusOK || f.call != c.call || f.args != c.args {
			t.Errorf("%s %s: %d call %q args %q", c.method, c.path, rec.Code, f.call, f.args)
		}
	}
	f := &fakeEdit{}
	if rec := call(editServer(f), "PUT", base+"/approval", `{"build_no":null}`); rec.Code != http.StatusOK || f.buildNo != nil || f.call != "approval" {
		t.Errorf("withdraw approval: %d %+v", rec.Code, f)
	}
	f = &fakeEdit{}
	if rec := call(editServer(f), "PUT", base+"/approval", `{"build_no":4}`); rec.Code != http.StatusOK || f.buildNo == nil || *f.buildNo != 4 {
		t.Errorf("approve b4: %d %+v", rec.Code, f)
	}
}

func TestEditRoutesRefuseBadBodies(t *testing.T) {
	const base = "/v1/projects/p1/edit-manifest"
	for _, c := range []struct{ method, path, body string }{
		{"PUT", base + "/clips/SH-001/transition", `{"type":"cut","duration_seconds":0}`},
		{"PUT", base + "/clips/SH-001/transition", `{"type":"cut","revision":1}`},
		{"PUT", base + "/clips/SH-001/transition", `{"type":"cut","duration_seconds":0,"revision":1,"x":1}`},
		{"POST", base + "/clips/SH-001/transition/reset", `{}`},
		{"POST", base + "/inputs/refresh", `{"keep":true}`},
		{"PUT", base + "/approval", `{"note":"x"}`},
		{"PUT", base + "/approval", `{"build_no":"3"}`},
		{"PUT", base + "/approval", `{"build_no":0}`},
		{"POST", base + "/builds/x/cancel", ""},
		{"GET", base + "/versions/0", ""},
		{"POST", "/internal/v1/visual/p1/edit/builds/3/result", `{"status":"ready","extra":1}`},
		{"POST", "/internal/v1/visual/p1/edit/builds/0/result", `{"status":"failed"}`},
		{"GET", "/internal/v1/visual/p1/edit-manifest?draft=true", ""},
		{"GET", "/v1/projects/p1/documents/edit-manifest.json?version=x", ""},
	} {
		f := &fakeEdit{}
		if rec := call(editServer(f), c.method, c.path, c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s %s: want 400, got %d %s", c.method, c.path, c.body, rec.Code, rec.Body)
		}
	}
}

func TestEditBuildResultRouteAnswers204AndPassesTheResult(t *testing.T) {
	f := &fakeEdit{}
	body := `{"status":"ready","video_path":"/shared/p1/edit/v1/b3/picture-lock-v1.mp4","voice_path":"/shared/p1/edit/v1/b3/voiceover-v1.wav",
		"project_path":"/shared/p1/edit/v1/b3/edit-project/","duration_seconds":12,"error":""}`
	rec := call(editServer(f), "POST", "/internal/v1/visual/p1/edit/builds/3/result", body)
	if rec.Code != http.StatusNoContent || f.args != "3" || f.result.ProjectPath != "/shared/p1/edit/v1/b3/edit-project/" {
		t.Fatalf("result: %d %+v", rec.Code, f)
	}
	for err, want := range map[error]int{
		domain.ErrEditBuildFinished:                    http.StatusConflict,
		domain.ErrUnknownEditBuild:                     http.StatusNotFound,
		fmt.Errorf("%w: thiếu", domain.ErrInvalidEdit): http.StatusBadRequest,
	} {
		f := &fakeEdit{err: err}
		if rec := call(editServer(f), "POST", "/internal/v1/visual/p1/edit/builds/3/result", `{"status":"failed","error":"x"}`); rec.Code != want {
			t.Errorf("%v: want %d, got %d", err, want, rec.Code)
		}
	}
}

func TestEditErrorsMapToTheContract(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrEditInputsMissing, 409, "inputs_missing"},
		{domain.ErrEditLocked, 409, "edit_locked"},
		{domain.ErrEditNoDraft, 409, "edit_no_draft"},
		{domain.ErrEditDraftExists, 409, "edit_draft_exists"},
		{domain.ErrEditNotLocked, 409, "edit_not_locked"},
		{domain.ErrEditBuildRunning, 409, "build_running"},
		{domain.ErrEditBuildFinished, 409, "build_finished"},
		{domain.ErrEditBuildNotCurrent, 409, "build_not_current"},
		{domain.ErrEditDraftChanged, 409, "draft_changed"},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{domain.ErrUnknownEditClip, 404, ""},
		{domain.ErrNoVersion, 404, ""},
		{domain.ErrVoiceNotConfigured, 503, ""},
		{domain.ErrVoiceFailed, 502, ""},
		{fmt.Errorf("%w: down", domain.ErrEditBuildRequestFailed), 502, ""},
		{fmt.Errorf("%w: down", application.ErrAuthoringFailed), 502, ""},
		{fmt.Errorf("%w: x", domain.ErrInvalidEdit), 400, ""},
	} {
		f := &fakeEdit{err: c.err}
		rec := call(editServer(f), "GET", "/v1/projects/p1/edit-manifest/", "")
		var body codedError
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code {
			t.Errorf("%v: want %d %q, got %d %q", c.err, c.status, c.code, rec.Code, body.Code)
		}
	}

	f := &fakeEdit{err: &domain.EditBuildChecksError{Checks: []domain.EditCheck{{Code: domain.EDNotApproved, Level: domain.EditLevelError, Text: "SH-002 chưa được duyệt"}}}}
	rec := call(editServer(f), "POST", "/v1/projects/p1/edit-manifest/build", "")
	var build buildChecksBody
	_ = json.Unmarshal(rec.Body.Bytes(), &build)
	if rec.Code != 409 || build.Code != "checks_failed" || len(build.Checks) != 1 || build.Checks[0].Code != domain.EDNotApproved {
		t.Errorf("build refused by the checks: %d %s", rec.Code, rec.Body)
	}
	f = &fakeEdit{err: &domain.EditLockError{Blockers: []string{"Còn 1 lỗi máy kiểm."}}}
	rec = call(editServer(f), "POST", "/v1/projects/p1/edit-manifest/lock", "")
	var lock lockBlockersBody
	_ = json.Unmarshal(rec.Body.Bytes(), &lock)
	if rec.Code != 409 || lock.Code != "checks_failed" || len(lock.Blockers) != 1 {
		t.Errorf("lock refused: %d %s", rec.Code, rec.Body)
	}
}

func TestEditDocumentRoutes(t *testing.T) {
	f := &fakeEdit{}
	rec := call(editServer(f), "GET", "/v1/projects/p1/documents/edit-manifest.json?draft=true", "")
	if rec.Code != 200 || !f.draft || !strings.Contains(rec.Header().Get("Content-Disposition"), "edit-manifest.json") {
		t.Errorf("export draft: %d %+v %v", rec.Code, f, rec.Header())
	}
	f = &fakeEdit{}
	rec = call(editServer(f), "GET", "/internal/v1/visual/p1/edit-manifest?version=2", "")
	if rec.Code != 200 || f.docN != 2 || f.draft {
		t.Errorf("internal version: %d %+v", rec.Code, f)
	}
	f = &fakeEdit{err: domain.ErrNoVersion}
	if rec := call(editServer(f), "GET", "/internal/v1/visual/p1/edit-manifest", ""); rec.Code != 404 {
		t.Errorf("not locked yet: %d", rec.Code)
	}
	f = &fakeEdit{}
	if rec := call(editServer(f), "GET", "/v1/projects/p1/edit-manifest/versions/2", ""); rec.Code != 200 || f.call != "version" {
		t.Errorf("version: %d %+v", rec.Code, f)
	}
}
