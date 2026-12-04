package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
)

// runningRegister lists and stops the AI commands holding parts now. See ADR-0058.
type runningRegister interface {
	List(projectID string) []application.RunningWork
	CancelKey(projectID, scope, key string) (bool, error)
}

// WithRunning adds the routes of the running AI commands; call it before Handler.
func (rt *Router) WithRunning(reg runningRegister) *Router {
	rt.running = reg
	return rt
}

func (rt *Router) mountRunning(r chi.Router) {
	r.Route("/v1/projects/{project_id}/visual/running", func(r chi.Router) {
		r.Get("/", rt.runningList)
		r.Post("/{scope}/{key}/cancel", rt.runningCancel)
	})
}

func (rt *Router) runningList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"running": rt.running.List(pid(r))})
}

func (rt *Router) runningCancel(w http.ResponseWriter, r *http.Request) {
	stopped, err := rt.running.CancelKey(pid(r), chi.URLParam(r, "scope"), chi.URLParam(r, "key"))
	if err != nil {
		writeConceptError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": stopped})
}
