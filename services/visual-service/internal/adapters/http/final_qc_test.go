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

// fakeFinalQC answers every call with err, or a draft screen; it records the
// last call and its arguments.
type fakeFinalQC struct {
	err    error
	call   string
	args   string
	issue  *domain.FinalQCIssueInput
	patch  domain.FinalQCIssuePatch
	result domain.FinalQCMeasureResult
	docN   int
	draft  bool
}

func (f *fakeFinalQC) st(call, args string) (*application.FinalQCState, error) {
	f.call, f.args = call, args
	if f.err != nil {
		return nil, f.err
	}
	return &application.FinalQCState{Status: application.FinalQCStatusDraft}, nil
}
func (f *fakeFinalQC) State(context.Context, string) (*application.FinalQCState, error) {
	return f.st("state", "")
}
func (f *fakeFinalQC) Refresh(context.Context, string) (*application.FinalQCState, error) {
	return f.st("refresh", "")
}
func (f *fakeFinalQC) Measure(context.Context, string) (*application.FinalQCState, error) {
	return f.st("measure", "")
}
func (f *fakeFinalQC) CancelMeasure(_ context.Context, _ string, n int) (*application.FinalQCState, error) {
	return f.st("cancel", fmt.Sprint(n))
}
func (f *fakeFinalQC) MeasureResult(_ context.Context, _ string, n int, r domain.FinalQCMeasureResult) error {
	f.call, f.args, f.result = "result", fmt.Sprint(n), r
	return f.err
}
func (f *fakeFinalQC) SetItem(_ context.Context, _, item, result, note string, issue *domain.FinalQCIssueInput, rev int) (*application.FinalQCState, error) {
	f.issue = issue
	return f.st("item", fmt.Sprintf("%s %s %s %d", item, result, note, rev))
}
func (f *fakeFinalQC) AddIssue(_ context.Context, _ string, in domain.FinalQCIssueInput, rev int) (*application.FinalQCState, error) {
	f.issue = &in
	return f.st("add", fmt.Sprintf("%s %d", in.Group, rev))
}
func (f *fakeFinalQC) UpdateIssue(_ context.Context, _, id string, p domain.FinalQCIssuePatch, rev int) (*application.FinalQCState, error) {
	f.patch = p
	return f.st("update", fmt.Sprintf("%s %d", id, rev))
}
func (f *fakeFinalQC) AcceptIssue(_ context.Context, _, id string, rev int) (*application.FinalQCState, error) {
	return f.st("accept", fmt.Sprintf("%s %d", id, rev))
}
func (f *fakeFinalQC) AcceptItem(_ context.Context, _, id string, rev int) (*application.FinalQCState, error) {
	return f.st("accept-item", fmt.Sprintf("%s %d", id, rev))
}
func (f *fakeFinalQC) UnacceptItem(_ context.Context, _, id string, rev int) (*application.FinalQCState, error) {
	return f.st("unaccept-item", fmt.Sprintf("%s %d", id, rev))
}
func (f *fakeFinalQC) DeleteIssue(_ context.Context, _, id string, rev int) (*application.FinalQCState, error) {
	return f.st("delete", fmt.Sprintf("%s %d", id, rev))
}
func (f *fakeFinalQC) Lock(_ context.Context, _, gate, note string) (*application.FinalQCState, error) {
	return f.st("lock", gate+" "+note)
}
func (f *fakeFinalQC) Unlock(context.Context, string) (*application.FinalQCState, error) {
	return f.st("unlock", "")
}
func (f *fakeFinalQC) Version(_ context.Context, _ string, n int) (application.FinalQCVersionDetail, error) {
	f.call = "version"
	return application.FinalQCVersionDetail{Version: n}, f.err
}
func (f *fakeFinalQC) Document(_ context.Context, _ string, n int, draft bool) (domain.FinalQC, error) {
	f.call, f.docN, f.draft = "document", n, draft
	return domain.FinalQC{SchemaVersion: "1.0", Version: 1}, f.err
}
func (f *fakeFinalQC) Report(_ context.Context, _ string, n int, draft bool) (string, error) {
	f.call, f.docN, f.draft = "report", n, draft
	return "# Final QC Report\n", f.err
}

func (f *fakeFinalQC) ReviewContent(_ context.Context, _, note string) (*application.FinalQCState, error) {
	return f.st("content", note)
}
func (f *fakeFinalQC) SetModel(_ context.Context, _, model string) (*application.FinalQCState, error) {
	return f.st("model", model)
}

