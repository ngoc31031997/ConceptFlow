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

func TestSavePictureLockResult_PostsExactlyTheContractKeys(t *testing.T) {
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

	err := NewClient(srv.URL, time.Second).SavePictureLockResult(context.Background(), "p1", 2, application.PictureLockResult{
		Status: "ready", VideoPath: "/shared/p1/edit/v.mp4", VoicePath: "/shared/p1/edit/v.wav",
		ProjectPath: "/shared/p1/edit/edit-project", DurationSeconds: 12})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"status": "ready", "video_path": "/shared/p1/edit/v.mp4", "voice_path": "/shared/p1/edit/v.wav",
		"project_path": "/shared/p1/edit/edit-project", "duration_seconds": float64(12), "error": ""}
	if path != "/internal/v1/visual/p1/edit/builds/2/result" || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s %+v", path, got)
	}
}

func TestSavePictureLockResult_RefusalsAndErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"finished build", http.StatusConflict, `{"error":"x","code":"build_finished"}`, false},
		{"unknown build", http.StatusNotFound, `{"error":"x"}`, false},
		{"other conflict", http.StatusConflict, `{"error":"x","code":"draft_changed"}`, true},
		{"server error", http.StatusInternalServerError, "", true},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		err := NewClient(srv.URL, time.Second).SavePictureLockResult(context.Background(), "p1", 1, application.PictureLockResult{Status: "failed"})
		srv.Close()
		if (err != nil) != c.wantErr {
			t.Errorf("%s: error = %v, want error %v", c.name, err, c.wantErr)
		}
	}
}
