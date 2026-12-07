package domain

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Rules of the shot measurement (RV-M-*): each compares what rendering
// measured of a shot's mp4 with the shot's timeline, its motion-spec actions,
// the render settings and the storyboard labels. None judges how the shot
// looks. See ADR-0064.
const (
	RVMNoVideo      = "RV-M-NO-VIDEO"
	RVMDuration     = "RV-M-DURATION"
	RVMFormat       = "RV-M-FORMAT"
	RVMAudio        = "RV-M-AUDIO"
	RVMBlack        = "RV-M-BLACK"
	RVMFreeze       = "RV-M-FREEZE"
	RVMActionTiming = "RV-M-ACTION-TIMING"
	RVMTextTime     = "RV-M-TEXT-TIME"
)

// measureRuleActions is the fix sentence of each rule's issue; the Creator
// may rewrite it like any issue.
var measureRuleActions = map[string]string{
	RVMNoVideo:      "Render lại shot ở bước 16.",
	RVMDuration:     "Kiểm thời lượng shot trong timeline ở bước 16 rồi render lại.",
	RVMFormat:       "Kiểm cài đặt render của dự án rồi render lại shot ở bước 16.",
	RVMAudio:        "Render lại shot ở bước 16 không kèm tiếng.",
	RVMBlack:        "Xem đoạn đen trong video; sửa độ mờ hoặc vị trí trong timeline ở bước 16 rồi render lại.",
	RVMFreeze:       "Kiểm tham số của action trong timeline ở bước 16 rồi render lại.",
	RVMActionTiming: "Sửa thời gian action trong timeline ở bước 16 cho khớp motion-spec rồi render lại.",
	RVMTextTime:     "Cho tài sản mang nhãn hiện lâu hơn trong timeline ở bước 16, hoặc rút gọn chữ ở bước 11.",
}

// fpsTolerance is how far a measured frame rate may be from the set one and
// still count as equal (ffprobe gives 60/1 as 60.0, 30000/1001 as 29.97).
const fpsTolerance = 0.01

// timeEpsilon absorbs the rounding of measured seconds (3 decimals).
const timeEpsilon = 1e-6

// MeasureThresholds are the limits of the measurement rules. They are
// proposals not yet checked on real renders and live in the service's
// configuration; changing them does not change the document's shape.
type MeasureThresholds struct {
	// TimingToleranceFrames is how many frames a duration or an action may be off.
	TimingToleranceFrames float64
	// BlackMinSeconds is the shortest black stretch that is reported.
	BlackMinSeconds float64
	// FreezeMinSeconds is the shortest still stretch that is reported.
	FreezeMinSeconds float64
	// ReadMinSeconds is the least time any label must show.
	ReadMinSeconds float64
	// ReadWordsPerSecond is the reading speed a label's time is computed from.
	ReadWordsPerSecond float64
}

// DefaultMeasureThresholds are the proposed limits: one frame, 0.1 s of black,
// 1.0 s still, and max(1.5 s; words ÷ 3) to read a label.
func DefaultMeasureThresholds() MeasureThresholds {
	return MeasureThresholds{TimingToleranceFrames: 1, BlackMinSeconds: 0.1, FreezeMinSeconds: 1.0, ReadMinSeconds: 1.5, ReadWordsPerSecond: 3}
}

// Validate checks every limit is a positive number.
func (t MeasureThresholds) Validate() error {
	for name, v := range map[string]float64{"timing_tolerance_frames": t.TimingToleranceFrames, "black_min_seconds": t.BlackMinSeconds,
		"freeze_min_seconds": t.FreezeMinSeconds, "read_min_seconds": t.ReadMinSeconds, "read_words_per_second": t.ReadWordsPerSecond} {
		if !(v > 0) || math.IsInf(v, 0) {
			return fmt.Errorf("ngưỡng đo %s phải là số dương, đang là %v", name, v)
		}
	}
	return nil
}

