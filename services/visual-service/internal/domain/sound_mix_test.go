package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const soundTestProject = "p1"

var soundTestNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func soundPtr[T any](v T) *T { return &v }

// soundTestManifest is a locked edit-manifest v1 of 12 s at 60 fps with two
// shots and one narration line.
func soundTestManifest() EditManifest {
	return EditManifest{PictureLockPath: "edit/v1/b3/picture-lock-v1.mp4", Version: 1,
		Timeline: EditTimeline{TotalSeconds: 12, Clips: []EditClip{
			{ShotID: "SH-001", RecordInSeconds: 0, RecordOutSeconds: 5}, {ShotID: "SH-002", RecordInSeconds: 5, RecordOutSeconds: 12}}},
		Narration: EditNarration{VoiceoverPath: "edit/v1/b3/voiceover-v1.wav",
			Lines: []EditNarrationLine{{LineID: "b1.1", StartSeconds: 0.5, DurationSeconds: 3.2}}},
		Build:          &EditBuildInfo{TimelineHash: "t1", NarrationHash: "n1"},
		RenderSettings: RenderSettings{FPS: 60},
		SourceVersions: EditSourceVersions{ShotReview: 1, AnimationProduction: 1, MotionSpec: 2, Script: 4}}
}

func soundTestAsset(id, kind string, seconds float64) AudioAsset {
	return AudioAsset{AssetID: id, FilePath: AudioFilePath(id, "wav"), State: AudioReady,
		NewAudioAsset: NewAudioAsset{Kind: kind, DurationSeconds: seconds, SHA256: strings.Repeat("a", 64),
			AudioLicense: AudioLicense{Title: id + "-title", LicenseRef: "LIC-" + id, LicenseSource: "Artlist"}}}
}

func soundTestMusic() SoundTrack {
	return SoundTrack{TrackID: "AUD-MUS-001", Type: SoundTrackMusic,
		Source:       SoundTrackSource{Kind: SoundSourceLibrary, AssetID: "AUDLIB-0001", FilePath: AudioFilePath("AUDLIB-0001", "wav")},
		StartSeconds: 0, DurationSeconds: 12, GainDB: -18, FadeInSeconds: 1, FadeOutSeconds: 2, Ducking: true, LicenseRef: "LIC-AUDLIB-0001"}
}

func soundTestMeasurements() *SoundMeasurements {
	return &SoundMeasurements{FinalMixDurationSeconds: soundPtr(12.0), VideoDurationSeconds: soundPtr(12.0), VideoAudioDurationSeconds: soundPtr(12.0),
		PictureLockDurationSeconds: soundPtr(12.0), IntegratedLUFS: soundPtr(-14.2), TruePeakDBTP: soundPtr(-1.3), AVOffsetSeconds: soundPtr(0.0),
		Clarity: &[]SoundClarity{{LineID: "b1.1", StartSeconds: 0.5, EndSeconds: 3.7, VoiceLUFS: soundPtr(-16.0), DiffLU: soundPtr(15.5)}}}
}

// soundTestInput is a clean draft: everything passes but the mix and the approval
// unless ready is set, which adds a ready approved mix of the draft now.
func soundTestInput(ready bool) SoundCheckInput {
	m := soundTestManifest()
	d := NewSoundDraft(1, m)
	d.AudioTracks = append(d.AudioTracks, soundTestMusic())
	in := SoundCheckInput{ProjectID: soundTestProject, Version: 1, Refs: SoundRefsOf(1, m),
		Chain:    SoundChain{LatestEditManifest: 1, LatestShotReview: 1, LatestAnimation: 1, LatestMotion: 2, LatestScript: 4},
		Manifest: m, Draft: d, Assets: map[string]AudioAsset{"AUDLIB-0001": soundTestAsset("AUDLIB-0001", AudioKindMusic, 60)},
		Thresholds: DefaultSoundThresholds(), Now: soundTestNow, Timeout: SoundMixTimeout}
	if ready {
		in.Mixes = []SoundMixRun{soundTestRun(in, 2)}
		in.Draft.Approval = &SoundApproval{ApprovedBy: SoundApprover, MixNo: 2}
	}
	return in
}

