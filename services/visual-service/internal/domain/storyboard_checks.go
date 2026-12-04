package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// IDs of the machine checks of step 11. The m-shot checks block approving a shot
// and locking; the others are warnings the Creator can accept with a reason.
// CheckAssetClosestView is a soft warning that blocks neither approving nor
// locking (see ADR-0057). CheckAssetSpec is a warning about the type, parent and
// visual rule refs of the assets.
const (
	CheckShotUnit   = "m-shot-unit"
	CheckShotScript = "m-shot-script"
	CheckShotAssets = "m-shot-assets"
	CheckShotEnum   = "m-shot-enum"
	CheckShotAngle  = "m-shot-angle"
	CheckShotState  = "m-shot-state"
	CheckShotText   = "m-shot-text"
	CheckShotFrame  = "m-shot-frame"

	CheckAssetUnused      = "m-asset-unused"
	CheckUnitCover        = "m-unit-cover"
	CheckAssetCount       = "m-asset-count"
	CheckAssetClosestView = "m-asset-closest-view"
	CheckAssetSpec        = "m-asset-spec"
)

// IsBlockingCheck reports whether a failing check of step 11 cannot be accepted.
func IsBlockingCheck(id string) bool { return strings.HasPrefix(id, "m-shot-") }

// minAssetShots is how many shots an asset has to appear in to be worth drawing
// once; an asset in fewer is flagged.
const minAssetShots = 2

// ShotProblem is one thing that fails in a shot, under the check it belongs to.
type ShotProblem struct {
	Check  string `json:"check"`
	Detail string `json:"detail"`
}

// ShotContext is what checking one shot reads besides the shot.
type ShotContext struct {
	// UnitExists says the shot's unit is a unit of the locked plan.
	UnitExists bool
	// UnitRefs are the script line ids of the shot's unit.
	UnitRefs []string
	// Assets are the project's assets by id.
	Assets map[string]StoryboardAsset
	// Typography is the locked visual concept's rules for on-screen text.
	Typography Typography
	// Frame is the shot's last drawing; SpecHash the hash of the spec it has now,
	// empty when the spec cannot be built (an asset it names is missing).
	Frame    DrawnFrame
	SpecHash string
}

// CheckShot lists what fails in a shot; a shot with problems cannot be approved.
func CheckShot(sh Shot, ctx ShotContext) []ShotProblem {
	var out []ShotProblem
	add := func(check, format string, a ...any) {
		out = append(out, ShotProblem{Check: check, Detail: fmt.Sprintf(format, a...)})
	}
	if !ctx.UnitExists {
		add(CheckShotUnit, "%s thuộc unit không có trong kế hoạch hình đã chốt", sh.ShotID)
	}
	if len(sh.ScriptRefs) == 0 {
		add(CheckShotScript, "%s chưa phủ câu nào", sh.ShotID)
	}
	for _, r := range sh.ScriptRefs {
		if !contains(ctx.UnitRefs, r) {
			add(CheckShotScript, "%s phủ câu %s không thuộc unit", sh.ShotID, r)
		}
	}
	for _, ref := range sh.AssetRefs {
		a, ok := ctx.Assets[ref.AssetID]
		switch {
		case !ok:
			add(CheckShotAssets, "%s dùng tài sản %s không có", sh.ShotID, ref.AssetID)
		case a.Status != AssetApproved:
			add(CheckShotAssets, "%s dùng tài sản %s chưa duyệt", sh.ShotID, ref.AssetID)
		}
		if ok {
			if p := refStateProblem(ref, a, false); p != "" {
				add(CheckShotState, "%s: %s", sh.ShotID, p)
			}
		}
	}
	for _, msg := range compositionProblems(sh.Composition) {
		add(CheckShotEnum, "%s: %s", sh.ShotID, msg)
	}
	for _, msg := range anglesProblems(sh.Composition, ctx.Assets) {
		add(CheckShotAngle, "%s: %s", sh.ShotID, msg)
	}
	for _, l := range sh.OnScreenText {
		if p := l.Problem(sh.Composition, sh.AssetRefs); p != "" {
			add(CheckShotText, "%s: %s", sh.ShotID, p)
		}
	}
	switch {
	case !ctx.Frame.Drawn():
		add(CheckShotFrame, "%s chưa có ảnh khung", sh.ShotID)
	case ctx.SpecHash != "" && ctx.Frame.Stale(ctx.SpecHash):
		add(CheckShotFrame, "%s có ảnh khung cũ, cần dựng lại", sh.ShotID)
	}
	return out
}

