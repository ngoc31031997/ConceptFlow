// Package config reads visual-service's settings from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"

	"visual/internal/domain"
)

// Config is visual-service's runtime configuration.
type Config struct {
	DatabaseURL      string
	DatabaseMaxConns int32
	HTTPPort         string
	// AuthoringServiceURL is where the locked script is read.
	AuthoringServiceURL string
	// LLMServiceURL is where the model calls, prompts and models are.
	LLMServiceURL string
	// LLMTimeoutSeconds bounds a model call; 0 waits as long as llm-service.
	LLMTimeoutSeconds int
	// MaxOutputTokens caps the answer of a model call.
	MaxOutputTokens int
	// RenderingURL is where the fonts rendering draws text in are listed.
	RenderingURL string
	// RunCancelWaitSeconds bounds how long a cancel waits for a stopped AI
	// command to let go of its parts.
	RunCancelWaitSeconds int
	// OrchestratorURL is where an animatic build is handed over to be relayed to video-assembly.
	OrchestratorURL string
	// ShotMeasure are the limits of the shot measurement rules of step 17
	// (SHOT_REVIEW_TIMING_TOLERANCE_FRAMES, SHOT_REVIEW_BLACK_MIN_SECONDS,
	// SHOT_REVIEW_FREEZE_MIN_SECONDS, SHOT_REVIEW_READ_MIN_SECONDS,
	// SHOT_REVIEW_READ_WORDS_PER_SECOND); unset ones keep the proposed defaults.
	ShotMeasure domain.MeasureThresholds
	// SoundMix are the limits of the measurement and licence rules of step 19
	// (SOUND_MIX_CLARITY_ERROR_LU, SOUND_MIX_CLARITY_WARN_LU,
	// SOUND_MIX_LOUDNESS_TOLERANCE_LU, SOUND_MIX_AV_OFFSET_TOLERANCE_SECONDS,
	// SOUND_MIX_LICENSE_WARN_DAYS, SOUND_MIX_MAX_TRACKS); unset ones keep the
	// proposed defaults.
	SoundMix domain.SoundThresholds
	// FinalQC are the limits of the machine items of step 20
	// (FINAL_QC_LOUDNESS_TARGET_LUFS, FINAL_QC_LOUDNESS_TOLERANCE_LU,
	// FINAL_QC_TRUE_PEAK_MAX_DBTP, FINAL_QC_BLACK_MIN_SECONDS,
	// FINAL_QC_BLACK_PIXEL_THRESHOLD, FINAL_QC_BLACK_PICTURE_THRESHOLD,
	// FINAL_QC_AV_OFFSET_TOLERANCE_SECONDS, FINAL_QC_LICENSE_WARN_DAYS); unset
	// ones keep the proposed defaults.
	FinalQC domain.FinalQCThresholds
	// Delivery are the limits of the step 21 checks and thumbnail
	// (DELIVERY_TITLE_MAX_CHARS, DELIVERY_DESCRIPTION_MAX_CHARS,
	// DELIVERY_TAGS_MAX_CHARS, DELIVERY_CREDITS_MAX_EXTRA_LINES,
	// DELIVERY_SRT_LINE_CHARS, DELIVERY_SRT_MAX_CPS, DELIVERY_THUMBNAIL_WIDTH,
	// DELIVERY_THUMBNAIL_HEIGHT, DELIVERY_THUMBNAIL_MAX_BYTES,
	// DELIVERY_LICENSE_WARN_DAYS); unset ones keep the proposed defaults.
	Delivery domain.DeliveryLimits
}

