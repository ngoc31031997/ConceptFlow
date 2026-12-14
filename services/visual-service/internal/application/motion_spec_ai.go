package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// MotionStep is the step of the prompt library and the AI channel step 13 runs on.
const MotionStep = "visual_motion"

// WithAI gives the desk the model, the prompt library and the model catalog the
// per-beat AI turn runs with.
func (d *MotionSpecDesk) WithAI(llm LLMPort, prompts PromptLibraryPort, models ModelCatalogPort, maxTokens int) *MotionSpecDesk {
	d.llm, d.prompts, d.models, d.maxTokens = llm, prompts, models, maxTokens
	return d
}

// aiReady fails with ErrLLMNotConfigured when the desk has no AI wired in.
func (d *MotionSpecDesk) aiReady() error {
	if d.llm == nil || d.prompts == nil || d.models == nil {
		return ErrLLMNotConfigured
	}
	return nil
}

// modelFor is the model the video's step 13 runs on.
func (d *MotionSpecDesk) modelFor(ctx context.Context, projectID string) (string, error) {
	m, err := d.store.MotionModel(ctx, projectID)
	if err != nil || m != "" {
		return m, err
	}
	return d.models.StepDefaultModel(ctx, MotionStep)
}

// SetModel saves the model the video's step 13 runs on; "" is the step default.
func (d *MotionSpecDesk) SetModel(ctx context.Context, projectID, model string) (*MotionState, error) {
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
	if err := d.store.SetMotionModel(ctx, projectID, model); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// withModels adds the video's model, the step default and the catalog to the
// screen when the desk has an AI.
func (d *MotionSpecDesk) withModels(ctx context.Context, projectID string, st *MotionState) (*MotionState, error) {
	st.Models = []ModelOption{}
	if d.models == nil {
		return st, nil
	}
	var err error
	if st.Model, err = d.store.MotionModel(ctx, projectID); err != nil {
		return nil, err
	}
	if st.DefaultModel, err = d.models.StepDefaultModel(ctx, MotionStep); err != nil {
		return nil, err
	}
	if st.Models, err = d.models.Models(ctx); err != nil {
		return nil, err
	}
	return st, nil
}

// previewedRevision is the draft revision of the preview a paste run applies,
// and whether the call applies one.
func previewedRevision(ctx context.Context) (int, bool, error) {
	raw, ok := previewApplied(ctx)
	if !ok {
		return 0, false, nil
	}
	var seen MotionBeatPreview
	if err := json.Unmarshal(raw, &seen); err != nil {
		return 0, false, fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrMotionShotChanged, err)
	}
	return seen.Revision, true, nil
}

// GenerateBeat has the AI write the motion of the shots of one beat, in one
// model turn, so an AI outside the system can answer it. The reply is read
// strictly and merged as PreviewBeat shows it; under an AI run the flow stops
// there with the preview, stills included, and applying it stores the shots
// only if the draft still has the revision the preview was made on, without
// drawing the stills again. The beat is held in the running register for the
// model turn only, so a cancel frees it at once.
func (d *MotionSpecDesk) GenerateBeat(ctx context.Context, projectID, beat, note string) (*MotionState, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := l.requireAll(); err != nil {
		return nil, err
	}
	rec, err := d.draft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(rec.InputRefs.MotionSourceVersions.Changed(l.versions)) > 0 {
		return nil, domain.ErrMotionInputsOutdated
	}
	if len(rec.Doc.BeatShots(beat)) == 0 {
		return nil, domain.ErrUnknownMotionBeat
	}
	if err := d.beatBusy(projectID, beat); err != nil {
		return nil, err
	}
	src, err := d.sources(ctx, projectID, rec.InputRefs.MotionSourceVersions, l)
	if err != nil {
		return nil, err
	}
	finish(&rec, src)
	model, err := d.modelFor(ctx, projectID)
	if err != nil {
		return nil, err
	}

	runCtx, done := d.runBeat(ctx, projectID, beat)
	defer done()
	reply, err := askJSON(runCtx, d.llm, d.prompts, askCall{ProjectID: projectID, Role: domain.PromptRoleMotionSpecBeat,
		Step: MotionStep, Model: model, MaxTokens: d.maxTokens}, motionVars(rec, src, beat, note))
	done()
	if err != nil {
		return nil, err
	}
	proposals, err := domain.ParseMotionReply(reply)
	if err != nil {
		return nil, err
	}
	pv, err := d.previewBeat(ctx, projectID, beat, proposals, previewWanted(ctx))
	if errors.Is(err, domain.ErrInvalidEdit) {
		return nil, fmt.Errorf("%w: %v", domain.ErrUnreadableReply, err)
	}
	if err != nil {
		return nil, err
	}
	if err := stopForPreview(ctx, pv); err != nil {
		return nil, err
	}
	revision := pv.Revision
	if seen, ok, err := previewedRevision(ctx); err != nil {
		return nil, err
	} else if ok {
		revision = seen
	}
	return d.ApplyBeat(ctx, projectID, beat, proposals, revision)
}

// runBeat holds the beat in the running register for one command; without a
// register the command runs under ctx and holds nothing.
func (d *MotionSpecDesk) runBeat(ctx context.Context, projectID, beat string) (context.Context, func()) {
	if d.running == nil {
		return ctx, func() {}
	}
	return d.running.start(ctx, projectID, beat)
}
