import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { AssetProductionStepPage } from "../../src/pages/AssetProductionStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type {
  AssetProductionAsset,
  AssetProductionInputView,
  AssetProductionState,
} from "../../src/api/client";
import type { Project } from "../../src/types";

function Where() {
  const l = useLocation();
  return <span data-testid="where">{`${l.pathname}${l.search}`}</span>;
}

const INPUTS: AssetProductionInputView[] = [
  { input: "asset_manifest", file: "asset-manifest.json", step: 12, version: 2, latest_version: 2, state: "locked" },
  { input: "motion_spec", file: "motion-spec.json", step: 13, version: 2, latest_version: 2, state: "locked" },
  { input: "visual_concept", file: "visual-concept.json", step: 8, version: 1, latest_version: 1, state: "locked" },
  { input: "storyboard", file: "storyboard.json", step: 11, version: 3, latest_version: 3, state: "locked" },
  { input: "animatic_review", file: "animatic-review.json", step: 14, version: 1, latest_version: 1, state: "locked" },
];

function withInput(name: AssetProductionInputView["input"], over: Partial<AssetProductionInputView>) {
  return INPUTS.map((i) => (i.input === name ? { ...i, ...over } : i));
}

function asset(id: string, over: Partial<AssetProductionAsset> = {}): AssetProductionAsset {
  return {
    asset_id: id,
    name: `Tên ${id}`,
    type: "character",
    file_path: "",
    preview_path: "",
    format: "tsx",
    version: 2,
    layers: ["body", "arm_left"],
    states: ["idle"],
    used_in: ["SH-001"],
    status: "not_started",
    checks: { visual_concept: "pending", layer_structure: "passed", animation_ready: "passed" },
    completion: null,
    checks_items: [],
    preview_url: `/v1/projects/p1/asset-production/assets/${id}/preview`,
    fix_step: 11,
    ...over,
  };
}

const READY = asset("AST-READY-001");
const DONE = asset("AST-DONE-001", {
  status: "completed",
  checks: { visual_concept: "passed", layer_structure: "passed", animation_ready: "passed" },
  completion: { version: 2, completed_at: "2026-12-06T09:58:00Z", note: "" },
});
const BROKEN = asset("AST-BROKEN-001", {
  status: "needs_fix",
  checks: { visual_concept: "pending", layer_structure: "failed", animation_ready: "failed" },
  checks_items: [
    {
      code: "AP-PART",
      level: "error",
      asset_id: "AST-BROKEN-001",
      text: "AST-BROKEN-001 · code thiếu Part “arm_left”.",
    },
  ],
});
const OWN_BG = asset("AST-BG-001", {
  checks_items: [
    {
      code: "AP-OWN-BACKGROUND",
      level: "warning",
      asset_id: "AST-BG-001",
      text: "AST-BG-001 · tự vẽ nền riêng phủ 96% hộp bao.",
    },
  ],
});
const STALE_VERSION = asset("AST-VER-001", {
  version: 3,
  fix_step: 12,
  checks_items: [
    {
      code: "AP-VERSION",
      level: "error",
      asset_id: "AST-VER-001",
      text: "AST-VER-001 · đang là v3, asset-manifest v2 chốt ở v2. Chốt lại bước 12 (rồi 13, 14).",
    },
  ],
});

function draftState(over: Partial<AssetProductionState> = {}): AssetProductionState {
  const assets = over.assets ?? [READY, DONE];
  return {
    inputs: INPUTS,
    can_run: true,
    run_blocker: "",
    status: "draft",
    version: 1,
    revision: 1,
    assets,
    completed_count: assets.filter((a) => a.status === "completed").length,
    total: assets.length,
    checks: [],
    error_count: 0,
    warning_count: 0,
    blockers: [],
    can_lock: false,
    locked_version: 0,
    locked_at: null,
    versions: [],
    ...over,
  };
}

let production: AssetProductionState;

