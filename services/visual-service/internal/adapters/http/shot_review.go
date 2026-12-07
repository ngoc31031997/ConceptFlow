package http

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
	"visual/internal/domain"
)

// shotReviewDesk backs the routes of step 17 "Review shot & sửa".
type shotReviewDesk interface {
	State(ctx context.Context, projectID string) (*application.ShotReviewState, error)
	Refresh(ctx context.Context, projectID string) (*application.ShotReviewState, error)
	SetDecision(ctx context.Context, projectID, shotID, decision, note string, revision int) (*application.ShotReviewState, error)
	Measure(ctx context.Context, projectID, shotID string, revision int) (*application.ShotReviewState, error)
	AddIssue(ctx context.Context, projectID string, in domain.ShotIssueInput, revision int) (*application.ShotReviewState, error)
	EditIssue(ctx context.Context, projectID, issueID string, e domain.ShotIssueEdit, revision int) (*application.ShotReviewState, error)
	CloseIssue(ctx context.Context, projectID, issueID, note string, revision int) (*application.ShotReviewState, error)
	ReopenIssue(ctx context.Context, projectID, issueID, note string, revision int) (*application.ShotReviewState, error)
	DeleteIssue(ctx context.Context, projectID, issueID string, revision *int) (*application.ShotReviewState, error)
	RequestFix(ctx context.Context, projectID, shotID string, issueIDs []string, note string, revision int) (*application.ShotFixResult, error)
	Lock(ctx context.Context, projectID, note string) (*application.ShotReviewState, error)
	Unlock(ctx context.Context, projectID string) (*application.ShotReviewState, error)
	Version(ctx context.Context, projectID string, version int) (application.ShotReviewVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.ShotReview, error)
	Review(ctx context.Context, projectID, shotID, note string) (*application.ShotReviewState, error)
	SetModel(ctx context.Context, projectID, model string) (*application.ShotReviewState, error)
}

// WithShotReview adds the routes of step 17 to the router.
func (rt *Router) WithShotReview(desk shotReviewDesk) *Router {
	rt.shotReview = desk
	return rt
}

func (rt *Router) mountShotReview(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/shot-review", rt.shotReviewInternal)
	r.Get("/v1/projects/{project_id}/documents/shot-review.json", rt.shotReviewExport)
	r.Get("/v1/projects/{project_id}/documents/shot-review-log.csv", rt.shotReviewCSV)
	r.Route("/v1/projects/{project_id}/shot-review", func(r chi.Router) {
		r.Get("/", rt.shotReviewState)
		r.Post("/inputs/refresh", rt.shotReviewRefresh)
		r.Put("/model", rt.shotReviewModel)
		r.With(externalAI).Post("/shots/{shot_id}/review", rt.shotReviewAI)
		r.Put("/shots/{shot_id}/decision", rt.shotReviewDecision)
		r.Post("/shots/{shot_id}/measure", rt.shotReviewMeasure)
		r.Post("/shots/{shot_id}/fix", rt.shotReviewFix)
		r.Post("/issues", rt.shotReviewAddIssue)
		r.Put("/issues/{issue_id}", rt.shotReviewEditIssue)
		r.Post("/issues/{issue_id}/close", rt.shotReviewCloseIssue)
		r.Post("/issues/{issue_id}/reopen", rt.shotReviewReopenIssue)
		r.Delete("/issues/{issue_id}", rt.shotReviewDeleteIssue)
		r.Post("/lock", rt.shotReviewLock)
		r.Post("/unlock", rt.shotReviewUnlock)
		r.Get("/versions/{version}", rt.shotReviewVersion)
	})
}

// writeShotReview answers a step 17 call; errors of other kinds go through writeConceptError.
func writeShotReview(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var blocked *domain.ShotReviewLockError
	if errors.As(err, &blocked) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: blocked.Blockers})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrShotReviewInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrShotReviewLocked, http.StatusConflict, "review_locked"},
		{domain.ErrShotReviewNoDraft, http.StatusConflict, "review_no_draft"},
		{domain.ErrShotReviewDraftExists, http.StatusConflict, "review_draft_exists"},
		{domain.ErrShotReviewNotLocked, http.StatusConflict, "review_not_locked"},
		{domain.ErrShotReviewDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrShotHasBlockingIssue, http.StatusConflict, "shot_has_blocking_issue"},
		{domain.ErrShotIssueClosed, http.StatusConflict, "issue_closed"},
		{domain.ErrShotIssueOpen, http.StatusConflict, "issue_open"},
		{domain.ErrShotIssueHasHistory, http.StatusConflict, "issue_has_history"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrShotReviewInputsOutdated, http.StatusConflict, "inputs_outdated"},
		{domain.ErrShotReviewChangedSincePreview, http.StatusConflict, "draft_changed_since_preview"},
		{domain.ErrUnknownReviewShot, http.StatusNotFound, ""},
		{domain.ErrUnknownShotIssue, http.StatusNotFound, ""},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeJSON(w, c.status, codedError{Error: err.Error(), Code: c.code})
			return
		}
	}
	writeConceptError(w, err)
}

// decodeStrict reads a JSON body into v, refusing unknown keys and trailing data.
func decodeStrict(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("dữ liệu thừa sau thân JSON")
	}
	return nil
}

// revisionBody is the revision of the draft a write was made on.
type revisionBody struct {
	Revision *int `json:"revision"`
}

// readShotReviewBody decodes a write's body strictly and checks it carries
// the draft's revision; it answers 400 itself and returns false otherwise.
func readShotReviewBody(w http.ResponseWriter, r *http.Request, v any, revision func() *int, shape string) bool {
	if err := decodeStrict(w, r, v); err != nil || revision() == nil {
		writeError(w, http.StatusBadRequest, "thân phải là "+shape+" không có khoá lạ")
		return false
	}
	return true
}

