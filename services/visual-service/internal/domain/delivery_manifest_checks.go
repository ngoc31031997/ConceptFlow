package domain

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Codes of the step 21 checks.
const (
	DLGate             = "DL-GATE"
	DLInputStale       = "DL-INPUT-STALE"
	DLSpecStale        = "DL-SPEC-STALE"
	DLChain            = "DL-CHAIN"
	DLLanguage         = "DL-LANGUAGE"
	DLLicense          = "DL-LICENSE"
	DLSourceMissing    = "DL-SOURCE-MISSING"
	DLMetaTitle        = "DL-META-TITLE"
	DLMetaDesc         = "DL-META-DESC"
	DLMetaTags         = "DL-META-TAGS"
	DLMetaNotApproved  = "DL-META-NOT-APPROVED"
	DLCreditsDesc      = "DL-CREDITS-DESC"
	DLSRTEmpty         = "DL-SRT-EMPTY"
	DLSRTText          = "DL-SRT-TEXT"
	DLSRTOverlap       = "DL-SRT-OVERLAP"
	DLSRTRange         = "DL-SRT-RANGE"
	DLThumb            = "DL-THUMB"
	DLNoExport         = "DL-NO-EXPORT"
	DLExportFailed     = "DL-EXPORT-FAILED"
	DLExportStale      = "DL-EXPORT-STALE"
	DLExportMissing    = "DL-EXPORT-MISSING"
	DLChecksum         = "DL-CHECKSUM"
	DLMasterIdentical  = "DL-MASTER-IDENTICAL"
	DLThumbSize        = "DL-THUMB-SIZE"
	DLReleaseNotes     = "DL-RELEASE-NOTES"
	DLQCOverridden     = "DL-QC-OVERRIDDEN"
	DLLicenseSoon      = "DL-LICENSE-SOON"
	DLSRTEdited        = "DL-SRT-EDITED"
	DLSRTCPS           = "DL-SRT-CPS"
	DLMetaDescLong     = "DL-META-DESC-LONG"
	DLRightsNotCovered = "DL-RIGHTS-NOT-COVERED"
	DLPublished        = "DL-PUBLISHED"
)

// Levels of a step 21 check: an error and a pending item block the lock, a
// warning does not.
const (
	DLLevelError   = "error"
	DLLevelPending = "pending"
	DLLevelWarn    = "warning"
)

// dlExportBlocking are the codes that make an export refused.
var dlExportBlocking = map[string]bool{DLGate: true, DLInputStale: true, DLSpecStale: true, DLChain: true, DLLanguage: true, DLLicense: true,
	DLSourceMissing: true, DLMetaTitle: true, DLMetaDesc: true, DLMetaTags: true, DLMetaNotApproved: true, DLCreditsDesc: true, DLSRTEmpty: true,
	DLSRTText: true, DLSRTOverlap: true, DLSRTRange: true, DLThumb: true}

// dlGateReasons say why FinalQCGate is closed, in the Creator's words.
var dlGateReasons = map[string]string{FQClosedNotLocked: "final-qc.json chưa chốt", FQClosedReopened: "final-qc đang mở khoá để sửa",
	FQClosedStaleSoundMix: "sound-mix đã chốt bản mới sau QC", FQClosedStaleChain: "bước 13–18 có bản chốt mới sau QC"}

