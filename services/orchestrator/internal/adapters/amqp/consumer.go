package amqp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"orchestrator/internal/application"
	"orchestrator/internal/domain"
)

// requeueBackoff is how long to wait before nacking a delivery back onto the
// queue. orchestrator.events has no per-message delivery-count limit (classic
// queue, not quorum), so requeue is still the mechanism for a retryable
// failure — and without a pause the broker hands the message straight back,
// producing a hot loop that pins a core and writes thousands of identical log
// lines per second. This does not make a permanent failure succeed; it makes
// the retries slow enough to read, and slow enough that a database that is
// merely restarting has time to come back.
//
// A stuck message does not retry forever, though: orchestrator.events now
// carries x-dead-letter-exchange/routing-key to orchestrator.events.dlq
// (infra/rabbitmq/definitions.json), same as the *.commands queues. Its
// existing x-message-ttl (24h) is the bound — a message still failing after
// 24h of requeue-with-backoff expires and is dead-lettered, where
// handleEventsDLQDelivery below fails the saga step instead of looping
// forever.
const requeueBackoff = 2 * time.Second

// maxEventAttempts bounds how often one event is retried before its saga step
// is failed for the Creator to see. Failures here are mostly a database that
// is restarting, which a few short retries cover; more than that is a real
// problem and looping silently for the queue's 24h TTL hides it. The counter
// is in memory: a restart resets it, which only ever grants a few extra tries.
const maxEventAttempts = 3

var (
	eventAttemptsMu sync.Mutex
	eventAttempts   = map[string]int{}
)

// bumpEventAttempt returns how many times messageID has failed so far,
// including this one.
func bumpEventAttempt(messageID string) int {
	eventAttemptsMu.Lock()
	defer eventAttemptsMu.Unlock()
	eventAttempts[messageID]++
	return eventAttempts[messageID]
}

func clearEventAttempts(messageID string) {
	eventAttemptsMu.Lock()
	defer eventAttemptsMu.Unlock()
	delete(eventAttempts, messageID)
}

// nackWithBackoff pauses, then returns the delivery to the queue. The pause
// respects ctx so shutdown is not held up by it.
func nackWithBackoff(ctx context.Context, d amqp.Delivery) {
	select {
	case <-time.After(requeueBackoff):
	case <-ctx.Done():
	}
	_ = d.Nack(false, true)
}

// eventsQueue is the single queue Orchestrator consumes all 12 Saga event
// types from (interface-contracts.md).
const eventsQueue = "orchestrator.events"

// eventsDLQQueue receives an orchestrator.events message once its
// x-message-ttl (24h) expires while still failing — see requeueBackoff's doc
// comment.
const eventsDLQQueue = "orchestrator.events.dlq"

// dlqQueues are the 6 dead-letter queues (one per command routing key,
// the "*.commands.dlq" pattern) Orchestrator also consumes — a
// dead-lettered command means a downstream service never picked it up.
var dlqQueues = []string{
	"tts.commands.dlq",
	"rendering.commands.dlq",
	"video_assembly.commands.dlq",
	"publisher.commands.dlq",
}

// eventHandler is the minimal capability consumer.go needs from
// application.HandleStepEventUseCase.
type eventHandler interface {
	Execute(ctx context.Context, event application.StepEvent) error
}

// inboxPort is the minimal capability consumer.go needs from
// postgres.InboxRepository — dedupe of incoming message_id (Rule 9).
type inboxPort interface {
	HasProcessed(ctx context.Context, messageID string) (bool, error)
	MarkProcessed(ctx context.Context, messageID string) error
}

