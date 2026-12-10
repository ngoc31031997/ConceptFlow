// Package visual is the orchestrator's client for visual-service, which owns
// the visual pre-production steps. Over its internal HTTP API the orchestrator
// reads the drawing kit a render uses, removes a deleted project's data and
// hands back the outcomes of animatic, shot and picture lock builds and of
// sound mixes.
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
	"time"

	"orchestrator/internal/application"
	"orchestrator/internal/domain"
)

// Client implements application.VisualCleanupPort, application.KitPort and
// application.AnimaticVisualPort, application.ShotRenderVisualPort,
// application.PictureLockVisualPort, application.SoundMixVisualPort and
// application.FinalQCMeasureVisualPort, application.DeliveryExportVisualPort and
// application.DeliveryPublishVisualPort.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient returns a client for visual-service at baseURL.
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: timeout}}
}

// DeleteVisual removes a deleted project's visual pre-production data. A
// project visual-service never saw is not an error there.
func (c *Client) DeleteVisual(ctx context.Context, projectID string) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("visual-service DELETE %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("visual-service DELETE %s: status %d: %s", path, resp.StatusCode, msg)
	}
	return nil
}

// ProjectKit is the drawing kit of the reference style the project picked at
// step 8. visual-service answers 404 when no style is picked and 409 when the
// style has no kit; those map to domain.ErrNoReferenceStyle and
// domain.ErrReferenceStyleHasNoKit.
func (c *Client) ProjectKit(ctx context.Context, projectID string) (map[string]interface{}, error) {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/kit"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("visual-service GET %s: %w", path, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, domain.ErrNoReferenceStyle
	case http.StatusConflict:
		return nil, domain.ErrReferenceStyleHasNoKit
	default:
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("visual-service GET %s: status %d: %s", path, resp.StatusCode, msg)
	}
	var body struct {
		RefID string                 `json:"ref_id"`
		Kit   map[string]interface{} `json:"kit"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("visual-service GET %s: decode: %w", path, err)
	}
	if len(body.Kit) == 0 {
		return nil, domain.ErrReferenceStyleHasNoKit
	}
	return body.Kit, nil
}

// SaveAnimaticResult hands the outcome of animatic build buildNo to
// visual-service. A 409 means the build already has its outcome (a
// redelivered answer) and a 404 that visual-service has no such build (the
// project was deleted); neither has anything left to record, and retrying
// would never succeed, so both return nil.
func (c *Client) SaveAnimaticResult(ctx context.Context, projectID string, buildNo int, result application.AnimaticResult) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/animatic/builds/" + strconv.Itoa(buildNo) + "/result"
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
	if resp.StatusCode/100 == 2 || resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("visual-service POST %s: status %d: %s", path, resp.StatusCode, msg)
}

// SaveShotRenderResult hands the outcome of shot build buildNo to
// visual-service. A 409 means the build already has its outcome and a 404
// that visual-service has no such build; neither has anything left to record,
// and retrying would never succeed, so both return nil.
func (c *Client) SaveShotRenderResult(ctx context.Context, projectID string, buildNo int, result application.ShotRenderResult) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/animation/builds/" + strconv.Itoa(buildNo) + "/result"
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
	if resp.StatusCode/100 == 2 || resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("visual-service POST %s: status %d: %s", path, resp.StatusCode, msg)
}

// editBuildFinishedCode is visual-service's refusal of an outcome for a build
// that already has one or was cancelled.
const editBuildFinishedCode = "build_finished"

// SavePictureLockResult hands the outcome of picture lock build buildNo to
// visual-service. A 409 build_finished means the build already has its outcome
// or was cancelled and a 404 that visual-service has no such build; retrying
// would never succeed, so both return nil. Any other refusal is an error.
func (c *Client) SavePictureLockResult(ctx context.Context, projectID string, buildNo int, result application.PictureLockResult) error {
	path := "/internal/v1/visual/" + url.PathEscape(projectID) + "/edit/builds/" + strconv.Itoa(buildNo) + "/result"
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
	if resp.StatusCode == http.StatusConflict && json.Unmarshal(msg, &refusal) == nil && refusal.Code == editBuildFinishedCode {
		return nil
	}
	return fmt.Errorf("visual-service POST %s: status %d: %s", path, resp.StatusCode, msg)
}
