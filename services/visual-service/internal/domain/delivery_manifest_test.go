package domain

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const dlProject = "black-hole-001"

var dlNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func dlSpec(t *testing.T, quality string) FinalQCPlatformSpec {
	t.Helper()
	s, err := BuildFinalQCPlatformSpec(PlatformSettings{RenderQuality: quality, VideoOutputMode: "long"}, nil, DefaultFinalQCThresholds())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func dlStr(s string) *string { return &s }

// dlFixture is a draft over a passed final-qc v1 with a 20 s video, two shots,
// three narration lines, one attributed music track and one asset.
func dlFixture(t *testing.T) DeliveryCheckInput {
	t.Helper()
	spec := dlSpec(t, "1080p60")
	dur := 20.0
	qc := FinalQC{Version: 1, VideoPath: "sound/v1/m2/video-with-final-audio.mp4", PlatformSpec: spec,
		Decision:       FinalQCDecision{Gate: FQGatePass},
		SourceVersions: FinalQCSourceVersions{SoundMix: 1, EditManifest: 1, ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4, PlatformSpec: spec.Hash()},
		Measurements:   &FinalQCMeasured{FinalQCMeasurements: FinalQCMeasurements{Format: &FQFormatMeasure{DurationSeconds: &dur}}}}
	sound := SoundMix{FinalMixPath: "sound/v1/m2/final-mix.wav", VideoWithFinalAudioPath: qc.VideoPath,
		Mix: &SoundMixInfo{MixProjectPath: "sound/v1/m2/mix-project/", Stems: SoundStems{Voiceover: "sound/v1/m2/stems/voiceover.wav", Bed: "sound/v1/m2/stems/bed.wav"}},
		AudioTracks: []SoundTrack{
			{TrackID: SoundVoiceTrackID, Type: SoundTrackVoiceover},
			{TrackID: "AUD-MUS-001", Type: SoundTrackMusic, LicenseRef: "LIC-1",
				Source: SoundTrackSource{Kind: SoundSourceLibrary, AssetID: "AUDLIB-0001", FilePath: "audio-library/AUDLIB-0001/source.wav"},
				License: &SoundLicense{Title: "Theme", LicenseSource: "Artlist", ExpiresOn: dlStr("2027-06-01"), RequiresAttribution: true,
					AttributionText: "Music: Theme — Artlist"}},
		}}
	manifest := EditManifest{EditProjectPath: "edit/v1/b3/edit-project/", Build: &EditBuildInfo{DurationSeconds: dur},
		Timeline: EditTimeline{TotalSeconds: dur, Clips: []EditClip{
			{ShotID: "SH-001", RenderPath: "animation/v1/shots/SH-001_v2.mp4", RecordInSeconds: 0, RecordOutSeconds: 10},
			{ShotID: "SH-002", RenderPath: "animation/v1/shots/SH-002_v1.mp4", RecordInSeconds: 10, RecordOutSeconds: 20}}},
		Narration: EditNarration{VoiceID: "vi-VN-HoaiMyNeural", ScriptVersion: 4, Lines: []EditNarrationLine{
			{LineID: "b1.1", StartSeconds: 0.5, DurationSeconds: 3.2},
			{LineID: "b1.2", StartSeconds: 4, DurationSeconds: 4},
			{LineID: "b2.1", StartSeconds: 10.5, DurationSeconds: 3.5}}}}
	assets := AssetProduction{Assets: []ProductionAsset{{AssetID: "AST-1", FilePath: "asset-production/v1/AST-1.tsx", PreviewPath: "asset-production/v1/AST-1.png"}}}
	script := &ConceptInput{ScriptVersion: 4, Story: map[string]StoryField{"question": {Text: "Hố đen là gì?"}, "payoff": {Text: "Là vùng hút mọi thứ."}},
		Beats: []Beat{{Key: "b1", Title: "Mở"}, {Key: "b2", Title: "Giải"}},
		Lines: map[string][]Line{"b1": {{ID: "b1.1", Text: "Hố đen là gì?"}, {ID: "b1.2", Text: "Một vùng không gian."}},
			"b2": {{ID: "b2.1", Text: "Ánh sáng không thoát ra.", Facts: []string{"F01"}}}},
		Facts: []Fact{{ID: "F01", Claim: "Ánh sáng không thoát khỏi chân trời sự kiện."}}}
	pinned := DeliveryPinned{FinalQC: qc, SoundMix: sound, Manifest: manifest, AssetProduction: assets}
	refs := DeliveryRefsOf(1, qc, 1, "vi")
	draft := NewDeliveryDraft(script, "vi", pinned)
	return DeliveryCheckInput{ProjectID: dlProject, Version: 1, Refs: refs, Gate: FinalQCGateResult{Open: true},
		Pinned: pinned, Script: script, Draft: draft, Limits: DefaultDeliveryLimits(), Now: dlNow, Timeout: DeliveryExportTimeout}
}

// dlSHA is a 64-hex hash made from s.
func dlSHA(s string) string { return hashText(s) }

// dlReady is a complete ready export of the draft in, as video-assembly reports it (relative paths).
func dlReady(in DeliveryCheckInput) DeliveryExport {
	ev := EvaluateDelivery(in)
	plan := ev.Plan.WithOutput(dlProject, in.Version, 1)
	dir := DeliveryExportDir(in.Version, 1)
	files := []DeliveryResultFile{{Path: dir + "/" + DeliveryMasterName, SHA256: dlSHA("master"), SizeBytes: 1000}}
	for _, c := range plan.Copies {
		files = append(files, DeliveryResultFile{Path: dir + "/" + c.To, SHA256: dlSHA(c.To), SizeBytes: 10})
	}
	for _, x := range plan.Texts {
		files = append(files, DeliveryResultFile{Path: dir + "/" + x.To, SHA256: dlSHA(x.Content), SizeBytes: int64(len(x.Content))})
	}
	files = append(files, DeliveryResultFile{Path: dir + "/publishing/thumbnail.png", SHA256: dlSHA("thumb"), SizeBytes: 600 << 10},
		DeliveryResultFile{Path: dir + "/" + DeliveryChecksumsName, SHA256: dlSHA("sums"), SizeBytes: 900})
	done := dlNow.Add(-time.Minute)
	return DeliveryExport{ExportNo: 1, Version: in.Version, Status: BuildReady, Plan: plan, ExportHash: ev.Parts.Hash(), Parts: ev.Parts, Dir: dir,
		RequestedAt: dlNow.Add(-5 * time.Minute), FinishedAt: &done,
		Result: &DeliveryExportResult{Status: BuildReady, Dir: dir, Files: files, ChecksumsPath: dir + "/" + DeliveryChecksumsName,
			Zip:          &DeliveryResultFile{Path: dir + "/" + DeliveryZipName(dlProject, in.Version), SHA256: dlSHA("zip"), SizeBytes: 5000},
			Thumbnail:    &DeliveryResultThumbnail{Path: dir + "/publishing/thumbnail.png", Width: 1280, Height: 720, Format: "png", SizeBytes: 600 << 10},
			SourceSHA256: dlSHA("master"), Verified: true}}
}

func dlHas(t *testing.T, ev DeliveryEvaluation, code, contains string) DeliveryCheck {
	t.Helper()
	for _, c := range ev.Blockers {
		if c.Code == code && strings.Contains(c.Text, contains) {
			return c
		}
	}
	t.Fatalf("no %s containing %q in %+v", code, contains, ev.Blockers)
	return DeliveryCheck{}
}

func TestDeliveryCleanDraftWithCurrentExport(t *testing.T) {
	in := dlFixture(t)
	in.Exports = []DeliveryExport{dlReady(in)}
	ev := EvaluateDelivery(in)
	if len(ev.Blockers) != 0 || ev.Current == nil || ev.StaleText != "" {
		t.Fatalf("clean draft: blockers %+v, current %v, stale %q", ev.Blockers, ev.Current, ev.StaleText)
	}
	doc := ev.Doc
	if doc.FinalMaster.Path != "delivery/v1/e1/final-video.mp4" || doc.FinalMaster.SHA256 != dlSHA("master") || doc.FinalMaster.Width != 1920 ||
		doc.FinalMaster.Source.Path != in.Pinned.FinalQC.VideoPath {
		t.Errorf("final master %+v", doc.FinalMaster)
	}
	if c := doc.Captions[0]; c.Language != "vi-VN" || c.Path != "delivery/v1/e1/subtitles/vi-VN.srt" || c.CueCount != 3 {
		t.Errorf("captions %+v", c)
	}
	if doc.PlatformOutputs[0].Path != doc.FinalMaster.Path || !doc.PlatformOutputs[0].Selected {
		t.Errorf("youtube output must point at the master: %+v", doc.PlatformOutputs)
	}
	if p := doc.Package; p == nil || p.ChecksumsSHA256 != dlSHA("sums") || p.ZipSHA256 != dlSHA("zip") || !p.Verified {
		t.Errorf("package %+v", p)
	}
	for _, f := range doc.Files {
		if f.Path == DeliveryChecksumsName || strings.HasSuffix(f.Path, ".zip") {
			t.Errorf("files[] must leave out checksums.sha256 and the zip: %s", f.Path)
		}
	}
	if doc.Archive.EditProject.FileCount != 3 || doc.Archive.Audio.FileCount != 6 || doc.Archive.Assets.FileCount != 2 {
		t.Errorf("archive folders %+v %+v %+v", doc.Archive.EditProject, doc.Archive.Audio, doc.Archive.Assets)
	}
	if doc.ReleaseStatus.Status != DeliveryReleasePending || doc.ReleaseStatus.Text != "Pending: not locked." {
		t.Errorf("draft release status %+v", doc.ReleaseStatus)
	}
	locked := LockDelivery(doc, dlNow)
	if locked.Status != DeliveryLocked || locked.ReleaseStatus.Text != "Approved after final QC." || locked.ReleaseStatus.Status != DeliveryReleaseApproved {
		t.Errorf("locked %+v", locked.ReleaseStatus)
	}
}

func TestDeliveryBlockersAreOnlyWhatBreaksTheExport(t *testing.T) {
	in := dlFixture(t)
	in.Gate = FinalQCGateResult{Reason: FQClosedReopened}
	if c := dlHas(t, EvaluateDelivery(in), DLGate, "final-qc đang mở khoá để sửa"); *c.FixStep != 20 {
		t.Errorf("DL-GATE %+v", c)
	}

	in = dlFixture(t)
	in.Refs.ContentLanguage = "fr"
	dlHas(t, EvaluateDelivery(in), DLLanguage, "“fr”")

	in = dlFixture(t)
	in.Pinned.SoundMix.Mix = nil
	in.Pinned.Manifest.EditProjectPath = ""
	dlHas(t, EvaluateDelivery(in), DLSourceMissing, "edit_project_path")

	in = dlFixture(t)
	in.Script = nil
	dlHas(t, EvaluateDelivery(in), DLSourceMissing, "kịch bản chốt v4")

	// What used to be a warning or a review no longer holds the export back:
	// an expired licence, a caption read too fast, an old export.
	in = dlFixture(t)
	in.Pinned.SoundMix.AudioTracks[1].License.ExpiresOn = dlStr("2026-12-01")
	in.Draft.CaptionEdits["b1.1"] = strings.Repeat("chữ ", 30)
	in.Pinned.FinalQC.Decision.Gate = FQGatePassWithNotes
	if ev := EvaluateDelivery(in); len(ev.Blockers) != 0 {
		t.Errorf("blockers beyond what breaks the export: %+v", ev.Blockers)
	}
}

func TestDeliveryMetadataBlockers(t *testing.T) {
	cases := []struct {
		name string
		edit func(m *DeliveryMetadata)
		code string
		text string
	}{
		{"empty title", func(m *DeliveryMetadata) { m.Title = "  " }, DLMetaTitle, "Tiêu đề trống."},
		{"long title", func(m *DeliveryMetadata) { m.Title = strings.Repeat("a", 101) }, DLMetaTitle, "101 ký tự, YouTube nhận tối đa 100"},
		{"title with <", func(m *DeliveryMetadata) { m.Title = "a < b" }, DLMetaTitle, "< hoặc >"},
		{"long description", func(m *DeliveryMetadata) { m.Description = strings.Repeat("x", 5001) }, DLMetaDesc, "tối đa 5.000"},
		{"description with >", func(m *DeliveryMetadata) { m.Description = "x > y" }, DLMetaDesc, "< hoặc >"},
		{"empty tag", func(m *DeliveryMetadata) { m.Tags = []string{"a", " "} }, DLMetaTags, "Tag thứ 2 trống."},
		{"tag with comma", func(m *DeliveryMetadata) { m.Tags = []string{"a,b"} }, DLMetaTags, "chứa dấu phẩy"},
		{"tags too long", func(m *DeliveryMetadata) { m.Tags = []string{strings.Repeat("t", 300), strings.Repeat("u", 201)} }, DLMetaTags, "Tổng tag 501"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := dlFixture(t)
			c.edit(&in.Draft.Metadata)
			if got := dlHas(t, EvaluateDelivery(in), c.code, c.text); got.FixStep != nil {
				t.Errorf("metadata is fixed here, not at step %d", *got.FixStep)
			}
		})
	}
	in := dlFixture(t)
	in.Draft.Metadata.Tags = []string{"vũ trụ", "hố đen", "khoa học"}
	in.Draft.Metadata.Description = strings.Repeat("x", 4700)
	if ev := EvaluateDelivery(in); len(ev.Blockers) != 0 {
		t.Errorf("valid metadata blocked: %+v", ev.Blockers)
	}
}