// DeliveryGateText is the DL-GATE message for a closed gate's reason.
func DeliveryGateText(reason string) string {
	r, ok := dlGateReasons[reason]
	if !ok {
		r = reason
	}
	return fmt.Sprintf("QC cuối chưa mở bước 21: %s. Mở bước 20.", r)
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// DeliveryCheck is one finding of the step 21 checks.
type DeliveryCheck struct {
	Code    string `json:"code"`
	Level   string `json:"level"`
	ItemID  string `json:"item_id"`
	LineID  string `json:"line_id"`
	TrackID string `json:"track_id"`
	FixStep *int   `json:"fix_step"`
	Text    string `json:"text"`
}

// BlocksExport reports whether the check makes an export refused.
func (c DeliveryCheck) BlocksExport() bool { return dlExportBlocking[c.Code] && c.Level != DLLevelWarn }

func dlStep(n int) *int { return &n }

// DeliveryCheckInput is what the checks read: the pins, the gate and what is
// locked now, the platform spec now, the pinned documents, the pinned locked
// script (nil when the latest locked script is another version or it could
// not be read, ScriptErr then says why), the draft, the version's exports
// (newest first), the video's publications, the limits and the time.
type DeliveryCheckInput struct {
	ProjectID     string
	Version       int
	Refs          DeliverySourceVersions
	Gate          FinalQCGateResult
	LatestFinalQC int
	LatestScript  int
	CurrentSpec   FinalQCPlatformSpec
	Pinned        DeliveryPinned
	Script        *ConceptInput
	ScriptErr     error
	Draft         DeliveryDraft
	Exports       []DeliveryExport
	Publications  []DeliveryPublication
	Limits        DeliveryLimits
	Now           time.Time
	Timeout       time.Duration
}

// DeliveryEvaluation is the outcome of the checks: the document as it would
// be locked, every finding, the subtitle cues, the export plan (without its
// output folder) and its hash parts, and where the exports stand: Latest is
// the newest export not cancelled, Ready the newest ready one, Current Ready
// when its hash is the draft's now.
type DeliveryEvaluation struct {
	Doc           DeliveryManifest
	Checks        []DeliveryCheck
	Cues          []DeliveryCue
	Plan          DeliveryExportPlan
	Parts         DeliveryExportParts
	Latest        *DeliveryExport
	Ready         *DeliveryExport
	Current       *DeliveryExport
	ExportRunning bool
}

// ExportBlockers are the checks that refuse an export.
func (e DeliveryEvaluation) ExportBlockers() []DeliveryCheck {
	out := []DeliveryCheck{}
	for _, c := range e.Checks {
		if c.BlocksExport() {
			out = append(out, c)
		}
	}
	return out
}

// EvaluateDelivery runs every rule of step 21 with no AI and builds the
// document and the export plan from the draft.
func EvaluateDelivery(in DeliveryCheckInput) DeliveryEvaluation {
	draft := in.Draft.Copy()
	checks := deliveryStepChecks(in)
	credits := BuildDeliveryCredits(in.Pinned.SoundMix, in.Pinned.Manifest, draft.ExtraCreditLines)
	checks = append(checks, deliveryLicenseChecks(in, credits)...)
	checks = append(checks, deliveryMetadataChecks(in, draft.Metadata, credits)...)
	cues, srtChecks := deliveryCaptionChecks(in, draft)
	checks = append(checks, srtChecks...)
	checks = append(checks, deliveryThumbnailChecks(in, draft.Thumbnail)...)
	plan, missing := buildDeliveryPlan(in, draft, cues, credits)
	if len(missing) > 0 {
		checks = append(checks, DeliveryCheck{Code: DLSourceMissing, Level: DLLevelError,
			Text: fmt.Sprintf("Tài liệu chốt thiếu %s; không dựng được gói bàn giao.", strings.Join(missing, fqJoin))})
	}
	parts := deliveryParts(in, draft, plan)
	ev := DeliveryEvaluation{Cues: cues, Plan: plan, Parts: parts}
	checks = append(checks, deliveryExportChecks(in, &ev)...)
	checks = append(checks, deliveryWarnings(in, draft, cues)...)
	ev.Checks = checks
	ev.Doc = buildDeliveryDoc(in, draft, credits, cues, ev.Current)
	return ev
}

// --- the rules of the step ---------------------------------------------------------------------

// deliveryStepChecks reports a closed gate, a newer locked final-qc, changed
// project settings, a newer locked script and an unsupported language.
func deliveryStepChecks(in DeliveryCheckInput) []DeliveryCheck {
	out := []DeliveryCheck{}
	if !in.Gate.Open {
		out = append(out, DeliveryCheck{Code: DLGate, Level: DLLevelError, FixStep: dlStep(20), Text: DeliveryGateText(in.Gate.Reason)})
	}
	if m, n := in.LatestFinalQC, in.Refs.FinalQC; m > n {
		out = append(out, DeliveryCheck{Code: DLInputStale, Level: DLLevelError,
			Text: fmt.Sprintf("final-qc.json đã chốt v%d, bàn giao đang dùng v%d. Bấm “Dùng v%d”.", m, n, m)})
	}
	if in.CurrentSpec.Hash() != in.Refs.PlatformSpec {
		field, a, b := specChange(in.Pinned.FinalQC.PlatformSpec, in.CurrentSpec)
		out = append(out, DeliveryCheck{Code: DLSpecStale, Level: DLLevelError, FixStep: dlStep(20),
			Text: fmt.Sprintf("Cài đặt dự án đã đổi sau QC (%s: %s → %s). Video cuối không còn đúng thông số; QC lại ở bước 20.", field, a, b)})
	}
	if m, k := in.LatestScript, in.Refs.Script; m > k {
		out = append(out, DeliveryCheck{Code: DLChain, Level: DLLevelError, FixStep: dlStep(13),
			Text: fmt.Sprintf("Kịch bản đã chốt v%d, video cuối dựng theo v%d. Mở bước 13 và chốt lại tới bước 20.", m, k)})
	}
	if _, ok := DeliveryCaptionLanguage(in.Refs.ContentLanguage); !ok {
		out = append(out, DeliveryCheck{Code: DLLanguage, Level: DLLevelError,
			Text: fmt.Sprintf("Ngôn ngữ dự án “%s” chưa có mã phụ đề; chỉ hỗ trợ vi, en.", in.Refs.ContentLanguage)})
	}
	return out
}

// DeliveryExpiredLicenses lists the audio licences that miss a reference or a
// source or expired before today (licence time zone) at now.
func DeliveryExpiredLicenses(licenses []DeliveryAudioLicense, now time.Time) []DeliveryCheck {
	today := licenseToday(now)
	out := []DeliveryCheck{}
	for _, l := range licenses {
		switch {
		case strings.TrimSpace(l.LicenseRef) == "" || strings.TrimSpace(l.LicenseSource) == "":
			out = append(out, DeliveryCheck{Code: DLLicense, Level: DLLevelError, TrackID: l.TrackID, FixStep: dlStep(19),
				Text: fmt.Sprintf("%s · thiếu mã hoặc nguồn giấy phép.", l.TrackID)})
		case l.ExpiresOn != nil && *l.ExpiresOn != "" && *l.ExpiresOn < today:
			out = append(out, DeliveryCheck{Code: DLLicense, Level: DLLevelError, TrackID: l.TrackID, FixStep: dlStep(19),
				Text: fmt.Sprintf("%s · giấy phép %s đã hết hạn %s; không xuất hay đăng được. Thay track ở bước 19 rồi QC lại.",
					l.TrackID, l.LicenseRef, viDate(*l.ExpiresOn))})
		}
	}
	return out
}

// deliveryLicenseChecks checks every audio licence as of today and warns of
// one that expires within the warning window.
func deliveryLicenseChecks(in DeliveryCheckInput, c DeliveryCredits) []DeliveryCheck {
	out := DeliveryExpiredLicenses(c.AudioLicenses, in.Now)
	today := licenseToday(in.Now)
	soon := in.Now.In(licenseZone).AddDate(0, 0, in.Limits.LicenseWarnDays).Format(audioDateLayout)
	for _, l := range c.AudioLicenses {
		if l.ExpiresOn == nil || *l.ExpiresOn == "" || *l.ExpiresOn < today || *l.ExpiresOn > soon {
			continue
		}
		out = append(out, DeliveryCheck{Code: DLLicenseSoon, Level: DLLevelWarn, TrackID: l.TrackID,
			Text: fmt.Sprintf("%s · giấy phép %s hết hạn %s; đăng sau ngày này sẽ bị chặn.", l.TrackID, l.LicenseRef, viDate(*l.ExpiresOn))})
	}
	return out
}

// deliveryMetadataChecks checks the title, the final description (with the
// credits when appended), the tags, the approval and the attributions.
func deliveryMetadataChecks(in DeliveryCheckInput, m DeliveryMetadata, c DeliveryCredits) []DeliveryCheck {
	l := in.Limits
	out := []DeliveryCheck{}
	add := func(code, level, text string) {
		out = append(out, DeliveryCheck{Code: code, Level: level, Text: text})
	}
	title := strings.TrimSpace(m.Title)
	switch k := len([]rune(title)); {
	case k == 0:
		add(DLMetaTitle, DLLevelError, "Tiêu đề trống.")
	case k > l.TitleMaxChars:
		add(DLMetaTitle, DLLevelError, fmt.Sprintf("Tiêu đề %d ký tự, tối đa %d.", k, l.TitleMaxChars))
	}
	if strings.ContainsAny(title, "<>") {
		add(DLMetaTitle, DLLevelError, "Tiêu đề chứa ký tự < hoặc >; YouTube không nhận.")
	}
	desc := DeliveryDescriptionFinal(m, c)
	k := len([]rune(desc))
	if k > l.DescriptionMaxChars {
		add(DLMetaDesc, DLLevelError, fmt.Sprintf("Mô tả (kèm credits) %s ký tự, tối đa %s.", viCount(k), viCount(l.DescriptionMaxChars)))
	} else if float64(k) > 0.9*float64(l.DescriptionMaxChars) {
		add(DLMetaDescLong, DLLevelWarn, fmt.Sprintf("Mô tả %s/%s ký tự; gần giới hạn.", viCount(k), viCount(l.DescriptionMaxChars)))
	}
	if strings.ContainsAny(desc, "<>") {
		add(DLMetaDesc, DLLevelError, "Mô tả chứa ký tự < hoặc >; YouTube không nhận.")
	}
	total := 0
	for i, t := range m.Tags {
		switch {
		case strings.TrimSpace(t) == "":
			add(DLMetaTags, DLLevelError, fmt.Sprintf("Tag thứ %d trống.", i+1))
		case strings.Contains(t, ","):
			add(DLMetaTags, DLLevelError, fmt.Sprintf("Tag “%s” chứa dấu phẩy.", t))
		}
		total += len([]rune(t))
	}
	if total > l.TagsMaxChars {
		add(DLMetaTags, DLLevelError, fmt.Sprintf("Tổng tag %d ký tự, tối đa %d.", total, l.TagsMaxChars))
	}
	if m.Approval == nil || m.Approval.MetadataHash != m.Hash() {
		add(DLMetaNotApproved, DLLevelPending, "Metadata chưa duyệt. Đọc lại tiêu đề, mô tả, tag rồi bấm “Duyệt metadata”.")
	}
	if !m.AppendCredits {
		for _, a := range c.AudioLicenses {
			text := strings.TrimSpace(a.AttributionText)
			if a.RequiresAttribution && text != "" && !strings.Contains(desc, text) {
				out = append(out, DeliveryCheck{Code: DLCreditsDesc, Level: DLLevelError, TrackID: a.TrackID,
					Text: fmt.Sprintf("%s cần ghi công trong mô tả: “%s”. Bật “Thêm credits vào mô tả” hoặc chép câu này vào mô tả.", a.TrackID, text)})
			}
		}
	}
	return out
}

// DeliveryMetadataErrors are the metadata checks that refuse an approval.
func DeliveryMetadataErrors(checks []DeliveryCheck) []DeliveryCheck {
	out := []DeliveryCheck{}
	for _, c := range checks {
		if (c.Code == DLMetaTitle || c.Code == DLMetaDesc || c.Code == DLMetaTags) && c.Level == DLLevelError {
			out = append(out, c)
		}
	}
	return out
}

// --- the captions ------------------------------------------------------------------------------

// deliveryCaptionChecks builds the cues of the pinned narration with the
// pinned script's text (or the Creator's) and checks them.
func deliveryCaptionChecks(in DeliveryCheckInput, d DeliveryDraft) ([]DeliveryCue, []DeliveryCheck) {
	out := []DeliveryCheck{}
	nar := in.Pinned.Manifest.Narration
	if len(nar.Lines) == 0 {
		return []DeliveryCue{}, append(out, DeliveryCheck{Code: DLSRTEmpty, Level: DLLevelError, FixStep: dlStep(18),
			Text: fmt.Sprintf("Lời dẫn của edit-manifest v%d không có câu nào; không tạo được phụ đề.", in.Refs.EditManifest)})
	}
	texts := map[string]string{}
	if in.Script != nil {
		for _, k := range in.Script.BeatKeys() {
			for _, l := range in.Script.Lines[k] {
				texts[l.ID] = oneLine(l.Text)
			}
		}
	} else {
		reason := fmt.Sprintf("chưa có kịch bản chốt v%d để lấy chữ phụ đề", in.Refs.Script)
		if in.ScriptErr != nil {
			reason = fmt.Sprintf("không đọc được kịch bản chốt v%d: %v", in.Refs.Script, in.ScriptErr)
		}
		out = append(out, DeliveryCheck{Code: DLSRTText, Level: DLLevelError, Text: "Phụ đề: " + reason + "."})
	}
	lines := append([]EditNarrationLine{}, nar.Lines...)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].StartSeconds < lines[j].StartSeconds })
	duration := in.Pinned.DurationSeconds()
	cues := []DeliveryCue{}
	var prev *EditNarrationLine
	for i := range lines {
		l := lines[i]
		text, edited := d.CaptionEdits[l.LineID]
		if !edited {
			text = texts[l.LineID]
		}
		if strings.TrimSpace(text) == "" && in.Script != nil {
			out = append(out, DeliveryCheck{Code: DLSRTText, Level: DLLevelError, LineID: l.LineID,
				Text: fmt.Sprintf("Câu %s không có trong kịch bản v%d.", l.LineID, in.Refs.Script)})
		}
		start, end := round3(l.StartSeconds), round3(l.EndSeconds())
		if !(end > start) || start < 0 || end > duration+fqSlop {
			out = append(out, DeliveryCheck{Code: DLSRTRange, Level: DLLevelError, LineID: l.LineID, FixStep: dlStep(18),
				Text: fmt.Sprintf("Phụ đề %s (%s–%s) nằm ngoài video (%s s).", l.LineID, viSec(start), viSec(end), viSec(duration))})
		}
		if prev != nil && l.StartSeconds < prev.EndSeconds()-fqSlop {
			out = append(out, DeliveryCheck{Code: DLSRTOverlap, Level: DLLevelError, LineID: l.LineID, FixStep: dlStep(18),
				Text: fmt.Sprintf("Phụ đề %s (%s–%s) chồng %s (bắt đầu %s) %s s; hai câu đọc chồng nhau. Sửa thời điểm câu ở bước 18.",
					prev.LineID, viSec(prev.StartSeconds), viSec(prev.EndSeconds()), l.LineID, viSec(l.StartSeconds),
					viSec(prev.EndSeconds()-l.StartSeconds))})
		}
		prev = &lines[i]
		if strings.TrimSpace(text) == "" {
			continue
		}
		cues = append(cues, lineCues(l, text, edited, in.Limits.SRTLineChars)...)
	}
	for i := range cues {
		cues[i].Index = i + 1
	}
	return cues, out
}

