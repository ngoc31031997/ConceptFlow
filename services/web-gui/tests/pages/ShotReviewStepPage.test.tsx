import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { ShotReviewStepPage } from "../../src/pages/ShotReviewStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { AiRun, ShotReviewIssue, ShotReviewShot, ShotReviewState } from "../../src/api/client";
import type { Project } from "../../src/types";

function Where() {
  const l = useLocation();
  return <span data-testid="where">{l.pathname + l.search}</span>;
}

function shot(id: string, over: Partial<ShotReviewShot> = {}): ShotReviewShot {
  return {
    shot_id: id,
    render_path: `animation/v1/shots/${id}_v1.mp4`,
    render_version: 1,
    decision: "pending",
    reviewed_render_version: null,
    note: "",
    decided_at: null,
    measure: null,
    measure_error: "",
    duration_seconds: 5,
    is_static: false,
    video_url: `/v1/projects/p1/animation/v1/shots/${id}_v1.mp4`,
    preview_url: "",
    newer_render_version: null,
    open_issue_ids: [],
    can_approve: true,
    ...over,
  };
}

const ISSUE: ShotReviewIssue = {
  issue_id: "SR-001",
  shot_id: "SH-001",
  severity: "major",
  issue: "Nhãn quá nhanh.",
  action: "Tăng lên 2 s.",
  status: "open",
  source: "creator",
  rule: "",
  fix_note: "",
  render_version: 1,
  created_at: "2026-12-06T10:00:00Z",
  closed_at: null,
  history: [],
};

const input = (name: ShotReviewState["inputs"][number]["input"], file: string, step: number) => ({
  input: name,
  file,
  step,
  version: 1,
  latest_version: 1,
  state: "locked" as const,
});

function screenState(over: Partial<ShotReviewState> = {}): ShotReviewState {
  return {
    inputs: [
      input("animation_production", "animation-production.json", 16),
      input("motion_spec", "motion-spec.json", 13),
    ],
    can_run: true,
    run_blocker: "",
    status: "draft",
    version: 1,
    revision: 4,
    document: {
      issues: [ISSUE],
      approval_summary: {
        approved_shots: [],
        decision_counts: { approve: 0, revise: 1, blocked: 0, pending: 1 },
        open_issue_counts: { critical: 0, major: 1, minor: 0 },
        approved_by: null,
        approved_at: null,
        note: "",
      },
    },
    shots: [
      shot("SH-001", { can_approve: false, open_issue_ids: ["SR-001"] }),
      shot("SH-002", { decision: "revise", reviewed_render_version: 1 }),
    ],
    checks: [],
    error_count: 0,
    pending_count: 0,
    warning_count: 0,
    blockers: ["1 shot chưa có quyết định."],
    can_lock: false,
    can_continue: false,
    review_running: [],
    locked_version: 0,
    locked_at: null,
    versions: [],
    model: "",
    default_model: "claude",
    models: [],
    channel: "api",
    ...over,
  };
}

const PROJECT = { id: "p1", status: "draft", flow_step: 3, run_state: "idle" } as unknown as Project;

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/shot-review"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/shot-review" element={<ShotReviewStepPage />} />
              <Route path="*" element={null} />
            </Routes>
            <Where />
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

let current: ShotReviewState;

beforeEach(() => {
  current = screenState();
  vi.spyOn(apiClient, "getProject").mockResolvedValue(PROJECT);
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("not read"));
  vi.spyOn(apiClient, "getShotReview").mockImplementation(async () => current);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
    defaultChannel: "api",
    stepChannels: {},
    effective: {},
  });
});

afterEach(() => vi.restoreAllMocks());

