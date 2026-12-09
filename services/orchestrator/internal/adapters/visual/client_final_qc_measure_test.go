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

func TestSaveFinalQCMeasureResult_PostsExactlyTheContractKeys(t *testing.T) {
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

	err := NewClient(srv.URL, time.Second).SaveFinalQCMeasureResult(context.Background(), "p1", 2, application.FinalQCMeasureResult{
		Status: "ready", Measurements: map[string]interface{}{"video": map[string]interface{}{"width": 1920}}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"status": "ready", "error": "",
		"measurements": map[string]interface{}{"video": map[string]interface{}{"width": float64(1920)}}}
	if path != "/internal/v1/visual/p1/final-qc/measures/2/result" || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s %+v", path, got)
	}
}

func TestSaveFinalQCMeasureResult_RefusalsAndErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"finished measurement", http.StatusConflict, `{"error":"x","code":"measure_finished"}`, false},
		{"unknown measurement", http.StatusNotFound, `{"error":"x"}`, false},
		{"other conflict", http.StatusConflict, `{"error":"x","code":"final_qc_locked"}`, true},
		{"server error", http.StatusInternalServerError, `boom`, true},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		err := NewClient(srv.URL, time.Second).SaveFinalQCMeasureResult(context.Background(), "p1", 1,
			application.FinalQCMeasureResult{Status: "failed", Error: "x"})
		srv.Close()
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, wantErr %v", c.name, err, c.wantErr)
		}
	}
}
