package domain

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Check codes of step 19.
const (
	SMInputStale      = "SM-INPUT-STALE"
	SMChain           = "SM-CHAIN"
	SMVoiceMissing    = "SM-VOICE-MISSING"
	SMTrack           = "SM-TRACK"
	SMLicense         = "SM-LICENSE"
	SMSync            = "SM-SYNC"
	SMNoMix           = "SM-NO-MIX"
	SMMixFailed       = "SM-MIX-FAILED"
	SMMixStale        = "SM-MIX-STALE"
	SMMeasureMissing  = "SM-MEASURE-MISSING"
	SMClip            = "SM-CLIP"
	SMLoudness        = "SM-LOUDNESS"
	SMClarity         = "SM-CLARITY"
	SMVoiceSilent     = "SM-VOICE-SILENT"
	SMDuration        = "SM-DURATION"
	SMNotReviewed     = "SM-NOT-REVIEWED"
	SMTrackTrim       = "SM-TRACK-TRIM"
	SMTimingReview    = "SM-TIMING-REVIEW"
	SMLicenseSoon     = "SM-LICENSE-SOON"
	SMAttribution     = "SM-ATTRIBUTION"
	soundIDsJoin      = ", "
	soundDurationSlop = 1e-9
	// soundMeasurableLineSeconds is the length of one momentary loudness block
	// (EBU R128): a shorter line has no level to measure.
	soundMeasurableLineSeconds = 0.4
)

// Levels of a step 19 check: an error and a pending item (work not done yet)
// block the lock, a warning does not.
const (
	SoundLevelError   = "error"
	SoundLevelPending = "pending"
	SoundLevelWarn    = "warning"
)

// Names of the parts of a stale mix that changed since it was made.
const (
	soundPartPicture   = "picture lock"
	soundPartNarration = "lời dẫn"
	soundPartTrack     = "track"
	soundPartSettings  = "thông số mix"
)

// SoundThresholds are the limits of the measurement and licence rules. They
// are proposals not yet measured on real videos; the service reads them from
// SOUND_MIX_* variables.
type SoundThresholds struct {
	ClarityErrorLU           float64 `json:"clarity_error_lu"`
	ClarityWarnLU            float64 `json:"clarity_warn_lu"`
	LoudnessToleranceLU      float64 `json:"loudness_tolerance_lu"`
	AVOffsetToleranceSeconds float64 `json:"av_offset_tolerance_seconds"`
	LicenseWarnDays          int     `json:"license_warn_days"`
	MaxTracks                int     `json:"max_tracks"`
}

// DefaultSoundThresholds are the contract's proposed limits.
func DefaultSoundThresholds() SoundThresholds {
	return SoundThresholds{ClarityErrorLU: 6, ClarityWarnLU: 10, LoudnessToleranceLU: 1.5, AVOffsetToleranceSeconds: 0.02,
		LicenseWarnDays: 30, MaxTracks: 32}
}

// Validate checks the limits make sense together.
func (t SoundThresholds) Validate() error {
	switch {
	case !(t.ClarityErrorLU > 0) || !(t.ClarityWarnLU >= t.ClarityErrorLU):
		return fmt.Errorf("SOUND_MIX_CLARITY_WARN_LU must be at least SOUND_MIX_CLARITY_ERROR_LU, both positive")
	case !(t.LoudnessToleranceLU > 0) || !(t.AVOffsetToleranceSeconds > 0):
		return fmt.Errorf("SOUND_MIX_LOUDNESS_TOLERANCE_LU and SOUND_MIX_AV_OFFSET_TOLERANCE_SECONDS must be positive")
	case t.LicenseWarnDays < 0 || t.MaxTracks < 1:
		return fmt.Errorf("SOUND_MIX_LICENSE_WARN_DAYS must be 0 or more and SOUND_MIX_MAX_TRACKS at least 1")
	}
	return nil
}

// SoundCheck is one finding of the step 19 checks. TrackID, LineID and
// AtSeconds are empty for findings about the whole step.
type SoundCheck struct {
	Code      string   `json:"code"`
	Level     string   `json:"level"`
	TrackID   string   `json:"track_id"`
	LineID    string   `json:"line_id"`
	AtSeconds *float64 `json:"at_seconds"`
	Text      string   `json:"text"`
	// BlocksMix is set on the findings that refuse a mix (409 checks_failed).
	BlocksMix bool `json:"-"`
}

