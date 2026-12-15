package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"authoring/internal/application"
	"authoring/internal/domain"
)

// Operation kind a script AI run is recorded under, so that any page can follow it.
const operationScript = "script_beat"

// scriptUseCase is the script step beyond the generic unit API.
type scriptUseCase interface {
	State(ctx context.Context, projectID string) (application.ScriptState, error)
	Generate(ctx context.Context, projectID, beatKey, note string) error
	Suggest(ctx context.Context, projectID, kind, lineID string) (string, error)
	Speak(ctx context.Context, projectID string, lineIDs []string) error
	Replace(ctx context.Context, projectID string, req application.ScriptReplaceRequest) (application.ScriptReplaceResult, error)
	Polish(ctx context.Context, projectID, note string) (application.ScriptPolishPreview, error)
	ApplyPolish(ctx context.Context, projectID, runID string, lineIDs []string) (application.ScriptPolishResult, error)
}

// voiceLinesUseCase is what the orchestrator calls to read lines.
type voiceLinesUseCase interface {
	ClaimPending(ctx context.Context, projectID string) ([]domain.VoiceLine, error)
	SaveResults(ctx context.Context, projectID string, results []domain.VoiceLineResult) error
	FailAll(ctx context.Context, projectID string, reason string) error
}

// WithScript enables the /script routes; voices enables the internal routes the orchestrator reads lines through.
func (rt *Router) WithScript(uc scriptUseCase, voices voiceLinesUseCase) *Router {
	rt.script, rt.voiceLines = uc, voices
	return rt
}

func (rt *Router) scriptRoutes(r chi.Router) {
	const base = "/v1/projects/{project_id}/script"
	r.Get(base, rt.handleGetScript)
	r.Post(base+"/generate", rt.handleGenerateScript)
	r.Post(base+"/suggest/{kind}/{line_id}", rt.handleSuggestScript)
	r.Post(base+"/speak", rt.handleSpeakScript)
	r.Post(base+"/replace", rt.handleReplaceScript)
	r.Post(base+"/polish", rt.handlePolishScript)
	r.Post(base+"/polish/apply", rt.handleApplyPolishScript)
}

