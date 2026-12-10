package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Errors of step 13 "Thiết kế chuyển động".
var (
	// ErrMotionLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrMotionLocked = errors.New("motion-spec đang ở bản chốt; mở khoá để sửa")
	// ErrMotionNoDraft: the motion-spec has no draft yet.
	ErrMotionNoDraft = errors.New("motion-spec chưa có bản nháp")
	// ErrMotionInputsOutdated: an input was locked again after the version the draft pins.
	ErrMotionInputsOutdated = errors.New("input của motion-spec đã có bản chốt mới hơn; bấm “Dùng bản mới” trước")
	// ErrMotionChecksFailed: the lock was refused while the checks still find errors.
	ErrMotionChecksFailed = errors.New("chưa chốt được motion-spec")
	// ErrMotionDraftExists: an unlock was asked while a draft already exists.
	ErrMotionDraftExists = errors.New("đã có bản nháp motion-spec")
	// ErrMotionNotLocked: an unlock was asked before any version was locked.
	ErrMotionNotLocked = errors.New("motion-spec chưa có bản chốt")
	// ErrMotionDraftChanged: the draft was written by another request since it was read.
	ErrMotionDraftChanged = errors.New("bản nháp motion-spec vừa được ghi ở nơi khác; tải lại rồi làm lại")
	// ErrMotionShotChanged: the draft changed after the AI proposal was previewed.
	ErrMotionShotChanged = errors.New("shot của beat đã đổi sau khi xem trước; chạy lại lượt AI")
	// ErrShotHasNoErrors: the shot passes every check, so there is nothing to fix.
	ErrShotHasNoErrors = errors.New("shot này không còn lỗi kiểm để AI sửa")
	// ErrUnknownMotionBeat: the motion-spec has no shot in this beat.
	ErrUnknownMotionBeat = errors.New("motion-spec không có beat này")
	// ErrBeatHasNoMotion: a beat with no motion yet cannot be confirmed.
	ErrBeatHasNoMotion = errors.New("beat chưa có chuyển động")
)

// ErrMotionInputsMissing is matched by every MotionInputsMissingError.
var ErrMotionInputsMissing = errors.New("thiếu input của motion-spec")

// MotionInputsMissingError says which inputs of step 13 are not locked yet. It
// matches ErrMotionInputsMissing under errors.Is.
type MotionInputsMissingError struct {
	// Missing lists the inputs in screen order.
	Missing []MotionInputName
}

func (e *MotionInputsMissingError) Error() string {
	parts := make([]string, 0, len(e.Missing))
	for _, in := range e.Missing {
		parts = append(parts, fmt.Sprintf("%s chưa chốt ở bước %d", MotionInputFiles[in], MotionInputSteps[in]))
	}
	return "Chưa chạy được: " + strings.Join(parts, "; ") + "."
}

// Is makes errors.Is(err, ErrMotionInputsMissing) hold.
func (e *MotionInputsMissingError) Is(target error) bool { return target == ErrMotionInputsMissing }

// MotionLockError lists the reasons a lock was refused. It matches
// ErrMotionChecksFailed under errors.Is.
type MotionLockError struct {
	Blockers []string
}

func (e *MotionLockError) Error() string {
	return ErrMotionChecksFailed.Error() + ": " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrMotionChecksFailed) hold.
func (e *MotionLockError) Is(target error) bool { return target == ErrMotionChecksFailed }
