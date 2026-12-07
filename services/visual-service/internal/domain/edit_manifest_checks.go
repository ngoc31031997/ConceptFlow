package domain

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Check codes of step 18.
const (
	EDInputStale        = "ED-INPUT-STALE"
	EDChain             = "ED-CHAIN"
	EDNotApproved       = "ED-NOT-APPROVED"
	EDTransition        = "ED-TRANSITION"
	EDNarrationMissing  = "ED-NARRATION-MISSING"
	EDNarrationOut      = "ED-NARRATION-OUT"
	EDNoBuild           = "ED-NO-BUILD"
	EDBuildFailed       = "ED-BUILD-FAILED"
	EDBuildStale        = "ED-BUILD-STALE"
	EDDuration          = "ED-DURATION"
	EDNotReviewed       = "ED-NOT-REVIEWED"
	EDTransitionEdited  = "ED-TRANSITION-EDITED"
	EDVoiceOverlap      = "ED-VO-OVERLAP"
	EDVoiceOverrun      = "ED-VO-OVERRUN"
	EDFreeze            = "ED-FREEZE"
	editIDsJoin         = ", "
	editNarrationCutEps = 0.001
)

// Levels of a step 18 check: an error and a pending item (work not done yet)
// block the lock, a warning does not.
const (
	EditLevelError   = "error"
	EditLevelPending = "pending"
	EditLevelWarn    = "warning"
)

// editBuildBlocking are the codes that refuse a build (409 checks_failed).
var editBuildBlocking = map[string]bool{EDInputStale: true, EDChain: true, EDNotApproved: true, EDTransition: true,
	EDNarrationMissing: true, EDNarrationOut: true}

// BlocksEditBuild reports whether a finding with this code refuses a build.
func BlocksEditBuild(code string) bool { return editBuildBlocking[code] }

// Names of the parts of the timeline a stale build was made from.
const (
	editPartTransition = "chuyển cảnh"
	editPartShot       = "shot"
	editPartNarration  = "lời dẫn"
	editPartRender     = "cài đặt render"
)

// EditCheck is one finding of the step 18 checks. ShotID and LineID are ""
// for findings about the whole step.
type EditCheck struct {
	Code   string `json:"code"`
	Level  string `json:"level"`
	ShotID string `json:"shot_id"`
	LineID string `json:"line_id"`
	Text   string `json:"text"`
}

// EditChain is what is locked now upstream of the pins: the latest
// shot-review, animation-production, motion-spec and script.
type EditChain struct {
	LatestShotReview int
	LatestAnimation  int
	LatestMotion     int
	LatestScript     int
}

// EditBuildState is where the draft's builds stand against the timeline now.
// Latest is the newest build that was not cancelled; LatestReady the newest
// ready one; Current is LatestReady when it was made from the timeline and
// narration of now and has the timeline's length (the build that may be
// approved), nil otherwise.
type EditBuildState struct {
	Latest        *EditBuild
	LatestReady   *EditBuild
	Current       *EditBuild
	TimelineHash  string
	NarrationHash string
}

// EditCheckInput is what the checks read: the pins and the chain now, the
// timeline rows, the shots the pinned shot-review approved, the pinned
// motion-spec, the voice report of the clips' lines and the narration placed
// from it, the draft version's builds (newest first) and the approval.
type EditCheckInput struct {
	ProjectID      string
	Version        int
	Refs           EditSourceVersions
	Chain          EditChain
	Rows           []EditTimelineRow
	Approved       map[string]bool
	Motion         MotionSpec
	LineIDs        []string
	Voice          VoiceReport
	Lines          []EditNarrationLine
	RenderSettings RenderSettings
	Builds         []EditBuild
	Approval       *EditApproval
	Now            time.Time
	Timeout        time.Duration
}

// durationOK reports whether a build's length is within one frame of the timeline.
func (in EditCheckInput) durationOK(b EditBuild) bool {
	if in.RenderSettings.FPS <= 0 {
		return true
	}
	return math.Abs(b.DurationSeconds-EditTotalSeconds(in.Rows)) <= 1/float64(in.RenderSettings.FPS)+1e-9
}

