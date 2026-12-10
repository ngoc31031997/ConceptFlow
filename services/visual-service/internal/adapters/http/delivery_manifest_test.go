package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeDelivery answers every call with err, or an empty screen; it records
// the last call and its arguments.
type fakeDelivery struct {
	err     error
	call    string
	args    string
	result  domain.DeliveryExportResult
	publish domain.DeliveryPublishResult
}

func (f *fakeDelivery) st(call, args string) (*application.DeliveryState, error) {
	f.call, f.args = call, args
	if f.err != nil {
		return nil, f.err
	}
	return &application.DeliveryState{Status: application.DeliveryStatusDraft}, nil
}

func (f *fakeDelivery) State(context.Context, string) (*application.DeliveryState, error) {
	return f.st("state", "")
}
func (f *fakeDelivery) Refresh(context.Context, string) (*application.DeliveryState, error) {
	return f.st("refresh", "")
}
func (f *fakeDelivery) SetMetadata(_ context.Context, _ string, p domain.DeliveryMetadataPatch, rev int) (*application.DeliveryState, error) {
	tags := "nil"
	if p.Tags != nil {
		tags = strings.Join(*p.Tags, "|")
	}
	return f.st("metadata", fmt.Sprintf("%v %s %d", p.Title != nil && *p.Title == "T", tags, rev))
}
func (f *fakeDelivery) ApproveMetadata(_ context.Context, _ string, rev int) (*application.DeliveryState, error) {
	return f.st("approve", fmt.Sprint(rev))
}
func (f *fakeDelivery) SetCredits(_ context.Context, _ string, lines []string, rev int) (*application.DeliveryState, error) {
	return f.st("credits", fmt.Sprintf("%d %d", len(lines), rev))
}
func (f *fakeDelivery) SetCaption(_ context.Context, _ string, line string, text *string, rev int) (*application.DeliveryState, error) {
	t := "null"
	if text != nil {
		t = *text
	}
	return f.st("caption", fmt.Sprintf("%s %s %d", line, t, rev))
}
func (f *fakeDelivery) SetThumbnail(_ context.Context, _ string, in domain.DeliveryThumbnailInput, rev int) (*application.DeliveryState, error) {
	return f.st("thumbnail", fmt.Sprintf("%s %s %d", in.Kind, in.ShotID, rev))
}
func (f *fakeDelivery) SetOutputs(_ context.Context, _ string, o map[string]bool, zip *bool, rev int) (*application.DeliveryState, error) {
	return f.st("outputs", fmt.Sprintf("%v %v %d", o["youtube"], zip != nil && !*zip, rev))
}
func (f *fakeDelivery) Export(context.Context, string) (*application.DeliveryState, error) {
	return f.st("export", "")
}
func (f *fakeDelivery) CancelExport(_ context.Context, _ string, n int) (*application.DeliveryState, error) {
	return f.st("cancel_export", fmt.Sprint(n))
}
func (f *fakeDelivery) ExportResult(_ context.Context, _ string, n int, r domain.DeliveryExportResult) error {
	f.call, f.args, f.result = "export_result", fmt.Sprint(n), r
	return f.err
}
func (f *fakeDelivery) ExportFiles(_ context.Context, _ string, n int) (application.DeliveryExportFiles, error) {
	f.call, f.args = "files", fmt.Sprint(n)
	return application.DeliveryExportFiles{ExportNo: n}, f.err
}
func (f *fakeDelivery) Lock(_ context.Context, _ string, note string) (*application.DeliveryState, error) {
	return f.st("lock", note)
}
func (f *fakeDelivery) Unlock(context.Context, string) (*application.DeliveryState, error) {
	return f.st("unlock", "")
}
func (f *fakeDelivery) Publish(_ context.Context, _ string, r domain.DeliveryPublishRequest) (*application.DeliveryState, error) {
	return f.st("publish", fmt.Sprintf("%s %s %v", r.OutputID, r.Visibility, r.ConfirmRepublish))
}
func (f *fakeDelivery) CancelPublish(_ context.Context, _ string, n int) (*application.DeliveryState, error) {
	return f.st("cancel_publish", fmt.Sprint(n))
}
func (f *fakeDelivery) PublishResult(_ context.Context, _ string, n int, r domain.DeliveryPublishResult) error {
	f.call, f.args, f.publish = "publish_result", fmt.Sprint(n), r
	return f.err
}
func (f *fakeDelivery) Release(_ context.Context, _ string, n int, out string) (domain.DeliveryRelease, error) {
	f.call, f.args = "release", fmt.Sprintf("%d %s", n, out)
	return domain.DeliveryRelease{ManifestVersion: n, OutputID: out}, f.err
}
func (f *fakeDelivery) Version(_ context.Context, _ string, n int) (application.DeliveryVersionDetail, error) {
	f.call, f.args = "version", fmt.Sprint(n)
	return application.DeliveryVersionDetail{Version: n}, f.err
}
func (f *fakeDelivery) Document(_ context.Context, _ string, n int, draft bool) (domain.DeliveryManifest, []domain.DeliveryPublication, error) {
	f.call, f.args = "document", fmt.Sprintf("%d %v", n, draft)
	return domain.DeliveryManifest{SchemaVersion: "1.0", Version: 1}, []domain.DeliveryPublication{{PublishNo: 1}}, f.err
}
func (f *fakeDelivery) Markdown(_ context.Context, _ string, n int, draft bool) (string, error) {
	f.call, f.args = "markdown", fmt.Sprintf("%d %v", n, draft)
	return "# Delivery Manifest\n", f.err
}

