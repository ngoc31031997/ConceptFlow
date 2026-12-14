import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within, act } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { AnimationProductionStepPage } from "../../src/pages/AnimationProductionStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type {
  AiRun,
  AnimationInputView,
  AnimationProductionState,
  AnimationShot,
} from "../../src/api/client";
import type { ProgressMessage, Project } from "../../src/types";

function Where() {
  const l = useLocation();
  return <span data-testid="where">{l.pathname}</span>;
}

const input = (
  name: AnimationInputView["input"],
  file: string,
  step: number,
  over: Partial<AnimationInputView> = {},
): AnimationInputView => ({
  input: name,
  file,
  step,
  version: 1,
  latest_version: 1,
  value: "",
  latest_value: "",
  state: "locked",
  ...over,
});

const INPUTS: AnimationInputView[] = [
  input("asset_production", "asset-production.json", 15),
  input("motion_spec", "motion-spec.json", 13),
  input("storyboard", "storyboard.json", 11),
  input("kit", "kit tham chiếu", 8, {
    version: 0,
    latest_version: 0,
    value: "abc",
    latest_value: "abc",
  }),
  input("render_settings", "cài đặt render", 0, {
    version: 0,
    latest_version: 0,
    value: "1080p60",
    latest_value: "1080p60",
  }),
];

function shot(id: string, over: Partial<AnimationShot> = {}): AnimationShot {
  return {
    shot_id: id,
    asset_ids: ["AST-BH-001"],
    render_path: "",
    status: "not_started",
    review_note: "",
    version: 0,
    is_static: false,
    duration_seconds: 5,
    rendered_duration_seconds: 0,
    used_assets: [],
    timeline: {
      extra_placements: [],
      tracks: [
        {
          action_id: "ACT-001",
          target_asset_id: "AST-BH-001",
          part: "",
          type: "scale",
          start_time_seconds: 0,
          end_time_seconds: 5,
          easing: "linear",
          to_state: "",
          params: null,
        },
      ],
    },
    error: "",
    creator_fields: [],
    checks: [],
    build: null,
    video_url: "",
    preview_url: "",
    fix_step: null,
    param_sources: {},
    extra_placements_source: "",
    ...over,
  };
}

const FILLED = {
  extra_placements: [],
  tracks: [{ ...shot("x").timeline.tracks[0], params: { to_scale: 1.3 } }],
};

const RENDERED = shot("SH-001", {
  status: "ready_for_review",
  version: 2,
  rendered_duration_seconds: 5,
  timeline: FILLED,
  video_url: "/v1/projects/p1/animation/v1/shots/SH-001_v2.mp4",
  preview_url: "/v1/projects/p1/animation/v1/shots/SH-001_v2.png",
});
const EMPTY_SHOT = shot("SH-002");
const READY = shot("SH-003", { status: "timeline_ready", timeline: FILLED });

function screenState(over: Partial<AnimationProductionState> = {}): AnimationProductionState {
  return {
    inputs: INPUTS,
    can_run: true,
    run_blocker: "",
    render_settings: {
      quality: "1080p60",
      width: 1920,
      height: 1080,
      fps: 60,
      container: "mp4",
      codec: "h264",
    },
    status: "draft",
    version: 1,
    revision: 1,
    shots: [RENDERED, EMPTY_SHOT, READY],
    rendered_count: 1,
    total: 3,
    checks: [],
    error_count: 0,
    warning_count: 0,
    blockers: ["SH-002 chưa render."],
    can_lock: false,
    locked_version: 0,
    locked_at: null,
    versions: [],
    model: "",
    default_model: "claude",
    models: [],
    ...over,
  };
}

const PROJECT = {
  id: "p1",
  status: "draft",
  flow_step: 3,
  run_state: "idle",
} as unknown as Project;

