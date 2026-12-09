package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"visual/internal/application"
	"visual/internal/domain"
)

// audioLibraryDesk backs the routes of the licensed audio library.
type audioLibraryDesk interface {
	Register(ctx context.Context, in domain.NewAudioAsset) (domain.AudioAsset, error)
	MarkStored(ctx context.Context, assetID string) (application.AudioAssetView, error)
	List(ctx context.Context, kind string, usableOnly bool) ([]application.AudioAssetView, error)
	UpdateLicense(ctx context.Context, assetID string, licence domain.AudioLicense, revision int) (application.AudioAssetView, error)
	Delete(ctx context.Context, assetID string, confirm, abort bool) (application.AudioDeletion, error)
}

// WithAudioLibrary adds the licensed audio library routes to the router.
func (rt *Router) WithAudioLibrary(desk audioLibraryDesk) *Router {
	rt.audio = desk
	return rt
}

// mountAudioLibrary registers the library routes. The /internal routes are the
// steps of an upload and a deletion, which api-gateway drives because it owns
// the files.
func (rt *Router) mountAudioLibrary(r chi.Router) {
	r.Get("/v1/audio-library", rt.audioList)
	r.Put("/v1/audio-library/{asset_id}", rt.audioUpdate)
	r.Post("/internal/v1/audio-library", rt.audioRegister)
	r.Post("/internal/v1/audio-library/{asset_id}/stored", rt.audioStored)
	r.Delete("/internal/v1/audio-library/{asset_id}", rt.audioDelete)
}

type audioAssetBody struct {
	AssetID             string            `json:"asset_id"`
	Kind                string            `json:"kind"`
	Title               string            `json:"title"`
	FilePath            string            `json:"file_path"`
	OriginalName        string            `json:"original_name"`
	Format              string            `json:"format"`
	Codec               string            `json:"codec"`
	SizeBytes           int64             `json:"size_bytes"`
	SHA256              string            `json:"sha256"`
	DurationSeconds     float64           `json:"duration_seconds"`
	SampleRate          int               `json:"sample_rate"`
	Channels            int               `json:"channels"`
	LicenseRef          string            `json:"license_ref"`
	LicenseSource       string            `json:"license_source"`
	LicenseURL          string            `json:"license_url"`
	ExpiresOn           *string           `json:"expires_on"`
	Conditions          string            `json:"conditions"`
	RequiresAttribution bool              `json:"requires_attribution"`
	AttributionText     string            `json:"attribution_text"`
	State               string            `json:"state"`
	Revision            int               `json:"revision"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
	Status              string            `json:"status"`
	FileURL             string            `json:"file_url"`
	UsedBy              []domain.AudioUse `json:"used_by"`
}

func toAudioBody(v application.AudioAssetView) audioAssetBody {
	a := v.Asset
	body := audioAssetBody{
		AssetID: a.AssetID, Kind: a.Kind, Title: a.Title, FilePath: a.FilePath, OriginalName: a.OriginalName,
		Format: a.Format, Codec: a.Codec, SizeBytes: a.SizeBytes, SHA256: a.SHA256, DurationSeconds: a.DurationSeconds,
		SampleRate: a.SampleRate, Channels: a.Channels, LicenseRef: a.LicenseRef, LicenseSource: a.LicenseSource,
		LicenseURL: a.LicenseURL, Conditions: a.Conditions, RequiresAttribution: a.RequiresAttribution,
		AttributionText: a.AttributionText, State: a.State, Revision: a.Revision, CreatedAt: a.CreatedAt,
		UpdatedAt: a.UpdatedAt, Status: v.Status, UsedBy: v.UsedBy,
	}
	if a.ExpiresOn != "" {
		body.ExpiresOn = &a.ExpiresOn
	}
	if a.State == domain.AudioReady {
		body.FileURL = "/v1/audio-library/" + a.AssetID + "/file"
	}
	if body.UsedBy == nil {
		body.UsedBy = []domain.AudioUse{}
	}
	return body
}

type audioInUseBody struct {
	Error  string            `json:"error"`
	Code   string            `json:"code"`
	UsedBy []domain.AudioUse `json:"used_by"`
}

// writeAudioError answers a failed library call.
func writeAudioError(w http.ResponseWriter, err error) {
	var input *domain.AudioInputError
	var inUse *domain.AudioInUseError
	switch {
	case errors.As(err, &input):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.As(err, &inUse):
		code := "audio_in_use_draft"
		if inUse.Locked {
			code = "audio_in_use_locked"
		}
		writeJSON(w, http.StatusConflict, audioInUseBody{Error: err.Error(), Code: code, UsedBy: inUse.UsedBy})
	case errors.Is(err, domain.ErrAudioAssetNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrAudioAssetChanged):
		writeJSON(w, http.StatusConflict, codedError{Error: err.Error(), Code: "asset_changed"})
	case errors.Is(err, domain.ErrAudioNotUploading):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// decodeAudioBody reads a JSON body without unknown keys; it answers 400
// itself and returns false on a bad one.
func decodeAudioBody(w http.ResponseWriter, r *http.Request, v any) bool {
	raw, err := readBody(w, r)
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(v); err == nil && dec.More() {
			err = errors.New("dữ liệu thừa sau thân JSON")
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "thân JSON không hợp lệ")
		return false
	}
	return true
}

func (rt *Router) audioList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	views, err := rt.audio.List(r.Context(), q.Get("kind"), q.Get("usable") == "true")
	if err != nil {
		writeAudioError(w, err)
		return
	}
	assets := make([]audioAssetBody, 0, len(views))
	for _, v := range views {
		assets = append(assets, toAudioBody(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": assets})
}

func (rt *Router) audioUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		domain.AudioLicense
		Revision *int `json:"revision"`
	}
	if !decodeAudioBody(w, r, &body) {
		return
	}
	if body.Revision == nil {
		writeError(w, http.StatusBadRequest, "thiếu revision")
		return
	}
	view, err := rt.audio.UpdateLicense(r.Context(), chi.URLParam(r, "asset_id"), body.AudioLicense, *body.Revision)
	if err != nil {
		writeAudioError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAudioBody(view))
}

func (rt *Router) audioRegister(w http.ResponseWriter, r *http.Request) {
	var in domain.NewAudioAsset
	if !decodeAudioBody(w, r, &in) {
		return
	}
	asset, err := rt.audio.Register(r.Context(), in)
	if err != nil {
		writeAudioError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"asset_id": asset.AssetID, "file_path": asset.FilePath})
}

func (rt *Router) audioStored(w http.ResponseWriter, r *http.Request) {
	view, err := rt.audio.MarkStored(r.Context(), chi.URLParam(r, "asset_id"))
	if err != nil {
		writeAudioError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAudioBody(view))
}

func (rt *Router) audioDelete(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := rt.audio.Delete(r.Context(), chi.URLParam(r, "asset_id"), q.Get("confirm") == "true", q.Get("abort") == "true")
	if err != nil {
		writeAudioError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
