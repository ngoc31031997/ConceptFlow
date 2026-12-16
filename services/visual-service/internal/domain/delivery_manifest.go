package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"sort"
	"strings"
	"time"
)

// Fixed values of the delivery-manifest.json document (step 21 "Xuất & bàn
// giao"). The package is written by video-assembly from a plan this service
// builds; the manifest is locked before anything is published. See ADR-0068.
const (
	DeliverySchemaVersion = "1.0"
	DeliveryInProgress    = "in_progress"
	DeliveryLocked        = "locked"
	// DeliveryApprover is who approves the metadata and locks.
	DeliveryApprover = "creator"
	// DeliveryExportTimeout is how long an export may wait for its outcome
	// before the screen shows it failed, unless the service is configured otherwise.
	DeliveryExportTimeout = 30 * time.Minute
	// DeliveryThumbnailFraction is where the default thumbnail frame sits in
	// the master, the position video-assembly already takes its candidate at.
	DeliveryThumbnailFraction = 0.25
	// DeliveryMasterName is the master's file name in the Creator's template.
	DeliveryMasterName = "final-video.mp4"
	// DeliveryChecksumsName is the sha256sum file of an export.
	DeliveryChecksumsName = "checksums.sha256"
	// DeliveryDir is where the exports live, relative to the project's shared folder.
	DeliveryDir = "delivery"
	// deliveryMaxTextRunes bounds a Creator's caption text or credit line.
	deliveryMaxTextRunes = 2000
)

// Row statuses of delivery_manifest_versions.
const (
	DeliveryRowDraft  = "draft"
	DeliveryRowLocked = "locked"
)

// Release statuses and the template's sentence.
const (
	DeliveryReleasePending  = "pending"
	DeliveryReleaseApproved = "approved_after_final_qc"
	deliveryReleaseText     = "Approved after final QC."
	deliveryPendingText     = "Pending: not locked."
)

// Statuses of a publication (delivery_publishes); an export uses the Build* statuses.
const (
	PublishPending   = "pending"
	PublishRunning   = "running"
	PublishPublished = "published"
	PublishFailed    = "failed"
	PublishCancelled = "cancelled"
)

// Visibilities a publication may ask for, as the publisher takes them.
var DeliveryVisibilities = []string{"public", "unlisted", "private"}

// Thumbnail sources.
const (
	ThumbnailFrame  = "frame"
	ThumbnailUpload = "upload"
)

// DeliveryPlatform is one fixed entry of the platform outputs. v1 has one:
// YouTube, the same file as the master (no transcode: a transcoded file is a
// file final QC never measured).
type DeliveryPlatform struct {
	OutputID  string
	Platform  string
	Transform string
}

// DeliveryPlatforms is the catalog of platform outputs.
var DeliveryPlatforms = []DeliveryPlatform{{OutputID: "youtube", Platform: FinalQCPlatform, Transform: "none"}}

// DeliveryPlatformOf returns the catalog entry of an output id.
func DeliveryPlatformOf(outputID string) (DeliveryPlatform, bool) {
	for _, p := range DeliveryPlatforms {
		if p.OutputID == outputID {
			return p, true
		}
	}
	return DeliveryPlatform{}, false
}

// deliveryCaptionLanguages maps the project's content language to the
// caption language of the package.
var deliveryCaptionLanguages = map[string]string{"vi": "vi-VN", "en": "en-US"}

// DeliveryCaptionLanguage is the caption language of content language lang;
// false when the step has none for it.
func DeliveryCaptionLanguage(lang string) (string, bool) {
	l, ok := deliveryCaptionLanguages[lang]
	return l, ok
}

// --- limits ------------------------------------------------------------------------------------

// DeliveryLimits are the limits of the step 21 checks and of the thumbnail.
// They are proposals not yet measured; the service reads them from DELIVERY_*
// variables.
type DeliveryLimits struct {
	TitleMaxChars        int     `json:"title_max_chars"`
	DescriptionMaxChars  int     `json:"description_max_chars"`
	TagsMaxChars         int     `json:"tags_max_chars"`
	CreditsMaxExtraLines int     `json:"credits_max_extra_lines"`
	SRTLineChars         int     `json:"srt_line_chars"`
	SRTMaxCPS            float64 `json:"srt_max_cps"`
	ThumbnailWidth       int     `json:"thumbnail_width"`
	ThumbnailHeight      int     `json:"thumbnail_height"`
	ThumbnailMaxBytes    int64   `json:"thumbnail_max_bytes"`
	LicenseWarnDays      int     `json:"license_warn_days"`
}

// DefaultDeliveryLimits are the contract's proposed limits: the title limit
// and the 2 MB thumbnail of the existing publish form and upload route, the
// 1280×720 of video-assembly's thumbnail.
func DefaultDeliveryLimits() DeliveryLimits {
	return DeliveryLimits{TitleMaxChars: 100, DescriptionMaxChars: 5000, TagsMaxChars: 500, CreditsMaxExtraLines: 20, SRTLineChars: 42,
		SRTMaxCPS: 20, ThumbnailWidth: 1280, ThumbnailHeight: 720, ThumbnailMaxBytes: 2 << 20, LicenseWarnDays: 30}
}

// Validate checks every limit is usable.
func (l DeliveryLimits) Validate() error {
	switch {
	case l.TitleMaxChars < 1 || l.DescriptionMaxChars < 1 || l.TagsMaxChars < 1:
		return fmt.Errorf("DELIVERY_TITLE_MAX_CHARS, DELIVERY_DESCRIPTION_MAX_CHARS and DELIVERY_TAGS_MAX_CHARS must be positive")
	case l.CreditsMaxExtraLines < 0:
		return fmt.Errorf("DELIVERY_CREDITS_MAX_EXTRA_LINES must be 0 or more")
	case l.SRTLineChars < 10:
		return fmt.Errorf("DELIVERY_SRT_LINE_CHARS must be 10 or more")
	case !(l.SRTMaxCPS > 0) || !finite(l.SRTMaxCPS):
		return fmt.Errorf("DELIVERY_SRT_MAX_CPS must be positive")
	case l.ThumbnailWidth < 16 || l.ThumbnailHeight < 16:
		return fmt.Errorf("DELIVERY_THUMBNAIL_WIDTH and DELIVERY_THUMBNAIL_HEIGHT must be 16 or more")
	case l.ThumbnailMaxBytes < 1:
		return fmt.Errorf("DELIVERY_THUMBNAIL_MAX_BYTES must be positive")
	case l.LicenseWarnDays < 0:
		return fmt.Errorf("DELIVERY_LICENSE_WARN_DAYS must be 0 or more")
	}
	return nil
}

// --- inputs ------------------------------------------------------------------------------------

// DeliveryInputName names one input box of step 21.
type DeliveryInputName string

// The input boxes of step 21 in screen order. Only the final-qc is chosen;
// the documents below it are the versions its chain was built from.
const (
	DLInputFinalQC         DeliveryInputName = "final_qc"
	DLInputSoundMix        DeliveryInputName = "sound_mix"
	DLInputEditManifest    DeliveryInputName = "edit_manifest"
	DLInputAssetProduction DeliveryInputName = "asset_production"
	DLInputScript          DeliveryInputName = "script"
	DLInputPlatformSpec    DeliveryInputName = "platform_spec"
)

// DeliveryInputs are the input boxes of the screen, in order.
var DeliveryInputs = []DeliveryInputName{DLInputFinalQC, DLInputSoundMix, DLInputEditManifest, DLInputAssetProduction, DLInputScript, DLInputPlatformSpec}

// DeliveryInputSteps is the step that makes each input; the platform spec
// lives in the project settings (0).
var DeliveryInputSteps = map[DeliveryInputName]int{DLInputFinalQC: 20, DLInputSoundMix: 19, DLInputEditManifest: 18, DLInputAssetProduction: 15,
	DLInputScript: 7, DLInputPlatformSpec: 0}

// DeliveryInputFiles names each input as the Creator knows it.
var DeliveryInputFiles = map[DeliveryInputName]string{DLInputFinalQC: "final-qc.json", DLInputSoundMix: "sound-mix.json",
	DLInputEditManifest: "edit-manifest.json", DLInputAssetProduction: "asset-production.json", DLInputScript: "script-final.json",
	DLInputPlatformSpec: "platform-spec"}