// Consumer wires RabbitMQ deliveries to HandleStepEventUseCase, deduping via
// the Inbox and spawning one goroutine per message
// (dependency-injection.md "Concurrency Model").
//
// It re-issues its Consume registrations against ConnectionManager after
// every reconnect (see Start and main.go's OnReconnect wiring) — a broker
// reconnect implicitly drops all consumers, and the old delivery loops
// below already exit on their own when their Go channel closes with the
// dead AMQP channel, so Start is safe to call again with no explicit
// teardown (ADR-0022).
type Consumer struct {
	chans       *ConnectionManager
	inbox       inboxPort
	handler     eventHandler
	repo        domain.ProjectRepositoryPort
	logger      *slog.Logger
	draftVoice  draftVoiceHandler
	animatic    animaticHandler
	shotRender  shotRenderHandler
	pictureLock pictureLockHandler
	soundMix    soundMixHandler
	finalQC     finalQCMeasureHandler
	deliveryExp deliveryOutcomeHandler
	deliveryPub deliveryOutcomeHandler
}

// deliveryOutcomeHandler is the capability the consumer needs from
// application.DeliveryExportUseCase and DeliveryPublishUseCase: the answers to
// export_package and publish_delivery commands, which belong to no saga step.
type deliveryOutcomeHandler interface {
	HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error
	FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error
}

// WithDeliveryExport routes the answers to export_package commands, and such a
// command when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithDeliveryExport(h deliveryOutcomeHandler) *Consumer {
	c.deliveryExp = h
	return c
}

// WithDeliveryPublish routes the answers to publish_delivery commands, and such
// a command when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithDeliveryPublish(h deliveryOutcomeHandler) *Consumer {
	c.deliveryPub = h
	return c
}

// animaticHandler is the capability the consumer needs from
// application.AnimaticUseCase: the answers to assemble_animatic commands,
// which belong to no saga step.
type animaticHandler interface {
	HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error
	FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error
}

// WithAnimatic routes the answers to assemble_animatic commands, and such a
// command when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithAnimatic(h animaticHandler) *Consumer {
	c.animatic = h
	return c
}

// shotRenderHandler is the capability the consumer needs from
// application.ShotRenderUseCase: the answers to render_shot commands, which
// belong to no saga step.
type shotRenderHandler interface {
	HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error
	FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error
}

// WithShotRender routes the answers to render_shot commands, and such a
// command when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithShotRender(h shotRenderHandler) *Consumer {
	c.shotRender = h
	return c
}

// pictureLockHandler is the capability the consumer needs from
// application.PictureLockUseCase: the answers to assemble_picture_lock
// commands, which belong to no saga step.
type pictureLockHandler interface {
	HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error
	FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error
}

// WithPictureLock routes the answers to assemble_picture_lock commands, and
// such a command when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithPictureLock(h pictureLockHandler) *Consumer {
	c.pictureLock = h
	return c
}

// soundMixHandler is the capability the consumer needs from
// application.SoundMixUseCase: the answers to mix_audio commands, which belong
// to no saga step.
type soundMixHandler interface {
	HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error
	FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error
}

// WithSoundMix routes the answers to mix_audio commands, and such a command
// when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithSoundMix(h soundMixHandler) *Consumer {
	c.soundMix = h
	return c
}

// finalQCMeasureHandler is the capability the consumer needs from
// application.FinalQCMeasureUseCase: the answers to measure_final_video
// commands, which belong to no saga step.
type finalQCMeasureHandler interface {
	HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error
	FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error
}

// WithFinalQCMeasure routes the answers to measure_final_video commands, and
// such a command when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithFinalQCMeasure(h finalQCMeasureHandler) *Consumer {
	c.finalQC = h
	return c
}

// draftVoiceHandler is the capability the consumer needs from
// application.DraftVoiceUseCase: the answers to synthesize_lines commands,
// which belong to no saga step.
type draftVoiceHandler interface {
	HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error
	FailUndelivered(ctx context.Context, projectID, reason string) error
}

// WithDraftVoice routes the answers to synthesize_lines commands, and such a
// command when it is dead-lettered, to h instead of the saga.
func (c *Consumer) WithDraftVoice(h draftVoiceHandler) *Consumer {
	c.draftVoice = h
	return c
}

