package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// renderScreen is the draft screen a render runs on, refused when the step
// cannot run or the draft pins older inputs than the latest.
func (d *AnimationProductionDesk) renderScreen(ctx context.Context, projectID string) (*AnimationProductionState, error) {
	st, err := d.draftScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := st.latest.runError(); err != nil {
		return nil, err
	}
	if st.draft.InputRefs != st.latest.versions {
		return nil, domain.ErrAnimationInputsOutdated
	}
	return st, nil
}

// shotScene builds the scene of shot shotID with timeline tl on the draft
// screen: the frame of the pinned storyboard coloured by the visual concept it
// pins, the step 15 files and the kit, which must still be the pinned one.
func (d *AnimationProductionDesk) shotScene(ctx context.Context, st *AnimationProductionState, shotID string, tl domain.ShotTimeline) (domain.ShotScene, error) {
	projectID := st.draft.ProjectID
	kit, err := d.kit(ctx, projectID)
	if err != nil {
		return domain.ShotScene{}, err
	}
	if domain.KitHash(kit) != st.draft.InputRefs.KitHash {
		return domain.ShotScene{}, domain.ErrAnimationInputsOutdated
	}
	n := st.built.sources.Storyboard.SourceVersions.VisualConcept
	cv, err := d.store.ConceptVersion(ctx, projectID, n)
	if err != nil {
		return domain.ShotScene{}, fmt.Errorf("đọc ngôn ngữ hình ảnh v%d mà storyboard ghim: %w", n, err)
	}
	var concept domain.Document
	if err := decodeInput(cv.Document, &concept, "ngôn ngữ hình ảnh", n); err != nil {
		return domain.ShotScene{}, err
	}
	return domain.BuildShotScene(domain.ShotSceneInput{ProjectID: projectID, Sources: st.built.sources, Concept: concept, Kit: kit,
		ShotID: shotID, Timeline: tl})
}

// startRender sends shot shotID of the draft screen to render: it checks the
// shot can render, records a pending render (one animation_builds row, the
// shot row pointed at it) and hands its command to the orchestrator. It is
// domain.ErrUnknownAnimationShot, domain.ErrAnimationBuildRunning while the
// shot's latest render has no outcome within the timeout,
// domain.ErrTimelineIncomplete while an action has no parameters, a
// *domain.ShotRenderChecksError while a check error blocks the render, and
// domain.ErrShotRenderRequestFailed (the render recorded failed) when the
// orchestrator does not take the command.
func (d *AnimationProductionDesk) startRender(ctx context.Context, st *AnimationProductionState, shotID string) error {
	sh, ok := st.motionShot(shotID)
	if !ok {
		return domain.ErrUnknownAnimationShot
	}
	if d.runningShot(st.built, shotID) {
		return domain.ErrAnimationBuildRunning
	}
	row := st.built.rows[shotID]
	if !sh.IsStatic {
		for _, a := range sh.Actions {
			if row.Timeline.Params(a.ActionID) == nil {
				return domain.ErrTimelineIncomplete
			}
		}
	}
	if blocking := domain.RenderBlockingChecks(st.built.Checks, shotID); len(blocking) > 0 {
		return &domain.ShotRenderChecksError{ShotID: shotID, Checks: blocking}
	}
	scene, err := d.shotScene(ctx, st, shotID, row.Timeline)
	if err != nil {
		return err
	}
	projectID, version, rs := st.draft.ProjectID, st.draft.Version, st.draft.Draft.RenderSettings
	build, err := d.store.InsertAnimationBuild(ctx, projectID, version, row, st.built.RenderHashes[shotID],
		func(buildNo, shotVersion int) (json.RawMessage, error) {
			return json.Marshal(domain.NewShotRenderCommand(projectID, version, buildNo, shotVersion, rs, scene))
		})
	if err != nil {
		return err
	}
	if err := d.renders.RequestShotRender(ctx, projectID, build.BuildNo, build.Request); err != nil {
		reason := fmt.Sprintf("không gửi được lệnh render tới orchestrator: %v", err)
		failed := domain.AnimationBuildResult{Status: domain.BuildFailed, Error: reason, UsedAssets: []domain.UsedAsset{}}
		if ferr := d.store.FinishAnimationBuild(ctx, projectID, build.BuildNo, failed); ferr != nil {
			return fmt.Errorf("%w: %s · render %d: %v (và không ghi được lỗi vào bản render: %v)", domain.ErrShotRenderRequestFailed, shotID, build.BuildNo, err, ferr)
		}
		return fmt.Errorf("%w: %s · render %d: %v", domain.ErrShotRenderRequestFailed, shotID, build.BuildNo, err)
	}
	return nil
}

