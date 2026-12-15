package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Fixed values of the final-qc.json document (step 20 "QC cuối"). The
// checklist is fixed, the machine items are judged on raw measurements of the
// final video and the gate follows from the items and the issues. See ADR-0067.
const (
	FinalQCSchemaVersion = "1.0"
	FinalQCInProgress    = "in_progress"
	FinalQCLocked        = "locked"
	// FinalQCApprover is who ticks the Creator items, accepts issues and locks.
	FinalQCApprover = "creator"
	// FinalQCMachine marks what the machine wrote.
	FinalQCMachine = "machine"
	// FinalQCMeasureTimeout is how long a measurement may wait for its outcome
	// before the screen shows it failed, unless the service is configured otherwise.
	FinalQCMeasureTimeout = 15 * time.Minute
	// FinalQCPlatform is the one platform the publisher posts to.
	FinalQCPlatform = "youtube"
	// FinalQCIssuePrefix starts every issue id (QC-ISSUE-001).
	FinalQCIssuePrefix = "QC-ISSUE-"
	// FinalQCFPSTolerance is how far the measured frame rate may be from the
	// platform's, the tolerance of video-assembly's publish checks.
	FinalQCFPSTolerance = 0.5
	// finalQCMaxIssueText bounds the Creator's texts of an issue or a note.
	finalQCMaxIssueText = 2000
)

// Row statuses of final_qc_versions.
const (
	FinalQCRowDraft  = "draft"
	FinalQCRowLocked = "locked"
)

// Checklist groups, named as the Creator's template names them.
const (
	FQGroupContent   = "content"
	FQGroupPicture   = "picture"
	FQGroupAudio     = "audio"
	FQGroupTechnical = "technical"
)

// FinalQCGroups are the groups in the template's order.
var FinalQCGroups = []string{FQGroupContent, FQGroupPicture, FQGroupAudio, FQGroupTechnical}

// Who checks an item: the machine (never ticked), the Creator with an AI
// suggestion, or the Creator alone.
const (
	FQKindMachine = "machine"
	FQKindAI      = "ai"
	FQKindCreator = "creator"
)

// Results of an item. Accepted is a failed item whose linked issues are all
// accepted with a note, or a failed machine item with no issue rule the
// Creator accepted on its current message.
const (
	FQResultPending  = "pending"
	FQResultPass     = "pass"
	FQResultFail     = "fail"
	FQResultAccepted = "accepted"
)

// Issue severities, the scale of shot-review.
const (
	FQSeverityCritical = "critical"
	FQSeverityMajor    = "major"
	FQSeverityMinor    = "minor"
)

// Issue statuses and sources.
const (
	FQIssueOpen     = "open"
	FQIssueResolved = "resolved"
	FQIssueAccepted = "accepted"
	FQSourceMachine = "machine"
	FQSourceCreator = "creator"
)

// Gates of the decision. Hold exists only on a draft.
const (
	FQGateHold          = "hold"
	FQGatePass          = "pass"
	FQGatePassWithNotes = "pass_with_notes"
	FQGateFail          = "fail"
)

// Reasons step 21 stays closed.
const (
	FQClosedNotLocked     = "not_locked"
	FQClosedReopened      = "reopened"
	FQClosedStaleSoundMix = "stale_sound_mix"
	FQClosedStaleChain    = "stale_chain"
)

// FinalQCFixSteps are the steps an issue may send the Creator back to.
var FinalQCFixSteps = []int{7, 13, 16, 17, 18, 19}

// FinalQCItemSpec is one fixed item of the checklist. A machine item has its
// rule, the severity of the issue its failure raises and the step that fixes it.
type FinalQCItemSpec struct {
	ItemID   string
	Group    string
	Text     string
	Kind     string
	Required bool
	RuleCode string
	Severity string
	FixStep  int
}

// FinalQCCatalog is the checklist of v1, in the order of the Creator's template.
var FinalQCCatalog = []FinalQCItemSpec{
	{ItemID: "C-01", Group: FQGroupContent, Text: "Câu hỏi trung tâm được trả lời", Kind: FQKindAI, Required: true},
	{ItemID: "C-02", Group: FQGroupContent, Text: "Các claim khoa học đã được đối chiếu với nguồn", Kind: FQKindAI, Required: true},
	{ItemID: "C-03", Group: FQGroupContent, Text: "Lời đọc khớp kịch bản đã chốt", Kind: FQKindMachine, Required: true,
		RuleCode: FQNarration, Severity: FQSeverityMajor, FixStep: 18},
	{ItemID: "P-01", Group: FQGroupPicture, Text: "Không có khung đen ngoài chủ ý", Kind: FQKindMachine, Required: true,
		RuleCode: FQBlack, Severity: FQSeverityMinor, FixStep: 17},
	{ItemID: "P-02", Group: FQGroupPicture, Text: "Hình đúng ngôn ngữ hình ảnh đã chốt, không lỗi hiển thị", Kind: FQKindCreator, Required: true},
	{ItemID: "P-03", Group: FQGroupPicture, Text: "Kiểm tra chuyển cảnh", Kind: FQKindCreator, Required: true},
	{ItemID: "A-01", Group: FQGroupAudio, Text: "Voice-over rõ", Kind: FQKindCreator, Required: true},
	{ItemID: "A-02", Group: FQGroupAudio, Text: "Không clipping nghe thấy", Kind: FQKindMachine, Required: true,
		RuleCode: FQTruePeak, Severity: FQSeverityMajor, FixStep: 19},
	{ItemID: "A-03", Group: FQGroupAudio, Text: "Độ to đúng mục tiêu nền tảng", Kind: FQKindMachine, Required: true,
		RuleCode: FQLoudness, Severity: FQSeverityMinor, FixStep: 19},
	{ItemID: "A-04", Group: FQGroupAudio, Text: "Giấy phép nhạc và hiệu ứng còn hiệu lực", Kind: FQKindMachine, Required: true,
		RuleCode: FQLicense, Severity: FQSeverityCritical, FixStep: 19},
	{ItemID: "A-05", Group: FQGroupAudio, Text: "Âm thanh khớp hình", Kind: FQKindMachine, Required: true,
		RuleCode: FQAVSync, Severity: FQSeverityMajor, FixStep: 19},
	{ItemID: "T-01", Group: FQGroupTechnical, Text: "Độ phân giải theo nền tảng", Kind: FQKindMachine, Required: true,
		RuleCode: FQResolution, Severity: FQSeverityMajor, FixStep: 16},
	{ItemID: "T-02", Group: FQGroupTechnical, Text: "Frame rate theo nền tảng", Kind: FQKindMachine, Required: true,
		RuleCode: FQFPS, Severity: FQSeverityMajor, FixStep: 16},
	{ItemID: "T-03", Group: FQGroupTechnical, Text: "Codec và định dạng file theo nền tảng", Kind: FQKindMachine, Required: true,
		RuleCode: FQCodec, Severity: FQSeverityMajor, FixStep: 19},
	{ItemID: "T-04", Group: FQGroupTechnical, Text: "Thời lượng nằm trong khoảng của định dạng video", Kind: FQKindMachine, Required: false,
		RuleCode: FQDurationRange},
}

// FinalQCItemSpecOf returns the catalog entry of an item id.
func FinalQCItemSpecOf(itemID string) (FinalQCItemSpec, bool) {
	for _, s := range FinalQCCatalog {
		if s.ItemID == itemID {
			return s, true
		}
	}
	return FinalQCItemSpec{}, false
}

