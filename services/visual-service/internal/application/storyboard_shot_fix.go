package application

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"visual/internal/domain"
)

// The AI fix of one shot's layout reads only what the layout needs and writes
// only the shot's composition and asset references. See ADR-0053.

// shotLayout is the part of a shot the layout fix writes.
type shotLayout struct {
	Composition domain.ShotComposition `json:"composition"`
	AssetRefs   []domain.AssetRef      `json:"asset_refs"`
}

func layoutOf(sh domain.Shot) shotLayout {
	return shotLayout{Composition: sh.Composition, AssetRefs: append([]domain.AssetRef{}, sh.AssetRefs...)}
}

// shotFixPreview is what applying a layout fix would store: the shot's layout
// before and after, and the Creator's layout fields the fix leaves as they are.
type shotFixPreview struct {
	Before      shotLayout `json:"before"`
	After       shotLayout `json:"after"`
	CreatorKept []string   `json:"creator_kept,omitempty"`
}

// shotProblemsText lists the machine check problems of a shot, one a line.
func shotProblemsText(problems []domain.ShotProblem) string {
	lines := make([]string, 0, len(problems))
	for _, p := range problems {
		lines = append(lines, fmt.Sprintf("- [%s] %s", p.Check, p.Detail))
	}
	return orNone(strings.Join(lines, "\n"))
}

// shotFixVars are the variables of the prompt that fixes one shot's layout: the
// shot, its last frame error, its check problems, the approved assets (in full
// those of its unit and its own asset refs, the rest by name), the closed
// vocabularies and the Creator's note. Nothing of the script, the other units or
// the palette goes in.
func shotFixVars(data *storyboardData, projectID, unitID string, sh domain.Shot, approved []domain.StoryboardAsset, note string) map[string]string {
	st := data.checkState(projectID)
	problems := domain.CheckShot(sh, st.ShotContextFor(data.in, unitID, sh))
	return map[string]string{
		"shot":         shotsJSONText([]domain.Shot{sh}, none),
		"frame_error":  orNone(data.units[unitID].Frames[sh.ShotID].Error),
		"problems":     shotProblemsText(problems),
		"assets":       unitAssetsText(approved, unitID, shotsAssetRefs(sh)),
		"positions":    positionsText(),
		"camera_views": strings.Join(domain.ShotCameraViews, ", "),
		"note":         orNone(note),
	}
}

// previewStillStands fails with ErrShotChangedSincePreview when the call
// applies a preview whose layout before the fix is not the shot's layout now.
// A call that applies no preview has nothing to compare and passes.
func previewStillStands(ctx context.Context, sh domain.Shot) error {
	raw, ok := previewApplied(ctx)
	if !ok {
		return nil
	}
	var seen shotFixPreview
	if err := json.Unmarshal(raw, &seen); err != nil {
		return fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrShotChangedSincePreview, err)
	}
	seen.Before.AssetRefs = append([]domain.AssetRef{}, seen.Before.AssetRefs...)
	if !reflect.DeepEqual(seen.Before, layoutOf(sh)) {
		return fmt.Errorf("%w: %s", domain.ErrShotChangedSincePreview, sh.ShotID)
	}
	return nil
}

// fixShot runs the layout fix of one shot: one model turn, the reply read
// against the approved assets, the Creator's layout fields kept, a stop at the
// preview, then the shot stored (back to pending) and its frame drawn once. A
// call that applies a preview of a shot whose layout changed since is refused
// before the reply is read.
func (d *StoryboardDesk) fixShot(ctx context.Context, projectID string, data *storyboardData, unitID string, at int, note string) error {
	u := data.units[unitID]
	cur := u.Shots[at]
	if err := previewStillStands(ctx, cur); err != nil {
		return err
	}
	approvedIDs := map[string]domain.StoryboardAsset{}
	var approved []domain.StoryboardAsset
	for _, a := range data.assets {
		if a.Status == domain.AssetApproved {
			approvedIDs[a.AssetID] = a.StoryboardAsset
			approved = append(approved, a.StoryboardAsset)
		}
	}
	reply, err := d.ask(ctx, projectID, domain.PromptRoleStoryboardShotFix, shotFixVars(data, projectID, unitID, cur, approved, note))
	if err != nil {
		return err
	}
	fix, err := domain.ParseShotFixReply(reply, approvedIDs)
	if err != nil {
		return err
	}
	row := data.rows[unitID]
	fixed, kept, err := domain.ApplyShotFix(cur, fix, row.CreatorFields)
	if err != nil {
		return err
	}
	preview := shotFixPreview{Before: layoutOf(cur), After: layoutOf(fixed), CreatorKept: kept}
	if err := stopForPreview(ctx, preview); err != nil {
		return err
	}
	shots := append([]domain.Shot{}, u.Shots...)
	shots[at] = fixed
	u.Shots = shots
	if err := d.saveUnit(ctx, data, projectID, unitID, u, row.CreatorFields, false); err != nil {
		return err
	}
	return d.drawFrames(ctx, data, projectID, unitID, cur.ShotID)
}

// FixShot has the AI fix the layout of one shot (its composition and asset
// references) from the shot, its last frame error and its check problems, with
// the Creator's note. It runs one model turn, so an AI outside the system can
// answer it. Every other field of the shot stays, and so does a layout field
// the Creator wrote. The unit and the shot must exist and the asset list must
// be approved before the model is asked.
func (d *StoryboardDesk) FixShot(ctx context.Context, projectID, unitID, shotID, note string) (*StoryboardScreen, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := data.planUnit(unitID); err != nil {
		return nil, err
	}
	at := data.units[unitID].Index(shotID)
	if at < 0 {
		return nil, domain.ErrUnknownShot
	}
	if !data.list.AllApproved() {
		return nil, domain.ErrAssetListNotApproved
	}
	if err := d.running.busy(projectID, unitID); err != nil {
		return nil, err
	}
	runCtx, finish := d.running.start(ctx, projectID, unitID)
	defer finish()
	err = d.fixShot(runCtx, projectID, data, unitID, at, note)
	finish()
	if err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}