// DeliverySourceVersions are the pins of a draft (input_refs) and the record
// of a locked document (source_versions). Only FinalQC is chosen; the other
// versions and the platform spec hash are copied from that final-qc's
// source_versions, AssetProduction from the pinned animation-production, and
// ContentLanguage is the project's language when the draft was pinned.
type DeliverySourceVersions struct {
	FinalQC             int    `json:"final_qc"`
	SoundMix            int    `json:"sound_mix"`
	EditManifest        int    `json:"edit_manifest"`
	ShotReview          int    `json:"shot_review"`
	AnimationProduction int    `json:"animation_production"`
	AssetProduction     int    `json:"asset_production"`
	MotionSpec          int    `json:"motion_spec"`
	Script              int    `json:"script"`
	PlatformSpec        string `json:"platform_spec"`
	ContentLanguage     string `json:"content_language"`
}

// DeliveryRefsOf are the pins of final-qc version n with document qc, the
// asset-production version its animation-production was built from and the
// project's content language.
func DeliveryRefsOf(n int, qc FinalQC, assetProduction int, language string) DeliverySourceVersions {
	r := qc.SourceVersions
	return DeliverySourceVersions{FinalQC: n, SoundMix: r.SoundMix, EditManifest: r.EditManifest, ShotReview: r.ShotReview,
		AnimationProduction: r.AnimationProduction, AssetProduction: assetProduction, MotionSpec: r.MotionSpec, Script: r.Script,
		PlatformSpec: r.PlatformSpec, ContentLanguage: language}
}

// DeliveryPinned is what a draft reads through its pins: the locked
// final-qc, the sound-mix it checked, that sound-mix's edit-manifest and the
// asset-production of the chain.
type DeliveryPinned struct {
	FinalQC         FinalQC
	SoundMix        SoundMix
	Manifest        EditManifest
	AssetProduction AssetProduction
}

// DurationSeconds is the length of the final video: the final-qc's measured
// length, else the picture lock's build length, else the timeline's.
func (p DeliveryPinned) DurationSeconds() float64 {
	if m := p.FinalQC.Measurements; m != nil && m.Format != nil && m.Format.DurationSeconds != nil && *m.Format.DurationSeconds > 0 {
		return *m.Format.DurationSeconds
	}
	if p.Manifest.Build != nil && p.Manifest.Build.DurationSeconds > 0 {
		return p.Manifest.Build.DurationSeconds
	}
	return p.Manifest.Timeline.TotalSeconds
}

// --- the draft ---------------------------------------------------------------------------------

// DeliveryMetadataApproval records that the Creator read the metadata whose
// hash is MetadataHash and approved it.
type DeliveryMetadataApproval struct {
	ApprovedBy   string    `json:"approved_by"`
	ApprovedAt   time.Time `json:"approved_at"`
	MetadataHash string    `json:"metadata_hash"`
}

// DeliveryMetadata is the title, description and tags the video is published
// with. Language is the machine's; any other change drops the approval.
type DeliveryMetadata struct {
	Title         string                    `json:"title"`
	Description   string                    `json:"description"`
	Tags          []string                  `json:"tags"`
	Language      string                    `json:"language"`
	AppendCredits bool                      `json:"append_credits"`
	Approval      *DeliveryMetadataApproval `json:"approval"`
}

// Hash is the hash an approval records: every field the Creator writes.
func (m DeliveryMetadata) Hash() string {
	return hashJSON(struct {
		Title         string   `json:"title"`
		Description   string   `json:"description"`
		Tags          []string `json:"tags"`
		AppendCredits bool     `json:"append_credits"`
	}{m.Title, m.Description, nonNilStrings(m.Tags), m.AppendCredits})
}

// DeliveryThumbnailChoice is the thumbnail the Creator picked: a frame of the
// master at AtSeconds (ShotID is the shot on screen there) or an uploaded
// image at Path (relative to the project's shared folder). ChosenAt is when
// an upload was picked, so a new image at the same path makes the export stale.
type DeliveryThumbnailChoice struct {
	Kind      string     `json:"kind"`
	AtSeconds *float64   `json:"at_seconds"`
	ShotID    string     `json:"shot_id"`
	Path      string     `json:"path"`
	ChosenAt  *time.Time `json:"chosen_at"`
}

// DeliveryDraft is the doc column of a draft row.
type DeliveryDraft struct {
	Metadata         DeliveryMetadata        `json:"metadata"`
	ExtraCreditLines []string                `json:"extra_credit_lines"`
	CaptionEdits     map[string]string       `json:"caption_edits"`
	Thumbnail        DeliveryThumbnailChoice `json:"thumbnail"`
	PlatformOutputs  map[string]bool         `json:"platform_outputs"`
	Zip              bool                    `json:"zip"`
}

// Normalize turns absent lists and maps into empty ones and gives every
// catalog platform a choice (selected unless the Creator said otherwise).
func (d *DeliveryDraft) Normalize() {
	if d.Metadata.Tags == nil {
		d.Metadata.Tags = []string{}
	}
	if d.ExtraCreditLines == nil {
		d.ExtraCreditLines = []string{}
	}
	if d.CaptionEdits == nil {
		d.CaptionEdits = map[string]string{}
	}
	if d.PlatformOutputs == nil {
		d.PlatformOutputs = map[string]bool{}
	}
	for _, p := range DeliveryPlatforms {
		if _, ok := d.PlatformOutputs[p.OutputID]; !ok {
			d.PlatformOutputs[p.OutputID] = true
		}
	}
}

// Copy returns a draft whose maps and lists can be changed without touching d.
func (d DeliveryDraft) Copy() DeliveryDraft {
	d.Normalize()
	out := d
	out.Metadata.Tags = append([]string{}, d.Metadata.Tags...)
	if d.Metadata.Approval != nil {
		a := *d.Metadata.Approval
		out.Metadata.Approval = &a
	}
	out.ExtraCreditLines = append([]string{}, d.ExtraCreditLines...)
	out.CaptionEdits = make(map[string]string, len(d.CaptionEdits))
	for k, v := range d.CaptionEdits {
		out.CaptionEdits[k] = v
	}
	out.PlatformOutputs = make(map[string]bool, len(d.PlatformOutputs))
	for k, v := range d.PlatformOutputs {
		out.PlatformOutputs[k] = v
	}
	if d.Thumbnail.AtSeconds != nil {
		at := *d.Thumbnail.AtSeconds
		out.Thumbnail.AtSeconds = &at
	}
	return out
}

// DefaultThumbnail is the frame at DeliveryThumbnailFraction of a video of
// duration seconds, with the shot of timeline m on screen there.
func DefaultThumbnail(duration float64, m EditManifest) DeliveryThumbnailChoice {
	at := round3(duration * DeliveryThumbnailFraction)
	return DeliveryThumbnailChoice{Kind: ThumbnailFrame, AtSeconds: &at, ShotID: FinalQCShotAt(m, at)}
}

// NewDeliveryDraft is the draft step 21 starts with: metadata from the
// pinned script's story (title = question, description = question, blank
// line, payoff), credits appended, the default frame as thumbnail, every
// platform selected and the zip on. script is nil when the pinned script
// cannot be read; the metadata then starts empty.
func NewDeliveryDraft(script *ConceptInput, language string, p DeliveryPinned) DeliveryDraft {
	d := DeliveryDraft{Metadata: DeliveryMetadata{Language: language, AppendCredits: true}, Zip: true,
		Thumbnail: DefaultThumbnail(p.DurationSeconds(), p.Manifest)}
	if script != nil {
		q, pay := strings.TrimSpace(script.Story["question"].Text), strings.TrimSpace(script.Story["payoff"].Text)
		d.Metadata.Title = q
		d.Metadata.Description = strings.TrimSpace(q + "\n\n" + pay)
	}
	d.Normalize()
	return d
}

