package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Fixed values of the shot-review.json document (step 17).
const (
	ShotReviewSchemaVersion = "1.0"
	ShotReviewInReview      = "in_review"
	ShotReviewLocked        = "locked"
	// ShotReviewer is who approves the shots for the edit.
	ShotReviewer = "creator"
)

// Row statuses of shot_review_versions.
const (
	ShotReviewRowDraft  = "draft"
	ShotReviewRowLocked = "locked"
)

// Decisions of one shot: pending until the Creator watches it; only approve
// sends the shot on to the edit.
const (
	ShotPending = "pending"
	ShotApprove = "approve"
	ShotRevise  = "revise"
	ShotBlocked = "blocked"
)

// Who an issue history entry is by: the Creator's actions, and what the
// machine recorded (a new render, a measurement).
const (
	reviewByUser    = ShotReviewer
	reviewByMachine = "machine"
)

// ShotDecisions are the decisions the Creator may set.
var ShotDecisions = []string{ShotPending, ShotApprove, ShotRevise, ShotBlocked}

// shotDecisionLabels names the decisions as the screen does.
var shotDecisionLabels = map[string]string{ShotApprove: "Duyệt", ShotRevise: "Cần sửa", ShotBlocked: "Bị chặn", ShotPending: "Chưa xem"}

// Severities of a shot issue: critical and major block the lock.
const (
	ShotIssueCritical = "critical"
	ShotIssueMajor    = "major"
	ShotIssueMinor    = "minor"
)

// ShotIssueSeverities are the severities in the order of their weight.
var ShotIssueSeverities = []string{ShotIssueCritical, ShotIssueMajor, ShotIssueMinor}

// Statuses of a shot issue: fixing is open while step 16 makes a new render.
const (
	ShotIssueOpen   = "open"
	ShotIssueFixing = "fixing"
	ShotIssueClosed = "closed"
)

// IssueSourceMachine is the source of an issue the measurement raised.
const IssueSourceMachine = "machine"

// Events of an issue's history.
const (
	IssueCreated      = "created"
	IssueEdited       = "edited"
	IssueFixRequested = "fix_requested"
	IssueRendered     = "rendered"
	IssueMeasured     = "measured"
	IssueClosed       = "closed"
	IssueReopened     = "reopened"
)

// ShotReviewFixStep is the step that fixes a shot.
const ShotReviewFixStep = 16

// ShotReviewInputName names one input box of step 17.
type ShotReviewInputName string

// The inputs of step 17 in screen order. motion-spec and storyboard are read
// at the versions the pinned animation-production pins, the visual concept at
// the version that storyboard pins.
const (
	SRInputAnimationProduction ShotReviewInputName = "animation_production"
	SRInputMotionSpec          ShotReviewInputName = "motion_spec"
	SRInputStoryboard          ShotReviewInputName = "storyboard"
	SRInputVisualConcept       ShotReviewInputName = "visual_concept"
)

// ShotReviewInputs are the input boxes of the screen, in order.
var ShotReviewInputs = []ShotReviewInputName{SRInputAnimationProduction, SRInputMotionSpec, SRInputStoryboard, SRInputVisualConcept}

// ShotReviewInputSteps is the step of the flow that makes each input.
var ShotReviewInputSteps = map[ShotReviewInputName]int{
	SRInputAnimationProduction: 16, SRInputMotionSpec: 13, SRInputStoryboard: 11, SRInputVisualConcept: 8,
}

// ShotReviewInputFiles names each input as the Creator knows it.
var ShotReviewInputFiles = map[ShotReviewInputName]string{
	SRInputAnimationProduction: "animation-production.json", SRInputMotionSpec: "motion-spec.json",
	SRInputStoryboard: "storyboard.json", SRInputVisualConcept: "visual-concept.json",
}

// ShotReviewSourceVersions are the inputs a draft pins (input_refs) and a
// locked document records (source_versions). Only AnimationProduction is
// chosen; the others are copied from the chain it pins.
type ShotReviewSourceVersions struct {
	AnimationProduction int `json:"animation_production"`
	MotionSpec          int `json:"motion_spec"`
	Storyboard          int `json:"storyboard"`
	VisualConcept       int `json:"visual_concept"`
	AssetProduction     int `json:"asset_production"`
}

// TimeSegment is a stretch of a video, in seconds from its start.
type TimeSegment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Length is how long the segment lasts.
func (s TimeSegment) Length() float64 { return s.End - s.Start }

// ShotMeasurement is what rendering measured of one mp4: raw numbers, no verdict.
type ShotMeasurement struct {
	DurationSeconds float64       `json:"duration_seconds"`
	FPS             float64       `json:"fps"`
	Width           int           `json:"width"`
	Height          int           `json:"height"`
	HasVideo        bool          `json:"has_video"`
	HasAudio        bool          `json:"has_audio"`
	VideoCodec      string        `json:"video_codec"`
	BlackSegments   []TimeSegment `json:"black_segments"`
	FreezeSegments  []TimeSegment `json:"freeze_segments"`
}

// ShotMeasure is the last measurement of a shot's render as the document keeps it.
type ShotMeasure struct {
	RenderVersion   int           `json:"render_version"`
	MeasuredAt      time.Time     `json:"measured_at"`
	DurationSeconds float64       `json:"duration_seconds"`
	FPS             float64       `json:"fps"`
	Width           int           `json:"width"`
	Height          int           `json:"height"`
	HasVideo        bool          `json:"has_video"`
	HasAudio        bool          `json:"has_audio"`
	BlackSegments   []TimeSegment `json:"black_segments"`
	FreezeSegments  []TimeSegment `json:"freeze_segments"`
}

