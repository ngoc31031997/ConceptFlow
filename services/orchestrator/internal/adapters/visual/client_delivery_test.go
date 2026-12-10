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

func TestSaveDeliveryExportResult_PostsExactlyTheContractKeys(t *testing.T) {
	var path string
	var got map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	zip := map[string]interface{}{"path": "/shared/p1/delivery/v1/e2.zip", "sha256": "cd", "size_bytes": float64(5)}
	err := NewClient(srv.URL, time.Second).SaveDeliveryExportResult(context.Background(), "p1", 2, application.DeliveryExportResult{
		Status: "ready", Dir: "/shared/p1/delivery/v1/e2",
		Files:         []interface{}{map[string]interface{}{"path": "/shared/p1/delivery/v1/e2/final-video.mp4", "sha256": "ab", "size_bytes": float64(10)}},
		ChecksumsPath: "/shared/p1/delivery/v1/e2/checksums.sha256", Zip: zip,
		Thumbnail:    map[string]interface{}{"path": "/shared/p1/delivery/v1/e2/publishing/thumbnail.png", "width": float64(1280)},
		SourceSHA256: "ee", Verified: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/visual/p1/delivery/exports/2/result" {
		t.Errorf("path = %s", path)
	}
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	wantKeys := map[string]bool{"status": true, "dir": true, "files": true, "checksums_path": true, "zip": true,
		"thumbnail": true, "source_sha256": true, "verified": true, "error": true}
	if len(got) != len(wantKeys) {
		t.Errorf("keys = %v, want exactly %d contract keys", keys, len(wantKeys))
	}
	for k := range wantKeys {
		if _, ok := got[k]; !ok {
			t.Errorf("missing key %s", k)
		}
	}
	if got["status"] != "ready" || got["verified"] != true || !reflect.DeepEqual(got["zip"], zip) {
		t.Errorf("got %+v", got)
	}
}

func TestSaveDeliveryExportResult_FailedKeepsEveryKey(t *testing.T) {
	var got map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).SaveDeliveryExportResult(context.Background(), "p1", 1,
		application.DeliveryExportResult{Status: "failed", Error: "lỗi"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 9 || got["status"] != "failed" || got["error"] != "lỗi" || got["zip"] != nil || got["verified"] != false {
		t.Errorf("got %+v", got)
	}
}

func TestSaveDeliveryPublishResult_PostsExactlyTheContractKeys(t *testing.T) {
	var path string
	var got map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	err := NewClient(srv.URL, time.Second).SaveDeliveryPublishResult(context.Background(), "p1", 3, application.DeliveryPublishResult{
		Status: "published", YoutubeVideoURL: "https://youtu.be/abc", CaptionStatus: "uploaded"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"status": "published", "youtube_video_url": "https://youtu.be/abc", "caption_status": "uploaded", "error": ""}
	if path != "/internal/v1/visual/p1/delivery/publishes/3/result" || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s %+v", path, got)
	}
}

func TestSaveDeliveryResults_RefusalsAndErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"finished export", http.StatusConflict, `{"error":"x","code":"export_finished"}`, false},
		{"unknown", http.StatusNotFound, `{"error":"x"}`, false},
		{"other conflict", http.StatusConflict, `{"error":"x","code":"final_qc_not_passed"}`, true},
		{"publish code on export", http.StatusConflict, `{"error":"x","code":"publish_finished"}`, true},
		{"bad request", http.StatusBadRequest, `{"error":"x"}`, true},
		{"server error", http.StatusInternalServerError, `boom`, true},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		err := NewClient(srv.URL, time.Second).SaveDeliveryExportResult(context.Background(), "p1", 1,
			application.DeliveryExportResult{Status: "failed", Error: "x"})
		srv.Close()
		if (err != nil) != c.wantErr {
			t.Errorf("export %s: err = %v, wantErr %v", c.name, err, c.wantErr)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"x","code":"publish_finished"}`))
	}))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).SaveDeliveryPublishResult(context.Background(), "p1", 1,
		application.DeliveryPublishResult{Status: "failed", Error: "x"}); err != nil {
		t.Errorf("a finished publication must not be retried, got %v", err)
	}
}
