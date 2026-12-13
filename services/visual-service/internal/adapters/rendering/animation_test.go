package rendering

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func timelineCheckServer(t *testing.T, status int, answer string, got *map[string]any) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/projects/p1/animation/timeline-check" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, time.Second)
}

func TestShotTimelineCheckPostsTheSceneAndReadsTheStill(t *testing.T) {
	var got map[string]any
	c := timelineCheckServer(t, 200, `{"errors":[],"png_base64":"iVBORw0KGgo="}`, &got)
	req := domain.ShotTimelineCheckRequest{ShotScene: domain.ShotScene{ShotID: "SH-001", DurationSeconds: 5, Kit: json.RawMessage(`{}`),
		Assets: []domain.ShotAssetFile{}, Tracks: []domain.DocumentTrack{}}, StillAtSeconds: 5}
	res, err := c.ShotTimelineCheck(context.Background(), "p1", req)
	if err != nil || res.PNGBase64 != "iVBORw0KGgo=" || res.Errors == nil {
		t.Fatalf("%+v %v", res, err)
	}
	if got["shot_id"] != "SH-001" || got["still_at_seconds"] != 5.0 || got["output"] != nil || got["frame"] == nil {
		t.Errorf("posted %v", got)
	}

	c = timelineCheckServer(t, 200, `{"errors":[{"code":"part_missing","action_id":"ACT-001","text":"không có Part arm"}],"png_base64":""}`, &got)
	res, err = c.ShotTimelineCheck(context.Background(), "p1", req)
	if err != nil || len(res.Errors) != 1 || res.Errors[0].Code != "part_missing" || res.Errors[0].ActionID != "ACT-001" {
		t.Errorf("builder errors: %+v %v", res, err)
	}
}

func TestShotTimelineCheckRefusalsAreRenderingFailures(t *testing.T) {
	for status, answer := range map[int]string{
		400: `{"error":"frame.placements cần ít nhất một placement"}`,
		503: `{"error":"bộ dựng cảnh không chạy được"}`,
		200: `not json`,
	} {
		var got map[string]any
		_, err := timelineCheckServer(t, status, answer, &got).ShotTimelineCheck(context.Background(), "p1", domain.ShotTimelineCheckRequest{})
		if !errors.Is(err, application.ErrRenderingFailed) {
			t.Errorf("%d: want ErrRenderingFailed, got %v", status, err)
			continue
		}
		if !errors.Is(err, application.ErrTimelineCheckFailed) || !strings.HasPrefix(err.Error(), "rendering không kiểm được timeline của shot") ||
			strings.Contains(err.Error(), "font") {
			t.Errorf("%d: the error says what failed: %v", status, err)
		}
		if status != 200 && !strings.Contains(err.Error(), "không") {
			t.Errorf("%d: the error carries rendering's reason: %v", status, err)
		}
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	dead := NewClient(srv.URL, time.Second)
	srv.Close()
	if _, err := dead.ShotTimelineCheck(context.Background(), "p1", domain.ShotTimelineCheckRequest{}); !errors.Is(err, application.ErrRenderingFailed) ||
		strings.Contains(err.Error(), "font") {
		t.Errorf("unreachable: %v", err)
	}
}

func TestCancelShotRenderPostsToTheBuildCancelRoute(t *testing.T) {
	var path, method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, method = r.URL.Path, r.Method
		_, _ = w.Write([]byte(`{"build_no":12,"building":true}`))
	}))
	t.Cleanup(srv.Close)
	if err := NewClient(srv.URL, time.Second).CancelShotRender(context.Background(), "p1", 12); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/internal/v1/projects/p1/animation/builds/12/cancel" {
		t.Errorf("posted %s %s", method, path)
	}
}

func TestCancelShotRenderRefusalsAreRenderingFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"build_no phải là số nguyên dương: 0"}`))
	}))
	t.Cleanup(srv.Close)
	err := NewClient(srv.URL, time.Second).CancelShotRender(context.Background(), "p1", 0)
	if !errors.Is(err, application.ErrShotRenderStopFailed) || !errors.Is(err, application.ErrRenderingFailed) ||
		!strings.Contains(err.Error(), "build_no phải là số nguyên dương") {
		t.Errorf("a refusal says what failed and why: %v", err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	c := NewClient(dead.URL, time.Second)
	dead.Close()
	err = c.CancelShotRender(context.Background(), "p1", 1)
	if !errors.Is(err, application.ErrShotRenderStopFailed) || strings.Contains(err.Error(), "font") {
		t.Errorf("no answer is a stop failure, not a font failure: %v", err)
	}
}
