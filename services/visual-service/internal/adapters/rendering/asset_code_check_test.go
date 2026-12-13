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

func TestAssetCodeCheckReadsMissingCellsAndLayers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"assets":[{"asset_id":"AST-A-001","status":"ok","parts":{"found":1,"required":1},"states":{"found":2,"required":2},"pairs":{"found":3,"required":4},"pairs_missing":[{"view":"side","state":"open"}],"layers_missing":["far"],"errors":[]},{"asset_id":"AST-B-002","status":"ok","parts":{"found":0,"required":0},"states":{"found":0,"required":0},"errors":[]}]}`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, time.Second).AssetCodeCheck(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	a := got[0]
	if a.Pairs.Found != 3 || a.Pairs.Required != 4 || len(a.PairsMissing) != 1 || a.PairsMissing[0].View != "side" || a.PairsMissing[0].State != "open" || len(a.LayersMissing) != 1 || a.LayersMissing[0] != "far" {
		t.Errorf("cells and layers of the code check were not read: %+v", a)
	}
	if got[1].PairsMissing == nil || got[1].LayersMissing == nil {
		t.Errorf("an answer without missing cells or layers must read as empty lists: %+v", got[1])
	}
}