// BuildState finds the draft's latest, latest ready and current builds.
func (in EditCheckInput) BuildState() EditBuildState {
	st := EditBuildState{TimelineHash: EditTimelineHash(in.Rows, in.RenderSettings), NarrationHash: EditNarrationHash(in.Voice.VoiceID, in.Lines)}
	for i := range in.Builds {
		b := &in.Builds[i]
		if b.Status == BuildCancelled {
			continue
		}
		if st.Latest == nil {
			st.Latest = b
		}
		if b.Status == BuildReady && st.LatestReady == nil {
			st.LatestReady = b
		}
	}
	if r := st.LatestReady; r != nil && r.TimelineHash == st.TimelineHash && r.NarrationHash == st.NarrationHash && in.durationOK(*r) {
		st.Current = r
	}
	return st
}

// EditChecks runs every rule of step 18 with no AI.
func EditChecks(in EditCheckInput) []EditCheck {
	out := []EditCheck{}
	add := func(code, level, shotID, lineID, text string) {
		out = append(out, EditCheck{Code: code, Level: level, ShotID: shotID, LineID: lineID, Text: text})
	}
	if m, n := in.Chain.LatestShotReview, in.Refs.ShotReview; m > n {
		add(EDInputStale, EditLevelError, "", "", fmt.Sprintf("%s đã chốt v%d, bước này đang dùng v%d. Bấm “Dùng v%d”.", EditInputFiles[EDInputShotReview], m, n, m))
	}
	if m, k := in.Chain.LatestAnimation, in.Refs.AnimationProduction; m > k {
		add(EDChain, EditLevelError, "", "", fmt.Sprintf("%s đã chốt v%d, shot-review v%d duyệt trên v%d. Mở bước 17, dùng bản mới rồi chốt lại.",
			EditInputFiles[EDInputAnimationProduction], m, in.Refs.ShotReview, k))
	}
	if m, k := in.Chain.LatestMotion, in.Refs.MotionSpec; m > k {
		add(EDChain, EditLevelError, "", "", fmt.Sprintf("%s đã chốt v%d, animation-production v%d render theo v%d. Mở bước 16, render lại rồi chốt lại.",
			EditInputFiles[EDInputMotionSpec], m, in.Refs.AnimationProduction, k))
	}
	if m, k := in.Chain.LatestScript, in.Refs.Script; m > k {
		add(EDChain, EditLevelError, "", "", fmt.Sprintf("%s đã chốt v%d, motion-spec v%d theo v%d. Mở bước 13 và chốt lại chuỗi bước 13–17.",
			EditInputFiles[EDInputScript], m, in.Refs.MotionSpec, k))
	}

	notApproved := []string{}
	for _, r := range in.Rows {
		if !in.Approved[r.ShotID] {
			notApproved = append(notApproved, r.ShotID)
		}
	}
	if len(notApproved) > 0 {
		add(EDNotApproved, EditLevelError, "", "", fmt.Sprintf("%s chưa được duyệt ở bước 17 (shot-review v%d); picture lock chỉ ghép shot đã duyệt. Duyệt ở bước 17, hoặc sửa ở bước 16 rồi duyệt.",
			strings.Join(notApproved, editIDsJoin), in.Refs.ShotReview))
	}
	for i := range in.Rows {
		for _, text := range transitionProblems(in.Rows, i) {
			add(EDTransition, EditLevelError, in.Rows[i].ShotID, "", text)
		}
	}

	out = append(out, narrationChecks(in)...)
	out = append(out, buildChecks(in)...)

	motion := motionShotByID(in.Motion)
	for i, r := range in.Rows {
		if r.TransitionType == "" || i+1 >= len(in.Rows) {
			continue
		}
		next := in.Rows[i+1].ShotID
		if r.TransitionSource == TransitionSourceCreator {
			orig := "không có chuyển cảnh"
			t0 := motion[r.ShotID].TransitionOut
			if t0 != nil {
				orig = t0.Type + " " + viSec(t0.DurationSeconds) + " s"
			}
			if t0 == nil || t0.Type != r.TransitionType || round3(t0.DurationSeconds) != round3(r.TransitionSeconds) {
				add(EDTransitionEdited, EditLevelWarn, r.ShotID, "", fmt.Sprintf("%s → %s: %s %s s, motion-spec v%d ghi %s.",
					r.ShotID, next, r.TransitionType, viSec(r.TransitionSeconds), in.Refs.MotionSpec, orig))
			}
		}
		if r.TransitionType != MotionTransitionCut {
			add(EDFreeze, EditLevelWarn, r.ShotID, "", fmt.Sprintf("%s → %s: %s %s s giữ khung cuối %s và khung đầu %s mỗi bên %s s.",
				r.ShotID, next, r.TransitionType, viSec(r.TransitionSeconds), r.ShotID, next, viSec(r.TransitionSeconds/2)))
		}
	}
	return out
}

