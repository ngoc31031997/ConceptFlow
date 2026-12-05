package application

import (
	"fmt"
	"math"
	"strings"

	"visual/internal/domain"
)

// The variables of the animatic_review prompt: a second-by-second transcript
// of the draft's animatic (what is on screen and which line is heard when),
// built from the build's plan, the pinned motion-spec and the storyboard it
// was written from. Seconds are absolute in the animatic and written as JSON
// numbers, the same in the shots and the lines, so the AI compares them directly.

// animaticVars fills every variable of the prompt.
func animaticVars(rc reviewContext, note string) map[string]string {
	return map[string]string{
		"motion_language": motionLanguageLines(rc.concept.MotionLanguage),
		"pace":            animaticPaceText(rc.concept.MotionLanguage),
		"timing":          animaticTimingText(rc.rec.Doc.Animatic),
		"shots":           animaticShotsText(rc),
		"lines":           animaticLinesText(rc),
		"issues":          animaticIssuesText(rc.rec.Doc.Issues),
		"note":            orNone(note),
	}
}

func animaticPaceText(m domain.MotionLanguage) string {
	var out []string
	for _, p := range m.Pace {
		if strings.TrimSpace(p.Pace) == "" {
			continue
		}
		out = append(out, "beat "+strings.Join(p.BeatKeys, ", ")+" — "+p.Pace)
	}
	return linesOrNone(out)
}

func animaticTimingText(a *domain.AnimaticInfo) string {
	if a == nil {
		return none
	}
	return fmt.Sprintf("thời lượng animatic %s · mục tiêu %s", motionSeconds(a.DurationSeconds), motionSeconds(a.TargetDurationSeconds))
}

func storyboardShot(sb domain.StoryboardDocument, id string) (domain.DocumentShot, bool) {
	for _, s := range sb.Shots {
		if s.ShotID == id {
			return s, true
		}
	}
	return domain.DocumentShot{}, false
}

func animaticShotsText(rc reviewContext) string {
	spans := map[string]domain.AnimaticPlanShot{}
	for _, s := range rc.build.Plan.Shots {
		spans[s.ShotID] = s
	}
	var blocks []string
	for _, s := range rc.motion.Shots {
		span := spans[s.ShotID]
		lines := []string{fmt.Sprintf("%s — beat %s — %s — %s–%s (%s)", s.ShotID, s.BeatID, s.UnitID,
			motionSeconds(span.StartSeconds), motionSeconds(span.StartSeconds+span.DurationSeconds), motionSeconds(s.DurationSeconds))}
		if sb, ok := storyboardShot(rc.storyboard, s.ShotID); ok {
			lines = append(lines, "mục đích: "+orNone(sb.ShotPurpose))
			if c := compositionText(sb.Composition); c != "" {
				lines = append(lines, "khung: "+c)
			}
			lines = append(lines, "hành động trong khung: "+orNone(sb.ActionSummary))
		}
		lines = append(lines, "chuyển động: "+animaticMotionText(s))
		if s.TransitionOut == nil {
			lines = append(lines, "chuyển cảnh ra: hết video")
		} else {
			lines = append(lines, fmt.Sprintf("chuyển cảnh ra: %s %s", s.TransitionOut.Type, motionSeconds(s.TransitionOut.DurationSeconds)))
		}
		if len(s.TechnicalRisks) > 0 {
			lines = append(lines, "rủi ro đã ghi: "+strings.Join(s.TechnicalRisks, "; "))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return blocksOrNone(blocks)
}

func animaticMotionText(s domain.MotionShot) string {
	if s.IsStatic || len(s.Actions) == 0 {
		return "shot tĩnh"
	}
	parts := make([]string, 0, len(s.Actions))
	for _, a := range s.Actions {
		target := a.TargetAssetID
		if a.Part != "" {
			target += "." + a.Part
		}
		parts = append(parts, fmt.Sprintf("%s %s %s–%s: %s", a.Type, target,
			motionSeconds(a.StartTimeSeconds), motionSeconds(a.EndTimeSeconds), a.Description))
	}
	return strings.Join(parts, "; ")
}

func animaticLinesText(rc reviewContext) string {
	var out []string
	for _, l := range rc.build.Plan.Lines {
		out = append(out, fmt.Sprintf("%s — %s–%s — %s — %s", l.LineID,
			motionSeconds(l.StartSeconds), motionSeconds(round3s(l.EndSeconds())), l.ShotID, orNone(rc.lines[l.LineID])))
	}
	return linesOrNone(out)
}

func round3s(v float64) float64 { return math.Round(v*1000) / 1000 }

func animaticIssuesText(issues []domain.AnimaticIssue) string {
	var out []string
	for _, is := range issues {
		status := "mở"
		if is.Status == domain.IssueResolved {
			status = "đã xử lý"
		}
		out = append(out, fmt.Sprintf("%s — %s — %s — %s — %s — %s → %s", is.IssueID, is.Severity, is.Category,
			strings.Join(is.ShotIDs, ", "), status, is.Description, orNone(is.RecommendedAction)))
	}
	return linesOrNone(out)
}
