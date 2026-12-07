package orchestrator

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"visual/internal/application"
)

// orchestratorProjectJSON is how the orchestrator encodes a project: its
// domain.Project has no JSON tags, so the keys are the Go field names.
const orchestratorProjectJSON = `{"ProjectID":"p1","Status":"draft","RenderQuality":"720p30","VideoOutputMode":"long","TTSEnabled":true}`

func TestProjectSettingsReadsTheOrchestratorsGoFieldNames(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(orchestratorProjectJSON))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, time.Second).ProjectSettings(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/projects/p1" || got.RenderQuality != "720p30" || got.VideoOutputMode != "long" {
		t.Errorf("read %s %+v", path, got)
	}
}

func TestProjectSettingsSnakeCaseKeysAreNotWhatTheOrchestratorSends(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"render_quality":"720p30","video_output_mode":"long"}`))
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, time.Second).ProjectSettings(context.Background(), "p1"); !errors.Is(err, application.ErrOrchestratorFailed) {
		t.Fatalf("a body without the Go field names must fail, got %v", err)
	}
}

func TestProjectSettingsRefusalIsOrchestratorFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer srv.Close()
	if _, err := NewClient(srv.URL, time.Second).ProjectSettings(context.Background(), "p1"); !errors.Is(err, application.ErrOrchestratorFailed) {
		t.Fatalf("a 404 must wrap ErrOrchestratorFailed, got %v", err)
	}
}

func TestProjectSettingsUnknownProjectIsProjectNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"project not found"}`))
	}))
	defer srv.Close()
	_, err := NewClient(srv.URL, time.Second).ProjectSettings(context.Background(), "p1")
	if !errors.Is(err, application.ErrProjectNotFound) || errors.Is(err, application.ErrOrchestratorFailed) {
		t.Fatalf("an unknown project must be ErrProjectNotFound alone, got %v", err)
	}
}