// NewConsumer constructs the Consumer.
func NewConsumer(chans *ConnectionManager, inbox inboxPort, handler eventHandler, repo domain.ProjectRepositoryPort, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{chans: chans, inbox: inbox, handler: handler, repo: repo, logger: logger}
}

// Start begins consuming orchestrator.events and all 6 DLQ queues. It
// returns once all consumers are registered; delivery handling happens in
// background goroutines for the lifetime of the channel. Safe to call again
// after a reconnect (see type doc).
func (c *Consumer) Start(ctx context.Context) error {
	if err := c.consumeEvents(ctx, eventsQueue); err != nil {
		return err
	}
	for _, q := range dlqQueues {
		if err := c.consumeDLQ(ctx, q); err != nil {
			return err
		}
	}
	if err := c.consumeEventsDLQ(ctx, eventsDLQQueue); err != nil {
		return err
	}
	return nil
}

func (c *Consumer) consumeEvents(ctx context.Context, queue string) error {
	deliveries, err := c.chans.Channel().Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	go func() {
		for d := range deliveries {
			delivery := d
			go c.handleEventDelivery(ctx, delivery)
		}
	}()
	return nil
}

func (c *Consumer) consumeDLQ(ctx context.Context, queue string) error {
	deliveries, err := c.chans.Channel().Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	go func() {
		for d := range deliveries {
			delivery := d
			go c.handleDLQDelivery(ctx, delivery)
		}
	}()
	return nil
}

func (c *Consumer) consumeEventsDLQ(ctx context.Context, queue string) error {
	deliveries, err := c.chans.Channel().Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	go func() {
		for d := range deliveries {
			delivery := d
			go c.handleEventsDLQDelivery(ctx, delivery)
		}
	}()
	return nil
}

// resolveEventType extracts the event type from an inbound event envelope.
// The 6 upstream Python services publish events per the approved
// envelope standard (messaging-design.md), which carries "event_type"
// INSIDE payload, not as a top-level envelope field — unlike the commands
// Orchestrator itself publishes (application/dispatch), which use a
// top-level EventType (a Go-only convention no other service reads, since
// each command queue is already dedicated to one command type). Found via
// live E2E testing: reading envelope.EventType for an inbound event always
// came back empty, so every single event was silently dropped as "unknown
// event_type" and every Saga hung forever.
func resolveEventType(envelope domain.Envelope) string {
	if et, ok := envelope.Payload["event_type"].(string); ok && et != "" {
		return et
	}
	return envelope.EventType
}

