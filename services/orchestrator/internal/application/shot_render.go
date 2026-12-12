package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"orchestrator/internal/domain"
)

// Command and events of a shot render, which belongs to no saga.
const (
	CommandRenderShot       = "render_shot"
	EventShotRenderStarted  = "shot_render_started"
	EventShotRendered       = "shot_rendered"
	EventShotRenderFailed   = "shot_render_failed"
	shotRenderRoutingKey    = "rendering"
	shotRenderUndelivered   = "rendering không dựng được shot"
	shotRenderStatusRunning = "running"
	shotRenderStatusReady   = "ready"
	shotRenderStatusFailed  = "failed"
)

// ErrInvalidShotRenderRequest is a dispatch with no build number or no plan.
var ErrInvalidShotRenderRequest = errors.New("yêu cầu dựng shot không hợp lệ")

// IsShotRenderEvent reports whether eventType answers a render_shot command:
// rendering started the build, or its outcome.
func IsShotRenderEvent(eventType string) bool {
	return eventType == EventShotRenderStarted || eventType == EventShotRendered || eventType == EventShotRenderFailed
}

// ShotRenderResult is what rendering made of one shot build, as visual-service
// records it.
type ShotRenderResult struct {
	Status          string        `json:"status"`
	VideoPath       string        `json:"video_path"`
	PosterPath      string        `json:"poster_path"`
	SourcePath      string        `json:"source_path"`
	DurationSeconds float64       `json:"duration_seconds"`
	UsedAssets      []interface{} `json:"used_assets"`
	Error           string        `json:"error"`
}

// ShotRenderVisualPort hands the outcome of a shot build back to
// visual-service, the owner of step 16.
type ShotRenderVisualPort interface {
	SaveShotRenderResult(ctx context.Context, projectID string, buildNo int, result ShotRenderResult) error
}

// ShotRenderUseCase relays a shot render from visual-service to rendering
// outside any saga and hands the answer back.
type ShotRenderUseCase struct {
	visual   ShotRenderVisualPort
	commands domain.CommandPublisherPort
	now      func() time.Time
}

// NewShotRenderUseCase wires the use case. commands is the Outbox-backed publisher.
func NewShotRenderUseCase(visual ShotRenderVisualPort, commands domain.CommandPublisherPort) *ShotRenderUseCase {
	return &ShotRenderUseCase{visual: visual, commands: commands, now: time.Now}
}

// Dispatch queues the render_shot command of build buildNo with the plan
// visual-service computed; rendering follows the plan as given.
func (uc *ShotRenderUseCase) Dispatch(ctx context.Context, projectID string, buildNo int, plan map[string]interface{}) error {
	if buildNo < 1 || len(plan) == 0 {
		return ErrInvalidShotRenderRequest
	}
	payload := make(map[string]interface{}, len(plan)+2)
	for k, v := range plan {
		payload[k] = v
	}
	payload["event_type"], payload["build_no"] = CommandRenderShot, buildNo
	id := newUUID()
	if err := uc.commands.PublishCommand(ctx, shotRenderRoutingKey, domain.Envelope{
		MessageID: id,
		SagaID:    id,
		ProjectID: projectID,
		EventType: CommandRenderShot,
		Payload:   payload,
		Timestamp: uc.now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		return fmt.Errorf("publish render_shot: %w", err)
	}
	return nil
}

// HandleEvent hands rendering's answer for one build to visual-service: that
// it started building it, or its outcome.
func (uc *ShotRenderUseCase) HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error {
	buildNo, err := shotBuildNoOf(payload)
	if err != nil {
		return fmt.Errorf("event %s: %w", eventType, err)
	}
	if eventType == EventShotRenderStarted {
		return uc.visual.SaveShotRenderResult(ctx, projectID, buildNo, ShotRenderResult{Status: shotRenderStatusRunning})
	}
	if eventType == EventShotRenderFailed {
		reason, _ := payload["error_message"].(string)
		if reason == "" {
			reason = shotRenderUndelivered
		}
		return uc.visual.SaveShotRenderResult(ctx, projectID, buildNo, ShotRenderResult{Status: shotRenderStatusFailed, Error: reason})
	}
	r := ShotRenderResult{Status: shotRenderStatusReady}
	r.VideoPath, _ = payload["video_path"].(string)
	r.PosterPath, _ = payload["poster_path"].(string)
	r.SourcePath, _ = payload["source_path"].(string)
	r.DurationSeconds, _ = payload["duration_seconds"].(float64)
	r.UsedAssets, _ = payload["used_assets"].([]interface{})
	if r.VideoPath == "" || r.PosterPath == "" || r.SourcePath == "" {
		return fmt.Errorf("event %s: thiếu đường dẫn file", eventType)
	}
	return uc.visual.SaveShotRenderResult(ctx, projectID, buildNo, r)
}

// FailUndelivered marks the build failed when its command or outcome could not
// be handled: dead-lettered, or the outcome kept failing. A start that could
// not be recorded fails nothing: the build's outcome still follows it.
func (uc *ShotRenderUseCase) FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error {
	if eventType, _ := payload["event_type"].(string); eventType == EventShotRenderStarted {
		return nil
	}
	buildNo, err := shotBuildNoOf(payload)
	if err != nil {
		return err
	}
	return uc.visual.SaveShotRenderResult(ctx, projectID, buildNo, ShotRenderResult{Status: shotRenderStatusFailed, Error: reason})
}

// shotBuildNoOf reads build_no from a command or event payload.
func shotBuildNoOf(payload map[string]interface{}) (int, error) {
	n, err := buildNoOf(payload)
	if err != nil {
		return 0, fmt.Errorf("%w: thiếu build_no", ErrInvalidShotRenderRequest)
	}
	return n, nil
}