func soundTestRun(in SoundCheckInput, n int) SoundMixRun {
	return SoundMixRun{MixNo: n, Version: 1, Status: BuildReady, MixHash: SoundMixHash(in.Manifest, in.Draft.AudioTracks, in.Draft.MixSettings),
		Plan:         BuildSoundMixPlan(in.ProjectID, 1, n, in.Manifest, in.Draft.AudioTracks, in.Draft.MixSettings),
		Measurements: soundTestMeasurements(), RequestedAt: soundTestNow.Add(-time.Minute)}
}

// findings returns the checks with code.
func soundFindings(checks []SoundCheck, code string) []SoundCheck {
	out := []SoundCheck{}
	for _, c := range checks {
		if c.Code == code {
			out = append(out, c)
		}
	}
	return out
}

func TestSoundChecks_CleanDraftWithApprovedMixHasNoFinding(t *testing.T) {
	if got := SoundChecks(soundTestInput(true)); len(got) != 0 {
		t.Fatalf("a clean draft with a current approved mix should pass every rule, got %+v", got)
	}
}

func TestSoundChecks_EachRuleFails(t *testing.T) {
	cases := []struct {
		name, code, level, text string
		blocks                  bool
		change                  func(in *SoundCheckInput)
	}{
		{"newer edit-manifest", SMInputStale, SoundLevelError, "Dùng v2", true, func(in *SoundCheckInput) { in.Chain.LatestEditManifest = 2 }},
		{"newer shot-review", SMChain, SoundLevelError, "Mở bước 18", true, func(in *SoundCheckInput) { in.Chain.LatestShotReview = 2 }},
		{"no stem", SMVoiceMissing, SoundLevelError, "không có stem", true, func(in *SoundCheckInput) { in.Manifest.Narration.VoiceoverPath = "" }},
		{"no voice track", SMVoiceMissing, SoundLevelError, "Thiếu track lời dẫn", true, func(in *SoundCheckInput) {
			in.Draft.AudioTracks = in.Draft.AudioTracks[1:]
		}},
		{"start at the end", SMTrack, SoundLevelError, "ngoài picture lock", true, func(in *SoundCheckInput) { in.Draft.AudioTracks[1].StartSeconds = 12 }},
		{"cut past the file", SMTrack, SoundLevelError, "vượt độ dài file 60", true, func(in *SoundCheckInput) {
			in.Draft.AudioTracks[1].SourceInSeconds, in.Draft.AudioTracks[1].DurationSeconds = 50, 20
		}},
		{"gain +15", SMTrack, SoundLevelError, "gain 15 dB", true, func(in *SoundCheckInput) { in.Draft.AudioTracks[1].GainDB = 15 }},
		{"fades longer than the track", SMTrack, SoundLevelError, "fade vào + fade ra", true, func(in *SoundCheckInput) {
			in.Draft.AudioTracks[1].DurationSeconds, in.Draft.AudioTracks[1].FadeInSeconds, in.Draft.AudioTracks[1].FadeOutSeconds = 1.5, 1, 1
		}},
		{"ducking on sfx", SMTrack, SoundLevelError, "ducking chỉ dùng cho nhạc", true, func(in *SoundCheckInput) {
			in.Draft.AudioTracks[1].Type = SoundTrackSFX
			a := in.Assets["AUDLIB-0001"]
			a.Kind = AudioKindSFX
			in.Assets["AUDLIB-0001"] = a
		}},
		{"sfx on a music file", SMTrack, SoundLevelError, "không khớp file kho", true, func(in *SoundCheckInput) {
			in.Draft.AudioTracks[1].Type, in.Draft.AudioTracks[1].Ducking = SoundTrackSFX, false
		}},
		{"voice track moved", SMTrack, SoundLevelError, "track lời dẫn phải bắt đầu ở 0", true, func(in *SoundCheckInput) { in.Draft.AudioTracks[0].StartSeconds = 1 }},
		{"too many tracks", SMTrack, SoundLevelError, "tối đa 1", true, func(in *SoundCheckInput) { in.Thresholds.MaxTracks = 1 }},
		{"no licence ref", SMLicense, SoundLevelError, "license_ref", true, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.LicenseRef = "" }) }},
		{"no licence source", SMLicense, SoundLevelError, "thiếu nguồn", true, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.LicenseSource = "" }) }},
		{"expired", SMLicense, SoundLevelError, "hết hạn 01/12/2026", true, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.ExpiresOn = "2026-12-01" }) }},
		{"deleted file", SMLicense, SoundLevelError, "không còn trong kho", true, func(in *SoundCheckInput) { delete(in.Assets, "AUDLIB-0001") }},
		{"uploading file", SMLicense, SoundLevelError, "chưa tải xong", true, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.State = AudioUploading }) }},
		{"anchor shot gone", SMSync, SoundLevelError, "không còn trong picture lock", true, func(in *SoundCheckInput) {
			in.Draft.AudioTracks[1].Anchor = &SoundAnchor{ShotID: "SH-009"}
		}},
		{"audio off picture", SMSync, SoundLevelError, "50 ms", false, func(in *SoundCheckInput) { in.Mixes[0].Measurements.AVOffsetSeconds = soundPtr(0.05) }},
		{"never mixed", SMNoMix, SoundLevelPending, "Chưa mix", false, func(in *SoundCheckInput) { in.Mixes = nil }},
		{"latest failed", SMMixFailed, SoundLevelError, "Bản mix m3 lỗi: ffmpeg hỏng", false, func(in *SoundCheckInput) {
			in.Mixes = append([]SoundMixRun{{MixNo: 3, Version: 1, Status: BuildFailed, Error: "ffmpeg hỏng"}}, in.Mixes...)
		}},
		{"timed out", SMMixFailed, SoundLevelError, "20 phút", false, func(in *SoundCheckInput) {
			in.Mixes = append([]SoundMixRun{{MixNo: 3, Version: 1, Status: BuildPending, RequestedAt: soundTestNow.Add(-time.Hour)}}, in.Mixes...)
		}},
		{"gain changed after mix", SMMixStale, SoundLevelError, "(track đã đổi)", false, func(in *SoundCheckInput) { in.Draft.AudioTracks[1].GainDB = -20 }},
		{"ducking changed after mix", SMMixStale, SoundLevelError, "(thông số mix đã đổi)", false, func(in *SoundCheckInput) { in.Draft.MixSettings.DuckingDB = -10 }},
		{"picture lock refreshed", SMMixStale, SoundLevelError, "picture lock", false, func(in *SoundCheckInput) {
			in.Manifest.PictureLockPath = "edit/v2/b1/picture-lock-v2.mp4"
		}},
		{"true peak missing", SMMeasureMissing, SoundLevelError, "true_peak_dbtp", false, func(in *SoundCheckInput) { in.Mixes[0].Measurements.TruePeakDBTP = nil }},
		{"clipping", SMClip, SoundLevelError, "True peak -0,2 dBTP vượt trần -1 dBTP", false, func(in *SoundCheckInput) { in.Mixes[0].Measurements.TruePeakDBTP = soundPtr(-0.2) }},
		{"too quiet", SMLoudness, SoundLevelError, "Loudness -16 LUFS", false, func(in *SoundCheckInput) { in.Mixes[0].Measurements.IntegratedLUFS = soundPtr(-16.0) }},
		{"voice a bit low", SMClarity, SoundLevelWarn, "cao hơn nền 8 LU", false, func(in *SoundCheckInput) { (*in.Mixes[0].Measurements.Clarity)[0].DiffLU = soundPtr(8.0) }},
		{"voice not heard", SMVoiceSilent, SoundLevelError, "b1.1 (0,5–3,7 s): không nghe thấy lời đọc", false, func(in *SoundCheckInput) {
			c := &(*in.Mixes[0].Measurements.Clarity)[0]
			c.VoiceLUFS, c.DiffLU, c.Note = nil, nil, "không nghe thấy lời đọc"
		}},
		{"voice buried", SMClarity, SoundLevelError, "b1.1 (0,5–3,7 s): lời đọc chỉ cao hơn nhạc và hiệu ứng 4 LU", false, func(in *SoundCheckInput) {
			(*in.Mixes[0].Measurements.Clarity)[0].DiffLU = soundPtr(4.0)
		}},
		{"mix longer than picture", SMDuration, SoundLevelError, "final-mix.wav dài 12,05 s", false, func(in *SoundCheckInput) {
			in.Mixes[0].Measurements.FinalMixDurationSeconds = soundPtr(12.05)
		}},
		{"video audio shorter", SMDuration, SoundLevelError, "Âm thanh trong video dài 11,9 s", false, func(in *SoundCheckInput) {
			in.Mixes[0].Measurements.VideoAudioDurationSeconds = soundPtr(11.9)
		}},
		{"not approved", SMNotReviewed, SoundLevelPending, "m2", false, func(in *SoundCheckInput) { in.Draft.Approval = nil }},
		{"approved an older mix", SMNotReviewed, SoundLevelPending, "m3", false, func(in *SoundCheckInput) {
			in.Mixes = append([]SoundMixRun{soundTestRun(*in, 3)}, in.Mixes...)
		}},
		{"music past the end", SMTrackTrim, SoundLevelWarn, "kéo tới 15 s", false, func(in *SoundCheckInput) { in.Draft.AudioTracks[1].DurationSeconds = 15 }},
		{"timeline changed", SMTimingReview, SoundLevelWarn, "theo picture lock v1; timeline đã đổi ở v1", false, func(in *SoundCheckInput) {
			in.Draft.TimingReview["AUD-MUS-001"] = 1
		}},
		{"licence soon", SMLicenseSoon, SoundLevelWarn, "hết hạn 16/12/2026", false, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.ExpiresOn = "2026-12-16" }) }},
		{"attribution", SMAttribution, SoundLevelWarn, "“Music: Theme”", false, func(in *SoundCheckInput) {
			setAsset(in, func(a *AudioAsset) { a.RequiresAttribution, a.AttributionText = true, "Music: Theme" })
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := soundTestInput(true)
			c.change(&in)
			got := soundFindings(SoundChecks(in), c.code)
			if len(got) == 0 {
				t.Fatalf("want a %s finding, got %+v", c.code, SoundChecks(in))
			}
			f := got[0]
			if f.Level != c.level || !strings.Contains(f.Text, c.text) || f.BlocksMix != c.blocks {
				t.Errorf("want %s level %s blocks=%v with %q, got %+v", c.code, c.level, c.blocks, c.text, f)
			}
		})
	}
}

