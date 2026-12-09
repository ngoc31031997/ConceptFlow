package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// audioStoreStub is a store for the routes; only what they reach is implemented.
type audioStoreStub struct {
	application.AudioLibraryPort
	inserted  int
	deleteErr error
}

func (s *audioStoreStub) InsertAudioAsset(_ context.Context, in domain.NewAudioAsset) (domain.AudioAsset, error) {
	s.inserted++
	return domain.AudioAsset{AssetID: "AUDLIB-0001", FilePath: "audio-library/AUDLIB-0001/source.wav", NewAudioAsset: in}, nil
}

func (s *audioStoreStub) DeleteAudioAsset(context.Context, string, bool) (string, []domain.AudioDraftRemoval, error) {
	return "", nil, s.deleteErr
}

func TestAudioLibraryRoutes(t *testing.T) {
	store := &audioStoreStub{}
	h := NewRouter(nil).WithAudioLibrary(application.NewAudioLibrary(store)).Handler()
	call := func(method, path, body string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	upload := `{"kind":"sfx","original_name":"a.wav","format":"wav","codec":"pcm_s16le","size_bytes":5,
		"sha256":"` + strings.Repeat("c", 64) + `","duration_seconds":1,"sample_rate":48000,"channels":1,
		"license_ref":"LIC-1","license_source":"own"}`

	if code, body := call("POST", "/internal/v1/audio-library", upload); code != http.StatusCreated || !strings.Contains(body, `"asset_id":"AUDLIB-0001"`) {
		t.Fatalf("register: %d %s", code, body)
	}
	if code, body := call("POST", "/internal/v1/audio-library", strings.Replace(upload, `"LIC-1"`, `""`, 1)); code != http.StatusBadRequest || !strings.Contains(body, "license_ref") {
		t.Errorf("no license_ref: %d %s", code, body)
	}
	if code, _ := call("POST", "/internal/v1/audio-library", `{"nope":1}`); code != http.StatusBadRequest {
		t.Errorf("unknown key: %d", code)
	}
	if code, _ := call("POST", "/internal/v1/audio-library", `{"title":"`+strings.Repeat("x", 2<<20)+`"}`); code != http.StatusBadRequest {
		t.Errorf("oversized body: %d", code)
	}
	if store.inserted != 1 {
		t.Errorf("only the valid upload is stored, got %d", store.inserted)
	}
	if code, _ := call("PUT", "/v1/audio-library/AUDLIB-0001", `{"title":"t","license_ref":"L","license_source":"S"}`); code != http.StatusBadRequest {
		t.Errorf("update without revision: %d", code)
	}
	store.deleteErr = &domain.AudioInUseError{Locked: true, UsedBy: []domain.AudioUse{{ProjectID: "p", Version: 1, Status: "locked"}}}
	if code, body := call("DELETE", "/internal/v1/audio-library/AUDLIB-0001?confirm=true", ""); code != http.StatusConflict ||
		!strings.Contains(body, `"code":"audio_in_use_locked"`) || !strings.Contains(body, `"project_id":"p"`) {
		t.Errorf("locked use: %d %s", code, body)
	}
}
