package domain

import (
	"errors"
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Fixed values of the sound-mix.json document (step 19 "Âm thanh & mix").
// The step has no AI: the mix, the ducking, the measurements and the checks
// are all deterministic. See ADR-0066.
const (
	SoundSchemaVersion = "1.0"
	SoundInProgress    = "in_progress"
	SoundLocked        = "locked"
	// SoundApprover is who listens to and approves a mix.
	SoundApprover = "creator"
	// SoundDir is the folder under /shared/{project_id}/ that holds every mix.
	SoundDir = "sound"
	// SoundMixTimeout is how long a mix may wait for its outcome before the
	// screen shows it failed, unless the service is configured otherwise.
	SoundMixTimeout = 20 * time.Minute
	// SoundMixName and SoundVideoName are the two output files of a mix, named
	// as the Creator's template names them.
	SoundMixName   = "final-mix.wav"
	SoundVideoName = "video-with-final-audio.mp4"
	// SoundVoiceTrackID is the one narration track of a document.
	SoundVoiceTrackID = "AUD-VO-001"
)

// Row statuses of sound_mix_versions.
const (
	SoundRowDraft  = "draft"
	SoundRowLocked = "locked"
)

// Track types: the narration stem of step 18, and music and sound effects of
// the licensed library (the same words as a library file's kind).
const (
	SoundTrackVoiceover = "voiceover"
	SoundTrackMusic     = AudioKindMusic
	SoundTrackSFX       = AudioKindSFX
)

// Where a track's file comes from.
const (
	SoundSourceEditManifest = "edit_manifest"
	SoundSourceLibrary      = "audio_library"
)

// Limits of a track and of the mix settings; the same as video-assembly checks.
const (
	SoundGainMinDB          = -60.0
	SoundGainMaxDB          = 12.0
	SoundLoudnessMinLUFS    = -24.0
	SoundLoudnessMaxLUFS    = -9.0
	SoundTruePeakMinDBTP    = -3.0
	SoundTruePeakMaxDBTP    = -0.1
	SoundDuckingMinDB       = -24.0
	SoundDuckingMaxDB       = 0.0
	SoundDuckingRampMax     = 2.0
	SoundHighpassMaxHz      = 200.0
	soundSecondsEpsilon     = 0.001
	soundMusicFadeInSeconds = 1.0
	soundMusicFadeOutSecs   = 2.0
)

// Default gains of a new track by type (proposed, not yet measured).
var soundDefaultGain = map[string]float64{SoundTrackVoiceover: 0, SoundTrackMusic: -18, SoundTrackSFX: -12}

// soundTrackPrefix is the id prefix of a library track by type.
var soundTrackPrefix = map[string]string{SoundTrackMusic: "AUD-MUS-", SoundTrackSFX: "AUD-SFX-"}

// Sample rates and channel counts a mix may be written with.
var (
	SoundSampleRates   = []int{48000, 44100}
	SoundChannelCounts = []int{1, 2}
)

// SoundInputName names one input box of step 19.
type SoundInputName string

// The inputs of step 19 in screen order. Only the edit-manifest is chosen; the
// others are the versions it was built from, read to compare the chain.
const (
	SMInputEditManifest        SoundInputName = "edit_manifest"
	SMInputShotReview          SoundInputName = "shot_review"
	SMInputAnimationProduction SoundInputName = "animation_production"
	SMInputMotionSpec          SoundInputName = "motion_spec"
	SMInputScript              SoundInputName = "script"
)

// SoundInputs are the input boxes of the screen, in order.
var SoundInputs = []SoundInputName{SMInputEditManifest, SMInputShotReview, SMInputAnimationProduction, SMInputMotionSpec, SMInputScript}

// SoundInputSteps is the step of the flow that makes each input.
var SoundInputSteps = map[SoundInputName]int{SMInputEditManifest: 18, SMInputShotReview: 17, SMInputAnimationProduction: 16,
	SMInputMotionSpec: 13, SMInputScript: 7}

// SoundInputFiles names each input as the Creator knows it.
var SoundInputFiles = map[SoundInputName]string{
	SMInputEditManifest: "edit-manifest.json", SMInputShotReview: "shot-review.json",
	SMInputAnimationProduction: "animation-production.json", SMInputMotionSpec: "motion-spec.json", SMInputScript: "script-final.json",
}

// SoundSourceVersions are the inputs a draft pins (input_refs) and a locked
// document records (source_versions). Only EditManifest is chosen; the
// others are copied from the source_versions of that edit-manifest.
type SoundSourceVersions struct {
	EditManifest        int `json:"edit_manifest"`
	ShotReview          int `json:"shot_review"`
	AnimationProduction int `json:"animation_production"`
	MotionSpec          int `json:"motion_spec"`
	Script              int `json:"script"`
}

// SoundRefsOf are the pins of edit-manifest version n with document m.
func SoundRefsOf(n int, m EditManifest) SoundSourceVersions {
	return SoundSourceVersions{EditManifest: n, ShotReview: m.SourceVersions.ShotReview,
		AnimationProduction: m.SourceVersions.AnimationProduction, MotionSpec: m.SourceVersions.MotionSpec, Script: m.SourceVersions.Script}
}

// SoundTrackSource is where a track's file comes from. FilePath is relative
// to the project's shared folder for the narration stem and relative to
// /shared/ for a library file.
type SoundTrackSource struct {
	Kind                string `json:"kind"`
	EditManifestVersion int    `json:"edit_manifest_version,omitempty"`
	AssetID             string `json:"asset_id,omitempty"`
	FilePath            string `json:"file_path"`
	SHA256              string `json:"sha256,omitempty"`
}

// SoundAnchor ties a track to a shot: its start is the shot's record-in point
// plus OffsetSeconds, so the track follows the shot when the timeline changes.
type SoundAnchor struct {
	ShotID        string  `json:"shot_id"`
	OffsetSeconds float64 `json:"offset_seconds"`
}

// SoundLicense is the licence of a library track as it stood when the
// document was locked; a draft has none and reads the library instead.
type SoundLicense struct {
	Title               string  `json:"title"`
	LicenseSource       string  `json:"license_source"`
	LicenseURL          string  `json:"license_url"`
	ExpiresOn           *string `json:"expires_on"`
	Conditions          string  `json:"conditions"`
	RequiresAttribution bool    `json:"requires_attribution"`
	AttributionText     string  `json:"attribution_text"`
}

// SoundTrack is one element of audio_tracks.
type SoundTrack struct {
	TrackID         string           `json:"track_id"`
	Type            string           `json:"type"`
	Source          SoundTrackSource `json:"source"`
	StartSeconds    float64          `json:"start_seconds"`
	SourceInSeconds float64          `json:"source_in_seconds"`
	DurationSeconds float64          `json:"duration_seconds"`
	GainDB          float64          `json:"gain_db"`
	FadeInSeconds   float64          `json:"fade_in_seconds"`
	FadeOutSeconds  float64          `json:"fade_out_seconds"`
	Loop            bool             `json:"loop"`
	Ducking         bool             `json:"ducking"`
	Anchor          *SoundAnchor     `json:"anchor"`
	LicenseRef      string           `json:"license_ref"`
	License         *SoundLicense    `json:"license"`
}

// EndSeconds is where the track stops on the timeline, before any cut at the
// end of the picture lock.
func (t SoundTrack) EndSeconds() float64 { return t.StartSeconds + t.DurationSeconds }

// FromLibrary reports whether the track is made from a library file.
func (t SoundTrack) FromLibrary() bool { return t.Source.Kind == SoundSourceLibrary }

// SoundMixSettings are the settings of the whole mix.
type SoundMixSettings struct {
	SampleRate            int     `json:"sample_rate"`
	Channels              int     `json:"channels"`
	LoudnessTargetLUFS    float64 `json:"loudness_target_lufs"`
	TruePeakMaxDBTP       float64 `json:"true_peak_max_dbtp"`
	DuckingDB             float64 `json:"ducking_db"`
	DuckingAttackSeconds  float64 `json:"ducking_attack_seconds"`
	DuckingReleaseSeconds float64 `json:"ducking_release_seconds"`
	VoiceHighpassHz       float64 `json:"voice_highpass_hz"`
}

// DefaultSoundMixSettings are the settings of a new draft.
func DefaultSoundMixSettings() SoundMixSettings {
	return SoundMixSettings{SampleRate: 48000, Channels: 2, LoudnessTargetLUFS: -14, TruePeakMaxDBTP: -1.0, DuckingDB: -8,
		DuckingAttackSeconds: 0.2, DuckingReleaseSeconds: 0.4, VoiceHighpassHz: 80}
}

// Validate checks every setting is within its limits; it is ErrInvalidEdit otherwise.
func (s SoundMixSettings) Validate() error {
	if !intOneOf(s.SampleRate, SoundSampleRates) {
		return shapeError("sample_rate phải là 48000 hoặc 44100")
	}
	if !intOneOf(s.Channels, SoundChannelCounts) {
		return shapeError("channels phải là 1 hoặc 2")
	}
	for _, f := range []struct {
		name     string
		value    float64
		min, max float64
	}{
		{"loudness_target_lufs", s.LoudnessTargetLUFS, SoundLoudnessMinLUFS, SoundLoudnessMaxLUFS},
		{"true_peak_max_dbtp", s.TruePeakMaxDBTP, SoundTruePeakMinDBTP, SoundTruePeakMaxDBTP},
		{"ducking_db", s.DuckingDB, SoundDuckingMinDB, SoundDuckingMaxDB},
		{"ducking_attack_seconds", s.DuckingAttackSeconds, 0, SoundDuckingRampMax},
		{"ducking_release_seconds", s.DuckingReleaseSeconds, 0, SoundDuckingRampMax},
		{"voice_highpass_hz", s.VoiceHighpassHz, 0, SoundHighpassMaxHz},
	} {
		if !finite(f.value) || f.value < f.min || f.value > f.max {
			return shapeError("%s phải trong khoảng %s … %s", f.name, viNum(f.min), viNum(f.max))
		}
	}
	return nil
}

// SoundMixSettingsPatch is a partial change of the settings; nil keeps a value.
type SoundMixSettingsPatch struct {
	SampleRate            *int     `json:"sample_rate"`
	Channels              *int     `json:"channels"`
	LoudnessTargetLUFS    *float64 `json:"loudness_target_lufs"`
	TruePeakMaxDBTP       *float64 `json:"true_peak_max_dbtp"`
	DuckingDB             *float64 `json:"ducking_db"`
	DuckingAttackSeconds  *float64 `json:"ducking_attack_seconds"`
	DuckingReleaseSeconds *float64 `json:"ducking_release_seconds"`
	VoiceHighpassHz       *float64 `json:"voice_highpass_hz"`
}

// Apply returns s with the patch's values, checked.
func (p SoundMixSettingsPatch) Apply(s SoundMixSettings) (SoundMixSettings, error) {
	setInt := func(dst *int, v *int) {
		if v != nil {
			*dst = *v
		}
	}
	setFloat := func(dst *float64, v *float64) {
		if v != nil {
			*dst = *v
		}
	}
	setInt(&s.SampleRate, p.SampleRate)
	setInt(&s.Channels, p.Channels)
	setFloat(&s.LoudnessTargetLUFS, p.LoudnessTargetLUFS)
	setFloat(&s.TruePeakMaxDBTP, p.TruePeakMaxDBTP)
	setFloat(&s.DuckingDB, p.DuckingDB)
	setFloat(&s.DuckingAttackSeconds, p.DuckingAttackSeconds)
	setFloat(&s.DuckingReleaseSeconds, p.DuckingReleaseSeconds)
	setFloat(&s.VoiceHighpassHz, p.VoiceHighpassHz)
	return s, s.Validate()
}

// SoundClarity is how much louder the voice is than the music and effects in
// one narration line, measured on the stems before loudness normalisation.
// A nil DiffLU means the difference could not be measured: a silent bed, a
// line too short for a momentary block, or no audible voice (Note says which).
type SoundClarity struct {
	LineID       string   `json:"line_id"`
	StartSeconds float64  `json:"start_seconds"`
	EndSeconds   float64  `json:"end_seconds"`
	VoiceLUFS    *float64 `json:"voice_lufs"`
	BedLUFS      *float64 `json:"bed_lufs"`
	DiffLU       *float64 `json:"diff_lu"`
	Note         string   `json:"note,omitempty"`
}

// SoundMeasurements are what video-assembly measured on a mix. A field that
// could not be measured is absent (nil), never a guessed number.
type SoundMeasurements struct {
	FinalMixDurationSeconds    *float64        `json:"final_mix_duration_seconds,omitempty"`
	VideoDurationSeconds       *float64        `json:"video_duration_seconds,omitempty"`
	VideoAudioDurationSeconds  *float64        `json:"video_audio_duration_seconds,omitempty"`
	PictureLockDurationSeconds *float64        `json:"picture_lock_duration_seconds,omitempty"`
	IntegratedLUFS             *float64        `json:"integrated_lufs,omitempty"`
	TruePeakDBTP               *float64        `json:"true_peak_dbtp,omitempty"`
	LoudnessRangeLU            *float64        `json:"loudness_range_lu,omitempty"`
	AVOffsetSeconds            *float64        `json:"av_offset_seconds,omitempty"`
	SampleRate                 *int            `json:"sample_rate,omitempty"`
	Channels                   *int            `json:"channels,omitempty"`
	Clarity                    *[]SoundClarity `json:"clarity,omitempty"`
}

// Missing names the measurements the checks need that are absent, in the
// contract's order.
func (m SoundMeasurements) Missing() []string {
	out := []string{}
	for _, f := range []struct {
		name    string
		present bool
	}{
		{"final_mix_duration_seconds", m.FinalMixDurationSeconds != nil},
		{"video_duration_seconds", m.VideoDurationSeconds != nil},
		{"video_audio_duration_seconds", m.VideoAudioDurationSeconds != nil},
		{"integrated_lufs", m.IntegratedLUFS != nil},
		{"true_peak_dbtp", m.TruePeakDBTP != nil},
		{"av_offset_seconds", m.AVOffsetSeconds != nil},
		{"clarity", m.Clarity != nil},
	} {
		if !f.present {
			out = append(out, f.name)
		}
	}
	return out
}

// SoundStems are the two stems a mix wrote, relative to the project's shared folder.
type SoundStems struct {
	Voiceover string `json:"voiceover"`
	Bed       string `json:"bed"`
}

// SoundMixInfo is the mix final_mix_path points to.
type SoundMixInfo struct {
	MixNo          int        `json:"mix_no"`
	MixedAt        time.Time  `json:"mixed_at"`
	MixHash        string     `json:"mix_hash"`
	MixProjectPath string     `json:"mix_project_path"`
	Stems          SoundStems `json:"stems"`
	Note           string     `json:"note"`
}

// SoundApproval records that the Creator listened to mix MixNo and approved it.
type SoundApproval struct {
	ApprovedBy string    `json:"approved_by"`
	ApprovedAt time.Time `json:"approved_at"`
	MixNo      int       `json:"mix_no"`
	Note       string    `json:"note"`
}

// SoundMix is the sound-mix.json document.
type SoundMix struct {
	SchemaVersion           string              `json:"schema_version"`
	ProjectID               string              `json:"project_id"`
	DocumentID              string              `json:"document_id"`
	Status                  string              `json:"status"`
	FinalMixPath            string              `json:"final_mix_path"`
	VideoWithFinalAudioPath string              `json:"video_with_final_audio_path"`
	PictureLockPath         string              `json:"picture_lock_path"`
	AudioTracks             []SoundTrack        `json:"audio_tracks"`
	MixSettings             SoundMixSettings    `json:"mix_settings"`
	Measurements            *SoundMeasurements  `json:"measurements"`
	Mix                     *SoundMixInfo       `json:"mix"`
	Approval                *SoundApproval      `json:"approval"`
	Version                 int                 `json:"version"`
	LockedAt                *time.Time          `json:"locked_at"`
	SourceVersions          SoundSourceVersions `json:"source_versions"`
}

// SoundDocumentID is the document id of a version.
func SoundDocumentID(version int) string { return fmt.Sprintf("sound-mix-v%d", version) }

// SoundDraft is the doc column of a draft row. NextTrackSeq is the last
// number given to a track id per type, so an id is never given twice in a
// version. TimingReview names, per track, the edit-manifest version its start
// was set against when a refresh moved to a version with another timeline; a
// save of the track drops it.
type SoundDraft struct {
	AudioTracks  []SoundTrack     `json:"audio_tracks"`
	MixSettings  SoundMixSettings `json:"mix_settings"`
	Approval     *SoundApproval   `json:"approval"`
	NextTrackSeq map[string]int   `json:"next_track_seq"`
	TimingReview map[string]int   `json:"timing_review"`
}

// Normalize turns absent lists and maps into empty ones.
func (d *SoundDraft) Normalize() {
	if d.AudioTracks == nil {
		d.AudioTracks = []SoundTrack{}
	}
	if d.NextTrackSeq == nil {
		d.NextTrackSeq = map[string]int{}
	}
	if d.TimingReview == nil {
		d.TimingReview = map[string]int{}
	}
}

// LibraryAssetIDs lists the library files the tracks use, sorted, each once.
func LibraryAssetIDs(tracks []SoundTrack) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range tracks {
		if t.FromLibrary() && t.Source.AssetID != "" && !seen[t.Source.AssetID] {
			seen[t.Source.AssetID] = true
			out = append(out, t.Source.AssetID)
		}
	}
	sort.Strings(out)
	return out
}