func TestDeliveryCreditsAndDescription(t *testing.T) {
	in := dlFixture(t)
	c := BuildDeliveryCredits(in.Pinned.SoundMix, in.Pinned.Manifest, []string{"Dựng bằng ConceptFlow"})
	if len(c.Lines) != 2 || c.Lines[0] != "Music: Theme — Artlist" || c.Lines[1] != "Giọng đọc: giọng tổng hợp vi-VN-HoaiMyNeural" {
		t.Fatalf("credit lines %v", c.Lines)
	}
	if got := deliveryCreditsMarkdown(c); got != "# Credits\n\n- Music: Theme — Artlist\n- Giọng đọc: giọng tổng hợp vi-VN-HoaiMyNeural\n- Dựng bằng ConceptFlow\n" {
		t.Errorf("credits.md %q", got)
	}
	in.Pinned.SoundMix.AudioTracks[1].License.RequiresAttribution = false
	if c := BuildDeliveryCredits(in.Pinned.SoundMix, in.Pinned.Manifest, nil); c.Lines[0] != "Nhạc: Theme · LIC-1 · Artlist" {
		t.Errorf("unattributed line %q", c.Lines[0])
	}

	in = dlFixture(t)
	m := in.Draft.Metadata
	m.Tags = []string{"a", "b"}
	md := deliveryVideoDescription(m, BuildDeliveryCredits(in.Pinned.SoundMix, in.Pinned.Manifest, nil))
	want := "# Hố đen là gì?\n\nHố đen là gì?\n\nLà vùng hút mọi thứ.\n\n- Music: Theme — Artlist\n- Giọng đọc: giọng tổng hợp vi-VN-HoaiMyNeural\n\nTags: a, b\n"
	if md != want {
		t.Errorf("video-description.md\n%q\nwant\n%q", md, want)
	}

	d := in.Draft.Copy()
	if err := SetDeliveryCreditLines(&d, []string{" "}, in.Limits); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("empty credit line: %v", err)
	}
	if err := SetDeliveryCreditLines(&d, make([]string, 21), in.Limits); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("too many credit lines: %v", err)
	}
}

