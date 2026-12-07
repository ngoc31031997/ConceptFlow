package amqp

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"orchestrator/internal/application"
)

func TestPictureLockAnswersGoToThePictureLockNotTheSaga(t *testing.T) {
	ack, inbox, saga, h := &recordingAck{}, &fakeInbox{}, &sagaMustNotRun{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, inbox, saga, nil, slog.Default()).WithPictureLock(h)
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "l1", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "picture_lock_assembled", "build_no": 1},
	}))
	if saga.called != 0 || len(h.events) != 1 || h.events[0] != "picture_lock_assembled" || ack.acked != 1 || len(inbox.processed) != 1 {
		t.Errorf("saga=%d events=%v acked=%d processed=%v", saga.called, h.events, ack.acked, inbox.processed)
	}
}

func TestAPictureLockAnswerThatKeepsFailingFailsTheBuild(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{err: errors.New("visual-service down")}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithPictureLock(h)
	for i := 0; i < maxEventAttempts-1; i++ {
		bumpEventAttempt("l-fail")
	}
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "l-fail", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "picture_lock_assembly_failed", "build_no": 1},
	}))
	if len(h.failed) != 1 || ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("failed=%v acked=%d nacked=%d: after the last attempt the build must be failed and the message acked", h.failed, ack.acked, ack.nacked)
	}
}

func TestADeadLetteredPictureLockCommandFailsOnlyItsBuild(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithPictureLock(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "l2", "saga_id": "s", "project_id": "p1", "event_type": "assemble_picture_lock",
		"payload": map[string]interface{}{"event_type": "assemble_picture_lock", "build_no": 4},
	}))
	if len(h.failed) != 1 || ack.acked != 1 {
		t.Errorf("failed=%v acked=%d", h.failed, ack.acked)
	}
}

func TestADeadLetteredPictureLockCommandWithoutBuildIsDropped(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{failErr: application.ErrInvalidPictureLockRequest}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithPictureLock(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "l3", "saga_id": "s", "project_id": "p1", "event_type": "assemble_picture_lock",
		"payload": map[string]interface{}{"event_type": "assemble_picture_lock"},
	}))
	if ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("a command with no build cannot be retried into one; acked=%d nacked=%d", ack.acked, ack.nacked)
	}
}
