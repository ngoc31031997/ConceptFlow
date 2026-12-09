package config

import (
	"testing"

	"visual/internal/domain"
)

func TestLoad_ShotMeasureThresholds(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTHORING_SERVICE_URL", "http://authoring")
	t.Setenv("LLM_SERVICE_URL", "http://llm")
	cfg, err := Load()
	if err != nil || cfg.ShotMeasure != domain.DefaultMeasureThresholds() {
		t.Fatalf("unset thresholds keep the defaults: %+v %v", cfg, err)
	}
	t.Setenv("SHOT_REVIEW_FREEZE_MIN_SECONDS", "1.5")
	if cfg, err = Load(); err != nil || cfg.ShotMeasure.FreezeMinSeconds != 1.5 || cfg.ShotMeasure.BlackMinSeconds != 0.1 {
		t.Fatalf("one threshold set: %+v %v", cfg, err)
	}
	for _, bad := range []string{"0", "-1", "abc", "NaN", "+Inf"} {
		t.Setenv("SHOT_REVIEW_READ_MIN_SECONDS", bad)
		if _, err := Load(); err == nil {
			t.Errorf("SHOT_REVIEW_READ_MIN_SECONDS=%q must be an error", bad)
		}
	}
}

func TestLoad_RequiresTheDatabase(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("a missing DATABASE_URL must be an error")
	}
}

func TestLoad_RequiresTheServicesItReads(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTHORING_SERVICE_URL", "")
	t.Setenv("LLM_SERVICE_URL", "http://llm")
	if _, err := Load(); err == nil {
		t.Fatal("a missing AUTHORING_SERVICE_URL must be an error")
	}
	t.Setenv("AUTHORING_SERVICE_URL", "http://authoring")
	t.Setenv("LLM_SERVICE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("a missing LLM_SERVICE_URL must be an error")
	}
}

func TestLoad_DefaultsAndOverrides(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTHORING_SERVICE_URL", "http://authoring")
	t.Setenv("LLM_SERVICE_URL", "http://llm")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPPort != "8000" || cfg.DatabaseMaxConns != 10 || cfg.LLMTimeoutSeconds != 0 || cfg.MaxOutputTokens != 128000 || cfg.RenderingURL != "http://rendering:8000" {
		t.Fatalf("defaults %+v", cfg)
	}
	t.Setenv("HTTP_PORT", "9000")
	t.Setenv("DATABASE_MAX_CONNS", "3")
	if cfg, err = Load(); err != nil || cfg.HTTPPort != "9000" || cfg.DatabaseMaxConns != 3 {
		t.Fatalf("overrides %+v err %v", cfg, err)
	}
	t.Setenv("DATABASE_MAX_CONNS", "many")
	if _, err := Load(); err == nil {
		t.Fatal("a non-number DATABASE_MAX_CONNS must be an error")
	}
}

func TestLoad_FinalQCThresholds(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTHORING_SERVICE_URL", "http://authoring")
	t.Setenv("LLM_SERVICE_URL", "http://llm")
	cfg, err := Load()
	if err != nil || cfg.FinalQC != domain.DefaultFinalQCThresholds() {
		t.Fatalf("unset limits keep the defaults: %+v %v", cfg, err)
	}
	t.Setenv("FINAL_QC_LOUDNESS_TARGET_LUFS", "-16")
	t.Setenv("FINAL_QC_TRUE_PEAK_MAX_DBTP", "-2")
	t.Setenv("FINAL_QC_LICENSE_WARN_DAYS", "0")
	if cfg, err = Load(); err != nil || cfg.FinalQC.LoudnessTargetLUFS != -16 || cfg.FinalQC.TruePeakMaxDBTP != -2 || cfg.FinalQC.LicenseWarnDays != 0 {
		t.Fatalf("negative levels and 0 warning days are read: %+v %v", cfg, err)
	}
	for key, bad := range map[string]string{"FINAL_QC_LOUDNESS_TOLERANCE_LU": "0", "FINAL_QC_TRUE_PEAK_MAX_DBTP": "1",
		"FINAL_QC_BLACK_MIN_SECONDS": "NaN", "FINAL_QC_BLACK_PIXEL_THRESHOLD": "2", "FINAL_QC_LICENSE_WARN_DAYS": "-1",
		"FINAL_QC_AV_OFFSET_TOLERANCE_SECONDS": "abc"} {
		t.Setenv(key, bad)
		if _, err := Load(); err == nil {
			t.Errorf("%s=%q must be an error", key, bad)
		}
		t.Setenv(key, "")
	}
}
