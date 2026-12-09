package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"orchestrator/internal/domain"
)

// Command and events of a sound mix, which belongs to no saga.
const (
	CommandMixAudio     = "mix_audio"
	EventAudioMixed     = "audio_mixed"
	EventAudioMixFailed = "audio_mix_failed"
	soundMixRoutingKey  = "video_assembly"
	soundMixUndelivered = "video-assembly không mix được âm thanh"
	soundMixReady       = "ready"
	soundMixFailed      = "failed"
)

// ErrInvalidSoundMixRequest is a dispatch with no mix number or no plan, or a
// message that does not say which mix it belongs to.
var ErrInvalidSoundMixRequest = errors.New("yêu cầu mix âm thanh không hợp lệ")

// IsSoundMixEvent reports whether eventType answers a mix_audio command.
func IsSoundMixEvent(eventType string) bool {
	return eventType == EventAudioMixed || eventType == EventAudioMixFailed
}

// SoundMixResult is what video-assembly made of one mix, as visual-service
// records it. Paths are absolute. Measurements travel as video-assembly sent
// them; a value it could not measure is absent.
type SoundMixResult struct {
	Status        string                 `json:"status"`
	FinalMixPath  string                 `json:"final_mix_path"`
	VideoPath     string                 `json:"video_path"`
	ProjectPath   string                 `json:"project_path"`
	VoiceStemPath string                 `json:"voice_stem_path"`
	BedStemPath   string                 `json:"bed_stem_path"`
	Measurements  map[string]interface{} `json:"measurements"`
	Error         string                 `json:"error"`
}

// SoundMixVisualPort hands the outcome of a mix back to visual-service, the
// owner of step 19.
type SoundMixVisualPort interface {
	SaveSoundMixResult(ctx context.Context, projectID string, mixNo int, result SoundMixResult) error
}

// SoundMixUseCase relays a sound mix from visual-service to video-assembly
// outside any saga and hands the answer back. See ADR-0066.
type SoundMixUseCase struct {
	visual   SoundMixVisualPort
	commands domain.CommandPublisherPort
	now      func() time.Time
}

// NewSoundMixUseCase wires the use case. commands is the Outbox-backed publisher.
func NewSoundMixUseCase(visual SoundMixVisualPort, commands domain.CommandPublisherPort) *SoundMixUseCase {
	return &SoundMixUseCase{visual: visual, commands: commands, now: time.Now}
}

// Dispatch queues the mix_audio command of mix mixNo with the plan
// visual-service computed; video-assembly follows the plan as given.
func (uc *SoundMixUseCase) Dispatch(ctx context.Context, projectID string, mixNo int, plan map[string]interface{}) error {
	if mixNo < 1 || len(plan) == 0 {
		return ErrInvalidSoundMixRequest
	}
	payload := make(map[string]interface{}, len(plan)+2)
	for k, v := range plan {
		payload[k] = v
	}
	payload["event_type"], payload["mix_no"] = CommandMixAudio, mixNo
	id := newUUID()
	if err := uc.commands.PublishCommand(ctx, soundMixRoutingKey, domain.Envelope{
		MessageID: id,
		SagaID:    id,
		ProjectID: projectID,
		EventType: CommandMixAudio,
		Payload:   payload,
		Timestamp: uc.now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		return fmt.Errorf("publish mix_audio: %w", err)
	}
	return nil
}

// HandleEvent hands video-assembly's answer for one mix to visual-service. A
// mixed answer needs all five paths; missing measurements are passed on, since
// visual-service's checks report them.
func (uc *SoundMixUseCase) HandleEvent(ctx context.Context, projectID, eventType string, payload map[string]interface{}) error {
	mixNo, err := mixNoOf(payload)
	if err != nil {
		return fmt.Errorf("event %s: %w", eventType, err)
	}
	if eventType == EventAudioMixFailed {
		reason, _ := payload["error_message"].(string)
		if reason == "" {
			reason = soundMixUndelivered
		}
		return uc.visual.SaveSoundMixResult(ctx, projectID, mixNo, SoundMixResult{Status: soundMixFailed, Error: reason})
	}
	r := SoundMixResult{Status: soundMixReady}
	r.FinalMixPath, _ = payload["final_mix_path"].(string)
	r.VideoPath, _ = payload["video_path"].(string)
	r.ProjectPath, _ = payload["project_path"].(string)
	r.VoiceStemPath, _ = payload["voice_stem_path"].(string)
	r.BedStemPath, _ = payload["bed_stem_path"].(string)
	r.Measurements, _ = payload["measurements"].(map[string]interface{})
	if r.FinalMixPath == "" || r.VideoPath == "" || r.ProjectPath == "" || r.VoiceStemPath == "" || r.BedStemPath == "" {
		return fmt.Errorf("event %s: thiếu đường dẫn file", eventType)
	}
	return uc.visual.SaveSoundMixResult(ctx, projectID, mixNo, r)
}

// FailUndelivered marks the mix failed when its command or answer could not be
// handled: dead-lettered, or the answer kept failing.
func (uc *SoundMixUseCase) FailUndelivered(ctx context.Context, projectID string, payload map[string]interface{}, reason string) error {
	mixNo, err := mixNoOf(payload)
	if err != nil {
		return err
	}
	return uc.visual.SaveSoundMixResult(ctx, projectID, mixNo, SoundMixResult{Status: soundMixFailed, Error: reason})
}

// mixNoOf reads mix_no, a positive whole number, from a command or event payload.
func mixNoOf(payload map[string]interface{}) (int, error) {
	switch v := payload["mix_no"].(type) {
	case float64:
		if v >= 1 && v == float64(int(v)) {
			return int(v), nil
		}
	case int:
		if v >= 1 {
			return v, nil
		}
	}
	return 0, fmt.Errorf("%w: thiếu mix_no", ErrInvalidSoundMixRequest)
}