// SoundTrackIndex returns the index of the track, -1 when there is none.
func SoundTrackIndex(tracks []SoundTrack, trackID string) int {
	for i, t := range tracks {
		if t.TrackID == trackID {
			return i
		}
	}
	return -1
}

// --- the narration track and the timeline ---------------------------------------------------

// VoiceTrack is the narration track of edit-manifest version n: its stem from
// start to end of the timeline, with gain gainDB.
func VoiceTrack(n int, m EditManifest, gainDB float64) SoundTrack {
	return SoundTrack{TrackID: SoundVoiceTrackID, Type: SoundTrackVoiceover,
		Source:          SoundTrackSource{Kind: SoundSourceEditManifest, EditManifestVersion: n, FilePath: m.Narration.VoiceoverPath},
		DurationSeconds: m.Timeline.TotalSeconds, GainDB: gainDB}
}

// NewSoundDraft is the draft a video starts step 19 with: the narration track
// of edit-manifest version n and the default settings.
func NewSoundDraft(n int, m EditManifest) SoundDraft {
	d := SoundDraft{AudioTracks: []SoundTrack{VoiceTrack(n, m, soundDefaultGain[SoundTrackVoiceover])}, MixSettings: DefaultSoundMixSettings()}
	d.Normalize()
	return d
}

