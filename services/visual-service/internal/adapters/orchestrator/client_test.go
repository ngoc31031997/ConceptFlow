package orchestrator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"visual/internal/domain"
)

func TestRequestAnimaticPostsTheBuildAndItsPlan(t *testing.T) {
	var got struct {
		BuildNo int                 `json:"build_no"`
		Plan    domain.AnimaticPlan `json:"plan"`
	}
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	plan := domain.AnimaticPlan{Output: domain.AnimaticPlanOutput{VideoPath: "/shared/p1/animatic/animatic-v2.mp4", Height: 480, FPS: 30}, Labels: true}
	if err := NewClient(srv.URL, time.Second).RequestAnimatic(context.Background(), "p1", 2, plan); err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/projects/p1/animatic" || got.BuildNo != 2 || got.Plan.Output.VideoPath != plan.Output.VideoPath || !got.Plan.Labels {
		t.Errorf("posted %s %+v", path, got)
	}
}

func TestRequestAnimaticAnythingButAcceptedIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).RequestAnimatic(context.Background(), "p1", 1, domain.AnimaticPlan{}); err == nil {
		t.Fatal("a 400 must surface as an error")
	}
}