// --- inputs ------------------------------------------------------------------------------------

// FinalQCInputName names one input box of step 20.
type FinalQCInputName string

// The inputs of step 20 in screen order. Only the sound-mix is chosen; the
// documents below it are the versions its chain was built from, and the
// platform spec is read from the project settings.
const (
	FQInputSoundMix            FinalQCInputName = "sound_mix"
	FQInputEditManifest        FinalQCInputName = "edit_manifest"
	FQInputShotReview          FinalQCInputName = "shot_review"
	FQInputAnimationProduction FinalQCInputName = "animation_production"
	FQInputMotionSpec          FinalQCInputName = "motion_spec"
	FQInputScript              FinalQCInputName = "script"
	FQInputPlatformSpec        FinalQCInputName = "platform_spec"
)

// FinalQCInputs are the input boxes of the screen, in order.
var FinalQCInputs = []FinalQCInputName{FQInputSoundMix, FQInputEditManifest, FQInputShotReview, FQInputAnimationProduction,
	FQInputMotionSpec, FQInputScript, FQInputPlatformSpec}

// FinalQCInputSteps is the step of the flow that makes each input; the
// platform spec lives in the project settings (0).
var FinalQCInputSteps = map[FinalQCInputName]int{FQInputSoundMix: 19, FQInputEditManifest: 18, FQInputShotReview: 17,
	FQInputAnimationProduction: 16, FQInputMotionSpec: 13, FQInputScript: 7, FQInputPlatformSpec: 0}

// FinalQCInputFiles names each input as the Creator knows it.
var FinalQCInputFiles = map[FinalQCInputName]string{
	FQInputSoundMix: "sound-mix.json", FQInputEditManifest: "edit-manifest.json", FQInputShotReview: "shot-review.json",
	FQInputAnimationProduction: "animation-production.json", FQInputMotionSpec: "motion-spec.json", FQInputScript: "script-final.json",
	FQInputPlatformSpec: "platform-spec",
}

// finalQCChainReopenStep is the step to open when a document of the chain has
// a newer locked version: the step right after the one that made it.
var finalQCChainReopenStep = map[FinalQCInputName]int{FQInputEditManifest: 19, FQInputShotReview: 18,
	FQInputAnimationProduction: 17, FQInputMotionSpec: 16, FQInputScript: 13}

// FinalQCSourceVersions are the inputs a draft pins (input_refs) and a locked
// document records (source_versions). Only SoundMix is chosen; the numbers
// below it are copied from that sound-mix's source_versions; PlatformSpec is
// the hash of the platform spec when it was pinned.
type FinalQCSourceVersions struct {
	SoundMix            int    `json:"sound_mix"`
	EditManifest        int    `json:"edit_manifest"`
	ShotReview          int    `json:"shot_review"`
	AnimationProduction int    `json:"animation_production"`
	MotionSpec          int    `json:"motion_spec"`
	Script              int    `json:"script"`
	PlatformSpec        string `json:"platform_spec"`
}

// FinalQCRefsOf are the pins of sound-mix version n with document s and the
// platform spec of hash specHash.
func FinalQCRefsOf(n int, s SoundMix, specHash string) FinalQCSourceVersions {
	return FinalQCSourceVersions{SoundMix: n, EditManifest: s.SourceVersions.EditManifest, ShotReview: s.SourceVersions.ShotReview,
		AnimationProduction: s.SourceVersions.AnimationProduction, MotionSpec: s.SourceVersions.MotionSpec, Script: s.SourceVersions.Script,
		PlatformSpec: specHash}
}

// FinalQCChain is what is locked now: the latest sound-mix and the latest
// versions of the documents of its chain.
type FinalQCChain struct {
	LatestSoundMix     int
	LatestEditManifest int
	LatestShotReview   int
	LatestAnimation    int
	LatestMotion       int
	LatestScript       int
}

// --- the platform spec -------------------------------------------------------------------------

// PlatformSettings are the project settings the platform spec is built from,
// as the orchestrator keeps them. VideoFormatID "" means the project picked no
// format; VideoFormatVersion 0 means the latest version of the format.
type PlatformSettings struct {
	RenderQuality      string
	VideoOutputMode    string
	VideoFormatID      string
	VideoFormatVersion int
}

// VideoFormat is the length range of a video format, as the orchestrator keeps it.
type VideoFormat struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Version    int     `json:"version"`
	MinSeconds float64 `json:"min_seconds"`
	MaxSeconds float64 `json:"max_seconds"`
}

// FinalQCPlatformSpec is what the final video must meet: the size and frame
// rate of the project's render quality, the fixed encoding of steps 18–19,
// the length range of the project's video format (absent when the project has
// no format) and the audio limits of the service.
type FinalQCPlatformSpec struct {
	Platform            string   `json:"platform"`
	RenderQuality       string   `json:"render_quality"`
	Width               int      `json:"width"`
	Height              int      `json:"height"`
	FPS                 int      `json:"fps"`
	OutputMode          string   `json:"output_mode"`
	Container           string   `json:"container"`
	VideoCodec          string   `json:"video_codec"`
	PixFmt              string   `json:"pix_fmt"`
	AudioCodec          string   `json:"audio_codec"`
	AudioSampleRate     int      `json:"audio_sample_rate"`
	Faststart           bool     `json:"faststart"`
	FormatID            string   `json:"format_id"`
	FormatVersion       int      `json:"format_version"`
	FormatName          string   `json:"format_name"`
	MinSeconds          *float64 `json:"min_seconds"`
	MaxSeconds          *float64 `json:"max_seconds"`
	LoudnessTargetLUFS  float64  `json:"loudness_target_lufs"`
	LoudnessToleranceLU float64  `json:"loudness_tolerance_lu"`
	TruePeakMaxDBTP     float64  `json:"true_peak_max_dbtp"`
}

// The fixed encoding of the final video, the way steps 18 and 19 build it.
const (
	FinalQCContainer       = "mp4"
	FinalQCVideoCodec      = "h264"
	FinalQCPixFmt          = "yuv420p"
	FinalQCAudioCodec      = "aac"
	FinalQCAudioSampleRate = 48000
)

// BuildFinalQCPlatformSpec builds the platform spec from the project settings,
// the project's video format (nil when it picked none) and the limits. A
// render quality the service has no size for is ErrRenderSettingsUnknown.
func BuildFinalQCPlatformSpec(s PlatformSettings, f *VideoFormat, t FinalQCThresholds) (FinalQCPlatformSpec, error) {
	rs, err := RenderSettingsFor(s.RenderQuality)
	if err != nil {
		return FinalQCPlatformSpec{}, err
	}
	spec := FinalQCPlatformSpec{Platform: FinalQCPlatform, RenderQuality: rs.Quality, Width: rs.Width, Height: rs.Height, FPS: rs.FPS,
		OutputMode: s.VideoOutputMode, Container: FinalQCContainer, VideoCodec: FinalQCVideoCodec, PixFmt: FinalQCPixFmt,
		AudioCodec: FinalQCAudioCodec, AudioSampleRate: FinalQCAudioSampleRate, Faststart: true, FormatID: s.VideoFormatID,
		FormatVersion: s.VideoFormatVersion, LoudnessTargetLUFS: t.LoudnessTargetLUFS, LoudnessToleranceLU: t.LoudnessToleranceLU,
		TruePeakMaxDBTP: t.TruePeakMaxDBTP}
	if f != nil {
		minS, maxS := f.MinSeconds, f.MaxSeconds
		spec.FormatID, spec.FormatVersion, spec.FormatName, spec.MinSeconds, spec.MaxSeconds = f.ID, f.Version, f.Name, &minS, &maxS
	}
	return spec, nil
}

