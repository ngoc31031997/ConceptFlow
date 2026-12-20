package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// AIRunChannel is where a run's reply comes from.
type AIRunChannel string

const (
	// AIRunAPI asks the system's model in the background.
	AIRunAPI AIRunChannel = "api"
	// AIRunExtension waits for the AI Bridge extension to post the reply.
	AIRunExtension AIRunChannel = "extension"
	// AIRunManual waits for the Creator to paste the reply.
	AIRunManual AIRunChannel = "manual"
)

// AIRunStatus is where a run stands.
type AIRunStatus string

const (
	// AIRunWaiting has its prompt and waits for a reply from the extension or a paste.
	AIRunWaiting AIRunStatus = "waiting"
	// AIRunRunning is asking the system's model.
	AIRunRunning AIRunStatus = "running"
	// AIRunReady has a reply that was read and checked; Preview is what applying stores.
	AIRunReady AIRunStatus = "ready"
	// AIRunUnreadable has a reply the step could not use; Error says why.
	AIRunUnreadable AIRunStatus = "unreadable"
	// AIRunFailed got no reply; Error says why.
	AIRunFailed AIRunStatus = "failed"
	// AIRunApplied had its reply stored by the step.
	AIRunApplied AIRunStatus = "applied"
	// AIRunCancelled was dropped by the Creator or replaced by a newer run of the same request.
	AIRunCancelled AIRunStatus = "cancelled"
)

// AIRunInterrupted is the error of a run that was asking the model when the
// service stopped.
const AIRunInterrupted = "service khởi động lại khi đang chờ AI; chạy lại lượt này."

var (
	// ErrUnknownAIRun is a run id the video does not have.
	ErrUnknownAIRun = errors.New("không có lượt chạy AI này")
	// ErrAIRunState is an action the run's status does not allow.
	ErrAIRunState = errors.New("lượt chạy AI không ở trạng thái cho phép việc này")
	// ErrBadAIRun is a run request with an unknown channel or a request this service does not run.
	ErrBadAIRun = errors.New("yêu cầu chạy AI không hợp lệ")
)

// AIRunRequest is the step's own AI request a run replays: the route and body
// the page would send to run the step's AI turn.
type AIRunRequest struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Body   string `json:"body"`
}

