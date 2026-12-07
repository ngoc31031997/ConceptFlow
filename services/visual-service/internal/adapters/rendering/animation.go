package rendering

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"visual/internal/application"
	"visual/internal/domain"
)

var _ application.AnimationRenderingPort = (*Client)(nil)

// ShotTimelineCheck posts a shot's scene to
// POST /internal/v1/projects/{id}/animation/timeline-check: rendering's shot
// builder checks it and draws one still, writing nothing. Any answer but a
// readable 200 wraps application.ErrTimelineCheckFailed with rendering's
// status and reason: a 400 means visual-service built a scene rendering cannot
// read, a 503 that the builder does not run.
func (c *Client) ShotTimelineCheck(ctx context.Context, projectID string, req domain.ShotTimelineCheckRequest) (domain.ShotTimelineCheckResult, error) {
	fail := func(format string, args ...any) (domain.ShotTimelineCheckResult, error) {
		return domain.ShotTimelineCheckResult{}, fmt.Errorf("%w: %s", application.ErrTimelineCheckFailed, fmt.Sprintf(format, args...))
	}
	body, err := json.Marshal(req)
	if err != nil {
		return domain.ShotTimelineCheckResult{}, err
	}
	path := "/internal/v1/projects/" + url.PathEscape(projectID) + "/animation/timeline-check"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return domain.ShotTimelineCheckResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return fail("%v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return fail("đọc câu trả lời: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fail("%v", refusal(resp.StatusCode, raw))
	}
	var out domain.ShotTimelineCheckResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return fail("câu trả lời không đọc được: %v", err)
	}
	if out.Errors == nil {
		out.Errors = []domain.ShotTimelineIssue{}
	}
	return out, nil
}
