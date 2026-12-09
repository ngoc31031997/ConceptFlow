package orchestrator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

func TestRequestShotRenderPostsTheBuildAndThePayloadAsIs(t *testing.T) {
	var got struct {
		BuildNo int             `json:"build_no"`
		Plan    json.RawMessage `json:"plan"`
	}
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	plan := json.RawMessage(`{"event_type":"render_shot","build_no":12,"shot_id":"SH-001","shot_version":2}`)
	if err := NewClient(srv.URL, time.Second).RequestShotRender(context.Background(), "p1", 12, plan); err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/projects/p1/shot-render" || got.BuildNo != 12 || string(got.Plan) != string(plan) {
		t.Errorf("posted %s %d %s", path, got.BuildNo, got.Plan)
	}
}

func TestRequestShotRenderAnythingButAcceptedIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"yêu cầu dựng shot không hợp lệ"}`))
	}))
	defer srv.Close()
	err := NewClient(srv.URL, time.Second).RequestShotRender(context.Background(), "p1", 1, json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "không hợp lệ") {
		t.Fatalf("a 400 must surface with the orchestrator's reason: %v", err)
	}
}

func TestRequestAnimaticPostsTheBuildAndItsPlan(t *testing.T) {
	var got struct {
		BuildNo int                 `json:"build_no"`
		Plan    domain.AnimaticPlan `json:"plan"`
	}
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	plan := domain.AnimaticPlan{Output: domain.AnimaticPlanOutput{VideoPath: "/shared/p1/animatic/animatic-v2.mp4", Height: 480, FPS: 30}, Labels: true}
	if err := NewClient(srv.URL, time.Second).RequestAnimatic(context.Background(), "p1", 2, plan); err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/projects/p1/animatic" || got.BuildNo != 2 || got.Plan.Output.VideoPath != plan.Output.VideoPath || !got.Plan.Labels {
		t.Errorf("posted %s %+v", path, got)
	}
}

func TestRequestAnimaticAnythingButAcceptedIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).RequestAnimatic(context.Background(), "p1", 1, domain.AnimaticPlan{}); err == nil {
		t.Fatal("a 400 must surface as an error")
	}
}

func TestRequestPictureLockPostsTheBuildAndThePlanInTheContractShape(t *testing.T) {
	var got struct {
		BuildNo int            `json:"build_no"`
		Plan    map[string]any `json:"plan"`
	}
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	plan := domain.BuildPictureLockPlan("p1", 1, 3, []domain.EditTimelineRow{{ShotID: "SH-001", RenderPath: "animation/v1/shots/SH-001_v2.mp4",
		SourceOutSeconds: 5, RecordOutSeconds: 5}}, domain.RenderSettings{Width: 1920, Height: 1080, FPS: 60}, nil)
	if err := NewClient(srv.URL, time.Second).RequestPictureLock(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	if path != "/internal/v1/projects/p1/picture-lock" || got.BuildNo != 3 {
		t.Fatalf("posted %s build %d", path, got.BuildNo)
	}
	out, _ := got.Plan["output"].(map[string]any)
	clips, _ := got.Plan["clips"].([]any)
	narration, _ := got.Plan["narration"].(map[string]any)
	if out["dir"] != "/shared/p1/edit/v1/b3" || out["video_name"] != "picture-lock-v1.mp4" || out["voice_name"] != "voiceover-v1.wav" ||
		out["fps"] != float64(60) || len(clips) != 1 {
		t.Fatalf("the plan must carry output and clips as the contract writes them: %v", got.Plan)
	}
	if lines, ok := narration["lines"].([]any); !ok || lines == nil {
		t.Fatalf("narration.lines must be a list even with no line: %v", narration)
	}
	clip := clips[0].(map[string]any)
	for _, key := range []string{"shot_id", "video_path", "source_in_seconds", "source_out_seconds", "record_in_seconds", "transition_out"} {
		if _, ok := clip[key]; !ok {
			t.Errorf("clip lacks %s: %v", key, clip)
		}
	}
	if clip["video_path"] != "/shared/p1/animation/v1/shots/SH-001_v2.mp4" || clip["transition_out"] != nil {
		t.Errorf("clip paths are absolute and the last clip has no transition: %v", clip)
	}
}

func TestRequestPictureLockAnythingButAcceptedIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"thiếu plan"}`))
	}))
	defer srv.Close()
	err := NewClient(srv.URL, time.Second).RequestPictureLock(context.Background(), "p1", 1, domain.PictureLockPlan{})
	if err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "thiếu plan") {
		t.Fatalf("a 400 must surface with the orchestrator's reason: %v", err)
	}
}

func TestRequestSoundMixPostsTheMixAndThePlanInTheContractShape(t *testing.T) {
	var got map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	m := domain.EditManifest{PictureLockPath: "edit/v1/b3/picture-lock-v1.mp4", Timeline: domain.EditTimeline{TotalSeconds: 12},
		Narration: domain.EditNarration{VoiceoverPath: "edit/v1/b3/voiceover-v1.wav"}, RenderSettings: domain.RenderSettings{FPS: 60}}
	plan := domain.BuildSoundMixPlan("p1", 1, 2, m, domain.NewSoundDraft(1, m).AudioTracks, domain.DefaultSoundMixSettings())
	if err := NewClient(srv.URL, time.Second).RequestSoundMix(context.Background(), "p1", 2, plan); err != nil {
		t.Fatal(err)
	}
	p, _ := got["plan"].(map[string]any)
	if path != "/internal/v1/projects/p1/sound-mix" || got["mix_no"] != float64(2) || p == nil {
		t.Fatalf("posted %s %+v", path, got)
	}
	for _, key := range []string{"output", "picture_lock", "voiceover", "tracks", "ducking", "narration_windows"} {
		if _, ok := p[key]; !ok {
			t.Errorf("plan lacks %s: %+v", key, p)
		}
	}
}

func TestRequestSoundMixAnythingButAcceptedIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	if err := NewClient(srv.URL, time.Second).RequestSoundMix(context.Background(), "p1", 1, domain.SoundMixPlan{}); err == nil {
		t.Fatal("a 400 must be an error")
	}
}
