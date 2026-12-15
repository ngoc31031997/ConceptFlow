package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Check codes of step 20: the rules of the machine items, then the rules of the step.
const (
	FQNarration     = "FQ-NARRATION"
	FQBlack         = "FQ-BLACK"
	FQTruePeak      = "FQ-TRUE-PEAK"
	FQLoudness      = "FQ-LOUDNESS"
	FQLicense       = "FQ-LICENSE"
	FQAVSync        = "FQ-AV-SYNC"
	FQResolution    = "FQ-RESOLUTION"
	FQFPS           = "FQ-FPS"
	FQCodec         = "FQ-CODEC"
	FQDurationRange = "FQ-DURATION-RANGE"

	FQInputStale       = "FQ-INPUT-STALE"
	FQChain            = "FQ-CHAIN"
	FQSpecStale        = "FQ-SPEC-STALE"
	FQNoMeasure        = "FQ-NO-MEASURE"
	FQMeasureFailed    = "FQ-MEASURE-FAILED"
	FQMeasureStale     = "FQ-MEASURE-STALE"
	FQMeasureMissing   = "FQ-MEASURE-MISSING"
	FQItemPending      = "FQ-ITEM-PENDING"
	FQItemNoIssue      = "FQ-ITEM-NO-ISSUE"
	FQItemRecheck      = "FQ-ITEM-RECHECK"
	FQIssueOpenCode    = "FQ-ISSUE-OPEN"
	FQIssueInvalid     = "FQ-ISSUE-INVALID"
	FQAINotRun         = "FQ-AI-NOT-RUN"
	FQAIStale          = "FQ-AI-STALE"
	FQAICheck          = "FQ-AI-CHECK"
	FQResearchSkipped  = "FQ-RESEARCH-SKIPPED"
	FQLicenseSoon      = "FQ-LICENSE-SOON"
	FQAttribution      = "FQ-ATTRIBUTION"
	FQRightsNotCovered = "FQ-RIGHTS-NOT-COVERED"

	fqJoin = ", "
	fqSlop = 1e-9
	// fqTransitionFade and fqTransitionDissolve are the transitions P-03 lists
	// for the Creator to watch; a cut is not listed.
	fqTransitionFade     = "fade"
	fqTransitionDissolve = "dissolve"
	// fqPictureLockStep builds the film's video stream; step 19 copies it.
	fqPictureLockStep = 18
)

// Levels of a step 20 check: an error and a pending item (work not done yet)
// block the lock, a warning does not.
const (
	FQLevelError   = "error"
	FQLevelPending = "pending"
	FQLevelWarn    = "warning"
)

// FinalQCCheck is one finding of the step 20 checks. ItemID, IssueID and
// AtSeconds are empty for findings about the whole step.
type FinalQCCheck struct {
	Code      string   `json:"code"`
	Level     string   `json:"level"`
	ItemID    string   `json:"item_id"`
	IssueID   string   `json:"issue_id"`
	AtSeconds *float64 `json:"at_seconds"`
	Text      string   `json:"text"`
}

// FinalQCCheckInput is what the checks read: the pins and the chain now, the
// pinned sound-mix and edit-manifest, the pinned locked script (nil when the
// latest locked script is another version), the platform spec now, the draft,
// the video's measurements (newest first), the limits and the time.
type FinalQCCheckInput struct {
	ProjectID   string
	Version     int
	Refs        FinalQCSourceVersions
	Chain       FinalQCChain
	SoundMix    SoundMix
	Manifest    EditManifest
	Script      *ScriptVersion
	CurrentSpec FinalQCPlatformSpec
	Draft       FinalQCDraft
	Measures    []FinalQCMeasureRun
	Thresholds  FinalQCThresholds
	Now         time.Time
	Timeout     time.Duration
}

// FinalQCEvaluation is the outcome of the checks: the draft with its machine
// issues brought in line with the rules (Changed when they moved), the
// document as it would be locked, every finding, the derived gate, the
// measurement in use (nil when none) and whether a measurement runs.
type FinalQCEvaluation struct {
	Draft          FinalQCDraft
	Changed        bool
	Doc            FinalQC
	Checks         []FinalQCCheck
	Gate           string
	Measure        *FinalQCMeasureRun
	MeasureRunning bool
}

// fqOutcome is what one machine rule made of the inputs. A non-zero fixStep
// replaces the item's FixStep when the failure comes from another step.
type fqOutcome struct {
	result   string
	messages []string
	severity string
	fixStep  int
	at       *float64
	measured map[string]any
	expected map[string]any
	missing  []string
}

func fqPending(missing ...string) fqOutcome {
	return fqOutcome{result: FQResultPending, missing: missing}
}

// fqMeasureState is where the video's measurements stand. Latest is the newest
// measurement not cancelled; Ready the newest ready one; Usable is Ready when
// it measured the pinned video.
type fqMeasureState struct {
	latest  *FinalQCMeasureRun
	ready   *FinalQCMeasureRun
	usable  *FinalQCMeasureRun
	running bool
}

func finalQCMeasureState(in FinalQCCheckInput) fqMeasureState {
	st := fqMeasureState{}
	for i := range in.Measures {
		r := &in.Measures[i]
		if r.Status == BuildCancelled {
			continue
		}
		if r.Running(in.Now, in.Timeout) {
			st.running = true
		}
		if st.latest == nil {
			st.latest = r
		}
		if r.Status == BuildReady && st.ready == nil {
			st.ready = r
		}
	}
	if st.ready != nil && st.ready.VideoPath == in.SoundMix.VideoWithFinalAudioPath {
		st.usable = st.ready
	}
	return st
}

