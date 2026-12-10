import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { AssetDesignStepPage } from "../../src/pages/AssetDesignStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { AssetProposal, ManifestAsset, ManifestFinding, ManifestState, ProposalsView } from "../../src/api/client";
import type { Project } from "../../src/types";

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
  return <span data-testid="where">{l.pathname + l.search}</span>;
}

function asset(id: string, name: string, over: Partial<ManifestAsset> = {}): ManifestAsset {
  return {
    asset_id: id,
    concept_id: `props.${name.toLowerCase()}`,
    name,
    group: "prop",
    type: "device",
    kind: "prop",
    tier: "hero",
    parent_asset_id: "",
    visual_rule_refs: ["R-1"],
    palette_tokens: ["accent"],
    must_not_imply: [],
    parts: [{ name: "gears", pivot: "tâm cụm" }],
    states: [
      { state_id: "idle", description: "đứng yên", used_by_shots: ["SH-012"] },
      { state_id: "panel_open", description: "nắp mở", used_by_shots: [] },
    ],
    used_by: [{ shot_id: "SH-012", unit_id: "VP-001", state: "idle" }],
    render: { format: "tsx-kit", code_version: 3, status: "ok" },
    code: { asset_id: id, status: "ok", parts: { found: 1, required: 1 }, states: { found: 2, required: 2 }, errors: [] },
    findings: [],
    ...over,
  };
}

function finding(id: string, level: "blocking" | "warning", assetId: string, text: string, over: Partial<ManifestFinding> = {}): ManifestFinding {
  return { id, check: "state_unused", level, asset_id: assetId, text, label: text, accepted: false, why: "", ...over };
}

const WARNING = finding("F-1", "warning", "AST-PRNG-001", 'Trạng thái "panel_open" không shot nào dùng.');
const BLOCKING = finding("F-2", "blocking", "AST-KEY-001", "Code thiếu nhánh trạng thái value_a.", { check: "code_incomplete" });

function baseState(over: Partial<ManifestState> = {}): ManifestState {
  const prng = asset("AST-PRNG-001", "PRNGMachine", { findings: [WARNING] });
  const key = asset("AST-KEY-001", "SeedKey", {
    group: "",
    type: "",
    states: [],
    parts: [],
    code: null,
    findings: [BLOCKING],
  });
  return {
    sources: { visual_concept: 3, visual_plan: 2, storyboard: 4 },
    built: true,
    built_from: { visual_concept: 3, visual_plan: 2, storyboard: 4 },
    stale: false,
    stale_sources: [],
    assets: [prng, key],
    findings: [WARNING, BLOCKING],
    blocking_count: 1,
    warning_count: 1,
    accepted_count: 0,
    blockers: ["1 lỗi chặn ở máy kiểm tra"],
    can_lock: false,
    versions: [],
    locked_version: 0,
    ...over,
  };
}

function pendingProposal(over: Partial<AssetProposal> = {}): AssetProposal {
  return {
    proposal_id: "PR-1",
    kind: "asset",
    status: "pending",
    status_label: "Chờ xét",
    type_label: "impact_fx · hiệu ứng",
    reason: "Vết nứt đang được tả trong trạng thái của SecurityLock.",
    name: "CrackFx",
    states: [{ state_id: "hairline", description: "vết mảnh" }],
    related_asset_id: "AST-LOCK-001",
    shots: [{ shot_id: "SH-029" }],
    ...over,
  };
}

function proposalsOf(list: AssetProposal[]): ProposalsView {
  return {
    proposals: list,
    pending_count: list.filter((p) => p.status === "pending").length,
    storyboard_reopened: false,
    reopened_from: 0,
    detail_notes: {},
  };
}

let manifest: ManifestState;
let proposals: ProposalsView;

