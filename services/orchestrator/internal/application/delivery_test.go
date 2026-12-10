package application

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeDeliveryVisual struct {
	exportNo  int
	export    DeliveryExportResult
	publishNo int
	publish   DeliveryPublishResult
	n         int
	err       error
}

func (f *fakeDeliveryVisual) SaveDeliveryExportResult(_ context.Context, _ string, no int, r DeliveryExportResult) error {
	f.exportNo, f.export = no, r
	f.n++
	return f.err
}

func (f *fakeDeliveryVisual) SaveDeliveryPublishResult(_ context.Context, _ string, no int, r DeliveryPublishResult) error {
	f.publishNo, f.publish = no, r
	f.n++
	return f.err
}

func TestDeliveryExportDispatchQueuesThePlanForVideoAssembly(t *testing.T) {
	c := &captureCommands{}
	uc := NewDeliveryExportUseCase(&fakeDeliveryVisual{}, c)
	plan := map[string]interface{}{"output": map[string]interface{}{"dir": "/shared/p1/delivery/v1/e3"}}
	if err := uc.Dispatch(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	if c.n != 1 || c.key != "video_assembly" || c.env.EventType != "export_package" || c.env.ProjectID != "p1" ||
		c.env.MessageID == "" || c.env.SagaID == "" {
		t.Fatalf("command = %+v key %q", c.env, c.key)
	}
	if c.env.Payload["export_no"] != 3 || c.env.Payload["event_type"] != "export_package" || c.env.Payload["output"] == nil {
		t.Errorf("the plan should travel as given with the export number, got %+v", c.env.Payload)
	}
	if _, ok := plan["export_no"]; ok {
		t.Error("the caller's plan should not be changed")
	}
	if err := uc.Dispatch(context.Background(), "p1", 0, plan); !errors.Is(err, ErrInvalidDeliveryExportRequest) {
		t.Errorf("no export number should be refused, got %v", err)
	}
	if err := uc.Dispatch(context.Background(), "p1", 1, nil); !errors.Is(err, ErrInvalidDeliveryExportRequest) {
		t.Errorf("no plan should be refused, got %v", err)
	}
	if c.n != 1 {
		t.Errorf("a refused request should publish nothing, got %d commands", c.n)
	}
}

func TestDeliveryExportEventsGoBackToVisualService(t *testing.T) {
	v := &fakeDeliveryVisual{}
	uc := NewDeliveryExportUseCase(v, &captureCommands{})
	files := []interface{}{map[string]interface{}{"path": "/shared/p1/delivery/v1/e2/final-video.mp4", "sha256": "ab", "size_bytes": float64(10)}}
	zip := map[string]interface{}{"path": "/shared/p1/delivery/v1/e2.zip", "sha256": "cd", "size_bytes": float64(5)}
	thumb := map[string]interface{}{"path": "/shared/p1/delivery/v1/e2/publishing/thumbnail.png", "width": float64(1280)}
	if err := uc.HandleEvent(context.Background(), "p1", EventPackageExported, map[string]interface{}{
		"export_no": float64(2), "dir": "/shared/p1/delivery/v1/e2", "files": files,
		"checksums_path": "/shared/p1/delivery/v1/e2/checksums.sha256", "zip": zip, "thumbnail": thumb,
		"source_sha256": "ee", "verified": true,
	}); err != nil {
		t.Fatal(err)
	}
	want := DeliveryExportResult{Status: "ready", Dir: "/shared/p1/delivery/v1/e2", Files: files,
		ChecksumsPath: "/shared/p1/delivery/v1/e2/checksums.sha256", Zip: zip, Thumbnail: thumb, SourceSHA256: "ee", Verified: true}
	if v.exportNo != 2 || !reflect.DeepEqual(v.export, want) {
		t.Errorf("visual-service got export %d %+v", v.exportNo, v.export)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventPackageExportFailed,
		map[string]interface{}{"export_no": float64(2), "error_message": "Không đủ dung lượng"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v.export, DeliveryExportResult{Status: "failed", Error: "Không đủ dung lượng"}) {
		t.Errorf("a failed export should carry its reason, got %+v", v.export)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventPackageExportFailed,
		map[string]interface{}{"export_no": float64(2)}); err != nil {
		t.Fatal(err)
	}
	if v.export.Error == "" {
		t.Error("a failure with no reason should still say why")
	}
}

func TestDeliveryExportEventsWithoutNumberAndUndeliveredCommands(t *testing.T) {
	v := &fakeDeliveryVisual{}
	uc := NewDeliveryExportUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventPackageExported, map[string]interface{}{}); !errors.Is(err, ErrInvalidDeliveryExportRequest) {
		t.Errorf("an answer without export_no should be refused, got %v", err)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{}, "x"); !errors.Is(err, ErrInvalidDeliveryExportRequest) {
		t.Errorf("a command without export_no cannot be failed, got %v", err)
	}
	if v.n != 0 {
		t.Errorf("nothing should reach visual-service, got %d calls", v.n)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"export_no": 4}, "hết hạn"); err != nil {
		t.Fatal(err)
	}
	if v.exportNo != 4 || !reflect.DeepEqual(v.export, DeliveryExportResult{Status: "failed", Error: "hết hạn"}) {
		t.Errorf("got export %d %+v", v.exportNo, v.export)
	}
	v.err = errors.New("visual-service down")
	if err := uc.HandleEvent(context.Background(), "p1", EventPackageExported, map[string]interface{}{"export_no": float64(1)}); err == nil {
		t.Error("a visual-service error must be returned so the answer is retried")
	}
}