func setAsset(in *SoundCheckInput, f func(a *AudioAsset)) {
	a := in.Assets["AUDLIB-0001"]
	f(&a)
	in.Assets["AUDLIB-0001"] = a
}

func TestSoundChecks_RulesThatPassOnTheirEdge(t *testing.T) {
	cases := []struct {
		name   string
		code   string
		change func(in *SoundCheckInput)
	}{
		{"licence edited after mix keeps the mix", SMMixStale, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.LicenseRef = "LIC-NEW" }) }},
		{"silent bed is skipped", SMClarity, func(in *SoundCheckInput) { (*in.Mixes[0].Measurements.Clarity)[0].DiffLU = nil }},
		{"silent bed is not a silent voice", SMVoiceSilent, func(in *SoundCheckInput) {
			c := &(*in.Mixes[0].Measurements.Clarity)[0]
			c.BedLUFS, c.DiffLU = nil, nil
		}},
		{"short line is not a silent voice", SMVoiceSilent, func(in *SoundCheckInput) {
			(*in.Mixes[0].Measurements.Clarity)[0] = SoundClarity{LineID: "b1.1", StartSeconds: 0.5, EndSeconds: 0.8, Note: "câu quá ngắn"}
		}},
		{"licence expires today is still valid", SMLicense, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.ExpiresOn = "2026-12-06" }) }},
		{"licence in 60 days", SMLicenseSoon, func(in *SoundCheckInput) { setAsset(in, func(a *AudioAsset) { a.ExpiresOn = "2027-02-04" }) }},
		{"one frame off", SMDuration, func(in *SoundCheckInput) { in.Mixes[0].Measurements.FinalMixDurationSeconds = soundPtr(12.0 + 1.0/60) }},
		{"anchored track is not re-timed", SMTimingReview, func(in *SoundCheckInput) {
			in.Draft.TimingReview["AUD-MUS-001"] = 1
			in.Draft.AudioTracks[1].Anchor = &SoundAnchor{ShotID: "SH-001"}
		}},
		{"a ready mix after a failed one", SMMixFailed, func(in *SoundCheckInput) {
			in.Mixes = append(in.Mixes, SoundMixRun{MixNo: 1, Version: 1, Status: BuildFailed, Error: "x"})
		}},
		{"a cancelled mix is ignored", SMMixFailed, func(in *SoundCheckInput) {
			in.Mixes = append([]SoundMixRun{{MixNo: 3, Version: 1, Status: BuildCancelled}}, in.Mixes...)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := soundTestInput(true)
			c.change(&in)
			if got := soundFindings(SoundChecks(in), c.code); len(got) > 0 {
				t.Errorf("want no %s finding, got %+v", c.code, got)
			}
		})
	}
}