beforeEach(() => {
  manifest = baseState();
  proposals = proposalsOf([]);
  const project = { project_id: "p1", status: "draft", voice_language: "vi", scenes: [], flow_step: 3, run_state: "idle", video_output_mode: "long" } as Project;
  vi.spyOn(apiClient, "getLlmStatus").mockResolvedValue({ enabled: true, provider: "hive", reason: "", models: [] });
  vi.spyOn(apiClient, "getProject").mockResolvedValue(project);
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([
    { project_id: "p1", status: "draft", updated_at: "2026-01-01T00:00:00Z", topic: "Hố đen" },
  ] as Awaited<ReturnType<typeof apiClient.listProjects>>);
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("no"));
  vi.spyOn(apiClient, "getAssetManifest").mockImplementation(async () => manifest);
  vi.spyOn(apiClient, "getAssetProposals").mockImplementation(async () => proposals);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
    defaultChannel: "api",
    stepChannels: {},
    effective: { visual_storyboard: "api" },
  });
  Element.prototype.scrollIntoView = vi.fn();
});

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/asset-design"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/asset-design" element={<AssetDesignStepPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

describe("AssetDesignStepPage", () => {
  it("says to lock the storyboard first when step 11 is not locked, and leads there", async () => {
    vi.spyOn(apiClient, "getAssetManifest").mockRejectedValue(
      new apiClient.ApiError("Chốt storyboard trước", "storyboard_not_locked", undefined, 409),
    );
    renderPage();
    expect(await screen.findByTestId("ad-not-open")).toHaveTextContent("Chốt Storyboard ở bước 11 trước");
    fireEvent.click(screen.getByTestId("ad-go-back"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/storyboard");
  });

  it("is step 12 with four numbered blocks top to bottom and the sources it was built from", async () => {
    renderPage();
    expect(await screen.findByTestId("ad-section-summary")).toBeInTheDocument();
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Bước 12/21");
    expect(screen.getByTestId("ad-sources")).toHaveTextContent("Storyboard v4");
    const order = ["ad-section-summary", "ad-section-checks", "ad-section-proposals", "ad-section-lock"].map((id) =>
      screen.getByTestId(id),
    );
    for (let i = 0; i < order.length - 1; i++) {
      expect(order[i].compareDocumentPosition(order[i + 1]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    }
    expect(screen.queryByTestId("ad-stale")).toBeNull();
  });

  it("shows the stale banner with a link to step 11", async () => {
    manifest = baseState({
      stale: true,
      stale_sources: [{ source: "storyboard", built_version: 4, current_version: 5 }],
    });
    renderPage();
    expect(await screen.findByTestId("ad-stale")).toHaveTextContent("storyboard v4 → v5");
    fireEvent.click(screen.getByTestId("ad-stale-open"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/storyboard");
  });

  it("lists cards with type, parent, parts, states to shots, code counts and an unused state marked", async () => {
    renderPage();
    const card = await screen.findByTestId("ad-card-AST-PRNG-001");
    expect(card).toHaveTextContent("Đạo cụ");
    expect(card).toHaveTextContent("device");
    expect(card).toHaveTextContent("gears · tâm cụm");
    expect(card).toHaveTextContent("idle → SH-012");
    expect(card).toHaveTextContent("panel_open → không dùng");
    expect(card).toHaveTextContent("1/1 bộ phận · 2/2 trạng thái");
    expect(screen.getByTestId("ad-card-AST-KEY-001")).toHaveTextContent("chưa có loại");
  });

  it("filters the cards by group", async () => {
    renderPage();
    await screen.findByTestId("ad-card-AST-PRNG-001");
    fireEvent.click(screen.getByTestId("ad-filter-none"));
    expect(screen.queryByTestId("ad-card-AST-PRNG-001")).toBeNull();
    expect(screen.getByTestId("ad-card-AST-KEY-001")).toBeInTheDocument();
  });

  it("opens the read-only detail of an asset and leads to step 11 from it", async () => {
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-info-AST-PRNG-001"));
    const dialog = await screen.findByTestId("ad-info");
    expect(dialog).toHaveTextContent("Tài sản PRNGMachine");
    expect(dialog).toHaveTextContent("xoay ở tâm cụm");
    expect(dialog).toHaveTextContent("không dùng");
    fireEvent.click(screen.getByTestId("ad-info-step11"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/storyboard?focus=AST-PRNG-001&block=list");
  });

  it("opens step 11 at the block where a card's problem is fixed", async () => {
    renderPage();
    // An unused state is fixed by using it in a shot (11.3) or by dropping it in the asset list (11.1).
    expect(await screen.findByTestId("ad-open11-AST-PRNG-001-list")).toHaveTextContent("Bỏ trạng thái ở 11.1");
    fireEvent.click(screen.getByTestId("ad-open11-AST-PRNG-001-shots"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/storyboard?focus=AST-PRNG-001&block=shots");
    // The link carries the card's note, so step 11 says what to fix.
    const fixes = new URLSearchParams(screen.getByTestId("where").textContent!.split("?")[1]).getAll("fix");
    expect(fixes.some((f) => f.startsWith("Trạng thái không shot nào dùng: "))).toBe(true);
    expect(new Set(fixes).size).toBe(fixes.length);
  });

  it("has no step-11 button for a code check rendering did not answer", async () => {
    renderPage();
    expect(await screen.findByTestId("ad-finding-F-2")).toBeInTheDocument();
    expect(screen.queryByTestId("ad-finding-open-F-2-draw")).toBeNull();
  });

  it("opens step 11 at the drawing for a code finding", async () => {
    manifest = baseState();
    manifest.assets[1] = {
      ...manifest.assets[1],
      code: { asset_id: "AST-KEY-001", status: "has_errors", parts: { found: 0, required: 0 }, states: { found: 1, required: 2 }, errors: [] },
    };
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-finding-open-F-2-draw"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/storyboard?focus=AST-KEY-001&block=draw");
  });

  it("rebuilds the manifest and shows the answer", async () => {
    const rebuild = vi.spyOn(apiClient, "rebuildAssetManifest").mockResolvedValue(baseState({ assets: [asset("AST-NEW-001", "NewOne")] , findings: [], blocking_count: 0, warning_count: 0 }));
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-rebuild"));
    await waitFor(() => expect(rebuild).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("ad-card-AST-NEW-001")).toBeInTheDocument();
  });

  it("keeps the rebuild button busy, then says what the rebuild did", async () => {
    vi.spyOn(apiClient, "rebuildAssetManifest").mockResolvedValue(
      baseState({ assets: [asset("AST-NEW-001", "NewOne")], findings: [], blocking_count: 0, warning_count: 0 }),
    );
    renderPage();
    const button = await screen.findByTestId("ad-rebuild");
    fireEvent.click(button);
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute("aria-busy", "true");
    expect(button).toHaveTextContent("Đang dựng…");
    const result = await screen.findByTestId("ad-rebuild-result");
    expect(result).toHaveTextContent("1 tài sản, thêm 1");
    expect(result).toHaveTextContent("Không còn lỗi.");
    expect(button).toBeEnabled();
  });

  it("says a re-check changed nothing", async () => {
    vi.spyOn(apiClient, "rebuildAssetManifest").mockResolvedValue(manifest);
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-recheck"));
    expect(await screen.findByTestId("ad-recheck-result")).toHaveTextContent("không có thay đổi");
  });

  it("explains a rebuild that step 11 refuses", async () => {
    vi.spyOn(apiClient, "rebuildAssetManifest").mockRejectedValue(
      new apiClient.ApiError("Storyboard chưa chốt", "storyboard_not_locked", undefined, 409),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-rebuild"));
    expect(await screen.findByTestId("ad-error")).toHaveTextContent("Storyboard chưa chốt");
  });

  it("tables the findings: one click accepts a warning, a blocking error cannot be accepted", async () => {
    const accept = vi
      .spyOn(apiClient, "acceptManifestFinding")
      .mockResolvedValue(baseState({ findings: [{ ...WARNING, accepted: true }, BLOCKING], warning_count: 0, accepted_count: 1 }));
    renderPage();
    const table = await screen.findByTestId("ad-findings");
    expect(within(table).getByTestId("ad-finding-F-2")).toHaveTextContent("chặn");
    expect(screen.queryByTestId("ad-finding-accept-F-2")).toBeNull();
    fireEvent.click(screen.getByTestId("ad-finding-accept-F-1"));
    expect(accept).toHaveBeenCalledWith("p1", "F-1");
    expect(screen.queryByRole("dialog")).toBeNull();
    await waitFor(() => expect(screen.getByTestId("ad-finding-F-1")).toHaveTextContent("đã chấp nhận"));
  });

  it("accepts every open warning at once", async () => {
    const acceptAll = vi
      .spyOn(apiClient, "acceptAllManifestWarnings")
      .mockResolvedValue(baseState({ findings: [{ ...WARNING, accepted: true }, BLOCKING], warning_count: 0, accepted_count: 1 }));
    renderPage();
    const button = await screen.findByTestId("ad-accept-all");
    expect(button).toHaveTextContent("Chấp nhận tất cả cảnh báo (1)");
    fireEvent.click(button);
    expect(acceptAll).toHaveBeenCalledWith("p1");
    await waitFor(() => expect(screen.queryByTestId("ad-accept-all")).toBeNull());
  });

  it("shows why beside the warning when the server refuses to accept it", async () => {
    vi.spyOn(apiClient, "acceptManifestFinding").mockRejectedValue(
      new apiClient.ApiError("Lỗi chặn phải sửa ở bước 11", "finding_blocking", undefined, 409),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-finding-accept-F-1"));
    expect(await screen.findByTestId("ad-finding-error-F-1")).toHaveTextContent("Lỗi chặn phải sửa ở bước 11");
  });

  it("re-checks from the checks block", async () => {
    const rebuild = vi.spyOn(apiClient, "rebuildAssetManifest").mockResolvedValue(manifest);
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-recheck"));
    await waitFor(() => expect(rebuild).toHaveBeenCalledWith("p1"));
  });

  it("shows the proposals and drops one", async () => {
    proposals = proposalsOf([pendingProposal()]);
    const drop = vi.spyOn(apiClient, "dropAssetProposal").mockResolvedValue(
      proposalsOf([pendingProposal({ status: "dropped", status_label: "Đã bỏ" })]),
    );
    renderPage();
    const card = await screen.findByTestId("ad-proposal-PR-1");
    expect(card).toHaveTextContent("CrackFx");
    expect(card).toHaveTextContent("Tài sản mới");
    fireEvent.click(screen.getByTestId("ad-proposal-drop-PR-1"));
    await waitFor(() => expect(drop).toHaveBeenCalledWith("p1", "PR-1"));
    await waitFor(() => expect(screen.queryByTestId("ad-proposal-drop-PR-1")).toBeNull());
    expect(screen.getByTestId("ad-proposal-PR-1")).toHaveTextContent("Đã bỏ");
  });

  it("approves a proposal only after listing its impact on step 11", async () => {
    proposals = proposalsOf([pendingProposal()]);
    const impact = vi.spyOn(apiClient, "getProposalImpact").mockResolvedValue({
      proposal_id: "PR-1",
      assets: [{ asset_id: "AST-LOCK-001", name: "SecurityLock", action: "redraw", why: "bỏ vết nứt lẫn trong trạng thái" }],
      shots_to_draft: [{ shot_id: "SH-029", unit_id: "VP-020", change: "đổi tài sản" }],
      storyboard_reopened: true,
      storyboard_version: 4,
      manifest_stale: true,
    });
    const approve = vi.spyOn(apiClient, "approveAssetProposal").mockResolvedValue(
      proposalsOf([pendingProposal({ status: "approved", status_label: "Đã duyệt" })]),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-proposal-approve-PR-1"));
    const box = await screen.findByTestId("ad-approve-impact");
    expect(impact).toHaveBeenCalledWith("p1", "PR-1");
    expect(box).toHaveTextContent("Vẽ lại SecurityLock");
    expect(box).toHaveTextContent("SH-029");
    expect(box).toHaveTextContent("Storyboard v4 mở lại");
    expect(approve).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("ad-approve-confirm"));
    await waitFor(() => expect(approve).toHaveBeenCalledWith("p1", "PR-1"));
  });

  it("keeps the approve button disabled while the impact is not read and shows a refusal", async () => {
    proposals = proposalsOf([pendingProposal()]);
    vi.spyOn(apiClient, "getProposalImpact").mockRejectedValue(new apiClient.ApiError("Không có đề xuất", undefined, undefined, 404));
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-proposal-approve-PR-1"));
    expect(await screen.findByTestId("ad-approve-error")).toHaveTextContent("Không có đề xuất");
    expect(screen.getByTestId("ad-approve-confirm")).toBeDisabled();
  });

  it("runs the AI through the shared run dialog on the step's channel", async () => {
    const startRun = vi.spyOn(apiClient, "startAiRun").mockResolvedValue({
      id: "r1",
      project_id: "p1",
      label: "Tìm đề xuất",
      method: "POST",
      path: "/v1/projects/p1/asset-manifest/proposals/generate",
      body: '{"note":""}',
      channel: "api",
      status: "running",
      prompt: "PROMPT",
      reply: "",
      preview: null,
      error: "",
      created_at: "2026-12-01T00:00:00Z",
      updated_at: "2026-12-01T00:00:00Z",
    });
    renderPage();
    fireEvent.click(await screen.findByTestId("ad-generate"));
    await waitFor(() => expect(startRun).toHaveBeenCalled());
    const [service, projectId, run] = startRun.mock.calls[0];
    expect(service).toBe("visual");
    expect(projectId).toBe("p1");
    expect(run.request.path).toBe("/v1/projects/p1/asset-manifest/proposals/generate");
    expect(run.channel).toBe("api");
  });

  it("holds the AI run while the manifest is stale", async () => {
    manifest = baseState({ stale: true });
    renderPage();
    expect(await screen.findByTestId("ad-generate-blocker")).toBeInTheDocument();
    expect(screen.getByTestId("ad-generate")).toBeDisabled();
  });

  it("disables the lock and lists what blocks it", async () => {
    proposals = proposalsOf([pendingProposal()]);
    renderPage();
    const lock = await screen.findByTestId("ad-lock");
    expect(lock).toBeDisabled();
    const list = screen.getByTestId("ad-blockers");
    expect(list).toHaveTextContent("1 lỗi chặn ở máy kiểm tra");
    expect(list).toHaveTextContent("Còn 1 đề xuất chờ duyệt hoặc bỏ");
    expect(screen.getByTestId("ad-json")).toHaveTextContent('"schema_version": "1.0"');
    expect(screen.getByTestId("ad-next")).toBeDisabled();
  });

  it("locks the manifest with a note when nothing blocks it", async () => {
    manifest = baseState({ findings: [], blocking_count: 0, warning_count: 0, blockers: [], can_lock: true });
    proposals = proposalsOf([pendingProposal({ status: "dropped", status_label: "Đã bỏ" })]);
    const lock = vi.spyOn(apiClient, "lockAssetManifest").mockResolvedValue(
      baseState({ findings: [], blocking_count: 0, warning_count: 0, blockers: [], can_lock: false, locked_version: 1 }),
    );
    vi.spyOn(apiClient, "getAssetManifestVersion").mockResolvedValue({
      version: 1,
      concept_version: 3,
      plan_version: 2,
      storyboard_version: 4,
      document: { document_id: "asset-manifest-v1", status: "locked" },
      note: "bản đầu",
      locked_at: "2026-12-01T09:30:00Z",
    });
    renderPage();
    const button = await screen.findByTestId("ad-lock");
    expect(button).toBeEnabled();
    expect(button).toHaveTextContent("Chốt asset-manifest v1");
    fireEvent.click(button);
    fireEvent.change(await screen.findByTestId("ad-lock-note"), { target: { value: "bản đầu" } });
    fireEvent.click(screen.getByTestId("ad-lock-dialog-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "bản đầu"));
    const locked = await screen.findByTestId("ad-locked");
    expect(locked).toHaveTextContent("asset-manifest v1 đã chốt");
    expect(await screen.findByTestId("ad-locked-json")).toHaveTextContent("asset-manifest-v1");
  });

  it("shows the locked version and lets the Creator move on", async () => {
    manifest = baseState({ findings: [], blocking_count: 0, warning_count: 0, blockers: [], can_lock: false, locked_version: 2 });
    vi.spyOn(apiClient, "getAssetManifestVersion").mockResolvedValue({
      version: 2,
      concept_version: 3,
      plan_version: 2,
      storyboard_version: 4,
      document: { document_id: "asset-manifest-v2", status: "locked" },
      note: "",
      locked_at: "2026-12-01T09:30:00Z",
    });
    renderPage();
    // A locked block starts folded and opens on request.
    fireEvent.click(await screen.findByTestId("ad-section-lock-toggle"));
    expect(await screen.findByTestId("ad-locked")).toHaveTextContent("asset-manifest v2 đã chốt");
    expect(await screen.findByTestId("ad-locked-json")).toHaveTextContent("asset-manifest-v2");
    expect(screen.getByTestId("ad-next")).toBeEnabled();
  });
});
