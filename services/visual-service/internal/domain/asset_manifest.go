package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Errors of the asset manifest.
var (
	// ErrStoryboardNotLocked: the asset manifest is built from the locked
	// storyboard, and there is none yet.
	ErrStoryboardNotLocked = errors.New("Chốt storyboard ở bước 11 trước")
	// ErrManifestNotBuilt: the manifest has not been built from the locked steps yet.
	ErrManifestNotBuilt = errors.New("chưa dựng asset-manifest")
	// ErrFindingBlocking: a blocking finding is fixed at step 11, never accepted.
	ErrFindingBlocking = errors.New("lỗi chặn phải sửa ở bước 11, không chấp nhận được")
)

// ManifestSchemaVersion is the version of the locked asset-manifest format.
const ManifestSchemaVersion = "1.1"

// ManifestRenderFormat is the drawing format of every asset: TSX code over the
// video's drawing kit.
const ManifestRenderFormat = "tsx-kit"

// Sources of the asset manifest: the locked documents it is built from.
const (
	ManifestSourceConcept    = "visual_concept"
	ManifestSourcePlan       = "visual_plan"
	ManifestSourceStoryboard = "storyboard"
)

// ManifestSourceLabels names each source for the Creator.
var ManifestSourceLabels = map[string]string{
	ManifestSourceConcept:    "Ngôn ngữ hình ảnh",
	ManifestSourcePlan:       "Kế hoạch hình",
	ManifestSourceStoryboard: "Storyboard",
}

// ManifestSourceVersions are the locked versions a manifest was built from.
type ManifestSourceVersions struct {
	VisualConcept int `json:"visual_concept"`
	VisualPlan    int `json:"visual_plan"`
	Storyboard    int `json:"storyboard"`
}

// ChangedSources lists, in a fixed order, the sources whose version in now
// differs from v, each as "<label> v<old> → v<new>".
func (v ManifestSourceVersions) ChangedSources(now ManifestSourceVersions) []string {
	out := []string{}
	add := func(key string, before, after int) {
		if before != after {
			out = append(out, fmt.Sprintf("%s v%d → v%d", ManifestSourceLabels[key], before, after))
		}
	}
	add(ManifestSourceConcept, v.VisualConcept, now.VisualConcept)
	add(ManifestSourcePlan, v.VisualPlan, now.VisualPlan)
	add(ManifestSourceStoryboard, v.Storyboard, now.Storyboard)
	return out
}

// Hashes writes the versions as the input hashes of a review unit.
func (v ManifestSourceVersions) Hashes() map[string]string {
	return map[string]string{
		ManifestSourceConcept:    fmt.Sprint(v.VisualConcept),
		ManifestSourcePlan:       fmt.Sprint(v.VisualPlan),
		ManifestSourceStoryboard: fmt.Sprint(v.Storyboard),
	}
}

// ManifestSourcesFromHashes reads versions written by Hashes; ok is false when
// one is missing or not a number.
func ManifestSourcesFromHashes(h map[string]string) (ManifestSourceVersions, bool) {
	var v ManifestSourceVersions
	for key, dst := range map[string]*int{ManifestSourceConcept: &v.VisualConcept, ManifestSourcePlan: &v.VisualPlan, ManifestSourceStoryboard: &v.Storyboard} {
		s, ok := h[key]
		if !ok {
			return ManifestSourceVersions{}, false
		}
		if _, err := fmt.Sscan(s, dst); err != nil {
			return ManifestSourceVersions{}, false
		}
	}
	return v, true
}

// ManifestPart is one moving part of an asset and the point it turns on.
type ManifestPart struct {
	Name  string `json:"name"`
	Pivot string `json:"pivot"`
}

// ManifestState is one state of an asset, the views it is drawn from (written
// out in full; the first state has every view of the asset) and the shots that
// show it. A manifest locked before states had views has none: every state is
// then drawn from every view.
type ManifestState struct {
	StateID     string   `json:"state_id"`
	Description string   `json:"description"`
	Views       []string `json:"views"`
	UsedByShots []string `json:"used_by_shots"`
}

