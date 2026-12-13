package rendering

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"visual/internal/application"
	"visual/internal/domain"
)

var (
	_ application.AnimationRenderingPort  = (*Client)(nil)
	_ application.ShotReviewRenderingPort = (*Client)(nil)
)

// MeasureShot posts {video_path} to
// POST /internal/v1/projects/{id}/animation/measure: rendering measures the
// mp4 with ffprobe and ffmpeg (blackdetect, freezedetect) and answers raw
// numbers, writing nothing. Any answer but a readable 200 wraps
// application.ErrShotMeasureFailed with rendering's status and reason: 400 a
// path outside the project's animation folder, 404 no such file, 422 a file
// ffprobe cannot read, 503 ffmpeg does not run.
func (c *Client) MeasureShot(ctx context.Context, projectID, videoPath string) (domain.ShotMeasurement, error) {
	fail := func(format string, args ...any) (domain.ShotMeasurement, error) {
		return domain.ShotMeasurement{}, fmt.Errorf("%w: %s", application.ErrShotMeasureFailed, fmt.Sprintf(format, args...))
	}
	status, raw, err := c.send(ctx, http.MethodPost, "/internal/v1/projects/"+url.PathEscape(projectID)+"/animation/measure",
		map[string]string{"video_path": videoPath})
	if err != nil {
		// send words a lost call as a failure of the font list; keep only its cause.
		return fail("%s", strings.TrimPrefix(err.Error(), application.ErrRenderingFailed.Error()+": "))
	}
	if status != http.StatusOK {
		return fail("%v", refusal(status, raw))
	}
	var out domain.ShotMeasurement
	if err := json.Unmarshal(raw, &out); err != nil {
		return fail("câu trả lời không đọc được: %v", err)
	}
	if out.DurationSeconds < 0 || out.Width < 0 || out.Height < 0 || out.FPS < 0 {
		return fail("câu trả lời có số âm")
	}
	if out.BlackSegments == nil {
		out.BlackSegments = []domain.TimeSegment{}
	}
	if out.FreezeSegments == nil {
		out.FreezeSegments = []domain.TimeSegment{}
	}
	return out, nil
}

// CancelShotRender posts to
// POST /internal/v1/projects/{id}/animation/builds/{n}/cancel: rendering
// stops the shot render if it is being built, or drops it when its command
// comes. Any answer but 200 wraps application.ErrShotRenderStopFailed with
// rendering's status and reason.
func (c *Client) CancelShotRender(ctx context.Context, projectID string, buildNo int) error {
	path := "/internal/v1/projects/" + url.PathEscape(projectID) + "/animation/builds/" + strconv.Itoa(buildNo) + "/cancel"
	status, raw, err := c.send(ctx, http.MethodPost, path, nil)
	if err != nil {
		// send words a lost call as a failure of the font list; keep only its cause.
		return fmt.Errorf("%w: %s", application.ErrShotRenderStopFailed,
			strings.TrimPrefix(err.Error(), application.ErrRenderingFailed.Error()+": "))
	}
	if status != http.StatusOK {
		return fmt.Errorf("%w: %v", application.ErrShotRenderStopFailed, refusal(status, raw))
	}
	return nil
}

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