// SoundChain is what is locked now: the latest edit-manifest and the latest
// versions of the documents it was built from.
type SoundChain struct {
	LatestEditManifest int
	LatestShotReview   int
	LatestAnimation    int
	LatestMotion       int
	LatestScript       int
}

// SoundMixState is where the draft's mixes stand. Latest is the newest mix
// that was not cancelled; LatestReady the newest ready one; Current is
// LatestReady when it was made from the tracks and settings of now (the mix
// that may be approved), nil otherwise.
type SoundMixState struct {
	Latest      *SoundMixRun
	LatestReady *SoundMixRun
	Current     *SoundMixRun
	MixHash     string
}

// SoundCheckInput is what the checks read: the pins and the chain now, the
// pinned edit-manifest, the draft, the live library rows its tracks use, the
// draft version's mixes (newest first), the limits and the time.
type SoundCheckInput struct {
	ProjectID  string
	Version    int
	Refs       SoundSourceVersions
	Chain      SoundChain
	Manifest   EditManifest
	Draft      SoundDraft
	Assets     map[string]AudioAsset
	Mixes      []SoundMixRun
	Thresholds SoundThresholds
	Now        time.Time
	Timeout    time.Duration
}

// MixState finds the draft's latest, latest ready and current mixes.
func (in SoundCheckInput) MixState() SoundMixState {
	st := SoundMixState{MixHash: SoundMixHash(in.Manifest, in.Draft.AudioTracks, in.Draft.MixSettings)}
	for i := range in.Mixes {
		r := &in.Mixes[i]
		if r.Status == BuildCancelled {
			continue
		}
		if st.Latest == nil {
			st.Latest = r
		}
		if r.Status == BuildReady && st.LatestReady == nil {
			st.LatestReady = r
		}
	}
	if r := st.LatestReady; r != nil && r.MixHash == st.MixHash {
		st.Current = r
	}
	return st
}

// SoundChecks runs every rule of step 19 with no AI.
func SoundChecks(in SoundCheckInput) []SoundCheck {
	out := []SoundCheck{}
	add := func(c SoundCheck) { out = append(out, c) }
	out = append(out, soundChainChecks(in)...)
	out = append(out, soundVoiceChecks(in)...)
	for _, t := range in.Draft.AudioTracks {
		for _, text := range soundTrackProblems(in, t) {
			add(SoundCheck{Code: SMTrack, Level: SoundLevelError, TrackID: t.TrackID, Text: text, BlocksMix: true})
		}
	}
	if n, max := len(in.Draft.AudioTracks), in.Thresholds.MaxTracks; n > max {
		add(SoundCheck{Code: SMTrack, Level: SoundLevelError, Text: fmt.Sprintf("Có %d track, tối đa %d.", n, max), BlocksMix: true})
	}
	out = append(out, soundLicenseChecks(in)...)
	for _, t := range in.Draft.AudioTracks {
		if t.Anchor == nil {
			continue
		}
		if _, ok := clipRecordIn(in.Manifest, t.Anchor.ShotID); !ok {
			add(SoundCheck{Code: SMSync, Level: SoundLevelError, TrackID: t.TrackID, BlocksMix: true,
				Text: fmt.Sprintf("%s · neo vào %s nhưng %s không còn trong picture lock v%d. Chọn shot khác hoặc bỏ neo.",
					t.TrackID, t.Anchor.ShotID, t.Anchor.ShotID, in.Refs.EditManifest)})
		}
	}
	out = append(out, soundMixChecks(in)...)
	out = append(out, soundTrackWarnings(in)...)
	return out
}

