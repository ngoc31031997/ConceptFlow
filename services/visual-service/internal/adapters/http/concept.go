package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
	"visual/internal/domain"
)

// conceptDesk backs the routes of step 8 "Ngôn ngữ hình ảnh".
type conceptDesk interface {
	State(ctx context.Context, projectID string) (*application.ConceptState, error)
	SetRefs(ctx context.Context, projectID string, refIDs []string) (*application.ConceptState, error)
	SetModel(ctx context.Context, projectID, model string) (*application.ConceptState, error)
	Generate(ctx context.Context, projectID, note string, rewriteAll bool) (*application.ConceptState, error)
	GenerateUnit(ctx context.Context, projectID, key, note string) (*application.ConceptState, error)
	Edit(ctx context.Context, projectID, key string, fields map[string]json.RawMessage) (*application.ConceptState, error)
	Approve(ctx context.Context, projectID, key string) (*application.ConceptState, error)
	Unapprove(ctx context.Context, projectID, key string) (*application.ConceptState, error)
	ApproveAll(ctx context.Context, projectID string) (*application.ConceptState, error)
	Review(ctx context.Context, projectID, note string) (*application.ConceptState, error)
	ApplyFinding(ctx context.Context, projectID, findingID string) (*application.ConceptState, error)
	AcceptFinding(ctx context.Context, projectID, findingID, why string) (*application.ConceptState, error)
	MarkFindingRewritten(ctx context.Context, projectID, findingID, unitKey string) (*application.ConceptState, error)
	Lock(ctx context.Context, projectID, note string) (*application.ConceptState, error)
	Version(ctx context.Context, projectID string, version int) (application.VersionRecord, error)
	LatestDocument(ctx context.Context, projectID, step string) (json.RawMessage, error)
}

// WithConcept adds the routes of step 8 to the router.
func (rt *Router) WithConcept(desk conceptDesk) *Router {
	rt.concept = desk
	return rt
}

func (rt *Router) mountConcept(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/concept", rt.handleLatestConcept)
	r.Route("/v1/projects/{project_id}/visual-concept", func(r chi.Router) {
		r.Get("/", rt.conceptState)
		r.Put("/refs", rt.conceptRefs)
		r.Put("/model", rt.conceptModel)
		r.Post("/generate", rt.conceptGenerate)
		r.With(externalAI).Post("/units/{key}/generate", rt.conceptGenerateUnit)
		r.Put("/units/{key}", rt.conceptEdit)
		r.Post("/units/{key}/approve", rt.conceptUnitAction(func(ctx context.Context, p, k string) (*application.ConceptState, error) {
			return rt.concept.Approve(ctx, p, k)
		}))
		r.Post("/units/{key}/unapprove", rt.conceptUnitAction(func(ctx context.Context, p, k string) (*application.ConceptState, error) {
			return rt.concept.Unapprove(ctx, p, k)
		}))
		r.Post("/approve-all", rt.conceptApproveAll)
		r.With(externalAI).Post("/review", rt.conceptReview)
		r.Post("/findings/{finding}/apply", rt.conceptApply)
		r.Post("/findings/{finding}/accept", rt.conceptAccept)
		r.Post("/lock", rt.conceptLock)
		r.Get("/versions/{version}", rt.conceptVersion)
	})
}

func pid(r *http.Request) string { return chi.URLParam(r, "project_id") }

// decodeBody reads an optional JSON body into v; an empty body leaves v as is.
func decodeBody(r *http.Request, v any) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

