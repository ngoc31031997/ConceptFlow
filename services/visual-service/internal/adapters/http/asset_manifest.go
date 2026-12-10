package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
)

// assetManifestDesk backs the routes of step 12 "Thiết kế tài nguyên".
type assetManifestDesk interface {
	State(ctx context.Context, projectID string) (*application.ManifestState, error)
	Rebuild(ctx context.Context, projectID string) (*application.ManifestState, error)
	AcceptFinding(ctx context.Context, projectID, findingID string) (*application.ManifestState, error)
	AcceptAllWarnings(ctx context.Context, projectID string) (*application.ManifestState, error)
	Lock(ctx context.Context, projectID, note string) (*application.ManifestState, error)
	Version(ctx context.Context, projectID string, version int) (application.ManifestVersionRecord, error)
	LatestDocument(ctx context.Context, projectID string) (json.RawMessage, error)
}

// WithAssetManifest adds the routes of step 12 to the router.
func (rt *Router) WithAssetManifest(desk assetManifestDesk) *Router {
	rt.manifest = desk
	return rt
}

func (rt *Router) mountAssetManifest(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/asset-manifest", rt.handleLatestManifest)
	r.Route("/v1/projects/{project_id}/asset-manifest", func(r chi.Router) {
		r.Get("/", rt.manifestState)
		r.Post("/rebuild", rt.manifestRebuild)
		r.Post("/findings/accept-all", rt.manifestAcceptAll)
		r.Post("/findings/{finding}/accept", rt.manifestAccept)
		r.Post("/lock", rt.manifestLock)
		r.Get("/versions/{version}", rt.manifestVersion)
	})
}

func (rt *Router) manifestState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.manifest.State(r.Context(), pid(r))
	writeConcept(w, st, err)
}

func (rt *Router) manifestRebuild(w http.ResponseWriter, r *http.Request) {
	st, err := rt.manifest.Rebuild(r.Context(), pid(r))
	writeConcept(w, st, err)
}

func (rt *Router) manifestAccept(w http.ResponseWriter, r *http.Request) {
	st, err := rt.manifest.AcceptFinding(r.Context(), pid(r), chi.URLParam(r, "finding"))
	writeConcept(w, st, err)
}

func (rt *Router) manifestAcceptAll(w http.ResponseWriter, r *http.Request) {
	st, err := rt.manifest.AcceptAllWarnings(r.Context(), pid(r))
	writeConcept(w, st, err)
}

func (rt *Router) manifestLock(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.manifest.Lock(r.Context(), pid(r), in.Note)
	writeConcept(w, st, err)
}

func (rt *Router) manifestVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.manifest.Version(r.Context(), pid(r), n)
	writeConcept(w, v, err)
}

// handleLatestManifest serves the latest locked asset manifest to a later step.
func (rt *Router) handleLatestManifest(w http.ResponseWriter, r *http.Request) {
	doc, err := rt.manifest.LatestDocument(r.Context(), pid(r))
	if err != nil {
		writeConceptError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc)
}