// EvaluateFinalQC runs every rule of step 20 with no AI, brings the machine
// issues in line with the machine items and derives the gate.
func EvaluateFinalQC(in FinalQCCheckInput) FinalQCEvaluation {
	draft := in.Draft.Copy()
	checks := finalQCStepChecks(in)
	ms := finalQCMeasureState(in)
	checks = append(checks, finalQCMeasureChecks(in, ms)...)

	var m *FinalQCMeasurements
	if ms.usable != nil {
		m = ms.usable.Measurements
		if m == nil {
			m = &FinalQCMeasurements{}
		}
	}
	script, scriptErr := finalQCScript(in.Script)
	outcomes := map[string]fqOutcome{}
	missing, missingItems := []string{}, []string{}
	for _, s := range FinalQCCatalog {
		if s.Kind != FQKindMachine {
			continue
		}
		o := finalQCRule(in, s, m, script, scriptErr)
		outcomes[s.ItemID] = o
		if len(o.missing) > 0 && m != nil {
			missing = append(missing, o.missing...)
			missingItems = append(missingItems, s.ItemID)
		}
	}
	if len(missing) > 0 {
		checks = append(checks, FinalQCCheck{Code: FQMeasureMissing, Level: FQLevelError,
			Text: fmt.Sprintf("Lượt đo #%d thiếu %s; mục %s chưa kiểm được. Bấm “Đo lại”.", ms.usable.MeasureNo,
				strings.Join(uniqueStrings(missing), fqJoin), strings.Join(missingItems, fqJoin))})
	}

	before := hashJSON(draft.Issues)
	syncMachineIssues(&draft, in, outcomes)
	ev := FinalQCEvaluation{Draft: draft, Changed: hashJSON(draft.Issues) != before, Measure: ms.usable, MeasureRunning: ms.running}

	var measuredAt *time.Time
	if ms.usable != nil {
		t := ms.usable.RequestedAt
		if ms.usable.FinishedAt != nil {
			t = *ms.usable.FinishedAt
		}
		measuredAt = &t
	}
	checklist := finalQCChecklist(in, draft, outcomes, script, measuredAt)
	checks = append(checks, finalQCItemChecks(in, draft, checklist, outcomes)...)
	checks = append(checks, finalQCWarnings(in, draft, checklist, script)...)
	ev.Checks = checks
	ev.Gate = finalQCGateOf(checks, draft.Issues, checklist)

	doc := FinalQC{SchemaVersion: FinalQCSchemaVersion, ProjectID: in.ProjectID, DocumentID: FinalQCDocumentID(in.Version),
		Status: FinalQCInProgress, VideoPath: in.SoundMix.VideoWithFinalAudioPath, Checklist: checklist, Issues: draft.Issues,
		Decision: FinalQCDecision{Gate: ev.Gate, MachineGate: ev.Gate, Text: finalQCDecisionText(ev.Gate, draft.Issues)}, ContentReview: draft.ContentReview,
		PlatformSpec: draft.PlatformSpec, Version: in.Version, SourceVersions: in.Refs}
	if ms.usable != nil {
		doc.Measurements = &FinalQCMeasured{MeasureNo: ms.usable.MeasureNo, MeasuredAt: *measuredAt, FinalQCMeasurements: *m}
	}
	ev.Doc = doc
	return ev
}

// finalQCScript reads the pinned locked script; nil when it is not the latest.
func finalQCScript(v *ScriptVersion) (*ConceptInput, error) {
	if v == nil {
		return nil, nil
	}
	in, err := NewConceptInput(*v, nil)
	if err != nil {
		return nil, err
	}
	return &in, nil
}

// --- the rules of the step ---------------------------------------------------------------------

// finalQCStepChecks reports a newer locked sound-mix, a newer locked document
// in the pinned sound-mix's chain and a changed platform spec.
func finalQCStepChecks(in FinalQCCheckInput) []FinalQCCheck {
	out := []FinalQCCheck{}
	if m, n := in.Chain.LatestSoundMix, in.Refs.SoundMix; m > n {
		out = append(out, FinalQCCheck{Code: FQInputStale, Level: FQLevelError,
			Text: fmt.Sprintf("sound-mix.json đã chốt v%d, QC đang dùng v%d. Bấm “Dùng v%d”.", m, n, m)})
	}
	for _, c := range []struct {
		input       FinalQCInputName
		latest, ref int
	}{
		{FQInputEditManifest, in.Chain.LatestEditManifest, in.Refs.EditManifest},
		{FQInputShotReview, in.Chain.LatestShotReview, in.Refs.ShotReview},
		{FQInputAnimationProduction, in.Chain.LatestAnimation, in.Refs.AnimationProduction},
		{FQInputMotionSpec, in.Chain.LatestMotion, in.Refs.MotionSpec},
		{FQInputScript, in.Chain.LatestScript, in.Refs.Script},
	} {
		if c.latest > c.ref {
			out = append(out, FinalQCCheck{Code: FQChain, Level: FQLevelError,
				Text: fmt.Sprintf("%s đã chốt v%d, sound-mix v%d dựng theo v%d. Mở bước %d và chốt lại tới bước 19.",
					FinalQCInputFiles[c.input], c.latest, in.Refs.SoundMix, c.ref, finalQCChainReopenStep[c.input])})
		}
	}
	if in.CurrentSpec.Hash() != in.Refs.PlatformSpec {
		field, a, b := specChange(in.Draft.PlatformSpec, in.CurrentSpec)
		out = append(out, FinalQCCheck{Code: FQSpecStale, Level: FQLevelError,
			Text: fmt.Sprintf("Cài đặt dự án đã đổi (%s: %s → %s). Bấm “Dùng thông số mới”.", field, a, b)})
	}
	return out
}

// finalQCMeasureChecks reports a failed or overdue latest measurement, no
// ready measurement, and a ready measurement of another video.
func finalQCMeasureChecks(in FinalQCCheckInput, ms fqMeasureState) []FinalQCCheck {
	out := []FinalQCCheck{}
	if l := ms.latest; l != nil {
		switch {
		case l.Status == BuildFailed:
			out = append(out, FinalQCCheck{Code: FQMeasureFailed, Level: FQLevelError,
				Text: fmt.Sprintf("Lượt đo #%d lỗi: %s. Bấm “Đo lại”.", l.MeasureNo, strings.TrimSuffix(l.Error, "."))})
		case l.TimedOut(in.Now, in.Timeout):
			out = append(out, FinalQCCheck{Code: FQMeasureFailed, Level: FQLevelError,
				Text: fmt.Sprintf("Lượt đo #%d lỗi: %s. Bấm “Đo lại”.", l.MeasureNo, FinalQCMeasureTimeoutMessage(in.Timeout))})
		}
	}
	switch {
	case ms.ready == nil && ms.running:
		out = append(out, FinalQCCheck{Code: FQNoMeasure, Level: FQLevelPending, Text: "Đang đo video cuối."})
	case ms.ready == nil:
		out = append(out, FinalQCCheck{Code: FQNoMeasure, Level: FQLevelPending, Text: "Chưa đo video cuối. Bấm “Đo”."})
	case ms.usable == nil:
		out = append(out, FinalQCCheck{Code: FQMeasureStale, Level: FQLevelError,
			Text: fmt.Sprintf("Số đo là của %s; video cuối đã đổi. Bấm “Đo lại”.", ms.ready.VideoPath)})
	}
	return out
}

// --- the rules of the machine items ------------------------------------------------------------

