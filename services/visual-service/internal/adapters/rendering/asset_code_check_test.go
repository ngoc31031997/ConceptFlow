package rendering

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAssetCodeCheckReadsRenderingsAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/projects/p1/assets/code-check" {
			t.Errorf("path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"assets":[{"asset_id":"AST-A-001","status":"has_errors","parts":{"found":1,"required":2},"states":{"found":0,"required":0},"errors":["thiếu Part gear"]}]}`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, time.Second).AssetCodeCheck(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Status != "has_errors" || got[0].Parts.Required != 2 || got[0].Errors[0] != "thiếu Part gear" {
		t.Errorf("code check: %+v", got)
	}
}
