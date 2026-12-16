import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { cleanup, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { FinalQcStepPage } from "../../src/pages/FinalQcStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { AiRun, FinalQcIssue, FinalQcItem, FinalQcState } from "../../src/api/client";
import type { Project } from "../../src/types";

function Where() {
  const l = useLocation();
  return <span data-testid="where">{l.pathname}</span>;
}

function item(over: Partial<FinalQcItem> & Pick<FinalQcItem, "item_id" | "kind">): FinalQcItem {
  return {
    text: over.item_id,
    required: true,
    checked: false,
    result: "pending",
    rule_code: null,
    measured: null,
    expected: null,
    evidence: null,
    message: "",
    issue_ids: [],
    note: "",
    checked_by: null,
    checked_at: null,
    ...over,
  };
}

function issue(over: Partial<FinalQcIssue> = {}): FinalQcIssue {
  return {
    issue_id: "QC-ISSUE-001",
    group: "picture",
    item_id: "P-03",
    severity: "minor",
    issue: "SH-005 giật nhẹ khi chuyển cảnh.",
    action: "Kéo dài dissolve.",
    fix_step: 18,
    at_seconds: 19,
    shot_id: "SH-005",
    source: "creator",
    rule_code: null,
    status: "open",
    note: "",
    created_at: "2026-12-06T09:00:00Z",
    updated_at: "2026-12-06T09:00:00Z",
    ...over,
  };
}

const INPUTS: FinalQcState["inputs"] = [
  { input: "sound_mix", file: "sound-mix.json", step: 19, version: 1, latest_version: 1, state: "locked" },
  { input: "edit_manifest", file: "edit-manifest.json", step: 18, version: 1, latest_version: 1, state: "locked" },
  { input: "script", file: "script-final.json", step: 7, version: 4, latest_version: 4, state: "locked" },
  { input: "platform_spec", file: "platform-spec", step: 0, version: 0, latest_version: 0, state: "locked" },
];

function screenState(over: Partial<FinalQcState> = {}): FinalQcState {
  return {
    inputs: INPUTS,
    can_run: true,
    run_blocker: "",
    status: "draft",
    version: 1,
    revision: 7,
    video: { path: "sound/v1/m2/video-with-final-audio.mp4", url: "/v1/projects/p1/sound/v1/m2/video-with-final-audio.mp4", duration_seconds: 26 },
    platform_spec: {
      platform: "youtube",
      render_quality: "1080p60",
      width: 1920,
      height: 1080,
      fps: 60,
      output_mode: "long",
      container: "mp4",
      video_codec: "h264",
      pix_fmt: "yuv420p",
      audio_codec: "aac",
      audio_sample_rate: 48000,
      faststart: true,
      format_id: "quick",
      format_version: 1,
      format_name: "Giải thích nhanh",
      min_seconds: 20,
      max_seconds: 30,
      loudness_target_lufs: -14,
      loudness_tolerance_lu: 1.5,
      true_peak_max_dbtp: -1,
    },
    document: {
      status: "in_progress",
      video_path: "sound/v1/m2/video-with-final-audio.mp4",
      checklist: {
        content: [
          item({
            item_id: "C-01",
            kind: "ai",
            text: "Câu hỏi trung tâm được trả lời",
            evidence: { question: "Chuyện gì xảy ra nếu rơi vào hố đen?", payoff: "Bị kéo giãn.", learning_objectives: ["Hiểu chân trời sự kiện"] },
          }),
          item({ item_id: "C-02", kind: "ai", text: "Các claim khoa học đã được đối chiếu" }),
          item({
            item_id: "C-03",
            kind: "machine",
            text: "Lời đọc khớp kịch bản đã chốt",
            result: "pass",
            checked: true,
            rule_code: "FQ-NARRATION",
            measured: { script_version: 4, lines: 24 },
            expected: { script_version: 4, lines: 24 },
          }),
        ],
        picture: [
          item({
            item_id: "P-03",
            kind: "creator",
            text: "Kiểm tra chuyển cảnh",
            evidence: { transitions: [{ from: "SH-004", to: "SH-005", type: "dissolve", at_seconds: 19, duration_seconds: 0.5 }] },
          }),
        ],
        audio: [
          item({
            item_id: "A-02",
            kind: "machine",
            text: "Không clipping nghe thấy",
            result: "fail",
            rule_code: "FQ-TRUE-PEAK",
            measured: { true_peak_dbtp: 0.2 },
            expected: { true_peak_max_dbtp: -1 },
            message: "True peak 0,2 dBTP vượt trần -1 dBTP.",
          }),
        ],
        technical: [
          item({
            item_id: "T-01",
            kind: "machine",
            text: "Độ phân giải theo nền tảng",
            result: "pass",
            checked: true,
            measured: { width: 1920, height: 1080 },
            expected: { width: 1920, height: 1080 },
          }),
        ],
      },
      issues: [],
      decision: { gate: "hold", machine_gate: "hold", text: "HOLD cho đến khi hoàn tất các mục chưa đánh dấu.", note: "", decided_by: null, decided_at: null },
      content_review: null,
    },
    measure: { measure_no: 1, status: "ready", error: "", requested_at: "2026-12-06T08:00:00Z", finished_at: "2026-12-06T08:01:00Z" },
    content_running: false,
    checks: [
      { code: "FQ-ITEM-PENDING", level: "pending", item_id: "C-01", issue_id: "", at_seconds: null, text: "C-01 chưa tick." },
      { code: "FQ-TRUE-PEAK", level: "error", item_id: "A-02", issue_id: "", at_seconds: null, text: "True peak 0,2 dBTP vượt trần." },
    ],
    error_count: 1,
    pending_count: 1,
    warning_count: 0,
    blockers: [],
    gate: "hold",
    unchanged_gate: "",
    can_lock: true,
    can_continue: false,
    continue_blocker: "not_locked",
    locked_version: 0,
    locked_at: null,
    locked_gate: "",
    versions: [],
    model: "",
    default_model: "gemma",
    models: [{ id: "gemma", label: "Gemma", local: true }],
    channel: "api",
    ...over,
  };
}

const PROJECT = { id: "p1", status: "draft", flow_step: 3, run_state: "idle" } as unknown as Project;

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/final-qc"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/final-qc" element={<FinalQcStepPage />} />
              <Route path="*" element={null} />
            </Routes>
            <Where />
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

/** The state with every machine item passing and only the Creator's items waiting. */
function passingMachine(over: Partial<FinalQcState> = {}): FinalQcState {
  const base = screenState();
  const doc = base.document;
  if (!doc) throw new Error("the base state has a document");
  const audio = (doc.checklist.audio ?? []).map((i) => ({ ...i, result: "pass" as const, checked: true, message: "" }));
  return screenState({
    document: { ...doc, checklist: { ...doc.checklist, audio } },
    checks: [],
    error_count: 0,
    ...over,
  });
}

let current: FinalQcState;

beforeEach(() => {
  current = screenState();
  vi.spyOn(apiClient, "getProject").mockResolvedValue(PROJECT);
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("not needed"));
  vi.spyOn(apiClient, "getFinalQc").mockImplementation(async () => current);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({ defaultChannel: "api", stepChannels: {}, effective: {} });
});

