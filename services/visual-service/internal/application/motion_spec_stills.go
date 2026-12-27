package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"visual/internal/domain"
)

// The first and the last frame of each shot of a step 13 preview. Rendering's
// shot builder stages the shot as step 16 will
// (domain.BuildStoryboardStillScene), with the shot's own params and extra
// placements and the assets' current step 11 code, and draws it at its first
// and at its last second. Nothing is written anywhere by the drawing: the
// stills travel in the preview, and the staging build issues the builder
// reports are kept with the draft when the preview is applied.

// ErrMotionStillFailed: rendering did not draw the first or the last frame of
// a previewed shot (no answer, a status other than 200, or no error and no
// image). It matches ErrRenderingFailed under errors.Is (502); the preview is
// refused rather than shown without that still.
var ErrMotionStillFailed error = renderingFailure("rendering không dựng được ảnh khung đầu hoặc khung cuối")

// Codes of the render errors visual-service writes itself, without asking
// rendering.
const (
	// StillParamsMissing: an action of the shot has no params, so the shot
	// builder cannot stage it.
	StillParamsMissing = "params_missing"
	// StillKitMissing: the video has no drawing kit to draw with.
	StillKitMissing = "kit_missing"
)

// MotionShotStill is the first and the last frame of one previewed shot as
// base64 PNGs (FirstPNGBase64 at second 0, StillPNGBase64 at its last
// second), or what keeps it from being drawn; never both.
type MotionShotStill struct {
	ShotID         string                     `json:"shot_id"`
	FirstPNGBase64 string                     `json:"first_png_base64,omitempty"`
	StillPNGBase64 string                     `json:"still_png_base64,omitempty"`
	RenderErrors   []domain.ShotTimelineIssue `json:"render_errors,omitempty"`
}

// stillStage is what every still of one preview shares: the kit (nil when the
// video has none) and the visual concept the storyboard pins.
type stillStage struct {
	kit     json.RawMessage
	concept domain.Document
}

// previewStills draws, one shot after the other and in order, the first and
// the last frame of each shot. A shot with an action without params, or a video with no kit,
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
				Text: "Dự án chưa có kit tham chiếu (bước 8), chưa dựng được ảnh khung đầu và khung cuối."}}})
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

// shotStill has rendering's shot builder check shot s and draw its first and
// its last frame: both stills when it builds, else what the builder cannot
// build. The last frame is only asked for once the first one builds.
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
	out := MotionShotStill{ShotID: s.ShotID}
	frames := []struct {
		name string
		at   float64
		into *string
	}{{"khung đầu", 0, &out.FirstPNGBase64}, {"khung cuối", scene.DurationSeconds, &out.StillPNGBase64}}
	for _, f := range frames {
		res, err := d.stills.ShotTimelineCheck(ctx, projectID, domain.ShotTimelineCheckRequest{ShotScene: scene, StillAtSeconds: f.at})
		if err != nil {
			return MotionShotStill{}, fmt.Errorf("%w của %s: %s: %v", ErrMotionStillFailed, s.ShotID, f.name, err)
		}
		if len(res.Errors) > 0 {
			return MotionShotStill{ShotID: s.ShotID, RenderErrors: res.Errors}, nil
		}
		if strings.TrimSpace(res.PNGBase64) == "" {
			return MotionShotStill{}, fmt.Errorf("%w của %s: %s: rendering không báo lỗi nhưng trả ảnh rỗng", ErrMotionStillFailed, s.ShotID, f.name)
		}
		*f.into = res.PNGBase64
	}
	return out, nil
}

// drawAndRecordStills draws the stills of the shots of rec at idx and records
// into rec's param issues the staging build issues they found.
func (d *MotionSpecDesk) drawAndRecordStills(ctx context.Context, projectID string, src domain.MotionSources, rec *MotionRecord, idx []int) ([]MotionShotStill, error) {
	shots := make([]domain.MotionShot, 0, len(idx))
	for _, i := range idx {
		shots = append(shots, rec.Doc.Shots[i])
	}
	stills, err := d.previewStills(ctx, projectID, src, shots)
	if err != nil {
		return nil, err
	}
	recordStills(rec, stills)
	return stills, nil
}

// recordStills makes the staging build issues of each still the ones
// recorded for its shot of rec (domain.RecordShotBuildIssues): a shot drawn
// without them loses an older record.
func recordStills(rec *MotionRecord, stills []MotionShotStill) {
	for _, still := range stills {
		if i := rec.Doc.Shot(still.ShotID); i >= 0 {
			rec.ParamIssues = domain.RecordShotBuildIssues(rec.ParamIssues, rec.Doc.Shots[i], rec.InputRefs.MotionSourceVersions, still.RenderErrors)
		}
	}
}

// recordPreviewedStills records into rec the staging build issues of the
// stills of the preview a paste run applies; outside such a run it does
// nothing. A record only holds for a shot that is still what the preview drew
// (its hash), which it is when the draft kept the previewed revision.
func recordPreviewedStills(ctx context.Context, rec *MotionRecord) error {
	raw, ok := previewApplied(ctx)
	if !ok {
		return nil
	}
	var seen MotionBeatPreview
	if err := json.Unmarshal(raw, &seen); err != nil {
		return fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrMotionShotChanged, err)
	}
	recordStills(rec, seen.Stills)
	return nil
}
