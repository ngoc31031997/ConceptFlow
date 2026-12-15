package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var fqNow = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

const fqVideo = "sound/v1/m2/video-with-final-audio.mp4"

func fqF(v float64) *float64 { return &v }
func fqI(v int) *int         { return &v }
func fqS(v string) *string   { return &v }
func fqB(v bool) *bool       { return &v }

// fqSpec is the platform spec of a 1080p60 project on a 180–300 s format.
func fqSpec(t *testing.T, quality string) FinalQCPlatformSpec {
	t.Helper()
	spec, err := BuildFinalQCPlatformSpec(PlatformSettings{RenderQuality: quality, VideoOutputMode: "long", VideoFormatID: "quick_explainer_3min"},
		&VideoFormat{ID: "quick_explainer_3min", Name: "Giải thích nhanh", Version: 1, MinSeconds: 180, MaxSeconds: 300}, DefaultFinalQCThresholds())
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

// fqGoodMeasurements is a 240 s final video that meets the 1080p60 spec.
func fqGoodMeasurements() *FinalQCMeasurements {
	return &FinalQCMeasurements{
		Format: &FQFormatMeasure{FormatName: fqS("mov,mp4,m4a,3gp,3g2,mj2"), DurationSeconds: fqF(240), SizeBytes: fqF(61234567), BitRate: fqF(2041152),
			Faststart: fqB(true), HasVideo: fqB(true), HasAudio: fqB(true)},
		Video: &FQVideoMeasure{CodecName: fqS("h264"), Profile: fqS("High"), PixFmt: fqS("yuv420p"), Width: fqI(1920), Height: fqI(1080),
			FrameRate: fqF(60), DurationSeconds: fqF(240), StartTime: fqF(0)},
		Audio:         &FQAudioMeasure{CodecName: fqS("aac"), SampleRate: fqI(48000), Channels: fqI(2), DurationSeconds: fqF(240.01), StartTime: fqF(0)},
		Loudness:      &FQLoudnessMeasure{IntegratedLUFS: fqF(-14.2), TruePeakDBTP: fqF(-1.3), LoudnessRangeLU: fqF(6.1)},
		BlackSegments: &[]FQBlackSegment{},
	}
}

// fqInput is a draft on sound-mix v1 whose chain is current, the script v2 of
// the shared fixture, one licensed music track, a good measurement and every
// Creator item ticked pass: everything passes.
func fqInput(t *testing.T) FinalQCCheckInput {
	t.Helper()
	spec := fqSpec(t, "1080p60")
	sv := scriptVersion(t, nil)
	expires := "2027-06-01"
	sound := SoundMix{VideoWithFinalAudioPath: fqVideo,
		SourceVersions: SoundSourceVersions{EditManifest: 1, ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: sv.Version},
		AudioTracks: []SoundTrack{
			{TrackID: SoundVoiceTrackID, Type: SoundTrackVoiceover},
			{TrackID: "AUD-MUS-001", Type: SoundTrackMusic, LicenseRef: "LIC-001",
				License: &SoundLicense{Title: "theme", LicenseSource: "Artlist", ExpiresOn: &expires}},
		},
		Measurements: &SoundMeasurements{Clarity: &[]SoundClarity{{LineID: "b1.1", DiffLU: fqF(12)}, {LineID: "b1.2", DiffLU: fqF(8)}, {LineID: "b2.1"}}},
	}
	manifest := EditManifest{RenderSettings: RenderSettings{Quality: "1080p60", FPS: 60},
		Timeline: EditTimeline{TotalSeconds: 240, Clips: []EditClip{
			{ShotID: "SH-001", RecordInSeconds: 0, RecordOutSeconds: 10, TransitionOut: &EditTransition{Type: "dissolve", DurationSeconds: 0.5, TargetShotID: "SH-002"}},
			{ShotID: "SH-002", RecordInSeconds: 10, RecordOutSeconds: 240},
		}},
		Narration: EditNarration{ScriptVersion: sv.Version, Lines: []EditNarrationLine{
			{LineID: "b1.1", StartSeconds: 1}, {LineID: "b1.2", StartSeconds: 5}, {LineID: "b2.1", StartSeconds: 30}}},
	}
	draft := NewFinalQCDraft(spec)
	for _, s := range FinalQCCatalog {
		if s.Kind != FQKindMachine {
			if err := SetFinalQCItem(&draft, s.ItemID, FQResultPass, "", fqNow); err != nil {
				t.Fatal(err)
			}
		}
	}
	finished := fqNow.Add(-time.Hour)
	return FinalQCCheckInput{ProjectID: "p1", Version: 1, Refs: FinalQCRefsOf(1, sound, spec.Hash()),
		Chain:    FinalQCChain{LatestSoundMix: 1, LatestEditManifest: 1, LatestShotReview: 1, LatestAnimation: 1, LatestMotion: 2, LatestScript: sv.Version},
		SoundMix: sound, Manifest: manifest, Script: &sv, CurrentSpec: spec, Draft: draft,
		Measures: []FinalQCMeasureRun{{MeasureNo: 1, Version: 1, Status: BuildReady, VideoPath: fqVideo, Measurements: fqGoodMeasurements(),
			RequestedAt: finished.Add(-time.Minute), FinishedAt: &finished}},
		Thresholds: DefaultFinalQCThresholds(), Now: fqNow, Timeout: FinalQCMeasureTimeout}
}

func fqCodes(checks []FinalQCCheck, level string) map[string][]string {
	out := map[string][]string{}
	for _, c := range checks {
		if level == "" || c.Level == level {
			out[c.Code] = append(out[c.Code], c.Text)
		}
	}
	return out
}

func fqItem(t *testing.T, doc FinalQC, id string) FinalQCItem {
	t.Helper()
	for _, it := range doc.Checklist.All() {
		if it.ItemID == id {
			return it
		}
	}
	t.Fatalf("no item %s", id)
	return FinalQCItem{}
}

func fqMachineIssue(t *testing.T, ev FinalQCEvaluation, itemID string) FinalQCIssue {
	t.Helper()
	for _, is := range ev.Draft.Issues {
		if is.Source == FQSourceMachine && is.ItemIs(itemID) {
			return is
		}
	}
	t.Fatalf("no machine issue on %s: %+v", itemID, ev.Draft.Issues)
	return FinalQCIssue{}
}

func fqHas(t *testing.T, texts []string, want ...string) {
	t.Helper()
	joined := strings.Join(texts, " | ")
	for _, w := range want {
		if !strings.Contains(joined, w) {
			t.Errorf("want %q in %q", w, joined)
		}
	}
}

func TestFinalQCEverythingMetPasses(t *testing.T) {
	ev := EvaluateFinalQC(fqInput(t))
	if ev.Gate != FQGatePass || ev.Changed || len(ev.Draft.Issues) != 0 {
		t.Fatalf("gate %s changed %v issues %+v checks %+v", ev.Gate, ev.Changed, ev.Draft.Issues, ev.Checks)
	}
	if errs, pending, _ := FinalQCCounts(ev.Checks); errs+pending != 0 {
		t.Fatalf("no error or pending expected: %+v", ev.Checks)
	}
	warn := fqCodes(ev.Checks, FQLevelWarn)
	if len(warn[FQRightsNotCovered]) != 1 || len(warn[FQAINotRun]) != 1 {
		t.Errorf("the rights register and the AI not run are always told: %+v", warn)
	}
	doc := ev.Doc
	if len(doc.Checklist.All()) != 15 || len(doc.Checklist.Content) != 3 || len(doc.Checklist.Picture) != 3 || len(doc.Checklist.Audio) != 5 || len(doc.Checklist.Technical) != 4 {
		t.Fatalf("fifteen items in four groups: %+v", doc.Checklist)
	}
	for _, it := range doc.Checklist.All() {
		if it.Required && (!it.Checked || it.Result != FQResultPass) {
			t.Errorf("%s: %s checked %v (%s)", it.ItemID, it.Result, it.Checked, it.Message)
		}
	}
	if doc.Decision.Text != "PASS — mọi mục bắt buộc đạt, không còn lỗi mở." || doc.Measurements == nil || doc.Measurements.MeasureNo != 1 {
		t.Errorf("decision %+v measurements %+v", doc.Decision, doc.Measurements)
	}
	if c := fqItem(t, doc, "C-01"); c.Evidence["question"] != "vì sao?" || c.Evidence["payoff"] != "A" {
		t.Errorf("C-01 shows the central question and its answer: %+v", c.Evidence)
	}
	tr := fqItem(t, doc, "P-03").Evidence["transitions"].([]map[string]any)
	if len(tr) != 1 || tr[0]["from"] != "SH-001" || tr[0]["to"] != "SH-002" || tr[0]["at_seconds"] != 10.0 {
		t.Errorf("P-03 lists the dissolve: %+v", tr)
	}
	cl := fqItem(t, doc, "A-01").Evidence["clarity"].([]SoundClarity)
	if cl[0].LineID != "b1.2" || cl[2].LineID != "b2.1" {
		t.Errorf("A-01 lists the least clear line first, unmeasured last: %+v", cl)
	}
	if c := fqItem(t, doc, "T-01"); c.CheckedBy == nil || *c.CheckedBy != FinalQCMachine || c.CheckedAt == nil {
		t.Errorf("a machine item is checked by the machine at the measurement: %+v", c)
	}
}

func TestFinalQCStepRules(t *testing.T) {
	t.Run("a newer sound-mix", func(t *testing.T) {
		in := fqInput(t)
		in.Chain.LatestSoundMix = 2
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQInputStale], "sound-mix.json đã chốt v2, QC đang dùng v1", "Dùng v2")
		if ev.Gate != FQGateHold {
			t.Errorf("gate %s", ev.Gate)
		}
	})
	t.Run("a newer document in the chain names the step to open", func(t *testing.T) {
		in := fqInput(t)
		in.Chain.LatestEditManifest = 2
		in.Chain.LatestShotReview = 2
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQChain], "edit-manifest.json đã chốt v2", "Mở bước 19", "shot-review.json đã chốt v2", "Mở bước 18")
		if ev.Gate != FQGateHold {
			t.Errorf("gate %s", ev.Gate)
		}
	})
	t.Run("changed project settings", func(t *testing.T) {
		in := fqInput(t)
		in.CurrentSpec = fqSpec(t, "4k60")
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQSpecStale], "chất lượng render: 1080p60 → 4k60", "Dùng thông số mới")
		if ev.Gate != FQGateHold {
			t.Errorf("gate %s", ev.Gate)
		}
	})
}

