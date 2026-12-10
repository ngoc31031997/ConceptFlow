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

// motionSpecDesk backs the routes of step 13 "Thiết kế chuyển động".
type motionSpecDesk interface {
	State(ctx context.Context, projectID string) (*application.MotionState, error)
	Impact(ctx context.Context, projectID string) (*application.MotionImpact, error)
	Refresh(ctx context.Context, projectID string) (*application.MotionState, error)
	ConfirmBeat(ctx context.Context, projectID, beat string) (*application.MotionState, error)
	UpdateShot(ctx context.Context, projectID, shotID string, edit domain.ShotEdit) (*application.MotionState, error)
	Lock(ctx context.Context, projectID, note string) (*application.MotionState, error)
	Unlock(ctx context.Context, projectID string) (*application.MotionState, error)
	Version(ctx context.Context, projectID string, version int) (application.MotionVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.MotionSpec, error)
	SetModel(ctx context.Context, projectID, model string) (*application.MotionState, error)
	GenerateBeat(ctx context.Context, projectID, beat, note string) (*application.MotionState, error)
	FixShot(ctx context.Context, projectID, shotID, note string) (*application.MotionState, error)
}

// WithMotionSpec adds the routes of step 13 to the router.
func (rt *Router) WithMotionSpec(desk motionSpecDesk) *Router {
	rt.motion = desk
	return rt
}

func (rt *Router) mountMotionSpec(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/motion-spec", rt.motionInternal)
	r.Get("/v1/projects/{project_id}/documents/motion-spec.json", rt.motionExport)
	r.Route("/v1/projects/{project_id}/motion-spec", func(r chi.Router) {
		r.Get("/", rt.motionState)
		r.Get("/inputs/impact", rt.motionImpact)
		r.Post("/inputs/refresh", rt.motionRefresh)
		r.Put("/model", rt.motionModel)
		r.With(externalAI).Post("/beats/{beat}/generate", rt.motionGenerate)
		r.Post("/beats/{beat}/confirm", rt.motionConfirm)
		r.Put("/shots/{shot}", rt.motionShot)
		r.With(externalAI).Post("/shots/{shot}/fix", rt.motionShotFix)
		r.Post("/lock", rt.motionLock)
		r.Post("/unlock", rt.motionUnlock)
		r.Get("/versions/{version}", rt.motionVersion)
	})
}

// lockBlockersBody is the 409 answer of a refused lock, with every reason.
type lockBlockersBody struct {
	Error    string   `json:"error"`
	Code     string   `json:"code"`
	Blockers []string `json:"blockers"`
}

// writeMotion answers a step 13 call; errors of other steps go through writeConceptError.
func writeMotion(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var blocked *domain.MotionLockError
	if errors.As(err, &blocked) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: blocked.Blockers})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrMotionInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrMotionInputsOutdated, http.StatusConflict, "inputs_outdated"},
		{domain.ErrMotionLocked, http.StatusConflict, "motion_locked"},
		{domain.ErrMotionNoDraft, http.StatusConflict, "motion_no_draft"},
		{domain.ErrMotionDraftExists, http.StatusConflict, "motion_draft_exists"},
		{domain.ErrMotionNotLocked, http.StatusConflict, "motion_not_locked"},
		{domain.ErrBeatHasNoMotion, http.StatusConflict, "beat_has_no_motion"},
		{domain.ErrMotionDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrMotionShotChanged, http.StatusConflict, "shot_changed_since_preview"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrShotHasNoErrors, http.StatusConflict, "shot_has_no_errors"},
		{domain.ErrUnknownMotionBeat, http.StatusNotFound, ""},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeJSON(w, c.status, codedError{Error: err.Error(), Code: c.code})
			return
		}
	}
	writeConceptError(w, err)
}

func (rt *Router) motionState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.motion.State(r.Context(), pid(r))
	writeMotion(w, st, err)
}

func (rt *Router) motionImpact(w http.ResponseWriter, r *http.Request) {
	out, err := rt.motion.Impact(r.Context(), pid(r))
	writeMotion(w, out, err)
}

func (rt *Router) motionRefresh(w http.ResponseWriter, r *http.Request) {
	st, err := rt.motion.Refresh(r.Context(), pid(r))
	writeMotion(w, st, err)
}

func (rt *Router) motionConfirm(w http.ResponseWriter, r *http.Request) {
	st, err := rt.motion.ConfirmBeat(r.Context(), pid(r), chi.URLParam(r, "beat"))
	writeMotion(w, st, err)
}

// motionModel saves the model the video's step 13 runs on.
func (rt *Router) motionModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model string `json:"model"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.motion.SetModel(r.Context(), pid(r), in.Model)
	writeMotion(w, st, err)
}

// motionGenerate runs the AI turn of one beat with the Creator's note.
func (rt *Router) motionGenerate(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.motion.GenerateBeat(r.Context(), pid(r), chi.URLParam(r, "beat"), in.Note)
	writeMotion(w, st, err)
}

// motionShotFix runs the AI turn that fixes the failed checks of one shot.
func (rt *Router) motionShotFix(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.motion.FixShot(r.Context(), pid(r), chi.URLParam(r, "shot"), in.Note)
	writeMotion(w, st, err)
}

func (rt *Router) motionShot(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fields domain.ShotEdit `json:"fields"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.motion.UpdateShot(r.Context(), pid(r), chi.URLParam(r, "shot"), in.Fields)
	writeMotion(w, st, err)
}

func (rt *Router) motionLock(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.motion.Lock(r.Context(), pid(r), in.Note)
	writeMotion(w, st, err)
}

func (rt *Router) motionUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.motion.Unlock(r.Context(), pid(r))
	writeMotion(w, st, err)
}

func (rt *Router) motionVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.motion.Version(r.Context(), pid(r), n)
	writeMotion(w, v, err)
}

// motionDocument reads ?version=n and ?draft=true and returns the document.
func (rt *Router) motionDocument(w http.ResponseWriter, r *http.Request) (domain.MotionSpec, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return domain.MotionSpec{}, false
		}
		n = v
	}
	doc, err := rt.motion.Document(r.Context(), pid(r), n, r.URL.Query().Get("draft") == "true")
	if err != nil {
		writeMotion(w, nil, err)
		return domain.MotionSpec{}, false
	}
	return doc, true
}

// motionExport serves motion-spec.json as a download.
func (rt *Router) motionExport(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.motionDocument(w, r)
	if !ok {
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeMotion(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="motion-spec.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// motionInternal serves a locked motion-spec to a later step.
func (rt *Router) motionInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	doc, ok := rt.motionDocument(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
