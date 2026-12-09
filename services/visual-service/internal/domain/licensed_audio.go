package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// The licensed audio library is shared by every video: the Creator uploads
// music and sound effects with their licence, and step 19 builds its tracks
// from them only. See ADR-0066.

// The kinds of a library file.
const (
	AudioKindMusic = "music"
	AudioKindSFX   = "sfx"
)

// The stored states of a library row: AudioUploading until api-gateway reports
// the file is in place, then AudioReady.
const (
	AudioUploading = "uploading"
	AudioReady     = "ready"
)

// The statuses a library row shows, computed at every read. AudioStatusUsable
// is the only one a new track may be made from.
const (
	AudioStatusUploading      = "uploading"
	AudioStatusMissingLicense = "missing_license"
	AudioStatusExpired        = "expired"
	AudioStatusUsable         = "usable"
)

const (
	// AudioMinSeconds is the shortest file the library takes.
	AudioMinSeconds   = 0.1
	audioShortTextMax = 300
	audioLongTextMax  = 4000
	audioDateLayout   = "2006-01-02"
)

// audioCodecs lists, per accepted format, the codecs a file of that format may carry.
var audioCodecs = map[string][]string{
	"wav":  {"pcm_s16le", "pcm_s24le", "pcm_f32le"},
	"mp3":  {"mp3"},
	"flac": {"flac"},
}

var audioSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// licenseZone is the time zone a licence's expiry date is read in
// (Asia/Ho_Chi_Minh, which has no daylight saving; the runtime image ships no
// time zone database).
var licenseZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)

var (
	// ErrAudioAssetNotFound is returned for an unknown or deleted library file.
	ErrAudioAssetNotFound = errors.New("không có file này trong kho audio")
	// ErrAudioAssetChanged is returned when a licence is edited at an old revision.
	ErrAudioAssetChanged = errors.New("giấy phép vừa được sửa ở nơi khác; tải lại rồi sửa tiếp")
	// ErrAudioNotUploading is returned when an upload step is applied to a row that is not uploading.
	ErrAudioNotUploading = errors.New("file này không ở trạng thái đang tải lên")
)

// AudioInputError says which value of a library request is not acceptable.
type AudioInputError struct{ Message string }

// Error returns the message shown to the Creator.
func (e *AudioInputError) Error() string { return e.Message }

func audioInput(format string, args ...any) error {
	return &AudioInputError{Message: fmt.Sprintf(format, args...)}
}

// AudioUse is one sound-mix version that has tracks made from a library file.
type AudioUse struct {
	ProjectID string `json:"project_id"`
	Version   int    `json:"version"`
	// Status is the sound-mix row's: draft or locked.
	Status string `json:"status"`
}

// AudioDraftRemoval is the tracks a deletion took out of one draft.
type AudioDraftRemoval struct {
	ProjectID string   `json:"project_id"`
	Version   int      `json:"version"`
	TrackIDs  []string `json:"track_ids"`
}

// AudioInUseError refuses a deletion: Locked says a locked sound-mix uses the
// file (never deletable); otherwise only drafts do and the Creator may confirm.
type AudioInUseError struct {
	Locked bool
	UsedBy []AudioUse
}

// Error returns the message shown to the Creator.
func (e *AudioInUseError) Error() string {
	if e.Locked {
		return "file đang được dùng ở bản âm thanh đã chốt, không xoá được"
	}
	return "file đang được dùng ở bản nháp; xác nhận để bỏ track khỏi các bản nháp đó rồi xoá"
}

// AudioLicense is the part of a library row the Creator writes and may edit.
type AudioLicense struct {
	Title         string `json:"title"`
	LicenseRef    string `json:"license_ref"`
	LicenseSource string `json:"license_source"`
	LicenseURL    string `json:"license_url"`
	// ExpiresOn is YYYY-MM-DD; "" is no expiry.
	ExpiresOn           string `json:"expires_on"`
	Conditions          string `json:"conditions"`
	RequiresAttribution bool   `json:"requires_attribution"`
	AttributionText     string `json:"attribution_text"`
}

