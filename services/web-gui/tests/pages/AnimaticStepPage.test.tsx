import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { AnimaticStepPage } from "../../src/pages/AnimaticStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { AnimaticInputView, AnimaticReview, AnimaticState } from "../../src/api/client";
import type { Project } from "../../src/types";

function Where() {
  const l = useLocation();
  return (
    <span data-testid="where">
      {l.pathname}
      {l.search}
    </span>
  );
}

const INPUTS: AnimaticInputView[] = [
  {
    input: "motion_spec",
    file: "motion-spec.json",
    step: 13,
    version: 2,
    latest_version: 2,
    state: "locked",
  },
  {
    input: "storyboard",
    file: "storyboard.json",
    step: 11,
    version: 3,
    latest_version: 3,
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
  {
    input: "visual_concept",
    file: "visual-concept.json",
    step: 8,
    version: 1,
    latest_version: 1,
    state: "locked",
  },
  {
    input: "voiceover_temp",
    file: "voiceover-temp.wav",
    step: 14,
    version: 0,
    latest_version: 0,
    state: "ready",
    lines_ready: 4,
    lines_total: 4,
    voice_id: "vi-VN-HoaiMyNeural",
  },
];

function withInput(name: AnimaticInputView["input"], over: Partial<AnimaticInputView>) {
  return INPUTS.map((i) => (i.input === name ? { ...i, ...over } : i));
}

function review(over: Partial<AnimaticReview> = {}): AnimaticReview {
  return {
    schema_version: "1.0",
    project_id: "p1",
    document_id: "animatic-review-v1",
    status: "in_review",
    version: 1,
    locked_at: null,
    source_versions: { motion_spec: 2, storyboard: 3, script: 4, visual_concept: 1 },
    animatic: {
      animatic_path: "animatic/animatic-v1.mp4",
      voiceover_temp_path: "animatic/voiceover-temp-v1.wav",
      duration_seconds: 26,
      target_duration_seconds: 25,
      built_at: "2026-12-05T13:58:00Z",
      build_no: 1,
      voice_id: "vi-VN-HoaiMyNeural",
      shots: [
        { shot_id: "SH-001", start_seconds: 0, end_seconds: 5 },
        { shot_id: "SH-002", start_seconds: 5, end_seconds: 12 },
        { shot_id: "SH-003", start_seconds: 12, end_seconds: 18 },
        { shot_id: "SH-004", start_seconds: 18, end_seconds: 26 },
      ],
      summary: "Mạch nội dung rõ, cần điều chỉnh nhịp đoạn so sánh hai góc nhìn.",
    },
    issues: [
      {
        issue_id: "ANI-001",
        severity: "major",
        category: "clarity",
        shot_ids: ["SH-002"],
        description: "Hai góc nhìn xuất hiện quá nhanh.",
        recommended_action: "Tăng thời gian giữ và bổ sung nhãn.",
        status: "open",
        source: "ai",
        fix_step: 13,
      },
      {
        issue_id: "ANI-003",
        severity: "minor",
        category: "audio_sync",
        shot_ids: ["SH-001"],
        description: "Chuyển động bắt đầu trước lời 0,3 s.",
        recommended_action: "Dời ACT-001 sang 0,5 s.",
        status: "resolved",
        source: "creator",
        fix_step: null,
      },
    ],
    decision: null,
    approval: null,
    ...over,
  };
}

function draftState(over: Partial<AnimaticState> = {}): AnimaticState {
  return {
    inputs: INPUTS,
    can_build: true,
    build_blocker: "",
    build: null,
    status: "draft",
    version: 1,
    revision: 1,
    document: review(),
    checks: [],
    error_count: 0,
    warning_count: 0,
    blockers: [],
    can_lock: false,
    can_continue: false,
    review_running: false,
    locked_version: 0,
    locked_at: null,
    versions: [],
    model: "",
    default_model: "m1",
    models: [],
    ...over,
  };
}

let animatic: AnimaticState;

beforeEach(() => {
  animatic = draftState();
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
  vi.spyOn(apiClient, "getAnimaticReview").mockImplementation(async () => animatic);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
    defaultChannel: "api",
    stepChannels: {},
    effective: { visual_animatic: "api" },
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/animatic"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/animatic" element={<AnimaticStepPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

describe("AnimaticStepPage", () => {
  it("is step 14 with the Input block above the Animatic block", async () => {
    renderPage();
    const inputs = await screen.findByTestId("an-section-inputs");
    const player = screen.getByTestId("an-section-animatic");
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Bước 14/21");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Animatic & duyệt tiền kỳ");
    expect(screen.getByTestId("step-role")).toHaveTextContent("animatic-review.json");
    expect(inputs.compareDocumentPosition(player) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Bản nháp v1");
  });

  it("starts the step from a clear action when there is no draft yet", async () => {
    animatic = draftState({
      status: "empty",
      version: 0,
      revision: 0,
      document: null,
      can_build: false,
      build_blocker: "animatic-review chưa có bản nháp",
    });
    const refresh = vi
      .spyOn(apiClient, "refreshAnimaticInputs")
      .mockImplementation(
        async () => (animatic = draftState({ document: review({ animatic: null, issues: [] }) })),
      );
    renderPage();
    const start = await screen.findByTestId("an-start");
    expect(start).toHaveTextContent("Tạo bản nháp từ input");
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa có bản nháp");
    // The Animatic block waits for the draft.
    expect(screen.getByTestId("an-section-animatic-note")).toHaveTextContent(
      "Tạo bản nháp từ input trước.",
    );
    expect(screen.queryByTestId("an-build")).not.toBeInTheDocument();

    fireEvent.click(start);
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("an-no-animatic")).toHaveTextContent("Chưa có animatic");
    expect(screen.queryByTestId("an-start")).not.toBeInTheDocument();
  });

  it("shows why it cannot start when the motion-spec is missing and opens step 13", async () => {
    animatic = draftState({
      status: "empty",
      document: null,
      can_build: false,
      build_blocker: "Chưa chạy được: motion-spec.json chưa chốt ở bước 13.",
      inputs: withInput("motion_spec", { version: 0, latest_version: 0, state: "missing" }).map(
        (i) =>
          i.input === "voiceover_temp"
            ? { ...i, state: "missing" as const, lines_ready: 0, lines_total: 0 }
            : i,
      ),
    });
    renderPage();
    const notice = await screen.findByTestId("an-inputs-missing");
    expect(notice).toHaveTextContent("Chưa chạy được: motion-spec.json chưa chốt ở bước 13.");
    expect(screen.getByTestId("an-section-inputs-toggle")).toHaveTextContent("Thu gọn");
    expect(
      within(screen.getByTestId("an-input-motion_spec")).getByText("chưa chốt"),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("an-input-voiceover_temp")).not.toBeInTheDocument();
    expect(screen.queryByTestId("an-start")).not.toBeInTheDocument();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa chạy được");

    fireEvent.click(screen.getByTestId("an-input-open-motion_spec"));
    await waitFor(() =>
      expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/motion"),
    );
  });

  it("offers the newer motion-spec with its impact and sends a newer storyboard to step 13", async () => {
    animatic = draftState({
      can_build: false,
      build_blocker: "input của animatic đã có bản chốt mới hơn; bấm “Dùng bản mới” trước",
      inputs: withInput("motion_spec", { latest_version: 3, state: "stale" }).map((i) =>
        i.input === "storyboard" ? { ...i, latest_version: 4, state: "stale" as const } : i,
      ),
    });
    const refresh = vi
      .spyOn(apiClient, "refreshAnimaticInputs")
      .mockImplementation(async () => (animatic = draftState()));
    renderPage();
    expect(await screen.findByTestId("an-inputs-stale")).toHaveTextContent(
      "motion-spec.json đã chốt bản mới",
    );
    expect(screen.getByTestId("an-inputs-upstream")).toHaveTextContent(
      "Chốt lại motion-spec ở bước 13",
    );
    expect(screen.getByTestId("an-input-storyboard")).toHaveTextContent("có v4");
    expect(screen.queryByTestId("an-input-use-storyboard")).not.toBeInTheDocument();
    expect(screen.getByTestId("an-input-open-storyboard")).toHaveTextContent("Mở bước 13");

    fireEvent.click(screen.getByTestId("an-input-use-motion_spec"));
    const dialog = await screen.findByTestId("an-use-new-dialog");
    expect(dialog).toHaveTextContent("motion-spec.json: v2 → v3");
    expect(within(dialog).getByTestId("an-use-new-impact")).toHaveTextContent(
      "Animatic animatic-v1.mp4 dựng từ bản cũ: cần dựng lại.",
    );
    expect(refresh).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByTestId("an-use-new-dialog-confirm"));
    await waitFor(() => expect(refresh).toHaveBeenCalledWith("p1"));
    await waitFor(() => expect(screen.queryByTestId("an-inputs-stale")).not.toBeInTheDocument());
  });

  it("shows a build in progress and keeps the build button busy", async () => {
    animatic = draftState({
      document: review({ animatic: null }),
      can_build: false,
      build_blocker: "animatic đang dựng; chờ bản dựng này xong",
      build: {
        build_no: 2,
        status: "running",
        error: "",
        requested_at: "2026-12-05T14:00:00Z",
        finished_at: null,
      },
    });
    renderPage();
    expect(await screen.findByTestId("an-build-running")).toHaveTextContent("Đang dựng bản #2");
    expect(screen.getByTestId("an-build")).toBeDisabled();
    expect(screen.getByTestId("an-build")).toHaveTextContent("Đang dựng…");
    expect(screen.getByTestId("an-build-chip")).toHaveTextContent("Đang dựng · bản #2");
    expect(screen.queryByTestId("an-build-blocker")).not.toBeInTheDocument();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Đang dựng animatic");
  });

  it("says why a build failed and starts a new one", async () => {
    animatic = draftState({
      document: review({ animatic: null }),
      build: {
        build_no: 2,
        status: "failed",
        error: "SH-003 thiếu khung storyboard",
        requested_at: "2026-12-05T14:00:00Z",
        finished_at: "2026-12-05T14:01:00Z",
      },
    });
    const build = vi.spyOn(apiClient, "buildAnimatic").mockImplementation(async () =>
      draftState({
        document: review({ animatic: null }),
        can_build: false,
        build_blocker: "animatic đang dựng; chờ bản dựng này xong",
        build: {
          build_no: 3,
          status: "pending",
          error: "",
          requested_at: "2026-12-05T14:02:00Z",
          finished_at: null,
        },
      }),
    );
    renderPage();
    expect(await screen.findByTestId("an-build-failed")).toHaveTextContent(
      "Bản dựng #2 hỏng: SH-003 thiếu khung storyboard",
    );
    fireEvent.click(screen.getByTestId("an-build"));
    await waitFor(() => expect(build).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("an-build-running")).toHaveTextContent("Đang dựng bản #3");
  });

  it("disables the build with the server's reason when it cannot run", async () => {
    animatic = draftState({
      document: review({ animatic: null }),
      can_build: false,
      build_blocker: "Giọng tạm chưa đủ: b1.2 chưa có file giọng.",
      inputs: withInput("voiceover_temp", { state: "missing", lines_ready: 3 }),
    });
    const read = vi.spyOn(apiClient, "readAnimaticVoice").mockImplementation(async () => animatic);
    renderPage();
    expect(await screen.findByTestId("an-build-blocker")).toHaveTextContent(
      "Giọng tạm chưa đủ: b1.2",
    );
    expect(screen.getByTestId("an-build")).toBeDisabled();
    expect(screen.getByTestId("an-voice-chip")).toHaveTextContent("thiếu 1 câu");
    expect(screen.getByTestId("an-voice-missing")).toHaveTextContent("Giọng đọc thiếu 1 câu");
    fireEvent.click(screen.getByTestId("an-voice-read-missing"));
    await waitFor(() => expect(read).toHaveBeenCalledWith("p1", false));
  });

  it("plays the animatic, marks shots with open issues and seeks to a shot on click", async () => {
    renderPage();
    const video = (await screen.findByTestId("an-video")) as HTMLVideoElement;
    expect(video.getAttribute("src")).toContain("/v1/projects/p1/animatic/animatic-v1.mp4");
    expect(video).toHaveAttribute("controls");
    expect(screen.getByTestId("an-chip-animatic")).toHaveTextContent("animatic-v1.mp4 · 26 s");
    expect(screen.getByTestId("an-info-duration")).toHaveTextContent("26 s · mục tiêu 25 s");
    expect(screen.getByTestId("an-info")).toHaveTextContent("animatic/animatic-v1.mp4");
    expect(screen.getByTestId("an-info-summary")).toHaveTextContent("Mạch nội dung rõ");

    expect(screen.getByTestId("an-strip-SH-002")).toHaveAttribute("data-mark", "issue");
    expect(screen.getByTestId("an-strip-SH-001")).toHaveAttribute("data-mark", "resolved");
    expect(screen.getByTestId("an-strip-SH-003")).toHaveAttribute("data-mark", "none");
    expect(screen.getByTestId("an-strip-SH-004").style.flex).toMatch(/^8 1 0/);
    expect(screen.getByTestId("an-strip-SH-002").style.flex).toMatch(/^7 1 0/);

    expect(screen.getByTestId("an-strip-SH-002")).toHaveAccessibleName(
      "SH-002 · 5 s–12 s · có vấn đề đang mở",
    );
    expect(screen.getByTestId("an-strip-now")).toHaveTextContent("Đang xem SH-001 · 0 s–5 s");

    fireEvent.click(screen.getByTestId("an-strip-SH-002"));
    expect(video.currentTime).toBe(5);
    expect(screen.getByTestId("an-strip-SH-002")).toHaveAttribute("aria-current", "true");
    expect(screen.getByTestId("an-strip-now")).toHaveTextContent(
      "Đang xem SH-002 · 5 s–12 s · có vấn đề đang mở",
    );

    // Every input is fine, so the Input block starts folded.
    expect(screen.getByTestId("an-section-inputs-toggle")).toHaveTextContent("Mở");
    expect(screen.getByTestId("an-chip-inputs")).toHaveTextContent("4/4 đã chốt");
    expect(screen.getByTestId("an-voice-chip")).toHaveTextContent("đủ 4/4 câu");
  });

  it("asks before reading the temporary voice again and says the animatic must be rebuilt", async () => {
    const read = vi
      .spyOn(apiClient, "readAnimaticVoice")
      .mockImplementation(async () =>
        draftState({ inputs: withInput("voiceover_temp", { state: "reading", lines_ready: 0 }) }),
      );
    renderPage();
    fireEvent.click(await screen.findByTestId("an-voice-regenerate"));
    const dialog = await screen.findByTestId("an-voice-dialog");
    expect(dialog).toHaveTextContent("Tạo lại giọng đọc?");
    expect(within(dialog).getByTestId("an-voice-impact")).toHaveTextContent(
      "Animatic cần dựng lại với giọng mới.",
    );
    expect(within(dialog).getByTestId("an-voice-impact")).toHaveTextContent(
      "Đọc lại cả 4 câu bằng giọng vi-VN-HoaiMyNeural.",
    );

    fireEvent.click(within(dialog).getByTestId("an-voice-dialog-cancel"));
    await waitFor(() => expect(screen.queryByTestId("an-voice-dialog")).not.toBeInTheDocument());
    expect(read).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("an-voice-regenerate"));
    fireEvent.click(
      within(await screen.findByTestId("an-voice-dialog")).getByTestId("an-voice-dialog-confirm"),
    );
    await waitFor(() => expect(read).toHaveBeenCalledWith("p1", true));
    expect(await screen.findByTestId("an-voice-reading")).toHaveTextContent(
      "Đang tạo giọng đọc 0/4 câu",
    );
    expect(screen.getByTestId("an-voice-regenerate")).toBeDisabled();
  });

  it("shows the locked animatic read-only with both blocks folded", async () => {
    animatic = draftState({
      status: "locked",
      locked_version: 1,
      can_build: false,
      build_blocker: "animatic-review đang ở bản chốt; mở khoá để sửa",
      document: review({ status: "locked", decision: "approve" }),
      can_continue: true,
    });
    renderPage();
    expect(await screen.findByTestId("step-strip")).toHaveTextContent("Đã chốt v1");
    expect(screen.getByTestId("an-section-animatic-toggle")).toHaveTextContent("Mở");
    expect(screen.getByTestId("an-section-inputs-toggle")).toHaveTextContent("Mở");
    fireEvent.click(screen.getByTestId("an-section-animatic-toggle"));
    expect(await screen.findByTestId("an-build")).toBeDisabled();
    expect(screen.getByTestId("an-video")).toBeInTheDocument();
    expect(screen.getByTestId("an-voice-regenerate")).toBeDisabled();
    expect(screen.getByTestId("an-next-step")).not.toBeDisabled();
  });
});

const REVIEW_PATH = "/v1/projects/p1/animatic-review/review";

const PREVIEW: apiClient.AnimaticReviewPreview = {
  summary: "Mạch rõ; đoạn đường chân trời cần nhãn.",
  revision: 1,
  build_no: 1,
  issues: [
    {
      severity: "major",
      category: "clarity",
      shot_ids: ["SH-003"],
      description: "Đường chân trời không có nhãn, người xem khó hiểu.",
      recommended_action: "Thêm nhãn 1,5 s.",
      fix_step: 11,
      unknown_shots: [],
    },
    {
      severity: "minor",
      category: "pacing",
      shot_ids: ["SH-001"],
      description: "Chuyển động hơi chậm so với lời mở đầu.",
      recommended_action: "Rút còn 4 s.",
      fix_step: 13,
      unknown_shots: [],
    },
    {
      severity: "minor",
      category: "missing_visual",
      shot_ids: ["SH-009"],
      description: "Thiếu hình cho câu b3.2.",
      recommended_action: "Thêm shot minh hoạ.",
      fix_step: null,
      unknown_shots: ["SH-009"],
    },
  ],
};

function readyRun(over: Partial<apiClient.AiRun> = {}): apiClient.AiRun {
  return {
    id: "run-1",
    project_id: "p1",
    label: "AI rà animatic",
    channel: "api",
    status: "ready",
    method: "POST",
    path: REVIEW_PATH,
    body: "{}",
    prompt: "prompt",
    reply: JSON.stringify({ summary: PREVIEW.summary, issues: [] }),
    preview: PREVIEW,
    error: "",
    error_detail: null,
    created_at: "",
    updated_at: "",
    ...over,
  };
}

describe("AnimaticStepPage issues block", () => {
  it("lists the issues with Vietnamese labels after the Animatic block and counts the open ones", async () => {
    renderPage();
    const block = await screen.findByTestId("an-section-issues");
    const player = screen.getByTestId("an-section-animatic");
    expect(player.compareDocumentPosition(block) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByTestId("an-chip-issues")).toHaveTextContent("1 mở");
    const first = screen.getByTestId("an-issue-ANI-001");
    expect(first).toHaveTextContent("nặng");
    expect(first).toHaveTextContent("dễ hiểu");
    expect(first).toHaveTextContent("SH-002");
    expect(screen.getByTestId("an-issue-ANI-001-status")).toHaveTextContent("mở");
    expect(screen.getByTestId("an-issue-ANI-003")).toHaveTextContent("khớp lời");
    expect(screen.getByTestId("an-issue-ANI-003-status")).toHaveTextContent("đã xử lý");
    expect(screen.queryByTestId("an-issue-ANI-003-open-step")).not.toBeInTheDocument();
  });

  it("adds an issue through the form, which needs a shot, a description and an action", async () => {
    const add = vi.spyOn(apiClient, "addAnimaticIssue").mockImplementation(async () => animatic);
    renderPage();
    fireEvent.click(await screen.findByTestId("an-issue-add"));
    const dialog = await screen.findByTestId("an-issue-dialog");
    expect(dialog).toHaveTextContent("Thêm vấn đề");
    expect(within(dialog).queryByTestId("an-issue-status")).not.toBeInTheDocument();
    expect(within(dialog).getByTestId("an-issue-dialog-confirm")).toBeDisabled();

    fireEvent.change(within(dialog).getByTestId("an-issue-severity"), {
      target: { value: "minor" },
    });
    fireEvent.change(within(dialog).getByTestId("an-issue-category"), {
      target: { value: "transition" },
    });
    fireEvent.change(within(dialog).getByTestId("an-issue-fix-step"), {
      target: { value: "13" },
    });
    fireEvent.click(within(dialog).getByTestId("an-issue-shot-SH-004"));
    fireEvent.click(within(dialog).getByTestId("an-issue-shot-SH-002"));
    fireEvent.change(within(dialog).getByTestId("an-issue-description"), {
      target: { value: " Cắt cứng giữa hai shot. " },
    });
    fireEvent.change(within(dialog).getByTestId("an-issue-action"), {
      target: { value: "Đổi sang fade 0,5 s." },
    });
    fireEvent.click(within(dialog).getByTestId("an-issue-dialog-confirm"));

    await waitFor(() =>
      expect(add).toHaveBeenCalledWith("p1", {
        severity: "minor",
        category: "transition",
        shot_ids: ["SH-002", "SH-004"],
        description: "Cắt cứng giữa hai shot.",
        recommended_action: "Đổi sang fade 0,5 s.",
        fix_step: 13,
      }),
    );
    await waitFor(() => expect(screen.queryByTestId("an-issue-dialog")).not.toBeInTheDocument());
  });

  it("edits an issue's status and keeps the dialog open with the server's reason on a refusal", async () => {
    const update = vi
      .spyOn(apiClient, "updateAnimaticIssue")
      .mockRejectedValueOnce(new apiClient.ApiError("Bản nháp vừa đổi", "draft_changed"))
      .mockImplementation(async () => animatic);
    renderPage();
    fireEvent.click(await screen.findByTestId("an-issue-ANI-001-edit"));
    const dialog = await screen.findByTestId("an-issue-dialog");
    expect(dialog).toHaveTextContent("Sửa vấn đề ANI-001");
    expect(within(dialog).getByTestId("an-issue-description")).toHaveValue(
      "Hai góc nhìn xuất hiện quá nhanh.",
    );
    fireEvent.change(within(dialog).getByTestId("an-issue-status"), {
      target: { value: "resolved" },
    });
    fireEvent.click(within(dialog).getByTestId("an-issue-dialog-confirm"));
    expect(await within(dialog).findByTestId("an-issue-dialog-error")).toHaveTextContent(
      "Bản nháp vừa đổi",
    );
    fireEvent.click(within(dialog).getByTestId("an-issue-dialog-confirm"));
    await waitFor(() => expect(update).toHaveBeenCalledTimes(2));
    expect(update).toHaveBeenLastCalledWith("p1", "ANI-001", {
      severity: "major",
      category: "clarity",
      shot_ids: ["SH-002"],
      description: "Hai góc nhìn xuất hiện quá nhanh.",
      recommended_action: "Tăng thời gian giữ và bổ sung nhãn.",
      fix_step: 13,
      status: "resolved",
    });
    await waitFor(() => expect(screen.queryByTestId("an-issue-dialog")).not.toBeInTheDocument());
  });

  it("deletes an issue only after the confirmation", async () => {
    const del = vi.spyOn(apiClient, "deleteAnimaticIssue").mockImplementation(
      async () =>
        (animatic = draftState({
          document: review({
            issues: (review().issues ?? []).filter((i) => i.issue_id !== "ANI-003"),
          }),
        })),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("an-issue-ANI-003-delete"));
    const dialog = await screen.findByTestId("an-issue-delete-dialog");
    expect(dialog).toHaveTextContent("Xoá vấn đề ANI-003?");
    expect(dialog).toHaveTextContent("không khôi phục được");
    fireEvent.click(within(dialog).getByTestId("an-issue-delete-cancel"));
    await waitFor(() =>
      expect(screen.queryByTestId("an-issue-delete-dialog")).not.toBeInTheDocument(),
    );
    expect(del).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("an-issue-ANI-003-delete"));
    fireEvent.click(
      within(await screen.findByTestId("an-issue-delete-dialog")).getByTestId(
        "an-issue-delete-confirm",
      ),
    );
    await waitFor(() => expect(del).toHaveBeenCalledWith("p1", "ANI-003"));
    await waitFor(() => expect(screen.queryByTestId("an-issue-ANI-003")).not.toBeInTheDocument());
  });

  it("opens the step an issue is fixed in", async () => {
    renderPage();
    const open = await screen.findByTestId("an-issue-ANI-001-open-step");
    expect(open).toHaveTextContent("Mở bước 13 ở SH-002");
    fireEvent.click(open);
    expect(await screen.findByTestId("where")).toHaveTextContent("/projects/p1/motion");
  });

  it("edits the animatic summary", async () => {
    const save = vi
      .spyOn(apiClient, "saveAnimaticSummary")
      .mockImplementation(async () => animatic);
    renderPage();
    expect(await screen.findByTestId("an-summary-text")).toHaveTextContent(
      "Mạch nội dung rõ, cần điều chỉnh nhịp",
    );
    fireEvent.click(screen.getByTestId("an-summary-edit"));
    const dialog = await screen.findByTestId("an-summary-dialog");
    fireEvent.change(within(dialog).getByTestId("an-summary-input"), {
      target: { value: "Mạch rõ." },
    });
    fireEvent.click(within(dialog).getByTestId("an-summary-dialog-confirm"));
    await waitFor(() => expect(save).toHaveBeenCalledWith("p1", "Mạch rõ."));
  });

  it("does not let the AI review a stale animatic and says why", async () => {
    animatic = draftState({
      checks: [
        {
          code: "AR-STALE",
          level: "error",
          issue_id: "",
          shot_id: "",
          text: "Animatic dựng từ motion-spec v1, đang có v2.",
        },
      ],
      error_count: 1,
    });
    renderPage();
    expect(await screen.findByTestId("an-review")).toBeDisabled();
    expect(screen.getByTestId("an-review-blocker")).toHaveTextContent("dựng lại animatic");
  });

  it("does not let the AI review without an animatic", async () => {
    animatic = draftState({ document: review({ animatic: null }) });
    renderPage();
    expect(await screen.findByTestId("an-review")).toBeDisabled();
    expect(screen.getByTestId("an-review-blocker")).toHaveTextContent("Chưa có animatic");
  });

  it("runs the AI review through an AI run of the review request", async () => {
    const start = vi
      .spyOn(apiClient, "startAiRun")
      .mockResolvedValue(readyRun({ status: "running", preview: null, reply: "" }));
    renderPage();
    fireEvent.click(await screen.findByTestId("an-review"));
    const dialog = await screen.findByTestId("an-review-dialog");
    fireEvent.change(within(dialog).getByTestId("an-review-dialog-note"), {
      target: { value: "chú ý nhịp" },
    });
    fireEvent.click(within(dialog).getByTestId("an-review-dialog-run"));
    await waitFor(() => expect(start).toHaveBeenCalled());
    const [service, pid, run] = start.mock.calls[0];
    expect(service).toBe("visual");
    expect(pid).toBe("p1");
    expect(run.request.path).toBe(REVIEW_PATH);
    expect(JSON.parse(run.request.body ?? "")).toEqual({ note: "chú ý nhịp" });
    expect(run.channel).toBe("api");
  });

  it("applies only the chosen proposals: the reply is read again with them before the apply", async () => {
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([readyRun()]);
    const reply = vi
      .spyOn(apiClient, "replyAiRun")
      .mockImplementation(async (_s, _p, _id, raw) => readyRun({ reply: raw }));
    const apply = vi
      .spyOn(apiClient, "applyAiRun")
      .mockResolvedValue({ run: readyRun({ status: "applied" }), state: animatic });
    renderPage();
    fireEvent.click(await screen.findByTestId("an-review-pill"));
    const dialog = await screen.findByTestId("an-review-dialog");
    const preview = await within(dialog).findByTestId("an-review-preview");
    // A proposal naming a shot the motion-spec does not have is flagged and left out by default.
    expect(within(preview).getByTestId("an-review-item-0-check")).toBeChecked();
    expect(within(preview).getByTestId("an-review-item-1-check")).toBeChecked();
    expect(within(preview).getByTestId("an-review-item-2-check")).not.toBeChecked();
    expect(within(preview).getByTestId("an-review-item-2-unknown")).toHaveTextContent(
      "shot không có: SH-009",
    );
    expect(within(preview).getByTestId("an-review-summary-check")).toBeChecked();

    fireEvent.click(within(preview).getByTestId("an-review-item-1-check"));
    fireEvent.click(within(preview).getByTestId("an-review-summary-check"));
    fireEvent.click(within(dialog).getByTestId("an-review-dialog-apply"));

    await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "run-1"));
    expect(reply).toHaveBeenCalledTimes(1);
    const [service, pid, rid, raw] = reply.mock.calls[0];
    expect([service, pid, rid]).toEqual(["visual", "p1", "run-1"]);
    expect(JSON.parse(raw)).toEqual({
      summary: "Mạch nội dung rõ, cần điều chỉnh nhịp đoạn so sánh hai góc nhìn.",
      issues: [
        {
          severity: "major",
          category: "clarity",
          shot_ids: ["SH-003"],
          description: "Đường chân trời không có nhãn, người xem khó hiểu.",
          recommended_action: "Thêm nhãn 1,5 s.",
          fix_step: 11,
        },
      ],
    });
    expect(reply.mock.invocationCallOrder[0]).toBeLessThan(apply.mock.invocationCallOrder[0]);
  });

  it("keeps the new summary when the animatic has none and applies a full choice as it is", async () => {
    const built = review().animatic;
    animatic = draftState({
      document: review({ animatic: built ? { ...built, summary: "" } : null }),
    });
    const all: apiClient.AnimaticReviewPreview = { ...PREVIEW, issues: PREVIEW.issues.slice(0, 2) };
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([readyRun({ preview: all })]);
    const reply = vi.spyOn(apiClient, "replyAiRun");
    const apply = vi
      .spyOn(apiClient, "applyAiRun")
      .mockResolvedValue({ run: readyRun({ status: "applied" }), state: animatic });
    renderPage();
    fireEvent.click(await screen.findByTestId("an-review-pill"));
    const preview = await screen.findByTestId("an-review-preview");
    const summary = within(preview).getByTestId("an-review-summary-check");
    expect(summary).toBeChecked();
    expect(summary).toBeDisabled();
    expect(within(preview).getByTestId("an-review-summary-forced")).toHaveTextContent(
      "chưa có tóm tắt",
    );
    fireEvent.click(screen.getByTestId("an-review-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalledWith("visual", "p1", "run-1"));
    expect(reply).not.toHaveBeenCalled();
  });

  it("stops the apply when the chosen reply cannot be read", async () => {
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([readyRun()]);
    vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(
      readyRun({ status: "unreadable", error: "Câu trả lời thiếu summary.", preview: null }),
    );
    const apply = vi.spyOn(apiClient, "applyAiRun");
    renderPage();
    fireEvent.click(await screen.findByTestId("an-review-pill"));
    fireEvent.click(
      within(await screen.findByTestId("an-review-preview")).getByTestId("an-review-item-0-check"),
    );
    fireEvent.click(screen.getByTestId("an-review-dialog-apply"));
    expect(await screen.findByTestId("an-review-dialog-error")).toHaveTextContent(
      "Câu trả lời thiếu summary.",
    );
    expect(apply).not.toHaveBeenCalled();
  });
});

