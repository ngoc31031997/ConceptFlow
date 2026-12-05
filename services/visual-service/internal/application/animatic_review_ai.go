package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// AnimaticStep is the step of the prompt library and the AI channel step 14 runs on.
const AnimaticStep = "visual_animatic"

// WithAI gives the desk the model, the prompt library and the model catalog the
// AI review runs with.
func (d *AnimaticReviewDesk) WithAI(llm LLMPort, prompts PromptLibraryPort, models ModelCatalogPort, maxTokens int) *AnimaticReviewDesk {
	d.llm, d.prompts, d.models, d.maxTokens = llm, prompts, models, maxTokens
	return d
}

func (d *AnimaticReviewDesk) aiReady() error {
	if d.llm == nil || d.prompts == nil || d.models == nil {
		return ErrLLMNotConfigured
	}
	return nil
}

func (d *AnimaticReviewDesk) modelFor(ctx context.Context, projectID string) (string, error) {
	m, err := d.store.AnimaticModel(ctx, projectID)
	if err != nil || m != "" {
		return m, err
	}
	return d.models.StepDefaultModel(ctx, AnimaticStep)
}

// SetModel saves the model the video's step 14 runs on; "" is the step default.
func (d *AnimaticReviewDesk) SetModel(ctx context.Context, projectID, model string) (*AnimaticState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	model = strings.TrimSpace(model)
	if model != "" {
		models, err := d.models.Models(ctx)
		if err != nil {
			return nil, err
		}
		found := false
		for _, m := range models {
			found = found || m.ID == model
		}
		if !found {
			return nil, ErrUnknownModel
		}
	}
	if err := d.store.SetAnimaticModel(ctx, projectID, model); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

func (d *AnimaticReviewDesk) withModels(ctx context.Context, projectID string, st *AnimaticState) (*AnimaticState, error) {
	if d.models == nil {
		return st, nil
	}
	var err error
	if st.Model, err = d.store.AnimaticModel(ctx, projectID); err != nil {
		return nil, err
	}
	if st.DefaultModel, err = d.models.StepDefaultModel(ctx, AnimaticStep); err != nil {
		return nil, err
	}
	if st.Models, err = d.models.Models(ctx); err != nil {
		return nil, err
	}
	return st, nil
}

// AnimaticReviewPreview is what applying the AI's review would store: the new
// summary and the issues it adds, each with the shots the motion-spec does not
// have, and the draft revision and build it was made on.
type AnimaticReviewPreview struct {
	Summary  string                 `json:"summary"`
	Issues   []AnimaticIssuePreview `json:"issues"`
	Revision int                    `json:"revision"`
	BuildNo  int                    `json:"build_no"`
}

// AnimaticIssuePreview is one proposed issue and the shots it names that the
// motion-spec does not have.
type AnimaticIssuePreview struct {
	domain.AnimaticIssueInput
	UnknownShots []string `json:"unknown_shots"`
}

// reviewContext is what one AI review reads: the draft, the pinned
// motion-spec and visual concept, the storyboard it was written from, the
// script's lines and the build of the draft's animatic.
type reviewContext struct {
	rec        AnimaticRecord
	motion     domain.MotionSpec
	concept    domain.Document
	storyboard domain.StoryboardDocument
	lines      map[string]string
	build      domain.AnimaticBuild
}

// reviewInputs reads everything the AI review reads, refusing a review with no
// animatic or one built from other inputs or another voice-over.
func (d *AnimaticReviewDesk) reviewInputs(ctx context.Context, projectID string) (reviewContext, error) {
	rec, l, motion, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return reviewContext{}, err
	}
	if l.stale(rec.InputRefs) {
		return reviewContext{}, domain.ErrReviewInputsOutdated
	}
	if rec.Doc.Animatic == nil {
		return reviewContext{}, domain.ErrNoAnimatic
	}
	build, err := d.store.AnimaticBuild(ctx, projectID, rec.Doc.Animatic.BuildNo)
	if err != nil {
		return reviewContext{}, err
	}
	voice, err := d.voiceReport(ctx, projectID, motion, rec.InputRefs.Script)
	if err != nil {
		return reviewContext{}, err
	}
	if build.InputRefs.MotionSpec != rec.InputRefs.MotionSpec || build.InputRefs.VoiceHash != voice.Hash() {
		return reviewContext{}, domain.ErrAnimaticStale
	}
	rc := reviewContext{rec: rec, motion: motion, build: build, lines: map[string]string{}}
	cv, err := d.store.Version(ctx, projectID, rec.InputRefs.VisualConcept)
	if err != nil {
		return reviewContext{}, err
	}
	if err := decodeInput(cv.Document, &rc.concept, "ngôn ngữ hình ảnh", rec.InputRefs.VisualConcept); err != nil {
		return reviewContext{}, err
	}
	sb, err := d.rendering.StoryboardVersion(ctx, projectID, rec.InputRefs.Storyboard)
	if err != nil {
		return reviewContext{}, err
	}
	if err := decodeInput(sb.Document, &rc.storyboard, "storyboard", rec.InputRefs.Storyboard); err != nil {
		return reviewContext{}, err
	}
	sv, err := d.authoring.LatestScriptVersion(ctx, projectID)
	if err != nil {
		return reviewContext{}, err
	}
	script, err := domain.NewConceptInput(sv, nil)
	if err != nil {
		return reviewContext{}, err
	}
	for _, b := range script.Beats {
		for _, line := range script.Lines[b.Key] {
			rc.lines[line.ID] = line.Text
		}
	}
	return rc, nil
}

