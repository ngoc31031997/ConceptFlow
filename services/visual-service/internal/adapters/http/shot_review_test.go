package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeShotReview answers every call with err, or an empty draft state; it
// records the last call's arguments.
type fakeShotReview struct {
	err      error
	call     string
	shot     string
	issue    string
	decision string
	note     string
	revision *int
	input    domain.ShotIssueInput
	edit     domain.ShotIssueEdit
	ids      []string
	docN     int
	draft    bool
	doc      domain.ShotReview
}

func (f *fakeShotReview) st(call string, revision int) (*application.ShotReviewState, error) {
	f.call, f.revision = call, &revision
	if f.err != nil {
		return nil, f.err
	}
	return &application.ShotReviewState{Status: application.ShotReviewStatusDraft, Revision: revision}, nil
}
func (f *fakeShotReview) State(context.Context, string) (*application.ShotReviewState, error) {
	return f.st("state", 0)
}
func (f *fakeShotReview) Refresh(context.Context, string) (*application.ShotReviewState, error) {
	return f.st("refresh", 0)
}
func (f *fakeShotReview) SetDecision(_ context.Context, _, shot, decision, note string, rev int) (*application.ShotReviewState, error) {
	f.shot, f.decision, f.note = shot, decision, note
	return f.st("decision", rev)
}
func (f *fakeShotReview) Measure(_ context.Context, _, shot string, rev int) (*application.ShotReviewState, error) {
	f.shot = shot
	return f.st("measure", rev)
}
func (f *fakeShotReview) AddIssue(_ context.Context, _ string, in domain.ShotIssueInput, rev int) (*application.ShotReviewState, error) {
	f.input = in
	return f.st("add", rev)
}
func (f *fakeShotReview) EditIssue(_ context.Context, _, issue string, e domain.ShotIssueEdit, rev int) (*application.ShotReviewState, error) {
	f.issue, f.edit = issue, e
	return f.st("edit", rev)
}
func (f *fakeShotReview) CloseIssue(_ context.Context, _, issue, note string, rev int) (*application.ShotReviewState, error) {
	f.issue, f.note = issue, note
	return f.st("close", rev)
}
func (f *fakeShotReview) ReopenIssue(_ context.Context, _, issue, note string, rev int) (*application.ShotReviewState, error) {
	f.issue, f.note = issue, note
	return f.st("reopen", rev)
}
func (f *fakeShotReview) DeleteIssue(_ context.Context, _, issue string, rev *int) (*application.ShotReviewState, error) {
	f.issue = issue
	st, err := f.st("delete", 0)
	f.revision = rev
	return st, err
}
func (f *fakeShotReview) RequestFix(_ context.Context, _, shot string, ids []string, note string, rev int) (*application.ShotFixResult, error) {
	f.shot, f.ids, f.note = shot, ids, note
	st, err := f.st("fix", rev)
	if err != nil {
		return nil, err
	}
	return &application.ShotFixResult{State: st, Fix: application.ShotFix{Step: 16, ShotID: shot, Note: note}}, nil
}
func (f *fakeShotReview) Lock(_ context.Context, _, note string) (*application.ShotReviewState, error) {
	f.note = note
	return f.st("lock", 0)
}
func (f *fakeShotReview) Unlock(context.Context, string) (*application.ShotReviewState, error) {
	return f.st("unlock", 0)
}
func (f *fakeShotReview) Version(_ context.Context, _ string, n int) (application.ShotReviewVersionDetail, error) {
	return application.ShotReviewVersionDetail{Version: n}, f.err
}
func (f *fakeShotReview) Document(_ context.Context, _ string, n int, draft bool) (domain.ShotReview, error) {
	f.docN, f.draft = n, draft
	return f.doc, f.err
}

func (f *fakeShotReview) Review(_ context.Context, _, shot, note string) (*application.ShotReviewState, error) {
	return f.st("review "+shot+" "+note, 0)
}
func (f *fakeShotReview) SetModel(_ context.Context, _, model string) (*application.ShotReviewState, error) {
	return f.st("model "+model, 0)
}

