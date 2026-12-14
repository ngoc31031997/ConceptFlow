package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// AnimationStep is the step of the prompt library and the AI channel step 16 runs on.
const AnimationStep = "visual_animation"

// RunScopeAnimation is the running-register scope of step 16; its keys are shot ids.
const RunScopeAnimation = "animation"

// WithAI gives the desk the model, the prompt library and the model catalog the
// per-shot AI turn runs with.
func (d *AnimationProductionDesk) WithAI(llm LLMPort, prompts PromptLibraryPort, models ModelCatalogPort, maxTokens int) *AnimationProductionDesk {
	d.llm, d.prompts, d.models, d.maxTokens = llm, prompts, models, maxTokens
	return d
}

// WithRunRegistry shares the service's register of running AI commands.
func (d *AnimationProductionDesk) WithRunRegistry(r *RunRegistry) *AnimationProductionDesk {
	d.running = r.Scope(RunScopeAnimation)
	return d
}

func (d *AnimationProductionDesk) aiReady() error {
	if d.llm == nil || d.prompts == nil || d.models == nil {
		return ErrLLMNotConfigured
	}
	return nil
}

// aiRunningShots counts the video's shots an AI turn is writing now.
func (d *AnimationProductionDesk) aiRunningShots(projectID string) int {
	if d.running == nil {
		return 0
	}
	n := 0
	for _, w := range d.running.reg.List(projectID) {
		if w.Scope == RunScopeAnimation {
			n++
		}
	}
	return n
}

func (d *AnimationProductionDesk) modelFor(ctx context.Context, projectID string) (string, error) {
	m, err := d.store.AnimationModel(ctx, projectID)
	if err != nil || m != "" {
		return m, err
	}
	return d.models.StepDefaultModel(ctx, AnimationStep)
}

// SetModel saves the model the video's step 16 runs on; "" is the step default.
func (d *AnimationProductionDesk) SetModel(ctx context.Context, projectID, model string) (*AnimationProductionState, error) {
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
	if err := d.store.SetAnimationModel(ctx, projectID, model); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// withModels adds the video's model, the step default and the catalog to the
// screen when the desk has an AI.
func (d *AnimationProductionDesk) withModels(ctx context.Context, projectID string, st *AnimationProductionState) error {
	if d.models == nil {
		return nil
	}
	var err error
	if st.Model, err = d.store.AnimationModel(ctx, projectID); err != nil {
		return err
	}
	if st.DefaultModel, err = d.models.StepDefaultModel(ctx, AnimationStep); err != nil {
		return err
	}
	st.Models, err = d.models.Models(ctx)
	return err
}

// ShotTimelinePreview is what applying the AI's timeline of a shot would
// store: the timeline with the Creator's fields kept, the check items of the
// shot with it, the Creator fields that won over the reply, the fields step 13
// wrote that won over it (MotionKept: "ACT-x.params", "extra_placements"), and
// the shot row revision it was made on. Exactly one of StillPNGBase64 (the
// last frame of the shot as rendering's shot builder draws it, base64 PNG) and
// RenderErrors (what the builder cannot build) is set; the other is left out
// of the JSON.
type ShotTimelinePreview struct {
	ShotID         string                     `json:"shot_id"`
	Timeline       domain.ShotTimeline        `json:"timeline"`
	Checks         []domain.AnimationCheck    `json:"checks"`
	CreatorKept    []string                   `json:"creator_kept"`
	MotionKept     []string                   `json:"motion_kept"`
	StillPNGBase64 string                     `json:"still_png_base64,omitempty"`
	RenderErrors   []domain.ShotTimelineIssue `json:"render_errors,omitempty"`
	Revision       int                        `json:"revision"`
}

// Generate has the AI write the timeline of one shot, in one model turn. Only
// a shot that misses parameters or has a check error needs one: any other is
// domain.ErrAnimationShotHasNoErrors. The reply is read strictly (a malformed
// one is domain.ErrUnreadableReply and nothing is stored); the fields the
// Creator wrote win over it, and so do the ones step 13 wrote when the turn
// only fills what is missing (see motionKeptFields). Under an AI run the flow
// stops with the preview, whose still (or the builder's errors) rendering's
// timeline-check gives; applying it stores the timeline with the shot's
// current input hash only if the shot row is still at the previewed revision.
// Applying renders nothing: rendering starts from Render or RenderShots. The
// shot is held in the running register for the model turn only.
func (d *AnimationProductionDesk) Generate(ctx context.Context, projectID, shotID, note string) (*AnimationProductionState, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	if d.running != nil {
		if err := d.running.busy(projectID, shotID); err != nil {
			return nil, err
		}
	}
	st, sh, err := d.generateScreen(ctx, projectID, shotID)
	if err != nil {
		return nil, err
	}
	if _, applying := previewApplied(ctx); !applying && !st.shotNeedsAI(sh) {
		return nil, domain.ErrAnimationShotHasNoErrors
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
	reply, err := askJSON(runCtx, d.llm, d.prompts, askCall{ProjectID: projectID, Role: domain.PromptRoleShotTimeline,
		Step: AnimationStep, Model: model, MaxTokens: d.maxTokens}, shotTimelineVars(st, sh, note))
	done()
	if err != nil {
		return nil, err
	}
	views, states := st.built.assetVocabulary()
	proposed, err := domain.ParseShotTimelineReply(reply, sh, views, states)
	if err != nil {
		return nil, err
	}
	pv, err := d.previewTimeline(st, sh, proposed)
	if err != nil {
		return nil, err
	}
	if previewWanted(ctx) {
		if err := d.previewStill(ctx, st, &pv); err != nil {
			return nil, err
		}
	}
	if err := stopForPreview(ctx, pv); err != nil {
		return nil, err
	}
	revision := pv.Revision
	if raw, ok := previewApplied(ctx); ok {
		var seen ShotTimelinePreview
		if err := json.Unmarshal(raw, &seen); err != nil {
			return nil, fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrAnimationShotChangedSincePreview, err)
		}
		revision = seen.Revision
	}
	return d.applyTimeline(ctx, projectID, shotID, proposed, revision)
}

// generateScreen is the draft screen a shot's AI turn runs on, refused when
// the step cannot run, the draft pins older inputs, the shot is unknown or it
// renders now.
func (d *AnimationProductionDesk) generateScreen(ctx context.Context, projectID, shotID string) (*AnimationProductionState, domain.MotionShot, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, domain.MotionShot{}, err
	}
	if err := st.latest.runError(); err != nil {
		return nil, domain.MotionShot{}, err
	}
	if st.draft.InputRefs != st.latest.versions {
		return nil, domain.MotionShot{}, domain.ErrAnimationInputsOutdated
	}
	sh, ok := st.motionShot(shotID)
	if !ok {
		return nil, domain.MotionShot{}, domain.ErrUnknownAnimationShot
	}
	if d.runningShot(st.built, shotID) {
		return nil, domain.MotionShot{}, domain.ErrAnimationBuildRunning
	}
	return st, sh, nil
}

