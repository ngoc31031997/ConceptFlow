package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestDeliveryRepositoryDraftExportsPublicationsAndLock(t *testing.T) {
	data := openTestPool(t)
	repo := NewDeliveryRepository(data.pool)
	ctx := context.Background()
	const p = "test-delivery-repository"
	clean := func() {
		if err := data.DeleteProjectData(ctx, p); err != nil {
			t.Errorf("clean: %v", err)
		}
	}
	clean()
	t.Cleanup(clean)

	if _, err := repo.DeliveryDraft(ctx, p); !errors.Is(err, domain.ErrDeliveryNoDraft) {
		t.Fatalf("no draft yet: %v", err)
	}
	refs := domain.DeliverySourceVersions{FinalQC: 1, SoundMix: 1, EditManifest: 1, Script: 4, PlatformSpec: "abc", ContentLanguage: "vi"}
	rec := application.DeliveryRecord{ProjectID: p, Version: 1, InputRefs: refs, Draft: domain.DeliveryDraft{Zip: true}}
	if err := repo.InsertDeliveryDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertDeliveryDraft(ctx, application.DeliveryRecord{ProjectID: p, Version: 2, InputRefs: refs}); !errors.Is(err, domain.ErrDeliveryDraftExists) {
		t.Errorf("a second draft: %v", err)
	}

	// Optimistic writes.
	rec, err := repo.DeliveryDraft(ctx, p)
	if err != nil || rec.Revision != 0 || !rec.Draft.PlatformOutputs["youtube"] || rec.InputRefs != refs {
		t.Fatalf("draft %+v %v", rec, err)
	}
	rec.Draft.Metadata.Title = "Hố đen"
	if err := repo.SaveDeliveryDraft(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveDeliveryDraft(ctx, rec); !errors.Is(err, domain.ErrDeliveryDraftChanged) {
		t.Errorf("an old revision: %v", err)
	}
	rec, _ = repo.DeliveryDraft(ctx, p)
	if rec.Revision != 1 || rec.Draft.Metadata.Title != "Hố đen" {
		t.Fatalf("saved %+v", rec)
	}

	// Exports: one at a time, numbered per video, outcome once.
	parts := domain.DeliveryExportParts{FinalQC: "a", Metadata: "b"}
	e1, err := repo.InsertDeliveryExport(ctx, p, 1, time.Now().Add(-time.Hour), domain.DeliveryExportPlan{Output: domain.DeliveryExportOutput{Zip: true}}, parts)
	if err != nil || e1.ExportNo != 1 || e1.Status != domain.BuildPending || e1.Plan.Output.Dir != "/shared/"+p+"/delivery/v1/e1" ||
		e1.Dir != "delivery/v1/e1" || e1.ExportHash != parts.Hash() || e1.Parts != parts {
		t.Fatalf("export 1 %+v %v", e1, err)
	}
	if _, err := repo.InsertDeliveryExport(ctx, p, 1, time.Now().Add(-time.Hour), domain.DeliveryExportPlan{}, parts); !errors.Is(err, domain.ErrDeliveryExportRunning) {
		t.Errorf("a second export while one runs: %v", err)
	}
	if _, err := repo.InsertDeliveryExport(ctx, p, 9, time.Now().Add(-time.Hour), domain.DeliveryExportPlan{}, parts); !errors.Is(err, domain.ErrDeliveryDraftChanged) {
		t.Errorf("an export of a version that is not the draft: %v", err)
	}
	res := domain.DeliveryExportResult{Status: domain.BuildReady, Dir: "delivery/v1/e1", Verified: true,
		Files: []domain.DeliveryResultFile{{Path: "delivery/v1/e1/final-video.mp4", SHA256: "ab", SizeBytes: 3}}}
	if err := repo.FinishDeliveryExport(ctx, p, 1, res); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishDeliveryExport(ctx, p, 1, res); !errors.Is(err, domain.ErrDeliveryExportFinished) {
		t.Errorf("a second outcome: %v", err)
	}
	if err := repo.CancelDeliveryExport(ctx, p, 7); !errors.Is(err, domain.ErrUnknownDeliveryExport) {
		t.Errorf("an unknown export: %v", err)
	}
	exports, err := repo.DeliveryExports(ctx, p)
	if err != nil || len(exports) != 1 || exports[0].Result == nil || exports[0].Result.Files[0].SizeBytes != 3 || exports[0].FinishedAt == nil {
		t.Fatalf("exports %+v %v", exports, err)
	}
	e2, err := repo.InsertDeliveryExport(ctx, p, 1, time.Now().Add(-time.Hour), domain.DeliveryExportPlan{}, parts)
	if err != nil || e2.ExportNo != 2 {
		t.Fatalf("export 2 %+v %v", e2, err)
	}
	if err := repo.CancelDeliveryExport(ctx, p, 2); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishDeliveryExport(ctx, p, 2, res); !errors.Is(err, domain.ErrDeliveryExportFinished) {
		t.Errorf("an outcome of a cancelled export: %v", err)
	}

	// No publication before a lock.
	req := domain.DeliveryPublishRequest{OutputID: "youtube", Visibility: "public"}
	if _, err := repo.InsertDeliveryPublication(ctx, p, 1, req); !errors.Is(err, domain.ErrDeliveryNotLocked) {
		t.Errorf("publication of a draft: %v", err)
	}

	// Lock; the locked row is never written again.
	at := time.Now().UTC().Truncate(time.Second)
	rec.Note, rec.LockedAt = "ok", &at
	doc := domain.DeliveryManifest{SchemaVersion: domain.DeliverySchemaVersion, Status: domain.DeliveryLocked, Version: 1}
	if err := repo.LockDeliveryDraft(ctx, rec, doc); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveDeliveryDraft(ctx, rec); !errors.Is(err, domain.ErrDeliveryDraftChanged) {
		t.Errorf("a write on the locked row: %v", err)
	}
	versions, err := repo.DeliveryVersions(ctx, p)
	if err != nil || len(versions) != 1 || versions[0].InputRefs.FinalQC != 1 || versions[0].Note != "ok" {
		t.Fatalf("versions %+v %v", versions, err)
	}
	locked, err := repo.DeliveryVersion(ctx, p, 1)
	if err != nil || locked.Doc.Status != domain.DeliveryLocked || locked.LockedAt == nil {
		t.Fatalf("locked %+v %v", locked, err)
	}
	if _, err := repo.DeliveryVersion(ctx, p, 2); !errors.Is(err, domain.ErrNoVersion) {
		t.Errorf("an unknown version: %v", err)
	}

	// Publications: one at a time, cancel only pending, a published outcome of a cancelled one is kept.
	if _, err := repo.InsertDeliveryPublication(ctx, p, 2, req); !errors.Is(err, domain.ErrDeliveryNotLocked) {
		t.Errorf("publication of a version that is not the latest: %v", err)
	}
	p1, err := repo.InsertDeliveryPublication(ctx, p, 1, req)
	if err != nil || p1.PublishNo != 1 || p1.Status != domain.PublishPending || p1.ChannelID != "" {
		t.Fatalf("publication 1 %+v %v", p1, err)
	}
	if _, err := repo.InsertDeliveryPublication(ctx, p, 1, req); !errors.Is(err, domain.ErrDeliveryPublishRunning) {
		t.Errorf("a second publication while one runs: %v", err)
	}
	if err := repo.CancelDeliveryPublication(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	if err := repo.CancelDeliveryPublication(ctx, p, 1); !errors.Is(err, domain.ErrDeliveryPublishFinished) {
		t.Errorf("cancel twice: %v", err)
	}
	if err := repo.FinishDeliveryPublication(ctx, p, 1, domain.DeliveryPublishResult{Status: domain.PublishFailed}); !errors.Is(err, domain.ErrDeliveryPublishFinished) {
		t.Errorf("a failed outcome of a cancelled publication: %v", err)
	}
	if err := repo.FinishDeliveryPublication(ctx, p, 1, domain.DeliveryPublishResult{Status: domain.PublishPublished, YoutubeVideoURL: "https://youtu.be/x"}); err != nil {
		t.Errorf("a published outcome of a cancelled publication: %v", err)
	}
	if err := repo.CancelDeliveryPublication(ctx, p, 5); !errors.Is(err, domain.ErrUnknownDeliveryPublish) {
		t.Errorf("an unknown publication: %v", err)
	}
	pubs, err := repo.DeliveryPublications(ctx, p)
	if err != nil || len(pubs) != 1 || pubs[0].Status != domain.PublishPublished || pubs[0].YoutubeVideoURL != "https://youtu.be/x" {
		t.Fatalf("publications %+v %v", pubs, err)
	}

	// An open draft blocks a publication.
	if err := repo.InsertDeliveryDraft(ctx, application.DeliveryRecord{ProjectID: p, Version: 2, InputRefs: refs}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.InsertDeliveryPublication(ctx, p, 1, req); !errors.Is(err, domain.ErrDeliveryNotLocked) {
		t.Errorf("publication with a draft open: %v", err)
	}

	// A publication of the draft waits for its export; it is claimed once, or ended with a reason.
	if _, err := repo.InsertAwaitingDeliveryPublication(ctx, p, 1, req); !errors.Is(err, domain.ErrDeliveryDraftChanged) {
		t.Errorf("a waiting publication of a version that is not the draft: %v", err)
	}
	w2, err := repo.InsertAwaitingDeliveryPublication(ctx, p, 2, req)
	if err != nil || w2.PublishNo != 2 || w2.ManifestVersion != 2 || w2.Status != domain.PublishPending || !w2.AwaitsExport {
		t.Fatalf("waiting publication %+v %v", w2, err)
	}
	if _, err := repo.InsertAwaitingDeliveryPublication(ctx, p, 2, req); !errors.Is(err, domain.ErrDeliveryPublishRunning) {
		t.Errorf("a second waiting publication: %v", err)
	}
	if ok, err := repo.ClaimAwaitingDeliveryPublication(ctx, p, 2); err != nil || !ok {
		t.Fatalf("claim %v %v", ok, err)
	}
	if ok, err := repo.ClaimAwaitingDeliveryPublication(ctx, p, 2); err != nil || ok {
		t.Errorf("claim twice %v %v", ok, err)
	}
	if n, err := repo.EndAwaitingDeliveryPublications(ctx, p, 2, domain.PublishFailed, "x"); err != nil || n != 0 {
		t.Errorf("end a claimed publication %d %v", n, err)
	}
	if err := repo.CancelDeliveryPublication(ctx, p, 2); err != nil {
		t.Fatal(err)
	}
	w3, err := repo.InsertAwaitingDeliveryPublication(ctx, p, 2, req)
	if err != nil || w3.PublishNo != 3 {
		t.Fatalf("waiting publication 3 %+v %v", w3, err)
	}
	if _, err := repo.EndAwaitingDeliveryPublications(ctx, p, 2, domain.PublishPublished, "x"); err == nil {
		t.Errorf("end with a published status went through")
	}
	if n, err := repo.EndAwaitingDeliveryPublications(ctx, p, 2, domain.PublishFailed, "Xuất gói lỗi: x"); err != nil || n != 1 {
		t.Fatalf("end %d %v", n, err)
	}
	pubs, err = repo.DeliveryPublications(ctx, p)
	if err != nil || len(pubs) != 3 || pubs[0].Status != domain.PublishFailed || pubs[0].Error != "Xuất gói lỗi: x" || pubs[0].AwaitsExport ||
		pubs[1].Status != domain.PublishCancelled || pubs[1].AwaitsExport {
		t.Errorf("publications after the waits %+v %v", pubs, err)
	}
}