func issueParam(r *http.Request) string { return chi.URLParam(r, "issue_id") }

func (rt *Router) shotReviewState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.shotReview.State(r.Context(), pid(r))
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewRefresh(w http.ResponseWriter, r *http.Request) {
	st, err := rt.shotReview.Refresh(r.Context(), pid(r))
	writeShotReview(w, st, err)
}

// shotReviewModel saves the model the video's step 17 runs on; "" is the step default.
func (rt *Router) shotReviewModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model *string `json:"model"`
	}
	if err := decodeStrict(w, r, &in); err != nil || in.Model == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {model} không có khoá lạ")
		return
	}
	st, err := rt.shotReview.SetModel(r.Context(), pid(r), *in.Model)
	writeShotReview(w, st, err)
}

// shotReviewAI runs the AI review of one shot with the Creator's note.
func (rt *Router) shotReviewAI(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {note} không có khoá lạ")
		return
	}
	st, err := rt.shotReview.Review(r.Context(), pid(r), shotParam(r), in.Note)
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewDecision(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
		revisionBody
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{decision, note, revision}") {
		return
	}
	st, err := rt.shotReview.SetDecision(r.Context(), pid(r), shotParam(r), in.Decision, in.Note, *in.Revision)
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewMeasure(w http.ResponseWriter, r *http.Request) {
	var in revisionBody
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{revision}") {
		return
	}
	st, err := rt.shotReview.Measure(r.Context(), pid(r), shotParam(r), *in.Revision)
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewFix(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IssueIDs []string `json:"issue_ids"`
		Note     string   `json:"note"`
		revisionBody
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{issue_ids, note, revision}") {
		return
	}
	res, err := rt.shotReview.RequestFix(r.Context(), pid(r), shotParam(r), in.IssueIDs, in.Note, *in.Revision)
	writeShotReview(w, res, err)
}

func (rt *Router) shotReviewAddIssue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		domain.ShotIssueInput
		revisionBody
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{shot_id, severity, issue, action, revision}") {
		return
	}
	st, err := rt.shotReview.AddIssue(r.Context(), pid(r), in.ShotIssueInput, *in.Revision)
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewEditIssue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		domain.ShotIssueEdit
		revisionBody
	}
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{shot_id?, severity?, issue?, action?, revision}") {
		return
	}
	st, err := rt.shotReview.EditIssue(r.Context(), pid(r), issueParam(r), in.ShotIssueEdit, *in.Revision)
	writeShotReview(w, st, err)
}

// issueNoteBody is the body of closing or reopening an issue.
type issueNoteBody struct {
	Note string `json:"note"`
	revisionBody
}

func (rt *Router) shotReviewCloseIssue(w http.ResponseWriter, r *http.Request) {
	var in issueNoteBody
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{note, revision}") {
		return
	}
	st, err := rt.shotReview.CloseIssue(r.Context(), pid(r), issueParam(r), in.Note, *in.Revision)
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewReopenIssue(w http.ResponseWriter, r *http.Request) {
	var in issueNoteBody
	if !readShotReviewBody(w, r, &in, func() *int { return in.Revision }, "{note, revision}") {
		return
	}
	st, err := rt.shotReview.ReopenIssue(r.Context(), pid(r), issueParam(r), in.Note, *in.Revision)
	writeShotReview(w, st, err)
}

// shotReviewDeleteIssue takes no body or {revision}; with a revision, a draft
// written since is refused.
func (rt *Router) shotReviewDeleteIssue(w http.ResponseWriter, r *http.Request) {
	var in revisionBody
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "không đọc được thân")
		return
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "thân phải trống hoặc là {revision} không có khoá lạ")
			return
		}
	}
	st, err := rt.shotReview.DeleteIssue(r.Context(), pid(r), issueParam(r), in.Revision)
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewLock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := rt.shotReview.Lock(r.Context(), pid(r), in.Note)
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.shotReview.Unlock(r.Context(), pid(r))
	writeShotReview(w, st, err)
}

func (rt *Router) shotReviewVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.shotReview.Version(r.Context(), pid(r), n)
	writeShotReview(w, v, err)
}

// shotReviewDocument reads ?version=n and ?draft=true and returns the document.
func (rt *Router) shotReviewDocument(w http.ResponseWriter, r *http.Request) (domain.ShotReview, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return domain.ShotReview{}, false
		}
		n = v
	}
	doc, err := rt.shotReview.Document(r.Context(), pid(r), n, r.URL.Query().Get("draft") == "true")
	if err != nil {
		writeShotReview(w, nil, err)
		return domain.ShotReview{}, false
	}
	return doc, true
}

// shotReviewExport serves shot-review.json as a download.
func (rt *Router) shotReviewExport(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.shotReviewDocument(w, r)
	if !ok {
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeShotReview(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="shot-review.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// shotReviewCSV serves shot-review-log.csv: the Creator's six columns.
func (rt *Router) shotReviewCSV(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.shotReviewDocument(w, r)
	if !ok {
		return
	}
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	if err := cw.Write(domain.ShotReviewCSVHeader); err != nil {
		writeShotReview(w, nil, err)
		return
	}
	if err := cw.WriteAll(domain.ShotReviewCSVRows(doc)); err != nil {
		writeShotReview(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="shot-review-log.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// shotReviewInternal serves a locked shot-review to a later step.
func (rt *Router) shotReviewInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	doc, ok := rt.shotReviewDocument(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
