package domain

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Check codes of the motion-spec.
const (
	MSInputStale     = "MS-INPUT-STALE"
	MSBeatStale      = "MS-BEAT-STALE"
	MSCoverage       = "MS-COVERAGE"
	MSDurationValue  = "MS-DURATION-VALUE"
	MSNarrationFit   = "MS-NARRATION-FIT"
	MSTimeRange      = "MS-TIME-RANGE"
	MSStatic         = "MS-STATIC"
	MSAssetRef       = "MS-ASSET-REF"
	MSAssetPart      = "MS-ASSET-PART"
	MSAssetState     = "MS-ASSET-STATE"
	MSScriptRef      = "MS-SCRIPT-REF"
	MSSyncRange      = "MS-SYNC-RANGE"
	MSSyncOrder      = "MS-SYNC-ORDER"
	MSTransition     = "MS-TRANSITION"
	MSDuration       = "MS-DURATION"
	MSContinuity     = "MS-CONTINUITY"
	MotionLevelError = "error"
	MotionLevelWarn  = "warning"
)

// motionDurationTolerance is the smallest gap MS-DURATION reports, in seconds.
const motionDurationTolerance = 0.1

// MotionCheck is one finding of the motion-spec checks.
type MotionCheck struct {
	Code   string `json:"code"`
	Level  string `json:"level"`
	ShotID string `json:"shot_id"`
	BeatID string `json:"beat_id"`
	UnitID string `json:"unit_id"`
	Text   string `json:"text"`
}

// MotionCheckInput is what the checks read: the pinned inputs, the draft, its
// refs and the latest locked version of every input.
type MotionCheckInput struct {
	Sources MotionSources
	Doc     MotionSpec
	Refs    MotionInputRefs
	Latest  MotionSourceVersions
}

type motionChecker struct {
	in  MotionCheckInput
	out []MotionCheck
}

func (c *motionChecker) add(code, level string, s *MotionShot, unitID, format string, args ...any) {
	f := MotionCheck{Code: code, Level: level, UnitID: unitID, Text: fmt.Sprintf(format, args...)}
	if s != nil {
		f.ShotID, f.BeatID = s.ShotID, s.BeatID
		if f.UnitID == "" {
			f.UnitID = s.UnitID
		}
	}
	c.out = append(c.out, f)
}

func (c *motionChecker) errf(code string, s *MotionShot, format string, args ...any) {
	c.add(code, MotionLevelError, s, "", format, args...)
}

// MotionChecks runs every check of the motion-spec, with no AI. Errors block the
// lock; warnings do not. A shot that was never written (no motion and its beat
// has no hash yet) only reports MS-COVERAGE; a written shot with neither actions
// nor the static mark reports MS-STATIC.
// Flat start and end states carry no asset or state ids, so states are only
// compared key by key between shots (MS-CONTINUITY).
func MotionChecks(in MotionCheckInput) []MotionCheck {
	c := &motionChecker{in: in}
	c.inputs()
	c.beats()
	c.coverage()
	shots := in.Doc.Shots
	for i := range shots {
		s := &shots[i]
		if !c.written(s) {
			continue
		}
		c.shot(s)
		c.transition(i)
	}
	c.unitDurations()
	c.continuity()
	return c.out
}

func (c *motionChecker) inputs() {
	for _, name := range AllMotionInputs {
		pinned, latest := c.in.Refs.Of(name), c.in.Latest.Of(name)
		if pinned != latest {
			c.errf(MSInputStale, nil, "%s đã có v%d, bước này đang dùng v%d. Bấm “Dùng v%d” rồi chạy lại phần bị ảnh hưởng.",
				MotionInputFiles[name], latest, pinned, latest)
		}
	}
}

func (c *motionChecker) beats() {
	ids := make([]string, 0, len(c.in.Refs.Beats))
	for b := range c.in.Refs.Beats {
		ids = append(ids, b)
	}
	sort.Strings(ids)
	for _, b := range ids {
		if c.in.Refs.Beats[b].Hash != c.in.Sources.BeatHash(b) {
			c.out = append(c.out, MotionCheck{Code: MSBeatStale, Level: MotionLevelError, BeatID: b,
				Text: fmt.Sprintf("Beat %s viết từ input cũ. Làm lại hoặc xác nhận vẫn hợp.", b)})
		}
	}
}

func (c *motionChecker) coverage() {
	v := c.in.Sources.Versions.Storyboard
	inDoc := map[string]*MotionShot{}
	for i := range c.in.Doc.Shots {
		inDoc[c.in.Doc.Shots[i].ShotID] = &c.in.Doc.Shots[i]
	}
	inBoard := map[string]bool{}
	for _, sb := range c.in.Sources.Storyboard.Shots {
		inBoard[sb.ShotID] = true
		s, ok := inDoc[sb.ShotID]
		if !ok || !c.written(s) {
			ref := &MotionShot{ShotID: sb.ShotID, BeatID: sb.BeatID, UnitID: sb.UnitID}
			c.errf(MSCoverage, ref, "%s của storyboard v%d chưa có chuyển động.", sb.ShotID, v)
		}
	}
	for i := range c.in.Doc.Shots {
		s := &c.in.Doc.Shots[i]
		if !inBoard[s.ShotID] {
			c.errf(MSCoverage, s, "%s không còn trong storyboard v%d.", s.ShotID, v)
		}
	}
}

