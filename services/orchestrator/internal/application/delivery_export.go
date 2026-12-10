package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"orchestrator/internal/domain"
)

// Command and events of a delivery package export, which belongs to no saga.
const (
	CommandExportPackage       = "export_package"
	EventPackageExported       = "package_exported"
	EventPackageExportFailed   = "package_export_failed"
	deliveryExportRoutingKey   = "video_assembly"
	deliveryExportUndelivered  = "video-assembly không xuất được gói bàn giao"
	deliveryResultStatusReady  = "ready"
	deliveryResultStatusFailed = "failed"
)

// ErrInvalidDeliveryExportRequest is a dispatch with no export number or no
// plan, or a message that does not say which export it belongs to.
var ErrInvalidDeliveryExportRequest = errors.New("yêu cầu xuất gói bàn giao không hợp lệ")

// IsDeliveryExportEvent reports whether eventType answers an export_package
// command.
func IsDeliveryExportEvent(eventType string) bool {
	return eventType == EventPackageExported || eventType == EventPackageExportFailed
}

// DeliveryExportResult is what video-assembly made of one export, as
// visual-service records it. The package listing travels as video-assembly
// sent it; every key is always present.
type DeliveryExportResult struct {
	Status        string      `json:"status"`
	Dir           string      `json:"dir"`
	Files         interface{} `json:"files"`
	ChecksumsPath string      `json:"checksums_path"`
	Zip           interface{} `json:"zip"`
	Thumbnail     interface{} `json:"thumbnail"`
	SourceSHA256  string      `json:"source_sha256"`
	Verified      bool        `json:"verified"`
	Error         string      `json:"error"`
}

// DeliveryExportVisualPort hands the outcome of an export back to
// visual-service, the owner of step 21.
type DeliveryExportVisualPort interface {
	SaveDeliveryExportResult(ctx context.Context, projectID string, exportNo int, result DeliveryExportResult) error
}

// DeliveryExportUseCase relays a package export from visual-service to
// video-assembly outside any saga and hands the answer back. See ADR-0068.
type DeliveryExportUseCase struct {
	visual   DeliveryExportVisualPort
	commands domain.CommandPublisherPort
	now      func() time.Time
}

// NewDeliveryExportUseCase wires the use case. commands is the Outbox-backed publisher.
func NewDeliveryExportUseCase(visual DeliveryExportVisualPort, commands domain.CommandPublisherPort) *DeliveryExportUseCase {
	return &DeliveryExportUseCase{visual: visual, commands: commands, now: time.Now}
}

// Dispatch queues the export_package command of export exportNo with the plan
// visual-service computed; video-assembly follows the plan as given.
func (uc *DeliveryExportUseCase) Dispatch(ctx context.Context, projectID string, exportNo int, plan map[string]interface{}) error {
	if exportNo < 1 || len(plan) == 0 {
		return ErrInvalidDeliveryExportRequest
	}
	payload := make(map[string]interface{}, len(plan)+2)
	for k, v := range plan {
		payload[k] = v
	}
	payload["event_type"], payload["export_no"] = CommandExportPackage, exportNo
	id := newUUID()
	if err := uc.commands.PublishCommand(ctx, deliveryExportRoutingKey, domain.Envelope{
		MessageID: id,
		SagaID:    id,
		ProjectID: projectID,
		EventType: CommandExportPackage,
		Payload:   payload,
		Timestamp: uc.now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		return fmt.Errorf("publish export_package: %w", err)
	}
	return nil
}

// HandleEvent hands video-assembly's answer for one export to visual-service.
// A ready answer is passed on even when some fields are absent: visual-service
// reports what is missing.
func (uc *DeliveryExportUseCase) HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error {
	exportNo, err := positiveNumberOf(payload, "export_no", ErrInvalidDeliveryExportRequest)
	if err != nil {
		return fmt.Errorf("event %s: %w", eventType, err)
	}
	if eventType == EventPackageExportFailed {
		reason, _ := payload["error_message"].(string)
		if reason == "" {
			reason = deliveryExportUndelivered
		}
		return uc.visual.SaveDeliveryExportResult(ctx, projectID, exportNo, DeliveryExportResult{Status: deliveryResultStatusFailed, Error: reason})
	}
	dir, _ := payload["dir"].(string)
	checksums, _ := payload["checksums_path"].(string)
	source, _ := payload["source_sha256"].(string)
	verified, _ := payload["verified"].(bool)
	return uc.visual.SaveDeliveryExportResult(ctx, projectID, exportNo, DeliveryExportResult{
		Status:        deliveryResultStatusReady,
		Dir:           dir,
		Files:         payload["files"],
		ChecksumsPath: checksums,
		Zip:           payload["zip"],
		Thumbnail:     payload["thumbnail"],
		SourceSHA256:  source,
		Verified:      verified,
	})
}

// FailUndelivered marks the export failed when its command or answer could not
// be handled: dead-lettered, or the answer kept failing.
func (uc *DeliveryExportUseCase) FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error {
	exportNo, err := positiveNumberOf(payload, "export_no", ErrInvalidDeliveryExportRequest)
	if err != nil {
		return err
	}
	return uc.visual.SaveDeliveryExportResult(ctx, projectID, exportNo, DeliveryExportResult{Status: deliveryResultStatusFailed, Error: reason})
}

// positiveNumberOf reads key, a positive whole number, from a command or event
// payload; otherwise it returns invalid wrapped with the missing key.
func positiveNumberOf(payload map[string]interface{}, key string, invalid error) (int, error) {
	switch v := payload[key].(type) {
	case float64:
		if v >= 1 && v == float64(int(v)) {
			return int(v), nil
		}
	case int:
		if v >= 1 {
			return v, nil
		}
	}
	return 0, fmt.Errorf("%w: thiếu %s", invalid, key)
}
