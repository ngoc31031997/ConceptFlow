import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { MotionStepPage } from "../../src/pages/MotionStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { ManifestState, MotionShotView, MotionState } from "../../src/api/client";
import type { Project } from "../../src/types";
import { MotionRunPreview } from "../../src/components/motion/MotionShotFix";

vi.mock("../../src/hooks/useAiQueue", () => ({
  useAiQueue: () => ({
    available: true,
    providers: [],
    outdated: false,
    counts: { waiting: 0, running: 0, done: 0, failed: 0, paused: false },
    add: vi.fn(),
    items: {},
    autoApply: false,
  }),
}));

function Where() {
  const l = useLocation();
  return (
    <span data-testid="where">
      {l.pathname}
      {l.search}
    </span>
  );
}

function shot(
  id: string,
  beat: string,
  unit: string,
  over: Partial<MotionShotView> = {},
): MotionShotView {
  return {
    shot_id: id,
    beat_id: beat,
    unit_id: unit,
    frame_path: `storyboard/v3/${id}.png`,
    script_refs: ["b1.1", "b1.2"],
    is_static: false,
    duration_seconds: 5,
    start_state: { hero_position: "far" },
    actions: [
      {
        action_id: "ACT-001",
        target_asset_id: "AST-HERO-001",
        type: "translate",
        description: "đi vào",
        start_time_seconds: 0,
        end_time_seconds: 4.5,
        easing: "linear",
        part: "",
        to_state: "",
        params: { to_position: "center_right", arc: 0.2 },
      },
    ],
    extra_placements: [],
    end_state: { hero_position: "near" },
    narration_sync: [{ script_ref: "b1.1", sync_point_seconds: 0.5, purpose: "bắt đầu" }],
    transition_out: {
      type: "cut",
      target_shot_id: "SH-002",
      duration_seconds: 0,
      sequence_ref: "",
    },
    technical_risks: ["giữ ≥ 2 s"],
    creator_fields: [],
    checks: [],
    shot_asset_ids: ["AST-HERO-001"],
    ...over,
  };
}

const INPUTS: MotionState["inputs"] = [
  {
    input: "storyboard",
    file: "storyboard.json",
    step: 11,
    version: 3,
    latest_version: 3,
    state: "locked",
  },
  {
    input: "asset_manifest",
    file: "asset-manifest.json",
    step: 12,
    version: 2,
    latest_version: 2,
    state: "locked",
  },
  {
    input: "visual_concept",
    file: "visual-concept.json",
    step: 8,
    version: 1,
    latest_version: 1,
    state: "locked",
  },
  {
    input: "visual_sequence",
    file: "visual-sequence.json",
    step: 10,
    version: 2,
    latest_version: 2,
    state: "locked",
  },
  {
    input: "script",
    file: "script-final.json",
    step: 7,
    version: 4,
    latest_version: 4,
    state: "locked",
  },
];

function draftState(over: Partial<MotionState> = {}): MotionState {
  return {
    inputs: INPUTS,
    can_run: true,
    run_blocker: "",
    status: "draft",
    version: 1,
    revision: 3,
    beats: [
      { beat_id: "b1", state: "applied", shots: [shot("SH-001", "b1", "VP-001")] },
      {
        beat_id: "b2",
        state: "empty",
        shots: [
          shot("SH-002", "b2", "VP-002", {
            actions: [],
            extra_placements: [],
            narration_sync: [],
            transition_out: null,
            technical_risks: [],
          }),
        ],
      },
    ],
    timing: {
      total_duration_seconds: 10,
      total_planned_seconds: 10.5,
      units: [
        {
          unit_id: "VP-001",
          beat_id: "b1",
          shot_ids: ["SH-001"],
          narration_min_s: 4,
          planned_s: 5,
          duration_seconds: 5,
        },
        {
          unit_id: "VP-002",
          beat_id: "b2",
          shot_ids: ["SH-002"],
          narration_min_s: 4,
          planned_s: 5.5,
          duration_seconds: 5,
        },
      ],
    },
    checks: [
      {
        code: "MS-COVERAGE",
        level: "error",
        shot_id: "SH-002",
        beat_id: "b2",
        unit_id: "VP-002",
        text: "SH-002 của storyboard v3 chưa có chuyển động.",
      },
      {
        code: "MS-DURATION",
        level: "warning",
        shot_id: "",
        beat_id: "",
        unit_id: "",
        text: "Tổng 10 s, kế hoạch hình 10,5 s (lệch 5 %).",
      },
    ],
    error_count: 1,
    warning_count: 1,
    blockers: ["Còn 1 lỗi máy kiểm."],
    can_lock: false,
    locked_version: 0,
    locked_at: null,
    versions: [],
    model: "",
    default_model: "claude",
    models: [{ id: "claude", label: "Claude", local: false }],
    ...over,
  };
}

