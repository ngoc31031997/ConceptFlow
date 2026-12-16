import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { cleanup, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { DeliveryStepPage } from "../../src/pages/DeliveryStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { AiRun, DeliveryManifest, DeliveryPublication, DeliveryState } from "../../src/api/client";
import type { Project } from "../../src/types";

function Where() {
  return <span data-testid="where">{useLocation().pathname}</span>;
}

const NO_FILE = { path: "", sha256: "", size_bytes: 0 };
const NO_FOLDER = { path: "", file_count: 0, size_bytes: 0 };
const DIR = "delivery/v1/e1";
const file = (path: string) => ({ path, sha256: "abcd000000000000ef12", size_bytes: 2048 });

function manifest(over: Partial<DeliveryManifest> = {}): DeliveryManifest {
  return {
    document_id: "delivery-manifest",
    status: "in_progress",
    version: 1,
    final_master: { ...NO_FILE, width: 1920, height: 1080, fps: 60, duration_seconds: 26 },
    captions: [{ ...NO_FILE, language: "vi", cue_count: 1 }],
    publishing: {
      thumbnail: { ...NO_FILE, width: 0, height: 0, format: "", source: { kind: "frame", at_seconds: 3 } },
      video_description: NO_FILE,
      credits: NO_FILE,
    },
    archive: { edit_project: NO_FOLDER, audio: NO_FOLDER, assets: NO_FOLDER, script_final: NO_FILE, final_qc_report: NO_FILE },
    release_status: { status: "ready", text: "", final_qc_version: 1, final_qc_gate: "pass" },
    platform_outputs: [{ ...NO_FILE, output_id: "youtube", platform: "youtube", selected: true }],
    metadata: { title: "Rơi vào hố đen", description: "Mô tả", tags: ["vũ trụ"], language: "vi", append_credits: false },
    credits: { lines: [], audio_licenses: [], extra_lines: [] },
    package: null,
    files: null,
    ...over,
  };
}

/** The manifest after an export wrote every file. */
function exported(): DeliveryManifest {
  return manifest({
    final_master: { ...file(`${DIR}/final-video.mp4`), width: 1920, height: 1080, fps: 60, duration_seconds: 26 },
    captions: [{ ...file(`${DIR}/subtitles/vi.srt`), language: "vi", cue_count: 1 }],
    publishing: {
      thumbnail: { ...file(`${DIR}/publishing/thumbnail.png`), width: 1280, height: 720, format: "png", source: { kind: "frame", at_seconds: 3 } },
      video_description: file(`${DIR}/publishing/video-description.md`),
      credits: file(`${DIR}/publishing/credits.md`),
    },
    platform_outputs: [{ ...file(`${DIR}/final-video.mp4`), output_id: "youtube", platform: "youtube", selected: true }],
    package: {
      export_no: 1,
      exported_at: "2026-12-10T09:00:00Z",
      dir: DIR,
      checksums_path: `${DIR}/checksums.sha256`,
      checksums_sha256: "1234000000000000abcd",
      zip_path: `${DIR}/p1-delivery-v1.zip`,
      zip_sha256: "9999000000000000aaaa",
      zip_size_bytes: 4096,
      total_size_bytes: 8192,
      file_count: 7,
      verified: true,
    },
    files: [{ ...file("archive/script-final.json"), role: "archive" }],
  });
}

function screenState(over: Partial<DeliveryState> = {}): DeliveryState {
  return {
    gate: { open: true, reason: "", final_qc_version: 1, final_qc_gate: "pass" },
    can_run: true,
    run_blocker: "",
    status: "draft",
    version: 1,
    revision: 4,
    final_qc_version: 1,
    newer_final_qc: 0,
    video: { path: "sound/v1/m1/video.mp4", url: "/v1/projects/p1/sound/v1/m1/video.mp4", duration_seconds: 26 },
    document: manifest(),
    captions_preview: { language: "vi", cues: [{ index: 1, line_id: "L-01", start_seconds: 0, end_seconds: 2, text: "Xin chào", edited: false }] },
    shots: [{ shot_id: "SH-001", record_in_seconds: 0, record_out_seconds: 5 }],
    export: null,
    export_blockers: [],
    package_stale: "",
    can_export: true,
    can_lock: false,
    can_publish: false,
    publish_blocker: "chưa có gói bàn giao; xuất gói trước khi đăng",
    locked_version: 0,
    locked_at: null,
    versions: [],
    publications: [],
    thumbnail_prompt: "",
    metadata_running: false,
    thumbnail_running: false,
    limits: { title_max_chars: 100, description_max_chars: 5000, tags_max_chars: 500, credits_max_extra_lines: 20 },
    ...over,
  };
}

/** The screen once an export made v1 the delivery version. */
function locked(over: Partial<DeliveryState> = {}): DeliveryState {
  return screenState({
    status: "locked",
    revision: 0,
    locked_version: 1,
    locked_at: "2026-12-10T09:30:00Z",
    document: exported(),
    export: { export_no: 1, status: "ready", error: "", requested_at: "2026-12-10T09:00:00Z", finished_at: "2026-12-10T09:30:00Z", files_url_base: "" },
    can_export: false,
    can_publish: true,
    publish_blocker: "",
    versions: [{ version: 1, note: "", locked_at: "2026-12-10T09:30:00Z", final_qc_version: 1, published_urls: [] }],
    ...over,
  });
}

const publication = (over: Partial<DeliveryPublication> = {}): DeliveryPublication => ({
  publish_no: 1,
  manifest_version: 1,
  output_id: "youtube",
  channel_id: "UC1",
  visibility: "public",
  publish_at: null,
  status: "published",
  youtube_video_url: "https://youtu.be/abc",
  caption_status: "uploaded",
  error: "",
  requested_at: "2026-12-10T10:00:00Z",
  finished_at: "2026-12-10T10:05:00Z",
  ...over,
});

let current: DeliveryState;

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/delivery"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/delivery" element={<DeliveryStepPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

/** Opens a block that starts folded. */
async function open(section: string) {
  fireEvent.click(await screen.findByTestId(`dl-section-${section}-toggle`));
}

describe("step 21 screen", () => {
  beforeEach(() => {
    current = screenState();
    vi.spyOn(apiClient, "getDelivery").mockImplementation(async () => current);
    vi.spyOn(apiClient, "getProject").mockResolvedValue({
      project_id: "p1",
      status: "draft",
      voice_language: "vi",
      scenes: [],
      flow_step: 2,
      run_state: "idle",
      video_output_mode: "long",
    } as Project);
    vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
    vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
    vi.spyOn(apiClient, "listYoutubeAccounts").mockResolvedValue([
      { channel_id: "UC1", channel_title: "Kênh thử", is_default: true, has_caption_scope: true, app_label: "app" } as never,
    ]);
    vi.spyOn(apiClient, "listYoutubeApps").mockResolvedValue([]);
    vi.spyOn(apiClient, "getThumbnailInfo").mockResolvedValue({ exists: false } as never);
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
    vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({ defaultChannel: "api", stepChannels: {}, effective: {} });
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("says it cannot run while the final QC has not passed, and opens step 20", async () => {
    current = screenState({
      can_run: false,
      run_blocker: "QC cuối chưa chốt.",
      gate: { open: false, reason: "QC cuối chưa chốt.", final_qc_version: 0, final_qc_gate: "" },
      status: "empty",
      document: null,
      video: null,
      captions_preview: null,
      can_export: false,
    });
    renderPage();
    expect(await screen.findByTestId("dl-run-blocker")).toHaveTextContent("Chưa chạy được: QC cuối chưa chốt.");
    expect(screen.queryByTestId("dl-start")).not.toBeInTheDocument();
    expect(screen.queryByTestId("dl-section-package-toggle")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("dl-blocker-open"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/final-qc");
  });

  it("creates the first draft", async () => {
    current = screenState({ status: "empty", document: null, captions_preview: null });
    const refresh = vi.spyOn(apiClient, "refreshDeliveryInputs").mockImplementation(async () => (current = screenState()));
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-start"));
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("dl-package")).toBeInTheDocument();
  });

  it("shows the reason a load failed and reads again on request", async () => {
    vi.spyOn(apiClient, "getDelivery").mockRejectedValueOnce(new apiClient.ApiError("hỏng")).mockImplementation(async () => current);
    renderPage();
    expect(await screen.findByTestId("dl-load-error")).toHaveTextContent("hỏng");
    fireEvent.click(screen.getByTestId("dl-reload"));
    expect(await screen.findByTestId("dl-section-content")).toBeInTheDocument();
  });

  it("shows the video on top and three blocks, with no checks and no lock step", async () => {
    renderPage();
    expect(await screen.findByTestId("dl-video-block")).toHaveTextContent("final-qc v1");
    for (const id of ["dl-section-content", "dl-section-package", "dl-section-publish"]) {
      expect(screen.getByTestId(id)).toBeInTheDocument();
    }
    expect(screen.queryByTestId("dl-section-checks")).not.toBeInTheDocument();
    expect(screen.queryByTestId("dl-section-lock")).not.toBeInTheDocument();
    expect(screen.queryByTestId("dl-meta-approve")).not.toBeInTheDocument();
  });

  it("offers the newer final QC video", async () => {
    current = screenState({ newer_final_qc: 2 });
    const refresh = vi.spyOn(apiClient, "refreshDeliveryInputs").mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-use-newer"));
    fireEvent.click(screen.getByTestId("dl-use-newer-dialog-confirm"));
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
  });

  it("opens the two AI dialogs with what they change", async () => {
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-ai-metadata"));
    expect(await screen.findByTestId("dl-ai-metadata-dialog")).toHaveTextContent("Thay tiêu đề, mô tả và tag đang có");
    expect(screen.getByTestId("dl-ai-metadata-dialog")).toHaveTextContent("Chưa lưu gì cho tới khi bạn bấm");
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    fireEvent.click(await screen.findByTestId("dl-ai-thumbnail"));
    expect(await screen.findByTestId("dl-ai-thumbnail-dialog")).toHaveTextContent("Lưu prompt sinh ảnh cho video này");
  });

  it("previews the AI metadata and applies it on the Creator's say", async () => {
    const run = {
      id: "r1",
      project_id: "p1",
      label: "AI viết metadata · Xuất & bàn giao",
      channel: "api",
      status: "ready",
      method: "POST",
      path: apiClient.deliveryMetadataAiPath("p1"),
      body: "{}",
      prompt: "p",
      reply: "{}",
      preview: { title: "Hố đen nuốt ánh sáng?", description: "Mô tả mới", tags: ["hố đen"] },
      error: "",
    } as unknown as AiRun;
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([run]);
    const apply = vi.spyOn(apiClient, "applyAiRun").mockResolvedValue({ run: { ...run, status: "applied" }, state: current });
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-ai-metadata-pill"));
    expect(await screen.findByTestId("dl-ai-metadata-preview")).toHaveTextContent("Hố đen nuốt ánh sáng?");
    fireEvent.click(screen.getByTestId("dl-ai-metadata-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalled());
  });

  it("shows the saved thumbnail prompt with a quick copy", async () => {
    current = screenState({ thumbnail_prompt: "A black hole, 16:9, no text" });
    renderPage();
    expect(await screen.findByTestId("dl-thumbnail-prompt")).toHaveTextContent("A black hole");
    expect(screen.getByTestId("dl-copy-thumbnail-prompt")).toBeInTheDocument();
  });

  it("lists what YouTube would refuse and takes the Creator to the content block", async () => {
    current = screenState({
      can_export: false,
      export_blockers: [
        { code: "DL-META-TITLE", fix_step: null, text: "Tiêu đề trống." },
        { code: "DL-GATE", fix_step: 20, text: "QC cuối đang mở khoá." },
      ],
    });
    renderPage();
    expect(await screen.findByTestId("dl-meta-blockers")).toHaveTextContent("Tiêu đề trống.");
    expect(screen.getByTestId("dl-export-blockers")).toHaveTextContent("QC cuối đang mở khoá.");
    expect(screen.getByTestId("dl-export")).toBeDisabled();
    fireEvent.click(screen.getByTestId("dl-blocker-step-1"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/final-qc");
  });

  it("exports only after the confirmation, then offers to cancel the running export", async () => {
    const running = screenState({
      can_export: false,
      export: { export_no: 1, status: "running", error: "", requested_at: "2026-12-10T09:00:00Z", finished_at: null, files_url_base: "" },
    });
    const start = vi.spyOn(apiClient, "exportDelivery").mockImplementation(async () => (current = running));
    const cancel = vi.spyOn(apiClient, "cancelDeliveryExport").mockImplementation(async () => (current = screenState()));
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-export"));
    expect(start).not.toHaveBeenCalled();
    expect(screen.getByTestId("dl-export-dialog")).toHaveTextContent("gói này là bản bàn giao v1");
    fireEvent.click(screen.getByTestId("dl-export-dialog-confirm"));
    await waitFor(() => expect(start).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("dl-exporting")).toHaveTextContent("lượt #1");
    fireEvent.click(screen.getByTestId("dl-export-cancel"));
    await waitFor(() => expect(cancel).toHaveBeenCalledWith("p1", 1));
  });

  it("shows why an export failed", async () => {
    current = screenState({
      export: { export_no: 2, status: "failed", error: "Hết dung lượng đĩa.", requested_at: "2026-12-10T09:00:00Z", finished_at: null, files_url_base: "" },
    });
    renderPage();
    expect(await screen.findByTestId("dl-export-failed")).toHaveTextContent("Hết dung lượng đĩa.");
    expect(screen.getByTestId("dl-export")).toHaveTextContent("Xuất lại gói");
  });

  it("records an export whose recording failed as the delivery version", async () => {
    current = screenState({ document: exported(), can_lock: true, can_export: false });
    const lock = vi.spyOn(apiClient, "lockDelivery").mockImplementation(async () => (current = locked()));
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-record"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", ""));
    expect(await screen.findByTestId("dl-locked")).toHaveTextContent("Bản bàn giao v1");
  });

  it("links the files of the delivered package", async () => {
    current = locked();
    renderPage();
    await open("package");
    expect(await screen.findByTestId("dl-package-summary")).toHaveTextContent("Lượt xuất #1");
    expect(screen.getByTestId("dl-row-master")).toHaveTextContent("final-video.mp4");
    expect(screen.getByTestId("dl-view-zip").getAttribute("href")).toMatch(/\/v1\/projects\/p1\/delivery\/v1\/e1\/p1-delivery-v1\.zip$/);
    expect(screen.getByTestId("dl-download-zip")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("dl-archive-toggle"));
    expect(await screen.findByTestId("dl-archive-files")).toHaveTextContent("archive/script-final.json");
  });

  it("reads a text file of the package in a dialog", async () => {
    current = locked();
    const read = vi.spyOn(apiClient, "readTextFile").mockResolvedValue("# Credits");
    renderPage();
    await open("package");
    fireEvent.click(await screen.findByTestId("dl-view-credits"));
    expect(await screen.findByTestId("dl-file-text")).toHaveTextContent("# Credits");
    expect(read.mock.calls[0]?.[0]).toMatch(/\/delivery\/v1\/e1\/publishing\/credits\.md$/);
  });

  it("selects an uploaded image as the thumbnail", async () => {
    vi.spyOn(apiClient, "uploadThumbnail").mockResolvedValue({ thumbnail_path: "/shared/p1/thumbnail.png" } as never);
    const save = vi.spyOn(apiClient, "setDeliveryThumbnail").mockImplementation(async () => current);
    URL.createObjectURL = vi.fn(() => "blob:preview");
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-thumbnail-upload"));
    fireEvent.change(screen.getByTestId("thumbnail-file-input"), {
      target: { files: [new File(["x"], "t.png", { type: "image/png" })] },
    });
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith("p1", { kind: "upload", path: "/shared/p1/thumbnail.png" }, 4),
    );
  });

  it("edits the metadata of the delivered version as the next draft", async () => {
    current = locked();
    const save = vi.spyOn(apiClient, "setDeliveryMetadata").mockImplementation(async () => (current = screenState({ version: 2, locked_version: 1 })));
    renderPage();
    await open("content");
    fireEvent.click(await screen.findByTestId("dl-meta-edit"));
    expect(screen.getByTestId("dl-meta-dialog")).toHaveTextContent("Tạo bản nháp v2 từ v1");
    fireEvent.change(screen.getByTestId("dl-meta-title-input"), { target: { value: "Tiêu đề mới" } });
    fireEvent.click(screen.getByTestId("dl-meta-dialog-confirm"));
    await waitFor(() => expect(save).toHaveBeenCalledWith("p1", expect.objectContaining({ title: "Tiêu đề mới" }), 0));
  });

  it("does not publish before a package is exported", async () => {
    renderPage();
    expect(await screen.findByTestId("dl-publish-blocker")).toHaveTextContent("xuất gói trước khi đăng");
    expect(screen.getByTestId("dl-publish")).toBeDisabled();
  });

  it("publishes the delivery version to the chosen channel only after the confirmation", async () => {
    current = locked();
    const publish = vi.spyOn(apiClient, "publishDelivery").mockImplementation(async () => current);
    renderPage();
    await waitFor(() => expect(screen.getByTestId("dl-publish")).toBeEnabled());
    fireEvent.change(screen.getByTestId("dl-visibility"), { target: { value: "unlisted" } });
    fireEvent.click(screen.getByTestId("dl-publish"));
    expect(publish).not.toHaveBeenCalled();
    expect(screen.getByTestId("dl-publish-dialog")).toHaveTextContent("không rút lại được");
    fireEvent.click(screen.getByTestId("dl-publish-dialog-confirm"));
    await waitFor(() =>
      expect(publish).toHaveBeenCalledWith("p1", {
        output_id: "youtube",
        channel_id: "UC1",
        visibility: "unlisted",
        publish_at: undefined,
        confirm_republish: undefined,
      }),
    );
  });

  it("confirms a second publication as a new video", async () => {
    current = locked({ publications: [publication()] });
    const publish = vi.spyOn(apiClient, "publishDelivery").mockImplementation(async () => current);
    renderPage();
    await waitFor(() => expect(screen.getByTestId("dl-publish")).toBeEnabled());
    expect(screen.getByTestId("dl-publication-1")).toHaveTextContent("https://youtu.be/abc");
    expect(screen.getByTestId("dl-publish")).toHaveTextContent("Đăng thêm video mới");
    fireEvent.click(screen.getByTestId("dl-publish"));
    fireEvent.click(screen.getByTestId("dl-publish-dialog-confirm"));
    await waitFor(() => expect(publish.mock.calls[0]?.[1].confirm_republish).toBe(true));
  });

  it("shows a failed publication with its reason and offers to try again", async () => {
    current = locked({ publications: [publication({ status: "failed", youtube_video_url: "", error: "Hết hạn mức." })] });
    renderPage();
    expect(await screen.findByTestId("dl-publication-1")).toHaveTextContent("Hết hạn mức.");
    expect(screen.getByTestId("dl-publish")).toHaveTextContent("Thử đăng lại");
  });
});