// NewShotMeasure keeps a measurement of render version k taken at at.
func NewShotMeasure(m ShotMeasurement, renderVersion int, at time.Time) ShotMeasure {
	out := ShotMeasure{RenderVersion: renderVersion, MeasuredAt: at, DurationSeconds: m.DurationSeconds, FPS: m.FPS,
		Width: m.Width, Height: m.Height, HasVideo: m.HasVideo, HasAudio: m.HasAudio,
		BlackSegments: m.BlackSegments, FreezeSegments: m.FreezeSegments}
	if out.BlackSegments == nil {
		out.BlackSegments = []TimeSegment{}
	}
	if out.FreezeSegments == nil {
		out.FreezeSegments = []TimeSegment{}
	}
	return out
}

// ReviewShot is the review of one shot of the pinned animation-production.
type ReviewShot struct {
	ShotID                string       `json:"shot_id"`
	RenderPath            string       `json:"render_path"`
	RenderVersion         int          `json:"render_version"`
	Decision              string       `json:"decision"`
	ReviewedRenderVersion *int         `json:"reviewed_render_version"`
	Note                  string       `json:"note"`
	DecidedAt             *time.Time   `json:"decided_at"`
	Measure               *ShotMeasure `json:"measure"`
	MeasureError          string       `json:"measure_error"`
}

// NeedsMeasure reports whether the shot's current render has no measurement.
func (s ReviewShot) NeedsMeasure() bool {
	return s.Measure == nil || s.Measure.RenderVersion != s.RenderVersion
}

// IssueEvent is one entry of an issue's history.
type IssueEvent struct {
	At            time.Time `json:"at"`
	Event         string    `json:"event"`
	By            string    `json:"by"`
	RenderVersion int       `json:"render_version"`
	Note          string    `json:"note"`
}

// ShotIssue is one row of shot-review-log.csv, with the fields that extend it.
type ShotIssue struct {
	IssueID       string       `json:"issue_id"`
	ShotID        string       `json:"shot_id"`
	Severity      string       `json:"severity"`
	Issue         string       `json:"issue"`
	Action        string       `json:"action"`
	Status        string       `json:"status"`
	Source        string       `json:"source"`
	Rule          string       `json:"rule"`
	FixNote       string       `json:"fix_note"`
	RenderVersion int          `json:"render_version"`
	CreatedAt     time.Time    `json:"created_at"`
	ClosedAt      *time.Time   `json:"closed_at"`
	History       []IssueEvent `json:"history"`
}

// Unclosed reports whether the issue is open or being fixed.
func (is ShotIssue) Unclosed() bool {
	return is.Status == ShotIssueOpen || is.Status == ShotIssueFixing
}

// Blocking reports whether the issue is critical or major and not closed.
func (is ShotIssue) Blocking() bool {
	return is.Unclosed() && (is.Severity == ShotIssueCritical || is.Severity == ShotIssueMajor)
}

// FixRequested reports whether the issue was ever sent to step 16.
func (is ShotIssue) FixRequested() bool {
	_, ok := is.lastFixRender()
	return ok
}

// lastFixRender is the render version at the issue's latest fix request.
func (is ShotIssue) lastFixRender() (int, bool) {
	for i := len(is.History) - 1; i >= 0; i-- {
		if is.History[i].Event == IssueFixRequested {
			return is.History[i].RenderVersion, true
		}
	}
	return 0, false
}

// DecisionCounts counts the shots per decision.
type DecisionCounts struct {
	Approve int `json:"approve"`
	Revise  int `json:"revise"`
	Blocked int `json:"blocked"`
	Pending int `json:"pending"`
}

// SeverityCounts counts the open or fixing issues per severity.
type SeverityCounts struct {
	Critical int `json:"critical"`
	Major    int `json:"major"`
	Minor    int `json:"minor"`
}

// ApprovalSummary is what the review decided: the shots step 18 takes, and
// who locked it when.
type ApprovalSummary struct {
	ApprovedShots   []string       `json:"approved_shots"`
	DecisionCounts  DecisionCounts `json:"decision_counts"`
	OpenIssueCounts SeverityCounts `json:"open_issue_counts"`
	ApprovedBy      *string        `json:"approved_by"`
	ApprovedAt      *time.Time     `json:"approved_at"`
	Note            string         `json:"note"`
}

// ShotReviewDraft is the doc column of a draft row: the shots and the issues.
// The rest of the document is computed when it is read.
type ShotReviewDraft struct {
	Shots  []ReviewShot `json:"shots"`
	Issues []ShotIssue  `json:"issues"`
}

// Normalized returns the draft with empty lists instead of nil.
func (d ShotReviewDraft) Normalized() ShotReviewDraft {
	if d.Shots == nil {
		d.Shots = []ReviewShot{}
	}
	if d.Issues == nil {
		d.Issues = []ShotIssue{}
	}
	for i := range d.Issues {
		if d.Issues[i].History == nil {
			d.Issues[i].History = []IssueEvent{}
		}
	}
	return d
}

// ShotReview is the shot-review.json document.
type ShotReview struct {
	SchemaVersion   string                   `json:"schema_version"`
	ProjectID       string                   `json:"project_id"`
	DocumentID      string                   `json:"document_id"`
	Status          string                   `json:"status"`
	Issues          []ShotIssue              `json:"issues"`
	ApprovalSummary *ApprovalSummary         `json:"approval_summary"`
	Shots           []ReviewShot             `json:"shots"`
	Version         int                      `json:"version"`
	LockedAt        *time.Time               `json:"locked_at"`
	SourceVersions  ShotReviewSourceVersions `json:"source_versions"`
}