func TestDeliveryCaptionChecks(t *testing.T) {
	in := dlFixture(t)
	ev := EvaluateDelivery(in)
	if len(ev.Cues) != 3 || ev.Cues[0].StartSeconds != 0.5 || ev.Cues[0].EndSeconds != 3.7 || ev.Cues[0].Text != "Hố đen là gì?" {
		t.Fatalf("cues %+v", ev.Cues)
	}
	srt := RenderSRT(ev.Cues)
	if !strings.HasPrefix(srt, "1\n00:00:00,500 --> 00:00:03,700\nHố đen là gì?\n\n2\n") {
		t.Errorf("srt %q", srt)
	}

	// A line the script does not have gets no cue; the Creator's text replaces the script's.
	in.Pinned.Manifest.Narration.Lines[2].LineID = "b9.9"
	if ev := EvaluateDelivery(in); len(ev.Cues) != 2 || len(ev.Blockers) != 0 {
		t.Errorf("unknown line: cues %+v, blockers %+v", ev.Cues, ev.Blockers)
	}
	in = dlFixture(t)
	in.Draft.CaptionEdits["b1.1"] = "Câu sửa."
	if ev := EvaluateDelivery(in); ev.Cues[0].Text != "Câu sửa." {
		t.Errorf("edited cue %+v", ev.Cues[0])
	}

	// A long line becomes two cues cut at a word boundary, timed by characters.
	in = dlFixture(t)
	long := "Một hai ba bốn năm sáu bảy tám chín mười mười một mười hai mười ba mười bốn mười lăm mười sáu mười bảy mười tám mười chín hai mươi"
	in.Draft.CaptionEdits["b1.2"] = long
	ev = EvaluateDelivery(in)
	cues := []DeliveryCue{}
	for _, c := range ev.Cues {
		if c.LineID == "b1.2" {
			cues = append(cues, c)
		}
	}
	if len(cues) != 2 || cues[0].StartSeconds != 4 || cues[1].EndSeconds != 8 || cues[0].EndSeconds != cues[1].StartSeconds {
		t.Fatalf("split cues %+v", cues)
	}
	for _, c := range cues {
		for _, l := range strings.Split(c.Text, "\n") {
			if len([]rune(l)) > 42 {
				t.Errorf("caption line over 42 characters: %q", l)
			}
		}
		if strings.Count(c.Text, "\n") > 1 {
			t.Errorf("cue over two lines: %q", c.Text)
		}
	}
	if strings.ReplaceAll(cues[0].Text+" "+cues[1].Text, "\n", " ") != long {
		t.Errorf("split lost words")
	}

	d := in.Draft.Copy()
	if err := SetDeliveryCaption(&d, in.Pinned.Manifest, "b0.0", dlStr("x")); !errors.Is(err, ErrUnknownDeliveryLine) {
		t.Errorf("unknown line: %v", err)
	}
	if err := SetDeliveryCaption(&d, in.Pinned.Manifest, "b1.1", dlStr("  ")); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("empty caption: %v", err)
	}
	if err := SetDeliveryCaption(&d, in.Pinned.Manifest, "b1.2", nil); err != nil || d.CaptionEdits["b1.2"] != "" {
		t.Errorf("null drops the edit: %v %v", err, d.CaptionEdits)
	}
}