/** Every step before step 14 is done, so the step menu reads the animatic review's gate. */
function passEarlierSteps() {
  const locked = { locked_version: 1 } as never;
  vi.spyOn(apiClient, "getResearch").mockResolvedValue({ gate: { resolved: true } } as never);
  vi.spyOn(apiClient, "getStory").mockResolvedValue({ status: "approved" } as never);
  vi.spyOn(apiClient, "getBeats").mockResolvedValue({ status: "approved" } as never);
  vi.spyOn(apiClient, "getScript").mockResolvedValue({ status: "approved" } as never);
  vi.spyOn(apiClient, "getScriptLock").mockResolvedValue({ lockedVersion: 1 } as never);
  vi.spyOn(apiClient, "getVisualConcept").mockResolvedValue(locked);
  vi.spyOn(apiClient, "getVisualPlan").mockResolvedValue(locked);
  vi.spyOn(apiClient, "getVisualSequence").mockResolvedValue(locked);
  vi.spyOn(apiClient, "getStoryboard").mockResolvedValue(locked);
  vi.spyOn(apiClient, "getAssetManifest").mockResolvedValue(locked);
  vi.spyOn(apiClient, "getMotionSpec").mockResolvedValue(locked);
}

const OPEN_MAJOR: apiClient.AnimaticCheck = {
  code: "AR-OPEN-MAJOR",
  level: "error",
  issue_id: "ANI-001",
  shot_id: "",
  text: "ANI-001 (major) còn mở: không duyệt được, chỉ chọn “Cần sửa”.",
};

