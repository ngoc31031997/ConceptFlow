package domain

import (
	"strings"
	"testing"
	"time"
)

func testAudio() NewAudioAsset {
	return NewAudioAsset{Kind: AudioKindMusic, OriginalName: "theme.wav", Format: "wav", Codec: "pcm_s16le",
		SizeBytes: 1000, SHA256: strings.Repeat("a", 64), DurationSeconds: 12, SampleRate: 48000, Channels: 2,
		AudioLicense: AudioLicense{LicenseRef: "LIC-001", LicenseSource: "Artlist"}}
}

func TestNewAudioAssetNormalize(t *testing.T) {
	ok := testAudio()
	if err := ok.Normalize(); err != nil || ok.Title != "theme.wav" {
		t.Fatalf("a complete upload, titled by its file name: %q %v", ok.Title, err)
	}
	for name, spoil := range map[string]func(*NewAudioAsset){
		"license_ref":    func(a *NewAudioAsset) { a.LicenseRef = "  " },
		"license_source": func(a *NewAudioAsset) { a.LicenseSource = "" },
		"kind":           func(a *NewAudioAsset) { a.Kind = "voice" },
		"wav, mp3, flac": func(a *NewAudioAsset) { a.Format = "ogg" },
		"codec":          func(a *NewAudioAsset) { a.Codec = "mp3" },
		"rỗng":           func(a *NewAudioAsset) { a.SizeBytes = 0 },
		"sha256":         func(a *NewAudioAsset) { a.SHA256 = "x" },
		"ít nhất":        func(a *NewAudioAsset) { a.DurationSeconds = 0.05 },
		"channels":       func(a *NewAudioAsset) { a.Channels = 0 },
		"expires_on":     func(a *NewAudioAsset) { a.ExpiresOn = "2026-13-01" },
	} {
		a := testAudio()
		spoil(&a)
		if err := a.Normalize(); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAudioAssetStatus(t *testing.T) {
	// 18:00 UTC on 6 December is already 7 December in Viet Nam.
	now := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	a := AudioAsset{State: AudioReady, NewAudioAsset: testAudio()}
	for _, c := range []struct{ expires, want string }{
		{"", AudioStatusUsable}, {"2026-12-07", AudioStatusUsable}, {"2026-12-06", AudioStatusExpired},
	} {
		a.ExpiresOn = c.expires
		if got := a.Status(now); got != c.want {
			t.Errorf("expires %q: %s, want %s", c.expires, got, c.want)
		}
	}
	a.LicenseRef = ""
	if got := a.Status(now); got != AudioStatusMissingLicense {
		t.Errorf("no reference: %s", got)
	}
	a.State = AudioUploading
	if got := a.Status(now); got != AudioStatusUploading {
		t.Errorf("uploading: %s", got)
	}
}