// shotNeedsAI reports whether shot sh misses a parameter or has a check
// error other than not being rendered: the only shots an AI turn is for.
func (st *AnimationProductionState) shotNeedsAI(sh domain.MotionShot) bool {
	row := st.built.rows[sh.ShotID]
	if !sh.IsStatic {
		for _, a := range sh.Actions {
			if row.Timeline.Params(a.ActionID) == nil {
				return true
			}
		}
	}
	for _, c := range domain.ShotChecks(st.Checks, sh.ShotID) {
		if c.Level == domain.AnimationLevelError && c.Code != domain.ANNotRendered {
			return true
		}
	}
	return false
}

// motionKeptFields are the timeline fields of shot sh the AI turn keeps as
// step 13 wrote them: when the shot's only errors are missing parameters and
// not being rendered, the turn just fills what is missing, so every action's
// parameters and the extra placements that still equal the motion-spec's
// stay. A shot with any other error gets none: the AI may rewrite them.
func (st *AnimationProductionState) motionKeptFields(sh domain.MotionShot) []string {
	for _, c := range domain.ShotChecks(st.Checks, sh.ShotID) {
		if c.Level == domain.AnimationLevelError && c.Code != domain.ANParams && c.Code != domain.ANNotRendered {
			return []string{}
		}
	}
	row := st.built.rows[sh.ShotID]
	params, extra := timelineSources(row, sh)
	out := []string{}
	for _, a := range sh.Actions {
		if params[a.ActionID] == TimelineSourceMotionSpec {
			out = append(out, a.ActionID+creatorFieldParamsSuffix)
		}
	}
	if extra == TimelineSourceMotionSpec {
		out = append(out, creatorFieldExtraPlacements)
	}
	return out
}

// keptTimelineFields are the fields of the row that win over the AI's
// timeline of shot sh: the Creator's, then those motionKeptFields keeps.
func (st *AnimationProductionState) keptTimelineFields(sh domain.MotionShot) []string {
	return append(append([]string{}, st.built.rows[sh.ShotID].CreatorFields...), st.motionKeptFields(sh)...)
}