// Load reads the configuration; DATABASE_URL, AUTHORING_SERVICE_URL and
// LLM_SERVICE_URL are required.
func Load() (*Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	authoringURL := os.Getenv("AUTHORING_SERVICE_URL")
	if authoringURL == "" {
		return nil, fmt.Errorf("AUTHORING_SERVICE_URL is required")
	}
	llmURL := os.Getenv("LLM_SERVICE_URL")
	if llmURL == "" {
		return nil, fmt.Errorf("LLM_SERVICE_URL is required")
	}
	renderingURL := os.Getenv("RENDERING_URL")
	if renderingURL == "" {
		renderingURL = "http://rendering:8000"
	}
	orchestratorURL := os.Getenv("ORCHESTRATOR_URL")
	if orchestratorURL == "" {
		orchestratorURL = "http://orchestrator:8000"
	}
	maxTokens, err := intEnvOrDefault("MAX_OUTPUT_TOKENS", 128000)
	if err != nil {
		return nil, err
	}
	llmTimeout := 0
	if v := os.Getenv("LLM_TIMEOUT_SECONDS"); v != "" {
		if llmTimeout, err = strconv.Atoi(v); err != nil || llmTimeout < 0 {
			return nil, fmt.Errorf("LLM_TIMEOUT_SECONDS must be a non-negative integer, got %q", v)
		}
	}
	cancelWait, err := intEnvOrDefault("RUN_CANCEL_WAIT_SECONDS", 10)
	if err != nil {
		return nil, err
	}
	maxConns, err := intEnvOrDefault("DATABASE_MAX_CONNS", 10)
	if err != nil {
		return nil, err
	}
	shotMeasure, err := shotMeasureThresholds()
	if err != nil {
		return nil, err
	}
	soundMix, err := soundMixThresholds()
	if err != nil {
		return nil, err
	}
	finalQC, err := finalQCThresholds()
	if err != nil {
		return nil, err
	}
	delivery, err := deliveryLimits()
	if err != nil {
		return nil, err
	}
	httpPort := os.Getenv("HTTP_PORT")
	if httpPort == "" {
		httpPort = "8000"
	}
	return &Config{
		DatabaseURL: databaseURL, DatabaseMaxConns: int32(maxConns), HTTPPort: httpPort,
		AuthoringServiceURL: authoringURL, LLMServiceURL: llmURL, LLMTimeoutSeconds: llmTimeout,
		MaxOutputTokens: maxTokens, RenderingURL: renderingURL, RunCancelWaitSeconds: cancelWait,
		OrchestratorURL: orchestratorURL, ShotMeasure: shotMeasure, SoundMix: soundMix,
		FinalQC: finalQC, Delivery: delivery,
	}, nil
}

