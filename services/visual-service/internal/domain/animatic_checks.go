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
	lines := make([]PlacedLine, 0, len(p.Lines))
	for _, l := range p.Lines {
		lines = append(lines, PlacedLine{LineID: l.LineID, ShotID: l.ShotID, StartSeconds: l.StartSeconds, DurationSeconds: l.DurationSeconds})
	}
	overlaps, overruns := voiceTiming(lines, ends)
	for _, o := range overlaps {
		out = append(out, AnimaticCheck{Code: "AR-VOICE-OVERLAP", Level: AnimaticLevelWarn, ShotID: o.line.ShotID,
			Text: fmt.Sprintf("%s · %s bắt đầu %s s, %s còn đọc tới %s s.", o.line.ShotID, o.line.LineID,
				viSeconds(o.line.StartSeconds), o.prev.LineID, viSeconds(o.prev.EndSeconds()))})
	}
	for _, o := range overruns {
		out = append(out, AnimaticCheck{Code: "AR-VOICE-OVERRUN", Level: AnimaticLevelWarn, ShotID: o.line.ShotID,
			Text: fmt.Sprintf("%s · lời đọc tới %s s, shot hết ở %s s.", o.line.ShotID, viSeconds(o.line.EndSeconds()), viSeconds(o.shotEnd))})
	}
	return out
}

// voiceOverlap is a line that starts while prev is still being read.
type voiceOverlap struct {
	line, prev PlacedLine
}

// voiceOverrun is a shot's last line that is read past the shot's end.
type voiceOverrun struct {
	line    PlacedLine
	shotEnd float64
}

// voiceTiming finds, in placed lines, every line that starts more than the
// tolerance before the line before it has been read, and every shot whose
// last line is read more than the tolerance past the shot's end (ends maps a
// shot to its end on the timeline). The animatic and the edit report both.
func voiceTiming(lines []PlacedLine, ends map[string]float64) ([]voiceOverlap, []voiceOverrun) {
	var overlaps []voiceOverlap
	var overruns []voiceOverrun
	for i, l := range lines {
		if i > 0 && l.StartSeconds < lines[i-1].EndSeconds()-animaticVoiceTolerance {
			overlaps = append(overlaps, voiceOverlap{line: l, prev: lines[i-1]})
		}
		last := i == len(lines)-1 || lines[i+1].ShotID != l.ShotID
		if end, ok := ends[l.ShotID]; ok && last && l.EndSeconds() > end+animaticVoiceTolerance {
			overruns = append(overruns, voiceOverrun{line: l, shotEnd: end})
		}
	}
	return overlaps, overruns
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
