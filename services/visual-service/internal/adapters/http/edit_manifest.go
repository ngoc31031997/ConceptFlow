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

// editManifestDesk backs the routes of step 18 "Dựng & compositing".
type editManifestDesk interface {
	State(ctx context.Context, projectID string) (*application.EditManifestState, error)
	Refresh(ctx context.Context, projectID string, keepTransitions bool) (*application.EditManifestState, error)
	SetTransition(ctx context.Context, projectID, shotID, kind string, seconds float64, revision int) (*application.EditManifestState, error)
	ResetTransition(ctx context.Context, projectID, shotID string, revision int) (*application.EditManifestState, error)
	Narration(ctx context.Context, projectID string, force bool) (*application.EditManifestState, error)
	Build(ctx context.Context, projectID, note string) (*application.EditManifestState, error)
	CancelBuild(ctx context.Context, projectID string, buildNo int) (*application.EditManifestState, error)
	BuildResult(ctx context.Context, projectID string, buildNo int, result domain.EditBuildResult) error
	SetApproval(ctx context.Context, projectID string, buildNo *int, note string) (*application.EditManifestState, error)
	Lock(ctx context.Context, projectID, note string) (*application.EditManifestState, error)
	Unlock(ctx context.Context, projectID string) (*application.EditManifestState, error)
	Version(ctx context.Context, projectID string, version int) (application.EditVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.EditManifest, error)
}

// WithEditManifest adds the routes of step 18 to the router.
func (rt *Router) WithEditManifest(desk editManifestDesk) *Router {
	rt.edit = desk
	return rt
}

func (rt *Router) mountEditManifest(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/edit-manifest", rt.editInternal)
	r.Post("/internal/v1/visual/{project_id}/edit/builds/{build}/result", rt.editBuildResult)
	r.Get("/v1/projects/{project_id}/documents/edit-manifest.json", rt.editExport)
	r.Route("/v1/projects/{project_id}/edit-manifest", func(r chi.Router) {
		r.Get("/", rt.editState)
		r.Post("/inputs/refresh", rt.editRefresh)
		r.Put("/clips/{shot_id}/transition", rt.editTransition)
		r.Post("/clips/{shot_id}/transition/reset", rt.editTransitionReset)
		r.Post("/narration", rt.editNarration)
		r.Post("/build", rt.editBuild)
		r.Post("/builds/{build}/cancel", rt.editCancel)
		r.Put("/approval", rt.editApproval)
		r.Post("/lock", rt.editLock)
		r.Post("/unlock", rt.editUnlock)
		r.Get("/versions/{version}", rt.editVersion)
	})
}

// buildChecksBody is the 409 answer of a build refused by the checks, with
// the findings that block it.
type buildChecksBody struct {
	Error  string             `json:"error"`
	Code   string             `json:"code"`
	Checks []domain.EditCheck `json:"checks"`
}

// writeEdit answers a step 18 call; errors of other kinds go through writeConceptError.
func writeEdit(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var refusedBuild *domain.EditBuildChecksError
	if errors.As(err, &refusedBuild) {
		writeJSON(w, http.StatusConflict, buildChecksBody{Error: err.Error(), Code: "checks_failed", Checks: refusedBuild.Checks})
		return
	}
	var refusedLock *domain.EditLockError
	if errors.As(err, &refusedLock) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: refusedLock.Blockers})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrEditInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrEditLocked, http.StatusConflict, "edit_locked"},
		{domain.ErrEditNoDraft, http.StatusConflict, "edit_no_draft"},
		{domain.ErrEditDraftExists, http.StatusConflict, "edit_draft_exists"},
		{domain.ErrEditNotLocked, http.StatusConflict, "edit_not_locked"},
		{domain.ErrEditBuildRunning, http.StatusConflict, "build_running"},
		{domain.ErrEditBuildFinished, http.StatusConflict, "build_finished"},
		{domain.ErrEditBuildNotCurrent, http.StatusConflict, "build_not_current"},
		{domain.ErrEditDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrUnknownEditClip, http.StatusNotFound, ""},
		{domain.ErrUnknownEditBuild, http.StatusNotFound, ""},
		{domain.ErrVoiceNotConfigured, http.StatusServiceUnavailable, ""},
		{domain.ErrVoiceFailed, http.StatusBadGateway, ""},
		{domain.ErrEditBuildRequestFailed, http.StatusBadGateway, ""},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeJSON(w, c.status, codedError{Error: err.Error(), Code: c.code})
			return
		}
	}
	writeConceptError(w, err)
}

// buildParam reads a build number of the path; it answers 400 itself and
// returns false when it is not a positive number.
func buildParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, "build"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số bản dựng không hợp lệ")
		return 0, false
	}
	return n, true
}

