package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"visual/internal/application"
	"visual/internal/domain"
)

var _ application.DeliveryOrchestratorPort = (*Client)(nil)

// contentLanguageBody is the part of GET /internal/v1/projects/{id} step 21
// reads; the orchestrator encodes its domain.Project with no JSON tags, so
// the key is the Go field name.
type contentLanguageBody struct {
	ContentLanguage *string `json:"ContentLanguage"`
}

// ContentLanguage reads the project's content language from
// GET /internal/v1/projects/{id}. An unknown project is
// application.ErrProjectNotFound; any other failure or a missing key wraps
// application.ErrOrchestratorFailed.
func (c *Client) ContentLanguage(ctx context.Context, projectID string) (string, error) {
	path := "/internal/v1/projects/" + url.PathEscape(projectID)
	var body contentLanguageBody
	if err := c.getJSON(ctx, path, &body, true); err != nil {
		return "", err
	}
	if body.ContentLanguage == nil {
		return "", fmt.Errorf("%w: GET %s thiếu ContentLanguage", application.ErrOrchestratorFailed, path)
	}
	return *body.ContentLanguage, nil
}

// RequestDeliveryExport posts export exportNo and its plan to
// POST /internal/v1/projects/{id}/delivery-export; anything but 202 is an error.
func (c *Client) RequestDeliveryExport(ctx context.Context, projectID string, exportNo int, plan domain.DeliveryExportPlan) error {
	body, err := json.Marshal(struct {
		ExportNo int                       `json:"export_no"`
		Plan     domain.DeliveryExportPlan `json:"plan"`
	}{exportNo, plan})
	if err != nil {
		return err
	}
	return c.postAccepted(ctx, "/internal/v1/projects/"+url.PathEscape(projectID)+"/delivery-export", body)
}

// RequestDeliveryPublish posts publication p to
// POST /internal/v1/projects/{id}/delivery-publish; anything but 202 is an error.
func (c *Client) RequestDeliveryPublish(ctx context.Context, projectID string, p domain.DeliveryPublication) error {
	body, err := json.Marshal(struct {
		PublishNo       int     `json:"publish_no"`
		ManifestVersion int     `json:"manifest_version"`
		OutputID        string  `json:"output_id"`
		ChannelID       string  `json:"channel_id"`
		Visibility      string  `json:"visibility"`
		PublishAt       *string `json:"publish_at"`
	}{p.PublishNo, p.ManifestVersion, p.OutputID, p.ChannelID, p.Visibility, p.PublishAt})
	if err != nil {
		return err
	}
	return c.postAccepted(ctx, "/internal/v1/projects/"+url.PathEscape(projectID)+"/delivery-publish", body)
}
