package application

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"visual/internal/domain"
)

// The AI fix of one review finding rewrites the purpose, composition, action
// summary, on-screen text and asset references of the shot the finding names,
// from the shot, the finding and the shots on either side of it.

// findingFixFields is the part of a shot the finding fix writes.
type findingFixFields struct {
	ShotPurpose   string                 `json:"shot_purpose"`
	Composition   domain.ShotComposition `json:"composition"`
	ActionSummary string                 `json:"action_summary"`
	OnScreenText  []domain.ShotLabel     `json:"on_screen_text"`
	AssetRefs     []domain.AssetRef      `json:"asset_refs"`
}

func findingFieldsOf(sh domain.Shot) findingFixFields {
	return findingFixFields{
		ShotPurpose: sh.ShotPurpose, Composition: sh.Composition, ActionSummary: sh.ActionSummary,
		OnScreenText: append([]domain.ShotLabel{}, sh.OnScreenText...), AssetRefs: append([]domain.AssetRef{}, sh.AssetRefs...),
	}
}

// changedFields names, in a fixed order, the fields whose value differs
// between before and after.
func (before findingFixFields) changedFields(after findingFixFields) []string {
	out := []string{}
	add := func(name string, same bool) {
		if !same {
			out = append(out, name)
		}
	}
	add("shot_purpose", before.ShotPurpose == after.ShotPurpose)
	add("composition", reflect.DeepEqual(before.Composition, after.Composition))
	add("action_summary", before.ActionSummary == after.ActionSummary)
	add("on_screen_text", reflect.DeepEqual(before.OnScreenText, after.OnScreenText))
	add("asset_refs", reflect.DeepEqual(before.AssetRefs, after.AssetRefs))
	return out
}

// findingFixPreview is what applying a finding fix would store: the finding and
// shot it answers, the shot's five fixable fields before and after, the fields
// whose value changes, and the Creator's fields the fix leaves as they are.
type findingFixPreview struct {
	FindingID   string           `json:"finding_id"`
	ShotID      string           `json:"shot_id"`
	Before      findingFixFields `json:"before"`
	After       findingFixFields `json:"after"`
	Changed     []string         `json:"changed"`
	CreatorKept []string         `json:"creator_kept,omitempty"`
}

// frameFields are the fixable fields the frame of a shot is drawn from.
var frameFields = []string{"composition", "on_screen_text", "asset_refs"}

// findingText is the finding as readable lines: its group, field, text and detail.
func findingText(f domain.Finding) string {
	group := f.Group
	if label := domain.FindingGroupLabels[f.Group]; label != "" {
		group = fmt.Sprintf("%s (%s)", label, f.Group)
	}
	return strings.Join([]string{
		"Nhóm: " + orNone(group),
		"Trường: " + orNone(f.Field),
		"Vấn đề: " + orNone(f.Text),
		"Chi tiết: " + orNone(f.Detail),
	}, "\n")
}

// neighboursText is the shot before and the shot after position at in u, as
// JSON, each on its own line, with the none marker where the unit has none.
func neighboursText(u domain.UnitShots, at int) string {
	prev, next := none, none
	if at > 0 {
		prev = shotsJSONText([]domain.Shot{u.Shots[at-1]}, none)
	}
	if at+1 < len(u.Shots) {
		next = shotsJSONText([]domain.Shot{u.Shots[at+1]}, none)
	}
	return "Liền trước: " + prev + "\nLiền sau: " + next
}

// findingFixVars are the variables of the prompt that fixes a shot for one
// finding: the shot, the finding, its neighbours in the unit, the approved
// assets (in full those of unitID and the ones the shot or its neighbours use,
// the rest by name), the closed vocabularies and the Creator's note.
func findingFixVars(u domain.UnitShots, unitID string, at int, f domain.Finding, approved []domain.StoryboardAsset, note string) map[string]string {
	near := u.Shots[max(at-1, 0):min(at+2, len(u.Shots))]
	return map[string]string{
		"shot":         shotsJSONText([]domain.Shot{u.Shots[at]}, none),
		"finding":      findingText(f),
		"neighbours":   neighboursText(u, at),
		"assets":       unitAssetsText(approved, unitID, shotsAssetRefs(near...)),
		"positions":    positionsText(),
		"camera_views": strings.Join(domain.ShotCameraViews, ", "),
		"note":         orNone(note),
	}
}

