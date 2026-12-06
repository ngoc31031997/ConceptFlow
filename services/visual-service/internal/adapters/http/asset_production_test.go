package http

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeProduction answers every call with err, or an empty draft state; it records the last call's arguments.
type fakeProduction struct {
	err     error
	asset   string
	version int
	note    string
	docN    int
	draft   bool
}

func (f *fakeProduction) st() (*application.AssetProductionState, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &application.AssetProductionState{Status: application.ProductionStatusDraft}, nil
}
func (f *fakeProduction) State(context.Context, string) (*application.AssetProductionState, error) {
	return f.st()
}
func (f *fakeProduction) Refresh(context.Context, string) (*application.AssetProductionState, error) {
	return f.st()
}
func (f *fakeProduction) Complete(_ context.Context, _ string, a string, v int, note string) (*application.AssetProductionState, error) {
	f.asset, f.version, f.note = a, v, note
	return f.st()
}
func (f *fakeProduction) Uncomplete(_ context.Context, _ string, a string) (*application.AssetProductionState, error) {
	f.asset = a
	return f.st()
}
func (f *fakeProduction) Preview(context.Context, string, string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []byte("\x89PNG"), nil
}
func (f *fakeProduction) Code(_ context.Context, _ string, a string) (application.AssetCode, error) {
	return application.AssetCode{AssetID: a, Version: 2, Code: "x"}, f.err
}
func (f *fakeProduction) Lock(_ context.Context, _ string, note string) (*application.AssetProductionState, error) {
	f.note = note
	return f.st()
}
func (f *fakeProduction) Unlock(context.Context, string) (*application.AssetProductionState, error) {
	return f.st()
}
func (f *fakeProduction) Version(_ context.Context, _ string, n int) (application.AssetProductionVersionDetail, error) {
	return application.AssetProductionVersionDetail{Version: n}, f.err
}
func (f *fakeProduction) Document(_ context.Context, _ string, n int, draft bool) (domain.AssetProduction, error) {
	f.docN, f.draft = n, draft
	if f.err != nil {
		return domain.AssetProduction{}, f.err
	}
	return domain.AssetProduction{SchemaVersion: "1.0", Version: 1}, nil
}

