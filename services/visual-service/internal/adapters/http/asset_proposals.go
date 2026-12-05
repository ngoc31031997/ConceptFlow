package http

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
)

// assetProposalDesk backs the proposals routes of step 12.
type assetProposalDesk interface {
	List(ctx context.Context, projectID string) (*application.ProposalsView, error)
	Generate(ctx context.Context, projectID, note string) (*application.ProposalsView, error)
	Drop(ctx context.Context, projectID, proposalID string) (*application.ProposalsView, error)
	Impact(ctx context.Context, projectID, proposalID string) (*application.ProposalImpact, error)
	Approve(ctx context.Context, projectID, proposalID string) (*application.ProposalsView, error)
}

// WithAssetProposals adds the proposals routes of step 12 to the router; they
// are mounted with the asset manifest's routes.
func (rt *Router) WithAssetProposals(desk assetProposalDesk) *Router {
	rt.proposals = desk
	return rt
}

func (rt *Router) mountAssetProposals(r chi.Router) {
	r.Route("/v1/projects/{project_id}/asset-manifest/proposals", func(r chi.Router) {
		r.Get("/", rt.proposalList)
		r.With(externalAI).Post("/generate", rt.proposalGenerate)
		r.Get("/{proposal}/impact", rt.proposalImpact)
		r.Post("/{proposal}/drop", rt.proposalDrop)
		r.Post("/{proposal}/approve", rt.proposalApprove)
	})
}

func (rt *Router) proposalList(w http.ResponseWriter, r *http.Request) {
	v, err := rt.proposals.List(r.Context(), pid(r))
	writeConcept(w, v, err)
}

func (rt *Router) proposalGenerate(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	v, err := rt.proposals.Generate(r.Context(), pid(r), in.Note)
	writeConcept(w, v, err)
}

func (rt *Router) proposalImpact(w http.ResponseWriter, r *http.Request) {
	v, err := rt.proposals.Impact(r.Context(), pid(r), chi.URLParam(r, "proposal"))
	writeConcept(w, v, err)
}

func (rt *Router) proposalDrop(w http.ResponseWriter, r *http.Request) {
	v, err := rt.proposals.Drop(r.Context(), pid(r), chi.URLParam(r, "proposal"))
	writeConcept(w, v, err)
}

func (rt *Router) proposalApprove(w http.ResponseWriter, r *http.Request) {
	v, err := rt.proposals.Approve(r.Context(), pid(r), chi.URLParam(r, "proposal"))
	writeConcept(w, v, err)
}