func finalQCServer(f *fakeFinalQC) http.Handler { return NewRouter(nil).WithFinalQC(f).Handler() }

func TestFinalQCRoutesReadTheirBodies(t *testing.T) {
	const base = "/v1/projects/p1/final-qc"
	for _, c := range []struct {
		method, path, body, call, args string
		status                         int
	}{
		{"GET", base + "/", "", "state", "", 200},
		{"POST", base + "/inputs/refresh", `{}`, "refresh", "", 200},
		{"POST", base + "/measure", "", "measure", "", 200},
		{"POST", base + "/measures/3/cancel", "", "cancel", "3", 200},
		{"PUT", base + "/items/P-02", `{"result":"pass","note":"đẹp","revision":2}`, "item", "P-02 pass đẹp 2", 200},
		{"POST", base + "/issues", `{"group":"picture","item_id":"P-03","severity":"minor","issue":"x","action":"y","fix_step":18,"at_seconds":19,"revision":3}`, "add", "picture 3", 201},
		{"PUT", base + "/issues/QC-ISSUE-001", `{"fix_step":null,"status":"resolved","revision":4}`, "update", "QC-ISSUE-001 4", 200},
		{"POST", base + "/issues/QC-ISSUE-001/accept", `{"revision":5}`, "accept", "QC-ISSUE-001 5", 200},
		{"POST", base + "/items/T-03/accept", `{"revision":5}`, "accept-item", "T-03 5", 200},
		{"POST", base + "/items/T-03/unaccept", `{"revision":5}`, "unaccept-item", "T-03 5", 200},
		{"DELETE", base + "/issues/QC-ISSUE-001", `{"revision":6}`, "delete", "QC-ISSUE-001 6", 200},
		{"POST", base + "/lock", `{"gate":"pass_with_notes","note":"n"}`, "lock", "pass_with_notes n", 200},
		{"POST", base + "/unlock", "", "unlock", "", 200},
		{"PUT", base + "/model", `{"model":"ollama"}`, "model", "ollama", 200},
		{"PUT", base + "/model", `{"model":""}`, "model", "", 200},
		{"POST", base + "/content/review", `{"note":"xem kỹ F02"}`, "content", "xem kỹ F02", 200},
		{"POST", base + "/content/review", `{}`, "content", "", 200},
	} {
		f := &fakeFinalQC{}
		rec := call(finalQCServer(f), c.method, c.path, c.body)
		if rec.Code != c.status || f.call != c.call || f.args != c.args {
			t.Errorf("%s %s: %d call %q args %q", c.method, c.path, rec.Code, f.call, f.args)
		}
	}
	f := &fakeFinalQC{}
	call(finalQCServer(f), "PUT", base+"/items/P-03", `{"result":"fail","note":"","issue":{"severity":"minor","issue":"giật","action":"","fix_step":18,"at_seconds":19.5},"revision":1}`)
	if f.issue == nil || f.issue.Severity != "minor" || *f.issue.FixStep != 18 || *f.issue.AtSeconds != 19.5 {
		t.Errorf("the item's issue is passed on: %+v", f.issue)
	}
	f = &fakeFinalQC{}
	call(finalQCServer(f), "PUT", base+"/issues/QC-ISSUE-001", `{"fix_step":null,"revision":1}`)
	if !f.patch.FixStepSet || f.patch.FixStep != nil || f.patch.AtSecondsSet {
		t.Errorf("a null clears, an absent key keeps: %+v", f.patch)
	}
}

