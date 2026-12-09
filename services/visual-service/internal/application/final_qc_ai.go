package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// FinalQCStep is the step of the prompt library and the AI channel step 20 runs on.
const FinalQCStep = "visual_final_qc"

// FinalQCModelPort reads from llm-service the models, the step default and
// the channel the step's AI turn runs on.
type FinalQCModelPort interface {
	ModelCatalogPort
	// StepChannel returns the AI channel (api, extension or manual) of step.
	StepChannel(ctx context.Context, step string) (string, error)
}

// WithAI gives the desk the model, the prompt library and the model catalog
// the AI content review runs with.
func (d *FinalQCDesk) WithAI(llm LLMPort, prompts PromptLibraryPort, models FinalQCModelPort, maxTokens int) *FinalQCDesk {
	d.llm, d.prompts, d.models, d.maxTokens = llm, prompts, models, maxTokens
	return d
}

func (d *FinalQCDesk) aiReady() error {
	if d.llm == nil || d.prompts == nil || d.models == nil {
		return ErrLLMNotConfigured
	}
	return nil
}

func (d *FinalQCDesk) modelFor(ctx context.Context, projectID string) (string, error) {
	m, err := d.store.FinalQCModel(ctx, projectID)
	if err != nil || m != "" {
		return m, err
	}
	return d.models.StepDefaultModel(ctx, FinalQCStep)
}

// SetModel saves the model the video's step 20 runs on; "" is the step default.
func (d *FinalQCDesk) SetModel(ctx context.Context, projectID, model string) (*FinalQCState, error) {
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
	if err := d.store.SetFinalQCModel(ctx, projectID, model); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// withModels adds the video's model, the step default, the catalog and the
// step's channel to the screen when the desk has an AI.
func (d *FinalQCDesk) withModels(ctx context.Context, projectID string, st *FinalQCState) error {
	if d.models == nil {
		return nil
	}
	var err error
	if st.Model, err = d.store.FinalQCModel(ctx, projectID); err != nil {
		return err
	}
	if st.DefaultModel, err = d.models.StepDefaultModel(ctx, FinalQCStep); err != nil {
		return err
	}
	if st.Channel, err = d.models.StepChannel(ctx, FinalQCStep); err != nil {
		return err
	}
	st.Models, err = d.models.Models(ctx)
	return err
}

// FinalQCContentPreview is what applying the AI content review would write:
// the suggestion on the central question and the claims, with the script
// version, the input hash and the draft revision it was made on.
type FinalQCContentPreview struct {
	CentralQuestion domain.FinalQCCentralQuestion `json:"central_question"`
	Claims          []domain.FinalQCClaim         `json:"claims"`
	Counts          domain.FinalQCClaimCounts     `json:"counts"`
	ScriptVersion   int                           `json:"script_version"`
	InputHash       string                        `json:"input_hash"`
	Revision        int                           `json:"revision"`
}

// contentDraft is the draft screen the content review runs on and the
// pinned locked script. It is domain.ErrFinalQCNoDraft with no draft,
// domain.ErrFinalQCLocked when only a locked version exists, and
// domain.ErrFinalQCInputsOutdated while the sound-mix or its chain (the script
// included) has a newer locked version than the pins.
func (d *FinalQCDesk) contentDraft(ctx context.Context, projectID string) (*FinalQCState, domain.ScriptVersion, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, domain.ScriptVersion{}, err
	}
	if inputsOutdated(st.Checks) {
		return nil, domain.ScriptVersion{}, domain.ErrFinalQCInputsOutdated
	}
	script := st.latest.scriptAt(st.draft.InputRefs.Script)
	if script == nil {
		return nil, domain.ScriptVersion{}, fmt.Errorf("%w: kịch bản chốt mới nhất không phải v%d mà sound-mix ghim",
			domain.ErrFinalQCInputsOutdated, st.draft.InputRefs.Script)
	}
	return st, *script, nil
}

// ReviewContent has the AI read the narration of the pinned locked script
// against its central question and kept facts, with the Creator's note, in one
// model turn; it sees no picture, video or sound. The reply is read strictly
// (a malformed one is domain.ErrUnreadableReply and nothing is stored). Under
// an AI run the flow stops with the preview; applying it writes the
// suggestion as the draft's content review, replacing the previous one, only
// if neither the draft nor the inputs changed since the preview. No item's
// result changes. The video is held in the running register for the model
// turn only.
func (d *FinalQCDesk) ReviewContent(ctx context.Context, projectID, note string) (*FinalQCState, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	if d.running != nil {
		if err := d.running.busy(projectID, FinalQCContentKey); err != nil {
			return nil, err
		}
	}
	st, script, err := d.contentDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	in, err := newFinalQCContentInput(script)
	if err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	model, err := d.modelFor(ctx, projectID)
	if err != nil {
		return nil, err
	}
	runCtx, done := ctx, func() {}
	if d.running != nil {
		runCtx, done = d.running.start(ctx, projectID, FinalQCContentKey)
	}
	defer done()
	raw, err := askJSON(runCtx, d.llm, d.prompts, askCall{ProjectID: projectID, Role: domain.PromptRoleFinalQCContent,
		Step: FinalQCStep, Model: model, MaxTokens: d.maxTokens}, in.vars(note))
	done()
	if err != nil {
		return nil, err
	}
	reply, err := domain.ParseFinalQCContentReply(raw, in.lineIDs, in.factIDs)
	if err != nil {
		return nil, err
	}
	cq := reply.CentralQuestion
	cq.Question = in.question()
	pv := FinalQCContentPreview{CentralQuestion: cq, Claims: reply.Claims, Counts: reply.Counts(), ScriptVersion: script.Version,
		InputHash: domain.FinalQCContentInputHash(script, note), Revision: st.draft.Revision}
	if err := stopForPreview(ctx, pv); err != nil {
		return nil, err
	}
	seen := pv
	if prev, ok := previewApplied(ctx); ok {
		if err := json.Unmarshal(prev, &seen); err != nil {
			return nil, fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrFinalQCChangedSincePreview, err)
		}
	}
	return d.applyContent(ctx, projectID, pv, note, seen.Revision, seen.InputHash)
}

// applyContent writes the suggestion pv as the content review of the draft
// it was previewed on (revision, inputHash). Only the content review changes.
func (d *FinalQCDesk) applyContent(ctx context.Context, projectID string, pv FinalQCContentPreview, note string, revision int,
	inputHash string) (*FinalQCState, error) {
	st, script, err := d.contentDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if st.draft.Revision != revision || domain.FinalQCContentInputHash(script, note) != inputHash || pv.InputHash != inputHash {
		return nil, domain.ErrFinalQCChangedSincePreview
	}
	rec := *st.draft
	draft := rec.Draft.Copy()
	draft.ContentReview = &domain.FinalQCContentReview{RunID: runIDFrom(ctx), ScriptVersion: pv.ScriptVersion, InputHash: pv.InputHash,
		Note: note, AppliedAt: d.now().UTC(), CentralQuestion: pv.CentralQuestion, Claims: pv.Claims, Counts: pv.Counts}
	rec.Draft = draft
	if err := d.store.SaveFinalQCDraft(ctx, rec); err != nil {
		if errors.Is(err, domain.ErrFinalQCDraftChanged) {
			return nil, domain.ErrFinalQCChangedSincePreview
		}
		return nil, err
	}
	return d.State(ctx, projectID)
}