// lineCues cuts one line into cues of at most two lines each, the time split
// in proportion to the characters of each piece.
func lineCues(l EditNarrationLine, text string, edited bool, width int) []DeliveryCue {
	pieces := splitCueText(oneLine(text), width)
	total := 0
	for _, p := range pieces {
		total += len([]rune(p))
	}
	out := make([]DeliveryCue, 0, len(pieces))
	done := 0
	for _, p := range pieces {
		start := l.StartSeconds + l.DurationSeconds*float64(done)/float64(total)
		done += len([]rune(p))
		end := l.StartSeconds + l.DurationSeconds*float64(done)/float64(total)
		out = append(out, DeliveryCue{LineID: l.LineID, StartSeconds: round3(start), EndSeconds: round3(end), Text: deliveryCueText(p, width), Edited: edited})
	}
	return out
}

// deliveryThumbnailChecks checks the thumbnail choice is inside the video or the project.
func deliveryThumbnailChecks(in DeliveryCheckInput, t DeliveryThumbnailChoice) []DeliveryCheck {
	duration := in.Pinned.DurationSeconds()
	switch t.Kind {
	case ThumbnailFrame:
		if t.AtSeconds == nil || *t.AtSeconds < 0 || *t.AtSeconds >= duration {
			at := "—"
			if t.AtSeconds != nil {
				at = viSec(*t.AtSeconds)
			}
			return []DeliveryCheck{{Code: DLThumb, Level: DLLevelError, Text: fmt.Sprintf("Khung thumbnail %s s nằm ngoài video (%s s).", at, viSec(duration))}}
		}
	case ThumbnailUpload:
		if _, ok := deliveryUploadPath(in.ProjectID, t.Path); !ok {
			return []DeliveryCheck{{Code: DLThumb, Level: DLLevelError, Text: "Ảnh thumbnail không thuộc dự án."}}
		}
	default:
		return []DeliveryCheck{{Code: DLThumb, Level: DLLevelError, Text: "Chưa chọn thumbnail."}}
	}
	return nil
}