// written reports whether the AI or the Creator wrote the shot: it has motion,
// or its beat was applied or edited (the beat has a hash).
func (c *motionChecker) written(s *MotionShot) bool {
	if s.HasMotion() {
		return true
	}
	_, ok := c.in.Refs.Beats[s.BeatID]
	return ok
}

func (c *motionChecker) storyboardShot(id string) (DocumentShot, bool) {
	for _, s := range c.in.Sources.Storyboard.Shots {
		if s.ShotID == id {
			return s, true
		}
	}
	return DocumentShot{}, false
}

func (c *motionChecker) shot(s *MotionShot) {
	d := s.DurationSeconds
	if d <= 0 {
		c.errf(MSDurationValue, s, "%s · thời lượng phải lớn hơn 0 s.", s.ShotID)
	}
	if s.IsStatic && len(s.Actions) > 0 {
		c.errf(MSStatic, s, "%s · shot tĩnh không được có hành động.", s.ShotID)
	}
	if !s.IsStatic && len(s.Actions) == 0 {
		c.errf(MSStatic, s, "%s · chưa có hành động; đánh dấu shot tĩnh nếu cố ý.", s.ShotID)
	}
	sb, _ := c.storyboardShot(s.ShotID)
	inShot := map[string]bool{}
	for _, r := range sb.AssetRefs {
		inShot[r.AssetID] = true
	}
	mv, sv := c.in.Sources.Versions.AssetManifest, c.in.Sources.Versions.Storyboard
	for _, a := range s.Actions {
		if a.StartTimeSeconds >= a.EndTimeSeconds {
			c.errf(MSTimeRange, s, "%s · %s bắt đầu %s s, không trước lúc kết thúc %s s.", s.ShotID, a.ActionID, viSeconds(a.StartTimeSeconds), viSeconds(a.EndTimeSeconds))
		} else if a.EndTimeSeconds > d+durationEpsilon {
			c.errf(MSTimeRange, s, "%s · %s kết thúc %s s, vượt thời lượng %s s.", s.ShotID, a.ActionID, viSeconds(a.EndTimeSeconds), viSeconds(d))
		}
		asset, known := c.in.Sources.ManifestAsset(a.TargetAssetID)
		if !known {
			c.errf(MSAssetRef, s, "%s · %s dùng %s, không có trong asset-manifest v%d.", s.ShotID, a.ActionID, a.TargetAssetID, mv)
			continue
		}
		if !inShot[a.TargetAssetID] {
			c.errf(MSAssetRef, s, "%s · %s dùng %s, không có trong shot ở storyboard v%d.", s.ShotID, a.ActionID, a.TargetAssetID, sv)
		}
		if a.Part != "" && !assetHasPart(asset, a.Part) {
			c.errf(MSAssetPart, s, "%s · %s cử động bộ phận “%s”, %s không có bộ phận này.", s.ShotID, a.ActionID, a.Part, a.TargetAssetID)
		}
		if a.Type == MotionActionStateChange && !manifestHasState(asset, a.ToState) {
			c.errf(MSAssetState, s, "%s · %s “%s” không có trong state của %s.", s.ShotID, a.ActionID, a.ToState, a.TargetAssetID)
		}
	}
	c.sync(s)
}

func assetHasPart(a ManifestAsset, part string) bool {
	for _, p := range a.Parts {
		if p.Name == part {
			return true
		}
	}
	return false
}

func (c *motionChecker) sync(s *MotionShot) {
	order := c.in.Sources.LineOrder()
	own := map[string]bool{}
	for _, r := range s.ScriptRefs {
		own[r] = true
	}
	for _, m := range s.NarrationSync {
		switch {
		case !hasKey(order, m.ScriptRef):
			c.errf(MSScriptRef, s, "%s · %s không có trong script-final v%d.", s.ShotID, m.ScriptRef, c.in.Sources.Versions.Script)
		case !own[m.ScriptRef]:
			c.errf(MSScriptRef, s, "%s · %s không thuộc lời đọc của shot (%s).", s.ShotID, m.ScriptRef, strings.Join(s.ScriptRefs, ", "))
		}
		if m.SyncPointSeconds >= s.DurationSeconds {
			c.errf(MSSyncRange, s, "%s · mốc %s @ %s s nằm ngoài thời lượng %s s.", s.ShotID, m.ScriptRef, viSeconds(m.SyncPointSeconds), viSeconds(s.DurationSeconds))
		}
	}
	marks := append([]SyncMark{}, s.NarrationSync...)
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].SyncPointSeconds < marks[j].SyncPointSeconds })
	for i := 1; i < len(marks); i++ {
		a, b := marks[i-1], marks[i]
		oa, okA := order[a.ScriptRef]
		ob, okB := order[b.ScriptRef]
		if !okA || !okB {
			continue
		}
		if ob <= oa || b.SyncPointSeconds <= a.SyncPointSeconds {
			later, earlier := a, b
			if oa < ob {
				later, earlier = b, a
			}
			c.errf(MSSyncOrder, s, "%s · %s @ %s s đứng trước %s @ %s s, sai thứ tự lời đọc.", s.ShotID,
				later.ScriptRef, viSeconds(later.SyncPointSeconds), earlier.ScriptRef, viSeconds(earlier.SyncPointSeconds))
		}
	}
}

