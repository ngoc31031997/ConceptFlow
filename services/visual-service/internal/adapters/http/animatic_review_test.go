package http

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeAnimatic answers every call with err, or an empty state; it records what it was sent.
type fakeAnimatic struct {
	err      error
	force    bool
	build    int
	result   domain.AnimaticBuildResult
	issue    domain.AnimaticIssueInput
	issueID  string
	status   string
	decision string
	note     string
}

func (f *fakeAnimatic) st() (*application.AnimaticState, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &application.AnimaticState{Status: application.AnimaticStatusDraft}, nil
}
func (f *fakeAnimatic) State(context.Context, string) (*application.AnimaticState, error) {
	return f.st()
}
func (f *fakeAnimatic) Refresh(context.Context, string) (*application.AnimaticState, error) {
	return f.st()
}
func (f *fakeAnimatic) Voice(_ context.Context, _ string, force bool) (*application.AnimaticState, error) {
	f.force = force
	return f.st()
}
func (f *fakeAnimatic) Build(context.Context, string) (*application.AnimaticState, error) {
	return f.st()
}
func (f *fakeAnimatic) BuildResult(_ context.Context, _ string, n int, r domain.AnimaticBuildResult) error {
	f.build, f.result = n, r
	return f.err
}
func (f *fakeAnimatic) UpdateSummary(context.Context, string, string) (*application.AnimaticState, error) {
	return f.st()
}
func (f *fakeAnimatic) AddIssue(_ context.Context, _ string, in domain.AnimaticIssueInput) (*application.AnimaticState, error) {
	f.issue = in
	return f.st()
}
func (f *fakeAnimatic) UpdateIssue(_ context.Context, _ string, id string, in domain.AnimaticIssueInput, status string) (*application.AnimaticState, error) {
	f.issueID, f.issue, f.status = id, in, status
	return f.st()
}
func (f *fakeAnimatic) DeleteIssue(_ context.Context, _ string, id string) (*application.AnimaticState, error) {
	f.issueID = id
	return f.st()
}
func (f *fakeAnimatic) SetDecision(_ context.Context, _ string, d string) (*application.AnimaticState, error) {
	f.decision = d
	return f.st()
}
func (f *fakeAnimatic) Review(_ context.Context, _ string, note string) (*application.AnimaticState, error) {
	f.note = note
	return f.st()
}
func (f *fakeAnimatic) Lock(context.Context, string, string) (*application.AnimaticState, error) {
	return f.st()
}
func (f *fakeAnimatic) Unlock(context.Context, string) (*application.AnimaticState, error) {
	return f.st()
}
func (f *fakeAnimatic) Version(context.Context, string, int) (application.AnimaticVersionDetail, error) {
	return application.AnimaticVersionDetail{}, f.err
}
func (f *fakeAnimatic) Document(context.Context, string, int, bool) (domain.AnimaticReview, error) {
	if f.err != nil {
		return domain.AnimaticReview{}, f.err
	}
	return domain.NewAnimaticReview("p1", 1), nil
}
func (f *fakeAnimatic) SetModel(context.Context, string, string) (*application.AnimaticState, error) {
	return f.st()
}