// ManifestUse is one shot that shows the asset, its unit and the state the shot
// asks for (the asset's first state when the shot names none, "" when the asset
// has no states).
type ManifestUse struct {
	ShotID string `json:"shot_id"`
	UnitID string `json:"unit_id"`
	State  string `json:"state"`
}

// ManifestRender is how the asset is drawn: the format, the version of its code
// at rendering and its drawing status there.
type ManifestRender struct {
	Format      string `json:"format"`
	CodeVersion int    `json:"code_version"`
	Status      string `json:"status"`
}

// ManifestAsset is one asset of the manifest.
type ManifestAsset struct {
	AssetID        string   `json:"asset_id"`
	ConceptID      string   `json:"concept_id"`
	Name           string   `json:"name"`
	Group          string   `json:"group"`
	Type           string   `json:"type"`
	Kind           string   `json:"kind"`
	Tier           string   `json:"tier"`
	ParentAssetID  string   `json:"parent_asset_id"`
	VisualRuleRefs []string `json:"visual_rule_refs"`
	PaletteTokens  []string `json:"palette_tokens"`
	MustNotImply   []string `json:"must_not_imply"`
	// Views are the angles the asset is drawn from, the first being its main
	// one. Appearance, Scale, Anchor, Facing, Content and BackdropLayout are
	// what the drawer and the layout of the later steps read (see
	// StoryboardAsset); a manifest locked before they existed reads them empty.
	Views          []string        `json:"views"`
	Appearance     string          `json:"appearance"`
	Scale          AssetScale      `json:"scale"`
	Anchor         string          `json:"anchor"`
	Facing         string          `json:"facing"`
	Content        []AssetContent  `json:"content"`
	BackdropLayout *BackdropLayout `json:"backdrop_layout"`
	Parts          []ManifestPart  `json:"parts"`
	States         []ManifestState `json:"states"`
	UsedBy         []ManifestUse   `json:"used_by"`
	Render         ManifestRender  `json:"render"`
}

// UnmarshalJSON reads an asset with every list non-nil, so a manifest locked
// before views, content and the views of states existed reads them as [].
func (a *ManifestAsset) UnmarshalJSON(raw []byte) error {
	type plain ManifestAsset
	var p plain
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	*a = ManifestAsset(p)
	a.Views, a.Content = nonNil(a.Views), NonNilContent(a.Content)
	for i := range a.States {
		a.States[i].Views = nonNil(a.States[i].Views)
	}
	return nil
}

// Spec is the asset as a storyboard asset, holding what the rules shared
// with step 11 read: id, group, kind, views, states with their views and the
// fields of AssetSpecMissing. portrayal is the asset's portrayal in the locked
// storyboard, which the manifest does not carry; it only tells whether the
// asset has its detail.
func (a ManifestAsset) Spec(portrayal string) StoryboardAsset {
	states := make([]AssetState, 0, len(a.States))
	for _, s := range a.States {
		states = append(states, AssetState{StateID: s.StateID, Description: s.Description, Views: s.Views})
	}
	return StoryboardAsset{AssetID: a.AssetID, Name: a.Name, Group: a.Group, Type: a.Type, Kind: a.Kind, Views: a.Views, States: states,
		Portrayal: portrayal, Appearance: a.Appearance, Scale: a.Scale, Anchor: a.Anchor, Facing: a.Facing,
		Content: a.Content, BackdropLayout: a.BackdropLayout}
}

// ViewStatePair is one cell of an asset's view × state matrix.
type ViewStatePair struct {
	View  string `json:"view"`
	State string `json:"state"`
}

// Pairs lists the cells of the view × state matrix the asset declares, state
// by state and in the order of each state's views. An asset with no views (a
// manifest locked before views existed) or no states declares none.
func (a ManifestAsset) Pairs() []ViewStatePair {
	out := []ViewStatePair{}
	if len(a.Views) == 0 {
		return out
	}
	spec := a.Spec("")
	for _, s := range a.States {
		for _, v := range spec.StateViews(s.StateID) {
			out = append(out, ViewStatePair{View: v, State: s.StateID})
		}
	}
	return out
}

