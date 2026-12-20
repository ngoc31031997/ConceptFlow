package http

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

const fallingPersonFinding = "shot_state_missing:AST-FALLINGPERSON-001:SH-006"

// fakeManifest records the finding id the accept route hands to the desk.
type fakeManifest struct {
	accepted string
}

func (f *fakeManifest) State(context.Context, string) (*application.ManifestState, error) {
	return &application.ManifestState{}, nil
}
func (f *fakeManifest) Rebuild(context.Context, string) (*application.ManifestState, error) {
	return &application.ManifestState{}, nil
}
func (f *fakeManifest) AcceptFinding(_ context.Context, _, findingID string) (*application.ManifestState, error) {
	if findingID != fallingPersonFinding {
		return nil, domain.ErrUnknownFinding
	}
	f.accepted = findingID
	return &application.ManifestState{}, nil
}
func (f *fakeManifest) AcceptAllWarnings(context.Context, string) (*application.ManifestState, error) {
	return &application.ManifestState{}, nil
}
func (f *fakeManifest) Lock(context.Context, string, string) (*application.ManifestState, error) {
	return &application.ManifestState{}, nil
}
func (f *fakeManifest) Version(context.Context, string, int) (application.ManifestVersionRecord, error) {
	return application.ManifestVersionRecord{}, nil
}
func (f *fakeManifest) LatestDocument(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func manifestCall(f *fakeManifest, path string) *httptest.ResponseRecorder {
	h := NewRouter(nil).WithAssetManifest(f).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", path, nil))
	return rec
}

func TestManifestAcceptUnescapesFindingID(t *testing.T) {
	for _, path := range []string{
		"/v1/projects/p1/asset-manifest/findings/shot_state_missing%3AAST-FALLINGPERSON-001%3ASH-006/accept",
		"/v1/projects/p1/asset-manifest/findings/shot_state_missing:AST-FALLINGPERSON-001:SH-006/accept",
	} {
		f := &fakeManifest{}
		rec := manifestCall(f, path)
		if rec.Code != 200 || f.accepted != fallingPersonFinding {
			t.Fatalf("%s: got %d %s, desk saw %q", path, rec.Code, rec.Body.String(), f.accepted)
		}
	}
}

func TestManifestAcceptRefusesBadEscape(t *testing.T) {
	f := &fakeManifest{}
	h := NewRouter(nil).WithAssetManifest(f).Handler()
	req := httptest.NewRequest("POST", "/v1/projects/p1/asset-manifest/findings/bad/accept", nil)
	req.URL.RawPath = "/v1/projects/p1/asset-manifest/findings/bad%ZZ/accept"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 || f.accepted != "" {
		t.Fatalf("a malformed escape: got %d %s", rec.Code, rec.Body.String())
	}
}
