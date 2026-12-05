package amqp

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"orchestrator/internal/application"
)

type fakeAnimaticHandler struct {
	events  []string
	failed  []string
	err     error
	failErr error
}

func (f *fakeAnimaticHandler) HandleEvent(_ context.Context, _, eventType string, _ map[string]interface{}) error {
	f.events = append(f.events, eventType)
	return f.err
}
func (f *fakeAnimaticHandler) FailUndelivered(_ context.Context, _ string, _ map[string]interface{}, reason string) error {
	f.failed = append(f.failed, reason)
	return f.failErr
}

func TestAnimaticAnswersGoToTheAnimaticNotTheSaga(t *testing.T) {
	ack, inbox, saga, h := &recordingAck{}, &fakeInbox{}, &sagaMustNotRun{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, inbox, saga, nil, slog.Default()).WithAnimatic(h)
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "a1", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "animatic_assembled", "build_no": 1},
	}))
	if saga.called != 0 || len(h.events) != 1 || h.events[0] != "animatic_assembled" || ack.acked != 1 || len(inbox.processed) != 1 {
		t.Errorf("saga=%d events=%v acked=%d processed=%v", saga.called, h.events, ack.acked, inbox.processed)
	}
}

func TestAnAnimaticAnswerThatKeepsFailingFailsTheBuild(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{err: errors.New("visual-service down")}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithAnimatic(h)
	for i := 0; i < maxEventAttempts-1; i++ {
		bumpEventAttempt("a-fail")
	}
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "a-fail", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "animatic_assembly_failed", "build_no": 1},
	}))
	if len(h.failed) != 1 || ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("failed=%v acked=%d nacked=%d: after the last attempt the build must be failed and the message acked", h.failed, ack.acked, ack.nacked)
	}
}

func TestADeadLetteredAnimaticCommandFailsOnlyItsBuild(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{}
	// A nil repo proves the saga step is not touched: using it would panic.
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithAnimatic(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "a2", "saga_id": "s", "project_id": "p1", "event_type": "assemble_animatic",
		"payload": map[string]interface{}{"event_type": "assemble_animatic", "build_no": 4},
	}))
	if len(h.failed) != 1 || ack.acked != 1 {
		t.Errorf("failed=%v acked=%d", h.failed, ack.acked)
	}
}

func TestADeadLetteredAnimaticCommandWithoutBuildIsDropped(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{failErr: application.ErrInvalidAnimaticRequest}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithAnimatic(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "a3", "saga_id": "s", "project_id": "p1", "event_type": "assemble_animatic",
		"payload": map[string]interface{}{"event_type": "assemble_animatic"},
	}))
	if ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("a command with no build cannot be retried into one; acked=%d nacked=%d", ack.acked, ack.nacked)
	}
}