// Normalize trims the texts and checks them: the title, the licence reference
// and the licence source are required.
func (l *AudioLicense) Normalize() error {
	for _, f := range []struct {
		name     string
		value    *string
		max      int
		required bool
	}{
		{"title", &l.Title, audioShortTextMax, true},
		{"license_ref", &l.LicenseRef, audioShortTextMax, true},
		{"license_source", &l.LicenseSource, audioShortTextMax, true},
		{"license_url", &l.LicenseURL, audioLongTextMax, false},
		{"expires_on", &l.ExpiresOn, len(audioDateLayout), false},
		{"conditions", &l.Conditions, audioLongTextMax, false},
		{"attribution_text", &l.AttributionText, audioLongTextMax, false},
	} {
		*f.value = strings.TrimSpace(*f.value)
		if f.required && *f.value == "" {
			return audioInput("thiếu %s", f.name)
		}
		if utf8.RuneCountInString(*f.value) > f.max {
			return audioInput("%s dài quá %d ký tự", f.name, f.max)
		}
	}
	if l.ExpiresOn != "" {
		if _, err := time.Parse(audioDateLayout, l.ExpiresOn); err != nil {
			return audioInput("expires_on phải là ngày YYYY-MM-DD hoặc rỗng")
		}
	}
	return nil
}

// NewAudioAsset is an uploaded file as api-gateway measured it, with the
// licence the Creator typed.
type NewAudioAsset struct {
	Kind            string  `json:"kind"`
	OriginalName    string  `json:"original_name"`
	Format          string  `json:"format"`
	Codec           string  `json:"codec"`
	SizeBytes       int64   `json:"size_bytes"`
	SHA256          string  `json:"sha256"`
	DurationSeconds float64 `json:"duration_seconds"`
	SampleRate      int     `json:"sample_rate"`
	Channels        int     `json:"channels"`
	AudioLicense
}

// Normalize checks the measurements and the licence; an empty title takes the
// original file name.
func (a *NewAudioAsset) Normalize() error {
	if a.Kind != AudioKindMusic && a.Kind != AudioKindSFX {
		return audioInput("kind phải là music hoặc sfx")
	}
	a.OriginalName = strings.TrimSpace(a.OriginalName)
	if a.OriginalName == "" || utf8.RuneCountInString(a.OriginalName) > audioShortTextMax {
		return audioInput("original_name trống hoặc dài quá %d ký tự", audioShortTextMax)
	}
	codecs, ok := audioCodecs[a.Format]
	if !ok {
		return audioInput("chỉ nhận wav, mp3, flac")
	}
	known := false
	for _, c := range codecs {
		known = known || c == a.Codec
	}
	if !known {
		return audioInput("codec %q không dùng được cho file %s", a.Codec, a.Format)
	}
	if a.SizeBytes <= 0 {
		return audioInput("file rỗng")
	}
	if !audioSHA256.MatchString(a.SHA256) {
		return audioInput("sha256 không hợp lệ")
	}
	if !(a.DurationSeconds >= AudioMinSeconds) {
		return audioInput("file phải dài ít nhất %g giây", AudioMinSeconds)
	}
	if a.SampleRate <= 0 || a.Channels <= 0 {
		return audioInput("thiếu sample_rate hoặc channels")
	}
	if strings.TrimSpace(a.Title) == "" {
		a.Title = a.OriginalName
	}
	return a.AudioLicense.Normalize()
}

// AudioAsset is one row of the library.
type AudioAsset struct {
	AssetID string
	// FilePath is relative to /shared/.
	FilePath  string
	State     string
	Revision  int
	CreatedAt time.Time
	UpdatedAt time.Time
	NewAudioAsset
}

// AudioFilePath returns where the file of an asset lives, relative to /shared/.
func AudioFilePath(assetID, format string) string {
	return "audio-library/" + assetID + "/source." + format
}

// AudioAssetID formats the n-th library id.
func AudioAssetID(n int) string { return fmt.Sprintf("AUDLIB-%04d", n) }

// Status returns what the row shows at now. A licence is valid through its
// expiry date, read in Asia/Ho_Chi_Minh.
func (a AudioAsset) Status(now time.Time) string {
	switch {
	case a.State != AudioReady:
		return AudioStatusUploading
	case a.LicenseRef == "" || a.LicenseSource == "":
		return AudioStatusMissingLicense
	case a.ExpiresOn != "" && a.ExpiresOn < now.In(licenseZone).Format(audioDateLayout):
		return AudioStatusExpired
	}
	return AudioStatusUsable
}
