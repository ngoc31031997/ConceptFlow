package application

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeSoundMixVisual struct {
	mix    int
	result SoundMixResult
	n      int
	err    error
}

func (f *fakeSoundMixVisual) SaveSoundMixResult(_ context.Context, _ string, mixNo int, r SoundMixResult) error {
	f.mix, f.result = mixNo, r
	f.n++
	return f.err
}

func TestSoundMixDispatchQueuesThePlanForVideoAssembly(t *testing.T) {
	c := &captureCommands{}
	uc := NewSoundMixUseCase(&fakeSoundMixVisual{}, c)
	plan := map[string]interface{}{"output": map[string]interface{}{}, "tracks": []interface{}{}}
	if err := uc.Dispatch(context.Background(), "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	if c.n != 1 || c.key != "video_assembly" || c.env.EventType != "mix_audio" || c.env.ProjectID != "p1" ||
		c.env.MessageID == "" || c.env.SagaID == "" {
		t.Fatalf("command = %+v key %q", c.env, c.key)
	}
	if c.env.Payload["mix_no"] != 3 || c.env.Payload["event_type"] != "mix_audio" || c.env.Payload["tracks"] == nil ||
		c.env.Payload["output"] == nil {
		t.Errorf("the plan should travel as given with the mix number, got %+v", c.env.Payload)
	}
	if _, ok := plan["mix_no"]; ok {
		t.Error("the caller's plan should not be changed")
	}
	if err := uc.Dispatch(context.Background(), "p1", 0, plan); !errors.Is(err, ErrInvalidSoundMixRequest) {
		t.Errorf("no mix number should be refused, got %v", err)
	}
	if err := uc.Dispatch(context.Background(), "p1", 1, nil); !errors.Is(err, ErrInvalidSoundMixRequest) {
		t.Errorf("no plan should be refused, got %v", err)
	}
	if c.n != 1 {
		t.Errorf("a refused request should publish nothing, got %d commands", c.n)
	}
}

func TestSoundMixEventsGoBackToVisualService(t *testing.T) {
	v := &fakeSoundMixVisual{}
	uc := NewSoundMixUseCase(v, &captureCommands{})
	measurements := map[string]interface{}{"integrated_lufs": -16.0}
	err := uc.HandleEvent(context.Background(), "p1", EventAudioMixed, map[string]interface{}{
		"mix_no": float64(2), "final_mix_path": "/shared/p1/sound/m.wav", "video_path": "/shared/p1/sound/v.mp4",
		"project_path": "/shared/p1/sound/mix-project/", "voice_stem_path": "/shared/p1/sound/stems/voiceover.wav",
		"bed_stem_path": "/shared/p1/sound/stems/bed.wav", "measurements": measurements,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := SoundMixResult{Status: "ready", FinalMixPath: "/shared/p1/sound/m.wav", VideoPath: "/shared/p1/sound/v.mp4",
		ProjectPath: "/shared/p1/sound/mix-project/", VoiceStemPath: "/shared/p1/sound/stems/voiceover.wav",
		BedStemPath: "/shared/p1/sound/stems/bed.wav", Measurements: measurements}
	if v.mix != 2 || !reflect.DeepEqual(v.result, want) {
		t.Errorf("visual-service got mix %d %+v", v.mix, v.result)
	}
	if err := uc.HandleEvent(context.Background(), "p1", EventAudioMixFailed,
		map[string]interface{}{"mix_no": float64(2), "error_message": "thiếu file nhạc"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v.result, SoundMixResult{Status: "failed", Error: "thiếu file nhạc"}) {
		t.Errorf("a failed mix should carry its reason, got %+v", v.result)
	}
}

func TestSoundMixIncompleteEventsAndUndeliveredCommands(t *testing.T) {
	v := &fakeSoundMixVisual{}
	uc := NewSoundMixUseCase(v, &captureCommands{})
	if err := uc.HandleEvent(context.Background(), "p1", EventAudioMixed, map[string]interface{}{"mix_no": float64(1)}); err == nil {
		t.Error("a ready mix without files should be an error")
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{}, "dead"); !errors.Is(err, ErrInvalidSoundMixRequest) {
		t.Errorf("no mix number should be ErrInvalidSoundMixRequest, got %v", err)
	}
	if v.n != 0 {
		t.Errorf("nothing should reach visual-service, got %d calls", v.n)
	}
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"mix_no": float64(7)}, "dead-letter"); err != nil {
		t.Fatal(err)
	}
	if v.mix != 7 || v.result.Status != "failed" || v.result.Error != "dead-letter" {
		t.Errorf("got mix %d %+v", v.mix, v.result)
	}
	v.err = errors.New("visual-service down")
	if err := uc.FailUndelivered(context.Background(), "p1", map[string]interface{}{"mix_no": 7}, "x"); err == nil {
		t.Error("a visual-service error must surface so the delivery is retried")
	}
}