func TestFinalQCMeasurementState(t *testing.T) {
	t.Run("never measured", func(t *testing.T) {
		in := fqInput(t)
		in.Measures = nil
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelPending)[FQNoMeasure], "Chưa đo video cuối")
		if ev.Gate != FQGateHold || fqItem(t, ev.Doc, "T-01").Result != FQResultPending || ev.Doc.Measurements != nil {
			t.Errorf("gate %s", ev.Gate)
		}
	})
	t.Run("measuring", func(t *testing.T) {
		in := fqInput(t)
		in.Measures = []FinalQCMeasureRun{{MeasureNo: 1, Status: BuildPending, VideoPath: fqVideo, RequestedAt: fqNow.Add(-time.Minute)}}
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelPending)[FQNoMeasure], "Đang đo video cuối.")
		if !ev.MeasureRunning {
			t.Error("a pending measurement in time runs")
		}
	})
	t.Run("the latest failed after a ready one", func(t *testing.T) {
		in := fqInput(t)
		in.Measures = append([]FinalQCMeasureRun{{MeasureNo: 2, Status: BuildFailed, VideoPath: fqVideo, Error: "ffprobe không đọc được file"}}, in.Measures...)
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQMeasureFailed], "Lượt đo #2 lỗi: ffprobe không đọc được file")
		if ev.Gate != FQGateHold {
			t.Errorf("gate %s", ev.Gate)
		}
	})
	t.Run("an overdue measurement fails", func(t *testing.T) {
		in := fqInput(t)
		in.Measures = append([]FinalQCMeasureRun{{MeasureNo: 2, Status: BuildRunning, VideoPath: fqVideo, RequestedAt: fqNow.Add(-time.Hour)}}, in.Measures...)
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQMeasureFailed], "không nhận được kết quả đo sau 15 phút")
	})
	t.Run("a measurement of another video", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].VideoPath = "sound/v1/m1/video-with-final-audio.mp4"
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQMeasureStale], "sound/v1/m1/video-with-final-audio.mp4", "Đo lại")
		if ev.Gate != FQGateHold || fqItem(t, ev.Doc, "A-02").Result != FQResultPending {
			t.Errorf("gate %s", ev.Gate)
		}
	})
	t.Run("a missing measurement is never a pass", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Loudness.TruePeakDBTP = nil
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQMeasureMissing], "Lượt đo #1 thiếu loudness.true_peak_dbtp", "mục A-02")
		if fqItem(t, ev.Doc, "A-02").Result != FQResultPending || ev.Gate != FQGateHold {
			t.Errorf("A-02 %s gate %s", fqItem(t, ev.Doc, "A-02").Result, ev.Gate)
		}
	})
}