// ShotMeasureContext is what the rules compare a measurement with: the shot
// of the pinned animation-production (its timeline and length), its
// motion-spec shot, its storyboard labels and the render settings.
type ShotMeasureContext struct {
	Shot           AnimationShot
	Motion         MotionShot
	Labels         []ShotLabel
	RenderSettings RenderSettings
}

// measureRuleSeverities is the severity of the issue each rule raises.
var measureRuleSeverities = map[string]string{
	RVMNoVideo:      ShotIssueCritical,
	RVMDuration:     ShotIssueMajor,
	RVMFormat:       ShotIssueMajor,
	RVMAudio:        ShotIssueMinor,
	RVMBlack:        ShotIssueMajor,
	RVMFreeze:       ShotIssueMajor,
	RVMActionTiming: ShotIssueMajor,
	RVMTextTime:     ShotIssueMinor,
}

// MeasureRulesText lists every RV-M-* rule with the severity of its issue,
// what it compares and its limit under th, one rule per line. The AI review
// reads it, so it names the same limits the rules apply.
func MeasureRulesText(th MeasureThresholds) string {
	n := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	frames := n(th.TimingToleranceFrames)
	rows := []struct{ rule, compares, limit string }{
		{RVMNoVideo, "file có hình", "phải có hình"},
		{RVMDuration, "thời lượng đo với thời lượng ở motion-spec", "lệch ≤ " + frames + " khung hình (theo fps cài đặt)"},
		{RVMFormat, "kích thước và fps với cài đặt render", "bằng nhau"},
		{RVMAudio, "file có tiếng", "không được có tiếng"},
		{RVMBlack, "đoạn đen", "không đoạn đen ≥ " + n(th.BlackMinSeconds) + " s"},
		{RVMFreeze, "đoạn đứng yên với khoảng chạy của các track", "không đoạn đứng yên ≥ " + n(th.FreezeMinSeconds) +
			" s chồng lên khoảng chạy của một track (đoạn ngoài mọi track không báo); shot tĩnh bỏ luật"},
		{RVMActionTiming, "đầu và cuối mỗi track với action cùng mã ở motion-spec; cuối track với cuối file",
			"lệch ≤ " + frames + " khung hình; track không kết thúc sau cuối file"},
		{RVMTextTime, "thời gian mỗi nhãn hiện (suy từ timeline)",
			"≥ max(" + n(th.ReadMinSeconds) + " s; số từ ÷ " + n(th.ReadWordsPerSecond) + " từ/giây)"},
	}
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("%s — %s — %s — %s", r.rule, measureRuleSeverities[r.rule], r.compares, r.limit))
	}
	return strings.Join(lines, "\n")
}

// MeasureFindings applies every RV-M-* rule to a measurement. A rule broken in
// several places gives one finding listing each place. With no video stream
// only the stream rules apply: the other numbers mean nothing then.
func MeasureFindings(c ShotMeasureContext, m ShotMeasure, th MeasureThresholds) []MeasureFinding {
	out := []MeasureFinding{}
	shot := c.Shot.ShotID
	add := func(rule string, parts []string) {
		if len(parts) == 0 {
			return
		}
		out = append(out, MeasureFinding{Rule: rule, Severity: measureRuleSeverities[rule], Issue: shot + ": " + strings.Join(parts, "; ") + ".",
			Action: measureRuleActions[rule]})
	}
	if !m.HasVideo {
		add(RVMNoVideo, []string{"file không có hình"})
	}
	if m.HasAudio {
		add(RVMAudio, []string{"mp4 có tiếng, shot không được có tiếng"})
	}
	if !m.HasVideo {
		return out
	}
	fps := float64(c.RenderSettings.FPS)
	if fps <= 0 {
		fps = m.FPS
	}
	tol := 0.0
	if fps > 0 {
		tol = th.TimingToleranceFrames / fps
	}
	if math.Abs(m.DurationSeconds-c.Motion.DurationSeconds) > tol+timeEpsilon {
		add(RVMDuration, []string{fmt.Sprintf("mp4 dài %s s, lịch %s s", viNumber(m.DurationSeconds), viNumber(c.Motion.DurationSeconds))})
	}
	rs := c.RenderSettings
	if m.Width != rs.Width || m.Height != rs.Height || math.Abs(m.FPS-float64(rs.FPS)) > fpsTolerance {
		add(RVMFormat, []string{fmt.Sprintf("mp4 %d×%d %s fps, cài đặt %d×%d %d fps", m.Width, m.Height, viNumber(m.FPS), rs.Width, rs.Height, rs.FPS)})
	}
	add(RVMBlack, blackParts(m, th))
	if !c.Shot.IsStatic {
		add(RVMFreeze, freezeParts(c, m, th))
	}
	add(RVMActionTiming, timingParts(c, m, tol))
	add(RVMTextTime, textTimeParts(c, m, th))
	return out
}

