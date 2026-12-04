package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestRunning_ABusyPartAnswersWhoHoldsIt(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	busy := &domain.UnitRunningError{Scope: "storyboard", Key: "A-001", RunID: "run-1", StartedAt: at}
	rec := storyboardRequest(&fakeStoryboard{err: fmt.Errorf("draw: %w", busy)}, "POST", "/v1/projects/p1/storyboard/lock", `{}`)
	var body struct {
		Error, Code string
		Running     application.RunningWork
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusConflict || body.Code != "unit_running" || body.Error != domain.ErrUnitRunning.Error() {
		t.Fatalf("want 409 unit_running, got %d %s", rec.Code, rec.Body.String())
	}
	if body.Running.Scope != "storyboard" || body.Running.Key != "A-001" || body.Running.RunID != "run-1" || !body.Running.StartedAt.Equal(at) {
		t.Errorf("the answer names the holder: %+v", body.Running)
	}
}

func TestRunning_AStoppedCommandAnswersRunCancelled(t *testing.T) {
	rec := storyboardRequest(&fakeStoryboard{err: fmt.Errorf("ask: %w", context.Canceled)}, "POST", "/v1/projects/p1/storyboard/lock", `{}`)
	var body struct{ Error, Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusConflict || body.Code != "run_cancelled" || body.Error == "" {
		t.Fatalf("want 409 run_cancelled, got %d %s", rec.Code, rec.Body.String())
	}
}

// fakeRegister holds one plan part and stops it on cancel.
type fakeRegister struct{ held bool }

func (f *fakeRegister) List(projectID string) []application.RunningWork {
	if !f.held || projectID != "p1" {
		return []application.RunningWork{}
	}
	return []application.RunningWork{{Scope: "plan", Key: "b1", RunID: "", StartedAt: time.Unix(0, 0)}}
}

func (f *fakeRegister) CancelKey(projectID, scope, key string) (bool, error) {
	if !f.held || projectID != "p1" || scope != "plan" || key != "b1" {
		return false, application.ErrNotRunning
	}
	f.held = false
	return true, nil
}

func TestRunning_ListsAndStopsTheCommandsOfAVideo(t *testing.T) {
	reg := &fakeRegister{held: true}
	h := NewRouter(nil).WithRunning(reg).Handler()
	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}

	var listed struct{ Running []application.RunningWork }
	_ = json.Unmarshal(do("GET", "/v1/projects/p1/visual/running").Body.Bytes(), &listed)
	if len(listed.Running) != 1 || listed.Running[0].Key != "b1" || listed.Running[0].Scope != "plan" {
		t.Fatalf("the running command is listed: %+v", listed)
	}
	rec := do("POST", "/v1/projects/p1/visual/running/plan/b1/cancel")
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"stopped\":true}\n" {
		t.Fatalf("the command is stopped: %d %s", rec.Code, rec.Body.String())
	}
	rec = do("POST", "/v1/projects/p1/visual/running/plan/b1/cancel")
	var body struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusNotFound || body.Code != "not_running" {
		t.Fatalf("nothing running: want 404 not_running, got %d %s", rec.Code, rec.Body.String())
	}
}