// Hash is the hash a draft pins in input_refs.platform_spec.
func (p FinalQCPlatformSpec) Hash() string { return hashJSON(p) }

// specChange names the first field that differs between the pinned spec and
// the current one, with both values, for FQ-SPEC-STALE.
func specChange(old, now FinalQCPlatformSpec) (field, a, b string) {
	optional := func(v *float64) string {
		if v == nil {
			return "—"
		}
		return viSec(*v)
	}
	for _, f := range []struct{ name, a, b string }{
		{"chất lượng render", old.RenderQuality, now.RenderQuality},
		{"chế độ video", old.OutputMode, now.OutputMode},
		{"định dạng video", old.FormatID, now.FormatID},
		{"phiên bản định dạng", fmt.Sprint(old.FormatVersion), fmt.Sprint(now.FormatVersion)},
		{"thời lượng tối thiểu", optional(old.MinSeconds), optional(now.MinSeconds)},
		{"thời lượng tối đa", optional(old.MaxSeconds), optional(now.MaxSeconds)},
		{"loudness đích", viNum(old.LoudnessTargetLUFS), viNum(now.LoudnessTargetLUFS)},
		{"dung sai loudness", viNum(old.LoudnessToleranceLU), viNum(now.LoudnessToleranceLU)},
		{"trần true peak", viNum(old.TruePeakMaxDBTP), viNum(now.TruePeakMaxDBTP)},
	} {
		if f.a != f.b {
			return f.name, f.a, f.b
		}
	}
	return "thông số nền tảng", old.Hash()[:8], now.Hash()[:8]
}

// --- the thresholds ----------------------------------------------------------------------------

// FinalQCThresholds are the limits of the machine items. They are proposals
// not yet measured on real videos; the service reads them from FINAL_QC_*
// variables.
type FinalQCThresholds struct {
	LoudnessTargetLUFS       float64 `json:"loudness_target_lufs"`
	LoudnessToleranceLU      float64 `json:"loudness_tolerance_lu"`
	TruePeakMaxDBTP          float64 `json:"true_peak_max_dbtp"`
	BlackMinSeconds          float64 `json:"black_min_seconds"`
	BlackPixelThreshold      float64 `json:"black_pixel_threshold"`
	BlackPictureThreshold    float64 `json:"black_picture_threshold"`
	AVOffsetToleranceSeconds float64 `json:"av_offset_tolerance_seconds"`
	LicenseWarnDays          int     `json:"license_warn_days"`
}

// DefaultFinalQCThresholds are the contract's proposed limits: the defaults of
// video-assembly's loudness checks and of sound-mix, and the black-frame
// parameters of shot-review.
func DefaultFinalQCThresholds() FinalQCThresholds {
	return FinalQCThresholds{LoudnessTargetLUFS: -14, LoudnessToleranceLU: 1.5, TruePeakMaxDBTP: -1.0, BlackMinSeconds: 0.1,
		BlackPixelThreshold: 0.10, BlackPictureThreshold: 0.98, AVOffsetToleranceSeconds: 0.02, LicenseWarnDays: 30}
}

// Validate checks the limits are within what video-assembly accepts and make sense.
func (t FinalQCThresholds) Validate() error {
	switch {
	case !finite(t.LoudnessTargetLUFS) || t.LoudnessTargetLUFS < SoundLoudnessMinLUFS || t.LoudnessTargetLUFS > SoundLoudnessMaxLUFS:
		return fmt.Errorf("FINAL_QC_LOUDNESS_TARGET_LUFS must be between %v and %v", SoundLoudnessMinLUFS, SoundLoudnessMaxLUFS)
	case !(t.LoudnessToleranceLU > 0):
		return fmt.Errorf("FINAL_QC_LOUDNESS_TOLERANCE_LU must be positive")
	case !finite(t.TruePeakMaxDBTP) || t.TruePeakMaxDBTP < SoundTruePeakMinDBTP || t.TruePeakMaxDBTP > SoundTruePeakMaxDBTP:
		return fmt.Errorf("FINAL_QC_TRUE_PEAK_MAX_DBTP must be between %v and %v", SoundTruePeakMinDBTP, SoundTruePeakMaxDBTP)
	case !(t.BlackMinSeconds >= 0.01 && t.BlackMinSeconds <= 10):
		return fmt.Errorf("FINAL_QC_BLACK_MIN_SECONDS must be between 0.01 and 10")
	case !(t.BlackPixelThreshold >= 0 && t.BlackPixelThreshold <= 1) || !(t.BlackPictureThreshold >= 0 && t.BlackPictureThreshold <= 1):
		return fmt.Errorf("FINAL_QC_BLACK_PIXEL_THRESHOLD and FINAL_QC_BLACK_PICTURE_THRESHOLD must be between 0 and 1")
	case !(t.AVOffsetToleranceSeconds > 0):
		return fmt.Errorf("FINAL_QC_AV_OFFSET_TOLERANCE_SECONDS must be positive")
	case t.LicenseWarnDays < 0:
		return fmt.Errorf("FINAL_QC_LICENSE_WARN_DAYS must be 0 or more")
	}
	return nil
}

// --- measurements ------------------------------------------------------------------------------

// FQFormatMeasure is what ffprobe read of the container. HasAudio false is a
// file with no audio stream; absent is a file that could not be read for it.
type FQFormatMeasure struct {
	FormatName      *string  `json:"format_name,omitempty"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	SizeBytes       *float64 `json:"size_bytes,omitempty"`
	BitRate         *float64 `json:"bit_rate,omitempty"`
	Faststart       *bool    `json:"faststart,omitempty"`
	HasVideo        *bool    `json:"has_video,omitempty"`
	HasAudio        *bool    `json:"has_audio,omitempty"`
}

// FQVideoMeasure is what ffprobe read of the video stream; FrameRate comes from r_frame_rate.
type FQVideoMeasure struct {
	CodecName       *string  `json:"codec_name,omitempty"`
	Profile         *string  `json:"profile,omitempty"`
	PixFmt          *string  `json:"pix_fmt,omitempty"`
	Width           *int     `json:"width,omitempty"`
	Height          *int     `json:"height,omitempty"`
	FrameRate       *float64 `json:"frame_rate,omitempty"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	StartTime       *float64 `json:"start_time,omitempty"`
}