func (c *Consumer) handleEventDelivery(ctx context.Context, d amqp.Delivery) {
	envelope, err := DecodeEnvelope(d.Body)
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to decode event envelope, dropping", "error", err)
		_ = d.Ack(false)
		return
	}

	processed, err := c.inbox.HasProcessed(ctx, envelope.MessageID)
	if err != nil {
		c.logger.ErrorContext(ctx, "inbox check failed, nacking for redelivery", "error", err, "message_id", envelope.MessageID)
		nackWithBackoff(ctx, d)
		return
	}
	if processed {
		// Message-level idempotency (Rule 9) — already handled, ack and drop.
		_ = d.Ack(false)
		return
	}

	eventType := resolveEventType(envelope)

	if c.draftVoice != nil && application.IsDraftVoiceEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "draft voice",
			func() error { return c.draftVoice.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả đọc giọng sau %d lần: %v", attempts, err)
				return c.draftVoice.FailUndelivered(ctx, envelope.ProjectID, reason)
			})
		return
	}
	if c.animatic != nil && application.IsAnimaticEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "animatic",
			func() error { return c.animatic.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả dựng animatic sau %d lần: %v", attempts, err)
				return c.animatic.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, reason)
			})
		return
	}

	if c.shotRender != nil && application.IsShotRenderEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "shot render",
			func() error { return c.shotRender.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả dựng shot sau %d lần: %v", attempts, err)
				return c.shotRender.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, reason)
			})
		return
	}

	if c.pictureLock != nil && application.IsPictureLockEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "picture lock",
			func() error { return c.pictureLock.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả dựng picture lock sau %d lần: %v", attempts, err)
				return c.pictureLock.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, reason)
			})
		return
	}

	if c.soundMix != nil && application.IsSoundMixEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "sound mix",
			func() error { return c.soundMix.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả mix âm thanh sau %d lần: %v", attempts, err)
				return c.soundMix.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, reason)
			})
		return
	}

	if c.finalQC != nil && application.IsFinalQCMeasureEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "final video measurement",
			func() error { return c.finalQC.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả đo video cuối sau %d lần: %v", attempts, err)
				return c.finalQC.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, reason)
			})
		return
	}

	if c.deliveryExp != nil && application.IsDeliveryExportEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "delivery export",
			func() error { return c.deliveryExp.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả xuất gói bàn giao sau %d lần: %v", attempts, err)
				return c.deliveryExp.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, reason)
			})
		return
	}

	if c.deliveryPub != nil && application.IsDeliveryPublishEvent(eventType) {
		c.handleOutOfSagaDelivery(ctx, d, envelope, "delivery publish",
			func() error { return c.deliveryPub.HandleEvent(ctx, envelope.ProjectID, eventType, envelope.Payload) },
			func(attempts int, err error) error {
				reason := fmt.Sprintf("không ghi nhận được kết quả đăng video bàn giao sau %d lần: %v", attempts, err)
				return c.deliveryPub.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, reason)
			})
		return
	}

	err = c.handler.Execute(ctx, application.StepEvent{
		MessageID: envelope.MessageID,
		SagaID:    envelope.SagaID,
		ProjectID: envelope.ProjectID,
		EventType: eventType,
		Payload:   envelope.Payload,
	})
	if err != nil {
		attempt := bumpEventAttempt(envelope.MessageID)
		if attempt >= maxEventAttempts {
			c.logger.ErrorContext(ctx, "event processing failed, giving up and failing the step",
				"error", err, "event_type", eventType, "attempts", attempt, "project_id", envelope.ProjectID)
			errMsg := fmt.Sprintf("orchestrator không xử lý được event %s sau %d lần: %v", eventType, attempt, err)
			if c.failStepFromEvent(ctx, d, envelope, errMsg) {
				clearEventAttempts(envelope.MessageID)
			}
			return
		}
		c.logger.ErrorContext(ctx, "event processing failed, nacking for redelivery",
			"error", err, "event_type", eventType, "attempt", attempt, "max_attempts", maxEventAttempts)
		nackWithBackoff(ctx, d)
		return
	}
	clearEventAttempts(envelope.MessageID)

	if err := c.inbox.MarkProcessed(ctx, envelope.MessageID); err != nil {
		c.logger.ErrorContext(ctx, "failed to mark message processed", "error", err, "message_id", envelope.MessageID)
	}
	_ = d.Ack(false)
}

// handleOutOfSagaDelivery passes on the answer to a command that belongs to no
// saga step (draft voice, animatic). It retries like any event: a failure
// nacks the message back, up to maxEventAttempts, after which giveUp records
// the failure so the Creator sees it.
func (c *Consumer) handleOutOfSagaDelivery(ctx context.Context, d amqp.Delivery, envelope domain.Envelope, what string,
	handle func() error, giveUp func(attempts int, err error) error) {
	if err := handle(); err != nil {
		attempt := bumpEventAttempt(envelope.MessageID)
		if attempt >= maxEventAttempts {
			c.logger.ErrorContext(ctx, what+" event failed, giving up", "error", err, "event_type", envelope.EventType, "project_id", envelope.ProjectID)
			if failErr := giveUp(attempt, err); failErr != nil {
				nackWithBackoff(ctx, d)
				return
			}
			clearEventAttempts(envelope.MessageID)
			if markErr := c.inbox.MarkProcessed(ctx, envelope.MessageID); markErr != nil {
				c.logger.ErrorContext(ctx, "failed to mark message processed", "error", markErr, "message_id", envelope.MessageID)
			}
			_ = d.Ack(false)
			return
		}
		c.logger.ErrorContext(ctx, what+" event failed, nacking for redelivery", "error", err, "event_type", envelope.EventType, "attempt", attempt)
		nackWithBackoff(ctx, d)
		return
	}
	clearEventAttempts(envelope.MessageID)
	if err := c.inbox.MarkProcessed(ctx, envelope.MessageID); err != nil {
		c.logger.ErrorContext(ctx, "failed to mark message processed", "error", err, "message_id", envelope.MessageID)
	}
	_ = d.Ack(false)
}