// finalQCRule applies the rule of one machine item. m is nil when no ready
// measurement of the pinned video is there: every measured item is then
// pending (FQ-NO-MEASURE or FQ-MEASURE-STALE says why).
func finalQCRule(in FinalQCCheckInput, s FinalQCItemSpec, m *FinalQCMeasurements, script *ConceptInput, scriptErr error) fqOutcome {
	switch s.RuleCode {
	case FQNarration:
		return fqNarration(in, script, scriptErr)
	case FQLicense:
		return fqLicense(in)
	}
	if m == nil {
		return fqPending()
	}
	spec := in.Draft.PlatformSpec
	switch s.RuleCode {
	case FQBlack:
		return fqBlack(in, m)
	case FQTruePeak:
		if m.Loudness == nil || m.Loudness.TruePeakDBTP == nil {
			return fqPending("loudness.true_peak_dbtp")
		}
		p := *m.Loudness.TruePeakDBTP
		o := fqOutcome{result: FQResultPass, measured: map[string]any{"true_peak_dbtp": p}, expected: map[string]any{"true_peak_max_dbtp": spec.TruePeakMaxDBTP}}
		if p > spec.TruePeakMaxDBTP+fqSlop {
			o.result, o.messages = FQResultFail, []string{fmt.Sprintf("True peak %s dBTP vượt trần %s dBTP; tiếng có thể méo. Hạ trần true peak ở bước 19 rồi mix lại.",
				viNum(p), viNum(spec.TruePeakMaxDBTP))}
		}
		return o
	case FQLoudness:
		if m.Loudness == nil || m.Loudness.IntegratedLUFS == nil {
			return fqPending("loudness.integrated_lufs")
		}
		l := *m.Loudness.IntegratedLUFS
		o := fqOutcome{result: FQResultPass, measured: map[string]any{"integrated_lufs": l},
			expected: map[string]any{"loudness_target_lufs": spec.LoudnessTargetLUFS, "loudness_tolerance_lu": spec.LoudnessToleranceLU}}
		if math.Abs(l-spec.LoudnessTargetLUFS) > spec.LoudnessToleranceLU+fqSlop {
			o.result, o.messages = FQResultFail, []string{fmt.Sprintf("Độ to %s LUFS, mục tiêu %s LUFS (± %s LU). Sửa đích loudness ở bước 19 rồi mix lại.",
				viNum(l), viNum(spec.LoudnessTargetLUFS), viNum(spec.LoudnessToleranceLU))}
		}
		return o
	case FQAVSync:
		return fqAVSync(in, m)
	case FQResolution:
		return fqResolution(in, m)
	case FQFPS:
		if m.Video == nil || m.Video.FrameRate == nil {
			return fqPending("video.frame_rate")
		}
		f := *m.Video.FrameRate
		o := fqOutcome{result: FQResultPass, measured: map[string]any{"frame_rate": f}, expected: map[string]any{"fps": spec.FPS}}
		if math.Abs(f-float64(spec.FPS)) > FinalQCFPSTolerance+fqSlop {
			o.result, o.messages = FQResultFail, []string{fmt.Sprintf("Video %s fps, nền tảng cần %d fps (%s).", viSec(f), spec.FPS, spec.RenderQuality)}
		}
		return o
	case FQCodec:
		return fqCodec(m)
	case FQDurationRange:
		return fqDurationRange(spec, m)
	}
	return fqPending()
}

// fqNarration checks the narration of the pinned edit-manifest against the
// pinned locked script: its script version, every line once, in script order.
func fqNarration(in FinalQCCheckInput, script *ConceptInput, scriptErr error) fqOutcome {
	if script == nil {
		o := fqPending()
		switch {
		case scriptErr != nil:
			o.messages = []string{fmt.Sprintf("Không đọc được kịch bản chốt v%d: %v", in.Refs.Script, scriptErr)}
		default:
			o.messages = []string{fmt.Sprintf("Chưa có kịch bản chốt v%d để so lời dẫn.", in.Refs.Script)}
		}
		return o
	}
	want := []string{}
	for _, k := range script.BeatKeys() {
		for _, l := range script.Lines[k] {
			want = append(want, l.ID)
		}
	}
	nar := in.Manifest.Narration
	a, b := nar.ScriptVersion, in.Refs.Script
	o := fqOutcome{result: FQResultPass, measured: map[string]any{"script_version": a, "lines": len(nar.Lines)},
		expected: map[string]any{"script_version": b, "lines": len(want)}}
	if a != b {
		o.messages = append(o.messages, fmt.Sprintf("Lời dẫn dựng theo kịch bản v%d, kịch bản chốt là v%d.", a, b))
	}
	index := map[string]int{}
	for i, id := range want {
		index[id] = i
	}
	have := map[string]bool{}
	extra := []string{}
	for _, l := range nar.Lines {
		have[l.LineID] = true
		if _, ok := index[l.LineID]; !ok {
			extra = append(extra, l.LineID)
		}
	}
	absent := []string{}
	for _, id := range want {
		if !have[id] {
			absent = append(absent, id)
		}
	}
	if len(absent) > 0 {
		o.messages = append(o.messages, fmt.Sprintf("Lời dẫn thiếu %d/%d câu của kịch bản: %s.", len(absent), len(want), strings.Join(absent, fqJoin)))
	}
	if len(extra) > 0 {
		o.messages = append(o.messages, fmt.Sprintf("Lời dẫn có câu không thuộc kịch bản v%d: %s.", b, strings.Join(extra, fqJoin)))
	}
	read := append([]EditNarrationLine{}, nar.Lines...)
	sort.SliceStable(read, func(i, j int) bool { return read[i].StartSeconds < read[j].StartSeconds })
	prev := ""
	for _, l := range read {
		i, ok := index[l.LineID]
		if !ok {
			continue
		}
		if prev != "" && i < index[prev] {
			o.messages = append(o.messages, fmt.Sprintf("Câu %s đọc ở %s s, sai thứ tự kịch bản (sau %s).", l.LineID, viSec(l.StartSeconds), prev))
			if l.StartSeconds >= 0 {
				at := l.StartSeconds
				if o.at == nil {
					o.at = &at
				}
			}
			continue
		}
		prev = l.LineID
	}
	if len(o.messages) > 0 {
		o.result = FQResultFail
	}
	return o
}

