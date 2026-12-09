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

var _ application.FinalQCMeasureVisualPort = (*Client)(nil)

// finalQCMeasureFinishedCode is visual-service's refusal of an outcome for a
// measurement that already has one or was cancelled.
const finalQCMeasureFinishedCode = "measure_finished"

// SaveFinalQCMeasureResult hands the outcome of measurement measureNo to
// visual-service. A 409 measure_finished means the measurement already has its
// outcome or was cancelled and a 404 that visual-service has no such
// measurement; retrying would never succeed, so both return nil. Any other
// refusal is an error.
func (c *Client) SaveFinalQCMeasureResult(ctx context.Context, projectID string, measureNo int, result application.FinalQCMeasureResult) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/final-qc/measures/" + strconv.Itoa(measureNo) + "/result"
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
	if resp.StatusCode == http.StatusConflict && json.Unmarshal(msg, &refusal) == nil && refusal.Code == finalQCMeasureFinishedCode {
		return nil
	}
	return fmt.Errorf("visual-service POST %s: status %d: %s", path, resp.StatusCode, msg)
}
