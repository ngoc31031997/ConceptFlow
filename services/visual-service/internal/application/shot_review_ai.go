package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// ShotReviewStep is the step of the prompt library and the AI channel step 17 runs on.
const ShotReviewStep = "visual_shot_review"

// ShotReviewModelPort reads from llm-service the models, the step default and
// the channel the step's AI turn runs on.
type ShotReviewModelPort interface {
	ModelCatalogPort
	// StepChannel returns the AI channel (api, extension or manual) of step.
	StepChannel(ctx context.Context, step string) (string, error)
}

// WithAI gives the desk the model, the prompt library and the model catalog the
// per-shot AI review runs with.
func (d *ShotReviewDesk) WithAI(llm LLMPort, prompts PromptLibraryPort, models ShotReviewModelPort, maxTokens int) *ShotReviewDesk {
	d.llm, d.prompts, d.models, d.maxTokens = llm, prompts, models, maxTokens
	return d
}

func (d *ShotReviewDesk) aiReady() error {
	if d.llm == nil || d.prompts == nil || d.models == nil {
		return ErrLLMNotConfigured
	}
	return nil
}

func (d *ShotReviewDesk) modelFor(ctx context.Context, projectID string) (string, error) {
	m, err := d.store.ShotReviewModel(ctx, projectID)
	if err != nil || m != "" {
		return m, err
	}
	return d.models.StepDefaultModel(ctx, ShotReviewStep)
}

// SetModel saves the model the video's step 17 runs on; "" is the step default.
func (d *ShotReviewDesk) SetModel(ctx context.Context, projectID, model string) (*ShotReviewState, error) {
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
	if err := d.store.SetShotReviewModel(ctx, projectID, model); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// withModels adds the video's model, the step default, the catalog and the
// step's channel to the screen when the desk has an AI.
func (d *ShotReviewDesk) withModels(ctx context.Context, projectID string, st *ShotReviewState) error {
	if d.models == nil {
		return nil
	}
	var err error
	if st.Model, err = d.store.ShotReviewModel(ctx, projectID); err != nil {
		return err
	}
	if st.DefaultModel, err = d.models.StepDefaultModel(ctx, ShotReviewStep); err != nil {
		return err
	}
	if st.Channel, err = d.models.StepChannel(ctx, ShotReviewStep); err != nil {
		return err
	}
	st.Models, err = d.models.Models(ctx)
	return err
}

// ShotReviewPreview is what applying the AI's review of a shot would add: the
// issues, with the render and the draft revision they were proposed on.
type ShotReviewPreview struct {
	ShotID        string                  `json:"shot_id"`
	RenderVersion int                     `json:"render_version"`
	Issues        []domain.ShotIssueInput `json:"issues"`
	Revision      int                     `json:"revision"`
}

// reviewDraft is the draft a shot's AI review runs on, the index of the shot in
// it and what is locked now. It is refused when there is no draft, a newer
// animation-production is locked than the draft pins, or the draft has no such
// shot.
func (d *ShotReviewDesk) reviewDraft(ctx context.Context, projectID, shotID string) (ShotReviewRecord, int, *shotReviewLatest, error) {
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return rec, -1, nil, err
	}
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return rec, -1, nil, err
	}
	if l.animation > rec.InputRefs.AnimationProduction {
		return rec, -1, nil, domain.ErrShotReviewInputsOutdated
	}
	i := rec.Draft.Shot(shotID)
	if i < 0 {
		return rec, -1, nil, domain.ErrUnknownReviewShot
	}
	return rec, i, l, nil
}

// Review has the AI read what is written about one rendered shot and propose
// issues, in one model turn; it sees no picture. The reply is read strictly (a
// malformed one is domain.ErrUnreadableReply and nothing is stored). Under an
// AI run the flow stops with the preview; applying it adds the proposed issues
// (open, from the AI) only if neither the draft nor the shot's render changed
// since the preview. No decision and no existing issue changes. The shot is
// held in the running register for the model turn only.
func (d *ShotReviewDesk) Review(ctx context.Context, projectID, shotID, note string) (*ShotReviewState, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	if d.running != nil {
		if err := d.running.busy(projectID, shotID); err != nil {
			return nil, err
		}
	}
	rec, i, l, err := d.reviewDraft(ctx, projectID, shotID)
	if err != nil {
		return nil, err
	}
	vars, err := d.reviewVars(ctx, projectID, rec, rec.Draft.Shots[i], l, note)
	if err != nil {
		return nil, err
	}
	model, err := d.modelFor(ctx, projectID)
	if err != nil {
		return nil, err
	}
	runCtx, done := ctx, func() {}
	if d.running != nil {
		runCtx, done = d.running.start(ctx, projectID, shotID)
	}
	defer done()
	reply, err := askJSON(runCtx, d.llm, d.prompts, askCall{ProjectID: projectID, Role: domain.PromptRoleShotReview,
		Step: ShotReviewStep, Model: model, MaxTokens: d.maxTokens}, vars)
	done()
	if err != nil {
		return nil, err
	}
	issues, err := domain.ParseShotReviewReply(reply, shotID)
	if err != nil {
		return nil, err
	}
	pv := ShotReviewPreview{ShotID: shotID, RenderVersion: rec.Draft.Shots[i].RenderVersion, Issues: issues, Revision: rec.Revision}
	if err := stopForPreview(ctx, pv); err != nil {
		return nil, err
	}
	seen := pv
	if raw, ok := previewApplied(ctx); ok {
		if err := json.Unmarshal(raw, &seen); err != nil {
			return nil, fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrShotReviewChangedSincePreview, err)
		}
	}
	return d.applyReview(ctx, projectID, shotID, issues, seen.Revision, seen.RenderVersion)
}

// applyReview adds the proposed issues to the draft they were previewed on.
// With no issue nothing is written.
func (d *ShotReviewDesk) applyReview(ctx context.Context, projectID, shotID string, issues []domain.ShotIssueInput,
	revision, renderVersion int) (*ShotReviewState, error) {
	rec, i, _, err := d.reviewDraft(ctx, projectID, shotID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != revision || rec.Draft.Shots[i].RenderVersion != renderVersion {
		return nil, domain.ErrShotReviewChangedSincePreview
	}
	if len(issues) == 0 {
		return d.State(ctx, projectID)
	}
	at := d.now().UTC()
	for _, in := range issues {
		if _, err := rec.Draft.AddIssue(in, domain.IssueSourceAI, &rec.NextIssueSeq, at); err != nil {
			return nil, err
		}
	}
	if err := d.store.SaveShotReviewDraft(ctx, rec); err != nil {
		if errors.Is(err, domain.ErrShotReviewDraftChanged) {
			return nil, domain.ErrShotReviewChangedSincePreview
		}
		return nil, err
	}
	return d.State(ctx, projectID)
}