// --- the plan ----------------------------------------------------------------------------------

// buildDeliveryPlan is the export plan of the draft (without its output
// folder) and the source fields the pinned documents lack.
func buildDeliveryPlan(in DeliveryCheckInput, d DeliveryDraft, cues []DeliveryCue, credits DeliveryCredits) (DeliveryExportPlan, []string) {
	p := in.Pinned
	shared := func(rel string) string { return SharedPath(in.ProjectID, rel) }
	missing := []string{}
	plan := DeliveryExportPlan{Output: DeliveryExportOutput{Zip: d.Zip}, Copies: []DeliveryCopy{}, Texts: []DeliveryText{}}
	if p.FinalQC.VideoPath == "" {
		missing = append(missing, "video_path của final-qc")
	} else {
		plan.Master = DeliveryCopy{From: shared(p.FinalQC.VideoPath), To: DeliveryMasterName}
	}
	l := in.Limits
	plan.Thumbnail = DeliveryThumbnailPlan{Kind: d.Thumbnail.Kind, Width: l.ThumbnailWidth, Height: l.ThumbnailHeight, MaxBytes: l.ThumbnailMaxBytes, ToDir: dlPathPublishing}
	switch d.Thumbnail.Kind {
	case ThumbnailFrame:
		plan.Thumbnail.AtSeconds = d.Thumbnail.AtSeconds
	case ThumbnailUpload:
		plan.Thumbnail.From = shared(d.Thumbnail.Path)
	}
	add := func(from, to string) { plan.Copies = append(plan.Copies, DeliveryCopy{From: from, To: to}) }

	if dir := p.Manifest.EditProjectPath; dir == "" {
		missing = append(missing, "edit_project_path của edit-manifest")
	} else {
		add(shared(strings.TrimSuffix(dir, "/")+"/timeline.json"), dlPathEditProject+"timeline.json")
	}
	seen := map[string]bool{}
	for _, c := range p.Manifest.Timeline.Clips {
		if c.RenderPath == "" {
			missing = append(missing, "render_path của "+c.ShotID)
			continue
		}
		if to := dlPathEditProject + "shots/" + path.Base(c.RenderPath); !seen[to] {
			seen[to] = true
			add(shared(c.RenderPath), to)
		}
	}
	s := p.SoundMix
	switch {
	case s.FinalMixPath == "":
		missing = append(missing, "final_mix_path của sound-mix")
	default:
		add(shared(s.FinalMixPath), dlPathAudio+"final-mix.wav")
	}
	if s.Mix == nil || s.Mix.Stems.Voiceover == "" || s.Mix.Stems.Bed == "" || s.Mix.MixProjectPath == "" {
		missing = append(missing, "mix.stems và mix.mix_project_path của sound-mix")
	} else {
		add(shared(s.Mix.Stems.Voiceover), dlPathAudio+"stems/voiceover.wav")
		add(shared(s.Mix.Stems.Bed), dlPathAudio+"stems/bed.wav")
		add(shared(strings.TrimSuffix(s.Mix.MixProjectPath, "/")+"/mix.json"), dlPathAudio+"mix-project/mix.json")
	}
	tracks := append([]SoundTrack{}, s.AudioTracks...)
	sort.SliceStable(tracks, func(i, j int) bool { return tracks[i].TrackID < tracks[j].TrackID })
	for _, t := range tracks {
		if !t.FromLibrary() {
			continue
		}
		if t.Source.FilePath == "" || t.Source.AssetID == "" {
			missing = append(missing, "file kho của "+t.TrackID)
			continue
		}
		to := dlPathAudio + "library/" + t.Source.AssetID + path.Ext(t.Source.FilePath)
		if !seen[to] {
			seen[to] = true
			add(path.Join(SharedRoot, t.Source.FilePath), to)
		}
	}
	assets := append([]ProductionAsset{}, p.AssetProduction.Assets...)
	sort.SliceStable(assets, func(i, j int) bool { return assets[i].AssetID < assets[j].AssetID })
	for _, a := range assets {
		if a.FilePath == "" {
			missing = append(missing, "file_path của "+a.AssetID)
			continue
		}
		add(shared(a.FilePath), dlPathAssets+a.AssetID+path.Ext(a.FilePath))
		if a.PreviewPath != "" {
			add(shared(a.PreviewPath), dlPathAssets+a.AssetID+path.Ext(a.PreviewPath))
		}
	}

	if lang, ok := DeliveryCaptionLanguage(in.Refs.ContentLanguage); ok {
		plan.Texts = append(plan.Texts, DeliveryText{To: dlPathSRTDir + lang + ".srt", Content: RenderSRT(cues)})
	}
	plan.Texts = append(plan.Texts,
		DeliveryText{To: dlPathDescription, Content: deliveryVideoDescription(d.Metadata, credits)},
		DeliveryText{To: dlPathCredits, Content: deliveryCreditsMarkdown(credits)},
		DeliveryText{To: dlPathLicenses, Content: deliveryLicensesJSON(s)})
	if in.Script != nil {
		plan.Texts = append(plan.Texts, DeliveryText{To: dlPathScriptFinal, Content: DeliveryScriptFinal(*in.Script)})
	}
	plan.Texts = append(plan.Texts, DeliveryText{To: dlPathFinalQCReport, Content: FinalQCReport(p.FinalQC)})
	return plan, uniqueStrings(missing)
}