// transitionProblems lists what is wrong with the transition out of clip i:
// a missing one between two clips, one on the last clip, a cut with a length,
// a fade or dissolve with none or longer than a clip it joins.
func transitionProblems(rows []EditTimelineRow, i int) []string {
	r := rows[i]
	if i == len(rows)-1 {
		if r.TransitionType != "" {
			return []string{fmt.Sprintf("%s · clip cuối không có chuyển cảnh.", r.ShotID)}
		}
		return nil
	}
	next := rows[i+1]
	switch {
	case r.TransitionType == "":
		return []string{fmt.Sprintf("%s · thiếu chuyển cảnh sang %s.", r.ShotID, next.ShotID)}
	case !oneOf(r.TransitionType, EditTransitionTypes):
		return []string{fmt.Sprintf("%s · chuyển cảnh %q không thuộc %s.", r.ShotID, r.TransitionType, strings.Join(EditTransitionTypes, ", "))}
	case r.TransitionType == MotionTransitionCut:
		if r.TransitionSeconds != 0 {
			return []string{fmt.Sprintf("%s · cut không có thời lượng.", r.ShotID)}
		}
		return nil
	case r.TransitionSeconds <= 0:
		return []string{fmt.Sprintf("%s · %s cần thời lượng lớn hơn 0 s.", r.ShotID, r.TransitionType)}
	}
	out := []string{}
	for _, c := range []EditTimelineRow{r, next} {
		if r.TransitionSeconds > c.DurationSeconds+1e-9 {
			out = append(out, fmt.Sprintf("%s · %s %s s dài hơn %s (%s s).", r.ShotID, r.TransitionType, viSec(r.TransitionSeconds), c.ShotID, viSec(c.DurationSeconds)))
		}
	}
	return out
}