// AIRun is one AI turn of a step run with a preview (ADR-0052): the step's own
// request is replayed to build the prompt, to read a reply without storing it
// (Preview), and, when the Creator applies it, to store it. ErrorDetail is the
// structured error an unreadable run's step answered with (an asset drawing's
// {kind, message, line, snippet}), and null otherwise.
type AIRun struct {
	ID          string          `json:"id"`
	ProjectID   string          `json:"project_id"`
	Label       string          `json:"label"`
	Channel     AIRunChannel    `json:"channel"`
	Status      AIRunStatus     `json:"status"`
	Method      string          `json:"method"`
	Path        string          `json:"path"`
	Body        string          `json:"body"`
	Prompt      string          `json:"prompt"`
	Reply       string          `json:"reply"`
	Preview     json.RawMessage `json:"preview"`
	Error       string          `json:"error"`
	ErrorDetail json.RawMessage `json:"error_detail"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func (r AIRun) request() AIRunRequest {
	return AIRunRequest{Method: r.Method, Path: r.Path, Body: r.Body}
}

// open reports whether the run still waits for something: a reply or an apply.
func (r AIRun) open() bool {
	switch r.Status {
	case AIRunWaiting, AIRunRunning, AIRunReady, AIRunUnreadable, AIRunFailed:
		return true
	}
	return false
}

// AIRunStorePort keeps the runs.
type AIRunStorePort interface {
	// CreateAIRun stores a new run and returns it with its id and times.
	CreateAIRun(ctx context.Context, run AIRun) (AIRun, error)
	// AIRun returns one run of the video, or ErrUnknownAIRun.
	AIRun(ctx context.Context, projectID, id string) (AIRun, error)
	// SaveAIRun writes the run's status, reply, preview and error.
	SaveAIRun(ctx context.Context, run AIRun) error
	// LatestAIRuns returns the newest run of every request path of the video; a
	// closed run (applied or cancelled) comes without its body, prompt, reply,
	// preview and error detail.
	LatestAIRuns(ctx context.Context, projectID string) ([]AIRun, error)
}

// AIRunReplayer serves a step's request inside the service under ctx, which
// carries the external-AI mode, and returns the status and body it answered.
type AIRunReplayer interface {
	Replay(ctx context.Context, req AIRunRequest) (int, []byte)
}

// AIRunHTTPError is a refusal of the replayed step request, kept with its
// status so the caller answers with it. Detail is the refusal's structured
// "detail" object, nil when it has none.
type AIRunHTTPError struct {
	Status  int
	Message string
	Body    json.RawMessage
	Detail  json.RawMessage
}

func (e *AIRunHTTPError) Error() string { return e.Message }

// AIRuns runs the single-prompt AI turns of the steps this service owns with a
// preview: the reply comes from the system's model, the extension or a paste,
// is read and checked by the step's own flow (stopForPreview), and is stored
// only on Apply.
type AIRuns struct {
	replay AIRunReplayer
	store  AIRunStorePort
	// background starts the call to the system's model; tests run it inline.
	background func(func())
	// running is the service's register of parts held by AI commands.
	running *RunRegistry
	mu      sync.Mutex
	// inflight stops the background model call of each API run under way.
	inflight map[string]context.CancelFunc
}

// NewAIRuns wires the runs over the replayer and the store.
func NewAIRuns(replay AIRunReplayer, store AIRunStorePort) *AIRuns {
	return &AIRuns{replay: replay, store: store, background: func(f func()) { go f() },
		running: NewRunRegistry(0), inflight: map[string]context.CancelFunc{}}
}

// WithRunRegistry makes Cancel stop the commands a run holds in the service's
// shared register. See ADR-0058.
func (s *AIRuns) WithRunRegistry(reg *RunRegistry) *AIRuns {
	s.running = reg
	return s
}

// WithInlineCalls makes the model call of an API run inside Start; for tests.
func (s *AIRuns) WithInlineCalls() *AIRuns {
	s.background = func(f func()) { f() }
	return s
}

// call replays the run's request under ctx and returns the step's refusal, if any.
func (s *AIRuns) call(ctx context.Context, req AIRunRequest) error {
	status, body := s.replay.Replay(ctx, req)
	if status >= 200 && status < 300 {
		return nil
	}
	return refusal(status, body)
}

// refusal reads the step's error answer: its "error" message and, when the
// step sent one, its "detail" object. A body that is not that JSON keeps the
// status text as the message.
func refusal(status int, body []byte) *AIRunHTTPError {
	var e struct {
		Error  string          `json:"error"`
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(body, &e) != nil {
		e.Error, e.Detail = "", nil
	}
	if strings.TrimSpace(e.Error) == "" {
		e.Error = http.StatusText(status)
	}
	refused := &AIRunHTTPError{Status: status, Message: e.Error, Body: body}
	if d := bytes.TrimSpace(e.Detail); len(d) > 0 && d[0] == '{' {
		refused.Detail = d
	}
	return refused
}

// errorDetail is the structured detail of a step's refusal err, nil when it has none.
func errorDetail(err error) json.RawMessage {
	var refused *AIRunHTTPError
	if errors.As(err, &refused) {
		return refused.Detail
	}
	return nil
}

func validRequest(projectID string, req AIRunRequest, channel AIRunChannel) error {
	switch channel {
	case AIRunAPI, AIRunExtension, AIRunManual:
	default:
		return fmt.Errorf("%w: kênh %q", ErrBadAIRun, channel)
	}
	if req.Method != http.MethodPost && req.Method != http.MethodPut {
		return fmt.Errorf("%w: method %q", ErrBadAIRun, req.Method)
	}
	prefix := "/v1/projects/" + projectID + "/"
	if !strings.HasPrefix(req.Path, prefix) || strings.Contains(req.Path, "/ai-runs") || strings.ContainsAny(req.Path, "?#") {
		return fmt.Errorf("%w: đường dẫn %q không thuộc dự án này", ErrBadAIRun, req.Path)
	}
	if req.Body != "" && !json.Valid([]byte(req.Body)) {
		return fmt.Errorf("%w: thân yêu cầu không phải JSON", ErrBadAIRun)
	}
	return nil
}

// Start builds the prompt of the step's request as the step stands now and
// stores the run. On the API channel it then asks the system's model in the
// background; on the other two it waits for a reply. An open run of the same
// path is cancelled, so one AI action has one run going at a time.
func (s *AIRuns) Start(ctx context.Context, projectID, label string, req AIRunRequest, channel AIRunChannel) (AIRun, error) {
	if strings.TrimSpace(projectID) == "" {
		return AIRun{}, ErrNoProjectID
	}
	if err := validRequest(projectID, req, channel); err != nil {
		return AIRun{}, err
	}
	pr := NewExternalAIRun(ExternalAIPrompt, "")
	err := s.call(WithExternalAI(ctx, pr), req)
	prompt, ok := pr.Prompt()
	if !ok {
		if err == nil {
			err = fmt.Errorf("%w: yêu cầu này không gọi AI", ErrBadAIRun)
		}
		return AIRun{}, err
	}
	if err := s.cancelOpen(ctx, projectID, req.Path); err != nil {
		return AIRun{}, err
	}
	run := AIRun{ProjectID: projectID, Label: strings.TrimSpace(label), Channel: channel, Status: AIRunWaiting,
		Method: req.Method, Path: req.Path, Body: req.Body, Prompt: prompt}
	if channel == AIRunAPI {
		run.Status = AIRunRunning
	}
	run, err = s.store.CreateAIRun(ctx, run)
	if err != nil {
		return AIRun{}, err
	}
	if channel == AIRunAPI {
		started := run
		callCtx, stop := context.WithCancel(WithRunID(context.WithoutCancel(ctx), run.ID))
		s.mu.Lock()
		s.inflight[run.ID] = stop
		s.mu.Unlock()
		s.background(func() {
			defer s.forget(started.ID)
			s.capture(callCtx, started)
		})
	}
	return run, nil
}

// cancelOpen cancels the open runs of path.
func (s *AIRuns) cancelOpen(ctx context.Context, projectID, path string) error {
	runs, err := s.store.LatestAIRuns(ctx, projectID)
	if err != nil {
		return err
	}
	for _, r := range runs {
		if r.Path == path && r.open() {
			r.Status = AIRunCancelled
			if err := s.store.SaveAIRun(ctx, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// forget drops the stop of an API run whose model call ended.
func (s *AIRuns) forget(id string) {
	s.mu.Lock()
	stop, ok := s.inflight[id]
	delete(s.inflight, id)
	s.mu.Unlock()
	if ok {
		stop()
	}
}

// capture asks the system's model, then reads and checks the reply without
// storing it. A run cancelled meanwhile stays cancelled.
func (s *AIRuns) capture(ctx context.Context, run AIRun) {
	cr := NewExternalAIRun(ExternalAICapture, "")
	err := s.call(WithExternalAI(ctx, cr), run.request())
	reply, answered := cr.Captured()
	run.Reply = reply
	settle(&run, cr, err, answered)
	store := context.WithoutCancel(ctx)
	if cur, gerr := s.store.AIRun(store, run.ProjectID, run.ID); gerr == nil && cur.Status == AIRunCancelled {
		return
	}
	_ = s.store.SaveAIRun(store, run)
}

// settle sets the run's status from how reading its reply ended. A step that
// stopped at its preview point is ready whatever status its handler answered.
// A reply the step refused keeps the refusal's structured detail; a call that
// got no reply has none.
func settle(run *AIRun, er *ExternalAIRun, err error, answered bool) {
	run.Preview, run.Error, run.ErrorDetail = nil, "", nil
	if p, ok := er.Preview(); ok {
		run.Status, run.Preview = AIRunReady, p
		return
	}
	switch {
	case err == nil:
		run.Status, run.Error = AIRunFailed, "bước này chưa dừng được để xem trước kết quả"
	case answered:
		run.Status, run.Error, run.ErrorDetail = AIRunUnreadable, err.Error(), errorDetail(err)
	default:
		run.Status, run.Error = AIRunFailed, err.Error()
	}
}

// Reply takes the reply of a run on the extension or manual channel, or a
// corrected reply of any run that is not running, applied or cancelled, and
// reads and checks it without storing it. A reply the step cannot use is kept
// with the reason, so the Creator can fix it and send it again.
func (s *AIRuns) Reply(ctx context.Context, projectID, id, reply string) (AIRun, error) {
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return AIRun{}, fmt.Errorf("%w: câu trả lời trống", ErrBadAIRun)
	}
	run, err := s.store.AIRun(ctx, projectID, id)
	if err != nil {
		return AIRun{}, err
	}
	switch run.Status {
	case AIRunWaiting, AIRunReady, AIRunUnreadable, AIRunFailed:
	default:
		return AIRun{}, fmt.Errorf("%w: lượt đang %s", ErrAIRunState, run.Status)
	}
	pr := NewExternalAIRun(ExternalAIPreview, reply)
	err = s.call(WithExternalAI(WithRunID(ctx, run.ID), pr), run.request())
	if cur, gerr := s.store.AIRun(ctx, projectID, id); gerr == nil && cur.Status == AIRunCancelled {
		return cur, nil
	}
	run.Reply = reply
	settle(&run, pr, err, true)
	if err := s.store.SaveAIRun(ctx, run); err != nil {
		return AIRun{}, err
	}
	return run, nil
}

// Apply stores a ready run's reply through the step's own request in paste
// mode, so the Creator's fields are kept as usual, and returns what the step
// answered (its screen). The replay carries the run's preview, so a step can
// compare it with what it has now. If the step changed since the preview and
// the reply no longer fits, the run becomes unreadable with the reason and
// nothing is stored.
func (s *AIRuns) Apply(ctx context.Context, projectID, id string) (AIRun, json.RawMessage, error) {
	run, err := s.store.AIRun(ctx, projectID, id)
	if err != nil {
		return AIRun{}, nil, err
	}
	if run.Status != AIRunReady {
		return AIRun{}, nil, fmt.Errorf("%w: chỉ áp dụng được kết quả đã đọc xong (lượt đang %s)", ErrAIRunState, run.Status)
	}
	paste := NewExternalAIRun(ExternalAIPaste, run.Reply).AfterPreview(run.Preview)
	status, body := s.replay.Replay(WithExternalAI(ctx, paste), run.request())
	if status < 200 || status >= 300 {
		refused := refusal(status, body)
		run.Status, run.Error, run.ErrorDetail, run.Preview = AIRunUnreadable, refused.Message, refused.Detail, nil
		if serr := s.store.SaveAIRun(ctx, run); serr != nil {
			return AIRun{}, nil, serr
		}
		return run, nil, refused
	}
	run.Status, run.Error, run.ErrorDetail = AIRunApplied, "", nil
	if err := s.store.SaveAIRun(ctx, run); err != nil {
		return AIRun{}, nil, err
	}
	return run, json.RawMessage(body), nil
}

// Cancel drops a run that was not applied and stops what it has running: the
// background model call of an API run and every command holding parts under
// the run. It waits, within the register's bound, for those commands to let
// go of their parts and answers whether they did. Whatever the stopped work
// returns later is not kept. See ADR-0058.
func (s *AIRuns) Cancel(ctx context.Context, projectID, id string) (AIRun, bool, error) {
	run, err := s.store.AIRun(ctx, projectID, id)
	if err != nil {
		return AIRun{}, false, err
	}
	if run.Status == AIRunApplied {
		return AIRun{}, false, fmt.Errorf("%w: lượt đã áp dụng", ErrAIRunState)
	}
	run.Status = AIRunCancelled
	if err := s.store.SaveAIRun(ctx, run); err != nil {
		return AIRun{}, false, err
	}
	s.mu.Lock()
	stop := s.inflight[id]
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
	_, stopped := s.running.CancelRun(id)
	return run, stopped, nil
}

// Get returns one run of the video.
func (s *AIRuns) Get(ctx context.Context, projectID, id string) (AIRun, error) {
	return s.store.AIRun(ctx, projectID, id)
}

// Latest returns the newest run of every request path of the video.
func (s *AIRuns) Latest(ctx context.Context, projectID string) ([]AIRun, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrNoProjectID
	}
	return s.store.LatestAIRuns(ctx, projectID)
}