// deliveryParts hashes the parts of the plan export_hash is made of.
func deliveryParts(in DeliveryCheckInput, d DeliveryDraft, plan DeliveryExportPlan) DeliveryExportParts {
	text := func(to string) string {
		for _, t := range plan.Texts {
			if t.To == to {
				return t.Content
			}
		}
		return ""
	}
	srt := ""
	for _, t := range plan.Texts {
		if strings.HasPrefix(t.To, dlPathSRTDir) {
			srt = t.To + "\n" + t.Content
		}
	}
	selected := []string{}
	for _, p := range DeliveryPlatforms {
		if d.PlatformOutputs[p.OutputID] {
			selected = append(selected, p.OutputID)
		}
	}
	return DeliveryExportParts{
		FinalQC:  hashJSON([]any{in.Refs, plan.Master, plan.Copies, text(dlPathScriptFinal), text(dlPathFinalQCReport)}),
		Metadata: hashText(text(dlPathDescription)),
		Credits:  hashJSON([]string{text(dlPathCredits), text(dlPathLicenses)}),
		Captions: hashText(srt),
		Thumbnail: hashJSON(struct {
			Plan     DeliveryThumbnailPlan `json:"plan"`
			ChosenAt *time.Time            `json:"chosen_at"`
		}{plan.Thumbnail, d.Thumbnail.ChosenAt}),
		Outputs: hashJSON(struct {
			Selected []string `json:"selected"`
			Zip      bool     `json:"zip"`
		}{selected, d.Zip}),
	}
}

// --- the exports -------------------------------------------------------------------------------

// deliveryExportChecks reads where the version's exports stand and checks the
// newest ready one against the plan it was made from.
func deliveryExportChecks(in DeliveryCheckInput, ev *DeliveryEvaluation) []DeliveryCheck {
	out := []DeliveryCheck{}
	for i := range in.Exports {
		e := &in.Exports[i]
		if e.Status == BuildCancelled {
			continue
		}
		if e.Running(in.Now, in.Timeout) {
			ev.ExportRunning = true
		}
		if ev.Latest == nil {
			ev.Latest = e
		}
		if e.Status == BuildReady && ev.Ready == nil {
			ev.Ready = e
		}
	}
	if l := ev.Latest; l != nil {
		switch {
		case l.Status == BuildFailed:
			out = append(out, DeliveryCheck{Code: DLExportFailed, Level: DLLevelError,
				Text: fmt.Sprintf("Lượt xuất #%d lỗi: %s. Bấm “Xuất lại gói”.", l.ExportNo, strings.TrimSuffix(l.Error, "."))})
		case l.TimedOut(in.Now, in.Timeout):
			out = append(out, DeliveryCheck{Code: DLExportFailed, Level: DLLevelError,
				Text: fmt.Sprintf("Lượt xuất #%d lỗi: %s. Bấm “Xuất lại gói”.", l.ExportNo, DeliveryExportTimeoutMessage(in.Timeout))})
		}
	}
	r := ev.Ready
	if r == nil {
		text := "Chưa xuất gói. Bấm “Xuất gói”."
		if ev.ExportRunning {
			text = fmt.Sprintf("Đang xuất gói (lượt #%d).", ev.Latest.ExportNo)
		}
		return append(out, DeliveryCheck{Code: DLNoExport, Level: DLLevelPending, Text: text})
	}
	if r.ExportHash != ev.Parts.Hash() {
		parts := changedParts(r.Parts, ev.Parts)
		if len(parts) == 0 {
			parts = []string{"final-qc"}
		}
		out = append(out, DeliveryCheck{Code: DLExportStale, Level: DLLevelError,
			Text: fmt.Sprintf("Gói #%d xuất từ dữ liệu cũ (%s đã đổi). Bấm “Xuất lại gói”.", r.ExportNo, strings.Join(parts, fqJoin))})
	} else {
		ev.Current = r
	}
	return append(out, deliveryResultChecks(in, r)...)
}