// handlePolishScript has the AI read the whole script and answers with the
// changes it proposes; nothing is stored.
func (rt *Router) handlePolishScript(w http.ResponseWriter, r *http.Request) {
	if !rt.scriptEnabled(w) {
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	ctx, finish := rt.trackOperation(r, operationScript)
	preview, err := rt.script.Polish(ctx, chi.URLParam(r, "project_id"), body.Note)
	finish(err)
	if err != nil {
		writeUnitRunError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

// handleApplyPolishScript applies the changes of a read-through run the Creator chose.
func (rt *Router) handleApplyPolishScript(w http.ResponseWriter, r *http.Request) {
	if !rt.scriptEnabled(w) {
		return
	}
	var body struct {
		RunID   string   `json:"run_id"`
		LineIDs []string `json:"line_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.RunID == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	result, err := rt.script.ApplyPolish(r.Context(), chi.URLParam(r, "project_id"), body.RunID, body.LineIDs)
	if err != nil {
		writeUnitError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (rt *Router) scriptEnabled(w http.ResponseWriter) bool {
	if rt.script == nil {
		writeError(w, http.StatusNotFound, "script is not enabled")
		return false
	}
	return true
}

func (rt *Router) writeScriptState(w http.ResponseWriter, r *http.Request) {
	state, err := rt.script.State(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		writeUnitError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (rt *Router) handleGetScript(w http.ResponseWriter, r *http.Request) {
	if rt.scriptEnabled(w) {
		rt.writeScriptState(w, r)
	}
}

func (rt *Router) handleGenerateScript(w http.ResponseWriter, r *http.Request) {
	if !rt.scriptEnabled(w) {
		return
	}
	var body struct {
		Beat string `json:"beat"`
		Note string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	ctx, finish := rt.trackOperation(r, operationScript)
	err := rt.script.Generate(ctx, chi.URLParam(r, "project_id"), body.Beat, body.Note)
	finish(err)
	if err != nil {
		writeUnitRunError(w, err)
		return
	}
	rt.writeScriptState(w, r)
}

func (rt *Router) handleSuggestScript(w http.ResponseWriter, r *http.Request) {
	if !rt.scriptEnabled(w) {
		return
	}
	ctx, finish := rt.trackOperation(r, operationScript)
	text, err := rt.script.Suggest(ctx, chi.URLParam(r, "project_id"), chi.URLParam(r, "kind"), chi.URLParam(r, "line_id"))
	finish(err)
	if err != nil {
		writeUnitRunError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": text})
}

func (rt *Router) handleSpeakScript(w http.ResponseWriter, r *http.Request) {
	if !rt.scriptEnabled(w) {
		return
	}
	var body struct {
		LineIDs []string `json:"line_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.script.Speak(r.Context(), chi.URLParam(r, "project_id"), body.LineIDs); err != nil {
		if errors.Is(err, application.ErrVoiceNotConfigured) {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		writeUnitError(w, err)
		return
	}
	rt.writeScriptState(w, r)
}

// voiceEnsureUseCase gets the lines of a locked script read for a later step.
type voiceEnsureUseCase interface {
	Ensure(ctx context.Context, projectID string, req application.VoiceEnsureRequest) (application.VoiceEnsureResult, error)
}

// WithVoiceEnsure enables the internal route later steps get lines read through.
func (rt *Router) WithVoiceEnsure(uc voiceEnsureUseCase) *Router {
	rt.voiceEnsure = uc
	return rt
}

// handleEnsureVoiceLines answers POST /internal/v1/authoring/{id}/voice-lines/ensure.
func (rt *Router) handleEnsureVoiceLines(w http.ResponseWriter, r *http.Request) {
	if rt.voiceEnsure == nil {
		writeError(w, http.StatusNotFound, "voice ensure is not enabled")
		return
	}
	var body struct {
		ScriptVersion int      `json:"script_version"`
		LineIDs       []string `json:"line_ids"`
		Force         bool     `json:"force"`
		ReportOnly    bool     `json:"report_only"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ScriptVersion < 1 {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	out, err := rt.voiceEnsure.Ensure(r.Context(), chi.URLParam(r, "project_id"), application.VoiceEnsureRequest{
		ScriptVersion: body.ScriptVersion, LineIDs: body.LineIDs, Force: body.Force, ReportOnly: body.ReportOnly,
	})
	if err != nil {
		if errors.Is(err, application.ErrVoiceNotConfigured) {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		writeUnitError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (rt *Router) voiceLinesEnabled(w http.ResponseWriter) bool {
	if rt.voiceLines == nil {
		writeError(w, http.StatusNotFound, "voice lines is not enabled")
		return false
	}
	return true
}

// voiceLineWire is a line the orchestrator is to have read.
type voiceLineWire struct {
	LineID   string `json:"line_id"`
	Text     string `json:"text"`
	Language string `json:"language"`
	VoiceID  string `json:"voice_id"`
	// Ref is handed back with the result, to tell which wording was read.
	Ref string `json:"ref"`
}

func (rt *Router) handleClaimVoiceLines(w http.ResponseWriter, r *http.Request) {
	if !rt.voiceLinesEnabled(w) {
		return
	}
	lines, err := rt.voiceLines.ClaimPending(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		writeUnitError(w, err)
		return
	}
	out := make([]voiceLineWire, 0, len(lines))
	for _, l := range lines {
		out = append(out, voiceLineWire{LineID: l.LineID, Text: l.Text, Language: l.Language, VoiceID: l.VoiceID, Ref: l.TextSHA})
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": out})
}

func (rt *Router) handleVoiceLineResults(w http.ResponseWriter, r *http.Request) {
	if !rt.voiceLinesEnabled(w) {
		return
	}
	var body struct {
		Lines []domain.VoiceLineResult `json:"lines"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.voiceLines.SaveResults(r.Context(), chi.URLParam(r, "project_id"), body.Lines); err != nil {
		writeUnitError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (rt *Router) handleFailVoiceLines(w http.ResponseWriter, r *http.Request) {
	if !rt.voiceLinesEnabled(w) {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Reason == "" {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.voiceLines.FailAll(r.Context(), chi.URLParam(r, "project_id"), body.Reason); err != nil {
		writeUnitError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleReplaceScript previews or applies a find-and-replace over the dialogue.
func (rt *Router) handleReplaceScript(w http.ResponseWriter, r *http.Request) {
	if !rt.scriptEnabled(w) {
		return
	}
	var body struct {
		Find      string `json:"find"`
		Replace   string `json:"replace"`
		Field     string `json:"field"`
		MatchCase bool   `json:"match_case"`
		Apply     bool   `json:"apply"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	result, err := rt.script.Replace(r.Context(), chi.URLParam(r, "project_id"), application.ScriptReplaceRequest{
		Find: body.Find, Replace: body.Replace, Field: body.Field, MatchCase: body.MatchCase, Apply: body.Apply,
	})
	if err != nil {
		writeUnitError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
