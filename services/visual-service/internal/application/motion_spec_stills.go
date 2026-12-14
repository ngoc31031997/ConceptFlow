package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// The last frame of each shot of a step 13 preview. Rendering's shot builder
// stages the shot as step 16 will (domain.BuildStoryboardStillScene), with the
// shot's own params and extra placements and the assets' current step 11 code,
// and draws it at the shot's last second. Nothing is written anywhere: the
// stills only travel in the preview.

// ErrMotionStillFailed: rendering did not draw the last frame of a previewed
// shot (no answer, a status other than 200, or no error and no image). It
// matches ErrRenderingFailed under errors.Is (502); the preview is refused
// rather than shown without that still.
var ErrMotionStillFailed error = renderingFailure("rendering không dựng được ảnh khung cuối")

// Codes of the render errors visual-service writes itself, without asking
// rendering.
const (
	// StillParamsMissing: an action of the shot has no params, so the shot
	// builder cannot stage it.
	StillParamsMissing = "params_missing"
	// StillKitMissing: the video has no drawing kit to draw with.
	StillKitMissing = "kit_missing"
)

// MotionShotStill is the last frame of one previewed shot as a base64 PNG, or
// what keeps it from being drawn; never both.
type MotionShotStill struct {
	ShotID         string                     `json:"shot_id"`
	StillPNGBase64 string                     `json:"still_png_base64,omitempty"`
	RenderErrors   []domain.ShotTimelineIssue `json:"render_errors,omitempty"`
}

// stillStage is what every still of one preview shares: the kit (nil when the
// video has none) and the visual concept the storyboard pins.
type stillStage struct {
	kit     json.RawMessage
	concept domain.Document
}

// previewStills draws, one shot after the other and in order, the last frame
// of each shot. A shot with an action without params, or a video with no kit,
// gets render errors and no call to rendering.
func (d *MotionSpecDesk) previewStills(ctx context.Context, projectID string, src domain.MotionSources, shots []domain.MotionShot) ([]MotionShotStill, error) {
	out := make([]MotionShotStill, 0, len(shots))
	var stage *stillStage
	for _, s := range shots {
		if missing := paramsMissing(s); len(missing) > 0 {
			out = append(out, MotionShotStill{ShotID: s.ShotID, RenderErrors: missing})
			continue
		}
		if stage == nil {
			st, err := d.stillStage(ctx, projectID, src)
			if err != nil {
				return nil, err
			}
			stage = &st
		}
		if stage.kit == nil {
			out = append(out, MotionShotStill{ShotID: s.ShotID, RenderErrors: []domain.ShotTimelineIssue{{Code: StillKitMissing,
				Text: "Dự án chưa có kit tham chiếu (bước 8), chưa dựng được ảnh khung cuối."}}})
			continue
		}
		still, err := d.shotStill(ctx, projectID, src, *stage, s)
		if err != nil {
			return nil, err
		}
		out = append(out, still)
	}
	return out, nil
}

// paramsMissing is one params_missing error per action of the shot that has
// no params.
func paramsMissing(s domain.MotionShot) []domain.ShotTimelineIssue {
	var out []domain.ShotTimelineIssue
	for _, a := range s.Actions {
		if !a.HasParams() {
			out = append(out, domain.ShotTimelineIssue{Code: StillParamsMissing, ActionID: a.ActionID,
				Text: fmt.Sprintf("%s (%s) chưa có tham số, bộ dựng chưa dựng được shot.", a.ActionID, a.Type)})
		}
	}
	return out
}

// stillStage reads the video's kit and the visual concept the pinned
// storyboard pins, which colours the frame as step 11 drew it.
func (d *MotionSpecDesk) stillStage(ctx context.Context, projectID string, src domain.MotionSources) (stillStage, error) {
	var st stillStage
	res, err := d.kits.KitOfProject(ctx, projectID)
	switch {
	case errors.Is(err, ErrNoReferencePicked) || errors.Is(err, ErrReferenceKitMissing):
	case err != nil:
		return st, err
	default:
		if st.kit, err = json.Marshal(res.Kit); err != nil {
			return st, err
		}
	}
	n := src.Storyboard.SourceVersions.VisualConcept
	if n == src.Versions.VisualConcept {
		st.concept = src.Concept
		return st, nil
	}
	cv, err := d.store.Version(ctx, projectID, n)
	if err != nil {
		return st, fmt.Errorf("đọc ngôn ngữ hình ảnh v%d mà storyboard ghim: %w", n, err)
	}
	return st, decodeInput(cv.Document, &st.concept, "ngôn ngữ hình ảnh", n)
}

// shotStill has rendering's shot builder check shot s and draw its last frame:
// the still when it builds, else what the builder cannot build.
func (d *MotionSpecDesk) shotStill(ctx context.Context, projectID string, src domain.MotionSources, st stillStage, s domain.MotionShot) (MotionShotStill, error) {
	frame, ok := storyboardShot(src.Storyboard, s.ShotID)
	if !ok {
		return MotionShotStill{}, fmt.Errorf("storyboard v%d không có shot %s", src.Storyboard.Version, s.ShotID)
	}
	scene, err := domain.BuildStoryboardStillScene(domain.ShotStageInput{Shot: s, Frame: frame, Assets: src.Storyboard.Assets,
		Concept: st.concept, Kit: st.kit, Timeline: s.Timeline()})
	if err != nil {
		return MotionShotStill{}, err
	}
	res, err := d.stills.ShotTimelineCheck(ctx, projectID, domain.ShotTimelineCheckRequest{ShotScene: scene, StillAtSeconds: scene.DurationSeconds})
	if err != nil {
		return MotionShotStill{}, fmt.Errorf("%w của %s: %v", ErrMotionStillFailed, s.ShotID, err)
	}
	if len(res.Errors) > 0 {
		return MotionShotStill{ShotID: s.ShotID, RenderErrors: res.Errors}, nil
	}
	if strings.TrimSpace(res.PNGBase64) == "" {
		return MotionShotStill{}, fmt.Errorf("%w của %s: rendering không báo lỗi nhưng trả ảnh rỗng", ErrMotionStillFailed, s.ShotID)
	}
	return MotionShotStill{ShotID: s.ShotID, StillPNGBase64: res.PNGBase64}, nil
}
