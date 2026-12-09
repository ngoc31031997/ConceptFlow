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

// soundMixDesk backs the routes of step 19 "Âm thanh & mix".
type soundMixDesk interface {
	State(ctx context.Context, projectID string) (*application.SoundMixState, error)
	Refresh(ctx context.Context, projectID string) (*application.SoundMixState, error)
	AddTrack(ctx context.Context, projectID, assetID string, p domain.SoundTrackPatch, revision int) (*application.SoundMixState, error)
	UpdateTrack(ctx context.Context, projectID, trackID string, p domain.SoundTrackPatch, revision int) (*application.SoundMixState, error)
	DeleteTrack(ctx context.Context, projectID, trackID string, revision int) (*application.SoundMixState, error)
	UpdateSettings(ctx context.Context, projectID string, p domain.SoundMixSettingsPatch, revision int) (*application.SoundMixState, error)
	Mix(ctx context.Context, projectID, note string) (*application.SoundMixState, error)
	CancelMix(ctx context.Context, projectID string, mixNo int) (*application.SoundMixState, error)
	MixResult(ctx context.Context, projectID string, mixNo int, result domain.SoundMixResult) error
	SetApproval(ctx context.Context, projectID string, mixNo *int, note string) (*application.SoundMixState, error)
	Lock(ctx context.Context, projectID, note string) (*application.SoundMixState, error)
	Unlock(ctx context.Context, projectID string) (*application.SoundMixState, error)
	Version(ctx context.Context, projectID string, version int) (application.SoundVersionDetail, error)
	Document(ctx context.Context, projectID string, version int, draft bool) (domain.SoundMix, error)
}

// WithSoundMix adds the routes of step 19 to the router.
func (rt *Router) WithSoundMix(desk soundMixDesk) *Router {
	rt.sound = desk
	return rt
}

func (rt *Router) mountSoundMix(r chi.Router) {
	r.Get("/internal/v1/visual/{project_id}/sound-mix", rt.soundInternal)
	r.Post("/internal/v1/visual/{project_id}/sound/mixes/{mix}/result", rt.soundMixResult)
	r.Get("/v1/projects/{project_id}/documents/sound-mix.json", rt.soundExport)
	r.Route("/v1/projects/{project_id}/sound-mix", func(r chi.Router) {
		r.Get("/", rt.soundState)
		r.Post("/inputs/refresh", rt.soundRefresh)
		r.Post("/tracks", rt.soundAddTrack)
		r.Put("/tracks/{track_id}", rt.soundUpdateTrack)
		r.Delete("/tracks/{track_id}", rt.soundDeleteTrack)
		r.Put("/settings", rt.soundSettings)
		r.Post("/mix", rt.soundMix)
		r.Post("/mixes/{mix}/cancel", rt.soundCancel)
		r.Put("/approval", rt.soundApproval)
		r.Post("/lock", rt.soundLock)
		r.Post("/unlock", rt.soundUnlock)
		r.Get("/versions/{version}", rt.soundVersion)
	})
}

// soundChecksBody is the 409 answer of a mix refused by the checks, with the
// findings that block it.
type soundChecksBody struct {
	Error  string              `json:"error"`
	Code   string              `json:"code"`
	Checks []domain.SoundCheck `json:"checks"`
}

// writeSound answers a step 19 call; errors of other kinds go through writeConceptError.
func writeSound(w http.ResponseWriter, body any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	var refusedMix *domain.SoundMixChecksError
	if errors.As(err, &refusedMix) {
		writeJSON(w, http.StatusConflict, soundChecksBody{Error: err.Error(), Code: "checks_failed", Checks: refusedMix.Checks})
		return
	}
	var refusedLock *domain.SoundLockError
	if errors.As(err, &refusedLock) {
		writeJSON(w, http.StatusConflict, lockBlockersBody{Error: err.Error(), Code: "checks_failed", Blockers: refusedLock.Blockers})
		return
	}
	codes := []struct {
		target error
		status int
		code   string
	}{
		{domain.ErrSoundInputsMissing, http.StatusConflict, "inputs_missing"},
		{domain.ErrSoundLocked, http.StatusConflict, "sound_locked"},
		{domain.ErrSoundNoDraft, http.StatusConflict, "sound_no_draft"},
		{domain.ErrSoundDraftExists, http.StatusConflict, "sound_draft_exists"},
		{domain.ErrSoundNotLocked, http.StatusConflict, "sound_not_locked"},
		{domain.ErrSoundMixRunning, http.StatusConflict, "mix_running"},
		{domain.ErrSoundMixFinished, http.StatusConflict, "mix_finished"},
		{domain.ErrSoundMixNotCurrent, http.StatusConflict, "mix_not_current"},
		{domain.ErrSoundAssetNotUsable, http.StatusConflict, "asset_not_usable"},
		{domain.ErrSoundDraftChanged, http.StatusConflict, "draft_changed"},
		{domain.ErrNothingToLock, http.StatusConflict, "nothing_changed"},
		{domain.ErrUnknownSoundTrack, http.StatusNotFound, ""},
		{domain.ErrUnknownSoundMix, http.StatusNotFound, ""},
		{domain.ErrAudioAssetNotFound, http.StatusNotFound, ""},
		{domain.ErrSoundMixRequestFailed, http.StatusBadGateway, ""},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeJSON(w, c.status, codedError{Error: err.Error(), Code: c.code})
			return
		}
	}
	writeConceptError(w, err)
}