// handleDLQDelivery handles a dead-lettered command: the envelope's
// EventType is the step name it was originally dispatched for (commands are
// published with EventType = step name, see application's dispatch
// helpers), so no queue-name-to-step lookup table is needed.
// failDeadLetteredOutcome marks the delivery export or publication behind a
// dead-lettered command failed and settles the message: a command with no
// number is dropped (retrying cannot add one), any other error is retried.
func (c *Consumer) failDeadLetteredOutcome(ctx context.Context, d amqp.Delivery, envelope domain.Envelope, h deliveryOutcomeHandler, what string) {
	err := h.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, deadLetterMessage(d))
	if errors.Is(err, application.ErrInvalidDeliveryExportRequest) || errors.Is(err, application.ErrInvalidDeliveryPublishRequest) {
		c.logger.ErrorContext(ctx, "dropping dead-lettered "+what+" command without number", "error", err, "project_id", envelope.ProjectID)
		_ = d.Ack(false)
		return
	}
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to fail "+what+" for DLQ delivery", "error", err)
		nackWithBackoff(ctx, d)
		return
	}
	_ = d.Ack(false)
}

func (c *Consumer) handleDLQDelivery(ctx context.Context, d amqp.Delivery) {
	envelope, err := DecodeEnvelope(d.Body)
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to decode DLQ envelope, dropping", "error", err)
		_ = d.Ack(false)
		return
	}

	if c.draftVoice != nil && envelope.EventType == application.CommandSynthesizeLines {
		// A draft voice command belongs to no saga step: only its lines fail.
		if err := c.draftVoice.FailUndelivered(ctx, envelope.ProjectID, deadLetterMessage(d)); err != nil {
			c.logger.ErrorContext(ctx, "failed to fail draft voice lines for DLQ delivery", "error", err)
			nackWithBackoff(ctx, d)
			return
		}
		_ = d.Ack(false)
		return
	}
	if c.animatic != nil && envelope.EventType == application.CommandAssembleAnimatic {
		// An animatic build belongs to no saga step: only the build fails.
		err := c.animatic.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, deadLetterMessage(d))
		if errors.Is(err, application.ErrInvalidAnimaticRequest) {
			// No build number: there is no build to mark, and retrying cannot add one.
			c.logger.ErrorContext(ctx, "dropping dead-lettered animatic command without build number", "error", err, "project_id", envelope.ProjectID)
			_ = d.Ack(false)
			return
		}
		if err != nil {
			c.logger.ErrorContext(ctx, "failed to fail animatic build for DLQ delivery", "error", err)
			nackWithBackoff(ctx, d)
			return
		}
		_ = d.Ack(false)
		return
	}

	if c.shotRender != nil && envelope.EventType == application.CommandRenderShot {
		// A shot render belongs to no saga step: only the build fails.
		err := c.shotRender.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, deadLetterMessage(d))
		if errors.Is(err, application.ErrInvalidShotRenderRequest) {
			// No build number: there is no build to mark, and retrying cannot add one.
			c.logger.ErrorContext(ctx, "dropping dead-lettered shot render command without build number", "error", err, "project_id", envelope.ProjectID)
			_ = d.Ack(false)
			return
		}
		if err != nil {
			c.logger.ErrorContext(ctx, "failed to fail shot render build for DLQ delivery", "error", err)
			nackWithBackoff(ctx, d)
			return
		}
		_ = d.Ack(false)
		return
	}

	if c.pictureLock != nil && envelope.EventType == application.CommandAssemblePictureLock {
		// A picture lock build belongs to no saga step: only the build fails.
		err := c.pictureLock.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, deadLetterMessage(d))
		if errors.Is(err, application.ErrInvalidPictureLockRequest) {
			// No build number: there is no build to mark, and retrying cannot add one.
			c.logger.ErrorContext(ctx, "dropping dead-lettered picture lock command without build number", "error", err, "project_id", envelope.ProjectID)
			_ = d.Ack(false)
			return
		}
		if err != nil {
			c.logger.ErrorContext(ctx, "failed to fail picture lock build for DLQ delivery", "error", err)
			nackWithBackoff(ctx, d)
			return
		}
		_ = d.Ack(false)
		return
	}

	if c.soundMix != nil && envelope.EventType == application.CommandMixAudio {
		// A sound mix belongs to no saga step: only the mix fails.
		err := c.soundMix.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, deadLetterMessage(d))
		if errors.Is(err, application.ErrInvalidSoundMixRequest) {
			// No mix number: there is no mix to mark, and retrying cannot add one.
			c.logger.ErrorContext(ctx, "dropping dead-lettered sound mix command without mix number", "error", err, "project_id", envelope.ProjectID)
			_ = d.Ack(false)
			return
		}
		if err != nil {
			c.logger.ErrorContext(ctx, "failed to fail sound mix for DLQ delivery", "error", err)
			nackWithBackoff(ctx, d)
			return
		}
		_ = d.Ack(false)
		return
	}

	if c.finalQC != nil && envelope.EventType == application.CommandMeasureFinalVideo {
		// A final-video measurement belongs to no saga step: only the measurement fails.
		err := c.finalQC.FailUndelivered(ctx, envelope.ProjectID, envelope.Payload, deadLetterMessage(d))
		if errors.Is(err, application.ErrInvalidFinalQCMeasureRequest) {
			// No measure number: there is nothing to mark, and retrying cannot add one.
			c.logger.ErrorContext(ctx, "dropping dead-lettered final video measure command without measure number", "error", err, "project_id", envelope.ProjectID)
			_ = d.Ack(false)
			return
		}
		if err != nil {
			c.logger.ErrorContext(ctx, "failed to fail final video measurement for DLQ delivery", "error", err)
			nackWithBackoff(ctx, d)
			return
		}
		_ = d.Ack(false)
		return
	}

	if c.deliveryExp != nil && envelope.EventType == application.CommandExportPackage {
		// A package export belongs to no saga step: only the export fails.
		c.failDeadLetteredOutcome(ctx, d, envelope, c.deliveryExp, "delivery export")
		return
	}
	if c.deliveryPub != nil && envelope.EventType == application.CommandPublishDelivery {
		// A delivery publication belongs to no saga step: only the publication fails.
		c.failDeadLetteredOutcome(ctx, d, envelope, c.deliveryPub, "delivery publish")
		return
	}

	stepName := domain.StepName(envelope.EventType)
	errMsg := deadLetterMessage(d)
	if err := c.repo.UpdateStep(ctx, &domain.SagaStep{
		SagaID: envelope.SagaID, StepName: stepName, Status: domain.SagaStepFailed, ErrorMessage: &errMsg,
	}); err != nil {
		c.logger.ErrorContext(ctx, "failed to update saga step for DLQ delivery", "error", err)
		nackWithBackoff(ctx, d)
		return
	}
	if err := c.repo.UpdateStatus(ctx, envelope.ProjectID, domain.FailedStatusForStep(stepName)); err != nil {
		c.logger.ErrorContext(ctx, "failed to update project status for DLQ delivery", "error", err)
		nackWithBackoff(ctx, d)
		return
	}
	c.logSagaFailure(ctx, envelope.ProjectID, stepName, errMsg, "command DLQ, saga_id="+envelope.SagaID)
	_ = d.Ack(false)
}