// previewOf turns the AI's proposal into the preview of the draft it was made on.
func previewOf(rc reviewContext, p domain.AnimaticReviewProposal) AnimaticReviewPreview {
	shots := map[string]bool{}
	for _, s := range rc.motion.Shots {
		shots[s.ShotID] = true
	}
	out := AnimaticReviewPreview{Summary: p.Summary, Issues: []AnimaticIssuePreview{}, Revision: rc.rec.Revision, BuildNo: rc.build.BuildNo}
	for _, is := range p.Issues {
		unknown := []string{}
		for _, s := range is.ShotIDs {
			if !shots[strings.TrimSpace(s)] {
				unknown = append(unknown, s)
			}
		}
		out.Issues = append(out.Issues, AnimaticIssuePreview{AnimaticIssueInput: is, UnknownShots: unknown})
	}
	return out
}

// Review has the AI read the animatic and propose a summary and issues, in one
// model turn. Under an AI run the flow stops with the preview; applying it
// adds the proposed issues (open, from the AI) and replaces the summary, only
// if neither the draft nor its animatic changed since the preview. Leaving an
// issue out of the applied reply leaves it out of the review.
func (d *AnimaticReviewDesk) Review(ctx context.Context, projectID, note string) (*AnimaticState, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	if d.reviewRunning(projectID) {
		return nil, d.running.busy(projectID, animaticReviewRunKey)
	}
	rc, err := d.reviewInputs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	model, err := d.modelFor(ctx, projectID)
	if err != nil {
		return nil, err
	}
	runCtx, done := ctx, func() {}
	if d.running != nil {
		runCtx, done = d.running.start(ctx, projectID, animaticReviewRunKey)
	}
	defer done()
	reply, err := askJSON(runCtx, d.llm, d.prompts, askCall{ProjectID: projectID, Role: domain.PromptRoleAnimaticReview,
		Step: AnimaticStep, Model: model, MaxTokens: d.maxTokens}, animaticVars(rc, note))
	done()
	if err != nil {
		return nil, err
	}
	proposal, err := domain.ParseAnimaticReply(reply)
	if err != nil {
		return nil, err
	}
	pv := previewOf(rc, proposal)
	if err := stopForPreview(ctx, pv); err != nil {
		return nil, err
	}
	revision, buildNo := pv.Revision, pv.BuildNo
	if raw, ok := previewApplied(ctx); ok {
		var seen AnimaticReviewPreview
		if err := json.Unmarshal(raw, &seen); err != nil {
			return nil, fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrReviewChangedSincePreview, err)
		}
		revision, buildNo = seen.Revision, seen.BuildNo
	}
	return d.applyReview(ctx, projectID, proposal, revision, buildNo)
}

// applyReview stores the proposal on the draft it was previewed on.
func (d *AnimaticReviewDesk) applyReview(ctx context.Context, projectID string, p domain.AnimaticReviewProposal, revision, buildNo int) (*AnimaticState, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != revision || rec.Doc.Animatic == nil || rec.Doc.Animatic.BuildNo != buildNo {
		return nil, domain.ErrReviewChangedSincePreview
	}
	rec.Doc.Animatic.Summary = p.Summary
	for _, is := range p.Issues {
		rec.Doc.Issues = append(rec.Doc.Issues, is.Issue(domain.AnimaticIssueID(rec.NextIssueSeq), domain.IssueSourceAI, domain.IssueOpen))
		rec.NextIssueSeq++
	}
	if err := d.save(ctx, rec); err != nil {
		if errors.Is(err, domain.ErrReviewDraftChanged) {
			return nil, domain.ErrReviewChangedSincePreview
		}
		return nil, err
	}
	return d.State(ctx, projectID)
}
