package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orchestrator/internal/application"
)

type fakeSoundMixDispatch struct {
	project string
	mix     int
	plan    map[string]interface{}
}

func (f *fakeSoundMixDispatch) Dispatch(_ context.Context, projectID string, mixNo int, plan map[string]interface{}) error {
	if mixNo < 1 || len(plan) == 0 {
		return application.ErrInvalidSoundMixRequest
	}
	f.project, f.mix, f.plan = projectID, mixNo, plan
	return nil
}

func TestSoundMixRouteQueuesThePlanOrRefusesIt(t *testing.T) {
	f := &fakeSoundMixDispatch{}
	h := NewRouter(nil, nil, nil, nil, nil, nil).WithSoundMix(f).Handler()
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"mix_no":2,"plan":{"tracks":[]}}`, http.StatusAccepted},
		{`{"plan":{"tracks":[]}}`, http.StatusBadRequest},
		{`{"mix_no":2}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/v1/projects/p1/sound-mix", strings.NewReader(c.body)))
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.body, w.Code, c.want)
		}
	}
	if f.project != "p1" || f.mix != 2 || f.plan["tracks"] == nil {
		t.Errorf("dispatched %q %d %+v", f.project, f.mix, f.plan)
	}
}
