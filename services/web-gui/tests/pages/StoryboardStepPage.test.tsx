import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within, cleanup } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { StoryboardStepPage } from "../../src/pages/StoryboardStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type {
  StoryboardAsset,
  StoryboardShot,
  StoryboardState,
  StoryboardUnit,
} from "../../src/api/client";
import type { Project } from "../../src/types";

const queueAdd = vi.fn();
let queueAvailable = true;
let queueAutoApply = false;

vi.mock("../../src/hooks/useAiQueue", () => ({
  useAiQueue: () => ({
    available: queueAvailable,
    providers: [],
    outdated: false,
    counts: { waiting: 2, running: 1, done: 0, failed: 0, paused: false },
    add: queueAdd,
    items: {},
    autoApply: queueAutoApply,
  }),
}));

function Where() {
  const l = useLocation();
  return <span data-testid="where">{l.pathname}</span>;
}

function asset(id: string, over: Partial<StoryboardAsset> = {}): StoryboardAsset {
  return {
    asset_id: id,
    concept_id: "characters.astronaut",
    name: id.split("-")[1].charAt(0) + id.split("-")[1].slice(1).toLowerCase(),
    kind: "character",
    group: "",
    type: "",
    parent_asset_id: "",
    visual_rule_refs: [],
    states: [],
    tier: "hero",
    closest_view: "close",
    interactions: [],
    views: ["front"],
    articulation: [],
    detail_level: "rich",
    portrayal: `Cảm giác ${id}`,
    appearance: "",
    scale: { ref: "", ratio: 0 },
    anchor: "",
    facing: "",
    content: [],
    backdrop_layout: null,
    spec_missing: [],
    must_not_imply: ["không gợi sự hoảng loạn"],
    palette_tokens: ["accent"],
    expressions: ["trôi"],
    base_illustration_id: "",
    units: ["VP-001"],
    has_detail: true,
    version: 1,
    preview_path: "storyboard/assets/x/v1.png",
    status: "approved",
    to_library: true,
    library_folder_id: "",
    library_illustration_id: "",
    warnings: [],
    list_status: "approved",
    creator_fields: [],
    used_by: [],
    ...over,
  };
}

function detailCounts(items: StoryboardAsset[]) {
  const withDetail = items.filter((a) => a.has_detail).length;
  return { with_detail: withDetail, without_detail: items.length - withDetail };
}

/** The assets part of a screen where every asset is approved. */
function allApprovedAssets(): StoryboardState["assets"] {
  const items = baseState().assets.items.map((a) => ({ ...a, status: "approved" as const }));
  return { approved: true, approved_count: items.length, items, ...detailCounts(items) };
}

function shot(id: string, unitId: string, over: Partial<StoryboardShot> = {}): StoryboardShot {
  return {
    shot_id: id,
    script_refs: ["b1.1"],
    shot_purpose: `Mục đích ${id}`,
    composition: {
      subject: "AST-HERO-001",
      subject_position: "lower_left",
      main_object: "",
      main_object_position: "",
      subject_angle: "",
      main_object_angle: "",
      camera_view: "wide",
    },
    action_summary: `Hành động ${id}`,
    on_screen_text: [],
    asset_refs: [{ asset_id: "AST-HERO-001", state: "" }],
    notes: [],
    status: "pending",
    unit_id: unitId,
    beat_id: "b1",
    creator_fields: [],
    problems: [],
    missing_assets: [],
    frame: { drawn: true, stale: false, path: `storyboard/${id}.png`, error: "" },
    ...over,
  };
}

function unit(id: string, order: number, shots: StoryboardShot[], over: Partial<StoryboardUnit> = {}): StoryboardUnit {
  return {
    unit_id: id,
    order,
    beat_id: "b1",
    script_refs: ["b1.1", "b1.2"],
    lines: [
      { id: "b1.1", text: "Dòng một", facts: [] },
      { id: "b1.2", text: "Dòng hai", facts: [] },
    ],
    planned_s: 8,
    communication_goal: `Mục tiêu ${id}`,
    visual_approach: { method: "diagram", description: "d", concept_rule_refs: [] },
    planned_text: [],
    purpose_in_flow: `Vai trò ${id}`,
    written: shots.length > 0,
    approved: shots.length > 0 && shots.every((s) => s.status === "approved"),
    stale: false,
    stale_sources: [],
    shots,
    creator_fields: [],
    ...over,
  };
}

function baseState(over: Partial<StoryboardState> = {}): StoryboardState {
  const hero = asset("AST-HERO-001", { used_by: ["SH-001", "SH-002"], to_library: true });
  const observer = asset("AST-OBSERVER-001", { status: "drawn", name: "Observer", tier: "support" });
  const disk = asset("AST-DISK-001", {
    status: "planned",
    name: "Disk",
    tier: "support",
    preview_path: "",
    base_illustration_id: "",
  });
  const sh1 = shot("SH-001", "VP-001", { status: "approved" });
  const sh2 = shot("SH-002", "VP-002", { status: "approved" });
  const sh3 = shot("SH-003", "VP-002", {
    frame: { drawn: true, stale: true, path: "storyboard/SH-003.png", error: "" },
  });
  const sh4 = shot("SH-004", "VP-003", {
    missing_assets: ["AST-DISK-001"],
    frame: { drawn: false, stale: false, path: "", error: "" },
    problems: [{ check: "m-shot-assets", detail: "Tài sản AST-DISK-001 chưa duyệt" }],
  });
  const vp1 = unit("VP-001", 1, [sh1]);
  const vp2 = unit("VP-002", 2, [sh2, sh3]);
  const vp3 = unit("VP-003", 3, [sh4]);
  const vp4 = unit("VP-004", 4, [], { beat_id: "b2" });
  return {
    input: { sequence_version: 1, plan_version: 1, concept_version: 1, script_version: 2, units_count: 4, outdated: [] },
    kit: { ref_id: "R12", missing: false, message: "" },
    assets: { approved: false, items: [hero, observer, disk], approved_count: 1, ...detailCounts([hero, observer, disk]) },
    beats: [
      { key: "b1", number: 1, fn: "Hook", title: "Mở bài", written: true, approved: false, units: [vp1, vp2, vp3] },
      { key: "b2", number: 2, fn: "Payoff", title: "Kết", written: false, approved: false, units: [vp4] },
    ],
    shots_approved: 2,
    shots_total: 4,
    checks: [
      { id: "m-asset-unused", label: "Tài sản chưa shot nào dùng", ok: false, detail: "AST-DISK-001", accepted: false, why: "" },
      { id: "m-shot-frame", label: "Khung còn mới", ok: false, detail: "SH-003", accepted: false, why: "" },
    ],
    review: {
      reviewed: true,
      beats: [
        { key: "b1", shots: 3, reviewed: true },
        { key: "b2", shots: 1, reviewed: true },
      ],
      rounds: 1,
      notes: ["Nhịp ổn"],
      open_count: 2,
      findings: [
        { id: "f1", group: "consistency", group_label: "Nhất quán", unit_key: "SH-003", field: "action_summary", text: "Áo khác SH-002", detail: "", fix: "Dùng áo xanh", state: "open", why: "" },
        { id: "f2", group: "clarity", group_label: "Rõ ràng", unit_key: "VP-002", field: "", text: "Hai shot giống nhau", detail: "", fix: "Gộp", state: "open", why: "" },
      ],
    },
    blockers: ["1 tài sản chưa duyệt (AST-1)", "2 shot chưa duyệt (SH-1, SH-2)"],
    warnings: ["Còn 2 vấn đề rà soát chưa xử lý."],
    can_lock: false,
    locked_version: 0,
    locked_note: "",
    locked_at: null,
    next_version: 1,
    draft: [],
    pending_units: ["VP-002", "VP-003"],
    empty_units: ["VP-004"],
    model: "",
    default_model: "deepseek-chat",
    models: [{ id: "ollama", label: "Ollama", local: true }],
    ...over,
  };
}

/** A small asset type catalog: a prop group with a device (needs parts and states) and a component, and a character group. */
const CATALOG: apiClient.AssetTypeCatalog = {
  groups: [
    { group_id: "character", label: "Nhân vật" },
    { group_id: "prop", label: "Đạo cụ" },
  ],
  types: [
    { type_id: "human", group_id: "character", kind: "character", label: "Người", needs_articulation: true, needs_states: true, layer_hints: "xương, biểu cảm" },
    { type_id: "device", group_id: "prop", kind: "prop", label: "Máy, thiết bị có cơ chế", needs_articulation: true, needs_states: true, layer_hints: "bộ phận chạy" },
    { type_id: "component", group_id: "prop", kind: "prop", label: "Bộ phận gắn vào tài sản khác", needs_articulation: false, needs_states: false, layer_hints: "" },
  ],
};

let state: StoryboardState;

beforeEach(() => {
  state = baseState();
  queueAdd.mockReset();
  queueAvailable = true;
  const project = { project_id: "p1", status: "draft", voice_language: "vi", scenes: [], flow_step: 3, run_state: "idle", video_output_mode: "long" } as Project;
  vi.spyOn(apiClient, "getLlmStatus").mockResolvedValue({ enabled: true, provider: "hive", reason: "", models: [] });
  vi.spyOn(apiClient, "getProject").mockResolvedValue(project);
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([
    { project_id: "p1", status: "draft", updated_at: "2026-01-01T00:00:00Z", topic: "Hố đen" },
  ] as Awaited<ReturnType<typeof apiClient.listProjects>>);
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("no"));
  vi.spyOn(apiClient, "getStoryboard").mockImplementation(async () => state);
  vi.spyOn(apiClient, "listIllustrationFolders").mockResolvedValue([
    { id: "tu-du-an", name: "Từ dự án", description: "", position: 1, is_system: true },
    { id: "hinh-mau", name: "Hình mẫu", description: "", position: 2, is_system: true },
    { id: "nhan-vat", name: "Nhân vật", description: "", position: 3, is_system: false },
  ]);
  vi.spyOn(apiClient, "listIllustrations").mockResolvedValue([]);
  vi.spyOn(apiClient, "listAssetTypes").mockResolvedValue(CATALOG);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
    defaultChannel: "api",
    stepChannels: {},
    effective: { visual_storyboard: "api" },
  });
  Element.prototype.scrollIntoView = vi.fn();
});