func hasKey(m map[string]int, k string) bool {
	_, ok := m[k]
	return ok
}

func (c *motionChecker) transition(i int) {
	shots := c.in.Doc.Shots
	s := &shots[i]
	t := s.TransitionOut
	if i == len(shots)-1 {
		if t != nil {
			c.errf(MSTransition, s, "%s là shot cuối, không có chuyển cảnh ra.", s.ShotID)
		}
		return
	}
	next := shots[i+1]
	if t == nil {
		c.errf(MSTransition, s, "%s · thiếu chuyển cảnh sang %s.", s.ShotID, next.ShotID)
		return
	}
	if t.TargetShotID != next.ShotID {
		c.errf(MSTransition, s, "%s · chuyển cảnh trỏ %s, shot kế tiếp là %s.", s.ShotID, t.TargetShotID, next.ShotID)
	}
	if next.UnitID != s.UnitID && t.SequenceRef != next.UnitID {
		c.errf(MSTransition, s, "%s · chuyển sang unit %s, phải ghi sequence_ref %s.", s.ShotID, next.UnitID, next.UnitID)
	}
	if next.UnitID == s.UnitID && t.SequenceRef != "" {
		c.errf(MSTransition, s, "%s · chuyển cảnh trong cùng unit, sequence_ref phải để trống.", s.ShotID)
	}
	if t.DurationSeconds > s.DurationSeconds {
		c.errf(MSTransition, s, "%s · chuyển cảnh %s s dài hơn shot %s s.", s.ShotID, viSeconds(t.DurationSeconds), viSeconds(s.DurationSeconds))
	}
}

func (c *motionChecker) unitDurations() {
	timing := BuildMotionTiming(c.in.Sources, c.in.Doc.Shots)
	for _, u := range timing.Units {
		if len(u.ShotIDs) == 0 {
			continue
		}
		f := MotionCheck{BeatID: u.BeatID, UnitID: u.UnitID}
		if u.DurationSeconds+durationEpsilon < u.NarrationMinS {
			f.Code, f.Level = MSNarrationFit, MotionLevelError
			f.Text = fmt.Sprintf("%s · các shot dài %s s, ngắn hơn lời đọc tối thiểu %s s.", u.UnitID, viSeconds(u.DurationSeconds), viSeconds(u.NarrationMinS))
			c.out = append(c.out, f)
		}
		if math.Abs(u.DurationSeconds-u.PlannedS) >= motionDurationTolerance-durationEpsilon {
			f.Code, f.Level = MSDuration, MotionLevelWarn
			f.Text = fmt.Sprintf("%s · các shot dài %s s, kế hoạch hình %s s.", u.UnitID, viSeconds(u.DurationSeconds), viSeconds(u.PlannedS))
			c.out = append(c.out, f)
		}
	}
	a, b := timing.TotalDurationSeconds, timing.TotalPlannedSeconds
	if b > 0 && math.Abs(a-b) >= motionDurationTolerance-durationEpsilon {
		c.out = append(c.out, MotionCheck{Code: MSDuration, Level: MotionLevelWarn,
			Text: fmt.Sprintf("Tổng %s s, kế hoạch hình %s s (lệch %d %%).", viSeconds(a), viSeconds(b), int(math.Round(math.Abs(a-b)/b*100)))})
	}
}

func (c *motionChecker) continuity() {
	shots := c.in.Doc.Shots
	for i := 0; i+1 < len(shots); i++ {
		s, n := &shots[i], shots[i+1]
		if !s.HasMotion() || !n.HasMotion() {
			continue
		}
		keys := make([]string, 0, len(s.EndState))
		for k := range s.EndState {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v2, ok := n.StartState[k]
			if !ok || v2 == s.EndState[k] {
				continue
			}
			c.add(MSContinuity, MotionLevelWarn, s, "", "%s → %s · %s kết thúc ở “%s” nhưng bắt đầu ở “%s”.",
				s.ShotID, n.ShotID, k, viValue(s.EndState[k]), viValue(v2))
		}
	}
}

// MotionErrorCount counts the findings that block the lock.
func MotionErrorCount(checks []MotionCheck) int {
	n := 0
	for _, c := range checks {
		if c.Level == MotionLevelError {
			n++
		}
	}
	return n
}
