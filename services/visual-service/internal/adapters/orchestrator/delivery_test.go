package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"visual/internal/application"
	"visual/internal/domain"
)

func TestDeliveryClientReadsLanguageAndPostsCommands(t *testing.T) {
	bodies := map[string]map[string]any{}
	lang := `{"ContentLanguage":"vi","RenderQuality":"1080p60"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, lang)
			return
		}
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies[r.URL.Path] = b
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, 5*time.Second)
	ctx := context.Background()

	if got, err := c.ContentLanguage(ctx, "p1"); err != nil || got != "vi" {
		t.Fatalf("language %q %v", got, err)
	}
	lang = `{"RenderQuality":"1080p60"}`
	if _, err := c.ContentLanguage(ctx, "p1"); !errors.Is(err, application.ErrOrchestratorFailed) {
		t.Errorf("missing ContentLanguage: %v", err)
	}

	plan := domain.DeliveryExportPlan{Output: domain.DeliveryExportOutput{Dir: "/shared/p1/delivery/v1/e3", Zip: true}}
	if err := c.RequestDeliveryExport(ctx, "p1", 3, plan); err != nil {
		t.Fatal(err)
	}
	b := bodies["/internal/v1/projects/p1/delivery-export"]
	if b["export_no"] != float64(3) || b["plan"].(map[string]any)["output"].(map[string]any)["dir"] != "/shared/p1/delivery/v1/e3" {
		t.Errorf("export body %v", b)
	}
	if err := c.RequestDeliveryPublish(ctx, "p1", domain.DeliveryPublication{PublishNo: 1, ManifestVersion: 2, OutputID: "youtube", Visibility: "public"}); err != nil {
		t.Fatal(err)
	}
	b = bodies["/internal/v1/projects/p1/delivery-publish"]
	if b["publish_no"] != float64(1) || b["manifest_version"] != float64(2) || b["output_id"] != "youtube" || b["visibility"] != "public" ||
		b["channel_id"] != "" || b["publish_at"] != nil {
		t.Errorf("publish body %v", b)
	}
}
