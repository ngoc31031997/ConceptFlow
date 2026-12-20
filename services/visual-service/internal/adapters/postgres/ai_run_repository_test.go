package postgres

import (
	"context"
	"encoding/json"
	"testing"

	"visual/internal/application"
)

func TestAIRunRepository_KeepsTheStructuredErrorOfAnUnreadableRun(t *testing.T) {
	data := openTestPool(t)
	repo := NewAIRunRepository(data.pool)
	ctx := context.Background()
	const p = "test-ai-run-error-detail"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	run, err := repo.CreateAIRun(ctx, application.AIRun{ProjectID: p, Channel: application.AIRunAPI, Status: application.AIRunRunning,
		Method: "POST", Path: "/v1/projects/" + p + "/storyboard/assets/AST-A-001/draw", Body: "{}", Prompt: "vẽ"})
	if err != nil {
		t.Fatal(err)
	}
	if run.ErrorDetail != nil {
		t.Fatalf("a new run has no error detail: %s", run.ErrorDetail)
	}
	detail := json.RawMessage(`{"kind":"syntax","message":"Thiếu dấu đóng thẻ <g>.","line":12,"snippet":"12: > <g>"}`)
	run.Status, run.Reply, run.Error, run.ErrorDetail = application.AIRunUnreadable, "reply", "Thiếu dấu đóng thẻ <g>.", detail
	if err := repo.SaveAIRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	got, err := repo.AIRun(ctx, p, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Kind string `json:"kind"`
		Line int    `json:"line"`
	}
	if err := json.Unmarshal(got.ErrorDetail, &d); err != nil || d.Kind != "syntax" || d.Line != 12 || got.Status != application.AIRunUnreadable {
		t.Fatalf("the stored detail reads back: %s %v", got.ErrorDetail, err)
	}
	got.Status, got.ErrorDetail = application.AIRunReady, nil
	if err := repo.SaveAIRun(ctx, got); err != nil {
		t.Fatal(err)
	}
	latest, err := repo.LatestAIRuns(ctx, p)
	if err != nil || len(latest) != 1 || latest[0].ErrorDetail != nil {
		t.Fatalf("a cleared detail is NULL again: %+v %v", latest, err)
	}
}

func TestAIRunRepository_ListsClosedRunsWithoutTheirContent(t *testing.T) {
	data := openTestPool(t)
	repo := NewAIRunRepository(data.pool)
	ctx := context.Background()
	const p = "test-ai-run-list-closed"
	t.Cleanup(func() { _ = data.DeleteProjectData(ctx, p) })

	create := func(path string, status application.AIRunStatus) application.AIRun {
		run, err := repo.CreateAIRun(ctx, application.AIRun{ProjectID: p, Label: "Viết shot", Channel: application.AIRunExtension,
			Status: application.AIRunWaiting, Method: "POST", Path: "/v1/projects/" + p + path, Body: `{"note":""}`, Prompt: "viết shot"})
		if err != nil {
			t.Fatal(err)
		}
		run.Status, run.Reply, run.Preview = status, "câu trả lời", json.RawMessage(`{"png_base64":"AAAA"}`)
		if err := repo.SaveAIRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		return run
	}
	applied := create("/storyboard/units/VP-001/shots", application.AIRunApplied)
	cancelled := create("/storyboard/units/VP-002/shots", application.AIRunCancelled)
	ready := create("/storyboard/units/VP-003/shots", application.AIRunReady)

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
		if r.Body != "" || r.Prompt != "" || r.Reply != "" || r.Preview != nil || r.ErrorDetail != nil {
			t.Fatalf("a closed run is listed without its content: %+v", r)
		}
		if r.Status == "" || r.Channel != application.AIRunExtension || r.Path == "" || r.Label != "Viết shot" {
			t.Fatalf("a closed run is still listed with its status, channel, path and label: %+v", r)
		}
	}
	r := byID[ready.ID]
	if r.Body != `{"note":""}` || r.Prompt != "viết shot" || r.Reply != "câu trả lời" || len(r.Preview) == 0 {
		t.Fatalf("an open run is listed with all its content: %+v", r)
	}
	full, err := repo.AIRun(ctx, p, applied.ID)
	if err != nil || full.Prompt != "viết shot" || full.Reply != "câu trả lời" || len(full.Preview) == 0 {
		t.Fatalf("one closed run still reads back whole: %+v %v", full, err)
	}
}