beforeEach(() => {
  production = draftState();
  const project = {
    project_id: "p1",
    status: "draft",
    voice_language: "vi",
    scenes: [],
    flow_step: 3,
    run_state: "idle",
    video_output_mode: "long",
  } as Project;
  vi.spyOn(apiClient, "getProject").mockResolvedValue(project);
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("no"));
  vi.spyOn(apiClient, "getAssetProduction").mockImplementation(async () => production);
});

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/asset-production"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/asset-production" element={<AssetProductionStepPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

describe("AssetProductionStepPage", () => {
  it("shows the own-background warning with a fix action that does not block completing", async () => {
    production = draftState({ assets: [OWN_BG] });
    renderPage();
    expect(await screen.findByTestId("ap-asset-AST-BG-001-own-background")).toHaveTextContent(
      "tự vẽ nền riêng phủ 96%",
    );
    expect(screen.getByTestId("ap-asset-AST-BG-001-fix")).toHaveTextContent("Sửa ở bước 11");
    expect(screen.getByTestId("ap-asset-AST-BG-001-complete")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("ap-asset-AST-BG-001-fix"));
    expect(await screen.findByTestId("ap-fix-note")).toHaveValue("tự vẽ nền riêng phủ 96% hộp bao.");
  });

  it("is step 15 with the Input block above the Tài nguyên block", async () => {
    renderPage();
    const inputs = await screen.findByTestId("ap-section-inputs");
    const assets = screen.getByTestId("ap-section-assets");
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Bước 15/21");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Sản xuất hình");
    expect(screen.getByTestId("step-role")).toHaveTextContent("asset-production.json");
    expect(inputs.compareDocumentPosition(assets) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Bản nháp v1");
    expect(screen.getByTestId("ap-chip-assets")).toHaveTextContent("1/2 hoàn tất");
  });

  it("shows why it cannot run when an input is missing and opens that step", async () => {
    production = draftState({
      status: "empty",
      version: 0,
      assets: [],
      can_run: false,
      run_blocker: "Chưa chạy được: asset-manifest.json chưa chốt ở bước 12.",
      inputs: withInput("asset_manifest", { version: 0, latest_version: 0, state: "missing" }),
    });
    renderPage();
    const notice = await screen.findByTestId("ap-inputs-missing");
    expect(notice).toHaveTextContent("asset-manifest.json chưa chốt ở bước 12");
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa chạy được");
    expect(screen.queryByTestId("ap-start")).not.toBeInTheDocument();
    expect(screen.getByTestId("ap-section-assets-note")).toHaveTextContent(
      "Tạo bản nháp từ input trước.",
    );
    fireEvent.click(screen.getByTestId("ap-input-open-asset_manifest"));
    await waitFor(() =>
      expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/asset-design"),
    );
  });

  it("explains an animatic that does not approve", async () => {
    production = draftState({
      status: "empty",
      version: 0,
      assets: [],
      can_run: false,
      run_blocker: "Bản chốt animatic-review mới nhất chưa duyệt tiền kỳ.",
    });
    renderPage();
    expect(await screen.findByTestId("ap-run-blocker")).toHaveTextContent("chưa duyệt tiền kỳ");
    expect(screen.queryByTestId("ap-start")).not.toBeInTheDocument();
  });

  it("starts the step from a clear action when there is no draft yet", async () => {
    production = draftState({ status: "empty", version: 0, revision: 0, assets: [] });
    const refresh = vi
      .spyOn(apiClient, "refreshAssetProductionInputs")
      .mockImplementation(async () => (production = draftState()));
    renderPage();
    const start = await screen.findByTestId("ap-start");
    expect(start).toHaveTextContent("Tạo bản nháp từ input");
    fireEvent.click(start);
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("ap-asset-AST-READY-001")).toBeInTheDocument();
    expect(screen.queryByTestId("ap-start")).not.toBeInTheDocument();
  });

  it("shows a tile per asset with its preview, status, check boxes and buttons", async () => {
    production = draftState({ assets: [READY, DONE, BROKEN, STALE_VERSION] });
    renderPage();
    const ready = await screen.findByTestId("ap-asset-AST-READY-001");
    expect(screen.getByTestId("ap-preview-AST-READY-001").getAttribute("src")).toContain(
      "/v1/projects/p1/asset-production/assets/AST-READY-001/preview?v=2",
    );
    expect(screen.getByTestId("ap-asset-AST-READY-001-status")).toHaveTextContent("chưa xem");
    expect(screen.getByTestId("ap-asset-AST-READY-001-visual_concept")).toHaveTextContent(
      "chờ" + "Đúng ngôn ngữ hình",
    );
    expect(within(ready).getByTestId("ap-asset-AST-READY-001-complete")).toHaveTextContent(
      "Hoàn tất",
    );

    expect(screen.getByTestId("ap-asset-AST-DONE-001-status")).toHaveTextContent("hoàn tất");
    expect(screen.getByTestId("ap-asset-AST-DONE-001-uncomplete")).toHaveTextContent("Bỏ hoàn tất");
    expect(screen.queryByTestId("ap-asset-AST-DONE-001-complete")).not.toBeInTheDocument();

    expect(screen.getByTestId("ap-asset-AST-BROKEN-001-status")).toHaveTextContent("cần sửa");
    expect(screen.getByTestId("ap-asset-AST-BROKEN-001-layer_structure")).toHaveTextContent("lỗi");
    expect(screen.getByTestId("ap-asset-AST-BROKEN-001-error-0")).toHaveTextContent(
      "code thiếu Part “arm_left”",
    );
    expect(screen.getByTestId("ap-asset-AST-BROKEN-001-fix")).toHaveTextContent("Sửa ở bước 11");
    expect(screen.queryByTestId("ap-asset-AST-BROKEN-001-complete")).not.toBeInTheDocument();

    // A code version the manifest did not lock: a chip, and the fix is step 12.
    expect(screen.getByTestId("ap-asset-AST-VER-001-version")).toHaveTextContent(
      "lệch phiên bản manifest",
    );
    expect(screen.getByTestId("ap-asset-AST-VER-001-fix")).toHaveTextContent("Mở bước 12");
  });

  it("filters the tiles by status", async () => {
    production = draftState({ assets: [READY, DONE, BROKEN] });
    renderPage();
    await screen.findByTestId("ap-asset-AST-READY-001");
    fireEvent.change(screen.getByTestId("ap-filter"), { target: { value: "completed" } });
    expect(screen.queryByTestId("ap-asset-AST-READY-001")).not.toBeInTheDocument();
    expect(screen.getByTestId("ap-asset-AST-DONE-001")).toBeInTheDocument();
    fireEvent.change(screen.getByTestId("ap-filter"), { target: { value: "needs_fix" } });
    expect(screen.getByTestId("ap-asset-AST-BROKEN-001")).toBeInTheDocument();
    expect(screen.queryByTestId("ap-asset-AST-DONE-001")).not.toBeInTheDocument();
  });

  it("reads the code again from \"Kiểm lại code\" without leaving the page", async () => {
    renderPage();
    await screen.findByTestId("ap-asset-AST-READY-001");
    const get = apiClient.getAssetProduction as unknown as ReturnType<typeof vi.fn>;
    const before = get.mock.calls.length;
    production = draftState({ assets: [BROKEN, DONE] });
    fireEvent.click(screen.getByTestId("ap-recheck"));
    expect(await screen.findByTestId("ap-asset-AST-BROKEN-001")).toBeInTheDocument();
    expect(get.mock.calls.length).toBeGreaterThan(before);
    expect(screen.queryByTestId("ap-asset-AST-READY-001")).not.toBeInTheDocument();
    expect(screen.queryByTestId("ap-load-error")).not.toBeInTheDocument();
  });

  it("shows a failed re-check beside its button and keeps the tiles", async () => {
    renderPage();
    await screen.findByTestId("ap-asset-AST-READY-001");
    vi.spyOn(apiClient, "getAssetProduction").mockRejectedValue(new Error("rendering down"));
    fireEvent.click(screen.getByTestId("ap-recheck"));
    expect(await screen.findByTestId("ap-recheck-error")).toBeInTheDocument();
    expect(screen.getByTestId("ap-asset-AST-READY-001")).toBeInTheDocument();
  });

  it("marks an asset done in one click at the version it saw", async () => {
    const complete = vi
      .spyOn(apiClient, "completeProductionAsset")
      .mockImplementation(
        async () =>
          (production = draftState({
            assets: [
              asset("AST-READY-001", {
                status: "completed",
                checks: { visual_concept: "passed", layer_structure: "passed", animation_ready: "passed" },
                completion: { version: 2, completed_at: "2026-12-06T10:00:00Z", note: "ok" },
              }),
              DONE,
            ],
          })),
      );
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-asset-AST-READY-001-complete"));
    expect(screen.queryByTestId("ap-complete-dialog")).toBeNull();
    await waitFor(() => expect(complete).toHaveBeenCalledWith("p1", "AST-READY-001", 2, ""));
    await waitFor(() =>
      expect(screen.getByTestId("ap-asset-AST-READY-001-status")).toHaveTextContent("hoàn tất"),
    );
    expect(screen.getByTestId("ap-chip-assets")).toHaveTextContent("2/2 hoàn tất");
  });

  it("shows the server's reason on the tile when an asset changed", async () => {
    vi.spyOn(apiClient, "completeProductionAsset").mockRejectedValue(
      new apiClient.ApiError("Tài nguyên đã đổi phiên bản.", "asset_changed"),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-asset-AST-READY-001-complete"));
    expect(await screen.findByTestId("ap-asset-AST-READY-001-complete-error")).toHaveTextContent(
      "Tài nguyên đã đổi phiên bản.",
    );
  });

  it("completes every ready asset with one button and skips done and broken ones", async () => {
    const READY2 = asset("AST-READY-002", { version: 4 });
    production = draftState({ assets: [READY, READY2, DONE, BROKEN] });
    const complete = vi
      .spyOn(apiClient, "completeProductionAsset")
      .mockImplementation(async () => production);
    renderPage();
    const all = await screen.findByTestId("ap-complete-all");
    expect(all).toHaveTextContent("Hoàn tất tất cả (2)");
    fireEvent.click(all);
    expect(await screen.findByTestId("ap-complete-all-result")).toHaveTextContent(
      "Đã hoàn tất 2 tài nguyên.",
    );
    expect(complete).toHaveBeenCalledTimes(2);
    expect(complete).toHaveBeenNthCalledWith(1, "p1", "AST-READY-001", 2, "");
    expect(complete).toHaveBeenNthCalledWith(2, "p1", "AST-READY-002", 4, "");
  });

  it("stops completing all at the first refusal and says how far it got", async () => {
    const READY2 = asset("AST-READY-002");
    production = draftState({ assets: [READY, READY2, DONE] });
    const complete = vi
      .spyOn(apiClient, "completeProductionAsset")
      .mockResolvedValueOnce(production)
      .mockRejectedValueOnce(new apiClient.ApiError("Tài nguyên đã đổi phiên bản.", "asset_changed"));
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-complete-all"));
    expect(await screen.findByTestId("ap-complete-all-result")).toHaveTextContent(
      "Đã hoàn tất 1/2; dừng ở AST-READY-002: Tài nguyên đã đổi phiên bản.",
    );
    expect(complete).toHaveBeenCalledTimes(2);
  });

  it("disables complete-all when no asset is ready", async () => {
    production = draftState({ assets: [DONE, BROKEN] });
    renderPage();
    expect(await screen.findByTestId("ap-complete-all")).toBeDisabled();
  });

  it("takes a done mark back after a confirmation", async () => {
    const uncomplete = vi
      .spyOn(apiClient, "uncompleteProductionAsset")
      .mockImplementation(async () => (production = draftState({ assets: [READY, asset("AST-DONE-001")] })));
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-asset-AST-DONE-001-uncomplete"));
    const dialog = await screen.findByTestId("ap-uncomplete-dialog");
    expect(dialog).toHaveTextContent("Bỏ hoàn tất AST-DONE-001?");
    expect(uncomplete).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByTestId("ap-uncomplete-dialog-confirm"));
    await waitFor(() => expect(uncomplete).toHaveBeenCalledWith("p1", "AST-DONE-001"));
    await waitFor(() =>
      expect(screen.getByTestId("ap-asset-AST-DONE-001-status")).toHaveTextContent("chưa xem"),
    );
  });

  it("sends the Creator to step 11 with the asset and the note", async () => {
    production = draftState({ assets: [BROKEN] });
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-asset-AST-BROKEN-001-fix"));
    const dialog = await screen.findByTestId("ap-fix-dialog");
    expect(dialog).toHaveTextContent("Sửa AST-BROKEN-001 ở bước 11?");
    expect(within(dialog).getByTestId("ap-fix-impact")).toHaveTextContent("chốt lại 11 → 12 → 13 → 14");
    expect(within(dialog).getByTestId("ap-fix-note")).toHaveValue("code thiếu Part “arm_left”.");
    fireEvent.change(within(dialog).getByTestId("ap-fix-note"), {
      target: { value: "Thêm Part arm_left" },
    });
    fireEvent.click(within(dialog).getByTestId("ap-fix-dialog-confirm"));
    await waitFor(() =>
      expect(screen.getByTestId("where")).toHaveTextContent(
        "/projects/p1/storyboard?asset=AST-BROKEN-001&redraw_note=Th%C3%AAm+Part+arm_left",
      ),
    );
  });

  it("opens step 12 instead when only the manifest's code version is behind", async () => {
    production = draftState({ assets: [STALE_VERSION] });
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-asset-AST-VER-001-fix"));
    const dialog = await screen.findByTestId("ap-fix-dialog");
    expect(dialog).toHaveTextContent("Chốt lại manifest cho AST-VER-001?");
    expect(screen.queryByTestId("ap-fix-note")).not.toBeInTheDocument();
    fireEvent.click(within(dialog).getByTestId("ap-fix-dialog-confirm"));
    await waitFor(() =>
      expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/asset-design"),
    );
  });

  it("shows the drawing, the Part list and the code to copy in the view dialog", async () => {
    production = draftState({ assets: [BROKEN] });
    const code = vi.spyOn(apiClient, "getProductionAssetCode").mockResolvedValue({
      asset_id: "AST-BROKEN-001",
      version: 2,
      code: "export const Broken = () => <g />;",
    });
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-asset-AST-BROKEN-001-view"));
    const dialog = await screen.findByTestId("ap-view-dialog");
    expect(await within(dialog).findByTestId("ap-view-code")).toHaveTextContent(
      "export const Broken",
    );
    expect(code).toHaveBeenCalledWith("p1", "AST-BROKEN-001");
    const parts = within(dialog).getByTestId("ap-view-parts");
    expect(parts).toHaveTextContent("cóbody");
    expect(parts).toHaveTextContent("thiếuarm_left");
    expect(within(dialog).getByTestId("ap-view-info")).toHaveTextContent("v2 ở rendering");
    expect(within(dialog).getByTestId("ap-view-copy")).toBeInTheDocument();
    fireEvent.click(within(dialog).getByTestId("ap-view-close"));
    await waitFor(() => expect(screen.queryByTestId("ap-view-dialog")).not.toBeInTheDocument());
  });

  it("shows the machine's findings and lights up the asset a finding points to", async () => {
    production = draftState({
      assets: [READY, BROKEN],
      error_count: 2,
      warning_count: 1,
      checks: [
        { code: "AP-PART", level: "error", asset_id: "AST-BROKEN-001", text: "AST-BROKEN-001 · code thiếu Part “arm_left”." },
        { code: "AP-NOT-DONE", level: "error", asset_id: "", text: "2 tài nguyên chưa hoàn tất: AST-READY-001, AST-BROKEN-001." },
        { code: "AP-UNUSED", level: "warning", asset_id: "AST-READY-001", text: "AST-READY-001 có trong manifest nhưng không shot nào dùng." },
      ],
      blockers: ["Còn 2 lỗi máy kiểm"],
    });
    renderPage();
    expect(await screen.findByTestId("ap-check-0")).toHaveTextContent("AP-PART");
    expect(screen.getByTestId("ap-chip-checks")).toHaveTextContent("2 lỗi · 1 cảnh báo");
    expect(screen.getByTestId("ap-check-2")).toHaveTextContent("Cảnh báo");
    // A finding without an asset has no button.
    expect(screen.queryByTestId("ap-check-1-open")).not.toBeInTheDocument();
    expect(screen.getByTestId("ap-lock")).toBeDisabled();
    expect(screen.getByTestId("ap-blockers")).toHaveTextContent("Còn 2 lỗi máy kiểm");
    expect(screen.getByTestId("step-strip")).toHaveTextContent("2 lỗi kiểm");

    fireEvent.click(screen.getByTestId("ap-check-0-open"));
    await waitFor(() =>
      expect(document.querySelector('style[data-reveal="ap-asset-AST-BROKEN-001"]')).not.toBeNull(),
    );
  });

  it("offers the newer inputs with their impact and pins them", async () => {
    production = draftState({
      inputs: withInput("asset_manifest", { latest_version: 3, state: "stale" }),
    });
    const refresh = vi
      .spyOn(apiClient, "refreshAssetProductionInputs")
      .mockImplementation(async () => (production = draftState()));
    renderPage();
    expect(await screen.findByTestId("ap-inputs-stale")).toHaveTextContent(
      "asset-manifest.json đã chốt bản mới",
    );
    fireEvent.click(screen.getByTestId("ap-input-use-asset_manifest"));
    const dialog = await screen.findByTestId("ap-use-new-dialog");
    expect(dialog).toHaveTextContent("asset-manifest.json: v2 → v3");
    expect(refresh).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByTestId("ap-use-new-dialog-confirm"));
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
    await waitFor(() => expect(screen.queryByTestId("ap-inputs-stale")).not.toBeInTheDocument());
  });

  it("locks with a note after the impact is shown", async () => {
    production = draftState({ assets: [DONE], can_lock: true });
    const lock = vi.spyOn(apiClient, "lockAssetProduction").mockImplementation(
      async () =>
        (production = draftState({
          status: "locked",
          assets: [DONE],
          locked_version: 1,
          locked_at: "2026-12-06T10:00:00Z",
        })),
    );
    renderPage();
    const button = await screen.findByTestId("ap-lock");
    expect(button).toHaveTextContent("Chốt asset-production v1");
    expect(button).toBeEnabled();
    expect(screen.getByTestId("ap-download").getAttribute("href")).toContain(
      "/v1/projects/p1/documents/asset-production.json?draft=true",
    );
    fireEvent.click(button);
    const dialog = await screen.findByTestId("ap-lock-dialog");
    expect(within(dialog).getByTestId("ap-lock-impact")).toHaveTextContent(
      "asset-production/v1/",
    );
    fireEvent.change(within(dialog).getByTestId("ap-lock-note"), { target: { value: " xong " } });
    fireEvent.click(within(dialog).getByTestId("ap-lock-dialog-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "xong"));
    expect(await screen.findByTestId("ap-locked")).toHaveTextContent("Đã chốt v1");
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Đã chốt v1");
  });

  it("shows a locked version read-only, unlocks it and opens step 16 only when locked", async () => {
    production = draftState({
      status: "locked",
      assets: [DONE],
      locked_version: 1,
      locked_at: "2026-12-06T10:00:00Z",
    });
    const unlock = vi.spyOn(apiClient, "unlockAssetProduction").mockImplementation(
      async () => (production = draftState({ version: 2, assets: [DONE], locked_version: 1 })),
    );
    renderPage();
    expect(await screen.findByTestId("ap-locked")).toHaveTextContent("Đã chốt v1");
    // A locked version folds the asset block; opened, it has no action buttons, only "Xem".
    fireEvent.click(screen.getByTestId("ap-section-assets-toggle"));
    expect(screen.getByTestId("ap-asset-AST-DONE-001-view")).toBeInTheDocument();
    expect(screen.queryByTestId("ap-asset-AST-DONE-001-uncomplete")).not.toBeInTheDocument();
    const href = screen.getByTestId("ap-download").getAttribute("href") ?? "";
    expect(href.endsWith("/v1/projects/p1/documents/asset-production.json")).toBe(true);
    expect(screen.getByTestId("ap-next-step")).toBeEnabled();

    fireEvent.click(screen.getByTestId("ap-unlock"));
    const dialog = await screen.findByTestId("ap-unlock-dialog");
    expect(within(dialog).getByTestId("ap-unlock-impact")).toHaveTextContent("v2");
    fireEvent.click(within(dialog).getByTestId("ap-unlock-dialog-confirm"));
    await waitFor(() => expect(unlock).toHaveBeenCalledWith("p1"));
    await waitFor(() => expect(screen.queryByTestId("ap-locked")).toBeInTheDocument());
    expect(screen.queryByTestId("ap-lock-next")).not.toBeInTheDocument();
    expect(screen.getByTestId("ap-next-step")).toBeDisabled();
  });

  it("goes to step 16 from the lock block", async () => {
    production = draftState({ status: "locked", assets: [DONE], locked_version: 1 });
    renderPage();
    fireEvent.click(await screen.findByTestId("ap-lock-next"));
    await waitFor(() =>
      expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/animation-production"),
    );
  });

  it("shows a load error with a way to try again", async () => {
    const get = vi.spyOn(apiClient, "getAssetProduction").mockRejectedValue(new Error("down"));
    renderPage();
    expect(await screen.findByTestId("ap-load-error")).toBeInTheDocument();
    get.mockImplementation(async () => production);
    fireEvent.click(screen.getByTestId("ap-reload"));
    expect(await screen.findByTestId("ap-asset-AST-READY-001")).toBeInTheDocument();
  });
});