const DURATION: apiClient.AnimaticCheck = {
  code: "AR-DURATION",
  level: "warning",
  issue_id: "",
  shot_id: "",
  text: "Animatic 26 s, mục tiêu 25 s (lệch 4 %).",
};

const NO_DECISION: apiClient.AnimaticCheck = {
  code: "AR-DECISION",
  level: "error",
  issue_id: "",
  shot_id: "",
  text: "Chọn “Duyệt tiền kỳ” hoặc “Cần sửa” trước khi chốt.",
};

const VOICE_OVERLAP: apiClient.AnimaticCheck = {
  code: "AR-VOICE-OVERLAP",
  level: "warning",
  issue_id: "",
  shot_id: "SH-003",
  text: "SH-003 · b1.3 bắt đầu 12 s, b1.2 còn đọc tới 12,4 s.",
};

const STALE: apiClient.AnimaticCheck = {
  code: "AR-STALE",
  level: "error",
  issue_id: "",
  shot_id: "",
  text: "Animatic đã cũ so với input đang dùng.",
};

function lockedState(decision: apiClient.AnimaticDecision): AnimaticState {
  return draftState({
    status: "locked",
    locked_version: 2,
    version: 2,
    locked_at: "2026-12-05T14:20:00Z",
    can_build: false,
    build_blocker: "animatic-review đang ở bản chốt; mở khoá để sửa",
    document: review({
      status: "locked",
      version: 2,
      decision,
      approval: { approved_by: "creator", approved_at: "2026-12-05T14:20:00Z", note: "" },
    }),
    can_continue: decision === "approve",
    versions: [{ version: 2, note: "", locked_at: "2026-12-05T14:20:00Z", decision }],
  });
}

