package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"visual/internal/domain"
)

// The AI fix of one shot runs the beat prompt, with a note that names the shot,
// its failed checks and the assets it may move, and stores only that shot of
// the reply. The other shots of the beat and the beat's input hash stay as they
// are. The fix may rewrite any field of the shot, including those the Creator
// edited, since a failed check can sit in one of them; a field it changes stops
// counting as the Creator's.

// shotFixNote is the note of the beat prompt for fixing one shot; creator is the
// Creator's own note and may be empty.
func shotFixNote(shotID string, errs []domain.MotionCheck, assets []string, creator string) string {
	lines := []string{
		fmt.Sprintf("CHỈ SỬA shot %s. Các shot khác của beat trả lại y nguyên như bản đang có.", shotID),
		fmt.Sprintf("Sửa %s sao cho hết các lỗi máy kiểm sau:", shotID),
	}
	for _, c := range errs {
		lines = append(lines, "- "+c.Code+": "+c.Text)
	}
	lines = append(lines, fmt.Sprintf("actions của %s chỉ được dùng các tài sản của shot này: %s.", shotID, orNone(strings.Join(assets, ", "))))
	if creator = strings.TrimSpace(creator); creator != "" {
		lines = append(lines, "Ghi chú thêm của Creator: "+creator)
	}
	return strings.Join(lines, "\n")
}

// shotErrors is the failed checks of one shot.
func shotErrors(checks []domain.MotionCheck, shotID string) []domain.MotionCheck {
	var out []domain.MotionCheck
	for _, c := range checks {
		if c.ShotID == shotID && c.Level == domain.MotionLevelError {
			out = append(out, c)
		}
	}
	return out
}

// withoutCreatorFields is a copy of the Creator's field paths without those of
// the shot's named fields.
func withoutCreatorFields(paths []string, shotID string, fields []string) []string {
	drop := map[string]bool{}
	for _, f := range fields {
		drop[domain.CreatorFieldPath(shotID, f)] = true
	}
	out := []string{}
	for _, p := range paths {
		if !drop[p] {
			out = append(out, p)
		}
	}
	return out
}

// mergeShotFix merges the shot's whole proposal into a copy of the draft and
// ignores the proposals of every other shot. It also returns the fields the
// Creator had edited that the proposal changes.
func mergeShotFix(rec MotionRecord, src domain.MotionSources, shotID string, proposals []domain.MotionProposal) (MotionRecord, []string, error) {
	i := rec.Doc.Shot(shotID)
	if i < 0 {
		return rec, nil, domain.ErrUnknownShot
	}
	byID := map[string]domain.MotionProposal{}
	for _, p := range proposals {
		if p.ShotID != shotID {
			continue
		}
		if _, dup := byID[shotID]; dup {
			return rec, nil, fmt.Errorf("%w: %s có hai lần", domain.ErrInvalidEdit, shotID)
		}
		byID[shotID] = p
	}
	stored, marked := rec.Doc.Shots[i], rec.CreatorFields
	rec.CreatorFields = withoutCreatorFields(marked, shotID, domain.MotionShotFields)
	rec, _, err := mergeShots(rec, []int{i}, byID)
	if err != nil {
		return rec, nil, err
	}
	replaced := []string{}
	for _, f := range domain.ChangedShotFields(stored, rec.Doc.Shots[i]) {
		if slices.Contains(marked, domain.CreatorFieldPath(shotID, f)) {
			replaced = append(replaced, f)
		}
	}
	rec.CreatorFields = withoutCreatorFields(marked, shotID, replaced)
	finish(&rec, src)
	return rec, replaced, nil
}

