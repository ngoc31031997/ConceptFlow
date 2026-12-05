// Package orchestrator is visual-service's client of the orchestrator: it
// hands an animatic build of step 14 to it, and the orchestrator relays it to
// video-assembly outside any saga. See ADR-0061.
package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

// Client implements application.AnimaticBuildPort.
type Client struct {
	baseURL string
	http    *http.Client
}

var _ application.AnimaticBuildPort = (*Client)(nil)

// NewClient returns a client of the orchestrator at baseURL.
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{baseURL: strings.TrimSuffix(baseURL, "/"), http: &http.Client{Timeout: timeout}}
}

// RequestAnimatic posts build buildNo and its plan to
// POST /internal/v1/projects/{id}/animatic; anything but 202 is an error.
func (c *Client) RequestAnimatic(ctx context.Context, projectID string, buildNo int, plan domain.AnimaticPlan) error {
	body, err := json.Marshal(struct {
		BuildNo int                 `json:"build_no"`
		Plan    domain.AnimaticPlan `json:"plan"`
	}{buildNo, plan})
	if err != nil {
		return err
	}
	path := "/internal/v1/projects/" + url.PathEscape(projectID) + "/animatic"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("orchestrator POST %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("orchestrator POST %s: trả %d: %s", path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}
