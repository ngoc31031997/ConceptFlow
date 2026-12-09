package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeSound answers every call with err, or a draft screen; it records the
// last call and its arguments.
type fakeSound struct {
	err    error
	call   string
	args   string
	patch  domain.SoundTrackPatch
	mixNo  *int
	result domain.SoundMixResult
	docN   int
	draft  bool
}

func (f *fakeSound) st(call, args string) (*application.SoundMixState, error) {
	f.call, f.args = call, args
	if f.err != nil {
		return nil, f.err
	}
	return &application.SoundMixState{Status: application.SoundStatusDraft}, nil
}
func (f *fakeSound) State(context.Context, string) (*application.SoundMixState, error) {
	return f.st("state", "")
}
func (f *fakeSound) Refresh(context.Context, string) (*application.SoundMixState, error) {
	return f.st("refresh", "")
}
func (f *fakeSound) AddTrack(_ context.Context, _, asset string, p domain.SoundTrackPatch, rev int) (*application.SoundMixState, error) {
	f.patch = p
	return f.st("add", fmt.Sprintf("%s %d", asset, rev))
}
func (f *fakeSound) UpdateTrack(_ context.Context, _, track string, p domain.SoundTrackPatch, rev int) (*application.SoundMixState, error) {
	f.patch = p
	return f.st("update", fmt.Sprintf("%s %d", track, rev))
}
func (f *fakeSound) DeleteTrack(_ context.Context, _, track string, rev int) (*application.SoundMixState, error) {
	return f.st("delete", fmt.Sprintf("%s %d", track, rev))
}
func (f *fakeSound) UpdateSettings(_ context.Context, _ string, p domain.SoundMixSettingsPatch, rev int) (*application.SoundMixState, error) {
	db := 0.0
	if p.DuckingDB != nil {
		db = *p.DuckingDB
	}
	return f.st("settings", fmt.Sprintf("%g %d", db, rev))
}
func (f *fakeSound) Mix(_ context.Context, _, note string) (*application.SoundMixState, error) {
	return f.st("mix", note)
}
func (f *fakeSound) CancelMix(_ context.Context, _ string, n int) (*application.SoundMixState, error) {
	return f.st("cancel", fmt.Sprint(n))
}
func (f *fakeSound) MixResult(_ context.Context, _ string, n int, r domain.SoundMixResult) error {
	f.call, f.args, f.result = "result", fmt.Sprint(n), r
	return f.err
}
func (f *fakeSound) SetApproval(_ context.Context, _ string, n *int, note string) (*application.SoundMixState, error) {
	f.mixNo = n
	return f.st("approval", note)
}
func (f *fakeSound) Lock(_ context.Context, _, note string) (*application.SoundMixState, error) {
	return f.st("lock", note)
}
func (f *fakeSound) Unlock(context.Context, string) (*application.SoundMixState, error) {
	return f.st("unlock", "")
}
func (f *fakeSound) Version(_ context.Context, _ string, n int) (application.SoundVersionDetail, error) {
	f.call = "version"
	return application.SoundVersionDetail{Version: n}, f.err
}
func (f *fakeSound) Document(_ context.Context, _ string, n int, draft bool) (domain.SoundMix, error) {
	f.call, f.docN, f.draft = "document", n, draft
	return domain.SoundMix{SchemaVersion: "1.0", Version: 1}, f.err
}

func soundServer(f *fakeSound) http.Handler { return NewRouter(nil).WithSoundMix(f).Handler() }

