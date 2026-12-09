package amqp

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"orchestrator/internal/application"
)

func TestSoundMixAnswersGoToTheSoundMixNotTheSaga(t *testing.T) {
	ack, inbox, saga, h := &recordingAck{}, &fakeInbox{}, &sagaMustNotRun{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, inbox, saga, nil, slog.Default()).WithSoundMix(h)
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "m1", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "audio_mixed", "mix_no": 1},
	}))
	if saga.called != 0 || len(h.events) != 1 || h.events[0] != "audio_mixed" || ack.acked != 1 || len(inbox.processed) != 1 {
		t.Errorf("saga=%d events=%v acked=%d processed=%v", saga.called, h.events, ack.acked, inbox.processed)
	}
}

func TestASoundMixAnswerThatKeepsFailingFailsTheMix(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{err: errors.New("visual-service down")}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithSoundMix(h)
	for i := 0; i < maxEventAttempts-1; i++ {
		bumpEventAttempt("m-fail")
	}
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "m-fail", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "audio_mix_failed", "mix_no": 1},
	}))
	if len(h.failed) != 1 || ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("failed=%v acked=%d nacked=%d: after the last attempt the mix must be failed and the message acked", h.failed, ack.acked, ack.nacked)
	}
}

func TestADeadLetteredSoundMixCommandFailsOnlyItsMix(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithSoundMix(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "m2", "saga_id": "s", "project_id": "p1", "event_type": "mix_audio",
		"payload": map[string]interface{}{"event_type": "mix_audio", "mix_no": 4},
	}))
	if len(h.failed) != 1 || ack.acked != 1 {
		t.Errorf("failed=%v acked=%d", h.failed, ack.acked)
	}
}

func TestADeadLetteredSoundMixCommandWithoutMixNumberIsDropped(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{failErr: application.ErrInvalidSoundMixRequest}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithSoundMix(h)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "m3", "saga_id": "s", "project_id": "p1", "event_type": "mix_audio",
		"payload": map[string]interface{}{"event_type": "mix_audio"},
	}))
	if ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("a command with no mix number cannot be retried into having one; acked=%d nacked=%d", ack.acked, ack.nacked)
	}
}