// narrationChecks reports lines without a ready voice, lines cut off by the
// end of the timeline, and lines that overlap or run past their shot.
func narrationChecks(in EditCheckInput) []EditCheck {
	out := []EditCheck{}
	states := map[string]string{}
	for _, l := range in.Voice.Lines {
		states[l.LineID] = l.State
	}
	missing, reading := []string{}, []string{}
	for _, id := range in.LineIDs {
		switch states[id] {
		case VoiceReady:
		case VoicePending, VoiceRunning:
			reading = append(reading, id)
		default:
			missing = append(missing, id)
		}
	}
	n := len(in.LineIDs)
	if len(missing) > 0 {
		out = append(out, EditCheck{Code: EDNarrationMissing, Level: EditLevelError, Text: fmt.Sprintf("Lời dẫn còn thiếu %d/%d câu: %s. Bấm “Đọc câu còn thiếu”.",
			len(missing), n, strings.Join(missing, editIDsJoin))})
	}
	if len(reading) > 0 {
		out = append(out, EditCheck{Code: EDNarrationMissing, Level: EditLevelError, Text: fmt.Sprintf("Lời dẫn đang đọc %d/%d câu.", len(reading), n)})
	}
	total := EditTotalSeconds(in.Rows)
	for _, l := range in.Lines {
		switch {
		case l.StartSeconds >= total:
			out = append(out, EditCheck{Code: EDNarrationOut, Level: EditLevelError, ShotID: l.ShotID, LineID: l.LineID,
				Text: fmt.Sprintf("%s bắt đầu ở %s s, timeline chỉ dài %s s.", l.LineID, viSec(l.StartSeconds), viSec(total))})
		case l.EndSeconds() > total+editNarrationCutEps:
			out = append(out, EditCheck{Code: EDNarrationOut, Level: EditLevelError, ShotID: l.ShotID, LineID: l.LineID,
				Text: fmt.Sprintf("%s đọc tới %s s, timeline hết ở %s s; lời bị cắt.", l.LineID, viSec(l.EndSeconds()), viSec(total))})
		}
	}
	ends := map[string]float64{}
	for _, r := range in.Rows {
		ends[r.ShotID] = r.RecordOutSeconds
	}
	placed := make([]PlacedLine, 0, len(in.Lines))
	for _, l := range in.Lines {
		placed = append(placed, PlacedLine{LineID: l.LineID, ShotID: l.ShotID, StartSeconds: l.StartSeconds, DurationSeconds: l.DurationSeconds})
	}
	overlaps, overruns := voiceTiming(placed, ends)
	for _, o := range overlaps {
		out = append(out, EditCheck{Code: EDVoiceOverlap, Level: EditLevelWarn, ShotID: o.line.ShotID, LineID: o.line.LineID,
			Text: fmt.Sprintf("%s · %s bắt đầu %s s, %s còn đọc tới %s s.", o.line.ShotID, o.line.LineID, viSec(o.line.StartSeconds), o.prev.LineID, viSec(o.prev.EndSeconds()))})
	}
	for _, o := range overruns {
		out = append(out, EditCheck{Code: EDVoiceOverrun, Level: EditLevelWarn, ShotID: o.line.ShotID, LineID: o.line.LineID,
			Text: fmt.Sprintf("%s · lời đọc tới %s s, shot hết ở %s s.", o.line.ShotID, viSec(o.line.EndSeconds()), viSec(o.shotEnd))})
	}
	return out
}

// buildChecks reports where the draft's picture lock stands: none ready, the
// newest one failed, the ready one made from another timeline or of another
// length, or not approved.
func buildChecks(in EditCheckInput) []EditCheck {
	out := []EditCheck{}
	st := in.BuildState()
	if l := st.Latest; l != nil {
		switch {
		case l.Status == BuildFailed:
			out = append(out, EditCheck{Code: EDBuildFailed, Level: EditLevelError, Text: fmt.Sprintf("Bản dựng b%d lỗi: %s", l.BuildNo, l.Error)})
		case l.TimedOut(in.Now, in.Timeout):
			out = append(out, EditCheck{Code: EDBuildFailed, Level: EditLevelError, Text: fmt.Sprintf("Bản dựng b%d lỗi: %s", l.BuildNo, EditTimeoutMessage(in.Timeout))})
		}
	}
	r := st.LatestReady
	if r == nil {
		return append(out, EditCheck{Code: EDNoBuild, Level: EditLevelPending, Text: "Chưa dựng picture lock. Bấm “Dựng picture lock”."})
	}
	if r.TimelineHash != st.TimelineHash || r.NarrationHash != st.NarrationHash {
		parts := staleParts(in, *r, st.NarrationHash)
		out = append(out, EditCheck{Code: EDBuildStale, Level: EditLevelError, Text: fmt.Sprintf("Picture lock b%d dựng từ timeline cũ (%s đã đổi). Dựng lại.",
			r.BuildNo, strings.Join(parts, editIDsJoin))})
	}
	if !in.durationOK(*r) {
		out = append(out, EditCheck{Code: EDDuration, Level: EditLevelError, Text: fmt.Sprintf("Picture lock b%d dài %s s, timeline %s s, lệch hơn một khung hình.",
			r.BuildNo, viSec(r.DurationSeconds), viSec(EditTotalSeconds(in.Rows)))})
	}
	if c := st.Current; c != nil && (in.Approval == nil || in.Approval.BuildNo != c.BuildNo) {
		out = append(out, EditCheck{Code: EDNotReviewed, Level: EditLevelPending, Text: fmt.Sprintf("Chưa duyệt picture lock b%d. Xem video rồi bấm “Duyệt”.", c.BuildNo)})
	}
	return out
}

