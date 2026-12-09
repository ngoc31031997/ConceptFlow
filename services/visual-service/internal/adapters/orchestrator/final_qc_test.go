package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestRequestFinalQCMeasurePostsTheNumberAndPlan(t *testing.T) {
	var path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	plan := domain.BuildFinalQCMeasurePlan("p1", "sound/v1/m2/video-with-final-audio.mp4", domain.DefaultFinalQCThresholds())
	if err := NewClient(srv.URL, time.Second).RequestFinalQCMeasure(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	p, _ := body["plan"].(map[string]any)
	black, _ := p["black"].(map[string]any)
	if path != "/internal/v1/projects/p1/final-qc-measure" || body["measure_no"] != 3.0 || p["video_path"] != "/shared/p1/sound/v1/m2/video-with-final-audio.mp4" ||
		black["min_seconds"] != 0.1 || black["pixel_threshold"] != 0.1 || black["picture_threshold"] != 0.98 {
		t.Errorf("posted %s %+v", path, body)
	}
}

func TestRequestFinalQCMeasureRefusalIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).RequestFinalQCMeasure(context.Background(), "p1", 1, domain.FinalQCMeasurePlan{}); err == nil {
		t.Error("a 400 must be an error")
	}
}

func TestPlatformSettingsReadsTheOrchestratorsGoFieldNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ProjectID":"p1","RenderQuality":"1080p60","VideoOutputMode":"long","VideoFormatID":"quick_explainer_3min","VideoFormatVersion":0}`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, time.Second).PlatformSettings(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got != (domain.PlatformSettings{RenderQuality: "1080p60", VideoOutputMode: "long", VideoFormatID: "quick_explainer_3min"}) {
		t.Errorf("read %+v", got)
	}
}

func TestPlatformSettingsMissingKeyFails(t *testing.T) {
	for _, body := range []string{`{"RenderQuality":"1080p60","VideoOutputMode":"long","VideoFormatID":""}`,
		`{"render_quality":"1080p60","video_output_mode":"long","video_format_id":"","video_format_version":0}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		_, err := NewClient(srv.URL, time.Second).PlatformSettings(context.Background(), "p1")
		srv.Close()
		if !errors.Is(err, application.ErrOrchestratorFailed) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestPlatformSettingsUnknownProject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"project not found"}`))
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, time.Second).PlatformSettings(context.Background(), "p1"); !errors.Is(err, application.ErrProjectNotFound) {
		t.Errorf("unknown project: %v", err)
	}
}

func TestVideoFormatReadsTheRange(t *testing.T) {
	var uri string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uri = r.URL.RequestURI()
		_, _ = w.Write([]byte(`{"id":"quick_explainer_3min","name":"Giải thích nhanh","version":2,"min_seconds":180,"max_seconds":300,"beats":[]}`))
	}))
	defer srv.Close()
	f, err := NewClient(srv.URL, time.Second).VideoFormat(context.Background(), "quick_explainer_3min", 0)
	if err != nil {
		t.Fatal(err)
	}
	if uri != "/internal/v1/formats/quick_explainer_3min?version=0" || f.Version != 2 || f.MinSeconds != 180 || f.MaxSeconds != 300 {
		t.Errorf("read %s %+v", uri, f)
	}
}

func TestVideoFormatUnknownIsOrchestratorFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer srv.Close()
	if _, err := NewClient(srv.URL, time.Second).VideoFormat(context.Background(), "gone", 1); !errors.Is(err, application.ErrOrchestratorFailed) {
		t.Errorf("unknown format: %v", err)
	}
}