let motion: MotionState;

beforeEach(() => {
  motion = draftState();
  const project = {
    project_id: "p1",
    status: "draft",
    voice_language: "vi",
    scenes: [],
    flow_step: 3,
    run_state: "idle",
    video_output_mode: "long",
  } as Project;
  vi.spyOn(apiClient, "getLlmStatus").mockResolvedValue({
    enabled: true,
    provider: "hive",
    reason: "",
    models: [],
  });
  vi.spyOn(apiClient, "getProject").mockResolvedValue(project);
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("no"));
  vi.spyOn(apiClient, "getMotionSpec").mockImplementation(async () => motion);
  vi.spyOn(apiClient, "getAssetManifest").mockResolvedValue({
    assets: [
      {
        asset_id: "AST-HERO-001",
        name: "Hero",
        parts: [{ name: "arm", pivot: "vai" }],
        views: ["front", "side"],
        states: [{ state_id: "happy", description: "", used_by_shots: [] }],
      },
      { asset_id: "AST-TABLE-001", name: "Table", parts: [], states: [] },
    ],
  } as unknown as ManifestState);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
    defaultChannel: "api",
    stepChannels: {},
    effective: { visual_motion: "api" },
  });
  Element.prototype.scrollIntoView = vi.fn();
});

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function renderPage(entry = "/projects/p1/motion") {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={[entry]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route
                path="/projects/:id/motion"
                element={
                  <>
                    <MotionStepPage />
                    <Where />
                  </>
                }
              />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

describe("MotionStepPage", () => {
  it("is step 13 with inputs, beats, checks and lock top to bottom", async () => {
    renderPage();
    expect(await screen.findByTestId("ms-section-inputs")).toBeInTheDocument();
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Bước 13/21");
    const order = [
      "ms-section-inputs",
      "ms-section-beats",
      "ms-section-checks",
      "ms-section-lock",
    ].map((id) => screen.getByTestId(id));
    for (let i = 0; i < order.length - 1; i++) {
      expect(
        order[i].compareDocumentPosition(order[i + 1]) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    expect(screen.getByTestId("ms-chip-inputs")).toHaveTextContent("5/5 đã chốt");
  });

  it("shows each shot with duration, transition, sync marks with real script ids, risks and a checks row", async () => {
    renderPage();
    const card = await screen.findByTestId("ms-shot-SH-001");
    expect(within(card).getByTestId("ms-shot-SH-001-duration")).toHaveTextContent("5 s");
    expect(card).toHaveTextContent("→ cut");
    expect(card).toHaveTextContent("b1.1 @ 0,5 s");
    expect(card).toHaveTextContent("⚠ giữ ≥ 2 s");
    expect(card).toHaveTextContent("hero_position: far");
    expect(screen.getByTestId("ms-beat-b2-state")).toHaveTextContent("chưa có chuyển động");
    expect(screen.getByTestId("ms-checks")).toHaveTextContent("MS-COVERAGE");
    expect(screen.getByTestId("ms-generate")).toHaveTextContent("Soạn chuyển động · 1 beat");
    expect(screen.getByTestId("ms-lock")).toBeDisabled();
  });

  it("says why it cannot run and links to the step of a missing input", async () => {
    motion = draftState({
      status: "empty",
      can_run: false,
      run_blocker: "asset-manifest.json chưa chốt ở bước 12",
      inputs: INPUTS.map((i) =>
        i.input === "asset_manifest"
          ? { ...i, version: 0, latest_version: 0, state: "missing" as const }
          : i,
      ),
      beats: [],
      timing: null,
      checks: [],
    });
    renderPage();
    expect(await screen.findByTestId("ms-inputs-missing")).toHaveTextContent(
      "asset-manifest.json chưa chốt ở bước 12",
    );
    fireEvent.click(screen.getByTestId("ms-input-open-asset_manifest"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/asset-design");
  });

  it("shows the impact of a newer input before using it", async () => {
    motion = draftState({
      inputs: INPUTS.map((i) =>
        i.input === "storyboard" ? { ...i, latest_version: 4, state: "stale" as const } : i,
      ),
    });
    vi.spyOn(apiClient, "getMotionInputsImpact").mockResolvedValue({
      changes: [{ input: "storyboard", from: 3, to: 4 }],
      beats: ["b2"],
      shots_added: ["SH-003"],
      shots_removed: [],
      units_retimed: [],
    });
    const refresh = vi
      .spyOn(apiClient, "refreshMotionInputs")
      .mockImplementation(async () => draftState());
    renderPage();
    fireEvent.click(await screen.findByTestId("ms-input-use-storyboard"));
    expect(await screen.findByTestId("ms-impact")).toHaveTextContent("Shot mới: SH-003");
    expect(screen.getByTestId("ms-impact")).toHaveTextContent("b2");
    fireEvent.click(screen.getByTestId("ms-use-new-dialog-confirm"));
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
  });

  it("saves the whole shot from the edit dialog, with the transition pointing to the next shot", async () => {
    const save = vi.spyOn(apiClient, "saveMotionShot").mockImplementation(async () => motion);
    renderPage();
    fireEvent.click(await screen.findByTestId("ms-shot-SH-001-edit"));
    const dialog = await screen.findByTestId("ms-shot-dialog");
    fireEvent.change(within(dialog).getByTestId("ms-edit-duration"), { target: { value: "6" } });
    fireEvent.change(within(dialog).getByTestId("ms-edit-transition"), {
      target: { value: "fade" },
    });
    fireEvent.change(within(dialog).getByTestId("ms-edit-transition-seconds"), {
      target: { value: "0.5" },
    });
    fireEvent.click(within(dialog).getByTestId("ms-shot-dialog-confirm"));
    await waitFor(() => expect(save).toHaveBeenCalled());
    const [pid, shotId, fields] = save.mock.calls[0];
    expect(pid).toBe("p1");
    expect(shotId).toBe("SH-001");
    expect(fields.duration_seconds).toBe(6);
    expect(fields.transition_out).toEqual({
      type: "fade",
      target_shot_id: "SH-002",
      duration_seconds: 0.5,
      sequence_ref: "VP-002",
    });
    expect(fields.start_state).toEqual({ hero_position: "far" });
    expect(fields.actions[0].action_id).toBe("ACT-001");
  });

  it("shows each action's parameters and the extra placements on the shot card, and marks an action with none", async () => {
    motion = draftState();
    const sh = motion.beats[0].shots[0];
    sh.actions.push({ ...sh.actions[0], action_id: "ACT-002", type: "scale", params: {} });
    sh.extra_placements = [
      { asset_id: "AST-TABLE-001", position: "lower_right", angle: "", state: "" },
    ];
    renderPage();
    const list = await screen.findByTestId("ms-shot-SH-001-params");
    expect(list).toHaveTextContent("to_position: center_right · arc: 0.2");
    expect(within(list).getByText("chưa có tham số")).toBeInTheDocument();
    expect(list).toHaveTextContent("Đặt thêm AST-TABLE-001");
    expect(list).toHaveTextContent("Dưới phải");
  });

  it("saves edited parameters and an extra placement, clears params when the type changes, and says what it saved", async () => {
    const save = vi.spyOn(apiClient, "saveMotionShot").mockImplementation(async () => motion);
    renderPage();
    fireEvent.click(await screen.findByTestId("ms-shot-SH-001-edit"));
    const dialog = await screen.findByTestId("ms-shot-dialog");
    fireEvent.change(within(dialog).getByTestId("ms-edit-params-0-arc"), {
      target: { value: "0.4" },
    });
    fireEvent.click(within(dialog).getByTestId("ms-edit-add-placement"));
    fireEvent.change(within(dialog).getByLabelText("Vị trí"), {
      target: { value: "upper_right" },
    });
    fireEvent.click(within(dialog).getByTestId("ms-shot-dialog-confirm"));
    await waitFor(() => expect(save).toHaveBeenCalled());
    const fields = save.mock.calls[0][2];
    expect(fields.actions[0].params).toEqual({ to_position: "center_right", arc: 0.4 });
    expect(fields.extra_placements).toEqual([
      { asset_id: "AST-TABLE-001", position: "upper_right", angle: "", state: "" },
    ]);
    expect(await screen.findByTestId("ms-saved")).toHaveTextContent(
      "Đã lưu SH-001: 1/1 hành động có tham số, 1 chỗ đặt thêm.",
    );
  });

  it("drops the params of an action whose type is changed and shows what is still missing", async () => {
    const save = vi.spyOn(apiClient, "saveMotionShot").mockImplementation(async () => motion);
    renderPage();
    fireEvent.click(await screen.findByTestId("ms-shot-SH-001-edit"));
    const dialog = await screen.findByTestId("ms-shot-dialog");
    fireEvent.change(within(dialog).getByLabelText("Loại"), { target: { value: "scale" } });
    expect(within(dialog).getByTestId("ms-edit-params-0")).toBeInTheDocument();
    expect(within(dialog).queryByTestId("ms-edit-params-0-missing")).not.toBeInTheDocument();
    fireEvent.change(within(dialog).getByTestId("ms-edit-params-0-origin"), {
      target: { value: "top" },
    });
    expect(within(dialog).getByTestId("ms-edit-params-0-missing")).toHaveTextContent("to_scale");
    fireEvent.change(within(dialog).getByTestId("ms-edit-params-0-to_scale"), {
      target: { value: "2" },
    });
    fireEvent.click(within(dialog).getByTestId("ms-shot-dialog-confirm"));
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0][2].actions[0].params).toEqual({ origin: "top", to_scale: 2 });
  });

  it("opens an old action without params as empty fields and sends {} when untouched", async () => {
    motion = draftState();
    const old = motion.beats[0].shots[0];
    old.actions[0].params = {};
    const save = vi.spyOn(apiClient, "saveMotionShot").mockImplementation(async () => motion);
    renderPage();
    fireEvent.click(await screen.findByTestId("ms-shot-SH-001-edit"));
    const dialog = await screen.findByTestId("ms-shot-dialog");
    fireEvent.click(within(dialog).getByTestId("ms-shot-dialog-confirm"));
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0][2].actions[0].params).toEqual({});
  });

  it("opens the edit dialog straight from a finding and lists the shot's assets apart from the others", async () => {
    const finding: apiClient.MotionCheck = {
      code: "MS-ASSET-REF",
      level: "error",
      shot_id: "SH-001",
      beat_id: "b1",
      unit_id: "VP-001",
      text: "SH-001 · ACT-001 dùng AST-TABLE-001, không có trong shot ở storyboard v3.",
    };
    motion = draftState({ checks: [finding] });
    renderPage();
    const edit = await screen.findByTestId("ms-check-edit-0");
    expect(edit).toHaveTextContent("Sửa SH-001");
    fireEvent.click(edit);
    const dialog = await screen.findByTestId("ms-shot-dialog");
    expect(dialog).toHaveTextContent("Sửa chuyển động SH-001");
    const inShot = within(dialog).getByRole("group", { name: "Asset của shot" });
    expect(within(inShot).getByRole("option", { name: /AST-HERO-001/ })).toBeInTheDocument();
    const outside = within(dialog).getByRole("group", { name: /Không có trong shot/ });
    expect(within(outside).getByRole("option", { name: /AST-TABLE-001/ })).toBeInTheDocument();
  });

  it("keeps the Sửa button of a finding disabled while the shot's beat is being written", async () => {
    motion = draftState();
    motion.beats[1].state = "running";
    renderPage();
    expect(await screen.findByTestId("ms-check-edit-0")).toBeDisabled();
  });

  it("runs the beat queue on the step's channel through an AI run of the beat's generate request", async () => {
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue({
      id: "run-1",
      project_id: "p1",
      label: "Soạn chuyển động b2",
      channel: "api",
      status: "running",
      method: "POST",
      path: "/v1/projects/p1/motion-spec/beats/b2/generate",
      body: "{}",
      prompt: "",
      reply: "",
      preview: null,
      error: "",
      created_at: "",
      updated_at: "",
    });
    renderPage();
    fireEvent.click(await screen.findByTestId("ms-generate"));
    await waitFor(() => expect(start).toHaveBeenCalled());
    const [service, pid, run] = start.mock.calls[0];
    expect(service).toBe("visual");
    expect(pid).toBe("p1");
    expect(run.request.path).toBe("/v1/projects/p1/motion-spec/beats/b2/generate");
    expect(run.channel).toBe("api");
    expect(await screen.findByTestId("ms-queue-progress")).toHaveTextContent("Đang chạy · 1/1");
  });

  it('offers "AI sửa" only on a shot with an error and starts the shot\'s fix in one click', async () => {
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue({
      id: "run-fix",
      project_id: "p1",
      label: "AI sửa shot SH-001",
      channel: "api",
      status: "running",
      method: "POST",
      path: "/v1/projects/p1/motion-spec/shots/SH-001/fix",
      body: "{}",
      prompt: "",
      reply: "",
      preview: null,
      error: "",
      created_at: "",
      updated_at: "",
    });
    motion = draftState();
    motion.beats[0].shots[0].checks = [
      {
        code: "MS-ASSET-REF",
        level: "error",
        shot_id: "SH-001",
        beat_id: "b1",
        unit_id: "VP-001",
        text: "SH-001 · ACT-001 dùng AST-TABLE-001, không có trong shot.",
      },
    ];
    renderPage();
    const fix = await screen.findByTestId("ms-shot-SH-001-fix");
    expect(fix).toHaveTextContent("AI sửa");
    expect(screen.queryByTestId("ms-shot-SH-002-fix")).not.toBeInTheDocument();
    fireEvent.click(fix);
    await waitFor(() => expect(start).toHaveBeenCalled());
    const [, , run] = start.mock.calls[0];
    expect(run.request.path).toBe("/v1/projects/p1/motion-spec/shots/SH-001/fix");
    expect(run.channel).toBe("api");
  });

  it("names the hand-edited fields a shot fix will replace", () => {
    const preview = {
      beat_id: "b1",
      shots: [],
      checks: [],
      creator_kept: {},
      creator_replaced: { "SH-001": ["actions", "end_state"] },
      revision: 1,
    };
    render(<MotionRunPreview preview={preview} projectId="p1" />);
    expect(screen.getByTestId("ms-run-replaced")).toHaveTextContent("SH-001 (actions, end_state)");
    expect(screen.queryByText(/Giữ trường bạn đã sửa/)).not.toBeInTheDocument();
  });

  it("shows the last frame of each previewed shot, or the builder errors in its place, and the dropped params", () => {
    const base = draftState().beats[0].shots[0];
    const preview = {
      beat_id: "b1",
      shots: [base, { ...base, shot_id: "SH-002" }],
      checks: [],
      creator_kept: {},
      param_issues: { "ACT-001": "to_scale = 12 ngoài khoảng [0,05; 8]" },
      stills: [
        { shot_id: "SH-001", still_png_base64: "AAAA" },
        {
          shot_id: "SH-002",
          render_errors: [{ code: "params_missing", action_id: "ACT-001", text: "thiếu params" }],
        },
      ],
      revision: 1,
    };
    render(<MotionRunPreview preview={preview} projectId="p1" />);
    expect(screen.getByTestId("ms-still-SH-001")).toHaveAttribute(
      "src",
      "data:image/png;base64,AAAA",
    );
    expect(screen.getByTestId("ms-still-SH-002-errors")).toHaveTextContent("params_missing");
    expect(screen.queryByTestId("ms-still-SH-002")).not.toBeInTheDocument();
    expect(screen.getByTestId("ms-run-param-issues")).toHaveTextContent("ngoài khoảng");
  });

  it("folds a shot to its head and a beat to its title, and opens them again", async () => {
    renderPage();
    const card = await screen.findByTestId("ms-shot-SH-001");
    fireEvent.click(screen.getByTestId("ms-shot-SH-001-fold"));
    await waitFor(() => expect(card).not.toHaveTextContent("hero_position: far"));
    expect(screen.getByTestId("ms-shot-SH-001-edit")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("ms-shot-SH-001-fold"));
    expect(card).toHaveTextContent("hero_position: far");

    fireEvent.click(screen.getByTestId("ms-beat-b1-fold"));
    await waitFor(() => expect(screen.queryByTestId("ms-shot-SH-001")).not.toBeInTheDocument());
    expect(screen.getByTestId("ms-beat-b1-fold")).toHaveTextContent("Mở 1 shot");
    fireEvent.click(screen.getByTestId("ms-beat-b1-fold"));
    expect(screen.getByTestId("ms-shot-SH-001")).toBeInTheDocument();
  });

  it("locks with a note and, once locked, offers unlock and the next step", async () => {
    motion = draftState({
      can_lock: true,
      checks: [],
      error_count: 0,
      warning_count: 0,
      blockers: [],
    });
    const lock = vi.spyOn(apiClient, "lockMotionSpec").mockImplementation(async () =>
      draftState({
        status: "locked",
        locked_version: 1,
        locked_at: "2026-12-05T07:20:00Z",
        can_lock: false,
        checks: [],
      }),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("ms-lock"));
    fireEvent.change(screen.getByTestId("ms-lock-note"), { target: { value: "bản đầu" } });
    fireEvent.click(screen.getByTestId("ms-lock-dialog-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "bản đầu"));
    expect(await screen.findByTestId("ms-locked")).toHaveTextContent("Đã chốt v1");
    expect(screen.getByTestId("ms-unlock")).toBeEnabled();
    fireEvent.click(screen.getByTestId("ms-next"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/coming/14");
  });

  it("opens the folded beats block, the beat and the shot a link from step 14 points to", async () => {
    const applied = draftState().beats.map((b) => ({ ...b, state: "applied" as const }));
    motion = draftState({
      status: "locked",
      locked_version: 1,
      locked_at: "2026-12-05T07:20:00Z",
      beats: applied,
      checks: [],
      error_count: 0,
      warning_count: 0,
    });
    renderPage("/projects/p1/motion?shot=SH-002");
    expect(await screen.findByTestId("ms-shot-SH-002")).toBeInTheDocument();
    expect(screen.getByTestId("ms-section-beats-toggle")).toHaveTextContent("Thu gọn");
    await waitFor(() => expect(screen.getAllByTestId("where")[0]).not.toHaveTextContent("shot="));
    expect(screen.queryByTestId("ms-missing-shot")).not.toBeInTheDocument();
  });

  it("says so when the shot a link points to is not in the motion-spec", async () => {
    renderPage("/projects/p1/motion?shot=SH-099");
    expect(await screen.findByTestId("ms-missing-shot")).toHaveTextContent(
      "Không thấy SH-099 trong motion-spec",
    );
  });
});