// fqLicense checks the licence every music and sound effect track of the
// pinned sound-mix carried when it was locked, as of today in the licence
// time zone. A missing or expired licence is critical; a missing
// attribution text alone is major.
func fqLicense(in FinalQCCheckInput) fqOutcome {
	today := licenseToday(in.Now)
	o := fqOutcome{result: FQResultPass, severity: FQSeverityMajor}
	tracks := []map[string]any{}
	critical := false
	for _, t := range in.SoundMix.AudioTracks {
		if t.Type != SoundTrackMusic && t.Type != SoundTrackSFX {
			continue
		}
		row := map[string]any{"track_id": t.TrackID, "license_ref": t.LicenseRef, "expires_on": nil}
		l := t.License
		if l != nil && l.ExpiresOn != nil {
			row["expires_on"] = *l.ExpiresOn
		}
		tracks = append(tracks, row)
		switch {
		case t.LicenseRef == "":
			critical = true
			o.messages = append(o.messages, fmt.Sprintf("%s · chưa có mã giấy phép.", t.TrackID))
			continue
		case l == nil || strings.TrimSpace(l.LicenseSource) == "":
			critical = true
			o.messages = append(o.messages, fmt.Sprintf("%s · giấy phép %s thiếu nguồn giấy phép.", t.TrackID, t.LicenseRef))
			continue
		}
		if l.ExpiresOn != nil && *l.ExpiresOn != "" && *l.ExpiresOn < today {
			critical = true
			o.messages = append(o.messages, fmt.Sprintf("%s · giấy phép %s đã hết hạn %s.", t.TrackID, t.LicenseRef, viDate(*l.ExpiresOn)))
		}
		if l.RequiresAttribution && strings.TrimSpace(l.AttributionText) == "" {
			o.messages = append(o.messages, fmt.Sprintf("%s · cần ghi công nhưng chưa có câu ghi công.", t.TrackID))
		}
	}
	o.measured = map[string]any{"tracks": tracks}
	o.expected = map[string]any{"checked_on": today}
	if critical {
		o.severity = FQSeverityCritical
	}
	if len(o.messages) > 0 {
		o.result = FQResultFail
	}
	return o
}

// FinalQCShotAt is the shot of the pinned timeline on screen at t, "" when none.
func FinalQCShotAt(m EditManifest, t float64) string {
	for _, c := range m.Timeline.Clips {
		if t >= c.RecordInSeconds-fqSlop && t < c.RecordOutSeconds {
			return c.ShotID
		}
	}
	return ""
}

// fqBlack reports every black stretch at least as long as the limit.
func fqBlack(in FinalQCCheckInput, m *FinalQCMeasurements) fqOutcome {
	if m.BlackSegments == nil {
		return fqPending("black_segments")
	}
	th := in.Thresholds
	o := fqOutcome{result: FQResultPass, measured: map[string]any{"black_segments": *m.BlackSegments},
		expected: map[string]any{"min_seconds": th.BlackMinSeconds, "pixel_threshold": th.BlackPixelThreshold}}
	for _, seg := range *m.BlackSegments {
		if seg.EndSeconds-seg.StartSeconds < th.BlackMinSeconds-fqSlop {
			continue
		}
		where := "cuối video"
		if shot := FinalQCShotAt(in.Manifest, seg.StartSeconds); shot != "" {
			where = shot
		}
		if o.at == nil {
			at := seg.StartSeconds
			o.at = &at
		}
		o.messages = append(o.messages, fmt.Sprintf("Khung đen %s–%s s ở %s. Nếu là chủ ý (cảnh tối), chấp nhận kèm ghi chú; nếu không, mở bước 17.",
			viSec(seg.StartSeconds), viSec(seg.EndSeconds), where))
	}
	if len(o.messages) > 0 {
		o.result = FQResultFail
	}
	return o
}

// fqAVSync checks the video has sound that starts with the picture and lasts
// as long, within one frame.
func fqAVSync(in FinalQCCheckInput, m *FinalQCMeasurements) fqOutcome {
	if m.Format == nil || m.Format.HasAudio == nil {
		return fqPending("format.has_audio")
	}
	if !*m.Format.HasAudio {
		return fqOutcome{result: FQResultFail, messages: []string{"Video không có tiếng."}, measured: map[string]any{"has_audio": false},
			expected: map[string]any{"has_audio": true}}
	}
	missing := []string{}
	need := func(name string, v *float64) {
		if v == nil {
			missing = append(missing, name)
		}
	}
	var vStart, vDur, aStart, aDur *float64
	if m.Video != nil {
		vStart, vDur = m.Video.StartTime, m.Video.DurationSeconds
	}
	if m.Audio != nil {
		aStart, aDur = m.Audio.StartTime, m.Audio.DurationSeconds
	}
	need("video.start_time", vStart)
	need("audio.start_time", aStart)
	need("video.duration_seconds", vDur)
	need("audio.duration_seconds", aDur)
	if len(missing) > 0 {
		return fqPending(missing...)
	}
	fps := float64(in.Draft.PlatformSpec.FPS)
	if m.Video.FrameRate != nil && *m.Video.FrameRate > 0 {
		fps = *m.Video.FrameRate
	}
	tol := in.Thresholds.AVOffsetToleranceSeconds
	o := fqOutcome{result: FQResultPass,
		measured: map[string]any{"video_start_time": *vStart, "audio_start_time": *aStart, "video_duration_seconds": *vDur, "audio_duration_seconds": *aDur},
		expected: map[string]any{"av_offset_tolerance_seconds": tol, "duration_tolerance_seconds": round3(1 / fps)}}
	if off := math.Abs(*aStart - *vStart); off > tol+fqSlop {
		o.messages = append(o.messages, fmt.Sprintf("Tiếng lệch hình %d ms (ngưỡng %d ms).", int(math.Round(off*1000)), int(math.Round(tol*1000))))
	}
	if fps > 0 && math.Abs(*aDur-*vDur) > 1/fps+fqSlop {
		o.messages = append(o.messages, fmt.Sprintf("Tiếng dài %s s, hình %s s.", viSec(*aDur), viSec(*vDur)))
	}
	if len(o.messages) > 0 {
		o.result = FQResultFail
	}
	return o
}

// fqResolution checks the video's size is the platform's.
func fqResolution(in FinalQCCheckInput, m *FinalQCMeasurements) fqOutcome {
	if m.Video == nil || m.Video.Width == nil || m.Video.Height == nil {
		missing := []string{}
		if m.Video == nil || m.Video.Width == nil {
			missing = append(missing, "video.width")
		}
		if m.Video == nil || m.Video.Height == nil {
			missing = append(missing, "video.height")
		}
		return fqPending(missing...)
	}
	spec := in.Draft.PlatformSpec
	w, h := *m.Video.Width, *m.Video.Height
	o := fqOutcome{result: FQResultPass, measured: map[string]any{"width": w, "height": h}, expected: map[string]any{"width": spec.Width, "height": spec.Height}}
	if w != spec.Width || h != spec.Height {
		o.result = FQResultFail
		fix := "Render lại từ bước 16."
		if q0 := in.Manifest.RenderSettings.Quality; q0 != "" && q0 != spec.RenderQuality {
			fix = fmt.Sprintf("Cài đặt dự án đã đổi sau khi render: render lại từ bước 16 hoặc đặt lại chất lượng %s.", q0)
		}
		o.messages = []string{fmt.Sprintf("Video %d×%d, nền tảng cần %d×%d (%s). %s", w, h, spec.Width, spec.Height, spec.RenderQuality, fix)}
	}
	return o
}

