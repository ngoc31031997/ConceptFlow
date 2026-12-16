import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { cleanup, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { DeliveryStepPage } from "../../src/pages/DeliveryStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type {
  AiRun,
  DeliveryManifest,
  DeliveryPublication,
  DeliveryState,
} from "../../src/api/client";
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
      thumbnail: {
        ...NO_FILE,
        width: 0,
        height: 0,
        format: "",
        source: { kind: "frame", at_seconds: 3 },
      },
      video_description: NO_FILE,
      credits: NO_FILE,
    },
    archive: {
      edit_project: NO_FOLDER,
      audio: NO_FOLDER,
      assets: NO_FOLDER,
      script_final: NO_FILE,
      final_qc_report: NO_FILE,
    },
    release_status: { status: "ready", text: "", final_qc_version: 1, final_qc_gate: "pass" },
    platform_outputs: [{ ...NO_FILE, output_id: "youtube", platform: "youtube", selected: true }],
    metadata: {
      title: "Rơi vào hố đen",
      description: "Mô tả",
      tags: ["vũ trụ"],
      language: "vi",
      append_credits: false,
    },
    credits: { lines: [], audio_licenses: [], extra_lines: [] },
    package: null,
    files: null,
    ...over,
  };
}

/** The manifest after an export wrote every file. */
function exported(): DeliveryManifest {
  return manifest({
    final_master: {
      ...file(`${DIR}/final-video.mp4`),
      width: 1920,
      height: 1080,
      fps: 60,
      duration_seconds: 26,
    },
    captions: [{ ...file(`${DIR}/subtitles/vi.srt`), language: "vi", cue_count: 1 }],
    publishing: {
      thumbnail: {
        ...file(`${DIR}/publishing/thumbnail.png`),
        width: 1280,
        height: 720,
        format: "png",
        source: { kind: "frame", at_seconds: 3 },
      },
      video_description: file(`${DIR}/publishing/video-description.md`),
      credits: file(`${DIR}/publishing/credits.md`),
    },
    platform_outputs: [
      {
        ...file(`${DIR}/final-video.mp4`),
        output_id: "youtube",
        platform: "youtube",
        selected: true,
      },
    ],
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
    video: {
      path: "sound/v1/m1/video.mp4",
      url: "/v1/projects/p1/sound/v1/m1/video.mp4",
      duration_seconds: 26,
    },
    document: manifest(),
    captions_preview: {
      language: "vi",
      cues: [
        {
          index: 1,
          line_id: "L-01",
          start_seconds: 0,
          end_seconds: 2,
          text: "Xin chào",
          edited: false,
        },
      ],
    },
    shots: [{ shot_id: "SH-001", record_in_seconds: 0, record_out_seconds: 5 }],
    export: null,
    export_blockers: [],
    package_stale: "",
    can_export: true,
    can_lock: false,
    can_publish: true,
    publish_blocker: "",
    needs_export: true,
    locked_version: 0,
    locked_at: null,
    versions: [],
    publications: [],
    thumbnail_prompt: "",
    metadata_running: false,
    thumbnail_running: false,
    limits: {
      title_max_chars: 100,
      description_max_chars: 5000,
      tags_max_chars: 500,
      credits_max_extra_lines: 20,
    },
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
    export: {
      export_no: 1,
      status: "ready",
      error: "",
      requested_at: "2026-12-10T09:00:00Z",
      finished_at: "2026-12-10T09:30:00Z",
      files_url_base: "",
    },
    can_export: false,
    can_publish: true,
    publish_blocker: "",
    needs_export: false,
    versions: [
      {
        version: 1,
        note: "",
        locked_at: "2026-12-10T09:30:00Z",
        final_qc_version: 1,
        published_urls: [],
      },
    ],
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
  awaits_export: false,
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

/** Whether `a` comes before `b` in the page. */
function before(a: HTMLElement, b: HTMLElement): boolean {
  return (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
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
      {
        channel_id: "UC1",
        channel_title: "Kênh thử",
        is_default: true,
        has_caption_scope: true,
        app_label: "app",
      } as never,
    ]);
    vi.spyOn(apiClient, "listYoutubeApps").mockResolvedValue([]);
    vi.spyOn(apiClient, "getThumbnailInfo").mockResolvedValue({ exists: false } as never);
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
    vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
      defaultChannel: "api",
      stepChannels: {},
      effective: {},
    });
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
      can_publish: false,
      needs_export: false,
    });
    renderPage();
    expect(await screen.findByTestId("dl-run-blocker")).toHaveTextContent(
      "Chưa chạy được: QC cuối chưa chốt.",
    );
    expect(screen.queryByTestId("dl-start")).not.toBeInTheDocument();
    expect(screen.getByTestId("dl-publish-empty")).toBeInTheDocument();
    expect(screen.queryByTestId("dl-publish")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("dl-blocker-open"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/final-qc");
  });

  it("creates the first draft", async () => {
    current = screenState({ status: "empty", document: null, captions_preview: null });
    const refresh = vi
      .spyOn(apiClient, "refreshDeliveryInputs")
      .mockImplementation(async () => (current = screenState()));
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-start"));
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("dl-meta-title-input")).toHaveValue("Rơi vào hố đen");
  });

  it("shows the reason a load failed and reads again on request", async () => {
    vi.spyOn(apiClient, "getDelivery")
      .mockRejectedValueOnce(new apiClient.ApiError("hỏng"))
      .mockImplementation(async () => current);
    renderPage();
    expect(await screen.findByTestId("dl-load-error")).toHaveTextContent("hỏng");
    fireEvent.click(screen.getByTestId("dl-reload"));
    expect(await screen.findByTestId("dl-publish-card")).toBeInTheDocument();
  });

  it("shows the video beside one publish column in the order the Creator works", async () => {
    renderPage();
    expect(await screen.findByTestId("dl-video-block")).toHaveTextContent("final-qc v1");
    const card = screen.getByTestId("dl-publish-card");
    expect(card).toHaveTextContent("Đăng lên YouTube");
    const order = [
      await screen.findByTestId("youtube-channels-compact"),
      screen.getByTestId("dl-ai-bar"),
      screen.getByTestId("dl-metadata"),
      screen.getByTestId("dl-thumbnail-block"),
      screen.getByTestId("dl-captions-disclosure"),
      screen.getByTestId("dl-visibility"),
      screen.getByTestId("dl-publish"),
    ];
    for (const el of order) expect(card).toContainElement(el);
    for (let i = 1; i < order.length; i++) {
      expect(before(order[i - 1] as HTMLElement, order[i] as HTMLElement)).toBe(true);
    }
  });

  it("has no package table, version history, output choice, QC report or extra credit lines", async () => {
    current = locked({ publications: [publication()] });
    renderPage();
    await screen.findByTestId("dl-publish-card");
    for (const id of [
      "dl-section-package",
      "dl-package",
      "dl-package-summary",
      "dl-versions",
      "dl-outputs",
      "dl-output-youtube",
      "dl-export",
      "dl-qc-report",
      "dl-credits-edit",
      "dl-credits",
    ]) {
      expect(screen.queryByTestId(id)).not.toBeInTheDocument();
    }
    expect(screen.queryByText(/SHA-256/)).not.toBeInTheDocument();
  });

  it("offers the newer final QC video", async () => {
    current = screenState({ newer_final_qc: 2 });
    const refresh = vi
      .spyOn(apiClient, "refreshDeliveryInputs")
      .mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-use-newer"));
    fireEvent.click(screen.getByTestId("dl-use-newer-dialog-confirm"));
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
  });

  it("has one AI button, which opens the metadata run with what it changes", async () => {
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-ai-run"));
    expect(screen.queryByTestId("dl-ai-metadata")).not.toBeInTheDocument();
    expect(screen.queryByTestId("dl-ai-thumbnail")).not.toBeInTheDocument();
    expect(await screen.findByTestId("dl-ai-metadata-dialog")).toHaveTextContent(
      "Thay tiêu đề, mô tả và tag đang có",
    );
    expect(screen.getByTestId("dl-ai-metadata-dialog")).toHaveTextContent(
      "Chưa lưu gì cho tới khi bạn bấm",
    );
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
    const apply = vi
      .spyOn(apiClient, "applyAiRun")
      .mockResolvedValue({ run: { ...run, status: "applied" }, state: current });
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-ai-metadata-pill"));
    expect(await screen.findByTestId("dl-ai-metadata-preview")).toHaveTextContent(
      "Hố đen nuốt ánh sáng?",
    );
    fireEvent.click(screen.getByTestId("dl-ai-metadata-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalled());
  });

  it("shows the saved thumbnail prompt with a quick copy and writes it again on request", async () => {
    current = screenState({ thumbnail_prompt: "A black hole, 16:9, no text" });
    renderPage();
    expect(await screen.findByTestId("dl-thumbnail-prompt")).toHaveTextContent("A black hole");
    expect(screen.getByTestId("dl-copy-thumbnail-prompt")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("dl-thumbnail-prompt-rewrite"));
    expect(await screen.findByTestId("dl-ai-thumbnail-dialog")).toHaveTextContent(
      "Lưu prompt sinh ảnh cho video này",
    );
  });

  it("keeps the subtitles folded until the Creator opens them", async () => {
    renderPage();
    const toggle = await screen.findByTestId("dl-captions-disclosure-toggle");
    expect(toggle).toHaveTextContent("Sửa phụ đề…");
    expect(screen.queryByTestId("dl-captions")).not.toBeInTheDocument();
    fireEvent.click(toggle);
    expect(await screen.findByTestId("dl-caption-edit-L-01")).toBeInTheDocument();
  });

  it("says the music credits are appended to the description", async () => {
    current = screenState({
      document: manifest({
        metadata: {
          title: "Rơi vào hố đen",
          description: "Mô tả",
          tags: [],
          language: "vi",
          append_credits: true,
        },
        credits: { lines: ["Nhạc: Track A"], audio_licenses: [], extra_lines: [] },
      }),
    });
    renderPage();
    expect(await screen.findByTestId("dl-meta-credits-note")).toHaveTextContent(
      "Ghi công nhạc tự nối vào cuối mô tả",
    );
  });

  it("lists what keeps the video from being published above the button, with a way to fix each", async () => {
    current = screenState({
      can_export: false,
      can_publish: false,
      needs_export: false,
      publish_blocker: "còn điều chặn xuất",
      export_blockers: [
        { code: "DL-META-TITLE", fix_step: null, text: "Tiêu đề trống." },
        { code: "DL-GATE", fix_step: 20, text: "QC cuối đang mở khoá." },
      ],
    });
    renderPage();
    expect(await screen.findByTestId("dl-meta-blockers")).toHaveTextContent("Tiêu đề trống.");
    const blockers = screen.getByTestId("dl-export-blockers");
    expect(blockers).toHaveTextContent("QC cuối đang mở khoá.");
    expect(before(blockers, screen.getByTestId("dl-publish"))).toBe(true);
    expect(screen.getByTestId("dl-publish")).toBeDisabled();
    expect(screen.getByTestId("dl-blocker-content-0")).toHaveTextContent("Sửa tiêu đề, mô tả, tag");
    fireEvent.click(screen.getByTestId("dl-blocker-step-1"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/final-qc");
  });

  it("says why it cannot publish when nothing blocks the export", async () => {
    current = screenState({
      can_publish: false,
      needs_export: false,
      publish_blocker: "đang có lượt đăng chưa xong",
    });
    renderPage();
    expect(await screen.findByTestId("dl-publish-blocker")).toHaveTextContent(
      "đang có lượt đăng chưa xong",
    );
    expect(screen.getByTestId("dl-publish")).toBeDisabled();
  });

  it("selects an uploaded image as the thumbnail", async () => {
    vi.spyOn(apiClient, "uploadThumbnail").mockResolvedValue({
      thumbnail_path: "/shared/p1/thumbnail.png",
    } as never);
    const save = vi
      .spyOn(apiClient, "setDeliveryThumbnail")
      .mockImplementation(async () => current);
    URL.createObjectURL = vi.fn(() => "blob:preview");
    renderPage();
    fireEvent.click(await screen.findByTestId("dl-thumbnail-upload"));
    fireEvent.change(screen.getByTestId("thumbnail-file-input"), {
      target: { files: [new File(["x"], "t.png", { type: "image/png" })] },
    });
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "p1",
        { kind: "upload", path: "/shared/p1/thumbnail.png" },
        4,
      ),
    );
  });

  it("edits the metadata of the delivered version as the next draft", async () => {
    current = locked();
    const save = vi
      .spyOn(apiClient, "setDeliveryMetadata")
      .mockImplementation(async () => (current = screenState({ version: 2, locked_version: 1 })));
    renderPage();
    expect(await screen.findByTestId("dl-meta-description-input")).toHaveValue(
      current.document?.metadata.description,
    );
    expect(screen.queryByTestId("dl-meta-save")).not.toBeInTheDocument();
    fireEvent.change(screen.getByTestId("dl-meta-title-input"), {
      target: { value: "Tiêu đề mới" },
    });
    fireEvent.click(screen.getByTestId("dl-meta-save"));
    expect(save).not.toHaveBeenCalled();
    expect(screen.getByTestId("dl-meta-dialog")).toHaveTextContent("Tạo bản nháp v2 từ v1");
    fireEvent.click(screen.getByTestId("dl-meta-dialog-confirm"));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith("p1", expect.objectContaining({ title: "Tiêu đề mới" }), 0),
    );
  });

  it("saves the title, description and tags of a draft in place, without a dialog", async () => {
    const save = vi
      .spyOn(apiClient, "setDeliveryMetadata")
      .mockImplementation(async (_p, patch) => {
        current = screenState({
          document: manifest({
            metadata: { ...current.document!.metadata, ...patch },
          }),
        });
        return current;
      });
    renderPage();
    fireEvent.change(await screen.findByTestId("dl-meta-description-input"), {
      target: { value: "Mô tả mới" },
    });
    fireEvent.change(screen.getByTestId("dl-meta-tags-input"), {
      target: { value: "hố đen, vũ trụ" },
    });
    fireEvent.click(screen.getByTestId("dl-meta-save"));
    expect(screen.queryByTestId("dl-meta-dialog")).not.toBeInTheDocument();
    expect(screen.getByTestId("dl-meta-save")).toHaveAttribute("aria-busy", "true");
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "p1",
        expect.objectContaining({ description: "Mô tả mới", tags: ["hố đen", "vũ trụ"] }),
        expect.any(Number),
      ),
    );
    await waitFor(() => expect(screen.queryByTestId("dl-meta-save")).not.toBeInTheDocument());
    expect(screen.getByTestId("dl-meta-description-input")).toHaveValue("Mô tả mới");
  });

  it("publishes a draft after one confirmation that says the package is exported first", async () => {
    const waiting = screenState({
      can_publish: false,
      needs_export: false,
      publish_blocker: "đang có lượt đăng chưa xong",
      publications: [
        publication({
          status: "pending",
          awaits_export: true,
          youtube_video_url: "",
          finished_at: null,
        }),
      ],
    });
    const publish = vi
      .spyOn(apiClient, "publishDelivery")
      .mockImplementation(async () => (current = waiting));
    renderPage();
    await waitFor(() => expect(screen.getByTestId("dl-publish")).toBeEnabled());
    fireEvent.click(screen.getByTestId("dl-publish"));
    expect(publish).not.toHaveBeenCalled();
    const dialog = screen.getByTestId("dl-publish-dialog");
    expect(dialog).toHaveTextContent("Máy sẽ xuất gói trước rồi mới tải lên YouTube.");
    expect(dialog).toHaveTextContent("Rơi vào hố đen");
    expect(dialog).toHaveTextContent("Công khai");
    expect(await screen.findByTestId("dl-publish-channel")).toHaveTextContent("Kênh thử");
    fireEvent.click(screen.getByTestId("dl-publish-dialog-confirm"));
    await waitFor(() => expect(publish).toHaveBeenCalledTimes(1));
    expect(await screen.findByTestId("dl-publication-chip-1")).toHaveTextContent("đang xuất gói");
    expect(screen.getByTestId("dl-publish-cancel-1")).toBeInTheDocument();
    const button = screen.getByTestId("dl-publish");
    expect(button).toHaveAttribute("aria-busy", "true");
    expect(button).toHaveTextContent("Đang xuất gói…");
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
    expect(screen.queryByTestId("dl-publish-needs-export")).not.toBeInTheDocument();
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
    current = locked({
      publications: [
        publication({
          status: "failed",
          youtube_video_url: "",
          error: "Xuất gói lỗi: hết dung lượng.",
        }),
      ],
    });
    renderPage();
    expect(await screen.findByTestId("dl-publication-1")).toHaveTextContent(
      "Xuất gói lỗi: hết dung lượng.",
    );
    expect(screen.getByTestId("dl-publish")).toHaveTextContent("Thử đăng lại");
  });

  it("links the zip of the delivered package under the button", async () => {
    current = locked();
    renderPage();
    const zip = await screen.findByTestId("dl-download-zip");
    expect(zip).toHaveTextContent("Tải gói về máy (zip)");
    expect(zip.getAttribute("href")).toMatch(
      /\/v1\/projects\/p1\/delivery\/v1\/e1\/p1-delivery-v1\.zip$/,
    );
    expect(before(screen.getByTestId("dl-publish"), zip)).toBe(true);
  });

  it("offers no zip before a package is delivered", async () => {
    renderPage();
    await screen.findByTestId("dl-publish");
    expect(screen.queryByTestId("dl-download-zip")).not.toBeInTheDocument();
  });
});