// clipRecordIn returns the record-in point of the shot on the timeline.
func clipRecordIn(m EditManifest, shotID string) (float64, bool) {
	for _, c := range m.Timeline.Clips {
		if c.ShotID == shotID {
			return c.RecordInSeconds, true
		}
	}
	return 0, false
}

// timelineHash is the timeline a locked edit-manifest was built from.
func timelineHash(m EditManifest) string {
	if m.Build == nil {
		return ""
	}
	return m.Build.TimelineHash
}

// RefreshSoundDraft moves a draft from edit-manifest version oldN (document
// oldM) to version n (document m): the narration track takes the new stem and
// length (it is made again when missing), an anchored track starts again at
// its shot's new record-in point (a track whose shot is gone keeps its start;
// the checks report it), and when the timeline changed every music or sound
// effect track without an anchor is marked for a timing review. The approval
// is dropped.
func RefreshSoundDraft(d SoundDraft, oldN int, oldM EditManifest, n int, m EditManifest) SoundDraft {
	d.Normalize()
	out := d
	out.Approval = nil
	out.AudioTracks = make([]SoundTrack, 0, len(d.AudioTracks)+1)
	out.TimingReview = map[string]int{}
	for k, v := range d.TimingReview {
		out.TimingReview[k] = v
	}
	timelineChanged := oldN != n && timelineHash(oldM) != timelineHash(m)
	hasVoice := false
	for _, t := range d.AudioTracks {
		switch {
		case t.Type == SoundTrackVoiceover:
			if hasVoice {
				continue
			}
			hasVoice = true
			t = VoiceTrack(n, m, t.GainDB)
		case t.Anchor != nil:
			if in, ok := clipRecordIn(m, t.Anchor.ShotID); ok {
				t.StartSeconds = round3(in + t.Anchor.OffsetSeconds)
			}
		case timelineChanged:
			if _, marked := out.TimingReview[t.TrackID]; !marked {
				out.TimingReview[t.TrackID] = oldN
			}
		}
		out.AudioTracks = append(out.AudioTracks, t)
	}
	if !hasVoice {
		out.AudioTracks = append([]SoundTrack{VoiceTrack(n, m, soundDefaultGain[SoundTrackVoiceover])}, out.AudioTracks...)
	}
	return out
}