describe("AnimaticStepPage checks and lock", () => {
  it("opens the checks block by itself when a check fails and counts errors and warnings", async () => {
    animatic = draftState({ checks: [OPEN_MAJOR, DURATION], error_count: 1, warning_count: 1 });
    renderPage();
    const block = await screen.findByTestId("an-section-checks");
    expect(
      screen.getByTestId("an-section-issues").compareDocumentPosition(block) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(screen.getByTestId("an-section-checks-toggle")).toHaveTextContent("Thu gọn");
    expect(screen.getByTestId("an-chip-checks")).toHaveTextContent("1 lỗi · 1 cảnh báo");
    const rows = within(block);
    expect(rows.getByTestId("an-check-0")).toHaveTextContent("Lỗi");
    expect(rows.getByTestId("an-check-0")).toHaveTextContent(
      "AR-OPEN-MAJOR · ANI-001 (major) còn mở",
    );
    expect(rows.getByTestId("an-check-1")).toHaveTextContent("Cảnh báo");
    expect(rows.getByTestId("an-check-1")).toHaveTextContent("AR-DURATION");
  });

  it("sets the decision from the missing-decision error itself", async () => {
    animatic = draftState({ checks: [NO_DECISION], error_count: 1 });
    const decide = vi
      .spyOn(apiClient, "setAnimaticDecision")
      .mockImplementation(
        async (_id, decision) => (animatic = draftState({ document: review({ decision }) })),
      );
    renderPage();
    const row = within(await screen.findByTestId("an-check-0"));
    expect(row.getByTestId("an-check-0-action-0")).toHaveTextContent("Duyệt tiền kỳ");
    fireEvent.click(row.getByTestId("an-check-0-action-1"));
    await waitFor(() => expect(decide).toHaveBeenCalledWith("p1", "revise"));
    expect(await screen.findByTestId("an-checks-clear")).toBeInTheDocument();
    expect(screen.getByTestId("an-decision-revise")).toBeChecked();
  });

  it("plays a voice warning's shot and opens it in step 13", async () => {
    animatic = draftState({ checks: [VOICE_OVERLAP], warning_count: 1 });
    renderPage();
    const video = (await screen.findByTestId("an-video")) as HTMLVideoElement;
    const row = within(screen.getByTestId("an-check-0"));
    fireEvent.click(row.getByText("Xem SH-003"));
    await waitFor(() => expect(video.currentTime).toBe(12));
    expect(screen.getByTestId("an-strip-SH-003")).toHaveAttribute("aria-current", "true");

    fireEvent.click(row.getByText("Sửa ở bước 13"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/motion?shot=SH-003");
  });

  it("builds the animatic again from a stale-animatic error", async () => {
    animatic = draftState({ checks: [STALE], error_count: 1 });
    const build = vi.spyOn(apiClient, "buildAnimatic").mockResolvedValue(draftState());
    renderPage();
    const row = within(await screen.findByTestId("an-check-0"));
    fireEvent.click(row.getByText("Dựng animatic"));
    await waitFor(() => expect(build).toHaveBeenCalledWith("p1"));
  });

  it("points an open-major error at its issue and offers “Cần sửa”", async () => {
    animatic = draftState({ checks: [OPEN_MAJOR], error_count: 1 });
    renderPage();
    const row = within(await screen.findByTestId("an-check-0"));
    expect(row.getByText("Xem ANI-001")).toBeEnabled();
    expect(row.getByText("Cần sửa")).toBeEnabled();
    expect(screen.getByTestId("an-issue-ANI-001")).toHaveAttribute("id", "an-issue-row-ANI-001");
  });

  it("folds the checks block when nothing is found", async () => {
    renderPage();
    await screen.findByTestId("an-section-checks");
    expect(screen.getByTestId("an-chip-checks")).toHaveTextContent("Không có lỗi");
    expect(screen.getByTestId("an-section-checks-toggle")).toHaveTextContent("Mở");
  });

  it("sends the chosen decision and shows the open-major check beside the gate", async () => {
    const decide = vi.spyOn(apiClient, "setAnimaticDecision").mockImplementation(
      async (_id, decision) =>
        (animatic = draftState({
          document: review({ decision }),
          checks: decision === "approve" ? [OPEN_MAJOR] : [],
          error_count: decision === "approve" ? 1 : 0,
        })),
    );
    renderPage();
    const approve = await screen.findByTestId("an-decision-approve");
    expect(approve).not.toBeChecked();
    expect(screen.getByTestId("an-section-lock")).toHaveTextContent(
      "chỉ khi duyệt thì bước 15 mới mở",
    );
    fireEvent.click(approve);
    await waitFor(() => expect(decide).toHaveBeenCalledWith("p1", "approve"));
    expect(await screen.findByTestId("an-decision-checks")).toHaveTextContent("AR-OPEN-MAJOR");
    expect(screen.getByTestId("an-decision-approve")).toBeChecked();

    fireEvent.click(screen.getByTestId("an-decision-revise"));
    await waitFor(() => expect(decide).toHaveBeenCalledWith("p1", "revise"));
    await waitFor(() => expect(screen.getByTestId("an-decision-revise")).toBeChecked());
    expect(screen.queryByTestId("an-decision-checks")).not.toBeInTheDocument();
  });

  it("keeps the lock disabled and lists why while the server says it cannot lock", async () => {
    animatic = draftState({
      blockers: ["Chọn “Duyệt tiền kỳ” hoặc “Cần sửa” trước khi chốt."],
      can_lock: false,
    });
    renderPage();
    expect(await screen.findByTestId("an-lock")).toBeDisabled();
    expect(screen.getByTestId("an-lock")).toHaveTextContent("Chốt animatic-review v1");
    expect(screen.getByTestId("an-blockers")).toHaveTextContent(
      "Chọn “Duyệt tiền kỳ” hoặc “Cần sửa”",
    );
    expect(screen.getByTestId("an-download")).toHaveTextContent(
      "Tải animatic-review.json (bản nháp)",
    );
    expect(screen.getByTestId("an-download")).toHaveAttribute(
      "href",
      expect.stringContaining("/v1/projects/p1/documents/animatic-review.json?draft=true"),
    );
  });

  it("locks after a confirmation that shows the impact, with the optional note", async () => {
    animatic = draftState({
      document: review({ decision: "approve" }),
      can_lock: true,
      warning_count: 1,
    });
    const lock = vi
      .spyOn(apiClient, "lockAnimaticReview")
      .mockImplementation(async () => (animatic = lockedState("approve")));
    renderPage();
    fireEvent.click(await screen.findByTestId("an-lock"));
    const impact = screen.getByTestId("an-lock-impact");
    expect(impact).toHaveTextContent("Tạo bản cố định v1");
    expect(impact).toHaveTextContent("bước 15 mở và dùng bản này");
    expect(impact).toHaveTextContent("1 cảnh báo còn lại");
    expect(lock).not.toHaveBeenCalled();
    fireEvent.change(screen.getByTestId("an-lock-note"), { target: { value: "bản duyệt" } });
    fireEvent.click(screen.getByTestId("an-lock-dialog-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "bản duyệt"));
    expect(await screen.findByTestId("an-locked")).toHaveTextContent("Đã chốt v2");
  });

  it("opens step 15 from a version locked with “Duyệt tiền kỳ”", async () => {
    passEarlierSteps();
    animatic = lockedState("approve");
    renderPage();
    expect(await screen.findByTestId("an-approval")).toHaveTextContent(
      "Đã duyệt tiền kỳ ở v2 · creator",
    );
    expect(screen.getByTestId("an-chip-lock")).toHaveTextContent("Đã chốt v2 · đã duyệt");
    expect(screen.queryByTestId("an-revise-notice")).not.toBeInTheDocument();
    expect(screen.getByTestId("an-download")).toHaveAttribute(
      "href",
      expect.stringMatching(/\/documents\/animatic-review\.json$/),
    );
    await waitFor(() =>
      expect(screen.getByTestId("rail-step-14")).toHaveAttribute("data-status", "done"),
    );
    expect(screen.getByTestId("rail-step-15")).not.toBeDisabled();
    fireEvent.click(screen.getByTestId("an-lock-next"));
    expect(await screen.findByTestId("where")).toHaveTextContent("/projects/p1/asset-production");
  });

  it("keeps step 15 closed after a lock with “Cần sửa” and says what to do", async () => {
    passEarlierSteps();
    animatic = lockedState("revise");
    renderPage();
    expect(await screen.findByTestId("an-revise-notice")).toHaveTextContent(
      "Tiền kỳ chưa duyệt. Sửa theo vấn đề rồi mở khoá để duyệt lại.",
    );
    expect(screen.getByTestId("an-decision-revise")).toBeChecked();
    expect(screen.getByTestId("an-decision-revise")).toBeDisabled();
    expect(screen.queryByTestId("an-lock-next")).not.toBeInTheDocument();
    expect(screen.getByTestId("an-next-step")).toBeDisabled();
    await waitFor(() =>
      expect(screen.getByTestId("rail-step-14")).toHaveAttribute("data-status", "waiting"),
    );
    for (const n of [15, 16, 21]) {
      expect(screen.getByTestId(`rail-step-${n}`)).toBeDisabled();
      expect(screen.getByTestId(`rail-step-${n}`)).toHaveAttribute(
        "title",
        expect.stringContaining("mở sau khi duyệt tiền kỳ ở bước 14"),
      );
    }
  });

  it("unlocks after a confirmation into a draft with no decision", async () => {
    animatic = lockedState("approve");
    const unlock = vi.spyOn(apiClient, "unlockAnimaticReview").mockImplementation(
      async () =>
        (animatic = draftState({
          version: 3,
          locked_version: 2,
          can_continue: true,
          document: review({ version: 3, decision: null }),
        })),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("an-unlock"));
    const impact = screen.getByTestId("an-unlock-impact");
    expect(impact).toHaveTextContent("Tạo bản nháp v3 chép từ bản chốt v2");
    expect(impact).toHaveTextContent("Bước 15 trở đi vẫn đọc v2");
    expect(unlock).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("an-unlock-dialog-confirm"));
    await waitFor(() => expect(unlock).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("an-lock")).toHaveTextContent("Chốt animatic-review v3");
    expect(screen.getByTestId("an-decision-approve")).not.toBeChecked();
    expect(screen.getByTestId("an-decision-revise")).not.toBeChecked();
    expect(screen.getByTestId("an-decision-approve")).not.toBeDisabled();
  });
});