// compositionProblems lists what is outside the closed vocabularies or missing in
// a composition.
func compositionProblems(c ShotComposition) []string {
	var p problems
	p.need(c.Subject, "thiếu đối tượng chính (subject)")
	p.enum(c.SubjectPosition, ShotPositions, "vị trí của đối tượng chính")
	p.enum(c.CameraView, ShotCameraViews, "góc máy")
	if c.SubjectAngle != "" {
		p.enum(c.SubjectAngle, AssetAngles, "góc nhìn của đối tượng chính")
	}
	if strings.TrimSpace(c.MainObject) == "" {
		if c.MainObjectPosition != "" {
			p.add("có vị trí của vật chính nhưng không có vật chính")
		}
		if c.MainObjectAngle != "" {
			p.add("có góc nhìn của vật chính nhưng không có vật chính")
		}
	} else {
		if c.MainObjectAngle != "" {
			p.enum(c.MainObjectAngle, AssetAngles, "góc nhìn của vật chính")
		}
		p.enum(c.MainObjectPosition, ShotPositions, "vị trí của vật chính")
		if c.MainObjectPosition != "" && c.MainObjectPosition == c.SubjectPosition {
			p.addf("đối tượng chính và vật chính không được cùng một vị trí (%s)", c.SubjectPosition)
		}
	}
	return p.list
}

// anglesProblems lists the angles of a composition that are not among the views
// of the asset they are set for. An empty angle is the asset's first view and
// always fits; an angle set for a free name (not an asset of assets) is left to
// the vocabulary check.
func anglesProblems(c ShotComposition, assets map[string]StoryboardAsset) []string {
	var out []string
	for _, p := range []struct{ ref, angle, label string }{
		{c.Subject, c.SubjectAngle, "subject_angle"},
		{c.MainObject, c.MainObjectAngle, "main_object_angle"},
	} {
		if p.angle == "" {
			continue
		}
		a, ok := assets[p.ref]
		if !ok || contains(a.Views, p.angle) {
			continue
		}
		out = append(out, fmt.Sprintf("%s «%s» không có trong views của %s (%s)", p.label, p.angle, p.ref, strings.Join(a.Views, ", ")))
	}
	return out
}

// cameraShotSize is the shot size of each camera view; a comparison counts as
// medium.
var cameraShotSize = map[string]string{
	CameraWide: ShotSizeWide, CameraMedium: ShotSizeMedium, CameraClose: ShotSizeClose, CameraComparison: ShotSizeMedium,
}

// PlacedShotSize is the shot size an asset of the given tier appears at in a
// shot with the given camera view: the camera view's size for a hero, one size
// farther for a support or background asset. It is "" for an unknown camera
// view. See ADR-0057.
func PlacedShotSize(cameraView, tier string) string {
	size, ok := cameraShotSize[cameraView]
	if !ok {
		return ""
	}
	r := shotSizeRank(size)
	if tier != AssetTierHero && r > 0 {
		r--
	}
	return ShotSizes[r]
}

