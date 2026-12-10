package amqp

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"orchestrator/internal/application"
)

func TestDeliveryAnswersGoToTheirUseCaseNotTheSaga(t *testing.T) {
	for _, c := range []struct {
		event   string
		payload map[string]interface{}
	}{
		{"package_exported", map[string]interface{}{"export_no": 1}},
		{"package_export_failed", map[string]interface{}{"export_no": 1}},
		{"delivery_published", map[string]interface{}{"publish_no": 1}},
		{"delivery_publish_failed", map[string]interface{}{"publish_no": 1}},
	} {
		ack, inbox, saga, exp, pub := &recordingAck{}, &fakeInbox{}, &sagaMustNotRun{}, &fakeAnimaticHandler{}, &fakeAnimaticHandler{}
		cons := NewConsumer(nil, inbox, saga, nil, slog.Default()).WithDeliveryExport(exp).WithDeliveryPublish(pub)
		c.payload["event_type"] = c.event
		cons.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
			"message_id": "d-" + c.event, "saga_id": "s", "project_id": "p1", "payload": c.payload,
		}))
		wantExp := c.event == "package_exported" || c.event == "package_export_failed"
		gotExp, gotPub := len(exp.events), len(pub.events)
		if saga.called != 0 || ack.acked != 1 || (wantExp && (gotExp != 1 || gotPub != 0)) || (!wantExp && (gotExp != 0 || gotPub != 1)) {
			t.Errorf("%s: saga=%d export=%v publish=%v acked=%d", c.event, saga.called, exp.events, pub.events, ack.acked)
		}
	}
}

func TestADeliveryAnswerThatKeepsFailingFailsItsOutcome(t *testing.T) {
	ack, h := &recordingAck{}, &fakeAnimaticHandler{err: errors.New("visual-service down")}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithDeliveryPublish(h)
	for i := 0; i < maxEventAttempts-1; i++ {
		bumpEventAttempt("dp-fail")
	}
	c.handleEventDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "dp-fail", "saga_id": "s", "project_id": "p1",
		"payload": map[string]interface{}{"event_type": "delivery_published", "publish_no": 1},
	}))
	if len(h.failed) != 1 || ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("failed=%v acked=%d nacked=%d: after the last attempt the publication must be failed and the message acked", h.failed, ack.acked, ack.nacked)
	}
}

func TestADeadLetteredDeliveryCommandFailsOnlyItsOwnOutcome(t *testing.T) {
	for _, command := range []string{"export_package", "publish_delivery"} {
		ack, exp, pub := &recordingAck{}, &fakeAnimaticHandler{}, &fakeAnimaticHandler{}
		c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithDeliveryExport(exp).WithDeliveryPublish(pub)
		c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
			"message_id": "dl-" + command, "saga_id": "s", "project_id": "p1", "event_type": command,
			"payload": map[string]interface{}{"event_type": command, "export_no": 4, "publish_no": 4},
		}))
		wantExp := command == "export_package"
		if ack.acked != 1 || (wantExp && (len(exp.failed) != 1 || len(pub.failed) != 0)) || (!wantExp && (len(exp.failed) != 0 || len(pub.failed) != 1)) {
			t.Errorf("%s: export=%v publish=%v acked=%d", command, exp.failed, pub.failed, ack.acked)
		}
	}
}

func TestADeadLetteredDeliveryCommandWithoutNumberIsDropped(t *testing.T) {
	ack := &recordingAck{}
	exp := &fakeAnimaticHandler{failErr: application.ErrInvalidDeliveryExportRequest}
	c := NewConsumer(nil, &fakeInbox{}, &sagaMustNotRun{}, nil, slog.Default()).WithDeliveryExport(exp)
	c.handleDLQDelivery(context.Background(), delivery(t, ack, map[string]interface{}{
		"message_id": "dl-x", "saga_id": "s", "project_id": "p1", "event_type": "export_package",
		"payload": map[string]interface{}{"event_type": "export_package"},
	}))
	if ack.acked != 1 || ack.nacked != 0 {
		t.Errorf("a command with no number cannot be retried into having one; acked=%d nacked=%d", ack.acked, ack.nacked)
	}
}
