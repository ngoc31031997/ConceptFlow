package http

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
	"visual/internal/domain"
)

// animationProductionDesk backs the routes of step 16 "Sản xuất animation".
type animationProductionDesk interface {
	State(ctx context.Context, projectID string) (*application.AnimationProductionState, error)
	Refresh(ctx context.Context, projectID string) (*application.AnimationProductionState, error)
	EditTimeline(ctx context.Context, projectID, shotID string, edit application.TimelineEdit) (*application.AnimationProductionState, error)
	Confirm(ctx context.Context, projectID, shotID string) (*application.AnimationProductionState, error)
	Lock(ctx context.Context, projectID, note string) (*application.AnimationProductionState, error)
	Unlock(ctx context.Context, projectID string) (*application.AnimationProductionState, error)
	Version(ctx context.Context, projectID string, version int) (application.AnimationVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.AnimationProduction, error)
	BuildResult(ctx context.Context, projectID string, buildNo int, result domain.AnimationBuildResult) error
	Generate(ctx context.Context, projectID, shotID, note string) (*application.AnimationProductionState, error)
	SetModel(ctx context.Context, projectID, model string) (*application.AnimationProductionState, error)
	Render(ctx context.Context, projectID, shotID string) (*application.AnimationProductionState, error)
	RenderShots(ctx context.Context, projectID string, shotIDs []string) (*application.AnimationRenderState, error)
	CancelRender(ctx context.Context, projectID string, buildNo int) (*application.AnimationProductionState, error)
}

// WithAnimationProduction adds the routes of step 16 to the router.
func (rt *Router) WithAnimationProduction(desk animationProductionDesk) *Router {
	rt.animation = desk
	return rt
}

func (rt *Router) mountAnimationProduction(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/animation-production", rt.animationInternal)
	r.Post("/internal/v1/visual/{project_id}/animation/builds/{build}/result", rt.animationBuildResult)
	r.Get("/v1/projects/{project_id}/documents/animation-production.json", rt.animationExport)
	r.Get("/v1/projects/{project_id}/documents/shot-status.csv", rt.animationCSV)
	r.Route("/v1/projects/{project_id}/animation-production", func(r chi.Router) {
		r.Get("/", rt.animationState)
		r.Post("/inputs/refresh", rt.animationRefresh)
		r.Put("/model", rt.animationModel)
		r.With(externalAI).Post("/shots/{shot_id}/generate", rt.animationGenerate)
		r.Put("/shots/{shot_id}/timeline", rt.animationTimeline)
		r.Post("/shots/{shot_id}/confirm", rt.animationConfirm)
		r.Post("/shots/{shot_id}/render", rt.animationRender)
		r.Post("/render", rt.animationRenderShots)
		r.Post("/builds/{build}/cancel", rt.animationCancelRender)
		r.Post("/lock", rt.animationLock)
		r.Post("/unlock", rt.animationUnlock)
		r.Get("/versions/{version}", rt.animationVersion)
	})
}

// writeAnimation answers a step 16 call; errors of other kinds go through writeConceptError.
func writeAnimation(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var blocked *domain.AnimationLockError
	if errors.As(err, &blocked) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: blocked.Blockers})
		return
	}
	var renderBlocked *domain.ShotRenderChecksError
	if errors.As(err, &renderBlocked) {
		writeJSON(w, http.StatusConflict, renderChecksBody{Error: err.Error(), Code: "checks_failed", Checks: renderBlocked.Checks})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrAnimationInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrAnimationChainOutdated, http.StatusConflict, "chain_outdated"},
		{domain.ErrAnimationOutputMode, http.StatusConflict, "output_mode_unsupported"},
		{domain.ErrAnimationLocked, http.StatusConflict, "animation_locked"},
		{domain.ErrAnimationNoDraft, http.StatusConflict, "animation_no_draft"},
		{domain.ErrAnimationDraftExists, http.StatusConflict, "animation_draft_exists"},
		{domain.ErrAnimationNotLocked, http.StatusConflict, "animation_not_locked"},
		{domain.ErrAnimationDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrTimelineIncomplete, http.StatusConflict, "timeline_incomplete"},
		{domain.ErrAnimationBuildRunning, http.StatusConflict, "build_running"},
		{domain.ErrAnimationInputsOutdated, http.StatusConflict, "inputs_outdated"},
		{domain.ErrAnimationShotChangedSincePreview, http.StatusConflict, "shot_changed_since_preview"},
		{domain.ErrAnimationShotHasNoErrors, http.StatusConflict, "shot_has_no_errors"},
		{domain.ErrAnimationBuildFinished, http.StatusConflict, "build_finished"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrUnknownAnimationShot, http.StatusNotFound, ""},
		{domain.ErrUnknownAnimationBuild, http.StatusNotFound, ""},
		{domain.ErrShotRenderRequestFailed, http.StatusBadGateway, ""},
		{domain.ErrShotStillFailed, http.StatusBadGateway, ""},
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

