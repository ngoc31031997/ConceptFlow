package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"orchestrator/internal/domain"
)

// Command and events of a final-video measurement, which belongs to no saga.
const (
	CommandMeasureFinalVideo     = "measure_final_video"
	EventFinalVideoMeasured      = "final_video_measured"
	EventFinalVideoMeasureFailed = "final_video_measure_failed"
	finalQCMeasureRoutingKey     = "video_assembly"
	finalQCMeasureUndelivered    = "video-assembly không đo được video cuối"
	finalQCMeasureReady          = "ready"
	finalQCMeasureFailed         = "failed"
)

// ErrInvalidFinalQCMeasureRequest is a dispatch with no measure number or no
// plan, or a message that does not say which measurement it belongs to.
var ErrInvalidFinalQCMeasureRequest = errors.New("yêu cầu đo video cuối không hợp lệ")

// IsFinalQCMeasureEvent reports whether eventType answers a
// measure_final_video command.
func IsFinalQCMeasureEvent(eventType string) bool {
	return eventType == EventFinalVideoMeasured || eventType == EventFinalVideoMeasureFailed
}

// FinalQCMeasureResult is what video-assembly made of one measurement, as
// visual-service records it. Measurements travel as video-assembly sent them;
// a value it could not measure is absent.
type FinalQCMeasureResult struct {
	Status       string                 `json:"status"`
	Measurements map[string]interface{} `json:"measurements"`
	Error        string                 `json:"error"`
}

// FinalQCMeasureVisualPort hands the outcome of a measurement back to
// visual-service, the owner of step 20.
type FinalQCMeasureVisualPort interface {
	SaveFinalQCMeasureResult(ctx context.Context, projectID string, measureNo int, result FinalQCMeasureResult) error
}

// FinalQCMeasureUseCase relays a final-video measurement from visual-service to
// video-assembly outside any saga and hands the answer back. See ADR-0067.
type FinalQCMeasureUseCase struct {
	visual   FinalQCMeasureVisualPort
	commands domain.CommandPublisherPort
	now      func() time.Time
}

// NewFinalQCMeasureUseCase wires the use case. commands is the Outbox-backed publisher.
func NewFinalQCMeasureUseCase(visual FinalQCMeasureVisualPort, commands domain.CommandPublisherPort) *FinalQCMeasureUseCase {
	return &FinalQCMeasureUseCase{visual: visual, commands: commands, now: time.Now}
}

// Dispatch queues the measure_final_video command of measurement measureNo
// with the plan (video path and black-detection thresholds) visual-service
// computed; video-assembly follows the plan as given.
func (uc *FinalQCMeasureUseCase) Dispatch(ctx context.Context, projectID string, measureNo int, plan map[string]interface{}) error {
	if measureNo < 1 || len(plan) == 0 {
		return ErrInvalidFinalQCMeasureRequest
	}
	payload := make(map[string]interface{}, len(plan)+2)
	for k, v := range plan {
		payload[k] = v
	}
	payload["event_type"], payload["measure_no"] = CommandMeasureFinalVideo, measureNo
	id := newUUID()
	if err := uc.commands.PublishCommand(ctx, finalQCMeasureRoutingKey, domain.Envelope{
		MessageID: id,
		SagaID:    id,
		ProjectID: projectID,
		EventType: CommandMeasureFinalVideo,
		Payload:   payload,
		Timestamp: uc.now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		return fmt.Errorf("publish measure_final_video: %w", err)
	}
	return nil
}

// HandleEvent hands video-assembly's answer for one measurement to
// visual-service. A measured answer is passed on even when some fields are
// absent: visual-service's checks report what is missing.
func (uc *FinalQCMeasureUseCase) HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error {
	measureNo, err := measureNoOf(payload)
	if err != nil {
		return fmt.Errorf("event %s: %w", eventType, err)
	}
	if eventType == EventFinalVideoMeasureFailed {
		reason, _ := payload["error_message"].(string)
		if reason == "" {
			reason = finalQCMeasureUndelivered
		}
		return uc.visual.SaveFinalQCMeasureResult(ctx, projectID, measureNo, FinalQCMeasureResult{Status: finalQCMeasureFailed, Error: reason})
	}
	measurements, _ := payload["measurements"].(map[string]interface{})
	return uc.visual.SaveFinalQCMeasureResult(ctx, projectID, measureNo, FinalQCMeasureResult{Status: finalQCMeasureReady, Measurements: measurements})
}

// FailUndelivered marks the measurement failed when its command or answer could
// not be handled: dead-lettered, or the answer kept failing.
func (uc *FinalQCMeasureUseCase) FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error {
	measureNo, err := measureNoOf(payload)
	if err != nil {
		return err
	}
	return uc.visual.SaveFinalQCMeasureResult(ctx, projectID, measureNo, FinalQCMeasureResult{Status: finalQCMeasureFailed, Error: reason})
}

// measureNoOf reads measure_no, a positive whole number, from a command or
// event payload.
func measureNoOf(payload map[string]interface{}) (int, error) {
	switch v := payload["measure_no"].(type) {
	case float64:
		if v >= 1 && v == float64(int(v)) {
			return int(v), nil
		}
	case int:
		if v >= 1 {
			return v, nil
		}
	}
	return 0, fmt.Errorf("%w: thiếu measure_no", ErrInvalidFinalQCMeasureRequest)
}
