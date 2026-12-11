package application

import (
	"strings"
	"testing"

	"visual/internal/domain"
)

func TestAnimaticShotsTextPutsMotionsOnTheAnimaticClockAndKeepsOnlyWhatTheStillShows(t *testing.T) {
	rc := reviewContext{
		storyboard: domain.StoryboardDocument{Shots: []domain.DocumentShot{{
			ShotID: "SH-006", ShotPurpose: "cho thấy dãy số lặp lại", ActionSummary: "bàn tay găng khối đi vào từ mép trái",
		}}},
		motion: domain.MotionSpec{Shots: []domain.MotionShot{{
			ShotID: "SH-006", BeatID: "b2", UnitID: "VP-006", DurationSeconds: 2.4,
			Actions: []domain.MotionAction{
				{TargetAssetID: "AST-HAND", Type: "translate", Description: "bàn tay đặt bản ghi xuống bàn", StartTimeSeconds: 0.2, EndTimeSeconds: 1.25},
				{TargetAssetID: "AST-MACHINE", Part: "gear", Type: "rotate", Description: "bánh răng quay lại", StartTimeSeconds: 1.3, EndTimeSeconds: 2.4},
			},
			TechnicalRisks: []string{"bản ghi giấy chưa có mã tài sản riêng"},
		}}},
		build: domain.AnimaticBuild{Plan: domain.AnimaticPlan{
			Shots: []domain.AnimaticPlanShot{{ShotID: "SH-006", StartSeconds: 4.8, DurationSeconds: 2.4}},
		}},
	}
	got := animaticShotsText(rc)
	for _, want := range []string{
		"SH-006 — beat b2 — VP-006 — 4.8–7.2 (2.4)",
		"mốc chuyển động: translate AST-HAND 5–6.05; rotate AST-MACHINE.gear 6.1–7.2",
		"mục đích: cho thấy dãy số lặp lại",
		"chuyển cảnh ra: hết video",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the shots text should carry %q, got:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"rủi ro", "chưa có mã tài sản", "bàn tay đặt bản ghi", "hành động trong khung", "găng khối", "7.199999"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("the shots text should not carry %q, got:\n%s", unwanted, got)
		}
	}
}

func TestAnimaticReviewMotionLanguageKeepsOnlyTheRulesACutIsJudgedBy(t *testing.T) {
	rc := reviewContext{concept: domain.Document{MotionLanguage: domain.MotionLanguage{
		Principles:           []string{"mỗi khung một chuyển động chính"},
		PreferredTransitions: []string{"đổi nền giấy"},
		Avoid:                []string{"không zoom"},
		CharacterMotion:      "bàn tay là găng khối",
		Examples:             []string{"b4: chìa khoá trượt vào ổ"},
	}}}
	got := animaticVars(rc, "")["motion_language"]
	for _, want := range []string{"nguyên tắc: mỗi khung một chuyển động chính", "chuyển cảnh ưa dùng: đổi nền giấy", "tránh: không zoom"} {
		if !strings.Contains(got, want) {
			t.Errorf("the motion language should carry %q, got:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"chuyển động nhân vật", "găng khối", "ví dụ", "chìa khoá"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("the motion language should not carry %q, got:\n%s", unwanted, got)
		}
	}
}

func TestAnimaticShotsTextNamesAStaticShot(t *testing.T) {
	rc := reviewContext{
		motion: domain.MotionSpec{Shots: []domain.MotionShot{{ShotID: "SH-001", BeatID: "b1", UnitID: "VP-001", DurationSeconds: 3, IsStatic: true}}},
		build:  domain.AnimaticBuild{Plan: domain.AnimaticPlan{Shots: []domain.AnimaticPlanShot{{ShotID: "SH-001", DurationSeconds: 3}}}},
	}
	if got := animaticShotsText(rc); !strings.Contains(got, "mốc chuyển động: shot tĩnh") {
		t.Errorf("a static shot should read as one, got:\n%s", got)
	}
}