// mixParam reads a mix number of the path; it answers 400 itself and returns
// false when it is not a positive number.
func mixParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, "mix"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số bản mix không hợp lệ")
		return 0, false
	}
	return n, true
}

func (rt *Router) soundState(w http.ResponseWriter, r *http.Request) {
	st, err := rt.sound.State(r.Context(), pid(r))
	writeSound(w, st, err)
}

func (rt *Router) soundRefresh(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !readOptionalStrict(w, r, &in, "{}") {
		return
	}
	st, err := rt.sound.Refresh(r.Context(), pid(r))
	writeSound(w, st, err)
}

// trackBody is what the Creator writes on a track. Anchor is raw so an
// explicit null (remove the anchor) is told apart from an absent key.
type trackBody struct {
	StartSeconds    *float64        `json:"start_seconds"`
	SourceInSeconds *float64        `json:"source_in_seconds"`
	DurationSeconds *float64        `json:"duration_seconds"`
	GainDB          *float64        `json:"gain_db"`
	FadeInSeconds   *float64        `json:"fade_in_seconds"`
	FadeOutSeconds  *float64        `json:"fade_out_seconds"`
	Loop            *bool           `json:"loop"`
	Ducking         *bool           `json:"ducking"`
	Anchor          json.RawMessage `json:"anchor"`
	Revision        *int            `json:"revision"`
}

// patch turns the body into a track patch; a bad anchor is false.
func (b trackBody) patch() (domain.SoundTrackPatch, bool) {
	p := domain.SoundTrackPatch{StartSeconds: b.StartSeconds, SourceInSeconds: b.SourceInSeconds, DurationSeconds: b.DurationSeconds,
		GainDB: b.GainDB, FadeInSeconds: b.FadeInSeconds, FadeOutSeconds: b.FadeOutSeconds, Loop: b.Loop, Ducking: b.Ducking}
	if len(b.Anchor) == 0 {
		return p, true
	}
	p.AnchorSet = true
	if string(bytes.TrimSpace(b.Anchor)) == "null" {
		return p, true
	}
	var a struct {
		ShotID        string   `json:"shot_id"`
		OffsetSeconds *float64 `json:"offset_seconds"`
	}
	dec := json.NewDecoder(bytes.NewReader(b.Anchor))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil || a.OffsetSeconds == nil {
		return p, false
	}
	p.Anchor = &domain.SoundAnchor{ShotID: a.ShotID, OffsetSeconds: *a.OffsetSeconds}
	return p, true
}

func (rt *Router) soundAddTrack(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AssetID string `json:"asset_id"`
		trackBody
	}
	const shape = "thân phải là {asset_id, start_seconds?, anchor?, source_in_seconds?, duration_seconds?, gain_db?, fade_in_seconds?, fade_out_seconds?, loop?, ducking?, revision} không có khoá lạ"
	if err := decodeStrict(w, r, &in); err != nil || in.AssetID == "" || in.Revision == nil {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	p, ok := in.patch()
	if !ok {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	st, err := rt.sound.AddTrack(r.Context(), pid(r), in.AssetID, p, *in.Revision)
	if err == nil {
		writeJSON(w, http.StatusCreated, st)
		return
	}
	writeSound(w, st, err)
}

func (rt *Router) soundUpdateTrack(w http.ResponseWriter, r *http.Request) {
	var in trackBody
	const shape = "thân phải là các trường track ghi được và revision, không có khoá lạ"
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	p, ok := in.patch()
	if !ok {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	st, err := rt.sound.UpdateTrack(r.Context(), pid(r), chi.URLParam(r, "track_id"), p, *in.Revision)
	writeSound(w, st, err)
}

func (rt *Router) soundDeleteTrack(w http.ResponseWriter, r *http.Request) {
	var in revisionBody
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là {revision} không có khoá lạ")
		return
	}
	st, err := rt.sound.DeleteTrack(r.Context(), pid(r), chi.URLParam(r, "track_id"), *in.Revision)
	writeSound(w, st, err)
}

func (rt *Router) soundSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		domain.SoundMixSettingsPatch
		Revision *int `json:"revision"`
	}
	if err := decodeStrict(w, r, &in); err != nil || in.Revision == nil {
		writeError(w, http.StatusBadRequest, "thân phải là các trường mix_settings và revision, không có khoá lạ")
		return
	}
	st, err := rt.sound.UpdateSettings(r.Context(), pid(r), in.SoundMixSettingsPatch, *in.Revision)
	writeSound(w, st, err)
}

