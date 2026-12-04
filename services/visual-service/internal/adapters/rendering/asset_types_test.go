package rendering

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"visual/internal/application"
)

func serveCatalog(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/asset-types" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, time.Second)
}

func TestAssetTypes_ReadsGroupsAndTypes(t *testing.T) {
	c := serveCatalog(t, 200, `{"groups":[{"group_id":"prop","label":"Đạo cụ"}],"types":[{"type_id":"device","group_id":"prop","kind":"prop","label":"Máy","needs_articulation":true,"needs_states":true,"layer_hints":"nắp"}]}`)
	cat, err := c.AssetTypes(context.Background())
	if err != nil || len(cat.Groups) != 1 || len(cat.Types) != 1 {
		t.Fatalf("%+v %v", cat, err)
	}
	if got, ok := cat.Type("device"); !ok || got.Kind != "prop" || !got.NeedsArticulation || !got.NeedsStates || got.LayerHints != "nắp" {
		t.Errorf("type fields are read: %+v", got)
	}
}

func TestAssetTypes_ErrorsNameRendering(t *testing.T) {
	for name, c := range map[string]*Client{
		"empty catalog": serveCatalog(t, 200, `{"groups":[],"types":[]}`),
		"bad json":      serveCatalog(t, 200, `nope`),
	} {
		if _, err := c.AssetTypes(context.Background()); !errors.Is(err, application.ErrRenderingFailed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var re *application.RenderingError
	if _, err := serveCatalog(t, 500, `{"error":"boom"}`).AssetTypes(context.Background()); !errors.As(err, &re) || re.Status != 500 {
		t.Errorf("a refusal carries its status: %v", err)
	}
}
