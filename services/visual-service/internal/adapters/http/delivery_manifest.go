package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
	"visual/internal/domain"
)

// deliveryDesk backs the routes of step 21 "Xuất & bàn giao".
type deliveryDesk interface {
	State(ctx context.Context, projectID string) (*application.DeliveryState, error)
	Refresh(ctx context.Context, projectID string) (*application.DeliveryState, error)
	SetMetadata(ctx context.Context, projectID string, p domain.DeliveryMetadataPatch, revision int) (*application.DeliveryState, error)
	SetCredits(ctx context.Context, projectID string, lines []string, revision int) (*application.DeliveryState, error)
	SetCaption(ctx context.Context, projectID, lineID string, text *string, revision int) (*application.DeliveryState, error)
	SetThumbnail(ctx context.Context, projectID string, in domain.DeliveryThumbnailInput, revision int) (*application.DeliveryState, error)
	SetOutputs(ctx context.Context, projectID string, outputs map[string]bool, zip *bool, revision int) (*application.DeliveryState, error)
	Export(ctx context.Context, projectID string) (*application.DeliveryState, error)
	CancelExport(ctx context.Context, projectID string, exportNo int) (*application.DeliveryState, error)
	ExportResult(ctx context.Context, projectID string, exportNo int, result domain.DeliveryExportResult) error
	ExportFiles(ctx context.Context, projectID string, exportNo int) (application.DeliveryExportFiles, error)
	Lock(ctx context.Context, projectID, note string) (*application.DeliveryState, error)
	WriteMetadata(ctx context.Context, projectID, note string) (*application.DeliveryState, error)
	WriteThumbnailPrompt(ctx context.Context, projectID, note string) (*application.DeliveryState, error)
	Publish(ctx context.Context, projectID string, req domain.DeliveryPublishRequest) (*application.DeliveryState, error)
	CancelPublish(ctx context.Context, projectID string, publishNo int) (*application.DeliveryState, error)
	PublishResult(ctx context.Context, projectID string, publishNo int, result domain.DeliveryPublishResult) error
	Release(ctx context.Context, projectID string, version int, outputID string) (domain.DeliveryRelease, error)
	Version(ctx context.Context, projectID string, version int) (application.DeliveryVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.DeliveryManifest, []domain.DeliveryPublication, error)
	Markdown(ctx context.Context, projectID string, version int, draft bool) (string, error)
}

// WithDelivery adds the routes of step 21 to the router.
func (rt *Router) WithDelivery(desk deliveryDesk) *Router {
	rt.delivery = desk
	return rt
}

func (rt *Router) mountDelivery(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/delivery-manifest", rt.deliveryInternal)
	r.Get("/internal/v1/visual/{project_id}/delivery-manifest/release", rt.deliveryRelease)
	r.Post("/internal/v1/visual/{project_id}/delivery/exports/{export}/result", rt.deliveryExportResult)
	r.Get("/internal/v1/visual/{project_id}/delivery/exports/{export}/files", rt.deliveryExportFiles)
	r.Post("/internal/v1/visual/{project_id}/delivery/publishes/{publish}/result", rt.deliveryPublishResult)
	r.Get("/v1/projects/{project_id}/documents/delivery-manifest.json", rt.deliveryExportJSON)
	r.Get("/v1/projects/{project_id}/documents/delivery-manifest.md", rt.deliveryExportMarkdown)
	r.Route("/v1/projects/{project_id}/delivery", func(r chi.Router) {
		r.Get("/", rt.deliveryState)
		r.Post("/inputs/refresh", rt.deliveryRefresh)
		r.Put("/metadata", rt.deliveryMetadata)
		r.With(externalAI).Post("/metadata/ai", rt.deliveryMetadataAI)
		r.With(externalAI).Post("/thumbnail/prompt", rt.deliveryThumbnailPromptAI)
		r.Put("/credits", rt.deliveryCredits)
		r.Put("/captions/{line_id}", rt.deliveryCaption)
		r.Put("/thumbnail", rt.deliveryThumbnail)
		r.Put("/outputs", rt.deliveryOutputs)
		r.Post("/export", rt.deliveryExport)
		r.Post("/exports/{export}/cancel", rt.deliveryCancelExport)
		r.Post("/lock", rt.deliveryLock)
		r.Post("/publish", rt.deliveryPublish)
		r.Post("/publishes/{publish}/cancel", rt.deliveryCancelPublish)
		r.Get("/versions/{version}", rt.deliveryVersion)
	})
}