// FQAudioMeasure is what ffprobe read of the audio stream.
type FQAudioMeasure struct {
	CodecName       *string  `json:"codec_name,omitempty"`
	SampleRate      *int     `json:"sample_rate,omitempty"`
	Channels        *int     `json:"channels,omitempty"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	StartTime       *float64 `json:"start_time,omitempty"`
}

// FQLoudnessMeasure is what ebur128 (peak=true) measured on the whole file.
type FQLoudnessMeasure struct {
	IntegratedLUFS  *float64 `json:"integrated_lufs,omitempty"`
	TruePeakDBTP    *float64 `json:"true_peak_dbtp,omitempty"`
	LoudnessRangeLU *float64 `json:"loudness_range_lu,omitempty"`
}

// FQBlackSegment is one black stretch blackdetect found.
type FQBlackSegment struct {
	StartSeconds float64 `json:"start_seconds"`
	EndSeconds   float64 `json:"end_seconds"`
}

// FinalQCMeasurements are the raw measurements video-assembly made of the
// final video. A field that could not be measured is absent (nil), never a
// guessed number; BlackSegments empty means measured with no black stretch.
type FinalQCMeasurements struct {
	Format        *FQFormatMeasure   `json:"format,omitempty"`
	Video         *FQVideoMeasure    `json:"video,omitempty"`
	Audio         *FQAudioMeasure    `json:"audio,omitempty"`
	Loudness      *FQLoudnessMeasure `json:"loudness,omitempty"`
	BlackSegments *[]FQBlackSegment  `json:"black_segments,omitempty"`
}

// FinalQCMeasured is the document's measurements: the raw measurements of the
// measurement in use, with its number and time.
type FinalQCMeasured struct {
	MeasureNo  int       `json:"measure_no"`
	MeasuredAt time.Time `json:"measured_at"`
	FinalQCMeasurements
}

// FQBlackPlan is how video-assembly looks for black stretches.
type FQBlackPlan struct {
	MinSeconds       float64 `json:"min_seconds"`
	PixelThreshold   float64 `json:"pixel_threshold"`
	PictureThreshold float64 `json:"picture_threshold"`
}

// FinalQCMeasurePlan is what video-assembly measures: the payload of
// measure_final_video without event_type and measure_no. VideoPath is absolute.
type FinalQCMeasurePlan struct {
	VideoPath string      `json:"video_path"`
	Black     FQBlackPlan `json:"black"`
}

// BuildFinalQCMeasurePlan is the plan that measures the final video at
// videoPath (relative to the project's shared folder) with the limits t.
func BuildFinalQCMeasurePlan(projectID, videoPath string, t FinalQCThresholds) FinalQCMeasurePlan {
	return FinalQCMeasurePlan{VideoPath: SharedPath(projectID, videoPath),
		Black: FQBlackPlan{MinSeconds: t.BlackMinSeconds, PixelThreshold: t.BlackPixelThreshold, PictureThreshold: t.BlackPictureThreshold}}
}

// FinalQCMeasureRun is one row of final_qc_measures. VideoPath is relative to
// the project's shared folder.
type FinalQCMeasureRun struct {
	MeasureNo    int                  `json:"measure_no"`
	Version      int                  `json:"version"`
	Status       string               `json:"status"`
	VideoPath    string               `json:"video_path"`
	Plan         FinalQCMeasurePlan   `json:"plan"`
	Measurements *FinalQCMeasurements `json:"measurements"`
	Error        string               `json:"error"`
	RequestedAt  time.Time            `json:"requested_at"`
	FinishedAt   *time.Time           `json:"finished_at"`
}

// Unfinished reports whether the measurement has no outcome yet.
func (r FinalQCMeasureRun) Unfinished() bool {
	return r.Status == BuildPending || r.Status == BuildRunning
}

// TimedOut reports whether an unfinished measurement waited longer than timeout.
func (r FinalQCMeasureRun) TimedOut(now time.Time, timeout time.Duration) bool {
	return r.Unfinished() && now.Sub(r.RequestedAt) > timeout
}

// Running reports whether the measurement still waits for its outcome in time.
func (r FinalQCMeasureRun) Running(now time.Time, timeout time.Duration) bool {
	return r.Unfinished() && !r.TimedOut(now, timeout)
}

// FinalQCMeasureTimeoutMessage is the error shown for a measurement with no
// outcome after timeout.
func FinalQCMeasureTimeoutMessage(timeout time.Duration) string {
	return fmt.Sprintf("không nhận được kết quả đo sau %d phút", int(timeout.Minutes()))
}

// FinalQCMeasureResult is the outcome video-assembly reported for a
// measurement, relayed by the orchestrator.
type FinalQCMeasureResult struct {
	Status       string               `json:"status"`
	Measurements *FinalQCMeasurements `json:"measurements"`
	Error        string               `json:"error"`
}

// Validate checks a result is ready or failed. A ready result with missing
// fields is accepted: the checks report them. It is ErrInvalidEdit otherwise.
func (r FinalQCMeasureResult) Validate() error {
	if r.Status != BuildReady && r.Status != BuildFailed {
		return shapeError("status %q phải là ready hoặc failed", r.Status)
	}
	return nil
}

// --- the draft and the document ----------------------------------------------------------------

// FinalQCItemState is what the Creator set on an ai or creator item, or the
// Creator's acceptance of a failed machine item that raises no issue.
// AcceptedMessage is the machine's message the acceptance was given on: the
// acceptance holds only while the machine says the same.
type FinalQCItemState struct {
	Result          string     `json:"result"`
	Note            string     `json:"note"`
	CheckedAt       *time.Time `json:"checked_at"`
	AcceptedMessage string     `json:"accepted_message,omitempty"`
}

// FinalQCIssue is one element of issues.
type FinalQCIssue struct {
	IssueID   string    `json:"issue_id"`
	Group     string    `json:"group"`
	ItemID    *string   `json:"item_id"`
	Severity  string    `json:"severity"`
	Issue     string    `json:"issue"`
	Action    string    `json:"action"`
	FixStep   *int      `json:"fix_step"`
	AtSeconds *float64  `json:"at_seconds"`
	ShotID    *string   `json:"shot_id"`
	Source    string    `json:"source"`
	RuleCode  *string   `json:"rule_code"`
	Status    string    `json:"status"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ItemIs reports whether the issue is linked to item itemID.
func (i FinalQCIssue) ItemIs(itemID string) bool { return i.ItemID != nil && *i.ItemID == itemID }

// FinalQCCentralQuestion is the AI's suggestion on the central question.
type FinalQCCentralQuestion struct {
	Question string   `json:"question"`
	Verdict  string   `json:"verdict"`
	LineIDs  []string `json:"line_ids"`
	Reason   string   `json:"reason"`
}

// FinalQCClaim is the AI's suggestion on one scientific claim of the narration.
type FinalQCClaim struct {
	ClaimID string   `json:"claim_id"`
	LineIDs []string `json:"line_ids"`
	Text    string   `json:"text"`
	FactIDs []string `json:"fact_ids"`
	Verdict string   `json:"verdict"`
	Reason  string   `json:"reason"`
}

// FinalQCClaimCounts counts the claims per verdict.
type FinalQCClaimCounts struct {
	Match       int `json:"match"`
	Check       int `json:"check"`
	Unsupported int `json:"unsupported"`
}

// Claim verdicts that ask the Creator to look again.
const (
	FQClaimMatch       = "match"
	FQClaimCheck       = "check"
	FQClaimUnsupported = "unsupported"
)

// FinalQCContentReview is an applied AI suggestion on the content. It never
// changes an item's result. Note is the Creator's note the run was made with,
// part of InputHash.
type FinalQCContentReview struct {
	RunID           string                 `json:"run_id"`
	ScriptVersion   int                    `json:"script_version"`
	InputHash       string                 `json:"input_hash"`
	Note            string                 `json:"note"`
	AppliedAt       time.Time              `json:"applied_at"`
	CentralQuestion FinalQCCentralQuestion `json:"central_question"`
	Claims          []FinalQCClaim         `json:"claims"`
	Counts          FinalQCClaimCounts     `json:"counts"`
}

// FinalQCDraft is the doc column of a draft row: the Creator's results of the
// ai and creator items, every issue (machine and Creator), the applied AI
// suggestion, the last issue number given and the platform spec pinned with
// input_refs.platform_spec.
type FinalQCDraft struct {
	Items         map[string]FinalQCItemState `json:"items"`
	Issues        []FinalQCIssue              `json:"issues"`
	ContentReview *FinalQCContentReview       `json:"content_review"`
	NextIssueSeq  int                         `json:"next_issue_seq"`
	PlatformSpec  FinalQCPlatformSpec         `json:"platform_spec"`
}

// Normalize turns absent lists and maps into empty ones and gives every ai
// and creator item a state.
func (d *FinalQCDraft) Normalize() {
	if d.Items == nil {
		d.Items = map[string]FinalQCItemState{}
	}
	if d.Issues == nil {
		d.Issues = []FinalQCIssue{}
	}
	for _, s := range FinalQCCatalog {
		if s.Kind == FQKindMachine {
			continue
		}
		if st, ok := d.Items[s.ItemID]; !ok || st.Result == "" {
			st.Result = FQResultPending
			d.Items[s.ItemID] = st
		}
	}
}

// Copy returns a draft whose maps and lists can be changed without touching d.
func (d FinalQCDraft) Copy() FinalQCDraft {
	d.Normalize()
	out := d
	out.Items = make(map[string]FinalQCItemState, len(d.Items))
	for k, v := range d.Items {
		out.Items[k] = v
	}
	out.Issues = append([]FinalQCIssue{}, d.Issues...)
	if d.ContentReview != nil {
		c := *d.ContentReview
		out.ContentReview = &c
	}
	return out
}

// NewFinalQCDraft is the draft a video starts step 20 with, on the platform spec spec.
func NewFinalQCDraft(spec FinalQCPlatformSpec) FinalQCDraft {
	d := FinalQCDraft{PlatformSpec: spec}
	d.Normalize()
	return d
}

// RefreshFinalQCDraft moves a draft to a new pin. When the final video
// changed, every ai and creator item goes back to pending (its note kept),
// every acceptance of a machine item is dropped and every accepted issue goes
// back to open (its note kept): what was seen on the old video says nothing
// about the new one. The platform spec is pinned anew.
func RefreshFinalQCDraft(d FinalQCDraft, videoChanged bool, spec FinalQCPlatformSpec, now time.Time) FinalQCDraft {
	out := d.Copy()
	out.PlatformSpec = spec
	if !videoChanged {
		return out
	}
	for id, st := range out.Items {
		if s, ok := FinalQCItemSpecOf(id); ok && s.Kind == FQKindMachine {
			delete(out.Items, id)
			continue
		}
		st.Result, st.CheckedAt = FQResultPending, nil
		out.Items[id] = st
	}
	for i, is := range out.Issues {
		if is.Status == FQIssueAccepted {
			is.Status, is.UpdatedAt = FQIssueOpen, now
			out.Issues[i] = is
		}
	}
	return out
}

// FinalQCItem is one item of a checklist group.
type FinalQCItem struct {
	ItemID    string         `json:"item_id"`
	Text      string         `json:"text"`
	Required  bool           `json:"required"`
	Kind      string         `json:"kind"`
	Checked   bool           `json:"checked"`
	Result    string         `json:"result"`
	RuleCode  *string        `json:"rule_code"`
	Measured  map[string]any `json:"measured"`
	Expected  map[string]any `json:"expected"`
	Evidence  map[string]any `json:"evidence"`
	Message   string         `json:"message"`
	IssueIDs  []string       `json:"issue_ids"`
	Note      string         `json:"note"`
	CheckedBy *string        `json:"checked_by"`
	CheckedAt *time.Time     `json:"checked_at"`
}

// FinalQCChecklist is the four groups of the template.
type FinalQCChecklist struct {
	Content   []FinalQCItem `json:"content"`
	Picture   []FinalQCItem `json:"picture"`
	Audio     []FinalQCItem `json:"audio"`
	Technical []FinalQCItem `json:"technical"`
}

// Group returns the items of a group.
func (c FinalQCChecklist) Group(group string) []FinalQCItem {
	switch group {
	case FQGroupContent:
		return c.Content
	case FQGroupPicture:
		return c.Picture
	case FQGroupAudio:
		return c.Audio
	default:
		return c.Technical
	}
}

// All returns every item in template order.
func (c FinalQCChecklist) All() []FinalQCItem {
	out := []FinalQCItem{}
	for _, g := range FinalQCGroups {
		out = append(out, c.Group(g)...)
	}
	return out
}

// Item returns the item of the checklist with id itemID.
func (c FinalQCChecklist) Item(itemID string) (FinalQCItem, bool) {
	for _, it := range c.All() {
		if it.ItemID == itemID {
			return it, true
		}
	}
	return FinalQCItem{}, false
}

// FinalQCDecision is the Decision line of the template. In a draft Gate and
// MachineGate are both the gate the machine derives from the items and the
// issues, a suggestion; once locked Gate is the Creator's decision. A locked
// document without MachineGate carries the machine's gate in Gate.
// See ADR-0073.
type FinalQCDecision struct {
	Gate        string     `json:"gate"`
	MachineGate string     `json:"machine_gate"`
	Text        string     `json:"text"`
	Note        string     `json:"note"`
	DecidedBy   *string    `json:"decided_by"`
	DecidedAt   *time.Time `json:"decided_at"`
}

// Overridden reports whether the Creator locked a gate other than the
// machine's suggestion.
func (d FinalQCDecision) Overridden() bool { return d.MachineGate != "" && d.MachineGate != d.Gate }

// fqGateLabels are the gates the Creator may lock, as the Decision line writes them.
var fqGateLabels = map[string]string{FQGatePass: "PASS", FQGatePassWithNotes: "PASS WITH NOTES", FQGateFail: "FAIL"}

// ValidFinalQCDecision checks a gate the Creator locks: pass, pass_with_notes
// or fail; anything else is ErrInvalidEdit.
func ValidFinalQCDecision(gate string) error {
	if _, ok := fqGateLabels[gate]; !ok {
		return shapeError("gate phải là pass, pass_with_notes hoặc fail")
	}
	return nil
}

// FinalQC is the final-qc.json document.
type FinalQC struct {
	SchemaVersion  string                `json:"schema_version"`
	ProjectID      string                `json:"project_id"`
	DocumentID     string                `json:"document_id"`
	Status         string                `json:"status"`
	VideoPath      string                `json:"video_path"`
	Checklist      FinalQCChecklist      `json:"checklist"`
	Issues         []FinalQCIssue        `json:"issues"`
	Decision       FinalQCDecision       `json:"decision"`
	ContentReview  *FinalQCContentReview `json:"content_review"`
	PlatformSpec   FinalQCPlatformSpec   `json:"platform_spec"`
	Measurements   *FinalQCMeasured      `json:"measurements"`
	Version        int                   `json:"version"`
	LockedAt       *time.Time            `json:"locked_at"`
	SourceVersions FinalQCSourceVersions `json:"source_versions"`
}

// FinalQCDocumentID is the document id of a version.
func FinalQCDocumentID(version int) string { return fmt.Sprintf("final-qc-v%d", version) }

// LockFinalQC turns a draft's document into the locked one with the Creator's
// gate and decision note, at at. The machine's gate stays in MachineGate; when
// the Creator's gate differs, the Decision line names both.
func LockFinalQC(doc FinalQC, gate, note string, at time.Time) FinalQC {
	out := doc
	out.Status = FinalQCLocked
	t := at
	out.LockedAt = &t
	by := FinalQCApprover
	if out.Decision.MachineGate == "" {
		out.Decision.MachineGate = out.Decision.Gate
	}
	if gate != out.Decision.MachineGate {
		out.Decision.Text = fmt.Sprintf("%s — Creator chốt khác đề xuất của máy. Máy: %s", fqGateLabels[gate], out.Decision.Text)
	}
	out.Decision.Gate = gate
	out.Decision.Note, out.Decision.DecidedBy, out.Decision.DecidedAt = note, &by, &t
	return out
}

// finalQCLockKey is what the lock compares with the previous locked version,
// the gate left out: SameFinalQC compares it on its own.
func finalQCLockKey(doc FinalQC) string {
	type item struct {
		ItemID string `json:"item_id"`
		Result string `json:"result"`
		Note   string `json:"note"`
	}
	type issue struct {
		IssueID  string   `json:"issue_id"`
		ItemID   *string  `json:"item_id"`
		Severity string   `json:"severity"`
		Issue    string   `json:"issue"`
		Action   string   `json:"action"`
		FixStep  *int     `json:"fix_step"`
		At       *float64 `json:"at_seconds"`
		Status   string   `json:"status"`
		Note     string   `json:"note"`
	}
	items := []item{}
	for _, it := range doc.Checklist.All() {
		items = append(items, item{it.ItemID, it.Result, it.Note})
	}
	issues := []issue{}
	for _, is := range doc.Issues {
		issues = append(issues, issue{is.IssueID, is.ItemID, is.Severity, is.Issue, is.Action, is.FixStep, is.AtSeconds, is.Status, is.Note})
	}
	return hashJSON(struct {
		VideoPath string                `json:"video_path"`
		Refs      FinalQCSourceVersions `json:"refs"`
		Items     []item                `json:"items"`
		Issues    []issue               `json:"issues"`
	}{doc.VideoPath, doc.SourceVersions, items, issues})
}

// SameFinalQCContent reports whether a draft's document equals a locked
// version on everything the lock compares but the gate: the video, the pins,
// the items' results and the issues.
func SameFinalQCContent(draft, locked FinalQC) bool {
	return finalQCLockKey(draft) == finalQCLockKey(locked)
}

// SameFinalQC reports whether a document about to be locked equals a locked
// version on its content and the Creator's gate.
func SameFinalQC(doc, locked FinalQC) bool {
	return doc.Decision.Gate == locked.Decision.Gate && SameFinalQCContent(doc, locked)
}

// --- the gate of step 21 -----------------------------------------------------------------------

// FinalQCGateInput is what decides whether step 21 is open: the latest
// locked final-qc document (nil when none), whether a draft is open, and
// what is locked now upstream.
type FinalQCGateInput struct {
	Latest   *FinalQC
	HasDraft bool
	Chain    FinalQCChain
}

// FinalQCGateResult says whether step 21 is open and, when not, why.
type FinalQCGateResult struct {
	Open   bool   `json:"open"`
	Reason string `json:"reason"`
}

// FinalQCGate decides whether step 21 may run: the Creator locked the latest
// final-qc as pass or pass_with_notes, no draft reopened it, and neither the
// sound-mix it checked nor that sound-mix's chain has a newer locked version.
// The screen of step 20 (can_continue) and the entry of step 21 both use it.
// See ADR-0067.
func FinalQCGate(in FinalQCGateInput) FinalQCGateResult {
	switch {
	case in.Latest == nil:
		return FinalQCGateResult{Reason: FQClosedNotLocked}
	case in.HasDraft:
		return FinalQCGateResult{Reason: FQClosedReopened}
	case in.Latest.Decision.Gate != FQGatePass && in.Latest.Decision.Gate != FQGatePassWithNotes:
		return FinalQCGateResult{Reason: FQClosedNotLocked}
	case in.Chain.LatestSoundMix > in.Latest.SourceVersions.SoundMix:
		return FinalQCGateResult{Reason: FQClosedStaleSoundMix}
	}
	r := in.Latest.SourceVersions
	if in.Chain.LatestEditManifest > r.EditManifest || in.Chain.LatestShotReview > r.ShotReview ||
		in.Chain.LatestAnimation > r.AnimationProduction || in.Chain.LatestMotion > r.MotionSpec || in.Chain.LatestScript > r.Script {
		return FinalQCGateResult{Reason: FQClosedStaleChain}
	}
	return FinalQCGateResult{Open: true}
}

// --- the report --------------------------------------------------------------------------------

// finalQCGroupTitles are the group headings of the template.
var finalQCGroupTitles = map[string]string{FQGroupContent: "Content", FQGroupPicture: "Picture", FQGroupAudio: "Audio", FQGroupTechnical: "Technical"}

// FinalQCReport writes final-qc-report.md in the Creator's template: the
// title, the four groups with one "- [x]"/"- [ ]" line per item, the Decision
// line, and a Notes block listing the accepted issues and the machine items
// accepted without an issue, with their notes, when there are any.
func FinalQCReport(doc FinalQC) string {
	var b strings.Builder
	b.WriteString("# Final QC Report\n")
	for _, g := range FinalQCGroups {
		b.WriteString(finalQCGroupTitles[g] + ":\n")
		for _, it := range doc.Checklist.Group(g) {
			mark := " "
			if it.Checked {
				mark = "x"
			}
			fmt.Fprintf(&b, "- [%s] %s\n", mark, it.Text)
		}
	}
	b.WriteString("\nDecision: " + doc.Decision.Text + "\n")
	notes := []string{}
	for _, is := range doc.Issues {
		if is.Status == FQIssueAccepted {
			notes = append(notes, fmt.Sprintf("- %s (%s): %s — %s", is.IssueID, is.Severity, oneLine(is.Issue), oneLine(is.Note)))
		}
	}
	for _, it := range doc.Checklist.All() {
		if it.Kind == FQKindMachine && it.Result == FQResultAccepted && len(it.IssueIDs) == 0 {
			notes = append(notes, fmt.Sprintf("- %s: %s — %s", it.ItemID, oneLine(it.Message), oneLine(it.Note)))
		}
	}
	if len(notes) > 0 {
		b.WriteString("\nNotes:\n" + strings.Join(notes, "\n") + "\n")
	}
	return b.String()
}

// oneLine keeps a text on one line of the report.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// --- the Creator's writes ----------------------------------------------------------------------

// SetFinalQCItem writes the Creator's result and note on an ai or creator
// item. An unknown item is ErrUnknownFinalQCItem, a machine item
// ErrFinalQCMachineItem, a result other than pending, pass or fail ErrInvalidEdit.
func SetFinalQCItem(d *FinalQCDraft, itemID, result, note string, now time.Time) error {
	s, ok := FinalQCItemSpecOf(itemID)
	if !ok {
		return ErrUnknownFinalQCItem
	}
	if s.Kind == FQKindMachine {
		return ErrFinalQCMachineItem
	}
	if result != FQResultPending && result != FQResultPass && result != FQResultFail {
		return shapeError("result phải là pending, pass hoặc fail")
	}
	if len([]rune(note)) > finalQCMaxIssueText {
		return shapeError("note dài quá %d ký tự", finalQCMaxIssueText)
	}
	d.Normalize()
	st := FinalQCItemState{Result: result, Note: strings.TrimSpace(note)}
	if result != FQResultPending {
		t := now
		st.CheckedAt = &t
	}
	d.Items[itemID] = st
	return nil
}

// FinalQCIssueInput is a Creator's new issue. Group may be empty when ItemID
// names an item; it is then the item's group.
type FinalQCIssueInput struct {
	Group     string
	ItemID    *string
	Severity  string
	Issue     string
	Action    string
	FixStep   *int
	AtSeconds *float64
}

// FinalQCIssuePatch is a Creator's change of an issue; nil keeps a value, and
// FixStepSet / AtSecondsSet with nil clear one.
type FinalQCIssuePatch struct {
	Severity     *string
	Issue        *string
	Action       *string
	FixStepSet   bool
	FixStep      *int
	AtSecondsSet bool
	AtSeconds    *float64
	Status       *string
}

// onlyStatus reports whether the patch changes nothing but the status.
func (p FinalQCIssuePatch) onlyStatus() bool {
	return p.Severity == nil && p.Issue == nil && p.Action == nil && !p.FixStepSet && !p.AtSecondsSet
}

// checkIssueFields checks what a Creator writes on an issue.
func checkIssueFields(is FinalQCIssue) error {
	switch {
	case !oneOf(is.Group, FinalQCGroups):
		return shapeError("group phải là một trong %s", strings.Join(FinalQCGroups, ", "))
	case is.Severity != FQSeverityCritical && is.Severity != FQSeverityMajor && is.Severity != FQSeverityMinor:
		return shapeError("severity phải là critical, major hoặc minor")
	case strings.TrimSpace(is.Issue) == "":
		return shapeError("issue không được rỗng")
	case len([]rune(is.Issue)) > finalQCMaxIssueText || len([]rune(is.Action)) > finalQCMaxIssueText:
		return shapeError("issue và action tối đa %d ký tự", finalQCMaxIssueText)
	case is.FixStep != nil && !intOneOf(*is.FixStep, FinalQCFixSteps):
		return shapeError("fix_step phải là 7, 13, 16, 17, 18 hoặc 19")
	case is.AtSeconds != nil && (!finite(*is.AtSeconds) || *is.AtSeconds < 0):
		return shapeError("at_seconds phải từ 0 trở lên")
	}
	if is.ItemID != nil {
		s, ok := FinalQCItemSpecOf(*is.ItemID)
		if !ok {
			return ErrUnknownFinalQCItem
		}
		if s.Group != is.Group {
			return shapeError("mục %s thuộc nhóm %s, không phải %s", s.ItemID, s.Group, is.Group)
		}
	}
	return nil
}

// placeIssue sets the issue's shot from its time on the pinned timeline.
func placeIssue(is *FinalQCIssue, m EditManifest) {
	is.ShotID = nil
	if is.AtSeconds != nil {
		*is.AtSeconds = round3(*is.AtSeconds)
		if id := FinalQCShotAt(m, *is.AtSeconds); id != "" {
			is.ShotID = &id
		}
	}
}

// NewCreatorIssue makes the next Creator issue of the draft, open, its shot
// read from the pinned timeline m.
func NewCreatorIssue(d *FinalQCDraft, in FinalQCIssueInput, m EditManifest, now time.Time) (FinalQCIssue, error) {
	is := FinalQCIssue{Group: in.Group, ItemID: in.ItemID, Severity: in.Severity, Issue: strings.TrimSpace(in.Issue),
		Action: strings.TrimSpace(in.Action), FixStep: in.FixStep, AtSeconds: in.AtSeconds, Source: FQSourceCreator, Status: FQIssueOpen,
		CreatedAt: now, UpdatedAt: now}
	if is.Group == "" && is.ItemID != nil {
		if s, ok := FinalQCItemSpecOf(*is.ItemID); ok {
			is.Group = s.Group
		}
	}
	if err := checkIssueFields(is); err != nil {
		return FinalQCIssue{}, err
	}
	placeIssue(&is, m)
	is.IssueID = NextFinalQCIssueID(d)
	return is, nil
}

// EditFinalQCIssue writes the Creator's change on an issue. A machine issue
// only goes back from accepted to open (ErrFinalQCMachineIssue otherwise); a
// Creator issue takes its fields and status open or resolved.
func EditFinalQCIssue(is FinalQCIssue, p FinalQCIssuePatch, m EditManifest, now time.Time) (FinalQCIssue, error) {
	if is.Source == FQSourceMachine {
		if !p.onlyStatus() || p.Status == nil || *p.Status != FQIssueOpen || is.Status != FQIssueAccepted {
			return is, ErrFinalQCMachineIssue
		}
		is.Status, is.UpdatedAt = FQIssueOpen, now
		return is, nil
	}
	if p.Severity != nil {
		is.Severity = *p.Severity
	}
	if p.Issue != nil {
		is.Issue = strings.TrimSpace(*p.Issue)
	}
	if p.Action != nil {
		is.Action = strings.TrimSpace(*p.Action)
	}
	if p.FixStepSet {
		is.FixStep = p.FixStep
	}
	if p.AtSecondsSet {
		is.AtSeconds = p.AtSeconds
	}
	if p.Status != nil {
		if *p.Status != FQIssueOpen && *p.Status != FQIssueResolved {
			return is, shapeError("status chỉ đặt được open hoặc resolved; chấp nhận kèm ghi chú dùng /accept")
		}
		is.Status = *p.Status
	}
	if err := checkIssueFields(is); err != nil {
		return is, err
	}
	placeIssue(&is, m)
	is.UpdatedAt = now
	return is, nil
}

// AcceptFinalQCIssue accepts an issue of any severity with the Creator's note
// ("Đạt kèm ghi chú"); the Creator decides what is released (See ADR-0074).
// An empty note is ErrFinalQCNoteRequired.
func AcceptFinalQCIssue(is FinalQCIssue, note string, now time.Time) (FinalQCIssue, error) {
	note, err := acceptanceNote(note)
	if err != nil {
		return is, err
	}
	is.Status, is.Note, is.UpdatedAt = FQIssueAccepted, note, now
	return is, nil
}

// acceptanceNote trims the Creator's note of an acceptance: it is
// ErrFinalQCNoteRequired when empty and ErrInvalidEdit when too long.
func acceptanceNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	switch {
	case note == "":
		return "", ErrFinalQCNoteRequired
	case len([]rune(note)) > finalQCMaxIssueText:
		return "", shapeError("note tối đa %d ký tự", finalQCMaxIssueText)
	}
	return note, nil
}