func TestFinalQCNarration(t *testing.T) {
	in := fqInput(t)
	in.Manifest.Narration.ScriptVersion = 1
	in.Manifest.Narration.Lines = []EditNarrationLine{{LineID: "b1.2", StartSeconds: 1}, {LineID: "b1.1", StartSeconds: 5}, {LineID: "b9.9", StartSeconds: 9}}
	ev := EvaluateFinalQC(in)
	c := fqItem(t, ev.Doc, "C-03")
	if c.Result != FQResultFail || ev.Gate != FQGateFail {
		t.Fatalf("C-03 %s gate %s", c.Result, ev.Gate)
	}
	fqHas(t, []string{c.Message}, "Lời dẫn dựng theo kịch bản v1, kịch bản chốt là v2.", "Lời dẫn thiếu 1/3 câu của kịch bản: b2.1.",
		"Lời dẫn có câu không thuộc kịch bản v2: b9.9.", "Câu b1.1 đọc ở 5 s, sai thứ tự kịch bản (sau b1.2).")
	is := fqMachineIssue(t, ev, "C-03")
	if is.Severity != FQSeverityMajor || *is.FixStep != 18 || is.Status != FQIssueOpen || is.IssueID != "QC-ISSUE-001" || !ev.Changed {
		t.Errorf("issue %+v", is)
	}
}

func TestFinalQCBlackFrames(t *testing.T) {
	in := fqInput(t)
	*in.Measures[0].Measurements.BlackSegments = []FQBlackSegment{{StartSeconds: 12.0, EndSeconds: 12.4}, {StartSeconds: 50, EndSeconds: 50.05}}
	ev := EvaluateFinalQC(in)
	is := fqMachineIssue(t, ev, "P-01")
	if is.Severity != FQSeverityMinor || *is.FixStep != 17 || is.ShotID == nil || *is.ShotID != "SH-002" || *is.AtSeconds != 12 {
		t.Fatalf("issue %+v", is)
	}
	if !strings.Contains(is.Issue, "Khung đen 12–12,4 s ở SH-002") || strings.Contains(is.Issue, "50") || ev.Gate != FQGateFail {
		t.Fatalf("only the stretch at least 0,1 s long counts: %q gate %s", is.Issue, ev.Gate)
	}
	accepted, err := AcceptFinalQCIssue(is, "Cảnh vũ trụ tối, chủ ý.", fqNow)
	if err != nil {
		t.Fatal(err)
	}
	in.Draft = ev.Draft
	in.Draft.Issues[FinalQCIssueIndex(in.Draft.Issues, is.IssueID)] = accepted
	ev = EvaluateFinalQC(in)
	if p := fqItem(t, ev.Doc, "P-01"); p.Result != FQResultAccepted || !p.Checked || ev.Gate != FQGatePassWithNotes || ev.Changed {
		t.Fatalf("P-01 %+v gate %s changed %v", p, ev.Gate, ev.Changed)
	}
	if ev.Doc.Decision.Text != "PASS WITH NOTES — đạt, kèm 1 lỗi được chấp nhận: QC-ISSUE-001." {
		t.Errorf("decision %q", ev.Doc.Decision.Text)
	}
	if fqCodes(ev.Checks, FQLevelWarn)[FQBlack] == nil {
		t.Error("an accepted failure stays visible as a warning")
	}
	// Measured again with no black stretch: the machine resolves its issue.
	in.Draft = ev.Draft
	*in.Measures[0].Measurements.BlackSegments = []FQBlackSegment{}
	ev = EvaluateFinalQC(in)
	if is := fqMachineIssue(t, ev, "P-01"); is.Status != FQIssueResolved || !ev.Changed || ev.Gate != FQGatePass {
		t.Errorf("issue %+v gate %s", is, ev.Gate)
	}
}

func TestFinalQCAudioRules(t *testing.T) {
	t.Run("true peak over the ceiling is major and can be accepted with a note", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Loudness.TruePeakDBTP = fqF(-0.4)
		ev := EvaluateFinalQC(in)
		is := fqMachineIssue(t, ev, "A-02")
		fqHas(t, []string{is.Issue}, "True peak -0,4 dBTP vượt trần -1 dBTP")
		if is.Severity != FQSeverityMajor || *is.FixStep != 19 {
			t.Errorf("issue %+v", is)
		}
		accepted, err := AcceptFinalQCIssue(is, "Nghe thử không méo.", fqNow)
		if err != nil {
			t.Fatalf("accept a major issue: %v", err)
		}
		in.Draft = ev.Draft
		in.Draft.Issues[FinalQCIssueIndex(in.Draft.Issues, is.IssueID)] = accepted
		ev = EvaluateFinalQC(in)
		if a := fqItem(t, ev.Doc, "A-02"); a.Result != FQResultAccepted || a.Note != "Nghe thử không méo." || ev.Gate != FQGatePassWithNotes {
			t.Errorf("A-02 %+v gate %s", a, ev.Gate)
		}
		if p := finalQCIssueProblems(ev.Draft.Issues[0]); len(p) != 0 {
			t.Errorf("an accepted major issue with a note is valid: %v", p)
		}
		// Measured again with another peak: the Creator accepted another message.
		in.Draft = ev.Draft
		in.Measures[0].Measurements.Loudness.TruePeakDBTP = fqF(-0.2)
		ev = EvaluateFinalQC(in)
		if is := fqMachineIssue(t, ev, "A-02"); is.Status != FQIssueOpen || is.Note != "Nghe thử không méo." || ev.Gate != FQGateFail {
			t.Errorf("issue %+v gate %s", is, ev.Gate)
		}
	})
	t.Run("loudness off target is minor", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Loudness.IntegratedLUFS = fqF(-16)
		ev := EvaluateFinalQC(in)
		is := fqMachineIssue(t, ev, "A-03")
		fqHas(t, []string{is.Issue}, "Độ to -16 LUFS, mục tiêu -14 LUFS (± 1,5 LU)")
		if is.Severity != FQSeverityMinor {
			t.Errorf("issue %+v", is)
		}
	})
	t.Run("no sound", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Format.HasAudio = fqB(false)
		in.Measures[0].Measurements.Audio = nil
		ev := EvaluateFinalQC(in)
		fqHas(t, []string{fqMachineIssue(t, ev, "A-05").Issue}, "Video không có tiếng.")
		fqHas(t, []string{fqItem(t, ev.Doc, "T-03").Message}, "Không có luồng tiếng")
	})
	t.Run("sound off the picture", func(t *testing.T) {
		in := fqInput(t)
		m := in.Measures[0].Measurements
		m.Audio.StartTime, m.Audio.DurationSeconds = fqF(0.05), fqF(239.5)
		ev := EvaluateFinalQC(in)
		fqHas(t, []string{fqMachineIssue(t, ev, "A-05").Issue}, "Tiếng lệch hình 50 ms (ngưỡng 20 ms).", "Tiếng dài 239,5 s, hình 240 s.")
	})
}