function renderPage(url = "/projects/p1/animation-production") {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={[url]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route
                path="/projects/:id/animation-production"
                element={<AnimationProductionStepPage />}
              />
              <Route path="*" element={null} />
            </Routes>
            <Where />
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

let current: AnimationProductionState;
/** The progress listener the page subscribed, to push messages as rendering would. */
let pushProgress: ((msg: ProgressMessage) => void) | null;

beforeEach(() => {
  current = screenState();
  pushProgress = null;
  vi.spyOn(apiClient, "subscribeProgress").mockImplementation((_id, onMessage) => {
    pushProgress = onMessage;
    return () => {
      pushProgress = null;
    };
  });
  vi.spyOn(apiClient, "getProject").mockResolvedValue(PROJECT);
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("not read"));
  vi.spyOn(apiClient, "getAnimationProduction").mockImplementation(async () => current);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
    defaultChannel: "api",
    stepChannels: {},
    effective: {},
  });
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("AnimationProductionStepPage", () => {
  it("opens the shot step 17 sent with its note filled in", async () => {
    current = screenState({ shots: [shot("SH-001", { status: "needs_fix" })] });
    renderPage("/projects/p1/animation-production?shot=SH-001&fix_note=SR-001%3A+nhanh");
    expect((await screen.findByTestId("an-fix-request")).textContent).toContain("SR-001: nhanh");
    const note = await screen.findByTestId("an-shot-SH-001-ai-dialog-note");
    expect((note as HTMLTextAreaElement).value).toBe("SR-001: nhanh");
  });

  it("says it cannot run and opens the step that is missing", async () => {
    current = screenState({
      status: "empty",
      can_run: false,
      run_blocker: "asset-production.json chưa chốt ở bước 15",
      shots: [],
      total: 0,
      rendered_count: 0,
      render_settings: null,
      inputs: [
        input("asset_production", "asset-production.json", 15, { state: "missing", version: 0 }),
      ],
    });
    renderPage();
    expect(await screen.findByTestId("an-run-blocker")).toHaveTextContent(
      "Chưa chạy được: asset-production.json chưa chốt ở bước 15",
    );
    expect(screen.queryByTestId("an-start")).toBeNull();
    fireEvent.click(screen.getByTestId("an-input-open-asset_production"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/asset-production");
  });

  it("shows the shots with their video, status and the render settings", async () => {
    renderPage();
    expect(await screen.findByTestId("an-shot-SH-001-status")).toHaveTextContent("đã render");
    expect(screen.getByTestId("an-shot-SH-002-status")).toHaveTextContent("chưa có timeline");
    fireEvent.click(screen.getByTestId("an-shot-SH-001-play"));
    expect(screen.getByTestId("an-video").getAttribute("src")).toContain(
      "/v1/projects/p1/animation/v1/shots/SH-001_v2.mp4",
    );
    expect(screen.getByTestId("an-lock")).toBeDisabled();
    expect(screen.getByTestId("an-blockers")).toHaveTextContent("SH-002 chưa render.");
  });

  it("sends the ready shots to render and lists the ones left out", async () => {
    const send = vi.spyOn(apiClient, "renderAnimationShots").mockImplementation(async () => ({
      ...current,
      skipped: [{ shot_id: "SH-003", code: "checks_failed" }],
    }));
    renderPage();
    fireEvent.click(await screen.findByTestId("an-render-all"));
    expect(await screen.findByTestId("an-skipped")).toHaveTextContent(
      "SH-003: còn lỗi máy kiểm chặn render",
    );
    expect(send).toHaveBeenCalledWith("p1", ["SH-003"]);
  });

  it("shows a refused render beside its shot", async () => {
    vi.spyOn(apiClient, "renderAnimationShot").mockRejectedValue(
      new apiClient.ApiError(
        "không gửi được lệnh render tới orchestrator",
        undefined,
        undefined,
        502,
      ),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-003-render"));
    expect(await screen.findByTestId("an-shot-SH-003-errors")).toHaveTextContent(
      "không gửi được lệnh render",
    );
  });

  it("asks before rendering an already rendered shot again", async () => {
    const send = vi.spyOn(apiClient, "renderAnimationShot").mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-001-render"));
    expect(send).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("an-shot-SH-001-render-dialog-confirm"));
    await waitFor(() => expect(send).toHaveBeenCalledWith("p1", "SH-001"));
  });

  it("reads the screen again while a shot renders", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    current = screenState({
      shots: [shot("SH-001", { status: "rendering", timeline: FILLED })],
      total: 1,
    });
    renderPage();
    expect(await screen.findByTestId("an-shot-SH-001-status")).toHaveTextContent("đang render");
    current = screenState({ shots: [RENDERED], total: 1 });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(3500);
    });
    expect(screen.getByTestId("an-shot-SH-001-status")).toHaveTextContent("đã render");
  });

  it("shows a queued render's place and a running render's live percent", async () => {
    const build = (n: number, over: Partial<NonNullable<AnimationShot["build"]>>) => ({
      build_no: n,
      status: "pending" as const,
      requested_at: "2026-12-12T01:00:00Z",
      started_at: null,
      finished_at: null,
      queue_ahead: 0,
      ...over,
    });
    current = screenState({
      shots: [
        shot("SH-001", {
          status: "rendering",
          timeline: FILLED,
          build: build(7, { status: "running", started_at: "2026-12-12T01:05:00Z" }),
        }),
        shot("SH-002", {
          status: "rendering",
          timeline: FILLED,
          build: build(8, { queue_ahead: 3 }),
        }),
      ],
      total: 2,
    });
    renderPage();
    expect(await screen.findByTestId("an-shot-SH-001-stage")).toHaveTextContent("đang dựng");
    expect(screen.getByTestId("an-shot-SH-001-status")).toHaveTextContent("đang render");
    // A render still in rendering's queue is waiting, not rendering.
    expect(screen.getByTestId("an-shot-SH-002-status")).toHaveTextContent("chờ dựng");
    expect(screen.getByTestId("an-shot-SH-002-status")).not.toHaveTextContent("đang render");
    expect(screen.getByTestId("an-shot-SH-002-stage")).toHaveTextContent("còn 3 bản trước");
    await waitFor(() => expect(pushProgress).not.toBeNull());
    act(() => {
      pushProgress?.({
        project_id: "p1",
        step: "render_shot",
        status: "in_progress",
        shot_id: "SH-001",
        build_no: 7,
        render_percent: 42,
      });
      // Another step's progress and an older render of the shot change nothing.
      pushProgress?.({
        project_id: "p1",
        step: "render_scenes",
        status: "in_progress",
        render_percent: 9,
      });
      pushProgress?.({
        project_id: "p1",
        step: "render_shot",
        status: "in_progress",
        build_no: 3,
        render_percent: 99,
      });
    });
    const stage = screen.getByTestId("an-shot-SH-001-stage");
    expect(stage).toHaveTextContent("đang dựng 42%");
    expect(within(stage).getByRole("progressbar")).toHaveAttribute("aria-valuenow", "42");
    expect(screen.getByTestId("an-shot-SH-002-stage")).not.toHaveTextContent("%");
  });

  it("asks before cancelling a shot's render and shows the shot freed", async () => {
    current = screenState({
      shots: [
        shot("SH-001", {
          status: "rendering",
          timeline: FILLED,
          build: {
            build_no: 9,
            status: "pending",
            requested_at: "2026-12-12T01:00:00Z",
            started_at: null,
            finished_at: null,
            queue_ahead: 2,
          },
        }),
        shot("SH-002", { timeline: FILLED }),
      ],
      total: 2,
    });
    const freed = screenState({
      shots: [shot("SH-001", { timeline: FILLED }), shot("SH-002", { timeline: FILLED })],
      total: 2,
    });
    const cancel = vi
      .spyOn(apiClient, "cancelAnimationRender")
      .mockImplementation(async () => freed);
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-001-cancel"));
    expect(screen.queryByTestId("an-shot-SH-002-cancel")).toBeNull();
    expect(cancel).not.toHaveBeenCalled();
    expect(screen.getByTestId("an-shot-SH-001-cancel-dialog")).toHaveTextContent("đang chờ dựng");
    fireEvent.click(screen.getByTestId("an-shot-SH-001-cancel-dialog-confirm"));
    await waitFor(() => expect(cancel).toHaveBeenCalledWith("p1", 9));
    await waitFor(() => expect(screen.queryByTestId("an-shot-SH-001-cancel")).toBeNull());
  });

  it("runs the AI on one shot and previews the builder's errors before applying", async () => {
    const run: AiRun = {
      id: "r1",
      project_id: "p1",
      label: "Tạo timeline SH-002",
      channel: "api",
      status: "ready",
      method: "POST",
      path: "/v1/projects/p1/animation-production/shots/SH-002/generate",
      body: '{"note":""}',
      prompt: "prompt",
      reply: "{}",
      preview: {
        shot_id: "SH-002",
        timeline: {
          extra_placements: [],
          tracks: [{ action_id: "ACT-001", params: { to_scale: 2 } }],
        },
        checks: [],
        creator_kept: [],
        render_errors: [
          { code: "part_missing", action_id: "ACT-001", text: "Part “arm” không có trong code." },
        ],
        revision: 1,
      },
      error: "",
      created_at: "",
      updated_at: "",
    };
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(run);
    const apply = vi
      .spyOn(apiClient, "applyAiRun")
      .mockResolvedValue({ run: { ...run, status: "applied" }, state: current });
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-002-generate"));
    const dialog = screen.getByTestId("an-shot-SH-002-ai-dialog");
    fireEvent.click(within(dialog).getByTestId("an-shot-SH-002-ai-dialog-run"));
    expect(await within(dialog).findByTestId("an-run-errors")).toHaveTextContent(
      "Part “arm” không có trong code.",
    );
    expect(within(dialog).queryByTestId("an-run-still")).toBeNull();
    expect(start.mock.calls[0][2].request.path).toBe(run.path);
    expect(apply).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByTestId("an-shot-SH-002-ai-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "r1"));
  });

  it("queues the shots that need AI and opens the next one only after the current run is applied", async () => {
    current = screenState({ shots: [RENDERED, EMPTY_SHOT, shot("SH-003")] });
    const runOf = (path: string): AiRun => ({
      id: path,
      project_id: "p1",
      label: "run",
      channel: "api",
      status: "ready",
      method: "POST",
      path,
      body: "",
      prompt: "prompt",
      reply: "{}",
      preview: {
        shot_id: "x",
        timeline: { extra_placements: [], tracks: [] },
        checks: [],
        creator_kept: [],
        still_png_base64: "AAAA",
        revision: 1,
      },
      error: "",
      created_at: "",
      updated_at: "",
    });
    const start = vi
      .spyOn(apiClient, "startAiRun")
      .mockImplementation(async (_service, _project, run) => runOf(run.request.path));
    vi.spyOn(apiClient, "applyAiRun").mockImplementation(async (_service, _project, id) => ({
      run: { ...runOf(id), status: "applied" },
      state: current,
    }));
    renderPage();
    fireEvent.click(await screen.findByTestId("an-generate"));
    const first = await screen.findByTestId("an-shot-SH-002-ai-dialog");
    expect(await within(first).findByTestId("an-run-still")).toBeInTheDocument();
    expect(start).toHaveBeenCalledTimes(1);
    fireEvent.click(within(first).getByTestId("an-shot-SH-002-ai-dialog-apply"));
    await waitFor(() => expect(start).toHaveBeenCalledTimes(2));
    expect(start.mock.calls[1][2].request.path).toBe(
      "/v1/projects/p1/animation-production/shots/SH-003/generate",
    );
  });

  it("shows where each action's parameters and the extra placements came from", async () => {
    const SOURCED = shot("SH-004", {
      status: "timeline_ready",
      timeline: {
        extra_placements: [{ asset_id: "AST-BH-002", position: "trái", angle: "", state: "" }],
        tracks: [
          { ...shot("x").timeline.tracks[0], action_id: "ACT-001", params: { to_scale: 1.3 } },
          { ...shot("x").timeline.tracks[0], action_id: "ACT-002", params: { to_scale: 2 } },
        ],
      },
      param_sources: { "ACT-001": "motion_spec", "ACT-002": "creator" },
      extra_placements_source: "motion_spec",
    });
    current = screenState({ shots: [SOURCED] });
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-004-view"));
    const dialog = await screen.findByTestId("an-timeline-dialog");
    expect(within(dialog).getByText("từ bước 13")).toBeInTheDocument();
    expect(within(dialog).getByText("Creator sửa ở bước 16")).toBeInTheDocument();
    expect(dialog).toHaveTextContent("Đặt thêm (từ bước 13)");
  });

  it("offers the AI only for shots missing parameters or with an error", async () => {
    current = screenState({
      shots: [
        RENDERED,
        EMPTY_SHOT,
        READY,
        shot("SH-004", {
          status: "needs_fix",
          timeline: FILLED,
          checks: [
            {
              code: "AN-OVERLAP",
              level: "error",
              shot_id: "SH-004",
              action_id: "",
              text: "Hai action chồng nhau.",
            },
          ],
        }),
      ],
    });
    renderPage();
    expect(await screen.findByTestId("an-generate")).toHaveTextContent(
      "AI cho shot thiếu tham số / lỗi · 2",
    );
    expect(screen.getByTestId("an-shot-SH-002-generate")).toBeInTheDocument();
    expect(screen.getByTestId("an-shot-SH-004-generate")).toBeInTheDocument();
    expect(screen.queryByTestId("an-shot-SH-003-generate")).toBeNull();
    expect(screen.queryByTestId("an-shot-SH-001-generate")).toBeNull();
  });

  it("says when no shot needs the AI", async () => {
    current = screenState({ shots: [RENDERED, READY] });
    renderPage();
    expect(await screen.findByTestId("an-ai-none")).toHaveTextContent("Không shot nào cần AI");
    expect(screen.queryByTestId("an-shot-SH-003-generate")).toBeNull();
  });

  it("shows the server's refusal when a shot with all parameters is sent to the AI", async () => {
    const message = "Shot SH-002 đã đủ tham số và không có lỗi nên không cần AI.";
    const run: AiRun = {
      id: "r9",
      project_id: "p1",
      label: "Tạo timeline SH-002",
      channel: "api",
      status: "failed",
      method: "POST",
      path: "/v1/projects/p1/animation-production/shots/SH-002/generate",
      body: '{"note":""}',
      prompt: "",
      reply: "",
      preview: null,
      error: message,
      created_at: "",
      updated_at: "",
    };
    vi.spyOn(apiClient, "startAiRun").mockResolvedValue(run);
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-002-generate"));
    const dialog = screen.getByTestId("an-shot-SH-002-ai-dialog");
    fireEvent.click(within(dialog).getByTestId("an-shot-SH-002-ai-dialog-run"));
    expect(await within(dialog).findByTestId("an-shot-SH-002-ai-dialog-error")).toHaveTextContent(
      message,
    );
  });

  it("saves the timeline on apply, says to render it, and does not render", async () => {
    const run: AiRun = {
      id: "r2",
      project_id: "p1",
      label: "Tạo timeline SH-002",
      channel: "api",
      status: "ready",
      method: "POST",
      path: "/v1/projects/p1/animation-production/shots/SH-002/generate",
      body: '{"note":""}',
      prompt: "prompt",
      reply: "{}",
      preview: {
        shot_id: "SH-002",
        timeline: {
          extra_placements: [],
          tracks: [{ action_id: "ACT-001", params: { to_scale: 2 } }],
        },
        checks: [],
        creator_kept: [],
        motion_kept: [],
        still_png_base64: "AAAA",
        revision: 1,
      },
      error: "",
      created_at: "",
      updated_at: "",
    };
    vi.spyOn(apiClient, "startAiRun").mockResolvedValue(run);
    const apply = vi
      .spyOn(apiClient, "applyAiRun")
      .mockResolvedValue({ run: { ...run, status: "applied" }, state: current });
    const renderOne = vi.spyOn(apiClient, "renderAnimationShot");
    const renderMany = vi.spyOn(apiClient, "renderAnimationShots");
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-002-generate"));
    const dialog = screen.getByTestId("an-shot-SH-002-ai-dialog");
    fireEvent.click(within(dialog).getByTestId("an-shot-SH-002-ai-dialog-run"));
    await within(dialog).findByTestId("an-run-preview");
    fireEvent.click(within(dialog).getByTestId("an-shot-SH-002-ai-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "r2"));
    expect(await screen.findByTestId("an-saved")).toHaveTextContent(
      "Đã lưu timeline SH-002. Chưa render: bấm «Render 1 shot» để dựng.",
    );
    expect(renderOne).not.toHaveBeenCalled();
    expect(renderMany).not.toHaveBeenCalled();
  });

  it("saves only the fields the Creator changed and refuses text that is not JSON", async () => {
    const save = vi
      .spyOn(apiClient, "saveAnimationTimeline")
      .mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("an-shot-SH-002-edit"));
    fireEvent.change(screen.getByTestId("an-edit-params-ACT-001"), {
      target: { value: "to_scale" },
    });
    fireEvent.click(screen.getByTestId("an-edit-dialog-confirm"));
    expect(await screen.findByTestId("an-edit-dialog-error")).toHaveTextContent(
      "ACT-001: không phải JSON hợp lệ.",
    );
    fireEvent.change(screen.getByTestId("an-edit-params-ACT-001"), {
      target: { value: '{"to_scale":2}' },
    });
    fireEvent.click(screen.getByTestId("an-edit-dialog-confirm"));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith("p1", "SH-002", {
        tracks: [{ action_id: "ACT-001", params: { to_scale: 2 } }],
      }),
    );
  });

  it("shows a locked version with only the lock block open and goes on to step 17", async () => {
    current = screenState({
      status: "locked",
      locked_version: 1,
      locked_at: "2026-12-06T10:40:00Z",
      shots: [RENDERED],
      total: 1,
      blockers: [],
    });
    renderPage();
    expect(await screen.findByTestId("an-locked")).toHaveTextContent("Đã chốt v1");
    expect(screen.getByTestId("an-unlock")).toBeInTheDocument();
    expect(screen.getByTestId("an-section-shots")).toHaveAttribute("data-state", "done");
    fireEvent.click(screen.getByTestId("an-lock-next"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/shot-review");
  });

  it("shows why the screen could not be loaded", async () => {
    vi.mocked(apiClient.getAnimationProduction).mockRejectedValue(
      new apiClient.ApiError("orchestrator không trả lời", undefined, undefined, 502),
    );
    renderPage();
    expect(await screen.findByTestId("an-load-error")).toHaveTextContent(
      "orchestrator không trả lời",
    );
  });
});
