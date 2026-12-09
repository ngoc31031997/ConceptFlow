package amqp

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"orchestrator/internal/application"
)

func TestFinalQCMeasureAnswersGoToTheMeasurementNotTheSaga(t *testing.T) {
	ack, inbox, saga, h := &recordingAck{}, &fakeInbox{}, &sagaMustNotRun{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, inbox, saga, nil, slog.Default()).WithFinalQCMeasure(h)
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "q1", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "final_video_measured", "measure_no": 1},
	}))
	if saga.called != 0 || len(h.events) != 1 || h.events[0] != "final_video_measured" || ack.acked != 1 || len(inbox.processed) != 1 {
		t.Errorf("saga=%d events=%v acked=%d processed=%v", saga.called, h.events, ack.acked, inbox.processed)
	}
}

func TestAFinalQCMeasureAnswerThatKeepsFailingFailsTheMeasurement(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{err: errors.New("visual-service down")}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithFinalQCMeasure(h)
	for i := 0; i < maxEventAttempts-1; i++ {
		bumpEventAttempt("q-fail")
	}
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "q-fail", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "final_video_measure_failed", "measure_no": 1},
	}))
	if len(h.failed) != 1 || ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("failed=%v acked=%d nacked=%d: after the last attempt the measurement must be failed and the message acked", h.failed, ack.acked, ack.nacked)
	}
}

func TestADeadLetteredFinalQCMeasureCommandFailsOnlyItsMeasurement(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithFinalQCMeasure(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "q2", "saga_id": "s", "project_id": "p1", "event_type": "measure_final_video",
		"payload": map[string]interface{}{"event_type": "measure_final_video", "measure_no": 4},
	}))
	if len(h.failed) != 1 || ack.acked != 1 {
		t.Errorf("failed=%v acked=%d", h.failed, ack.acked)
	}
}

func TestADeadLetteredFinalQCMeasureCommandWithoutNumberIsDropped(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{failErr: application.ErrInvalidFinalQCMeasureRequest}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithFinalQCMeasure(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "q3", "saga_id": "s", "project_id": "p1", "event_type": "measure_final_video",
		"payload": map[string]interface{}{"event_type": "measure_final_video"},
	}))
	if ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("a command with no measure number cannot be retried into having one; acked=%d nacked=%d", ack.acked, ack.nacked)
	}
}