func TestSoundChecks_MissingMeasurementsNeverPass(t *testing.T) {
	in := soundTestInput(true)
	in.Mixes[0].Measurements = nil
	checks := SoundChecks(in)
	got := soundFindings(checks, SMMeasureMissing)
	if len(got) != 1 || !strings.Contains(got[0].Text, "integrated_lufs") || !strings.Contains(got[0].Text, "clarity") {
		t.Fatalf("a ready mix with no measurements must be SM-MEASURE-MISSING naming them, got %+v", checks)
	}
	if errs, _, _ := SoundCounts(checks); errs == 0 {
		t.Error("missing measurements must count as an error")
	}
}

func TestSoundLockBlockers(t *testing.T) {
	in := soundTestInput(true)
	doc := BuildSoundMix(SoundDocInput{ProjectID: soundTestProject, Version: 1, Refs: in.Refs, Manifest: in.Manifest, Draft: in.Draft,
		Assets: in.Assets, Mix: in.MixState().LatestReady})
	if b, _ := SoundLockBlockers(SoundLockState{Draft: &doc, Checks: SoundChecks(in)}); len(b) != 0 {
		t.Fatalf("a clean approved draft locks, got %v", b)
	}
	locked, err := LockSoundMix(doc, soundTestNow, in.Assets)
	if err != nil {
		t.Fatal(err)
	}
	b, only := SoundLockBlockers(SoundLockState{Draft: &doc, Previous: &locked})
	if !only || len(b) != 1 {
		t.Errorf("a draft equal to the locked version is only 'nothing changed', got %v %v", b, only)
	}
	in.Draft.Approval = nil
	b, _ = SoundLockBlockers(SoundLockState{Draft: &doc, Checks: SoundChecks(in), MixRunning: true})
	if len(b) != 2 || !strings.Contains(b[0], "Chưa nghe duyệt") || b[1] != "Đang mix." {
		t.Errorf("an unapproved draft with a mix running: %v", b)
	}
}

