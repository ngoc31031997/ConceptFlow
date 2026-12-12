package application

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeShotRenderVisual struct {
	project string
	build   int
	result  ShotRenderResult
	n       int
	err     error
}

func (f *fakeShotRenderVisual) SaveShotRenderResult(_ context.Context, projectID string, buildNo int, r ShotRenderResult) error {
	f.project, f.build, f.result = projectID, buildNo, r
	f.n++
	return f.err
}

func TestShotRenderDispatchQueuesThePlanForRendering(t *testing.T) {
	c := &captureCommands{}
	plan := map[string]interface{}{"shot_id": "SH-001", "tracks": []interface{}{}}
	if err := NewShotRenderUseCase(&fakeShotRenderVisual{}, c).Dispatch(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	if c.n != 1 || c.key != "rendering" || c.env.EventType != CommandRenderShot || c.env.ProjectID != "p1" || c.env.MessageID == "" {
		t.Fatalf("command = %+v key %q", c.env, c.key)
	}
	if c.env.Payload["build_no"] != 3 || c.env.Payload["event_type"] != CommandRenderShot || c.env.Payload["shot_id"] != "SH-001" {
		t.Errorf("the plan should travel as given with the build number, got %+v", c.env.Payload)
	}
	if _, ok := plan["build_no"]; ok {
		t.Error("the caller's plan should not be changed")
	}
}

func TestShotRenderDispatchRefusesMissingBuildOrPlan(t *testing.T) {
	c := &captureCommands{}
	uc := NewShotRenderUseCase(&fakeShotRenderVisual{}, c)
	if err := uc.Dispatch(context.Background(), "p1", 0, map[string]interface{}{"shot_id": "x"}); !errors.Is(err, ErrInvalidShotRenderRequest) {
		t.Errorf("no build number should be refused, got %v", err)
	}
	if err := uc.Dispatch(context.Background(), "p1", 1, nil); !errors.Is(err, ErrInvalidShotRenderRequest) {
		t.Errorf("no plan should be refused, got %v", err)
	}
	if c.n != 0 {
		t.Errorf("nothing should be published, got %d", c.n)
	}
}

func TestShotRenderEventsGoBackToVisualService(t *testing.T) {
	v := &fakeShotRenderVisual{}
	uc := NewShotRenderUseCase(v, &captureCommands{})
	assets := []interface{}{map[string]interface{}{"asset_id": "AST-1", "version": float64(1)}}
	err := uc.HandleEvent(context.Background(), "p1", EventShotRendered, map[string]interface{}{
		"build_no": float64(2), "video_path": "/shared/p1/animation/v1/shots/SH-001_v1.mp4",
		"poster_path": "/shared/p1/animation/v1/shots/SH-001_v1.png", "source_path": "/shared/p1/animation/v1/shots/SH-001_v1.json",
		"duration_seconds": 5.0, "used_assets": assets,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := ShotRenderResult{Status: "ready", VideoPath: "/shared/p1/animation/v1/shots/SH-001_v1.mp4", PosterPath: "/shared/p1/animation/v1/shots/SH-001_v1.png",
		SourcePath: "/shared/p1/animation/v1/shots/SH-001_v1.json", DurationSeconds: 5, UsedAssets: assets}
	if v.project != "p1" || v.build != 2 || !reflect.DeepEqual(v.result, want) {
		t.Errorf("visual-service got %s build %d %+v", v.project, v.build, v.result)
	}

	if err := uc.HandleEvent(context.Background(), "p1", EventShotRenderFailed, map[string]interface{}{"build_no": float64(2), "error_message": "thiếu file tài nguyên"}); err != nil {
		t.Fatal(err)
	}
	if v.result.Status != "failed" || v.result.Error != "thiếu file tài nguyên" {
		t.Errorf("a failed render should be reported failed with its reason, got %+v", v.result)
	}
}

func TestShotRenderEventWithoutFilesOrBuildIsAnError(t *testing.T) {
	v := &fakeShotRenderVisual{}
	uc := NewShotRenderUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventShotRendered, map[string]interface{}{"build_no": float64(1)}); err == nil {
		t.Error("a ready render without file paths should be an error")
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{}, "dead"); !errors.Is(err, ErrInvalidShotRenderRequest) {
		t.Errorf("no build number should be ErrInvalidShotRenderRequest, got %v", err)
	}
	if v.n != 0 {
		t.Errorf("nothing should reach visual-service, got %d calls", v.n)
	}
}

func TestShotRenderFailUndeliveredAndVisualErrors(t *testing.T) {
	v := &fakeShotRenderVisual{}
	uc := NewShotRenderUseCase(v, &captureCommands{})
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"build_no": 7}, "dead-letter"); err != nil {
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

func TestShotRenderStartedMarksTheBuildRunningAndNeverFailsIt(t *testing.T) {
	v := &fakeShotRenderVisual{}
	uc := NewShotRenderUseCase(v, &captureCommands{})
	if !IsShotRenderEvent(EventShotRenderStarted) {
		t.Fatal("the start of a build should be routed to the shot render use case")
	}
	started := map[string]interface{}{"event_type": EventShotRenderStarted, "build_no": float64(4)}
	if err := uc.HandleEvent(context.Background(), "p1", EventShotRenderStarted, started); err != nil {
		t.Fatal(err)
	}
	if v.build != 4 || !reflect.DeepEqual(v.result, ShotRenderResult{Status: "running"}) {
		t.Errorf("a started build should reach visual-service as running, got build %d %+v", v.build, v.result)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", started, "kept failing"); err != nil {
		t.Fatal(err)
	}
	if v.n != 1 {
		t.Errorf("a start that could not be recorded must not fail the build, got %d calls", v.n)
	}
}
