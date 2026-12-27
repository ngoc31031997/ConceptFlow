package rendering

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

func TestProductionCheckSendsAssetsAndReadsResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/projects/p1/assets/production-check" ||
			string(raw) != `{"assets":[{"asset_id":"AST-A-001","parts":["body"],"states":["idle"]}]}` {
			t.Errorf("request: %s %s %s", r.Method, r.URL.Path, raw)
		}
		_, _ = w.Write([]byte(`{"assets":[{"asset_id":"AST-A-001","found":true,"version":2,"asset_status":"approved","code_status":"ok","style_errors":[],"parts_missing":["body"],"states_missing":[]}]}`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, time.Second).ProductionCheck(context.Background(), "p1",
		[]domain.ProductionCheckRequest{{AssetID: "AST-A-001", Parts: []string{"body"}, States: []string{"idle"}}}, nil)
	if err != nil || len(got) != 1 || !got[0].Found || got[0].Version != 2 || got[0].PartsMissing[0] != "body" {
		t.Fatalf("results: %+v, %v", got, err)
	}
	if got[0].PairsMissing == nil {
		t.Errorf("an answer without pairs_missing reads as an empty list")
	}
}

func TestProductionCheckSendsDeclaredCellsAndReadsMissingOnes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if string(raw) != `{"assets":[{"asset_id":"AST-A-001","parts":[],"states":["idle","on"],"pairs":[{"view":"front","state":"idle"},{"view":"side","state":"on"}]}]}` {
			t.Errorf("request: %s", raw)
		}
		_, _ = w.Write([]byte(`{"assets":[{"asset_id":"AST-A-001","found":true,"version":1,"asset_status":"approved","code_status":"ok","style_errors":[],"parts_missing":[],"states_missing":[],"pairs_missing":[{"view":"side","state":"on"}]}]}`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, time.Second).ProductionCheck(context.Background(), "p1",
		[]domain.ProductionCheckRequest{{AssetID: "AST-A-001", Parts: []string{}, States: []string{"idle", "on"},
			Pairs: []domain.ViewStatePair{{View: "front", State: "idle"}, {View: "side", State: "on"}}}}, nil)
	if err != nil || len(got) != 1 || len(got[0].PairsMissing) != 1 || got[0].PairsMissing[0] != (domain.ViewStatePair{View: "side", State: "on"}) {
		t.Fatalf("results: %+v, %v", got, err)
	}
}

func TestSnapshotAssetsReadsFilesAndAssetChanged(t *testing.T) {
	conflict := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Version int `json:"version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/internal/v1/projects/p1/assets/snapshot" || body.Version != 2 {
			t.Errorf("request: %s v%d", r.URL.Path, body.Version)
		}
		if conflict {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"changed","code":"asset_changed","assets":[{"asset_id":"AST-A-001","expected":2,"actual":3}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"assets":[{"asset_id":"AST-A-001","file_path":"asset-production/v2/AST-A-001.tsx","preview_path":"asset-production/v2/AST-A-001.png"}]}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)
	items := []application.AssetSnapshotItem{{AssetID: "AST-A-001", Version: 2}}
	files, err := c.SnapshotAssets(context.Background(), "p1", 2, items)
	if err != nil || len(files) != 1 || files[0].FilePath != "asset-production/v2/AST-A-001.tsx" {
		t.Fatalf("files: %+v, %v", files, err)
	}
	conflict = true
	_, err = c.SnapshotAssets(context.Background(), "p1", 2, items)
	var changed *application.AssetChangedError
	if !errors.As(err, &changed) || !errors.Is(err, domain.ErrAssetChanged) || changed.Assets[0].Actual != 3 {
		t.Fatalf("409 asset_changed: want AssetChangedError, got %v", err)
	}
}

func TestAssetCodeReadsCodeAndVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/projects/p1/assets/AST-A-001" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
			return
		}
		_, _ = w.Write([]byte(`{"asset_id":"AST-A-001","version":4,"code":"<Part name=\"body\"/>","name":"A"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)
	got, err := c.AssetCode(context.Background(), "p1", "AST-A-001")
	if err != nil || got.Version != 4 || got.Code != `<Part name="body"/>` {
		t.Fatalf("code: %+v, %v", got, err)
	}
	var re *application.RenderingError
	if _, err := c.AssetCode(context.Background(), "p1", "AST-X"); !errors.As(err, &re) || re.Status != 404 {
		t.Fatalf("unknown asset: want 404 RenderingError, got %v", err)
	}
}

func TestProductionCheckSendsKitAndReadsOwnBackground(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if string(raw) != `{"assets":[{"asset_id":"AST-A-001","parts":[],"states":[]}],"kit":{"ink":"#101010"}}` {
			t.Errorf("request: %s", raw)
		}
		_, _ = w.Write([]byte(`{"assets":[{"asset_id":"AST-A-001","found":true,"version":1,"own_background":true,"coverage":0.93},{"asset_id":"AST-B-001","found":true,"version":1,"own_background":false,"coverage":null}]}`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, time.Second).ProductionCheck(context.Background(), "p1",
		[]domain.ProductionCheckRequest{{AssetID: "AST-A-001", Parts: []string{}, States: []string{}}}, json.RawMessage(`{"ink":"#101010"}`))
	if err != nil || len(got) != 2 || !got[0].OwnBackground || got[0].Coverage == nil || *got[0].Coverage != 0.93 || got[1].Coverage != nil {
		t.Fatalf("results: %+v, %v", got, err)
	}
}