// gateClosedBody is the 409 answer while FinalQCGate is closed.
type gateClosedBody struct {
	Error  string `json:"error"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// deliveryChecksBody is the 409 answer of a refused export.
type deliveryChecksBody struct {
	Error  string                 `json:"error"`
	Code   string                 `json:"code"`
	Checks []domain.DeliveryCheck `json:"checks"`
}

// writeDelivery answers a step 21 call; errors of other kinds go through writeConceptError.
func writeDelivery(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var closed *domain.FinalQCNotPassedError
	if errors.As(err, &closed) {
		writeJSON(w, http.StatusConflict, gateClosedBody{Error: err.Error(), Code: "final_qc_not_passed", Reason: closed.Reason})
		return
	}
	var refused *domain.DeliveryChecksError
	if errors.As(err, &refused) {
		checks := refused.Checks
		if checks == nil {
			checks = []domain.DeliveryCheck{}
		}
		writeJSON(w, http.StatusConflict, deliveryChecksBody{Error: err.Error(), Code: "checks_failed", Checks: checks})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrDeliveryNoDraft, http.StatusConflict, "delivery_no_draft"},
		{domain.ErrDeliveryDraftExists, http.StatusConflict, "delivery_draft_exists"},
		{domain.ErrDeliveryNotLocked, http.StatusConflict, "delivery_not_locked"},
		{domain.ErrDeliveryUnexported, http.StatusConflict, "delivery_unexported"},
		{domain.ErrDeliveryNothingExported, http.StatusConflict, "nothing_exported"},
		{domain.ErrDeliveryDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrDeliveryExportRunning, http.StatusConflict, "export_running"},
		{domain.ErrDeliveryExportFinished, http.StatusConflict, "export_finished"},
		{domain.ErrDeliveryPublishRunning, http.StatusConflict, "publish_running"},
		{domain.ErrDeliveryPublishFinished, http.StatusConflict, "publish_finished"},
		{domain.ErrDeliveryPublishInProgress, http.StatusConflict, "publish_in_progress"},
		{domain.ErrDeliveryRepublishNotConfirmed, http.StatusConflict, "republish_not_confirmed"},
		{domain.ErrUnknownDeliveryExport, http.StatusNotFound, ""},
		{domain.ErrUnknownDeliveryPublish, http.StatusNotFound, ""},
		{domain.ErrUnknownDeliveryLine, http.StatusNotFound, ""},
		{domain.ErrUnknownDeliveryShot, http.StatusNotFound, ""},
		{domain.ErrUnknownDeliveryOutput, http.StatusNotFound, ""},
		{domain.ErrDeliveryExportRequestFailed, http.StatusBadGateway, ""},
		{domain.ErrDeliveryPublishRequestFailed, http.StatusBadGateway, ""},
		{domain.ErrRenderSettingsUnknown, http.StatusBadGateway, ""},
		{application.ErrOrchestratorFailed, http.StatusBadGateway, ""},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeJSON(w, c.status, codedError{Error: err.Error(), Code: c.code})
			return
		}
	}
	writeConceptError(w, err)
}

// numberParam reads a positive number of the path; it answers 400 itself and
// returns false otherwise.
func numberParam(w http.ResponseWriter, r *http.Request, key, what string) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, key))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số "+what+" không hợp lệ")
		return 0, false
	}
	return n, true
}

func (rt *Router) deliveryState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.delivery.State(r.Context(), pid(r))
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryRefresh(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !readOptionalStrict(w, r, &in, "{}") {
		return
	}
	st, err := rt.delivery.Refresh(r.Context(), pid(r))
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryMetadata(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title         *string   `json:"title"`
		Description   *string   `json:"description"`
		Tags          *[]string `json:"tags"`
		AppendCredits *bool     `json:"append_credits"`
		Revision      *int      `json:"revision"`
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{title?, description?, tags?, append_credits?, revision}") {
		return
	}
	p := domain.DeliveryMetadataPatch{Title: in.Title, Description: in.Description, Tags: in.Tags, AppendCredits: in.AppendCredits}
	st, err := rt.delivery.SetMetadata(r.Context(), pid(r), p, *in.Revision)
	writeDelivery(w, st, err)
}

// deliveryNote reads the {note} body of an AI call; it answers 400 itself.
func deliveryNote(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Note string `json:"note"`
	}
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {note} không có khoá lạ")
		return "", false
	}
	return in.Note, true
}

// deliveryMetadataAI has the AI write the title, description and tags with the Creator's note.
func (rt *Router) deliveryMetadataAI(w http.ResponseWriter, r *http.Request) {
	note, ok := deliveryNote(w, r)
	if !ok {
		return
	}
	st, err := rt.delivery.WriteMetadata(r.Context(), pid(r), note)
	writeDelivery(w, st, err)
}

// deliveryThumbnailPromptAI has the AI write the thumbnail's image prompt with the Creator's note.
func (rt *Router) deliveryThumbnailPromptAI(w http.ResponseWriter, r *http.Request) {
	note, ok := deliveryNote(w, r)
	if !ok {
		return
	}
	st, err := rt.delivery.WriteThumbnailPrompt(r.Context(), pid(r), note)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryCredits(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ExtraLines *[]string `json:"extra_lines"`
		Revision   *int      `json:"revision"`
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{extra_lines, revision}") {
		return
	}
	if in.ExtraLines == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {extra_lines, revision} không có khoá lạ")
		return
	}
	st, err := rt.delivery.SetCredits(r.Context(), pid(r), *in.ExtraLines, *in.Revision)
	writeDelivery(w, st, err)
}

// deliveryCaption writes the Creator's text of a line; an explicit null drops the edit.
func (rt *Router) deliveryCaption(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text     json.RawMessage `json:"text"`
		Revision *int            `json:"revision"`
	}
	const shape = "{text: chuỗi hoặc null, revision}"
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, shape) {
		return
	}
	raw := bytes.TrimSpace(in.Text)
	var text *string
	switch {
	case len(raw) == 0:
		writeError(w, http.StatusBadRequest, "thân phải là "+shape+" không có khoá lạ")
		return
	case string(raw) != "null":
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			writeError(w, http.StatusBadRequest, "thân phải là "+shape+" không có khoá lạ")
			return
		}
		text = &s
	}
	st, err := rt.delivery.SetCaption(r.Context(), pid(r), chi.URLParam(r, "line_id"), text, *in.Revision)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryThumbnail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind      string   `json:"kind"`
		AtSeconds *float64 `json:"at_seconds"`
		ShotID    string   `json:"shot_id"`
		Path      string   `json:"path"`
		Revision  *int     `json:"revision"`
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{kind, at_seconds? | shot_id? | path?, revision}") {
		return
	}
	st, err := rt.delivery.SetThumbnail(r.Context(), pid(r),
		domain.DeliveryThumbnailInput{Kind: in.Kind, AtSeconds: in.AtSeconds, ShotID: in.ShotID, Path: in.Path}, *in.Revision)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryOutputs(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PlatformOutputs map[string]bool `json:"platform_outputs"`
		Zip             *bool           `json:"zip"`
		Revision        *int            `json:"revision"`
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{platform_outputs?, zip?, revision}") {
		return
	}
	st, err := rt.delivery.SetOutputs(r.Context(), pid(r), in.PlatformOutputs, in.Zip, *in.Revision)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryExport(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !readOptionalStrict(w, r, &in, "{}") {
		return
	}
	st, err := rt.delivery.Export(r.Context(), pid(r))
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryCancelExport(w http.ResponseWriter, r *http.Request) {
	n, ok := numberParam(w, r, "export", "lượt xuất")
	if !ok {
		return
	}
	st, err := rt.delivery.CancelExport(r.Context(), pid(r), n)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryLock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if !readOptionalStrict(w, r, &in, "{note}") {
		return
	}
	st, err := rt.delivery.Lock(r.Context(), pid(r), in.Note)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryPublish(w http.ResponseWriter, r *http.Request) {
	var in domain.DeliveryPublishRequest
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {output_id, channel_id?, visibility, publish_at?, confirm_republish?} không có khoá lạ")
		return
	}
	st, err := rt.delivery.Publish(r.Context(), pid(r), in)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryCancelPublish(w http.ResponseWriter, r *http.Request) {
	n, ok := numberParam(w, r, "publish", "lượt đăng")
	if !ok {
		return
	}
	st, err := rt.delivery.CancelPublish(r.Context(), pid(r), n)
	writeDelivery(w, st, err)
}

func (rt *Router) deliveryVersion(w http.ResponseWriter, r *http.Request) {
	n, ok := numberParam(w, r, "version", "phiên bản")
	if !ok {
		return
	}
	v, err := rt.delivery.Version(r.Context(), pid(r), n)
	writeDelivery(w, v, err)
}

// deliveryFile is delivery-manifest.json as served: the document with the
// publications of its version read at the time of the call.
type deliveryFile struct {
	domain.DeliveryManifest
	Publications []domain.DeliveryPublication `json:"publications"`
}

// deliveryExportJSON serves delivery-manifest.json as a download.
func (rt *Router) deliveryExportJSON(w http.ResponseWriter, r *http.Request) {
	n, draft, ok := finalQCQuery(w, r)
	if !ok {
		return
	}
	doc, pubs, err := rt.delivery.Document(r.Context(), pid(r), n, draft)
	if err != nil {
		writeDelivery(w, nil, err)
		return
	}
	raw, err := json.MarshalIndent(deliveryFile{DeliveryManifest: doc, Publications: pubs}, "", "  ")
	if err != nil {
		writeDelivery(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="delivery-manifest.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// deliveryExportMarkdown serves delivery-manifest.md, the Creator's template, as a download.
func (rt *Router) deliveryExportMarkdown(w http.ResponseWriter, r *http.Request) {
	n, draft, ok := finalQCQuery(w, r)
	if !ok {
		return
	}
	md, err := rt.delivery.Markdown(r.Context(), pid(r), n, draft)
	if err != nil {
		writeDelivery(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="delivery-manifest.md"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(md))
}

// deliveryInternal serves a locked delivery-manifest.
func (rt *Router) deliveryInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	n, _, ok := finalQCQuery(w, r)
	if !ok {
		return
	}
	doc, _, err := rt.delivery.Document(r.Context(), pid(r), n, false)
	writeDelivery(w, doc, err)
}

// deliveryRelease serves the publisher what it uploads, checked at the time of the call.
func (rt *Router) deliveryRelease(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("version"))
	output := r.URL.Query().Get("output")
	if err != nil || n < 1 || output == "" {
		writeError(w, http.StatusBadRequest, "cần ?version={n}&output={output_id}")
		return
	}
	rel, err := rt.delivery.Release(r.Context(), pid(r), n, output)
	writeDelivery(w, rel, err)
}

// deliveryExportResult records the outcome of an export the orchestrator relays.
func (rt *Router) deliveryExportResult(w http.ResponseWriter, r *http.Request) {
	n, ok := numberParam(w, r, "export", "lượt xuất")
	if !ok {
		return
	}
	var in domain.DeliveryExportResult
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest,
			"thân phải là {status, dir, files, checksums_path, zip, thumbnail, source_sha256, verified, error} không có khoá lạ")
		return
	}
	if err := rt.delivery.ExportResult(r.Context(), pid(r), n, in); err != nil {
		writeDelivery(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deliveryExportFiles lists the files api-gateway may serve of a ready export.
func (rt *Router) deliveryExportFiles(w http.ResponseWriter, r *http.Request) {
	n, ok := numberParam(w, r, "export", "lượt xuất")
	if !ok {
		return
	}
	files, err := rt.delivery.ExportFiles(r.Context(), pid(r), n)
	writeDelivery(w, files, err)
}

// deliveryPublishResult records the outcome of a publication the orchestrator relays.
func (rt *Router) deliveryPublishResult(w http.ResponseWriter, r *http.Request) {
	n, ok := numberParam(w, r, "publish", "lượt đăng")
	if !ok {
		return
	}
	var in domain.DeliveryPublishResult
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {status, youtube_video_url, caption_status, error} không có khoá lạ")
		return
	}
	if err := rt.delivery.PublishResult(r.Context(), pid(r), n, in); err != nil {
		writeDelivery(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