// RefreshDeliveryDraft moves a draft to a new pin. The metadata is kept but
// must be approved again, the caption edits of lines that still exist in the
// new narration are kept, and the thumbnail choice is kept; a frame goes back
// to the default frame when the final video changed, since a time on the old
// video says nothing about the new one.
func RefreshDeliveryDraft(d DeliveryDraft, videoChanged bool, language string, p DeliveryPinned) DeliveryDraft {
	out := d.Copy()
	out.Metadata.Approval = nil
	out.Metadata.Language = language
	lines := map[string]bool{}
	for _, l := range p.Manifest.Narration.Lines {
		lines[l.LineID] = true
	}
	for id := range out.CaptionEdits {
		if !lines[id] {
			delete(out.CaptionEdits, id)
		}
	}
	if videoChanged && out.Thumbnail.Kind == ThumbnailFrame {
		out.Thumbnail = DefaultThumbnail(p.DurationSeconds(), p.Manifest)
	}
	return out
}

// --- the Creator's writes ----------------------------------------------------------------------

// DeliveryMetadataPatch is a Creator's change of the metadata; nil keeps a value.
type DeliveryMetadataPatch struct {
	Title         *string
	Description   *string
	Tags          *[]string
	AppendCredits *bool
}

// ApplyDeliveryMetadata writes the patch on the draft and drops the approval
// when anything changed. Text is kept as typed (the checks judge it); a text
// longer than ten times the limit is ErrInvalidEdit.
func ApplyDeliveryMetadata(d *DeliveryDraft, p DeliveryMetadataPatch, l DeliveryLimits) error {
	m := d.Metadata
	if p.Title != nil {
		m.Title = *p.Title
	}
	if p.Description != nil {
		m.Description = *p.Description
	}
	if p.Tags != nil {
		m.Tags = append([]string{}, *p.Tags...)
	}
	if p.AppendCredits != nil {
		m.AppendCredits = *p.AppendCredits
	}
	switch {
	case len([]rune(m.Title)) > 10*l.TitleMaxChars:
		return shapeError("title dài quá %d ký tự", 10*l.TitleMaxChars)
	case len([]rune(m.Description)) > 10*l.DescriptionMaxChars:
		return shapeError("description dài quá %d ký tự", 10*l.DescriptionMaxChars)
	case len(m.Tags) > l.TagsMaxChars:
		return shapeError("tags quá %d phần tử", l.TagsMaxChars)
	}
	if m.Hash() != d.Metadata.Hash() {
		m.Approval = nil
	}
	d.Metadata = m
	return nil
}

// SetDeliveryCreditLines replaces the Creator's extra credit lines. An empty
// line or more lines than the limit is ErrInvalidEdit.
func SetDeliveryCreditLines(d *DeliveryDraft, lines []string, l DeliveryLimits) error {
	if len(lines) > l.CreditsMaxExtraLines {
		return shapeError("tối đa %d dòng credits thêm", l.CreditsMaxExtraLines)
	}
	out := make([]string, 0, len(lines))
	for i, s := range lines {
		s = oneLine(s)
		switch {
		case s == "":
			return shapeError("dòng credits thứ %d trống", i+1)
		case len([]rune(s)) > deliveryMaxTextRunes:
			return shapeError("dòng credits thứ %d dài quá %d ký tự", i+1, deliveryMaxTextRunes)
		}
		out = append(out, s)
	}
	d.ExtraCreditLines = out
	return nil
}

// SetDeliveryCaption writes the Creator's text of a narration line (nil
// drops the edit). A line the pinned narration does not have is
// ErrUnknownDeliveryLine; an empty text ErrInvalidEdit.
func SetDeliveryCaption(d *DeliveryDraft, m EditManifest, lineID string, text *string) error {
	found := false
	for _, l := range m.Narration.Lines {
		if l.LineID == lineID {
			found = true
			break
		}
	}
	if !found {
		return ErrUnknownDeliveryLine
	}
	d.Normalize()
	if text == nil {
		delete(d.CaptionEdits, lineID)
		return nil
	}
	t := oneLine(*text)
	switch {
	case t == "":
		return shapeError("chữ phụ đề không được rỗng")
	case len([]rune(t)) > deliveryMaxTextRunes:
		return shapeError("chữ phụ đề dài quá %d ký tự", deliveryMaxTextRunes)
	}
	d.CaptionEdits[lineID] = t
	return nil
}

// DeliveryThumbnailInput is a Creator's thumbnail choice: a frame at
// AtSeconds or in the middle of ShotID, or an uploaded image at Path
// (absolute or relative to the project's shared folder).
type DeliveryThumbnailInput struct {
	Kind      string
	AtSeconds *float64
	ShotID    string
	Path      string
}

// SetDeliveryThumbnail writes the Creator's thumbnail choice. A time outside
// the video or an image outside the project's thumbnail folder is
// ErrInvalidEdit (DL-THUMB), an unknown shot ErrUnknownDeliveryShot.
func SetDeliveryThumbnail(d *DeliveryDraft, projectID string, in DeliveryThumbnailInput, p DeliveryPinned, now time.Time) error {
	duration := p.DurationSeconds()
	switch in.Kind {
	case ThumbnailFrame:
		if (in.AtSeconds == nil) == (in.ShotID == "") || in.Path != "" {
			return shapeError("thumbnail frame cần đúng một trong at_seconds hoặc shot_id")
		}
		at := 0.0
		if in.ShotID != "" {
			clip, ok := deliveryClip(p.Manifest, in.ShotID)
			if !ok {
				return ErrUnknownDeliveryShot
			}
			at = (clip.RecordInSeconds + clip.RecordOutSeconds) / 2
		} else {
			at = *in.AtSeconds
		}
		at = round3(at)
		if !finite(at) || at < 0 || at >= duration {
			return shapeError("khung thumbnail %s s nằm ngoài video (%s s)", viSec(at), viSec(duration))
		}
		d.Thumbnail = DeliveryThumbnailChoice{Kind: ThumbnailFrame, AtSeconds: &at, ShotID: FinalQCShotAt(p.Manifest, at)}
	case ThumbnailUpload:
		if in.AtSeconds != nil || in.ShotID != "" {
			return shapeError("thumbnail upload chỉ nhận path")
		}
		rel, ok := deliveryUploadPath(projectID, in.Path)
		if !ok {
			return shapeError("ảnh thumbnail không thuộc dự án")
		}
		t := now
		d.Thumbnail = DeliveryThumbnailChoice{Kind: ThumbnailUpload, Path: rel, ChosenAt: &t}
	default:
		return shapeError("kind phải là frame hoặc upload")
	}
	return nil
}

// deliveryUploadPath is an uploaded image's path relative to the project's
// shared folder when it lies in the project's thumbnail folder.
func deliveryUploadPath(projectID, p string) (string, bool) {
	p = strings.TrimSpace(p)
	if p == "" || strings.Contains(p, "..") || strings.Contains(p, "\\") {
		return "", false
	}
	rel := ProjectRelativePath(projectID, p)
	if strings.HasPrefix(rel, "/") {
		return "", false
	}
	clean := path.Clean(rel)
	if clean != rel || !strings.HasPrefix(clean, "thumbnail/") || path.Base(clean) == "" {
		return "", false
	}
	return clean, true
}

// deliveryClip returns the clip of a shot on timeline m.
func deliveryClip(m EditManifest, shotID string) (EditClip, bool) {
	for _, c := range m.Timeline.Clips {
		if c.ShotID == shotID {
			return c, true
		}
	}
	return EditClip{}, false
}

// SetDeliveryOutputs writes the platform choice and the zip switch; an
// output the catalog does not have is ErrInvalidEdit.
func SetDeliveryOutputs(d *DeliveryDraft, outputs map[string]bool, zip *bool) error {
	d.Normalize()
	for id, on := range outputs {
		if _, ok := DeliveryPlatformOf(id); !ok {
			return shapeError("không có nền tảng %q", id)
		}
		d.PlatformOutputs[id] = on
	}
	if zip != nil {
		d.Zip = *zip
	}
	return nil
}

// --- the document ------------------------------------------------------------------------------

// DeliverySource says what a file of the package is made from; only the
// fields of its kind are set.
type DeliverySource struct {
	Kind                   string            `json:"kind"`
	Path                   string            `json:"path,omitempty"`
	FinalQCVersion         int               `json:"final_qc_version,omitempty"`
	EditManifestVersion    int               `json:"edit_manifest_version,omitempty"`
	ScriptVersion          int               `json:"script_version,omitempty"`
	SoundMixVersion        int               `json:"sound_mix_version,omitempty"`
	AssetProductionVersion int               `json:"asset_production_version,omitempty"`
	EditedLineIDs          *[]string         `json:"edited_line_ids,omitempty"`
	EditedTexts            map[string]string `json:"edited_texts,omitempty"`
	AtSeconds              *float64          `json:"at_seconds,omitempty"`
	ShotID                 string            `json:"shot_id,omitempty"`
	ChosenAt               *time.Time        `json:"chosen_at,omitempty"`
}