// fqCodec checks the encoding steps 18 and 19 build: h264 yuv420p video, aac
// 48 kHz audio, an mp4 with +faststart. Step 19 copies the video stream of
// step 18, so a video codec or pix_fmt failure sends the Creator to step 18;
// audio and file failures keep the item's step 19.
func fqCodec(m *FinalQCMeasurements) fqOutcome {
	missing := []string{}
	str := func(name string, v *string) string {
		if v == nil {
			missing = append(missing, name)
			return ""
		}
		return *v
	}
	var vCodec, pix, fname, aCodec *string
	var faststart, hasAudio *bool
	var rate *int
	if m.Video != nil {
		vCodec, pix = m.Video.CodecName, m.Video.PixFmt
	}
	if m.Format != nil {
		fname, faststart, hasAudio = m.Format.FormatName, m.Format.Faststart, m.Format.HasAudio
	}
	if m.Audio != nil {
		aCodec, rate = m.Audio.CodecName, m.Audio.SampleRate
	}
	vc, pf, fn := str("video.codec_name", vCodec), str("video.pix_fmt", pix), str("format.format_name", fname)
	if faststart == nil {
		missing = append(missing, "format.faststart")
	}
	if hasAudio == nil {
		missing = append(missing, "format.has_audio")
	}
	ac := ""
	if hasAudio != nil && *hasAudio {
		ac = str("audio.codec_name", aCodec)
		if rate == nil {
			missing = append(missing, "audio.sample_rate")
		}
	}
	if len(missing) > 0 {
		return fqPending(missing...)
	}
	o := fqOutcome{result: FQResultPass,
		measured: map[string]any{"video_codec": vc, "pix_fmt": pf, "format_name": fn, "faststart": *faststart, "has_audio": *hasAudio},
		expected: map[string]any{"video_codec": FinalQCVideoCodec, "pix_fmt": FinalQCPixFmt, "container": FinalQCContainer, "faststart": true,
			"audio_codec": FinalQCAudioCodec, "audio_sample_rate": FinalQCAudioSampleRate}}
	if vc != FinalQCVideoCodec {
		o.messages = append(o.messages, fmt.Sprintf("Hình mã %s, cần h264.", vc))
	}
	if pf != FinalQCPixFmt {
		o.messages = append(o.messages, fmt.Sprintf("pix_fmt %s, cần yuv420p; nhiều nền tảng không phát được.", pf))
	}
	if len(o.messages) > 0 {
		o.fixStep = fqPictureLockStep
	}
	if *hasAudio {
		o.measured["audio_codec"], o.measured["audio_sample_rate"] = ac, *rate
		if ac != FinalQCAudioCodec || *rate != FinalQCAudioSampleRate {
			o.messages = append(o.messages, fmt.Sprintf("Tiếng mã %s %d Hz, cần aac 48000 Hz.", ac, *rate))
		}
	} else {
		o.messages = append(o.messages, "Không có luồng tiếng; cần aac 48000 Hz.")
	}
	if !strings.Contains(fn, FinalQCContainer) {
		o.messages = append(o.messages, fmt.Sprintf("File dạng %s, cần mp4.", fn))
	}
	if !*faststart {
		o.messages = append(o.messages, "File thiếu +faststart; video không phát được ngay khi tải.")
	}
	if len(o.messages) > 0 {
		o.result = FQResultFail
	}
	return o
}

// fqDurationRange compares the video's length with its format's range; it
// only warns. A project with no format has no range: the item stays pending.
func fqDurationRange(spec FinalQCPlatformSpec, m *FinalQCMeasurements) fqOutcome {
	if m.Format == nil || m.Format.DurationSeconds == nil {
		return fqPending("format.duration_seconds")
	}
	d := *m.Format.DurationSeconds
	if spec.MinSeconds == nil || spec.MaxSeconds == nil {
		return fqOutcome{result: FQResultPending, measured: map[string]any{"duration_seconds": d},
			messages: []string{"Dự án chưa chọn định dạng video; không có khoảng thời lượng để so."}}
	}
	o := fqOutcome{result: FQResultPass, measured: map[string]any{"duration_seconds": d},
		expected: map[string]any{"min_seconds": *spec.MinSeconds, "max_seconds": *spec.MaxSeconds}}
	if d < *spec.MinSeconds-fqSlop || d > *spec.MaxSeconds+fqSlop {
		o.result = FQResultFail
		o.messages = []string{fmt.Sprintf("Video dài %s s, định dạng “%s” cho phép %s–%s s.", viSec(d), spec.FormatName, viSec(*spec.MinSeconds), viSec(*spec.MaxSeconds))}
	}
	return o
}

// --- machine issues ----------------------------------------------------------------------------

// fqMachineIssueIndex returns the index of the machine issue of item and rule, -1 when none.
func fqMachineIssueIndex(issues []FinalQCIssue, itemID, rule string) int {
	for i, is := range issues {
		if is.Source == FQSourceMachine && is.ItemIs(itemID) && is.RuleCode != nil && *is.RuleCode == rule {
			return i
		}
	}
	return -1
}

// NextFinalQCIssueID gives the next issue id of the draft; an id is never given twice.
func NextFinalQCIssueID(d *FinalQCDraft) string {
	d.NextIssueSeq++
	return fmt.Sprintf("%s%03d", FinalQCIssuePrefix, d.NextIssueSeq)
}