// machineItemSpec returns the catalog entry of a machine item: an unknown item
// is ErrUnknownFinalQCItem, an ai or creator item ErrFinalQCNotMachineItem.
func machineItemSpec(itemID string) (FinalQCItemSpec, error) {
	s, ok := FinalQCItemSpecOf(itemID)
	if !ok {
		return s, ErrUnknownFinalQCItem
	}
	if s.Kind != FQKindMachine {
		return s, ErrFinalQCNotMachineItem
	}
	return s, nil
}

// AcceptFinalQCMachineItem records the Creator's acceptance, with a note, of
// the failed machine item it as the checklist shows it now. Every open issue
// linked to the item is accepted with the note; an item with no issue rule
// keeps the acceptance in d.Items, tied to the machine's current message.
// An empty note is ErrFinalQCNoteRequired, an item that is not failing now
// ErrFinalQCItemNotFailed. See ADR-0074.
func AcceptFinalQCMachineItem(d *FinalQCDraft, it FinalQCItem, note string, now time.Time) error {
	s, err := machineItemSpec(it.ItemID)
	if err != nil {
		return err
	}
	if it.Result != FQResultFail {
		return ErrFinalQCItemNotFailed
	}
	note, err = acceptanceNote(note)
	if err != nil {
		return err
	}
	d.Normalize()
	if s.Severity == "" {
		t := now
		d.Items[it.ItemID] = FinalQCItemState{Result: FQResultAccepted, Note: note, CheckedAt: &t, AcceptedMessage: it.Message}
		return nil
	}
	accepted := 0
	for i, is := range d.Issues {
		if is.ItemIs(it.ItemID) && is.Status == FQIssueOpen {
			d.Issues[i].Status, d.Issues[i].Note, d.Issues[i].UpdatedAt = FQIssueAccepted, note, now
			accepted++
		}
	}
	if accepted == 0 {
		return ErrFinalQCItemNotFailed
	}
	return nil
}

