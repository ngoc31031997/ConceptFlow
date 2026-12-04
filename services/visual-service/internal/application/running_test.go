package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"visual/internal/domain"
)

func TestRunRegistry_ABusyPartNamesTheCommandHoldingIt(t *testing.T) {
	reg := NewRunRegistry(time.Second)
	sb := reg.Scope(RunScopeStoryboard)
	_, finish := sb.start(WithRunID(context.Background(), "run-1"), "p1", "A-001")
	defer finish()

	err := sb.busy("p1", "A-002", "A-001")
	var busy *domain.UnitRunningError
	if !errors.As(err, &busy) || !errors.Is(err, domain.ErrUnitRunning) {
		t.Fatalf("a held part answers a UnitRunningError, got %v", err)
	}
	if busy.Scope != RunScopeStoryboard || busy.Key != "A-001" || busy.RunID != "run-1" || busy.StartedAt.IsZero() {
		t.Errorf("the error names the holder: %+v", busy)
	}
	if reg.Scope(RunScopeConcept).busy("p1", "A-001") != nil || sb.busy("p2", "A-001") != nil {
		t.Error("another desk or another video does not see the part as held")
	}
}

func TestRunRegistry_FinishFreesThePartsOnceAndEndsTheContext(t *testing.T) {
	reg := NewRunRegistry(time.Second)
	sb := reg.Scope(RunScopeStoryboard)
	ctx, finish := sb.start(context.Background(), "p1", "A-001", "A-002")
	sb.done("p1", "A-001")
	if sb.has("p1", "A-001") || !sb.has("p1", "A-002") {
		t.Fatal("done frees one part while the command keeps the others")
	}
	finish()
	finish()
	if sb.has("p1", "A-002") || len(reg.List("p1")) != 0 || ctx.Err() == nil {
		t.Fatal("finish frees every part, may run twice and ends the command's context")
	}
}

func TestRunRegistry_CancellingAPartStopsItsCommandAndWaitsForIt(t *testing.T) {
	reg := NewRunRegistry(time.Second)
	sb := reg.Scope(RunScopePlan)
	ctx, finish := sb.start(context.Background(), "p1", "b1")
	go func() {
		<-ctx.Done()
		finish()
	}()
	stopped, err := reg.CancelKey("p1", RunScopePlan, "b1")
	if err != nil || !stopped {
		t.Fatalf("the command stops and lets go: %v %v", stopped, err)
	}
	if sb.has("p1", "b1") {
		t.Error("the part is free once the cancel answers")
	}
	if _, err := reg.CancelKey("p1", RunScopePlan, "b1"); !errors.Is(err, ErrNotRunning) {
		t.Errorf("a free part has nothing to cancel, got %v", err)
	}
}

func TestRunRegistry_ACommandThatDoesNotStopKeepsItsPartAndIsReported(t *testing.T) {
	reg := NewRunRegistry(20 * time.Millisecond)
	sb := reg.Scope(RunScopeSequence)
	_, finish := sb.start(context.Background(), "p1", "motifs")
	defer finish()
	stopped, err := reg.CancelKey("p1", RunScopeSequence, "motifs")
	if err != nil || stopped {
		t.Fatalf("a command that ignores the cancel is reported as not stopped: %v %v", stopped, err)
	}
	if !sb.has("p1", "motifs") {
		t.Error("the part stays held while its command still runs")
	}
}

func TestRunRegistry_CancellingARunStopsEveryCommandOfIt(t *testing.T) {
	reg := NewRunRegistry(time.Second)
	runCtx := WithRunID(context.Background(), "run-7")
	for _, scope := range []string{RunScopeConcept, RunScopeStoryboard} {
		ctx, finish := reg.Scope(scope).start(runCtx, "p1", "k")
		go func() {
			<-ctx.Done()
			finish()
		}()
	}
	_, keep := reg.Scope(RunScopePlan).start(context.Background(), "p1", "other")
	defer keep()
	found, stopped := reg.CancelRun("run-7")
	if !found || !stopped {
		t.Fatalf("both commands of the run stop: %v %v", found, stopped)
	}
	if got := reg.List("p1"); len(got) != 1 || got[0].Key != "other" {
		t.Errorf("only the run's commands are stopped: %+v", got)
	}
	if found, _ := reg.CancelRun("run-unknown"); found {
		t.Error("a run with nothing running finds nothing")
	}
}