func deliveryServer(f *fakeDelivery) http.Handler {
	return NewRouter(nil).WithDelivery(f).Handler()
}

func TestDeliveryRoutesReadTheirBodies(t *testing.T) {
	const base = "/v1/projects/p1/delivery"
	for _, c := range []struct {
		method, path, body, call, args string
		status                         int
	}{
		{"GET", base + "/", "", "state", "", 200},
		{"POST", base + "/inputs/refresh", `{}`, "refresh", "", 200},
		{"PUT", base + "/metadata", `{"title":"T","tags":["a","b"],"revision":2}`, "metadata", "true a|b 2", 200},
		{"POST", base + "/metadata/approve", `{"revision":3}`, "approve", "3", 200},
		{"PUT", base + "/credits", `{"extra_lines":["x"],"revision":1}`, "credits", "1 1", 200},
		{"PUT", base + "/captions/b1.1", `{"text":"chữ","revision":1}`, "caption", "b1.1 chữ 1", 200},
		{"PUT", base + "/captions/b1.1", `{"text":null,"revision":1}`, "caption", "b1.1 null 1", 200},
		{"PUT", base + "/thumbnail", `{"kind":"frame","shot_id":"SH-002","revision":1}`, "thumbnail", "frame SH-002 1", 200},
		{"PUT", base + "/outputs", `{"platform_outputs":{"youtube":true},"zip":false,"revision":1}`, "outputs", "true true 1", 200},
		{"POST", base + "/export", ``, "export", "", 200},
		{"POST", base + "/exports/3/cancel", ``, "cancel_export", "3", 200},
		{"POST", base + "/lock", `{"note":"xong"}`, "lock", "xong", 200},
		{"POST", base + "/unlock", ``, "unlock", "", 200},
		{"POST", base + "/publish", `{"output_id":"youtube","visibility":"public","confirm_republish":true}`, "publish", "youtube public true", 200},
		{"POST", base + "/publishes/2/cancel", ``, "cancel_publish", "2", 200},
		{"GET", base + "/versions/1", ``, "version", "1", 200},
		{"GET", "/v1/projects/p1/documents/delivery-manifest.json?version=2", ``, "document", "2 false", 200},
		{"GET", "/v1/projects/p1/documents/delivery-manifest.md?draft=true", ``, "markdown", "0 true", 200},
		{"GET", "/internal/v1/visual/p1/delivery-manifest", ``, "document", "0 false", 200},
		{"GET", "/internal/v1/visual/p1/delivery-manifest/release?version=1&output=youtube", ``, "release", "1 youtube", 200},
		{"GET", "/internal/v1/visual/p1/delivery/exports/4/files", ``, "files", "4", 200},
	} {
		f := &fakeDelivery{}
		rec := call(deliveryServer(f), c.method, c.path, c.body)
		if rec.Code != c.status || f.call != c.call || f.args != c.args {
			t.Errorf("%s %s: %d %s(%q), want %d %s(%q): %s", c.method, c.path, rec.Code, f.call, f.args, c.status, c.call, c.args, rec.Body.String())
		}
	}
	rec := call(deliveryServer(&fakeDelivery{}), "GET", "/v1/projects/p1/documents/delivery-manifest.json", "")
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["schema_version"] != "1.0" || body["publications"] == nil ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "delivery-manifest.json") {
		t.Errorf("exported json %v %s", err, rec.Body.String())
	}
}

func TestDeliveryRoutesRefuseBadBodies(t *testing.T) {
	const base = "/v1/projects/p1/delivery"
	for _, c := range []struct{ method, path, body string }{
		{"PUT", base + "/metadata", `{"title":"T"}`},
		{"PUT", base + "/metadata", `{"title":"T","revision":1,"language":"en"}`},
		{"PUT", base + "/metadata", `{"tags":"a,b","revision":1}`},
		{"POST", base + "/metadata/approve", `{}`},
		{"PUT", base + "/credits", `{"revision":1}`},
		{"PUT", base + "/captions/b1.1", `{"revision":1}`},
		{"PUT", base + "/captions/b1.1", `{"text":3,"revision":1}`},
		{"PUT", base + "/thumbnail", `{"kind":"frame","at_seconds":"5","revision":1}`},
		{"POST", base + "/exports/x/cancel", ``},
		{"POST", base + "/publish", `{"output_id":"youtube","visibility":"public","extra":1}`},
		{"GET", base + "/versions/0", ``},
		{"GET", "/internal/v1/visual/p1/delivery-manifest/release?version=1", ``},
		{"GET", "/internal/v1/visual/p1/delivery-manifest?draft=true", ``},
		{"POST", "/internal/v1/visual/p1/delivery/exports/1/result", `{"status":"ready","unknown":1}`},
	} {
		f := &fakeDelivery{}
		if rec := call(deliveryServer(f), c.method, c.path, c.body); rec.Code != http.StatusBadRequest || f.call != "" {
			t.Errorf("%s %s %s: %d (call %s)", c.method, c.path, c.body, rec.Code, f.call)
		}
	}
}