func TestFinalQCLicence(t *testing.T) {
	in := fqInput(t)
	expired, soon := "2026-12-01", "2026-12-20"
	in.SoundMix.AudioTracks = append(in.SoundMix.AudioTracks,
		SoundTrack{TrackID: "AUD-SFX-001", Type: SoundTrackSFX},
		SoundTrack{TrackID: "AUD-SFX-002", Type: SoundTrackSFX, LicenseRef: "LIC-2", License: &SoundLicense{LicenseSource: "x", ExpiresOn: &expired}},
		SoundTrack{TrackID: "AUD-MUS-002", Type: SoundTrackMusic, LicenseRef: "LIC-3", License: &SoundLicense{LicenseSource: "x", ExpiresOn: &soon, RequiresAttribution: true}})
	ev := EvaluateFinalQC(in)
	is := fqMachineIssue(t, ev, "A-04")
	fqHas(t, []string{is.Issue}, "AUD-SFX-001 · chưa có mã giấy phép.", "AUD-SFX-002 · giấy phép LIC-2 đã hết hạn 01/12/2026.",
		"AUD-MUS-002 · cần ghi công nhưng chưa có câu ghi công.")
	if is.Severity != FQSeverityCritical {
		t.Errorf("a missing or expired licence is critical: %+v", is)
	}
	warn := fqCodes(ev.Checks, FQLevelWarn)
	fqHas(t, warn[FQLicenseSoon], "AUD-MUS-002 · giấy phép LIC-3 hết hạn 20/12/2026")
	fqHas(t, warn[FQAttribution], "AUD-MUS-002 cần ghi công")

	only := fqInput(t)
	only.SoundMix.AudioTracks[1].License.RequiresAttribution = true
	if is := fqMachineIssue(t, EvaluateFinalQC(only), "A-04"); is.Severity != FQSeverityMajor {
		t.Errorf("a missing attribution alone is major: %+v", is)
	}
	today := fqInput(t)
	day := "2026-12-06"
	today.SoundMix.AudioTracks[1].License.ExpiresOn = &day
	if r := fqItem(t, EvaluateFinalQC(today).Doc, "A-04").Result; r != FQResultPass {
		t.Errorf("a licence that ends today is still valid today: %s", r)
	}
	today.Now = fqNow.Add(24 * time.Hour)
	if r := fqItem(t, EvaluateFinalQC(today).Doc, "A-04").Result; r != FQResultFail {
		t.Errorf("the day after, it is expired: %s", r)
	}
}

func TestFinalQCTechnicalRules(t *testing.T) {
	t.Run("resolution", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Video.Width, in.Measures[0].Measurements.Video.Height = fqI(1280), fqI(720)
		in.Manifest.RenderSettings.Quality = "720p30"
		is := fqMachineIssue(t, EvaluateFinalQC(in), "T-01")
		fqHas(t, []string{is.Issue}, "Video 1280×720, nền tảng cần 1920×1080 (1080p60).", "đặt lại chất lượng 720p30")
		if is.Severity != FQSeverityMajor || *is.FixStep != 16 {
			t.Errorf("issue %+v", is)
		}
	})
	t.Run("frame rate", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Video.FrameRate = fqF(59.94)
		if r := fqItem(t, EvaluateFinalQC(in).Doc, "T-02").Result; r != FQResultPass {
			t.Errorf("59,94 fps is within 0,5 of 60: %s", r)
		}
		in.Measures[0].Measurements.Video.FrameRate = fqF(30)
		fqHas(t, []string{fqMachineIssue(t, EvaluateFinalQC(in), "T-02").Issue}, "Video 30 fps, nền tảng cần 60 fps (1080p60).")
	})
	t.Run("codec", func(t *testing.T) {
		in := fqInput(t)
		m := in.Measures[0].Measurements
		m.Video.CodecName, m.Video.PixFmt, m.Audio.CodecName, m.Format.Faststart = fqS("hevc"), fqS("yuv444p"), fqS("opus"), fqB(false)
		fqHas(t, []string{fqMachineIssue(t, EvaluateFinalQC(in), "T-03").Issue}, "Hình mã hevc, cần h264.", "pix_fmt yuv444p, cần yuv420p",
			"Tiếng mã opus 48000 Hz, cần aac 48000 Hz.", "File thiếu +faststart")
	})
	t.Run("a video stream failure is fixed at step 18, which encodes it", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Video.PixFmt = fqS("yuvj420p")
		is := fqMachineIssue(t, EvaluateFinalQC(in), "T-03")
		if *is.FixStep != 18 || is.Action != "Sửa ở bước 18 rồi chốt lại tới bước 19." {
			t.Errorf("a pix_fmt failure sends the Creator to step 18, got step %d, action %q", *is.FixStep, is.Action)
		}
	})
	t.Run("an audio or file failure is fixed at step 19", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Format.Faststart = fqB(false)
		is := fqMachineIssue(t, EvaluateFinalQC(in), "T-03")
		if *is.FixStep != 19 || is.Action != "Sửa ở bước 19 rồi chốt lại tới bước 19." {
			t.Errorf("a faststart failure sends the Creator to step 19, got step %d, action %q", *is.FixStep, is.Action)
		}
	})
	t.Run("an open machine issue follows the step its failure now points to", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Video.PixFmt = fqS("yuvj420p")
		ev := EvaluateFinalQC(in)
		for i, is := range ev.Draft.Issues {
			if is.ItemIs("T-03") {
				ev.Draft.Issues[i].FixStep, ev.Draft.Issues[i].Action = fqI(19), "Sửa ở bước 19 rồi chốt lại tới bước 19."
			}
		}
		in.Draft = ev.Draft
		again := EvaluateFinalQC(in)
		is := fqMachineIssue(t, again, "T-03")
		if !again.Changed || *is.FixStep != 18 || is.Action != "Sửa ở bước 18 rồi chốt lại tới bước 19." {
			t.Errorf("the issue moves to step 18 and the draft changes, got step %d, action %q, changed %v", *is.FixStep, is.Action, again.Changed)
		}
	})
	t.Run("length outside the format only warns", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Format.DurationSeconds = fqF(26)
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelWarn)[FQDurationRange], "Video dài 26 s, định dạng “Giải thích nhanh” cho phép 180–300 s.")
		if ev.Gate != FQGatePass || fqItem(t, ev.Doc, "T-04").Required {
			t.Errorf("T-04 is not required, gate %s", ev.Gate)
		}
		for _, is := range ev.Draft.Issues {
			if is.ItemIs("T-04") {
				t.Errorf("T-04 raises no issue: %+v", is)
			}
		}
	})
	t.Run("a project without a format has no range", func(t *testing.T) {
		in := fqInput(t)
		spec, err := BuildFinalQCPlatformSpec(PlatformSettings{RenderQuality: "1080p60", VideoOutputMode: "long"}, nil, DefaultFinalQCThresholds())
		if err != nil {
			t.Fatal(err)
		}
		in.Draft.PlatformSpec, in.CurrentSpec, in.Refs.PlatformSpec = spec, spec, spec.Hash()
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelWarn)[FQDurationRange], "chưa chọn định dạng video")
		if ev.Gate != FQGatePass || spec.MinSeconds != nil {
			t.Errorf("gate %s spec %+v", ev.Gate, spec)
		}
	})
}