func animaticCall(t *testing.T, f *fakeAnimatic, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewRouter(nil).WithAnimaticReview(f).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestAnimaticRoutesAnswerCodedErrors(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrReviewInputsMissing, 409, "inputs_missing"},
		{domain.ErrReviewInputsOutdated, 409, "inputs_outdated"},
		{&domain.VoiceNotReadyError{Lines: []string{"b1.1"}}, 409, "voice_not_ready"},
		{&domain.FramesMissingError{Shots: []string{"SH-001"}}, 409, "frames_missing"},
		{domain.ErrBuildRunning, 409, "build_running"},
		{domain.ErrNoAnimatic, 409, "no_animatic"},
		{domain.ErrAnimaticStale, 409, "animatic_stale"},
		{domain.ErrReviewLocked, 409, "review_locked"},
		{domain.ErrReviewNoDraft, 409, "review_no_draft"},
		{domain.ErrReviewChangedSincePreview, 409, "draft_changed_since_preview"},
		{domain.ErrNothingToLock, 409, "nothing_changed"},
		{domain.ErrUnknownIssue, 404, ""},
		{domain.ErrVoiceNotConfigured, 503, ""},
		{domain.ErrBuildRequestFailed, 502, ""},
		{domain.ErrInvalidEdit, 400, ""},
	}
	for _, c := range cases {
		rec := animaticCall(t, &fakeAnimatic{err: c.err}, "POST", "/v1/projects/p1/animatic-review/build", "")
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code {
			t.Errorf("%v: got %d %q, want %d %q", c.err, rec.Code, body.Code, c.status, c.code)
		}
	}
	rec := animaticCall(t, &fakeAnimatic{err: &domain.AnimaticLockError{Blockers: []string{"Còn 1 lỗi máy kiểm."}}}, "POST", "/v1/projects/p1/animatic-review/lock", `{}`)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), `"blockers":["Còn 1 lỗi máy kiểm."]`) {
		t.Errorf("a refused lock names its blockers, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAnimaticRoutesPassTheRequestOn(t *testing.T) {
	f := &fakeAnimatic{}
	if rec := animaticCall(t, f, "POST", "/v1/projects/p1/animatic-review/voice", `{"force":true}`); rec.Code != 200 || !f.force {
		t.Errorf("voice: %d force=%v", rec.Code, f.force)
	}
	body := `{"severity":"major","category":"clarity","shot_ids":["SH-002"],"description":"d","recommended_action":"a","fix_step":13,"status":"resolved"}`
	if rec := animaticCall(t, f, "PUT", "/v1/projects/p1/animatic-review/issues/ANI-002", body); rec.Code != 200 ||
		f.issueID != "ANI-002" || f.status != "resolved" || f.issue.Category != "clarity" || *f.issue.FixStep != 13 {
		t.Errorf("update issue: %d %+v %s", rec.Code, f.issue, f.status)
	}
	if rec := animaticCall(t, f, "PUT", "/v1/projects/p1/animatic-review/decision", `{"decision":null}`); rec.Code != 200 || f.decision != "" {
		t.Errorf("a null decision clears it: %d %q", rec.Code, f.decision)
	}
	if rec := animaticCall(t, f, "POST", "/v1/projects/p1/animatic-review/review", `{"note":"nhịp"}`); rec.Code != 200 || f.note != "nhịp" {
		t.Errorf("review: %d note %q", rec.Code, f.note)
	}
}

func TestAnimaticBuildResultRoute(t *testing.T) {
	f := &fakeAnimatic{}
	rec := animaticCall(t, f, "POST", "/internal/v1/visual/p1/animatic/builds/3/result",
		`{"status":"ready","animatic_path":"/shared/p1/animatic/animatic-v3.mp4","voiceover_temp_path":"/shared/p1/animatic/voiceover-temp-v3.wav","duration_seconds":26}`)
	if rec.Code != 204 || f.build != 3 || f.result.DurationSeconds != 26 {
		t.Errorf("result: %d build %d %+v", rec.Code, f.build, f.result)
	}
	if rec := animaticCall(t, f, "POST", "/internal/v1/visual/p1/animatic/builds/x/result", `{}`); rec.Code != 400 {
		t.Errorf("a bad build number should be 400, got %d", rec.Code)
	}
	if rec := animaticCall(t, &fakeAnimatic{err: domain.ErrBuildFinished}, "POST", "/internal/v1/visual/p1/animatic/builds/3/result", `{"status":"failed"}`); rec.Code != 409 {
		t.Errorf("a finished build should be 409, got %d", rec.Code)
	}
}

func TestAnimaticExportAndInternalRead(t *testing.T) {
	rec := animaticCall(t, &fakeAnimatic{}, "GET", "/v1/projects/p1/documents/animatic-review.json", "")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), "animatic-review.json") {
		t.Errorf("export: %d %v", rec.Code, rec.Header())
	}
	if rec := animaticCall(t, &fakeAnimatic{}, "GET", "/internal/v1/visual/p1/animatic-review?draft=true", ""); rec.Code != 400 {
		t.Errorf("the internal route serves locked versions only, got %d", rec.Code)
	}
	if rec := animaticCall(t, &fakeAnimatic{err: domain.ErrNoVersion}, "GET", "/internal/v1/visual/p1/animatic-review", ""); rec.Code != 404 {
		t.Errorf("no locked version should be 404, got %d", rec.Code)
	}
}
