package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Check codes of step 15.
const (
	APInputStale    = "AP-INPUT-STALE"
	APMissing       = "AP-MISSING"
	APVersion       = "AP-VERSION"
	APStyle         = "AP-STYLE"
	APPalette       = "AP-PALETTE"
	APPart          = "AP-PART"
	APState         = "AP-STATE"
	APNotDone       = "AP-NOT-DONE"
	APUnused        = "AP-UNUSED"
	APSpec          = "AP-SPEC"
	APViewState     = "AP-VIEW-STATE"
	APOwnBackground = "AP-OWN-BACKGROUND"
)

// Levels of a step 15 check: an error blocks the lock, a warning does not.
const (
	AssetProductionLevelError = "error"
	AssetProductionLevelWarn  = "warning"
)

// apNotDoneListed is how many asset ids AP-NOT-DONE names before it counts the rest.
const apNotDoneListed = 3

// AssetProductionCheck is one finding of the step 15 checks. AssetID is ""
// for findings about the whole step.
type AssetProductionCheck struct {
	Code    string `json:"code"`
	Level   string `json:"level"`
	AssetID string `json:"asset_id"`
	Text    string `json:"text"`
}

// AssetBlockingCodes are the codes that stop an asset from being marked done.
var AssetBlockingCodes = []string{APMissing, APVersion, APStyle, APPalette, APPart, APState}

// AssetProductionChecks runs every rule of step 15 with no AI: input
// staleness, then each manifest asset in order, then whether every asset is
// done. Status for AP-NOT-DONE follows the same rule as the document.
func AssetProductionChecks(in AssetProductionBuild) []AssetProductionCheck {
	out := []AssetProductionCheck{}
	for _, name := range AssetProductionPinnedInputs {
		pinned, latest := in.Pinned.Of(name), in.Latest.Of(name)
		if latest > pinned {
			out = append(out, AssetProductionCheck{Code: APInputStale, Level: AssetProductionLevelError,
				Text: fmt.Sprintf("%s đã có v%d, bước này đang dùng v%d. Bấm “Dùng v%d”.",
					AssetProductionInputFiles[name], latest, pinned, latest)})
		}
	}
	palette := map[string]bool{}
	for _, s := range in.Sources.Concept.ColorSystem.Palette {
		palette[s.Token] = true
	}
	notDone := []string{}
	for _, a := range in.Sources.Manifest.Assets {
		items := checkAsset(in, a, palette)
		out = append(out, items...)
		blocking := false
		for _, it := range items {
			if it.Level == AssetProductionLevelError {
				blocking = true
			}
		}
		c := in.Completions[a.AssetID]
		if blocking || c == nil || c.Version != in.Results[a.AssetID].Version {
			notDone = append(notDone, a.AssetID)
		}
	}
	if k := len(notDone); k > 0 {
		listed := notDone
		rest := ""
		if k > apNotDoneListed {
			listed = notDone[:apNotDoneListed]
			rest = fmt.Sprintf(" và %s tài nguyên khác", viCount(k-apNotDoneListed))
		}
		out = append(out, AssetProductionCheck{Code: APNotDone, Level: AssetProductionLevelError,
			Text: fmt.Sprintf("%s tài nguyên chưa hoàn tất: %s%s.", viCount(k), strings.Join(listed, ", "), rest)})
	}
	return out
}

// checkAsset runs the rules of one manifest asset against rendering's answer.
func checkAsset(in AssetProductionBuild, a ManifestAsset, palette map[string]bool) []AssetProductionCheck {
	out := []AssetProductionCheck{}
	add := func(code, level, format string, args ...any) {
		out = append(out, AssetProductionCheck{Code: code, Level: level, AssetID: a.AssetID, Text: fmt.Sprintf(format, args...)})
	}
	errf := func(code, format string, args ...any) { add(code, AssetProductionLevelError, format, args...) }

	res, ok := in.Results[a.AssetID]
	switch {
	case !ok || !res.Found:
		errf(APMissing, "%s không còn ở bước 11.", a.AssetID)
	case res.CodeStatus == RenderCodeNotDrawn:
		errf(APMissing, "%s chưa có code.", a.AssetID)
	default:
		switch {
		case res.Version != a.Render.CodeVersion:
			errf(APVersion, "%s · đang là v%d, asset-manifest v%d chốt ở v%d. Chốt lại bước 12 (rồi 13, 14).",
				a.AssetID, res.Version, in.Sources.Manifest.Version, a.Render.CodeVersion)
		case res.AssetStatus != RenderAssetApproved:
			errf(APVersion, "%s · đã sửa ở bước 11, chưa duyệt lại.", a.AssetID)
		}
		for _, e := range res.StyleErrors {
			errf(APStyle, "%s · %s.", a.AssetID, strings.TrimRight(strings.TrimSpace(e), "."))
		}
	}
	for _, t := range a.PaletteTokens {
		if !palette[t] {
			errf(APPalette, "%s · màu “%s” không có trong bảng màu visual-concept v%d.", a.AssetID, t, in.Sources.Concept.Version)
		}
	}
	if ok && res.hasCode() {
		for _, p := range res.PartsMissing {
			errf(APPart, "%s · code thiếu Part “%s”%s.", a.AssetID, p, partNeed(in.Sources.Motion, a.AssetID, p))
		}
		for _, st := range res.StatesMissing {
			errf(APState, "%s · code thiếu state “%s”%s.", a.AssetID, st, stateUser(in.Sources, a, st))
		}
	}
	if len(in.Sources.UsedIn(a.AssetID)) == 0 {
		add(APUnused, AssetProductionLevelWarn, "%s có trong manifest nhưng không shot nào của motion-spec dùng.", a.AssetID)
	}
	spec := a.Spec(in.Sources.portrayal(a.AssetID))
	if missing := AssetSpecMissing(spec); len(missing) > 0 {
		add(APSpec, AssetProductionLevelWarn, "%s · thiếu %s; chạy lại AI chi tiết ở bước 11 hoặc sửa tay.", a.AssetID, strings.Join(missing, ", "))
	}
	if ok && res.hasCode() {
		for _, p := range res.PairsMissing {
			add(APViewState, AssetProductionLevelWarn, "%s · code thiếu trạng thái “%s” ở góc %s.", a.AssetID, p.State, p.View)
		}
	}
	if ok && res.hasCode() && res.OwnBackground && res.Coverage != nil {
		add(APOwnBackground, AssetProductionLevelWarn,
			"%s tự tô nền hay khung phủ %d%% hộp của nó: trong shot nó sẽ hiện như một tấm thẻ dán lên phông. Vẽ lại ở bước 11, chỉ vẽ chính vật hay nội dung.",
			a.AssetID, int(math.Round(*res.Coverage*100)))
	}
	for _, g := range ShotStateViewGaps(spec, in.Sources.Storyboard.Shots) {
		add(APViewState, AssetProductionLevelWarn, "%s · %s dùng trạng thái “%s” ở góc %s, trạng thái này không khai ở góc đó.", a.AssetID, g.ShotID, g.State, g.View)
	}
	return out
}