// ShotStateView is a shot that shows an asset in a state at a view the state
// is not drawn from.
type ShotStateView struct {
	ShotID string
	State  string
	View   string
}

// ShotStateViewGaps lists, in shot order and once per shot, the shots that show
// asset a in a state at a view that state is not drawn from. The view of the
// asset in a shot is subject_angle when it is the shot's subject,
// main_object_angle when it is the main object, and otherwise (or when that
// angle is empty) its first view. A shot showing the first state (or naming
// none) or a state the asset lacks is skipped: the first state has every view,
// and a missing state is another check. An asset with no views is skipped.
func ShotStateViewGaps(a StoryboardAsset, shots []DocumentShot) []ShotStateView {
	var out []ShotStateView
	if len(a.Views) == 0 || len(a.States) == 0 {
		return out
	}
	for _, sh := range shots {
		state, ok := RefState(sh.AssetRefs, a.AssetID)
		if !ok || state == "" || state == a.States[0].StateID || !a.HasState(state) {
			continue
		}
		view := ""
		switch a.AssetID {
		case sh.Composition.Subject:
			view = sh.Composition.SubjectAngle
		case sh.Composition.MainObject:
			view = sh.Composition.MainObjectAngle
		}
		if view == "" {
			view = a.DefaultAngle()
		}
		if !contains(a.StateViews(state), view) {
			out = append(out, ShotStateView{ShotID: sh.ShotID, State: state, View: view})
		}
	}
	return out
}

// AssetManifest is a locked asset manifest: the frozen document the motion steps
// read.
type AssetManifest struct {
	SchemaVersion  string                 `json:"schema_version"`
	ProjectID      string                 `json:"project_id"`
	DocumentID     string                 `json:"document_id"`
	Status         string                 `json:"status"`
	Version        int                    `json:"version"`
	LockedAt       time.Time              `json:"locked_at"`
	SourceVersions ManifestSourceVersions `json:"source_versions"`
	Assets         []ManifestAsset        `json:"assets"`
	Review         DocumentReview         `json:"review"`
}

// ProjectAssetFacts is what the manifest reads of an asset as rendering holds
// it now: what the locked storyboard does not carry and how it is drawn.
type ProjectAssetFacts struct {
	PaletteTokens []string
	MustNotImply  []string
	CodeVersion   int
	Status        string
}

// ManifestRenderMissing is the render status of an asset the locked storyboard
// has and rendering no longer holds.
const ManifestRenderMissing = "missing"

// BuildManifestAssets builds the manifest's assets from the locked storyboard,
// in its asset order, with the palette, the forbidden readings and the render of
// each asset taken from facts (by asset id). An asset facts lacks renders as
// ManifestRenderMissing. Shots that name an asset the storyboard does not hold
// are left to the storyboard's own checks.
func BuildManifestAssets(sb StoryboardDocument, facts map[string]ProjectAssetFacts) []ManifestAsset {
	out := make([]ManifestAsset, 0, len(sb.Assets))
	index := map[string]int{}
	for _, a := range sb.Assets {
		m := ManifestAsset{AssetID: a.AssetID, ConceptID: a.ConceptID, Name: a.Name, Group: a.Group, Type: a.Type, Kind: a.Kind,
			Tier: a.Tier, ParentAssetID: a.ParentAssetID, VisualRuleRefs: nonNil(a.VisualRuleRefs),
			PaletteTokens: []string{}, MustNotImply: []string{}, Views: nonNil(a.Views), Appearance: a.Appearance, Scale: a.Scale,
			Anchor: a.Anchor, Facing: a.Facing, Content: NonNilContent(a.Content), BackdropLayout: a.BackdropLayout,
			Parts: []ManifestPart{}, States: []ManifestState{}, UsedBy: []ManifestUse{},
			Render: ManifestRender{Format: ManifestRenderFormat, Status: ManifestRenderMissing}}
		if f, ok := facts[a.AssetID]; ok {
			m.PaletteTokens, m.MustNotImply = nonNil(f.PaletteTokens), nonNil(f.MustNotImply)
			m.Render.CodeVersion, m.Render.Status = f.CodeVersion, f.Status
		}
		for _, p := range a.Articulation {
			m.Parts = append(m.Parts, ManifestPart{Name: p.Part, Pivot: p.Pivot})
		}
		views := StoryboardAsset{Views: a.Views, States: a.States}
		for _, s := range a.States {
			m.States = append(m.States, ManifestState{StateID: s.StateID, Description: s.Description,
				Views: views.StateViews(s.StateID), UsedByShots: []string{}})
		}
		index[a.AssetID] = len(out)
		out = append(out, m)
	}
	for _, sh := range sb.Shots {
		for _, ref := range sh.AssetRefs {
			i, ok := index[ref.AssetID]
			if !ok {
				continue
			}
			m := &out[i]
			state := ref.State
			if state == "" && len(m.States) > 0 {
				state = m.States[0].StateID
			}
			m.UsedBy = append(m.UsedBy, ManifestUse{ShotID: sh.ShotID, UnitID: sh.UnitID, State: state})
			for j := range m.States {
				if m.States[j].StateID == state && !contains(m.States[j].UsedByShots, sh.ShotID) {
					m.States[j].UsedByShots = append(m.States[j].UsedByShots, sh.ShotID)
				}
			}
		}
	}
	return out
}