func TestFinalQCRoutesRefuseBadBodies(t *testing.T) {
	const base = "/v1/projects/p1/final-qc"
	for _, c := range []struct{ method, path, body string }{
		{"PUT", base + "/items/P-02", `{"result":"pass"}`},
		{"PUT", base + "/items/P-02", `{"result":"pass","revision":1,"checked":true}`},
		{"PUT", base + "/items/P-03", `{"result":"fail","issue":{"group":"audio","severity":"minor","issue":"x"},"revision":1}`},
		{"POST", base + "/issues", `{"group":"picture","severity":"minor","issue":"x"}`},
		{"POST", base + "/issues", `{"group":"picture","severity":"minor","issue":"x","fix_step":"18","revision":1}`},
		{"POST", base + "/issues", `{"group":"picture","severity":"minor","issue":"x","status":"accepted","revision":1}`},
		{"PUT", base + "/issues/QC-ISSUE-001", `{"item_id":"P-01","revision":1}`},
		{"POST", base + "/issues/QC-ISSUE-001/accept", `{"note":"x"}`},
		{"POST", base + "/items/T-03/accept", `{"note":"x"}`},
		{"POST", base + "/issues/QC-ISSUE-001/accept", `{"note":"x","revision":5}`},
		{"POST", base + "/items/T-03/accept", `{"note":"x","revision":5}`},
		{"POST", base + "/items/T-03/unaccept", `{"revision":5,"note":"x"}`},
		{"DELETE", base + "/issues/QC-ISSUE-001", `{}`},
		{"POST", base + "/lock", `{"note":"x"}`},
		{"POST", base + "/inputs/refresh", `{"x":1}`},
		{"POST", base + "/measures/0/cancel", ""},
		{"GET", base + "/versions/x", ""},
		{"PUT", base + "/model", `{}`},
		{"PUT", base + "/model", `{"model":"ollama","x":1}`},
		{"POST", base + "/content/review", `{"note":"x","claims":[]}`},
	} {
		f := &fakeFinalQC{}
		if rec := call(finalQCServer(f), c.method, c.path, c.body); rec.Code != http.StatusBadRequest || f.call != "" {
			t.Errorf("%s %s %s: %d call %q", c.method, c.path, c.body, rec.Code, f.call)
		}
	}
}

