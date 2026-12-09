package application

import (
	"context"
	"time"

	"visual/internal/domain"
)

// AudioLibraryPort stores the shared licensed audio library and reads which
// sound-mix versions use its files.
type AudioLibraryPort interface {
	// InsertAudioAsset adds an uploading row under the next id, never reused.
	InsertAudioAsset(ctx context.Context, in domain.NewAudioAsset) (domain.AudioAsset, error)
	// MarkAudioStored turns an uploading row ready. It returns
	// domain.ErrAudioAssetNotFound or domain.ErrAudioNotUploading.
	MarkAudioStored(ctx context.Context, assetID string) (domain.AudioAsset, error)
	// ListAudioAssets returns the rows that are not deleted, oldest first.
	ListAudioAssets(ctx context.Context) ([]domain.AudioAsset, error)
	// AudioUses returns, per asset id, the sound-mix versions that use it.
	AudioUses(ctx context.Context) (map[string][]domain.AudioUse, error)
	// UpdateAudioLicense writes the licence at revision. It returns
	// domain.ErrAudioAssetNotFound or domain.ErrAudioAssetChanged.
	UpdateAudioLicense(ctx context.Context, assetID string, licence domain.AudioLicense, revision int) (domain.AudioAsset, error)
	// DeleteAudioAsset soft deletes the row in one transaction with the use
	// check: a locked use, or a draft use without confirm, returns
	// *domain.AudioInUseError; confirmed draft uses lose their tracks.
	DeleteAudioAsset(ctx context.Context, assetID string, confirm bool) (filePath string, removed []domain.AudioDraftRemoval, err error)
	// AbortAudioUpload removes an uploading row. It returns
	// domain.ErrAudioAssetNotFound or domain.ErrAudioNotUploading.
	AbortAudioUpload(ctx context.Context, assetID string) (filePath string, err error)
}

// AudioAssetView is a library row with what is computed at read time.
type AudioAssetView struct {
	Asset  domain.AudioAsset
	Status string
	UsedBy []domain.AudioUse
}

// AudioDeletion is the outcome of removing a library row: the file api-gateway
// has to remove and the tracks taken out of drafts.
type AudioDeletion struct {
	FilePath          string                     `json:"file_path"`
	RemovedFromDrafts []domain.AudioDraftRemoval `json:"removed_from_drafts"`
}

// AudioLibrary manages the licensed audio library.
type AudioLibrary struct {
	store AudioLibraryPort
	now   func() time.Time
}

// NewAudioLibrary returns the use case over store.
func NewAudioLibrary(store AudioLibraryPort) *AudioLibrary {
	return &AudioLibrary{store: store, now: time.Now}
}

// Register checks an uploaded file and its licence and adds its uploading row.
func (l *AudioLibrary) Register(ctx context.Context, in domain.NewAudioAsset) (domain.AudioAsset, error) {
	if err := in.Normalize(); err != nil {
		return domain.AudioAsset{}, err
	}
	return l.store.InsertAudioAsset(ctx, in)
}

// MarkStored records that the file of an uploading row is in place.
func (l *AudioLibrary) MarkStored(ctx context.Context, assetID string) (AudioAssetView, error) {
	asset, err := l.store.MarkAudioStored(ctx, assetID)
	if err != nil {
		return AudioAssetView{}, err
	}
	return l.view(ctx, asset)
}

// List returns the library, filtered by kind ("" is both) and, with
// usableOnly, to the files a new track may be made from.
func (l *AudioLibrary) List(ctx context.Context, kind string, usableOnly bool) ([]AudioAssetView, error) {
	if kind != "" && kind != domain.AudioKindMusic && kind != domain.AudioKindSFX {
		return nil, &domain.AudioInputError{Message: "kind phải là music hoặc sfx"}
	}
	assets, err := l.store.ListAudioAssets(ctx)
	if err != nil {
		return nil, err
	}
	uses, err := l.store.AudioUses(ctx)
	if err != nil {
		return nil, err
	}
	now := l.now()
	out := []AudioAssetView{}
	for _, a := range assets {
		status := a.Status(now)
		if (kind != "" && a.Kind != kind) || (usableOnly && status != domain.AudioStatusUsable) {
			continue
		}
		out = append(out, AudioAssetView{Asset: a, Status: status, UsedBy: uses[a.AssetID]})
	}
	return out, nil
}

// UpdateLicense replaces the title and licence of a file at revision.
func (l *AudioLibrary) UpdateLicense(ctx context.Context, assetID string, licence domain.AudioLicense, revision int) (AudioAssetView, error) {
	if err := licence.Normalize(); err != nil {
		return AudioAssetView{}, err
	}
	asset, err := l.store.UpdateAudioLicense(ctx, assetID, licence, revision)
	if err != nil {
		return AudioAssetView{}, err
	}
	return l.view(ctx, asset)
}

// Delete removes a file from the library; abort removes only an upload that
// did not finish.
func (l *AudioLibrary) Delete(ctx context.Context, assetID string, confirm, abort bool) (AudioDeletion, error) {
	out := AudioDeletion{RemovedFromDrafts: []domain.AudioDraftRemoval{}}
	if abort {
		path, err := l.store.AbortAudioUpload(ctx, assetID)
		out.FilePath = path
		return out, err
	}
	path, removed, err := l.store.DeleteAudioAsset(ctx, assetID, confirm)
	out.FilePath = path
	if removed != nil {
		out.RemovedFromDrafts = removed
	}
	return out, err
}

func (l *AudioLibrary) view(ctx context.Context, asset domain.AudioAsset) (AudioAssetView, error) {
	uses, err := l.store.AudioUses(ctx)
	if err != nil {
		return AudioAssetView{}, err
	}
	return AudioAssetView{Asset: asset, Status: asset.Status(l.now()), UsedBy: uses[asset.AssetID]}, nil
}
