package application

import (
	"context"
	"errors"
	"testing"
)

type fakePictureLockVisual struct {
	build  int
	result PictureLockResult
	n      int
	err    error
}

func (f *fakePictureLockVisual) SavePictureLockResult(_ context.Context, _ string, buildNo int, r PictureLockResult) error {
	f.build, f.result = buildNo, r
	f.n++
	return f.err
}

func TestPictureLockDispatchQueuesThePlanForVideoAssembly(t *testing.T) {
	c := &captureCommands{}
	uc := NewPictureLockUseCase(&fakePictureLockVisual{}, c)
	plan := map[string]interface{}{"output": map[string]interface{}{}, "clips": []interface{}{}, "narration": map[string]interface{}{}}
	if err := uc.Dispatch(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	if c.n != 1 || c.key != "video_assembly" || c.env.EventType != CommandAssemblePictureLock || c.env.ProjectID != "p1" ||
		c.env.MessageID == "" || c.env.SagaID == "" {
		t.Fatalf("command = %+v key %q", c.env, c.key)
	}
	if c.env.Payload["build_no"] != 3 || c.env.Payload["event_type"] != CommandAssemblePictureLock || c.env.Payload["clips"] == nil ||
		c.env.Payload["output"] == nil || c.env.Payload["narration"] == nil {
		t.Errorf("the plan should travel as given with the build number, got %+v", c.env.Payload)
	}
	if _, ok := plan["build_no"]; ok {
		t.Error("the caller's plan should not be changed")
	}
	if err := uc.Dispatch(context.Background(), "p1", 0, plan); !errors.Is(err, ErrInvalidPictureLockRequest) {
		t.Errorf("no build number should be refused, got %v", err)
	}
	if err := uc.Dispatch(context.Background(), "p1", 1, nil); !errors.Is(err, ErrInvalidPictureLockRequest) {
		t.Errorf("no plan should be refused, got %v", err)
	}
	if c.n != 1 {
		t.Errorf("a refused request should publish nothing, got %d commands", c.n)
	}
}

func TestPictureLockEventsGoBackToVisualService(t *testing.T) {
	v := &fakePictureLockVisual{}
	uc := NewPictureLockUseCase(v, &captureCommands{})
	err := uc.HandleEvent(context.Background(), "p1", EventPictureLockAssembled, map[string]interface{}{
		"build_no": float64(2), "video_path": "/shared/p1/edit/v1/b2/picture-lock-v1.mp4",
		"voice_path": "/shared/p1/edit/v1/b2/voiceover-v1.wav", "project_path": "/shared/p1/edit/v1/b2/edit-project",
		"duration_seconds": 12.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := PictureLockResult{Status: "ready", VideoPath: "/shared/p1/edit/v1/b2/picture-lock-v1.mp4",
		VoicePath: "/shared/p1/edit/v1/b2/voiceover-v1.wav", ProjectPath: "/shared/p1/edit/v1/b2/edit-project", DurationSeconds: 12}
	if v.build != 2 || v.result != want {
		t.Errorf("visual-service got build %d %+v", v.build, v.result)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventPictureLockAssemblyFailed,
		map[string]interface{}{"build_no": float64(2), "error_message": "thiếu file clip"}); err != nil {
		t.Fatal(err)
	}
	if v.result != (PictureLockResult{Status: "failed", Error: "thiếu file clip"}) {
		t.Errorf("a failed build should carry its reason, got %+v", v.result)
	}
}

func TestPictureLockIncompleteEventsAndUndeliveredCommands(t *testing.T) {
	v := &fakePictureLockVisual{}
	uc := NewPictureLockUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventPictureLockAssembled, map[string]interface{}{"build_no": float64(1)}); err == nil {
		t.Error("a ready build without files should be an error")
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{}, "dead"); !errors.Is(err, ErrInvalidPictureLockRequest) {
		t.Errorf("no build number should be ErrInvalidPictureLockRequest, got %v", err)
	}
	if v.n != 0 {
		t.Errorf("nothing should reach visual-service, got %d calls", v.n)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"build_no": float64(7)}, "dead-letter"); err != nil {
		t.Fatal(err)
	}
	if v.build != 7 || v.result.Status != "failed" || v.result.Error != "dead-letter" {
		t.Errorf("got build %d %+v", v.build, v.result)
	}
	v.err = errors.New("visual-service down")
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"build_no": 7}, "x"); err == nil {
		t.Error("a visual-service error must surface so the delivery is retried")
	}
}
