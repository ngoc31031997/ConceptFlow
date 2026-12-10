package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"orchestrator/internal/domain"
)

// Command and events of a delivery publication, which belongs to no saga.
const (
	CommandPublishDelivery     = "publish_delivery"
	EventDeliveryPublished     = "delivery_published"
	EventDeliveryPublishFailed = "delivery_publish_failed"
	deliveryPublishRoutingKey  = "publisher"
	deliveryPublishUndelivered = "publisher không đăng được video bàn giao"
	deliveryResultPublished    = "published"
)

// ErrInvalidDeliveryPublishRequest is a dispatch with a missing field, or a
// message that does not say which publication it belongs to or, for a
// published answer, where the video is.
var ErrInvalidDeliveryPublishRequest = errors.New("yêu cầu đăng video bàn giao không hợp lệ")

// IsDeliveryPublishEvent reports whether eventType answers a publish_delivery
// command.
func IsDeliveryPublishEvent(eventType string) bool {
	return eventType == EventDeliveryPublished || eventType == EventDeliveryPublishFailed
}

// DeliveryPublishRequest is what visual-service asks the publisher to upload:
// the locked manifest version and the channel settings. Files and texts come
// from the locked manifest, not from the command. PublishAt is an RFC 3339
// time or null; a missing ChannelID means the default channel.
type DeliveryPublishRequest struct {
	PublishNo       int     `json:"publish_no"`
	ManifestVersion int     `json:"manifest_version"`
	OutputID        string  `json:"output_id"`
	ChannelID       *string `json:"channel_id"`
	Visibility      string  `json:"visibility"`
	PublishAt       *string `json:"publish_at"`
}

// DeliveryPublishResult is what the publisher made of one publication, as
// visual-service records it.
type DeliveryPublishResult struct {
	Status          string `json:"status"`
	YoutubeVideoURL string `json:"youtube_video_url"`
	CaptionStatus   string `json:"caption_status"`
	Error           string `json:"error"`
}

// DeliveryPublishVisualPort hands the outcome of a publication back to
// visual-service, the owner of step 21.
type DeliveryPublishVisualPort interface {
	SaveDeliveryPublishResult(ctx context.Context, projectID string, publishNo int, result DeliveryPublishResult) error
}

// DeliveryPublishUseCase relays a publication from visual-service to the
// publisher outside any saga and hands the answer back. See ADR-0068.
type DeliveryPublishUseCase struct {
	visual   DeliveryPublishVisualPort
	commands domain.CommandPublisherPort
	now      func() time.Time
}

// NewDeliveryPublishUseCase wires the use case. commands is the Outbox-backed publisher.
func NewDeliveryPublishUseCase(visual DeliveryPublishVisualPort, commands domain.CommandPublisherPort) *DeliveryPublishUseCase {
	return &DeliveryPublishUseCase{visual: visual, commands: commands, now: time.Now}
}

// Dispatch queues the publish_delivery command. It carries only the request's
// fields and leaves the project's status alone.
func (uc *DeliveryPublishUseCase) Dispatch(ctx context.Context, projectID string, req DeliveryPublishRequest) error {
	if req.PublishNo < 1 || req.ManifestVersion < 1 || strings.TrimSpace(req.OutputID) == "" || strings.TrimSpace(req.Visibility) == "" {
		return ErrInvalidDeliveryPublishRequest
	}
	payload := map[string]interface{}{
		"event_type":       CommandPublishDelivery,
		"publish_no":       req.PublishNo,
		"manifest_version": req.ManifestVersion,
		"output_id":        req.OutputID,
		"visibility":       req.Visibility,
		"publish_at":       req.PublishAt,
	}
	if req.ChannelID != nil && strings.TrimSpace(*req.ChannelID) != "" {
		payload["channel_id"] = *req.ChannelID
	}
	id := newUUID()
	if err := uc.commands.PublishCommand(ctx, deliveryPublishRoutingKey, domain.Envelope{
		MessageID: id,
		SagaID:    id,
		ProjectID: projectID,
		EventType: CommandPublishDelivery,
		Payload:   payload,
		Timestamp: uc.now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		return fmt.Errorf("publish publish_delivery: %w", err)
	}
	return nil
}

// HandleEvent hands the publisher's answer for one publication to
// visual-service. A published answer without the video link is refused rather
// than recorded as published; after the retries the publication is failed.
func (uc *DeliveryPublishUseCase) HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error {
	publishNo, err := positiveNumberOf(payload, "publish_no", ErrInvalidDeliveryPublishRequest)
	if err != nil {
		return fmt.Errorf("event %s: %w", eventType, err)
	}
	if eventType == EventDeliveryPublishFailed {
		reason, _ := payload["error_message"].(string)
		if reason == "" {
			reason = deliveryPublishUndelivered
		}
		return uc.visual.SaveDeliveryPublishResult(ctx, projectID, publishNo, DeliveryPublishResult{Status: deliveryResultStatusFailed, Error: reason})
	}
	link, _ := payload["youtube_video_url"].(string)
	if strings.TrimSpace(link) == "" {
		return fmt.Errorf("event %s: %w: thiếu youtube_video_url", eventType, ErrInvalidDeliveryPublishRequest)
	}
	caption, _ := payload["caption_status"].(string)
	return uc.visual.SaveDeliveryPublishResult(ctx, projectID, publishNo, DeliveryPublishResult{
		Status: deliveryResultPublished, YoutubeVideoURL: link, CaptionStatus: caption,
	})
}

// FailUndelivered marks the publication failed when its command or answer could
// not be handled: dead-lettered, or the answer kept failing.
func (uc *DeliveryPublishUseCase) FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error {
	publishNo, err := positiveNumberOf(payload, "publish_no", ErrInvalidDeliveryPublishRequest)
	if err != nil {
		return err
	}
	return uc.visual.SaveDeliveryPublishResult(ctx, projectID, publishNo, DeliveryPublishResult{Status: deliveryResultStatusFailed, Error: reason})
}