// --- adding and changing tracks -------------------------------------------------------------

// SoundTrackPatch is what the Creator writes on a track; nil keeps a value.
// AnchorSet with a nil Anchor removes the anchor.
type SoundTrackPatch struct {
	StartSeconds    *float64
	SourceInSeconds *float64
	DurationSeconds *float64
	GainDB          *float64
	FadeInSeconds   *float64
	FadeOutSeconds  *float64
	Loop            *bool
	Ducking         *bool
	AnchorSet       bool
	Anchor          *SoundAnchor
}

// onlyGain reports whether the patch changes nothing but the gain.
func (p SoundTrackPatch) onlyGain() bool {
	return p.StartSeconds == nil && p.SourceInSeconds == nil && p.DurationSeconds == nil && p.FadeInSeconds == nil &&
		p.FadeOutSeconds == nil && p.Loop == nil && p.Ducking == nil && !p.AnchorSet
}

// apply writes the patch on t, places an anchored track on its shot and
// checks the values that are wrong whatever the timeline: a non-finite
// number, a negative start, cut point or fade, a length of zero, a gain out
// of range, a loop or ducking on anything but music, an anchor on a shot the
// pinned picture lock does not have. What depends on the timeline or the
// file (a start past the end, a cut past the file) is left to the checks.
func (p SoundTrackPatch) apply(t SoundTrack, m EditManifest) (SoundTrack, error) {
	for _, f := range []struct {
		dst *float64
		v   *float64
	}{{&t.StartSeconds, p.StartSeconds}, {&t.SourceInSeconds, p.SourceInSeconds}, {&t.DurationSeconds, p.DurationSeconds},
		{&t.GainDB, p.GainDB}, {&t.FadeInSeconds, p.FadeInSeconds}, {&t.FadeOutSeconds, p.FadeOutSeconds}} {
		if f.v != nil {
			if !finite(*f.v) {
				return t, shapeError("số không hợp lệ")
			}
			*f.dst = round3(*f.v)
		}
	}
	if p.Loop != nil {
		t.Loop = *p.Loop
	}
	if p.Ducking != nil {
		t.Ducking = *p.Ducking
	}
	if p.AnchorSet {
		t.Anchor = nil
		if p.Anchor != nil {
			a := *p.Anchor
			a.ShotID = strings.TrimSpace(a.ShotID)
			if a.ShotID == "" || !finite(a.OffsetSeconds) {
				return t, shapeError("anchor cần shot_id và offset_seconds")
			}
			a.OffsetSeconds = round3(a.OffsetSeconds)
			t.Anchor = &a
		}
	}
	if t.Anchor != nil {
		in, ok := clipRecordIn(m, t.Anchor.ShotID)
		if !ok {
			return t, shapeError("%s không có trong picture lock", t.Anchor.ShotID)
		}
		t.StartSeconds = round3(in + t.Anchor.OffsetSeconds)
	}
	switch {
	case t.StartSeconds < 0 && t.Anchor == nil:
		return t, shapeError("start_seconds phải từ 0 trở lên")
	case t.SourceInSeconds < 0:
		return t, shapeError("source_in_seconds phải từ 0 trở lên")
	case t.DurationSeconds <= 0:
		return t, shapeError("duration_seconds phải lớn hơn 0")
	case t.GainDB < SoundGainMinDB || t.GainDB > SoundGainMaxDB:
		return t, shapeError("gain_db phải trong khoảng %s … +%s dB", viNum(SoundGainMinDB), viNum(SoundGainMaxDB))
	case t.FadeInSeconds < 0 || t.FadeOutSeconds < 0:
		return t, shapeError("fade phải từ 0 trở lên")
	case t.Loop && t.Type != SoundTrackMusic:
		return t, shapeError("lặp file chỉ dùng cho nhạc")
	case t.Ducking && t.Type != SoundTrackMusic:
		return t, shapeError("ducking chỉ dùng cho nhạc")
	}
	return t, nil
}