// readOptionalStrict decodes an optional JSON body strictly; an empty body
// leaves v as it is. It answers 400 itself and returns false on a bad body.
func readOptionalStrict(w http.ResponseWriter, r *http.Request, v any, shape string) bool {
	raw, err := readBody(w, r)
	if err == nil && len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(v); err == nil && dec.More() {
			err = errors.New("dữ liệu thừa sau thân JSON")
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "thân phải trống hoặc là "+shape+" không có khoá lạ")
		return false
	}
	return true
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	var buf bytes.Buffer
	_, err := buf.ReadFrom(http.MaxBytesReader(w, r.Body, 1<<20))
	return buf.Bytes(), err
}

func (rt *Router) editState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.edit.State(r.Context(), pid(r))
	writeEdit(w, st, err)
}

func (rt *Router) editRefresh(w http.ResponseWriter, r *http.Request) {
	in := struct {
		KeepTransitions *bool `json:"keep_transitions"`
	}{}
	if !readOptionalStrict(w, r, &in, "{keep_transitions}") {
		return
	}
	keep := in.KeepTransitions == nil || *in.KeepTransitions
	st, err := rt.edit.Refresh(r.Context(), pid(r), keep)
	writeEdit(w, st, err)
}

func (rt *Router) editTransition(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Type            string   `json:"type"`
		DurationSeconds *float64 `json:"duration_seconds"`
		revisionBody
	}
	if err := decodeStrict(w, r, &in); err != nil || in.DurationSeconds == nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {type, duration_seconds, revision} không có khoá lạ")
		return
	}
	st, err := rt.edit.SetTransition(r.Context(), pid(r), shotParam(r), in.Type, *in.DurationSeconds, *in.Revision)
	writeEdit(w, st, err)
}

func (rt *Router) editTransitionReset(w http.ResponseWriter, r *http.Request) {
	var in revisionBody
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {revision} không có khoá lạ")
		return
	}
	st, err := rt.edit.ResetTransition(r.Context(), pid(r), shotParam(r), *in.Revision)
	writeEdit(w, st, err)
}

func (rt *Router) editNarration(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Force bool `json:"force"`
	}
	if !readOptionalStrict(w, r, &in, "{force}") {
		return
	}
	st, err := rt.edit.Narration(r.Context(), pid(r), in.Force)
	writeEdit(w, st, err)
}

func (rt *Router) editBuild(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if !readOptionalStrict(w, r, &in, "{note}") {
		return
	}
	st, err := rt.edit.Build(r.Context(), pid(r), in.Note)
	writeEdit(w, st, err)
}

func (rt *Router) editCancel(w http.ResponseWriter, r *http.Request) {
	n, ok := buildParam(w, r)
	if !ok {
		return
	}
	st, err := rt.edit.CancelBuild(r.Context(), pid(r), n)
	writeEdit(w, st, err)
}

// editBuildResult records the outcome of a build the orchestrator relays.
func (rt *Router) editBuildResult(w http.ResponseWriter, r *http.Request) {
	n, ok := buildParam(w, r)
	if !ok {
		return
	}
	var in domain.EditBuildResult
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {status, video_path, voice_path, project_path, duration_seconds, error} không có khoá lạ")
		return
	}
	if err := rt.edit.BuildResult(r.Context(), pid(r), n, in); err != nil {
		writeEdit(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// editApproval takes {build_no, note} to approve a build or {build_no: null}
// to withdraw the approval; build_no must be present.
func (rt *Router) editApproval(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BuildNo json.RawMessage `json:"build_no"`
		Note    string          `json:"note"`
	}
	const shape = "thân phải là {build_no, note} hoặc {build_no: null} không có khoá lạ"
	if err := decodeStrict(w, r, &in); err != nil || len(in.BuildNo) == 0 {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	var buildNo *int
	if string(bytes.TrimSpace(in.BuildNo)) != "null" {
		var n int
		if err := json.Unmarshal(in.BuildNo, &n); err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, shape)
			return
		}
		buildNo = &n
	}
	st, err := rt.edit.SetApproval(r.Context(), pid(r), buildNo, in.Note)
	writeEdit(w, st, err)
}

func (rt *Router) editLock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if !readOptionalStrict(w, r, &in, "{note}") {
		return
	}
	st, err := rt.edit.Lock(r.Context(), pid(r), in.Note)
	writeEdit(w, st, err)
}

func (rt *Router) editUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.edit.Unlock(r.Context(), pid(r))
	writeEdit(w, st, err)
}

func (rt *Router) editVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.edit.Version(r.Context(), pid(r), n)
	writeEdit(w, v, err)
}

// editDocument reads ?version=n and ?draft=true and returns the document.
func (rt *Router) editDocument(w http.ResponseWriter, r *http.Request) (domain.EditManifest, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return domain.EditManifest{}, false
		}
		n = v
	}
	doc, err := rt.edit.Document(r.Context(), pid(r), n, r.URL.Query().Get("draft") == "true")
	if err != nil {
		writeEdit(w, nil, err)
		return domain.EditManifest{}, false
	}
	return doc, true
}

// editExport serves edit-manifest.json as a download.
func (rt *Router) editExport(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.editDocument(w, r)
	if !ok {
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeEdit(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="edit-manifest.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// editInternal serves a locked edit-manifest to a later step.
func (rt *Router) editInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	doc, ok := rt.editDocument(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