func TestFinalQCCreatorItemsAndIssues(t *testing.T) {
	t.Run("an item to tick holds", func(t *testing.T) {
		in := fqInput(t)
		if err := SetFinalQCItem(&in.Draft, "P-02", FQResultPending, "", fqNow); err != nil {
			t.Fatal(err)
		}
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelPending)[FQItemPending], "P-02 (Hình đúng ngôn ngữ hình ảnh đã chốt, không lỗi hiển thị) chưa tick.")
		if ev.Gate != FQGateHold {
			t.Errorf("gate %s", ev.Gate)
		}
	})
	t.Run("a failed item needs an issue", func(t *testing.T) {
		in := fqInput(t)
		_ = SetFinalQCItem(&in.Draft, "P-03", FQResultFail, "", fqNow)
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQItemNoIssue], "P-03 (Kiểm tra chuyển cảnh) không đạt nhưng chưa ghi vấn đề.")
		if ev.Gate != FQGateFail || ev.Doc.Decision.Text != "FAIL — còn mục không đạt chưa ghi vấn đề hoặc vấn đề chưa hợp lệ." {
			t.Errorf("gate %s %q", ev.Gate, ev.Doc.Decision.Text)
		}
	})
	t.Run("an open issue fails, resolved asks for a new look, accepted passes with notes", func(t *testing.T) {
		in := fqInput(t)
		_ = SetFinalQCItem(&in.Draft, "P-03", FQResultFail, "", fqNow)
		item := "P-03"
		is, err := NewCreatorIssue(&in.Draft, FinalQCIssueInput{ItemID: &item, Severity: FQSeverityMinor, Issue: "SH-002 giật nhẹ.", Action: "Kéo dài dissolve.",
			FixStep: fqI(18), AtSeconds: fqF(10.2)}, in.Manifest, fqNow)
		if err != nil {
			t.Fatal(err)
		}
		if is.Group != FQGroupPicture || is.ShotID == nil || *is.ShotID != "SH-002" || is.IssueID != "QC-ISSUE-001" {
			t.Fatalf("issue %+v", is)
		}
		in.Draft.Issues = append(in.Draft.Issues, is)
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQIssueOpenCode], "QC-ISSUE-001 (minor) còn mở: SH-002 giật nhẹ.")
		if ev.Gate != FQGateFail || ev.Doc.Decision.Text != "FAIL — 1 lỗi còn mở: QC-ISSUE-001." {
			t.Errorf("gate %s %q", ev.Gate, ev.Doc.Decision.Text)
		}
		resolved := FQIssueResolved
		in.Draft.Issues[0], err = EditFinalQCIssue(is, FinalQCIssuePatch{Status: &resolved}, in.Manifest, fqNow)
		if err != nil {
			t.Fatal(err)
		}
		ev = EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelPending)[FQItemRecheck], "P-03 (Kiểm tra chuyển cảnh): vấn đề đã xử lý")
		if ev.Gate != FQGateHold {
			t.Errorf("gate %s", ev.Gate)
		}
		in.Draft.Issues[0], err = AcceptFinalQCIssue(is, "Chấp nhận cho bản đầu.", fqNow)
		if err != nil {
			t.Fatal(err)
		}
		ev = EvaluateFinalQC(in)
		if p := fqItem(t, ev.Doc, "P-03"); p.Result != FQResultAccepted || ev.Gate != FQGatePassWithNotes {
			t.Errorf("P-03 %s gate %s", p.Result, ev.Gate)
		}
	})
	t.Run("an accepted issue without a note is invalid", func(t *testing.T) {
		in := fqInput(t)
		in.Draft.Issues = []FinalQCIssue{{IssueID: "QC-ISSUE-001", Group: FQGroupPicture, Severity: FQSeverityMinor, Issue: "x", Source: FQSourceCreator, Status: FQIssueAccepted}}
		ev := EvaluateFinalQC(in)
		fqHas(t, fqCodes(ev.Checks, FQLevelError)[FQIssueInvalid], "QC-ISSUE-001 được chấp nhận nhưng chưa có ghi chú.")
		if ev.Gate != FQGateFail {
			t.Errorf("gate %s", ev.Gate)
		}
	})
	t.Run("gate order", func(t *testing.T) {
		in := fqInput(t)
		in.Chain.LatestSoundMix = 2
		in.Draft.Issues = []FinalQCIssue{{IssueID: "QC-ISSUE-001", Group: FQGroupPicture, Severity: FQSeverityMajor, Issue: "x", Source: FQSourceCreator, Status: FQIssueOpen}}
		if g := EvaluateFinalQC(in).Gate; g != FQGateHold {
			t.Errorf("stale inputs come before an open issue: %s", g)
		}
		in.Chain.LatestSoundMix = 1
		_ = SetFinalQCItem(&in.Draft, "A-01", FQResultPending, "", fqNow)
		if g := EvaluateFinalQC(in).Gate; g != FQGateFail {
			t.Errorf("an open issue comes before a pending item: %s", g)
		}
	})
}