func TestSRTTime(t *testing.T) {
	for in, want := range map[float64]string{0: "00:00:00,000", 0.5: "00:00:00,500", 59.9995: "00:01:00,000", 3723.25: "01:02:03,250", -1: "00:00:00,000"} {
		if got := SRTTime(in); got != want {
			t.Errorf("SRTTime(%v) = %s, want %s", in, got, want)
		}
	}
}

func TestDeliveryThumbnail(t *testing.T) {
	in := dlFixture(t)
	if th := in.Draft.Thumbnail; th.Kind != ThumbnailFrame || *th.AtSeconds != 5 || th.ShotID != "SH-001" {
		t.Fatalf("default thumbnail %+v", th)
	}
	d := in.Draft.Copy()
	if err := SetDeliveryThumbnail(&d, dlProject, DeliveryThumbnailInput{Kind: ThumbnailFrame, ShotID: "SH-002"}, in.Pinned, dlNow); err != nil ||
		*d.Thumbnail.AtSeconds != 15 || d.Thumbnail.ShotID != "SH-002" {
		t.Fatalf("shot frame %v %+v", err, d.Thumbnail)
	}
	at := 20.0
	if err := SetDeliveryThumbnail(&d, dlProject, DeliveryThumbnailInput{Kind: ThumbnailFrame, AtSeconds: &at}, in.Pinned, dlNow); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("frame at the end: %v", err)
	}
	if err := SetDeliveryThumbnail(&d, dlProject, DeliveryThumbnailInput{Kind: ThumbnailFrame, ShotID: "SH-9"}, in.Pinned, dlNow); !errors.Is(err, ErrUnknownDeliveryShot) {
		t.Errorf("unknown shot: %v", err)
	}
	for _, p := range []string{"/shared/khac/thumbnail/thumbnail.png", "/shared/" + dlProject + "/sound/x.png", "thumbnail/../x.png"} {
		if err := SetDeliveryThumbnail(&d, dlProject, DeliveryThumbnailInput{Kind: ThumbnailUpload, Path: p}, in.Pinned, dlNow); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("upload %s: %v", p, err)
		}
	}
	if err := SetDeliveryThumbnail(&d, dlProject, DeliveryThumbnailInput{Kind: ThumbnailUpload, Path: "/shared/" + dlProject + "/thumbnail/thumbnail.png"},
		in.Pinned, dlNow); err != nil || d.Thumbnail.Path != "thumbnail/thumbnail.png" || d.Thumbnail.ChosenAt == nil {
		t.Fatalf("upload %v %+v", err, d.Thumbnail)
	}

}