func TestDeliveryResultRoutes(t *testing.T) {
	f := &fakeDelivery{}
	body := `{"status":"ready","dir":"/shared/p1/delivery/v1/e1","files":[{"path":"/shared/p1/delivery/v1/e1/final-video.mp4","sha256":"ab","size_bytes":3}],` +
		`"checksums_path":"/shared/p1/delivery/v1/e1/checksums.sha256","zip":null,` +
		`"thumbnail":{"path":"/shared/p1/delivery/v1/e1/publishing/thumbnail.png","width":1280,"height":720,"format":"png","size_bytes":9},` +
		`"source_sha256":"ab","verified":true,"error":""}`
	if rec := call(deliveryServer(f), "POST", "/internal/v1/visual/p1/delivery/exports/1/result", body); rec.Code != http.StatusNoContent ||
		f.result.Files[0].SizeBytes != 3 || f.result.Zip != nil || f.result.Thumbnail.Width != 1280 || !f.result.Verified {
		t.Fatalf("export result: %d %+v", rec.Code, f.result)
	}
	f = &fakeDelivery{}
	if rec := call(deliveryServer(f), "POST", "/internal/v1/visual/p1/delivery/publishes/2/result",
		`{"status":"published","youtube_video_url":"https://youtu.be/x","caption_status":"uploaded","error":""}`); rec.Code != http.StatusNoContent ||
		f.args != "2" || f.publish.YoutubeVideoURL != "https://youtu.be/x" {
		t.Fatalf("publish result: %d %+v", rec.Code, f.publish)
	}
	f = &fakeDelivery{err: domain.ErrDeliveryExportFinished}
	if rec := call(deliveryServer(f), "POST", "/internal/v1/visual/p1/delivery/exports/1/result", `{"status":"failed","error":"x"}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "export_finished") {
		t.Errorf("finished export: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDeliveryErrorsMapToStatusAndCode(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{&domain.FinalQCNotPassedError{Reason: domain.FQClosedStaleChain}, 409, `"code":"final_qc_not_passed","reason":"stale_chain"`},
		{&domain.DeliveryChecksError{Checks: []domain.DeliveryCheck{{Code: domain.DLMetaTitle}}}, 409, `"code":"checks_failed","checks":[{"code":"DL-META-TITLE"`},
		{&domain.DeliveryChecksError{Blockers: []string{"x"}}, 409, `"blockers":["x"]`},
		{domain.ErrDeliveryLocked, 409, "delivery_locked"},
		{domain.ErrDeliveryNoDraft, 409, "delivery_no_draft"},
		{domain.ErrDeliveryDraftExists, 409, "delivery_draft_exists"},
		{domain.ErrDeliveryNotLocked, 409, "delivery_not_locked"},
		{domain.ErrDeliveryDraftChanged, 409, "draft_changed"},
		{domain.ErrDeliveryExportRunning, 409, "export_running"},
		{domain.ErrDeliveryPublishRunning, 409, "publish_running"},
		{domain.ErrDeliveryPublishFinished, 409, "publish_finished"},
		{domain.ErrDeliveryPublishInProgress, 409, "publish_in_progress"},
		{domain.ErrDeliveryRepublishNotConfirmed, 409, "republish_not_confirmed"},
		{domain.ErrDeliveryStale, 409, "delivery_stale"},
		{fmt.Errorf("%w: x", domain.ErrDeliveryLicenseExpired), 409, "license_expired"},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{domain.ErrUnknownDeliveryOutput, 404, ""},
		{domain.ErrUnknownDeliveryLine, 404, ""},
		{domain.ErrNoVersion, 404, ""},
		{fmt.Errorf("%w: x", domain.ErrInvalidEdit), 400, ""},
		{fmt.Errorf("%w: x", domain.ErrDeliveryExportRequestFailed), 502, ""},
		{fmt.Errorf("%w: x", application.ErrOrchestratorFailed), 502, ""},
	} {
		rec := call(deliveryServer(&fakeDelivery{err: c.err}), "POST", "/v1/projects/p1/delivery/export", "")
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%v: %d %s, want %d %s", c.err, rec.Code, rec.Body.String(), c.status, c.code)
		}
	}
	if rec := call(deliveryServer(&fakeDelivery{err: domain.ErrDeliveryStale}), "GET", "/internal/v1/visual/p1/delivery-manifest/release?version=1&output=youtube", ""); rec.Code != 409 {
		t.Errorf("release refused: %d", rec.Code)
	}
}
