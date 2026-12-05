package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Levels of an animatic check: an error blocks the lock, a warning does not.
const (
	AnimaticLevelError = "error"
	AnimaticLevelWarn  = "warning"
)

// Tolerances of the warnings: the animatic's length against its target, and
// how far a line may run past its neighbour or its shot before it is reported.
const (
	animaticDurationTolerance = 0.1
	animaticVoiceTolerance    = 0.05
)

// AnimaticCheck is one finding of the checks.
type AnimaticCheck struct {
	Code    string `json:"code"`
	Level   string `json:"level"`
	IssueID string `json:"issue_id"`
	ShotID  string `json:"shot_id"`
	Text    string `json:"text"`
}

// AnimaticCheckInput is what the checks read: the draft, the versions it pins
// and the latest locked ones, the pinned motion-spec, the build the draft's
// animatic came from, and the voice-over's hash now ("" when not every line
// is ready).
type AnimaticCheckInput struct {
	Doc       AnimaticReview
	Pinned    AnimaticSourceVersions
	Latest    AnimaticSourceVersions
	Motion    MotionSpec
	Build     *AnimaticBuild
	VoiceHash string
}

// AnimaticChecks runs every rule of step 14 with no AI.
func AnimaticChecks(in AnimaticCheckInput) []AnimaticCheck {
	out := []AnimaticCheck{}
	add := func(code, level, issueID, shotID, text string) {
		out = append(out, AnimaticCheck{Code: code, Level: level, IssueID: issueID, ShotID: shotID, Text: text})
	}
	stale := func(in AnimaticInputName, pinned, latest int) {
		if latest > pinned {
			add("AR-INPUT-STALE", AnimaticLevelError, "", "",
				fmt.Sprintf("%s đã có v%d, bước này đang dùng v%d. Bấm “Dùng v%d”.", AnimaticInputFiles[in], latest, pinned, latest))
		}
	}
	stale(AnimaticInputMotionSpec, in.Pinned.MotionSpec, in.Latest.MotionSpec)
	stale(AnimaticInputVisualConcept, in.Pinned.VisualConcept, in.Latest.VisualConcept)

	a := in.Doc.Animatic
	if a == nil {
		add("AR-NO-ANIMATIC", AnimaticLevelError, "", "", "Chưa có animatic. Bấm “Dựng animatic”.")
	} else if in.Build != nil {
		switch {
		case in.Build.InputRefs.MotionSpec != in.Pinned.MotionSpec:
			add("AR-STALE", AnimaticLevelError, "", "",
				fmt.Sprintf("Animatic dựng từ motion-spec v%d, đang có v%d. Dựng lại.", in.Build.InputRefs.MotionSpec, in.Pinned.MotionSpec))
		case in.Build.InputRefs.VoiceHash != in.VoiceHash:
			add("AR-STALE", AnimaticLevelError, "", "", "Giọng tạm đã đổi sau lần dựng. Dựng lại.")
		}
	}

	shots := map[string]bool{}
	for _, s := range in.Motion.Shots {
		shots[s.ShotID] = true
	}
	for _, is := range in.Doc.Issues {
		for _, s := range is.ShotIDs {
			if !shots[s] {
				add("AR-SHOT-REF", AnimaticLevelError, is.IssueID, s,
					fmt.Sprintf("%s trỏ %s không có trong motion-spec v%d.", is.IssueID, s, in.Pinned.MotionSpec))
			}
		}
	}

	open := []AnimaticIssue{}
	for _, is := range in.Doc.Issues {
		if is.Status == IssueOpen {
			open = append(open, is)
		}
	}
	switch {
	case in.Doc.Decision == nil:
		add("AR-DECISION", AnimaticLevelError, "", "", "Chọn “Duyệt tiền kỳ” hoặc “Cần sửa” trước khi chốt.")
	case *in.Doc.Decision == AnimaticApprove:
		for _, is := range open {
			if is.Severity == IssueMajor {
				add("AR-OPEN-MAJOR", AnimaticLevelError, is.IssueID, firstShot(is),
					fmt.Sprintf("%s (major) còn mở: không duyệt được, chỉ chọn “Cần sửa”.", is.IssueID))
			}
		}
	case *in.Doc.Decision == AnimaticRevise && len(open) == 0:
		add("AR-REVISE-EMPTY", AnimaticLevelError, "", "", "Chọn “Cần sửa” thì ghi ít nhất một vấn đề đang mở.")
	}

	if a != nil {
		if diff := math.Abs(a.DurationSeconds - a.TargetDurationSeconds); a.TargetDurationSeconds > 0 && diff >= animaticDurationTolerance {
			add("AR-DURATION", AnimaticLevelWarn, "", "", fmt.Sprintf("Animatic %s s, mục tiêu %s s (lệch %s %%).",
				viSeconds(a.DurationSeconds), viSeconds(a.TargetDurationSeconds), viPercent(diff/a.TargetDurationSeconds*100)))
		}
	}
	if a != nil && in.Build != nil {
		out = append(out, voiceChecks(in.Build.Plan)...)
	}
	return out
}

func firstShot(is AnimaticIssue) string {
	if len(is.ShotIDs) == 0 {
		return ""
	}
	return is.ShotIDs[0]
}

func viPercent(p float64) string {
	return strings.Replace(strconv.FormatFloat(math.Round(p), 'f', -1, 64), ".", ",", 1)
}

// voiceChecks warns when a line starts while the one before is still being
// read, and when a shot's last line runs past the end of the shot.
func voiceChecks(p AnimaticPlan) []AnimaticCheck {
	out := []AnimaticCheck{}
	ends := map[string]float64{}
	for _, s := range p.Shots {
		ends[s.ShotID] = s.StartSeconds + s.DurationSeconds
	}
	for i, l := range p.Lines {
		if i > 0 {
			prev := p.Lines[i-1]
			if l.StartSeconds < prev.EndSeconds()-animaticVoiceTolerance {
				out = append(out, AnimaticCheck{Code: "AR-VOICE-OVERLAP", Level: AnimaticLevelWarn, ShotID: l.ShotID,
					Text: fmt.Sprintf("%s · %s bắt đầu %s s, %s còn đọc tới %s s.", l.ShotID, l.LineID,
						viSeconds(l.StartSeconds), prev.LineID, viSeconds(prev.EndSeconds()))})
			}
		}
		last := i == len(p.Lines)-1 || p.Lines[i+1].ShotID != l.ShotID
		if end, ok := ends[l.ShotID]; ok && last && l.EndSeconds() > end+animaticVoiceTolerance {
			out = append(out, AnimaticCheck{Code: "AR-VOICE-OVERRUN", Level: AnimaticLevelWarn, ShotID: l.ShotID,
				Text: fmt.Sprintf("%s · lời đọc tới %s s, shot hết ở %s s.", l.ShotID, viSeconds(l.EndSeconds()), viSeconds(end))})
		}
	}
	return out
}

// AnimaticErrorCount counts the findings that block the lock.
func AnimaticErrorCount(checks []AnimaticCheck) int {
	n := 0
	for _, c := range checks {
		if c.Level == AnimaticLevelError {
			n++
		}
	}
	return n
}
