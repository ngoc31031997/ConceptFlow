package visual

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"orchestrator/internal/application"
)

func TestSaveShotRenderResult_PostsTheOutcomeOfTheBuild(t *testing.T) {
	var path string
	var got application.ShotRenderResult
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	want := application.ShotRenderResult{Status: "ready", VideoPath: "/shared/p1/animation/v1/shots/a.mp4", PosterPath: "/shared/p1/animation/v1/shots/a.png",
		SourcePath: "/shared/p1/animation/v1/shots/a.json", DurationSeconds: 5,
		UsedAssets: []interface{}{map[string]interface{}{"asset_id": "AST-1", "version": float64(2)}}}
	if err := NewClient(srv.URL, time.Second).SaveShotRenderResult(context.Background(), "p1", 2, want); err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/visual/p1/animation/builds/2/result" || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s %+v", path, got)
	}
}

func TestSaveShotRenderResult_FinishedOrUnknownBuildHasNothingToRecord(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusNotFound} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		err := NewClient(srv.URL, time.Second).SaveShotRenderResult(context.Background(), "p1", 1, application.ShotRenderResult{Status: "failed"})
		srv.Close()
		if err != nil {
			t.Errorf("status %d: a finished or unknown build is not an error, got %v", status, err)
		}
	}
}

func TestSaveShotRenderResult_ServerErrorIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).SaveShotRenderResult(context.Background(), "p1", 1, application.ShotRenderResult{Status: "failed"}); err == nil {
		t.Fatal("a 500 must surface as an error")
	}
}
