package application

import (
	"context"
	"errors"
	"testing"
)

type fakeAnimaticVisual struct {
	project string
	build   int
	result  AnimaticResult
	n       int
	err     error
}

func (f *fakeAnimaticVisual) SaveAnimaticResult(_ context.Context, projectID string, buildNo int, r AnimaticResult) error {
	f.project, f.build, f.result = projectID, buildNo, r
	f.n++
	return f.err
}

func TestAnimaticDispatchQueuesThePlanForVideoAssembly(t *testing.T) {
	c := &captureCommands{}
	plan := map[string]interface{}{"shots": []interface{}{map[string]interface{}{"shot_id": "SH-001"}}, "labels": true}
	if err := NewAnimaticUseCase(&fakeAnimaticVisual{}, c).Dispatch(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	if c.n != 1 || c.key != "video_assembly" || c.env.EventType != CommandAssembleAnimatic || c.env.ProjectID != "p1" || c.env.MessageID == "" {
		t.Fatalf("command = %+v key %q", c.env, c.key)
	}
	if c.env.Payload["build_no"] != 3 || c.env.Payload["event_type"] != CommandAssembleAnimatic || c.env.Payload["labels"] != true || c.env.Payload["shots"] == nil {
		t.Errorf("the plan should travel as given with the build number, got %+v", c.env.Payload)
	}
	if _, ok := plan["build_no"]; ok {
		t.Error("the caller's plan should not be changed")
	}
}

func TestAnimaticDispatchRefusesMissingBuildOrPlan(t *testing.T) {
	uc := NewAnimaticUseCase(&fakeAnimaticVisual{}, &captureCommands{})
	if err := uc.Dispatch(context.Background(), "p1", 0, map[string]interface{}{"shots": 1}); !errors.Is(err, ErrInvalidAnimaticRequest) {
		t.Errorf("no build number should be refused, got %v", err)
	}
	if err := uc.Dispatch(context.Background(), "p1", 1, nil); !errors.Is(err, ErrInvalidAnimaticRequest) {
		t.Errorf("no plan should be refused, got %v", err)
	}
}

func TestAnimaticEventsGoBackToVisualService(t *testing.T) {
	v := &fakeAnimaticVisual{}
	uc := NewAnimaticUseCase(v, &captureCommands{})
	err := uc.HandleEvent(context.Background(), "p1", EventAnimaticAssembled, map[string]interface{}{
		"build_no": float64(2), "video_path": "/shared/p1/animatic/animatic-v2.mp4", "voice_path": "/shared/p1/animatic/voiceover-temp-v2.wav", "duration_seconds": 26.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := AnimaticResult{Status: "ready", AnimaticPath: "/shared/p1/animatic/animatic-v2.mp4", VoiceoverPath: "/shared/p1/animatic/voiceover-temp-v2.wav", DurationSeconds: 26}
	if v.project != "p1" || v.build != 2 || v.result != want {
		t.Errorf("visual-service got %s build %d %+v", v.project, v.build, v.result)
	}

	if err := uc.HandleEvent(context.Background(), "p1", EventAnimaticAssemblyFailed, map[string]interface{}{"build_no": float64(2), "error_message": "thiếu khung SH-002"}); err != nil {
		t.Fatal(err)
	}
	if v.result.Status != "failed" || v.result.Error != "thiếu khung SH-002" {
		t.Errorf("a failed build should be reported failed with its reason, got %+v", v.result)
	}
}

func TestAnimaticEventWithoutFilesOrBuildIsAnError(t *testing.T) {
	v := &fakeAnimaticVisual{}
	uc := NewAnimaticUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventAnimaticAssembled, map[string]interface{}{"build_no": float64(1)}); err == nil {
		t.Error("a ready build without file paths should be an error")
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{}, "dead"); !errors.Is(err, ErrInvalidAnimaticRequest) {
		t.Errorf("no build number should be ErrInvalidAnimaticRequest, got %v", err)
	}
	if v.n != 0 {
		t.Errorf("nothing should reach visual-service, got %d calls", v.n)
	}
}
