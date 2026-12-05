package domain

import (
	"fmt"
	"strings"
	"time"
)

// AnimaticSchemaVersion is the version of the animatic-review.json format.
const AnimaticSchemaVersion = "1.0"

// Document statuses of animatic-review.json: a draft is in review until locked.
const (
	AnimaticDocInReview = "in_review"
	AnimaticDocLocked   = "locked"
)

// Row statuses of animatic_review_versions.
const (
	AnimaticRowDraft  = "draft"
	AnimaticRowLocked = "locked"
)

// AnimaticReviewer is who approves the pre-production package.
const AnimaticReviewer = "creator"

// Decisions of the pre-production review: only approve opens step 15.
const (
	AnimaticApprove = "approve"
	AnimaticRevise  = "revise"
)

// Issue severities, categories, statuses and sources.
const (
	IssueMajor = "major"
	IssueMinor = "minor"

	IssueOpen     = "open"
	IssueResolved = "resolved"

	IssueSourceAI      = "ai"
	IssueSourceCreator = "creator"
)

// The lists an issue's values come from.
var (
	IssueSeverities = []string{IssueMajor, IssueMinor}
	IssueCategories = []string{"clarity", "pacing", "transition", "duration", "audio_sync", "missing_visual"}
	IssueStatuses   = []string{IssueOpen, IssueResolved}
	// IssueFixSteps are the steps an issue may send the Creator back to.
	IssueFixSteps = []int{7, 11, 12, 13}
)

// AnimaticInputName names one input of step 14.
type AnimaticInputName string

// The inputs of step 14 in screen order. Storyboard and script are read at the
// versions the pinned motion-spec pins; the voice-over is made at this step.
const (
	AnimaticInputMotionSpec    AnimaticInputName = "motion_spec"
	AnimaticInputStoryboard    AnimaticInputName = "storyboard"
	AnimaticInputScript        AnimaticInputName = "script"
	AnimaticInputVisualConcept AnimaticInputName = "visual_concept"
	AnimaticInputVoiceover     AnimaticInputName = "voiceover_temp"
)

// AnimaticInputs are the input boxes of the screen, in order.
var AnimaticInputs = []AnimaticInputName{AnimaticInputMotionSpec, AnimaticInputStoryboard, AnimaticInputScript,
	AnimaticInputVisualConcept, AnimaticInputVoiceover}

// AnimaticInputSteps is the step of the flow that makes each input.
var AnimaticInputSteps = map[AnimaticInputName]int{
	AnimaticInputMotionSpec: 13, AnimaticInputStoryboard: 11, AnimaticInputScript: 7,
	AnimaticInputVisualConcept: 8, AnimaticInputVoiceover: 14,
}

// AnimaticInputFiles names each input as the Creator knows it.
var AnimaticInputFiles = map[AnimaticInputName]string{
	AnimaticInputMotionSpec: "motion-spec.json", AnimaticInputStoryboard: "storyboard.json",
	AnimaticInputScript: "script-final.json", AnimaticInputVisualConcept: "visual-concept.json",
	AnimaticInputVoiceover: "voiceover-temp.wav",
}

// AnimaticSourceVersions are the locked versions a review reads: the
// motion-spec and visual concept it pins, and the storyboard and script that
// motion-spec was written from.
type AnimaticSourceVersions struct {
	MotionSpec    int `json:"motion_spec"`
	Storyboard    int `json:"storyboard"`
	Script        int `json:"script"`
	VisualConcept int `json:"visual_concept"`
}

// AnimaticShotSpan is when a shot is on screen in the animatic.
type AnimaticShotSpan struct {
	ShotID       string  `json:"shot_id"`
	StartSeconds float64 `json:"start_seconds"`
	EndSeconds   float64 `json:"end_seconds"`
}

// AnimaticInfo is the build the review is about. Paths are relative to the
// project's shared folder. Summary is written by the AI or the Creator; the
// rest is the machine's.
type AnimaticInfo struct {
	AnimaticPath          string             `json:"animatic_path"`
	VoiceoverTempPath     string             `json:"voiceover_temp_path"`
	DurationSeconds       float64            `json:"duration_seconds"`
	TargetDurationSeconds float64            `json:"target_duration_seconds"`
	BuiltAt               time.Time          `json:"built_at"`
	BuildNo               int                `json:"build_no"`
	VoiceID               string             `json:"voice_id"`
	Shots                 []AnimaticShotSpan `json:"shots"`
	Summary               string             `json:"summary"`
}