func TestSoundRoutesReadTheirBodies(t *testing.T) {
	const base = "/v1/projects/p1/sound-mix"
	for _, c := range []struct {
		method, path, body, call, args string
		status                         int
	}{
		{"GET", base + "/", "", "state", "", 200},
		{"POST", base + "/inputs/refresh", `{}`, "refresh", "", 200},
		{"POST", base + "/tracks", `{"asset_id":"AUDLIB-0001","gain_db":-20,"revision":3}`, "add", "AUDLIB-0001 3", 201},
		{"PUT", base + "/tracks/AUD-MUS-001", `{"anchor":null,"start_seconds":2,"revision":4}`, "update", "AUD-MUS-001 4", 200},
		{"DELETE", base + "/tracks/AUD-MUS-001", `{"revision":4}`, "delete", "AUD-MUS-001 4", 200},
		{"PUT", base + "/settings", `{"ducking_db":-10,"revision":5}`, "settings", "-10 5", 200},
		{"POST", base + "/mix", `{"note":"n"}`, "mix", "n", 200},
		{"POST", base + "/mixes/3/cancel", "", "cancel", "3", 200},
		{"PUT", base + "/approval", `{"mix_no":3,"note":"ok"}`, "approval", "ok", 200},
		{"POST", base + "/lock", `{"note":"x"}`, "lock", "x", 200},
		{"POST", base + "/unlock", "", "unlock", "", 200},
	} {
		f := &fakeSound{}
		rec := call(soundServer(f), c.method, c.path, c.body)
		if rec.Code != c.status || f.call != c.call || f.args != c.args {
			t.Errorf("%s %s: %d call %q args %q", c.method, c.path, rec.Code, f.call, f.args)
		}
	}
	f := &fakeSound{}
	call(soundServer(f), "PUT", base+"/tracks/AUD-SFX-001", `{"anchor":{"shot_id":"SH-002","offset_seconds":0.5},"revision":1}`)
	if !f.patch.AnchorSet || f.patch.Anchor == nil || f.patch.Anchor.ShotID != "SH-002" || f.patch.Anchor.OffsetSeconds != 0.5 {
		t.Errorf("an anchor is passed on: %+v", f.patch)
	}
	f = &fakeSound{}
	call(soundServer(f), "PUT", base+"/tracks/AUD-SFX-001", `{"gain_db":-3,"revision":1}`)
	if f.patch.AnchorSet || f.patch.GainDB == nil || *f.patch.GainDB != -3 {
		t.Errorf("an absent anchor is kept: %+v", f.patch)
	}
	f = &fakeSound{}
	if rec := call(soundServer(f), "PUT", base+"/approval", `{"mix_no":null}`); rec.Code != http.StatusOK || f.mixNo != nil || f.call != "approval" {
		t.Errorf("withdraw approval: %d %+v", rec.Code, f)
	}
}

func TestSoundRoutesRefuseBadBodies(t *testing.T) {
	const base = "/v1/projects/p1/sound-mix"
	for _, c := range []struct{ method, path, body string }{
		{"POST", base + "/tracks", `{"asset_id":"AUDLIB-0001"}`},
		{"POST", base + "/tracks", `{"revision":1}`},
		{"POST", base + "/tracks", `{"asset_id":"A","revision":1,"type":"music"}`},
		{"PUT", base + "/tracks/AUD-VO-001", `{"source":{"file_path":"x"},"revision":1}`},
		{"PUT", base + "/tracks/AUD-MUS-001", `{"anchor":{"shot_id":"SH-1"},"revision":1}`},
		{"DELETE", base + "/tracks/AUD-MUS-001", `{}`},
		{"PUT", base + "/settings", `{"ducking_db":-10}`},
		{"POST", base + "/inputs/refresh", `{"x":1}`},
		{"PUT", base + "/approval", `{"note":"x"}`},
		{"PUT", base + "/approval", `{"mix_no":0}`},
		{"POST", base + "/mixes/x/cancel", ""},
		{"GET", base + "/versions/0", ""},
		{"POST", "/internal/v1/visual/p1/sound/mixes/3/result", `{"status":"ready","extra":1}`},
		{"POST", "/internal/v1/visual/p1/sound/mixes/0/result", `{"status":"failed"}`},
		{"GET", "/internal/v1/visual/p1/sound-mix?draft=true", ""},
		{"GET", "/v1/projects/p1/documents/sound-mix.json?version=x", ""},
	} {
		f := &fakeSound{}
		if rec := call(soundServer(f), c.method, c.path, c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s %s: want 400, got %d %s", c.method, c.path, c.body, rec.Code, rec.Body)
		}
	}
}