// partNeed is the " (manifest có; {action} ở {shot} cần)" tail naming the
// first motion-spec action that moves the part, or "" when none does.
func partNeed(m MotionSpec, assetID, part string) string {
	for _, sh := range m.Shots {
		for _, act := range sh.Actions {
			if act.TargetAssetID == assetID && act.Part == part {
				return fmt.Sprintf(" (manifest có; %s ở %s cần)", act.ActionID, sh.ShotID)
			}
		}
	}
	return ""
}

// stateUser is the " ({shot} dùng)" tail naming the first shot, in story
// order, whose storyboard frame, motion action or manifest entry uses the
// state; "" when no shot names it.
func stateUser(src AssetProductionSources, a ManifestAsset, state string) string {
	uses := map[string]bool{}
	for _, sh := range src.Storyboard.Shots {
		for _, r := range sh.AssetRefs {
			if r.AssetID == a.AssetID && r.State == state {
				uses[sh.ShotID] = true
			}
		}
	}
	for _, sh := range src.Motion.Shots {
		for _, act := range sh.Actions {
			if act.TargetAssetID == a.AssetID && act.ToState == state {
				uses[sh.ShotID] = true
			}
		}
	}
	for _, st := range a.States {
		if st.StateID == state {
			for _, s := range st.UsedByShots {
				uses[s] = true
			}
		}
	}
	for _, id := range src.shotOrder() {
		if uses[id] {
			return fmt.Sprintf(" (%s dùng)", id)
		}
	}
	for _, st := range a.States {
		if st.StateID == state && len(st.UsedByShots) > 0 {
			return fmt.Sprintf(" (%s dùng)", st.UsedByShots[0])
		}
	}
	return ""
}

// assetErrorCodes maps each asset id to the error codes it has.
func assetErrorCodes(checks []AssetProductionCheck) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, c := range checks {
		if c.Level != AssetProductionLevelError || c.AssetID == "" {
			continue
		}
		if out[c.AssetID] == nil {
			out[c.AssetID] = map[string]bool{}
		}
		out[c.AssetID][c.Code] = true
	}
	return out
}

// AssetCheckItems are the findings of one asset, in check order.
func AssetCheckItems(checks []AssetProductionCheck, assetID string) []AssetProductionCheck {
	out := []AssetProductionCheck{}
	for _, c := range checks {
		if c.AssetID == assetID {
			out = append(out, c)
		}
	}
	return out
}

// AssetHasBlockingErrors reports whether the asset has an error that stops it
// from being marked done.
func AssetHasBlockingErrors(checks []AssetProductionCheck, assetID string) bool {
	for _, c := range checks {
		if c.AssetID != assetID || c.Level != AssetProductionLevelError {
			continue
		}
		for _, code := range AssetBlockingCodes {
			if c.Code == code {
				return true
			}
		}
	}
	return false
}

// AssetProductionErrorCount counts the findings that block the lock.
func AssetProductionErrorCount(checks []AssetProductionCheck) int {
	n := 0
	for _, c := range checks {
		if c.Level == AssetProductionLevelError {
			n++
		}
	}
	return n
}

// AssetProductionWarningCount counts the findings that do not block the lock.
func AssetProductionWarningCount(checks []AssetProductionCheck) int {
	return len(checks) - AssetProductionErrorCount(checks)
}

// viCount writes a whole number the Vietnamese way, with a dot between
// thousands (1.250).
func viCount(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
