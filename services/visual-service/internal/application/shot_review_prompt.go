package application

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"visual/internal/domain"
)

// The variables of the shot_review prompt. Every variable is filled, an empty
// one with "(không có)". Numbers are written as JSON numbers (decimal point).
// The shot, frame, stage and parameter table are worded as step 16 words them;
// the measurement rules and the labels' showing times come from the code the
// RV-M-* rules run. The AI gets text only, no picture.

// shotReviewDocs are the pinned documents the review of one shot reads.
type shotReviewDocs struct {
	shotReviewSources
	concept domain.Document
}

// reviewVars reads the pinned documents and fills every variable of the prompt
// for shot of the draft rec.
func (d *ShotReviewDesk) reviewVars(ctx context.Context, projectID string, rec ShotReviewRecord, shot domain.ReviewShot,
	l *shotReviewLatest, note string) (map[string]string, error) {
	var docs shotReviewDocs
	var err error
	if docs.shotReviewSources, err = d.sources(ctx, projectID, rec.InputRefs, l); err != nil {
		return nil, err
	}
	cv, err := d.store.ConceptVersion(ctx, projectID, rec.InputRefs.VisualConcept)
	if err != nil {
		return nil, err
	}
	if err := decodeInput(cv.Document, &docs.concept, "ngôn ngữ hình ảnh", rec.InputRefs.VisualConcept); err != nil {
		return nil, err
	}
	return shotReviewVars(docs, rec, shot, d.thresholds, note)
}

func shotReviewVars(docs shotReviewDocs, rec ShotReviewRecord, shot domain.ReviewShot, th domain.MeasureThresholds,
	note string) (map[string]string, error) {
	c := docs.measureContext(shot.ShotID)
	if c.Shot.ShotID == "" || c.Motion.ShotID == "" {
		return nil, fmt.Errorf("%s không có trong animation-production hay motion-spec đang ghim", shot.ShotID)
	}
	frame, _ := storyboardShot(docs.storyboard, shot.ShotID)
	assets := map[string]domain.DocumentAsset{}
	for _, a := range docs.storyboard.Assets {
		assets[a.AssetID] = a
	}
	machine, others := []string{}, []string{}
	for _, is := range rec.Draft.Issues {
		switch {
		case is.ShotID != shot.ShotID:
		case is.Source == domain.IssueSourceMachine:
			machine = append(machine, reviewMachineIssueText(is))
		default:
			others = append(others, reviewIssueText(is))
		}
	}
	timeline := c.Shot.Timeline
	if timeline.ExtraPlacements == nil {
		timeline.ExtraPlacements = []domain.ExtraPlacement{}
	}
	if timeline.Tracks == nil {
		timeline.Tracks = []domain.DocumentTrack{}
	}
	return map[string]string{
		"shot":           timelineShotText(c.Motion),
		"render":         reviewRenderText(c, shot, rec.InputRefs.AnimationProduction),
		"stage":          domain.TimelineStageText(),
		"param_table":    domain.TimelineParamTableText(),
		"timeline":       motionJSONText(timeline),
		"frame":          timelineFrameText(frame, assets),
		"labels":         reviewLabelsText(c, shot, docs.concept.RepresentationRules.Typography.Labels.MinPx, th),
		"concept":        reviewConceptText(docs.concept),
		"measure_rules":  domain.MeasureRulesText(th),
		"measure":        reviewMeasureText(shot),
		"machine_issues": linesOrNone(machine),
		"issues":         linesOrNone(others),
		"review_note":    orNone(c.Shot.ReviewNote),
		"note":           orNone(note),
	}, nil
}

func reviewRenderText(c domain.ShotMeasureContext, shot domain.ReviewShot, animation int) string {
	rs := c.RenderSettings
	return fmt.Sprintf("%s — render v%d — animation-production v%d — %d×%d %d fps — lịch %s s — bước 16 đo %s s",
		shot.RenderPath, shot.RenderVersion, animation, rs.Width, rs.Height, rs.FPS,
		motionSeconds(c.Shot.DurationSeconds), motionSeconds(c.Shot.RenderedDurationSeconds))
}

