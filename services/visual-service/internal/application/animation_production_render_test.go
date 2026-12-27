package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"visual/internal/domain"
)

// draftWithTimeline is the fixture's draft with SH-001's translate written.
func draftWithTimeline(t *testing.T) animationDeskFixture {
	t.Helper()
	f := newAnimationDesk()
	ctx := context.Background()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center", "arc": 0.2})}); err != nil {
		t.Fatal(err)
	}
	return f
}

// The render_shot payload of SH-001, field for field as the contract writes it
// (the kit is compared on its own).
const shotOneCommand = `{"event_type":"render_shot","build_no":1,"shot_id":"SH-001","shot_version":1,
 "output":{"dir":"/shared/p1/animation/v1/shots","name":"SH-001_v1","width":1920,"height":1080,"fps":60,"codec":"h264"},
 "duration_seconds":5,
 "frame":{"background":{"asset_id":"","color":"#0F1B3D"},"camera_view":"wide","text_color":"#FFFFFF",
   "placements":[{"asset_id":"AST-A","role":"subject","position":"lower_left","angle":"","state":"idle","source":"storyboard"}],
   "on_screen_text":[{"text":"Phi hành gia","min_px":28,"target":"AST-A","style":"callout"}]},
 "assets":[{"asset_id":"AST-A","name":"AstA","version":1,"file_path":"/shared/p1/asset-production/v1/AST-A.tsx"}],
 "tracks":[{"action_id":"ACT-001","target_asset_id":"AST-A","part":"","type":"translate","start_time_seconds":0,"end_time_seconds":3,
   "easing":"linear","to_state":"","params":{"to_position":"center","arc":0.2}}]}`

func jsonObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("not a JSON object: %v: %s", err, raw)
	}
	return out
}

func TestAnimationRenderSendsTheContractPayloadAndRecordsTheBuild(t *testing.T) {
	ctx := context.Background()
	f := draftWithTimeline(t)
	st, err := f.desk.Render(ctx, "p1", "SH-001")
	if err != nil {
		t.Fatal(err)
	}
	sent, ok := f.renders.sent[1]
	if !ok {
		t.Fatalf("build 1 is handed to the orchestrator: %+v", f.renders.sent)
	}
	if string(sent) != string(f.store.builds[1].Request) {
		t.Error("the stored request is exactly the command sent")
	}
	got := jsonObject(t, sent)
	kit, _ := json.Marshal(domain.ReferenceKit{Outline: 2})
	if !reflect.DeepEqual(got["kit"], any(jsonObject(t, kit))) {
		t.Errorf("the kit is sent as the project picked it: %v", got["kit"])
	}
	delete(got, "kit")
	if want := jsonObject(t, []byte(shotOneCommand)); !reflect.DeepEqual(got, want) {
		gotRaw, _ := json.Marshal(got)
		t.Errorf("render_shot payload\n got %s\nwant %s", gotRaw, shotOneCommand)
	}
	b := f.store.builds[1]
	row := f.store.shots[1][0]
	if b.Status != domain.BuildPending || b.ShotID != "SH-001" || b.ShotVersion != 1 || b.Version != 1 || b.RenderHash != st.built.RenderHashes["SH-001"] {
		t.Errorf("build row %+v", b)
	}
	if row.BuildNo == nil || *row.BuildNo != 1 || row.RenderStatus != domain.BuildPending {
		t.Errorf("the shot row points at the build: %+v", row)
	}
	if st.Shots[0].Status != domain.ShotRendering || st.Shots[0].Build == nil || st.Shots[0].Build.BuildNo != 1 {
		t.Errorf("screen after render: %+v", st.Shots[0])
	}

	if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.Is(err, domain.ErrAnimationBuildRunning) {
		t.Errorf("a second render while the first runs: %v", err)
	}
	// A render waiting in rendering's queue never times out: it still blocks a second one hours later.
	f.desk.now = func() time.Time { return time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC) }
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.Is(err, domain.ErrAnimationBuildRunning) {
		t.Errorf("a second render while the first still waits in the queue: %v", err)
	}
	// Once rendering started it, the timeout counts from the start.
	f.store.now = f.desk.now()
	if err := f.desk.BuildResult(ctx, "p1", 1, domain.AnimationBuildResult{Status: domain.BuildRunning}); err != nil {
		t.Fatalf("rendering starts the render: %v", err)
	}
	if b := f.store.builds[1]; b.Status != domain.BuildRunning || b.StartedAt == nil {
		t.Errorf("a started render is running with its start time: %+v", b)
	}
	if row := f.store.shots[1][0]; row.RenderStatus != domain.BuildRunning {
		t.Errorf("the shot row follows its started render: %+v", row)
	}
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.Is(err, domain.ErrAnimationBuildRunning) {
		t.Errorf("a second render while the first has just started: %v", err)
	}
	// Past the timeout since its start with no outcome, the shot can render again, at its next version.
	f.desk.now = func() time.Time { return time.Date(2026, 12, 6, 15, 36, 0, 0, time.UTC) }
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
		t.Fatalf("render after the timeout: %v", err)
	}
	again := jsonObject(t, f.renders.sent[2])
	if again["shot_version"] != float64(2) || again["output"].(map[string]any)["name"] != "SH-001_v2" {
		t.Errorf("the next render takes the next shot version: %v", again["output"])
	}
}