func TestDeliveryExportState(t *testing.T) {
	in := dlFixture(t)
	if ev := EvaluateDelivery(in); ev.Latest != nil || ev.Ready != nil || ev.Current != nil {
		t.Fatalf("no export yet: %+v", ev)
	}

	running := dlReady(in)
	running.Status, running.Result, running.RequestedAt = BuildRunning, nil, dlNow.Add(-time.Minute)
	in.Exports = []DeliveryExport{running}
	if ev := EvaluateDelivery(in); !ev.ExportRunning || ev.Latest == nil || ev.Ready != nil {
		t.Errorf("running export %+v", ev)
	}
	running.RequestedAt = dlNow.Add(-time.Hour)
	in.Exports = []DeliveryExport{running}
	if EvaluateDelivery(in).ExportRunning {
		t.Error("an export past its timeout is not running")
	}

	failed := dlReady(in)
	failed.ExportNo, failed.Status, failed.Result = 2, BuildFailed, nil
	in.Exports = []DeliveryExport{failed, dlReady(in)}
	if ev := EvaluateDelivery(in); ev.Latest.ExportNo != 2 || ev.Current == nil || ev.Current.ExportNo != 1 {
		t.Errorf("a failed export keeps the ready one current: %+v", ev)
	}

	// Stale: the change is named.
	in = dlFixture(t)
	in.Exports = []DeliveryExport{dlReady(in)}
	in.Draft.Metadata.Title = "Tiêu đề khác"
	if ev := EvaluateDelivery(in); ev.Current != nil || !strings.Contains(ev.StaleText, "(metadata đã đổi)") {
		t.Errorf("stale after a title edit: %q", ev.StaleText)
	}
	in = dlFixture(t)
	in.Exports = []DeliveryExport{dlReady(in)}
	at := 7.0
	in.Draft.Thumbnail.AtSeconds = &at
	if ev := EvaluateDelivery(in); !strings.Contains(ev.StaleText, "(thumbnail đã đổi)") {
		t.Errorf("stale after a thumbnail edit: %q", ev.StaleText)
	}
}