// deadLetterMessage says why a command landed in a DLQ, read from the broker's
// x-death header: "rejected" is the worker giving up on an unexpected error
// (it does not requeue), "expired" is nobody picking the command up within
// the queue TTL. Nothing retries either automatically — the Creator decides.
func deadLetterMessage(d amqp.Delivery) string {
	if deaths, ok := d.Headers["x-death"].([]interface{}); ok && len(deaths) > 0 {
		if first, ok := deaths[0].(amqp.Table); ok {
			switch first["reason"] {
			case "rejected":
				return "worker gặp lỗi hạ tầng bất ngờ khi xử lý lệnh (đã dừng, không tự thử lại) — xem log của worker rồi bấm thử lại"
			case "expired":
				return "lệnh không được worker nhận trong thời hạn 24 giờ (đã dừng, không tự thử lại)"
			}
		}
	}
	return "lệnh bị dead-letter (không tự thử lại)"
}

// logSagaFailure records a dead-lettered step in project_errors when the repo
// supports it (the Postgres one does).
func (c *Consumer) logSagaFailure(ctx context.Context, projectID string, step domain.StepName, message, detail string) {
	if log, ok := c.repo.(application.ProjectErrorLogPort); ok {
		application.LogSagaFailure(ctx, log, projectID, step, message, detail)
	}
}

