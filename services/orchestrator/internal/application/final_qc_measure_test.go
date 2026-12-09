package application

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeFinalQCMeasureVisual struct {
	measure int
	result  FinalQCMeasureResult
	n       int
	err     error
}

func (f *fakeFinalQCMeasureVisual) SaveFinalQCMeasureResult(_ context.Context, _ string, measureNo int, r FinalQCMeasureResult) error {
	f.measure, f.result = measureNo, r
	f.n++
	return f.err
}

func TestFinalQCMeasureDispatchQueuesThePlanForVideoAssembly(t *testing.T) {
	c := &captureCommands{}
	uc := NewFinalQCMeasureUseCase(&fakeFinalQCMeasureVisual{}, c)
	plan := map[string]interface{}{"video_path": "/shared/p1/sound/v1/m2/video-with-final-audio.mp4",
		"black": map[string]interface{}{"min_seconds": 0.1}}
	if err := uc.Dispatch(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	if c.n != 1 || c.key != "video_assembly" || c.env.EventType != "measure_final_video" || c.env.ProjectID != "p1" ||
		c.env.MessageID == "" || c.env.SagaID == "" {
		t.Fatalf("command = %+v key %q", c.env, c.key)
	}
	if c.env.Payload["measure_no"] != 3 || c.env.Payload["event_type"] != "measure_final_video" ||
		c.env.Payload["video_path"] != plan["video_path"] || c.env.Payload["black"] == nil {
		t.Errorf("the plan should travel as given with the measure number, got %+v", c.env.Payload)
	}
	if _, ok := plan["measure_no"]; ok {
		t.Error("the caller's plan should not be changed")
	}
	if err := uc.Dispatch(context.Background(), "p1", 0, plan); !errors.Is(err, ErrInvalidFinalQCMeasureRequest) {
		t.Errorf("no measure number should be refused, got %v", err)
	}
	if err := uc.Dispatch(context.Background(), "p1", 1, nil); !errors.Is(err, ErrInvalidFinalQCMeasureRequest) {
		t.Errorf("no plan should be refused, got %v", err)
	}
	if c.n != 1 {
		t.Errorf("a refused request should publish nothing, got %d commands", c.n)
	}
}

func TestFinalQCMeasureEventsGoBackToVisualService(t *testing.T) {
	v := &fakeFinalQCMeasureVisual{}
	uc := NewFinalQCMeasureUseCase(v, &captureCommands{})
	measurements := map[string]interface{}{"loudness": map[string]interface{}{"integrated_lufs": -14.0}}
	if err := uc.HandleEvent(context.Background(), "p1", EventFinalVideoMeasured,
		map[string]interface{}{"measure_no": float64(2), "measurements": measurements}); err != nil {
		t.Fatal(err)
	}
	if v.measure != 2 || !reflect.DeepEqual(v.result, FinalQCMeasureResult{Status: "ready", Measurements: measurements}) {
		t.Errorf("visual-service got measure %d %+v", v.measure, v.result)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventFinalVideoMeasureFailed,
		map[string]interface{}{"measure_no": float64(2), "error_message": "không có file"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v.result, FinalQCMeasureResult{Status: "failed", Error: "không có file"}) {
		t.Errorf("a failed measurement should carry its reason, got %+v", v.result)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventFinalVideoMeasureFailed,
		map[string]interface{}{"measure_no": float64(2)}); err != nil {
		t.Fatal(err)
	}
	if v.result.Error == "" {
		t.Error("a failure with no reason should still say why")
	}
}

func TestFinalQCMeasureEventsWithoutNumberAndUndeliveredCommands(t *testing.T) {
	v := &fakeFinalQCMeasureVisual{}
	uc := NewFinalQCMeasureUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventFinalVideoMeasured, map[string]interface{}{}); !errors.Is(err, ErrInvalidFinalQCMeasureRequest) {
		t.Errorf("an answer without measure_no should be refused, got %v", err)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{}, "x"); !errors.Is(err, ErrInvalidFinalQCMeasureRequest) {
		t.Errorf("a command without measure_no cannot be failed, got %v", err)
	}
	if v.n != 0 {
		t.Errorf("nothing should reach visual-service, got %d calls", v.n)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"measure_no": 4}, "hết hạn"); err != nil {
		t.Fatal(err)
	}
	if v.measure != 4 || !reflect.DeepEqual(v.result, FinalQCMeasureResult{Status: "failed", Error: "hết hạn"}) {
		t.Errorf("got measure %d %+v", v.measure, v.result)
	}
	v.err = errors.New("visual-service down")
	if err := uc.HandleEvent(context.Background(), "p1", EventFinalVideoMeasured, map[string]interface{}{"measure_no": float64(1)}); err == nil {
		t.Error("a visual-service error must be returned so the answer is retried")
	}
}
