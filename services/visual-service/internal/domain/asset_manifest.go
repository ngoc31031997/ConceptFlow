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
	// ErrAcceptReasonMissing: accepting a warning needs the Creator's reason.
	ErrAcceptReasonMissing = errors.New("ghi lý do chấp nhận cảnh báo")
)

// ManifestSchemaVersion is the version of the locked asset-manifest format.
const ManifestSchemaVersion = "1.0"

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

// ManifestState is one state of an asset and the shots that show it.
type ManifestState struct {
	StateID     string   `json:"state_id"`
	Description string   `json:"description"`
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
	AssetID        string          `json:"asset_id"`
	ConceptID      string          `json:"concept_id"`
	Name           string          `json:"name"`
	Group          string          `json:"group"`
	Type           string          `json:"type"`
	Kind           string          `json:"kind"`
	Tier           string          `json:"tier"`
	ParentAssetID  string          `json:"parent_asset_id"`
	VisualRuleRefs []string        `json:"visual_rule_refs"`
	PaletteTokens  []string        `json:"palette_tokens"`
	MustNotImply   []string        `json:"must_not_imply"`
	Parts          []ManifestPart  `json:"parts"`
	States         []ManifestState `json:"states"`
	UsedBy         []ManifestUse   `json:"used_by"`
	Render         ManifestRender  `json:"render"`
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
			PaletteTokens: []string{}, MustNotImply: []string{}, Parts: []ManifestPart{}, States: []ManifestState{}, UsedBy: []ManifestUse{},
			Render: ManifestRender{Format: ManifestRenderFormat, Status: ManifestRenderMissing}}
		if f, ok := facts[a.AssetID]; ok {
			m.PaletteTokens, m.MustNotImply = nonNil(f.PaletteTokens), nonNil(f.MustNotImply)
			m.Render.CodeVersion, m.Render.Status = f.CodeVersion, f.Status
		}
		for _, p := range a.Articulation {
			m.Parts = append(m.Parts, ManifestPart{Name: p.Part, Pivot: p.Pivot})
		}
		for _, s := range a.States {
			m.States = append(m.States, ManifestState{StateID: s.StateID, Description: s.Description, UsedByShots: []string{}})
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
// parts and states.
type AssetCodeCheck struct {
	AssetID string    `json:"asset_id"`
	Status  string    `json:"status"`
	Parts   CodeCount `json:"parts"`
	States  CodeCount `json:"states"`
	Errors  []string  `json:"errors"`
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
// to rendering's code check, shots are the locked storyboard's shots (read for
// the states they ask and their notes) and validRules the visual rule refs of
// the locked concept. Findings are sorted by asset order, then by id.
func ManifestChecks(assets []ManifestAsset, shots []DocumentShot, codes map[string]AssetCodeCheck, validRules map[string]bool) []ManifestFinding {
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
	}
	for _, sh := range shots {
		for _, f := range shotStateFindings(sh, byID) {
			add(ManifestCheckShotState, FindingWarning, f.assetID, sh.ShotID, f.text)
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