func TestFinalQCCreatorWritesAreChecked(t *testing.T) {
	d := NewFinalQCDraft(FinalQCPlatformSpec{})
	if err := SetFinalQCItem(&d, "T-01", FQResultPass, "", fqNow); !errors.Is(err, ErrFinalQCMachineItem) || !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("tick a machine item: %v", err)
	}
	if err := SetFinalQCItem(&d, "X-99", FQResultPass, "", fqNow); !errors.Is(err, ErrUnknownFinalQCItem) {
		t.Errorf("unknown item: %v", err)
	}
	if err := SetFinalQCItem(&d, "P-02", "accepted", "", fqNow); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("the Creator sets only pending, pass or fail: %v", err)
	}
	item := "P-02"
	for name, in := range map[string]FinalQCIssueInput{
		"empty text":     {Group: FQGroupPicture, Severity: FQSeverityMinor},
		"bad severity":   {Group: FQGroupPicture, Severity: "low", Issue: "x"},
		"bad fix step":   {Group: FQGroupPicture, Severity: FQSeverityMinor, Issue: "x", FixStep: fqI(5)},
		"negative time":  {Group: FQGroupPicture, Severity: FQSeverityMinor, Issue: "x", AtSeconds: fqF(-1)},
		"item off group": {Group: FQGroupAudio, ItemID: &item, Severity: FQSeverityMinor, Issue: "x"},
	} {
		if _, err := NewCreatorIssue(&d, in, EditManifest{}, fqNow); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if d.NextIssueSeq != 0 {
		t.Errorf("a refused issue takes no number: %d", d.NextIssueSeq)
	}
	machine := FinalQCIssue{IssueID: "QC-ISSUE-001", Source: FQSourceMachine, Severity: FQSeverityMinor, Status: FQIssueOpen, Issue: "x"}
	text := "khác"
	if _, err := EditFinalQCIssue(machine, FinalQCIssuePatch{Issue: &text}, EditManifest{}, fqNow); !errors.Is(err, ErrFinalQCMachineIssue) {
		t.Errorf("edit a machine issue: %v", err)
	}
	machine.Status = FQIssueAccepted
	open := FQIssueOpen
	if is, err := EditFinalQCIssue(machine, FinalQCIssuePatch{Status: &open}, EditManifest{}, fqNow); err != nil || is.Status != FQIssueOpen {
		t.Errorf("an accepted machine issue goes back to open: %+v %v", is, err)
	}
	if _, err := AcceptFinalQCIssue(machine, "  ", fqNow); !errors.Is(err, ErrFinalQCNoteRequired) {
		t.Errorf("accept without a note: %v", err)
	}
}

func TestRefreshFinalQCDraft(t *testing.T) {
	in := fqInput(t)
	_ = SetFinalQCItem(&in.Draft, "P-02", FQResultPass, "đẹp", fqNow)
	in.Draft.Issues = []FinalQCIssue{{IssueID: "QC-ISSUE-001", Status: FQIssueAccepted, Note: "giữ", Severity: FQSeverityMinor}}
	spec := fqSpec(t, "4k60")
	same := RefreshFinalQCDraft(in.Draft, false, spec, fqNow)
	if same.Items["P-02"].Result != FQResultPass || same.Issues[0].Status != FQIssueAccepted || same.PlatformSpec.RenderQuality != "4k60" {
		t.Errorf("a settings refresh keeps the ticks: %+v", same)
	}
	moved := RefreshFinalQCDraft(in.Draft, true, spec, fqNow)
	if st := moved.Items["P-02"]; st.Result != FQResultPending || st.Note != "đẹp" || st.CheckedAt != nil {
		t.Errorf("a new video sends the ticks back to pending, notes kept: %+v", st)
	}
	if is := moved.Issues[0]; is.Status != FQIssueOpen || is.Note != "giữ" {
		t.Errorf("a new video reopens accepted issues, notes kept: %+v", is)
	}
	if in.Draft.Items["P-02"].Result != FQResultPass || in.Draft.Issues[0].Status != FQIssueAccepted {
		t.Error("refresh does not touch the draft it was given")
	}
}

func TestFinalQCAISuggestionWarnings(t *testing.T) {
	in := fqInput(t)
	in.Draft.ContentReview = &FinalQCContentReview{ScriptVersion: 1, InputHash: "old", Note: "",
		Claims: []FinalQCClaim{{ClaimID: "CL-01", Verdict: FQClaimMatch}, {ClaimID: "CL-04", Verdict: FQClaimCheck}}}
	warn := fqCodes(EvaluateFinalQC(in).Checks, FQLevelWarn)
	fqHas(t, warn[FQAIStale], "Gợi ý AI là của kịch bản v1")
	fqHas(t, warn[FQAICheck], "Còn 1 claim AI đánh “cần xem”: CL-04.")
	if warn[FQAINotRun] != nil {
		t.Error("an applied suggestion is a run")
	}
	in.Draft.ContentReview.InputHash = FinalQCContentInputHash(*in.Script, "")
	if fqCodes(EvaluateFinalQC(in).Checks, FQLevelWarn)[FQAIStale] != nil {
		t.Error("a suggestion on the script as it is is not stale")
	}
	in.Draft.ContentReview.Note = "khác"
	if fqCodes(EvaluateFinalQC(in).Checks, FQLevelWarn)[FQAIStale] == nil {
		t.Error("the note is part of the input hash")
	}

	skipped := fqInput(t)
	sv := scriptVersion(t, func(m map[string]any) { m["facts"] = []map[string]any{} })
	skipped.Script = &sv
	fqHas(t, fqCodes(EvaluateFinalQC(skipped).Checks, FQLevelWarn)[FQResearchSkipped], "Bước Nghiên cứu đã bỏ qua")
}