func TestDeliveryExportProblems(t *testing.T) {
	in := dlFixture(t)
	qc := in.Pinned.FinalQC.VideoPath
	if p := DeliveryExportProblems(dlProject, dlReady(in), *dlReady(in).Result, qc); len(p) != 0 {
		t.Fatalf("whole package has problems: %v", p)
	}
	problem := func(edit func(r *DeliveryExportResult), want string) {
		t.Helper()
		e := dlReady(in)
		r := *e.Result
		r.Files = append([]DeliveryResultFile(nil), r.Files...)
		edit(&r)
		got := strings.Join(DeliveryExportProblems(dlProject, e, r, qc), " | ")
		if !strings.Contains(got, want) {
			t.Errorf("want %q in %q", want, got)
		}
	}
	problem(func(r *DeliveryExportResult) {
		files := r.Files[:0]
		for _, f := range r.Files {
			if !strings.HasSuffix(f.Path, "archive/script-final.md") {
				files = append(files, f)
			}
		}
		r.Files = files
	}, "gói thiếu archive/script-final.md")
	problem(func(r *DeliveryExportResult) { r.Files[1].SHA256 = strings.Repeat("a", 63) }, "gói thiếu")
	problem(func(r *DeliveryExportResult) { r.Zip = nil }, ".zip")
	problem(func(r *DeliveryExportResult) { r.Verified = false }, "băm đọc lại không khớp")
	problem(func(r *DeliveryExportResult) { r.ChecksumsPath = "" }, "thiếu checksums.sha256")
	problem(func(r *DeliveryExportResult) { r.SourceSHA256 = dlSHA("other") }, "khác byte với video đã qua QC")
}

func TestDeliveryReleaseTextNamesAcceptedIssues(t *testing.T) {
	in := dlFixture(t)
	in.Pinned.FinalQC.Decision.Gate = FQGatePassWithNotes
	in.Pinned.FinalQC.Issues = []FinalQCIssue{{IssueID: "QC-ISSUE-002", Severity: FQSeverityMinor, Status: FQIssueAccepted, Issue: "khung tối", Note: "chủ ý"}}
	if got := LockDelivery(EvaluateDelivery(in).Doc, dlNow).ReleaseStatus.Text; got != "Approved after final QC with notes: QC-ISSUE-002." {
		t.Errorf("release text %q", got)
	}
}