// PreviewShotFix is what applying the AI's fix of the shot would store, with the
// checks of that shot; nothing is stored.
func (d *MotionSpecDesk) PreviewShotFix(ctx context.Context, projectID, shotID string, proposals []domain.MotionProposal) (*MotionBeatPreview, error) {
	rec, src, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	merged, replaced, err := mergeShotFix(rec, src, shotID, proposals)
	if err != nil {
		return nil, err
	}
	l, err := d.latest(ctx, projectID)
	if err != nil {
		return nil, err
	}
	shot := merged.Doc.Shots[merged.Doc.Shot(shotID)]
	out := &MotionBeatPreview{BeatID: shot.BeatID, Shots: []domain.MotionShot{shot}, Checks: []domain.MotionCheck{},
		CreatorKept: map[string][]string{}, CreatorReplaced: map[string][]string{shotID: replaced}, Revision: rec.Revision}
	for _, c := range domain.MotionChecks(domain.MotionCheckInput{Sources: src, Doc: merged.Doc, Refs: merged.InputRefs, Latest: l.versions}) {
		if c.ShotID == shotID {
			out.Checks = append(out.Checks, c)
		}
	}
	return out, nil
}

// ApplyShotFix stores the AI's fix of the shot, merged as PreviewShotFix shows
// it. When the draft changed after the preview (revision differs) nothing is
// written and it is domain.ErrMotionShotChanged.
func (d *MotionSpecDesk) ApplyShotFix(ctx context.Context, projectID, shotID string, proposals []domain.MotionProposal, revision int) (*MotionState, error) {
	rec, src, err := d.pinnedDraft(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if rec.Revision != revision {
		return nil, domain.ErrMotionShotChanged
	}
	merged, _, err := mergeShotFix(rec, src, shotID, proposals)
	if err != nil {
		return nil, err
	}
	if _, err := d.store.SaveMotionDraft(ctx, merged); errors.Is(err, domain.ErrMotionDraftChanged) {
		return nil, domain.ErrMotionShotChanged
	} else if err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// FixShot has the AI rewrite one shot so its failed checks pass, in one model
// turn that follows the same preview-then-apply flow as GenerateBeat. A shot
// with no failed check is domain.ErrShotHasNoErrors. The shot's beat is held in
// the running register for the model turn.
func (d *MotionSpecDesk) FixShot(ctx context.Context, projectID, shotID, note string) (*MotionState, error) {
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
	i := rec.Doc.Shot(shotID)
	if i < 0 {
		return nil, domain.ErrUnknownShot
	}
	beat := rec.Doc.Shots[i].BeatID
	if err := d.beatBusy(projectID, beat); err != nil {
		return nil, err
	}
	src, err := d.sources(ctx, projectID, rec.InputRefs.MotionSourceVersions, l)
	if err != nil {
		return nil, err
	}
	finish(&rec, src)
	errs := shotErrors(domain.MotionChecks(domain.MotionCheckInput{Sources: src, Doc: rec.Doc, Refs: rec.InputRefs, Latest: l.versions}), shotID)
	if len(errs) == 0 {
		return nil, domain.ErrShotHasNoErrors
	}
	model, err := d.modelFor(ctx, projectID)
	if err != nil {
		return nil, err
	}

	// The prompt must not tell the model to keep the fields it is asked to fix.
	asked := rec
	asked.CreatorFields = withoutCreatorFields(rec.CreatorFields, shotID, domain.MotionShotFields)

	runCtx, done := d.runBeat(ctx, projectID, beat)
	defer done()
	reply, err := askJSON(runCtx, d.llm, d.prompts, askCall{ProjectID: projectID, Role: domain.PromptRoleMotionSpecBeat,
		Step: MotionStep, Model: model, MaxTokens: d.maxTokens},
		motionVars(asked, src, beat, shotFixNote(shotID, errs, storyboardAssetIDs(src)[shotID], note)))
	done()
	if err != nil {
		return nil, err
	}
	proposals, err := domain.ParseMotionReply(reply)
	if err != nil {
		return nil, err
	}
	pv, err := d.PreviewShotFix(ctx, projectID, shotID, proposals)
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
	return d.ApplyShotFix(ctx, projectID, shotID, proposals, revision)
}
