package amqp

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"orchestrator/internal/application"
)

func TestShotRenderAnswersGoToTheShotRenderNotTheSaga(t *testing.T) {
	ack, inbox, saga, h := &recordingAck{}, &fakeInbox{}, &sagaMustNotRun{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, inbox, saga, nil, slog.Default()).WithShotRender(h)
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "s1", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "shot_rendered", "build_no": 1},
	}))
	if saga.called != 0 || len(h.events) != 1 || h.events[0] != "shot_rendered" || ack.acked != 1 || len(inbox.processed) != 1 {
		t.Errorf("saga=%d events=%v acked=%d processed=%v", saga.called, h.events, ack.acked, inbox.processed)
	}
}

func TestAShotRenderAnswerThatKeepsFailingFailsTheBuild(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{err: errors.New("visual-service down")}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithShotRender(h)
	for i := 0; i < maxEventAttempts-1; i++ {
		bumpEventAttempt("s-fail")
	}
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "s-fail", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "shot_render_failed", "build_no": 1},
	}))
	if len(h.failed) != 1 || ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("failed=%v acked=%d nacked=%d: after the last attempt the build must be failed and the message acked", h.failed, ack.acked, ack.nacked)
	}
}

func TestADeadLetteredRenderShotCommandFailsOnlyItsBuild(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithShotRender(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "s2", "saga_id": "s", "project_id": "p1", "event_type": "render_shot",
		"payload": map[string]interface{}{"event_type": "render_shot", "build_no": 4},
	}))
	if len(h.failed) != 1 || ack.acked != 1 {
		t.Errorf("failed=%v acked=%d", h.failed, ack.acked)
	}
}

func TestADeadLetteredRenderShotCommandWithoutBuildIsDropped(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{failErr: application.ErrInvalidShotRenderRequest}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithShotRender(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "s3", "saga_id": "s", "project_id": "p1", "event_type": "render_shot",
		"payload": map[string]interface{}{"event_type": "render_shot"},
	}))
	if ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("a command with no build cannot be retried into one; acked=%d nacked=%d", ack.acked, ack.nacked)
	}
}