// DeliveryFile is one file of the package: its path relative to the
// project's shared folder, its hash and size as video-assembly wrote it.
type DeliveryFile struct {
	Path      string         `json:"path"`
	SHA256    string         `json:"sha256"`
	SizeBytes int64          `json:"size_bytes"`
	Source    DeliverySource `json:"source"`
}

// DeliveryMaster is the Final master block with the spec final QC measured.
type DeliveryMaster struct {
	DeliveryFile
	Container       string  `json:"container"`
	VideoCodec      string  `json:"video_codec"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	FPS             int     `json:"fps"`
	AudioCodec      string  `json:"audio_codec"`
	AudioSampleRate int     `json:"audio_sample_rate"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// DeliveryCaption is one subtitle file of the Captions block.
type DeliveryCaption struct {
	DeliveryFile
	Language string `json:"language"`
	Format   string `json:"format"`
	CueCount int    `json:"cue_count"`
}

// DeliveryThumbnail is the thumbnail of the Publishing block.
type DeliveryThumbnail struct {
	DeliveryFile
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Format string `json:"format"`
}

// DeliveryPublishing is the Publishing block.
type DeliveryPublishing struct {
	Thumbnail        DeliveryThumbnail `json:"thumbnail"`
	VideoDescription DeliveryFile      `json:"video_description"`
	Credits          DeliveryFile      `json:"credits"`
}

// DeliveryFolder is one folder of the Archive block; its files are in files[].
type DeliveryFolder struct {
	Path      string         `json:"path"`
	FileCount int            `json:"file_count"`
	SizeBytes int64          `json:"size_bytes"`
	Source    DeliverySource `json:"source"`
}

// DeliveryArchive is the Archive block.
type DeliveryArchive struct {
	EditProject   DeliveryFolder `json:"edit_project"`
	Audio         DeliveryFolder `json:"audio"`
	Assets        DeliveryFolder `json:"assets"`
	ScriptFinal   DeliveryFile   `json:"script_final"`
	FinalQCReport DeliveryFile   `json:"final_qc_report"`
}

// DeliveryAcceptedIssue is a final-qc issue the Creator accepted, of any
// severity; Note is empty since acceptance carries no note (See ADR-0075).
type DeliveryAcceptedIssue struct {
	IssueID  string `json:"issue_id"`
	Severity string `json:"severity"`
	Issue    string `json:"issue"`
	Note     string `json:"note"`
}

// DeliveryReleaseStatus is the Release status line.
type DeliveryReleaseStatus struct {
	Status         string                  `json:"status"`
	Text           string                  `json:"text"`
	FinalQCVersion int                     `json:"final_qc_version"`
	FinalQCGate    string                  `json:"final_qc_gate"`
	AcceptedIssues []DeliveryAcceptedIssue `json:"accepted_issues"`
	ApprovedBy     *string                 `json:"approved_by"`
	ApprovedAt     *time.Time              `json:"approved_at"`
}

// DeliveryPlatformOutput is one platform output of the package.
type DeliveryPlatformOutput struct {
	OutputID  string `json:"output_id"`
	Platform  string `json:"platform"`
	Transform string `json:"transform"`
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	Selected  bool   `json:"selected"`
}

// DeliveryAudioLicense is the licence of a music or effect track as the
// pinned sound-mix recorded it when it was locked.
type DeliveryAudioLicense struct {
	TrackID             string  `json:"track_id"`
	Type                string  `json:"type"`
	Title               string  `json:"title"`
	LicenseRef          string  `json:"license_ref"`
	LicenseSource       string  `json:"license_source"`
	LicenseURL          string  `json:"license_url"`
	ExpiresOn           *string `json:"expires_on"`
	Conditions          string  `json:"conditions"`
	RequiresAttribution bool    `json:"requires_attribution"`
	AttributionText     string  `json:"attribution_text"`
}

// DeliveryCredits are the machine's credit lines, the audio licences they
// come from and the Creator's extra lines.
type DeliveryCredits struct {
	Lines         []string               `json:"lines"`
	AudioLicenses []DeliveryAudioLicense `json:"audio_licenses"`
	ExtraLines    []string               `json:"extra_lines"`
}

// DeliveryPackage is the export the paths point to.
type DeliveryPackage struct {
	ExportNo        int       `json:"export_no"`
	ExportedAt      time.Time `json:"exported_at"`
	Dir             string    `json:"dir"`
	ChecksumsPath   string    `json:"checksums_path"`
	ChecksumsSHA256 string    `json:"checksums_sha256"`
	ZipPath         string    `json:"zip_path"`
	ZipSHA256       string    `json:"zip_sha256"`
	ZipSizeBytes    int64     `json:"zip_size_bytes"`
	TotalSizeBytes  int64     `json:"total_size_bytes"`
	FileCount       int       `json:"file_count"`
	Verified        bool      `json:"verified"`
	ExportHash      string    `json:"export_hash"`
}

// DeliveryPackageFile is one line of checksums.sha256 with its role.
type DeliveryPackageFile struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	Role      string `json:"role"`
}

// DeliveryManifest is the delivery-manifest.json document.
type DeliveryManifest struct {
	SchemaVersion   string                   `json:"schema_version"`
	ProjectID       string                   `json:"project_id"`
	DocumentID      string                   `json:"document_id"`
	Status          string                   `json:"status"`
	FinalMaster     DeliveryMaster           `json:"final_master"`
	Captions        []DeliveryCaption        `json:"captions"`
	Publishing      DeliveryPublishing       `json:"publishing"`
	Archive         DeliveryArchive          `json:"archive"`
	ReleaseStatus   DeliveryReleaseStatus    `json:"release_status"`
	PlatformOutputs []DeliveryPlatformOutput `json:"platform_outputs"`
	Metadata        DeliveryMetadata         `json:"metadata"`
	Credits         DeliveryCredits          `json:"credits"`
	Package         *DeliveryPackage         `json:"package"`
	Files           []DeliveryPackageFile    `json:"files"`
	Version         int                      `json:"version"`
	LockedAt        *time.Time               `json:"locked_at"`
	SourceVersions  DeliverySourceVersions   `json:"source_versions"`
}

// DeliveryDocumentID is the document id of a version.
func DeliveryDocumentID(version int) string { return fmt.Sprintf("delivery-manifest-v%d", version) }

// LockDelivery turns a draft's document into the locked one at at.
func LockDelivery(doc DeliveryManifest, at time.Time) DeliveryManifest {
	out := doc
	out.Status = DeliveryLocked
	t := at
	out.LockedAt = &t
	by := DeliveryApprover
	out.ReleaseStatus.Status, out.ReleaseStatus.ApprovedBy, out.ReleaseStatus.ApprovedAt = DeliveryReleaseApproved, &by, &t
	out.ReleaseStatus.Text = deliveryReleaseTextOf(out.ReleaseStatus.FinalQCGate, out.ReleaseStatus.AcceptedIssues, true)
	return out
}

// deliveryReleaseTextOf is the template's Release status sentence.
func deliveryReleaseTextOf(gate string, accepted []DeliveryAcceptedIssue, locked bool) string {
	if !locked {
		return deliveryPendingText
	}
	if gate == FQGatePassWithNotes && len(accepted) > 0 {
		ids := make([]string, 0, len(accepted))
		for _, a := range accepted {
			ids = append(ids, a.IssueID)
		}
		return fmt.Sprintf("Approved after final QC with notes: %s.", strings.Join(ids, fqJoin))
	}
	return deliveryReleaseText
}

// deliveryLockKey is what the lock compares with the previous locked version.
func deliveryLockKey(doc DeliveryManifest) string {
	hash := ""
	if doc.Package != nil {
		hash = doc.Package.ExportHash
	}
	m := doc.Metadata
	m.Approval = nil
	return hashJSON(struct {
		Refs       DeliverySourceVersions `json:"refs"`
		Metadata   DeliveryMetadata       `json:"metadata"`
		Credits    DeliveryCredits        `json:"credits"`
		ExportHash string                 `json:"export_hash"`
	}{doc.SourceVersions, m, doc.Credits, hash})
}

