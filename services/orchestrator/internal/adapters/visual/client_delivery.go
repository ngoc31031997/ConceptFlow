package visual

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"orchestrator/internal/application"
)

var (
	_ application.DeliveryExportVisualPort  = (*Client)(nil)
	_ application.DeliveryPublishVisualPort = (*Client)(nil)
)

// Codes of visual-service's refusal of an outcome for an export or a
// publication that already has one.
const (
	deliveryExportFinishedCode  = "export_finished"
	deliveryPublishFinishedCode = "publish_finished"
)

// SaveDeliveryExportResult hands the outcome of export exportNo to
// visual-service. A 409 export_finished or a 404 can never succeed on retry, so
// both return nil; any other refusal is an error.
func (c *Client) SaveDeliveryExportResult(ctx context.Context, projectID string, exportNo int, result application.DeliveryExportResult) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/delivery/exports/" + strconv.Itoa(exportNo) + "/result"
	return c.postDeliveryResult(ctx, path, result, deliveryExportFinishedCode)
}

// SaveDeliveryPublishResult hands the outcome of publication publishNo to
// visual-service. A 409 publish_finished or a 404 can never succeed on retry,
// so both return nil; any other refusal is an error.
func (c *Client) SaveDeliveryPublishResult(ctx context.Context, projectID string, publishNo int, result application.DeliveryPublishResult) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/delivery/publishes/" + strconv.Itoa(publishNo) + "/result"
	return c.postDeliveryResult(ctx, path, result, deliveryPublishFinishedCode)
}

func (c *Client) postDeliveryResult(ctx context.Context, path string, result interface{}, finishedCode string) error {
	body, err := json.Marshal(result)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("visual-service POST %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	var refusal struct {
		Code string `json:"code"`
	}
	if resp.StatusCode == http.StatusConflict && json.Unmarshal(msg, &refusal) == nil && refusal.Code == finishedCode {
		return nil
	}
	return fmt.Errorf("visual-service POST %s: status %d: %s", path, resp.StatusCode, msg)
}