// Statuses of an asset's code as rendering's code check reports them.
const (
	CodeNotDrawn  = "not_drawn"
	CodeOK        = "ok"
	CodeHasErrors = "has_errors"
)

// CodeCount is how many of the required parts or state branches the code has.
type CodeCount struct {
	Found    int `json:"found"`
	Required int `json:"required"`
}

// AssetCodeCheck is rendering's check of an asset's stored code against its
// parts, states and declared view × state cells. PairsMissing are the declared
// cells the code has no branch for and LayersMissing the backdrop layers it has
// no layer for; both are warnings and never change Status.
type AssetCodeCheck struct {
	AssetID       string          `json:"asset_id"`
	Status        string          `json:"status"`
	Parts         CodeCount       `json:"parts"`
	States        CodeCount       `json:"states"`
	Pairs         CodeCount       `json:"pairs"`
	PairsMissing  []ViewStatePair `json:"pairs_missing"`
	LayersMissing []string        `json:"layers_missing"`
	Errors        []string        `json:"errors"`
}

// Levels of a manifest finding. A blocking finding stops the lock and is fixed at
// step 11; a warning can be accepted with a reason.
const (
	FindingBlocking = "blocking"
	FindingWarning  = "warning"
)

// Checks of the asset manifest.
const (
	ManifestCheckCode        = "code_incomplete"
	ManifestCheckNotApproved = "drawing_not_approved"
	ManifestCheckShotState   = "shot_state_missing"
	ManifestCheckStateUnused = "state_unused"
	ManifestCheckAssetUnused = "asset_unused"
	ManifestCheckRefMissing  = "ref_missing"
	ManifestCheckNoSpec      = "no_type_or_states"
	ManifestCheckSpecMissing = "spec_missing"
	ManifestCheckScale       = "scale_not_comparable"
	ManifestCheckFreeZone    = "outside_free_zone"
	ManifestCheckParts       = "parts_mismatch"
	ManifestCheckViewState   = "view_state_missing"
)

// ManifestCheckLabels names each check for the Creator.
var ManifestCheckLabels = map[string]string{
	ManifestCheckCode:        "Code thiếu bộ phận hoặc nhánh trạng thái",
	ManifestCheckNotApproved: "Hình chưa vẽ hoặc chưa duyệt",
	ManifestCheckShotState:   "Shot cần trạng thái tài sản chưa có",
	ManifestCheckStateUnused: "Trạng thái không shot nào dùng",
	ManifestCheckAssetUnused: "Tài sản không shot nào dùng",
	ManifestCheckRefMissing:  "Tài sản cha hoặc mục quy tắc không có thật",
	ManifestCheckNoSpec:      "Tài sản chưa có loại hoặc trạng thái",
	ManifestCheckSpecMissing: "Tài sản thiếu hình dáng, điểm đặt, hướng mặt, nội dung hay bố cục phông",
	ManifestCheckScale:       "Tài sản thao tác mà không có cỡ so được",
	ManifestCheckFreeZone:    "Chủ thể đặt ngoài vùng trống của phông",
	ManifestCheckParts:       "Ô chữ hay lớp phông không có bộ phận cùng tên",
	ManifestCheckViewState:   "Thiếu cặp góc × trạng thái",
}