func TestLockSoundMix_SnapshotsTheLicence(t *testing.T) {
	in := soundTestInput(true)
	setAsset(&in, func(a *AudioAsset) {
		a.ExpiresOn, a.RequiresAttribution, a.AttributionText = "2027-06-01", true, "Music: Theme"
	})
	doc := BuildSoundMix(SoundDocInput{ProjectID: soundTestProject, Version: 1, Refs: in.Refs, Manifest: in.Manifest, Draft: in.Draft, Assets: in.Assets,
		Mix: in.MixState().LatestReady})
	if doc.AudioTracks[1].License != nil || doc.FinalMixPath != "" && doc.Mix == nil {
		t.Fatalf("a draft document carries no licence snapshot: %+v", doc.AudioTracks[1])
	}
	locked, err := LockSoundMix(doc, soundTestNow, in.Assets)
	if err != nil {
		t.Fatal(err)
	}
	l := locked.AudioTracks[1].License
	if locked.Status != SoundLocked || l == nil || l.ExpiresOn == nil || *l.ExpiresOn != "2027-06-01" || l.AttributionText != "Music: Theme" ||
		l.Title != "AUDLIB-0001-title" || locked.AudioTracks[0].License != nil {
		t.Fatalf("locked tracks: %+v", locked.AudioTracks)
	}
	delete(in.Assets, "AUDLIB-0001")
	if _, err := LockSoundMix(doc, soundTestNow, in.Assets); !errors.Is(err, ErrAudioAssetNotFound) {
		t.Errorf("a lock without the file's licence must fail, got %v", err)
	}
}

