package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"authoring/internal/application"
	"authoring/internal/domain"
)

func TestClient_GetDecodesProjectAndMapsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/projects/p1":
			_ = json.NewEncoder(w).Encode(domain.Project{ProjectID: "p1", VoiceID: "v", ScriptContent: "s", Status: domain.StatusDraft})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)

	p, err := c.Get(context.Background(), "p1")
	if err != nil || p.ProjectID != "p1" || p.VoiceID != "v" || p.ScriptContent != "s" {
		t.Fatalf("unexpected project %+v err=%v", p, err)
	}
	if _, err := c.Get(context.Background(), "nope"); !errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("a 404 must become ErrProjectNotFound, got %v", err)
	}
}

func TestClient_StatusPath(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		switch r.URL.Path {
		case "/internal/v1/projects/p1/status":
			_, _ = w.Write([]byte(`{"status":"draft"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)

	status, err := c.GetStatus(context.Background(), "p1")
	if err != nil || status != domain.StatusDraft {
		t.Fatalf("status = %q err=%v", status, err)
	}
	if len(paths) != 1 || paths[0] != "/internal/v1/projects/p1/status" {
		t.Errorf("requests = %q, want the status path only", paths)
	}
}

func TestClient_AppendsErrorsAndEvents(t *testing.T) {
	got := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		got[r.Method+" "+r.URL.Path] = b["message"].(string)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)

	if err := c.AppendProjectError(context.Background(), "p1", application.ProjectError{Message: "boom"}); err != nil {
		t.Fatal(err)
	}
	if got["POST /internal/v1/projects/p1/errors"] != "boom" {
		t.Fatalf("error not posted: %v", got)
	}
}

func TestClient_IdeaInputReadsTheTextAndLanguage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/projects/p1/idea-input" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"subject":"Rơi vào hố đen?","language":"vi"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)

	in, err := c.IdeaInput(context.Background(), "p1")
	if err != nil || in.Subject != "Rơi vào hố đen?" || in.Language != domain.LanguageVietnamese {
		t.Fatalf("idea input = %+v err=%v", in, err)
	}
	if _, err := c.IdeaInput(context.Background(), "nope"); !errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("a 404 must become ErrProjectNotFound, got %v", err)
	}
}
