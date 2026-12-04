package application

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"visual/internal/domain"
)

// Desk scopes of the running register: each desk names its parts inside its own scope.
const (
	RunScopeConcept    = "concept"
	RunScopePlan       = "plan"
	RunScopeSequence   = "sequence"
	RunScopeStoryboard = "storyboard"
)

// DefaultRunCancelWait bounds how long a cancel waits for the stopped command
// to let go of its parts.
const DefaultRunCancelWait = 10 * time.Second

// ErrNotRunning: no command holds the part named in a cancel.
var ErrNotRunning = errors.New("không có lượt AI nào đang chạy phần này")

// RunningWork is one part an AI command holds now.
type RunningWork struct {
	Scope     string    `json:"scope"`
	Key       string    `json:"key"`
	RunID     string    `json:"run_id"`
	StartedAt time.Time `json:"started_at"`
}

type runSlot struct {
	scope, key string
}

// runCommand is one start: the parts it took share its context and its end.
type runCommand struct {
	runID     string
	startedAt time.Time
	cancel    context.CancelFunc
	done      chan struct{}
}

// RunRegistry holds the parts the AI commands of the whole service are
// writing now, per video, with a way to stop each command. It lives in the
// process (ADR-0047): a restart frees every part. See ADR-0058.
type RunRegistry struct {
	mu   sync.Mutex
	m    map[string]map[runSlot]*runCommand
	wait time.Duration
	now  func() time.Time
}

// NewRunRegistry builds an empty register; wait bounds how long a cancel waits
// for the command to stop (DefaultRunCancelWait when not positive).
func NewRunRegistry(wait time.Duration) *RunRegistry {
	if wait <= 0 {
		wait = DefaultRunCancelWait
	}
	return &RunRegistry{m: map[string]map[runSlot]*runCommand{}, wait: wait, now: time.Now}
}

// List returns the parts of the video held now, oldest first.
func (r *RunRegistry) List(projectID string) []RunningWork {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []RunningWork{}
	for slot, c := range r.m[projectID] {
		out = append(out, RunningWork{Scope: slot.scope, Key: slot.key, RunID: c.runID, StartedAt: c.startedAt})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		return out[i].Scope+"/"+out[i].Key < out[j].Scope+"/"+out[j].Key
	})
	return out
}

// CancelKey stops the command holding the part and waits for it to let go.
// It answers whether the command stopped within the wait; ErrNotRunning when
// no command holds the part.
func (r *RunRegistry) CancelKey(projectID, scope, key string) (bool, error) {
	r.mu.Lock()
	c, ok := r.m[projectID][runSlot{scope, key}]
	r.mu.Unlock()
	if !ok {
		return false, ErrNotRunning
	}
	return r.stop([]*runCommand{c}), nil
}

// CancelRun stops every command of the AI run and waits for them to let go.
// It answers whether any command was found and whether all stopped in time.
func (r *RunRegistry) CancelRun(runID string) (found, stopped bool) {
	if runID == "" {
		return false, true
	}
	r.mu.Lock()
	seen := map[*runCommand]bool{}
	var cmds []*runCommand
	for _, slots := range r.m {
		for _, c := range slots {
			if c.runID == runID && !seen[c] {
				seen[c] = true
				cmds = append(cmds, c)
			}
		}
	}
	r.mu.Unlock()
	if len(cmds) == 0 {
		return false, true
	}
	return true, r.stop(cmds)
}

func (r *RunRegistry) stop(cmds []*runCommand) bool {
	for _, c := range cmds {
		c.cancel()
	}
	timer := time.NewTimer(r.wait)
	defer timer.Stop()
	for _, c := range cmds {
		select {
		case <-c.done:
		case <-timer.C:
			return false
		}
	}
	return true
}

// Scope returns the view of the register one desk uses.
func (r *RunRegistry) Scope(scope string) *runningSet {
	return &runningSet{reg: r, scope: scope}
}

// runningSet is one desk's view of the register.
type runningSet struct {
	reg   *RunRegistry
	scope string
}

// has reports whether a command holds the part.
func (s *runningSet) has(projectID, key string) bool {
	s.reg.mu.Lock()
	defer s.reg.mu.Unlock()
	_, ok := s.reg.m[projectID][runSlot{s.scope, key}]
	return ok
}

// busy returns a *domain.UnitRunningError naming the command that holds the
// first of keys already held, or nil when none is.
func (s *runningSet) busy(projectID string, keys ...string) error {
	s.reg.mu.Lock()
	defer s.reg.mu.Unlock()
	for _, k := range keys {
		if c, ok := s.reg.m[projectID][runSlot{s.scope, k}]; ok {
			return &domain.UnitRunningError{Scope: s.scope, Key: k, RunID: c.runID, StartedAt: c.startedAt}
		}
	}
	return nil
}

// start takes keys for one command. The command runs under the returned
// context, which a cancel of any of its keys or of its AI run stops. finish
// frees the keys still held; it may be called more than once.
func (s *runningSet) start(ctx context.Context, projectID string, keys ...string) (context.Context, func()) {
	runCtx, cancel := context.WithCancel(ctx)
	c := &runCommand{runID: runIDFrom(ctx), startedAt: s.reg.now(), cancel: cancel, done: make(chan struct{})}
	s.reg.mu.Lock()
	if s.reg.m[projectID] == nil {
		s.reg.m[projectID] = map[runSlot]*runCommand{}
	}
	for _, k := range keys {
		s.reg.m[projectID][runSlot{s.scope, k}] = c
	}
	s.reg.mu.Unlock()
	var once sync.Once
	return runCtx, func() {
		once.Do(func() {
			s.reg.mu.Lock()
			for _, k := range keys {
				if s.reg.m[projectID][runSlot{s.scope, k}] == c {
					delete(s.reg.m[projectID], runSlot{s.scope, k})
				}
			}
			if len(s.reg.m[projectID]) == 0 {
				delete(s.reg.m, projectID)
			}
			s.reg.mu.Unlock()
			cancel()
			close(c.done)
		})
	}
}

// done frees one key of a command that keeps running for its other keys.
func (s *runningSet) done(projectID, key string) {
	s.reg.mu.Lock()
	defer s.reg.mu.Unlock()
	delete(s.reg.m[projectID], runSlot{s.scope, key})
}

type runIDKey struct{}

// WithRunID marks ctx as belonging to the AI run id, so the parts a command
// takes under it can be stopped by cancelling the run.
func WithRunID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, runIDKey{}, id)
}

func runIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(runIDKey{}).(string)
	return id
}
