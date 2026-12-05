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

// animaticReviewDesk backs the routes of step 14 "Animatic & duyệt tiền kỳ".
type animaticReviewDesk interface {
	State(ctx context.Context, projectID string) (*application.AnimaticState, error)
	Refresh(ctx context.Context, projectID string) (*application.AnimaticState, error)
	Voice(ctx context.Context, projectID string, force bool) (*application.AnimaticState, error)
	Build(ctx context.Context, projectID string) (*application.AnimaticState, error)
	BuildResult(ctx context.Context, projectID string, buildNo int, result domain.AnimaticBuildResult) error
	UpdateSummary(ctx context.Context, projectID, summary string) (*application.AnimaticState, error)
	AddIssue(ctx context.Context, projectID string, in domain.AnimaticIssueInput) (*application.AnimaticState, error)
	UpdateIssue(ctx context.Context, projectID, issueID string, in domain.AnimaticIssueInput, status string) (*application.AnimaticState, error)
	DeleteIssue(ctx context.Context, projectID, issueID string) (*application.AnimaticState, error)
	SetDecision(ctx context.Context, projectID, decision string) (*application.AnimaticState, error)
	Review(ctx context.Context, projectID, note string) (*application.AnimaticState, error)
	Lock(ctx context.Context, projectID, note string) (*application.AnimaticState, error)
	Unlock(ctx context.Context, projectID string) (*application.AnimaticState, error)
	Version(ctx context.Context, projectID string, version int) (application.AnimaticVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.AnimaticReview, error)
	SetModel(ctx context.Context, projectID, model string) (*application.AnimaticState, error)
}

// WithAnimaticReview adds the routes of step 14 to the router.
func (rt *Router) WithAnimaticReview(desk animaticReviewDesk) *Router {
	rt.animatic = desk
	return rt
}

func (rt *Router) mountAnimaticReview(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/animatic-review", rt.animaticInternal)
	r.Post("/internal/v1/visual/{project_id}/animatic/builds/{build}/result", rt.animaticBuildResult)
	r.Get("/v1/projects/{project_id}/documents/animatic-review.json", rt.animaticExport)
	r.Route("/v1/projects/{project_id}/animatic-review", func(r chi.Router) {
		r.Get("/", rt.animaticState)
		r.Post("/inputs/refresh", rt.animaticRefresh)
		r.Post("/voice", rt.animaticVoice)
		r.Post("/build", rt.animaticBuild)
		r.Put("/summary", rt.animaticSummary)
		r.Post("/issues", rt.animaticAddIssue)
		r.Put("/issues/{issue}", rt.animaticUpdateIssue)
		r.Delete("/issues/{issue}", rt.animaticDeleteIssue)
		r.With(externalAI).Post("/review", rt.animaticReview)
		r.Put("/decision", rt.animaticDecision)
		r.Post("/lock", rt.animaticLock)
		r.Post("/unlock", rt.animaticUnlock)
		r.Get("/versions/{version}", rt.animaticVersion)
		r.Put("/model", rt.animaticModel)
	})
}

// writeAnimatic answers a step 14 call; errors of other steps go through writeConceptError.
func writeAnimatic(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var blocked *domain.AnimaticLockError
	if errors.As(err, &blocked) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: blocked.Blockers})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrReviewInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrReviewInputsOutdated, http.StatusConflict, "inputs_outdated"},
		{domain.ErrVoiceNotReady, http.StatusConflict, "voice_not_ready"},
		{domain.ErrFramesMissing, http.StatusConflict, "frames_missing"},
		{domain.ErrBuildRunning, http.StatusConflict, "build_running"},
		{domain.ErrNoAnimatic, http.StatusConflict, "no_animatic"},
		{domain.ErrAnimaticStale, http.StatusConflict, "animatic_stale"},
		{domain.ErrReviewLocked, http.StatusConflict, "review_locked"},
		{domain.ErrReviewNoDraft, http.StatusConflict, "review_no_draft"},
		{domain.ErrReviewDraftExists, http.StatusConflict, "review_draft_exists"},
		{domain.ErrReviewNotLocked, http.StatusConflict, "review_not_locked"},
		{domain.ErrReviewDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrReviewChangedSincePreview, http.StatusConflict, "draft_changed_since_preview"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrBuildFinished, http.StatusConflict, "build_finished"},
		{domain.ErrUnknownIssue, http.StatusNotFound, ""},
		{domain.ErrUnknownBuild, http.StatusNotFound, ""},
		{domain.ErrVoiceNotConfigured, http.StatusServiceUnavailable, ""},
		{domain.ErrVoiceFailed, http.StatusBadGateway, ""},
		{domain.ErrBuildRequestFailed, http.StatusBadGateway, ""},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeJSON(w, c.status, codedError{Error: err.Error(), Code: c.code})
			return
		}
	}
	writeConceptError(w, err)
}

