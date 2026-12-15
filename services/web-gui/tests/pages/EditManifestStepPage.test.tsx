import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { EditManifestStepPage } from "../../src/pages/EditManifestStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { EditClip, EditManifestState } from "../../src/api/client";
import type { ProgressMessage, Project } from "../../src/types";

function Where() {
  const l = useLocation();
  return <span data-testid="where">{l.pathname}</span>;
}

function clip(position: number, over: Partial<EditClip> = {}): EditClip {
  const id = `SH-00${position}`;
  return {
    position,
    shot_id: id,
    render_path: `animation/v1/shots/${id}_v1.mp4`,
    render_version: 1,
    approved: true,
    duration_seconds: 5,
    record_in_seconds: (position - 1) * 5,
    record_out_seconds: position * 5,
    transition_out: null,
    revision: 7,
    video_url: `/v1/projects/p1/animation/v1/shots/${id}_v1.mp4`,
    built: "current",
    motion_spec_transition: null,
    ...over,
  };
}

const input = (name: EditManifestState["inputs"][number]["input"], file: string, step: number) => ({
  input: name,
  file,
  step,
  version: 1,
  latest_version: 1,
  state: "locked" as const,
});

const cut = { type: "cut" as const, duration_seconds: 0, target_shot_id: "SH-002", source: "motion_spec" as const };

function screenState(over: Partial<EditManifestState> = {}): EditManifestState {
  return {
    inputs: [input("shot_review", "shot-review.json", 17), input("motion_spec", "motion-spec.json", 13)],
    narration_state: { state: "ready", lines_ready: 2, lines_total: 2, voice_id: "vi-VN-test", lines: [] },
    can_run: true,
    run_blocker: "",
    status: "draft",
    version: 1,
    revision: 1,
    render_settings: { quality: "1080p60", width: 1920, height: 1080, fps: 60 },
    document: {
      picture_lock_path: "edit/v1/b3/picture-lock-v1.mp4",
      edit_project_path: "edit/v1/b3/edit-project/",
      timeline: { total_seconds: 10 },
      approval: null,
      narration: {
        voice_id: "vi-VN-test",
        script_version: 4,
        voiceover_path: "edit/v1/b3/voiceover-v1.wav",
        lines: [{ line_id: "b1.1", shot_id: "SH-001", start_seconds: 0.5, duration_seconds: 3 }],
      },
      build: { build_no: 3, built_at: "2026-12-06T10:42:00Z", duration_seconds: 10 },
    },
    clips: [clip(1, { transition_out: cut, motion_spec_transition: cut }), clip(2)],
    build: null,
    checks: [],
    error_count: 0,
    pending_count: 0,
    warning_count: 0,
    blockers: ["Chưa duyệt picture lock b3."],
    can_build: true,
    can_lock: false,
    can_continue: false,
    locked_version: 0,
    locked_at: null,
    ...over,
  };
}

const PROJECT = { id: "p1", status: "draft", flow_step: 3, run_state: "idle" } as unknown as Project;

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/edit-manifest"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/edit-manifest" element={<EditManifestStepPage />} />
              <Route path="*" element={null} />
            </Routes>
            <Where />
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

let current: EditManifestState;
/** The progress listener the page subscribed, to push messages as video-assembly would. */
let pushProgress: ((msg: ProgressMessage) => void) | null;

const runningBuild = (status: "pending" | "running" = "running") => ({
  build_no: 4,
  status,
  error: "",
  note: "",
  requested_at: "2026-12-06T10:42:00Z",
  finished_at: null,
  picture_lock_url: "",
  voiceover_url: "",
  duration_seconds: 0,
});

