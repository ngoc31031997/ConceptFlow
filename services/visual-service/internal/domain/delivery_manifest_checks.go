package domain

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Codes of what keeps step 21 from exporting. Step 21 only publishes and
// delivers; it checks nothing that does not break the export or the upload.
// See ADR-0076.
const (
	DLGate          = "DL-GATE"
	DLLanguage      = "DL-LANGUAGE"
	DLSourceMissing = "DL-SOURCE-MISSING"
	DLMetaTitle     = "DL-META-TITLE"
	DLMetaDesc      = "DL-META-DESC"
	DLMetaTags      = "DL-META-TAGS"
)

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

// DeliveryCheck is one reason the draft cannot be exported: a closed gate, a
// source the package cannot be built without, or a title, description or tag
// YouTube refuses. FixStep is the step that fixes it, nil when it is fixed here.
type DeliveryCheck struct {
	Code    string `json:"code"`
	FixStep *int   `json:"fix_step"`
	Text    string `json:"text"`
}

func dlStep(n int) *int { return &n }

// DeliveryCheckInput is what the evaluation reads: the pins, the gate, the
// pinned documents, the pinned locked script (nil when it is not the latest
// locked script or could not be read; the subtitles then have no text and the
// draft cannot be exported), the draft, the version's exports (newest first),
// the limits and the time.
type DeliveryCheckInput struct {
	ProjectID string
	Version   int
	Refs      DeliverySourceVersions
	Gate      FinalQCGateResult
	Pinned    DeliveryPinned
	Script    *ConceptInput
	Draft     DeliveryDraft
	Exports   []DeliveryExport
	Limits    DeliveryLimits
	Now       time.Time
	Timeout   time.Duration
}

// DeliveryEvaluation is the draft worked out: the document as it would be
// locked, what keeps it from being exported, the subtitle cues, the export
// plan (without its output folder) and its hash parts, and where the exports
// stand: Latest is the newest export not cancelled, Ready the newest ready
// one, Current Ready when its hash is the draft's now. StaleText says what
// changed when Ready is not Current.
type DeliveryEvaluation struct {
	Doc           DeliveryManifest
	Blockers      []DeliveryCheck
	Cues          []DeliveryCue
	Plan          DeliveryExportPlan
	Parts         DeliveryExportParts
	Latest        *DeliveryExport
	Ready         *DeliveryExport
	Current       *DeliveryExport
	ExportRunning bool
	StaleText     string
}

// EvaluateDelivery builds the document and the export plan from the draft,
// with no AI, and lists what keeps it from being exported.
func EvaluateDelivery(in DeliveryCheckInput) DeliveryEvaluation {
	draft := in.Draft.Copy()
	blockers := []DeliveryCheck{}
	if !in.Gate.Open {
		blockers = append(blockers, DeliveryCheck{Code: DLGate, FixStep: dlStep(20), Text: DeliveryGateText(in.Gate.Reason)})
	}
	if _, ok := DeliveryCaptionLanguage(in.Refs.ContentLanguage); !ok {
		blockers = append(blockers, DeliveryCheck{Code: DLLanguage,
			Text: fmt.Sprintf("Ngôn ngữ dự án “%s” chưa có mã phụ đề; chỉ hỗ trợ vi, en.", in.Refs.ContentLanguage)})
	}
	credits := BuildDeliveryCredits(in.Pinned.SoundMix, in.Pinned.Manifest, draft.ExtraCreditLines)
	blockers = append(blockers, DeliveryMetadataBlockers(draft.Metadata, credits, in.Limits)...)
	cues := deliveryCues(in, draft)
	plan, missing := buildDeliveryPlan(in, draft, cues, credits)
	if len(missing) > 0 {
		blockers = append(blockers, DeliveryCheck{Code: DLSourceMissing,
			Text: fmt.Sprintf("Tài liệu chốt thiếu %s; không dựng được gói bàn giao.", strings.Join(missing, fqJoin))})
	}
	ev := DeliveryEvaluation{Blockers: blockers, Cues: cues, Plan: plan, Parts: deliveryParts(in, draft, plan)}
	readExports(in, &ev)
	ev.Doc = buildDeliveryDoc(in, draft, credits, cues, ev.Current)
	return ev
}