func TestDeliveryPublishDispatchCarriesOnlyTheRequestFields(t *testing.T) {
	c := &captureCommands{}
	uc := NewDeliveryPublishUseCase(&fakeDeliveryVisual{}, c)
	channel, at := "UC123", "2026-12-20T09:00:00Z"
	req := DeliveryPublishRequest{PublishNo: 1, ManifestVersion: 2, OutputID: "youtube", ChannelID: &channel, Visibility: "private", PublishAt: &at}
	if err := uc.Dispatch(context.Background(), "p1", req); err != nil {
		t.Fatal(err)
	}
	if c.n != 1 || c.key != "publisher" || c.env.EventType != "publish_delivery" || c.env.ProjectID != "p1" || c.env.MessageID == "" {
		t.Fatalf("command = %+v key %q", c.env, c.key)
	}
	want := map[string]interface{}{"event_type": "publish_delivery", "publish_no": 1, "manifest_version": 2,
		"output_id": "youtube", "channel_id": "UC123", "visibility": "private", "publish_at": &at}
	if !reflect.DeepEqual(c.env.Payload, want) {
		t.Errorf("payload = %+v", c.env.Payload)
	}

	if err := uc.Dispatch(context.Background(), "p1", DeliveryPublishRequest{PublishNo: 2, ManifestVersion: 2, OutputID: "youtube", Visibility: "public"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.env.Payload["channel_id"]; ok {
		t.Error("no channel means the default channel: channel_id must be absent")
	}
	if v, ok := c.env.Payload["publish_at"]; !ok || v.(*string) != nil {
		t.Errorf("publish_at should be present and null, got %v", c.env.Payload["publish_at"])
	}

	for _, bad := range []DeliveryPublishRequest{
		{ManifestVersion: 1, OutputID: "youtube", Visibility: "public"},
		{PublishNo: 1, OutputID: "youtube", Visibility: "public"},
		{PublishNo: 1, ManifestVersion: 1, Visibility: "public"},
		{PublishNo: 1, ManifestVersion: 1, OutputID: "youtube"},
	} {
		if err := uc.Dispatch(context.Background(), "p1", bad); !errors.Is(err, ErrInvalidDeliveryPublishRequest) {
			t.Errorf("%+v should be refused, got %v", bad, err)
		}
	}
	if c.n != 2 {
		t.Errorf("refused requests should publish nothing, got %d commands", c.n)
	}
}

func TestDeliveryPublishEventsGoBackToVisualService(t *testing.T) {
	v := &fakeDeliveryVisual{}
	uc := NewDeliveryPublishUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventDeliveryPublished, map[string]interface{}{
		"publish_no": float64(3), "youtube_video_url": "https://youtu.be/abc", "caption_status": "uploaded"}); err != nil {
		t.Fatal(err)
	}
	if v.publishNo != 3 || !reflect.DeepEqual(v.publish, DeliveryPublishResult{Status: "published", YoutubeVideoURL: "https://youtu.be/abc", CaptionStatus: "uploaded"}) {
		t.Errorf("got publish %d %+v", v.publishNo, v.publish)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventDeliveryPublishFailed,
		map[string]interface{}{"publish_no": float64(3), "error_message": "Kênh chưa kết nối"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v.publish, DeliveryPublishResult{Status: "failed", Error: "Kênh chưa kết nối"}) {
		t.Errorf("a failed publication should carry its reason, got %+v", v.publish)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventDeliveryPublishFailed, map[string]interface{}{"publish_no": float64(3)}); err != nil {
		t.Fatal(err)
	}
	if v.publish.Error == "" {
		t.Error("a failure with no reason should still say why")
	}
}

func TestDeliveryPublishedWithoutLinkIsNotRecordedAsPublished(t *testing.T) {
	v := &fakeDeliveryVisual{}
	uc := NewDeliveryPublishUseCase(v, &captureCommands{})
	err := uc.HandleEvent(context.Background(), "p1", EventDeliveryPublished, map[string]interface{}{"publish_no": float64(1)})
	if !errors.Is(err, ErrInvalidDeliveryPublishRequest) || v.n != 0 {
		t.Errorf("a published answer without a link must be refused and not relayed; err=%v calls=%d", err, v.n)
	}
}

func TestDeliveryPublishEventsWithoutNumberAndUndeliveredCommands(t *testing.T) {
	v := &fakeDeliveryVisual{}
	uc := NewDeliveryPublishUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventDeliveryPublishFailed, map[string]interface{}{}); !errors.Is(err, ErrInvalidDeliveryPublishRequest) {
		t.Errorf("an answer without publish_no should be refused, got %v", err)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{}, "x"); !errors.Is(err, ErrInvalidDeliveryPublishRequest) {
		t.Errorf("a command without publish_no cannot be failed, got %v", err)
	}
	if v.n != 0 {
		t.Errorf("nothing should reach visual-service, got %d calls", v.n)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"publish_no": 5}, "hết hạn"); err != nil {
		t.Fatal(err)
	}
	if v.publishNo != 5 || !reflect.DeepEqual(v.publish, DeliveryPublishResult{Status: "failed", Error: "hết hạn"}) {
		t.Errorf("got publish %d %+v", v.publishNo, v.publish)
	}
}