func segmentText(s TimeSegment) string { return viNumber(s.Start) + "–" + viNumber(s.End) + " s" }

// blackParts lists each black stretch at least BlackMinSeconds long.
func blackParts(m ShotMeasure, th MeasureThresholds) []string {
	out := []string{}
	for _, s := range m.BlackSegments {
		if s.Length()+timeEpsilon >= th.BlackMinSeconds {
			out = append(out, "khung đen "+segmentText(s))
		}
	}
	return out
}

// freezeParts lists each still stretch at least FreezeMinSeconds long that
// overlaps the running time of a track; a still stretch while nothing is
// scheduled to move is how the shot is meant to look.
func freezeParts(c ShotMeasureContext, m ShotMeasure, th MeasureThresholds) []string {
	out := []string{}
	for _, s := range m.FreezeSegments {
		if s.Length()+timeEpsilon < th.FreezeMinSeconds {
			continue
		}
		acts := []string{}
		for _, tr := range c.Shot.Timeline.Tracks {
			if tr.EndTimeSeconds-tr.StartTimeSeconds <= timeEpsilon {
				continue
			}
			if s.Start < tr.EndTimeSeconds-timeEpsilon && s.End > tr.StartTimeSeconds+timeEpsilon {
				acts = append(acts, tr.ActionID)
			}
		}
		if len(acts) > 0 {
			out = append(out, fmt.Sprintf("hình đứng yên %s trong lúc %s phải chạy", segmentText(s), strings.Join(acts, ", ")))
		}
	}
	return out
}

// timingParts compares each track with the motion-spec action of the same
// id, start and end, and with the end of the file.
func timingParts(c ShotMeasureContext, m ShotMeasure, tol float64) []string {
	actions := map[string]MotionAction{}
	for _, a := range c.Motion.Actions {
		actions[a.ActionID] = a
	}
	out := []string{}
	for _, tr := range c.Shot.Timeline.Tracks {
		a, ok := actions[tr.ActionID]
		if !ok {
			out = append(out, tr.ActionID+" không có trong motion-spec")
			continue
		}
		if math.Abs(tr.StartTimeSeconds-a.StartTimeSeconds) > tol+timeEpsilon {
			out = append(out, fmt.Sprintf("%s bắt đầu ở %s s, lịch %s s", tr.ActionID, viNumber(tr.StartTimeSeconds), viNumber(a.StartTimeSeconds)))
		}
		if math.Abs(tr.EndTimeSeconds-a.EndTimeSeconds) > tol+timeEpsilon {
			out = append(out, fmt.Sprintf("%s kết thúc ở %s s, lịch %s s", tr.ActionID, viNumber(tr.EndTimeSeconds), viNumber(a.EndTimeSeconds)))
		}
		if tr.EndTimeSeconds > m.DurationSeconds+tol+timeEpsilon {
			out = append(out, fmt.Sprintf("%s kết thúc ở %s s, sau cuối file %s s", tr.ActionID, viNumber(tr.EndTimeSeconds), viNumber(m.DurationSeconds)))
		}
	}
	return out
}

