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

func TestSaveSoundMixResult_PostsExactlyTheContractKeys(t *testing.T) {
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

	err := NewClient(srv.URL, time.Second).SaveSoundMixResult(context.Background(), "p1", 2, application.SoundMixResult{
		Status: "ready", FinalMixPath: "/shared/p1/sound/m.wav", VideoPath: "/shared/p1/sound/v.mp4",
		ProjectPath: "/shared/p1/sound/mix-project/", VoiceStemPath: "/shared/p1/sound/voice.wav",
		BedStemPath: "/shared/p1/sound/bed.wav", Measurements: map[string]interface{}{"channels": 2}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"status": "ready", "final_mix_path": "/shared/p1/sound/m.wav",
		"video_path": "/shared/p1/sound/v.mp4", "project_path": "/shared/p1/sound/mix-project/",
		"voice_stem_path": "/shared/p1/sound/voice.wav", "bed_stem_path": "/shared/p1/sound/bed.wav",
		"measurements": map[string]interface{}{"channels": float64(2)}, "error": ""}
	if path != "/internal/v1/visual/p1/sound/mixes/2/result" || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s %+v", path, got)
	}
}

func TestSaveSoundMixResult_RefusalsAndErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"finished mix", http.StatusConflict, `{"error":"x","code":"mix_finished"}`, false},
		{"unknown mix", http.StatusNotFound, `{"error":"x"}`, false},
		{"other conflict", http.StatusConflict, `{"error":"x","code":"draft_changed"}`, true},
		{"bad body", http.StatusBadRequest, `{"error":"x"}`, true},
		{"server error", http.StatusInternalServerError, "", true},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		err := NewClient(srv.URL, time.Second).SaveSoundMixResult(context.Background(), "p1", 1, application.SoundMixResult{Status: "failed"})
		srv.Close()
		if (err != nil) != c.wantErr {
			t.Errorf("%s: error = %v, want error %v", c.name, err, c.wantErr)
		}
	}
}