func TestFinalQCMeasureResultRoute(t *testing.T) {
	const path = "/internal/v1/visual/p1/final-qc/measures/2/result"
	f := &fakeFinalQC{}
	body := `{"status":"ready","measurements":{"format":{"duration_seconds":240,"has_audio":true,"new_field":1},"video":{"width":1920},"black_segments":[]},"error":""}`
	if rec := call(finalQCServer(f), "POST", path, body); rec.Code != http.StatusNoContent || f.args != "2" {
		t.Fatalf("ready: %d %q", rec.Code, rec.Body.String())
	}
	m := f.result.Measurements
	if f.result.Status != "ready" || m == nil || *m.Format.DurationSeconds != 240 || *m.Video.Width != 1920 || m.BlackSegments == nil || len(*m.BlackSegments) != 0 || m.Loudness != nil {
		t.Errorf("measurements read as sent, absent stays absent: %+v", m)
	}
	f = &fakeFinalQC{}
	if rec := call(finalQCServer(f), "POST", path, `{"status":"failed","measurements":null,"error":"không có file"}`); rec.Code != http.StatusNoContent ||
		f.result.Measurements != nil || f.result.Error != "không có file" {
		t.Errorf("failed: %d %+v", rec.Code, f.result)
	}
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrUnknownFinalQCMeasure, http.StatusNotFound, ""},
		{domain.ErrFinalQCMeasureFinished, http.StatusConflict, "measure_finished"},
		{fmt.Errorf("%w: status", domain.ErrInvalidEdit), http.StatusBadRequest, ""},
	} {
		rec := call(finalQCServer(&fakeFinalQC{err: c.err}), "POST", path, `{"status":"ready","measurements":{},"error":""}`)
		var got codedError
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != c.status || got.Code != c.code {
			t.Errorf("%v: %d %+v", c.err, rec.Code, got)
		}
	}
	for _, bad := range []string{`{"status":"ready","extra":1}`, `{"status":"ready","measurements":{"video":{"width":"wide"}}}`} {
		if rec := call(finalQCServer(&fakeFinalQC{}), "POST", path, bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
}

func TestFinalQCErrorsMapToTheContract(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrFinalQCInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrFinalQCInputsOutdated, http.StatusConflict, "inputs_outdated"},
		{domain.ErrFinalQCLocked, http.StatusConflict, "final_qc_locked"},
		{domain.ErrFinalQCNoDraft, http.StatusConflict, "final_qc_no_draft"},
		{domain.ErrFinalQCDraftExists, http.StatusConflict, "final_qc_draft_exists"},
		{domain.ErrFinalQCNotLocked, http.StatusConflict, "final_qc_not_locked"},
		{domain.ErrFinalQCDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrFinalQCMeasureRunning, http.StatusConflict, "measure_running"},
		{domain.ErrFinalQCItemNotFailed, http.StatusConflict, "item_not_failed"},
		{domain.ErrFinalQCItemNotAccepted, http.StatusConflict, "item_not_accepted"},
		{domain.ErrFinalQCNotMachineItem, http.StatusBadRequest, ""},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{&domain.FinalQCLockError{Blockers: []string{"b"}}, http.StatusConflict, "checks_failed"},
		{domain.ValidFinalQCDecision(domain.FQGateHold), http.StatusBadRequest, ""},
		{domain.ErrFinalQCMachineItem, http.StatusBadRequest, ""},
		{domain.ErrUnknownFinalQCItem, http.StatusNotFound, ""},
		{domain.ErrUnknownFinalQCIssue, http.StatusNotFound, ""},
		{domain.ErrFinalQCMeasureRequestFailed, http.StatusBadGateway, ""},
		{application.ErrOrchestratorFailed, http.StatusBadGateway, ""},
		{domain.ErrRenderSettingsUnknown, http.StatusBadGateway, ""},
		{application.ErrProjectNotFound, http.StatusNotFound, ""},
	} {
		rec := call(finalQCServer(&fakeFinalQC{err: c.err}), "POST", "/v1/projects/p1/final-qc/lock", `{"gate":"pass"}`)
		var got struct {
			Code     string   `json:"code"`
			Gate     string   `json:"gate"`
			Blockers []string `json:"blockers"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != c.status || got.Code != c.code {
			t.Errorf("%v: %d %+v", c.err, rec.Code, got)
		}
		if c.code == "gate_mismatch" && got.Gate != "pass_with_notes" {
			t.Errorf("gate_mismatch names the derived gate: %+v", got)
		}
		if c.code == "checks_failed" && len(got.Blockers) != 1 {
			t.Errorf("checks_failed lists the blockers: %+v", got)
		}
	}
}

func TestFinalQCContentReviewErrorsMapToTheContract(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrFinalQCInputsOutdated, http.StatusConflict, "inputs_outdated"},
		{domain.ErrFinalQCLocked, http.StatusConflict, "final_qc_locked"},
		{domain.ErrFinalQCNoDraft, http.StatusConflict, "final_qc_no_draft"},
		{domain.ErrFinalQCChangedSincePreview, http.StatusConflict, "draft_changed_since_preview"},
		{&domain.UnitRunningError{Scope: application.RunScopeFinalQC, Key: application.FinalQCContentKey}, http.StatusConflict, "unit_running"},
		{context.Canceled, http.StatusConflict, "run_cancelled"},
		{fmt.Errorf("%w: claims[0]: verdict lạ «wrong»", domain.ErrUnreadableReply), http.StatusBadGateway, ""},
		{application.ErrLLMNotConfigured, http.StatusBadGateway, ""},
		{application.ErrUnknownModel, http.StatusBadRequest, ""},
	} {
		rec := call(finalQCServer(&fakeFinalQC{err: c.err}), "POST", "/v1/projects/p1/final-qc/content/review", `{"note":""}`)
		var got codedError
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != c.status || got.Code != c.code {
			t.Errorf("%v: %d %+v", c.err, rec.Code, got)
		}
	}
}

func TestFinalQCExports(t *testing.T) {
	f := &fakeFinalQC{}
	rec := call(finalQCServer(f), "GET", "/v1/projects/p1/documents/final-qc-report.md?version=2", "")
	if rec.Code != 200 || f.call != "report" || f.docN != 2 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/markdown") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "final-qc-report.md") || rec.Body.String() != "# Final QC Report\n" {
		t.Errorf("report: %d %+v %q", rec.Code, rec.Header(), rec.Body.String())
	}
	f = &fakeFinalQC{}
	rec = call(finalQCServer(f), "GET", "/v1/projects/p1/documents/final-qc.json?draft=true", "")
	if rec.Code != 200 || f.call != "document" || !f.draft || !strings.Contains(rec.Header().Get("Content-Disposition"), "final-qc.json") {
		t.Errorf("json: %d %+v", rec.Code, f)
	}
	if rec := call(finalQCServer(&fakeFinalQC{err: domain.ErrNoVersion}), "GET", "/v1/projects/p1/documents/final-qc.json", ""); rec.Code != http.StatusNotFound {
		t.Errorf("nothing locked: %d", rec.Code)
	}
	f = &fakeFinalQC{}
	if rec := call(finalQCServer(f), "GET", "/internal/v1/visual/p1/final-qc?version=1", ""); rec.Code != 200 || f.draft || f.docN != 1 {
		t.Errorf("internal: %d %+v", rec.Code, f)
	}
	if rec := call(finalQCServer(&fakeFinalQC{}), "GET", "/internal/v1/visual/p1/final-qc?draft=true", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("internal draft: %d", rec.Code)
	}
}
