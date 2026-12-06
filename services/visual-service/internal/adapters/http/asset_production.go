package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
	"visual/internal/domain"
)

// assetProductionDesk backs the routes of step 15 "Sản xuất hình".
type assetProductionDesk interface {
	State(ctx context.Context, projectID string) (*application.AssetProductionState, error)
	Refresh(ctx context.Context, projectID string) (*application.AssetProductionState, error)
	Complete(ctx context.Context, projectID, assetID string, version int, note string) (*application.AssetProductionState, error)
	Uncomplete(ctx context.Context, projectID, assetID string) (*application.AssetProductionState, error)
	Preview(ctx context.Context, projectID, assetID string) ([]byte, error)
	Code(ctx context.Context, projectID, assetID string) (application.AssetCode, error)
	Lock(ctx context.Context, projectID, note string) (*application.AssetProductionState, error)
	Unlock(ctx context.Context, projectID string) (*application.AssetProductionState, error)
	Version(ctx context.Context, projectID string, version int) (application.AssetProductionVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.AssetProduction, error)
}

// WithAssetProduction adds the routes of step 15 to the router.
func (rt *Router) WithAssetProduction(desk assetProductionDesk) *Router {
	rt.production = desk
	return rt
}

func (rt *Router) mountAssetProduction(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/asset-production", rt.productionInternal)
	r.Get("/v1/projects/{project_id}/documents/asset-production.json", rt.productionExport)
	r.Route("/v1/projects/{project_id}/asset-production", func(r chi.Router) {
		r.Get("/", rt.productionState)
		r.Post("/inputs/refresh", rt.productionRefresh)
		r.Post("/assets/{asset_id}/complete", rt.productionComplete)
		r.Post("/assets/{asset_id}/uncomplete", rt.productionUncomplete)
		r.Get("/assets/{asset_id}/preview", rt.productionPreview)
		r.Get("/assets/{asset_id}/code", rt.productionCode)
		r.Post("/lock", rt.productionLock)
		r.Post("/unlock", rt.productionUnlock)
		r.Get("/versions/{version}", rt.productionVersion)
	})
}

// assetChangedBody is the 409 answer when assets were redrawn since they were read.
type assetChangedBody struct {
	Error  string                             `json:"error"`
	Code   string                             `json:"code"`
	Assets []application.AssetVersionMismatch `json:"assets"`
}

// writeProduction answers a step 15 call; errors of other kinds go through writeConceptError.
func writeProduction(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var blocked *domain.ProductionLockError
	if errors.As(err, &blocked) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: blocked.Blockers})
		return
	}
	var changed *application.AssetChangedError
	if errors.As(err, &changed) {
		assets := changed.Assets
		if assets == nil {
			assets = []application.AssetVersionMismatch{}
		}
		writeJSON(w, http.StatusConflict, assetChangedBody{Error: err.Error(), Code: "asset_changed", Assets: assets})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrProductionInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrAnimaticNotApproved, http.StatusConflict, "animatic_not_approved"},
		{domain.ErrProductionLocked, http.StatusConflict, "production_locked"},
		{domain.ErrProductionNoDraft, http.StatusConflict, "production_no_draft"},
		{domain.ErrProductionDraftExists, http.StatusConflict, "production_draft_exists"},
		{domain.ErrProductionNotLocked, http.StatusConflict, "production_not_locked"},
		{domain.ErrAssetChanged, http.StatusConflict, "asset_changed"},
		{domain.ErrAssetHasErrors, http.StatusConflict, "asset_has_errors"},
		{domain.ErrProductionDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrUnknownProductionAsset, http.StatusNotFound, ""},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeJSON(w, c.status, codedError{Error: err.Error(), Code: c.code})
			return
		}
	}
	writeConceptError(w, err)
}

func aid(r *http.Request) string { return chi.URLParam(r, "asset_id") }

func (rt *Router) productionState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.production.State(r.Context(), pid(r))
	writeProduction(w, st, err)
}

func (rt *Router) productionRefresh(w http.ResponseWriter, r *http.Request) {
	st, err := rt.production.Refresh(r.Context(), pid(r))
	writeProduction(w, st, err)
}

func (rt *Router) productionComplete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version *int   `json:"version"`
		Note    string `json:"note"`
	}
	if err := decodeBody(r, &in); err != nil || in.Version == nil || *in.Version < 0 {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.production.Complete(r.Context(), pid(r), aid(r), *in.Version, in.Note)
	writeProduction(w, st, err)
}

func (rt *Router) productionUncomplete(w http.ResponseWriter, r *http.Request) {
	st, err := rt.production.Uncomplete(r.Context(), pid(r), aid(r))
	writeProduction(w, st, err)
}

// productionPreview passes rendering's PNG of the asset's current drawing on.
func (rt *Router) productionPreview(w http.ResponseWriter, r *http.Request) {
	png, err := rt.production.Preview(r.Context(), pid(r), aid(r))
	if err != nil {
		writeProduction(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(png)
}

func (rt *Router) productionCode(w http.ResponseWriter, r *http.Request) {
	code, err := rt.production.Code(r.Context(), pid(r), aid(r))
	writeProduction(w, code, err)
}

func (rt *Router) productionLock(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.production.Lock(r.Context(), pid(r), in.Note)
	writeProduction(w, st, err)
}

func (rt *Router) productionUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.production.Unlock(r.Context(), pid(r))
	writeProduction(w, st, err)
}

func (rt *Router) productionVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.production.Version(r.Context(), pid(r), n)
	writeProduction(w, v, err)
}

// productionDocument reads ?version=n and ?draft=true and returns the document.
func (rt *Router) productionDocument(w http.ResponseWriter, r *http.Request) (domain.AssetProduction, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return domain.AssetProduction{}, false
		}
		n = v
	}
	doc, err := rt.production.Document(r.Context(), pid(r), n, r.URL.Query().Get("draft") == "true")
	if err != nil {
		writeProduction(w, nil, err)
		return domain.AssetProduction{}, false
	}
	return doc, true
}

// productionExport serves asset-production.json as a download.
func (rt *Router) productionExport(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.productionDocument(w, r)
	if !ok {
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeProduction(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="asset-production.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// productionInternal serves a locked asset-production to a later step.
func (rt *Router) productionInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	doc, ok := rt.productionDocument(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