// soundChainChecks reports a newer locked edit-manifest, and a newer locked
// document upstream of the one the pinned edit-manifest was built from.
func soundChainChecks(in SoundCheckInput) []SoundCheck {
	out := []SoundCheck{}
	if m, n := in.Chain.LatestEditManifest, in.Refs.EditManifest; m > n {
		out = append(out, SoundCheck{Code: SMInputStale, Level: SoundLevelError, BlocksMix: true,
			Text: fmt.Sprintf("%s đã chốt v%d, bước này đang dùng v%d. Bấm “Dùng v%d”.", SoundInputFiles[SMInputEditManifest], m, n, m)})
	}
	for _, c := range []struct {
		input       SoundInputName
		latest, ref int
	}{
		{SMInputShotReview, in.Chain.LatestShotReview, in.Refs.ShotReview},
		{SMInputAnimationProduction, in.Chain.LatestAnimation, in.Refs.AnimationProduction},
		{SMInputMotionSpec, in.Chain.LatestMotion, in.Refs.MotionSpec},
		{SMInputScript, in.Chain.LatestScript, in.Refs.Script},
	} {
		if c.latest > c.ref {
			out = append(out, SoundCheck{Code: SMChain, Level: SoundLevelError, BlocksMix: true,
				Text: fmt.Sprintf("%s đã chốt v%d, edit-manifest v%d dựng theo v%d. Mở bước 18 và chốt lại picture lock.",
					SoundInputFiles[c.input], c.latest, in.Refs.EditManifest, c.ref)})
		}
	}
	return out
}

// soundVoiceChecks reports an edit-manifest with no narration stem, and a draft
// without its one narration track on that stem.
func soundVoiceChecks(in SoundCheckInput) []SoundCheck {
	n := in.Refs.EditManifest
	if in.Manifest.Narration.VoiceoverPath == "" {
		return []SoundCheck{{Code: SMVoiceMissing, Level: SoundLevelError, BlocksMix: true,
			Text: fmt.Sprintf("edit-manifest v%d không có stem lời dẫn; mở bước 18, dựng lại picture lock rồi chốt.", n)}}
	}
	voices, onStem := 0, false
	for _, t := range in.Draft.AudioTracks {
		if t.Type == SoundTrackVoiceover {
			voices++
			onStem = onStem || (t.Source.Kind == SoundSourceEditManifest && t.Source.FilePath == in.Manifest.Narration.VoiceoverPath)
		}
	}
	switch {
	case voices == 0 || !onStem:
		return []SoundCheck{{Code: SMVoiceMissing, Level: SoundLevelError, BlocksMix: true,
			Text: fmt.Sprintf("Thiếu track lời dẫn %s. Bấm “Dùng v%d” để tạo lại.", SoundVoiceTrackID, n)}}
	case voices > 1:
		return []SoundCheck{{Code: SMTrack, Level: SoundLevelError, BlocksMix: true,
			Text: fmt.Sprintf("Có %d track lời dẫn, chỉ được một.", voices)}}
	}
	return nil
}

// soundTrackProblems lists what is wrong with one track's values against the
// pinned picture lock and its library file.
func soundTrackProblems(in SoundCheckInput, t SoundTrack) []string {
	total := in.Manifest.Timeline.TotalSeconds
	out := []string{}
	if t.Type == SoundTrackVoiceover {
		if t.StartSeconds != 0 || t.SourceInSeconds != 0 || math.Abs(t.DurationSeconds-total) > soundSecondsEpsilon || t.Anchor != nil {
			out = append(out, fmt.Sprintf("%s · track lời dẫn phải bắt đầu ở 0 s, lấy từ 0 s, dài đúng picture lock (%s s) và không neo.",
				t.TrackID, viSec(total)))
		}
	} else if t.StartSeconds < 0 || t.StartSeconds >= total {
		out = append(out, fmt.Sprintf("%s · bắt đầu %s s nằm ngoài picture lock (0–%s s).", t.TrackID, viSec(t.StartSeconds), viSec(total)))
	}
	if t.DurationSeconds <= 0 || t.SourceInSeconds < 0 {
		out = append(out, fmt.Sprintf("%s · đoạn lấy %s–%s s không hợp lệ.", t.TrackID, viSec(t.SourceInSeconds), viSec(t.SourceInSeconds+t.DurationSeconds)))
	}
	if a, ok := in.Assets[t.Source.AssetID]; ok && t.FromLibrary() {
		if !(t.Loop && t.Type == SoundTrackMusic) && t.SourceInSeconds+t.DurationSeconds > a.DurationSeconds+soundSecondsEpsilon {
			out = append(out, fmt.Sprintf("%s · đoạn lấy %s–%s s vượt độ dài file %s s.", t.TrackID, viSec(t.SourceInSeconds),
				viSec(t.SourceInSeconds+t.DurationSeconds), viSec(a.DurationSeconds)))
		}
		if a.Kind != t.Type {
			out = append(out, fmt.Sprintf("%s · loại %s không khớp file kho (%s).", t.TrackID, t.Type, a.Kind))
		}
	}
	if t.GainDB < SoundGainMinDB || t.GainDB > SoundGainMaxDB {
		out = append(out, fmt.Sprintf("%s · gain %s dB ngoài khoảng %s … +%s dB.", t.TrackID, viNum(t.GainDB), viNum(SoundGainMinDB), viNum(SoundGainMaxDB)))
	}
	if t.FadeInSeconds < 0 || t.FadeOutSeconds < 0 || t.FadeInSeconds+t.FadeOutSeconds > t.DurationSeconds+soundSecondsEpsilon {
		out = append(out, fmt.Sprintf("%s · fade vào + fade ra (%s s) dài hơn track (%s s).", t.TrackID,
			viSec(t.FadeInSeconds+t.FadeOutSeconds), viSec(t.DurationSeconds)))
	}
	if t.Ducking && t.Type != SoundTrackMusic {
		out = append(out, fmt.Sprintf("%s · ducking chỉ dùng cho nhạc.", t.TrackID))
	}
	if t.Loop && t.Type != SoundTrackMusic {
		out = append(out, fmt.Sprintf("%s · lặp file chỉ dùng cho nhạc.", t.TrackID))
	}
	return out
}