// writeConcept answers with the screen, or maps err to its status.
func writeConcept(w http.ResponseWriter, st any, err error) {
	if err != nil {
		writeConceptError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

type codedError struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

// unitRunningBody is the 409 answer when an AI command holds the part,
// naming the command so the Creator can stop it.
type unitRunningBody struct {
	Error   string                  `json:"error"`
	Code    string                  `json:"code"`
	Running application.RunningWork `json:"running"`
}

// errRunCancelled is the answer of a command the Creator stopped.
var errRunCancelled = errors.New("lượt AI đã bị dừng")

func writeConceptError(w http.ResponseWriter, err error) {
	var refused *application.RenderingError
	if errors.As(err, &refused) {
		writeRenderingError(w, err, refused)
		return
	}
	var busy *domain.UnitRunningError
	if errors.As(err, &busy) {
		writeJSON(w, http.StatusConflict, unitRunningBody{Error: busy.Error(), Code: "unit_running", Running: application.RunningWork{
			Scope: busy.Scope, Key: busy.Key, RunID: busy.RunID, StartedAt: busy.StartedAt}})
		return
	}
	status, code := http.StatusInternalServerError, ""
	switch {
	case errors.Is(err, context.Canceled):
		status, code = http.StatusConflict, "run_cancelled"
		err = errRunCancelled
	case errors.Is(err, application.ErrNotRunning):
		status, code = http.StatusNotFound, "not_running"
	case errors.Is(err, domain.ErrSequenceNotLocked):
		status, code = http.StatusConflict, "sequence_not_locked"
	case errors.Is(err, domain.ErrSequenceOutdated):
		status, code = http.StatusConflict, "sequence_outdated"
	case errors.Is(err, domain.ErrNoKit):
		status, code = http.StatusConflict, "no_kit"
	case errors.Is(err, domain.ErrAssetsMissing):
		status, code = http.StatusConflict, "assets_missing"
	case errors.Is(err, domain.ErrAssetNoDetail):
		status, code = http.StatusConflict, "asset_no_detail"
	case errors.Is(err, domain.ErrNothingToApprove):
		status, code = http.StatusConflict, "nothing_to_approve"
	case errors.Is(err, domain.ErrAssetListNotApproved):
		status, code = http.StatusConflict, "asset_list_not_approved"
	case errors.Is(err, domain.ErrAssetInUse):
		status, code = http.StatusConflict, "asset_in_use"
	case errors.Is(err, domain.ErrShotChangedSincePreview):
		status, code = http.StatusConflict, "shot_changed_since_preview"
	case errors.Is(err, domain.ErrLastShot):
		status, code = http.StatusConflict, "last_shot"
	case errors.Is(err, domain.ErrUnknownAsset), errors.Is(err, domain.ErrUnknownShot):
		status = http.StatusNotFound
	case errors.Is(err, application.ErrUnknownAIRun):
		status = http.StatusNotFound
	case errors.Is(err, application.ErrAIRunState):
		status, code = http.StatusConflict, "ai_run_state"
	case errors.Is(err, application.ErrBadAIRun):
		status = http.StatusBadRequest
	case errors.Is(err, application.ErrExternalAIPromptBuilt):
		// The external-AI middleware answers with the prompt.
		status = http.StatusOK
	case errors.Is(err, domain.ErrScriptNotLocked):
		status, code = http.StatusConflict, "script_not_locked"
	case errors.Is(err, domain.ErrConceptNotLocked):
		status, code = http.StatusConflict, "concept_not_locked"
	case errors.Is(err, domain.ErrBeatStale):
		status, code = http.StatusConflict, "beat_stale"
	case errors.Is(err, domain.ErrPlanNotLocked):
		status, code = http.StatusConflict, "plan_not_locked"
	case errors.Is(err, domain.ErrPlanOutdated):
		status, code = http.StatusConflict, "plan_outdated"
	case errors.Is(err, domain.ErrStoryboardNotLocked):
		status, code = http.StatusConflict, "storyboard_not_locked"
	case errors.Is(err, domain.ErrManifestNotBuilt):
		status, code = http.StatusConflict, "manifest_not_built"
	case errors.Is(err, domain.ErrFindingBlocking):
		status, code = http.StatusConflict, "finding_blocking"
	case errors.Is(err, domain.ErrAcceptReasonMissing):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrUnknownProposal):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrProposalNotPending):
		status, code = http.StatusConflict, "proposal_not_pending"
	case errors.Is(err, domain.ErrProposalOutdated):
		status, code = http.StatusConflict, "proposal_outdated"
	case errors.Is(err, domain.ErrManifestStale):
		status, code = http.StatusConflict, "manifest_stale"
	case errors.Is(err, domain.ErrMotifsNotApproved):
		status, code = http.StatusConflict, "motifs_not_approved"
	case errors.Is(err, domain.ErrUnknownUnit), errors.Is(err, domain.ErrUnknownFinding), errors.Is(err, domain.ErrNoVersion),
		errors.Is(err, domain.ErrUnknownPlanUnit), errors.Is(err, domain.ErrUnknownQuestion), errors.Is(err, domain.ErrUnknownPlanBeat), errors.Is(err, domain.ErrUnknownMotif),
		errors.Is(err, application.ErrProjectNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrInvalidEdit), errors.Is(err, domain.ErrFindingNotApplicable), errors.Is(err, domain.ErrUnknownReference), errors.Is(err, domain.ErrOneReferenceOnly),
		errors.Is(err, application.ErrUnknownModel), errors.Is(err, domain.ErrUnknownStep), errors.Is(err, application.ErrNoProjectID),
		errors.Is(err, application.ErrExternalAISingleTurn), errors.Is(err, domain.ErrNotSplittable), errors.Is(err, domain.ErrNotMergeable):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrUnitRunning), errors.Is(err, domain.ErrUnitInvalid), errors.Is(err, domain.ErrUnitNotWritten),
		errors.Is(err, domain.ErrLockNotReady), errors.Is(err, domain.ErrNothingToLock), errors.Is(err, domain.ErrVersionExists),
		errors.Is(err, domain.ErrNoNarrationPace), errors.Is(err, domain.ErrNoMotif):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrUnreadableReply), errors.Is(err, application.ErrLLMFailed), errors.Is(err, application.ErrPromptNotFound),
		errors.Is(err, application.ErrAuthoringFailed), errors.Is(err, application.ErrRenderingFailed), errors.Is(err, application.ErrLLMNotConfigured):
		status = http.StatusBadGateway
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		msg = "internal error: " + msg
	}
	writeJSON(w, status, codedError{Error: msg, Code: code})
}