function aiRun(over: Partial<apiClient.AiRun> = {}): apiClient.AiRun {
  return {
    id: "r1",
    project_id: "p1",
    label: "Viết shot cho VP-004",
    method: "POST",
    path: "/v1/projects/p1/storyboard/units/VP-004/generate",
    body: '{"note":""}',
    channel: "api",
    status: "running",
    prompt: "PROMPT UNIT",
    reply: "",
    preview: null,
    error: "",
    error_detail: null,
    created_at: "2026-11-23T00:00:00Z",
    updated_at: "2026-11-23T00:00:00Z",
    ...over,
  };
}

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function renderPage(entry = "/projects/p1/storyboard") {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={[entry]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/storyboard" element={<StoryboardStepPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

async function openShotsTab() {
  await screen.findByTestId("sb-section-shots");
}

/** Opens a shot's modal from its tile in the grid. */
async function openShot(shotId: string) {
  fireEvent.click(await screen.findByTestId(`sb-tile-${shotId}`));
  await screen.findByTestId(`sb-shot-${shotId}`);
}

describe("StoryboardStepPage", () => {
  it("lands on an asset's row in the asset list from a step-12 link and says what to do next", async () => {
    state = baseState();
    state.assets = { ...state.assets, approved: true };
    renderPage("/projects/p1/storyboard?focus=AST-HERO-001&block=list");
    // The approved list is folded; the link opens it on the asset's row.
    expect(await screen.findByTestId("sb-asset-row-AST-HERO-001")).toBeInTheDocument();
    expect(screen.getByTestId("sb-arrival")).toHaveTextContent("dòng AST-HERO-001 (khối 1)");
    fireEvent.click(screen.getByTestId("sb-arrival-close"));
    expect(screen.queryByTestId("sb-arrival")).toBeNull();
  });

  it("lists what step 12 says to fix on the asset when the link carries notes", async () => {
    state = baseState();
    renderPage(
      "/projects/p1/storyboard?focus=AST-HERO-001&block=list&fix=Ch%C6%B0a+c%C3%B3+lo%E1%BA%A1i+v%C3%A0+tr%E1%BA%A1ng+th%C3%A1i&fix=Shot+SH-001+c%E1%BA%A7n+tr%E1%BA%A1ng+th%C3%A1i+open",
    );
    const fixes = await screen.findByTestId("sb-arrival-fixes");
    expect(fixes).toHaveTextContent("AST-HERO-001 CẦN SỬA:");
    expect(fixes.querySelectorAll("li")).toHaveLength(2);
    expect(fixes).toHaveTextContent("Chưa có loại và trạng thái");
    expect(fixes).toHaveTextContent("Shot SH-001 cần trạng thái open");
  });

  it("shows no fix list when the link carries no note", async () => {
    state = baseState();
    renderPage("/projects/p1/storyboard?focus=AST-HERO-001&block=list");
    await screen.findByTestId("sb-arrival");
    expect(screen.queryByTestId("sb-arrival-fixes")).toBeNull();
  });

  it("opens the shot a step-12 link names", async () => {
    state = baseState();
    renderPage("/projects/p1/storyboard?focus=AST-HERO-001&block=shots&shot=SH-001");
    expect(await screen.findByTestId("sb-shot-SH-001")).toBeInTheDocument();
    expect(screen.getByTestId("sb-arrival")).toHaveTextContent("shot SH-001 ở khối 3");
  });

  it("says so when a step-12 link names an asset step 11 does not have", async () => {
    state = baseState();
    renderPage("/projects/p1/storyboard?focus=AST-GONE-009&block=draw");
    expect(await screen.findByTestId("sb-focus-missing")).toHaveTextContent("AST-GONE-009");
    expect(screen.queryByTestId("sb-arrival")).toBeNull();
  });

  it("opens the redraw dialog of the asset a step-15 link names, with the note filled in", async () => {
    state = baseState();
    state.assets = { ...state.assets, approved: true };
    renderPage(
      "/projects/p1/storyboard?asset=AST-OBSERVER-001&redraw_note=Th%C3%AAm+Part+arm_left",
    );
    const note = await screen.findByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-note");
    expect(note).toHaveValue("Thêm Part arm_left");
    expect(screen.getByTestId("sb-asset-AST-OBSERVER-001")).toBeInTheDocument();
    await waitFor(() =>
      expect(document.querySelector('style[data-reveal="sb-asset-AST-OBSERVER-001"]')).not.toBeNull(),
    );
    expect(screen.queryByTestId("sb-redraw-notice")).toBeNull();
  });

  it("opens the redraw dialog with an empty note when the step-15 link carries none", async () => {
    state = baseState();
    state.assets = { ...state.assets, approved: true };
    renderPage("/projects/p1/storyboard?asset=AST-OBSERVER-001");
    expect(await screen.findByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-note")).toHaveValue("");
  });

  it("only reveals an asset that cannot be redrawn yet and shows the note from step 15", async () => {
    state = baseState();
    state.assets = { ...state.assets, approved: true };
    renderPage("/projects/p1/storyboard?asset=AST-DISK-001&redraw_note=V%E1%BA%BD+l%E1%BA%A1i");
    const notice = await screen.findByTestId("sb-redraw-notice");
    expect(notice).toHaveTextContent("AST-DISK-001");
    expect(notice).toHaveTextContent("Ghi chú từ bước 15: Vẽ lại");
    expect(screen.queryByTestId("sb-asset-AST-DISK-001-draw-dialog-note")).toBeNull();
    fireEvent.click(screen.getByTestId("sb-redraw-notice-close"));
    expect(screen.queryByTestId("sb-redraw-notice")).toBeNull();
  });

  it("says so when a step-15 link names an asset step 11 does not have", async () => {
    state = baseState();
    renderPage("/projects/p1/storyboard?asset=AST-GONE-009&redraw_note=x");
    expect(await screen.findByTestId("sb-redraw-missing")).toHaveTextContent("AST-GONE-009");
  });

  it("says to lock the sequence first when step 10 is not locked, and leads there", async () => {
    vi.spyOn(apiClient, "getStoryboard").mockRejectedValue(
      new apiClient.ApiError("Chốt Chuỗi hình ở bước 10 trước", "sequence_not_locked", undefined, 409),
    );
    renderPage();
    expect(await screen.findByTestId("sb-not-open")).toHaveTextContent("Chốt Chuỗi hình ở bước 10 trước");
    fireEvent.click(screen.getByTestId("sb-go-back"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/visual-sequence");
  });

  it("is step 11: inputs, then four numbered sections top to bottom with their counts", async () => {
    renderPage();
    expect(await screen.findByTestId("sb-head-card")).toBeInTheDocument();
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Tiền kỳ · Hình ảnh · Bước 11/21");
    expect(screen.getByTestId("rail-step-11")).toHaveAttribute("aria-current", "step");
    expect(screen.getByTestId("sb-input")).toHaveTextContent("Chuỗi hình v1 · 4 unit");
    expect(screen.getByTestId("sb-input")).toHaveTextContent("Kit R12");
    const order = [
      "sb-head-card",
      "sb-section-assets",
      "sb-section-draw",
      "sb-section-shots",
      "sb-run",
      "sb-section-review",
    ].map((id) => screen.getByTestId(id));
    for (let i = 1; i < order.length; i++) {
      expect(order[i - 1].compareDocumentPosition(order[i]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    }
    expect(screen.getByTestId("sb-chip-assets")).toHaveTextContent("3/3 có chi tiết");
    expect(screen.getByTestId("sb-chip-draw")).toHaveTextContent("1/3 đã duyệt");
    expect(screen.getByTestId("sb-chip-shots")).toHaveTextContent("2/4 đã duyệt · 1 unit trống");
    expect(screen.getByTestId("sb-chip-review")).toHaveTextContent("2 vấn đề");
    expect(screen.getByTestId("sb-section-assets")).toHaveAttribute("data-state", "current");
    expect(screen.getByTestId("sb-section-draw-note")).toHaveTextContent("chờ duyệt lại");
  });

  it("locks the sections below until the one above is done, and folds a done section", async () => {
    state = baseState({
      assets: { approved: false, items: [], approved_count: 0, with_detail: 0, without_detail: 0 },
      beats: [],
      shots_approved: 0,
      shots_total: 0,
      review: { ...baseState().review, reviewed: false, rounds: 0, findings: [], open_count: 0 },
    });
    renderPage();
    expect(await screen.findByTestId("sb-section-assets")).toHaveAttribute("data-state", "current");
    expect(screen.getByTestId("sb-assets-empty")).toBeInTheDocument();
    for (const id of ["sb-section-draw", "sb-section-shots", "sb-section-review"]) {
      expect(screen.getByTestId(id)).toHaveAttribute("data-state", "locked");
    }
    expect(screen.getByTestId("sb-section-draw-note")).toHaveTextContent("Mở khi danh sách tài sản ở khối 1 đã duyệt");
    expect(screen.queryByTestId("sb-asset-grid")).not.toBeInTheDocument();
    expect(screen.queryByTestId("sb-run")).not.toBeInTheDocument();
  });

  it("folds the approved asset list and opens the drawing as the current section", async () => {
    state = baseState();
    state.assets = { ...state.assets, approved: true };
    renderPage();
    expect(await screen.findByTestId("sb-section-assets")).toHaveAttribute("data-state", "done");
    expect(screen.getByTestId("sb-chip-assets")).toHaveTextContent("Đã duyệt · 3 tài sản");
    expect(screen.queryByTestId("sb-asset-list")).not.toBeInTheDocument();
    expect(screen.getByTestId("sb-section-draw")).toHaveAttribute("data-state", "current");
    fireEvent.click(screen.getByTestId("sb-section-assets-toggle"));
    expect(await screen.findByTestId("sb-asset-list")).toBeInTheDocument();
    expect(screen.getByTestId("sb-assets-unapprove")).toBeInTheDocument();
  });

  it("holds the AI writing shots until every asset is approved", async () => {
    renderPage();
    expect(await screen.findByTestId("sb-generate")).toBeDisabled();
    expect(screen.getByTestId("sb-run-blocker")).toHaveTextContent("AST-OBSERVER-001");
    expect(screen.getByTestId("sb-generate-more")).toBeDisabled();
  });

  describe("writing the empty units one run at a time", () => {
    const genPath = (id: string) => `/v1/projects/p1/storyboard/units/${id}/generate`;
    const dialogId = (id: string) => `sb-unit-${id}-ai-dialog`;

    /** The approved-assets screen with VP-004 and VP-005 both still empty, in that order. */
    function twoEmptyUnits(): StoryboardState {
      const base = baseState({ assets: allApprovedAssets() });
      const vp5 = unit("VP-005", 5, [], { beat_id: "b2" });
      base.beats[1] = { ...base.beats[1], units: [...base.beats[1].units, vp5] };
      return { ...base, empty_units: ["VP-004", "VP-005"] };
    }

    /** Every unit's run is described to the dialog and starts as a ready preview of its own path. */
    function fakeRuns() {
      vi.spyOn(apiClient, "generateStoryboardUnit").mockImplementation(async (_p, id) => {
        throw new apiClient.ExternalRequestDescribed({ gateway: "g", method: "POST", path: genPath(id), body: "{}" });
      });
      const start = vi.spyOn(apiClient, "startAiRun").mockImplementation(async (_s, _p, input) =>
        aiRun({
          id: `run-${input.request.path}`,
          label: input.label,
          path: input.request.path,
          channel: input.channel,
          status: "ready",
          preview: {},
        }),
      );
      const apply = vi.spyOn(apiClient, "applyAiRun").mockImplementation(async (_s, _p, runId) => ({
        run: aiRun({ id: runId, status: "applied" }),
        state,
      }));
      const cancel = vi.spyOn(apiClient, "cancelAiRun").mockImplementation(async (_s, _p, runId) =>
        aiRun({ id: runId, status: "cancelled" }),
      );
      return { start, apply, cancel };
    }

    it("opens the first empty unit's dialog and starts its run at once on the default channel", async () => {
      state = twoEmptyUnits();
      const { start } = fakeRuns();
      renderPage();
      expect(await screen.findByTestId("sb-generate")).toHaveTextContent("Viết shot cho 2 unit còn trống");
      fireEvent.click(screen.getByTestId("sb-generate"));
      expect(await screen.findByTestId(dialogId("VP-004"))).toBeInTheDocument();
      await waitFor(() =>
        expect(start).toHaveBeenCalledWith("visual", "p1", {
          label: "Viết shot cho VP-004",
          request: expect.objectContaining({ method: "POST", path: genPath("VP-004") }),
          channel: "api",
        }),
      );
      expect(start).toHaveBeenCalledTimes(1);
      expect(screen.queryByTestId(dialogId("VP-005"))).toBeNull();
      expect(screen.queryByTestId("sb-generate-dialog")).toBeNull();
    });

    it("opens the next empty unit once the run was applied", async () => {
      state = twoEmptyUnits();
      const { start, apply } = fakeRuns();
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-generate"));
      fireEvent.click(await screen.findByTestId(`${dialogId("VP-004")}-apply`));
      await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
      expect(await screen.findByTestId(dialogId("VP-005"))).toBeInTheDocument();
      await waitFor(() =>
        expect(start).toHaveBeenLastCalledWith(
          "visual",
          "p1",
          expect.objectContaining({ request: expect.objectContaining({ path: genPath("VP-005") }), channel: "api" }),
        ),
      );
      expect(screen.queryByTestId(dialogId("VP-004"))).toBeNull();
    });

    it("opens the next empty unit once the run was dropped", async () => {
      state = twoEmptyUnits();
      const { cancel, apply } = fakeRuns();
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-generate"));
      fireEvent.click(await screen.findByTestId(`${dialogId("VP-004")}-drop`));
      await waitFor(() => expect(cancel).toHaveBeenCalledTimes(1));
      expect(await screen.findByTestId(dialogId("VP-005"))).toBeInTheDocument();
      expect(apply).not.toHaveBeenCalled();
    });

    it("ends the queue when the dialog is closed", async () => {
      state = twoEmptyUnits();
      const { start } = fakeRuns();
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-generate"));
      fireEvent.click(await screen.findByTestId(`${dialogId("VP-004")}-done`));
      await waitFor(() => expect(screen.queryByTestId(dialogId("VP-004"))).toBeNull());
      expect(screen.queryByTestId(dialogId("VP-005"))).toBeNull();
      expect(start).toHaveBeenCalledTimes(1);
      expect(screen.getByTestId("sb-generate")).toBeEnabled();
    });

    it("ends the queue after the last empty unit was applied", async () => {
      state = baseState({ assets: allApprovedAssets() });
      const { start, apply } = fakeRuns();
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-generate"));
      fireEvent.click(await screen.findByTestId(`${dialogId("VP-004")}-apply`));
      await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
      await waitFor(() => expect(screen.queryByTestId(dialogId("VP-004"))).toBeNull());
      expect(start).toHaveBeenCalledTimes(1);
    });

    it("does not queue a unit that already has shots or is approved", async () => {
      state = twoEmptyUnits();
      // VP-004 is approved and VP-005 has shots: only VP-006 is left to write.
      const vp6 = unit("VP-006", 6, [], { beat_id: "b2" });
      state.beats[1] = {
        ...state.beats[1],
        units: [
          { ...state.beats[1].units[0], approved: true },
          unit("VP-005", 5, [shot("SH-005", "VP-005")]),
          vp6,
        ],
      };
      state.empty_units = ["VP-004", "VP-006"];
      const { start } = fakeRuns();
      renderPage();
      expect(await screen.findByTestId("sb-generate")).toHaveTextContent("Viết shot cho 1 unit còn trống");
      fireEvent.click(screen.getByTestId("sb-generate"));
      expect(await screen.findByTestId(dialogId("VP-006"))).toBeInTheDocument();
      await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
      expect(screen.queryByTestId(dialogId("VP-004"))).toBeNull();
      expect(screen.queryByTestId(dialogId("VP-005"))).toBeNull();
    });

    it("leaves the button off when every unit has shots", async () => {
      state = baseState({ assets: allApprovedAssets(), empty_units: [] });
      renderPage();
      const button = await screen.findByTestId("sb-generate");
      expect(button).toHaveTextContent("Mọi unit đã có shot");
      expect(button).toBeDisabled();
    });

    it("offers manual even without the extension and disables only the extension", async () => {
      queueAvailable = false;
      state = baseState({ assets: allApprovedAssets() });
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-generate-more"));
      expect(screen.getByTestId("sb-generate-extension")).toBeDisabled();
      expect(screen.getByTestId("sb-generate-manual")).toBeEnabled();
      expect(screen.getByTestId("sb-generate-api")).toBeEnabled();
    });

    it("keeps the extension on offer when the extension queue is available", async () => {
      state = baseState({ assets: allApprovedAssets() });
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-generate-more"));
      expect(screen.getByTestId("sb-generate-extension")).toBeEnabled();
      expect(screen.getByTestId("sb-generate-manual")).toBeEnabled();
    });
  });

  describe("tab Tài sản", () => {
    it("shows the library choice of an asset in its info dialog", async () => {
      renderPage();
      expect(await screen.findByTestId("sb-asset-AST-HERO-001-info")).toBeInTheDocument();
      expect(screen.queryByTestId("sb-asset-AST-HERO-001-library")).toBeNull();
      fireEvent.click(screen.getByTestId("sb-asset-AST-HERO-001-info"));
      const info = await screen.findByTestId("sb-asset-AST-HERO-001-info-dialog");
      expect(within(info).getByTestId("sb-asset-AST-HERO-001-library")).toBeInTheDocument();
      expect(within(info).getByTestId("sb-asset-AST-HERO-001-tokens")).toHaveTextContent("accent · trôi");
      fireEvent.click(within(info).getByText("Đóng"));
      await waitFor(() => expect(screen.queryByTestId("sb-asset-AST-HERO-001-info-dialog")).toBeNull());
    });

    it("approves a drawn asset, sends the video's title, and offers to take the approval back", async () => {
      const approve = vi.spyOn(apiClient, "approveStoryboardAsset").mockResolvedValue(
        baseState({
          assets: {
            approved: false,
            approved_count: 2,
            items: baseState().assets.items.map((a) => (a.asset_id === "AST-OBSERVER-001" ? { ...a, status: "approved" as const } : a)),
            ...detailCounts(baseState().assets.items),
          },
        }),
      );
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-approve"));
      await waitFor(() => expect(approve).toHaveBeenCalledWith("p1", "AST-OBSERVER-001", "Hố đen"));
      expect(await screen.findByTestId("sb-asset-AST-OBSERVER-001-unapprove")).toBeInTheDocument();
    });

    it("approves every drawn asset with one button and sends the video's title", async () => {
      const approveAll = vi.spyOn(apiClient, "approveDrawnStoryboardAssets").mockResolvedValue(
        baseState({
          assets: {
            approved: false,
            approved_count: 3,
            items: baseState().assets.items.map((a) => ({ ...a, status: "approved" as const })),
            ...detailCounts(baseState().assets.items),
          },
        }),
      );
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-assets-approve-all"));
      await waitFor(() => expect(approveAll).toHaveBeenCalledWith("p1", "Hố đen"));
      await waitFor(() => expect(screen.queryByTestId("sb-assets-approve-all")).toBeNull());
    });

    it("reopens an approved asset to edit it when the Creator takes the approval back", async () => {
      const unapprove = vi.spyOn(apiClient, "unapproveStoryboardAsset").mockResolvedValue(
        baseState({
          assets: {
            approved: false,
            approved_count: 0,
            items: baseState().assets.items.map((a) => (a.asset_id === "AST-HERO-001" ? { ...a, status: "drawn" as const } : a)),
            ...detailCounts(baseState().assets.items),
          },
        }),
      );
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-AST-HERO-001-unapprove"));
      await waitFor(() => expect(unapprove).toHaveBeenCalledWith("p1", "AST-HERO-001"));
      expect(await screen.findByTestId("sb-asset-AST-HERO-001-redraw")).toBeInTheDocument();
    });

    describe("asset type, parent, rules and states", () => {
      function richState(listApproved = false) {
        const machine = asset("AST-MACHINE-001", {
          name: "Machine",
          kind: "prop",
          group: "prop",
          type: "device",
          visual_rule_refs: ["color_system"],
          states: [
            { state_id: "idle", description: "đứng yên", views: ["front"] },
            { state_id: "running", description: "bánh răng quay", views: ["front"] },
            { state_id: "open", description: "mặt trước mở", views: ["front"] },
          ],
          articulation: [{ part: "gears", pivot: "tâm cụm" }],
          expressions: [],
          status: "drawn",
        });
        const tube = asset("AST-TUBE-001", {
          name: "Tube",
          kind: "prop",
          group: "prop",
          type: "component",
          parent_asset_id: "AST-MACHINE-001",
          expressions: [],
        });
        const gauge = asset("AST-GAUGE-001", { name: "Gauge", kind: "graphic", group: "infographic", type: "device", expressions: [], status: "planned" });
        const items = [machine, tube, gauge, asset("AST-OLD-001", { name: "Old", status: "planned" })];
        return baseState({ assets: { approved: listApproved, approved_count: 2, items, ...detailCounts(items) } });
      }

      it("shows the type, parent and states of an asset in its row and card, and nothing extra for an old asset", async () => {
        state = richState();
        renderPage();
        expect((await screen.findAllByTestId("sb-asset-AST-MACHINE-001-type"))[0]).toHaveTextContent("Đạo cụ · device");
        expect(screen.getAllByTestId("sb-asset-AST-TUBE-001-type")[0]).toHaveTextContent("Đạo cụ · component · gắn vào Machine");
        expect(screen.getAllByTestId("sb-asset-AST-MACHINE-001-states")[0]).toHaveTextContent("idlerunningopen");
        expect(screen.getAllByTestId("sb-asset-AST-OLD-001-states")[0]).toHaveTextContent("—");
        expect(screen.queryByTestId("sb-asset-AST-OLD-001-type")).toBeNull();
        expect(screen.getByTestId("sb-asset-AST-OLD-001-kind")).toHaveTextContent("Nhân vật · A chính");
      });

      it("shows the states and rules in the info dialog, and the old expressions only for an asset with no states", async () => {
        state = richState();
        renderPage();
        const infoButtons = await screen.findAllByTestId("sb-asset-AST-MACHINE-001-info");
        fireEvent.click(infoButtons[0]);
        const info = await screen.findByTestId("sb-asset-AST-MACHINE-001-info-dialog");
        expect(within(info).getByTestId("sb-asset-AST-MACHINE-001-info-states")).toHaveTextContent("idle: đứng yên; running: bánh răng quay; open: mặt trước mở");
        expect(within(info).getByTestId("sb-asset-AST-MACHINE-001-info-rules")).toHaveTextContent("color_system");
        expect(within(info).getByTestId("sb-asset-AST-MACHINE-001-info-type")).toHaveTextContent("Đạo cụ · device");
      });

      it("shows the state grid of an asset with several states in the wide box, a single drawing in the square one", async () => {
        state = richState();
        renderPage();
        const grid = await screen.findByTestId("sb-asset-AST-MACHINE-001-preview");
        expect(grid.className).not.toContain("thumbSquare");
        const single = await screen.findByTestId("sb-asset-AST-TUBE-001-preview");
        expect(single.className).toContain("thumbSquare");
      });

      it("says in the list that a type needing moving parts has none yet", async () => {
        state = richState();
        renderPage();
        expect(await screen.findByTestId("sb-asset-AST-GAUGE-001-requirement")).toHaveTextContent("Loại device cần khai bộ phận cử động và trạng thái");
        expect(screen.queryByTestId("sb-asset-AST-OLD-001-requirement")).toBeNull();
      });

      it("holds the drawing of an asset whose type needs moving parts it has not declared", async () => {
        state = richState(true);
        renderPage();
        await waitFor(() => expect(screen.getByTestId("sb-asset-AST-GAUGE-001-draw")).toBeDisabled());
        expect(screen.getByTestId("sb-asset-AST-GAUGE-001-draw-reason")).toHaveTextContent("Loại device cần khai bộ phận cử động trước khi vẽ");
      });

      it("sends a new type, parent and states to the server from the edit dialog", async () => {
        state = richState();
        const edit = vi.spyOn(apiClient, "editStoryboardAsset").mockResolvedValue(state);
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-OLD-001-edit"));
        await screen.findByTestId("sb-asset-dialog");
        await waitFor(() => expect(screen.getByTestId("sb-asset-group")).toBeEnabled());
        fireEvent.change(screen.getByTestId("sb-asset-group"), { target: { value: "prop" } });
        fireEvent.change(screen.getByTestId("sb-asset-type"), { target: { value: "component" } });
        fireEvent.change(screen.getByTestId("sb-asset-parent"), { target: { value: "AST-MACHINE-001" } });
        fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
        await waitFor(() =>
          expect(edit).toHaveBeenCalledWith("p1", "AST-OLD-001", {
            kind: "prop",
            type: "component",
            parent_asset_id: "AST-MACHINE-001",
          }),
        );
      });
    });

    describe("drawing an asset on an AI channel", () => {
      const base = "/v1/projects/p1/storyboard/assets";
      const failure = {
        kind: "syntax" as const,
        message: "Thiếu dấu đóng thẻ <g>.",
        line: 12,
        snippet: "11:   <circle r={4} />\n12: > <g>\n13:   </svg>",
      };

      function describeRequest(fn: "drawStoryboardAsset" | "redrawStoryboardAsset" | "fixStoryboardAsset", path: string, body?: string) {
        return vi
          .spyOn(apiClient, fn)
          .mockRejectedValue(new apiClient.ExternalRequestDescribed({ gateway: "g", method: "POST", path, body }));
      }

      function drawRun(assetId: string, kind: "draw" | "redraw" | "fix", over: Partial<apiClient.AiRun> = {}): apiClient.AiRun {
        return aiRun({
          id: `run-${assetId}-${kind}`,
          label: `Vẽ ${assetId}`,
          path: `${base}/${assetId}/${kind}`,
          body: "{}",
          ...over,
        });
      }

      beforeEach(() => {
        state.assets = { ...state.assets, approved: true };
      });

      it("draws on the step's channel, previews the picture and stores nothing until Áp dụng", async () => {
        const describe = describeRequest("drawStoryboardAsset", `${base}/AST-DISK-001/draw`, "{}");
        const ready = drawRun("AST-DISK-001", "draw", {
          status: "ready",
          preview: { code: "export const Disk = () => null", png_base64: "AAAA", warnings: [{ message: "Màu gần ngoài bảng", line: 3 }] },
        });
        const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(ready);
        const apply = vi.spyOn(apiClient, "applyAiRun").mockResolvedValue({ run: { ...ready, status: "applied" }, state });
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw"));
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-run"));
        await waitFor(() =>
          expect(start).toHaveBeenCalledWith("visual", "p1", {
            label: "Vẽ Disk",
            request: expect.objectContaining({ method: "POST", path: `${base}/AST-DISK-001/draw`, body: "{}" }),
            channel: "api",
          }),
        );
        expect(describe).toHaveBeenCalledWith("p1", "AST-DISK-001", { external: { mode: "describe" } });
        expect(await screen.findByTestId("ai-run-draw-image")).toHaveAttribute("src", "data:image/png;base64,AAAA");
        expect(screen.getByTestId("ai-run-draw-warnings")).toHaveTextContent("Màu gần ngoài bảng (dòng 3)");
        expect(apply).not.toHaveBeenCalled();
        fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-apply"));
        await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "run-AST-DISK-001-draw"));
      });

      it("redraws a drawn asset with the note on the chosen channel", async () => {
        const describe = describeRequest("redrawStoryboardAsset", `${base}/AST-OBSERVER-001/redraw`, '{"note":"tối hơn"}');
        const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(drawRun("AST-OBSERVER-001", "redraw", { channel: "manual", status: "waiting" }));
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-redraw"));
        fireEvent.change(await screen.findByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-note"), { target: { value: " tối hơn " } });
        fireEvent.click(screen.getByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-run-more"));
        fireEvent.click(screen.getByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-run-manual"));
        await waitFor(() => expect(start).toHaveBeenCalledWith("visual", "p1", expect.objectContaining({ channel: "manual" })));
        expect(describe).toHaveBeenCalledWith("p1", "AST-OBSERVER-001", "tối hơn", { external: { mode: "describe" } });
      });

      it("stops on refused code on the API too, shows the structured error and sends nothing again by itself", async () => {
        describeRequest("drawStoryboardAsset", `${base}/AST-DISK-001/draw`, "{}");
        const bad = drawRun("AST-DISK-001", "draw", {
          status: "unreadable",
          reply: "```tsx\nbroken\n```",
          error: failure.message,
          error_detail: failure,
        });
        const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(bad);
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw"));
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-run"));
        const kind = await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-draw-error-kind");
        expect(kind).toHaveTextContent("Lỗi cú pháp TSX · dòng 12");
        expect(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-draw-error-message")).toHaveTextContent("Thiếu dấu đóng thẻ <g>.");
        expect(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-draw-error-snippet")).toHaveTextContent("12: > <g>");
        expect(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-error")).toHaveTextContent("không tự gửi lại");
        // A planned asset has no drawing to redraw from.
        expect(screen.queryByTestId("sb-asset-AST-DISK-001-draw-dialog-redraw-note")).toBeNull();
        expect(start).toHaveBeenCalledTimes(1);
      });

      it("resends the broken code with its error on the same channel and cancels the failed run", async () => {
        describeRequest("drawStoryboardAsset", `${base}/AST-DISK-001/draw`, "{}");
        const fixDescribe = describeRequest("fixStoryboardAsset", `${base}/AST-DISK-001/fix`);
        const bad = drawRun("AST-DISK-001", "draw", {
          channel: "manual",
          status: "unreadable",
          reply: "RAW REPLY",
          preview: { code: "BROKEN CODE" },
          error: failure.message,
          error_detail: failure,
        });
        const fixRun = drawRun("AST-DISK-001", "fix", { channel: "manual", status: "waiting", id: "fix-1" });
        const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValueOnce(bad).mockResolvedValueOnce(fixRun);
        const cancel = vi.spyOn(apiClient, "cancelAiRun").mockResolvedValue({ ...bad, status: "cancelled" });
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw"));
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-run-more"));
        fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-run-manual"));
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-fix"));
        await waitFor(() => expect(cancel).toHaveBeenCalledWith("visual", "p1", bad.id));
        expect(fixDescribe).toHaveBeenCalledWith(
          "p1",
          "AST-DISK-001",
          { code: "BROKEN CODE", error: failure, redraw: false },
          { external: { mode: "describe" } },
        );
        expect(start).toHaveBeenLastCalledWith("visual", "p1", expect.objectContaining({ channel: "manual", label: "Gửi lại Disk kèm lỗi" }));
        expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-status")).toHaveTextContent("Chờ bạn dán câu trả lời");
        expect(start).toHaveBeenCalledTimes(2);
      });

      it("resends the reply text when the refused run kept no code, and marks a redraw", async () => {
        const fixDescribe = describeRequest("fixStoryboardAsset", `${base}/AST-OBSERVER-001/fix`);
        const bad = drawRun("AST-OBSERVER-001", "redraw", {
          status: "unreadable",
          reply: "no fence here",
          error: "Không có code",
          error_detail: { kind: "no_code", message: "Không có code", line: null, snippet: null },
        });
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([bad]);
        vi.spyOn(apiClient, "startAiRun").mockResolvedValue(drawRun("AST-OBSERVER-001", "fix", { status: "running" }));
        vi.spyOn(apiClient, "cancelAiRun").mockResolvedValue({ ...bad, status: "cancelled" });
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-redraw-run"));
        expect(await screen.findByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-draw-error-kind")).toHaveTextContent("Không tìm thấy code");
        fireEvent.click(screen.getByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-fix"));
        await waitFor(() =>
          expect(fixDescribe).toHaveBeenCalledWith(
            "p1",
            "AST-OBSERVER-001",
            { code: "no fence here", error: bad.error_detail, redraw: true },
            { external: { mode: "describe" } },
          ),
        );
      });

      it("redraws with a note after a refusal and cancels the refused run", async () => {
        const bad = drawRun("AST-OBSERVER-001", "redraw", {
          status: "unreadable",
          error: "x",
          error_detail: { kind: "render", message: "Bộ dựng từ chối", line: 7, snippet: "7: > fetch(url);" },
        });
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([bad]);
        const cancel = vi.spyOn(apiClient, "cancelAiRun").mockResolvedValue({ ...bad, status: "cancelled" });
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-redraw-run"));
        fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-redraw-note"));
        await waitFor(() => expect(cancel).toHaveBeenCalledWith("visual", "p1", bad.id));
        expect(await screen.findByTestId("sb-asset-AST-OBSERVER-001-draw-dialog-note")).toBeInTheDocument();
      });

      it("drops a refused run: cancels it and closes the dialog", async () => {
        const bad = drawRun("AST-DISK-001", "draw", {
          status: "unreadable",
          error: "x",
          error_detail: { kind: "wrong_name", message: "Sai tên", line: null, snippet: null },
        });
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([bad]);
        const cancel = vi.spyOn(apiClient, "cancelAiRun").mockResolvedValue({ ...bad, status: "cancelled" });
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-run"));
        expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-draw-error-kind")).toHaveTextContent("Sai tên component");
        fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-drop-error"));
        await waitFor(() => expect(cancel).toHaveBeenCalledWith("visual", "p1", bad.id));
        await waitFor(() => expect(screen.queryByTestId("sb-asset-AST-DISK-001-draw-dialog")).toBeNull());
      });

      it("names a kept refused drawing on its card and opens it from Xem lỗi", async () => {
        const bad = drawRun("AST-DISK-001", "draw", {
          status: "unreadable",
          error: "x",
          error_detail: { kind: "syntax", message: "Lỗi", line: 12, snippet: "12: > <g>" },
        });
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([bad]);
        renderPage();
        expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-failed")).toHaveTextContent("Lỗi vẽ · Lỗi cú pháp TSX · dòng 12");
        expect(screen.queryByTestId("sb-asset-AST-OBSERVER-001-draw-failed")).toBeNull();
        fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-draw-failed-open"));
        expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-fix")).toBeInTheDocument();
      });

      it("does not name a run that got no reply on the card", async () => {
        const failed = drawRun("AST-DISK-001", "draw", { status: "failed", error: "Hết số dư API", error_detail: null });
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([failed]);
        renderPage();
        await screen.findByTestId("sb-asset-AST-DISK-001-draw");
        expect(screen.queryByTestId("sb-asset-AST-DISK-001-draw-failed")).toBeNull();
      });

      describe("with auto-apply on in the extension", () => {
        beforeEach(() => {
          queueAutoApply = true;
        });
        afterEach(() => {
          queueAutoApply = false;
        });

        it("keeps a refused drawing open when the Creator opens it", async () => {
          const bad = drawRun("AST-DISK-001", "draw", {
            status: "unreadable",
            error: "x",
            error_detail: { kind: "syntax", message: "Lỗi", line: 1, snippet: "1: > x" },
          });
          vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([bad]);
          const cancel = vi.spyOn(apiClient, "cancelAiRun").mockResolvedValue({ ...bad, status: "cancelled" });
          renderPage();
          fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-failed-open"));
          expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-fix")).toBeInTheDocument();
          await new Promise((r) => setTimeout(r, 30));
          expect(cancel).not.toHaveBeenCalled();
          expect(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog")).toBeInTheDocument();
        });

        it("Vẽ tất cả keeps a refused drawing open and moves on to the next asset", async () => {
          const second = asset("AST-MOON-001", { status: "planned", name: "Moon", preview_path: "", tier: "support" });
          const items = [...state.assets.items, second];
          state.assets = { ...state.assets, items, ...detailCounts(items) };
          describeRequest("drawStoryboardAsset", `${base}/AST-DISK-001/draw`, "{}");
          const bad = drawRun("AST-DISK-001", "draw", {
            status: "unreadable",
            error: "x",
            error_detail: { kind: "syntax", message: "Lỗi", line: 1, snippet: "1: > x" },
          });
          const next = drawRun("AST-MOON-001", "draw", { status: "running" });
          const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValueOnce(bad).mockResolvedValueOnce(next);
          const cancel = vi.spyOn(apiClient, "cancelAiRun").mockResolvedValue({ ...bad, status: "cancelled" });
          renderPage();
          fireEvent.click(await screen.findByTestId("sb-assets-draw-all"));
          await waitFor(() => expect(start).toHaveBeenCalledTimes(2));
          expect(start).toHaveBeenLastCalledWith("visual", "p1", expect.objectContaining({ label: "Vẽ Moon" }));
          expect(cancel).not.toHaveBeenCalled();
          expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-failed")).toHaveTextContent("Lỗi cú pháp TSX");
        });
      });

      it("shows an API failure as a plain error without the structured actions", async () => {
        const failed = drawRun("AST-DISK-001", "draw", { status: "failed", error: "Hết số dư API", error_detail: null });
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([failed]);
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-run"));
        expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-error")).toHaveTextContent("Hết số dư API");
        expect(screen.queryByTestId("sb-asset-AST-DISK-001-draw-dialog-fix")).toBeNull();
        expect(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-switch-extension")).toBeInTheDocument();
      });

      it("shows a refusal at apply as the structured error", async () => {
        const ready = drawRun("AST-DISK-001", "draw", { status: "ready", preview: { code: "c", png_base64: "AAAA", warnings: [] } });
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValueOnce([ready]);
        vi.spyOn(apiClient, "applyAiRun").mockRejectedValue(new Error("Màu không thuộc kit"));
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-run"));
        fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-apply"));
        vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([
          { ...ready, status: "unreadable", error: "Màu không thuộc kit", error_detail: { kind: "kit", message: "Màu không thuộc kit", line: 9, snippet: "9: > fill" } },
        ]);
        expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-draw-error-kind")).toHaveTextContent("Sai kit/luật style · dòng 9");
      });

      describe("Vẽ tất cả", () => {
        beforeEach(() => {
          const second = asset("AST-MOON-001", { status: "planned", name: "Moon", preview_path: "", tier: "support" });
          const items = [...state.assets.items, second];
          state.assets = { ...state.assets, items, ...detailCounts(items) };
        });

        it("opens one run per asset and the next only after the current one is applied", async () => {
          describeRequest("drawStoryboardAsset", `${base}/AST-DISK-001/draw`, "{}");
          const first = drawRun("AST-DISK-001", "draw", { status: "ready", preview: { code: "c", png_base64: "AAAA", warnings: [] } });
          const second = drawRun("AST-MOON-001", "draw", { status: "ready", preview: { code: "c", png_base64: "BBBB", warnings: [] } });
          const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValueOnce(first).mockResolvedValueOnce(second);
          vi.spyOn(apiClient, "applyAiRun").mockResolvedValue({ run: { ...first, status: "applied" }, state });
          renderPage();
          fireEvent.click(await screen.findByTestId("sb-assets-draw-all"));
          expect(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-apply")).toBeInTheDocument();
          expect(start).toHaveBeenCalledTimes(1);
          expect(start).toHaveBeenLastCalledWith("visual", "p1", expect.objectContaining({ label: "Vẽ Disk", channel: "api" }));
          fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-apply"));
          await waitFor(() => expect(start).toHaveBeenCalledTimes(2));
          expect(start).toHaveBeenLastCalledWith("visual", "p1", expect.objectContaining({ label: "Vẽ Moon", channel: "api" }));
          expect(await screen.findByTestId("sb-asset-AST-MOON-001-draw-dialog-apply")).toBeInTheDocument();
        });

        it("waits on a refused run and ends when the Creator closes the dialog", async () => {
          describeRequest("drawStoryboardAsset", `${base}/AST-DISK-001/draw`, "{}");
          const bad = drawRun("AST-DISK-001", "draw", {
            status: "unreadable",
            error: "x",
            error_detail: { kind: "syntax", message: "Lỗi", line: 1, snippet: "1: > x" },
          });
          const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(bad);
          renderPage();
          fireEvent.click(await screen.findByTestId("sb-assets-draw-all"));
          await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-fix");
          expect(start).toHaveBeenCalledTimes(1);
          fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-draw-dialog-done"));
          await waitFor(() => expect(screen.queryByTestId("sb-asset-AST-DISK-001-draw-dialog")).toBeNull());
          expect(start).toHaveBeenCalledTimes(1);
          expect(screen.queryByTestId("sb-asset-AST-MOON-001-draw-dialog")).toBeNull();
        });

        it("moves to the next asset when the Creator drops the current run", async () => {
          describeRequest("drawStoryboardAsset", `${base}/AST-DISK-001/draw`, "{}");
          const bad = drawRun("AST-DISK-001", "draw", {
            status: "unreadable",
            error: "x",
            error_detail: { kind: "syntax", message: "Lỗi", line: 1, snippet: "1: > x" },
          });
          const next = drawRun("AST-MOON-001", "draw", { status: "running" });
          const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValueOnce(bad).mockResolvedValueOnce(next);
          const cancel = vi.spyOn(apiClient, "cancelAiRun").mockResolvedValue({ ...bad, status: "cancelled" });
          renderPage();
          fireEvent.click(await screen.findByTestId("sb-assets-draw-all"));
          fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-draw-dialog-drop-error"));
          await waitFor(() => expect(cancel).toHaveBeenCalledWith("visual", "p1", bad.id));
          await waitFor(() => expect(start).toHaveBeenCalledTimes(2));
          expect(start).toHaveBeenLastCalledWith("visual", "p1", expect.objectContaining({ label: "Vẽ Moon" }));
        });
      });
    });

    it("puts an asset in the library by default, and lets the Creator untick it or pick a folder", async () => {
      const edit = vi.spyOn(apiClient, "editStoryboardAsset").mockResolvedValue(state);
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-info"));
      const box = await screen.findByTestId("sb-asset-AST-OBSERVER-001-to-library");
      expect(box).toBeChecked();
      const folder = screen.getByTestId("sb-asset-AST-OBSERVER-001-folder");
      expect(folder).toHaveValue("");
      expect(folder).toHaveTextContent("Từ dự án");
      expect(folder).toHaveTextContent("Nhân vật");
      expect(folder).not.toHaveTextContent("Hình mẫu");
      fireEvent.change(folder, { target: { value: "nhan-vat" } });
      await waitFor(() => expect(edit).toHaveBeenCalledWith("p1", "AST-OBSERVER-001", { library_folder_id: "nhan-vat" }));
      fireEvent.click(box);
      await waitFor(() => expect(edit).toHaveBeenCalledWith("p1", "AST-OBSERVER-001", { to_library: false }));
    });

    it("adds an asset by hand with the library tick on", async () => {
      const add = vi.spyOn(apiClient, "addStoryboardAsset").mockResolvedValue(state);
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-add"));
      await screen.findByTestId("sb-asset-dialog");
      expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
      fireEvent.change(screen.getByTestId("sb-asset-name"), { target: { value: "BlackHole" } });
      fireEvent.change(screen.getByTestId("sb-asset-concept"), { target: { value: "scientific_concepts.bh" } });
      fireEvent.change(screen.getByTestId("sb-asset-portrayal"), { target: { value: "Vùng tối uy nghi" } });
      fireEvent.change(screen.getByTestId("sb-asset-must-not"), { target: { value: "không có miệng\nkhông có mắt" } });
      fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
      await waitFor(() =>
        expect(add).toHaveBeenCalledWith("p1", {
          name: "BlackHole",
          concept_id: "scientific_concepts.bh",
          kind: "character",
          type: "",
          parent_asset_id: "",
          visual_rule_refs: [],
          states: [],
          tier: "support",
          closest_view: "medium",
          interactions: [],
          views: ["front"],
          articulation: [],
          portrayal: "Vùng tối uy nghi",
          appearance: "",
          scale: { ref: "", ratio: 0 },
          anchor: "",
          facing: "",
          content: [],
          backdrop_layout: null,
          must_not_imply: ["không có miệng", "không có mắt"],
          palette_tokens: [],
          base_illustration_id: "",
          units: [],
          to_library: true,
          library_folder_id: "",
        }),
      );
    });

    it("sends only the changed fields of an asset and warns that shots using it get stale frames", async () => {
      const edit = vi.spyOn(apiClient, "editStoryboardAsset").mockResolvedValue(state);
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-AST-HERO-001-edit"));
      await screen.findByTestId("sb-asset-dialog");
      expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
      fireEvent.change(screen.getByTestId("sb-asset-portrayal"), { target: { value: "Mới" } });
      expect(screen.getByTestId("sb-asset-impact")).toHaveTextContent("SH-001, SH-002");
      fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
      await waitFor(() => expect(edit).toHaveBeenCalledWith("p1", "AST-HERO-001", { portrayal: "Mới" }));
    });

    it("saves two interactions, two moving parts and three angles, and shows them all when reopened", async () => {
      const add = vi.spyOn(apiClient, "addStoryboardAsset").mockResolvedValue(state);
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-add"));
      await screen.findByTestId("sb-asset-dialog");
      fireEvent.change(screen.getByTestId("sb-asset-name"), { target: { value: "Hand" } });
      fireEvent.change(screen.getByTestId("sb-asset-concept"), { target: { value: "characters.hand" } });
      fireEvent.change(screen.getByTestId("sb-asset-kind"), { target: { value: "prop" } });
      fireEvent.change(screen.getByTestId("sb-asset-closest-view"), { target: { value: "extreme_close" } });
      fireEvent.click(screen.getByTestId("sb-asset-view-three_quarter"));
      fireEvent.click(screen.getByTestId("sb-asset-view-side"));
      fireEvent.click(screen.getByTestId("sb-asset-interaction-add"));
      fireEvent.change(screen.getByTestId("sb-asset-interaction-0-verb"), { target: { value: "pinch" } });
      fireEvent.change(screen.getByTestId("sb-asset-interaction-0-target"), { target: { value: "AST-DISK-001" } });
      fireEvent.change(screen.getByTestId("sb-asset-interaction-0-part"), { target: { value: " thumb " } });
      fireEvent.click(screen.getByTestId("sb-asset-interaction-add"));
      fireEvent.change(screen.getByTestId("sb-asset-interaction-1-verb"), { target: { value: "point" } });
      fireEvent.change(screen.getByTestId("sb-asset-interaction-1-part"), { target: { value: "index" } });
      fireEvent.click(screen.getByTestId("sb-asset-part-add"));
      fireEvent.change(screen.getByTestId("sb-asset-part-0-name"), { target: { value: "thumb" } });
      fireEvent.change(screen.getByTestId("sb-asset-part-0-pivot"), { target: { value: "gốc ngón cái" } });
      fireEvent.click(screen.getByTestId("sb-asset-part-add"));
      fireEvent.change(screen.getByTestId("sb-asset-part-1-name"), { target: { value: "index" } });
      fireEvent.change(screen.getByTestId("sb-asset-part-1-pivot"), { target: { value: "khớp ngón trỏ" } });
      fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
      await waitFor(() =>
        expect(add).toHaveBeenCalledWith(
          "p1",
          expect.objectContaining({
            kind: "prop",
            closest_view: "extreme_close",
            views: ["front", "three_quarter", "side"],
            interactions: [
              { verb: "pinch", target: "AST-DISK-001", part: "thumb" },
              { verb: "point", target: "", part: "index" },
            ],
            articulation: [
              { part: "thumb", pivot: "gốc ngón cái" },
              { part: "index", pivot: "khớp ngón trỏ" },
            ],
          }),
        ),
      );

      const stored = asset("AST-HAND-001", {
        name: "Hand",
        kind: "prop",
        closest_view: "extreme_close",
        views: ["front", "three_quarter", "side"],
        interactions: [
          { verb: "pinch", target: "AST-DISK-001", part: "thumb" },
          { verb: "point", target: "", part: "index" },
        ],
        articulation: [
          { part: "thumb", pivot: "gốc ngón cái" },
          { part: "index", pivot: "khớp ngón trỏ" },
        ],
      });
      state = {
        ...state,
        assets: { ...state.assets, items: [...state.assets.items, stored] },
      };
      cleanup();
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-AST-HAND-001-edit"));
      await screen.findByTestId("sb-asset-dialog");
      expect(screen.getByTestId("sb-asset-closest-view")).toHaveValue("extreme_close");
      expect(screen.getByTestId("sb-asset-view-front")).toBeChecked();
      expect(screen.getByTestId("sb-asset-view-three_quarter")).toBeChecked();
      expect(screen.getByTestId("sb-asset-view-side")).toBeChecked();
      expect(screen.getByTestId("sb-asset-view-back")).not.toBeChecked();
      expect(screen.getByTestId("sb-asset-interaction-0-verb")).toHaveValue("pinch");
      expect(screen.getByTestId("sb-asset-interaction-0-target")).toHaveValue("AST-DISK-001");
      expect(screen.getByTestId("sb-asset-interaction-0-part")).toHaveValue("thumb");
      expect(screen.getByTestId("sb-asset-interaction-1-verb")).toHaveValue("point");
      expect(screen.getByTestId("sb-asset-part-0-pivot")).toHaveValue("gốc ngón cái");
      expect(screen.getByTestId("sb-asset-part-1-name")).toHaveValue("index");
    });

    it("names the tier by the kind and will not save an asset with no angle", async () => {
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-add"));
      await screen.findByTestId("sb-asset-dialog");
      fireEvent.change(screen.getByTestId("sb-asset-name"), { target: { value: "Cup" } });
      fireEvent.change(screen.getByTestId("sb-asset-concept"), { target: { value: "props.cup" } });
      const tier = screen.getByTestId("sb-asset-tier");
      expect(tier).toHaveTextContent("B phụ");
      fireEvent.change(screen.getByTestId("sb-asset-kind"), { target: { value: "prop" } });
      expect(tier).toHaveTextContent("Trang trí");
      fireEvent.change(screen.getByTestId("sb-asset-kind"), { target: { value: "graphic" } });
      expect(tier).toHaveTextContent("Phụ trợ");
      fireEvent.change(screen.getByTestId("sb-asset-kind"), { target: { value: "backdrop" } });
      expect(tier).toHaveTextContent("Xa");
      fireEvent.change(screen.getByTestId("sb-asset-kind"), { target: { value: "prop" } });
      expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeEnabled();
      fireEvent.click(screen.getByTestId("sb-asset-view-front"));
      expect(screen.getByTestId("sb-asset-views-error")).toBeInTheDocument();
      expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
    });

    it("keeps a backdrop to one angle", async () => {
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-add"));
      await screen.findByTestId("sb-asset-dialog");
      fireEvent.click(screen.getByTestId("sb-asset-view-side"));
      fireEvent.change(screen.getByTestId("sb-asset-kind"), { target: { value: "backdrop" } });
      expect(screen.getByTestId("sb-asset-view-front")).toBeChecked();
      expect(screen.getByTestId("sb-asset-view-side")).not.toBeChecked();
      fireEvent.click(screen.getByTestId("sb-asset-view-top"));
      expect(screen.getByTestId("sb-asset-view-top")).toBeChecked();
      expect(screen.getByTestId("sb-asset-view-front")).not.toBeChecked();
    });

    it("will not save an interaction without a part or a moving part without a pivot", async () => {
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-add"));
      await screen.findByTestId("sb-asset-dialog");
      fireEvent.change(screen.getByTestId("sb-asset-name"), { target: { value: "Cup" } });
      fireEvent.change(screen.getByTestId("sb-asset-concept"), { target: { value: "props.cup" } });
      fireEvent.click(screen.getByTestId("sb-asset-interaction-add"));
      expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
      fireEvent.click(screen.getByTestId("sb-asset-interaction-0-remove"));
      expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeEnabled();
      fireEvent.click(screen.getByTestId("sb-asset-part-add"));
      fireEvent.change(screen.getByTestId("sb-asset-part-0-name"), { target: { value: "lid" } });
      expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
    });

    it("shows kind, tier, closest view, computed detail level, interactions by target name, parts and angles", async () => {
      state = {
        ...state,
        assets: {
          ...state.assets,
          items: state.assets.items.map((a) =>
            a.asset_id === "AST-HERO-001"
              ? {
                  ...a,
                  closest_view: "extreme_close" as const,
                  detail_level: "rich" as const,
                  views: ["front" as const, "side" as const],
                  interactions: [{ verb: "grip" as const, target: "AST-DISK-001", part: "thumb" }],
                  articulation: [{ part: "thumb", pivot: "gốc ngón cái" }],
                }
              : a,
          ),
        },
      };
      renderPage();
      const row = await screen.findByTestId("sb-asset-AST-HERO-001-kind");
      expect(row).toHaveTextContent("Nhân vật · A chính · Cận đặc tả · Chi tiết kỹ");
      expect(screen.getByTestId("sb-asset-AST-HERO-001-views")).toHaveTextContent("Chính diện, Cạnh bên");
      expect(screen.getByTestId("sb-asset-AST-HERO-001-interactions")).toHaveTextContent("Nắm Disk bằng thumb");
      expect(screen.getByTestId("sb-asset-AST-HERO-001-parts")).toHaveTextContent("thumb (gốc ngón cái)");
    });

    it("will not delete an asset a shot uses, and asks before deleting one nobody uses", async () => {
      const del = vi.spyOn(apiClient, "deleteStoryboardAsset").mockResolvedValue(state);
      renderPage();
      expect(await screen.findByTestId("sb-asset-AST-HERO-001-delete")).toBeDisabled();
      fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-delete"));
      expect(await screen.findByTestId("sb-asset-delete-impact")).toHaveTextContent("Chưa shot nào dùng");
      expect(del).not.toHaveBeenCalled();
      fireEvent.click(screen.getByTestId("sb-asset-delete-dialog-confirm"));
      await waitFor(() => expect(del).toHaveBeenCalledWith("p1", "AST-DISK-001"));
    });

    it("lists the assets with the AI on the step's channel, and shows the run while it goes", async () => {
      const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ path: "/v1/projects/p1/storyboard/assets/generate" }));
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-assets-generate"));
      expect(await screen.findByTestId("sb-assets-dialog")).toHaveTextContent("Danh sách về “Chờ duyệt”");
      fireEvent.click(screen.getByTestId("sb-assets-dialog-run"));
      await waitFor(() =>
        expect(start).toHaveBeenCalledWith("visual", "p1", {
          label: expect.any(String),
          request: expect.objectContaining({ method: "POST", path: "/v1/projects/p1/storyboard/assets/generate", body: JSON.stringify({ note: "" }) }),
          channel: "api",
        }),
      );
      expect(await screen.findByTestId("sb-assets-dialog-status")).toHaveTextContent("Đang gọi API");
      fireEvent.click(screen.getByTestId("sb-assets-dialog-done"));
      expect(await screen.findByTestId("sb-assets-run")).toHaveTextContent("Đang gọi API… · API");
    });

    it("shows the units and the detail state of each asset, and holds the draw until it has detail", async () => {
      const listed = baseState();
      listed.assets.items = listed.assets.items.map((a) =>
        a.asset_id === "AST-DISK-001" ? { ...a, has_detail: false, portrayal: "", units: ["VP-001", "VP-003"] } : a,
      );
      listed.assets = { ...listed.assets, ...detailCounts(listed.assets.items) };
      state = listed;
      const draw = vi.spyOn(apiClient, "drawStoryboardAsset").mockResolvedValue(state);
      renderPage();
      expect(await screen.findByTestId("sb-asset-AST-DISK-001-detail-state")).toHaveTextContent("Chưa có chi tiết");
      expect(screen.getByTestId("sb-asset-AST-DISK-001-units")).toHaveTextContent("VP-001");
      expect(screen.getByTestId("sb-asset-AST-DISK-001-units")).toHaveTextContent("VP-003");
      expect(screen.getByTestId("sb-asset-AST-DISK-001-portrayal")).toHaveTextContent("Chưa viết chi tiết");
      expect(screen.getByTestId("sb-asset-AST-OBSERVER-001-detail-state")).toHaveTextContent("Đã có chi tiết");
      const drawButton = screen.getByTestId("sb-asset-AST-DISK-001-draw");
      expect(drawButton).toBeDisabled();
      expect(drawButton).toHaveAttribute("title", "Viết chi tiết cho tài sản này trước khi vẽ");
      expect(screen.getByTestId("sb-asset-AST-DISK-001-draw-reason")).toHaveTextContent("Viết chi tiết cho tài sản này");
      fireEvent.click(drawButton);
      expect(draw).not.toHaveBeenCalled();
    });

    it("writes one asset's detail with the note, from its card", async () => {
      const start = vi
        .spyOn(apiClient, "startAiRun")
        .mockResolvedValue(aiRun({ path: "/v1/projects/p1/storyboard/assets/AST-DISK-001/detail" }));
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-AST-DISK-001-detail"));
      expect(await screen.findByTestId("sb-asset-AST-DISK-001-detail-dialog")).toHaveTextContent("chỉ đọc mục khái niệm");
      fireEvent.change(screen.getByTestId("sb-asset-AST-DISK-001-detail-dialog-note"), { target: { value: " dịu hơn " } });
      fireEvent.click(screen.getByTestId("sb-asset-AST-DISK-001-detail-dialog-run"));
      await waitFor(() =>
        expect(start).toHaveBeenCalledWith("visual", "p1", {
          label: expect.any(String),
          request: expect.objectContaining({ method: "POST", path: "/v1/projects/p1/storyboard/assets/AST-DISK-001/detail", body: JSON.stringify({ note: "dịu hơn" }) }),
          channel: "api",
        }),
      );
    });

    describe("run card of the asset detail", () => {
      function withoutDetail(ids: string[]): StoryboardState {
        const s2 = baseState();
        s2.assets.items = s2.assets.items.map((a) => (ids.includes(a.asset_id) ? { ...a, has_detail: false, portrayal: "" } : a));
        s2.assets = { ...s2.assets, ...detailCounts(s2.assets.items) };
        return s2;
      }
      const detailPath = (id: string) => `/v1/projects/p1/storyboard/assets/${id}/detail`;
      const detailDialog = (id: string) => `sb-asset-${id}-detail-dialog`;

      /** Every asset's run is described to its dialog and starts with the given status on its own path. */
      function fakeDetailRuns(status: apiClient.AiRun["status"] = "ready") {
        vi.spyOn(apiClient, "generateStoryboardAssetDetail").mockImplementation(async (_p, id) => {
          throw new apiClient.ExternalRequestDescribed({ gateway: "g", method: "POST", path: detailPath(id), body: "{}" });
        });
        const start = vi.spyOn(apiClient, "startAiRun").mockImplementation(async (_s, _p, input) =>
          aiRun({
            id: `run-${input.request.path}`,
            label: input.label,
            path: input.request.path,
            channel: input.channel,
            status,
            preview: status === "ready" ? {} : null,
          }),
        );
        const apply = vi.spyOn(apiClient, "applyAiRun").mockImplementation(async (_s, _p, runId) => ({
          run: aiRun({ id: runId, status: "applied" }),
          state,
        }));
        const cancel = vi.spyOn(apiClient, "cancelAiRun").mockImplementation(async (_s, _p, runId) =>
          aiRun({ id: runId, status: "cancelled" }),
        );
        return { start, apply, cancel };
      }

      it("writes the first asset without detail in its own dialog on the default channel and marks the queue on the rows", async () => {
        state = withoutDetail(["AST-OBSERVER-001", "AST-DISK-001"]);
        const { start } = fakeDetailRuns();
        renderPage();
        expect(await screen.findByTestId("sb-detail-counts")).toHaveTextContent("1/3 tài sản đã có chi tiết");
        expect(screen.getByTestId("sb-detail-generate")).toHaveTextContent("Viết chi tiết cho 2 tài sản (API)");
        fireEvent.click(screen.getByTestId("sb-detail-generate"));
        expect(await screen.findByTestId(detailDialog("AST-OBSERVER-001"))).toBeInTheDocument();
        await waitFor(() =>
          expect(start).toHaveBeenCalledWith("visual", "p1", {
            label: expect.any(String),
            request: expect.objectContaining({ method: "POST", path: detailPath("AST-OBSERVER-001") }),
            channel: "api",
          }),
        );
        expect(start).toHaveBeenCalledTimes(1);
        expect(screen.queryByTestId(detailDialog("AST-DISK-001"))).toBeNull();
        expect(screen.getByTestId("sb-detail-progress")).toHaveTextContent("Đang viết chi tiết 1/2 · AST-OBSERVER-001 (API)");
        expect(screen.getByTestId("sb-asset-AST-OBSERVER-001-detail-state")).toHaveTextContent("Đang viết");
        expect(screen.getByTestId("sb-asset-AST-DISK-001-detail-state")).toHaveTextContent("Chờ lượt");
        expect(screen.getByTestId("sb-detail-generate")).toBeDisabled();
        expect(screen.getByTestId("sb-assets-generate")).toBeDisabled();
      });

      it("opens the next asset without detail once the run was applied", async () => {
        state = withoutDetail(["AST-OBSERVER-001", "AST-DISK-001"]);
        const { start, apply } = fakeDetailRuns();
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-detail-generate"));
        fireEvent.click(await screen.findByTestId(`${detailDialog("AST-OBSERVER-001")}-apply`));
        await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
        expect(await screen.findByTestId(detailDialog("AST-DISK-001"))).toBeInTheDocument();
        await waitFor(() =>
          expect(start).toHaveBeenLastCalledWith(
            "visual",
            "p1",
            expect.objectContaining({ request: expect.objectContaining({ path: detailPath("AST-DISK-001") }), channel: "api" }),
          ),
        );
        expect(screen.getByTestId("sb-detail-progress")).toHaveTextContent("2/2 · AST-DISK-001");
      });

      it("stops the queue from the card and cancels the run still waiting for its reply", async () => {
        state = withoutDetail(["AST-OBSERVER-001", "AST-DISK-001"]);
        const { start, cancel } = fakeDetailRuns("running");
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-detail-generate"));
        await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
        fireEvent.click(await screen.findByTestId("sb-detail-stop"));
        await waitFor(() => expect(cancel).toHaveBeenCalledWith("visual", "p1", `run-${detailPath("AST-OBSERVER-001")}`));
        expect(await screen.findByTestId("sb-detail-notice")).toHaveTextContent("Đã dừng ở tài sản 1/2 · AST-OBSERVER-001");
        await waitFor(() => expect(screen.queryByTestId(detailDialog("AST-OBSERVER-001"))).toBeNull());
        expect(screen.queryByTestId(detailDialog("AST-DISK-001"))).toBeNull();
        expect(start).toHaveBeenCalledTimes(1);
        expect(screen.getByTestId("sb-detail-generate")).toBeEnabled();
      });

      it("ends the queue when the asset's dialog is closed, without cancelling its run", async () => {
        state = withoutDetail(["AST-OBSERVER-001", "AST-DISK-001"]);
        const { start, cancel } = fakeDetailRuns();
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-detail-generate"));
        fireEvent.click(await screen.findByTestId(`${detailDialog("AST-OBSERVER-001")}-done`));
        await waitFor(() => expect(screen.queryByTestId(detailDialog("AST-OBSERVER-001"))).toBeNull());
        expect(screen.queryByTestId(detailDialog("AST-DISK-001"))).toBeNull();
        expect(start).toHaveBeenCalledTimes(1);
        expect(cancel).not.toHaveBeenCalled();
        await waitFor(() => expect(screen.queryByTestId("sb-detail-progress")).toBeNull());
      });

      it("has nothing to write once every asset has its detail", async () => {
        renderPage();
        expect(await screen.findByTestId("sb-detail-generate")).toBeDisabled();
        expect(screen.getByTestId("sb-detail-generate")).toHaveTextContent("Mọi tài sản đã có chi tiết");
      });

      it("offers the system's model and manual without the extension and disables only the extension", async () => {
        state = withoutDetail(["AST-DISK-001"]);
        queueAvailable = false;
        renderPage();
        fireEvent.click(await screen.findByTestId("sb-detail-generate-more"));
        expect(screen.getByTestId("sb-detail-generate-extension")).toBeDisabled();
        expect(screen.getByTestId("sb-detail-generate-manual")).toBeEnabled();
        expect(screen.getByTestId("sb-detail-generate-api")).toBeEnabled();
      });
    });

    it("lets the Creator tick the units of an asset and sends them with the other changes", async () => {
      const edit = vi.spyOn(apiClient, "editStoryboardAsset").mockResolvedValue(state);
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-AST-HERO-001-edit"));
      await screen.findByTestId("sb-asset-dialog");
      expect(screen.getByTestId("sb-asset-unit-VP-001")).toBeChecked();
      expect(screen.getByTestId("sb-asset-unit-VP-002")).not.toBeChecked();
      fireEvent.click(screen.getByTestId("sb-asset-unit-VP-003"));
      fireEvent.click(screen.getByTestId("sb-asset-unit-VP-002"));
      expect(screen.getByTestId("sb-asset-impact")).toHaveTextContent("Chưa vẽ");
      fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
      await waitFor(() => expect(edit).toHaveBeenCalledWith("p1", "AST-HERO-001", { units: ["VP-001", "VP-002", "VP-003"] }));
    });

    it("saves an asset with no detail yet and keeps its detail fields editable", async () => {
      const add = vi.spyOn(apiClient, "addStoryboardAsset").mockResolvedValue(state);
      renderPage();
      fireEvent.click(await screen.findByTestId("sb-asset-add"));
      await screen.findByTestId("sb-asset-dialog");
      fireEvent.change(screen.getByTestId("sb-asset-name"), { target: { value: "Probe" } });
      fireEvent.change(screen.getByTestId("sb-asset-concept"), { target: { value: "objects.probe" } });
      fireEvent.click(screen.getByTestId("sb-asset-unit-VP-002"));
      fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
      await waitFor(() =>
        expect(add).toHaveBeenCalledWith(
          "p1",
          expect.objectContaining({ name: "Probe", portrayal: "", units: ["VP-002"], must_not_imply: [] }),
        ),
      );
    });

    it("holds drawing until the asset list is approved and says why", async () => {
      renderPage();
      const draw = await screen.findByTestId("sb-asset-AST-DISK-001-draw");
      expect(draw).toBeDisabled();
      expect(draw).toHaveAttribute("title", "Duyệt danh sách tài sản ở khối 1 trước khi vẽ");
      expect(screen.getByTestId("sb-asset-AST-OBSERVER-001-redraw")).toBeDisabled();
    });

    it("approves the list once every asset has its detail, whether drawn or not", async () => {
      const approve = vi.spyOn(apiClient, "approveStoryboardAssetList").mockResolvedValue(state);
      state = baseState();
      state.assets = {
        ...state.assets,
        items: state.assets.items.map((a, i) => (i === 2 ? { ...a, has_detail: false, portrayal: "" } : a)),
      };
      const { unmount } = renderPage();
      expect(await screen.findByTestId("sb-assets-approve")).toBeDisabled();
      expect(screen.getByTestId("sb-assets-approve-blocker")).toHaveTextContent(
        `Viết chi tiết trước khi duyệt danh sách: ${state.assets.items[2].asset_id}`,
      );
      unmount();
      state = baseState();
      renderPage();
      const button = await screen.findByTestId("sb-assets-approve");
      expect(button).toBeEnabled();
      fireEvent.click(button);
      await waitFor(() => expect(approve).toHaveBeenCalledWith("p1"));
    });
  });

  describe("tab Shot", () => {
    it("shows every shot as a tile grouped by beat and unit, with nothing folded", async () => {
      renderPage();
      await openShotsTab();
      // VP-001 holds only an approved shot and VP-002 is half approved: every tile shows all the same.
      expect(await screen.findByTestId("sb-tile-SH-001")).toBeInTheDocument();
      expect(screen.getByTestId("sb-tile-SH-001-frame")).toBeInTheDocument();
      expect(screen.getByTestId("sb-tile-SH-002")).toBeInTheDocument();
      expect(screen.getByTestId("sb-tile-SH-003-stale")).toHaveTextContent("Khung cũ");
      expect(screen.getByTestId("sb-tile-SH-004-missing")).toHaveTextContent("Thiếu tài sản");
      expect(screen.getByTestId("sb-unit-VP-001-status")).toHaveTextContent("Unit đã duyệt");
      expect(screen.getByTestId("sb-view-beat")).toHaveAttribute("aria-pressed", "true");
      // No shot detail on the page: it lives in the modal.
      expect(screen.queryByTestId("sb-shot-SH-001")).toBeNull();
    });

    it("shows an approved beat as approved and takes it back from its header", async () => {
      const done = baseState();
      for (const u of done.beats[0].units) {
        u.shots = u.shots.map((s) => ({ ...s, status: "approved" as const, frame: { ...s.frame, stale: false }, missing_assets: [], problems: [] }));
        u.approved = true;
      }
      done.beats[0].approved = true;
      state = done;
      const unapprove = vi.spyOn(apiClient, "unapproveStoryboardShot").mockResolvedValue(done);
      renderPage();
      await openShotsTab();
      expect(await screen.findByTestId("sb-beat-b1-status")).toHaveTextContent("Beat đã duyệt");
      expect(screen.getByTestId("sb-tile-SH-001")).toBeInTheDocument();
      fireEvent.click(screen.getByTestId("sb-beat-b1-unapprove"));
      const shots = done.beats[0].units.flatMap((u) => u.shots.map((s) => [u.unit_id, s.shot_id]));
      await waitFor(() => expect(unapprove).toHaveBeenCalledTimes(shots.length));
      for (const [unitId, shotId] of shots) {
        expect(unapprove).toHaveBeenCalledWith("p1", unitId, shotId);
      }
    });

    it("takes back an approved unit's shots from its header", async () => {
      const unapprove = vi.spyOn(apiClient, "unapproveStoryboardShot").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      fireEvent.click(await screen.findByTestId("sb-unit-VP-001-unapprove"));
      await waitFor(() => expect(unapprove).toHaveBeenCalledWith("p1", "VP-001", "SH-001"));
      expect(unapprove).toHaveBeenCalledTimes(1);
    });

    it("opens the AI rewrite of an approved unit from its header", async () => {
      state = baseState({ assets: allApprovedAssets() });
      renderPage();
      await openShotsTab();
      const rewrite = await screen.findByTestId("sb-unit-VP-001-ai");
      expect(rewrite).toBeEnabled();
      fireEvent.click(rewrite);
      expect(await screen.findByTestId("sb-unit-VP-001-ai-dialog-run-more")).toBeInTheDocument();
    });

    it("folds and opens a section that is not done yet", async () => {
      renderPage();
      await openShotsTab();
      expect(await screen.findByTestId("sb-section-shots-toggle")).toHaveTextContent("Thu gọn");
      expect(screen.getByTestId("sb-tile-SH-001")).toBeInTheDocument();
      fireEvent.click(screen.getByTestId("sb-section-shots-toggle"));
      await waitFor(() => expect(screen.queryByTestId("sb-tile-SH-001")).toBeNull());
      fireEvent.click(screen.getByTestId("sb-section-shots-toggle"));
      expect(await screen.findByTestId("sb-tile-SH-001")).toBeInTheDocument();
    });

    it("opens a shot from its tile in a modal and moves between shots with the buttons and arrow keys", async () => {
      renderPage();
      await openShotsTab();
      await openShot("SH-002");
      expect(screen.getByTestId("sb-shot-modal-where")).toHaveTextContent("VP-002");
      expect(screen.getByTestId("sb-shot-modal-pos")).toHaveTextContent("2/4");
      fireEvent.click(screen.getByTestId("sb-shot-modal-next"));
      expect(await screen.findByTestId("sb-shot-SH-003")).toBeInTheDocument();
      fireEvent.keyDown(document, { key: "ArrowRight" });
      expect(await screen.findByTestId("sb-shot-SH-004")).toBeInTheDocument();
      expect(screen.getByTestId("sb-shot-modal-next")).toBeDisabled();
      fireEvent.keyDown(document, { key: "ArrowLeft" });
      expect(await screen.findByTestId("sb-shot-SH-003")).toBeInTheDocument();
      fireEvent.click(screen.getByTestId("sb-shot-modal-done"));
      await waitFor(() => expect(screen.queryByTestId("sb-shot-modal")).toBeNull());
    });

    it("closes only the edit form on Esc and keeps the shot modal open", async () => {
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      fireEvent.click(screen.getByTestId("sb-shot-SH-003-edit"));
      await screen.findByTestId("sb-shot-dialog");
      // The arrow keys move the caret in the form, not the shot behind it.
      fireEvent.keyDown(document, { key: "ArrowRight" });
      expect(screen.getByTestId("sb-shot-SH-003")).toBeInTheDocument();
      fireEvent.keyDown(document, { key: "Escape" });
      await waitFor(() => expect(screen.queryByTestId("sb-shot-dialog")).toBeNull());
      expect(screen.getByTestId("sb-shot-modal")).toBeInTheDocument();
    });

    it("moves to the next shot waiting for approval once a shot is approved", async () => {
      const ready = baseState();
      const vp2 = ready.beats[0].units[1];
      vp2.shots[1] = { ...vp2.shots[1], frame: { drawn: true, stale: false, path: "storyboard/SH-003.png", error: "" } };
      state = ready;
      vi.spyOn(apiClient, "approveStoryboardShot").mockResolvedValue(ready);
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      fireEvent.click(screen.getByTestId("sb-shot-SH-003-approve"));
      expect(await screen.findByTestId("sb-shot-SH-004")).toBeInTheDocument();
    });

    it("shows the whole film in one grid, remembers the choice per project, and opens a shot from it", async () => {
      const { unmount } = renderPage();
      await openShotsTab();
      fireEvent.click(await screen.findByTestId("sb-view-film"));
      expect(screen.getByTestId("sb-film")).toBeInTheDocument();
      expect(screen.queryByTestId("sb-beats")).toBeNull();
      expect(screen.getByTestId("sb-tile-SH-003")).toHaveTextContent("VP-002 · SH-003");
      expect(window.localStorage.getItem("storyboard.shotsView.p1")).toBe("film");
      unmount();
      renderPage();
      expect(await screen.findByTestId("sb-film")).toBeInTheDocument();
      await openShot("SH-001");
      expect(screen.getByTestId("sb-shot-SH-001-frame")).toBeInTheDocument();
      fireEvent.click(screen.getByTestId("sb-shot-modal-done"));
      fireEvent.click(screen.getByTestId("sb-view-beat"));
      expect(await screen.findByTestId("sb-beats")).toBeInTheDocument();
      expect(window.localStorage.getItem("storyboard.shotsView.p1")).toBe("beat");
    });

    it("shows a stale frame, missing assets and a frame error on the shot", async () => {
      const failing = baseState();
      failing.beats[0].units[2].shots[0] = {
        ...failing.beats[0].units[2].shots[0],
        frame: { drawn: false, stale: false, path: "", error: "Bộ dựng không chạy được" },
      };
      state = failing;
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      expect(await screen.findByTestId("sb-shot-SH-003-stale")).toHaveTextContent("Khung cũ");
      expect(screen.getByTestId("sb-shot-SH-003-frame")).toHaveAttribute(
        "src",
        expect.stringContaining("/v1/projects/p1/storyboard/frames/SH-003"),
      );
      fireEvent.click(screen.getByTestId("sb-shot-modal-next"));
      expect(await screen.findByTestId("sb-shot-SH-004-missing")).toHaveTextContent("AST-DISK-001");
      expect(screen.getByTestId("sb-shot-SH-004-missing-chip")).toHaveTextContent("Thiếu tài sản");
      expect(screen.getByTestId("sb-shot-SH-004-frame-error")).toHaveTextContent("Bộ dựng không chạy được");
      expect(screen.getByTestId("sb-shot-SH-004-frame-empty")).toHaveTextContent("Dựng khung lỗi");
      expect(screen.getByTestId("sb-shot-SH-004-approve")).toBeDisabled();
      expect(screen.getByTestId("sb-shot-SH-004-redraw")).toBeDisabled();
    });

    it("says so when the frame image cannot be loaded", async () => {
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      fireEvent.error(await screen.findByTestId("sb-shot-SH-003-frame"));
      expect(screen.getByTestId("sb-shot-SH-003-frame-empty")).toHaveTextContent("Không tải được ảnh khung");
    });

    it("blocks approving a shot whose frame is stale and approves one that can be", async () => {
      const approve = vi.spyOn(apiClient, "approveStoryboardShot").mockResolvedValue(state);
      const clean = baseState();
      clean.beats[0].units[1].shots[1] = { ...clean.beats[0].units[1].shots[1], frame: { drawn: true, stale: false, path: "storyboard/SH-003.png", error: "" } };
      state = clean;
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      fireEvent.click(await screen.findByTestId("sb-shot-SH-003-approve"));
      await waitFor(() => expect(approve).toHaveBeenCalledWith("p1", "VP-002", "SH-003"));
    });

    it("explains why a shot with a stale frame cannot be approved yet", async () => {
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      const approve = await screen.findByTestId("sb-shot-SH-003-approve");
      expect(approve).toBeDisabled();
      expect(approve).toHaveAttribute("title", expect.stringContaining("Khung đã cũ"));
    });

    it("takes an approval back and keeps the shot open in the modal", async () => {
      const unapprove = vi.spyOn(apiClient, "unapproveStoryboardShot").mockResolvedValue(
        (() => {
          const next = baseState();
          next.beats[0].units[1].shots[0] = { ...next.beats[0].units[1].shots[0], status: "pending" };
          return next;
        })(),
      );
      renderPage();
      await openShotsTab();
      await openShot("SH-002");
      fireEvent.click(screen.getByTestId("sb-shot-SH-002-unapprove"));
      await waitFor(() => expect(unapprove).toHaveBeenCalledWith("p1", "VP-002", "SH-002"));
      expect(await screen.findByTestId("sb-shot-SH-002-approve")).toBeInTheDocument();
    });

    it("approves every shot that can be approved", async () => {
      const all = vi.spyOn(apiClient, "approveAllStoryboard").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      // SH-003 has a stale frame and SH-004 misses an asset: nothing can be approved.
      expect(await screen.findByTestId("sb-shots-bulk-approve")).toBeDisabled();
      expect(all).not.toHaveBeenCalled();
    });

    it("edits a shot with closed lists for positions and camera views and sends only what changed", async () => {
      const edit = vi.spyOn(apiClient, "editStoryboardShot").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      fireEvent.click(await screen.findByTestId("sb-shot-SH-003-edit"));
      await screen.findByTestId("sb-shot-dialog");
      const positions = Array.from(
        screen.getByTestId("sb-shot-subject-position").querySelectorAll("option"),
      ).map((o) => (o as HTMLOptionElement).value);
      expect(positions).toEqual(["", ...apiClient.SHOT_POSITIONS]);
      const cameras = Array.from(screen.getByTestId("sb-shot-camera").querySelectorAll("option")).map(
        (o) => (o as HTMLOptionElement).value,
      );
      expect(cameras).toEqual(["", ...apiClient.SHOT_CAMERA_VIEWS]);
      expect(screen.getByTestId("sb-shot-impact")).toHaveTextContent("Chưa duyệt");
      expect(screen.getByTestId("sb-shot-dialog-confirm")).toBeDisabled();
      fireEvent.change(screen.getByTestId("sb-shot-camera"), { target: { value: "close" } });
      fireEvent.click(screen.getByTestId("sb-shot-label-add"));
      fireEvent.change(screen.getByTestId("sb-shot-label-0-text"), { target: { value: " Góc nhìn A " } });
      fireEvent.change(screen.getByTestId("sb-shot-label-0-style"), { target: { value: "callout" } });
      fireEvent.click(screen.getByTestId("sb-shot-dialog-confirm"));
      await waitFor(() =>
        expect(edit).toHaveBeenCalledWith("p1", "VP-002", "SH-003", {
          composition: {
            subject: "AST-HERO-001",
            subject_position: "lower_left",
            main_object: "",
            main_object_position: "",
            subject_angle: "",
            main_object_angle: "",
            camera_view: "close",
          },
          on_screen_text: [{ text: "Góc nhìn A", target: "AST-HERO-001", style: "callout" }],
        }),
      );
    });

    it("blocks saving a label without text or whose object is no longer drawn", async () => {
      const edit = vi.spyOn(apiClient, "editStoryboardShot").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      fireEvent.click(await screen.findByTestId("sb-shot-SH-003-edit"));
      await screen.findByTestId("sb-shot-dialog");
      fireEvent.click(screen.getByTestId("sb-shot-label-add"));
      expect(screen.getByTestId("sb-shot-label-0-error")).toHaveTextContent("chưa có chữ");
      expect(screen.getByTestId("sb-shot-dialog-confirm")).toBeDisabled();
      fireEvent.change(screen.getByTestId("sb-shot-label-0-text"), { target: { value: "Vành" } });
      expect(screen.queryByTestId("sb-shot-label-0-error")).not.toBeInTheDocument();
      expect(screen.getByTestId("sb-shot-dialog-confirm")).toBeEnabled();
      // Un-ticking the asset removes the object from the frame: the label points at nothing.
      fireEvent.click(screen.getByTestId("sb-shot-ref-AST-HERO-001"));
      expect(screen.getByTestId("sb-shot-label-0-error")).toHaveTextContent("không còn được vẽ");
      expect(screen.getByTestId("sb-shot-dialog-confirm")).toBeDisabled();
      fireEvent.click(screen.getByTestId("sb-shot-label-0-remove"));
      expect(screen.queryByTestId("sb-shot-label-0-text")).not.toBeInTheDocument();
      expect(edit).not.toHaveBeenCalled();
    });

    it("locks editing, redrawing and deleting an approved shot until its approval is taken back", async () => {
      renderPage();
      await openShotsTab();
      await openShot("SH-002");
      for (const action of ["edit", "redraw", "delete"]) {
        const button = screen.getByTestId(`sb-shot-SH-002-${action}`);
        expect(button).toBeDisabled();
        expect(button).toHaveAttribute("title", expect.stringContaining("bấm “Bỏ duyệt” trước"));
      }
      expect(screen.getByTestId("sb-shot-SH-002-unapprove")).toBeEnabled();
    });

    it("adds a shot at the end of a unit", async () => {
      const add = vi.spyOn(apiClient, "addStoryboardShot").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      fireEvent.click(await screen.findByTestId("sb-unit-VP-003-add-shot"));
      await screen.findByTestId("sb-shot-dialog");
      fireEvent.change(screen.getByTestId("sb-shot-purpose"), { target: { value: "Cho thấy vành" } });
      fireEvent.change(screen.getByTestId("sb-shot-subject"), { target: { value: "AST-HERO-001" } });
      fireEvent.change(screen.getByTestId("sb-shot-subject-position"), { target: { value: "center" } });
      fireEvent.change(screen.getByTestId("sb-shot-camera"), { target: { value: "medium" } });
      fireEvent.change(screen.getByTestId("sb-shot-action"), { target: { value: "Vành xoáy" } });
      fireEvent.click(screen.getByTestId("sb-shot-dialog-confirm"));
      await waitFor(() => expect(add).toHaveBeenCalled());
      expect(add.mock.calls[0].slice(0, 2)).toEqual(["p1", "VP-003"]);
      expect(add.mock.calls[0][2]).toMatchObject({
        shot_purpose: "Cho thấy vành",
        action_summary: "Vành xoáy",
        composition: { subject: "AST-HERO-001", subject_position: "center", main_object: "", camera_view: "medium" },
      });
    });

    it("asks before deleting a shot, and will not delete the last shot of a unit", async () => {
      const del = vi.spyOn(apiClient, "deleteStoryboardShot").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      await openShot("SH-004");
      expect(await screen.findByTestId("sb-shot-SH-004-delete")).toBeDisabled();
      fireEvent.click(screen.getByTestId("sb-shot-modal-prev"));
      fireEvent.click(await screen.findByTestId("sb-shot-SH-003-delete"));
      expect(await screen.findByTestId("sb-shot-SH-003-delete-impact")).toHaveTextContent("Xoá shot SH-003");
      expect(del).not.toHaveBeenCalled();
      fireEvent.click(screen.getByTestId("sb-shot-SH-003-delete-dialog-confirm"));
      await waitFor(() => expect(del).toHaveBeenCalledWith("p1", "VP-002", "SH-003"));
    });

    it("redraws every stale frame one shot after another, then lets the rest be approved", async () => {
      const redraw = vi.spyOn(apiClient, "redrawStoryboardFrame").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      // SH-003 is stale with every asset approved; SH-004 misses an asset and waits.
      const button = await screen.findByTestId("sb-review-bulk-redraw");
      expect(button).toHaveTextContent("Vẽ lại khung cũ · 1");
      fireEvent.click(button);
      await waitFor(() =>
        expect(redraw).toHaveBeenCalledWith("p1", "VP-002", "SH-003", expect.objectContaining({ id: expect.any(String) })),
      );
      expect(redraw).toHaveBeenCalledTimes(1);
      expect(screen.getByTestId("sb-shots-bulk-redraw")).toBeInTheDocument();
    });

    it("names the shot being drawn and says why approving waits for the stale frames", async () => {
      let finish: (s: StoryboardState) => void = () => {};
      vi.spyOn(apiClient, "redrawStoryboardFrame").mockImplementation(
        () => new Promise<StoryboardState>((resolve) => (finish = resolve)),
      );
      renderPage();
      await openShotsTab();
      // SH-003 is stale and SH-002 approved: nothing waits for approval until the frame is drawn.
      expect(await screen.findByTestId("sb-review-bulk-approve")).toHaveAttribute(
        "title",
        expect.stringContaining("bấm “Vẽ lại khung cũ” trước"),
      );
      fireEvent.click(screen.getByTestId("sb-review-bulk-redraw"));
      expect(await screen.findByTestId("sb-review-bulk-progress")).toHaveTextContent("Đang vẽ SH-003 · xong 0/1");
      finish(state);
      await waitFor(() => expect(screen.queryByTestId("sb-review-bulk-progress")).toBeNull());
    });

    it("redraws a frame on the system's drawer", async () => {
      const redraw = vi.spyOn(apiClient, "redrawStoryboardFrame").mockResolvedValue(state);
      renderPage();
      await openShotsTab();
      await openShot("SH-003");
      fireEvent.click(await screen.findByTestId("sb-shot-SH-003-redraw"));
      await waitFor(() =>
        expect(redraw).toHaveBeenCalledWith("p1", "VP-002", "SH-003", expect.objectContaining({ id: expect.any(String) })),
      );
    });

    it("shows the state each asset has in a shot, and the asset id alone for an asset with no states", async () => {
      const machine = asset("AST-MACHINE-001", {
        name: "Machine",
        kind: "prop",
        type: "device",
        group: "prop",
        states: [
          { state_id: "idle", description: "đứng yên", views: ["front"] },
          { state_id: "running", description: "bánh răng quay", views: ["front"] },
        ],
      });
      const base = baseState();
      const items = [...base.assets.items, machine];
      state = {
        ...base,
        assets: { ...base.assets, items },
        beats: base.beats.map((b) => ({
          ...b,
          units: b.units.map((u) =>
            u.unit_id === "VP-001"
              ? {
                  ...u,
                  shots: u.shots.map((sh) =>
                    sh.shot_id === "SH-001"
                      ? {
                          ...sh,
                          asset_refs: [
                            { asset_id: "AST-HERO-001", state: "" },
                            { asset_id: "AST-MACHINE-001", state: "running" },
                          ],
                        }
                      : sh,
                  ),
                }
              : u,
          ),
        })),
      };
      renderPage();
      await openShotsTab();
      await openShot("SH-001");
      expect(await screen.findByTestId("sb-shot-SH-001-ref-AST-MACHINE-001")).toHaveTextContent("AST-MACHINE-001 · running");
      expect(screen.getByTestId("sb-shot-SH-001-ref-AST-HERO-001")).toHaveTextContent(/^AST-HERO-001$/);
    });

    describe("AI sửa bố cục", () => {
      const fixPath = "/v1/projects/p1/storyboard/units/VP-002/shots/SH-003/fix";
      const failedFrame = { drawn: false, stale: false, path: "", error: "Bộ dựng từ chối bố cục" };

      function withShot003(over: Partial<StoryboardShot>) {
        state = baseState();
        const vp2 = state.beats[0].units[1];
        vp2.shots[1] = { ...vp2.shots[1], ...over };
      }

      it("is hidden for a shot with a drawn frame and no problems, even a stale one", async () => {
        renderPage();
        await openShotsTab();
        await openShot("SH-003");
        await screen.findByTestId("sb-shot-SH-003");
        expect(screen.queryByTestId("sb-shot-SH-003-fix")).toBeNull();
        expect(screen.queryByTestId("sb-shot-SH-003-fix-hint")).toBeNull();
        // SH-004 only misses an asset: the fix is not offered for an asset problem.
        expect(screen.queryByTestId("sb-shot-SH-004-fix")).toBeNull();
      });

      it("shows for a frame error and tells the Creator how to go on", async () => {
        withShot003({ frame: failedFrame });
        renderPage();
        await openShotsTab();
        await openShot("SH-003");
        expect(await screen.findByTestId("sb-shot-SH-003-fix")).toHaveTextContent("AI sửa bố cục");
        expect(screen.getByTestId("sb-shot-SH-003-fix")).toBeEnabled();
        expect(screen.getByTestId("sb-shot-SH-003-fix-hint")).toHaveTextContent("AI sửa bố cục");
        expect(screen.getByTestId("sb-shot-SH-003-fix-hint")).toHaveTextContent("Sửa");
      });

      it("shows for a layout problem of the machine check", async () => {
        withShot003({
          problems: [{ check: "m-shot-enum", detail: "SH-003: đối tượng chính và vật chính không được cùng một vị trí" }],
        });
        renderPage();
        await openShotsTab();
        await openShot("SH-003");
        expect(await screen.findByTestId("sb-shot-SH-003-fix")).toBeEnabled();
      });

      it("shows the soft closest-view warning without blocking the edit", async () => {
        const detail = "SH-003: chủ thể quá gần so với cỡ cảnh tối đa của tài sản";
        withShot003({ problems: [{ check: "m-asset-closest-view", detail }] });
        renderPage();
        await openShotsTab();
        await openShot("SH-003");
        const problems = await screen.findByTestId("sb-shot-SH-003-problems");
        expect(problems).toHaveAttribute("role", "status");
        expect(problems).toHaveTextContent(detail);
        expect(screen.getByTestId("sb-shot-SH-003-edit")).toBeEnabled();
      });

      it("is disabled while assets are missing, like the redraw button", async () => {
        withShot003({ frame: failedFrame, missing_assets: ["AST-DISK-001"] });
        renderPage();
        await openShotsTab();
        await openShot("SH-003");
        expect(await screen.findByTestId("sb-shot-SH-003-fix")).toBeDisabled();
        expect(screen.getByTestId("sb-shot-SH-003-redraw")).toBeDisabled();
      });

      it("starts the run for this shot, previews before and after, and refreshes on apply", async () => {
        withShot003({
          frame: failedFrame,
          creator_fields: ["SH-003.asset_refs"],
        });
        const start = vi
          .spyOn(apiClient, "startAiRun")
          .mockResolvedValue(aiRun({ channel: "manual", status: "waiting", path: fixPath }));
        const preview = {
          before: {
            composition: { subject: "AST-HERO-001", subject_position: "lower_left", main_object: "AST-OBSERVER-001", main_object_position: "lower_left", subject_angle: "", main_object_angle: "", camera_view: "wide" },
            asset_refs: ["AST-HERO-001"],
          },
          after: {
            composition: { subject: "AST-HERO-001", subject_position: "lower_left", main_object: "AST-OBSERVER-001", main_object_position: "upper_right", subject_angle: "", main_object_angle: "", camera_view: "medium" },
            asset_refs: ["AST-HERO-001"],
          },
          creator_kept: ["SH-003.asset_refs"],
        };
        vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(
          aiRun({ channel: "manual", status: "ready", reply: "{...}", preview, path: fixPath }),
        );
        const apply = vi
          .spyOn(apiClient, "applyAiRun")
          .mockResolvedValue({ run: aiRun({ channel: "manual", status: "applied", path: fixPath }), state });
        renderPage();
        await openShotsTab();
        await openShot("SH-003");
        fireEvent.click(await screen.findByTestId("sb-shot-SH-003-fix"));
        fireEvent.click(await screen.findByTestId("sb-shot-SH-003-fix-dialog-run-more"));
        fireEvent.click(screen.getByTestId("sb-shot-SH-003-fix-dialog-run-manual"));
        await waitFor(() =>
          expect(start).toHaveBeenCalledWith("visual", "p1", {
            label: expect.any(String),
            request: expect.objectContaining({ method: "POST", path: fixPath, body: JSON.stringify({ note: "" }) }),
            channel: "manual",
          }),
        );
        fireEvent.click(await screen.findByTestId("sb-shot-SH-003-fix-dialog-tab-reply"));
        fireEvent.change(screen.getByTestId("sb-shot-SH-003-fix-dialog-reply"), { target: { value: "{...}" } });
        fireEvent.click(screen.getByTestId("sb-shot-SH-003-fix-dialog-read"));
        const table = await screen.findByTestId("ai-run-fix-table");
        expect(table).toHaveTextContent("Vật chính");
        expect(table).toHaveTextContent("AST-OBSERVER-001 @ Dưới trái");
        expect(table).toHaveTextContent("AST-OBSERVER-001 @ Trên phải");
        expect(table).toHaveTextContent("Toàn cảnh");
        expect(table).toHaveTextContent("Trung cảnh");
        expect(screen.getByTestId("ai-run-fix-frame-error")).toHaveTextContent("Bộ dựng từ chối bố cục");
        expect(screen.getByTestId("ai-run-fix-kept")).toHaveTextContent("Bạn đã tự sửa Tài sản");
        expect(apply).not.toHaveBeenCalled();
        const loads = vi.mocked(apiClient.getStoryboard).mock.calls.length;
        fireEvent.click(screen.getByTestId("sb-shot-SH-003-fix-dialog-apply"));
        await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "r1"));
        await waitFor(() => expect(vi.mocked(apiClient.getStoryboard).mock.calls.length).toBeGreaterThan(loads));
        await waitFor(() => expect(screen.queryByTestId("sb-shot-SH-003-fix-dialog")).toBeNull());
      });

      it("shows the server's reason when the shot changed since the preview", async () => {
        withShot003({ frame: failedFrame });
        vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ channel: "manual", status: "waiting", path: fixPath }));
        vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(
          aiRun({ channel: "manual", status: "ready", reply: "{...}", preview: { before: {}, after: {} }, path: fixPath }),
        );
        vi.spyOn(apiClient, "applyAiRun").mockRejectedValue(
          new apiClient.ApiError("bố cục của shot đã đổi sau khi xem trước; chạy lại lượt sửa bố cục", "shot_changed_since_preview", undefined, 409),
        );
        renderPage();
        await openShotsTab();
        await openShot("SH-003");
        fireEvent.click(await screen.findByTestId("sb-shot-SH-003-fix"));
        fireEvent.click(await screen.findByTestId("sb-shot-SH-003-fix-dialog-run-more"));
        fireEvent.click(screen.getByTestId("sb-shot-SH-003-fix-dialog-run-manual"));
        fireEvent.click(await screen.findByTestId("sb-shot-SH-003-fix-dialog-tab-reply"));
        fireEvent.change(screen.getByTestId("sb-shot-SH-003-fix-dialog-reply"), { target: { value: "{...}" } });
        fireEvent.click(screen.getByTestId("sb-shot-SH-003-fix-dialog-read"));
        fireEvent.click(await screen.findByTestId("sb-shot-SH-003-fix-dialog-apply"));
        expect(await screen.findByTestId("sb-shot-SH-003-fix-dialog-error")).toHaveTextContent("chạy lại lượt sửa bố cục");
      });
    });

    it("writes one unit by hand: copy the prompt, paste the reply, see the shots, then apply", async () => {
      state = baseState({ assets: allApprovedAssets() });
      const start = vi
        .spyOn(apiClient, "startAiRun")
        .mockResolvedValue(aiRun({ channel: "manual", status: "waiting" }));
      const preview = [{ shot_id: "SH-009", shot_purpose: "Mở đầu", action_summary: "Đĩa xoay", asset_refs: ["AST-DISK-001"] }];
      const reply = vi
        .spyOn(apiClient, "replyAiRun")
        .mockResolvedValue(aiRun({ channel: "manual", status: "ready", reply: "{...}", preview }));
      const apply = vi
        .spyOn(apiClient, "applyAiRun")
        .mockResolvedValue({ run: aiRun({ channel: "manual", status: "applied" }), state });
      renderPage();
      await openShotsTab();
      fireEvent.click(await screen.findByTestId("sb-unit-VP-004-ai"));
      fireEvent.click(await screen.findByTestId("sb-unit-VP-004-ai-dialog-run-more"));
      fireEvent.click(screen.getByTestId("sb-unit-VP-004-ai-dialog-run-manual"));
      await waitFor(() =>
        expect(start).toHaveBeenCalledWith("visual", "p1", {
          label: expect.any(String),
          request: expect.objectContaining({ method: "POST", path: "/v1/projects/p1/storyboard/units/VP-004/generate", body: JSON.stringify({ note: "" }) }),
          channel: "manual",
        }),
      );
      expect(await screen.findByTestId("sb-unit-VP-004-ai-dialog-prompt")).toHaveTextContent("PROMPT UNIT");
      expect(screen.getByTestId("sb-unit-VP-004-ai-dialog-status")).toHaveTextContent("Chờ bạn dán câu trả lời");
      fireEvent.click(screen.getByTestId("sb-unit-VP-004-ai-dialog-tab-reply"));
      fireEvent.change(screen.getByTestId("sb-unit-VP-004-ai-dialog-reply"), { target: { value: "{...}" } });
      fireEvent.click(screen.getByTestId("sb-unit-VP-004-ai-dialog-read"));
      await waitFor(() => expect(reply).toHaveBeenCalledWith("visual", "p1", "r1", "{...}"));
      expect(await screen.findByTestId("ai-run-preview")).toHaveTextContent("SH-009");
      expect(apply).not.toHaveBeenCalled();
      fireEvent.click(screen.getByTestId("sb-unit-VP-004-ai-dialog-apply"));
      await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "r1"));
      await waitFor(() => expect(screen.queryByTestId("sb-unit-VP-004-ai-dialog")).toBeNull());
    });

    it("queues a unit's prompt on the extension, whose answer goes to the run", async () => {
      state = baseState({ assets: allApprovedAssets() });
      vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ channel: "extension", status: "waiting" }));
      queueAdd.mockResolvedValue({ ok: true, added: true, itemId: "q1" });
      renderPage();
      await openShotsTab();
      fireEvent.click(await screen.findByTestId("sb-unit-VP-004-ai"));
      fireEvent.click(await screen.findByTestId("sb-unit-VP-004-ai-dialog-run-more"));
      fireEvent.click(screen.getByTestId("sb-unit-VP-004-ai-dialog-run-extension"));
      await waitFor(() => expect(queueAdd).toHaveBeenCalledTimes(1));
      const item = queueAdd.mock.calls[0][0];
      expect(item.kind).toBe("prompt");
      expect(item.prompt).toBe("PROMPT UNIT");
      expect(item.request.path).toBe("/v1/projects/p1/visual/ai-runs/r1/reply");
      expect(await screen.findByTestId("sb-unit-VP-004-ai-dialog-status")).toHaveTextContent("Đang chờ extension");
    });

    it("says how to go on when the extension is missing, and offers the other channels", async () => {
      state = baseState({ assets: allApprovedAssets() });
      queueAvailable = false;
      const start = vi.spyOn(apiClient, "startAiRun");
      renderPage();
      await openShotsTab();
      fireEvent.click(await screen.findByTestId("sb-unit-VP-004-ai"));
      fireEvent.click(await screen.findByTestId("sb-unit-VP-004-ai-dialog-run-more"));
      fireEvent.click(screen.getByTestId("sb-unit-VP-004-ai-dialog-run-extension"));
      expect(await screen.findByTestId("sb-unit-VP-004-ai-dialog-error")).toHaveTextContent("Chưa thấy extension");
      expect(start).not.toHaveBeenCalled();
    });

    it("reopens an open run from its pill next to the unit's button", async () => {
      state = baseState({ assets: allApprovedAssets() });
      vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([
        aiRun({ status: "unreadable", reply: "lỗi", error: "Không đọc được JSON" }),
      ]);
      renderPage();
      await openShotsTab();
      const pill = await screen.findByTestId("sb-unit-VP-004-ai-run");
      expect(pill).toHaveTextContent("Câu trả lời chưa dùng được");
      fireEvent.click(pill);
      expect(await screen.findByTestId("sb-unit-VP-004-ai-dialog-error")).toHaveTextContent("Không đọc được JSON");
      expect(screen.getByTestId("sb-unit-VP-004-ai-dialog-reply")).toHaveValue("lỗi");
    });

    it("warns in the dialog that rewriting a unit sends its approved shots back", async () => {
      state = baseState({
        assets: allApprovedAssets(),
      });
      renderPage();
      await openShotsTab();
      fireEvent.click(await screen.findByTestId("sb-unit-VP-002-ai"));
      expect(await screen.findByTestId("sb-unit-VP-002-ai-impact")).toHaveTextContent("1 shot đã duyệt của unit về “Chưa duyệt”");
    });
  });

  describe("many lock blockers", () => {
    const many = Array.from({ length: 67 }, (_, i) => `Điều kiện số ${i + 1} chưa đạt`);

    it("keeps the bottom bar compact and the review section complete", async () => {
      state = baseState({ blockers: many });
      renderPage();
      const hint = await screen.findByTestId("sb-hint-blockers");
      expect(hint).toHaveTextContent("Chưa chốt được: 67 điều kiện chưa đạt");
      expect(hint).not.toHaveTextContent("Điều kiện số 1 ");
      expect(hint.getAttribute("title")?.split("\n")).toHaveLength(67);
      const items = (await screen.findByTestId("sb-blockers")).querySelectorAll("li");
      expect(items).toHaveLength(67);
      expect(items[66]).toHaveTextContent("Điều kiện số 67 chưa đạt");
    });
  });


  describe("tab Rà soát và chốt", () => {
    /** Shows the review section's body; a locked storyboard folds it, so it is opened. */
    async function openReview() {
      const section = await screen.findByTestId("sb-section-review");
      if (section.getAttribute("data-state") === "done") {
        fireEvent.click(screen.getByTestId("sb-section-review-toggle"));
      }
    }

    it("keeps the lock closed and says why", async () => {
      renderPage();
      await openReview();
      const lock = await screen.findByTestId("sb-lock");
      expect(lock).toBeDisabled();
      expect(lock).toHaveAttribute("title", expect.stringContaining("1 tài sản chưa duyệt (AST-1)"));
      expect(screen.getByTestId("sb-blockers")).toHaveTextContent("2 shot chưa duyệt (SH-1, SH-2)");
      expect(screen.getByTestId("sb-criteria")).toHaveTextContent("✘Mọi shot đã duyệt");
      expect(screen.getByTestId("sb-criteria")).toHaveTextContent("2 khung cần vẽ lại");
      expect(screen.getByTestId("sb-pending-units")).toHaveTextContent("VP-002, VP-003");
    });

    it("accepts every open finding after a confirmation, one after another", async () => {
      const accept = vi.spyOn(apiClient, "acceptStoryboardFinding").mockResolvedValue(state);
      renderPage();
      await openReview();
      const open = state.review.findings.filter((f) => f.state === "open").map((f) => f.id);
      const button = await screen.findByTestId("sb-accept-all");
      fireEvent.click(button);
      expect(await screen.findByTestId("sb-accept-all-impact")).toHaveTextContent("không ghi lý do");
      expect(accept).not.toHaveBeenCalled();
      fireEvent.click(screen.getByTestId("sb-accept-all-confirm"));
      await waitFor(() => expect(accept).toHaveBeenCalledTimes(open.length));
      for (const id of open) expect(accept).toHaveBeenCalledWith("p1", id, "");
    });

    it("goes to a pending unit by opening its first shot waiting for approval, in either view", async () => {
      window.localStorage.setItem("storyboard.shotsView.p1", "film");
      renderPage();
      await openReview();
      fireEvent.click(await screen.findByTestId("sb-go-pending"));
      expect(await screen.findByTestId("sb-shot-SH-003")).toBeInTheDocument();
      expect(screen.getByTestId("sb-shot-modal-where")).toHaveTextContent("VP-002");
    });

    it("approves the remaining shots from the lock block, leaving those that cannot be approved", async () => {
      const all = vi.spyOn(apiClient, "approveAllStoryboard").mockResolvedValue(state);
      renderPage();
      await openReview();
      // SH-003 has a stale frame and SH-004 misses an asset: nothing can be approved.
      expect(await screen.findByTestId("sb-review-bulk-approve")).toBeDisabled();
      cleanup();
      state = baseState();
      const vp2 = state.beats.flatMap((b) => b.units).find((u) => u.unit_id === "VP-002")!;
      vp2.shots = vp2.shots.map((s) => ({ ...s, frame: { ...s.frame, stale: false } }));
      renderPage();
      await openReview();
      const button = await screen.findByTestId("sb-review-bulk-approve");
      expect(button).toHaveTextContent("Duyệt tất cả shot còn lại · 1");
      fireEvent.click(button);
      await waitFor(() => expect(all).toHaveBeenCalledWith("p1"));
    });

    it("accepts a machine warning in one click but not a blocking check", async () => {
      const accept = vi.spyOn(apiClient, "acceptStoryboardFinding").mockResolvedValue(state);
      renderPage();
      await openReview();
      expect(await screen.findByTestId("sb-check-row-m-shot-frame")).not.toHaveTextContent("Chấp nhận");
      fireEvent.click(screen.getByTestId("sb-accept-m-asset-unused"));
      await waitFor(() => expect(accept).toHaveBeenCalledWith("p1", "m-asset-unused", ""));
    });

    it("shows the new machine checks and lets the Creator accept only the asset spec warning", async () => {
      state = baseState({
        checks: [
          { id: "m-shot-state", label: "Trạng thái của tài sản trong shot nằm trong states của tài sản", ok: false, detail: "SH-003: AST-HERO-001 không có trạng thái «flying»", accepted: false, why: "" },
          { id: "m-asset-spec", label: "Type, tài sản cha và mục quy tắc của mỗi tài sản có thật và khớp nhau", ok: false, detail: "AST-DISK-001: thiếu type", accepted: false, why: "" },
        ],
      });
      const accept = vi.spyOn(apiClient, "acceptStoryboardFinding").mockResolvedValue(state);
      renderPage();
      await openReview();
      expect(await screen.findByTestId("sb-check-row-m-shot-state")).toHaveTextContent("không có trạng thái «flying»");
      expect(screen.getByTestId("sb-check-row-m-shot-state")).not.toHaveTextContent("Chấp nhận");
      expect(screen.getByTestId("sb-check-row-m-asset-spec")).toHaveTextContent("thiếu type");
      fireEvent.click(screen.getByTestId("sb-accept-m-asset-spec"));
      await waitFor(() => expect(accept).toHaveBeenCalledWith("p1", "m-asset-spec", ""));
    });

    it("applies a fix on a shot finding, never on a unit finding, and opens the shot", async () => {
      const apply = vi.spyOn(apiClient, "applyStoryboardFinding").mockResolvedValue(state);
      renderPage();
      await openReview();
      expect(screen.queryByTestId("sb-finding-apply-f2")).toBeNull();
      fireEvent.click(await screen.findByTestId("sb-finding-apply-f1"));
      await waitFor(() => expect(apply).toHaveBeenCalledWith("p1", "f1"));
      fireEvent.click(screen.getByTestId("sb-finding-open-f1"));
      expect(await screen.findByTestId("sb-shot-SH-003")).toBeInTheDocument();
    });

    describe("AI sửa theo vấn đề rà soát", () => {
      const fixPath = "/v1/projects/p1/storyboard/findings/f1/ai-fix";

      describe("AI sửa tất cả", () => {
        const pathOf = (id: string) => `/v1/projects/p1/storyboard/findings/${id}/ai-fix`;
        const dialog = "sb-finding-ai-fix-dialog";

        /** f1 and f4 are open shot findings, f2 a unit finding and f3 a shot finding already fixed. */
        function withShotFindings() {
          const s = baseState();
          s.review.findings = [
            ...s.review.findings,
            { id: "f3", group: "clarity", group_label: "Rõ ràng", unit_key: "SH-002", field: "", text: "Đã xong", detail: "", fix: "", state: "fixed", why: "" },
            { id: "f4", group: "clarity", group_label: "Rõ ràng", unit_key: "SH-004", field: "", text: "Khung đông", detail: "", fix: "", state: "open", why: "" },
          ];
          return s;
        }

        /** Every finding's run is described on its own path and starts with the given status. */
        function fakeFixRuns(status: apiClient.AiRun["status"] = "ready") {
          vi.spyOn(apiClient, "fixStoryboardFinding").mockImplementation(async (_p, id) => {
            throw new apiClient.ExternalRequestDescribed({ gateway: "g", method: "POST", path: pathOf(id), body: "{}" });
          });
          const start = vi.spyOn(apiClient, "startAiRun").mockImplementation(async (_s, _p, input) =>
            aiRun({
              id: `run-${input.request.path}`,
              label: input.label,
              path: input.request.path,
              channel: input.channel,
              status,
              preview: status === "ready" ? { changed: [], before: {}, after: {} } : null,
            }),
          );
          const apply = vi.spyOn(apiClient, "applyAiRun").mockImplementation(async (_s, _p, runId) => ({
            run: aiRun({ id: runId, status: "applied" }),
            state,
          }));
          const cancel = vi.spyOn(apiClient, "cancelAiRun").mockImplementation(async (_s, _p, runId) =>
            aiRun({ id: runId, status: "cancelled" }),
          );
          return { start, apply, cancel };
        }

        it("counts the open shot findings only and runs the first on the default channel", async () => {
          state = withShotFindings();
          const { start } = fakeFixRuns();
          renderPage();
          await openReview();
          expect(await screen.findByTestId("sb-fix-all")).toHaveTextContent("AI sửa tất cả · 2 (API)");
          fireEvent.click(screen.getByTestId("sb-fix-all"));
          expect(await screen.findByTestId(dialog)).toBeInTheDocument();
          await waitFor(() =>
            expect(start).toHaveBeenCalledWith("visual", "p1", {
              label: expect.any(String),
              request: expect.objectContaining({ method: "POST", path: pathOf("f1") }),
              channel: "api",
            }),
          );
          expect(start).toHaveBeenCalledTimes(1);
          expect(screen.getByTestId("sb-fix-all-progress")).toHaveTextContent("Đang sửa 1/2 · f1 · SH-003 (API)");
          expect(screen.getByTestId("sb-fix-all")).toBeDisabled();
          expect(screen.getByTestId("sb-review-run")).toBeDisabled();
          expect(screen.getByTestId("sb-accept-all")).toBeDisabled();
        });

        it("opens the next shot finding once the fix was applied", async () => {
          state = withShotFindings();
          const { start, apply } = fakeFixRuns();
          renderPage();
          await openReview();
          fireEvent.click(await screen.findByTestId("sb-fix-all"));
          fireEvent.click(await screen.findByTestId(`${dialog}-apply`));
          await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
          await waitFor(() =>
            expect(start).toHaveBeenLastCalledWith(
              "visual",
              "p1",
              expect.objectContaining({ request: expect.objectContaining({ path: pathOf("f4") }), channel: "api" }),
            ),
          );
          expect(screen.getByTestId("sb-fix-all-progress")).toHaveTextContent("2/2 · f4 · SH-004");
          expect(start).toHaveBeenCalledTimes(2);
        });

        it("stops the queue from the card and cancels the run still waiting for its reply", async () => {
          state = withShotFindings();
          const { start, cancel } = fakeFixRuns("running");
          renderPage();
          await openReview();
          fireEvent.click(await screen.findByTestId("sb-fix-all"));
          await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
          fireEvent.click(await screen.findByTestId("sb-fix-all-stop"));
          await waitFor(() => expect(cancel).toHaveBeenCalledWith("visual", "p1", `run-${pathOf("f1")}`));
          expect(await screen.findByTestId("sb-fix-all-notice")).toHaveTextContent(
            "Đã dừng ở vấn đề 1/2 · f1. Các bản sửa đã áp dụng được giữ.",
          );
          await waitFor(() => expect(screen.queryByTestId(dialog)).toBeNull());
          expect(start).toHaveBeenCalledTimes(1);
          expect(screen.getByTestId("sb-fix-all")).toBeEnabled();
        });

        it("ends the queue when the finding's dialog is closed, without cancelling its run", async () => {
          state = withShotFindings();
          const { start, cancel } = fakeFixRuns();
          renderPage();
          await openReview();
          fireEvent.click(await screen.findByTestId("sb-fix-all"));
          fireEvent.click(await screen.findByTestId(`${dialog}-done`));
          await waitFor(() => expect(screen.queryByTestId(dialog)).toBeNull());
          expect(start).toHaveBeenCalledTimes(1);
          expect(cancel).not.toHaveBeenCalled();
          await waitFor(() => expect(screen.queryByTestId("sb-fix-all-progress")).toBeNull());
        });

        it("is not offered when no open finding is on a shot", async () => {
          state = baseState();
          state.review.findings = state.review.findings.filter((f) => !f.unit_key.startsWith("SH-"));
          renderPage();
          await openReview();
          expect(await screen.findByTestId("sb-review")).toBeInTheDocument();
          expect(screen.queryByTestId("sb-fix-all")).toBeNull();
        });
      });

      it("offers the fix on an open shot finding only", async () => {
        state = baseState();
        state.review.findings = [
          ...state.review.findings,
          { id: "f3", group: "consistency", group_label: "Nhất quán", unit_key: "SH-003", field: "", text: "Đã xong", detail: "", fix: "", state: "fixed", why: "" },
        ];
        renderPage();
        await openReview();
        expect(await screen.findByTestId("sb-finding-ai-fix-f1")).toHaveTextContent("AI sửa");
        expect(screen.queryByTestId("sb-finding-ai-fix-f2")).toBeNull();
        expect(screen.queryByTestId("sb-finding-ai-fix-f3")).toBeNull();
      });

      it("starts the run, previews only the changed fields and applies on request", async () => {
        const start = vi
          .spyOn(apiClient, "startAiRun")
          .mockResolvedValue(aiRun({ channel: "manual", status: "waiting", path: fixPath }));
        const preview = {
          finding_id: "f1",
          shot_id: "SH-003",
          changed: ["action_summary"],
          before: { action_summary: "Áo đỏ", shot_purpose: "Mở" },
          after: { action_summary: "Áo xanh", shot_purpose: "Mở" },
          creator_kept: ["SH-003.asset_refs"],
        };
        vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(
          aiRun({ channel: "manual", status: "ready", reply: "{...}", preview, path: fixPath }),
        );
        const apply = vi
          .spyOn(apiClient, "applyAiRun")
          .mockResolvedValue({ run: aiRun({ channel: "manual", status: "applied", path: fixPath }), state });
        renderPage();
        await openReview();
        fireEvent.click(await screen.findByTestId("sb-finding-ai-fix-f1"));
        fireEvent.click(await screen.findByTestId("sb-finding-ai-fix-dialog-run-more"));
        fireEvent.click(screen.getByTestId("sb-finding-ai-fix-dialog-run-manual"));
        await waitFor(() =>
          expect(start).toHaveBeenCalledWith("visual", "p1", {
            label: expect.any(String),
            request: expect.objectContaining({ method: "POST", path: fixPath, body: JSON.stringify({ note: "" }) }),
            channel: "manual",
          }),
        );
        fireEvent.click(await screen.findByTestId("sb-finding-ai-fix-dialog-tab-reply"));
        fireEvent.change(screen.getByTestId("sb-finding-ai-fix-dialog-reply"), { target: { value: "{...}" } });
        fireEvent.click(screen.getByTestId("sb-finding-ai-fix-dialog-read"));
        const table = await screen.findByTestId("ai-run-finding-table");
        expect(table).toHaveTextContent("Hành động");
        expect(table).toHaveTextContent("Áo đỏ");
        expect(table).toHaveTextContent("Áo xanh");
        expect(table).not.toHaveTextContent("Mục đích shot");
        expect(screen.getByTestId("ai-run-finding-kept")).toHaveTextContent("Bạn đã tự sửa Tài sản");
        expect(apply).not.toHaveBeenCalled();
        fireEvent.click(screen.getByTestId("sb-finding-ai-fix-dialog-apply"));
        await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "r1"));
        await waitFor(() => expect(screen.queryByTestId("sb-finding-ai-fix-dialog")).toBeNull());
      });

      it("shows the server's reason when the shot changed since the preview", async () => {
        vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ channel: "manual", status: "waiting", path: fixPath }));
        vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(
          aiRun({ channel: "manual", status: "ready", reply: "{...}", preview: { changed: [], before: {}, after: {} }, path: fixPath }),
        );
        vi.spyOn(apiClient, "applyAiRun").mockRejectedValue(
          new apiClient.ApiError("shot đã đổi sau khi xem trước; chạy lại lượt AI sửa", "shot_changed_since_preview", undefined, 409),
        );
        renderPage();
        await openReview();
        fireEvent.click(await screen.findByTestId("sb-finding-ai-fix-f1"));
        fireEvent.click(await screen.findByTestId("sb-finding-ai-fix-dialog-run-more"));
        fireEvent.click(screen.getByTestId("sb-finding-ai-fix-dialog-run-manual"));
        fireEvent.click(await screen.findByTestId("sb-finding-ai-fix-dialog-tab-reply"));
        fireEvent.change(screen.getByTestId("sb-finding-ai-fix-dialog-reply"), { target: { value: "{...}" } });
        fireEvent.click(screen.getByTestId("sb-finding-ai-fix-dialog-read"));
        fireEvent.click(await screen.findByTestId("sb-finding-ai-fix-dialog-apply"));
        expect(await screen.findByTestId("sb-finding-ai-fix-dialog-error")).toHaveTextContent("chạy lại lượt AI sửa");
      });
    });

    it("reviews the beats not yet reviewed one run at a time on the step's channel", async () => {
      state = baseState({
        review: {
          ...baseState().review,
          reviewed: false,
          beats: [
            { key: "b1", shots: 3, reviewed: true },
            { key: "b2", shots: 1, reviewed: false },
          ],
        },
      });
      const path = "/v1/projects/p1/storyboard/review/b2";
      const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ path }));
      renderPage();
      await openReview();
      const run = await screen.findByTestId("sb-review-run");
      expect(run).toHaveTextContent("Rà soát 1 beat còn lại");
      fireEvent.click(run);
      await waitFor(() =>
        expect(start).toHaveBeenCalledWith("visual", "p1", {
          label: expect.any(String),
          request: expect.objectContaining({ method: "POST", path, body: JSON.stringify({ note: "" }) }),
          channel: "api",
        }),
      );
      expect(start).toHaveBeenCalledTimes(1);
    });

    it("reviews one chosen beat after its note form", async () => {
      const path = "/v1/projects/p1/storyboard/review/b1";
      const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ path }));
      renderPage();
      await openReview();
      fireEvent.click(await screen.findByTestId("sb-review-beat-b1"));
      expect(start).not.toHaveBeenCalled();
      fireEvent.click(await screen.findByTestId("sb-review-dialog-run"));
      await waitFor(() =>
        expect(start).toHaveBeenCalledWith("visual", "p1", {
          label: expect.any(String),
          request: expect.objectContaining({ method: "POST", path }),
          channel: "api",
        }),
      );
    });

    it("locks v1 and tells what the lock writes", async () => {
      state = baseState({ can_lock: true, blockers: [], shots_approved: 4 });
      const lock = vi.spyOn(apiClient, "lockStoryboard").mockResolvedValue(baseState({ locked_version: 1 }));
      renderPage();
      await openReview();
      fireEvent.click(await screen.findByTestId("sb-lock"));
      expect(await screen.findByTestId("sb-lock-first")).toBeInTheDocument();
      fireEvent.click(screen.getByTestId("sb-lock-confirm"));
      await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", ""));
    });

    it("locks past an unreviewed storyboard: the AI review criteria only warn and the dialog names them", async () => {
      state = baseState({
        checks: [],
        review: { ...baseState().review, reviewed: false, rounds: 0, findings: [], open_count: 0 },
        can_lock: true,
        blockers: [],
        shots_approved: 4,
        empty_units: [],
        warnings: ["AI chưa rà soát storyboard này."],
      });
      const lock = vi.spyOn(apiClient, "lockStoryboard").mockResolvedValue(baseState({ locked_version: 1 }));
      renderPage();
      await openReview();
      const warning = await screen.findAllByTestId("sb-criterion-warning");
      expect(warning.map((li) => li.textContent)).toEqual([
        expect.stringContaining("Đã rà soát bằng AI"),
        expect.stringContaining("Không còn vấn đề AI chưa xử lý"),
      ]);
      expect(warning[0]).toHaveTextContent("cảnh báo, không chặn chốt");
      expect(warning[1]).not.toHaveTextContent("cảnh báo, không chặn chốt");
      expect(screen.getByTestId("sb-lock")).toBeEnabled();
      fireEvent.click(screen.getByTestId("sb-lock"));
      expect(await screen.findByTestId("sb-lock-warnings")).toHaveTextContent("AI chưa rà soát storyboard này.");
      fireEvent.click(screen.getByTestId("sb-lock-confirm"));
      await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", ""));
    });

    it("locks v2 with the orange button and lists what changed", async () => {
      state = baseState({ locked_version: 1, next_version: 2, draft: ["SH-003"], can_lock: true, blockers: [] });
      const lock = vi.spyOn(apiClient, "lockStoryboard").mockResolvedValue(baseState({ locked_version: 2 }));
      renderPage();
      await openReview();
      fireEvent.click(await screen.findByTestId("sb-lock"));
      expect(await screen.findByTestId("sb-lock-draft")).toHaveTextContent("SH-003");
      fireEvent.click(screen.getByTestId("sb-lock-confirm"));
      await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", ""));
    });

    it("shows the locked state and opens a locked version", async () => {
      state = baseState({ locked_version: 2, next_version: 3, locked_at: "2026-02-01T10:00:00Z", locked_note: "ổn", draft: [] });
      const version = vi.spyOn(apiClient, "getStoryboardVersion").mockResolvedValue({
        version: 1,
        sequence_version: 1,
        note: "",
        locked_at: "2026-01-01T00:00:00Z",
        document: { shots: [{ shot_id: "SH-001" }] },
      });
      renderPage();
      await openReview();
      expect(await screen.findByTestId("sb-locked")).toHaveTextContent("Đã chốt storyboard v2");
      fireEvent.click(screen.getByTestId("sb-version-1"));
      await waitFor(() => expect(version).toHaveBeenCalledWith("p1", 1));
      expect(await screen.findByTestId("sb-version-dialog")).toHaveTextContent("SH-001");
    });

    it("shows why a locked version could not be read", async () => {
      state = baseState({ locked_version: 1, next_version: 2 });
      vi.spyOn(apiClient, "getStoryboardVersion").mockRejectedValue(new apiClient.ApiError("Không có bản chốt", undefined, undefined, 404));
      renderPage();
      await openReview();
      fireEvent.click(await screen.findByTestId("sb-version-1"));
      expect(await screen.findByTestId("sb-version-error")).toHaveTextContent("Không có bản chốt");
    });
  });

  it("shows the run in flight at the top with a stop button", async () => {
    let signal: AbortSignal | undefined;
    vi.spyOn(apiClient, "redrawStoryboardFrame").mockImplementation(
      (_p, _u, _s, call) =>
        new Promise((_, reject) => {
          signal = call?.signal;
          signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")));
        }),
    );
    renderPage();
    await openShot("SH-003");
    fireEvent.click(await screen.findByTestId("sb-shot-SH-003-redraw"));
    expect(await screen.findByTestId("sb-running")).toHaveTextContent("Đang dựng lại khung của shot. (SH-003)");
    fireEvent.click(screen.getByTestId("sb-stop"));
    expect(signal?.aborted).toBe(true);
    await waitFor(() => expect(screen.queryByTestId("sb-running")).toBeNull());
  });

  it("shows the server's reason on the asset's own card and puts it back when approving fails", async () => {
    vi.spyOn(apiClient, "approveStoryboardAsset").mockRejectedValue(new apiClient.ApiError("Tài sản chưa vẽ", "x", undefined, 409));
    renderPage();
    fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-approve"));
    expect(await screen.findByTestId("sb-asset-AST-OBSERVER-001-error")).toHaveTextContent("Tài sản chưa vẽ");
    expect(screen.queryByTestId("sb-error")).toBeNull();
    expect(await screen.findByTestId("sb-asset-AST-OBSERVER-001-approve")).toBeEnabled();
  });

  it("approving one asset shows it approved at once and locks only that card", async () => {
    let finish: (s: apiClient.StoryboardState) => void = () => {};
    vi.spyOn(apiClient, "approveStoryboardAsset").mockImplementation(
      () => new Promise((resolve) => { finish = resolve; }),
    );
    renderPage();
    const others = (await screen.findAllByTestId(/^sb-asset-AST-.*-(approve|redraw|draw)$/)).filter(
      (b) => !b.dataset.testid?.startsWith("sb-asset-AST-OBSERVER-001-"),
    );
    fireEvent.click(await screen.findByTestId("sb-asset-AST-OBSERVER-001-approve"));
    expect(await screen.findByTestId("sb-asset-AST-OBSERVER-001-status")).toHaveTextContent("Đã duyệt");
    expect(screen.getByTestId("sb-asset-AST-OBSERVER-001-unapprove")).toBeDisabled();
    for (const b of others) {
      if (!b.title) expect(b).toBeEnabled();
    }
    finish(await apiClient.getStoryboard("p"));
  });
});
