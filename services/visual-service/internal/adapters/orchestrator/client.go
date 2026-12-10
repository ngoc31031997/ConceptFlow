// Package orchestrator is visual-service's client of the orchestrator: it
// hands an animatic build of step 14, a shot render of step 16, a picture
// lock build of step 18, a mix of step 19, a final-video measurement of step
// 20 and a package export and publication of step 21 to it, and the
// orchestrator relays them to video-assembly, rendering and the publisher
// outside any saga (see ADR-0061, ADR-0063, ADR-0065, ADR-0066, ADR-0067,
// ADR-0068); it also reads the project's render settings for step 16, the
// project settings and video format the platform spec of step 20 is built
// from and the content language of step 21.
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

// Client implements application.AnimaticBuildPort, application.ShotRenderPort,
// application.EditBuildPort, application.SoundMixPort,
// application.ProjectSettingsPort, application.FinalQCMeasurePort,
// application.FinalQCSettingsPort and application.DeliveryOrchestratorPort.
type Client struct {
	baseURL string
	http    *http.Client
}

var (
	_ application.AnimaticBuildPort   = (*Client)(nil)
	_ application.ShotRenderPort      = (*Client)(nil)
	_ application.EditBuildPort       = (*Client)(nil)
	_ application.ProjectSettingsPort = (*Client)(nil)
	_ application.SoundMixPort        = (*Client)(nil)
)

// NewClient returns a client of the orchestrator at baseURL.
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{baseURL: strings.TrimSuffix(baseURL, "/"), http: &http.Client{Timeout: timeout}}
}

// RequestAnimatic posts build buildNo and its plan to
// POST /internal/v1/projects/{id}/animatic; anything but 202 is an error.
func (c *Client) RequestAnimatic(ctx context.Context, projectID string, buildNo int, plan domain.AnimaticPlan) error {
	return c.postBuild(ctx, "/internal/v1/projects/"+url.PathEscape(projectID)+"/animatic", buildNo, plan)
}

// RequestShotRender posts shot render buildNo and its render_shot payload to
// POST /internal/v1/projects/{id}/shot-render; anything but 202 is an error.
func (c *Client) RequestShotRender(ctx context.Context, projectID string, buildNo int, plan json.RawMessage) error {
	return c.postBuild(ctx, "/internal/v1/projects/"+url.PathEscape(projectID)+"/shot-render", buildNo, plan)
}

// RequestPictureLock posts picture lock build buildNo and its plan to
// POST /internal/v1/projects/{id}/picture-lock; anything but 202 is an error.
func (c *Client) RequestPictureLock(ctx context.Context, projectID string, buildNo int, plan domain.PictureLockPlan) error {
	return c.postBuild(ctx, "/internal/v1/projects/"+url.PathEscape(projectID)+"/picture-lock", buildNo, plan)
}

// RequestSoundMix posts mix mixNo and its plan to
// POST /internal/v1/projects/{id}/sound-mix; anything but 202 is an error.
func (c *Client) RequestSoundMix(ctx context.Context, projectID string, mixNo int, plan domain.SoundMixPlan) error {
	body, err := json.Marshal(struct {
		MixNo int                 `json:"mix_no"`
		Plan  domain.SoundMixPlan `json:"plan"`
	}{mixNo, plan})
	if err != nil {
		return err
	}
	return c.postAccepted(ctx, "/internal/v1/projects/"+url.PathEscape(projectID)+"/sound-mix", body)
}

// postBuild posts {build_no, plan} to path and wants 202.
func (c *Client) postBuild(ctx context.Context, path string, buildNo int, plan any) error {
	body, err := json.Marshal(struct {
		BuildNo int `json:"build_no"`
		Plan    any `json:"plan"`
	}{buildNo, plan})
	if err != nil {
		return err
	}
	return c.postAccepted(ctx, path, body)
}

// postAccepted posts the JSON body to path and wants 202.
func (c *Client) postAccepted(ctx context.Context, path string, body []byte) error {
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

// projectSettingsBody is the part of GET /internal/v1/projects/{id} step 16
// reads. The orchestrator encodes its domain.Project with no JSON tags, so the
// keys are the Go field names.
type projectSettingsBody struct {
	RenderQuality   *string `json:"RenderQuality"`
	VideoOutputMode *string `json:"VideoOutputMode"`
}

// ProjectSettings reads the project's render quality and output mode from
// GET /internal/v1/projects/{id}. A 404 saying "project not found" is
// application.ErrProjectNotFound. No answer, any other status than 200, an
// unreadable body or a missing key wraps application.ErrOrchestratorFailed.
func (c *Client) ProjectSettings(ctx context.Context, projectID string) (domain.ProjectSettings, error) {
	path := "/internal/v1/projects/" + url.PathEscape(projectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return domain.ProjectSettings{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return domain.ProjectSettings{}, fmt.Errorf("%w: GET %s: %v", application.ErrOrchestratorFailed, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if resp.StatusCode == http.StatusNotFound && isProjectNotFound(raw) {
			return domain.ProjectSettings{}, application.ErrProjectNotFound
		}
		return domain.ProjectSettings{}, fmt.Errorf("%w: GET %s trả %d: %s", application.ErrOrchestratorFailed, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var body projectSettingsBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return domain.ProjectSettings{}, fmt.Errorf("%w: GET %s: %v", application.ErrOrchestratorFailed, path, err)
	}
	if body.RenderQuality == nil || body.VideoOutputMode == nil {
		return domain.ProjectSettings{}, fmt.Errorf("%w: GET %s thiếu RenderQuality hoặc VideoOutputMode", application.ErrOrchestratorFailed, path)
	}
	return domain.ProjectSettings{RenderQuality: *body.RenderQuality, VideoOutputMode: *body.VideoOutputMode}, nil
}

// isProjectNotFound reports whether a refusal body is the orchestrator's
// unknown-project error, which tells it apart from a 404 of a wrong address.
func isProjectNotFound(raw []byte) bool {
	var body struct {
		Error string `json:"error"`
	}
	return json.Unmarshal(raw, &body) == nil && body.Error == "project not found"
}