// findingPreviewStillStands fails with ErrShotChangedSincePreview when the call
// applies a preview whose fixable fields before the fix are not the shot's
// fields now. A call that applies no preview has nothing to compare and passes.
func findingPreviewStillStands(ctx context.Context, sh domain.Shot) error {
	raw, ok := previewApplied(ctx)
	if !ok {
		return nil
	}
	var seen findingFixPreview
	if err := json.Unmarshal(raw, &seen); err != nil {
		return fmt.Errorf("%w: không đọc được bản xem trước: %v", domain.ErrShotChangedSincePreview, err)
	}
	seen.Before.OnScreenText = append([]domain.ShotLabel{}, seen.Before.OnScreenText...)
	seen.Before.AssetRefs = append([]domain.AssetRef{}, seen.Before.AssetRefs...)
	if seen.ShotID != sh.ShotID || !reflect.DeepEqual(seen.Before, findingFieldsOf(sh)) {
		return fmt.Errorf("%w: %s", domain.ErrShotChangedSincePreview, sh.ShotID)
	}
	return nil
}

// fixFinding runs the AI fix of the shot finding i names: one model turn, the
// reply read against the approved assets, the Creator's fields kept, a stop at
// the preview, then the shot stored (back to pending), its frame drawn once when
// a field the frame is drawn from changed, and the finding marked fixed.
func (d *StoryboardDesk) fixFinding(ctx context.Context, projectID string, data *storyboardData, i int, unitID string, at int, note string) error {
	finding := data.review.Findings[i]
	u := data.units[unitID]
	cur := u.Shots[at]
	if err := findingPreviewStillStands(ctx, cur); err != nil {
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
	reply, err := d.ask(ctx, projectID, domain.PromptRoleStoryboardFindingFix, findingFixVars(u, unitID, at, finding, approved, note))
	if err != nil {
		return err
	}
	fix, err := domain.ParseFindingFixReply(reply, approvedIDs)
	if err != nil {
		return err
	}
	row := data.rows[unitID]
	fixed, kept, err := domain.ApplyFindingFix(cur, fix, row.CreatorFields)
	if err != nil {
		return err
	}
	before, after := findingFieldsOf(cur), findingFieldsOf(fixed)
	changed := before.changedFields(after)
	preview := findingFixPreview{FindingID: finding.ID, ShotID: cur.ShotID, Before: before, After: after, Changed: changed, CreatorKept: kept}
	if err := stopForPreview(ctx, preview); err != nil {
		return err
	}
	shots := append([]domain.Shot{}, u.Shots...)
	shots[at] = fixed
	u.Shots = shots
	if err := d.saveUnit(ctx, data, projectID, unitID, u, row.CreatorFields, false); err != nil {
		return err
	}
	if changesFrame(changed) {
		if err := d.drawFrames(ctx, data, projectID, unitID, cur.ShotID); err != nil {
			return err
		}
	}
	data.review.Findings[i].State = domain.FindingFixed
	return d.saveReview(ctx, data)
}

// changesFrame reports whether a field the frame is drawn from is among changed.
func changesFrame(changed []string) bool {
	for _, c := range changed {
		if containsStr(frameFields, c) {
			return true
		}
	}
	return false
}

// FixFinding has the AI fix the shot an open review finding names, with the
// Creator's note. It runs one model turn, so an AI outside the system can
// answer it. Only the shot's purpose, composition, action summary, on-screen
// text and asset references change, and a field the Creator wrote stays. The
// finding becomes fixed. Before the model is asked the finding must exist
// (ErrUnknownFinding), be open and name a shot of the storyboard
// (ErrFindingNotApplicable), the asset list must be approved and the shot's
// unit must have no run under way.
func (d *StoryboardDesk) FixFinding(ctx context.Context, projectID, findingID, note string) (*StoryboardScreen, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	data, err := d.load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	i := data.review.Find(findingID)
	if i < 0 {
		return nil, domain.ErrUnknownFinding
	}
	f := data.review.Findings[i]
	if f.State != domain.FindingOpen {
		return nil, domain.ErrFindingNotApplicable
	}
	unitID, at, ok := data.shotUnit(f.UnitKey)
	if !ok {
		return nil, domain.ErrFindingNotApplicable
	}
	if !data.list.AllApproved() {
		return nil, domain.ErrAssetListNotApproved
	}
	if err := d.running.busy(projectID, unitID); err != nil {
		return nil, err
	}
	runCtx, finish := d.running.start(ctx, projectID, unitID)
	defer finish()
	err = d.fixFinding(runCtx, projectID, data, i, unitID, at, note)
	finish()
	if err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}
