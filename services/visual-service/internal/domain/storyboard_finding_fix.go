package domain

import "strings"

// The AI fix of one review finding rewrites only the purpose, composition,
// action summary, on-screen text and asset references of the shot the finding
// names; the id, script references, notes and every other field stay as stored.

// FindingFix is the shot content the AI wrote for one finding, checked, not yet
// stored.
type FindingFix struct {
	ShotPurpose   string
	Composition   ShotComposition
	ActionSummary string
	OnScreenText  []ShotLabel
	AssetRefs     []AssetRef
}

// findingFixReply is the reply as the AI writes it. Every key is a pointer so a
// reply that leaves one out is told apart from one that writes it empty.
type findingFixReply struct {
	ShotPurpose   *string          `json:"shot_purpose"`
	Composition   *ShotComposition `json:"composition"`
	ActionSummary *string          `json:"action_summary"`
	OnScreenText  *[]ShotLabel     `json:"on_screen_text"`
	AssetRefs     *[]AssetRef      `json:"asset_refs"`
}

// ParseFindingFixReply reads the AI's fix of one shot. The reply is unusable
// (ErrUnreadableReply), and nothing is stored, when it has an unknown key at any
// depth, lacks one of the five keys, has an empty shot_purpose or action_summary,
// has an on-screen label that is not a {text, target, style} object, has empty
// text, a target not drawn in the frame or an unknown style (ShotLabel.Problem), or
// when the layout fails checkShotLayout
// against approvedAssets. The composition comes back with split_screen turned
// into the two halves of a split frame.
func ParseFindingFixReply(raw []byte, approvedAssets map[string]StoryboardAsset) (FindingFix, error) {
	var r findingFixReply
	if err := decodeReply(raw, &r); err != nil {
		return FindingFix{}, err
	}
	switch {
	case r.ShotPurpose == nil:
		return FindingFix{}, unreadable("không có khoá shot_purpose")
	case r.Composition == nil:
		return FindingFix{}, unreadable("không có khoá composition")
	case r.ActionSummary == nil:
		return FindingFix{}, unreadable("không có khoá action_summary")
	case r.OnScreenText == nil:
		return FindingFix{}, unreadable("không có khoá on_screen_text")
	case r.AssetRefs == nil:
		return FindingFix{}, unreadable("không có khoá asset_refs")
	}
	if strings.TrimSpace(*r.ShotPurpose) == "" || strings.TrimSpace(*r.ActionSummary) == "" {
		return FindingFix{}, unreadable("shot_purpose hoặc action_summary để trống")
	}
	comp, err := checkShotLayout(*r.Composition, *r.AssetRefs, approvedAssets)
	if err != nil {
		return FindingFix{}, unreadable("%v", err)
	}
	if p := LabelsProblem(*r.OnScreenText, comp, *r.AssetRefs); p != "" {
		return FindingFix{}, unreadable("on_screen_text: %s", p)
	}
	return FindingFix{
		ShotPurpose: *r.ShotPurpose, Composition: comp, ActionSummary: *r.ActionSummary,
		OnScreenText: nonNilLabels(*r.OnScreenText), AssetRefs: nonNilRefs(*r.AssetRefs),
	}, nil
}

// ApplyFindingFix puts the fix into the stored shot sh. Only the five fixable
// fields change and the shot goes back to pending for review. A field the
// Creator wrote in this shot (creatorFields holds paths "SH-001.composition")
// is never overwritten: the Creator's value stands, and the function returns
// those paths so the caller can tell the Creator which part of the fix was not
// applied. When the Creator's value of one field and the AI's value of another
// do not fit together (an asset placed in the composition missing from
// asset_refs, or a label whose target is not drawn in the frame), the fix is unusable (ErrUnreadableReply) and nothing is to be
// stored.
func ApplyFindingFix(sh Shot, fix FindingFix, creatorFields []string) (Shot, []string, error) {
	out := sh
	out.ShotPurpose = fix.ShotPurpose
	out.Composition = fix.Composition
	out.ActionSummary = fix.ActionSummary
	out.OnScreenText = fix.OnScreenText
	out.AssetRefs = fix.AssetRefs
	kept := []string{}
	for _, f := range fieldsOfUnit(creatorFields, sh.ShotID) {
		switch f {
		case "shot_purpose":
			out.ShotPurpose = sh.ShotPurpose
		case "composition":
			out.Composition = sh.Composition
		case "action_summary":
			out.ActionSummary = sh.ActionSummary
		case "on_screen_text":
			out.OnScreenText = sh.OnScreenText
		case "asset_refs":
			out.AssetRefs = sh.AssetRefs
		default:
			continue
		}
		kept = append(kept, ShotCreatorField(sh.ShotID, f))
	}
	if missing := placedAssetMissing(out.Composition, out.AssetRefs); missing != "" {
		return Shot{}, nil, unreadable("%s: bố cục đặt %s nhưng asset_refs không có nó (một trong hai trường do Creator sửa tay)", sh.ShotID, missing)
	}
	if p := LabelsProblem(out.OnScreenText, out.Composition, out.AssetRefs); p != "" {
		return Shot{}, nil, unreadable("%s: %s (on_screen_text, composition hoặc asset_refs do Creator sửa tay)", sh.ShotID, p)
	}
	out.Status = UnitPending
	out.normalize()
	return out, kept, nil
}