// ShotReviewDocumentID is the document id of a version.
func ShotReviewDocumentID(version int) string { return fmt.Sprintf("shot-review-v%d", version) }

// ShotReviewIssueID is the n-th issue id of a video; numbers are never reused.
func ShotReviewIssueID(n int) string { return fmt.Sprintf("SR-%03d", n) }

// BuildShotReview is the draft as a document, with the approval summary
// computed now.
// The document gets its own copies of the lists, so later edits of the draft
// do not reach it.
func BuildShotReview(projectID string, version int, refs ShotReviewSourceVersions, draft ShotReviewDraft) ShotReview {
	draft = draft.Normalized()
	draft.Shots = append([]ReviewShot{}, draft.Shots...)
	issues := make([]ShotIssue, len(draft.Issues))
	for i, is := range draft.Issues {
		is.History = append([]IssueEvent{}, is.History...)
		issues[i] = is
	}
	draft.Issues = issues
	summary := ComputeApprovalSummary(draft)
	return ShotReview{SchemaVersion: ShotReviewSchemaVersion, ProjectID: projectID, DocumentID: ShotReviewDocumentID(version),
		Status: ShotReviewInReview, Issues: draft.Issues, ApprovalSummary: &summary, Shots: draft.Shots, Version: version,
		SourceVersions: refs}
}

// ComputeApprovalSummary counts the decisions and the unclosed issues and
// lists the approved shots in shot order.
func ComputeApprovalSummary(d ShotReviewDraft) ApprovalSummary {
	out := ApprovalSummary{ApprovedShots: []string{}}
	for _, s := range d.Shots {
		switch s.Decision {
		case ShotApprove:
			out.DecisionCounts.Approve++
			out.ApprovedShots = append(out.ApprovedShots, s.ShotID)
		case ShotRevise:
			out.DecisionCounts.Revise++
		case ShotBlocked:
			out.DecisionCounts.Blocked++
		default:
			out.DecisionCounts.Pending++
		}
	}
	for _, is := range d.Issues {
		if !is.Unclosed() {
			continue
		}
		switch is.Severity {
		case ShotIssueCritical:
			out.OpenIssueCounts.Critical++
		case ShotIssueMajor:
			out.OpenIssueCounts.Major++
		case ShotIssueMinor:
			out.OpenIssueCounts.Minor++
		}
	}
	return out
}

// LockShotReview turns a built draft into the locked document: status locked,
// the lock time, and the summary signed by the Creator with the lock note.
func LockShotReview(doc ShotReview, at time.Time, note string) ShotReview {
	out := doc
	out.Status = ShotReviewLocked
	t := at
	out.LockedAt = &t
	summary := ApprovalSummary{ApprovedShots: []string{}}
	if doc.ApprovalSummary != nil {
		summary = *doc.ApprovalSummary
	}
	by := ShotReviewer
	summary.ApprovedBy, summary.ApprovedAt, summary.Note = &by, &t, note
	out.ApprovalSummary = &summary
	return out
}

// SameShotReview reports whether a draft equals a locked version on what the
// lock compares: the pinned inputs, each shot's decision, reviewed render and
// note, and the issues.
func SameShotReview(refs ShotReviewSourceVersions, draft ShotReviewDraft, locked ShotReview) bool {
	draft = draft.Normalized()
	if refs != locked.SourceVersions || len(draft.Shots) != len(locked.Shots) {
		return false
	}
	for i, s := range draft.Shots {
		o := locked.Shots[i]
		if s.ShotID != o.ShotID || s.Decision != o.Decision || s.Note != o.Note || !sameIntPtr(s.ReviewedRenderVersion, o.ReviewedRenderVersion) {
			return false
		}
	}
	a, errA := json.Marshal(draft.Issues)
	lockedIssues := locked.Issues
	if lockedIssues == nil {
		lockedIssues = []ShotIssue{}
	}
	b, errB := json.Marshal(lockedIssues)
	return errA == nil && errB == nil && string(a) == string(b)
}

func sameIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// ShotReviewCSVHeader is the header of shot-review-log.csv, the Creator's template.
var ShotReviewCSVHeader = []string{"issue_id", "shot_id", "severity", "issue", "action", "status"}

// ShotReviewCSVRows is the document's issues as rows of shot-review-log.csv, in id order.
func ShotReviewCSVRows(doc ShotReview) [][]string {
	out := make([][]string, 0, len(doc.Issues))
	for _, is := range doc.Issues {
		out = append(out, []string{is.IssueID, is.ShotID, is.Severity, is.Issue, is.Action, is.Status})
	}
	return out
}

// --- draft edits -------------------------------------------------------------------------

// Shot returns the index of the shot, -1 when there is none.
func (d ShotReviewDraft) Shot(shotID string) int {
	for i, s := range d.Shots {
		if s.ShotID == shotID {
			return i
		}
	}
	return -1
}

// Issue returns the index of the issue, -1 when there is none.
func (d ShotReviewDraft) Issue(issueID string) int {
	for i, is := range d.Issues {
		if is.IssueID == issueID {
			return i
		}
	}
	return -1
}

// blockingIDs lists the ids of the shot's critical or major unclosed issues.
func (d ShotReviewDraft) blockingIDs(shotID string) []string {
	out := []string{}
	for _, is := range d.Issues {
		if is.ShotID == shotID && is.Blocking() {
			out = append(out, is.IssueID)
		}
	}
	return out
}

// CanApprove reports whether the shot has no critical or major unclosed issue.
func (d ShotReviewDraft) CanApprove(shotID string) bool { return len(d.blockingIDs(shotID)) == 0 }

