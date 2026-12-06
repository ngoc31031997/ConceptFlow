package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Errors of step 15 "Sản xuất hình".
var (
	// ErrProductionInputsMissing is matched by every ProductionInputsMissingError.
	ErrProductionInputsMissing = errors.New("thiếu input của asset-production")
	// ErrAnimaticNotApproved: the latest locked animatic-review is not "Duyệt", or pins an older motion-spec.
	ErrAnimaticNotApproved = errors.New("Chưa chạy được: animatic-review mới nhất chưa “Duyệt tiền kỳ” cho motion-spec mới nhất ở bước 14.")
	// ErrProductionLocked: there is no draft and a version is locked; it must be unlocked to change.
	ErrProductionLocked = errors.New("asset-production đang ở bản chốt; mở khoá để sửa")
	// ErrProductionNoDraft: the step has no draft yet.
	ErrProductionNoDraft = errors.New("asset-production chưa có bản nháp")
	// ErrProductionDraftExists: an unlock was asked while a draft already exists.
	ErrProductionDraftExists = errors.New("đã có bản nháp asset-production")
	// ErrProductionNotLocked: an unlock was asked before any version was locked.
	ErrProductionNotLocked = errors.New("asset-production chưa có bản chốt")
	// ErrProductionDraftChanged: the draft was written by another request since it was read.
	ErrProductionDraftChanged = errors.New("bản nháp asset-production vừa được ghi ở nơi khác; tải lại rồi làm lại")
	// ErrProductionChecksFailed: the lock was refused while blockers remain.
	ErrProductionChecksFailed = errors.New("chưa chốt được asset-production")
	// ErrAssetChanged: the asset's code version is not the one the Creator saw.
	ErrAssetChanged = errors.New("tài nguyên vừa được vẽ lại ở bước 11; tải lại rồi làm lại")
	// ErrAssetHasErrors: "Hoàn tất" was asked for an asset that still has check errors.
	ErrAssetHasErrors = errors.New("tài nguyên còn lỗi máy kiểm; sửa trước khi hoàn tất")
	// ErrUnknownProductionAsset: the asset is not in the pinned manifest.
	ErrUnknownProductionAsset = errors.New("không có tài nguyên này trong asset-manifest")
)

// ProductionInputsMissingError says which inputs of step 15 are not locked
// yet. It matches ErrProductionInputsMissing under errors.Is.
type ProductionInputsMissingError struct {
	// Missing lists the inputs in screen order.
	Missing []AssetProductionInputName
}

func (e *ProductionInputsMissingError) Error() string {
	parts := make([]string, 0, len(e.Missing))
	for _, in := range e.Missing {
		parts = append(parts, fmt.Sprintf("%s chưa chốt ở bước %d", AssetProductionInputFiles[in], AssetProductionInputSteps[in]))
	}
	return "Chưa chạy được: " + strings.Join(parts, "; ") + "."
}

// Is makes errors.Is(err, ErrProductionInputsMissing) hold.
func (e *ProductionInputsMissingError) Is(target error) bool {
	return target == ErrProductionInputsMissing
}

// ProductionLockError lists the reasons a lock was refused. It matches
// ErrProductionChecksFailed under errors.Is.
type ProductionLockError struct {
	Blockers []string
}

func (e *ProductionLockError) Error() string {
	return ErrProductionChecksFailed.Error() + ": " + strings.Join(e.Blockers, " ")
}

// Is makes errors.Is(err, ErrProductionChecksFailed) hold.
func (e *ProductionLockError) Is(target error) bool { return target == ErrProductionChecksFailed }