func (rt *Router) soundMix(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if !readOptionalStrict(w, r, &in, "{note}") {
		return
	}
	st, err := rt.sound.Mix(r.Context(), pid(r), in.Note)
	writeSound(w, st, err)
}

func (rt *Router) soundCancel(w http.ResponseWriter, r *http.Request) {
	n, ok := mixParam(w, r)
	if !ok {
		return
	}
	st, err := rt.sound.CancelMix(r.Context(), pid(r), n)
	writeSound(w, st, err)
}

// soundMixResult records the outcome of a mix the orchestrator relays.
func (rt *Router) soundMixResult(w http.ResponseWriter, r *http.Request) {
	n, ok := mixParam(w, r)
	if !ok {
		return
	}
	var in domain.SoundMixResult
	if err := decodeStrict(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "thân phải là {status, final_mix_path, video_path, project_path, voice_stem_path, bed_stem_path, measurements, error} không có khoá lạ")
		return
	}
	if err := rt.sound.MixResult(r.Context(), pid(r), n, in); err != nil {
		writeSound(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// soundApproval takes {mix_no, note} to approve a mix or {mix_no: null} to
// withdraw the approval; mix_no must be present.
func (rt *Router) soundApproval(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MixNo json.RawMessage `json:"mix_no"`
		Note  string          `json:"note"`
	}
	const shape = "thân phải là {mix_no, note} hoặc {mix_no: null} không có khoá lạ"
	if err := decodeStrict(w, r, &in); err != nil || len(in.MixNo) == 0 {
		writeError(w, http.StatusBadRequest, shape)
		return
	}
	var mixNo *int
	if string(bytes.TrimSpace(in.MixNo)) != "null" {
		var n int
		if err := json.Unmarshal(in.MixNo, &n); err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, shape)
			return
		}
		mixNo = &n
	}
	st, err := rt.sound.SetApproval(r.Context(), pid(r), mixNo, in.Note)
	writeSound(w, st, err)
}

func (rt *Router) soundLock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if !readOptionalStrict(w, r, &in, "{note}") {
		return
	}
	st, err := rt.sound.Lock(r.Context(), pid(r), in.Note)
	writeSound(w, st, err)
}

func (rt *Router) soundUnlock(w http.ResponseWriter, r *http.Request) {
	st, err := rt.sound.Unlock(r.Context(), pid(r))
	writeSound(w, st, err)
}

func (rt *Router) soundVersion(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
		return
	}
	v, err := rt.sound.Version(r.Context(), pid(r), n)
	writeSound(w, v, err)
}

// soundDocument reads ?version=n and ?draft=true and returns the document.
func (rt *Router) soundDocument(w http.ResponseWriter, r *http.Request) (domain.SoundMix, bool) {
	n := 0
	if s := r.URL.Query().Get("version"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 {
			writeError(w, http.StatusBadRequest, "số phiên bản không hợp lệ")
			return domain.SoundMix{}, false
		}
		n = v
	}
	doc, err := rt.sound.Document(r.Context(), pid(r), n, r.URL.Query().Get("draft") == "true")
	if err != nil {
		writeSound(w, nil, err)
		return domain.SoundMix{}, false
	}
	return doc, true
}

// soundExport serves sound-mix.json as a download.
func (rt *Router) soundExport(w http.ResponseWriter, r *http.Request) {
	doc, ok := rt.soundDocument(w, r)
	if !ok {
		return
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeSound(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="sound-mix.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// soundInternal serves a locked sound-mix to a later step.
func (rt *Router) soundInternal(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") != "" {
		writeError(w, http.StatusBadRequest, "route nội bộ chỉ trả bản chốt")
		return
	}
	doc, ok := rt.soundDocument(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