// deliveryResultChecks checks a ready export's files against its own plan.
func deliveryResultChecks(in DeliveryCheckInput, e *DeliveryExport) []DeliveryCheck {
	out := []DeliveryCheck{}
	res := e.Result
	if res == nil {
		return append(out, DeliveryCheck{Code: DLExportMissing, Level: DLLevelError,
			Text: fmt.Sprintf("Lượt xuất #%d không có kết quả; gói chưa đầy đủ. Xuất lại.", e.ExportNo)})
	}
	files := map[string]DeliveryResultFile{}
	for _, f := range res.Files {
		files[strings.TrimPrefix(f.Path, res.Dir+"/")] = f
	}
	want := []string{e.Plan.Master.To}
	for _, c := range e.Plan.Copies {
		want = append(want, c.To)
	}
	for _, t := range e.Plan.Texts {
		want = append(want, t.To)
	}
	if res.Thumbnail != nil {
		want = append(want, strings.TrimPrefix(res.Thumbnail.Path, res.Dir+"/"))
	} else {
		want = append(want, dlPathPublishing+"/thumbnail.png")
	}
	bad := []string{}
	for _, w := range want {
		f, ok := files[w]
		if !ok || !sha256Hex.MatchString(f.SHA256) || f.SizeBytes <= 0 {
			bad = append(bad, w)
		}
	}
	if e.Plan.Output.Zip && (res.Zip == nil || !sha256Hex.MatchString(res.Zip.SHA256) || res.Zip.SizeBytes <= 0) {
		bad = append(bad, DeliveryZipName(in.ProjectID, e.Version))
	}
	if len(bad) > 0 {
		out = append(out, DeliveryCheck{Code: DLExportMissing, Level: DLLevelError,
			Text: fmt.Sprintf("Lượt xuất #%d thiếu %s; gói chưa đầy đủ. Xuất lại.", e.ExportNo, strings.Join(bad, fqJoin))})
	}
	switch {
	case !res.Verified:
		out = append(out, DeliveryCheck{Code: DLChecksum, Level: DLLevelError,
			Text: fmt.Sprintf("Băm đọc lại không khớp ở %s; file có thể hỏng khi ghi. Xuất lại.", res.Dir)})
	case strings.TrimPrefix(res.ChecksumsPath, res.Dir+"/") != DeliveryChecksumsName:
		out = append(out, DeliveryCheck{Code: DLChecksum, Level: DLLevelError,
			Text: fmt.Sprintf("checksums.sha256 thiếu %s.", strings.Join(want, fqJoin))})
	}
	if m, ok := files[DeliveryMasterName]; ok && (res.SourceSHA256 == "" || m.SHA256 != res.SourceSHA256) {
		out = append(out, DeliveryCheck{Code: DLMasterIdentical, Level: DLLevelError,
			Text: fmt.Sprintf("final-video.mp4 khác byte với video đã qua QC (%s); không phát hành bản chưa QC. Xuất lại.", in.Pinned.FinalQC.VideoPath)})
	}
	l := in.Limits
	if t := res.Thumbnail; t == nil || t.Width != l.ThumbnailWidth || t.Height != l.ThumbnailHeight || t.SizeBytes > l.ThumbnailMaxBytes {
		w, h, s := 0, 0, int64(0)
		if t != nil {
			w, h, s = t.Width, t.Height, t.SizeBytes
		}
		out = append(out, DeliveryCheck{Code: DLThumbSize, Level: DLLevelError,
			Text: fmt.Sprintf("Thumbnail %d×%d, %s; cần %d×%d, tối đa %s.", w, h, viBytes(s), l.ThumbnailWidth, l.ThumbnailHeight, viBytes(l.ThumbnailMaxBytes))})
	}
	return out
}

// viBytes writes a size in KB or MB with a decimal comma.
func viBytes(n int64) string {
	if n >= 1<<20 {
		return viNum(float64(n)/(1<<20)) + " MB"
	}
	return viNum(float64(n)/1024) + " KB"
}

// --- warnings ----------------------------------------------------------------------------------