func TestFinalQCGate(t *testing.T) {
	locked := LockFinalQC(EvaluateFinalQC(fqInput(t)).Doc, FQGatePass, "", fqNow)
	chain := FinalQCChain{LatestSoundMix: 1, LatestEditManifest: 1, LatestShotReview: 1, LatestAnimation: 1, LatestMotion: 2, LatestScript: 2}
	for name, c := range map[string]struct {
		in   FinalQCGateInput
		want FinalQCGateResult
	}{
		"locked pass":     {FinalQCGateInput{Latest: &locked, Chain: chain}, FinalQCGateResult{Open: true}},
		"nothing locked":  {FinalQCGateInput{Chain: chain}, FinalQCGateResult{Reason: FQClosedNotLocked}},
		"unlocked again":  {FinalQCGateInput{Latest: &locked, HasDraft: true, Chain: chain}, FinalQCGateResult{Reason: FQClosedReopened}},
		"newer sound-mix": {FinalQCGateInput{Latest: &locked, Chain: FinalQCChain{LatestSoundMix: 2, LatestScript: 2, LatestMotion: 2}}, FinalQCGateResult{Reason: FQClosedStaleSoundMix}},
		"newer script":    {FinalQCGateInput{Latest: &locked, Chain: func() FinalQCChain { c := chain; c.LatestScript = 3; return c }()}, FinalQCGateResult{Reason: FQClosedStaleChain}},
	} {
		if got := FinalQCGate(c.in); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	failed := locked
	failed.Decision.Gate = FQGateFail
	if got := FinalQCGate(FinalQCGateInput{Latest: &failed, Chain: chain}); got.Open {
		t.Error("a document that did not pass never opens step 21")
	}
}

func TestFinalQCLockBlockersAndReport(t *testing.T) {
	ev := EvaluateFinalQC(fqInput(t))
	doc := ev.Doc
	if b := FinalQCLockBlockers(FinalQCLockState{Doc: &doc}); len(b) != 0 {
		t.Fatalf("a passing draft locks: %v", b)
	}
	fail := doc
	fail.Decision.Gate, fail.Decision.MachineGate = FQGateFail, FQGateFail
	if b := FinalQCLockBlockers(FinalQCLockState{Doc: &fail}); len(b) != 0 {
		t.Errorf("the machine's fail never blocks the Creator's lock: %v", b)
	}
	if b := FinalQCLockBlockers(FinalQCLockState{Doc: &fail, MeasureRunning: true, ContentRunning: true}); len(b) != 2 {
		t.Errorf("a measure and an AI review still running block: %v", b)
	}
	if b := FinalQCLockBlockers(FinalQCLockState{}); len(b) != 1 {
		t.Errorf("no draft blocks: %v", b)
	}
	prev := LockFinalQC(doc, FQGatePass, "", fqNow)
	if !SameFinalQC(LockFinalQC(doc, FQGatePass, "khác ghi chú", fqNow), prev) {
		t.Error("the same content and gate again changes nothing")
	}
	if again := LockFinalQC(doc, FQGateFail, "", fqNow); SameFinalQC(again, prev) || !SameFinalQCContent(again, prev) {
		t.Error("another gate on the same content is a change")
	}

	report := FinalQCReport(prev)
	want := "# Final QC Report\nContent:\n- [x] Câu hỏi trung tâm được trả lời\n- [x] Các claim khoa học đã được đối chiếu với nguồn\n- [x] Lời đọc khớp kịch bản đã chốt\nPicture:\n"
	if !strings.HasPrefix(report, want) || !strings.Contains(report, "Technical:\n") ||
		!strings.Contains(report, "- [x] Thời lượng nằm trong khoảng của định dạng video\n") ||
		!strings.HasSuffix(report, "\nDecision: PASS — mọi mục bắt buộc đạt, không còn lỗi mở.\n") || strings.Contains(report, "Notes:") {
		t.Errorf("report:\n%s", report)
	}
	prev.Issues = []FinalQCIssue{{IssueID: "QC-ISSUE-002", Severity: FQSeverityMinor, Issue: "SH-005 giật\nnhẹ.", Note: "Chấp nhận.", Status: FQIssueAccepted}}
	if r := FinalQCReport(prev); !strings.HasSuffix(r, "\nNotes:\n- QC-ISSUE-002 (minor): SH-005 giật nhẹ. — Chấp nhận.\n") {
		t.Errorf("notes block:\n%s", r)
	}
}

func TestFinalQCCreatorDecidesTheGate(t *testing.T) {
	doc := EvaluateFinalQC(fqInput(t)).Doc
	doc.Decision.Gate, doc.Decision.MachineGate = FQGateFail, FQGateFail
	doc.Decision.Text = "FAIL — 1 lỗi còn mở: QC-ISSUE-001."

	same := LockFinalQC(doc, FQGateFail, "", fqNow)
	if same.Decision.Overridden() || same.Decision.Text != doc.Decision.Text {
		t.Errorf("locking the machine's gate keeps its line: %+v", same.Decision)
	}
	over := LockFinalQC(doc, FQGatePass, "Chấp nhận pix_fmt.", fqNow)
	if over.Decision.Gate != FQGatePass || over.Decision.MachineGate != FQGateFail || !over.Decision.Overridden() {
		t.Errorf("the Creator's gate is kept beside the machine's: %+v", over.Decision)
	}
	if want := "PASS — Creator chốt khác đề xuất của máy. Máy: FAIL — 1 lỗi còn mở: QC-ISSUE-001."; over.Decision.Text != want {
		t.Errorf("decision line %q, want %q", over.Decision.Text, want)
	}
	if !strings.Contains(FinalQCReport(over), "\nDecision: "+over.Decision.Text+"\n") {
		t.Error("the report carries the overriding decision line")
	}
	if got := FinalQCGate(FinalQCGateInput{Latest: &over, Chain: FinalQCChain{LatestSoundMix: 1}}); !got.Open {
		t.Errorf("the Creator's pass opens step 21 over the machine's fail: %+v", got)
	}

	legacy := doc
	legacy.Decision.MachineGate = ""
	if l := LockFinalQC(legacy, FQGateFail, "", fqNow); l.Decision.MachineGate != FQGateFail || l.Decision.Overridden() {
		t.Errorf("a document without machine_gate takes the gate as the machine's: %+v", l.Decision)
	}

	for _, g := range []string{FQGatePass, FQGatePassWithNotes, FQGateFail} {
		if err := ValidFinalQCDecision(g); err != nil {
			t.Errorf("%s is a decision: %v", g, err)
		}
	}
	for _, g := range []string{FQGateHold, "", "ok"} {
		if err := ValidFinalQCDecision(g); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%q is not a decision: %v", g, err)
		}
	}
}

func TestFinalQCPlatformSpecAndThresholds(t *testing.T) {
	if _, err := BuildFinalQCPlatformSpec(PlatformSettings{RenderQuality: "8k"}, nil, DefaultFinalQCThresholds()); !errors.Is(err, ErrRenderSettingsUnknown) {
		t.Errorf("an unknown quality: %v", err)
	}
	spec := fqSpec(t, "1080p60")
	if spec.Width != 1920 || spec.Height != 1080 || spec.FPS != 60 || spec.Platform != "youtube" || spec.VideoCodec != "h264" ||
		*spec.MinSeconds != 180 || spec.TruePeakMaxDBTP != -1 || spec.LoudnessTargetLUFS != -14 {
		t.Errorf("spec %+v", spec)
	}
	if err := DefaultFinalQCThresholds().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := DefaultFinalQCThresholds()
	bad.TruePeakMaxDBTP = 0.5
	if bad.Validate() == nil {
		t.Error("a true peak ceiling above −0,1 dBTP is refused")
	}
	plan := BuildFinalQCMeasurePlan("p1", fqVideo, DefaultFinalQCThresholds())
	if plan.VideoPath != "/shared/p1/"+fqVideo || plan.Black != (FQBlackPlan{MinSeconds: 0.1, PixelThreshold: 0.1, PictureThreshold: 0.98}) {
		t.Errorf("plan %+v", plan)
	}
	if (FinalQCMeasureResult{Status: "done"}).Validate() == nil {
		t.Error("a status other than ready or failed is refused")
	}
}