// today is the date in the licence time zone, as YYYY-MM-DD.
func licenseToday(now time.Time) string { return now.In(licenseZone).Format(audioDateLayout) }

// LicenseProblems lists what makes a library file unusable for a track at
// now: not in the library, not uploaded, no licence reference or source, or
// expired. trackID prefixes every text.
func LicenseProblems(trackID, assetID string, a AudioAsset, found bool, now time.Time) []string {
	switch {
	case !found:
		return []string{fmt.Sprintf("%s · file %s không còn trong kho.", trackID, assetID)}
	case a.State != AudioReady:
		return []string{fmt.Sprintf("%s · file %s chưa tải xong vào kho.", trackID, assetID)}
	}
	out := []string{}
	if a.LicenseRef == "" {
		out = append(out, fmt.Sprintf("%s · %s chưa có mã giấy phép (license_ref). Sửa giấy phép trong kho hoặc xoá track.", trackID, a.Title))
	}
	if a.LicenseSource == "" {
		out = append(out, fmt.Sprintf("%s · %s thiếu nguồn giấy phép.", trackID, a.Title))
	}
	if a.ExpiresOn != "" && a.ExpiresOn < licenseToday(now) {
		out = append(out, fmt.Sprintf("%s · giấy phép %s đã hết hạn %s.", trackID, a.LicenseRef, viDate(a.ExpiresOn)))
	}
	return out
}

// soundLicenseChecks reports every music and sound effect track whose library file
// is missing, not uploaded, without a licence or expired, read from the
// library now.
func soundLicenseChecks(in SoundCheckInput) []SoundCheck {
	out := []SoundCheck{}
	for _, t := range in.Draft.AudioTracks {
		if t.Type == SoundTrackVoiceover {
			continue
		}
		a, found := in.Assets[t.Source.AssetID]
		for _, text := range LicenseProblems(t.TrackID, t.Source.AssetID, a, found && t.FromLibrary(), in.Now) {
			out = append(out, SoundCheck{Code: SMLicense, Level: SoundLevelError, TrackID: t.TrackID, Text: text, BlocksMix: true})
		}
	}
	return out
}