func TestSoundMixResultRouteAnswers204AndPassesTheResult(t *testing.T) {
	f := &fakeSound{}
	body := `{"status":"ready","final_mix_path":"/shared/p1/sound/v1/m2/final-mix.wav","video_path":"v","project_path":"p","voice_stem_path":"s",
		"bed_stem_path":"b","measurements":{"integrated_lufs":-14.1,"clarity":[{"line_id":"b1.1","start_seconds":0.5,"end_seconds":3.7,"voice_lufs":null,"bed_lufs":null,"diff_lu":null,"note":"câu quá ngắn"}]},"error":""}`
	rec := call(soundServer(f), "POST", "/internal/v1/visual/p1/sound/mixes/2/result", body)
	if rec.Code != http.StatusNoContent || f.args != "2" || f.result.Measurements == nil || *f.result.Measurements.IntegratedLUFS != -14.1 ||
		f.result.Measurements.TruePeakDBTP != nil || (*f.result.Measurements.Clarity)[0].Note != "câu quá ngắn" {
		t.Fatalf("result: %d %+v", rec.Code, f.result)
	}
}

func TestSoundErrorsMapToTheContractCodes(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrSoundInputsMissing, 409, "inputs_missing"},
		{domain.ErrSoundLocked, 409, "sound_locked"},
		{domain.ErrSoundNoDraft, 409, "sound_no_draft"},
		{domain.ErrSoundDraftExists, 409, "sound_draft_exists"},
		{domain.ErrSoundNotLocked, 409, "sound_not_locked"},
		{domain.ErrSoundMixRunning, 409, "mix_running"},
		{domain.ErrSoundMixFinished, 409, "mix_finished"},
		{domain.ErrSoundMixNotCurrent, 409, "mix_not_current"},
		{domain.ErrSoundAssetNotUsable, 409, "asset_not_usable"},
		{domain.ErrSoundDraftChanged, 409, "draft_changed"},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{&domain.SoundMixChecksError{Checks: []domain.SoundCheck{{Code: domain.SMLicense, Text: "x"}}}, 409, "checks_failed"},
		{&domain.SoundLockError{Blockers: []string{"x"}}, 409, "checks_failed"},
		{domain.ErrUnknownSoundTrack, 404, ""},
		{domain.ErrUnknownSoundMix, 404, ""},
		{domain.ErrAudioAssetNotFound, 404, ""},
		{domain.ErrNoVersion, 404, ""},
		{domain.ErrSoundVoiceTrack, 400, ""},
		{fmt.Errorf("%w: x", domain.ErrSoundMixRequestFailed), 502, ""},
	} {
		f := &fakeSound{err: c.err}
		rec := call(soundServer(f), "POST", "/v1/projects/p1/sound-mix/mix", "")
		var body struct {
			Code   string              `json:"code"`
			Checks []domain.SoundCheck `json:"checks"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code {
			t.Errorf("%v: want %d %q, got %d %s", c.err, c.status, c.code, rec.Code, rec.Body)
		}
	}
	f := &fakeSound{err: &domain.SoundMixChecksError{Checks: []domain.SoundCheck{{Code: domain.SMLicense, Text: "x"}}}}
	if rec := call(soundServer(f), "POST", "/v1/projects/p1/sound-mix/mix", ""); !strings.Contains(rec.Body.String(), `"checks":[{"code":"SM-LICENSE"`) {
		t.Errorf("a refused mix lists its checks: %s", rec.Body)
	}
}

func TestSoundDocumentRoutes(t *testing.T) {
	f := &fakeSound{}
	rec := call(soundServer(f), "GET", "/v1/projects/p1/documents/sound-mix.json?version=2", "")
	if rec.Code != http.StatusOK || f.docN != 2 || f.draft || !strings.Contains(rec.Header().Get("Content-Disposition"), "sound-mix.json") {
		t.Errorf("export: %d %+v %v", rec.Code, f, rec.Header())
	}
	f = &fakeSound{}
	if rec := call(soundServer(f), "GET", "/internal/v1/visual/p1/sound-mix", ""); rec.Code != http.StatusOK || f.docN != 0 || f.draft {
		t.Errorf("internal latest locked: %d %+v", rec.Code, f)
	}
	f = &fakeSound{err: domain.ErrNoVersion}
	if rec := call(soundServer(f), "GET", "/internal/v1/visual/p1/sound-mix", ""); rec.Code != http.StatusNotFound {
		t.Errorf("nothing locked: %d", rec.Code)
	}
}