// DeliveryMetadataBlockers are the title, final description (with the
// credits when appended) and tags YouTube refuses: empty or too long, the
// characters < and >, an empty tag or one with a comma.
func DeliveryMetadataBlockers(m DeliveryMetadata, c DeliveryCredits, l DeliveryLimits) []DeliveryCheck {
	out := []DeliveryCheck{}
	add := func(code, text string) { out = append(out, DeliveryCheck{Code: code, Text: text}) }
	title := strings.TrimSpace(m.Title)
	switch k := len([]rune(title)); {
	case k == 0:
		add(DLMetaTitle, "Tiêu đề trống.")
	case k > l.TitleMaxChars:
		add(DLMetaTitle, fmt.Sprintf("Tiêu đề %d ký tự, YouTube nhận tối đa %d.", k, l.TitleMaxChars))
	}
	if strings.ContainsAny(title, "<>") {
		add(DLMetaTitle, "Tiêu đề chứa ký tự < hoặc >; YouTube không nhận.")
	}
	desc := DeliveryDescriptionFinal(m, c)
	if k := len([]rune(desc)); k > l.DescriptionMaxChars {
		add(DLMetaDesc, fmt.Sprintf("Mô tả (kèm credits) %s ký tự, YouTube nhận tối đa %s.", viCount(k), viCount(l.DescriptionMaxChars)))
	}
	if strings.ContainsAny(desc, "<>") {
		add(DLMetaDesc, "Mô tả chứa ký tự < hoặc >; YouTube không nhận.")
	}
	total := 0
	for i, t := range m.Tags {
		switch {
		case strings.TrimSpace(t) == "":
			add(DLMetaTags, fmt.Sprintf("Tag thứ %d trống.", i+1))
		case strings.Contains(t, ","):
			add(DLMetaTags, fmt.Sprintf("Tag “%s” chứa dấu phẩy.", t))
		}
		total += len([]rune(t))
	}
	if total > l.TagsMaxChars {
		add(DLMetaTags, fmt.Sprintf("Tổng tag %d ký tự, YouTube nhận tối đa %d.", total, l.TagsMaxChars))
	}
	return out
}

// --- the captions ------------------------------------------------------------------------------

// deliveryCues builds the cues of the pinned narration with the pinned
// script's text, or the Creator's. A line with no text has no cue.
func deliveryCues(in DeliveryCheckInput, d DeliveryDraft) []DeliveryCue {
	texts := map[string]string{}
	if in.Script != nil {
		for _, k := range in.Script.BeatKeys() {
			for _, l := range in.Script.Lines[k] {
				texts[l.ID] = oneLine(l.Text)
			}
		}
	}
	lines := append([]EditNarrationLine{}, in.Pinned.Manifest.Narration.Lines...)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].StartSeconds < lines[j].StartSeconds })
	cues := []DeliveryCue{}
	for _, l := range lines {
		text, edited := d.CaptionEdits[l.LineID]
		if !edited {
			text = texts[l.LineID]
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		cues = append(cues, lineCues(l, text, edited, in.Limits.SRTLineChars)...)
	}
	for i := range cues {
		cues[i].Index = i + 1
	}
	return cues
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
	} else {
		missing = append(missing, fmt.Sprintf("kịch bản chốt v%d cho chữ phụ đề (không đọc được, hoặc đã có bản chốt mới hơn: QC lại ở bước 20)",
			in.Refs.Script))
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

// readExports reads where the version's exports stand: the newest one, the
// newest ready one, and whether that one was made from the draft as it is now.
func readExports(in DeliveryCheckInput, ev *DeliveryEvaluation) {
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
	r := ev.Ready
	if r == nil {
		return
	}
	if r.ExportHash == ev.Parts.Hash() {
		ev.Current = r
		return
	}
	parts := changedParts(r.Parts, ev.Parts)
	if len(parts) == 0 {
		parts = []string{"final-qc"}
	}
	ev.StaleText = fmt.Sprintf("Gói #%d xuất từ dữ liệu cũ (%s đã đổi). Xuất lại gói.", r.ExportNo, strings.Join(parts, fqJoin))
}

// DeliveryExportProblems lists why export e's reported result is not a whole
// package: a file of its plan missing or without a hash, the zip missing when
// it was asked for, a read-back that did not match, or a master that differs
// byte for byte from the video that passed QC (qcVideo). Empty means the
// package is whole.
func DeliveryExportProblems(projectID string, e DeliveryExport, res DeliveryExportResult, qcVideo string) []string {
	out := []string{}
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
		bad = append(bad, DeliveryZipName(projectID, e.Version))
	}
	if len(bad) > 0 {
		out = append(out, fmt.Sprintf("gói thiếu %s", strings.Join(bad, fqJoin)))
	}
	switch {
	case !res.Verified:
		out = append(out, "băm đọc lại không khớp, file có thể hỏng khi ghi")
	case strings.TrimPrefix(res.ChecksumsPath, res.Dir+"/") != DeliveryChecksumsName:
		out = append(out, "thiếu checksums.sha256")
	}
	if m, ok := files[DeliveryMasterName]; ok && (res.SourceSHA256 == "" || m.SHA256 != res.SourceSHA256) {
		out = append(out, fmt.Sprintf("final-video.mp4 khác byte với video đã qua QC (%s)", qcVideo))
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

// DeliveryPublishedBefore reports whether the video was published already, so
// a new publication creates a second video on the channel.
func DeliveryPublishedBefore(pubs []DeliveryPublication) bool { return latestPublished(pubs) != nil }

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