func TestSoundMixHash_IgnoresLicencesAndTrackOrder(t *testing.T) {
	in := soundTestInput(false)
	h := SoundMixHash(in.Manifest, in.Draft.AudioTracks, in.Draft.MixSettings)
	tracks := append([]SoundTrack{}, in.Draft.AudioTracks...)
	tracks[1].LicenseRef, tracks[1].License = "OTHER", &SoundLicense{Title: "x"}
	tracks[0], tracks[1] = tracks[1], tracks[0]
	if SoundMixHash(in.Manifest, tracks, in.Draft.MixSettings) != h {
		t.Error("licences and track order must not change the mix hash")
	}
	m := in.Manifest
	m.Build = &EditBuildInfo{NarrationHash: "n2"}
	if SoundMixHash(m, in.Draft.AudioTracks, in.Draft.MixSettings) == h {
		t.Error("a new narration must change the mix hash")
	}
}

func TestBuildSoundMixPlan(t *testing.T) {
	in := soundTestInput(false)
	in.Manifest.Narration.Lines = append(in.Manifest.Narration.Lines,
		EditNarrationLine{LineID: "b2.1", StartSeconds: 10, DurationSeconds: 2.0005}, EditNarrationLine{LineID: "b3.1", StartSeconds: 12, DurationSeconds: 1})
	in.Draft.AudioTracks[0].GainDB = -2
	p := BuildSoundMixPlan(soundTestProject, 1, 2, in.Manifest, in.Draft.AudioTracks, in.Draft.MixSettings)
	if p.Output.Dir != "/shared/p1/sound/v1/m2" || p.Output.MixName != SoundMixName || p.Output.VideoName != SoundVideoName ||
		p.PictureLock.VideoPath != "/shared/p1/edit/v1/b3/picture-lock-v1.mp4" || p.PictureLock.FPS != 60 || p.PictureLock.DurationSeconds != 12 {
		t.Fatalf("output and picture: %+v %+v", p.Output, p.PictureLock)
	}
	if p.Voiceover.Path != "/shared/p1/edit/v1/b3/voiceover-v1.wav" || p.Voiceover.GainDB != -2 || p.Voiceover.HighpassHz != 80 {
		t.Errorf("voiceover: %+v", p.Voiceover)
	}
	if len(p.Tracks) != 1 || p.Tracks[0].Path != "/shared/audio-library/AUDLIB-0001/source.wav" || !p.Tracks[0].Ducking {
		t.Errorf("tracks hold music and effects only, with absolute library paths: %+v", p.Tracks)
	}
	if len(p.NarrationWindows) != 2 || p.NarrationWindows[1].EndSeconds != 12 {
		t.Errorf("windows are cut at the end and a line after it is dropped: %+v", p.NarrationWindows)
	}
	if p.Ducking != (SoundMixDucking{DB: -8, AttackSeconds: 0.2, ReleaseSeconds: 0.4}) {
		t.Errorf("ducking: %+v", p.Ducking)
	}
}

