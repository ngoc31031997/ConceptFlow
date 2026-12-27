package rendering

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"visual/internal/application"
	"visual/internal/domain"
)

var _ application.AssetProductionRenderingPort = (*Client)(nil)

// codeAssetChanged is rendering's code for a snapshot refused because an
// asset is not at the version asked.
const codeAssetChanged = "asset_changed"

// ProductionCheck has rendering check each asset's stored code against the
// Parts, states and view × state cells it must have; rendering writes nothing.
// With a kit rendering also renders each asset and measures whether it paints
// its own background. The list of missing cells comes back non-nil.
func (c *Client) ProductionCheck(ctx context.Context, projectID string, assets []domain.ProductionCheckRequest, kit json.RawMessage) ([]domain.ProductionCheckResult, error) {
	var out struct {
		Assets []domain.ProductionCheckResult `json:"assets"`
	}
	body := map[string]any{"assets": assets}
	if len(kit) > 0 {
		body["kit"] = kit
	}
	if err := c.do(ctx, http.MethodPost, assetsPath(projectID)+"/production-check", body, &out); err != nil {
		return nil, err
	}
	if out.Assets == nil {
		out.Assets = []domain.ProductionCheckResult{}
	}
	for i := range out.Assets {
		if out.Assets[i].PairsMissing == nil {
			out.Assets[i].PairsMissing = []domain.ViewStatePair{}
		}
	}
	return out.Assets, nil
}

// SnapshotAssets has rendering copy each asset's code and preview into the
// files of locked version n. A 409 asset_changed is an
// *application.AssetChangedError with rendering's list of mismatches.
func (c *Client) SnapshotAssets(ctx context.Context, projectID string, version int, assets []application.AssetSnapshotItem) ([]application.AssetSnapshotFile, error) {
	status, raw, err := c.send(ctx, http.MethodPost, assetsPath(projectID)+"/snapshot",
		map[string]any{"version": version, "assets": assets})
	if err != nil {
		return nil, err
	}
	if status == http.StatusConflict {
		var refused struct {
			Code   string                             `json:"code"`
			Assets []application.AssetVersionMismatch `json:"assets"`
		}
		if json.Unmarshal(raw, &refused) == nil && refused.Code == codeAssetChanged {
			return nil, &application.AssetChangedError{Assets: refused.Assets}
		}
	}
	if status != http.StatusOK {
		return nil, refusal(status, raw)
	}
	var out struct {
		Assets []application.AssetSnapshotFile `json:"assets"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%w: câu trả lời không đọc được: %v", application.ErrRenderingFailed, err)
	}
	return out.Assets, nil
}

// AssetCode reads an asset's current code and version.
func (c *Client) AssetCode(ctx context.Context, projectID, assetID string) (application.AssetCode, error) {
	var out application.AssetCode
	err := c.do(ctx, http.MethodGet, assetsPath(projectID)+"/"+url.PathEscape(assetID), nil, &out)
	return out, err
}
