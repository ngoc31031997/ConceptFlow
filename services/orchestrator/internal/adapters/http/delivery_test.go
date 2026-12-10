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

type fakeDeliveryExportDispatch struct {
	project string
	export  int
	plan    map[string]interface{}
}

func (f *fakeDeliveryExportDispatch) Dispatch(_ context.Context, projectID string, exportNo int, plan map[string]interface{}) error {
	if exportNo < 1 || len(plan) == 0 {
		return application.ErrInvalidDeliveryExportRequest
	}
	f.project, f.export, f.plan = projectID, exportNo, plan
	return nil
}

type fakeDeliveryPublishDispatch struct {
	project string
	req     application.DeliveryPublishRequest
}

func (f *fakeDeliveryPublishDispatch) Dispatch(_ context.Context, projectID string, req application.DeliveryPublishRequest) error {
	if req.PublishNo < 1 || req.ManifestVersion < 1 || req.OutputID == "" || req.Visibility == "" {
		return application.ErrInvalidDeliveryPublishRequest
	}
	f.project, f.req = projectID, req
	return nil
}

func TestDeliveryExportRouteQueuesThePlanOrRefusesIt(t *testing.T) {
	f := &fakeDeliveryExportDispatch{}
	h := NewRouter(nil, nil, nil, nil, nil, nil).WithDeliveryExport(f).Handler()
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"export_no":2,"plan":{"output":{"dir":"/shared/p1/delivery/v1/e2"}}}`, http.StatusAccepted},
		{`{"plan":{"output":{}}}`, http.StatusBadRequest},
		{`{"export_no":2}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/v1/projects/p1/delivery-export", strings.NewReader(c.body)))
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.body, w.Code, c.want)
		}
	}
	if f.project != "p1" || f.export != 2 || f.plan["output"] == nil {
		t.Errorf("dispatched %q %d %+v", f.project, f.export, f.plan)
	}
}

func TestDeliveryPublishRouteQueuesTheRequestOrRefusesIt(t *testing.T) {
	f := &fakeDeliveryPublishDispatch{}
	h := NewRouter(nil, nil, nil, nil, nil, nil).WithDeliveryPublish(f).Handler()
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"publish_no":1,"manifest_version":2,"output_id":"youtube","channel_id":"UC1","visibility":"private","publish_at":"2026-12-20T09:00:00Z"}`, http.StatusAccepted},
		{`{"publish_no":1,"manifest_version":2,"output_id":"youtube","channel_id":null,"visibility":"public","publish_at":null}`, http.StatusAccepted},
		{`{"manifest_version":2,"output_id":"youtube","visibility":"public"}`, http.StatusBadRequest},
		{`{"publish_no":1,"output_id":"youtube","visibility":"public"}`, http.StatusBadRequest},
		{`{"publish_no":1,"manifest_version":2,"visibility":"public"}`, http.StatusBadRequest},
		{`{"publish_no":1,"manifest_version":2,"output_id":"youtube"}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/v1/projects/p1/delivery-publish", strings.NewReader(c.body)))
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.body, w.Code, c.want)
		}
	}
	if f.project != "p1" || f.req.PublishNo != 1 || f.req.ChannelID != nil || f.req.PublishAt != nil || f.req.Visibility != "public" {
		t.Errorf("last dispatch %q %+v", f.project, f.req)
	}
}

func TestDeliveryRoutesAreAbsentWhenNotWired(t *testing.T) {
	h := NewRouter(nil, nil, nil, nil, nil, nil).Handler()
	for _, path := range []string{"delivery-export", "delivery-publish"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/v1/projects/p1/"+path, strings.NewReader(`{}`)))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, w.Code)
		}
	}
}

// visual-service decodes the project settings of GET /internal/v1/projects/{id}
// by their Go field names because domain.Project has no json tags. This pins
// the keys step 21 reads, ContentLanguage first among them.
func TestInternalProjectKeepsTheKeysDeliveryReads(t *testing.T) {
	p := &domain.Project{
		ProjectID: "p1", ContentLanguage: domain.ContentLanguage("vi-VN"), RenderQuality: domain.Quality720p30,
		VideoOutputMode: domain.ModeShortOnly, VideoFormatID: "quick_explainer_3min", VideoFormatVersion: 2,
	}
	h := NewRouter(nil, nil, nil, &fakeProjectReader{project: p}, nil, nil).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/v1/projects/p1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]interface{}{
		"ContentLanguage": "vi-VN", "RenderQuality": "720p30", "VideoOutputMode": "short",
		"VideoFormatID": "quick_explainer_3min", "VideoFormatVersion": float64(2),
	} {
		if got[key] != want {
			t.Errorf("key %s = %v, want %v", key, got[key], want)
		}
	}
}
