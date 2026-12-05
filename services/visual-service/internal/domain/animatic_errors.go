package domain

import (
	"errors"
	"strings"
)

// Errors of step 14 "Animatic & duyệt tiền kỳ".
var (
	// ErrReviewInputsMissing: the motion-spec is not locked yet.
	ErrReviewInputsMissing = errors.New("Chưa chạy được: motion-spec.json chưa chốt ở bước 13.")
	// ErrReviewInputsOutdated: an input was locked again after the version the draft pins.
	ErrReviewInputsOutdated = errors.New("input của animatic đã có bản chốt mới hơn; bấm “Dùng bản mới” trước")
	// ErrReviewLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrReviewLocked = errors.New("animatic-review đang ở bản chốt; mở khoá để sửa")
	// ErrReviewNoDraft: the review has no draft yet.
	ErrReviewNoDraft = errors.New("animatic-review chưa có bản nháp")
	// ErrReviewDraftExists: an unlock was asked while a draft already exists.
	ErrReviewDraftExists = errors.New("đã có bản nháp animatic-review")
	// ErrReviewNotLocked: an unlock was asked before any version was locked.
	ErrReviewNotLocked = errors.New("animatic-review chưa có bản chốt")
	// ErrReviewDraftChanged: the draft was written by another request since it was read.
	ErrReviewDraftChanged = errors.New("bản nháp animatic-review vừa được ghi ở nơi khác; tải lại rồi làm lại")
	// ErrReviewChangedSincePreview: the draft or the animatic changed after the AI proposal was previewed.
	ErrReviewChangedSincePreview = errors.New("bản nháp hoặc animatic đã đổi sau khi xem trước; chạy lại lượt AI")
	// ErrReviewChecksFailed: the lock was refused while the checks still find errors.
	ErrReviewChecksFailed = errors.New("chưa chốt được animatic-review")
	// ErrBuildRunning: an animatic build has not finished yet.
	ErrBuildRunning = errors.New("animatic đang dựng; chờ bản dựng này xong")
	// ErrNoAnimatic: there is no finished animatic to review yet.
	ErrNoAnimatic = errors.New("chưa có animatic. Bấm “Dựng animatic”")
	// ErrAnimaticStale: the animatic was built from older inputs or another voice-over.
	ErrAnimaticStale = errors.New("animatic dựng từ input cũ hoặc giọng tạm cũ; dựng lại trước")
	// ErrUnknownIssue: the review has no issue with this id.
	ErrUnknownIssue = errors.New("không có vấn đề này")
	// ErrUnknownBuild: the video has no animatic build with this number.
	ErrUnknownBuild = errors.New("không có bản dựng animatic này")
	// ErrBuildFinished: the build already has its outcome.
	ErrBuildFinished = errors.New("bản dựng animatic đã có kết quả")
	// ErrBuildRequestFailed: the build could not be handed to the orchestrator.
	ErrBuildRequestFailed = errors.New("không gửi được lệnh dựng animatic")
	// ErrVoiceFailed: authoring-service could not be asked about the voice-over.
	ErrVoiceFailed = errors.New("không hỏi được giọng tạm ở authoring-service")
	// ErrVoiceNotConfigured: authoring-service has no voice wired.
	ErrVoiceNotConfigured = errors.New("chưa cấu hình đường đọc giọng")
)

// VoiceNotReadyError lists the lines whose temporary voice is not ready.
type VoiceNotReadyError struct {
	Lines []string
}

// ErrVoiceNotReady is matched by every VoiceNotReadyError.
var ErrVoiceNotReady = errors.New("giọng tạm chưa đủ")

func (e *VoiceNotReadyError) Error() string {
	return "Giọng tạm chưa đủ: " + strings.Join(e.Lines, ", ") + " chưa có file giọng. Bấm “Tạo lại giọng tạm” hoặc chờ đọc xong."
}

// Is makes errors.Is(err, ErrVoiceNotReady) hold.
func (e *VoiceNotReadyError) Is(target error) bool { return target == ErrVoiceNotReady }

// FramesMissingError lists the shots with no storyboard frame.
type FramesMissingError struct {
	Shots []string
}

// ErrFramesMissing is matched by every FramesMissingError.
var ErrFramesMissing = errors.New("shot chưa có khung storyboard")

func (e *FramesMissingError) Error() string {
	return "Chưa dựng được: " + strings.Join(e.Shots, ", ") + " chưa có khung storyboard."
}

// Is makes errors.Is(err, ErrFramesMissing) hold.
func (e *FramesMissingError) Is(target error) bool { return target == ErrFramesMissing }

// AnimaticLockError lists the reasons a lock was refused. It matches
// ErrReviewChecksFailed under errors.Is.
type AnimaticLockError struct {
	Blockers []string
}

func (e *AnimaticLockError) Error() string {
	return ErrReviewChecksFailed.Error() + ": " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrReviewChecksFailed) hold.
func (e *AnimaticLockError) Is(target error) bool { return target == ErrReviewChecksFailed }