afterEach(() => vi.restoreAllMocks());

describe("step 20 screen", () => {
  it("says it cannot run without a locked sound mix and opens step 19", async () => {
    current = screenState({
      status: "empty",
      can_run: false,
      run_blocker: "sound-mix.json chưa chốt ở bước 19",
      inputs: [{ input: "sound_mix", file: "sound-mix.json", step: 19, version: 0, latest_version: 0, state: "missing" }],
      video: null,
      platform_spec: null,
      document: null,
      measure: null,
      checks: [],
      gate: "",
    });
    renderPage();
    expect(await screen.findByTestId("fq-run-blocker")).toHaveTextContent("Chưa chạy được: sound-mix.json chưa chốt ở bước 19");
    expect(screen.queryByTestId("fq-ai")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("fq-blocker-open"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/sound-mix");
  });

  it("creates the first draft from the inputs, showing the decision as undecided before it", async () => {
    current = screenState({ status: "empty", document: null, measure: null, platform_spec: null, checks: [], gate: "" });
    const start = vi.spyOn(apiClient, "refreshFinalQcInputs").mockImplementation(async () => (current = screenState()));
    renderPage();
    expect(await screen.findByTestId("fq-chip-gate")).toHaveTextContent("chưa chọn");
    fireEvent.click(await screen.findByTestId("fq-start"));
    await waitFor(() => expect(start).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("fq-item-C-01")).toBeInTheDocument();
  });

  it("shows the measured value against the required one and gives a machine item no checkbox", async () => {
    renderPage();
    expect(await screen.findByTestId("fq-measured-T-01")).toHaveTextContent("Đo được: width 1920 · height 1080 · Yêu cầu: width 1920 · height 1080");
    expect(screen.getByTestId("fq-message-A-02")).toHaveTextContent("True peak 0,2 dBTP");
    expect(screen.queryByTestId("fq-tick-A-02")).not.toBeInTheDocument();
    expect(screen.queryByTestId("fq-fail-A-02")).not.toBeInTheDocument();
    expect(screen.getByTestId("fq-tick-C-01")).toBeEnabled();
  });

  it("accepts a failing machine item in one click, with no dialog, and takes the acceptance back", async () => {
    /** The screen with A-02 failing, or accepted. */
    const withA02 = (accepted: boolean) => {
      const d = screenState().document;
      if (!d) throw new Error("document");
      const a02 = (d.checklist.audio ?? []).map((i) =>
        i.item_id === "A-02" && accepted ? { ...i, result: "accepted" as const, checked: true, note: "" } : i,
      );
      return screenState({ document: { ...d, checklist: { ...d.checklist, audio: a02 } } });
    };
    current = withA02(false);
    const accept = vi.spyOn(apiClient, "acceptFinalQcItem").mockImplementation(async () => (current = withA02(true)));
    const unaccept = vi.spyOn(apiClient, "unacceptFinalQcItem").mockImplementation(async () => (current = withA02(false)));
    renderPage();
    expect(screen.queryByTestId("fq-accept-C-03")).not.toBeInTheDocument();
    expect(await screen.findByTestId("fq-accept-A-02")).toHaveTextContent("Chấp nhận");
    fireEvent.click(screen.getByTestId("fq-accept-A-02"));
    expect(screen.queryByTestId("fq-accept-dialog")).not.toBeInTheDocument();
    await waitFor(() => expect(accept).toHaveBeenCalledWith("p1", "A-02", 7));
    expect(await screen.findByTestId("fq-result-A-02")).toHaveTextContent("Đã chấp nhận");
    expect(screen.queryByTestId("fq-note-A-02")).not.toBeInTheDocument();
    expect(screen.queryByTestId("fq-accept-A-02")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("fq-unaccept-A-02"));
    await waitFor(() => expect(unaccept).toHaveBeenCalledWith("p1", "A-02", 7));
    expect(await screen.findByTestId("fq-accept-A-02")).toBeEnabled();
  });

  it("ticks a Creator item with the draft's revision and unticks it back to pending", async () => {
    /** The screen after P-03 was set to `result`. */
    const withP03 = (result: "pending" | "pass") => {
      const d = screenState().document;
      if (!d) throw new Error("document");
      return screenState({
        document: {
          ...d,
          checklist: { ...d.checklist, picture: [item({ item_id: "P-03", kind: "creator", result, checked: result === "pass" })] },
        },
      });
    };
    const tick = vi
      .spyOn(apiClient, "setFinalQcItem")
      .mockImplementation(async (_p, _i, result) => (current = withP03(result === "pass" ? "pass" : "pending")));
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-tick-P-03"));
    await waitFor(() => expect(tick).toHaveBeenCalledWith("p1", "P-03", "pass", "", 7));
    await waitFor(() => expect(screen.getByTestId("fq-tick-P-03")).toBeChecked());
    fireEvent.click(screen.getByTestId("fq-tick-P-03"));
    await waitFor(() => expect(tick).toHaveBeenLastCalledWith("p1", "P-03", "pending", "", 7));
  });

  it("marks an item as failed only with an issue, and writes the issue with it", async () => {
    const fail = vi.spyOn(apiClient, "setFinalQcItem").mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-fail-P-03"));
    expect(screen.getByTestId("fq-fail-dialog-confirm")).toBeDisabled();
    fireEvent.change(screen.getByTestId("fq-fail-issue"), { target: { value: "Giật ở 00:19." } });
    fireEvent.change(screen.getByTestId("fq-fail-at"), { target: { value: "19,5" } });
    expect(screen.getByTestId("fq-fail-dialog-confirm")).toBeEnabled();
    fireEvent.click(screen.getByTestId("fq-fail-dialog-confirm"));
    await waitFor(() =>
      expect(fail).toHaveBeenCalledWith(
        "p1",
        "P-03",
        "fail",
        "",
        7,
        { severity: "major", issue: "Giật ở 00:19.", action: "", fix_step: null, at_seconds: 19.5 },
      ),
    );
  });

  it("shows what the AI suggests without ticking C-02", async () => {
    const doc = screenState().document;
    if (!doc) throw new Error("document");
    current = screenState({
      document: {
        ...doc,
        content_review: {
          run_id: "r1",
          script_version: 4,
          input_hash: "h",
          note: "",
          applied_at: "2026-12-05T15:48:00Z",
          central_question: { question: "Chuyện gì xảy ra?", verdict: "answered", line_ids: ["b5.2"], reason: "Có ở b5.2." },
          claims: [
            { claim_id: "CL-01", line_ids: ["b1.1"], text: "Không gì thoát được.", fact_ids: ["F03"], verdict: "match", reason: "" },
            { claim_id: "CL-04", line_ids: ["b2.3"], text: "Nặng 10 lần Mặt Trời.", fact_ids: [], verdict: "check", reason: "F02 nêu 5 đến 15 lần." },
          ],
          counts: { match: 1, check: 1, unsupported: 0 },
        },
      },
    });
    renderPage();
    expect(await screen.findByTestId("fq-suggest-C-02")).toHaveTextContent("CL-04");
    expect(screen.getByTestId("fq-suggest-C-02")).toHaveTextContent("F02 nêu 5 đến 15 lần.");
    expect(screen.getByTestId("fq-result-C-02")).toHaveTextContent("gợi ý · chờ tick");
    expect(screen.getByTestId("fq-tick-C-02")).not.toBeChecked();
    expect(screen.getByTestId("fq-review")).toHaveTextContent("Đã áp dụng");
    expect(screen.getByTestId("fq-review-body-claim-CL-01")).toBeInTheDocument();
  });

  it("blocks the AI while the inputs are outdated and says why", async () => {
    current = screenState({
      checks: [{ code: "FQ-INPUT-STALE", level: "error", item_id: "", issue_id: "", at_seconds: null, text: "sound-mix.json đã chốt v2." }],
      inputs: INPUTS.map((i) => (i.input === "sound_mix" ? { ...i, latest_version: 2, state: "stale" as const } : i)),
    });
    renderPage();
    expect(await screen.findByTestId("fq-ai")).toBeDisabled();
    expect(screen.getByTestId("fq-ai-blocker")).toHaveTextContent("Input đã đổi");
    expect(screen.getByTestId("fq-tick-C-01")).toBeDisabled();
    expect(screen.getByTestId("fq-measure")).toBeDisabled();
    fireEvent.click(screen.getByTestId("fq-input-use-sound_mix"));
    expect(screen.getByTestId("fq-use-new-dialog")).toBeInTheDocument();
  });

  it("opens the AI dialog with its impact and the note form, and previews a ready run before applying", async () => {
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-ai"));
    expect(await screen.findByTestId("fq-ai-dialog")).toHaveTextContent("kết quả tick của hai mục này không đổi");
    expect(screen.getByTestId("fq-ai-dialog")).toHaveTextContent("Chưa lưu gì cho tới khi bạn bấm");
  });

  it("previews the AI run and applies it on the Creator's say", async () => {
    const preview: apiClient.FinalQcContentPreview = {
      central_question: { question: "Chuyện gì xảy ra?", verdict: "partial", line_ids: [], reason: "Chỉ nửa câu." },
      claims: [{ claim_id: "CL-01", line_ids: ["b1.1"], text: "Claim một.", fact_ids: ["F03"], verdict: "match", reason: "" }],
      counts: { match: 1, check: 0, unsupported: 0 },
      script_version: 4,
      input_hash: "h",
      revision: 7,
    };
    const run = {
      id: "r1",
      project_id: "p1",
      label: "AI đối chiếu nội dung · QC cuối",
      channel: "api",
      status: "ready",
      method: "POST",
      path: apiClient.finalQcContentPath("p1"),
      body: "{}",
      prompt: "p",
      reply: "{}",
      preview,
      error: "",
    } as unknown as AiRun;
    vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([run]);
    const apply = vi.spyOn(apiClient, "applyAiRun").mockResolvedValue({ run: { ...run, status: "applied" }, state: current });
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-ai-pill"));
    expect(await screen.findByTestId("fq-run-preview")).toHaveTextContent("trả lời một phần");
    expect(screen.getByTestId("fq-run-preview-claim-CL-01")).toHaveTextContent("Claim một.");
    fireEvent.click(screen.getByTestId("fq-ai-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalled());
  });

  it("measures the video and can cancel a measurement under way", async () => {
    const measure = vi.spyOn(apiClient, "measureFinalQc").mockImplementation(async () => (current = screenState({ measure: { measure_no: 2, status: "running", error: "", requested_at: "2026-12-06T09:00:00Z", finished_at: null } })));
    const cancel = vi.spyOn(apiClient, "cancelFinalQcMeasure").mockImplementation(async () => (current = screenState()));
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-measure"));
    await waitFor(() => expect(measure).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("fq-measure-line")).toHaveTextContent("Đang đo video cuối · lượt #2");
    fireEvent.click(screen.getByTestId("fq-measure-cancel"));
    await waitFor(() => expect(cancel).toHaveBeenCalledWith("p1", 2));
  });

  it("shows a failed measurement with its reason", async () => {
    current = screenState({ measure: { measure_no: 3, status: "failed", error: "ffprobe lỗi", requested_at: "2026-12-06T09:00:00Z", finished_at: null } });
    renderPage();
    expect(await screen.findByTestId("fq-measure-line")).toHaveTextContent("Lượt đo #3 lỗi: ffprobe lỗi");
    expect(screen.getByTestId("fq-measure")).toHaveTextContent("Đo lại");
  });

  it("accepts an issue of any severity in one click, with no dialog", async () => {
    const doc = screenState().document;
    if (!doc) throw new Error("document");
    current = screenState({
      document: { ...doc, issues: [issue(), issue({ issue_id: "QC-ISSUE-002", severity: "major", item_id: "A-02", group: "audio", source: "machine", rule_code: "FQ-TRUE-PEAK", fix_step: 19, at_seconds: null })] },
    });
    const accept = vi.spyOn(apiClient, "acceptFinalQcIssue").mockImplementation(async () => current);
    renderPage();
    expect(await screen.findByTestId("fq-issue-accept-QC-ISSUE-001")).toBeEnabled();
    expect(screen.getByTestId("fq-issue-accept-QC-ISSUE-002")).toBeEnabled();
    expect(screen.queryByTestId("fq-issue-edit-QC-ISSUE-002")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("fq-issue-accept-QC-ISSUE-001"));
    expect(screen.queryByTestId("fq-act-dialog")).not.toBeInTheDocument();
    await waitFor(() => expect(accept).toHaveBeenCalledWith("p1", "QC-ISSUE-001", 7));
    fireEvent.click(screen.getByTestId("fq-issue-open-QC-ISSUE-002"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/sound-mix");
  });

  it("shows a refused issue acceptance on its row", async () => {
    const doc = screenState().document;
    if (!doc) throw new Error("document");
    current = screenState({ document: { ...doc, issues: [issue()] } });
    vi.spyOn(apiClient, "acceptFinalQcIssue").mockRejectedValue(new Error("bản nháp đã đổi"));
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-issue-accept-QC-ISSUE-001"));
    expect(await screen.findByTestId("fq-issue-accept-error-QC-ISSUE-001")).toBeInTheDocument();
  });

  it("adds an issue to a group and item", async () => {
    const add = vi.spyOn(apiClient, "addFinalQcIssue").mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-issue-add"));
    expect(screen.getByTestId("fq-issue-dialog-confirm")).toBeDisabled();
    fireEvent.change(screen.getByTestId("fq-issue-issue"), { target: { value: "Nhạc át tiếng." } });
    fireEvent.click(screen.getByTestId("fq-issue-dialog-confirm"));
    await waitFor(() =>
      expect(add).toHaveBeenCalledWith(
        "p1",
        { severity: "major", issue: "Nhạc át tiếng.", action: "", fix_step: null, at_seconds: null, group: "content" },
        7,
      ),
    );
  });

  it("waits for the Creator's decision when the machine cannot suggest one, then locks it after a confirmation listing what it skips", async () => {
    const lock = vi.spyOn(apiClient, "lockFinalQc").mockImplementation(async () => (current = screenState({ status: "locked", locked_version: 1, locked_gate: "pass", can_continue: true, gate: "pass", continue_blocker: "" })));
    renderPage();
    expect(await screen.findByTestId("fq-gate-chip")).toHaveTextContent("Máy đề xuất: chưa quyết định");
    expect(screen.getByTestId("fq-blockers")).toHaveTextContent("Chọn quyết định QC ở khối 5.");
    expect(screen.getByTestId("fq-lock")).toBeDisabled();
    expect(screen.getByTestId("fq-gate-next")).toBeDisabled();
    expect(screen.getByTestId("fq-step21-reason")).toHaveTextContent("Cần final-qc đã chốt");

    fireEvent.click(screen.getByTestId("fq-gate-pick-pass"));
    expect(screen.getByTestId("fq-gate-hint")).toHaveTextContent("khác đề xuất của máy");
    expect(screen.queryByTestId("fq-blockers")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("fq-lock"));
    expect(screen.getByTestId("fq-lock-override")).toHaveTextContent("Máy đề xuất “chưa quyết định”; bạn chốt “Đạt”");
    expect(screen.getByTestId("fq-lock-skipped")).toHaveTextContent("FQ-TRUE-PEAK · True peak 0,2 dBTP vượt trần.");
    expect(screen.getByTestId("fq-lock-skipped")).toHaveTextContent("C-01 chưa tick.");
    expect(screen.getByTestId("fq-lock-dialog")).toHaveTextContent("Bước 21 · Xuất & bàn giao được mở.");
    fireEvent.change(screen.getByTestId("fq-lock-note"), { target: { value: "ok" } });
    fireEvent.click(screen.getByTestId("fq-lock-dialog-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "pass", "ok"));
  });

  it("picks the machine's suggestion by default and locks it with no override warning", async () => {
    current = passingMachine({ gate: "pass", error_count: 0, pending_count: 0 });
    const lock = vi.spyOn(apiClient, "lockFinalQc").mockImplementation(async () => (current = screenState({ status: "locked", locked_version: 1, locked_gate: "pass", can_continue: true, gate: "pass", continue_blocker: "" })));
    renderPage();
    expect(await screen.findByTestId("fq-gate-pick-pass")).toBeChecked();
    fireEvent.click(screen.getByTestId("fq-lock"));
    expect(screen.queryByTestId("fq-lock-override")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("fq-lock-dialog-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "pass", ""));
  });

  it("lets the Creator lock fail over the machine's pass, keeping step 21 closed", async () => {
    current = passingMachine({ gate: "pass", error_count: 0, pending_count: 0 });
    const lock = vi.spyOn(apiClient, "lockFinalQc").mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-gate-pick-fail"));
    fireEvent.click(screen.getByTestId("fq-lock"));
    expect(screen.getByTestId("fq-lock-override")).toHaveTextContent("Máy đề xuất “Đạt”; bạn chốt “Không đạt”");
    expect(screen.queryByTestId("fq-lock-skipped")).not.toBeInTheDocument();
    expect(screen.getByTestId("fq-lock-dialog")).toHaveTextContent("vẫn khoá vì quyết định là “Không đạt”");
    fireEvent.click(screen.getByTestId("fq-lock-dialog-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "fail", ""));
  });

  it("keeps the lock closed while a measurement runs and when the decision equals the locked version", async () => {
    current = screenState({ can_lock: false, blockers: ["Đang đo video cuối."], gate: "pass" });
    renderPage();
    expect(await screen.findByTestId("fq-blockers")).toHaveTextContent("Đang đo video cuối.");
    expect(screen.getByTestId("fq-lock")).toBeDisabled();

    current = passingMachine({ version: 2, gate: "pass", unchanged_gate: "pass", locked_version: 1, locked_gate: "pass" });
    cleanupAndRender();
    expect(await screen.findByTestId("fq-blockers")).toHaveTextContent("Không có thay đổi so với v1");
    expect(screen.getByTestId("fq-lock")).toBeDisabled();
    fireEvent.click(screen.getByTestId("fq-gate-pick-pass_with_notes"));
    expect(screen.getByTestId("fq-lock")).toBeEnabled();
  });

  it("shows the Creator's locked decision beside the machine's suggestion it overrode", async () => {
    const base = screenState();
    if (!base.document) throw new Error("the base state has a document");
    current = screenState({
      status: "locked",
      locked_version: 1,
      locked_gate: "pass",
      can_continue: true,
      continue_blocker: "",
      gate: "pass",
      document: { ...base.document, status: "locked", decision: { ...base.document.decision, gate: "pass", machine_gate: "fail" } },
      versions: [{ version: 1, gate: "pass", machine_gate: "fail", note: "", locked_at: "2026-12-06T09:00:00Z" }],
    });
    renderPage();
    expect(await screen.findByTestId("fq-gate-decided")).toHaveTextContent("Creator chốt: Đạt");
    expect(screen.getByTestId("fq-gate-chip")).toHaveTextContent("Máy đề xuất: Không đạt");
    expect(screen.getByTestId("fq-locked")).toHaveTextContent("Đã chốt v1 · Đạt (máy đề xuất Không đạt)");
    expect(screen.getByTestId("fq-gate-pick-pass")).toBeChecked();
    expect(screen.getByTestId("fq-gate-pick-fail")).toBeDisabled();
  });

  it("offers step 21 and the unlock once a passing version is locked", async () => {
    current = screenState({
      status: "locked",
      locked_version: 1,
      locked_gate: "pass_with_notes",
      can_continue: true,
      continue_blocker: "",
      gate: "pass_with_notes",
      blockers: [],
      error_count: 0,
      pending_count: 0,
    });
    const unlock = vi.spyOn(apiClient, "unlockFinalQc").mockImplementation(async () => (current = screenState({ version: 2, locked_version: 1, locked_gate: "pass_with_notes", continue_blocker: "reopened" })));
    renderPage();
    expect(await screen.findByTestId("fq-locked")).toHaveTextContent("Đã chốt v1 · Đạt kèm ghi chú");
    expect(screen.getByTestId("fq-step21")).toHaveTextContent("Bước 21 đã mở");
    expect(screen.getByTestId("fq-download-report").getAttribute("href")).toMatch(/documents\/final-qc-report\.md$/);
    expect(screen.queryByTestId("fq-lock")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("fq-unlock"));
    fireEvent.click(screen.getByTestId("fq-unlock-dialog-confirm"));
    await waitFor(() => expect(unlock).toHaveBeenCalledWith("p1"));
    expect(await screen.findByTestId("fq-step21-reason")).toHaveTextContent("QC đang mở khoá để sửa");
    expect(screen.getByTestId("fq-gate-next")).toBeDisabled();
  });

  it("goes to step 21 from a passing locked version", async () => {
    current = screenState({ status: "locked", locked_version: 1, locked_gate: "pass", can_continue: true, continue_blocker: "", gate: "pass", blockers: [] });
    renderPage();
    fireEvent.click(await screen.findByTestId("fq-gate-next"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/delivery");
  });

  it("keeps step 21 closed in the step menu until the final QC passes and is current", async () => {
    vi.spyOn(apiClient, "getStory").mockResolvedValue({ status: "approved" } as never);
    vi.spyOn(apiClient, "getResearch").mockResolvedValue({ gate: { resolved: true } } as never);
    vi.spyOn(apiClient, "getBeats").mockResolvedValue({ status: "approved" } as never);
    vi.spyOn(apiClient, "getScript").mockResolvedValue({ status: "approved" } as never);
    vi.spyOn(apiClient, "getScriptLock").mockResolvedValue({ lockedVersion: 1 } as never);
    const locked = { locked_version: 1, can_continue: true } as never;
    for (const name of [
      "getVisualConcept",
      "getVisualPlan",
      "getVisualSequence",
      "getStoryboard",
      "getAssetManifest",
      "getMotionSpec",
      "getAnimaticReview",
      "getAssetProduction",
      "getAnimationProduction",
      "getShotReview",
      "getEditManifest",
      "getSoundMix",
    ] as const) {
      vi.spyOn(apiClient, name).mockResolvedValue(locked);
    }
    current = screenState();
    renderPage();
    await waitFor(() => expect(screen.getByTestId("rail-step-20")).toHaveAttribute("data-status", "waiting"));
    expect(screen.getByTestId("rail-step-21")).toBeDisabled();
    expect(screen.getByTestId("rail-step-21")).toHaveAttribute("title", expect.stringContaining("mở sau khi QC cuối đạt ở bước 20"));
    expect(screen.getByTestId("fq-next-step")).toBeDisabled();
  });

  it("opens step 21 in the step menu once the final QC passes", async () => {
    vi.spyOn(apiClient, "getStory").mockResolvedValue({ status: "approved" } as never);
    vi.spyOn(apiClient, "getResearch").mockResolvedValue({ gate: { resolved: true } } as never);
    vi.spyOn(apiClient, "getBeats").mockResolvedValue({ status: "approved" } as never);
    vi.spyOn(apiClient, "getScript").mockResolvedValue({ status: "approved" } as never);
    vi.spyOn(apiClient, "getScriptLock").mockResolvedValue({ lockedVersion: 1 } as never);
    const locked = { locked_version: 1, can_continue: true } as never;
    for (const name of [
      "getVisualConcept",
      "getVisualPlan",
      "getVisualSequence",
      "getStoryboard",
      "getAssetManifest",
      "getMotionSpec",
      "getAnimaticReview",
      "getAssetProduction",
      "getAnimationProduction",
      "getShotReview",
      "getEditManifest",
      "getSoundMix",
    ] as const) {
      vi.spyOn(apiClient, name).mockResolvedValue(locked);
    }
    current = screenState({ status: "locked", locked_version: 1, locked_gate: "pass", can_continue: true, continue_blocker: "", gate: "pass", blockers: [] });
    renderPage();
    await waitFor(() => expect(screen.getByTestId("rail-step-20")).toHaveAttribute("data-status", "done"));
    expect(screen.getByTestId("rail-step-21")).toBeEnabled();
    expect(screen.getByTestId("fq-next-step")).toBeEnabled();
  });

  it("shows the error and a reload button when the step cannot be read", async () => {
    vi.spyOn(apiClient, "getFinalQc").mockRejectedValue(new apiClient.ApiError("hỏng rồi"));
    renderPage();
    expect(await screen.findByTestId("fq-load-error")).toHaveTextContent("hỏng rồi");
    expect(screen.getByTestId("fq-reload")).toBeInTheDocument();
  });
});

/** Replaces the page with a fresh one on the state now in `current`. */
function cleanupAndRender() {
  cleanup();
  renderPage();
}
