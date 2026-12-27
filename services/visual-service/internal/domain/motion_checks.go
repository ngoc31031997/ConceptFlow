package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Check codes of the motion-spec.
const (
	MSInputStale    = "MS-INPUT-STALE"
	MSBeatStale     = "MS-BEAT-STALE"
	MSCoverage      = "MS-COVERAGE"
	MSDurationValue = "MS-DURATION-VALUE"
	MSNarrationFit  = "MS-NARRATION-FIT"
	MSTimeRange     = "MS-TIME-RANGE"
	MSStatic        = "MS-STATIC"
	MSAssetRef      = "MS-ASSET-REF"
	MSAssetPart     = "MS-ASSET-PART"
	MSAssetState    = "MS-ASSET-STATE"
	MSScriptRef     = "MS-SCRIPT-REF"
	MSSyncRange     = "MS-SYNC-RANGE"
	MSSyncOrder     = "MS-SYNC-ORDER"
	MSTransition    = "MS-TRANSITION"
	MSDuration      = "MS-DURATION"
	MSContinuity    = "MS-CONTINUITY"
	MSParams        = "MS-PARAMS"
	MSUnsupported   = "MS-UNSUPPORTED"
	MSOverlap       = "MS-OVERLAP"
	MSPlacement     = "MS-PLACEMENT"
	MSPositionTaken = "MS-POSITION-TAKEN"
	MSOutOfFrame    = "MS-OUT-OF-FRAME"
	MSStateSame     = "MS-STATE-SAME"
	MSAttach        = "MS-ATTACH"
	// MSPlacementOverlap: drawing the shot found an extra placement covering,
	// or covered by, other assets past the builder's limit.
	MSPlacementOverlap = "MS-PLACEMENT-OVERLAP"
	// MSAttachPart: drawing the shot found an attached placement on a part
	// its target does not draw.
	MSAttachPart     = "MS-ATTACH-PART"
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
// refs, the latest locked version of every input and, by action id, why the
// AI's params of an action were dropped.
type MotionCheckInput struct {
	Sources     MotionSources
	Doc         MotionSpec
	Refs        MotionInputRefs
	Latest      MotionSourceVersions
	ParamIssues map[string]string
}

type motionChecker struct {
	in  MotionCheckInput
	out []MotionCheck
	// kinds and frameAssets come from the pinned storyboard, states and parts
	// from the pinned asset-manifest; the staging rules read them.
	kinds       map[string]string
	types       map[string]string
	frameAssets map[string]DocumentAsset
	states      map[string][]string
	parts       map[string][]string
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
// Written shots also run the shot builder's staging rules (StagingFindings),
// at the levels step 16 gives them.
func MotionChecks(in MotionCheckInput) []MotionCheck {
	c := &motionChecker{in: in, kinds: map[string]string{}, types: map[string]string{}, frameAssets: map[string]DocumentAsset{}}
	for _, a := range in.Sources.Storyboard.Assets {
		c.kinds[a.AssetID], c.types[a.AssetID], c.frameAssets[a.AssetID] = a.Kind, a.Type, a
	}
	_, c.states = in.Sources.AssetViewsAndStates()
	c.parts = map[string][]string{}
	for _, a := range in.Sources.Manifest.Assets {
		c.parts[a.AssetID] = partNames(a)
	}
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
		c.params(s)
		c.staging(s)
		c.buildIssues(s)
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
			c.errf(MSAssetRef, s, "%s · %s dùng %s, không có trong shot ở storyboard v%d. Bấm “Sửa” để đổi sang asset của shot hoặc bỏ hành động này.", s.ShotID, a.ActionID, a.TargetAssetID, sv)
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

// params reports the actions with no params: an error when the AI wrote
// them wrong (ParamIssues), a warning on a moving shot otherwise, since step
// 16 will need them filled.
func (c *motionChecker) params(s *MotionShot) {
	for _, a := range s.Actions {
		if a.HasParams() {
			continue
		}
		if why, ok := c.in.ParamIssues[a.ActionID]; ok {
			c.errf(MSParams, s, "%s · %s (%s): AI ghi tham số sai (%s), chưa có tham số. Sửa tay hoặc bấm “AI sửa shot”.", s.ShotID, a.ActionID, a.Type, why)
			continue
		}
		if !s.IsStatic {
			c.add(MSParams, MotionLevelWarn, s, "", "%s · %s (%s) chưa có tham số; bước 16 sẽ cần AI hoặc Creator điền.", s.ShotID, a.ActionID, a.Type)
		}
	}
}

// buildIssues reports, as errors, the staging build issues rendering found
// when it last drew the shot as it stands (ShotBuildIssues).
func (c *motionChecker) buildIssues(s *MotionShot) {
	for _, issue := range ShotBuildIssues(c.in.ParamIssues, *s, c.in.Refs.MotionSourceVersions) {
		code := MSPlacementOverlap
		if issue.Code == BuildIssueAttachPartMissing {
			code = MSAttachPart
		}
		c.errf(code, s, "%s", StagingIssueWords(s.ShotID, issue, s.ExtraPlacements))
	}
}

// Staging build issues of step 13 are kept in the draft's param issues, under
// the key buildIssueKeyPrefix + shot id, as the JSON of a shotBuildRecord: the
// issues rendering found drawing the shot and the hash of what it drew. The
// record holds only while the shot and its pinned inputs still have that
// hash; any edit of the shot drops it until the next preview draws it again.
const buildIssueKeyPrefix = "build:"

type shotBuildRecord struct {
	Hash   string              `json:"hash"`
	Issues []ShotTimelineIssue `json:"issues"`
}

// shotBuildHash is the hash of what a drawn still of the shot depends on in
// the motion-spec: its duration, actions with their params, extra placements
// and the pinned input versions. The kit and the assets' step 11 code are not
// in it; the next preview draws them again. It is "" when the shot cannot be
// encoded, and then no record matches it.
func shotBuildHash(s MotionShot, v MotionSourceVersions) string {
	raw, err := json.Marshal(struct {
		Duration float64              `json:"duration"`
		Static   bool                 `json:"static"`
		Actions  []MotionAction       `json:"actions"`
		Extras   []ExtraPlacement     `json:"extras"`
		Versions MotionSourceVersions `json:"versions"`
	}{s.DurationSeconds, s.IsStatic, s.Actions, s.ExtraPlacements, v})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// IsBuildIssueKey reports whether a param-issues key holds a shot's staging
// build issues rather than an action's dropped params.
func IsBuildIssueKey(key string) bool { return strings.HasPrefix(key, buildIssueKeyPrefix) }

// RecordShotBuildIssues is a copy of issues where shot s's staging build
// issues are the ones of found (other codes are left out), recorded against
// the shot as it stands at the pinned versions v; with none, the shot's
// record is removed.
func RecordShotBuildIssues(issues map[string]string, s MotionShot, v MotionSourceVersions, found []ShotTimelineIssue) map[string]string {
	out := make(map[string]string, len(issues)+1)
	for k, why := range issues {
		out[k] = why
	}
	key := buildIssueKeyPrefix + s.ShotID
	delete(out, key)
	rec := shotBuildRecord{Hash: shotBuildHash(s, v), Issues: []ShotTimelineIssue{}}
	if rec.Hash == "" {
		return out
	}
	seen := map[ShotTimelineIssue]bool{}
	for _, issue := range found {
		k := issue
		k.Share = nil
		if IsStagingBuildIssue(issue.Code) && !seen[k] {
			seen[k] = true
			rec.Issues = append(rec.Issues, issue)
		}
	}
	if len(rec.Issues) == 0 {
		return out
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return out
	}
	out[key] = string(raw)
	return out
}

// ShotBuildIssues is the staging build issues recorded for shot s, when the
// record still matches the shot at the pinned versions v; nil otherwise.
func ShotBuildIssues(issues map[string]string, s MotionShot, v MotionSourceVersions) []ShotTimelineIssue {
	raw, ok := issues[buildIssueKeyPrefix+s.ShotID]
	if !ok {
		return nil
	}
	var rec shotBuildRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil || rec.Hash == "" || rec.Hash != shotBuildHash(s, v) {
		return nil
	}
	return rec.Issues
}

// placementRules are the staging rules that read the extra placements and
// the translate parameters; they run only on a shot whose actions all have
// params, so a shot reopened with no params yet goes on to step 16 as before.
var placementRules = map[StagingRule]bool{
	StagingPlacement: true, StagingPositionTaken: true, StagingNotInShot: true, StagingOutOfFrame: true,
}

// staging runs the shot builder's staging rules on the shot against its
// storyboard frame. A shot no longer in the storyboard has no frame to stage
// on; MS-COVERAGE already reports it.
func (c *motionChecker) staging(s *MotionShot) {
	frame, ok := c.storyboardShot(s.ShotID)
	if !ok {
		return
	}
	params := map[string]map[string]any{}
	for _, a := range s.Actions {
		if a.HasParams() {
			params[a.ActionID] = a.Params
		}
	}
	st := ShotStaging{Shot: *s, Layout: ShotFrameLayout(frame, c.frameAssets), Kinds: c.kinds, Types: c.types, Refs: frame.AssetRefs, States: c.states, Parts: c.parts,
		Params: func(id string) map[string]any { return params[id] }, ExtraPlacements: s.ExtraPlacements}
	all := s.HasAllParams()
	for _, f := range StagingFindings(st) {
		if !all && placementRules[f.Rule] {
			continue
		}
		code, text := c.stagingText(s.ShotID, f)
		c.add(code, f.Level, s, "", "%s", text)
	}
}

// stagingText words a staging finding as a step 13 item: its MS-* code and
// how to fix it in the motion-spec.
func (c *motionChecker) stagingText(shotID string, f StagingFinding) (string, string) {
	x := f.Facts
	switch f.Rule {
	case StagingUnsupportedBackdrop:
		return MSUnsupported, fmt.Sprintf("%s · %s: bộ dựng chưa làm được hành động trên nền %s. Đổi đích hoặc bỏ hành động.", shotID, f.ActionID, x.AssetID)
	case StagingUnsupportedPartState:
		return MSUnsupported, fmt.Sprintf("%s · %s: bộ dựng chưa đổi trạng thái riêng một bộ phận (“%s”). Đổi sang cả tài sản hoặc bỏ hành động.", shotID, f.ActionID, x.Part)
	case StagingUnsupportedPersonPart:
		return MSUnsupported, fmt.Sprintf("%s · %s: bộ dựng chưa cử động riêng bộ phận cơ thể “%s” của hình người %s. Đổi sang cả tài sản hoặc bỏ hành động.", shotID, f.ActionID, x.Part, x.AssetID)
	case StagingPlacement:
		return MSPlacement, fmt.Sprintf("%s · %s dùng %s, khung storyboard không đặt tài sản này. Thêm chỗ đặt cho nó, hoặc đặt nó vào bố cục ở bước 11.", shotID, f.ActionID, x.AssetID)
	case StagingPositionTaken:
		return MSPositionTaken, fmt.Sprintf("%s · %s đặt ở “%s”, vị trí này đã có %s.", shotID, x.AssetID, x.Position, x.OtherAssetID)
	case StagingNotInShot:
		return MSPositionTaken, fmt.Sprintf("%s · %s không có trong shot ở storyboard v%d.", shotID, x.AssetID, c.in.Sources.Versions.Storyboard)
	case StagingAttachTarget:
		return MSAttach, fmt.Sprintf("%s · %s gắn vào %s, nhưng shot không đặt %s. Gắn vào tài sản có trong khung, hoặc đặt nó vào một vị trí.", shotID, x.AssetID, x.TargetAssetID, x.TargetAssetID)
	case StagingAttachChain:
		return MSAttach, fmt.Sprintf("%s · %s gắn vào %s, mà %s cũng đang gắn vào tài sản khác. Gắn thẳng vào tài sản được đặt trong khung.", shotID, x.AssetID, x.TargetAssetID, x.TargetAssetID)
	case StagingAttachPart:
		return MSAttach, fmt.Sprintf("%s · %s gắn vào bộ phận “%s” của %s, nhưng %s không có bộ phận này. Chọn một bộ phận của nó hoặc để trống để gắn vào cả tài sản.", shotID, x.AssetID, x.Part, x.TargetAssetID, x.TargetAssetID)
	case StagingOverlap:
		return MSOverlap, fmt.Sprintf("%s · %s và %s cùng đổi %s của %s%s trong %s–%s s.", shotID, x.FirstActionID, f.ActionID, x.Property, x.AssetID, partSuffix(x.Part), viSeconds(x.From), viSeconds(x.To))
	case StagingOutOfFrame:
		return MSOutOfFrame, fmt.Sprintf("%s · %s: tâm %s kết thúc ngoài khung (%s, %s).", shotID, f.ActionID, x.AssetID, viNumber(x.X), viNumber(x.Y))
	case StagingStateSame:
		return MSStateSame, fmt.Sprintf("%s · %s đổi %s sang “%s”, nhưng nó đang ở trạng thái này.", shotID, f.ActionID, x.AssetID, x.State)
	}
	panic(fmt.Sprintf("staging rule %q has no step 13 wording", f.Rule))
}

// AssetViewsAndStates are each manifest asset's views and state ids in
// order, as the timeline rules read them.
func (src MotionSources) AssetViewsAndStates() (map[string][]string, map[string][]string) {
	views, states := map[string][]string{}, map[string][]string{}
	for _, a := range src.Manifest.Assets {
		views[a.AssetID] = append([]string{}, a.Views...)
		ids := make([]string, 0, len(a.States))
		for _, st := range a.States {
			ids = append(ids, st.StateID)
		}
		states[a.AssetID] = ids
	}
	return views, states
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

// transition checks the parts of a shot's transition the Creator chooses. Its
// target, its sequence_ref and the last shot having none are written by the
// machine (MotionSpec.LinkTransitions), so they are not checked here.
func (c *motionChecker) transition(i int) {
	shots := c.in.Doc.Shots
	s := &shots[i]
	t := s.TransitionOut
	if i == len(shots)-1 {
		return
	}
	if t == nil {
		c.errf(MSTransition, s, "%s · thiếu chuyển cảnh sang %s. Bấm “Sửa” để chọn kiểu chuyển cảnh.", s.ShotID, shots[i+1].ShotID)
		return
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