// handleEventsDLQDelivery handles an orchestrator.events message that has
// been dead-lettered after 24h of failing redelivery (requeueBackoff's doc
// comment) — the event's own event_type resolves to the saga step it
// belongs to (application.StepForEventType, the same eventStepMap Execute
// itself uses), which this fails directly rather than calling Execute again,
// since Execute already had 24h of attempts.
//
// scene_rendered (progress-only) and channel_asset_normalized (a channel
// projection, not a saga step) are not in
// eventStepMap by design — StepForEventType returns !known for them, and
// they are dropped rather than treated as a step failure.
func (c *Consumer) handleEventsDLQDelivery(ctx context.Context, d amqp.Delivery) {
	envelope, err := DecodeEnvelope(d.Body)
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to decode orchestrator.events DLQ envelope, dropping", "error", err)
		_ = d.Ack(false)
		return
	}

	eventType := resolveEventType(envelope)
	if _, known := application.StepForEventType(eventType); !known {
		c.logger.WarnContext(ctx, "dead-lettered event has no saga step, dropping",
			"event_type", eventType, "saga_id", envelope.SagaID, "project_id", envelope.ProjectID)
		_ = d.Ack(false)
		return
	}

	errMsg := fmt.Sprintf("event dead-lettered after exceeding TTL: event_type=%s", eventType)
	c.failStepFromEvent(ctx, d, envelope, errMsg)
}

// failStepFromEvent fails the saga step an event belongs to and acks the
// delivery. It reports false (after nacking with backoff) when the failure
// could not be recorded, so the caller keeps its retry state.
func (c *Consumer) failStepFromEvent(ctx context.Context, d amqp.Delivery, envelope domain.Envelope, errMsg string) bool {
	stepName, known := application.StepForEventType(resolveEventType(envelope))
	if !known {
		_ = d.Ack(false)
		return true
	}
	if err := c.repo.UpdateStep(ctx, &domain.SagaStep{
		SagaID: envelope.SagaID, StepName: stepName, Status: domain.SagaStepFailed, ErrorMessage: &errMsg,
	}); err != nil {
		c.logger.ErrorContext(ctx, "failed to update saga step for failed event", "error", err)
		nackWithBackoff(ctx, d)
		return false
	}
	if err := c.repo.UpdateStatus(ctx, envelope.ProjectID, domain.FailedStatusForStep(stepName)); err != nil {
		c.logger.ErrorContext(ctx, "failed to update project status for failed event", "error", err)
		nackWithBackoff(ctx, d)
		return false
	}
	c.logSagaFailure(ctx, envelope.ProjectID, stepName, errMsg, "event failure, saga_id="+envelope.SagaID)
	_ = d.Ack(false)
	return true
}
