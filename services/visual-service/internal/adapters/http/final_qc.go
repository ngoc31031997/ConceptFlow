package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
	"visual/internal/domain"
)

// finalQCDesk backs the routes of step 20 "QC cuối".
type finalQCDesk interface {
	State(ctx context.Context, projectID string) (*application.FinalQCState, error)
	Refresh(ctx context.Context, projectID string) (*application.FinalQCState, error)
	Measure(ctx context.Context, projectID string) (*application.FinalQCState, error)
	CancelMeasure(ctx context.Context, projectID string, measureNo int) (*application.FinalQCState, error)
	MeasureResult(ctx context.Context, projectID string, measureNo int, result domain.FinalQCMeasureResult) error
	SetItem(ctx context.Context, projectID, itemID, result, note string, issue *domain.FinalQCIssueInput, revision int) (*application.FinalQCState, error)
	AddIssue(ctx context.Context, projectID string, in domain.FinalQCIssueInput, revision int) (*application.FinalQCState, error)
	UpdateIssue(ctx context.Context, projectID, issueID string, p domain.FinalQCIssuePatch, revision int) (*application.FinalQCState, error)
	AcceptIssue(ctx context.Context, projectID, issueID, note string, revision int) (*application.FinalQCState, error)
	AcceptItem(ctx context.Context, projectID, itemID, note string, revision int) (*application.FinalQCState, error)
	UnacceptItem(ctx context.Context, projectID, itemID string, revision int) (*application.FinalQCState, error)
	DeleteIssue(ctx context.Context, projectID, issueID string, revision int) (*application.FinalQCState, error)
	Lock(ctx context.Context, projectID, gate, note string) (*application.FinalQCState, error)
	Unlock(ctx context.Context, projectID string) (*application.FinalQCState, error)
	Version(ctx context.Context, projectID string, version int) (application.FinalQCVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.FinalQC, error)
	Report(ctx context.Context, projectID string, version int, draft bool) (string, error)
	ReviewContent(ctx context.Context, projectID, note string) (*application.FinalQCState, error)
	SetModel(ctx context.Context, projectID, model string) (*application.FinalQCState, error)
}

// WithFinalQC adds the routes of step 20 to the router.
func (rt *Router) WithFinalQC(desk finalQCDesk) *Router {
	rt.finalQC = desk
	return rt
}

func (rt *Router) mountFinalQC(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/final-qc", rt.finalQCInternal)
	r.Post("/internal/v1/visual/{project_id}/final-qc/measures/{measure}/result", rt.finalQCMeasureResult)
	r.Get("/v1/projects/{project_id}/documents/final-qc.json", rt.finalQCExport)
	r.Get("/v1/projects/{project_id}/documents/final-qc-report.md", rt.finalQCReport)
	r.Route("/v1/projects/{project_id}/final-qc", func(r chi.Router) {
		r.Get("/", rt.finalQCState)
		r.Post("/inputs/refresh", rt.finalQCRefresh)
		r.Post("/measure", rt.finalQCMeasure)
		r.Post("/measures/{measure}/cancel", rt.finalQCCancel)
		r.Put("/items/{item_id}", rt.finalQCItem)
		r.Post("/items/{item_id}/accept", rt.finalQCAcceptItem)
		r.Post("/items/{item_id}/unaccept", rt.finalQCUnacceptItem)
		r.Post("/issues", rt.finalQCAddIssue)
		r.Put("/issues/{issue_id}", rt.finalQCUpdateIssue)
		r.Post("/issues/{issue_id}/accept", rt.finalQCAcceptIssue)
		r.Delete("/issues/{issue_id}", rt.finalQCDeleteIssue)
		r.Post("/lock", rt.finalQCLock)
		r.Post("/unlock", rt.finalQCUnlock)
		r.Get("/versions/{version}", rt.finalQCVersion)
		r.Put("/model", rt.finalQCModel)
		r.With(externalAI).Post("/content/review", rt.finalQCContentReview)
	})
}