func (rt *Router) animaticState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animatic.State(r.Context(), pid(r))
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticRefresh(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animatic.Refresh(r.Context(), pid(r))
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticVoice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Force bool `json:"force"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animatic.Voice(r.Context(), pid(r), in.Force)
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticBuild(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animatic.Build(r.Context(), pid(r))
	writeAnimatic(w, st, err)
}

// animaticBuildResult records the outcome of a build the orchestrator relays.
func (rt *Router) animaticBuildResult(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "build"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số bản dựng không hợp lệ")
		return
	}
	var in domain.AnimaticBuildResult
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.animatic.BuildResult(r.Context(), pid(r), n, in); err != nil {
		writeAnimatic(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (rt *Router) animaticSummary(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Summary string `json:"summary"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animatic.UpdateSummary(r.Context(), pid(r), in.Summary)
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticAddIssue(w http.ResponseWriter, r *http.Request) {
	var in domain.AnimaticIssueInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animatic.AddIssue(r.Context(), pid(r), in)
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticUpdateIssue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		domain.AnimaticIssueInput
		Status string `json:"status"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animatic.UpdateIssue(r.Context(), pid(r), chi.URLParam(r, "issue"), in.AnimaticIssueInput, in.Status)
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticDeleteIssue(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animatic.DeleteIssue(r.Context(), pid(r), chi.URLParam(r, "issue"))
	writeAnimatic(w, st, err)
}

// animaticReview runs the AI review of the animatic with the Creator's note.
func (rt *Router) animaticReview(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animatic.Review(r.Context(), pid(r), in.Note)
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticDecision(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision *string `json:"decision"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	decision := ""
	if in.Decision != nil {
		decision = *in.Decision
	}
	st, err := rt.animatic.SetDecision(r.Context(), pid(r), decision)
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticLock(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animatic.Lock(r.Context(), pid(r), in.Note)
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.animatic.Unlock(r.Context(), pid(r))
	writeAnimatic(w, st, err)
}

func (rt *Router) animaticVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.animatic.Version(r.Context(), pid(r), n)
	writeAnimatic(w, v, err)
}

// animaticModel saves the model the video's step 14 runs on.
func (rt *Router) animaticModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model string `json:"model"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.animatic.SetModel(r.Context(), pid(r), in.Model)
	writeAnimatic(w, st, err)
}

// animaticDocument reads ?version=n and ?draft=true and returns the document.
func (rt *Router) animaticDocument(w http.ResponseWriter, r *http.Request) (domain.AnimaticReview, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return domain.AnimaticReview{}, false
		}
		n = v
	}
	doc, err := rt.animatic.Document(r.Context(), pid(r), n, r.URL.Query().Get("draft") == "true")
	if err != nil {
		writeAnimatic(w, nil, err)
		return domain.AnimaticReview{}, false
	}
	return doc, true
}

// animaticExport serves animatic-review.json as a download.
func (rt *Router) animaticExport(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.animaticDocument(w, r)
	if !ok {
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeAnimatic(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="animatic-review.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// animaticInternal serves a locked animatic-review to a later step.
func (rt *Router) animaticInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	doc, ok := rt.animaticDocument(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