// syncMachineIssues keeps one machine issue per failing machine item (keyed
// by item and rule): a new failure raises one, a failure that went away
// resolves it, a resolved one that fails again opens again, and an accepted
// one opens again when its text or its severity changed: the Creator accepted
// what the machine said then. The issue's fix step and action follow the
// rule's latest failure. An item that could not be checked leaves its issue
// as it is.
func syncMachineIssues(d *FinalQCDraft, in FinalQCCheckInput, outcomes map[string]fqOutcome) {
	for _, s := range FinalQCCatalog {
		if s.Kind != FQKindMachine || s.Severity == "" {
			continue
		}
		o := outcomes[s.ItemID]
		i := fqMachineIssueIndex(d.Issues, s.ItemID, s.RuleCode)
		switch o.result {
		case FQResultPass:
			if i >= 0 && d.Issues[i].Status != FQIssueResolved {
				d.Issues[i].Status, d.Issues[i].UpdatedAt = FQIssueResolved, in.Now
			}
		case FQResultFail:
			severity := s.Severity
			if o.severity != "" {
				severity = o.severity
			}
			step := s.FixStep
			if o.fixStep != 0 {
				step = o.fixStep
			}
			text := strings.Join(o.messages, " ")
			var shot *string
			if o.at != nil {
				if id := FinalQCShotAt(in.Manifest, *o.at); id != "" {
					shot = &id
				}
			}
			if i < 0 {
				item, rule := s.ItemID, s.RuleCode
				d.Issues = append(d.Issues, FinalQCIssue{IssueID: NextFinalQCIssueID(d), Group: s.Group, ItemID: &item, Severity: severity,
					Issue: text, Action: fqMachineAction(step), FixStep: &step, AtSeconds: o.at, ShotID: shot,
					Source: FQSourceMachine, RuleCode: &rule, Status: FQIssueOpen, CreatedAt: in.Now, UpdatedAt: in.Now})
				continue
			}
			is := d.Issues[i]
			changed := is.Issue != text || is.Severity != severity || !sameFloat(is.AtSeconds, o.at) || is.FixStep == nil || *is.FixStep != step
			switch {
			case is.Status == FQIssueResolved:
				is.Status = FQIssueOpen
			case is.Status == FQIssueAccepted && (is.Issue != text || is.Severity != severity):
				is.Status = FQIssueOpen
			case !changed:
				continue
			}
			is.Issue, is.Severity, is.AtSeconds, is.ShotID, is.UpdatedAt = text, severity, o.at, shot, in.Now
			is.FixStep, is.Action = &step, fqMachineAction(step)
			d.Issues[i] = is
		}
	}
}

// fqMachineAction is the action of a machine issue: fix at step, then lock
// again through step 19, the input of final QC.
func fqMachineAction(step int) string {
	return fmt.Sprintf("Sửa ở bước %d rồi chốt lại tới bước 19.", step)
}