// Render sends one shot of the draft to render again (no AI): see startRender.
// The draft must pin the latest inputs (domain.ErrAnimationInputsOutdated).
func (d *AnimationProductionDesk) Render(ctx context.Context, projectID, shotID string) (*AnimationProductionState, error) {
	st, err := d.renderScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := d.startRender(ctx, st, shotID); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// CancelRender drops shot render buildNo while it waits in rendering's queue
// or is being built: rendering stops building it (or skips it when its turn
// comes), and the shot leaves "rendering" at once and can be sent to render
// again, keeping its last ready render. The outcome rendering reports for it
// is refused (domain.ErrAnimationBuildFinished). When rendering does not take
// the stop, nothing changes and the error wraps ErrShotRenderStopFailed.
func (d *AnimationProductionDesk) CancelRender(ctx context.Context, projectID string, buildNo int) (*AnimationProductionState, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	stop := func(ctx context.Context) error { return d.rendering.CancelShotRender(ctx, projectID, buildNo) }
	if err := d.store.CancelAnimationBuild(ctx, projectID, buildNo, stop); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// Codes of a shot the batch render left out.
const (
	renderSkipIncomplete = "timeline_incomplete"
	renderSkipChecks     = "checks_failed"
	renderSkipRunning    = "build_running"
	renderSkipChanged    = "draft_changed"
)

// RenderSkip is a shot of a batch render that was not sent, and why.
type RenderSkip struct {
	ShotID string `json:"shot_id"`
	Code   string `json:"code"`
}

// AnimationRenderState is the screen after a batch render, with the shots it
// left out.
type AnimationRenderState struct {
	*AnimationProductionState
	Skipped []RenderSkip `json:"skipped"`
}

// renderSkipCode is the code of a shot-level refusal a batch render skips
// over; "" for an error that stops the batch.
func renderSkipCode(err error) string {
	switch {
	case errors.Is(err, domain.ErrTimelineIncomplete):
		return renderSkipIncomplete
	case errors.Is(err, domain.ErrAnimationChecksFailed):
		return renderSkipChecks
	case errors.Is(err, domain.ErrAnimationBuildRunning):
		return renderSkipRunning
	case errors.Is(err, domain.ErrAnimationDraftChanged):
		return renderSkipChanged
	}
	return ""
}

// RenderShots sends each listed shot of the draft to render, in the order
// given. A shot that cannot render now (no parameters, a blocking check, a
// render running, its row written meanwhile) is skipped and listed with its
// code; any other error stops the batch, the shots already sent staying sent.
// An empty list, a repeated or an unknown shot is domain.ErrInvalidEdit.
func (d *AnimationProductionDesk) RenderShots(ctx context.Context, projectID string, shotIDs []string) (*AnimationRenderState, error) {
	if len(shotIDs) == 0 {
		return nil, shapeEditError("shots phải có ít nhất một shot")
	}
	st, err := d.renderScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, id := range shotIDs {
		if _, ok := st.motionShot(id); !ok {
			return nil, shapeEditError(fmt.Sprintf("shot %q không có trong motion-spec v%d", id, st.draft.InputRefs.MotionSpec))
		}
		if seen[id] {
			return nil, shapeEditError(fmt.Sprintf("shot %q lặp trong danh sách", id))
		}
		seen[id] = true
	}
	skipped := []RenderSkip{}
	for _, id := range shotIDs {
		err := d.startRender(ctx, st, id)
		if err == nil {
			continue
		}
		code := renderSkipCode(err)
		if code == "" {
			return nil, err
		}
		skipped = append(skipped, RenderSkip{ShotID: id, Code: code})
	}
	out, err := d.State(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return &AnimationRenderState{AnimationProductionState: out, Skipped: skipped}, nil
}

// renderAfterApply sends a shot whose AI timeline was just stored to render,
// unless the shot cannot render yet (no parameters, a blocking check): then the
// timeline stays stored and the checks show why. The orchestrator not taking
// the command is an error that says the timeline is stored.
func (d *AnimationProductionDesk) renderAfterApply(ctx context.Context, projectID, shotID string) (*AnimationProductionState, error) {
	st, err := d.renderScreen(ctx, projectID)
	if err != nil {
		return nil, err
	}
	err = d.startRender(ctx, st, shotID)
	switch {
	case err == nil, errors.Is(err, domain.ErrTimelineIncomplete), errors.Is(err, domain.ErrAnimationChecksFailed):
		return d.State(ctx, projectID)
	default:
		return nil, fmt.Errorf("đã lưu timeline của %s nhưng chưa render được: %w", shotID, err)
	}
}

// previewStill has rendering's shot builder check the shot with timeline tl
// and draw its last frame into the preview: the still when it builds, else
// what the builder cannot build in render_errors and no still. A builder that
// reports nothing wrong yet gives no image is domain.ErrShotStillFailed: the
// preview never carries an empty image.
func (d *AnimationProductionDesk) previewStill(ctx context.Context, st *AnimationProductionState, pv *ShotTimelinePreview) error {
	scene, err := d.shotScene(ctx, st, pv.ShotID, pv.Timeline)
	if err != nil {
		return err
	}
	res, err := d.rendering.ShotTimelineCheck(ctx, st.draft.ProjectID, domain.ShotTimelineCheckRequest{ShotScene: scene, StillAtSeconds: scene.DurationSeconds})
	if err != nil {
		return err
	}
	if len(res.Errors) > 0 {
		pv.RenderErrors = res.Errors
		return nil
	}
	if strings.TrimSpace(res.PNGBase64) == "" {
		return fmt.Errorf("%w %s: rendering không báo lỗi nhưng trả ảnh rỗng", domain.ErrShotStillFailed, pv.ShotID)
	}
	pv.StillPNGBase64 = res.PNGBase64
	return nil
}