func TestDeliveryPublishedBefore(t *testing.T) {
	if DeliveryPublishedBefore([]DeliveryPublication{{PublishNo: 1, Status: PublishFailed}}) {
		t.Error("a failed publication is not a video on the channel")
	}
	if !DeliveryPublishedBefore([]DeliveryPublication{{PublishNo: 1, Status: PublishPublished, YoutubeVideoURL: "https://youtu.be/x"}}) {
		t.Error("published before")
	}
}

func TestDeliveryRefreshAndReopenKeepCreatorWork(t *testing.T) {
	in := dlFixture(t)
	d := in.Draft.Copy()
	d.CaptionEdits = map[string]string{"b1.1": "sửa", "b9.9": "câu đã mất"}
	at := 12.0
	d.Thumbnail = DeliveryThumbnailChoice{Kind: ThumbnailFrame, AtSeconds: &at, ShotID: "SH-002"}
	out := RefreshDeliveryDraft(d, false, "vi", in.Pinned)
	if out.Metadata.Title != d.Metadata.Title || out.CaptionEdits["b1.1"] != "sửa" || len(out.CaptionEdits) != 1 ||
		*out.Thumbnail.AtSeconds != 12 {
		t.Fatalf("refresh same video %+v", out)
	}
	if out := RefreshDeliveryDraft(d, true, "vi", in.Pinned); *out.Thumbnail.AtSeconds != 5 {
		t.Errorf("a new video goes back to the default frame: %+v", out.Thumbnail)
	}

	in.Draft = d
	in.Exports = []DeliveryExport{dlReady(in)}
	ev := EvaluateDelivery(in)
	back := DeliveryDraftOf(LockDelivery(ev.Doc, dlNow))
	if back.CaptionEdits["b1.1"] != "sửa" || *back.Thumbnail.AtSeconds != 12 || !back.Zip || !back.PlatformOutputs["youtube"] {
		t.Errorf("reopened draft %+v", back)
	}
}

func TestDeliveryExportResultNormalize(t *testing.T) {
	dir := "/shared/" + dlProject + "/delivery/v1/e3"
	ok := DeliveryExportResult{Status: BuildReady, Dir: dir, Files: []DeliveryResultFile{{Path: dir + "/final-video.mp4", SHA256: ""}},
		ChecksumsPath: dir + "/checksums.sha256", Thumbnail: &DeliveryResultThumbnail{Path: dir + "/publishing/thumbnail.png"}}
	got, err := ok.Normalize(dlProject)
	if err != nil || got.Dir != "delivery/v1/e3" || got.Files[0].Path != "delivery/v1/e3/final-video.mp4" || got.Thumbnail.Path != "delivery/v1/e3/publishing/thumbnail.png" {
		t.Fatalf("normalize %+v %v", got, err)
	}
	for name, bad := range map[string]DeliveryExportResult{
		"no files":       {Status: BuildReady, Dir: dir},
		"other project":  {Status: BuildReady, Dir: "/shared/khac/delivery/v1/e3", Files: ok.Files},
		"outside dir":    {Status: BuildReady, Dir: dir, Files: []DeliveryResultFile{{Path: "/shared/" + dlProject + "/sound/x.wav"}}},
		"dot dot":        {Status: BuildReady, Dir: dir, Files: []DeliveryResultFile{{Path: dir + "/../e2/x"}}},
		"unknown status": {Status: "done"},
	} {
		if _, err := bad.Normalize(dlProject); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, err := (DeliveryExportResult{Status: BuildFailed, Error: " hỏng "}).Normalize(dlProject); err != nil || got.Error != "hỏng" {
		t.Errorf("failed %+v %v", got, err)
	}
}

func TestDeliveryMarkdownFollowsTemplate(t *testing.T) {
	in := dlFixture(t)
	in.Exports = []DeliveryExport{dlReady(in)}
	doc := LockDelivery(EvaluateDelivery(in).Doc, dlNow)
	md := DeliveryMarkdown(doc, []DeliveryPublication{{PublishNo: 1, ManifestVersion: 1, OutputID: "youtube", Status: PublishPublished, YoutubeVideoURL: "https://youtu.be/x"}})
	for _, line := range []string{"# Delivery Manifest\n", "Final master:\n- final-video.mp4\n", "Captions:\n- subtitles/vi-VN.srt\n",
		"Publishing:\n- publishing/thumbnail.png\n- publishing/video-description.md\n- publishing/credits.md\n",
		"Archive:\n- archive/edit-project/\n- archive/audio/\n- archive/assets/\n- archive/script-final.md\n- archive/final-qc-report.md\n",
		"Release status: Approved after final QC.\n", "\nChecksums:\n- " + dlSHA("master") + "  final-video.mp4\n", "Published:\n- #1 youtube https://youtu.be/x\n"} {
		if !strings.Contains(md, line) {
			t.Errorf("markdown lacks %q:\n%s", line, md)
		}
	}
	if strings.Contains(md, "archive/audio/final-mix.wav") {
		t.Error("checksums block must leave out archive files")
	}
}

func TestDeliveryScriptFinal(t *testing.T) {
	in := dlFixture(t)
	md := DeliveryScriptFinal(*in.Script)
	for _, want := range []string{"# Script final v4\n", "Câu hỏi trung tâm: Hố đen là gì?\n", "## b2 · Giải\n", "- [b2.1] Ánh sáng không thoát ra. (F01)\n",
		"- F01: Ánh sáng không thoát khỏi chân trời sự kiện.\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("script-final.md lacks %q:\n%s", want, md)
		}
	}
}