// ManifestFinding is one problem the machine found in the manifest. ID is
// stable across rebuilds (check, asset and the shot, state or ref it is about),
// so an accepted warning stays accepted while its text is the same.
type ManifestFinding struct {
	ID      string `json:"id"`
	Check   string `json:"check"`
	Level   string `json:"level"`
	AssetID string `json:"asset_id"`
	Text    string `json:"text"`
}

// stateNoteWords are the words by which a shot note says an asset lacks the
// state the frame needs (the storyboard writes the asset id, the state needed
// and the state used instead into notes).
var stateNoteWords = []string{"trạng thái", "state"}

// ManifestChecks runs every check on the manifest's assets: codes maps asset ids
// to rendering's code check, sb is the locked storyboard (its shots are read for
// the states, views and places they ask and their notes, its assets for their
// portrayal and interactions, which the manifest does not carry) and validRules
// the visual rule refs of the locked concept. Findings are sorted by asset
// order, then by id. The checks on the fields that drawing and layout read
// (spec_missing, scale_not_comparable, outside_free_zone, parts_mismatch,
// view_state_missing) are warnings only. See ADR-0070.
func ManifestChecks(assets []ManifestAsset, sb StoryboardDocument, codes map[string]AssetCodeCheck, validRules map[string]bool) []ManifestFinding {
	shots := sb.Shots
	docs := map[string]DocumentAsset{}
	for _, a := range sb.Assets {
		docs[a.AssetID] = a
	}
	byID := map[string]ManifestAsset{}
	order := map[string]int{}
	for i, a := range assets {
		byID[a.AssetID], order[a.AssetID] = a, i
	}
	var out []ManifestFinding
	add := func(check, level, assetID, key, text string) {
		id := check + ":" + assetID
		if key != "" {
			id += ":" + key
		}
		out = append(out, ManifestFinding{ID: id, Check: check, Level: level, AssetID: assetID, Text: text})
	}
	for _, a := range assets {
		if a.Render.Status != AssetApproved {
			add(ManifestCheckNotApproved, FindingBlocking, a.AssetID, "", fmt.Sprintf("Hình của %s chưa vẽ hoặc chưa duyệt (trạng thái: %s).", a.AssetID, a.Render.Status))
		}
		if text := codeProblem(a, codes); text != "" {
			add(ManifestCheckCode, FindingBlocking, a.AssetID, "", text)
		}
		if a.Type == "" {
			text := fmt.Sprintf("%s chưa có loại", a.AssetID)
			if len(a.States) == 0 {
				text += " và trạng thái"
			}
			add(ManifestCheckNoSpec, FindingWarning, a.AssetID, "", text+" (dự án làm trước khi có loại); bổ sung ở bước 11 hoặc chấp nhận.")
		}
		if len(a.UsedBy) == 0 {
			add(ManifestCheckAssetUnused, FindingWarning, a.AssetID, "", fmt.Sprintf("Không shot nào dùng %s.", a.AssetID))
		} else {
			for _, s := range a.States {
				if len(s.UsedByShots) == 0 {
					add(ManifestCheckStateUnused, FindingWarning, a.AssetID, s.StateID, fmt.Sprintf("Trạng thái %q của %s không shot nào dùng.", s.StateID, a.AssetID))
				}
			}
		}
		if a.ParentAssetID != "" {
			if _, ok := byID[a.ParentAssetID]; !ok {
				add(ManifestCheckRefMissing, FindingWarning, a.AssetID, "parent", fmt.Sprintf("Tài sản cha %q của %s không có trong manifest.", a.ParentAssetID, a.AssetID))
			}
		}
		for _, ref := range a.VisualRuleRefs {
			if !validRules[ref] {
				add(ManifestCheckRefMissing, FindingWarning, a.AssetID, ref, fmt.Sprintf("Mục quy tắc %q của %s không có trong ngôn ngữ hình ảnh đã chốt.", ref, a.AssetID))
			}
		}
		spec := a.Spec(docs[a.AssetID].Portrayal)
		if missing := AssetSpecMissing(spec); len(missing) > 0 {
			add(ManifestCheckSpecMissing, FindingWarning, a.AssetID, "", fmt.Sprintf("%s thiếu %s; chạy lại AI chi tiết ở bước 11 hoặc sửa tay.", a.AssetID, strings.Join(missing, ", ")))
		}
		for _, f := range scaleFindings(a, docs[a.AssetID].Interactions, byID) {
			add(ManifestCheckScale, FindingWarning, a.AssetID, f.key, f.text)
		}
		code, drawn := drawnCode(a, codes)
		if text := partsMismatch(a, code, drawn); text != "" {
			add(ManifestCheckParts, FindingWarning, a.AssetID, "", text)
		}
		for _, g := range ShotStateViewGaps(spec, shots) {
			add(ManifestCheckViewState, FindingWarning, a.AssetID, g.ShotID, fmt.Sprintf("%s dùng trạng thái %q của %s ở góc %s, trạng thái này không khai ở góc đó.", g.ShotID, g.State, a.AssetID, g.View))
		}
		if drawn {
			for _, p := range code.PairsMissing {
				add(ManifestCheckViewState, FindingWarning, a.AssetID, "code:"+p.View+":"+p.State, fmt.Sprintf("Code của %s thiếu trạng thái %q ở góc %s.", a.AssetID, p.State, p.View))
			}
		}
	}
	for _, sh := range shots {
		for _, f := range shotStateFindings(sh, byID) {
			add(ManifestCheckShotState, FindingWarning, f.assetID, sh.ShotID, f.text)
		}
		if f, ok := freeZoneFinding(sh, byID); ok {
			add(ManifestCheckFreeZone, FindingWarning, f.assetID, sh.ShotID, f.text)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if order[out[i].AssetID] != order[out[j].AssetID] {
			return order[out[i].AssetID] < order[out[j].AssetID]
		}
		return out[i].ID < out[j].ID
	})
	if out == nil {
		out = []ManifestFinding{}
	}
	return out
}