// writeFinalQC answers a step 20 call; errors of other kinds go through writeConceptError.
func writeFinalQC(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var refusedLock *domain.FinalQCLockError
	if errors.As(err, &refusedLock) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: refusedLock.Blockers})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrFinalQCInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrFinalQCInputsOutdated, http.StatusConflict, "inputs_outdated"},
		{domain.ErrFinalQCLocked, http.StatusConflict, "final_qc_locked"},
		{domain.ErrFinalQCNoDraft, http.StatusConflict, "final_qc_no_draft"},
		{domain.ErrFinalQCDraftExists, http.StatusConflict, "final_qc_draft_exists"},
		{domain.ErrFinalQCNotLocked, http.StatusConflict, "final_qc_not_locked"},
		{domain.ErrFinalQCDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrFinalQCChangedSincePreview, http.StatusConflict, "draft_changed_since_preview"},
		{domain.ErrFinalQCMeasureRunning, http.StatusConflict, "measure_running"},
		{domain.ErrFinalQCMeasureFinished, http.StatusConflict, "measure_finished"},
		{domain.ErrFinalQCItemNotFailed, http.StatusConflict, "item_not_failed"},
		{domain.ErrFinalQCItemNotAccepted, http.StatusConflict, "item_not_accepted"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrUnknownFinalQCMeasure, http.StatusNotFound, ""},
		{domain.ErrUnknownFinalQCItem, http.StatusNotFound, ""},
		{domain.ErrUnknownFinalQCIssue, http.StatusNotFound, ""},
		{domain.ErrFinalQCMeasureRequestFailed, http.StatusBadGateway, ""},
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

// measureParam reads a measurement number of the path; it answers 400 itself
// and returns false when it is not a positive number.
func measureParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, "measure"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số lượt đo không hợp lệ")
		return 0, false
	}
	return n, true
}

