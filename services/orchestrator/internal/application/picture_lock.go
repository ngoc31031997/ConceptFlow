package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"orchestrator/internal/domain"
)

// Command and events of a picture lock build, which belongs to no saga.
const (
	CommandAssemblePictureLock     = "assemble_picture_lock"
	EventPictureLockAssembled      = "picture_lock_assembled"
	EventPictureLockAssemblyFailed = "picture_lock_assembly_failed"
	pictureLockRoutingKey          = "video_assembly"
	pictureLockUndelivered         = "video-assembly không dựng được picture lock"
	pictureLockStatusReady         = "ready"
	pictureLockStatusFailed        = "failed"
)

// ErrInvalidPictureLockRequest is a dispatch with no build number or no plan.
var ErrInvalidPictureLockRequest = errors.New("yêu cầu dựng picture lock không hợp lệ")

// IsPictureLockEvent reports whether eventType answers an assemble_picture_lock command.
func IsPictureLockEvent(eventType string) bool {
	return eventType == EventPictureLockAssembled || eventType == EventPictureLockAssemblyFailed
}

// PictureLockResult is what video-assembly made of one build, as visual-service
// records it. Paths are absolute.
type PictureLockResult struct {
	Status          string  `json:"status"`
	VideoPath       string  `json:"video_path"`
	VoicePath       string  `json:"voice_path"`
	ProjectPath     string  `json:"project_path"`
	DurationSeconds float64 `json:"duration_seconds"`
	Error           string  `json:"error"`
}

// PictureLockVisualPort hands the outcome of a build back to visual-service,
// the owner of step 18.
type PictureLockVisualPort interface {
	SavePictureLockResult(ctx context.Context, projectID string, buildNo int, result PictureLockResult) error
}

// PictureLockUseCase relays a picture lock build from visual-service to
// video-assembly outside any saga and hands the answer back. See ADR-0065.
type PictureLockUseCase struct {
	visual   PictureLockVisualPort
	commands domain.CommandPublisherPort
	now      func() time.Time
}

// NewPictureLockUseCase wires the use case. commands is the Outbox-backed publisher.
func NewPictureLockUseCase(visual PictureLockVisualPort, commands domain.CommandPublisherPort) *PictureLockUseCase {
	return &PictureLockUseCase{visual: visual, commands: commands, now: time.Now}
}

// Dispatch queues the assemble_picture_lock command of build buildNo with the
// plan visual-service computed; video-assembly follows the plan as given.
func (uc *PictureLockUseCase) Dispatch(ctx context.Context, projectID string, buildNo int, plan map[string]interface{}) error {
	if buildNo < 1 || len(plan) == 0 {
		return ErrInvalidPictureLockRequest
	}
	payload := make(map[string]interface{}, len(plan)+2)
	for k, v := range plan {
		payload[k] = v
	}
	payload["event_type"], payload["build_no"] = CommandAssemblePictureLock, buildNo
	id := newUUID()
	if err := uc.commands.PublishCommand(ctx, pictureLockRoutingKey, domain.Envelope{
		MessageID: id,
		SagaID:    id,
		ProjectID: projectID,
		EventType: CommandAssemblePictureLock,
		Payload:   payload,
		Timestamp: uc.now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		return fmt.Errorf("publish assemble_picture_lock: %w", err)
	}
	return nil
}

// HandleEvent hands video-assembly's answer for one build to visual-service.
func (uc *PictureLockUseCase) HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error {
	buildNo, err := pictureLockBuildNoOf(payload)
	if err != nil {
		return fmt.Errorf("event %s: %w", eventType, err)
	}
	if eventType == EventPictureLockAssemblyFailed {
		reason, _ := payload["error_message"].(string)
		if reason == "" {
			reason = pictureLockUndelivered
		}
		return uc.visual.SavePictureLockResult(ctx, projectID, buildNo, PictureLockResult{Status: pictureLockStatusFailed, Error: reason})
	}
	r := PictureLockResult{Status: pictureLockStatusReady}
	r.VideoPath, _ = payload["video_path"].(string)
	r.VoicePath, _ = payload["voice_path"].(string)
	r.ProjectPath, _ = payload["project_path"].(string)
	r.DurationSeconds, _ = payload["duration_seconds"].(float64)
	if r.VideoPath == "" || r.VoicePath == "" || r.ProjectPath == "" || r.DurationSeconds <= 0 {
		return fmt.Errorf("event %s: thiếu đường dẫn file hoặc thời lượng", eventType)
	}
	return uc.visual.SavePictureLockResult(ctx, projectID, buildNo, r)
}

// FailUndelivered marks the build failed when its command or answer could not
// be handled: dead-lettered, or the answer kept failing.
func (uc *PictureLockUseCase) FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error {
	buildNo, err := pictureLockBuildNoOf(payload)
	if err != nil {
		return err
	}
	return uc.visual.SavePictureLockResult(ctx, projectID, buildNo, PictureLockResult{Status: pictureLockStatusFailed, Error: reason})
}

// pictureLockBuildNoOf reads build_no from a command or event payload.
func pictureLockBuildNoOf(payload map[string]interface{}) (int, error) {
	n, err := buildNoOf(payload)
	if err != nil {
		return 0, fmt.Errorf("%w: thiếu build_no", ErrInvalidPictureLockRequest)
	}
	return n, nil
}