// soundMixChecks reports where the draft's mix stands and what its measurements say.
func soundMixChecks(in SoundCheckInput) []SoundCheck {
	out := []SoundCheck{}
	st := in.MixState()
	if l := st.Latest; l != nil {
		switch {
		case l.Status == BuildFailed:
			out = append(out, SoundCheck{Code: SMMixFailed, Level: SoundLevelError, Text: fmt.Sprintf("Bản mix m%d lỗi: %s", l.MixNo, l.Error)})
		case l.TimedOut(in.Now, in.Timeout):
			out = append(out, SoundCheck{Code: SMMixFailed, Level: SoundLevelError, Text: fmt.Sprintf("Bản mix m%d lỗi: %s", l.MixNo, SoundTimeoutMessage(in.Timeout))})
		}
	}
	r := st.LatestReady
	if r == nil {
		return append(out, SoundCheck{Code: SMNoMix, Level: SoundLevelPending, Text: "Chưa mix. Bấm “Mix”."})
	}
	if r.MixHash != st.MixHash {
		out = append(out, SoundCheck{Code: SMMixStale, Level: SoundLevelError, Text: fmt.Sprintf("Bản mix m%d dựng từ dữ liệu cũ (%s đã đổi). Mix lại.",
			r.MixNo, strings.Join(soundStaleParts(in, *r), soundIDsJoin))})
	}
	m := SoundMeasurements{}
	if r.Measurements != nil {
		m = *r.Measurements
	}
	if missing := m.Missing(); len(missing) > 0 {
		out = append(out, SoundCheck{Code: SMMeasureMissing, Level: SoundLevelError, Text: fmt.Sprintf("Bản mix m%d thiếu số đo %s; chưa kiểm được. Mix lại.",
			r.MixNo, strings.Join(missing, soundIDsJoin))})
	}
	out = append(out, soundMeasurementChecks(in, m)...)
	if c := st.Current; c != nil && (in.Draft.Approval == nil || in.Draft.Approval.MixNo != c.MixNo) {
		out = append(out, SoundCheck{Code: SMNotReviewed, Level: SoundLevelPending, Text: fmt.Sprintf("Chưa nghe duyệt bản mix m%d. Nghe video rồi bấm “Duyệt”.", c.MixNo)})
	}
	return out
}

// soundMeasurementChecks applies the measurement rules to what was measured; an
// absent measurement is reported by SM-MEASURE-MISSING, never passed. A line
// long enough to measure with no voice level is a line that is not heard. A
// clarity entry with no difference for another reason (silent bed, line too
// short) is skipped.
func soundMeasurementChecks(in SoundCheckInput, m SoundMeasurements) []SoundCheck {
	out := []SoundCheck{}
	th, s := in.Thresholds, in.Draft.MixSettings
	if v := m.AVOffsetSeconds; v != nil && math.Abs(*v) > th.AVOffsetToleranceSeconds+soundDurationSlop {
		out = append(out, SoundCheck{Code: SMSync, Level: SoundLevelError, Text: fmt.Sprintf("Âm thanh lệch hình %d ms trong %s (ngưỡng %d ms). Mix lại.",
			int(math.Round(math.Abs(*v)*1000)), SoundVideoName, int(math.Round(th.AVOffsetToleranceSeconds*1000)))})
	}
	if v := m.TruePeakDBTP; v != nil && *v > s.TruePeakMaxDBTP {
		out = append(out, SoundCheck{Code: SMClip, Level: SoundLevelError, Text: fmt.Sprintf("True peak %s dBTP vượt trần %s dBTP; âm thanh có thể méo. Hạ gain track to nhất hoặc hạ loudness đích.",
			viNum(*v), viNum(s.TruePeakMaxDBTP))})
	}
	if v := m.IntegratedLUFS; v != nil && math.Abs(*v-s.LoudnessTargetLUFS) > th.LoudnessToleranceLU+soundDurationSlop {
		out = append(out, SoundCheck{Code: SMLoudness, Level: SoundLevelError, Text: fmt.Sprintf("Loudness %s LUFS, đích %s LUFS (± %s LU).",
			viNum(*v), viNum(s.LoudnessTargetLUFS), viNum(th.LoudnessToleranceLU))})
	}
	if m.Clarity != nil {
		for _, c := range *m.Clarity {
			at := c.StartSeconds
			if c.VoiceLUFS == nil && c.EndSeconds-c.StartSeconds >= soundMeasurableLineSeconds {
				out = append(out, SoundCheck{Code: SMVoiceSilent, Level: SoundLevelError, LineID: c.LineID, AtSeconds: &at,
					Text: fmt.Sprintf("%s (%s–%s s): không nghe thấy lời đọc trong bản mix. Kiểm gain track lời dẫn và stem lời dẫn của bước 18, rồi mix lại.",
						c.LineID, viSec(c.StartSeconds), viSec(c.EndSeconds))})
				continue
			}
			if c.DiffLU == nil {
				continue
			}
			d := *c.DiffLU
			switch {
			case d < th.ClarityErrorLU:
				out = append(out, SoundCheck{Code: SMClarity, Level: SoundLevelError, LineID: c.LineID, AtSeconds: &at,
					Text: fmt.Sprintf("%s (%s–%s s): lời đọc chỉ cao hơn nhạc và hiệu ứng %s LU (tối thiểu %s LU); lời dẫn khó nghe. Hạ gain hoặc bật ducking.",
						c.LineID, viSec(c.StartSeconds), viSec(c.EndSeconds), viNum(d), viNum(th.ClarityErrorLU))})
			case d < th.ClarityWarnLU:
				out = append(out, SoundCheck{Code: SMClarity, Level: SoundLevelWarn, LineID: c.LineID, AtSeconds: &at,
					Text: fmt.Sprintf("%s (%s–%s s): lời đọc cao hơn nền %s LU (khuyến nghị %s LU).",
						c.LineID, viSec(c.StartSeconds), viSec(c.EndSeconds), viNum(d), viNum(th.ClarityWarnLU))})
			}
		}
	}
	out = append(out, soundDurationChecks(in, m)...)
	return out
}