// EditTimeoutMessage is the error shown for a build with no outcome after timeout.
func EditTimeoutMessage(timeout time.Duration) string {
	return fmt.Sprintf("Không nhận được kết quả dựng sau %d phút. Dựng lại.", int(timeout.Minutes()))
}

// staleParts names what changed between a build's plan and the timeline now.
func staleParts(in EditCheckInput, b EditBuild, narrationHash string) []string {
	now := BuildPictureLockPlan(in.ProjectID, in.Version, b.BuildNo, in.Rows, in.RenderSettings, in.Lines)
	type shotKey struct {
		ShotID, VideoPath string
		In, Out, Record   float64
	}
	shots := func(p PictureLockPlan) []shotKey {
		out := make([]shotKey, 0, len(p.Clips))
		for _, c := range p.Clips {
			out = append(out, shotKey{c.ShotID, c.VideoPath, c.SourceInSeconds, c.SourceOutSeconds, c.RecordInSeconds})
		}
		return out
	}
	transitions := func(p PictureLockPlan) []string {
		out := make([]string, 0, len(p.Clips))
		for _, c := range p.Clips {
			t := ""
			if c.TransitionOut != nil {
				t = fmt.Sprintf("%s:%g", c.TransitionOut.Type, c.TransitionOut.DurationSeconds)
			}
			out = append(out, c.ShotID+"|"+t)
		}
		return out
	}
	parts := []string{}
	if hashJSON(transitions(b.Plan)) != hashJSON(transitions(now)) {
		parts = append(parts, editPartTransition)
	}
	if hashJSON(shots(b.Plan)) != hashJSON(shots(now)) {
		parts = append(parts, editPartShot)
	}
	if b.NarrationHash != narrationHash {
		parts = append(parts, editPartNarration)
	}
	o, n := b.Plan.Output, now.Output
	if o.Width != n.Width || o.Height != n.Height || o.FPS != n.FPS {
		parts = append(parts, editPartRender)
	}
	if len(parts) == 0 {
		parts = append(parts, editPartRender)
	}
	return parts
}

// EditCounts counts the errors, pending items and warnings among checks.
func EditCounts(checks []EditCheck) (errs, pending, warnings int) {
	for _, c := range checks {
		switch c.Level {
		case EditLevelError:
			errs++
		case EditLevelPending:
			pending++
		default:
			warnings++
		}
	}
	return
}

// EditBuildBlockers keeps the findings that refuse a build.
func EditBuildBlockers(checks []EditCheck) []EditCheck {
	out := []EditCheck{}
	for _, c := range checks {
		if BlocksEditBuild(c.Code) {
			out = append(out, c)
		}
	}
	return out
}

// EditLockState is what decides whether the draft can be locked. RunBlocker is
// why the step cannot run ("" when it can); Previous is the latest locked
// document, nil when none.
type EditLockState struct {
	Draft        *EditManifest
	RunBlocker   string
	Checks       []EditCheck
	BuildRunning bool
	Previous     *EditManifest
}

// EditLockBlockers lists every reason the draft cannot be locked; empty means
// it can. The second value is true when the only reason is that nothing
// changed since the previous lock.
func EditLockBlockers(s EditLockState) ([]string, bool) {
	out := []string{}
	if s.Draft == nil {
		return append(out, "Chưa có bản nháp edit-manifest."), false
	}
	if s.RunBlocker != "" {
		out = append(out, s.RunBlocker)
	}
	errs, _, _ := EditCounts(s.Checks)
	if errs > 0 {
		out = append(out, fmt.Sprintf("Còn %s lỗi máy kiểm.", viCount(errs)))
	}
	for _, c := range s.Checks {
		if c.Level == EditLevelPending {
			out = append(out, c.Text)
		}
	}
	if s.BuildRunning {
		out = append(out, "Picture lock đang dựng.")
	}
	if s.Previous != nil && SameEditManifest(*s.Draft, *s.Previous) {
		out = append(out, fmt.Sprintf("Không có thay đổi so với v%d.", s.Previous.Version))
		return out, len(out) == 1
	}
	return out, false
}