func shotReviewServer(f *fakeShotReview) http.Handler {
	return NewRouter(nil).WithShotReview(f).Handler()
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestShotReviewRoutesReadTheirBodies(t *testing.T) {
	f := &fakeShotReview{}
	h := shotReviewServer(f)
	const base = "/v1/projects/p1/shot-review"
	for _, c := range []struct {
		method, path, body, call string
	}{
		{"GET", base + "/", "", "state"},
		{"POST", base + "/inputs/refresh", "", "refresh"},
		{"PUT", base + "/shots/SH-004/decision", `{"decision":"revise","note":"n","revision":3}`, "decision"},
		{"POST", base + "/shots/SH-004/measure", `{"revision":3}`, "measure"},
		{"POST", base + "/issues", `{"shot_id":"SH-004","severity":"minor","issue":"i","action":"a","revision":3}`, "add"},
		{"PUT", base + "/issues/SR-001", `{"action":"b","revision":3}`, "edit"},
		{"POST", base + "/issues/SR-001/close", `{"note":"n","revision":3}`, "close"},
		{"POST", base + "/issues/SR-001/reopen", `{"note":"n","revision":3}`, "reopen"},
		{"POST", base + "/shots/SH-004/fix", `{"issue_ids":["SR-001"],"note":"n","revision":3}`, "fix"},
		{"POST", base + "/lock", `{"note":"n"}`, "lock"},
		{"POST", base + "/unlock", "", "unlock"},
	} {
		rec := call(h, c.method, c.path, c.body)
		if rec.Code != http.StatusOK || f.call != c.call {
			t.Errorf("%s %s: %d %s (call %s)", c.method, c.path, rec.Code, rec.Body.String(), f.call)
		}
	}
	if f.ids[0] != "SR-001" || f.shot != "SH-004" || f.note != "n" {
		t.Errorf("fix args: %+v", f)
	}
	call(h, "PUT", base+"/issues/SR-001", `{"action":"b","revision":3}`)
	if f.edit.Action == nil || *f.edit.Action != "b" || f.edit.Severity != nil || *f.revision != 3 {
		t.Errorf("edit args: %+v", f.edit)
	}
	rec := call(h, "POST", base+"/shots/SH-004/fix", `{"issue_ids":["SR-001"],"note":"n","revision":3}`)
	var fix application.ShotFixResult
	if err := json.Unmarshal(rec.Body.Bytes(), &fix); err != nil || fix.Fix.Step != 16 || fix.State == nil {
		t.Errorf("fix answer: %s", rec.Body.String())
	}

	if rec := call(h, "DELETE", base+"/issues/SR-001", ""); rec.Code != 200 || f.revision != nil {
		t.Errorf("delete without a body: %d %v", rec.Code, f.revision)
	}
	if rec := call(h, "DELETE", base+"/issues/SR-001", `{"revision":4}`); rec.Code != 200 || f.revision == nil || *f.revision != 4 {
		t.Errorf("delete with a revision: %d", rec.Code)
	}
}

func TestShotReviewRoutesRefuseBadBodies(t *testing.T) {
	h := shotReviewServer(&fakeShotReview{})
	const base = "/v1/projects/p1/shot-review"
	for _, c := range []struct{ method, path, body string }{
		{"PUT", base + "/shots/SH-004/decision", `{"decision":"revise"}`},
		{"PUT", base + "/shots/SH-004/decision", `{"decision":"revise","revision":1,"extra":true}`},
		{"POST", base + "/issues", `{"shot_id":"SH-004","severity":"minor","issue":"i","action":"a","revision":1,"source":"machine"}`},
		{"POST", base + "/shots/SH-004/measure", ``},
		{"POST", base + "/shots/SH-004/fix", `not json`},
		{"DELETE", base + "/issues/SR-001", `{"rev":1}`},
		{"GET", base + "/versions/0", ``},
		{"GET", "/v1/projects/p1/documents/shot-review.json?version=x", ``},
		{"GET", "/internal/v1/visual/p1/shot-review?draft=true", ``},
	} {
		if rec := call(h, c.method, c.path, c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s %s: %d", c.method, c.path, c.body, rec.Code)
		}
	}
}

func TestShotReviewErrorCodes(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrShotReviewInputsMissing, 409, "inputs_missing"},
		{domain.ErrShotReviewLocked, 409, "review_locked"},
		{domain.ErrShotReviewNoDraft, 409, "review_no_draft"},
		{domain.ErrShotReviewDraftExists, 409, "review_draft_exists"},
		{domain.ErrShotReviewNotLocked, 409, "review_not_locked"},
		{domain.ErrShotReviewDraftChanged, 409, "draft_changed"},
		{&domain.ShotBlockingIssueError{ShotID: "SH-004", IssueIDs: []string{"SR-001"}}, 409, "shot_has_blocking_issue"},
		{domain.ErrShotIssueClosed, 409, "issue_closed"},
		{domain.ErrShotIssueOpen, 409, "issue_open"},
		{domain.ErrShotIssueHasHistory, 409, "issue_has_history"},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{&domain.UnitRunningError{Scope: "shot_review", Key: "SH-001", StartedAt: time.Now()}, 409, "unit_running"},
		{domain.ErrUnknownReviewShot, 404, ""},
		{domain.ErrUnknownShotIssue, 404, ""},
		{domain.ErrNoVersion, 404, ""},
		{domain.ErrInvalidEdit, 400, ""},
		{application.ErrRenderingFailed, 502, ""},
	} {
		h := shotReviewServer(&fakeShotReview{err: c.err})
		rec := call(h, "PUT", "/v1/projects/p1/shot-review/shots/SH-004/decision", `{"decision":"approve","note":"","revision":1}`)
		var body struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code || body.Error == "" {
			t.Errorf("%v: %d %s", c.err, rec.Code, rec.Body.String())
		}
	}
	h := shotReviewServer(&fakeShotReview{err: &domain.ShotReviewLockError{Blockers: []string{"SH-002 chưa có quyết định."}}})
	rec := call(h, "POST", "/v1/projects/p1/shot-review/lock", `{}`)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), `"code":"checks_failed"`) || !strings.Contains(rec.Body.String(), "SH-002 chưa có quyết định.") {
		t.Errorf("lock blockers: %d %s", rec.Code, rec.Body.String())
	}
}