func sameFloat(a, b *float64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// --- the checklist -----------------------------------------------------------------------------

// fqLinked lists the ids and statuses of the issues linked to an item.
func fqLinked(issues []FinalQCIssue, itemID string) (ids []string, open, resolved, accepted int) {
	ids = []string{}
	for _, is := range issues {
		if !is.ItemIs(itemID) {
			continue
		}
		ids = append(ids, is.IssueID)
		switch is.Status {
		case FQIssueOpen:
			open++
		case FQIssueResolved:
			resolved++
		case FQIssueAccepted:
			accepted++
		}
	}
	return
}

// fqAcceptedNotes joins, after note, the notes of the accepted issues linked
// to an item, each once.
func fqAcceptedNotes(issues []FinalQCIssue, itemID, note string) string {
	notes := []string{}
	if note != "" {
		notes = append(notes, note)
	}
	for _, is := range issues {
		if is.ItemIs(itemID) && is.Status == FQIssueAccepted && is.Note != "" && !slices.Contains(notes, is.Note) {
			notes = append(notes, is.Note)
		}
	}
	return strings.Join(notes, " · ")
}

// finalQCChecklist builds the four groups from the catalog, the Creator's
// results and the machine outcomes. A failed item whose linked issues are all
// accepted reads accepted, and a failed machine item gets the notes of its
// accepted issues; a failed machine item with no issue rule reads accepted
// while the Creator's acceptance names the machine's current message.
// Checked is result pass or accepted.
func finalQCChecklist(in FinalQCCheckInput, d FinalQCDraft, outcomes map[string]fqOutcome, script *ConceptInput, measuredAt *time.Time) FinalQCChecklist {
	c := FinalQCChecklist{Content: []FinalQCItem{}, Picture: []FinalQCItem{}, Audio: []FinalQCItem{}, Technical: []FinalQCItem{}}
	for _, s := range FinalQCCatalog {
		ids, open, resolved, accepted := fqLinked(d.Issues, s.ItemID)
		it := FinalQCItem{ItemID: s.ItemID, Text: s.Text, Required: s.Required, Kind: s.Kind, IssueIDs: ids, Evidence: finalQCEvidence(in, s.ItemID, script)}
		if s.Kind == FQKindMachine {
			o := outcomes[s.ItemID]
			rule := s.RuleCode
			it.RuleCode, it.Result, it.Measured, it.Expected, it.Message = &rule, o.result, o.measured, o.expected, strings.Join(o.messages, " ")
			if o.result != FQResultPending {
				by := FinalQCMachine
				it.CheckedBy = &by
				if measuredAt != nil {
					t := *measuredAt
					it.CheckedAt = &t
				}
			}
			if st := d.Items[s.ItemID]; s.Severity == "" && o.result == FQResultFail && st.Result == FQResultAccepted && st.AcceptedMessage == it.Message {
				by, t := FinalQCApprover, st.CheckedAt
				it.Result, it.Note, it.CheckedBy, it.CheckedAt = FQResultAccepted, st.Note, &by, t
			}
			it.Note = fqAcceptedNotes(d.Issues, s.ItemID, it.Note)
		} else {
			st := d.Items[s.ItemID]
			it.Result, it.Note = st.Result, st.Note
			if st.Result != FQResultPending && st.CheckedAt != nil {
				by, t := FinalQCApprover, *st.CheckedAt
				it.CheckedBy, it.CheckedAt = &by, &t
			}
		}
		if it.Result == FQResultFail && accepted > 0 && open == 0 && resolved == 0 {
			it.Result = FQResultAccepted
		}
		it.Checked = it.Result == FQResultPass || it.Result == FQResultAccepted
		switch s.Group {
		case FQGroupContent:
			c.Content = append(c.Content, it)
		case FQGroupPicture:
			c.Picture = append(c.Picture, it)
		case FQGroupAudio:
			c.Audio = append(c.Audio, it)
		default:
			c.Technical = append(c.Technical, it)
		}
	}
	return c
}

// finalQCEvidence is what the Creator sees before ticking: the central
// question and its answer (C-01), the transitions of the pinned timeline
// (P-03) and the voice clarity of the pinned sound-mix, least clear first (A-01).
func finalQCEvidence(in FinalQCCheckInput, itemID string, script *ConceptInput) map[string]any {
	switch itemID {
	case "C-01":
		if script == nil {
			return nil
		}
		return map[string]any{"question": script.Story["question"].Text, "payoff": script.Story["payoff"].Text,
			"learning_objectives": nonNilStrings(script.Brief.LearningObjectives)}
	case "P-03":
		transitions := []map[string]any{}
		clips := in.Manifest.Timeline.Clips
		for i, c := range clips {
			t := c.TransitionOut
			if t == nil || (t.Type != fqTransitionFade && t.Type != fqTransitionDissolve) {
				continue
			}
			at := c.RecordOutSeconds
			if i+1 < len(clips) {
				at = clips[i+1].RecordInSeconds
			}
			transitions = append(transitions, map[string]any{"from": c.ShotID, "to": t.TargetShotID, "type": t.Type, "at_seconds": at,
				"duration_seconds": t.DurationSeconds})
		}
		return map[string]any{"transitions": transitions}
	case "A-01":
		clarity := []SoundClarity{}
		if ms := in.SoundMix.Measurements; ms != nil && ms.Clarity != nil {
			clarity = append(clarity, *ms.Clarity...)
		}
		sort.SliceStable(clarity, func(i, j int) bool {
			a, b := clarity[i].DiffLU, clarity[j].DiffLU
			switch {
			case a == nil:
				return false
			case b == nil:
				return true
			}
			return *a < *b
		})
		return map[string]any{"clarity": clarity}
	}
	return nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// fqItemLabel names an item in a message.
func fqItemLabel(it FinalQCItem) string { return fmt.Sprintf("%s (%s)", it.ItemID, it.Text) }

// finalQCItemChecks reports the machine items that failed, the items still
// to tick, failed items with no issue, items to look at again, open Creator
// issues and invalid issues.
func finalQCItemChecks(in FinalQCCheckInput, d FinalQCDraft, c FinalQCChecklist, outcomes map[string]fqOutcome) []FinalQCCheck {
	out := []FinalQCCheck{}
	for _, it := range c.All() {
		s, _ := FinalQCItemSpecOf(it.ItemID)
		if s.Kind == FQKindMachine {
			o := outcomes[it.ItemID]
			if o.result == FQResultFail {
				level, issueID := FQLevelError, ""
				if s.Severity == "" {
					level = FQLevelWarn
				}
				if i := fqMachineIssueIndex(d.Issues, s.ItemID, s.RuleCode); i >= 0 {
					issueID = d.Issues[i].IssueID
					if d.Issues[i].Status == FQIssueAccepted {
						level = FQLevelWarn
					}
				}
				for _, msg := range o.messages {
					out = append(out, FinalQCCheck{Code: s.RuleCode, Level: level, ItemID: it.ItemID, IssueID: issueID, AtSeconds: o.at, Text: msg})
				}
			}
			if s.RuleCode == FQDurationRange && o.result == FQResultPending && len(o.messages) > 0 {
				out = append(out, FinalQCCheck{Code: FQDurationRange, Level: FQLevelWarn, ItemID: it.ItemID, Text: o.messages[0]})
			}
			if s.RuleCode == FQNarration && o.result == FQResultPending && len(o.messages) > 0 && in.Chain.LatestScript == in.Refs.Script {
				out = append(out, FinalQCCheck{Code: FQNarration, Level: FQLevelError, ItemID: it.ItemID, Text: o.messages[0]})
			}
			continue
		}
		_, open, resolved, accepted := fqLinked(d.Issues, it.ItemID)
		switch {
		case it.Result == FQResultPending && it.Required:
			text := fqItemLabel(it) + " chưa tick."
			if s.Kind == FQKindAI && d.ContentReview == nil {
				text += " Có thể chạy AI đối chiếu trước."
			}
			out = append(out, FinalQCCheck{Code: FQItemPending, Level: FQLevelPending, ItemID: it.ItemID, Text: text})
		case it.Result == FQResultFail && open+resolved+accepted == 0:
			out = append(out, FinalQCCheck{Code: FQItemNoIssue, Level: FQLevelError, ItemID: it.ItemID,
				Text: fqItemLabel(it) + " không đạt nhưng chưa ghi vấn đề. Thêm vấn đề để biết sửa ở đâu."})
		case it.Result == FQResultFail && open == 0 && resolved > 0:
			out = append(out, FinalQCCheck{Code: FQItemRecheck, Level: FQLevelPending, ItemID: it.ItemID,
				Text: fqItemLabel(it) + ": vấn đề đã xử lý; xem lại video và tick lại."})
		}
	}
	for _, is := range d.Issues {
		item := ""
		if is.ItemID != nil {
			item = *is.ItemID
		}
		if is.Status == FQIssueOpen && is.Source == FQSourceCreator {
			out = append(out, FinalQCCheck{Code: FQIssueOpenCode, Level: FQLevelError, ItemID: item, IssueID: is.IssueID, AtSeconds: is.AtSeconds,
				Text: fmt.Sprintf("%s (%s) còn mở: %s.", is.IssueID, is.Severity, strings.TrimSuffix(oneLine(is.Issue), "."))})
		}
		for _, text := range finalQCIssueProblems(is) {
			out = append(out, FinalQCCheck{Code: FQIssueInvalid, Level: FQLevelError, ItemID: item, IssueID: is.IssueID, Text: text})
		}
	}
	return out
}

// finalQCIssueProblems lists what makes an issue invalid: no text, accepted
// without a note.
func finalQCIssueProblems(is FinalQCIssue) []string {
	out := []string{}
	if strings.TrimSpace(is.Issue) == "" {
		out = append(out, fmt.Sprintf("%s thiếu mô tả.", is.IssueID))
	}
	if is.Status == FQIssueAccepted {
		if strings.TrimSpace(is.Note) == "" {
			out = append(out, fmt.Sprintf("%s được chấp nhận nhưng chưa có ghi chú.", is.IssueID))
		}
	}
	return out
}

// FinalQCContentInputHash is the hash of what the content review reads: the
// brief, facts, story and order parts and every script part in order, by
// their sha, and the Creator's note.
func FinalQCContentInputHash(v ScriptVersion, note string) string {
	parts := map[string]ScriptVersionPart{}
	for _, p := range v.Parts {
		parts[p.Key] = p
	}
	keys := []string{"brief", "facts", "story", "order"}
	var order []string
	if p, ok := parts["order"]; ok {
		_ = json.Unmarshal(p.Content, &order)
	}
	for _, k := range order {
		keys = append(keys, "script:"+k)
	}
	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(k + "=" + parts[k].SHA + "\n")
	}
	sb.WriteString("note=" + note)
	return hashText(sb.String())
}

// finalQCWarnings reports what does not block the lock: the AI suggestion not
// run, stale or still asking to look again, research skipped, licences that
// expire soon, attributions for the credits, and the rights register that
// this step does not check.
func finalQCWarnings(in FinalQCCheckInput, d FinalQCDraft, c FinalQCChecklist, script *ConceptInput) []FinalQCCheck {
	out := []FinalQCCheck{}
	cr := d.ContentReview
	switch {
	case cr == nil:
		out = append(out, FinalQCCheck{Code: FQAINotRun, Level: FQLevelWarn, Text: "Chưa chạy AI đối chiếu nội dung; C-01, C-02 đang tick không có gợi ý."})
	case in.Script != nil && FinalQCContentInputHash(*in.Script, cr.Note) != cr.InputHash:
		out = append(out, FinalQCCheck{Code: FQAIStale, Level: FQLevelWarn, Text: fmt.Sprintf("Gợi ý AI là của kịch bản v%d; nên chạy lại.", cr.ScriptVersion)})
	}
	if cr != nil {
		for _, it := range c.Content {
			if it.ItemID != "C-02" || it.Result != FQResultPass {
				continue
			}
			ids := []string{}
			for _, cl := range cr.Claims {
				if cl.Verdict == FQClaimCheck || cl.Verdict == FQClaimUnsupported {
					ids = append(ids, cl.ClaimID)
				}
			}
			if len(ids) > 0 {
				out = append(out, FinalQCCheck{Code: FQAICheck, Level: FQLevelWarn, ItemID: "C-02",
					Text: fmt.Sprintf("Còn %d claim AI đánh “cần xem”: %s. Anh đã tick C-02; kiểm lại nếu chưa đọc.", len(ids), strings.Join(ids, fqJoin))})
			}
		}
	}
	if script != nil && script.ResearchSkipped {
		out = append(out, FinalQCCheck{Code: FQResearchSkipped, Level: FQLevelWarn, Text: "Bước Nghiên cứu đã bỏ qua; không có dữ kiện để đối chiếu claim."})
	}
	today := licenseToday(in.Now)
	soon := in.Now.In(licenseZone).AddDate(0, 0, in.Thresholds.LicenseWarnDays).Format(audioDateLayout)
	for _, t := range in.SoundMix.AudioTracks {
		if (t.Type != SoundTrackMusic && t.Type != SoundTrackSFX) || t.License == nil {
			continue
		}
		l := t.License
		if l.ExpiresOn != nil && *l.ExpiresOn != "" && *l.ExpiresOn >= today && *l.ExpiresOn <= soon {
			out = append(out, FinalQCCheck{Code: FQLicenseSoon, Level: FQLevelWarn, ItemID: "A-04",
				Text: fmt.Sprintf("%s · giấy phép %s hết hạn %s; phát hành sau ngày này có thể vi phạm.", t.TrackID, t.LicenseRef, viDate(*l.ExpiresOn))})
		}
		if l.RequiresAttribution {
			out = append(out, FinalQCCheck{Code: FQAttribution, Level: FQLevelWarn, ItemID: "A-04",
				Text: fmt.Sprintf("%s cần ghi công: “%s”. Bước 21 đưa vào credits.", t.TrackID, l.AttributionText)})
		}
	}
	out = append(out, FinalQCCheck{Code: FQRightsNotCovered, Level: FQLevelWarn,
		Text: "Quyền sử dụng tài nguyên hình (sổ quyền) chưa được kiểm ở bước này; chỉ giấy phép audio của bước 19 được kiểm."})
	return out
}

// --- the gate ----------------------------------------------------------------------------------

// fqHoldCodes are the step findings that leave the inputs undecidable.
var fqHoldCodes = map[string]bool{FQInputStale: true, FQChain: true, FQSpecStale: true, FQMeasureFailed: true, FQMeasureStale: true, FQNoMeasure: true}

// finalQCGateOf derives the machine's suggested gate, which the Creator may
// lock or overrule, from the first rule that holds: inputs or
// measurement not valid → hold; an open issue, a failed item with no issue
// or an invalid issue → fail; a required item pending or to look at again →
// hold; an accepted issue → pass_with_notes; otherwise pass.
func finalQCGateOf(checks []FinalQCCheck, issues []FinalQCIssue, c FinalQCChecklist) string {
	for _, ch := range checks {
		if fqHoldCodes[ch.Code] {
			return FQGateHold
		}
	}
	for _, is := range issues {
		if is.Status == FQIssueOpen {
			return FQGateFail
		}
	}
	for _, ch := range checks {
		if ch.Code == FQItemNoIssue || ch.Code == FQIssueInvalid {
			return FQGateFail
		}
	}
	for _, it := range c.All() {
		if it.Required && it.Result == FQResultPending {
			return FQGateHold
		}
	}
	for _, ch := range checks {
		if ch.Code == FQItemRecheck {
			return FQGateHold
		}
	}
	for _, is := range issues {
		if is.Status == FQIssueAccepted {
			return FQGatePassWithNotes
		}
	}
	return FQGatePass
}

// finalQCDecisionText is the Decision line of the template for a gate.
func finalQCDecisionText(gate string, issues []FinalQCIssue) string {
	ids := func(status string) []string {
		out := []string{}
		for _, is := range issues {
			if is.Status == status {
				out = append(out, is.IssueID)
			}
		}
		return out
	}
	switch gate {
	case FQGatePass:
		return "PASS — mọi mục bắt buộc đạt, không còn lỗi mở."
	case FQGatePassWithNotes:
		acc := ids(FQIssueAccepted)
		return fmt.Sprintf("PASS WITH NOTES — đạt, kèm %d lỗi được chấp nhận: %s.", len(acc), strings.Join(acc, fqJoin))
	case FQGateFail:
		if open := ids(FQIssueOpen); len(open) > 0 {
			return fmt.Sprintf("FAIL — %d lỗi còn mở: %s.", len(open), strings.Join(open, fqJoin))
		}
		return "FAIL — còn mục không đạt chưa ghi vấn đề hoặc vấn đề chưa hợp lệ."
	}
	return "HOLD cho đến khi hoàn tất các mục chưa đánh dấu."
}

// --- counts and lock ---------------------------------------------------------------------------

// FinalQCCounts counts the errors, pending items and warnings among checks.
func FinalQCCounts(checks []FinalQCCheck) (errs, pending, warnings int) {
	for _, c := range checks {
		switch c.Level {
		case FQLevelError:
			errs++
		case FQLevelPending:
			pending++
		default:
			warnings++
		}
	}
	return
}

// FinalQCLockState is what decides whether the draft can be locked: its
// document (nil with no draft) and the runs whose result would land on it.
type FinalQCLockState struct {
	Doc            *FinalQC
	MeasureRunning bool
	ContentRunning bool
}

// FinalQCLockBlockers lists every reason the draft cannot be locked now;
// empty means it can. The Creator decides the gate, so the checks, the
// issues and the machine's gate never block: only a missing draft and a
// measure or AI review still running, whose result would find no draft.
// See ADR-0073.
func FinalQCLockBlockers(s FinalQCLockState) []string {
	out := []string{}
	if s.Doc == nil {
		return append(out, "Chưa có bản nháp final-qc.")
	}
	if s.MeasureRunning {
		out = append(out, "Đang đo video cuối.")
	}
	if s.ContentRunning {
		out = append(out, "AI đang đối chiếu nội dung.")
	}
	return out
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