func TestFinalQCCreatorAcceptsAFailedMachineItem(t *testing.T) {
	t.Run("an item with an issue rule accepts its open issues", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Video.PixFmt = fqS("yuvj420p")
		ev := EvaluateFinalQC(in)
		draft := ev.Draft.Copy()
		item := fqItem(t, ev.Doc, "T-03")
		if err := AcceptFinalQCMachineItem(&draft, item, "  ", fqNow); !errors.Is(err, ErrFinalQCNoteRequired) {
			t.Errorf("an empty note: %v", err)
		}
		if err := AcceptFinalQCMachineItem(&draft, item, "YouTube phát được yuvj420p.", fqNow); err != nil {
			t.Fatal(err)
		}
		in.Draft = draft
		ev = EvaluateFinalQC(in)
		t03 := fqItem(t, ev.Doc, "T-03")
		if t03.Result != FQResultAccepted || !t03.Checked || t03.Note != "YouTube phát được yuvj420p." || ev.Gate != FQGatePassWithNotes {
			t.Errorf("T-03 %+v gate %s", t03, ev.Gate)
		}
		if is := fqMachineIssue(t, ev, "T-03"); is.Severity != FQSeverityMajor || is.Status != FQIssueAccepted {
			t.Errorf("the major machine issue is accepted: %+v", is)
		}
		if err := AcceptFinalQCMachineItem(&draft, t03, "lần nữa", fqNow); !errors.Is(err, ErrFinalQCItemNotFailed) {
			t.Errorf("accept an accepted item: %v", err)
		}
		if err := UnacceptFinalQCMachineItem(&draft, t03, fqNow); err != nil {
			t.Fatal(err)
		}
		in.Draft = draft
		ev = EvaluateFinalQC(in)
		if r := fqItem(t, ev.Doc, "T-03").Result; r != FQResultFail || ev.Gate != FQGateFail {
			t.Errorf("unaccepted T-03 %s gate %s", r, ev.Gate)
		}
		if err := UnacceptFinalQCMachineItem(&draft, fqItem(t, ev.Doc, "T-03"), fqNow); !errors.Is(err, ErrFinalQCItemNotAccepted) {
			t.Errorf("unaccept a failed item: %v", err)
		}
	})
	t.Run("an item with no issue rule keeps the acceptance on its message", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Format.DurationSeconds = fqF(320)
		ev := EvaluateFinalQC(in)
		draft := ev.Draft.Copy()
		if err := AcceptFinalQCMachineItem(&draft, fqItem(t, ev.Doc, "T-04"), "Dài hơn 20 s vẫn ổn.", fqNow); err != nil {
			t.Fatal(err)
		}
		if len(draft.Issues) != 0 {
			t.Errorf("T-04 raises no issue: %+v", draft.Issues)
		}
		in.Draft = draft
		ev = EvaluateFinalQC(in)
		t04 := fqItem(t, ev.Doc, "T-04")
		if t04.Result != FQResultAccepted || !t04.Checked || t04.Note != "Dài hơn 20 s vẫn ổn." || t04.CheckedBy == nil || *t04.CheckedBy != FinalQCApprover || ev.Gate != FQGatePass {
			t.Errorf("T-04 %+v gate %s", t04, ev.Gate)
		}
		report := FinalQCReport(LockFinalQC(ev.Doc, FQGatePass, "", fqNow))
		if !strings.Contains(report, "- [x] Thời lượng nằm trong khoảng của định dạng video\n") ||
			!strings.HasSuffix(report, "\nNotes:\n- T-04: "+t04.Message+" — Dài hơn 20 s vẫn ổn.\n") {
			t.Errorf("report:\n%s", report)
		}
		// Measured again at another length: the acceptance named another message.
		in.Measures[0].Measurements.Format.DurationSeconds = fqF(330)
		if r := fqItem(t, EvaluateFinalQC(in).Doc, "T-04").Result; r != FQResultFail {
			t.Errorf("T-04 on a new message reads %s", r)
		}
		in.Measures[0].Measurements.Format.DurationSeconds = fqF(320)
		if err := UnacceptFinalQCMachineItem(&draft, t04, fqNow); err != nil {
			t.Fatal(err)
		}
		if _, ok := draft.Items["T-04"]; ok {
			t.Error("unaccept drops the stored acceptance")
		}
	})
	t.Run("a new video drops the acceptance", func(t *testing.T) {
		in := fqInput(t)
		in.Measures[0].Measurements.Format.DurationSeconds = fqF(320)
		ev := EvaluateFinalQC(in)
		draft := ev.Draft.Copy()
		if err := AcceptFinalQCMachineItem(&draft, fqItem(t, ev.Doc, "T-04"), "ổn", fqNow); err != nil {
			t.Fatal(err)
		}
		if _, ok := RefreshFinalQCDraft(draft, true, in.CurrentSpec, fqNow).Items["T-04"]; ok {
			t.Error("a new video drops the acceptance of a machine item")
		}
		if _, ok := RefreshFinalQCDraft(draft, false, in.CurrentSpec, fqNow).Items["T-04"]; !ok {
			t.Error("the same video keeps it")
		}
	})
	t.Run("refusals", func(t *testing.T) {
		in := fqInput(t)
		ev := EvaluateFinalQC(in)
		draft := ev.Draft.Copy()
		if err := AcceptFinalQCMachineItem(&draft, fqItem(t, ev.Doc, "P-02"), "ghi chú", fqNow); !errors.Is(err, ErrFinalQCNotMachineItem) || !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("a creator item: %v", err)
		}
		if err := AcceptFinalQCMachineItem(&draft, fqItem(t, ev.Doc, "T-01"), "ghi chú", fqNow); !errors.Is(err, ErrFinalQCItemNotFailed) {
			t.Errorf("a passing item: %v", err)
		}
		if err := AcceptFinalQCMachineItem(&draft, FinalQCItem{ItemID: "X-99"}, "ghi chú", fqNow); !errors.Is(err, ErrUnknownFinalQCItem) {
			t.Errorf("an unknown item: %v", err)
		}
	})
}
