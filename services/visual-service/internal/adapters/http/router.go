// Package http is visual-service's HTTP adapter.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
)

// deleteProjectUseCase backs DELETE /internal/v1/visual/{project_id}.
type deleteProjectUseCase interface {
	Execute(ctx context.Context, projectID string) error
}

// Router builds visual-service's routes.
type Router struct {
	deleteProject    deleteProjectUseCase
	concept          conceptDesk
	plan             planDesk
	sequence         sequenceDesk
	storyboard       storyboardDesk
	manifest         assetManifestDesk
	proposals        assetProposalDesk
	motion           motionSpecDesk
	animatic         animaticReviewDesk
	production       assetProductionDesk
	animation        animationProductionDesk
	shotReview       shotReviewDesk
	edit             editManifestDesk
	audio            audioLibraryDesk
	sound            soundMixDesk
	finalQC          finalQCDesk
	delivery         deliveryDesk
	aiRuns           aiRunsDesk
	running          runningRegister
	handler          http.Handler
	referenceLibrary referenceLibraryUseCase
}

// NewRouter returns the router.
func NewRouter(deleteProject deleteProjectUseCase) *Router {
	return &Router{deleteProject: deleteProject}
}

// Handler returns the chi router with every route.
func (rt *Router) Handler() http.Handler {
	r := chi.NewRouter()
	r.Get("/health", rt.handleHealth)
	r.Delete("/internal/v1/visual/{project_id}", rt.handleDeleteProject)
	if rt.concept != nil {
		rt.mountConcept(r)
	}
	if rt.plan != nil {
		rt.mountPlan(r)
	}
	if rt.sequence != nil {
		rt.mountSequence(r)
	}
	if rt.storyboard != nil {
		rt.mountStoryboard(r)
	}
	if rt.manifest != nil {
		rt.mountAssetManifest(r)
	}
	if rt.proposals != nil {
		rt.mountAssetProposals(r)
	}
	if rt.motion != nil {
		rt.mountMotionSpec(r)
	}
	if rt.animatic != nil {
		rt.mountAnimaticReview(r)
	}
	if rt.production != nil {
		rt.mountAssetProduction(r)
	}
	if rt.animation != nil {
		rt.mountAnimationProduction(r)
	}
	if rt.shotReview != nil {
		rt.mountShotReview(r)
	}
	if rt.edit != nil {
		rt.mountEditManifest(r)
	}
	if rt.sound != nil {
		rt.mountSoundMix(r)
	}
	if rt.finalQC != nil {
		rt.mountFinalQC(r)
	}
	if rt.delivery != nil {
		rt.mountDelivery(r)
	}
	rt.mountReferenceLibrary(r)
	if rt.audio != nil {
		rt.mountAudioLibrary(r)
	}
	if rt.aiRuns != nil {
		rt.mountAIRuns(r)
	}
	if rt.running != nil {
		rt.mountRunning(r)
	}
	rt.handler = r
	return r
}

func (rt *Router) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleDeleteProject removes a deleted video's data; the orchestrator calls it
// at the end of the delete saga.
func (rt *Router) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	err := rt.deleteProject.Execute(r.Context(), chi.URLParam(r, "project_id"))
	switch {
	case errors.Is(err, application.ErrNoProjectID):
		writeError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