func (rt *Router) conceptState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.concept.State(r.Context(), pid(r))
	writeConcept(w, st, err)
}

func (rt *Router) conceptRefs(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefIDs []string `json:"ref_ids"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.concept.SetRefs(r.Context(), pid(r), in.RefIDs)
	writeConcept(w, st, err)
}

func (rt *Router) conceptModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model string `json:"model"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.concept.SetModel(r.Context(), pid(r), in.Model)
	writeConcept(w, st, err)
}

type noteBody struct {
	Note       string `json:"note"`
	RewriteAll bool   `json:"rewrite_all"`
	// FindingID is the review finding this rewrite of one part answers.
	FindingID string `json:"finding_id"`
}

func (rt *Router) conceptGenerate(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.concept.Generate(r.Context(), pid(r), in.Note, in.RewriteAll)
	writeConcept(w, st, err)
}

func (rt *Router) conceptGenerateUnit(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	key := chi.URLParam(r, "key")
	st, err := rt.concept.GenerateUnit(r.Context(), pid(r), key, in.Note)
	if err == nil && in.FindingID != "" {
		st, err = rt.concept.MarkFindingRewritten(r.Context(), pid(r), in.FindingID, key)
	}
	writeConcept(w, st, err)
}

func (rt *Router) conceptEdit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fields map[string]json.RawMessage `json:"fields"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.concept.Edit(r.Context(), pid(r), chi.URLParam(r, "key"), in.Fields)
	writeConcept(w, st, err)
}

func (rt *Router) conceptUnitAction(fn func(ctx context.Context, projectID, key string) (*application.ConceptState, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st, err := fn(r.Context(), pid(r), chi.URLParam(r, "key"))
		writeConcept(w, st, err)
	}
}

func (rt *Router) conceptApproveAll(w http.ResponseWriter, r *http.Request) {
	st, err := rt.concept.ApproveAll(r.Context(), pid(r))
	writeConcept(w, st, err)
}

func (rt *Router) conceptReview(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.concept.Review(r.Context(), pid(r), in.Note)
	writeConcept(w, st, err)
}

func (rt *Router) conceptApply(w http.ResponseWriter, r *http.Request) {
	st, err := rt.concept.ApplyFinding(r.Context(), pid(r), chi.URLParam(r, "finding"))
	writeConcept(w, st, err)
}

func (rt *Router) conceptAccept(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Why string `json:"why"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.concept.AcceptFinding(r.Context(), pid(r), chi.URLParam(r, "finding"), in.Why)
	writeConcept(w, st, err)
}

func (rt *Router) conceptLock(w http.ResponseWriter, r *http.Request) {
	var in noteBody
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.concept.Lock(r.Context(), pid(r), in.Note)
	writeConcept(w, st, err)
}

func (rt *Router) conceptVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.concept.Version(r.Context(), pid(r), n)
	writeConcept(w, v, err)
}

// handleLatestConcept serves the latest locked visual concept to a later step.
func (rt *Router) handleLatestConcept(w http.ResponseWriter, r *http.Request) {
	doc, err := rt.concept.LatestDocument(r.Context(), pid(r), r.URL.Query().Get("step"))
	if err != nil {
		writeConceptError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc)
}
