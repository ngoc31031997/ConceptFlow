package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// lockFirstVersion makes draft v1, exports it and reports the package whole, so v1 is the delivery version.
func (w *dlWorld) lockFirstVersion(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := w.desk.Refresh(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	if _, err := w.desk.Export(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	w.reportReady(t)
}

// changeTitle writes a new title, which opens the next draft after a delivery version.
func (w *dlWorld) changeTitle(t *testing.T, title string) {
	t.Helper()
	if _, err := w.desk.SetMetadata(context.Background(), dlProject, domain.DeliveryMetadataPatch{Title: &title}, 0); err != nil {
		t.Fatal(err)
	}
}

// onlyPublication is the one publication recorded.
func (w *dlWorld) onlyPublication(t *testing.T) domain.DeliveryPublication {
	t.Helper()
	if len(w.store.pubs) != 1 {
		t.Fatalf("publications %+v", w.store.pubs)
	}
	return w.store.pubs[0]
}

func TestDeliveryDeskPublishExportsFirst(t *testing.T) {
	pub := domain.DeliveryPublishRequest{OutputID: "youtube", Visibility: "public"}
	cases := []struct {
		name string
		// setup brings the world to the moment "Đăng" is pressed.
		setup func(t *testing.T, w *dlWorld)
		// after runs once the publish call returned without error.
		after func(t *testing.T, w *dlWorld)
		check func(t *testing.T, w *dlWorld, st *DeliveryState, err error)
	}{
		{
			name:  "a delivery version is published as before",
			setup: func(t *testing.T, w *dlWorld) { w.lockFirstVersion(t) },
			check: func(t *testing.T, w *dlWorld, st *DeliveryState, err error) {
				if err != nil {
					t.Fatal(err)
				}
				p := w.onlyPublication(t)
				if len(w.orch.pubs) != 1 || w.orch.pubs[0].ManifestVersion != 1 || w.orch.pubs[0].AwaitsExport || p.AwaitsExport ||
					len(w.orch.exports) != 1 || st.NeedsExport {
					t.Errorf("sent %+v, exports %d, publication %+v", w.orch.pubs, len(w.orch.exports), p)
				}
			},
		},
		{
			name:  "nothing exported: the export is requested and the publication waits",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			check: func(t *testing.T, w *dlWorld, st *DeliveryState, err error) {
				if err != nil {
					t.Fatal(err)
				}
				if len(st.Publications) != 1 || st.Publications[0].Status != domain.PublishPending || !st.Publications[0].AwaitsExport ||
					st.Publications[0].ManifestVersion != 1 {
					t.Errorf("publications %+v", st.Publications)
				}
				if st.Export == nil || st.Export.Status != domain.BuildPending || len(w.orch.exports) != 1 || len(w.orch.pubs) != 0 {
					t.Errorf("export %+v, exports sent %d, publications sent %+v", st.Export, len(w.orch.exports), w.orch.pubs)
				}
				if st.CanPublish || st.PublishBlocker == "" || st.NeedsExport {
					t.Errorf("a second press while it waits: can %v blocker %q needs export %v", st.CanPublish, st.PublishBlocker, st.NeedsExport)
				}
			},
		},
		{
			name:  "the whole package locks the version and sends the publication once",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				w.reportReady(t)
				if _, err := w.desk.State(context.Background(), dlProject); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				if err != nil {
					t.Fatal(err)
				}
				p := w.onlyPublication(t)
				if len(w.orch.pubs) != 1 || w.orch.pubs[0].ManifestVersion != 1 || w.orch.pubs[0].AwaitsExport || w.orch.pubs[0].PublishNo != p.PublishNo {
					t.Errorf("sent %+v", w.orch.pubs)
				}
				if p.Status != domain.PublishPending || p.AwaitsExport || w.store.rows[1].Status != domain.DeliveryRowLocked {
					t.Errorf("publication %+v, v1 %s", p, w.store.rows[1].Status)
				}
			},
		},
		{
			name: "a change after the delivery version exports the next version and publishes it",
			setup: func(t *testing.T, w *dlWorld) {
				w.lockFirstVersion(t)
				w.changeTitle(t, "Tiêu đề mới")
			},
			after: func(t *testing.T, w *dlWorld) { w.reportReady(t) },
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				if err != nil {
					t.Fatal(err)
				}
				if len(w.orch.exports) != 2 || len(w.orch.pubs) != 1 || w.orch.pubs[0].ManifestVersion != 2 {
					t.Errorf("exports %d, sent %+v", len(w.orch.exports), w.orch.pubs)
				}
			},
		},
		{
			name: "an export already running is waited for, not requested again",
			setup: func(t *testing.T, w *dlWorld) {
				mustRefresh(t, w)
				if _, err := w.desk.Export(context.Background(), dlProject); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				if err != nil {
					t.Fatal(err)
				}
				if p := w.onlyPublication(t); !p.Waiting() || len(w.orch.exports) != 1 {
					t.Errorf("publication %+v, exports %d", p, len(w.orch.exports))
				}
			},
		},
		{
			name: "an output the draft left out is selected, the other choices kept",
			setup: func(t *testing.T, w *dlWorld) {
				mustRefresh(t, w)
				off := false
				if _, err := w.desk.SetOutputs(context.Background(), dlProject, map[string]bool{"youtube": false}, &off, 0); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				if err != nil {
					t.Fatal(err)
				}
				d := w.store.rows[1].Draft
				if !d.PlatformOutputs["youtube"] || d.Zip || !w.onlyPublication(t).Waiting() {
					t.Errorf("draft outputs %+v zip %v", d.PlatformOutputs, d.Zip)
				}
			},
		},
		{
			name:  "a failed export fails the publication with its reason",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				if err := w.desk.ExportResult(context.Background(), dlProject, 1, domain.DeliveryExportResult{Status: domain.BuildFailed, Error: "ffmpeg dừng"}); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				p := w.onlyPublication(t)
				if err != nil || p.Status != domain.PublishFailed || p.Error != "Xuất gói lỗi: ffmpeg dừng" || p.AwaitsExport || len(w.orch.pubs) != 0 {
					t.Errorf("publication %+v, sent %+v, %v", p, w.orch.pubs, err)
				}
			},
		},
		{
			name:  "an incomplete package fails the publication",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				e, res := w.readyResult()
				res.Files = res.Files[:1]
				if err := w.desk.ExportResult(context.Background(), dlProject, e.ExportNo, res); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				p := w.onlyPublication(t)
				if err != nil || p.Status != domain.PublishFailed || !strings.HasPrefix(p.Error, "Xuất gói lỗi: Gói không trọn vẹn") || len(w.orch.pubs) != 0 {
					t.Errorf("publication %+v, %v", p, err)
				}
			},
		},
		{
			name:  "a package whose lock fails fails the publication",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				w.qc.gate = domain.FinalQCGateResult{Reason: domain.FQClosedReopened}
				e, res := w.readyResult()
				if err := w.desk.ExportResult(context.Background(), dlProject, e.ExportNo, res); err == nil {
					t.Fatal("the lock with the gate closed went through")
				}
				w.qc.gate = domain.FinalQCGateResult{Open: true}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				p := w.onlyPublication(t)
				if err != nil || p.Status != domain.PublishFailed || !strings.Contains(p.Error, "chưa ghi được bản bàn giao") || len(w.orch.pubs) != 0 {
					t.Errorf("publication %+v, %v", p, err)
				}
			},
		},
		{
			name:  "cancelling the export cancels the publication",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				if _, err := w.desk.CancelExport(context.Background(), dlProject, 1); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				p := w.onlyPublication(t)
				if err != nil || p.Status != domain.PublishCancelled || p.Error != deliveryWaitCancelledText || len(w.orch.pubs) != 0 {
					t.Errorf("publication %+v, %v", p, err)
				}
			},
		},
		{
			name:  "cancelling the publication lets the export lock without publishing",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				if _, err := w.desk.CancelPublish(context.Background(), dlProject, 1); err != nil {
					t.Fatal(err)
				}
				w.reportReady(t)
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				p := w.onlyPublication(t)
				if err != nil || p.Status != domain.PublishCancelled || w.store.rows[1].Status != domain.DeliveryRowLocked || len(w.orch.pubs) != 0 {
					t.Errorf("publication %+v, v1 %s, sent %+v, %v", p, w.store.rows[1].Status, w.orch.pubs, err)
				}
			},
		},
		{
			name:  "an export with no outcome in time fails the publication",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				w.now = time.Now().Add(w.desk.timeout + time.Minute)
				st, err := w.desk.State(context.Background(), dlProject)
				if err != nil {
					t.Fatal(err)
				}
				if len(st.Publications) != 1 || st.Publications[0].Status != domain.PublishFailed {
					t.Errorf("the screen still shows %+v", st.Publications)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				p := w.onlyPublication(t)
				if err != nil || p.Status != domain.PublishFailed || p.Error != deliveryWaitTimedOutText || len(w.orch.pubs) != 0 {
					t.Errorf("publication %+v, %v", p, err)
				}
			},
		},
		{
			name:  "the orchestrator refusing the publication after the lock fails it",
			setup: func(t *testing.T, w *dlWorld) { mustRefresh(t, w) },
			after: func(t *testing.T, w *dlWorld) {
				w.orch.fail = errors.New("trả 503")
				w.reportReady(t)
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				p := w.onlyPublication(t)
				if err != nil || p.Status != domain.PublishFailed || p.Error != "Không gửi được lệnh đăng: trả 503" || w.store.rows[1].Status != domain.DeliveryRowLocked {
					t.Errorf("publication %+v, %v", p, err)
				}
			},
		},
		{
			name: "something that would break the package refuses with its checks and records nothing",
			setup: func(t *testing.T, w *dlWorld) {
				mustRefresh(t, w)
				w.changeTitle(t, "")
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				var refused *domain.DeliveryChecksError
				if !errors.As(err, &refused) || refused.Checks[0].Code != domain.DLMetaTitle || len(w.store.pubs) != 0 || len(w.orch.exports) != 0 {
					t.Errorf("publish with an empty title: %v, publications %+v, exports %d", err, w.store.pubs, len(w.orch.exports))
				}
				st, serr := w.desk.State(context.Background(), dlProject)
				if serr != nil || st.CanPublish || st.NeedsExport || !strings.Contains(st.PublishBlocker, domain.ErrDeliveryChecksFailed.Error()) {
					t.Errorf("screen with an empty title: %v %v %q", serr, st.CanPublish, st.PublishBlocker)
				}
			},
		},
		{
			name: "a closed gate refuses",
			setup: func(t *testing.T, w *dlWorld) {
				mustRefresh(t, w)
				w.qc.gate = domain.FinalQCGateResult{Reason: domain.FQClosedReopened}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				var closed *domain.FinalQCNotPassedError
				if !errors.As(err, &closed) || len(w.store.pubs) != 0 || len(w.orch.exports) != 0 {
					t.Errorf("publish with the gate closed: %v", err)
				}
			},
		},
		{
			name: "a second publication after one published needs the confirmation",
			setup: func(t *testing.T, w *dlWorld) {
				w.lockFirstVersion(t)
				ctx := context.Background()
				if _, err := w.desk.Publish(ctx, dlProject, pub); err != nil {
					t.Fatal(err)
				}
				if err := w.desk.PublishResult(ctx, dlProject, 1, domain.DeliveryPublishResult{Status: domain.PublishPublished, YoutubeVideoURL: "https://youtu.be/x"}); err != nil {
					t.Fatal(err)
				}
				w.changeTitle(t, "Tiêu đề mới")
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				if !errors.Is(err, domain.ErrDeliveryRepublishNotConfirmed) || len(w.store.pubs) != 1 || len(w.orch.exports) != 1 {
					t.Errorf("republish not confirmed: %v, publications %+v, exports %d", err, w.store.pubs, len(w.orch.exports))
				}
			},
		},
		{
			name: "one unfinished publication at a time",
			setup: func(t *testing.T, w *dlWorld) {
				mustRefresh(t, w)
				if _, err := w.desk.Publish(context.Background(), dlProject, pub); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *dlWorld, _ *DeliveryState, err error) {
				if !errors.Is(err, domain.ErrDeliveryPublishRunning) || len(w.store.pubs) != 1 || len(w.orch.exports) != 1 {
					t.Errorf("a second publication: %v, publications %+v", err, w.store.pubs)
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newDLWorld(t)
			c.setup(t, w)
			st, err := w.desk.Publish(context.Background(), dlProject, pub)
			if err == nil && c.after != nil {
				c.after(t, w)
			}
			c.check(t, w, st, err)
		})
	}
}

// mustRefresh makes draft v1.
func mustRefresh(t *testing.T, w *dlWorld) {
	t.Helper()
	if _, err := w.desk.Refresh(context.Background(), dlProject); err != nil {
		t.Fatal(err)
	}
}