// UnacceptFinalQCMachineItem takes back the Creator's acceptance of the
// machine item it: its accepted issues go back to open (their notes kept), an
// item with no issue rule drops its stored acceptance. An item the checklist
// does not show as accepted now is ErrFinalQCItemNotAccepted.
func UnacceptFinalQCMachineItem(d *FinalQCDraft, it FinalQCItem, now time.Time) error {
	s, err := machineItemSpec(it.ItemID)
	if err != nil {
		return err
	}
	if it.Result != FQResultAccepted {
		return ErrFinalQCItemNotAccepted
	}
	d.Normalize()
	if s.Severity == "" {
		delete(d.Items, it.ItemID)
		return nil
	}
	for i, is := range d.Issues {
		if is.ItemIs(it.ItemID) && is.Status == FQIssueAccepted {
			d.Issues[i].Status, d.Issues[i].UpdatedAt = FQIssueOpen, now
		}
	}
	return nil
}

// FinalQCIssueIndex returns the index of the issue, -1 when there is none.
func FinalQCIssueIndex(issues []FinalQCIssue, issueID string) int {
	for i, is := range issues {
		if is.IssueID == issueID {
			return i
		}
	}
	return -1
}

// --- errors ------------------------------------------------------------------------------------

// Errors of step 20 "QC cuối".
var (
	// ErrFinalQCInputsMissing: no sound-mix is locked yet.
	ErrFinalQCInputsMissing = errors.New("sound-mix.json chưa chốt ở bước 19")
	// ErrFinalQCInputsOutdated: the sound-mix or its chain has a newer locked version than the pin.
	ErrFinalQCInputsOutdated = errors.New("sound-mix hoặc tài liệu trong chuỗi đã có bản chốt mới hơn; bấm “Dùng” bản mới hoặc mở bước trước")
	// ErrFinalQCLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrFinalQCLocked = errors.New("final-qc đang ở bản chốt; mở khoá để sửa")
	// ErrFinalQCNoDraft: the step has no draft yet.
	ErrFinalQCNoDraft = errors.New("final-qc chưa có bản nháp")
	// ErrFinalQCDraftExists: an unlock was asked while a draft already exists.
	ErrFinalQCDraftExists = errors.New("đã có bản nháp final-qc")
	// ErrFinalQCNotLocked: an unlock was asked before any version was locked.
	ErrFinalQCNotLocked = errors.New("final-qc chưa có bản chốt")
	// ErrFinalQCDraftChanged: the draft was written by another request since it was read.
	ErrFinalQCDraftChanged = errors.New("bản nháp final-qc vừa được ghi ở request khác; tải lại rồi làm lại")
	// ErrFinalQCChangedSincePreview: the draft or what the AI content review
	// reads changed after its reply was previewed.
	ErrFinalQCChangedSincePreview = errors.New("bản nháp final-qc hoặc kịch bản đã đổi sau khi xem trước; chạy lại lượt AI")
	// ErrFinalQCChecksFailed: a lock was refused while checks or blockers remain.
	ErrFinalQCChecksFailed = errors.New("chưa chốt được vì máy kiểm còn lỗi")
	// ErrFinalQCMeasureRunning: a measurement of the video has not finished yet.
	ErrFinalQCMeasureRunning = errors.New("đang đo video cuối; chờ lượt đo này xong hoặc huỷ")
	// ErrFinalQCMeasureFinished: the measurement already has its outcome or was cancelled.
	ErrFinalQCMeasureFinished = errors.New("lượt đo đã có kết quả hoặc đã huỷ")
	// ErrFinalQCMeasureRequestFailed: the measurement could not be handed to the orchestrator.
	ErrFinalQCMeasureRequestFailed = errors.New("không gửi được lệnh đo video cuối")
	// ErrUnknownFinalQCMeasure: the video has no measurement with this number.
	ErrUnknownFinalQCMeasure = errors.New("không có lượt đo này")
	// ErrUnknownFinalQCItem: the checklist has no item with this id.
	ErrUnknownFinalQCItem = errors.New("không có mục kiểm này")
	// ErrUnknownFinalQCIssue: the draft has no issue with this id.
	ErrUnknownFinalQCIssue = errors.New("không có vấn đề này")
	// ErrFinalQCNotMachineItem: only a machine item is accepted or unaccepted
	// as an item; ai and creator items are ticked.
	ErrFinalQCNotMachineItem = fmt.Errorf("%w: chỉ mục máy kiểm được chấp nhận theo mục; mục khác dùng tick", ErrInvalidEdit)
	// ErrFinalQCItemNotFailed: a machine item is accepted while the machine does not report it failing.
	ErrFinalQCItemNotFailed = errors.New("mục này đang không ở trạng thái không đạt; đo lại hoặc tải lại màn")
	// ErrFinalQCItemNotAccepted: a machine item is unaccepted while it is not accepted.
	ErrFinalQCItemNotAccepted = errors.New("mục này chưa được chấp nhận")
	// ErrFinalQCMachineItem: a machine item is judged by the machine and cannot be ticked.
	ErrFinalQCMachineItem = fmt.Errorf("%w: mục máy kiểm không tick được", ErrInvalidEdit)
	// ErrFinalQCMachineIssue: a machine issue is written by the machine.
	ErrFinalQCMachineIssue = fmt.Errorf("%w: vấn đề do máy sinh không sửa hay xoá được; chỉ chấp nhận kèm ghi chú (minor) hoặc mở lại", ErrInvalidEdit)
	// ErrFinalQCNoteRequired: an issue is accepted without a note.
	ErrFinalQCNoteRequired = fmt.Errorf("%w: chấp nhận kèm ghi chú cần ghi chú", ErrInvalidEdit)
)

// FinalQCLockError lists the reasons a lock was refused. It matches
// ErrFinalQCChecksFailed under errors.Is.
type FinalQCLockError struct {
	Blockers []string
}

func (e *FinalQCLockError) Error() string {
	return "chưa chốt được final-qc: " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrFinalQCChecksFailed) hold.
func (e *FinalQCLockError) Is(target error) bool { return target == ErrFinalQCChecksFailed }