func (rt *Router) finalQCState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.finalQC.State(r.Context(), pid(r))
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCRefresh(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !readOptionalStrict(w, r, &in, "{}") {
		return
	}
	st, err := rt.finalQC.Refresh(r.Context(), pid(r))
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCMeasure(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !readOptionalStrict(w, r, &in, "{}") {
		return
	}
	st, err := rt.finalQC.Measure(r.Context(), pid(r))
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCCancel(w http.ResponseWriter, r *http.Request) {
	n, ok := measureParam(w, r)
	if !ok {
		return
	}
	st, err := rt.finalQC.CancelMeasure(r.Context(), pid(r), n)
	writeFinalQC(w, st, err)
}

// finalQCMeasureResult records the outcome of a measurement the orchestrator
// relays. The body's keys are strict; the measurements take only the fields
// the checks read, so a field video-assembly adds later is not a refusal.
func (rt *Router) finalQCMeasureResult(w http.ResponseWriter, r *http.Request) {
	n, ok := measureParam(w, r)
	if !ok {
		return
	}
	var in struct {
		Status       string          `json:"status"`
		Measurements json.RawMessage `json:"measurements"`
		Error        string          `json:"error"`
	}
	const shape = "thân phải là {status, measurements, error} không có khoá lạ; measurements theo khuôn của final-qc-v1"
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	result := domain.FinalQCMeasureResult{Status: in.Status, Error: in.Error}
	if raw := bytes.TrimSpace(in.Measurements); len(raw) > 0 && string(raw) != "null" {
		result.Measurements = &domain.FinalQCMeasurements{}
		if err := json.Unmarshal(raw, result.Measurements); err != nil {
			writeError(w, http.StatusBadRequest, shape)
			return
		}
	}
	if err := rt.finalQC.MeasureResult(r.Context(), pid(r), n, result); err != nil {
		writeFinalQC(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// finalQCIssueBody is a Creator's issue. fix_step and at_seconds are raw so
// an explicit null (clear) is told apart from an absent key.
type finalQCIssueBody struct {
	Group     *string         `json:"group"`
	ItemID    *string         `json:"item_id"`
	Severity  *string         `json:"severity"`
	Issue     *string         `json:"issue"`
	Action    *string         `json:"action"`
	FixStep   json.RawMessage `json:"fix_step"`
	AtSeconds json.RawMessage `json:"at_seconds"`
	Status    *string         `json:"status"`
	Revision  *int            `json:"revision"`
}

// optionalNumber reads a raw value that may be absent, null or a number;
// set reports whether the key was there, ok whether it was readable.
func optionalNumber[T int | float64](raw json.RawMessage) (v *T, set, ok bool) {
	if len(raw) == 0 {
		return nil, false, true
	}
	if string(bytes.TrimSpace(raw)) == "null" {
		return nil, true, true
	}
	var n T
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, true, false
	}
	return &n, true, true
}

func strOr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// input turns the body into a new issue; a bad number is false.
func (b finalQCIssueBody) input() (domain.FinalQCIssueInput, bool) {
	step, _, okStep := optionalNumber[int](b.FixStep)
	at, _, okAt := optionalNumber[float64](b.AtSeconds)
	in := domain.FinalQCIssueInput{Group: strOr(b.Group), ItemID: b.ItemID, Severity: strOr(b.Severity), Issue: strOr(b.Issue),
		Action: strOr(b.Action), FixStep: step, AtSeconds: at}
	return in, okStep && okAt
}

func (rt *Router) finalQCItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Result   string            `json:"result"`
		Note     string            `json:"note"`
		Issue    *finalQCIssueBody `json:"issue"`
		Revision *int              `json:"revision"`
	}
	const shape = "thân phải là {result, note, issue?: {severity, issue, action, fix_step, at_seconds}, revision} không có khoá lạ"
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil || in.Result == "" {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	var issue *domain.FinalQCIssueInput
	if in.Issue != nil {
		if in.Issue.Group != nil || in.Issue.ItemID != nil || in.Issue.Status != nil || in.Issue.Revision != nil {
			writeError(w, http.StatusBadRequest, shape)
			return
		}
		is, ok := in.Issue.input()
		if !ok {
			writeError(w, http.StatusBadRequest, shape)
			return
		}
		issue = &is
	}
	st, err := rt.finalQC.SetItem(r.Context(), pid(r), chi.URLParam(r, "item_id"), in.Result, in.Note, issue, *in.Revision)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCAddIssue(w http.ResponseWriter, r *http.Request) {
	var in finalQCIssueBody
	const shape = "thân phải là {group, item_id?, severity, issue, action, fix_step?, at_seconds?, revision} không có khoá lạ"
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil || in.Status != nil {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	is, ok := in.input()
	if !ok {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	st, err := rt.finalQC.AddIssue(r.Context(), pid(r), is, *in.Revision)
	if err == nil {
		writeJSON(w, http.StatusCreated, st)
		return
	}
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCUpdateIssue(w http.ResponseWriter, r *http.Request) {
	var in finalQCIssueBody
	const shape = "thân phải là {severity?, issue?, action?, fix_step?, at_seconds?, status?, revision} không có khoá lạ"
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil || in.Group != nil || in.ItemID != nil {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	step, stepSet, okStep := optionalNumber[int](in.FixStep)
	at, atSet, okAt := optionalNumber[float64](in.AtSeconds)
	if !okStep || !okAt {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	p := domain.FinalQCIssuePatch{Severity: in.Severity, Issue: in.Issue, Action: in.Action, FixStepSet: stepSet, FixStep: step,
		AtSecondsSet: atSet, AtSeconds: at, Status: in.Status}
	st, err := rt.finalQC.UpdateIssue(r.Context(), pid(r), chi.URLParam(r, "issue_id"), p, *in.Revision)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCAcceptIssue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note     string `json:"note"`
		Revision *int   `json:"revision"`
	}
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {note, revision} không có khoá lạ")
		return
	}
	st, err := rt.finalQC.AcceptIssue(r.Context(), pid(r), chi.URLParam(r, "issue_id"), in.Note, *in.Revision)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCAcceptItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note     string `json:"note"`
		Revision *int   `json:"revision"`
	}
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {note, revision} không có khoá lạ")
		return
	}
	st, err := rt.finalQC.AcceptItem(r.Context(), pid(r), chi.URLParam(r, "item_id"), in.Note, *in.Revision)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCUnacceptItem(w http.ResponseWriter, r *http.Request) {
	var in revisionBody
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {revision} không có khoá lạ")
		return
	}
	st, err := rt.finalQC.UnacceptItem(r.Context(), pid(r), chi.URLParam(r, "item_id"), *in.Revision)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCDeleteIssue(w http.ResponseWriter, r *http.Request) {
	var in revisionBody
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {revision} không có khoá lạ")
		return
	}
	st, err := rt.finalQC.DeleteIssue(r.Context(), pid(r), chi.URLParam(r, "issue_id"), *in.Revision)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCLock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Gate string `json:"gate"`
		Note string `json:"note"`
	}
	if err := decodeStrict(w, r, &in); err != nil || in.Gate == "" {
		writeError(w, http.StatusBadRequest, "thân phải là {gate, note} không có khoá lạ")
		return
	}
	st, err := rt.finalQC.Lock(r.Context(), pid(r), in.Gate, in.Note)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.finalQC.Unlock(r.Context(), pid(r))
	writeFinalQC(w, st, err)
}

// finalQCModel saves the model the video's step 20 runs on; "" is the step default.
func (rt *Router) finalQCModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model *string `json:"model"`
	}
	if err := decodeStrict(w, r, &in); err != nil || in.Model == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {model} không có khoá lạ")
		return
	}
	st, err := rt.finalQC.SetModel(r.Context(), pid(r), *in.Model)
	writeFinalQC(w, st, err)
}

// finalQCContentReview runs the AI content review of the video with the Creator's note.
func (rt *Router) finalQCContentReview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {note} không có khoá lạ")
		return
	}
	st, err := rt.finalQC.ReviewContent(r.Context(), pid(r), in.Note)
	writeFinalQC(w, st, err)
}