func deliveryWarnings(in DeliveryCheckInput, d DeliveryDraft, cues []DeliveryCue) []DeliveryCheck {
	out := []DeliveryCheck{}
	qc := in.Pinned.FinalQC
	if qc.Decision.Overridden() {
		out = append(out, deliveryQCOverrideWarning(qc))
	}
	if qc.Decision.Gate == FQGatePassWithNotes {
		text := "QC cuối đạt kèm ghi chú."
		if ids := acceptedIssueIDs(qc); len(ids) > 0 {
			text = fmt.Sprintf("QC cuối đạt kèm ghi chú: %s. Ghi chú đi vào Release status.", strings.Join(ids, fqJoin))
		}
		out = append(out, DeliveryCheck{Code: DLReleaseNotes, Level: DLLevelWarn, Text: text})
	}
	if len(d.CaptionEdits) > 0 {
		ids := make([]string, 0, len(d.CaptionEdits))
		for id := range d.CaptionEdits {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		out = append(out, DeliveryCheck{Code: DLSRTEdited, Level: DLLevelWarn,
			Text: fmt.Sprintf("%d câu phụ đề đã sửa chữ khác lời đọc: %s.", len(ids), strings.Join(ids, fqJoin))})
	}
	for _, c := range cues {
		chars := len([]rune(strings.ReplaceAll(c.Text, "\n", "")))
		if span := c.EndSeconds - c.StartSeconds; span > 0 {
			if cps := float64(chars) / span; cps > in.Limits.SRTMaxCPS+fqSlop {
				out = append(out, DeliveryCheck{Code: DLSRTCPS, Level: DLLevelWarn, LineID: c.LineID,
					Text: fmt.Sprintf("Phụ đề %s: %s ký tự/giây, khó đọc kịp (khuyến nghị ≤ %s).", c.LineID, viNum(cps), viNum(in.Limits.SRTMaxCPS))})
			}
		}
	}
	out = append(out, DeliveryCheck{Code: DLRightsNotCovered, Level: DLLevelWarn,
		Text: "Quyền sử dụng tài nguyên hình (sổ quyền) chưa được kiểm; gói chỉ có credits và giấy phép audio của bước 19."})
	if w := DeliveryPublishedWarning(in.Publications); w != nil {
		out = append(out, *w)
	}
	return out
}

// latestPublished is the newest published publication, nil when none.
func latestPublished(pubs []DeliveryPublication) *DeliveryPublication {
	var best *DeliveryPublication
	for i := range pubs {
		if pubs[i].Status == PublishPublished && (best == nil || pubs[i].PublishNo > best.PublishNo) {
			best = &pubs[i]
		}
	}
	return best
}

// DeliveryPublishedWarning is the DL-PUBLISHED warning of the video, nil when nothing was published.
func DeliveryPublishedWarning(pubs []DeliveryPublication) *DeliveryCheck {
	p := latestPublished(pubs)
	if p == nil {
		return nil
	}
	return &DeliveryCheck{Code: DLPublished, Level: DLLevelWarn,
		Text: fmt.Sprintf("Bản bàn giao v%d đã đăng: %s. Đăng lại sẽ tạo video mới trên kênh.", p.ManifestVersion, p.YoutubeVideoURL)}
}

// fqGateWords are the gates as the screen of step 20 names them.
var fqGateWords = map[string]string{FQGatePass: "Đạt", FQGatePassWithNotes: "Đạt kèm ghi chú", FQGateFail: "Không đạt", FQGateHold: "Chờ"}

// deliveryQCOverrideWarning says the final QC was locked against the
// machine's suggestion, naming the issues it left open.
func deliveryQCOverrideWarning(qc FinalQC) DeliveryCheck {
	text := fmt.Sprintf("QC cuối do Creator chốt “%s”, khác đề xuất của máy (“%s”).", fqGateWords[qc.Decision.Gate], fqGateWords[qc.Decision.MachineGate])
	open := []string{}
	for _, is := range qc.Issues {
		if is.Status == FQIssueOpen {
			open = append(open, is.IssueID)
		}
	}
	if len(open) > 0 {
		text += fmt.Sprintf(" Lỗi còn mở: %s.", strings.Join(open, fqJoin))
	}
	return DeliveryCheck{Code: DLQCOverridden, Level: DLLevelWarn, Text: text}
}

func acceptedIssueIDs(qc FinalQC) []string {
	out := []string{}
	for _, is := range qc.Issues {
		if is.Status == FQIssueAccepted {
			out = append(out, is.IssueID)
		}
	}
	return out
}

// --- the document ------------------------------------------------------------------------------

// buildDeliveryDoc builds the document of the draft; its paths, hashes and
// package come from the current export (empty when there is none).
func buildDeliveryDoc(in DeliveryCheckInput, d DeliveryDraft, credits DeliveryCredits, cues []DeliveryCue, current *DeliveryExport) DeliveryManifest {
	p := in.Pinned
	qc := p.FinalQC
	spec := qc.PlatformSpec
	lang, _ := DeliveryCaptionLanguage(in.Refs.ContentLanguage)
	edited := make([]string, 0, len(d.CaptionEdits))
	for id := range d.CaptionEdits {
		edited = append(edited, id)
	}
	sort.Strings(edited)
	accepted := []DeliveryAcceptedIssue{}
	for _, is := range qc.Issues {
		if is.Status == FQIssueAccepted {
			accepted = append(accepted, DeliveryAcceptedIssue{IssueID: is.IssueID, Severity: is.Severity, Issue: is.Issue, Note: is.Note})
		}
	}
	thumbSrc := DeliverySource{Kind: d.Thumbnail.Kind}
	if d.Thumbnail.Kind == ThumbnailFrame {
		thumbSrc.AtSeconds, thumbSrc.ShotID = d.Thumbnail.AtSeconds, d.Thumbnail.ShotID
	} else {
		thumbSrc.Path, thumbSrc.ChosenAt = d.Thumbnail.Path, d.Thumbnail.ChosenAt
	}
	var editedTexts map[string]string
	if len(d.CaptionEdits) > 0 {
		editedTexts = d.CaptionEdits
	}
	doc := DeliveryManifest{SchemaVersion: DeliverySchemaVersion, ProjectID: in.ProjectID, DocumentID: DeliveryDocumentID(in.Version),
		Status: DeliveryInProgress, Version: in.Version, SourceVersions: in.Refs, Metadata: d.Metadata, Credits: credits, Files: []DeliveryPackageFile{},
		FinalMaster: DeliveryMaster{DeliveryFile: DeliveryFile{Source: DeliverySource{Kind: "final_qc", FinalQCVersion: in.Refs.FinalQC, Path: qc.VideoPath}},
			Container: spec.Container, VideoCodec: spec.VideoCodec, Width: spec.Width, Height: spec.Height, FPS: spec.FPS, AudioCodec: spec.AudioCodec,
			AudioSampleRate: spec.AudioSampleRate, DurationSeconds: p.DurationSeconds()},
		Captions: []DeliveryCaption{{Language: lang, Format: "srt", CueCount: len(cues),
			DeliveryFile: DeliveryFile{Source: DeliverySource{Kind: "narration", EditManifestVersion: in.Refs.EditManifest, ScriptVersion: in.Refs.Script,
				EditedLineIDs: &edited, EditedTexts: editedTexts}}}},
		Publishing: DeliveryPublishing{Thumbnail: DeliveryThumbnail{DeliveryFile: DeliveryFile{Source: thumbSrc}},
			VideoDescription: DeliveryFile{Source: DeliverySource{Kind: "metadata"}}, Credits: DeliveryFile{Source: DeliverySource{Kind: "credits"}}},
		Archive: DeliveryArchive{
			EditProject:   DeliveryFolder{Source: DeliverySource{Kind: "edit_manifest", EditManifestVersion: in.Refs.EditManifest, Path: p.Manifest.EditProjectPath}},
			Audio:         DeliveryFolder{Source: DeliverySource{Kind: "sound_mix", SoundMixVersion: in.Refs.SoundMix}},
			Assets:        DeliveryFolder{Source: DeliverySource{Kind: "asset_production", AssetProductionVersion: in.Refs.AssetProduction}},
			ScriptFinal:   DeliveryFile{Source: DeliverySource{Kind: "script", ScriptVersion: in.Refs.Script}},
			FinalQCReport: DeliveryFile{Source: DeliverySource{Kind: "final_qc", FinalQCVersion: in.Refs.FinalQC}}},
		ReleaseStatus: DeliveryReleaseStatus{Status: DeliveryReleasePending, Text: deliveryReleaseTextOf(qc.Decision.Gate, accepted, false),
			FinalQCVersion: in.Refs.FinalQC, FinalQCGate: qc.Decision.Gate, AcceptedIssues: accepted},
	}
	for _, pl := range DeliveryPlatforms {
		doc.PlatformOutputs = append(doc.PlatformOutputs, DeliveryPlatformOutput{OutputID: pl.OutputID, Platform: pl.Platform, Transform: pl.Transform,
			Selected: d.PlatformOutputs[pl.OutputID]})
	}
	if current != nil && current.Result != nil {
		fillDeliveryFiles(&doc, current, lang)
	}
	return doc
}

// fillDeliveryFiles writes the paths, hashes and sizes of export e into the document.
func fillDeliveryFiles(doc *DeliveryManifest, e *DeliveryExport, lang string) {
	res := e.Result
	dir := res.Dir + "/"
	files := map[string]DeliveryResultFile{}
	for _, f := range res.Files {
		files[strings.TrimPrefix(f.Path, dir)] = f
	}
	file := func(df *DeliveryFile, rel string) {
		if f, ok := files[rel]; ok {
			df.Path, df.SHA256, df.SizeBytes = f.Path, f.SHA256, f.SizeBytes
		}
	}
	file(&doc.FinalMaster.DeliveryFile, DeliveryMasterName)
	file(&doc.Captions[0].DeliveryFile, dlPathSRTDir+lang+".srt")
	if t := res.Thumbnail; t != nil {
		file(&doc.Publishing.Thumbnail.DeliveryFile, strings.TrimPrefix(t.Path, dir))
		doc.Publishing.Thumbnail.Width, doc.Publishing.Thumbnail.Height, doc.Publishing.Thumbnail.Format = t.Width, t.Height, t.Format
	}
	file(&doc.Publishing.VideoDescription, dlPathDescription)
	file(&doc.Publishing.Credits, dlPathCredits)
	file(&doc.Archive.ScriptFinal, dlPathScriptFinal)
	file(&doc.Archive.FinalQCReport, dlPathFinalQCReport)
	folder := func(f *DeliveryFolder, prefix string) {
		f.Path = dir + prefix
		for rel, x := range files {
			if strings.HasPrefix(rel, prefix) {
				f.FileCount++
				f.SizeBytes += x.SizeBytes
			}
		}
	}
	folder(&doc.Archive.EditProject, dlPathEditProject)
	folder(&doc.Archive.Audio, dlPathAudio)
	folder(&doc.Archive.Assets, dlPathAssets)
	for i := range doc.PlatformOutputs {
		o := &doc.PlatformOutputs[i]
		o.Path, o.SHA256, o.SizeBytes = doc.FinalMaster.Path, doc.FinalMaster.SHA256, doc.FinalMaster.SizeBytes
	}
	pkg := &DeliveryPackage{ExportNo: e.ExportNo, Dir: res.Dir, ChecksumsPath: res.ChecksumsPath, Verified: res.Verified, ExportHash: e.ExportHash}
	if e.FinishedAt != nil {
		pkg.ExportedAt = *e.FinishedAt
	}
	if z := res.Zip; z != nil {
		pkg.ZipPath, pkg.ZipSHA256, pkg.ZipSizeBytes = z.Path, z.SHA256, z.SizeBytes
	}
	checksums := strings.TrimPrefix(res.ChecksumsPath, dir)
	rels := make([]string, 0, len(files))
	for rel := range files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		f := files[rel]
		if rel == checksums {
			pkg.ChecksumsSHA256 = f.SHA256
			continue
		}
		if res.Zip != nil && f.Path == res.Zip.Path {
			continue
		}
		doc.Files = append(doc.Files, DeliveryPackageFile{Path: rel, SHA256: f.SHA256, SizeBytes: f.SizeBytes, Role: deliveryRole(rel, lang)})
		pkg.TotalSizeBytes += f.SizeBytes
	}
	pkg.FileCount = len(doc.Files)
	doc.Package = pkg
}

