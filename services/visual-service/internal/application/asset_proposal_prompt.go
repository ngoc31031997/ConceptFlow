package application

import (
	"fmt"
	"strconv"
	"strings"

	"visual/internal/domain"
)

// inPlanOrder returns the given unit ids in the order of the locked plan.
func (data *storyboardData) inPlanOrder(ids []string) []string {
	want := idSet(ids)
	out := make([]string, 0, len(ids))
	for _, id := range data.in.UnitIDs() {
		if want[id] {
			out = append(out, id)
		}
	}
	return out
}

// proposalVars fills the variables of the proposals prompt from step 11's
// inputs, the manifest draft, its findings and the stored proposals.
func proposalVars(sb *storyboardData, m *manifestData, findings []domain.ManifestFinding, previous []domain.AssetProposal, note string) map[string]string {
	in := sb.in
	return map[string]string{
		"brief":              briefText(in.Seq.Script.Brief),
		"representation":     conceptIndexText(in.Seq.Concept.RepresentationRules.RepresentationRules),
		"plan":               planIndexText(in),
		"asset_types":        assetTypesText(sb.catalog),
		"manifest":           manifestBlocksText(m.assets, m.src.Storyboard.Assets),
		"shots":              lockedShotsText(m.src.Storyboard.Shots),
		"checks":             manifestFindingsText(findings),
		"previous_proposals": previousProposalsText(previous),
		"note":               orNone(note),
	}
}

// manifestBlocksText writes one block per manifest asset: its frame line (with
// its scale against an asset id, anchor and facing), its portrayal, its parts
// and one line per state with the shots that use it. The closest view, views
// and portrayal come from the locked storyboard.
func manifestBlocksText(assets []domain.ManifestAsset, locked []domain.DocumentAsset) string {
	byID := map[string]domain.DocumentAsset{}
	for _, a := range locked {
		byID[a.AssetID] = a
	}
	var blocks []string
	for _, a := range assets {
		doc := byID[a.AssetID]
		typ := "chưa có loại"
		if a.Type != "" {
			typ = a.Group + "/" + a.Type
		}
		parent := "—"
		if a.ParentAssetID != "" {
			parent = a.ParentAssetID
		}
		var units []string
		for _, u := range a.UsedBy {
			if !containsStr(units, u.UnitID) {
				units = append(units, u.UnitID)
			}
		}
		lines := []string{
			fmt.Sprintf("%s — %s — %s — cha: %s — %s — %s — góc: %s — unit: %s — %s — neo: %s — hướng: %s", a.AssetID, a.Name, typ, parent, orNone(a.Tier),
				orNone(doc.ClosestView), orNone(strings.Join(doc.Views, ", ")), orNone(strings.Join(units, ", ")),
				manifestScaleText(a.Scale), orNone(a.Anchor), orNone(a.Facing)),
			"mô tả: " + orNone(doc.Portrayal),
		}
		var parts []string
		for _, p := range a.Parts {
			parts = append(parts, p.Name+" · "+p.Pivot)
		}
		lines = append(lines, "bộ phận: "+orNone(strings.Join(parts, "; ")))
		if len(a.States) == 0 {
			lines = append(lines, "chưa có trạng thái")
		}
		for _, s := range a.States {
			used := "không dùng"
			if len(s.UsedByShots) > 0 {
				used = strings.Join(s.UsedByShots, ", ")
			}
			lines = append(lines, fmt.Sprintf("%s — %s → %s", s.StateID, s.Description, used))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return orNone(strings.Join(blocks, "\n\n"))
}

// manifestScaleText is "cỡ: <ratio> × <asset id of the ref>", or
// "cỡ: không so" when the asset is sized against nothing.
func manifestScaleText(s domain.AssetScale) string {
	if s.Ref == "" {
		return "cỡ: không so"
	}
	return fmt.Sprintf("cỡ: %s × %s", strconv.FormatFloat(s.Ratio, 'g', -1, 64), s.Ref)
}

// lockedShotsText writes one block per locked shot, in viewing order: the
// shot, unit and purpose, its action, its assets with their states and its notes.
func lockedShotsText(shots []domain.DocumentShot) string {
	var blocks []string
	for _, sh := range shots {
		var refs []string
		for _, r := range sh.AssetRefs {
			state := r.State
			if state == "" {
				state = "—"
			}
			refs = append(refs, r.AssetID+":"+state)
		}
		lines := []string{
			fmt.Sprintf("%s — %s — %s", sh.ShotID, sh.UnitID, orNone(sh.ShotPurpose)),
			"hành động: " + orNone(sh.ActionSummary),
			"tài sản: " + orNone(strings.Join(refs, ", ")),
		}
		if len(sh.Notes) > 0 {
			lines = append(lines, "notes: "+strings.Join(sh.Notes, "; "))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return orNone(strings.Join(blocks, "\n\n"))
}

// findingLevelLabels names each finding level for the prompt.
var findingLevelLabels = map[string]string{domain.FindingBlocking: "chặn", domain.FindingWarning: "cảnh báo"}

// manifestFindingsText writes one line per machine finding: level, asset, text.
func manifestFindingsText(findings []domain.ManifestFinding) string {
	var lines []string
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf("%s — %s — %s", findingLevelLabels[f.Level], f.AssetID, f.Text))
	}
	return orNone(strings.Join(lines, "\n"))
}

// previousProposalsText writes one line per stored proposal: id, kind, what it
// adds and its status.
func previousProposalsText(list []domain.AssetProposal) string {
	var lines []string
	for _, p := range list {
		lines = append(lines, fmt.Sprintf("%s — %s — %s — %s", p.ProposalID, p.Kind, p.Target(), domain.ProposalStatusLabels[p.Status]))
	}
	return orNone(strings.Join(lines, "\n"))
}