func (rt *Router) finalQCVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.finalQC.Version(r.Context(), pid(r), n)
	writeFinalQC(w, v, err)
}

// finalQCQuery reads ?version=n and ?draft=true; it answers 400 itself.
func finalQCQuery(w http.ResponseWriter, r *http.Request) (int, bool, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return 0, false, false
		}
		n = v
	}
	return n, r.URL.Query().Get("draft") == "true", true
}

// finalQCExport serves final-qc.json as a download.
func (rt *Router) finalQCExport(w http.ResponseWriter, r *http.Request) {
	n, draft, ok := finalQCQuery(w, r)
	if !ok {
		return
	}
	doc, err := rt.finalQC.Document(r.Context(), pid(r), n, draft)
	if err != nil {
		writeFinalQC(w, nil, err)
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeFinalQC(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="final-qc.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// finalQCReport serves final-qc-report.md, the Creator's template, as a download.
func (rt *Router) finalQCReport(w http.ResponseWriter, r *http.Request) {
	n, draft, ok := finalQCQuery(w, r)
	if !ok {
		return
	}
	report, err := rt.finalQC.Report(r.Context(), pid(r), n, draft)
	if err != nil {
		writeFinalQC(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="final-qc-report.md"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(report))
}

// finalQCInternal serves a locked final-qc to step 21.
func (rt *Router) finalQCInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	n, _, ok := finalQCQuery(w, r)
	if !ok {
		return
	}
	doc, err := rt.finalQC.Document(r.Context(), pid(r), n, false)
	if err != nil {
		writeFinalQC(w, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
