package domain

// The AI fix of one shot's layout writes only the shot's composition and asset
// references; every other field of the shot stays as stored. See ADR-0053.

// ShotFix is the layout the AI wrote for one shot, checked, not yet stored.
type ShotFix struct {
	Composition ShotComposition `json:"composition"`
	AssetRefs   []AssetRef      `json:"asset_refs"`
}

// shotFixReply is the reply as the AI writes it. Both keys are pointers so a
// reply that leaves one out is told apart from one that writes it empty.
type shotFixReply struct {
	Composition *ShotComposition `json:"composition"`
	AssetRefs   *[]AssetRef      `json:"asset_refs"`
}

// ParseShotFixReply reads the AI's layout fix of one shot. It returns the
// composition with split_screen turned into the two halves of a split frame.
// The reply is unusable (ErrUnreadableReply), and nothing is stored, when it has
// an unknown key at any depth or lacks composition or asset_refs, or when the
// layout fails checkShotLayout against approvedAssets: an asset that is not
// approved, a position, camera view or angle outside the vocabularies, subject and main
// object on one position, split_screen without two objects, or a placed asset
// missing from asset_refs, or an angle outside the views of its asset.
func ParseShotFixReply(raw []byte, approvedAssets map[string]StoryboardAsset) (ShotFix, error) {
	var r shotFixReply
	if err := decodeReply(raw, &r); err != nil {
		return ShotFix{}, err
	}
	if r.Composition == nil {
		return ShotFix{}, unreadable("không có khoá composition")
	}
	if r.AssetRefs == nil {
		return ShotFix{}, unreadable("không có khoá asset_refs")
	}
	comp, err := checkShotLayout(*r.Composition, *r.AssetRefs, approvedAssets)
	if err != nil {
		return ShotFix{}, unreadable("%v", err)
	}
	return ShotFix{Composition: comp, AssetRefs: nonNilRefs(*r.AssetRefs)}, nil
}

// ApplyShotFix puts the fixed layout into the stored shot sh. Only Composition
// and AssetRefs change; the id and every other field are kept, and the shot goes
// back to pending for review. A layout field the Creator wrote in this shot
// (creatorFields holds paths "SH-001.composition") is never overwritten: the
// Creator's value stands, and the function returns those paths so the caller can
// tell the Creator which part of the fix was not applied. When the Creator's
// value of one field and the AI's value of the other do not fit together (an
// asset placed in the composition missing from asset_refs), the fix is unusable
// (ErrUnreadableReply) and nothing is to be stored.
func ApplyShotFix(sh Shot, fix ShotFix, creatorFields []string) (Shot, []string, error) {
	out := sh
	out.Composition = fix.Composition
	out.AssetRefs = fix.AssetRefs
	kept := []string{}
	for _, f := range fieldsOfUnit(creatorFields, sh.ShotID) {
		switch f {
		case "composition":
			out.Composition = sh.Composition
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
	out.Status = UnitPending
	out.normalize()
	return out, kept, nil
}