// AnimaticIssue is one problem a viewer of the animatic meets. Source and
// FixStep extend the review format; FixStep nil means no step was named.
type AnimaticIssue struct {
	IssueID           string   `json:"issue_id"`
	Severity          string   `json:"severity"`
	Category          string   `json:"category"`
	ShotIDs           []string `json:"shot_ids"`
	Description       string   `json:"description"`
	RecommendedAction string   `json:"recommended_action"`
	Status            string   `json:"status"`
	Source            string   `json:"source"`
	FixStep           *int     `json:"fix_step"`
}

// AnimaticApproval is who locked the review, when, and the lock note.
type AnimaticApproval struct {
	ApprovedBy string    `json:"approved_by"`
	ApprovedAt time.Time `json:"approved_at"`
	Note       string    `json:"note"`
}

// AnimaticReview is the animatic-review.json document.
type AnimaticReview struct {
	SchemaVersion  string                 `json:"schema_version"`
	ProjectID      string                 `json:"project_id"`
	DocumentID     string                 `json:"document_id"`
	Status         string                 `json:"status"`
	Version        int                    `json:"version"`
	LockedAt       *time.Time             `json:"locked_at"`
	SourceVersions AnimaticSourceVersions `json:"source_versions"`
	Animatic       *AnimaticInfo          `json:"animatic"`
	Issues         []AnimaticIssue        `json:"issues"`
	Decision       *string                `json:"decision"`
	Approval       *AnimaticApproval      `json:"approval"`
}

// AnimaticDocumentID is the document id of a version.
func AnimaticDocumentID(version int) string { return fmt.Sprintf("animatic-review-v%d", version) }

// NewAnimaticReview is an empty draft of the version.
func NewAnimaticReview(projectID string, version int) AnimaticReview {
	return AnimaticReview{SchemaVersion: AnimaticSchemaVersion, ProjectID: projectID, DocumentID: AnimaticDocumentID(version),
		Status: AnimaticDocInReview, Version: version, Issues: []AnimaticIssue{}}
}

// AnimaticIssueID is the n-th issue id of a video; numbers are never reused.
func AnimaticIssueID(n int) string { return fmt.Sprintf("ANI-%03d", n) }

// Issue returns the index of the issue, -1 when there is none.
func (r AnimaticReview) Issue(id string) int {
	for i, is := range r.Issues {
		if is.IssueID == id {
			return i
		}
	}
	return -1
}

// AnimaticIssueInput is an issue as the Creator or the AI writes it; the
// machine gives the id and the source.
type AnimaticIssueInput struct {
	Severity          string   `json:"severity"`
	Category          string   `json:"category"`
	ShotIDs           []string `json:"shot_ids"`
	Description       string   `json:"description"`
	RecommendedAction string   `json:"recommended_action"`
	FixStep           *int     `json:"fix_step"`
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Validate checks what the format itself forbids: values outside the lists, no
// shot, an empty description or, when needAction, an empty recommended action.
// A shot the motion-spec does not have is not a shape error; the checks report it.
func (in AnimaticIssueInput) Validate(needAction bool) error {
	switch {
	case !oneOf(in.Severity, IssueSeverities):
		return shapeError("severity %q không thuộc %s", in.Severity, strings.Join(IssueSeverities, ", "))
	case !oneOf(in.Category, IssueCategories):
		return shapeError("category %q không thuộc %s", in.Category, strings.Join(IssueCategories, ", "))
	case len(in.ShotIDs) == 0:
		return shapeError("vấn đề cần ít nhất một shot")
	case strings.TrimSpace(in.Description) == "":
		return shapeError("thiếu mô tả")
	case needAction && strings.TrimSpace(in.RecommendedAction) == "":
		return shapeError("thiếu đề xuất sửa")
	case in.FixStep != nil && !containsInt(IssueFixSteps, *in.FixStep):
		return shapeError("fix_step %d không phải bước 7, 11, 12 hoặc 13", *in.FixStep)
	}
	for i, s := range in.ShotIDs {
		if strings.TrimSpace(s) == "" {
			return shapeError("shot_ids[%d] rỗng", i)
		}
	}
	return nil
}

// Issue turns the input into an issue with id, source and status.
func (in AnimaticIssueInput) Issue(id, source, status string) AnimaticIssue {
	shots := make([]string, len(in.ShotIDs))
	for i, s := range in.ShotIDs {
		shots[i] = strings.TrimSpace(s)
	}
	return AnimaticIssue{IssueID: id, Severity: in.Severity, Category: in.Category, ShotIDs: shots,
		Description: strings.TrimSpace(in.Description), RecommendedAction: strings.TrimSpace(in.RecommendedAction),
		Status: status, Source: source, FixStep: in.FixStep}
}