// renderChecksBody is the 409 answer of a render refused by the shot's check
// errors, listing them.
type renderChecksBody struct {
	Error  string                  `json:"error"`
	Code   string                  `json:"code"`
	Checks []domain.AnimationCheck `json:"checks"`
}

func shotParam(r *http.Request) string { return chi.URLParam(r, "shot_id") }

func (rt *Router) animationState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animation.State(r.Context(), pid(r))
	writeAnimation(w, st, err)
}

func (rt *Router) animationRefresh(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animation.Refresh(r.Context(), pid(r))
	writeAnimation(w, st, err)
}

// animationTimeline reads {fields:{tracks?, extra_placements?, review_note?}}
// strictly: an unknown key anywhere but inside params is a 400.
func (rt *Router) animationTimeline(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fields *application.TimelineEdit `json:"fields"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Fields == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {fields:{tracks?, extra_placements?, review_note?}} không có khoá lạ")
		return
	}
	st, err := rt.animation.EditTimeline(r.Context(), pid(r), shotParam(r), *in.Fields)
	writeAnimation(w, st, err)
}

// animationModel saves the model the video's step 16 runs on; "" is the step default.
func (rt *Router) animationModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model string `json:"model"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animation.SetModel(r.Context(), pid(r), in.Model)
	writeAnimation(w, st, err)
}

// animationGenerate runs the AI turn that writes one shot's timeline with the Creator's note.
func (rt *Router) animationGenerate(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animation.Generate(r.Context(), pid(r), shotParam(r), in.Note)
	writeAnimation(w, st, err)
}

func (rt *Router) animationConfirm(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animation.Confirm(r.Context(), pid(r), shotParam(r))
	writeAnimation(w, st, err)
}

// animationRender sends one shot to render again, without the AI.
func (rt *Router) animationRender(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animation.Render(r.Context(), pid(r), shotParam(r))
	writeAnimation(w, st, err)
}

// animationCancelRender drops a shot render that has no outcome yet.
func (rt *Router) animationCancelRender(w http.ResponseWriter, r *http.Request) {
	n, ok := buildParam(w, r)
	if !ok {
		return
	}
	st, err := rt.animation.CancelRender(r.Context(), pid(r), n)
	writeAnimation(w, st, err)
}

// animationRenderShots reads {shots:[shot_id]} strictly and sends each shot
// to render; the answer lists the shots left out in skipped.
func (rt *Router) animationRenderShots(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Shots []string `json:"shots"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {shots:[shot_id]} không có khoá lạ")
		return
	}
	st, err := rt.animation.RenderShots(r.Context(), pid(r), in.Shots)
	writeAnimation(w, st, err)
}

func (rt *Router) animationLock(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animation.Lock(r.Context(), pid(r), in.Note)
	writeAnimation(w, st, err)
}

func (rt *Router) animationUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animation.Unlock(r.Context(), pid(r))
	writeAnimation(w, st, err)
}

func (rt *Router) animationVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.animation.Version(r.Context(), pid(r), n)
	writeAnimation(w, v, err)
}

// animationDocument reads ?version=n and ?draft=true and returns the document.
func (rt *Router) animationDocument(w http.ResponseWriter, r *http.Request) (domain.AnimationProduction, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return domain.AnimationProduction{}, false
		}
		n = v
	}
	doc, err := rt.animation.Document(r.Context(), pid(r), n, r.URL.Query().Get("draft") == "true")
	if err != nil {
		writeAnimation(w, nil, err)
		return domain.AnimationProduction{}, false
	}
	return doc, true
}

// animationExport serves animation-production.json as a download.
func (rt *Router) animationExport(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.animationDocument(w, r)
	if !ok {
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeAnimation(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="animation-production.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// animationCSV serves shot-status.csv: the Creator's five columns.
func (rt *Router) animationCSV(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.animationDocument(w, r)
	if !ok {
		return
	}
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	if err := cw.Write(domain.ShotStatusCSVHeader); err != nil {
		writeAnimation(w, nil, err)
		return
	}
	if err := cw.WriteAll(domain.ShotStatusCSVRows(doc)); err != nil {
		writeAnimation(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="shot-status.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// animationInternal serves a locked animation-production to a later step.
func (rt *Router) animationInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	doc, ok := rt.animationDocument(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// animationBuildResult records the outcome of a shot render the orchestrator relays.
func (rt *Router) animationBuildResult(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "build"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số bản render không hợp lệ")
		return
	}
	var in domain.AnimationBuildResult
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.animation.BuildResult(r.Context(), pid(r), n, in); err != nil {
		writeAnimation(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
