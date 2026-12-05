package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"orchestrator/internal/domain"
)

// Command and events of an animatic build, which belongs to no saga.
const (
	CommandAssembleAnimatic     = "assemble_animatic"
	EventAnimaticAssembled      = "animatic_assembled"
	EventAnimaticAssemblyFailed = "animatic_assembly_failed"
	animaticRoutingKey          = "video_assembly"
	animaticUndeliveredFallback = "video-assembly không dựng được animatic"
	animaticBuildStatusReady    = "ready"
	animaticBuildStatusFailed   = "failed"
)

// ErrInvalidAnimaticRequest is a dispatch with no build number or no plan.
var ErrInvalidAnimaticRequest = errors.New("yêu cầu dựng animatic không hợp lệ")

// IsAnimaticEvent reports whether eventType answers an assemble_animatic command.
func IsAnimaticEvent(eventType string) bool {
	return eventType == EventAnimaticAssembled || eventType == EventAnimaticAssemblyFailed
}

// AnimaticResult is what video-assembly made of one build, as visual-service records it.
type AnimaticResult struct {
	Status          string  `json:"status"`
	AnimaticPath    string  `json:"animatic_path"`
	VoiceoverPath   string  `json:"voiceover_temp_path"`
	DurationSeconds float64 `json:"duration_seconds"`
	Error           string  `json:"error"`
}

// AnimaticVisualPort hands the outcome of a build back to visual-service, the
// owner of step 14.
type AnimaticVisualPort interface {
	SaveAnimaticResult(ctx context.Context, projectID string, buildNo int, result AnimaticResult) error
}

// AnimaticUseCase relays an animatic build from visual-service to
// video-assembly outside any saga and hands the answer back. See ADR-0061.
type AnimaticUseCase struct {
	visual   AnimaticVisualPort
	commands domain.CommandPublisherPort
	now      func() time.Time
}

// NewAnimaticUseCase wires the use case. commands is the Outbox-backed publisher.
func NewAnimaticUseCase(visual AnimaticVisualPort, commands domain.CommandPublisherPort) *AnimaticUseCase {
	return &AnimaticUseCase{visual: visual, commands: commands, now: time.Now}
}

// Dispatch queues the assemble_animatic command of build buildNo with the plan
// visual-service computed; video-assembly follows the plan as given.
func (uc *AnimaticUseCase) Dispatch(ctx context.Context, projectID string, buildNo int, plan map[string]interface{}) error {
	if buildNo < 1 || len(plan) == 0 {
		return ErrInvalidAnimaticRequest
	}
	payload := make(map[string]interface{}, len(plan)+2)
	for k, v := range plan {
		payload[k] = v
	}
	payload["event_type"], payload["build_no"] = CommandAssembleAnimatic, buildNo
	id := newUUID()
	if err := uc.commands.PublishCommand(ctx, animaticRoutingKey, domain.Envelope{
		MessageID: id,
		SagaID:    id,
		ProjectID: projectID,
		EventType: CommandAssembleAnimatic,
		Payload:   payload,
		Timestamp: uc.now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		return fmt.Errorf("publish assemble_animatic: %w", err)
	}
	return nil
}

// HandleEvent hands video-assembly's answer for one build to visual-service.
func (uc *AnimaticUseCase) HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error {
	buildNo, err := buildNoOf(payload)
	if err != nil {
		return fmt.Errorf("event %s: %w", eventType, err)
	}
	if eventType == EventAnimaticAssemblyFailed {
		reason, _ := payload["error_message"].(string)
		if reason == "" {
			reason = animaticUndeliveredFallback
		}
		return uc.visual.SaveAnimaticResult(ctx, projectID, buildNo, AnimaticResult{Status: animaticBuildStatusFailed, Error: reason})
	}
	r := AnimaticResult{Status: animaticBuildStatusReady}
	r.AnimaticPath, _ = payload["video_path"].(string)
	r.VoiceoverPath, _ = payload["voice_path"].(string)
	r.DurationSeconds, _ = payload["duration_seconds"].(float64)
	if r.AnimaticPath == "" || r.VoiceoverPath == "" {
		return fmt.Errorf("event %s: thiếu đường dẫn file", eventType)
	}
	return uc.visual.SaveAnimaticResult(ctx, projectID, buildNo, r)
}

// FailUndelivered marks the build failed when its command or answer could not
// be handled: dead-lettered, or the answer kept failing.
func (uc *AnimaticUseCase) FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error {
	buildNo, err := buildNoOf(payload)
	if err != nil {
		return err
	}
	return uc.visual.SaveAnimaticResult(ctx, projectID, buildNo, AnimaticResult{Status: animaticBuildStatusFailed, Error: reason})
}

// buildNoOf reads build_no, a JSON number, from a command or event payload.
func buildNoOf(payload map[string]interface{}) (int, error) {
	switch v := payload["build_no"].(type) {
	case float64:
		if v >= 1 && v == float64(int(v)) {
			return int(v), nil
		}
	case int:
		if v >= 1 {
			return v, nil
		}
	}
	return 0, fmt.Errorf("%w: thiếu build_no", ErrInvalidAnimaticRequest)
}
