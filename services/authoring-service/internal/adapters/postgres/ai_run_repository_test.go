package postgres

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"authoring/internal/application"
)

func TestAIRunRepository_ListsClosedRunsWithoutTheirContent(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := NewPool(ctx, url, 4)
	if err != nil {
		t.Fatal(err)
	}
	const p = "test-ai-run-list-closed"
	cleanup := NewPromptTemplateRepository(pool)
	t.Cleanup(func() { _ = cleanup.DeleteAuthoring(ctx, p) })
	repo := NewAIRunRepository(pool)

	create := func(path string, status application.AIRunStatus) application.AIRun {
		run, err := repo.CreateAIRun(ctx, application.AIRun{ProjectID: p, Label: "Viết beat", Channel: application.AIRunExtension,
			Status: application.AIRunWaiting, Method: "POST", Path: "/v1/projects/" + p + path, Body: `{"note":""}`, Prompt: "viết beat"})
		if err != nil {
			t.Fatal(err)
		}
		run.Status, run.Reply, run.Preview = status, "câu trả lời", json.RawMessage(`{"beats":[]}`)
		if err := repo.SaveAIRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		return run
	}
	applied := create("/beats/b1/redo", application.AIRunApplied)
	cancelled := create("/beats/b2/redo", application.AIRunCancelled)
	ready := create("/beats/b3/redo", application.AIRunReady)

	latest, err := repo.LatestAIRuns(ctx, p)
	if err != nil || len(latest) != 3 {
		t.Fatalf("the list holds the three runs: %+v %v", latest, err)
	}
	byID := map[string]application.AIRun{}
	for _, r := range latest {
		byID[r.ID] = r
	}
	for _, id := range []string{applied.ID, cancelled.ID} {
		r := byID[id]
		if r.Body != "" || r.Prompt != "" || r.Reply != "" || r.Preview != nil {
			t.Fatalf("a closed run is listed without its content: %+v", r)
		}
		if r.Status == "" || r.Channel != application.AIRunExtension || r.Path == "" || r.Label != "Viết beat" {
			t.Fatalf("a closed run is still listed with its status, channel, path and label: %+v", r)
		}
	}
	r := byID[ready.ID]
	if r.Body != `{"note":""}` || r.Prompt != "viết beat" || r.Reply != "câu trả lời" || len(r.Preview) == 0 {
		t.Fatalf("an open run is listed with all its content: %+v", r)
	}
	full, err := repo.AIRun(ctx, p, applied.ID)
	if err != nil || full.Prompt != "viết beat" || full.Reply != "câu trả lời" || len(full.Preview) == 0 {
		t.Fatalf("one closed run still reads back whole: %+v %v", full, err)
	}
}