describe("step 18 screen", () => {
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
    vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("not needed"));
    vi.spyOn(apiClient, "getEditManifest").mockImplementation(async () => current);
  });
  afterEach(() => vi.restoreAllMocks());

  it("says it cannot run without a locked shot review and opens step 17", async () => {
    current = screenState({
      status: "empty",
      can_run: false,
      run_blocker: "shot-review.json chưa chốt ở bước 17",
      inputs: [{ ...input("shot_review", "shot-review.json", 17), version: 0, state: "missing" }],
      document: null,
      clips: [],
    });
    renderPage();
    expect(await screen.findByTestId("ed-run-blocker")).toHaveTextContent("Chưa chạy được: shot-review.json");
    fireEvent.click(screen.getByTestId("ed-input-open"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/shot-review");
  });

  it("saves a transition with the clip's revision only once a fade has a length", async () => {
    const save = vi.spyOn(apiClient, "setEditTransition").mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("ed-type-SH-001"));
    fireEvent.click(screen.getByRole("option", { name: "fade" }));
    expect(screen.getByTestId("ed-save-SH-001")).toBeDisabled();
    fireEvent.change(screen.getByTestId("ed-seconds-SH-001"), { target: { value: "0.5" } });
    fireEvent.click(screen.getByTestId("ed-save-SH-001"));
    await waitFor(() => expect(save).toHaveBeenCalledWith("p1", "SH-001", "fade", 0.5, 7));
  });

  it("approves the build shown and plays the served files", async () => {
    const approve = vi.spyOn(apiClient, "setEditApproval").mockImplementation(async () => current);
    renderPage();
    const video = await screen.findByTestId("ed-video");
    expect(video.getAttribute("src")).toContain("/v1/projects/p1/edit/v1/b3/picture-lock-v1.mp4");
    fireEvent.click(screen.getByTestId("ed-approve"));
    await waitFor(() => expect(approve).toHaveBeenCalledWith("p1", 3));
  });

  it("shows an approved build as approved and takes the approval back with a button", async () => {
    const base = screenState();
    current = screenState({
      document: { ...base.document!, approval: { approved_at: "2026-12-06T11:00:00Z", build_no: 3, note: "" } },
    });
    const approve = vi.spyOn(apiClient, "setEditApproval").mockImplementation(async () => current);
    renderPage();
    expect(await screen.findByTestId("ed-approved")).toHaveTextContent("Đã duyệt b3");
    expect(screen.queryByTestId("ed-approve")).toBeNull();
    fireEvent.click(screen.getByTestId("ed-unapprove"));
    await waitFor(() => expect(approve).toHaveBeenCalledWith("p1", null));
  });

  it("does not let a build made from old data be approved", async () => {
    current = screenState({
      checks: [{ code: "ED-BUILD-STALE", level: "error", shot_id: "", line_id: "", text: "dựng từ timeline cũ" }],
      error_count: 1,
    });
    renderPage();
    expect(await screen.findByTestId("ed-approve")).toBeDisabled();
    expect(screen.getByTestId("ed-approve-stale")).toBeInTheDocument();
    expect(screen.getByTestId("ed-build-tag")).toHaveTextContent("dựng từ dữ liệu cũ");
  });

  it("keeps the build dialog open with the server's reason when the build is refused", async () => {
    vi.spyOn(apiClient, "buildPictureLock").mockRejectedValue(
      new apiClient.ApiError("Chưa dựng được picture lock: SH-002 chưa được duyệt.", "checks_failed"),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("ed-build"));
    fireEvent.click(screen.getByTestId("ed-build-dialog-confirm"));
    expect(await screen.findByTestId("ed-build-dialog-error")).toHaveTextContent("SH-002 chưa được duyệt");
  });

  it("shows a running build, which can be cancelled, and locks editing meanwhile", async () => {
    current = screenState({
      can_build: false,
      build: {
        build_no: 4,
        status: "running",
        error: "",
        note: "",
        requested_at: "2026-12-06T10:42:00Z",
        finished_at: null,
        picture_lock_url: "",
        voiceover_url: "",
        duration_seconds: 0,
      },
    });
    const cancel = vi.spyOn(apiClient, "cancelPictureLock").mockImplementation(async () => current);
    renderPage();
    expect(await screen.findByTestId("ed-building")).toHaveTextContent("Đang dựng b4");
    expect(screen.getByTestId("ed-rebuild")).toBeDisabled();
    fireEvent.click(screen.getByTestId("ed-cancel"));
    fireEvent.click(screen.getByTestId("ed-cancel-dialog-confirm"));
    await waitFor(() => expect(cancel).toHaveBeenCalledWith("p1", 4));
  });

  it("shows a running build's live progress and ignores the reports of another build", async () => {
    current = screenState({ can_build: false, build: runningBuild() });
    renderPage();
    expect(await screen.findByTestId("ed-build-stage")).toHaveTextContent("Đang kiểm file shot.");
    const bar = screen.getByTestId("ed-build-progress");
    expect(bar).not.toHaveAttribute("aria-valuenow");
    await waitFor(() => expect(pushProgress).not.toBeNull());

    act(() => pushProgress?.({ project_id: "p1", step: "picture_lock", status: "in_progress", build_no: 4, phase: "voice", render_percent: 0 }));
    expect(screen.getByTestId("ed-build-stage")).toHaveTextContent("Ghép lời dẫn.");

    act(() => pushProgress?.({ project_id: "p1", step: "picture_lock", status: "in_progress", build_no: 4, phase: "video", render_percent: 42 }));
    expect(screen.getByTestId("ed-build-stage")).toHaveTextContent("Dựng hình và tiếng 42%.");
    expect(bar).toHaveAttribute("aria-valuenow", "42");

    act(() => pushProgress?.({ project_id: "p1", step: "picture_lock", status: "in_progress", build_no: 3, phase: "video", render_percent: 90 }));
    act(() => pushProgress?.({ project_id: "p1", step: "render_shot", status: "in_progress", build_no: 4, render_percent: 95 }));
    expect(bar).toHaveAttribute("aria-valuenow", "42");
  });

  it("says a queued build waits for video-assembly", async () => {
    current = screenState({ can_build: false, build: runningBuild("pending") });
    renderPage();
    expect(await screen.findByTestId("ed-build-stage")).toHaveTextContent("Chờ máy dựng nhận việc.");
  });

  it("does not listen to progress while no build runs", async () => {
    renderPage();
    await screen.findByTestId("ed-strip");
    expect(apiClient.subscribeProgress).not.toHaveBeenCalled();
  });

  it("gives every shot of the strip a readable width so a long timeline scrolls sideways", async () => {
    current = screenState({ clips: [clip(1, { duration_seconds: 0.5 }), clip(2, { duration_seconds: 10 })] });
    renderPage();
    const boxes = (await screen.findByTestId("ed-strip")).children;
    expect((boxes[0] as HTMLElement).style.flex).toBe("0.5 0 76px");
    expect((boxes[1] as HTMLElement).style.flex).toBe("10 0 300px");
  });

  it("offers step 19 and the unlock once locked", async () => {
    current = screenState({ status: "locked", locked_version: 1, can_continue: true, blockers: [] });
    renderPage();
    expect(await screen.findByTestId("ed-unlock")).toBeEnabled();
    fireEvent.click(screen.getByTestId("ed-lock-next"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/sound-mix");
  });
});
