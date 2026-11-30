package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"visual/internal/application"
	"visual/internal/domain"
)

// fakeStoryboard answers every call with err, or a screen whose PendingUnits
// names the call.
type fakeStoryboard struct {
	err  error
	last string
}

func (f *fakeStoryboard) ret(call string) (*application.StoryboardScreen, error) {
	f.last = call
	if f.err != nil {
		return nil, f.err
	}
	return &application.StoryboardScreen{PendingUnits: []string{call}}, nil
}
func (f *fakeStoryboard) State(context.Context, string) (*application.StoryboardScreen, error) {
	return f.ret("state")
}
func (f *fakeStoryboard) SetModel(_ context.Context, _ string, m string) (*application.StoryboardScreen, error) {
	return f.ret("model " + m)
}
func (f *fakeStoryboard) GenerateAssets(_ context.Context, _ string, note string) (*application.StoryboardScreen, error) {
	return f.ret("assets " + note)
}
func (f *fakeStoryboard) GenerateAssetDetail(_ context.Context, _ string, id, note string) (*application.StoryboardScreen, error) {
	return f.ret("detail " + id + " " + note)
}
func (f *fakeStoryboard) GenerateAllAssetDetails(_ context.Context, _ string, note string) (*application.StoryboardScreen, error) {
	return f.ret("details " + note)
}
func (f *fakeStoryboard) AddAsset(_ context.Context, _ string, fields map[string]json.RawMessage) (*application.StoryboardScreen, error) {
	return f.ret(fmt.Sprintf("add-asset:%d", len(fields)))
}
func (f *fakeStoryboard) EditAsset(_ context.Context, _ string, id string, fields map[string]json.RawMessage) (*application.StoryboardScreen, error) {
	return f.ret(fmt.Sprintf("edit-asset:%s:%d", id, len(fields)))
}
func (f *fakeStoryboard) DeleteAsset(_ context.Context, _ string, id string) (*application.StoryboardScreen, error) {
	return f.ret("delete-asset:" + id)
}
func (f *fakeStoryboard) DrawAsset(_ context.Context, _ string, id string) (*application.StoryboardScreen, error) {
	return f.ret("draw:" + id)
}
func (f *fakeStoryboard) RedrawAsset(_ context.Context, _ string, id, note string) (*application.StoryboardScreen, error) {
	return f.ret("redraw:" + id + ":" + note)
}
func (f *fakeStoryboard) FixAsset(_ context.Context, _ string, id string, fix application.AssetDrawFix, redraw bool) (*application.StoryboardScreen, error) {
	line := "-"
	if fix.Error.Line != nil {
		line = fmt.Sprint(*fix.Error.Line)
	}
	return f.ret(fmt.Sprintf("fix:%s:%s:%s:%s:%s:%v", id, fix.Code, fix.Error.Kind, fix.Error.Message, line, redraw))
}
func (f *fakeStoryboard) ApproveAsset(_ context.Context, _ string, id, name string) (*application.StoryboardScreen, error) {
	return f.ret("approve-asset:" + id + ":" + name)
}
func (f *fakeStoryboard) UnapproveAsset(_ context.Context, _ string, id string) (*application.StoryboardScreen, error) {
	return f.ret("unapprove-asset:" + id)
}
func (f *fakeStoryboard) ApproveDrawnAssets(_ context.Context, _ string, name string) (*application.StoryboardScreen, error) {
	return f.ret("approve-drawn:" + name)
}
func (f *fakeStoryboard) ApproveAssets(context.Context, string) (*application.StoryboardScreen, error) {
	return f.ret("approve-assets")
}
func (f *fakeStoryboard) UnapproveAssets(context.Context, string) (*application.StoryboardScreen, error) {
	return f.ret("unapprove-assets")
}
func (f *fakeStoryboard) GenerateUnit(_ context.Context, _ string, id, note string) (*application.StoryboardScreen, error) {
	return f.ret("unit " + id + " " + note)
}
func (f *fakeStoryboard) FixShot(ctx context.Context, _ string, unit, shot, note string) (*application.StoryboardScreen, error) {
	call := "fix-shot:" + unit + ":" + shot + ":" + note
	if f.err == nil && application.UsingExternalAI(ctx) {
		res, err := application.NewExternalAIProvider(nil, pasted{}).Chat(ctx, application.ChatRequest{System: "PROMPT"})
		if err != nil {
			return nil, err
		}
		call += ":reply=" + res.Content
	}
	return f.ret(call)
}
func (f *fakeStoryboard) AddShot(_ context.Context, _ string, unit string, fields map[string]json.RawMessage) (*application.StoryboardScreen, error) {
	return f.ret(fmt.Sprintf("add-shot:%s:%d", unit, len(fields)))
}
func (f *fakeStoryboard) EditShot(_ context.Context, _ string, unit, shot string, fields map[string]json.RawMessage) (*application.StoryboardScreen, error) {
	return f.ret(fmt.Sprintf("edit-shot:%s:%s:%d", unit, shot, len(fields)))
}
func (f *fakeStoryboard) DeleteShot(_ context.Context, _ string, unit, shot string) (*application.StoryboardScreen, error) {
	return f.ret("delete-shot:" + unit + ":" + shot)
}
func (f *fakeStoryboard) DrawFrame(_ context.Context, _ string, unit, shot string) (*application.StoryboardScreen, error) {
	return f.ret("frame:" + unit + ":" + shot)
}
func (f *fakeStoryboard) ApproveShot(_ context.Context, _ string, unit, shot string) (*application.StoryboardScreen, error) {
	return f.ret("approve-shot:" + unit + ":" + shot)
}
func (f *fakeStoryboard) UnapproveShot(_ context.Context, _ string, unit, shot string) (*application.StoryboardScreen, error) {
	return f.ret("unapprove-shot:" + unit + ":" + shot)
}
func (f *fakeStoryboard) ApproveAll(context.Context, string) (*application.StoryboardScreen, error) {
	return f.ret("approve-all")
}
func (f *fakeStoryboard) Review(_ context.Context, _ string, beat, note string) (*application.StoryboardScreen, error) {
	return f.ret("review:" + beat + ":" + note)
}
func (f *fakeStoryboard) ApplyFinding(_ context.Context, _ string, id string) (*application.StoryboardScreen, error) {
	return f.ret("apply:" + id)
}
func (f *fakeStoryboard) AcceptFinding(_ context.Context, _ string, id, why string) (*application.StoryboardScreen, error) {
	return f.ret("accept:" + id + ":" + why)
}
func (f *fakeStoryboard) FixFinding(ctx context.Context, _ string, id, note string) (*application.StoryboardScreen, error) {
	call := "ai-fix:" + id + ":" + note
	if f.err == nil && application.UsingExternalAI(ctx) {
		res, err := application.NewExternalAIProvider(nil, pasted{}).Chat(ctx, application.ChatRequest{System: "PROMPT"})
		if err != nil {
			return nil, err
		}
		call += ":reply=" + res.Content
	}
	return f.ret(call)
}
func (f *fakeStoryboard) Lock(_ context.Context, _ string, note string) (*application.StoryboardScreen, error) {
	return f.ret("lock:" + note)
}
func (f *fakeStoryboard) Version(_ context.Context, _ string, n int) (application.StoryboardVersionRecord, error) {
	f.last = fmt.Sprintf("version:%d", n)
	return application.StoryboardVersionRecord{Version: n}, f.err
}
func (f *fakeStoryboard) LatestDocument(context.Context, string) (json.RawMessage, error) {
	f.last = "latest"
	return json.RawMessage(`{"document_id":"storyboard-v1"}`), f.err
}
func (f *fakeStoryboard) AssetPreview(_ context.Context, _ string, id string) ([]byte, error) {
	f.last = "preview:" + id
	return []byte("\x89PNG"), f.err
}
func (f *fakeStoryboard) FrameImage(_ context.Context, _ string, shot string) ([]byte, error) {
	f.last = "image:" + shot
	return []byte("\x89PNG"), f.err
}

