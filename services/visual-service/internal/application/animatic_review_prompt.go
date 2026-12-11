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
// was written from. Every second is absolute in the animatic and rounded to
// the millisecond, in the shots, their motion marks and the lines alike, so the
// AI compares them directly. The animatic plays still storyboard frames, so a
// shot carries what its still shows and must say: its purpose, the frame's
// layout, the seconds its planned motions run and its transition out; the
// motion language carries only the rules a cut is judged by. The frame's
// action write-up, the motion descriptions, the technical risks and the
// motion language's character notes and examples are left out: they guide
// animation and production, not how the animatic reads, and they would push
// a full video's prompt past what one AI turn takes in.

// animaticVars fills every variable of the prompt.
func animaticVars(rc reviewContext, note string) map[string]string {
	return map[string]string{
		"motion_language": linesOrNone(motionLanguageRuleLines(rc.concept.MotionLanguage)),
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
			animaticSeconds(span.StartSeconds), animaticSeconds(span.StartSeconds+span.DurationSeconds), animaticSeconds(s.DurationSeconds))}
		if sb, ok := storyboardShot(rc.storyboard, s.ShotID); ok {
			lines = append(lines, "mục đích: "+orNone(sb.ShotPurpose))
			if c := compositionText(sb.Composition); c != "" {
				lines = append(lines, "khung: "+c)
			}
		}
		lines = append(lines, "mốc chuyển động: "+animaticMotionMarks(s, span.StartSeconds))
		if s.TransitionOut == nil {
			lines = append(lines, "chuyển cảnh ra: hết video")
		} else {
			lines = append(lines, fmt.Sprintf("chuyển cảnh ra: %s %s", s.TransitionOut.Type, animaticSeconds(s.TransitionOut.DurationSeconds)))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return blocksOrNone(blocks)
}

// animaticMotionMarks lists each motion of the shot as its type, its target
// and the seconds it runs, moved from the shot's own clock onto the
// animatic's by the shot's start.
func animaticMotionMarks(s domain.MotionShot, shotStart float64) string {
	if s.IsStatic || len(s.Actions) == 0 {
		return "shot tĩnh"
	}
	parts := make([]string, 0, len(s.Actions))
	for _, a := range s.Actions {
		target := a.TargetAssetID
		if a.Part != "" {
			target += "." + a.Part
		}
		parts = append(parts, fmt.Sprintf("%s %s %s–%s", a.Type, target,
			animaticSeconds(shotStart+a.StartTimeSeconds), animaticSeconds(shotStart+a.EndTimeSeconds)))
	}
	return strings.Join(parts, "; ")
}

func animaticLinesText(rc reviewContext) string {
	var out []string
	for _, l := range rc.build.Plan.Lines {
		out = append(out, fmt.Sprintf("%s — %s–%s — %s — %s", l.LineID,
			animaticSeconds(l.StartSeconds), animaticSeconds(l.EndSeconds()), l.ShotID, orNone(rc.lines[l.LineID])))
	}
	return linesOrNone(out)
}

// animaticSeconds writes a second rounded to the millisecond, so a sum such as
// 4.8+2.4 reads 7.2 and not 7.199999999999999.
func animaticSeconds(v float64) string { return motionSeconds(math.Round(v*1000) / 1000) }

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