// NewLibraryTrack makes the next track of a library file's kind, pinned to
// edit-manifest m. With no length it takes the rest of the file, cut at the
// end of the picture lock; a music track fades in 1 s and out 2 s when that
// fits in it. It is ErrInvalidEdit for values that are wrong whatever the timeline.
func NewLibraryTrack(d *SoundDraft, a AudioAsset, m EditManifest, p SoundTrackPatch) (SoundTrack, error) {
	d.Normalize()
	t := SoundTrack{Type: a.Kind, GainDB: soundDefaultGain[a.Kind], LicenseRef: a.LicenseRef,
		Source: SoundTrackSource{Kind: SoundSourceLibrary, AssetID: a.AssetID, FilePath: a.FilePath, SHA256: a.SHA256}}
	if p.DurationSeconds == nil {
		in, start := 0.0, 0.0
		if p.SourceInSeconds != nil {
			in = *p.SourceInSeconds
		}
		if p.StartSeconds != nil {
			start = *p.StartSeconds
		}
		if p.Anchor != nil {
			if rec, ok := clipRecordIn(m, p.Anchor.ShotID); ok {
				start = rec + p.Anchor.OffsetSeconds
			}
		}
		length := a.DurationSeconds - in
		if rest := m.Timeline.TotalSeconds - start; rest > 0 && rest < length {
			length = rest
		}
		length = round3(length)
		p.DurationSeconds = &length
	}
	if a.Kind == SoundTrackMusic && *p.DurationSeconds >= soundMusicFadeInSeconds+soundMusicFadeOutSecs {
		t.FadeInSeconds, t.FadeOutSeconds = soundMusicFadeInSeconds, soundMusicFadeOutSecs
	}
	p.AnchorSet = p.Anchor != nil
	t, err := p.apply(t, m)
	if err != nil {
		return t, err
	}
	d.NextTrackSeq[a.Kind]++
	t.TrackID = fmt.Sprintf("%s%03d", soundTrackPrefix[a.Kind], d.NextTrackSeq[a.Kind])
	return t, nil
}

// UpdateSoundTrack writes the Creator's change on a track: the narration
// track takes only a new gain. It returns the changed track.
func UpdateSoundTrack(t SoundTrack, m EditManifest, p SoundTrackPatch) (SoundTrack, error) {
	if t.Type == SoundTrackVoiceover && !p.onlyGain() {
		return t, shapeError("track lời dẫn chỉ đổi được gain_db")
	}
	return p.apply(t, m)
}

// --- the mix plan ---------------------------------------------------------------------------

// SoundMixDir is the folder of mix m of version n, relative to the project's shared folder.
func SoundMixDir(version, mixNo int) string {
	return fmt.Sprintf("%s/v%d/m%d", SoundDir, version, mixNo)
}

// SoundMixOutput is where video-assembly writes a mix and the master's format.
type SoundMixOutput struct {
	Dir                string  `json:"dir"`
	MixName            string  `json:"mix_name"`
	VideoName          string  `json:"video_name"`
	SampleRate         int     `json:"sample_rate"`
	Channels           int     `json:"channels"`
	LoudnessTargetLUFS float64 `json:"loudness_target_lufs"`
	TruePeakMaxDBTP    float64 `json:"true_peak_max_dbtp"`
}

// SoundMixPicture is the picture lock whose video stream the final video copies.
type SoundMixPicture struct {
	VideoPath       string  `json:"video_path"`
	DurationSeconds float64 `json:"duration_seconds"`
	FPS             int     `json:"fps"`
}

// SoundMixVoice is the narration stem and how it is cleaned and levelled.
type SoundMixVoice struct {
	Path       string  `json:"path"`
	GainDB     float64 `json:"gain_db"`
	HighpassHz float64 `json:"highpass_hz"`
}

// SoundMixTrack is one music or sound effect track of the plan.
type SoundMixTrack struct {
	TrackID         string  `json:"track_id"`
	Type            string  `json:"type"`
	Path            string  `json:"path"`
	StartSeconds    float64 `json:"start_seconds"`
	SourceInSeconds float64 `json:"source_in_seconds"`
	DurationSeconds float64 `json:"duration_seconds"`
	GainDB          float64 `json:"gain_db"`
	FadeInSeconds   float64 `json:"fade_in_seconds"`
	FadeOutSeconds  float64 `json:"fade_out_seconds"`
	Loop            bool    `json:"loop"`
	Ducking         bool    `json:"ducking"`
}

// SoundMixDucking is how far and how fast ducked music goes down under a line.
type SoundMixDucking struct {
	DB             float64 `json:"db"`
	AttackSeconds  float64 `json:"attack_seconds"`
	ReleaseSeconds float64 `json:"release_seconds"`
}