func TestAnimationCancelRenderFreesTheShotAndRefusesTheLateOutcome(t *testing.T) {
	ctx := context.Background()
	for _, started := range []bool{false, true} {
		f := draftWithTimeline(t)
		if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
			t.Fatal(err)
		}
		if started {
			if err := f.desk.BuildResult(ctx, "p1", 1, domain.AnimationBuildResult{Status: domain.BuildRunning}); err != nil {
				t.Fatal(err)
			}
		}
		st, err := f.desk.CancelRender(ctx, "p1", 1)
		if err != nil {
			t.Fatalf("started=%v: cancel: %v", started, err)
		}
		if b := f.store.builds[1]; b.Status != domain.BuildCancelled {
			t.Errorf("started=%v: the render is cancelled: %+v", started, b)
		}
		if len(f.rendering.cancelled) != 1 || f.rendering.cancelled[0] != 1 {
			t.Errorf("started=%v: rendering is told to stop render 1 once: %v", started, f.rendering.cancelled)
		}
		if st.Shots[0].Status != domain.ShotTimelineReady || st.Shots[0].Error != "" || st.Shots[0].Build.Status != domain.BuildCancelled {
			t.Errorf("started=%v: the shot leaves rendering without an error: %+v", started, st.Shots[0])
		}
		late := domain.AnimationBuildResult{Status: domain.BuildReady, VideoPath: "/shared/p1/animation/v1/shots/SH-001_v1.mp4",
			PosterPath: "/shared/p1/animation/v1/shots/SH-001_v1.png", SourcePath: "/shared/p1/animation/v1/shots/SH-001_v1.json", DurationSeconds: 5}
		if err := f.desk.BuildResult(ctx, "p1", 1, late); !errors.Is(err, domain.ErrAnimationBuildFinished) {
			t.Errorf("started=%v: the outcome after a cancel is refused: %v", started, err)
		}
		if err := f.desk.BuildResult(ctx, "p1", 1, domain.AnimationBuildResult{Status: domain.BuildRunning}); !errors.Is(err, domain.ErrAnimationBuildFinished) {
			t.Errorf("started=%v: a start after a cancel is refused: %v", started, err)
		}
		if _, err := f.desk.CancelRender(ctx, "p1", 1); !errors.Is(err, domain.ErrAnimationBuildFinished) {
			t.Errorf("started=%v: a second cancel: %v", started, err)
		}
		if _, err := f.desk.CancelRender(ctx, "p1", 99); !errors.Is(err, domain.ErrUnknownAnimationBuild) {
			t.Errorf("started=%v: an unknown render: %v", started, err)
		}
		if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
			t.Fatalf("started=%v: render again after the cancel: %v", started, err)
		}
		if got := jsonObject(t, f.renders.sent[2]); got["shot_version"] != float64(2) {
			t.Errorf("started=%v: the next render takes the next shot version: %v", started, got["shot_version"])
		}
	}
}

func TestAnimationCancelRenderChangesNothingWhenRenderingDoesNotTakeTheStop(t *testing.T) {
	ctx := context.Background()
	f := draftWithTimeline(t)
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
		t.Fatal(err)
	}
	f.rendering.cancelErr = fmt.Errorf("%w: connection refused", ErrShotRenderStopFailed)
	_, err := f.desk.CancelRender(ctx, "p1", 1)
	if !errors.Is(err, ErrShotRenderStopFailed) || !errors.Is(err, ErrRenderingFailed) {
		t.Fatalf("a stop rendering did not take is a rendering failure: %v", err)
	}
	if b := f.store.builds[1]; b.Status != domain.BuildPending {
		t.Errorf("the render stays as it was: %+v", b)
	}
	if row := f.store.shots[1][0]; row.RenderStatus != domain.BuildPending {
		t.Errorf("the shot row stays rendering: %+v", row)
	}
	f.rendering.cancelErr = nil
	if _, err := f.desk.CancelRender(ctx, "p1", 1); err != nil {
		t.Fatalf("the Creator can cancel again once rendering answers: %v", err)
	}
}