// codeProblem describes what rendering's code check found missing in a drawn
// asset's code, or returns "". An asset that is not drawn is left to the
// drawing check.
func codeProblem(a ManifestAsset, codes map[string]AssetCodeCheck) string {
	if a.Render.Status == ManifestRenderMissing {
		return ""
	}
	c, ok := codes[a.AssetID]
	if !ok {
		return fmt.Sprintf("Rendering không trả kết quả kiểm code của %s.", a.AssetID)
	}
	if c.Status == CodeNotDrawn {
		return ""
	}
	var gaps []string
	if c.Parts.Found < c.Parts.Required {
		gaps = append(gaps, fmt.Sprintf("bộ phận %d/%d", c.Parts.Found, c.Parts.Required))
	}
	if c.States.Found < c.States.Required {
		gaps = append(gaps, fmt.Sprintf("nhánh trạng thái %d/%d", c.States.Found, c.States.Required))
	}
	if c.Status == CodeHasErrors && len(c.Errors) > 0 {
		gaps = append(gaps, strings.Join(c.Errors, "; "))
	}
	if c.Status == CodeHasErrors && len(gaps) == 0 {
		gaps = append(gaps, "code chưa đạt luật vẽ")
	}
	if len(gaps) == 0 {
		return ""
	}
	return fmt.Sprintf("Code của %s chưa đủ: %s; vẽ lại ở bước 11.", a.AssetID, strings.Join(gaps, " · "))
}