// SoundMixWindow is when one narration line is read.
type SoundMixWindow struct {
	LineID       string  `json:"line_id"`
	StartSeconds float64 `json:"start_seconds"`
	EndSeconds   float64 `json:"end_seconds"`
}

// SoundMixPlan is what video-assembly mixes, exactly: the payload of
// mix_audio without event_type and mix_no. Paths are absolute. See ADR-0066.
type SoundMixPlan struct {
	Output           SoundMixOutput   `json:"output"`
	PictureLock      SoundMixPicture  `json:"picture_lock"`
	Voiceover        SoundMixVoice    `json:"voiceover"`
	Tracks           []SoundMixTrack  `json:"tracks"`
	Ducking          SoundMixDucking  `json:"ducking"`
	NarrationWindows []SoundMixWindow `json:"narration_windows"`
}

// libraryPath is the absolute path of a library file (relative to /shared/).
func libraryPath(rel string) string { return path.Join(SharedRoot, rel) }

// NarrationWindows are the reading windows of the edit-manifest's lines, cut
// at the end of the timeline; a line that starts after it has none.
func NarrationWindows(m EditManifest) []SoundMixWindow {
	total := m.Timeline.TotalSeconds
	out := make([]SoundMixWindow, 0, len(m.Narration.Lines))
	for _, l := range m.Narration.Lines {
		if l.StartSeconds >= total {
			continue
		}
		out = append(out, SoundMixWindow{LineID: l.LineID, StartSeconds: l.StartSeconds, EndSeconds: math.Min(l.EndSeconds(), total)})
	}
	return out
}

// BuildSoundMixPlan is the plan of mix mixNo of version n from the pinned
// edit-manifest m, the tracks and the settings.
func BuildSoundMixPlan(projectID string, version, mixNo int, m EditManifest, tracks []SoundTrack, s SoundMixSettings) SoundMixPlan {
	p := SoundMixPlan{
		Output: SoundMixOutput{Dir: SharedPath(projectID, SoundMixDir(version, mixNo)), MixName: SoundMixName, VideoName: SoundVideoName,
			SampleRate: s.SampleRate, Channels: s.Channels, LoudnessTargetLUFS: s.LoudnessTargetLUFS, TruePeakMaxDBTP: s.TruePeakMaxDBTP},
		PictureLock:      SoundMixPicture{VideoPath: SharedPath(projectID, m.PictureLockPath), DurationSeconds: m.Timeline.TotalSeconds, FPS: m.RenderSettings.FPS},
		Voiceover:        SoundMixVoice{Path: SharedPath(projectID, m.Narration.VoiceoverPath), HighpassHz: s.VoiceHighpassHz},
		Tracks:           []SoundMixTrack{},
		Ducking:          SoundMixDucking{DB: s.DuckingDB, AttackSeconds: s.DuckingAttackSeconds, ReleaseSeconds: s.DuckingReleaseSeconds},
		NarrationWindows: NarrationWindows(m),
	}
	for _, t := range tracks {
		if t.Type == SoundTrackVoiceover {
			p.Voiceover.GainDB = t.GainDB
			continue
		}
		p.Tracks = append(p.Tracks, SoundMixTrack{TrackID: t.TrackID, Type: t.Type, Path: libraryPath(t.Source.FilePath),
			StartSeconds: t.StartSeconds, SourceInSeconds: t.SourceInSeconds, DurationSeconds: t.DurationSeconds, GainDB: t.GainDB,
			FadeInSeconds: t.FadeInSeconds, FadeOutSeconds: t.FadeOutSeconds, Loop: t.Loop, Ducking: t.Ducking})
	}
	return p
}

// SoundMixHash is the hash of what a mix sounds like: the picture lock, the
// narration of the pinned edit-manifest, every track in track id order (type,
// file, content hash, place, cut, gain, fades, loop, ducking) and the
// settings. Licences are not part of it.
func SoundMixHash(m EditManifest, tracks []SoundTrack, s SoundMixSettings) string {
	type key struct {
		TrackID         string  `json:"track_id"`
		Type            string  `json:"type"`
		FilePath        string  `json:"file_path"`
		SHA256          string  `json:"sha256"`
		StartSeconds    float64 `json:"start_seconds"`
		SourceInSeconds float64 `json:"source_in_seconds"`
		DurationSeconds float64 `json:"duration_seconds"`
		GainDB          float64 `json:"gain_db"`
		FadeInSeconds   float64 `json:"fade_in_seconds"`
		FadeOutSeconds  float64 `json:"fade_out_seconds"`
		Loop            bool    `json:"loop"`
		Ducking         bool    `json:"ducking"`
	}
	keys := make([]key, 0, len(tracks))
	for _, t := range tracks {
		keys = append(keys, key{t.TrackID, t.Type, t.Source.FilePath, t.Source.SHA256, t.StartSeconds, t.SourceInSeconds, t.DurationSeconds,
			t.GainDB, t.FadeInSeconds, t.FadeOutSeconds, t.Loop, t.Ducking})
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].TrackID < keys[j].TrackID })
	narration := ""
	if m.Build != nil {
		narration = m.Build.NarrationHash
	}
	return hashJSON(struct {
		PictureLockPath string           `json:"picture_lock_path"`
		NarrationHash   string           `json:"narration_hash"`
		Tracks          []key            `json:"tracks"`
		Settings        SoundMixSettings `json:"mix_settings"`
	}{m.PictureLockPath, narration, keys, s})
}

// --- the mix log ----------------------------------------------------------------------------

// SoundMixRun is one row of sound_mixes. Paths are relative to the project's
// shared folder.
type SoundMixRun struct {
	MixNo          int                `json:"mix_no"`
	Version        int                `json:"version"`
	Status         string             `json:"status"`
	Plan           SoundMixPlan       `json:"plan"`
	MixHash        string             `json:"mix_hash"`
	FinalMixPath   string             `json:"final_mix_path"`
	VideoPath      string             `json:"video_path"`
	MixProjectPath string             `json:"mix_project_path"`
	VoiceStemPath  string             `json:"voice_stem_path"`
	BedStemPath    string             `json:"bed_stem_path"`
	Measurements   *SoundMeasurements `json:"measurements"`
	Note           string             `json:"note"`
	Error          string             `json:"error"`
	RequestedAt    time.Time          `json:"requested_at"`
	FinishedAt     *time.Time         `json:"finished_at"`
}

