package visual

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"orchestrator/internal/application"
)

func TestSaveAnimaticResult_PostsTheOutcomeOfTheBuild(t *testing.T) {
	var path string
	var got application.AnimaticResult
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	want := application.AnimaticResult{Status: "ready", AnimaticPath: "/shared/p1/animatic/animatic-v2.mp4", VoiceoverPath: "/shared/p1/animatic/voiceover-temp-v2.wav", DurationSeconds: 12.5}
	if err := NewClient(srv.URL, time.Second).SaveAnimaticResult(context.Background(), "p1", 2, want); err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/visual/p1/animatic/builds/2/result" || got != want {
		t.Fatalf("got %s %+v", path, got)
	}
}

func TestSaveAnimaticResult_FinishedOrUnknownBuildHasNothingToRecord(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusNotFound} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		err := NewClient(srv.URL, time.Second).SaveAnimaticResult(context.Background(), "p1", 1, application.AnimaticResult{Status: "failed"})
		srv.Close()
		if err != nil {
			t.Errorf("status %d: a finished or unknown build is not an error, got %v", status, err)
		}
	}
}

func TestSaveAnimaticResult_ServerErrorIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).SaveAnimaticResult(context.Background(), "p1", 1, application.AnimaticResult{Status: "failed"}); err == nil {
		t.Fatal("a 500 must surface as an error")
	}
}