func storyboardRequest(f *fakeStoryboard, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	NewRouter(&fakeDelete{}).WithStoryboard(f).Handler().ServeHTTP(rec, req)
	return rec
}

func TestStoryboardRoutesReachTheDesk(t *testing.T) {
	const base = "/v1/projects/p1/storyboard"
	for _, c := range []struct{ method, path, body, want string }{
		{"GET", base + "/", "", "state"},
		{"PUT", base + "/model", `{"model":"deepseek-chat"}`, "model deepseek-chat"},
		{"POST", base + "/assets/generate", `{"note":"n"}`, "assets n"},
		{"POST", base + "/assets/AST-ASTRO-001/detail", `{"note":"n"}`, "detail AST-ASTRO-001 n"},
		{"POST", base + "/assets/detail", `{"note":"n"}`, "details n"},
		{"POST", base + "/assets", `{"fields":{"name":"Astro"}}`, "add-asset:1"},
		{"POST", base + "/assets/approve", "", "approve-assets"},
		{"POST", base + "/assets/unapprove", "", "unapprove-assets"},
		{"PUT", base + "/assets/AST-ASTRO-001", `{"fields":{"portrayal":"x","tier":"hero"}}`, "edit-asset:AST-ASTRO-001:2"},
		{"DELETE", base + "/assets/AST-ASTRO-001", "", "delete-asset:AST-ASTRO-001"},
		{"POST", base + "/assets/AST-ASTRO-001/draw", "", "draw:AST-ASTRO-001"},
		{"POST", base + "/assets/AST-ASTRO-001/redraw", `{"note":"to hơn"}`, "redraw:AST-ASTRO-001:to hơn"},
		{"POST", base + "/assets/AST-ASTRO-001/fix", `{"code":"c","error":{"kind":"syntax","message":"m","line":3,"snippet":"s"},"redraw":true}`, "fix:AST-ASTRO-001:c:syntax:m:3:true"},
		{"POST", base + "/assets/approve-drawn", `{"project_name":"Hố đen"}`, "approve-drawn:Hố đen"},
		{"POST", base + "/assets/approve-drawn", "", "approve-drawn:"},
		{"POST", base + "/assets/AST-ASTRO-001/approve", "", "approve-asset:AST-ASTRO-001:"},
		{"POST", base + "/assets/AST-ASTRO-001/approve", `{"project_name":"Hố đen"}`, "approve-asset:AST-ASTRO-001:Hố đen"},
		{"GET", base + "/assets/AST-ASTRO-001/preview", "", "preview:AST-ASTRO-001"},
		{"POST", base + "/assets/AST-ASTRO-001/unapprove", "", "unapprove-asset:AST-ASTRO-001"},
		{"POST", base + "/units/VP-003/generate", `{"note":"n"}`, "unit VP-003 n"},
		{"POST", base + "/units/VP-001/shots/SH-002/fix", `{"note":"n"}`, "fix-shot:VP-001:SH-002:n"},
		{"POST", base + "/units/VP-001/shots", `{"fields":{"shot_purpose":"x"}}`, "add-shot:VP-001:1"},
		{"PUT", base + "/units/VP-001/shots/SH-002", `{"fields":{"shot_purpose":"x","notes":[]}}`, "edit-shot:VP-001:SH-002:2"},
		{"DELETE", base + "/units/VP-001/shots/SH-002", "", "delete-shot:VP-001:SH-002"},
		{"POST", base + "/units/VP-001/shots/SH-002/frame", "", "frame:VP-001:SH-002"},
		{"POST", base + "/units/VP-001/shots/SH-002/approve", "", "approve-shot:VP-001:SH-002"},
		{"POST", base + "/units/VP-001/shots/SH-002/unapprove", "", "unapprove-shot:VP-001:SH-002"},
		{"POST", base + "/approve-all", "", "approve-all"},
		{"POST", base + "/review/b1", `{"note":"n"}`, "review:b1:n"},
		{"POST", base + "/findings/f1/apply", "", "apply:f1"},
		{"POST", base + "/findings/m-asset-unused/accept", `{"why":"cố ý"}`, "accept:m-asset-unused:cố ý"},
		{"POST", base + "/findings/f1/ai-fix", `{"note":"n"}`, "ai-fix:f1:n"},
		{"POST", base + "/lock", `{"note":"v1"}`, "lock:v1"},
		{"GET", base + "/versions/2", "", "version:2"},
		{"GET", base + "/frames/SH-004", "", "image:SH-004"},
		{"GET", "/internal/v1/visual/p1/storyboard", "", "latest"},
	} {
		f := &fakeStoryboard{}
		rec := storyboardRequest(f, c.method, c.path, c.body)
		if rec.Code != 200 || f.last != c.want {
			t.Errorf("%s %s: status %d, call %q, want 200 and %q: %s", c.method, c.path, rec.Code, f.last, c.want, rec.Body.String())
		}
	}
}