// ShotWarnings lists the soft warnings of a shot, which never block approving
// it: every asset placed as subject or main object (an asset of the shot's
// references that is not a backdrop, as BuildFrameSpec places it) that the
// shot brings closer than its closest_view (PlacedShotSize ranks closer), so its
// drawn detail may not be enough.
func ShotWarnings(sh Shot, ctx ShotContext) []ShotProblem {
	var out []ShotProblem
	for _, ref := range []string{sh.Composition.Subject, sh.Composition.MainObject} {
		if ref == "" || !hasRef(sh.AssetRefs, ref) {
			continue
		}
		a, ok := ctx.Assets[ref]
		if !ok || a.Kind == AssetKindBackdrop {
			continue
		}
		placed, closest := PlacedShotSize(sh.Composition.CameraView, a.Tier), shotSizeRank(a.ClosestView)
		if placed == "" || closest < 0 || shotSizeRank(placed) <= closest {
			continue
		}
		out = append(out, ShotProblem{Check: CheckAssetClosestView, Detail: fmt.Sprintf(
			"%s đưa %s (%s) vào cỡ %s, gần hơn cỡ cảnh gần nhất %s của nó; đổi cỡ cảnh hay nâng closest_view của tài sản",
			sh.ShotID, ref, a.Tier, placed, a.ClosestView)})
	}
	return out
}

// StoryboardState is everything step 11 has stored, read for checking and
// locking.
type StoryboardState struct {
	ProjectID string
	// Assets are the project's assets; Units the stored shots by plan unit id and
	// Frames the last drawing of every shot by shot id.
	Assets []StoryboardAsset
	Units  map[string]UnitShots
	Frames map[string]DrawnFrame
	// Kit is the project's reference kit, as the frame spec carries it.
	Kit json.RawMessage
	// Review is the review of the whole storyboard.
	Review ReviewState
	// AssetTypes is the catalog of asset types, which the type of an asset is
	// checked against.
	AssetTypes AssetCatalog
}

// AssetMap returns the assets by id.
func (st StoryboardState) AssetMap() map[string]StoryboardAsset {
	out := make(map[string]StoryboardAsset, len(st.Assets))
	for _, a := range st.Assets {
		out[a.AssetID] = a
	}
	return out
}

// ShotContextFor builds the context of shot sh in unit unitID.
func (st StoryboardState) ShotContextFor(in StoryboardInput, unitID string, sh Shot) ShotContext {
	ui, found := in.Unit(unitID)
	ctx := ShotContext{UnitExists: found, Assets: st.AssetMap(), Frame: st.Frames[sh.ShotID]}
	if !found {
		return ctx
	}
	ctx.UnitRefs, ctx.Typography = ui.Unit.ScriptRefs, ui.Typography
	if spec, err := BuildFrameSpec(st.ProjectID, sh, ui, ctx.Assets, st.Kit); err == nil {
		ctx.SpecHash = SpecHash(spec)
	}
	return ctx
}

// SpecHashOf is the hash of the spec shot sh has now, which a frame drawn from it
// carries as its frame hash.
func (st StoryboardState) SpecHashOf(in StoryboardInput, unitID string, sh Shot) (string, error) {
	ui, ok := in.Unit(unitID)
	if !ok {
		return "", fmt.Errorf("unit %s không có trong kế hoạch hình đã chốt", unitID)
	}
	spec, err := BuildFrameSpec(st.ProjectID, sh, ui, st.AssetMap(), st.Kit)
	if err != nil {
		return "", err
	}
	return SpecHash(spec), nil
}

// unitOrder lists the unit ids of the state: the plan's units in plan order, then
// any stored unit the plan does not have in id order.
func (st StoryboardState) unitOrder(in StoryboardInput) []string {
	order := in.UnitIDs()
	known := map[string]bool{}
	for _, id := range order {
		known[id] = true
	}
	var extra []string
	for id := range st.Units {
		if !known[id] {
			extra = append(extra, id)
		}
	}
	sort.Strings(extra)
	return append(order, extra...)
}