// keepRowFields lays the row's value of each of fields over the AI's timeline
// and names the ones kept. review_note is not part of a timeline.
func keepRowFields(row domain.ShotProduction, proposed domain.ShotTimeline, fields []string) (domain.ShotTimeline, []string) {
	tl := domain.ShotTimeline{ExtraPlacements: append([]domain.ExtraPlacement{}, proposed.ExtraPlacements...),
		Tracks: append([]domain.TimelineTrack{}, proposed.Tracks...)}
	kept := []string{}
	for _, f := range fields {
		switch {
		case f == creatorFieldExtraPlacements:
			tl.ExtraPlacements = append([]domain.ExtraPlacement{}, row.Timeline.Normalized().ExtraPlacements...)
			kept = append(kept, f)
		case strings.HasSuffix(f, creatorFieldParamsSuffix):
			id := strings.TrimSuffix(f, creatorFieldParamsSuffix)
			params := row.Timeline.Params(id)
			if params == nil {
				continue
			}
			for i := range tl.Tracks {
				if tl.Tracks[i].ActionID == id {
					tl.Tracks[i].Params = params
					kept = append(kept, f)
				}
			}
		}
	}
	return tl, kept
}

// previewTimeline is the preview of the AI's timeline on the shot as the
// screen shows it.
func (d *AnimationProductionDesk) previewTimeline(st *AnimationProductionState, sh domain.MotionShot, proposed domain.ShotTimeline) (ShotTimelinePreview, error) {
	row := st.built.rows[sh.ShotID]
	tl, kept := keepRowFields(row, proposed, st.keptTimelineFields(sh))
	creatorKept, motionKept := []string{}, []string{}
	for _, f := range kept {
		if hasField(row.CreatorFields, f) {
			creatorKept = append(creatorKept, f)
		} else {
			motionKept = append(motionKept, f)
		}
	}
	views, states := st.built.assetVocabulary()
	if err := domain.ValidateTimeline(sh, tl, views, states); err != nil {
		return ShotTimelinePreview{}, fmt.Errorf("trường Creator đã sửa không còn hợp với shot, sửa tay trước khi chạy lại: %w", err)
	}
	rows := make(map[string]domain.ShotProduction, len(st.built.rows))
	for id, r := range st.built.rows {
		rows[id] = r
	}
	row.Timeline, row.InputHash = tl, st.built.InputHashes[sh.ShotID]
	rows[sh.ShotID] = row
	rec := st.draft
	built := domain.BuildAnimationProduction(domain.AnimationBuildInput{ProjectID: rec.ProjectID, Version: rec.Version,
		Sources: st.built.sources, Pinned: rec.InputRefs, Latest: st.latest.domainLatest(), RenderSettings: rec.Draft.RenderSettings,
		Rows: rows, Builds: st.built.builds, Now: d.now().UTC(), BuildTimeout: d.buildTimeout})
	return ShotTimelinePreview{ShotID: sh.ShotID, Timeline: tl.Normalized(), Checks: domain.ShotChecks(built.Checks, sh.ShotID),
		CreatorKept: creatorKept, MotionKept: motionKept, Revision: st.built.rows[sh.ShotID].Revision}, nil
}

// applyTimeline stores the AI's timeline on the shot row it was previewed on,
// with the kept fields as they are now, and the shot's current input hash.
// It renders nothing.
func (d *AnimationProductionDesk) applyTimeline(ctx context.Context, projectID, shotID string, proposed domain.ShotTimeline, revision int) (*AnimationProductionState, error) {
	st, sh, err := d.generateScreen(ctx, projectID, shotID)
	if err != nil {
		return nil, err
	}
	row := st.built.rows[shotID]
	if row.Revision != revision {
		return nil, domain.ErrAnimationShotChangedSincePreview
	}
	pv, err := d.previewTimeline(st, sh, proposed)
	if err != nil {
		return nil, err
	}
	at := d.now().UTC()
	row.Timeline, row.InputHash, row.WrittenAt = pv.Timeline, st.built.InputHashes[shotID], &at
	if err := d.store.SaveShotRow(ctx, projectID, st.draft.Version, row); err != nil {
		if errors.Is(err, domain.ErrAnimationDraftChanged) {
			return nil, domain.ErrAnimationShotChangedSincePreview
		}
		return nil, err
	}
	return d.State(ctx, projectID)
}
