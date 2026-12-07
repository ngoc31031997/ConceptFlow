package orchestrator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

func TestRequestShotRenderPostsTheBuildAndThePayloadAsIs(t *testing.T) {
	var got struct {
		BuildNo int             `json:"build_no"`
		Plan    json.RawMessage `json:"plan"`
	}
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	plan := json.RawMessage(`{"event_type":"render_shot","build_no":12,"shot_id":"SH-001","shot_version":2}`)
	if err := NewClient(srv.URL, time.Second).RequestShotRender(context.Background(), "p1", 12, plan); err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/projects/p1/shot-render" || got.BuildNo != 12 || string(got.Plan) != string(plan) {
		t.Errorf("posted %s %d %s", path, got.BuildNo, got.Plan)
	}
}

func TestRequestShotRenderAnythingButAcceptedIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"yêu cầu dựng shot không hợp lệ"}`))
	}))
	defer srv.Close()
	err := NewClient(srv.URL, time.Second).RequestShotRender(context.Background(), "p1", 1, json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "không hợp lệ") {
		t.Fatalf("a 400 must surface with the orchestrator's reason: %v", err)
	}
}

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