// LabelTiming is how long one storyboard label shows according to the
// timeline, and how long it takes to read.
type LabelTiming struct {
	Label ShotLabel
	Words int
	// Shown are the stretches of the shot in which the label's target shows.
	Shown        []TimeSegment
	ShownSeconds float64
	// NeedSeconds is max(ReadMinSeconds; words ÷ ReadWordsPerSecond).
	NeedSeconds float64
}

// LabelTimings reads each label's showing time off the tracks of a shot of the
// given length. A label shows when the asset it follows shows.
func LabelTimings(tracks []DocumentTrack, labels []ShotLabel, length float64, th MeasureThresholds) []LabelTiming {
	out := make([]LabelTiming, 0, len(labels))
	for _, l := range labels {
		t := LabelTiming{Label: l, Words: len(strings.Fields(l.Text)), Shown: visibleSegments(tracks, l.Target, length)}
		for _, s := range t.Shown {
			t.ShownSeconds += s.Length()
		}
		t.NeedSeconds = math.Max(th.ReadMinSeconds, float64(t.Words)/th.ReadWordsPerSecond)
		out = append(out, t)
	}
	return out
}

// textTimeParts lists each label that shows for less than the time it takes
// to read.
func textTimeParts(c ShotMeasureContext, m ShotMeasure, th MeasureThresholds) []string {
	out := []string{}
	for _, t := range LabelTimings(c.Shot.Timeline.Tracks, c.Labels, m.DurationSeconds, th) {
		if t.Words > 0 && t.ShownSeconds+timeEpsilon < t.NeedSeconds {
			out = append(out, fmt.Sprintf("nhãn “%s” hiện %s s, cần ít nhất %s s để đọc", t.Label.Text, viNumber(t.ShownSeconds), viNumber(t.NeedSeconds)))
		}
	}
	return out
}

// visibleSegments is when an asset shows in a shot of the given length, from
// the whole-asset fade tracks of its timeline. With no fade track it shows the
// whole shot. A first fade_in from opacity 0 hides it until that fade starts;
// a fade_out to opacity 0 hides it from the end of that fade. A fade counts as
// shown while it runs.
func visibleSegments(tracks []DocumentTrack, assetID string, length float64) []TimeSegment {
	out := []TimeSegment{}
	shown := func(start, end float64) {
		start, end = math.Max(start, 0), math.Min(end, length)
		if end > start {
			out = append(out, TimeSegment{Start: start, End: end})
		}
	}
	fades := []DocumentTrack{}
	for _, tr := range tracks {
		if assetID != "" && tr.TargetAssetID == assetID && tr.Part == "" && (tr.Type == "fade_in" || tr.Type == "fade_out") {
			fades = append(fades, tr)
		}
	}
	if len(fades) == 0 {
		shown(0, length)
		return out
	}
	sort.SliceStable(fades, func(i, j int) bool { return fades[i].StartTimeSeconds < fades[j].StartTimeSeconds })
	hidden := fades[0].Type == "fade_in" && paramNumber(fades[0].Params, "from_opacity") == 0
	from := 0.0
	for _, tr := range fades {
		switch {
		case tr.Type == "fade_in" && hidden:
			hidden, from = false, tr.StartTimeSeconds
		case tr.Type == "fade_out" && !hidden && paramNumber(tr.Params, "to_opacity") == 0:
			shown(from, tr.EndTimeSeconds)
			hidden = true
		}
	}
	if !hidden {
		shown(from, length)
	}
	return out
}

// paramNumber reads a number parameter of a track; an absent or non-number
// value is 0.
func paramNumber(params map[string]any, key string) float64 {
	if v, ok := params[key].(float64); ok {
		return v
	}
	return 0
}