describe("ShotReviewStepPage", () => {
  it("says it cannot run and opens step 16", async () => {
    current = screenState({
      status: "empty",
      can_run: false,
      run_blocker: "animation-production.json chưa chốt ở bước 16",
      inputs: [
        {
          ...input("animation_production", "animation-production.json", 16),
          version: 0,
          latest_version: 0,
          state: "missing" as never,
        },
      ],
      shots: [],
      document: null,
    });
    renderPage();
    expect((await screen.findByTestId("sr-run-blocker")).textContent).toContain("Chưa chạy được");
    fireEvent.click(screen.getByTestId("sr-input-open"));
    expect(screen.getByTestId("where").textContent).toBe("/projects/p1/animation-production");
  });

  it("holds Duyệt back on a shot with a blocking issue and saves a decision with the revision", async () => {
    const save = vi.spyOn(apiClient, "setShotDecision").mockImplementation(async () => current);
    renderPage();
    expect(((await screen.findByTestId("sr-shot-SH-001-approve")) as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByTestId("sr-lock") as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByTestId("sr-shot-SH-002-approve"));
    await waitFor(() => expect(save).toHaveBeenCalledWith("p1", "SH-002", "approve", "", 4));
  });

  it("approves every unseen shot at once when none is held, chaining the revision, and keeps other decisions", async () => {
    current = screenState({
      document: { ...screenState().document!, issues: [{ ...ISSUE, shot_id: "SH-002" }] },
      shots: [
        shot("SH-002", { decision: "revise", reviewed_render_version: 1, can_approve: false }),
        shot("SH-003"),
        shot("SH-004", { note: "ổn" }),
      ],
    });
    let rev = 4;
    const save = vi.spyOn(apiClient, "setShotDecision").mockImplementation(async () => {
      rev += 1;
      return { ...current, revision: rev };
    });
    const close = vi.spyOn(apiClient, "closeShotIssue");
    renderPage();
    const button = (await screen.findByTestId("sr-approve-all")) as HTMLButtonElement;
    expect(button.textContent).toContain("(2)");
    expect(screen.queryByTestId("sr-approve-all-held")).toBeNull();
    fireEvent.click(button);
    expect((await screen.findByTestId("sr-approve-all-done")).textContent).toBe("Đã duyệt 2 shot.");
    expect(screen.queryByTestId("sr-approve-all-dialog")).toBeNull();
    expect(close).not.toHaveBeenCalled();
    expect(save.mock.calls).toEqual([
      ["p1", "SH-003", "approve", "", 4],
      ["p1", "SH-004", "approve", "ổn", 5],
    ]);
  });

  it("asks before closing the critical/major issues of unseen shots, then closes only those and approves every unseen shot", async () => {
    const minor: ShotReviewIssue = { ...ISSUE, issue_id: "SR-002", shot_id: "SH-003", severity: "minor", issue: "Hơi nhanh." };
    const ofRevised: ShotReviewIssue = { ...ISSUE, issue_id: "SR-003", shot_id: "SH-002", issue: "Sai vị trí." };
    current = screenState({
      document: { ...screenState().document!, issues: [ISSUE, minor, ofRevised] },
      shots: [
        shot("SH-001", { can_approve: false, open_issue_ids: ["SR-001"] }),
        shot("SH-002", { decision: "revise", reviewed_render_version: 1, can_approve: false, open_issue_ids: ["SR-003"] }),
        shot("SH-003", { open_issue_ids: ["SR-002"] }),
      ],
    });
    let rev = 4;
    const close = vi.spyOn(apiClient, "closeShotIssue").mockImplementation(async () => {
      rev += 1;
      return {
        ...current,
        revision: rev,
        shots: current.shots.map((s) => (s.shot_id === "SH-001" ? { ...s, can_approve: true, open_issue_ids: [] } : s)),
      };
    });
    const save = vi.spyOn(apiClient, "setShotDecision").mockImplementation(async () => {
      rev += 1;
      return { ...current, revision: rev };
    });
    renderPage();
    const button = (await screen.findByTestId("sr-approve-all")) as HTMLButtonElement;
    expect(button.textContent).toContain("(2)");
    expect(screen.getByTestId("sr-approve-all-held").textContent).toContain("1 shot");
    fireEvent.click(button);
    const listed = (await screen.findByTestId("sr-approve-all-issues")).textContent ?? "";
    expect(listed).toContain("SR-001");
    expect(listed).not.toContain("SR-002");
    expect(listed).not.toContain("SR-003");
    const confirm = screen.getByTestId("sr-approve-all-dialog-confirm");
    expect(confirm.textContent).toBe("Đóng 1 issue và duyệt 2 shot");
    expect(save).not.toHaveBeenCalled();
    fireEvent.click(confirm);
    expect((await screen.findByTestId("sr-approve-all-done")).textContent).toBe("Đã đóng 1 issue, duyệt 2 shot.");
    expect(close.mock.calls).toEqual([["p1", "SR-001", "", 4]]);
    expect(save.mock.calls).toEqual([
      ["p1", "SH-001", "approve", "", 5],
      ["p1", "SH-003", "approve", "", 6],
    ]);
  });

  it("closes and approves nothing when the Creator cancels the confirmation", async () => {
    const close = vi.spyOn(apiClient, "closeShotIssue");
    const save = vi.spyOn(apiClient, "setShotDecision");
    renderPage();
    fireEvent.click(await screen.findByTestId("sr-approve-all"));
    fireEvent.click(await screen.findByTestId("sr-approve-all-dialog-cancel"));
    await waitFor(() => expect(screen.queryByTestId("sr-approve-all-dialog")).toBeNull());
    expect(close).not.toHaveBeenCalled();
    expect(save).not.toHaveBeenCalled();
  });

  it("disables approve-all when no shot is unseen", async () => {
    current = screenState({ shots: [shot("SH-002", { decision: "revise", reviewed_render_version: 1 })] });
    renderPage();
    expect(((await screen.findByTestId("sr-approve-all")) as HTMLButtonElement).disabled).toBe(true);
  });

  it("sends the chosen issues to step 16 and opens it with the returned note", async () => {
    const fix = vi.spyOn(apiClient, "requestShotFix").mockResolvedValue({
      state: screenState(),
      fix: { step: 16, shot_id: "SH-001", note: "SR-001: sửa nhãn" },
    });
    renderPage();
    fireEvent.click(await screen.findByTestId("sr-shot-SH-001-fix"));
    const note = "SR-001: Nhãn quá nhanh. → Tăng lên 2 s.";
    expect((screen.getByTestId("sr-fix-note") as HTMLTextAreaElement).value).toBe(note);
    fireEvent.click(screen.getByTestId("sr-fix-dialog-confirm"));
    await waitFor(() =>
      expect(screen.getByTestId("where").textContent).toContain(
        "/projects/p1/animation-production?shot=SH-001&fix_note=",
      ),
    );
    expect(fix).toHaveBeenCalledWith("p1", "SH-001", ["SR-001"], note, 4);
  });

  it("applies only the AI issues the Creator keeps", async () => {
    const preview = {
      shot_id: "SH-001",
      render_version: 1,
      revision: 4,
      issues: [
        { shot_id: "SH-001", severity: "major", issue: "A", action: "a" },
        { shot_id: "SH-001", severity: "minor", issue: "B", action: "b" },
      ],
    };
    const run = {
      id: "r1",
      project_id: "p1",
      label: "AI rà SH-001",
      channel: "api",
      status: "ready",
      method: "POST",
      path: apiClient.shotReviewAiPath("p1", "SH-001"),
      body: "{}",
      prompt: "p",
      reply: "{}",
      preview,
      error: "",
    } as unknown as AiRun;
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([run]);
    const reply = vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(run);
    const apply = vi
      .spyOn(apiClient, "applyAiRun")
      .mockResolvedValue({ run: { ...run, status: "applied" }, state: current });
    renderPage();
    fireEvent.click(await screen.findByTestId("sr-shot-SH-001-pill"));
    fireEvent.click(await screen.findByTestId("sr-pick-1"));
    fireEvent.click(screen.getByTestId("sr-shot-SH-001-ai-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalled());
    expect(reply).toHaveBeenCalledWith(
      "visual",
      "p1",
      "r1",
      JSON.stringify({ shot_id: "SH-001", issues: [{ severity: "major", issue: "A", action: "a" }] }),
    );
  });

  it("shows a locked version with unlock and no lock button", async () => {
    current = screenState({ status: "locked", locked_version: 1, can_continue: true });
    renderPage();
    expect((await screen.findByTestId("sr-locked")).textContent).toContain("Đã chốt v1");
    expect(screen.getByTestId("sr-unlock")).toBeTruthy();
    expect(screen.queryByTestId("sr-lock")).toBeNull();
  });

  it("shows the error and a reload button when the step cannot be read", async () => {
    vi.spyOn(apiClient, "getShotReview").mockRejectedValue(new apiClient.ApiError("hỏng rồi"));
    renderPage();
    expect((await screen.findByTestId("sr-load-error")).textContent).toContain("hỏng rồi");
    expect(screen.getByTestId("sr-reload")).toBeTruthy();
  });
});