func TestRefreshSoundDraft(t *testing.T) {
	oldM := soundTestManifest()
	d := NewSoundDraft(1, oldM)
	d.AudioTracks[0].GainDB = -3
	anchored := soundTestMusic()
	anchored.TrackID, anchored.Type, anchored.Anchor, anchored.StartSeconds = "AUD-SFX-001", SoundTrackSFX, &SoundAnchor{ShotID: "SH-002", OffsetSeconds: 0.5}, 5.5
	d.AudioTracks = append(d.AudioTracks, soundTestMusic(), anchored)
	d.Approval = &SoundApproval{MixNo: 1}

	m := soundTestManifest()
	m.Timeline.TotalSeconds = 14
	m.Timeline.Clips[1].RecordInSeconds, m.Timeline.Clips[1].RecordOutSeconds = 7, 14
	m.Narration.VoiceoverPath = "edit/v2/b1/voiceover-v2.wav"
	m.Build = &EditBuildInfo{TimelineHash: "t2"}
	got := RefreshSoundDraft(d, 1, oldM, 2, m)
	v := got.AudioTracks[0]
	if v.Source.EditManifestVersion != 2 || v.Source.FilePath != m.Narration.VoiceoverPath || v.DurationSeconds != 14 || v.GainDB != -3 {
		t.Errorf("narration follows the new stem and keeps its gain: %+v", v)
	}
	if got.AudioTracks[2].StartSeconds != 7.5 {
		t.Errorf("an anchored track follows its shot: %+v", got.AudioTracks[2])
	}
	if got.TimingReview["AUD-MUS-001"] != 1 || len(got.TimingReview) != 1 || got.Approval != nil {
		t.Errorf("unanchored track marked for review from v1 and approval dropped: %+v %+v", got.TimingReview, got.Approval)
	}
	if d.Approval == nil || d.AudioTracks[2].StartSeconds != 5.5 {
		t.Error("refresh must not change the draft it was given")
	}
	same := RefreshSoundDraft(d, 1, oldM, 2, func() EditManifest { x := soundTestManifest(); x.Version = 2; return x }())
	if len(same.TimingReview) != 0 {
		t.Errorf("same timeline hash: no timing review, got %+v", same.TimingReview)
	}
	d.AudioTracks = d.AudioTracks[1:]
	if again := RefreshSoundDraft(d, 1, oldM, 2, m); again.AudioTracks[0].TrackID != SoundVoiceTrackID {
		t.Errorf("a missing narration track is made again: %+v", again.AudioTracks)
	}
}

func TestNewLibraryTrackAndUpdate(t *testing.T) {
	m := soundTestManifest()
	d := NewSoundDraft(1, m)
	music := soundTestAsset("AUDLIB-0001", AudioKindMusic, 60)
	tr, err := NewLibraryTrack(&d, music, m, SoundTrackPatch{})
	if err != nil {
		t.Fatal(err)
	}
	if tr.TrackID != "AUD-MUS-001" || tr.DurationSeconds != 12 || tr.GainDB != -18 || tr.FadeInSeconds != 1 || tr.FadeOutSeconds != 2 ||
		tr.Source.AssetID != "AUDLIB-0001" || tr.Source.SHA256 == "" || tr.LicenseRef != "LIC-AUDLIB-0001" {
		t.Fatalf("default music track: %+v", tr)
	}
	sfx := soundTestAsset("AUDLIB-0002", AudioKindSFX, 1.2)
	tr, err = NewLibraryTrack(&d, sfx, m, SoundTrackPatch{Anchor: &SoundAnchor{ShotID: "SH-002", OffsetSeconds: 0.25}})
	if err != nil || tr.TrackID != "AUD-SFX-001" || tr.StartSeconds != 5.25 || tr.DurationSeconds != 1.2 || tr.GainDB != -12 || tr.FadeInSeconds != 0 {
		t.Fatalf("anchored sfx: %+v %v", tr, err)
	}
	for name, p := range map[string]SoundTrackPatch{
		"ducking on sfx":  {Ducking: soundPtr(true)},
		"loop on sfx":     {Loop: soundPtr(true)},
		"gain too high":   {GainDB: soundPtr(13.0)},
		"negative fade":   {FadeInSeconds: soundPtr(-1.0)},
		"zero length":     {DurationSeconds: soundPtr(0.0)},
		"unknown shot":    {Anchor: &SoundAnchor{ShotID: "SH-404"}},
		"negative cut in": {SourceInSeconds: soundPtr(-0.5)},
	} {
		if _, err := NewLibraryTrack(&d, sfx, m, p); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
	}
	if d.NextTrackSeq[AudioKindSFX] != 1 {
		t.Errorf("a refused track must not use a number: %+v", d.NextTrackSeq)
	}
	voice := d.AudioTracks[0]
	if _, err := UpdateSoundTrack(voice, m, SoundTrackPatch{StartSeconds: soundPtr(1.0)}); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("the narration track takes only a gain, got %v", err)
	}
	if got, err := UpdateSoundTrack(voice, m, SoundTrackPatch{GainDB: soundPtr(-4.0)}); err != nil || got.GainDB != -4 {
		t.Errorf("narration gain: %+v %v", got, err)
	}
	if got, err := UpdateSoundTrack(tr, m, SoundTrackPatch{AnchorSet: true, StartSeconds: soundPtr(3.0)}); err != nil || got.Anchor != nil || got.StartSeconds != 3 {
		t.Errorf("removing the anchor keeps the given start: %+v %v", got, err)
	}
}