func TestAnimationCancelRenderOfAFinishedRenderDoesNotReachRendering(t *testing.T) {
	ctx := context.Background()
	f := draftWithTimeline(t)
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
		t.Fatal(err)
	}
	if err := f.desk.BuildResult(ctx, "p1", 1, domain.AnimationBuildResult{Status: domain.BuildFailed, Error: "hỏng"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.desk.CancelRender(ctx, "p1", 1); !errors.Is(err, domain.ErrAnimationBuildFinished) {
		t.Errorf("a finished render cannot be cancelled: %v", err)
	}
	if len(f.rendering.cancelled) != 0 {
		t.Errorf("rendering is not told to stop a finished render: %v", f.rendering.cancelled)
	}
}

func TestAnimationRenderOfAStaticShotHasNoTracks(t *testing.T) {
	f := draftWithTimeline(t)
	if _, err := f.desk.Render(context.Background(), "p1", "SH-002"); err != nil {
		t.Fatal(err)
	}
	got := jsonObject(t, f.renders.sent[1])
	if tr, ok := got["tracks"].([]any); !ok || len(tr) != 0 || got["duration_seconds"] != float64(2) {
		t.Errorf("static shot payload: tracks %v duration %v", got["tracks"], got["duration_seconds"])
	}
}

func TestAnimationRenderGates(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.Is(err, domain.ErrTimelineIncomplete) {
		t.Errorf("no parameters yet: %v", err)
	}
	if _, err := f.desk.Render(ctx, "p1", "SH-404"); !errors.Is(err, domain.ErrUnknownAnimationShot) {
		t.Errorf("unknown shot: %v", err)
	}

	f = draftWithTimeline(t)
	f.store.shots[1][0].InputHash = "a.b.c"
	var blocked *domain.ShotRenderChecksError
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.As(err, &blocked) || !errors.Is(err, domain.ErrAnimationChecksFailed) ||
		len(blocked.Checks) != 1 || blocked.Checks[0].Code != domain.ANTimelineStale {
		t.Errorf("a stale timeline blocks the render: %v", err)
	}

	f = draftWithTimeline(t)
	f.store.productions = append(f.store.productions, domain.AssetProduction{Version: 2,
		SourceVersions: domain.AssetProductionSourceVersions{AssetManifest: 4, MotionSpec: 2, Storyboard: 3}})
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.Is(err, domain.ErrAnimationInputsOutdated) {
		t.Errorf("older pins: %v", err)
	}
	if len(f.store.builds) != 0 || len(f.renders.sent) != 0 {
		t.Error("a refused render records and sends nothing")
	}
}

func TestAnimationRenderTheOrchestratorRefusesIsRecordedFailed(t *testing.T) {
	ctx := context.Background()
	f := draftWithTimeline(t)
	f.renders.err = errors.New("orchestrator POST /internal/v1/projects/p1/shot-render: trả 503")
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.Is(err, domain.ErrShotRenderRequestFailed) || !strings.Contains(err.Error(), "503") {
		t.Fatalf("want ErrShotRenderRequestFailed naming the cause, got %v", err)
	}
	if b := f.store.builds[1]; b.Status != domain.BuildFailed || !strings.Contains(b.Error, "không gửi được lệnh render tới orchestrator") {
		t.Errorf("the build is recorded failed: %+v", b)
	}
	st, err := f.desk.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Shots[0].Status != domain.ShotNeedsFix || !strings.Contains(st.Shots[0].Error, "503") {
		t.Errorf("the shot shows the failed render: %+v", st.Shots[0])
	}
}

func TestAnimationRenderShotsSkipsShotsThatCannotRender(t *testing.T) {
	ctx := context.Background()
	f := newAnimationDesk()
	if _, err := f.desk.Refresh(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{nil, {"SH-404"}, {"SH-002", "SH-002"}} {
		if _, err := f.desk.RenderShots(ctx, "p1", bad); !errors.Is(err, domain.ErrInvalidEdit) {
			t.Errorf("%v: want ErrInvalidEdit, got %v", bad, err)
		}
	}
	st, err := f.desk.RenderShots(ctx, "p1", []string{"SH-001", "SH-002"})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Skipped) != 1 || st.Skipped[0] != (RenderSkip{ShotID: "SH-001", Code: "timeline_incomplete"}) {
		t.Errorf("skipped %+v", st.Skipped)
	}
	if len(f.renders.sent) != 1 || jsonObject(t, f.renders.sent[1])["shot_id"] != "SH-002" {
		t.Errorf("only SH-002 is sent: %v", f.renders.sent)
	}
	raw, _ := json.Marshal(st)
	if body := jsonObject(t, raw); body["skipped"] == nil || body["shots"] == nil {
		t.Errorf("the answer is the screen with skipped: %s", raw)
	}
	st, err = f.desk.RenderShots(ctx, "p1", []string{"SH-002"})
	if err != nil || len(st.Skipped) != 1 || st.Skipped[0].Code != "build_running" {
		t.Errorf("a running render is skipped: %+v %v", st, err)
	}
}

// Failure messages of a render_shot rendering rejected for staging issues, as
// rendering words them.
const (
	overlapRejection = "timeline của SH-001 còn lỗi: placement_overlap: extra_placements: AST-B đặt thêm che 31% hình AST-A ở đầu shot " +
		"(tính theo hộp nhỏ hơn; tối đa 25%); chọn ô khác cho AST-B"
	attachPartRejection = "timeline của SH-001 còn lỗi: attach_part_missing: extra_placements: attach_to gắn vào bộ phận “head” của AST-A, " +
		"nhưng AST-A không vẽ ra bộ phận này ở đầu shot (không có <Part> hay xương của <Person> tên đó); chọn bộ phận khác hoặc để part rỗng (gắn vào cả tài sản)"
)

func TestAnimationRenderRejectedForStagingIsAStep13ErrorThatBlocksRenderingAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		message string
		code    string
		words   []string
	}{
		"placement_overlap":   {overlapRejection, domain.ANPlacementOverlap, []string{"AST-B", "AST-A", "31%", "Sửa ở bước 13."}},
		"attach_part_missing": {attachPartRejection, domain.ANAttachPart, []string{"“head”", "AST-A", "Sửa ở bước 13."}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f := draftWithTimeline(t)
			if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
				t.Fatal(err)
			}
			if err := f.desk.BuildResult(ctx, "p1", 1, domain.AnimationBuildResult{Status: domain.BuildFailed, Error: tc.message}); err != nil {
				t.Fatal(err)
			}
			st, err := f.desk.State(ctx, "p1")
			if err != nil {
				t.Fatal(err)
			}
			shot := st.Shots[0]
			var found *domain.AnimationCheck
			for i, c := range shot.Checks {
				if c.Code == domain.ANRenderFailed {
					t.Errorf("a staging rejection is not a generic render failure: %+v", c)
				}
				if c.Code == tc.code {
					found = &shot.Checks[i]
				}
			}
			if found == nil || found.Level != domain.AnimationLevelError {
				t.Fatalf("want a %s error, got %+v", tc.code, shot.Checks)
			}
			for _, w := range tc.words {
				if !strings.Contains(found.Text, w) {
					t.Errorf("the item lacks %q: %s", w, found.Text)
				}
			}
			if shot.FixStep == nil || *shot.FixStep != AnimationFixMotion {
				t.Errorf("the shot is fixed at step 13, got %v", shot.FixStep)
			}
			var blocked *domain.ShotRenderChecksError
			if _, err := f.desk.Render(ctx, "p1", "SH-001"); !errors.As(err, &blocked) || blocked.Checks[0].Code != tc.code {
				t.Fatalf("rendering the same timeline again is refused: %v", err)
			}
			if len(f.renders.sent) != 1 {
				t.Errorf("no second render_shot is sent: %d", len(f.renders.sent))
			}

			if _, err := f.desk.EditTimeline(ctx, "p1", "SH-001", TimelineEdit{Tracks: tracks(map[string]any{"to_position": "center", "arc": 0.3})}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
				t.Errorf("a changed timeline may render again: %v", err)
			}
		})
	}
}

func TestAnimationRenderRejectedForStagingAndMoreKeepsTheRenderFailure(t *testing.T) {
	ctx := context.Background()
	f := draftWithTimeline(t)
	if _, err := f.desk.Render(ctx, "p1", "SH-001"); err != nil {
		t.Fatal(err)
	}
	msg := overlapRejection + "; params_invalid (ACT-001): to_position lạ"
	if err := f.desk.BuildResult(ctx, "p1", 1, domain.AnimationBuildResult{Status: domain.BuildFailed, Error: msg}); err != nil {
		t.Fatal(err)
	}
	st, err := f.desk.State(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{}
	for _, c := range st.Shots[0].Checks {
		codes = append(codes, c.Code)
	}
	joined := strings.Join(codes, ",")
	if !strings.Contains(joined, domain.ANPlacementOverlap+","+domain.ANRenderFailed) {
		t.Errorf("the overlap comes first, then the render failure for the rest: %v", codes)
	}
}
