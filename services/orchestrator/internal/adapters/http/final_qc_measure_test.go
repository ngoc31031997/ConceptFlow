package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orchestrator/internal/application"
	"orchestrator/internal/domain"
)

type fakeFinalQCMeasureDispatch struct {
	project string
	measure int
	plan    map[string]interface{}
}

func (f *fakeFinalQCMeasureDispatch) Dispatch(_ context.Context, projectID string, measureNo int, plan map[string]interface{}) error {
	if measureNo < 1 || len(plan) == 0 {
		return application.ErrInvalidFinalQCMeasureRequest
	}
	f.project, f.measure, f.plan = projectID, measureNo, plan
	return nil
}

func TestFinalQCMeasureRouteQueuesThePlanOrRefusesIt(t *testing.T) {
	f := &fakeFinalQCMeasureDispatch{}
	h := NewRouter(nil, nil, nil, nil, nil, nil).WithFinalQCMeasure(f).Handler()
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"measure_no":2,"plan":{"video_path":"/shared/p1/sound/v.mp4"}}`, http.StatusAccepted},
		{`{"plan":{"video_path":"/shared/p1/sound/v.mp4"}}`, http.StatusBadRequest},
		{`{"measure_no":2}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/v1/projects/p1/final-qc-measure", strings.NewReader(c.body)))
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.body, w.Code, c.want)
		}
	}
	if f.project != "p1" || f.measure != 2 || f.plan["video_path"] == nil {
		t.Errorf("dispatched %q %d %+v", f.project, f.measure, f.plan)
	}
}

// visual-service reads the project's settings from these two routes to build
// the final-QC platform_spec; domain.Project has no json tags, so its keys are
// the Go field names. This pins the keys visual-service decodes.
func TestInternalProjectAndFormatCarryTheKeysFinalQCReads(t *testing.T) {
	p := &domain.Project{
		ProjectID: "p1", RenderQuality: domain.Quality720p30, VideoOutputMode: domain.ModeShortOnly,
		VideoFormatID: "quick_explainer_3min", VideoFormatVersion: 2,
	}
	h := NewRouter(nil, nil, nil, &fakeProjectReader{project: p}, nil, nil).Handler()

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/v1/projects/p1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("project: status %d", w.Code)
	}
	var proj map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &proj); err != nil {
		t.Fatal(err)
	}
	if proj["RenderQuality"] != "720p30" || proj["VideoOutputMode"] != "short" ||
		proj["VideoFormatID"] != "quick_explainer_3min" || proj["VideoFormatVersion"] != float64(2) {
		t.Errorf("project keys = %v", proj)
	}

	f := domain.VideoFormat{ID: "quick_explainer_3min", Name: "Giải thích nhanh", Version: 2, MinSeconds: 180, MaxSeconds: 300}
	fr := &fakeFormatReader{format: f}
	h = NewRouter(nil, nil, nil, fr, nil, nil).Handler()
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/v1/formats/quick_explainer_3min?version=2", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("format: status %d", w.Code)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["id"] != "quick_explainer_3min" || got["name"] != "Giải thích nhanh" || got["version"] != float64(2) ||
		got["min_seconds"] != float64(180) || got["max_seconds"] != float64(300) {
		t.Errorf("format keys = %v", got)
	}
	if fr.version != 2 {
		t.Errorf("the pinned format version should be passed on, got %d", fr.version)
	}
}

// fakeFormatReader answers the format route with the format of the project's
// pinned version and records the version asked for.
type fakeFormatReader struct {
	fakeProjectReader
	format  domain.VideoFormat
	version int
}

func (f *fakeFormatReader) GetVideoFormat(_ context.Context, _ string, version int) (domain.VideoFormat, error) {
	f.version = version
	return f.format, nil
}
