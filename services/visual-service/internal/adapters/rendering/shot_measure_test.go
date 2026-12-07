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
)

func measureServer(t *testing.T, status int, answer string, got *map[string]any) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/projects/p1/animation/measure" || r.Method != http.MethodPost {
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

func TestMeasureShotPostsThePathAndReadsTheNumbers(t *testing.T) {
	var got map[string]any
	c := measureServer(t, 200, `{"duration_seconds":5.017,"fps":60,"width":1920,"height":1080,"has_video":true,"has_audio":false,
		"video_codec":"h264","black_segments":[{"start":0,"end":0.5}],"freeze_segments":[]}`, &got)
	m, err := c.MeasureShot(context.Background(), "p1", "/shared/p1/animation/v1/shots/SH-001_v1.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if got["video_path"] != "/shared/p1/animation/v1/shots/SH-001_v1.mp4" || len(got) != 1 {
		t.Errorf("posted %v", got)
	}
	if m.DurationSeconds != 5.017 || m.FPS != 60 || m.Width != 1920 || !m.HasVideo || m.HasAudio || m.VideoCodec != "h264" ||
		len(m.BlackSegments) != 1 || m.BlackSegments[0].End != 0.5 || m.FreezeSegments == nil {
		t.Errorf("measurement %+v", m)
	}
	c = measureServer(t, 200, `{"duration_seconds":1,"has_video":false,"has_audio":true}`, &got)
	if m, err = c.MeasureShot(context.Background(), "p1", "/shared/p1/animation/x.mp4"); err != nil || m.BlackSegments == nil || m.FreezeSegments == nil {
		t.Errorf("absent lists are empty: %+v %v", m, err)
	}
}

func TestMeasureShotRefusalsAreMeasureFailures(t *testing.T) {
	for status, answer := range map[int]string{
		400: `{"error":"video_path phải nằm dưới /shared/p1/animation/"}`,
		404: `{"error":"không có file"}`,
		422: `{"error":"ffprobe không đọc được file"}`,
		503: `{"error":"ffmpeg không chạy được"}`,
		200: `not json`,
	} {
		var got map[string]any
		_, err := measureServer(t, status, answer, &got).MeasureShot(context.Background(), "p1", "/shared/p1/animation/x.mp4")
		if !errors.Is(err, application.ErrShotMeasureFailed) || !errors.Is(err, application.ErrRenderingFailed) {
			t.Errorf("%d: want a measure failure, got %v", status, err)
			continue
		}
		if !strings.HasPrefix(err.Error(), "rendering không đo được mp4 của shot") || strings.Contains(err.Error(), "font") {
			t.Errorf("%d: the error says what failed: %v", status, err)
		}
		if status != 200 && !strings.Contains(err.Error(), strings.Split(strings.Split(answer, `"error":"`)[1], `"`)[0]) {
			t.Errorf("%d: the error carries rendering's reason: %v", status, err)
		}
	}
	var got map[string]any
	if _, err := measureServer(t, 200, `{"duration_seconds":-1}`, &got).MeasureShot(context.Background(), "p1", "/x"); !errors.Is(err, application.ErrShotMeasureFailed) {
		t.Errorf("negative numbers: %v", err)
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	dead := NewClient(srv.URL, time.Second)
	srv.Close()
	if _, err := dead.MeasureShot(context.Background(), "p1", "/x"); !errors.Is(err, application.ErrShotMeasureFailed) || strings.Contains(err.Error(), "font") {
		t.Errorf("unreachable: %v", err)
	}
}