// SameDelivery reports whether a draft's document equals a locked version on
// what the lock compares: the pins, the metadata, the credits and the export.
func SameDelivery(draft, locked DeliveryManifest) bool {
	return deliveryLockKey(draft) == deliveryLockKey(locked)
}

// DeliveryDraftOf is the draft a locked document reopens as: its metadata
// (to be approved again), extra credit lines, caption edits, thumbnail choice
// and platform choice.
func DeliveryDraftOf(doc DeliveryManifest) DeliveryDraft {
	d := DeliveryDraft{Metadata: doc.Metadata, ExtraCreditLines: append([]string{}, doc.Credits.ExtraLines...),
		CaptionEdits: map[string]string{}, PlatformOutputs: map[string]bool{}, Zip: doc.Package != nil && doc.Package.ZipPath != ""}
	d.Metadata.Approval = nil
	d.Metadata.Tags = append([]string{}, doc.Metadata.Tags...)
	for _, c := range doc.Captions {
		for k, v := range c.Source.EditedTexts {
			d.CaptionEdits[k] = v
		}
	}
	src := doc.Publishing.Thumbnail.Source
	d.Thumbnail = DeliveryThumbnailChoice{Kind: src.Kind, AtSeconds: src.AtSeconds, ShotID: src.ShotID, Path: src.Path, ChosenAt: src.ChosenAt}
	for _, o := range doc.PlatformOutputs {
		d.PlatformOutputs[o.OutputID] = o.Selected
	}
	d.Normalize()
	return d
}

// --- texts -------------------------------------------------------------------------------------

// DeliveryCue is one subtitle cue.
type DeliveryCue struct {
	Index        int     `json:"index"`
	LineID       string  `json:"line_id"`
	StartSeconds float64 `json:"start_seconds"`
	EndSeconds   float64 `json:"end_seconds"`
	Text         string  `json:"text"`
	Edited       bool    `json:"edited"`
}

