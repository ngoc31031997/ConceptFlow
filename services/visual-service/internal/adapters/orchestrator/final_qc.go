package orchestrator

import (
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
	_ application.FinalQCMeasurePort  = (*Client)(nil)
	_ application.FinalQCSettingsPort = (*Client)(nil)
)

// RequestFinalQCMeasure posts measurement measureNo and its plan to
// POST /internal/v1/projects/{id}/final-qc-measure; anything but 202 is an error.
func (c *Client) RequestFinalQCMeasure(ctx context.Context, projectID string, measureNo int, plan domain.FinalQCMeasurePlan) error {
	body, err := json.Marshal(struct {
		MeasureNo int                       `json:"measure_no"`
		Plan      domain.FinalQCMeasurePlan `json:"plan"`
	}{measureNo, plan})
	if err != nil {
		return err
	}
	return c.postAccepted(ctx, "/internal/v1/projects/"+url.PathEscape(projectID)+"/final-qc-measure", body)
}

// platformSettingsBody is the part of GET /internal/v1/projects/{id} the
// platform spec of step 20 reads. The orchestrator encodes its domain.Project
// with no JSON tags, so the keys are the Go field names.
type platformSettingsBody struct {
	RenderQuality      *string `json:"RenderQuality"`
	VideoOutputMode    *string `json:"VideoOutputMode"`
	VideoFormatID      *string `json:"VideoFormatID"`
	VideoFormatVersion *int    `json:"VideoFormatVersion"`
}

// PlatformSettings reads the project's render quality, output mode and video
// format from GET /internal/v1/projects/{id}. A 404 saying "project not
// found" is application.ErrProjectNotFound; no answer, another status than
// 200, an unreadable body or a missing key wraps application.ErrOrchestratorFailed.
func (c *Client) PlatformSettings(ctx context.Context, projectID string) (domain.PlatformSettings, error) {
	path := "/internal/v1/projects/" + url.PathEscape(projectID)
	var body platformSettingsBody
	if err := c.getJSON(ctx, path, &body, true); err != nil {
		return domain.PlatformSettings{}, err
	}
	if body.RenderQuality == nil || body.VideoOutputMode == nil || body.VideoFormatID == nil || body.VideoFormatVersion == nil {
		return domain.PlatformSettings{}, fmt.Errorf("%w: GET %s thiếu RenderQuality, VideoOutputMode, VideoFormatID hoặc VideoFormatVersion",
			application.ErrOrchestratorFailed, path)
	}
	return domain.PlatformSettings{RenderQuality: *body.RenderQuality, VideoOutputMode: *body.VideoOutputMode,
		VideoFormatID: *body.VideoFormatID, VideoFormatVersion: *body.VideoFormatVersion}, nil
}

// VideoFormat reads a video format from GET /internal/v1/formats/{id}?version=
// (version 0 is the latest). Any failure, an unknown format included, wraps
// application.ErrOrchestratorFailed: the project points at a format the
// orchestrator should have.
func (c *Client) VideoFormat(ctx context.Context, formatID string, version int) (domain.VideoFormat, error) {
	path := "/internal/v1/formats/" + url.PathEscape(formatID) + "?version=" + strconv.Itoa(version)
	var f domain.VideoFormat
	if err := c.getJSON(ctx, path, &f, false); err != nil {
		return domain.VideoFormat{}, err
	}
	if f.ID == "" || f.Version < 1 {
		return domain.VideoFormat{}, fmt.Errorf("%w: GET %s trả định dạng thiếu id hoặc version", application.ErrOrchestratorFailed, path)
	}
	return f, nil
}

// getJSON reads path into out. With projectNotFound, a 404 naming an unknown
// project is application.ErrProjectNotFound; every other failure wraps
// application.ErrOrchestratorFailed.
func (c *Client) getJSON(ctx context.Context, path string, out any, projectNotFound bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: GET %s: %v", application.ErrOrchestratorFailed, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if projectNotFound && resp.StatusCode == http.StatusNotFound && isProjectNotFound(raw) {
			return application.ErrProjectNotFound
		}
		return fmt.Errorf("%w: GET %s trả %d: %s", application.ErrOrchestratorFailed, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: GET %s: %v", application.ErrOrchestratorFailed, path, err)
	}
	return nil
}