func TestSoundMixSettingsPatch(t *testing.T) {
	s, err := SoundMixSettingsPatch{DuckingDB: soundPtr(-12.0)}.Apply(DefaultSoundMixSettings())
	if err != nil || s.DuckingDB != -12 || s.SampleRate != 48000 {
		t.Fatalf("partial patch: %+v %v", s, err)
	}
	for name, p := range map[string]SoundMixSettingsPatch{
		"sample rate":   {SampleRate: soundPtr(22050)},
		"channels":      {Channels: soundPtr(6)},
		"loudness":      {LoudnessTargetLUFS: soundPtr(-5.0)},
		"true peak":     {TruePeakMaxDBTP: soundPtr(0.0)},
		"ducking up":    {DuckingDB: soundPtr(3.0)},
		"slow attack":   {DuckingAttackSeconds: soundPtr(2.5)},
		"high highpass": {VoiceHighpassHz: soundPtr(300.0)},
	} {
		if _, err := p.Apply(DefaultSoundMixSettings()); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
	}
}

func TestSoundMixResult(t *testing.T) {
	ok := SoundMixResult{Status: BuildReady, FinalMixPath: "/shared/p1/sound/v1/m2/final-mix.wav", VideoPath: "/shared/p1/sound/v1/m2/video-with-final-audio.mp4",
		ProjectPath: "/shared/p1/sound/v1/m2/mix-project/", VoiceStemPath: "/shared/p1/sound/v1/m2/stems/voiceover.wav", BedStemPath: "/shared/p1/sound/v1/m2/stems/bed.wav"}
	if err := ok.Validate("p1"); err != nil {
		t.Fatalf("a ready result without measurements is accepted: %v", err)
	}
	rel := ok.Relative("p1")
	if rel.FinalMixPath != "sound/v1/m2/final-mix.wav" || rel.ProjectPath != "sound/v1/m2/mix-project/" || rel.BedStemPath != "sound/v1/m2/stems/bed.wav" {
		t.Errorf("relative paths: %+v", rel)
	}
	for name, r := range map[string]SoundMixResult{
		"outside the sound folder": {Status: BuildReady, FinalMixPath: "/shared/p1/edit/x.wav", VideoPath: ok.VideoPath, ProjectPath: ok.ProjectPath, VoiceStemPath: ok.VoiceStemPath, BedStemPath: ok.BedStemPath},
		"missing path":             {Status: BuildReady, FinalMixPath: ok.FinalMixPath},
		"unknown status":           {Status: "done"},
	} {
		if err := r.Validate("p1"); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: want ErrInvalidEdit, got %v", name, err)
		}
	}
	if err := (SoundMixResult{Status: BuildFailed, Error: "x"}).Validate("p1"); err != nil {
		t.Errorf("failed result: %v", err)
	}
}
