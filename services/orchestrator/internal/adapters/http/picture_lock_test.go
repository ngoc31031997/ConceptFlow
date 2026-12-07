package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orchestrator/internal/application"
)

type fakePictureLockDispatch struct {
	project string
	build   int
	plan    map[string]interface{}
}

func (f *fakePictureLockDispatch) Dispatch(_ context.Context, projectID string, buildNo int, plan map[string]interface{}) error {
	if buildNo < 1 || len(plan) == 0 {
		return application.ErrInvalidPictureLockRequest
	}
	f.project, f.build, f.plan = projectID, buildNo, plan
	return nil
}

func TestPictureLockRouteQueuesThePlanOrRefusesIt(t *testing.T) {
	f := &fakePictureLockDispatch{}
	h := NewRouter(nil, nil, nil, nil, nil, nil).WithPictureLock(f).Handler()
	cases := []struct {
		body   string
		status int
	}{
		{`{"build_no":3,"plan":{"output":{},"clips":[],"narration":{}}}`, http.StatusAccepted},
		{`{"plan":{"output":{}}}`, http.StatusBadRequest},
		{`{"build_no":3}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/v1/projects/p1/picture-lock", strings.NewReader(c.body)))
		if w.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.body, w.Code, c.status)
		}
	}
	if f.project != "p1" || f.build != 3 || len(f.plan) != 3 {
		t.Errorf("dispatched %s build %d %+v", f.project, f.build, f.plan)
	}
}