// soundDurationChecks compares the final mix, the picture lock and the two streams
// of the final video, each within one frame.
func soundDurationChecks(in SoundCheckInput, m SoundMeasurements) []SoundCheck {
	fps := in.Manifest.RenderSettings.FPS
	if fps <= 0 {
		return nil
	}
	frame := 1/float64(fps) + soundDurationSlop
	picture := m.PictureLockDurationSeconds
	if picture == nil {
		total := in.Manifest.Timeline.TotalSeconds
		picture = &total
	}
	out := []SoundCheck{}
	mix, video, audio := m.FinalMixDurationSeconds, m.VideoDurationSeconds, m.VideoAudioDurationSeconds
	if mix != nil && math.Abs(*mix-*picture) > frame {
		out = append(out, SoundCheck{Code: SMDuration, Level: SoundLevelError, Text: fmt.Sprintf("%s dài %s s, picture lock %s s, lệch hơn một khung hình.",
			SoundMixName, viSec(*mix), viSec(*picture))})
	}
	if video != nil && audio != nil && math.Abs(*audio-*video) > frame {
		out = append(out, SoundCheck{Code: SMDuration, Level: SoundLevelError, Text: fmt.Sprintf("Âm thanh trong video dài %s s, hình %s s.", viSec(*audio), viSec(*video))})
	}
	if video != nil && math.Abs(*video-*picture) > frame {
		out = append(out, SoundCheck{Code: SMDuration, Level: SoundLevelError, Text: fmt.Sprintf("%s dài %s s, picture lock %s s, lệch hơn một khung hình.",
			SoundVideoName, viSec(*video), viSec(*picture))})
	}
	return out
}

// soundTrackWarnings reports tracks cut at the end of the picture lock, tracks to
// re-time after the timeline changed, licences that expire soon and files
// that ask for attribution.
func soundTrackWarnings(in SoundCheckInput) []SoundCheck {
	out := []SoundCheck{}
	total := in.Manifest.Timeline.TotalSeconds
	soon := in.Now.In(licenseZone).AddDate(0, 0, in.Thresholds.LicenseWarnDays).Format(audioDateLayout)
	for _, t := range in.Draft.AudioTracks {
		if t.Type == SoundTrackVoiceover {
			continue
		}
		if t.StartSeconds < total && t.EndSeconds() > total+soundSecondsEpsilon {
			out = append(out, SoundCheck{Code: SMTrackTrim, Level: SoundLevelWarn, TrackID: t.TrackID,
				Text: fmt.Sprintf("%s · kéo tới %s s, picture lock hết ở %s s; phần thừa bị cắt.", t.TrackID, viSec(t.EndSeconds()), viSec(total))})
		}
		if k, marked := in.Draft.TimingReview[t.TrackID]; marked && t.Anchor == nil {
			at := t.StartSeconds
			out = append(out, SoundCheck{Code: SMTimingReview, Level: SoundLevelWarn, TrackID: t.TrackID, AtSeconds: &at,
				Text: fmt.Sprintf("%s · đặt ở %s s theo picture lock v%d; timeline đã đổi ở v%d. Kiểm lại thời điểm hoặc neo vào shot.",
					t.TrackID, viSec(t.StartSeconds), k, in.Refs.EditManifest)})
		}
		a, ok := in.Assets[t.Source.AssetID]
		if !ok || !t.FromLibrary() {
			continue
		}
		if a.ExpiresOn != "" && a.ExpiresOn >= licenseToday(in.Now) && a.ExpiresOn <= soon {
			out = append(out, SoundCheck{Code: SMLicenseSoon, Level: SoundLevelWarn, TrackID: t.TrackID,
				Text: fmt.Sprintf("%s · giấy phép %s hết hạn %s; video phát sau ngày này có thể vi phạm.", t.TrackID, a.LicenseRef, viDate(a.ExpiresOn))})
		}
		if a.RequiresAttribution {
			out = append(out, SoundCheck{Code: SMAttribution, Level: SoundLevelWarn, TrackID: t.TrackID,
				Text: fmt.Sprintf("%s · %s yêu cầu ghi công: “%s”. Bước 21 đưa vào credits.", t.TrackID, a.Title, a.AttributionText)})
		}
	}
	return out
}

