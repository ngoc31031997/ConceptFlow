package authoring

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestEnsureVoicePostsTheRequestAndReadsTheLines(t *testing.T) {
	var got application.VoiceRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/authoring/p1/voice-lines/ensure" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"voice_id":"vi-VN-HoaiMyNeural","lines":[{"line_id":"b1.1","state":"ready","audio_path":"/shared/p1/audio/b1-1.wav","duration_seconds":2.5,"error":""}]}`))
	}))
	defer srv.Close()

	out, err := NewClient(srv.URL, time.Second).EnsureVoice(context.Background(), "p1",
		application.VoiceRequest{ScriptVersion: 4, LineIDs: []string{"b1.1"}, ReportOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.ScriptVersion != 4 || !got.ReportOnly || got.LineIDs[0] != "b1.1" {
		t.Errorf("request sent %+v", got)
	}
	if out.VoiceID != "vi-VN-HoaiMyNeural" || out.Lines[0].DurationSeconds != 2.5 || out.Ready() != 1 {
		t.Errorf("report %+v", out)
	}
}

func TestEnsureVoiceErrors(t *testing.T) {
	status := http.StatusServiceUnavailable
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"kịch bản v9 không có câu b1.1"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)
	if _, err := c.EnsureVoice(context.Background(), "p1", application.VoiceRequest{ScriptVersion: 1, LineIDs: []string{"b1.1"}}); !errors.Is(err, domain.ErrVoiceNotConfigured) {
		t.Errorf("503 should be ErrVoiceNotConfigured, got %v", err)
	}
	status = http.StatusBadRequest
	_, err := c.EnsureVoice(context.Background(), "p1", application.VoiceRequest{ScriptVersion: 1, LineIDs: []string{"b1.1"}})
	if !errors.Is(err, domain.ErrVoiceFailed) || !strings.Contains(err.Error(), "không có câu b1.1") {
		t.Errorf("another status should be ErrVoiceFailed with authoring's message, got %v", err)
	}
}