// roundedSeconds writes seconds computed from other numbers at the precision of
// a measurement (3 decimals).
func roundedSeconds(v float64) string {
	s := strconv.FormatFloat(v, 'f', 3, 64)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

func segmentsText(segments []domain.TimeSegment) string {
	parts := make([]string, 0, len(segments))
	for _, s := range segments {
		parts = append(parts, roundedSeconds(s.Start)+"–"+roundedSeconds(s.End)+" s")
	}
	return orNone(strings.Join(parts, ", "))
}

// reviewLabelsText is each storyboard label with the time it shows by the
// timeline: over the measured length of the file when the render has a
// measurement with video, over the scheduled length otherwise.
func reviewLabelsText(c domain.ShotMeasureContext, shot domain.ReviewShot, minPx int, th domain.MeasureThresholds) string {
	length := c.Shot.DurationSeconds
	if !shot.NeedsMeasure() && shot.Measure.HasVideo {
		length = shot.Measure.DurationSeconds
	}
	lines := []string{}
	for _, t := range domain.LabelTimings(c.Shot.Timeline.Tracks, c.Labels, length, th) {
		lines = append(lines, fmt.Sprintf("\"%s\" — bám %s — %s — chữ ≥ %d px — %d từ — hiện %s theo timeline (%s s), cần ≥ %s s",
			t.Label.Text, orNone(t.Label.Target), orNone(t.Label.Style), minPx, t.Words,
			segmentsText(t.Shown), roundedSeconds(t.ShownSeconds), roundedSeconds(t.NeedSeconds)))
	}
	return linesOrNone(lines)
}

// reviewConceptText is the palette and the visual language rules, one line per group.
func reviewConceptText(c domain.Document) string {
	v := c.VisualLanguage
	lines := []string{paletteText(c.ColorSystem)}
	for _, g := range []struct {
		name  string
		rules []string
	}{{"hình dạng", v.ShapeRules}, {"nét", v.LineRules}, {"ánh sáng", v.LightingRules}, {"chiều sâu", v.DepthRules},
		{"bề mặt", v.SurfaceRules}, {"layout", v.LayoutRules}, {"bố cục", v.CompositionRules}} {
		lines = append(lines, g.name+": "+orNone(strings.Join(g.rules, "; ")))
	}
	return strings.Join(lines, "\n")
}

// reviewMeasureText is the measurement of the shot's current render.
func reviewMeasureText(shot domain.ReviewShot) string {
	if shot.MeasureError != "" {
		return "(đo lỗi: " + shot.MeasureError + ")"
	}
	if shot.NeedsMeasure() {
		return "(chưa đo)"
	}
	m := shot.Measure
	video, audio := "có hình", "không tiếng"
	if !m.HasVideo {
		video = "không có hình"
	}
	if m.HasAudio {
		audio = "có tiếng"
	}
	return fmt.Sprintf("render v%d — %s s — %d×%d %s fps — %s — %s\nđoạn đen: %s\nđoạn đứng yên: %s", m.RenderVersion,
		motionSeconds(m.DurationSeconds), m.Width, m.Height, motionSeconds(m.FPS), video, audio,
		segmentsText(m.BlackSegments), segmentsText(m.FreezeSegments))
}

var shotIssueStatusNames = map[string]string{domain.ShotIssueOpen: "mở", domain.ShotIssueFixing: "đang sửa", domain.ShotIssueClosed: "đã đóng"}

// reviewMachineIssueText is one measurement issue with the result of the latest measurement.
func reviewMachineIssueText(is domain.ShotIssue) string {
	line := fmt.Sprintf("%s — %s — %s — %s — %s → %s", is.IssueID, is.Rule, is.Severity, shotIssueStatusNames[is.Status],
		is.Issue, orNone(is.Action))
	for i := len(is.History) - 1; i >= 0; i-- {
		if is.History[i].Event == domain.IssueMeasured {
			if is.History[i].Note != "" {
				line += " — lần đo gần nhất: " + is.History[i].Note
			}
			break
		}
	}
	return line
}

// reviewIssueText is one issue of the Creator or the AI.
func reviewIssueText(is domain.ShotIssue) string {
	line := fmt.Sprintf("%s — %s — %s — %s — %s → %s", is.IssueID, is.Source, is.Severity, shotIssueStatusNames[is.Status],
		is.Issue, orNone(is.Action))
	if is.FixNote != "" {
		line += " — gửi sửa: " + is.FixNote
	}
	return line
}