func TestShotReviewExports(t *testing.T) {
	doc := domain.ShotReview{SchemaVersion: "1.0", DocumentID: "shot-review-v1", Status: domain.ShotReviewLocked, Version: 1,
		Issues: []domain.ShotIssue{{IssueID: "SR-001", ShotID: "SH-004", Severity: "minor", Issue: "Bị cắt, mép cuối", Action: "Lùi vào", Status: "fixing"}}}
	f := &fakeShotReview{doc: doc}
	h := shotReviewServer(f)
	rec := call(h, "GET", "/v1/projects/p1/documents/shot-review-log.csv?draft=true", "")
	want := "issue_id,shot_id,severity,issue,action,status\nSR-001,SH-004,minor,\"Bị cắt, mép cuối\",Lùi vào,fixing\n"
	if rec.Code != 200 || rec.Body.String() != want || !f.draft || !strings.Contains(rec.Header().Get("Content-Disposition"), "shot-review-log.csv") {
		t.Errorf("csv: %d %q", rec.Code, rec.Body.String())
	}
	rec = call(h, "GET", "/v1/projects/p1/documents/shot-review.json?version=2", "")
	if rec.Code != 200 || f.docN != 2 || f.draft || !strings.Contains(rec.Header().Get("Content-Disposition"), "shot-review.json") {
		t.Errorf("json export: %d", rec.Code)
	}
	rec = call(h, "GET", "/internal/v1/visual/p1/shot-review", "")
	var got domain.ShotReview
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.DocumentID != "shot-review-v1" || f.docN != 0 {
		t.Errorf("internal: %d %s", rec.Code, rec.Body.String())
	}
	f.err = domain.ErrNoVersion
	if rec := call(h, "GET", "/internal/v1/visual/p1/shot-review", ""); rec.Code != 404 {
		t.Errorf("not locked yet: %d", rec.Code)
	}
}

func TestShotReviewAIRoutes(t *testing.T) {
	f := &fakeShotReview{}
	h := shotReviewServer(f)
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPut, "/model", `{"model":""}`, http.StatusOK},
		{http.MethodPut, "/model", `{}`, http.StatusBadRequest},
		{http.MethodPut, "/model", `{"model":"a","x":1}`, http.StatusBadRequest},
		{http.MethodPost, "/shots/SH-001/review", `{"note":"n"}`, http.StatusOK},
		{http.MethodPost, "/shots/SH-001/review", `{"note":"n","x":1}`, http.StatusBadRequest},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, "/v1/projects/p1/shot-review"+c.path, strings.NewReader(c.body)))
		if rec.Code != c.status {
			t.Errorf("%s %s %s: %d %s", c.method, c.path, c.body, rec.Code, rec.Body)
		}
	}
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrShotReviewInputsOutdated, http.StatusConflict, `"inputs_outdated"`},
		{domain.ErrShotReviewChangedSincePreview, http.StatusConflict, `"draft_changed_since_preview"`},
		{context.Canceled, http.StatusConflict, `"run_cancelled"`},
		{domain.ErrUnreadableReply, http.StatusBadGateway, ""},
	} {
		rec := httptest.NewRecorder()
		shotReviewServer(&fakeShotReview{err: c.err}).ServeHTTP(rec,
			httptest.NewRequest(http.MethodPost, "/v1/projects/p1/shot-review/shots/SH-001/review", strings.NewReader(`{"note":""}`)))
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%v: %d %s", c.err, rec.Code, rec.Body)
		}
	}
}