// Unfinished reports whether the mix has no outcome yet.
func (r SoundMixRun) Unfinished() bool { return r.Status == BuildPending || r.Status == BuildRunning }

// TimedOut reports whether an unfinished mix waited longer than timeout.
func (r SoundMixRun) TimedOut(now time.Time, timeout time.Duration) bool {
	return r.Unfinished() && now.Sub(r.RequestedAt) > timeout
}

// Running reports whether the mix still waits for its outcome in time.
func (r SoundMixRun) Running(now time.Time, timeout time.Duration) bool {
	return r.Unfinished() && !r.TimedOut(now, timeout)
}

// SoundMixResult is the outcome video-assembly reported for a mix, relayed by
// the orchestrator. Paths are absolute under /shared/{project_id}/sound/.
type SoundMixResult struct {
	Status        string             `json:"status"`
	FinalMixPath  string             `json:"final_mix_path"`
	VideoPath     string             `json:"video_path"`
	ProjectPath   string             `json:"project_path"`
	VoiceStemPath string             `json:"voice_stem_path"`
	BedStemPath   string             `json:"bed_stem_path"`
	Measurements  *SoundMeasurements `json:"measurements"`
	Error         string             `json:"error"`
}

// Validate checks a result is ready with its five paths under the project's
// sound folder, or failed. Missing measurements are accepted: the checks
// report them. It is ErrInvalidEdit otherwise.
func (r SoundMixResult) Validate(projectID string) error {
	switch r.Status {
	case BuildReady:
		root := path.Join(SharedRoot, projectID, SoundDir) + "/"
		for _, f := range []struct{ name, value string }{{"final_mix_path", r.FinalMixPath}, {"video_path", r.VideoPath},
			{"project_path", r.ProjectPath}, {"voice_stem_path", r.VoiceStemPath}, {"bed_stem_path", r.BedStemPath}} {
			p := strings.TrimSuffix(f.value, "/")
			if p == "" || path.Clean(p) != p || !strings.HasPrefix(p, root) {
				return shapeError("%s %q phải là đường dẫn dưới %s", f.name, f.value, root)
			}
		}
	case BuildFailed:
	default:
		return shapeError("status %q phải là ready hoặc failed", r.Status)
	}
	return nil
}

// Relative is the result with its paths relative to the project's shared
// folder; the mix project folder keeps a trailing slash.
func (r SoundMixResult) Relative(projectID string) SoundMixResult {
	if r.Status != BuildReady {
		return r
	}
	r.FinalMixPath = ProjectRelativePath(projectID, r.FinalMixPath)
	r.VideoPath = ProjectRelativePath(projectID, r.VideoPath)
	r.ProjectPath = ProjectRelativePath(projectID, strings.TrimSuffix(r.ProjectPath, "/")) + "/"
	r.VoiceStemPath = ProjectRelativePath(projectID, r.VoiceStemPath)
	r.BedStemPath = ProjectRelativePath(projectID, r.BedStemPath)
	return r
}

// --- the document ---------------------------------------------------------------------------

// SoundDocInput is what the document is made from: the version, its pins and
// pinned edit-manifest, the draft, the library rows its tracks use (live ones
// only) and the mix final_mix_path points to (nil when none).
type SoundDocInput struct {
	ProjectID string
	Version   int
	Refs      SoundSourceVersions
	Manifest  EditManifest
	Draft     SoundDraft
	Assets    map[string]AudioAsset
	Mix       *SoundMixRun
}

// BuildSoundMix is the document of a draft, as it would be locked. A library
// track carries the licence reference the library has now.
func BuildSoundMix(in SoundDocInput) SoundMix {
	tracks := make([]SoundTrack, 0, len(in.Draft.AudioTracks))
	for _, t := range in.Draft.AudioTracks {
		if a, ok := in.Assets[t.Source.AssetID]; ok && t.FromLibrary() {
			t.LicenseRef = a.LicenseRef
		}
		t.License = nil
		tracks = append(tracks, t)
	}
	doc := SoundMix{SchemaVersion: SoundSchemaVersion, ProjectID: in.ProjectID, DocumentID: SoundDocumentID(in.Version), Status: SoundInProgress,
		PictureLockPath: in.Manifest.PictureLockPath, AudioTracks: tracks, MixSettings: in.Draft.MixSettings, Version: in.Version,
		SourceVersions: in.Refs}
	if in.Draft.Approval != nil {
		a := *in.Draft.Approval
		doc.Approval = &a
	}
	if r := in.Mix; r != nil {
		mixedAt := r.RequestedAt
		if r.FinishedAt != nil {
			mixedAt = *r.FinishedAt
		}
		doc.FinalMixPath, doc.VideoWithFinalAudioPath = r.FinalMixPath, r.VideoPath
		doc.Measurements = r.Measurements
		doc.Mix = &SoundMixInfo{MixNo: r.MixNo, MixedAt: mixedAt, MixHash: r.MixHash, MixProjectPath: r.MixProjectPath,
			Stems: SoundStems{Voiceover: r.VoiceStemPath, Bed: r.BedStemPath}, Note: r.Note}
	}
	return doc
}

// LicenseSnapshot is the licence of a library row as a locked document keeps it.
func LicenseSnapshot(a AudioAsset) *SoundLicense {
	l := &SoundLicense{Title: a.Title, LicenseSource: a.LicenseSource, LicenseURL: a.LicenseURL, Conditions: a.Conditions,
		RequiresAttribution: a.RequiresAttribution, AttributionText: a.AttributionText}
	if a.ExpiresOn != "" {
		e := a.ExpiresOn
		l.ExpiresOn = &e
	}
	return l
}