// SRTTime writes seconds as HH:MM:SS,mmm, rounded to the millisecond (a
// value that rounds up to the next second carries over); negative is 0.
func SRTTime(seconds float64) string {
	if !(seconds > 0) {
		seconds = 0
	}
	ms := int64(math.Round(seconds * 1000))
	h, ms := ms/3600000, ms%3600000
	m, ms := ms/60000, ms%60000
	s, ms := ms/1000, ms%1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

// RenderSRT writes the cues as an SRT file, numbered from 1, each block ended
// by a line break and blocks separated by an empty line.
func RenderSRT(cues []DeliveryCue) string {
	blocks := make([]string, 0, len(cues))
	for i, c := range cues {
		blocks = append(blocks, fmt.Sprintf("%d\n%s --> %s\n%s\n", i+1, SRTTime(c.StartSeconds), SRTTime(c.EndSeconds), c.Text))
	}
	return strings.Join(blocks, "\n")
}

// wrapWords breaks text at word boundaries into lines of at most width
// characters; a word longer than width stays whole on its line.
func wrapWords(text string, width int) []string {
	out := []string{}
	cur := ""
	for _, w := range strings.Fields(text) {
		switch {
		case cur == "":
			cur = w
		case len([]rune(cur))+1+len([]rune(w)) <= width:
			cur += " " + w
		default:
			out = append(out, cur)
			cur = w
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// splitCueText splits a line's text into pieces that each fit two lines of
// width characters, cutting at the word boundary nearest the even split.
func splitCueText(text string, width int) []string {
	if len(wrapWords(text, width)) <= 2 {
		return []string{text}
	}
	words := strings.Fields(text)
	total := len([]rune(text))
	parts := int(math.Ceil(float64(total) / float64(2*width)))
	if parts < 2 {
		parts = 2
	}
	for ; parts <= len(words); parts++ {
		pieces := splitEvenly(words, parts)
		ok := true
		for _, p := range pieces {
			if len(wrapWords(p, width)) > 2 {
				ok = false
				break
			}
		}
		if ok {
			return pieces
		}
	}
	return words
}

// splitEvenly cuts words into n pieces, each cut at the word boundary
// nearest the n-th fraction of the text's characters.
func splitEvenly(words []string, n int) []string {
	text := strings.Join(words, " ")
	total := len([]rune(text))
	ends := make([]int, len(words))
	pos := 0
	for i, w := range words {
		if i > 0 {
			pos++
		}
		pos += len([]rune(w))
		ends[i] = pos
	}
	out := []string{}
	start := 0
	for k := 1; k < n; k++ {
		target := float64(total) * float64(k) / float64(n)
		best := -1
		for i := start; i < len(words)-(n-k); i++ {
			if best < 0 || math.Abs(float64(ends[i])-target) < math.Abs(float64(ends[best])-target) {
				best = i
			}
		}
		if best < 0 {
			best = start
		}
		out = append(out, strings.Join(words[start:best+1], " "))
		start = best + 1
	}
	return append(out, strings.Join(words[start:], " "))
}

// deliveryCueText is a piece wrapped onto at most two lines.
func deliveryCueText(piece string, width int) string {
	return strings.Join(wrapWords(piece, width), "\n")
}

// deliveryVideoDescription writes video-description.md: the title, the
// description, the credits when appended and the tags.
func deliveryVideoDescription(m DeliveryMetadata, credits DeliveryCredits) string {
	var b strings.Builder
	b.WriteString("# " + oneLine(m.Title) + "\n\n")
	b.WriteString(DeliveryDescriptionFinal(m, credits))
	if len(m.Tags) > 0 {
		b.WriteString("\n\nTags: " + strings.Join(m.Tags, ", "))
	}
	b.WriteString("\n")
	return b.String()
}

// DeliveryDescriptionFinal is the description sent to YouTube: the
// Creator's description followed, when credits are appended, by the credit lines.
func DeliveryDescriptionFinal(m DeliveryMetadata, credits DeliveryCredits) string {
	desc := strings.TrimSpace(m.Description)
	if !m.AppendCredits {
		return desc
	}
	body := deliveryCreditBody(credits)
	if body == "" {
		return desc
	}
	if desc == "" {
		return body
	}
	return desc + "\n\n" + body
}

// deliveryCreditBody is the credit lines as "- " items.
func deliveryCreditBody(c DeliveryCredits) string {
	lines := []string{}
	for _, l := range append(append([]string{}, c.Lines...), c.ExtraLines...) {
		lines = append(lines, "- "+l)
	}
	return strings.Join(lines, "\n")
}

// deliveryCreditsMarkdown writes credits.md.
func deliveryCreditsMarkdown(c DeliveryCredits) string {
	body := deliveryCreditBody(c)
	if body == "" {
		return "# Credits\n"
	}
	return "# Credits\n\n" + body + "\n"
}

// deliveryTrackKind names a track type in a credit line.
var deliveryTrackKind = map[string]string{SoundTrackMusic: "Nhạc", SoundTrackSFX: "Hiệu ứng"}

// BuildDeliveryCredits builds the credits from the licences the pinned
// sound-mix recorded when it was locked (never the library, which may have
// changed since), the voice of the pinned narration and the Creator's lines.
func BuildDeliveryCredits(s SoundMix, m EditManifest, extra []string) DeliveryCredits {
	c := DeliveryCredits{Lines: []string{}, AudioLicenses: []DeliveryAudioLicense{}, ExtraLines: append([]string{}, extra...)}
	tracks := append([]SoundTrack{}, s.AudioTracks...)
	sort.SliceStable(tracks, func(i, j int) bool { return tracks[i].TrackID < tracks[j].TrackID })
	for _, t := range tracks {
		if t.Type != SoundTrackMusic && t.Type != SoundTrackSFX {
			continue
		}
		a := DeliveryAudioLicense{TrackID: t.TrackID, Type: t.Type, LicenseRef: t.LicenseRef}
		if l := t.License; l != nil {
			a.Title, a.LicenseSource, a.LicenseURL, a.ExpiresOn, a.Conditions = l.Title, l.LicenseSource, l.LicenseURL, l.ExpiresOn, l.Conditions
			a.RequiresAttribution, a.AttributionText = l.RequiresAttribution, l.AttributionText
		}
		c.AudioLicenses = append(c.AudioLicenses, a)
		if a.RequiresAttribution && strings.TrimSpace(a.AttributionText) != "" {
			c.Lines = append(c.Lines, oneLine(a.AttributionText))
			continue
		}
		c.Lines = append(c.Lines, fmt.Sprintf("%s: %s · %s · %s", deliveryTrackKind[t.Type], oneLine(a.Title), a.LicenseRef, oneLine(a.LicenseSource)))
	}
	if v := strings.TrimSpace(m.Narration.VoiceID); v != "" {
		c.Lines = append(c.Lines, "Giọng đọc: giọng tổng hợp "+v)
	}
	return c
}

// deliveryLicensesJSON writes archive/audio/licenses.json: every music and
// effect track with its licence as the pinned sound-mix recorded it.
func deliveryLicensesJSON(s SoundMix) string {
	type row struct {
		TrackID    string        `json:"track_id"`
		Type       string        `json:"type"`
		AssetID    string        `json:"asset_id"`
		LicenseRef string        `json:"license_ref"`
		License    *SoundLicense `json:"license"`
	}
	rows := []row{}
	for _, t := range s.AudioTracks {
		if t.Type == SoundTrackMusic || t.Type == SoundTrackSFX {
			rows = append(rows, row{t.TrackID, t.Type, t.Source.AssetID, t.LicenseRef, t.License})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].TrackID < rows[j].TrackID })
	raw, _ := json.MarshalIndent(rows, "", "  ")
	return string(raw) + "\n"
}

// DeliveryScriptFinal writes script-final.md from the pinned locked script:
// the brief, the story's question and payoff, every beat in order with its
// lines (and their fact ids), then the facts.
func DeliveryScriptFinal(s ConceptInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Script final v%d\n\n", s.ScriptVersion)
	fmt.Fprintf(&b, "Khán giả: %s\n", oneLine(s.Brief.Audience))
	fmt.Fprintf(&b, "Thời lượng: %d giây\n", s.Brief.DurationSeconds)
	fmt.Fprintf(&b, "Giọng điệu: %s\n", oneLine(s.Brief.Tone))
	list := func(title string, items []string) {
		b.WriteString(title + ":\n")
		for _, it := range items {
			b.WriteString("- " + oneLine(it) + "\n")
		}
	}
	list("Mục tiêu", s.Brief.LearningObjectives)
	list("Cần tránh", s.Brief.Avoid)
	fmt.Fprintf(&b, "\nCâu hỏi trung tâm: %s\n", oneLine(s.Story["question"].Text))
	fmt.Fprintf(&b, "Câu trả lời cốt lõi: %s\n", oneLine(s.Story["payoff"].Text))
	for _, beat := range s.Beats {
		fmt.Fprintf(&b, "\n## %s · %s\n\n", beat.Key, oneLine(beat.Title))
		for _, l := range s.Lines[beat.Key] {
			line := fmt.Sprintf("- [%s] %s", l.ID, oneLine(l.Text))
			if len(l.Facts) > 0 {
				line += " (" + strings.Join(l.Facts, ", ") + ")"
			}
			b.WriteString(line + "\n")
		}
	}
	if len(s.Facts) > 0 {
		b.WriteString("\n## Dữ kiện\n\n")
		for _, f := range s.Facts {
			fmt.Fprintf(&b, "- %s: %s\n", f.ID, oneLine(f.Claim))
		}
	}
	return b.String()
}

// --- the export --------------------------------------------------------------------------------

// DeliveryExportOutput is where an export is written.
type DeliveryExportOutput struct {
	Dir     string `json:"dir"`
	ZipName string `json:"zip_name"`
	Zip     bool   `json:"zip"`
}

// DeliveryCopy is one file linked or copied into the package; From is
// absolute, To relative to the export folder.
type DeliveryCopy struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// DeliveryText is one text file written verbatim into the package.
type DeliveryText struct {
	To      string `json:"to"`
	Content string `json:"content"`
}

// DeliveryThumbnailPlan is how video-assembly makes the thumbnail.
type DeliveryThumbnailPlan struct {
	Kind      string   `json:"kind"`
	AtSeconds *float64 `json:"at_seconds,omitempty"`
	From      string   `json:"from,omitempty"`
	Width     int      `json:"width"`
	Height    int      `json:"height"`
	MaxBytes  int64    `json:"max_bytes"`
	ToDir     string   `json:"to_dir"`
}

// DeliveryExportPlan is the payload of export_package without event_type and
// export_no. Every From is absolute.
type DeliveryExportPlan struct {
	Output    DeliveryExportOutput  `json:"output"`
	Master    DeliveryCopy          `json:"master"`
	Thumbnail DeliveryThumbnailPlan `json:"thumbnail"`
	Copies    []DeliveryCopy        `json:"copies"`
	Texts     []DeliveryText        `json:"texts"`
}

// Fixed paths of the package, relative to the export folder.
const (
	dlPathSRTDir        = "subtitles/"
	dlPathPublishing    = "publishing"
	dlPathDescription   = "publishing/video-description.md"
	dlPathCredits       = "publishing/credits.md"
	dlPathEditProject   = "archive/edit-project/"
	dlPathAudio         = "archive/audio/"
	dlPathAssets        = "archive/assets/"
	dlPathLicenses      = "archive/audio/licenses.json"
	dlPathScriptFinal   = "archive/script-final.md"
	dlPathFinalQCReport = "archive/final-qc-report.md"
)

// DeliveryExportDir is the folder of export e of manifest version n,
// relative to the project's shared folder.
func DeliveryExportDir(version, exportNo int) string {
	return fmt.Sprintf("%s/v%d/e%d", DeliveryDir, version, exportNo)
}

// DeliveryZipName is the zip's file name.
func DeliveryZipName(projectID string, version int) string {
	return fmt.Sprintf("%s-delivery-v%d.zip", projectID, version)
}

// WithOutput returns the plan writing into export e of version n.
func (p DeliveryExportPlan) WithOutput(projectID string, version, exportNo int) DeliveryExportPlan {
	out := p
	out.Output.Dir = SharedPath(projectID, DeliveryExportDir(version, exportNo))
	out.Output.ZipName = DeliveryZipName(projectID, version)
	return out
}

// DeliveryExportParts are the parts export_hash is made of, kept so a stale
// export can name what changed.
type DeliveryExportParts struct {
	FinalQC   string `json:"final_qc"`
	Metadata  string `json:"metadata"`
	Credits   string `json:"credits"`
	Captions  string `json:"captions"`
	Thumbnail string `json:"thumbnail"`
	Outputs   string `json:"outputs"`
}

// Hash is export_hash.
func (p DeliveryExportParts) Hash() string { return hashJSON(p) }

// deliveryPartNames names each part in DL-EXPORT-STALE, in report order.
var deliveryPartNames = []struct {
	name string
	of   func(DeliveryExportParts) string
}{
	{"final-qc", func(p DeliveryExportParts) string { return p.FinalQC }},
	{"metadata", func(p DeliveryExportParts) string { return p.Metadata }},
	{"credits", func(p DeliveryExportParts) string { return p.Credits }},
	{"phụ đề", func(p DeliveryExportParts) string { return p.Captions }},
	{"thumbnail", func(p DeliveryExportParts) string { return p.Thumbnail }},
	{"lựa chọn nền tảng/zip", func(p DeliveryExportParts) string { return p.Outputs }},
}

// changedParts names the parts that differ between two exports.
func changedParts(old, now DeliveryExportParts) []string {
	out := []string{}
	for _, p := range deliveryPartNames {
		if p.of(old) != p.of(now) {
			out = append(out, p.name)
		}
	}
	return out
}

// DeliveryResultFile is one file video-assembly wrote, as reported.
type DeliveryResultFile struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

// DeliveryResultThumbnail is the thumbnail video-assembly wrote.
type DeliveryResultThumbnail struct {
	Path      string `json:"path"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Format    string `json:"format"`
	SizeBytes int64  `json:"size_bytes"`
}

// DeliveryExportResult is the outcome of an export, relayed by the
// orchestrator. Stored paths are relative to the project's shared folder.
type DeliveryExportResult struct {
	Status        string                   `json:"status"`
	Dir           string                   `json:"dir"`
	Files         []DeliveryResultFile     `json:"files"`
	ChecksumsPath string                   `json:"checksums_path"`
	Zip           *DeliveryResultFile      `json:"zip"`
	Thumbnail     *DeliveryResultThumbnail `json:"thumbnail"`
	SourceSHA256  string                   `json:"source_sha256"`
	Verified      bool                     `json:"verified"`
	Error         string                   `json:"error"`
}

// Normalize checks the result's shape and turns its absolute paths into
// paths relative to the project's shared folder. A ready result must name a
// folder under the project's delivery folder and list files inside it; a
// missing hash is kept (DL-EXPORT-MISSING reports it). Any other shape is
// ErrInvalidEdit.
func (r DeliveryExportResult) Normalize(projectID string) (DeliveryExportResult, error) {
	switch r.Status {
	case BuildFailed:
		return DeliveryExportResult{Status: BuildFailed, Error: strings.TrimSpace(r.Error)}, nil
	case BuildReady:
	default:
		return r, shapeError("status %q phải là ready hoặc failed", r.Status)
	}
	if strings.TrimSpace(r.Dir) == "" || len(r.Files) == 0 {
		return r, shapeError("kết quả ready cần dir và files")
	}
	out := r
	dir, ok := deliveryRel(projectID, r.Dir, DeliveryDir+"/")
	if !ok {
		return r, shapeError("dir phải nằm dưới /shared/%s/delivery/", projectID)
	}
	out.Dir = strings.TrimSuffix(dir, "/")
	inside := func(p string) (string, error) {
		rel, ok := deliveryRel(projectID, p, out.Dir+"/")
		if !ok {
			return "", shapeError("đường dẫn %q không nằm trong %s", p, SharedPath(projectID, out.Dir))
		}
		return rel, nil
	}
	out.Files = make([]DeliveryResultFile, 0, len(r.Files))
	for _, f := range r.Files {
		rel, err := inside(f.Path)
		if err != nil {
			return r, err
		}
		f.Path = rel
		out.Files = append(out.Files, f)
	}
	if r.ChecksumsPath != "" {
		rel, err := inside(r.ChecksumsPath)
		if err != nil {
			return r, err
		}
		out.ChecksumsPath = rel
	}
	if r.Zip != nil {
		z := *r.Zip
		rel, err := inside(z.Path)
		if err != nil {
			return r, err
		}
		z.Path = rel
		out.Zip = &z
	}
	if r.Thumbnail != nil {
		t := *r.Thumbnail
		rel, err := inside(t.Path)
		if err != nil {
			return r, err
		}
		t.Path = rel
		out.Thumbnail = &t
	}
	out.Error = ""
	return out, nil
}

// deliveryRel is p relative to the project's shared folder when it is a clean
// path starting with prefix there.
func deliveryRel(projectID, p, prefix string) (string, bool) {
	if !strings.HasPrefix(p, path.Join(SharedRoot, projectID)+"/") || strings.Contains(p, "..") {
		return "", false
	}
	rel := ProjectRelativePath(projectID, p)
	clean := path.Clean(rel)
	if strings.HasSuffix(rel, "/") {
		clean += "/"
	}
	if clean != rel || !strings.HasPrefix(rel, prefix) || rel == prefix {
		return "", false
	}
	return rel, true
}

// DeliveryExport is one row of delivery_exports.
type DeliveryExport struct {
	ExportNo    int                   `json:"export_no"`
	Version     int                   `json:"version"`
	Status      string                `json:"status"`
	Plan        DeliveryExportPlan    `json:"plan"`
	ExportHash  string                `json:"export_hash"`
	Parts       DeliveryExportParts   `json:"parts"`
	Dir         string                `json:"dir"`
	Result      *DeliveryExportResult `json:"result"`
	Error       string                `json:"error"`
	RequestedAt time.Time             `json:"requested_at"`
	FinishedAt  *time.Time            `json:"finished_at"`
}

// Unfinished reports whether the export has no outcome yet.
func (e DeliveryExport) Unfinished() bool {
	return e.Status == BuildPending || e.Status == BuildRunning
}

// TimedOut reports whether an unfinished export waited longer than timeout.
func (e DeliveryExport) TimedOut(now time.Time, timeout time.Duration) bool {
	return e.Unfinished() && now.Sub(e.RequestedAt) > timeout
}

// Running reports whether the export still waits for its outcome in time.
func (e DeliveryExport) Running(now time.Time, timeout time.Duration) bool {
	return e.Unfinished() && !e.TimedOut(now, timeout)
}

// DeliveryExportTimeoutMessage is the error shown for an export with no
// outcome after timeout.
func DeliveryExportTimeoutMessage(timeout time.Duration) string {
	return fmt.Sprintf("không nhận được kết quả xuất sau %d phút", int(timeout.Minutes()))
}

// --- publications ------------------------------------------------------------------------------

// DeliveryPublishRequest is a Creator's publication of the latest locked manifest.
type DeliveryPublishRequest struct {
	OutputID         string  `json:"output_id"`
	ChannelID        string  `json:"channel_id"`
	Visibility       string  `json:"visibility"`
	PublishAt        *string `json:"publish_at"`
	ConfirmRepublish bool    `json:"confirm_republish"`
}

// Validate checks the request's shape: a known output, a known visibility, and
// a publish time only on a private video, as RFC 3339. It is ErrInvalidEdit otherwise.
func (r DeliveryPublishRequest) Validate() error {
	if _, ok := DeliveryPlatformOf(r.OutputID); !ok {
		return shapeError("không có nền tảng %q", r.OutputID)
	}
	if !oneOf(r.Visibility, DeliveryVisibilities) {
		return shapeError("visibility phải là public, unlisted hoặc private")
	}
	if r.PublishAt != nil {
		if r.Visibility != "private" {
			return shapeError("publish_at chỉ dùng với visibility private")
		}
		if _, err := time.Parse(time.RFC3339, *r.PublishAt); err != nil {
			return shapeError("publish_at phải là thời điểm RFC 3339")
		}
	}
	return nil
}

// DeliveryPublication is one row of delivery_publishes.
type DeliveryPublication struct {
	PublishNo       int        `json:"publish_no"`
	ManifestVersion int        `json:"manifest_version"`
	OutputID        string     `json:"output_id"`
	ChannelID       string     `json:"channel_id"`
	Visibility      string     `json:"visibility"`
	PublishAt       *string    `json:"publish_at"`
	Status          string     `json:"status"`
	YoutubeVideoURL string     `json:"youtube_video_url"`
	CaptionStatus   string     `json:"caption_status"`
	Error           string     `json:"error"`
	RequestedAt     time.Time  `json:"requested_at"`
	FinishedAt      *time.Time `json:"finished_at"`
}

// Unfinished reports whether the publication has no outcome yet.
func (p DeliveryPublication) Unfinished() bool {
	return p.Status == PublishPending || p.Status == PublishRunning
}

// DeliveryPublishResult is the outcome of a publication, relayed by the orchestrator.
type DeliveryPublishResult struct {
	Status          string `json:"status"`
	YoutubeVideoURL string `json:"youtube_video_url"`
	CaptionStatus   string `json:"caption_status"`
	Error           string `json:"error"`
}

// Validate checks the result is published (with its link) or failed.
func (r DeliveryPublishResult) Validate() error {
	switch r.Status {
	case PublishPublished:
		if strings.TrimSpace(r.YoutubeVideoURL) == "" {
			return shapeError("kết quả published cần youtube_video_url")
		}
	case PublishFailed:
	default:
		return shapeError("status %q phải là published hoặc failed", r.Status)
	}
	return nil
}

// DeliveryRelease is what the publisher uploads: the files of the locked
// manifest with their hashes (absolute paths) and the approved texts.
type DeliveryRelease struct {
	ManifestVersion int      `json:"manifest_version"`
	OutputID        string   `json:"output_id"`
	VideoPath       string   `json:"video_path"`
	VideoSHA256     string   `json:"video_sha256"`
	ThumbnailPath   string   `json:"thumbnail_path"`
	ThumbnailSHA256 string   `json:"thumbnail_sha256"`
	CaptionPath     string   `json:"caption_path"`
	CaptionSHA256   string   `json:"caption_sha256"`
	CaptionLanguage string   `json:"caption_language"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	Tags            []string `json:"tags"`
}

// --- markdown ----------------------------------------------------------------------------------

// DeliveryMarkdown writes delivery-manifest.md in the Creator's template:
// the title, the Final master, Captions, Publishing and Archive blocks with
// one line per file relative to the export folder (folders end with "/"),
// the Release status line, then the Checksums of the files outside archive/
// and the publications when there are any.
func DeliveryMarkdown(doc DeliveryManifest, pubs []DeliveryPublication) string {
	dir := ""
	if doc.Package != nil {
		dir = doc.Package.Dir + "/"
	}
	rel := func(p, fallback string) string {
		if p == "" {
			return fallback
		}
		return strings.TrimPrefix(p, dir)
	}
	var b strings.Builder
	b.WriteString("# Delivery Manifest\n\n")
	b.WriteString("Final master:\n- " + rel(doc.FinalMaster.Path, DeliveryMasterName) + "\n\n")
	b.WriteString("Captions:\n")
	for _, c := range doc.Captions {
		b.WriteString("- " + rel(c.Path, dlPathSRTDir+c.Language+".srt") + "\n")
	}
	b.WriteString("\nPublishing:\n")
	b.WriteString("- " + rel(doc.Publishing.Thumbnail.Path, dlPathPublishing+"/thumbnail.png") + "\n")
	b.WriteString("- " + rel(doc.Publishing.VideoDescription.Path, dlPathDescription) + "\n")
	b.WriteString("- " + rel(doc.Publishing.Credits.Path, dlPathCredits) + "\n")
	b.WriteString("\nArchive:\n")
	b.WriteString("- " + rel(doc.Archive.EditProject.Path, dlPathEditProject) + "\n")
	b.WriteString("- " + rel(doc.Archive.Audio.Path, dlPathAudio) + "\n")
	b.WriteString("- " + rel(doc.Archive.Assets.Path, dlPathAssets) + "\n")
	b.WriteString("- " + rel(doc.Archive.ScriptFinal.Path, dlPathScriptFinal) + "\n")
	b.WriteString("- " + rel(doc.Archive.FinalQCReport.Path, dlPathFinalQCReport) + "\n")
	b.WriteString("\nRelease status: " + doc.ReleaseStatus.Text + "\n")
	sums := []string{}
	for _, f := range doc.Files {
		if f.SHA256 != "" && !strings.HasPrefix(f.Path, "archive/") {
			sums = append(sums, fmt.Sprintf("- %s  %s", f.SHA256, f.Path))
		}
	}
	if len(sums) > 0 {
		b.WriteString("\nChecksums:\n" + strings.Join(sums, "\n") + "\n")
	}
	published := []string{}
	for _, p := range pubs {
		if p.Status == PublishPublished && p.ManifestVersion == doc.Version {
			published = append(published, fmt.Sprintf("- #%d %s %s", p.PublishNo, p.OutputID, p.YoutubeVideoURL))
		}
	}
	if len(published) > 0 {
		b.WriteString("\nPublished:\n" + strings.Join(published, "\n") + "\n")
	}
	return b.String()
}

// --- errors ------------------------------------------------------------------------------------

// Errors of step 21 "Xuất & bàn giao".
var (
	// ErrDeliveryLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrDeliveryLocked = errors.New("delivery-manifest đang ở bản chốt; mở khoá để sửa")
	// ErrDeliveryNoDraft: the step has no draft yet.
	ErrDeliveryNoDraft = errors.New("delivery-manifest chưa có bản nháp; bấm “Dùng” final-qc để bắt đầu")
	// ErrDeliveryDraftExists: an unlock was asked while a draft already exists.
	ErrDeliveryDraftExists = errors.New("đã có bản nháp delivery-manifest")
	// ErrDeliveryNotLocked: no locked version to unlock or publish, or a draft reopened it.
	ErrDeliveryNotLocked = errors.New("delivery-manifest chưa có bản chốt hoặc đang mở khoá; chốt bàn giao trước khi đăng")
	// ErrDeliveryDraftChanged: the draft was written by another request since it was read.
	ErrDeliveryDraftChanged = errors.New("bản nháp delivery-manifest vừa được ghi ở request khác; tải lại rồi làm lại")
	// ErrDeliveryChecksFailed: an export, an approval or a lock was refused while checks fail.
	ErrDeliveryChecksFailed = errors.New("máy kiểm bước 21 còn lỗi")
	// ErrDeliveryExportRunning: an export of the video has not finished yet.
	ErrDeliveryExportRunning = errors.New("đang xuất gói; chờ lượt xuất này xong hoặc huỷ")
	// ErrDeliveryExportFinished: the export already has its outcome or was cancelled.
	ErrDeliveryExportFinished = errors.New("lượt xuất đã có kết quả hoặc đã huỷ")
	// ErrDeliveryExportRequestFailed: the export could not be handed to the orchestrator.
	ErrDeliveryExportRequestFailed = errors.New("không gửi được lệnh xuất gói")
	// ErrUnknownDeliveryExport: the video has no export with this number.
	ErrUnknownDeliveryExport = errors.New("không có lượt xuất này")
	// ErrDeliveryPublishRunning: a publication of the video has not finished yet.
	ErrDeliveryPublishRunning = errors.New("đang có lượt đăng chưa xong")
	// ErrDeliveryPublishFinished: the publication already has its outcome or was cancelled.
	ErrDeliveryPublishFinished = errors.New("lượt đăng đã có kết quả hoặc đã huỷ")
	// ErrDeliveryPublishInProgress: the publication reached the publisher and cannot be cancelled.
	ErrDeliveryPublishInProgress = errors.New("lượt đăng đã tới bên đăng; không huỷ được vì tải lên YouTube không rút lại")
	// ErrDeliveryPublishRequestFailed: the publication could not be handed to the orchestrator.
	ErrDeliveryPublishRequestFailed = errors.New("không gửi được lệnh đăng")
	// ErrUnknownDeliveryPublish: the video has no publication with this number.
	ErrUnknownDeliveryPublish = errors.New("không có lượt đăng này")
	// ErrDeliveryRepublishNotConfirmed: the video was already published and the Creator did not confirm a second one.
	ErrDeliveryRepublishNotConfirmed = errors.New("video đã được đăng; đăng lại sẽ tạo video mới trên kênh, cần xác nhận")
	// ErrDeliveryStale: the locked manifest is built on an older final-qc or settings that changed.
	ErrDeliveryStale = errors.New("bản chốt delivery-manifest dựng trên final-qc cũ hoặc cài đặt dự án đã đổi; mở khoá, dùng final-qc mới, xuất và chốt lại")
	// ErrDeliveryLicenseExpired: an audio licence of the locked manifest expired.
	ErrDeliveryLicenseExpired = errors.New("giấy phép audio đã hết hạn; thay track ở bước 19 rồi QC lại")
	// ErrUnknownDeliveryOutput: the locked manifest has no selected output with this id.
	ErrUnknownDeliveryOutput = errors.New("bản chốt không có nền tảng này hoặc nền tảng không được chọn")
	// ErrUnknownDeliveryLine: the pinned narration has no line with this id.
	ErrUnknownDeliveryLine = errors.New("lời dẫn không có câu này")
	// ErrUnknownDeliveryShot: the pinned timeline has no shot with this id.
	ErrUnknownDeliveryShot = errors.New("timeline không có shot này")
)

// FinalQCNotPassedError refuses a step 21 write, publication or release
// while FinalQCGate is closed; Reason is the gate's reason.
type FinalQCNotPassedError struct {
	Reason string
}

func (e *FinalQCNotPassedError) Error() string { return DeliveryGateText(e.Reason) }

// DeliveryChecksError refuses an export, an approval or a lock; Checks are
// the failing checks (export, approval) and Blockers the lock's reasons. It
// matches ErrDeliveryChecksFailed under errors.Is.
type DeliveryChecksError struct {
	Checks   []DeliveryCheck
	Blockers []string
}

func (e *DeliveryChecksError) Error() string {
	parts := append([]string{}, e.Blockers...)
	for _, c := range e.Checks {
		parts = append(parts, c.Text)
	}
	return ErrDeliveryChecksFailed.Error() + ": " + strings.Join(parts, " ")
}

// Is makes errors.Is(err, ErrDeliveryChecksFailed) hold.
func (e *DeliveryChecksError) Is(target error) bool { return target == ErrDeliveryChecksFailed }