// StoryboardChecks are the checks of the whole storyboard, worked out on every
// read and never stored: the eight blocking m-shot checks, then the five warnings.
// Detail names what fails; a Creator's acceptance of a warning holds while Detail
// stays the same.
func StoryboardChecks(in StoryboardInput, st StoryboardState) []MachineCheck {
	byCheck := map[string][]string{}
	uses := map[string]int{}
	var uncovered []string
	for _, unitID := range st.unitOrder(in) {
		u := st.Units[unitID]
		if len(u.Shots) == 0 {
			if _, planned := in.planUnit(unitID); planned {
				uncovered = append(uncovered, unitID)
			}
			continue
		}
		covered := map[string]bool{}
		for _, sh := range u.Shots {
			shotCtx := st.ShotContextFor(in, unitID, sh)
			for _, p := range CheckShot(sh, shotCtx) {
				byCheck[p.Check] = append(byCheck[p.Check], p.Detail)
			}
			for _, p := range ShotWarnings(sh, shotCtx) {
				byCheck[p.Check] = append(byCheck[p.Check], p.Detail)
			}
			for _, r := range sh.ScriptRefs {
				covered[r] = true
			}
			for _, ref := range sh.AssetRefs {
				uses[ref.AssetID]++
			}
		}
		if pu, ok := in.planUnit(unitID); ok {
			var missing []string
			for _, r := range pu.ScriptRefs {
				if !covered[r] {
					missing = append(missing, r)
				}
			}
			if len(missing) > 0 {
				byCheck[CheckShotScript] = append(byCheck[CheckShotScript], fmt.Sprintf("%s: câu %s chưa có shot nào phủ", unitID, strings.Join(missing, ", ")))
			}
		}
	}
	specProblems := AssetSpecProblems(st.Assets, st.AssetTypes, in.VisualRuleRefs())
	var unused, single []string
	for _, a := range st.Assets {
		if a.Status != AssetApproved {
			continue
		}
		switch n := uses[a.AssetID]; {
		case n == 0:
			unused = append(unused, a.AssetID)
		case n < minAssetShots:
			single = append(single, a.AssetID)
		}
	}
	mk := func(id, label string) MachineCheck {
		d := byCheck[id]
		return MachineCheck{ID: id, Label: label, OK: len(d) == 0, Detail: strings.Join(d, "; "), Items: d}
	}
	warn := func(id, label string, list []string, detail func([]string) string) MachineCheck {
		c := MachineCheck{ID: id, Label: label, OK: len(list) == 0}
		if !c.OK {
			c.Detail = detail(list)
			c.Items = list
		}
		return c
	}
	return []MachineCheck{
		mk(CheckShotUnit, "Mỗi shot thuộc một unit của kế hoạch hình"),
		mk(CheckShotScript, "Shot chỉ phủ câu của unit và các shot phủ hết câu của unit"),
		mk(CheckShotAssets, "Shot chỉ dùng tài sản đã duyệt"),
		mk(CheckShotEnum, "Vị trí và góc máy thuộc danh sách cho phép"),
		mk(CheckShotAngle, "Góc nhìn của hình nằm trong views của tài sản"),
		mk(CheckShotState, "Trạng thái của tài sản trong shot nằm trong states của tài sản"),
		mk(CheckShotText, "Nhãn chữ gắn đúng vật trong khung"),
		mk(CheckShotFrame, "Mỗi shot có ảnh khung và ảnh không cũ"),
		warn(CheckAssetUnused, "Mỗi tài sản đã duyệt được ít nhất một shot dùng", unused, func(l []string) string {
			return "chưa shot nào dùng: " + strings.Join(l, ", ")
		}),
		warn(CheckUnitCover, "Mỗi unit có ít nhất một shot", uncovered, func(l []string) string {
			return "chưa có shot: " + strings.Join(l, ", ")
		}),
		warn(CheckAssetCount, fmt.Sprintf("Mỗi tài sản dùng ở ít nhất %d shot", minAssetShots), single, func(l []string) string {
			return "chỉ một shot dùng: " + strings.Join(l, ", ")
		}),
		mk(CheckAssetClosestView, "Shot không đưa tài sản vào gần hơn cỡ cảnh gần nhất của nó"),
		warn(CheckAssetSpec, "Type, tài sản cha và mục quy tắc của mỗi tài sản có thật và khớp nhau", specProblems, func(l []string) string {
			return strings.Join(l, "; ")
		}),
	}
}

// ShotChecksBlocking returns the blocking problems of one shot as plain text, the
// reasons its approval is refused.
func ShotChecksBlocking(sh Shot, ctx ShotContext) []string {
	var out []string
	for _, p := range CheckShot(sh, ctx) {
		out = append(out, p.Detail)
	}
	return out
}
