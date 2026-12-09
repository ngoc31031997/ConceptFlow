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

var _ application.SoundMixVisualPort = (*Client)(nil)

// soundMixFinishedCode is visual-service's refusal of an outcome for a mix that
// already has one or was cancelled.
const soundMixFinishedCode = "mix_finished"

// SaveSoundMixResult hands the outcome of mix mixNo to visual-service. A 409
// mix_finished means the mix already has its outcome or was cancelled and a 404
// that visual-service has no such mix; retrying would never succeed, so both
// return nil. Any other refusal is an error.
func (c *Client) SaveSoundMixResult(ctx context.Context, projectID string, mixNo int, result application.SoundMixResult) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/sound/mixes/" + strconv.Itoa(mixNo) + "/result"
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
	if resp.StatusCode == http.StatusConflict && json.Unmarshal(msg, &refusal) == nil && refusal.Code == soundMixFinishedCode {
		return nil
	}
	return fmt.Errorf("visual-service POST %s: status %d: %s", path, resp.StatusCode, msg)
}