// LockSoundMix turns a draft's document into the locked one: every library
// track takes the licence its file has in the library now. A track whose file
// is not among assets is an error; the lock must not go on without its licence.
func LockSoundMix(doc SoundMix, at time.Time, assets map[string]AudioAsset) (SoundMix, error) {
	out := doc
	out.Status = SoundLocked
	t := at
	out.LockedAt = &t
	out.AudioTracks = make([]SoundTrack, 0, len(doc.AudioTracks))
	for _, tr := range doc.AudioTracks {
		if tr.FromLibrary() {
			a, ok := assets[tr.Source.AssetID]
			if !ok {
				return SoundMix{}, fmt.Errorf("%w: %s", ErrAudioAssetNotFound, tr.Source.AssetID)
			}
			tr.LicenseRef, tr.License = a.LicenseRef, LicenseSnapshot(a)
		}
		out.AudioTracks = append(out.AudioTracks, tr)
	}
	return out, nil
}

// soundTracksKey is the tracks without their licence snapshot, for comparing versions.
func soundTracksKey(tracks []SoundTrack) string {
	out := make([]SoundTrack, 0, len(tracks))
	for _, t := range tracks {
		t.License = nil
		out = append(out, t)
	}
	return hashJSON(out)
}

// SameSoundMix reports whether a draft's document equals a locked version on
// what the lock compares: the final mix, the pins, the tracks and the settings.
func SameSoundMix(draft, locked SoundMix) bool {
	return draft.FinalMixPath == locked.FinalMixPath && draft.SourceVersions == locked.SourceVersions &&
		draft.MixSettings == locked.MixSettings && soundTracksKey(draft.AudioTracks) == soundTracksKey(locked.AudioTracks)
}

// --- formatting -----------------------------------------------------------------------------

// viNum writes a level or a count of decibels with a decimal comma and at most
// one decimal (−14; −0,2).
func viNum(v float64) string {
	return strings.Replace(strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64), ".", ",", 1)
}

// viDate writes YYYY-MM-DD as dd/mm/yyyy.
func viDate(isoDate string) string {
	t, err := time.Parse(audioDateLayout, isoDate)
	if err != nil {
		return isoDate
	}
	return t.Format("02/01/2006")
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func intOneOf(v int, list []int) bool {
	for _, x := range list {
		if v == x {
			return true
		}
	}
	return false
}

// --- errors ---------------------------------------------------------------------------------

// Errors of step 19 "Âm thanh & mix".
var (
	// ErrSoundInputsMissing: no edit-manifest is locked yet.
	ErrSoundInputsMissing = errors.New("edit-manifest.json chưa chốt ở bước 18")
	// ErrSoundLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrSoundLocked = errors.New("sound-mix đang ở bản chốt; mở khoá để sửa")
	// ErrSoundNoDraft: the step has no draft yet.
	ErrSoundNoDraft = errors.New("sound-mix chưa có bản nháp")
	// ErrSoundDraftExists: an unlock was asked while a draft already exists.
	ErrSoundDraftExists = errors.New("đã có bản nháp sound-mix")
	// ErrSoundNotLocked: an unlock was asked before any version was locked.
	ErrSoundNotLocked = errors.New("sound-mix chưa có bản chốt")
	// ErrSoundDraftChanged: the draft was written by another request since it was read.
	ErrSoundDraftChanged = errors.New("bản nháp sound-mix vừa được ghi ở request khác; tải lại rồi làm lại")
	// ErrSoundChecksFailed: a mix or a lock was refused while checks or blockers remain.
	ErrSoundChecksFailed = errors.New("chưa làm được vì máy kiểm còn lỗi")
	// ErrSoundMixRunning: a mix of the draft has not finished yet.
	ErrSoundMixRunning = errors.New("đang mix; chờ bản mix này xong hoặc huỷ")
	// ErrSoundMixFinished: the mix already has its outcome or was cancelled.
	ErrSoundMixFinished = errors.New("bản mix đã có kết quả hoặc đã huỷ")
	// ErrSoundMixNotCurrent: the approved mix is not the latest valid ready mix.
	ErrSoundMixNotCurrent = errors.New("bản mix này không phải bản mix hợp lệ mới nhất")
	// ErrSoundMixRequestFailed: the mix could not be handed to the orchestrator.
	ErrSoundMixRequestFailed = errors.New("không gửi được lệnh mix")
	// ErrSoundAssetNotUsable: a track was asked from a library file that is not usable.
	ErrSoundAssetNotUsable = errors.New("file kho chưa dùng được: thiếu giấy phép, hết hạn hoặc đang tải lên")
	// ErrUnknownSoundTrack: the draft has no track with this id.
	ErrUnknownSoundTrack = errors.New("không có track này")
	// ErrUnknownSoundMix: the video has no mix with this number.
	ErrUnknownSoundMix = errors.New("không có bản mix này")
	// ErrSoundVoiceTrack: the narration track cannot be removed.
	ErrSoundVoiceTrack = fmt.Errorf("%w: không xoá được track lời dẫn", ErrInvalidEdit)
)

// SoundMixChecksError refuses a mix while checks that block mixing remain; it
// carries them. It matches ErrSoundChecksFailed under errors.Is.
type SoundMixChecksError struct {
	Checks []SoundCheck
}

func (e *SoundMixChecksError) Error() string {
	texts := make([]string, 0, len(e.Checks))
	for _, c := range e.Checks {
		texts = append(texts, c.Text)
	}
	return "Chưa mix được: " + strings.Join(texts, " ")
}

// Is makes errors.Is(err, ErrSoundChecksFailed) hold.
func (e *SoundMixChecksError) Is(target error) bool { return target == ErrSoundChecksFailed }

// SoundLockError lists the reasons a lock was refused. It matches
// ErrSoundChecksFailed under errors.Is.
type SoundLockError struct {
	Blockers []string
}

func (e *SoundLockError) Error() string {
	return "chưa chốt được sound-mix: " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrSoundChecksFailed) hold.
func (e *SoundLockError) Is(target error) bool { return target == ErrSoundChecksFailed }