func TestDeliveryPlanCopiesEveryArchiveSource(t *testing.T) {
	in := dlFixture(t)
	plan := EvaluateDelivery(in).Plan.WithOutput(dlProject, 1, 3)
	if plan.Output.Dir != "/shared/"+dlProject+"/delivery/v1/e3" || plan.Output.ZipName != dlProject+"-delivery-v1.zip" || !plan.Output.Zip {
		t.Errorf("output %+v", plan.Output)
	}
	if plan.Master.From != "/shared/"+dlProject+"/sound/v1/m2/video-with-final-audio.mp4" || plan.Master.To != "final-video.mp4" {
		t.Errorf("master %+v", plan.Master)
	}
	got := map[string]string{}
	for _, c := range plan.Copies {
		got[c.To] = c.From
	}
	for to, from := range map[string]string{
		"archive/edit-project/timeline.json":       "/shared/" + dlProject + "/edit/v1/b3/edit-project/timeline.json",
		"archive/edit-project/shots/SH-001_v2.mp4": "/shared/" + dlProject + "/animation/v1/shots/SH-001_v2.mp4",
		"archive/audio/mix-project/mix.json":       "/shared/" + dlProject + "/sound/v1/m2/mix-project/mix.json",
		"archive/audio/library/AUDLIB-0001.wav":    "/shared/audio-library/AUDLIB-0001/source.wav",
		"archive/assets/AST-1.png":                 "/shared/" + dlProject + "/asset-production/v1/AST-1.png",
	} {
		if got[to] != from {
			t.Errorf("copy to %s from %q, want %q", to, got[to], from)
		}
	}
	tos := []string{}
	for _, x := range plan.Texts {
		tos = append(tos, x.To)
	}
	if fmt.Sprint(tos) != "[subtitles/vi-VN.srt publishing/video-description.md publishing/credits.md archive/audio/licenses.json archive/script-final.md archive/final-qc-report.md]" {
		t.Errorf("texts %v", tos)
	}
	if *plan.Thumbnail.AtSeconds != 5 || plan.Thumbnail.Width != 1280 || plan.Thumbnail.MaxBytes != 2<<20 || plan.Thumbnail.ToDir != "publishing" {
		t.Errorf("thumbnail %+v", plan.Thumbnail)
	}
}

func TestDeliveryPublishRequestValidate(t *testing.T) {
	at := "2026-12-24T08:00:00+07:00"
	good := []DeliveryPublishRequest{{OutputID: "youtube", Visibility: "public"}, {OutputID: "youtube", Visibility: "private", PublishAt: &at}}
	for _, r := range good {
		if err := r.Validate(); err != nil {
			t.Errorf("%+v: %v", r, err)
		}
	}
	bad := []DeliveryPublishRequest{{OutputID: "shorts", Visibility: "public"}, {OutputID: "youtube", Visibility: "secret"},
		{OutputID: "youtube", Visibility: "public", PublishAt: &at}, {OutputID: "youtube", Visibility: "private", PublishAt: dlStr("mai")}}
	for _, r := range bad {
		if err := r.Validate(); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%+v: %v", r, err)
		}
	}
	if err := (DeliveryPublishResult{Status: PublishPublished}).Validate(); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("published without a link: %v", err)
	}
}