// UnclosedIssueIDs lists the ids of the shot's open or fixing issues.
func (d ShotReviewDraft) UnclosedIssueIDs(shotID string) []string {
	out := []string{}
	for _, is := range d.Issues {
		if is.ShotID == shotID && is.Unclosed() {
			out = append(out, is.IssueID)
		}
	}
	return out
}

// SetDecision records the Creator's decision on the shot's current render.
// Approve is a *ShotBlockingIssueError while the shot has a critical or major
// unclosed issue; pending clears the decision time and reviewed render.
func (d *ShotReviewDraft) SetDecision(shotID, decision, note string, at time.Time) error {
	if !oneOf(decision, ShotDecisions) {
		return shapeError("decision %q không thuộc %s", decision, strings.Join(ShotDecisions, ", "))
	}
	i := d.Shot(shotID)
	if i < 0 {
		return ErrUnknownReviewShot
	}
	if decision == ShotApprove {
		if ids := d.blockingIDs(shotID); len(ids) > 0 {
			return &ShotBlockingIssueError{ShotID: shotID, IssueIDs: ids}
		}
	}
	s := &d.Shots[i]
	s.Decision, s.Note = decision, strings.TrimSpace(note)
	if decision == ShotPending {
		s.ReviewedRenderVersion, s.DecidedAt = nil, nil
		return nil
	}
	k, t := s.RenderVersion, at
	s.ReviewedRenderVersion, s.DecidedAt = &k, &t
	return nil
}

// ShotIssueInput is an issue as the Creator or the AI writes it; the machine
// gives the id, the source and the status.
type ShotIssueInput struct {
	ShotID   string `json:"shot_id"`
	Severity string `json:"severity"`
	Issue    string `json:"issue"`
	Action   string `json:"action"`
}

// Validate checks what the format forbids: a severity outside the list, no
// shot, or an empty description. An empty action is allowed while writing;
// the checks report it.
func (in ShotIssueInput) Validate() error {
	switch {
	case strings.TrimSpace(in.ShotID) == "":
		return shapeError("issue cần shot_id")
	case !oneOf(in.Severity, ShotIssueSeverities):
		return shapeError("severity %q không thuộc %s", in.Severity, strings.Join(ShotIssueSeverities, ", "))
	case strings.TrimSpace(in.Issue) == "":
		return shapeError("thiếu mô tả issue")
	}
	return nil
}

// AddIssue adds an open issue to a shot of the draft with the next id and
// returns that id. The shot must be one of the draft's shots.
func (d *ShotReviewDraft) AddIssue(in ShotIssueInput, source string, nextSeq *int, at time.Time) (string, error) {
	if err := in.Validate(); err != nil {
		return "", err
	}
	shotID := strings.TrimSpace(in.ShotID)
	i := d.Shot(shotID)
	if i < 0 {
		return "", shapeError("shot %s không có trong animation-production đang ghim", shotID)
	}
	return d.addIssue(shotID, in.Severity, strings.TrimSpace(in.Issue), strings.TrimSpace(in.Action), source, "", d.Shots[i].RenderVersion, nextSeq, at), nil
}

func (d *ShotReviewDraft) addIssue(shotID, severity, text, action, source, rule string, renderVersion int, nextSeq *int, at time.Time) string {
	id := ShotReviewIssueID(*nextSeq)
	*nextSeq++
	by := reviewByUser
	if source != IssueSourceCreator {
		by = source
	}
	d.Issues = append(d.Issues, ShotIssue{IssueID: id, ShotID: shotID, Severity: severity, Issue: text, Action: action,
		Status: ShotIssueOpen, Source: source, Rule: rule, RenderVersion: renderVersion, CreatedAt: at,
		History: []IssueEvent{{At: at, Event: IssueCreated, By: by, RenderVersion: renderVersion}}})
	return id
}

// ShotIssueEdit names the fields of an issue the Creator changes; nil leaves a field.
type ShotIssueEdit struct {
	ShotID   *string `json:"shot_id"`
	Severity *string `json:"severity"`
	Issue    *string `json:"issue"`
	Action   *string `json:"action"`
}