// shotMeasureThresholds reads the limits of the shot measurement rules over
// their defaults.
func shotMeasureThresholds() (domain.MeasureThresholds, error) {
	t := domain.DefaultMeasureThresholds()
	for _, f := range []struct {
		key    string
		target *float64
	}{
		{"SHOT_REVIEW_TIMING_TOLERANCE_FRAMES", &t.TimingToleranceFrames},
		{"SHOT_REVIEW_BLACK_MIN_SECONDS", &t.BlackMinSeconds},
		{"SHOT_REVIEW_FREEZE_MIN_SECONDS", &t.FreezeMinSeconds},
		{"SHOT_REVIEW_READ_MIN_SECONDS", &t.ReadMinSeconds},
		{"SHOT_REVIEW_READ_WORDS_PER_SECOND", &t.ReadWordsPerSecond},
	} {
		v := os.Getenv(f.key)
		if v == "" {
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || !(n > 0) {
			return t, fmt.Errorf("%s must be a positive number, got %q", f.key, v)
		}
		*f.target = n
	}
	return t, t.Validate()
}

// soundMixThresholds reads the limits of the step 19 rules over their defaults.
func soundMixThresholds() (domain.SoundThresholds, error) {
	t := domain.DefaultSoundThresholds()
	for _, f := range []struct {
		key    string
		target *float64
	}{
		{"SOUND_MIX_CLARITY_ERROR_LU", &t.ClarityErrorLU},
		{"SOUND_MIX_CLARITY_WARN_LU", &t.ClarityWarnLU},
		{"SOUND_MIX_LOUDNESS_TOLERANCE_LU", &t.LoudnessToleranceLU},
		{"SOUND_MIX_AV_OFFSET_TOLERANCE_SECONDS", &t.AVOffsetToleranceSeconds},
	} {
		v := os.Getenv(f.key)
		if v == "" {
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || !(n > 0) {
			return t, fmt.Errorf("%s must be a positive number, got %q", f.key, v)
		}
		*f.target = n
	}
	var err error
	if t.LicenseWarnDays, err = intEnvOrDefault("SOUND_MIX_LICENSE_WARN_DAYS", t.LicenseWarnDays); err != nil {
		return t, err
	}
	if t.MaxTracks, err = intEnvOrDefault("SOUND_MIX_MAX_TRACKS", t.MaxTracks); err != nil {
		return t, err
	}
	return t, t.Validate()
}

// finalQCThresholds reads the limits of the step 20 machine items over their
// defaults. The loudness target and the true peak ceiling are negative; the
// licence warning may be 0 days.
func finalQCThresholds() (domain.FinalQCThresholds, error) {
	t := domain.DefaultFinalQCThresholds()
	for _, f := range []struct {
		key    string
		target *float64
	}{
		{"FINAL_QC_LOUDNESS_TARGET_LUFS", &t.LoudnessTargetLUFS},
		{"FINAL_QC_LOUDNESS_TOLERANCE_LU", &t.LoudnessToleranceLU},
		{"FINAL_QC_TRUE_PEAK_MAX_DBTP", &t.TruePeakMaxDBTP},
		{"FINAL_QC_BLACK_MIN_SECONDS", &t.BlackMinSeconds},
		{"FINAL_QC_BLACK_PIXEL_THRESHOLD", &t.BlackPixelThreshold},
		{"FINAL_QC_BLACK_PICTURE_THRESHOLD", &t.BlackPictureThreshold},
		{"FINAL_QC_AV_OFFSET_TOLERANCE_SECONDS", &t.AVOffsetToleranceSeconds},
	} {
		v := os.Getenv(f.key)
		if v == "" {
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return t, fmt.Errorf("%s must be a number, got %q", f.key, v)
		}
		*f.target = n
	}
	if v := os.Getenv("FINAL_QC_LICENSE_WARN_DAYS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return t, fmt.Errorf("FINAL_QC_LICENSE_WARN_DAYS must be a whole number, got %q", v)
		}
		t.LicenseWarnDays = n
	}
	return t, t.Validate()
}

// deliveryLimits reads the limits of the step 21 checks over their defaults.
// The extra credit lines and the licence warning may be 0.
func deliveryLimits() (domain.DeliveryLimits, error) {
	l := domain.DefaultDeliveryLimits()
	for _, f := range []struct {
		key    string
		target *int
	}{
		{"DELIVERY_TITLE_MAX_CHARS", &l.TitleMaxChars},
		{"DELIVERY_DESCRIPTION_MAX_CHARS", &l.DescriptionMaxChars},
		{"DELIVERY_TAGS_MAX_CHARS", &l.TagsMaxChars},
		{"DELIVERY_CREDITS_MAX_EXTRA_LINES", &l.CreditsMaxExtraLines},
		{"DELIVERY_SRT_LINE_CHARS", &l.SRTLineChars},
		{"DELIVERY_THUMBNAIL_WIDTH", &l.ThumbnailWidth},
		{"DELIVERY_THUMBNAIL_HEIGHT", &l.ThumbnailHeight},
		{"DELIVERY_LICENSE_WARN_DAYS", &l.LicenseWarnDays},
	} {
		if v := os.Getenv(f.key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return l, fmt.Errorf("%s must be a whole number, got %q", f.key, v)
			}
			*f.target = n
		}
	}
	if v := os.Getenv("DELIVERY_THUMBNAIL_MAX_BYTES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return l, fmt.Errorf("DELIVERY_THUMBNAIL_MAX_BYTES must be a whole number, got %q", v)
		}
		l.ThumbnailMaxBytes = n
	}
	if v := os.Getenv("DELIVERY_SRT_MAX_CPS"); v != "" {
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return l, fmt.Errorf("DELIVERY_SRT_MAX_CPS must be a number, got %q", v)
		}
		l.SRTMaxCPS = n
	}
	return l, l.Validate()
}

func intEnvOrDefault(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, v)
	}
	return n, nil
}