type shotStateFinding struct {
	assetID, text string
}

type keyedFinding struct {
	key, text string
}

// drawnCode is rendering's code check of a when rendering holds code for it;
// drawn is false for an asset rendering no longer has, has not drawn or did
// not report.
func drawnCode(a ManifestAsset, codes map[string]AssetCodeCheck) (AssetCodeCheck, bool) {
	c, ok := codes[a.AssetID]
	if !ok || a.Render.Status == ManifestRenderMissing || c.Status == CodeNotDrawn {
		return AssetCodeCheck{}, false
	}
	return c, true
}

// scaleFindings lists, once per target, the assets that a acts on (its
// interactions, from the locked storyboard) while its size cannot be compared
// with theirs: its scale ref is neither the target nor the target's own ref.
// A target the manifest does not hold is left to the other checks.
func scaleFindings(a ManifestAsset, interactions []AssetInteraction, byID map[string]ManifestAsset) []keyedFinding {
	var out []keyedFinding
	seen := map[string]bool{}
	for _, it := range interactions {
		target, ok := byID[it.Target]
		if it.Target == "" || !ok || seen[it.Target] {
			continue
		}
		seen[it.Target] = true
		ref := a.Scale.Ref
		if ref == it.Target || (ref != "" && ref == target.Scale.Ref) {
			continue
		}
		out = append(out, keyedFinding{key: it.Target, text: fmt.Sprintf("%s thao tác với %s mà cỡ không so được: scale.ref của %s phải là %s hoặc trùng scale.ref của %s.",
			a.AssetID, it.Target, a.AssetID, it.Target, it.Target)})
	}
	return out
}

// partsMismatch describes the fixed-text slots and backdrop layers of a that
// the code cannot hold as their own part, or returns "": a slot or layer with
// no part of the same name, a layer outside BackdropLayers, and (when the asset
// is drawn) a layer rendering's code check found no layer for.
func partsMismatch(a ManifestAsset, code AssetCodeCheck, drawn bool) string {
	parts := map[string]bool{}
	for _, p := range a.Parts {
		parts[p.Name] = true
	}
	var gaps []string
	for _, c := range a.Content {
		if !parts[c.Slot] {
			gaps = append(gaps, fmt.Sprintf("ô chữ %q không có bộ phận cùng tên", c.Slot))
		}
	}
	if a.BackdropLayout != nil {
		for _, l := range a.BackdropLayout.Layers {
			if !parts[l.Layer] {
				gaps = append(gaps, fmt.Sprintf("lớp %q không có bộ phận cùng tên", l.Layer))
			}
			if !contains(BackdropLayers, l.Layer) {
				gaps = append(gaps, fmt.Sprintf("lớp %q không thuộc %s", l.Layer, strings.Join(BackdropLayers, ", ")))
			}
		}
	}
	if drawn {
		for _, l := range code.LayersMissing {
			gaps = append(gaps, fmt.Sprintf("code chưa có lớp %q", l))
		}
	}
	if len(gaps) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: %s.", a.AssetID, strings.Join(gaps, "; "))
}

// freeZoneFinding reports a shot whose backdrop keeps cells clear while its
// subject or main object sits outside them. A shot with no such backdrop is not
// checked; a split frame place (split_left, split_right), the backdrop itself
// and an empty main object are skipped. The finding goes to the first backdrop
// of the shot that the frame does not fit.
func freeZoneFinding(sh DocumentShot, byID map[string]ManifestAsset) (shotStateFinding, bool) {
	c := sh.Composition
	for _, ref := range sh.AssetRefs {
		b, ok := byID[ref.AssetID]
		if !ok || b.Kind != AssetKindBackdrop || b.BackdropLayout == nil || len(b.BackdropLayout.FreeZones) == 0 {
			continue
		}
		var outside []string
		for _, place := range []struct{ who, position string }{{c.Subject, c.SubjectPosition}, {c.MainObject, c.MainObjectPosition}} {
			if place.who == "" || place.who == b.AssetID || place.position == PositionSplitLeft || place.position == PositionSplitRight {
				continue
			}
			if !contains(b.BackdropLayout.FreeZones, place.position) {
				outside = append(outside, fmt.Sprintf("%s ở %s", place.who, place.position))
			}
		}
		if len(outside) > 0 {
			return shotStateFinding{b.AssetID, fmt.Sprintf("%s đặt %s, ngoài vùng trống của phông %s (%s).",
				sh.ShotID, strings.Join(outside, ", "), b.AssetID, strings.Join(b.BackdropLayout.FreeZones, ", "))}, true
		}
	}
	return shotStateFinding{}, false
}