// EditIssue changes the given fields; id, source and status stay. A change
// adds an edited entry naming the changed fields.
func (d *ShotReviewDraft) EditIssue(issueID string, e ShotIssueEdit, at time.Time) error {
	if e.ShotID == nil && e.Severity == nil && e.Issue == nil && e.Action == nil {
		return shapeError("không có trường nào để sửa")
	}
	i := d.Issue(issueID)
	if i < 0 {
		return ErrUnknownShotIssue
	}
	is := d.Issues[i]
	in := ShotIssueInput{ShotID: is.ShotID, Severity: is.Severity, Issue: is.Issue, Action: is.Action}
	if e.ShotID != nil {
		in.ShotID = strings.TrimSpace(*e.ShotID)
		if in.ShotID != is.ShotID && d.Shot(in.ShotID) < 0 {
			return shapeError("shot %s không có trong animation-production đang ghim", in.ShotID)
		}
	}
	if e.Severity != nil {
		in.Severity = *e.Severity
	}
	if e.Issue != nil {
		in.Issue = strings.TrimSpace(*e.Issue)
	}
	if e.Action != nil {
		in.Action = strings.TrimSpace(*e.Action)
	}
	if err := in.Validate(); err != nil {
		return err
	}
	changed := []string{}
	for _, f := range []struct {
		name     string
		old, new string
	}{{"shot_id", is.ShotID, in.ShotID}, {"severity", is.Severity, in.Severity}, {"issue", is.Issue, in.Issue}, {"action", is.Action, in.Action}} {
		if f.old != f.new {
			changed = append(changed, f.name)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	is.ShotID, is.Severity, is.Issue, is.Action = in.ShotID, in.Severity, in.Issue, in.Action
	is.History = append(is.History, IssueEvent{At: at, Event: IssueEdited, By: reviewByUser, RenderVersion: d.renderVersionOf(is.ShotID, is.RenderVersion),
		Note: "đổi " + strings.Join(changed, ", ")})
	d.Issues[i] = is
	return nil
}

// renderVersionOf is the shot's current render version, fallback when the
// draft no longer has the shot.
func (d ShotReviewDraft) renderVersionOf(shotID string, fallback int) int {
	if i := d.Shot(shotID); i >= 0 {
		return d.Shots[i].RenderVersion
	}
	return fallback
}

// CloseIssue marks an open or fixing issue as dealt with ("Đã xử lý").
func (d *ShotReviewDraft) CloseIssue(issueID, note string, at time.Time) error {
	i := d.Issue(issueID)
	if i < 0 {
		return ErrUnknownShotIssue
	}
	is := &d.Issues[i]
	if !is.Unclosed() {
		return ErrShotIssueClosed
	}
	t := at
	is.Status, is.ClosedAt = ShotIssueClosed, &t
	is.History = append(is.History, IssueEvent{At: at, Event: IssueClosed, By: reviewByUser,
		RenderVersion: d.renderVersionOf(is.ShotID, is.RenderVersion), Note: strings.TrimSpace(note)})
	return nil
}

// ReopenIssue opens a closed or fixing issue again.
func (d *ShotReviewDraft) ReopenIssue(issueID, note string, at time.Time) error {
	i := d.Issue(issueID)
	if i < 0 {
		return ErrUnknownShotIssue
	}
	is := &d.Issues[i]
	if is.Status == ShotIssueOpen {
		return ErrShotIssueOpen
	}
	is.Status, is.ClosedAt = ShotIssueOpen, nil
	is.History = append(is.History, IssueEvent{At: at, Event: IssueReopened, By: reviewByUser,
		RenderVersion: d.renderVersionOf(is.ShotID, is.RenderVersion), Note: strings.TrimSpace(note)})
	return nil
}

// DeleteIssue removes an open issue that was never sent to step 16. Its id
// is not given out again.
func (d *ShotReviewDraft) DeleteIssue(issueID string) error {
	i := d.Issue(issueID)
	if i < 0 {
		return ErrUnknownShotIssue
	}
	if is := d.Issues[i]; is.Status != ShotIssueOpen || is.FixRequested() {
		return ErrShotIssueHasHistory
	}
	d.Issues = append(d.Issues[:i], d.Issues[i+1:]...)
	return nil
}

// RequestFix sends issues of one shot to step 16: each becomes fixing with
// the note as its fix note and a fix_requested entry. The list must name at
// least one issue, every one of the shot and not closed; an unknown shot or
// issue is not found. Nothing is written to step 16.
func (d *ShotReviewDraft) RequestFix(shotID string, issueIDs []string, note string, at time.Time) error {
	si := d.Shot(shotID)
	if si < 0 {
		return ErrUnknownReviewShot
	}
	if len(issueIDs) == 0 {
		return shapeError("chọn ít nhất một issue để gửi sửa")
	}
	idx := make([]int, 0, len(issueIDs))
	for _, id := range issueIDs {
		i := d.Issue(id)
		if i < 0 {
			return ErrUnknownShotIssue
		}
		is := d.Issues[i]
		if is.ShotID != shotID {
			return shapeError("%s thuộc %s, không thuộc %s", id, is.ShotID, shotID)
		}
		if !is.Unclosed() {
			return shapeError("%s đã đóng; mở lại trước khi gửi sửa", id)
		}
		idx = append(idx, i)
	}
	note = strings.TrimSpace(note)
	k := d.Shots[si].RenderVersion
	for _, i := range idx {
		is := &d.Issues[i]
		is.Status, is.FixNote = ShotIssueFixing, note
		is.History = append(is.History, IssueEvent{At: at, Event: IssueFixRequested, By: reviewByUser, RenderVersion: k, Note: note})
	}
	return nil
}

// Repin makes the draft's shots follow the shots of a locked
// animation-production, in its order. A shot whose render changed goes back
// to pending (its reviewed render kept), loses its measurement, and every
// issue of it gets a rendered entry; a new shot is added pending; a shot that
// is gone is dropped (its issues stay and the checks report them).
func (d *ShotReviewDraft) Repin(shots []AnimationShot, at time.Time) {
	old := map[string]ReviewShot{}
	for _, s := range d.Shots {
		old[s.ShotID] = s
	}
	next := make([]ReviewShot, 0, len(shots))
	for _, a := range shots {
		s, ok := old[a.ShotID]
		if !ok {
			next = append(next, ReviewShot{ShotID: a.ShotID, RenderPath: a.RenderPath, RenderVersion: a.Version, Decision: ShotPending})
			continue
		}
		if s.RenderVersion != a.Version || s.RenderPath != a.RenderPath {
			s.RenderPath, s.RenderVersion, s.Decision = a.RenderPath, a.Version, ShotPending
			s.DecidedAt, s.Measure, s.MeasureError = nil, nil, ""
			for i := range d.Issues {
				if d.Issues[i].ShotID == a.ShotID {
					d.Issues[i].History = append(d.Issues[i].History, IssueEvent{At: at, Event: IssueRendered, By: reviewByMachine, RenderVersion: a.Version})
				}
			}
		}
		next = append(next, s)
	}
	d.Shots = next
}

// MeasureFinding is one rule of the measurement the shot breaks: the issue
// it raises, written from the rule's sentence.
type MeasureFinding struct {
	Rule     string
	Severity string
	Issue    string
	Action   string
}

// Notes of the measured entry of a machine issue.
const (
	measuredStillNote = "máy đo vẫn thấy"
	measuredGoneNote  = "máy đo không còn thấy"
)

// RecordMeasure keeps a measurement of the shot's render version k and turns
// its findings into machine issues: a rule broken with no unclosed issue of
// the same shot and rule adds an open issue; every unclosed machine issue of
// the shot gets a measured entry saying whether the rule is still broken. The
// machine never closes an issue. A measurement of a render the shot no longer
// has is dropped (false).
func (d *ShotReviewDraft) RecordMeasure(shotID string, m ShotMeasure, findings []MeasureFinding, nextSeq *int, at time.Time) bool {
	i := d.Shot(shotID)
	if i < 0 || d.Shots[i].RenderVersion != m.RenderVersion {
		return false
	}
	d.Shots[i].Measure, d.Shots[i].MeasureError = &m, ""
	broken := map[string]bool{}
	for _, f := range findings {
		broken[f.Rule] = true
	}
	covered := map[string]bool{}
	for j := range d.Issues {
		is := &d.Issues[j]
		if is.ShotID != shotID || is.Source != IssueSourceMachine || !is.Unclosed() {
			continue
		}
		note := measuredGoneNote
		if broken[is.Rule] {
			note, covered[is.Rule] = measuredStillNote, true
		}
		is.History = append(is.History, IssueEvent{At: at, Event: IssueMeasured, By: reviewByMachine, RenderVersion: m.RenderVersion, Note: note})
	}
	for _, f := range findings {
		if covered[f.Rule] {
			continue
		}
		covered[f.Rule] = true
		d.addIssue(shotID, f.Severity, f.Issue, f.Action, IssueSourceMachine, f.Rule, m.RenderVersion, nextSeq, at)
	}
	return true
}

// RecordMeasureError keeps why the shot's render version k could not be
// measured; the shot is still reviewed by hand. A failure about a render the
// shot no longer has is dropped (false).
func (d *ShotReviewDraft) RecordMeasureError(shotID string, renderVersion int, message string) bool {
	i := d.Shot(shotID)
	if i < 0 || d.Shots[i].RenderVersion != renderVersion {
		return false
	}
	d.Shots[i].Measure, d.Shots[i].MeasureError = nil, message
	return true
}

// --- checks -------------------------------------------------------------------------------

// Check codes of step 17.
const (
	RVInputStale      = "RV-INPUT-STALE"
	RVChain           = "RV-CHAIN"
	RVShotRef         = "RV-SHOT-REF"
	RVNoAction        = "RV-NO-ACTION"
	RVApproveBlocked  = "RV-APPROVE-BLOCKED"
	RVRenderChanged   = "RV-RENDER-CHANGED"
	RVUnreviewed      = "RV-UNREVIEWED"
	RVBlockingOpen    = "RV-BLOCKING-OPEN"
	RVFixRendered     = "RV-FIX-RENDERED"
	RVMinorOpen       = "RV-MINOR-OPEN"
	RVNotApproved     = "RV-NOT-APPROVED"
	RVNoIssue         = "RV-NO-ISSUE"
	RVNoneApproved    = "RV-NONE-APPROVED"
	shotReviewIDsJoin = ", "
)

// Levels of a step 17 check: an error and a pending item (review work not
// done yet) block the lock, a warning does not.
const (
	ShotReviewLevelError   = "error"
	ShotReviewLevelPending = "pending"
	ShotReviewLevelWarn    = "warning"
)

// ShotReviewCheck is one finding of the step 17 checks. ShotID and IssueID are
// "" for findings about the whole step.
type ShotReviewCheck struct {
	Code    string `json:"code"`
	Level   string `json:"level"`
	ShotID  string `json:"shot_id"`
	IssueID string `json:"issue_id"`
	Text    string `json:"text"`
}

// ShotReviewChain is the chain of the pinned animation-production against the
// latest locked versions: what it pins and what is locked now.
type ShotReviewChain struct {
	LatestAnimation       int
	PinnedAssetProduction int
	LatestAssetProduction int
	PinnedMotionSpec      int
	LatestMotionSpec      int
}

// ShotReviewCheckInput is what the checks read: the draft, the version it
// pins, the chain, and the shots of the pinned animation-production.
type ShotReviewCheckInput struct {
	Draft       ShotReviewDraft
	Pinned      ShotReviewSourceVersions
	Chain       ShotReviewChain
	PinnedShots []string
}

// ShotReviewChecks runs every rule of step 17 with no AI.
func ShotReviewChecks(in ShotReviewCheckInput) []ShotReviewCheck {
	out := []ShotReviewCheck{}
	add := func(code, level, shotID, issueID, text string) {
		out = append(out, ShotReviewCheck{Code: code, Level: level, ShotID: shotID, IssueID: issueID, Text: text})
	}
	d := in.Draft.Normalized()
	if m, n := in.Chain.LatestAnimation, in.Pinned.AnimationProduction; m > n {
		add(RVInputStale, ShotReviewLevelError, "", "", fmt.Sprintf("%s đã chốt v%d, bước này đang dùng v%d. Bấm “Dùng v%d”.",
			ShotReviewInputFiles[SRInputAnimationProduction], m, n, m))
	}
	for _, c := range []struct {
		file           string
		latest, pinned int
	}{{"asset-production.json", in.Chain.LatestAssetProduction, in.Chain.PinnedAssetProduction},
		{ShotReviewInputFiles[SRInputMotionSpec], in.Chain.LatestMotionSpec, in.Chain.PinnedMotionSpec}} {
		if c.latest > c.pinned {
			add(RVChain, ShotReviewLevelError, "", "", fmt.Sprintf("%s đã chốt v%d, animation-production v%d render theo v%d. Mở bước 16, dùng bản mới, render lại rồi chốt lại.",
				c.file, c.latest, in.Pinned.AnimationProduction, c.pinned))
		}
	}

	pinned := map[string]bool{}
	for _, s := range in.PinnedShots {
		pinned[s] = true
	}
	shotIndex := map[string]ReviewShot{}
	for _, s := range d.Shots {
		shotIndex[s.ShotID] = s
	}
	blocking := []string{}
	for _, is := range d.Issues {
		if !is.Unclosed() {
			continue
		}
		if !pinned[is.ShotID] {
			add(RVShotRef, ShotReviewLevelError, is.ShotID, is.IssueID, fmt.Sprintf("%s gắn với %s, shot này không có trong animation-production v%d.",
				is.IssueID, is.ShotID, in.Pinned.AnimationProduction))
		}
		if strings.TrimSpace(is.Action) == "" {
			add(RVNoAction, ShotReviewLevelError, is.ShotID, is.IssueID, fmt.Sprintf("%s (%s) chưa có cách sửa.", is.IssueID, is.ShotID))
		}
		if is.Blocking() {
			blocking = append(blocking, is.IssueID)
			if s, ok := shotIndex[is.ShotID]; ok && s.Decision == ShotApprove {
				add(RVApproveBlocked, ShotReviewLevelError, is.ShotID, is.IssueID, fmt.Sprintf("%s “Duyệt” nhưng còn %s (%s) chưa đóng.",
					is.ShotID, is.IssueID, is.Severity))
			}
		}
	}
	unreviewed, notApproved := []string{}, []string{}
	for _, s := range d.Shots {
		switch s.Decision {
		case ShotPending, "":
			unreviewed = append(unreviewed, s.ShotID)
			continue
		case ShotRevise, ShotBlocked:
			notApproved = append(notApproved, s.ShotID)
		}
		if s.ReviewedRenderVersion == nil || *s.ReviewedRenderVersion != s.RenderVersion {
			a := 0
			if s.ReviewedRenderVersion != nil {
				a = *s.ReviewedRenderVersion
			}
			add(RVRenderChanged, ShotReviewLevelError, s.ShotID, "", fmt.Sprintf("%s được quyết định trên render v%d, đang có render v%d. Xem lại bản mới.",
				s.ShotID, a, s.RenderVersion))
		}
	}
	if len(unreviewed) > 0 {
		add(RVUnreviewed, ShotReviewLevelPending, "", "", strings.Join(unreviewed, shotReviewIDsJoin)+" chưa có quyết định.")
	}
	if len(blocking) > 0 {
		add(RVBlockingOpen, ShotReviewLevelPending, "", "", fmt.Sprintf("%s issue critical/major chưa đóng: %s.", viCount(len(blocking)),
			strings.Join(blocking, shotReviewIDsJoin)))
	}

	for _, is := range d.Issues {
		if is.Status != ShotIssueFixing {
			continue
		}
		s, ok := shotIndex[is.ShotID]
		if k, sent := is.lastFixRender(); ok && sent && s.RenderVersion > k {
			add(RVFixRendered, ShotReviewLevelWarn, is.ShotID, is.IssueID, fmt.Sprintf("%s đã có render v%d; xem lại rồi bấm “Đã xử lý” cho %s.",
				is.ShotID, s.RenderVersion, is.IssueID))
		}
	}
	approved := 0
	for _, s := range d.Shots {
		switch s.Decision {
		case ShotApprove:
			approved++
			minors := []string{}
			for _, is := range d.Issues {
				if is.ShotID == s.ShotID && is.Unclosed() && is.Severity == ShotIssueMinor {
					minors = append(minors, is.IssueID)
				}
			}
			if len(minors) > 0 {
				add(RVMinorOpen, ShotReviewLevelWarn, s.ShotID, "", fmt.Sprintf("%s đã duyệt, còn %s (minor) chưa đóng.", s.ShotID,
					strings.Join(minors, shotReviewIDsJoin)))
			}
		case ShotRevise, ShotBlocked:
			if len(d.UnclosedIssueIDs(s.ShotID)) == 0 {
				add(RVNoIssue, ShotReviewLevelWarn, s.ShotID, "", fmt.Sprintf("%s “%s” nhưng không có issue nào chưa đóng giải thích.",
					s.ShotID, shotDecisionLabels[s.Decision]))
			}
		}
	}
	if len(notApproved) > 0 {
		add(RVNotApproved, ShotReviewLevelWarn, "", "", strings.Join(notApproved, shotReviewIDsJoin)+" không vào approved_shots; bước 18 sẽ không nhận.")
	}
	if approved == 0 {
		add(RVNoneApproved, ShotReviewLevelWarn, "", "", "Chưa có shot nào được duyệt; bước 18 không có gì để dựng.")
	}
	return out
}

// ShotReviewCounts counts the errors, pending items and warnings among checks.
func ShotReviewCounts(checks []ShotReviewCheck) (errs, pending, warnings int) {
	for _, c := range checks {
		switch c.Level {
		case ShotReviewLevelError:
			errs++
		case ShotReviewLevelPending:
			pending++
		default:
			warnings++
		}
	}
	return
}

// ShotReviewLockState is what decides whether the draft can be locked.
// RunBlocker is why the step cannot run ("" when it can); AIRunning counts the
// shots an AI turn is reviewing now; Previous is the latest locked version,
// nil when none.
type ShotReviewLockState struct {
	Draft      *ShotReviewDraft
	Refs       ShotReviewSourceVersions
	RunBlocker string
	Checks     []ShotReviewCheck
	AIRunning  int
	Previous   *ShotReview
}

// ShotReviewLockBlockers lists every reason the draft cannot be locked; empty
// means it can. The second value is true when the only reason is that nothing
// changed since the previous lock.
func ShotReviewLockBlockers(s ShotReviewLockState) ([]string, bool) {
	out := []string{}
	if s.Draft == nil {
		return append(out, "Chưa có bản nháp shot-review."), false
	}
	if s.RunBlocker != "" {
		out = append(out, s.RunBlocker)
	}
	errs, _, _ := ShotReviewCounts(s.Checks)
	if errs > 0 {
		out = append(out, fmt.Sprintf("Còn %s lỗi máy kiểm.", viCount(errs)))
	}
	for _, c := range s.Checks {
		if c.Level == ShotReviewLevelPending {
			out = append(out, c.Text)
		}
	}
	if s.AIRunning > 0 {
		out = append(out, fmt.Sprintf("Còn %s shot đang chạy lượt AI.", viCount(s.AIRunning)))
	}
	if s.Previous != nil && SameShotReview(s.Refs, *s.Draft, *s.Previous) {
		out = append(out, fmt.Sprintf("Không có thay đổi so với v%d.", s.Previous.Version))
		return out, len(out) == 1
	}
	return out, false
}

// --- errors -----------------------------------------------------------------------------

// Errors of step 17 "Review shot & sửa".
var (
	// ErrShotReviewInputsMissing: no animation-production is locked yet.
	ErrShotReviewInputsMissing = errors.New("Chưa chạy được: animation-production.json chưa chốt ở bước 16.")
	// ErrShotReviewLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrShotReviewLocked = errors.New("shot-review đang ở bản chốt; mở khoá để sửa")
	// ErrShotReviewNoDraft: the step has no draft yet.
	ErrShotReviewNoDraft = errors.New("shot-review chưa có bản nháp")
	// ErrShotReviewDraftExists: an unlock was asked while a draft already exists.
	ErrShotReviewDraftExists = errors.New("đã có bản nháp shot-review")
	// ErrShotReviewNotLocked: an unlock was asked before any version was locked.
	ErrShotReviewNotLocked = errors.New("shot-review chưa có bản chốt")
	// ErrShotReviewDraftChanged: the draft was written by another request since it was read.
	ErrShotReviewDraftChanged = errors.New("bản nháp shot-review vừa được ghi ở request khác; tải lại rồi làm lại")
	// ErrShotReviewChecksFailed: the lock was refused while blockers remain.
	ErrShotReviewChecksFailed = errors.New("chưa chốt được shot-review")
	// ErrUnknownReviewShot: the shot is not in the pinned animation-production.
	ErrUnknownReviewShot = errors.New("không có shot này trong animation-production đang ghim")
	// ErrUnknownShotIssue: the review has no issue with this id.
	ErrUnknownShotIssue = errors.New("không có issue này")
	// ErrShotIssueClosed: the issue is already closed.
	ErrShotIssueClosed = errors.New("issue đã đóng")
	// ErrShotIssueOpen: the issue is already open.
	ErrShotIssueOpen = errors.New("issue đang mở")
	// ErrShotIssueHasHistory: only an open issue never sent to step 16 can be deleted.
	ErrShotIssueHasHistory = errors.New("issue đã gửi sửa hoặc đã đổi trạng thái; chỉ đóng được, không xoá")
	// ErrShotHasBlockingIssue is matched by every ShotBlockingIssueError.
	ErrShotHasBlockingIssue = errors.New("shot còn issue critical/major chưa đóng")
)

// Errors of the AI review of one shot.
var (
	// ErrShotReviewInputsOutdated: animation-production was locked again after the version the draft pins.
	ErrShotReviewInputsOutdated = errors.New("animation-production đã có bản chốt mới hơn; bấm “Dùng bản mới” trước")
	// ErrShotReviewChangedSincePreview: the draft or the shot's render changed after the AI proposal was previewed.
	ErrShotReviewChangedSincePreview = errors.New("bản nháp hoặc bản render của shot đã đổi sau khi xem trước; chạy lại lượt AI")
)

// ShotBlockingIssueError refuses "Duyệt" on a shot with critical or major
// unclosed issues, naming them. It matches ErrShotHasBlockingIssue under errors.Is.
type ShotBlockingIssueError struct {
	ShotID   string
	IssueIDs []string
}

func (e *ShotBlockingIssueError) Error() string {
	return fmt.Sprintf("%s còn %s chưa đóng.", e.ShotID, strings.Join(e.IssueIDs, shotReviewIDsJoin))
}

// Is makes errors.Is(err, ErrShotHasBlockingIssue) hold.
func (e *ShotBlockingIssueError) Is(target error) bool { return target == ErrShotHasBlockingIssue }

// ShotReviewLockError lists the reasons a lock was refused. It matches
// ErrShotReviewChecksFailed under errors.Is.
type ShotReviewLockError struct {
	Blockers []string
}

func (e *ShotReviewLockError) Error() string {
	return ErrShotReviewChecksFailed.Error() + ": " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrShotReviewChecksFailed) hold.
func (e *ShotReviewLockError) Is(target error) bool { return target == ErrShotReviewChecksFailed }