// deliveryRole names what a file of the package is.
func deliveryRole(rel, lang string) string {
	switch {
	case rel == DeliveryMasterName:
		return "final_master"
	case rel == dlPathSRTDir+lang+".srt":
		return "caption"
	case strings.HasPrefix(rel, dlPathPublishing+"/thumbnail."):
		return "thumbnail"
	case rel == dlPathDescription:
		return "video_description"
	case rel == dlPathCredits:
		return "credits"
	case rel == dlPathScriptFinal:
		return "script_final"
	case rel == dlPathFinalQCReport:
		return "final_qc_report"
	case strings.HasPrefix(rel, dlPathEditProject):
		return "edit_project"
	case strings.HasPrefix(rel, dlPathAudio):
		return "audio"
	case strings.HasPrefix(rel, dlPathAssets):
		return "assets"
	}
	return "other"
}

// --- counts and lock ---------------------------------------------------------------------------

// DeliveryCounts counts the errors, pending items and warnings among checks.
func DeliveryCounts(checks []DeliveryCheck) (errs, pending, warnings int) {
	for _, c := range checks {
		switch c.Level {
		case DLLevelError:
			errs++
		case DLLevelPending:
			pending++
		default:
			warnings++
		}
	}
	return
}

// DeliveryLockState is what decides whether the draft can be locked.
// Previous is the latest locked document, nil when none.
type DeliveryLockState struct {
	Doc           *DeliveryManifest
	Checks        []DeliveryCheck
	ExportRunning bool
	HasCurrent    bool
	Previous      *DeliveryManifest
}

// DeliveryLockBlockers lists every reason the draft cannot be locked; empty
// means it can. The second value is true when the only reason is that
// nothing changed since the previous lock.
func DeliveryLockBlockers(s DeliveryLockState) ([]string, bool) {
	out := []string{}
	if s.Doc == nil {
		return append(out, "Chưa có bản nháp delivery-manifest."), false
	}
	errs, pending, _ := DeliveryCounts(s.Checks)
	if errs > 0 {
		out = append(out, fmt.Sprintf("Còn %s lỗi máy kiểm.", viCount(errs)))
	}
	for _, c := range s.Checks {
		if c.Level == DLLevelPending {
			out = append(out, c.Text)
		}
	}
	if s.ExportRunning {
		out = append(out, "Đang xuất gói.")
	}
	if !s.HasCurrent && errs == 0 && pending == 0 {
		out = append(out, "Chưa có gói xuất từ bản nháp hiện tại.")
	}
	if s.Previous != nil && SameDelivery(*s.Doc, *s.Previous) {
		out = append(out, fmt.Sprintf("Không có thay đổi so với v%d.", s.Previous.Version))
		return out, len(out) == 1
	}
	return out, false
}