func TestStoryboardFrameRouteServesThePNG(t *testing.T) {
	rec := storyboardRequest(&fakeStoryboard{}, "GET", "/v1/projects/p1/storyboard/frames/SH-001", "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != "\x89PNG" {
		t.Errorf("status %d type %q body %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	rec = storyboardRequest(&fakeStoryboard{err: &application.RenderingError{Status: 404, Message: "chưa vẽ"}}, "GET", "/v1/projects/p1/storyboard/frames/SH-001", "")
	if rec.Code != 404 {
		t.Errorf("a frame not drawn: want 404, got %d", rec.Code)
	}
}

func TestStoryboardAssetPreviewRoute(t *testing.T) {
	const path = "/v1/projects/p1/storyboard/assets/AST-A-001/preview"
	rec := storyboardRequest(&fakeStoryboard{}, "GET", path, "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "private, no-cache" {
		t.Errorf("status %d headers %v", rec.Code, rec.Header())
	}
	if rec := storyboardRequest(&fakeStoryboard{err: &application.RenderingError{Status: 404, Message: "chưa có ảnh"}}, "GET", path, ""); rec.Code != 404 {
		t.Errorf("no drawing: want 404, got %d", rec.Code)
	}
}

func TestStoryboardRoutesMapErrors(t *testing.T) {
	const base = "/v1/projects/p1/storyboard"
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrSequenceNotLocked, 409, "sequence_not_locked"},
		{domain.ErrSequenceOutdated, 409, "sequence_outdated"},
		{domain.ErrPlanNotLocked, 409, "plan_not_locked"},
		{domain.ErrNoKit, 409, "no_kit"},
		{domain.ErrAssetsMissing, 409, "assets_missing"},
		{domain.ErrAssetInUse, 409, "asset_in_use"},
		{domain.ErrAssetNoDetail, 409, "asset_no_detail"},
		{domain.ErrLastShot, 409, "last_shot"},
		{domain.ErrShotChangedSincePreview, 409, "shot_changed_since_preview"},
		{domain.ErrAssetListNotApproved, 409, "asset_list_not_approved"},
		{domain.ErrUnitRunning, 409, ""},
		{domain.ErrLockNotReady, 409, ""},
		{domain.ErrNothingToLock, 409, ""},
		{domain.ErrUnitInvalid, 409, ""},
		{domain.ErrUnknownAsset, 404, ""},
		{domain.ErrUnknownShot, 404, ""},
		{domain.ErrUnknownPlanUnit, 404, ""},
		{domain.ErrInvalidEdit, 400, ""},
		{domain.ErrUnreadableReply, 502, ""},
		{application.ErrRenderingFailed, 502, ""},
		{application.ErrLLMNotConfigured, 502, ""},
	} {
		rec := storyboardRequest(&fakeStoryboard{err: c.err}, "POST", base+"/lock", `{}`)
		var body struct{ Error, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code || body.Error == "" {
			t.Errorf("%v: want %d %q, got %d %+v", c.err, c.status, c.code, rec.Code, body)
		}
	}
	if rec := storyboardRequest(&fakeStoryboard{}, "GET", base+"/versions/x", ""); rec.Code != 400 {
		t.Errorf("a version that is not a number: want 400, got %d", rec.Code)
	}
	if rec := storyboardRequest(&fakeStoryboard{}, "PUT", base+"/units/VP-001/shots/SH-001", `not json`); rec.Code != 400 {
		t.Errorf("a body that is not JSON: want 400, got %d", rec.Code)
	}
	if rec := storyboardRequest(&fakeStoryboard{err: domain.ErrNoVersion}, "GET", "/internal/v1/visual/p1/storyboard", ""); rec.Code != 404 {
		t.Errorf("no locked storyboard: want 404, got %d", rec.Code)
	}
}

func TestStoryboardRoutesPassARenderingRefusalOnWithItsStatusAndKeys(t *testing.T) {
	const base = "/v1/projects/p1/storyboard"
	refusal := func(status int, extra map[string]json.RawMessage) error {
		return fmt.Errorf("AST-X: %w", &application.RenderingError{Status: status, Message: "lý do", Extra: extra})
	}
	for _, c := range []struct {
		err    error
		status int
		code   string
		key    string
	}{
		{refusal(409, map[string]json.RawMessage{"assets": json.RawMessage(`[{"asset_id":"AST-A-001","reason":"chưa duyệt"}]`)}), 409, "assets_not_ready", "assets"},
		{refusal(409, map[string]json.RawMessage{"missing_frames": json.RawMessage(`["SH-002"]`)}), 409, "missing_frames", "missing_frames"},
		{refusal(400, nil), 400, "", ""},
		{refusal(422, nil), 422, "", ""},
		{refusal(503, nil), 503, "", ""},
		{refusal(500, nil), 502, "", ""},
	} {
		rec := storyboardRequest(&fakeStoryboard{err: c.err}, "POST", base+"/lock", `{}`)
		var body map[string]json.RawMessage
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		var code string
		_ = json.Unmarshal(body["code"], &code)
		if rec.Code != c.status || code != c.code || (c.key != "" && body[c.key] == nil) || !strings.Contains(string(body["error"]), "lý do") {
			t.Errorf("%v: want %d %q, got %d %s", c.err, c.status, c.code, rec.Code, rec.Body.String())
		}
	}
}

func TestStoryboardAIRoutesTakeTheExternalAIHeader(t *testing.T) {
	const base = "/v1/projects/p1/storyboard"
	for _, path := range []string{"/assets/generate", "/assets/AST-A-001/detail", "/units/VP-001/generate", "/units/VP-001/shots/SH-001/fix", "/review/b1", "/findings/f1/ai-fix",
		"/assets/AST-A-001/draw", "/assets/AST-A-001/redraw", "/assets/AST-A-001/fix"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", base+path, strings.NewReader(`{}`))
		req.Header.Set("X-External-AI", "nope")
		NewRouter(&fakeDelete{}).WithStoryboard(&fakeStoryboard{}).Handler().ServeHTTP(rec, req)
		if rec.Code != 400 {
			t.Errorf("%s with a bad X-External-AI: want 400, got %d", path, rec.Code)
		}
	}
	// Frame drawing is the system's: the header changes nothing.
	f := &fakeStoryboard{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", base+"/units/VP-001/shots/SH-001/frame", strings.NewReader(`{}`))
	req.Header.Set("X-External-AI", "nope")
	NewRouter(&fakeDelete{}).WithStoryboard(f).Handler().ServeHTTP(rec, req)
	if rec.Code != 200 || f.last == "" {
		t.Errorf("drawing a frame has no external mode: %d %q", rec.Code, f.last)
	}
	// Writing every detail at once is the system's too: one external prompt cannot answer many turns.
	f = &fakeStoryboard{}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("POST", base+"/assets/detail", strings.NewReader(`{}`))
	req.Header.Set("X-External-AI", "nope")
	NewRouter(&fakeDelete{}).WithStoryboard(f).Handler().ServeHTTP(rec, req)
	if rec.Code != 200 || f.last != "details " {
		t.Errorf("writing every detail has no external mode: %d %q", rec.Code, f.last)
	}
}

func TestStoryboardAssetDrawRoutesAnswerRefusedCodeWithTheStructuredError(t *testing.T) {
	const base = "/v1/projects/p1/storyboard/assets/AST-A-001"
	line, snippet := 12, "12: > <g>"
	f := &fakeStoryboard{err: &application.AssetDrawCheckError{Detail: application.AssetDrawError{Kind: "syntax", Message: "Thiếu dấu đóng thẻ <g>.", Line: &line, Snippet: &snippet}}}
	for _, c := range []struct{ path, body string }{{"/draw", `{}`}, {"/redraw", `{"note":"n"}`}, {"/fix", `{"code":"c","error":{"kind":"syntax","message":"m"}}`}} {
		rec := storyboardRequest(f, "POST", base+c.path, c.body)
		if rec.Code != 422 {
			t.Fatalf("%s: want 422, got %d %s", c.path, rec.Code, rec.Body)
		}
		var got struct {
			Error  string                     `json:"error"`
			Detail application.AssetDrawError `json:"detail"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Error != "Thiếu dấu đóng thẻ <g>." || got.Detail.Kind != "syntax" || *got.Detail.Line != 12 || *got.Detail.Snippet != snippet {
			t.Errorf("%s: %s", c.path, rec.Body)
		}
	}
	f = &fakeStoryboard{err: &application.AssetDrawCheckError{Detail: application.AssetDrawError{Kind: "no_code", Message: "Không có code."}}}
	rec := storyboardRequest(f, "POST", base+"/draw", `{}`)
	if !strings.Contains(rec.Body.String(), `"line":null`) || !strings.Contains(rec.Body.String(), `"snippet":null`) {
		t.Errorf("a fault with no line answers null line and snippet: %s", rec.Body)
	}
	for _, body := range []string{`{"code":"c"}`, `{"code":"c","error":"m"}`, `not json`} {
		f := &fakeStoryboard{}
		if rec := storyboardRequest(f, "POST", base+"/fix", body); rec.Code != 400 || f.last != "" {
			t.Errorf("fix with %s: want 400 before the desk, got %d %q", body, rec.Code, f.last)
		}
	}
}

func TestStoryboardShotFixRunsThroughAnAIOutsideTheSystem(t *testing.T) {
	const path = "/v1/projects/p1/storyboard/units/VP-001/shots/SH-002/fix"
	post := func(f *fakeStoryboard, mode, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set(externalAIHeader, mode)
		NewRouter(&fakeDelete{}).WithStoryboard(f).Handler().ServeHTTP(rec, req)
		return rec
	}
	f := &fakeStoryboard{}
	if rec := post(f, "prompt", `{"note":"n"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"external_prompt":"PROMPT"`) || f.last != "" {
		t.Errorf("prompt mode: %d %s (desk finished %q)", rec.Code, rec.Body.String(), f.last)
	}
	f = &fakeStoryboard{}
	if rec := post(f, "paste", `{"note":"n","external_reply":"{\"composition\":{}}"}`); rec.Code != 200 || f.last != `fix-shot:VP-001:SH-002:n:reply={"composition":{}}` {
		t.Errorf("paste mode: %d %s (desk saw %q)", rec.Code, rec.Body.String(), f.last)
	}
	if rec := post(&fakeStoryboard{}, "paste", `{"note":"n"}`); rec.Code != 400 {
		t.Errorf("paste without a reply: want 400, got %d", rec.Code)
	}
}

func TestStoryboardShotFixRouteMapsItsErrors(t *testing.T) {
	const path = "/v1/projects/p1/storyboard/units/VP-001/shots/SH-002/fix"
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrUnknownShot, 404, ""},
		{domain.ErrUnknownPlanUnit, 404, ""},
		{domain.ErrAssetListNotApproved, 409, "asset_list_not_approved"},
		{domain.ErrUnitRunning, 409, ""},
		{domain.ErrShotChangedSincePreview, 409, "shot_changed_since_preview"},
		{domain.ErrUnreadableReply, 502, ""},
	} {
		rec := storyboardRequest(&fakeStoryboard{err: c.err}, "POST", path, `{"note":"n"}`)
		var body struct{ Error, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code || body.Error == "" {
			t.Errorf("%v: want %d %q, got %d %+v", c.err, c.status, c.code, rec.Code, body)
		}
	}
	if rec := storyboardRequest(&fakeStoryboard{}, "POST", path, `not json`); rec.Code != 400 {
		t.Errorf("a body that is not JSON: want 400, got %d", rec.Code)
	}
}

func TestStoryboardFindingFixRunsThroughAnAIOutsideTheSystem(t *testing.T) {
	const path = "/v1/projects/p1/storyboard/findings/f1/ai-fix"
	post := func(f *fakeStoryboard, mode, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set(externalAIHeader, mode)
		NewRouter(&fakeDelete{}).WithStoryboard(f).Handler().ServeHTTP(rec, req)
		return rec
	}
	f := &fakeStoryboard{}
	if rec := post(f, "prompt", `{"note":"n"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"external_prompt":"PROMPT"`) || f.last != "" {
		t.Errorf("prompt mode: %d %s (desk finished %q)", rec.Code, rec.Body.String(), f.last)
	}
	f = &fakeStoryboard{}
	if rec := post(f, "paste", `{"note":"n","external_reply":"{\"shot_purpose\":\"x\"}"}`); rec.Code != 200 || f.last != `ai-fix:f1:n:reply={"shot_purpose":"x"}` {
		t.Errorf("paste mode: %d %s (desk saw %q)", rec.Code, rec.Body.String(), f.last)
	}
	if rec := post(&fakeStoryboard{}, "paste", `{"note":"n"}`); rec.Code != 400 {
		t.Errorf("paste without a reply: want 400, got %d", rec.Code)
	}
}

func TestStoryboardFindingFixRouteMapsItsErrors(t *testing.T) {
	const path = "/v1/projects/p1/storyboard/findings/f1/ai-fix"
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrUnknownFinding, 404, ""},
		{domain.ErrFindingNotApplicable, 400, ""},
		{domain.ErrAssetListNotApproved, 409, "asset_list_not_approved"},
		{domain.ErrUnitRunning, 409, ""},
		{domain.ErrShotChangedSincePreview, 409, "shot_changed_since_preview"},
		{domain.ErrUnreadableReply, 502, ""},
	} {
		rec := storyboardRequest(&fakeStoryboard{err: c.err}, "POST", path, `{"note":"n"}`)
		var body struct{ Error, Code string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Code != c.code || body.Error == "" {
			t.Errorf("%v: want %d %q, got %d %+v", c.err, c.status, c.code, rec.Code, body)
		}
	}
	if rec := storyboardRequest(&fakeStoryboard{}, "POST", path, `not json`); rec.Code != 400 {
		t.Errorf("a body that is not JSON: want 400, got %d", rec.Code)
	}
}