// shotStateFindings lists, once per asset, the assets of a shot that lack the
// state the shot needs: a state the shot names that the asset does not have, or
// a note of the shot that names the asset and speaks of a state (the storyboard
// falls back to the nearest state and writes what is missing into notes).
func shotStateFindings(sh DocumentShot, byID map[string]ManifestAsset) []shotStateFinding {
	var out []shotStateFinding
	seen := map[string]bool{}
	for _, ref := range sh.AssetRefs {
		a, ok := byID[ref.AssetID]
		if !ok || seen[ref.AssetID] {
			continue
		}
		if ref.State != "" && !manifestHasState(a, ref.State) {
			seen[ref.AssetID] = true
			out = append(out, shotStateFinding{a.AssetID, fmt.Sprintf("%s cần trạng thái %q mà %s chưa có.", sh.ShotID, ref.State, a.AssetID)})
			continue
		}
		for _, note := range sh.Notes {
			if noteAsksState(note, a.AssetID) {
				seen[ref.AssetID] = true
				out = append(out, shotStateFinding{a.AssetID, fmt.Sprintf("%s ghi chú về trạng thái của %s: %s", sh.ShotID, a.AssetID, strings.TrimSpace(note))})
				break
			}
		}
	}
	return out
}

func manifestHasState(a ManifestAsset, stateID string) bool {
	for _, s := range a.States {
		if s.StateID == stateID {
			return true
		}
	}
	return false
}

func noteAsksState(note, assetID string) bool {
	if !strings.Contains(note, assetID) {
		return false
	}
	lower := strings.ToLower(note)
	for _, w := range stateNoteWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// ConceptVisualRuleRefs is the set of visual rule refs an asset can name in the
// locked visual concept doc.
func ConceptVisualRuleRefs(doc Document) map[string]bool {
	return StoryboardInput{Seq: SequenceInput{Concept: doc}}.VisualRuleRefs()
}

// BuildAssetManifest assembles the locked manifest of the given version; the
// review lists each accepted warning with the Creator's reason.
func BuildAssetManifest(projectID string, version int, lockedAt time.Time, sources ManifestSourceVersions, assets []ManifestAsset, accepted map[string]CheckDecision, findings []ManifestFinding) AssetManifest {
	comments := []ReviewComment{}
	for _, f := range findings {
		if d, ok := accepted[f.ID]; ok && f.Level == FindingWarning && d.Fingerprint == Fingerprint(f.Text) {
			comments = append(comments, ReviewComment{ID: f.ID, Group: "machine", Text: f.Text, Decision: FindingAccepted, Why: d.Why})
		}
	}
	return AssetManifest{SchemaVersion: ManifestSchemaVersion, ProjectID: projectID, DocumentID: fmt.Sprintf("asset-manifest-v%d", version),
		Status: "locked", Version: version, LockedAt: lockedAt, SourceVersions: sources, Assets: assets,
		Review: DocumentReview{Reviewer: "creator", ApprovedAt: lockedAt, Comments: comments}}
}

// SameManifestContent reports whether two manifests hold the same sources and
// assets; the version, the lock time and the review do not count.
func SameManifestContent(a, b AssetManifest) bool {
	key := func(m AssetManifest) string {
		raw, _ := json.Marshal(struct {
			S ManifestSourceVersions `json:"s"`
			A []ManifestAsset        `json:"a"`
		}{m.SourceVersions, m.Assets})
		return string(raw)
	}
	return key(a) == key(b)
}