// SoundTimeoutMessage is the error shown for a mix with no outcome after timeout.
func SoundTimeoutMessage(timeout time.Duration) string {
	return fmt.Sprintf("Không nhận được kết quả mix sau %d phút. Mix lại.", int(timeout.Minutes()))
}

// soundStaleParts names what changed between a mix's plan and the plan the
// draft would make now.
func soundStaleParts(in SoundCheckInput, r SoundMixRun) []string {
	now := BuildSoundMixPlan(in.ProjectID, in.Version, r.MixNo, in.Manifest, in.Draft.AudioTracks, in.Draft.MixSettings)
	old := r.Plan
	parts := []string{}
	if old.PictureLock != now.PictureLock {
		parts = append(parts, soundPartPicture)
	}
	if old.Voiceover.Path != now.Voiceover.Path || hashJSON(old.NarrationWindows) != hashJSON(now.NarrationWindows) {
		parts = append(parts, soundPartNarration)
	}
	if old.Voiceover.GainDB != now.Voiceover.GainDB || hashJSON(old.Tracks) != hashJSON(now.Tracks) {
		parts = append(parts, soundPartTrack)
	}
	if old.Output != now.Output || old.Ducking != now.Ducking || old.Voiceover.HighpassHz != now.Voiceover.HighpassHz {
		parts = append(parts, soundPartSettings)
	}
	if len(parts) == 0 {
		parts = append(parts, soundPartTrack)
	}
	return parts
}

// SoundCounts counts the errors, pending items and warnings among checks.
func SoundCounts(checks []SoundCheck) (errs, pending, warnings int) {
	for _, c := range checks {
		switch c.Level {
		case SoundLevelError:
			errs++
		case SoundLevelPending:
			pending++
		default:
			warnings++
		}
	}
	return
}

// SoundMixBlockers keeps the findings that refuse a mix.
func SoundMixBlockers(checks []SoundCheck) []SoundCheck {
	out := []SoundCheck{}
	for _, c := range checks {
		if c.BlocksMix {
			out = append(out, c)
		}
	}
	return out
}

// SoundLockState is what decides whether the draft can be locked. RunBlocker
// is why the step cannot run ("" when it can); Previous is the latest locked
// document, nil when none.
type SoundLockState struct {
	Draft      *SoundMix
	RunBlocker string
	Checks     []SoundCheck
	MixRunning bool
	Previous   *SoundMix
}

// SoundLockBlockers lists every reason the draft cannot be locked; empty means
// it can. The second value is true when the only reason is that nothing
// changed since the previous lock.
func SoundLockBlockers(s SoundLockState) ([]string, bool) {
	out := []string{}
	if s.Draft == nil {
		return append(out, "Chưa có bản nháp sound-mix."), false
	}
	if s.RunBlocker != "" {
		out = append(out, s.RunBlocker)
	}
	errs, _, _ := SoundCounts(s.Checks)
	if errs > 0 {
		out = append(out, fmt.Sprintf("Còn %s lỗi máy kiểm.", viCount(errs)))
	}
	for _, c := range s.Checks {
		if c.Level == SoundLevelPending {
			out = append(out, c.Text)
		}
	}
	if s.MixRunning {
		out = append(out, "Đang mix.")
	}
	if s.Previous != nil && SameSoundMix(*s.Draft, *s.Previous) {
		out = append(out, fmt.Sprintf("Không có thay đổi so với v%d.", s.Previous.Version))
		return out, len(out) == 1
	}
	return out, false
}