func productionCall(f *fakeProduction, method, path, body string) *httptest.ResponseRecorder {
	h := NewRouter(nil).WithAssetProduction(f).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

const productionBase = "/v1/projects/p1/asset-production"

func TestAssetProductionRoutesAnswer(t *testing.T) {
	f := &fakeProduction{}
	for _, c := range []struct{ method, path, body string }{
		{"GET", productionBase + "/", ""},
		{"POST", productionBase + "/inputs/refresh", ""},
		{"POST", productionBase + "/assets/AST-A-001/complete", `{"version":2,"note":"ok"}`},
		{"POST", productionBase + "/assets/AST-A-001/uncomplete", ""},
		{"GET", productionBase + "/assets/AST-A-001/code", ""},
		{"POST", productionBase + "/lock", `{"note":"xong"}`},
		{"POST", productionBase + "/unlock", ""},
		{"GET", productionBase + "/versions/1", ""},
	} {
		if w := productionCall(f, c.method, c.path, c.body); w.Code != 200 {
			t.Errorf("%s %s = %d %s", c.method, c.path, w.Code, w.Body)
		}
	}
	if f.asset != "AST-A-001" || f.note != "xong" {
		t.Errorf("arguments not passed: %+v", f)
	}
	w := productionCall(f, "GET", productionBase+"/assets/AST-A-001/preview", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("preview: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
}

func TestAssetProductionBadRequests(t *testing.T) {
	f := &fakeProduction{}
	for _, c := range []struct{ method, path, body string }{
		{"POST", productionBase + "/assets/AST-A-001/complete", `{"note":"no version"}`},
		{"POST", productionBase + "/assets/AST-A-001/complete", `{bad`},
		{"POST", productionBase + "/lock", `{bad`},
		{"GET", productionBase + "/versions/0", ""},
		{"GET", "/v1/projects/p1/documents/asset-production.json?version=x", ""},
		{"GET", "/internal/v1/visual/p1/asset-production?draft=true", ""},
	} {
		if w := productionCall(f, c.method, c.path, c.body); w.Code != 400 {
			t.Errorf("%s %s = %d, want 400", c.method, c.path, w.Code)
		}
	}
}

func TestAssetProductionErrorCodes(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{&domain.ProductionInputsMissingError{Missing: []domain.AssetProductionInputName{domain.APInputMotionSpec}}, 409, "inputs_missing"},
		{domain.ErrAnimaticNotApproved, 409, "animatic_not_approved"},
		{domain.ErrProductionLocked, 409, "production_locked"},
		{domain.ErrProductionNoDraft, 409, "production_no_draft"},
		{domain.ErrProductionDraftExists, 409, "production_draft_exists"},
		{domain.ErrProductionNotLocked, 409, "production_not_locked"},
		{domain.ErrAssetHasErrors, 409, "asset_has_errors"},
		{domain.ErrProductionDraftChanged, 409, "draft_changed"},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{domain.ErrUnknownProductionAsset, 404, ""},
		{domain.ErrNoVersion, 404, ""},
		{application.ErrRenderingFailed, 502, ""},
	}
	for _, c := range cases {
		w := productionCall(&fakeProduction{err: c.err}, "POST", productionBase+"/lock", "")
		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		code, _ := body["code"].(string)
		if w.Code != c.status || code != c.code || body["error"] == "" {
			t.Errorf("%v: got %d %q, want %d %q", c.err, w.Code, code, c.status, c.code)
		}
	}
}

func TestAssetProductionLockRefusalBodies(t *testing.T) {
	w := productionCall(&fakeProduction{err: &domain.ProductionLockError{Blockers: []string{"Còn 1 lỗi máy kiểm."}}}, "POST", productionBase+"/lock", "")
	var blocked lockBlockersBody
	_ = json.Unmarshal(w.Body.Bytes(), &blocked)
	if w.Code != 409 || blocked.Code != "checks_failed" || len(blocked.Blockers) != 1 {
		t.Errorf("checks_failed body: %d %s", w.Code, w.Body)
	}
	changed := &application.AssetChangedError{Assets: []application.AssetVersionMismatch{{AssetID: "AST-A-001", Expected: 2, Actual: 3}}}
	w = productionCall(&fakeProduction{err: changed}, "POST", productionBase+"/lock", "")
	var body assetChangedBody
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 409 || body.Code != "asset_changed" || len(body.Assets) != 1 || body.Assets[0].Actual != 3 {
		t.Errorf("asset_changed body: %d %s", w.Code, w.Body)
	}
	w = productionCall(&fakeProduction{err: &application.RenderingError{Status: 404, Message: "no asset"}}, "GET", productionBase+"/assets/AST-X/preview", "")
	if w.Code != 404 {
		t.Errorf("preview of an unknown asset = %d, want 404", w.Code)
	}
}

func TestAssetProductionExportAndInternal(t *testing.T) {
	f := &fakeProduction{}
	w := productionCall(f, "GET", "/v1/projects/p1/documents/asset-production.json?version=2", "")
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), `filename="asset-production.json"`) || f.docN != 2 {
		t.Errorf("export: %d %q n=%d", w.Code, w.Header().Get("Content-Disposition"), f.docN)
	}
	productionCall(f, "GET", "/v1/projects/p1/documents/asset-production.json?draft=true", "")
	if !f.draft {
		t.Error("draft export did not ask for the draft")
	}
	if w := productionCall(f, "GET", "/internal/v1/visual/p1/asset-production", ""); w.Code != 200 {
		t.Errorf("internal = %d", w.Code)
	}
	none := &fakeProduction{err: domain.ErrNoVersion}
	for _, p := range []string{"/v1/projects/p1/documents/asset-production.json", "/internal/v1/visual/p1/asset-production?version=3"} {
		if w := productionCall(none, "GET", p, ""); w.Code != 404 {
			t.Errorf("%s with nothing locked = %d, want 404", p, w.Code)
		}
	}
}
