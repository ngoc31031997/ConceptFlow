import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { LockStepPage } from "../../src/pages/LockStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { LockBeat, ReviewFinding, ScriptLockState } from "../../src/api/client";
import type { Project } from "../../src/types";
import { installFakeAiBridge } from "../helpers/fakeAiBridge";

function Where() {
  const l = useLocation();
  return <span data-testid="where">{l.pathname + l.search}</span>;
}

const SECTIONS = [
  { key: "must", label: "Thông tin bắt buộc truyền đạt", roles: ["storyboard", "illustration"] },
  { key: "terms", label: "Thuật ngữ cần giải thích, tránh hiểu sai", roles: ["art_world", "storyboard", "voice"] },
  { key: "exact", label: "Phải giữ chính xác", roles: ["art_world", "illustration", "validate"] },
  { key: "free", label: "Được phép sáng tạo", roles: ["storyboard", "code"] },
  { key: "unsure", label: "Điểm chưa chắc, xử lý cẩn thận", roles: ["storyboard", "illustration", "validate"] },
];

function finding(id: string, over: Partial<ReviewFinding> = {}): ReviewFinding {
  return {
    id,
    source: "ai",
    group: "logic",
    groupLabel: "Logic và nhịp",
    state: "open",
    title: `Mục ${id}`,
    detail: `Chi tiết ${id}`,
    line: "",
    fix: "",
    handoff: null,
    research: false,
    why: "",
    ...over,
  };
}

function beat(key: string, number: number, over: Partial<LockBeat> = {}): LockBeat {
  return {
    key,
    number,
    fn: "Giải thích cơ chế",
    title: `Beat ${key}`,
    goal: `Mục tiêu ${key}`,
    written: true,
    status: "pending",
    mine: [],
    stale: false,
    lines: 2,
    note: { must: [`Bắt buộc ${key}`], terms: [], exact: [], free: [], unsure: [] },
    ...over,
  };
}

function baseState(over: Partial<ScriptLockState> = {}): ScriptLockState {
  return {
    scriptReady: true,
    reviewed: false,
    findings: [
      finding("m-review", { source: "machine", group: "final", groupLabel: "Nhất quán cuối", title: "AI chưa rà soát kịch bản này" }),
      finding("r1", { line: "b2.1", fix: "Câu thay thế." }),
      finding("r2", { handoff: { beat: "b2", section: "terms", text: "đáy quả là đầu đối diện cuống" } }),
      finding("m-link:F03", { source: "machine", group: "research", groupLabel: "Nhất quán với nghiên cứu", research: true, line: "b3.1" }),
      finding("m-must", { source: "machine", state: "ok", title: "Dữ kiện bắt buộc đều có trong lời thoại" }),
    ],
    openCount: 4,
    aiNotes: ["Nhịp ổn."],
    myNotes: [],
    glossary: [{ term: "ficin", say: "phi-xin", draw: "quầng sáng", avoid: "cảnh tiêu hoá", mine: false }],
    beats: [beat("b1", 1, { fn: "Hook", status: "approved" }), beat("b2", 2), beat("b3", 3, { fn: "Payoff", written: false })],
    conditions: [
      { ok: false, text: "Rà soát: không còn mục cần xử lý (còn 4)", blocking: false },
      { ok: true, text: "Rà soát bằng AI: đã xử lý", blocking: false },
      { ok: true, text: "Lời thoại: mọi beat đã duyệt", blocking: true },
      { ok: false, text: "Ghi chú bàn giao: mọi beat đã duyệt (còn 2 beat)", blocking: true },
    ],
    canLock: false,
    package: {
      topic: "Vì sao ong chết?",
      audience: "Người xem phổ thông",
      targetLabel: "4–5 phút",
      totalSeconds: 268,
      lines: 22,
      beats: 3,
      chain: [{ fn: "Hook", title: "Mở", next: "Sang hoa" }],
      facts: [{ id: "F01", type: "fact", link: "ok" }],
      hypotheses: 0,
      unmatched: 0,
      noSource: false,
    },
    handoff: { beats: 3, sections: { must: 2 }, glossary: 1 },
    sections: SECTIONS,
    versions: [],
    lockedVersion: 0,
    nextVersion: 1,
    draft: [],
    skippedResearch: false,
    ...over,
  };
}

/** Lock conditions with every line met: nothing to warn about, nothing blocking. */
const ALL_MET: apiClient.LockCondition[] = [
  { ok: true, text: "Rà soát: không còn mục cần xử lý", blocking: false },
  { ok: true, text: "Rà soát bằng AI: đã xử lý", blocking: false },
  { ok: true, text: "Lời thoại: mọi beat đã duyệt", blocking: true },
  { ok: true, text: "Ghi chú bàn giao: mọi beat đã duyệt", blocking: true },
];

let state: ScriptLockState;
let project: Project;

beforeEach(() => {
  state = baseState();
  project = { project_id: "p1", status: "draft", voice_language: "vi", scenes: [], flow_step: 3, run_state: "idle", video_output_mode: "long" } as Project;
  vi.spyOn(apiClient, "getLlmStatus").mockResolvedValue({ enabled: true, provider: "hive", reason: "", models: [{ id: "m1", label: "Model 1" }] });
  vi.spyOn(apiClient, "getProject").mockImplementation(async () => project);
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAuthoringState").mockResolvedValue({ topic: "", story: "", storyboard: "", code: "" });
  vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("no"));
  vi.spyOn(apiClient, "getScriptLock").mockImplementation(async () => state);
  vi.spyOn(apiClient, "getUnitImpact").mockResolvedValue([]);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({ defaultChannel: "api", stepChannels: {}, effective: { lock: "api" } });
});

function aiRun(over: Partial<apiClient.AiRun> = {}): apiClient.AiRun {
  return {
    id: "r1",
    project_id: "p1",
    label: "Rà soát",
    method: "POST",
    path: "/v1/projects/p1/script-lock/review",
    body: "",
    channel: "api",
    status: "running",
    prompt: "PROMPT",
    reply: "",
    preview: null,
    error: "",
    created_at: "2026-11-23T00:00:00Z",
    updated_at: "2026-11-23T00:00:00Z",
    ...over,
  };
}

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/lock"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/lock" element={<LockStepPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

async function ready() {
  renderPage();
  await screen.findByTestId("lock-review-card");
}

describe("LockStepPage", () => {
  it("opens on the review tab with the findings as the server says", async () => {
    await ready();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Rà soát và chốt kịch bản");
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Tiền kỳ · Nội dung · Bước 7/21");
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa chốt · 4 mục rà soát cần xử lý");
    expect(screen.getByTestId("finding-m-must")).toHaveAttribute("data-state", "ok");
    expect(screen.getByTestId("finding-r1")).toHaveAttribute("data-state", "open");
    expect(screen.getByTestId("lock-tab-review")).toHaveTextContent("4 cần xử lý");
    expect(screen.getByTestId("lock-review-run")).toHaveTextContent("Rà soát bằng AI");
  });

  it("filters the findings by group, and keeps the new groups in the chips with their labels", async () => {
    state = baseState({
      findings: [
        finding("e1", { group: "engagement", groupLabel: "Sức hút", title: "Cao trào chỉ tóm tắt" }),
        finding("p1", { group: "repetition", groupLabel: "Lặp ý", title: "Kết luận nói hai lần" }),
        finding("r1", { line: "b2.1" }),
      ],
    });
    renderPage();
    await screen.findByTestId("finding-e1");
    expect(screen.getByTestId("lock-group-chip-engagement")).toHaveTextContent("Sức hút · 1");
    expect(screen.getByTestId("lock-group-chip-repetition")).toHaveTextContent("Lặp ý · 1");
    expect(screen.getByTestId("lock-group-chip-jargon")).toHaveTextContent("Thuật ngữ khó · 0");
    fireEvent.click(screen.getByTestId("lock-group-chip-repetition"));
    expect(screen.getByTestId("finding-p1")).toBeInTheDocument();
    expect(screen.queryByTestId("finding-e1")).not.toBeInTheDocument();
    expect(screen.queryByTestId("finding-r1")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("lock-group-chip-engagement"));
    expect(screen.getByTestId("finding-e1")).toBeInTheDocument();
    expect(screen.queryByTestId("finding-p1")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("lock-group-chip-all"));
    expect(screen.getByTestId("finding-r1")).toBeInTheDocument();
  });

  it("says the step is closed until every beat's dialogue is approved", async () => {
    state = baseState({ scriptReady: false, findings: [] });
    renderPage();
    expect(await screen.findByTestId("lock-not-open")).toHaveTextContent("Duyệt lời thoại");
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa mở bước");
    expect(screen.queryByTestId("lock-tab-review")).not.toBeInTheDocument();
  });

  it("offers on each finding only what fits it", async () => {
    await ready();
    expect(screen.getByTestId("finding-apply-r1")).toBeInTheDocument();
    expect(screen.getByTestId("finding-open-line-r1")).toBeInTheDocument();
    expect(screen.queryByTestId("finding-handoff-r1")).not.toBeInTheDocument();
    expect(screen.getByTestId("finding-handoff-r2")).toBeInTheDocument();
    expect(screen.queryByTestId("finding-apply-r2")).not.toBeInTheDocument();
    expect(screen.getByTestId("finding-open-research-m-link:F03")).toBeInTheDocument();
    // A passed check offers nothing.
    expect(screen.queryByTestId("finding-accept-m-must")).not.toBeInTheDocument();
  });

  it("applies the suggestion of a finding through the server and shows what comes back", async () => {
    const apply = vi.spyOn(apiClient, "applyFinding").mockImplementation(async () => {
      state = baseState({ findings: state.findings.map((f) => (f.id === "r1" ? { ...f, state: "fixed" as const } : f)), openCount: 3 });
      return state;
    });
    vi.spyOn(apiClient, "getUnitImpact").mockResolvedValue([]);
    await ready();
    fireEvent.click(screen.getByTestId("finding-apply-r1"));
    fireEvent.click(await screen.findByTestId("lock-apply-dialog-confirm"));
    await waitFor(() => expect(apply).toHaveBeenCalledWith("p1", "r1"));
    await waitFor(() => expect(screen.getByTestId("finding-r1")).toHaveAttribute("data-state", "fixed"));
  });

  it("asks before applying a suggestion, saying the beat goes back to review, and sends nothing on cancel", async () => {
    const apply = vi.spyOn(apiClient, "applyFinding").mockImplementation(async () => state);
    const impact = vi.spyOn(apiClient, "getUnitImpact").mockResolvedValue(["Ghi chú bàn giao của beat b2"]);
    await ready();
    fireEvent.click(screen.getByTestId("finding-apply-r1"));
    const dialog = await screen.findByTestId("lock-apply-dialog");
    expect(dialog).toHaveTextContent("Thay câu b2.1 bằng gợi ý?");
    expect(screen.getByTestId("lock-apply-dialog-fix")).toHaveTextContent("Câu thay thế.");
    expect(screen.getByTestId("lock-apply-dialog-effect")).toHaveTextContent("beat b2 quay về chờ duyệt");
    expect(await screen.findByTestId("lock-apply-dialog-impact")).toHaveTextContent("Ghi chú bàn giao của beat b2");
    expect(impact).toHaveBeenCalledWith("p1", { kind: "script_beat", key: "b2" });
    fireEvent.click(screen.getByTestId("lock-apply-dialog-cancel"));
    await waitFor(() => expect(screen.queryByTestId("lock-apply-dialog")).not.toBeInTheDocument());
    expect(apply).not.toHaveBeenCalled();
  });

  it("after a suggestion closes the step, says which beat waits for review and links to the line", async () => {
    vi.spyOn(apiClient, "applyFinding").mockImplementation(async () => {
      state = baseState({ scriptReady: false, findings: [] });
      return state;
    });
    vi.spyOn(apiClient, "getUnitImpact").mockResolvedValue([]);
    await ready();
    fireEvent.click(screen.getByTestId("finding-apply-r1"));
    fireEvent.click(await screen.findByTestId("lock-apply-dialog-confirm"));
    const notice = await screen.findByTestId("lock-applied-notice");
    expect(notice).toHaveTextContent("Đã thay câu b2.1 bằng gợi ý");
    expect(notice).toHaveTextContent("beat b2 đang chờ duyệt lại");
    expect(screen.getByTestId("lock-not-open")).toBeInTheDocument();
    fireEvent.click(within(notice).getByText("Mở câu đó"));
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/script?line=b2.1"));
  });

  it("accepts a finding in one click, with no dialog and no reason", async () => {
    const accept = vi.spyOn(apiClient, "acceptFinding").mockImplementation(async () => state);
    await ready();
    expect(screen.getByTestId("finding-accept-r2")).toHaveTextContent("Chấp nhận");
    fireEvent.click(screen.getByTestId("finding-accept-r2"));
    await waitFor(() => expect(accept).toHaveBeenCalledWith("p1", "r2", ""));
    expect(screen.queryByTestId("lock-accept")).not.toBeInTheDocument();
  });

  it("runs the AI review on the step's channel", async () => {
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun());
    await ready();
    expect(screen.getByTestId("lock-review-run")).toHaveTextContent("Rà soát bằng AI");
    fireEvent.click(screen.getByTestId("lock-review-run"));
    fireEvent.click(await screen.findByTestId("lock-review-dialog-run"));
    await waitFor(() =>
      expect(start).toHaveBeenCalledWith("authoring", "p1", {
        label: expect.any(String),
        request: expect.objectContaining({ method: "POST", path: "/v1/projects/p1/script-lock/review" }),
        channel: "api",
      }),
    );
  });

  it("calls the review a re-review once the script was reviewed", async () => {
    state = baseState({ reviewed: true });
    await ready();
    expect(screen.getByTestId("lock-review-run")).toHaveTextContent("Rà soát lại");
  });

  it("previews the review's findings before applying them", async () => {
    vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ channel: "manual", status: "waiting" }));
    const preview = { findings: [{ id: "r1", title: "Chuyển đột ngột", detail: "d", line: "b2.1", fix: "Câu mới." }], ai_notes: ["Nhịp ổn."] };
    vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(aiRun({ channel: "manual", status: "ready", reply: "{...}", preview }));
    const apply = vi.spyOn(apiClient, "applyAiRun").mockResolvedValue({ run: aiRun({ status: "applied" }), state });
    await ready();
    fireEvent.click(screen.getByTestId("lock-review-run"));
    fireEvent.click(await screen.findByTestId("lock-review-dialog-run-more"));
    fireEvent.click(screen.getByTestId("lock-review-dialog-run-manual"));
    fireEvent.click(await screen.findByTestId("lock-review-dialog-tab-reply"));
    fireEvent.change(screen.getByTestId("lock-review-dialog-reply"), { target: { value: "{...}" } });
    fireEvent.click(screen.getByTestId("lock-review-dialog-read"));
    expect(await screen.findByTestId("ai-run-preview")).toHaveTextContent("Chuyển đột ngột");
    expect(apply).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("lock-review-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalledWith("authoring", "p1", "r1"));
  });

  it("links 'Mở câu đó' to the script screen at that line", async () => {
    await ready();
    fireEvent.click(within(screen.getByTestId("finding-open-line-r1")).getByRole("button"));
    expect(await screen.findByTestId("where")).toHaveTextContent("/projects/p1/script?line=b2.1");
  });

  it("shows each beat's five handoff sections with the roles that read them", async () => {
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    expect(await screen.findByTestId("handoff-beat-b2")).toHaveTextContent("B2 · Giải thích cơ chế · Beat b2");
    expect(screen.getByTestId("handoff-b2-must")).toHaveTextContent("Bắt buộc b2");
    expect(screen.getByTestId("handoff-beat-b2")).toHaveTextContent("Điểm chưa chắc, xử lý cẩn thận");
    expect(screen.getByTestId("handoff-beat-b2")).toHaveTextContent("Storyboard");
    expect(screen.getByTestId("glossary-ficin")).toHaveTextContent("phi-xin");
    // A beat with no note offers to write one; a written one has the review bar.
    expect(screen.getByTestId("handoff-write-b3")).toBeInTheDocument();
    expect(screen.getByTestId("handoff-review-b2-approve")).toBeInTheDocument();
    // An approved note is folded into one line until it is opened.
    expect(screen.queryByTestId("handoff-review-b1-unapprove")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("handoff-expand-b1"));
    expect(screen.getByTestId("handoff-review-b1-unapprove")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("handoff-collapse-b1"));
    expect(screen.queryByTestId("handoff-review-b1-unapprove")).not.toBeInTheDocument();
  });

  it("queues the notes still to write on the AI queue, one item per beat, without calling the AI", async () => {
    const bridge = installFakeAiBridge({ queue: true });
    const generate = vi.spyOn(apiClient, "generateHandoff");
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    await waitFor(() => expect(screen.getByTestId("handoff-generate-more")).toBeEnabled());
    fireEvent.click(screen.getByTestId("handoff-generate-more"));
    await waitFor(() => expect(screen.getByTestId("handoff-generate-extension")).toBeEnabled());
    fireEvent.click(screen.getByTestId("handoff-generate-extension"));
    await waitFor(() => expect(bridge.queued).toHaveLength(1));
    const request = bridge.queued[0].item.request as { path: string; body: string };
    expect(request.path).toBe("/v1/projects/p1/script-lock/handoff/generate");
    expect(JSON.parse(request.body)).toEqual({ beat: "b3" });
    expect(await screen.findByTestId("handoff-queue-note")).toHaveTextContent("Đã thêm 1 beat vào hàng đợi AI");
    generate.mock.calls.forEach((call) => expect(call[2]).toEqual({ external: { mode: "describe" } }));
    bridge.remove();
  });

  it("does not offer the batch on the manual channel", async () => {
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    fireEvent.click(await screen.findByTestId("handoff-generate-more"));
    expect(screen.getByTestId("handoff-generate-manual")).toBeDisabled();
  });

  it("has the AI write the missing notes and offers to approve the ones waiting", async () => {
    const gen = vi.spyOn(apiClient, "generateHandoff").mockImplementation(async () => state);
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    fireEvent.click(await screen.findByTestId("handoff-generate"));
    await waitFor(() => expect(gen).toHaveBeenCalledWith("p1", "", expect.anything()));
    expect(screen.getByTestId("handoff-approve-all")).toBeEnabled();
  });

  it("writes one beat's note as a run and previews it with the glossary terms it adds", async () => {
    const path = "/v1/projects/p1/units/handoff_beat/b3/redo";
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ path, channel: "manual", status: "waiting" }));
    const preview = { beat: "b3", note: { must: ["Sung là chùm hoa"], terms: [], exact: [], free: [], unsure: [] }, terms: [{ term: "ficin", say: "phi-xin", draw: "quầng", avoid: "" }] };
    vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(aiRun({ path, channel: "manual", status: "ready", reply: "{}", preview }));
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    fireEvent.click(await screen.findByTestId("handoff-write-b3"));
    fireEvent.click(await screen.findByTestId("handoff-redo-b3-run-more"));
    fireEvent.click(screen.getByTestId("handoff-redo-b3-run-manual"));
    await waitFor(() =>
      expect(start).toHaveBeenCalledWith("authoring", "p1", {
        label: expect.any(String),
        request: expect.objectContaining({ method: "POST", path }),
        channel: "manual",
      }),
    );
    fireEvent.click(await screen.findByTestId("handoff-redo-b3-tab-reply"));
    fireEvent.change(screen.getByTestId("handoff-redo-b3-reply"), { target: { value: "{}" } });
    fireEvent.click(screen.getByTestId("handoff-redo-b3-read"));
    const shown = await screen.findByTestId("ai-run-preview");
    expect(shown).toHaveTextContent("Sung là chùm hoa");
    expect(shown).toHaveTextContent("ficin");
  });

  it("redoes a written note with the Creator's remark", async () => {
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ path: "/v1/projects/p1/units/handoff_beat/b2/redo" }));
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    fireEvent.click(await screen.findByTestId("handoff-review-b2-redo"));
    fireEvent.change(await screen.findByTestId("handoff-redo-b2-note"), { target: { value: " ngắn hơn " } });
    fireEvent.click(screen.getByTestId("handoff-redo-b2-run"));
    await waitFor(() =>
      expect(start).toHaveBeenCalledWith("authoring", "p1", {
        label: expect.any(String),
        request: expect.objectContaining({ path: "/v1/projects/p1/units/handoff_beat/b2/redo", body: JSON.stringify({ note: "ngắn hơn" }) }),
        channel: "api",
      }),
    );
  });

  it("asks the Creator to keep or redo a note whose dialogue changed", async () => {
    state = baseState({ beats: [beat("b1", 1, { stale: true, status: "approved" }), beat("b2", 2, { status: "approved" }), beat("b3", 3, { status: "approved" })] });
    const confirm = vi.spyOn(apiClient, "confirmHandoff").mockImplementation(async () => state);
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    expect(await screen.findByTestId("handoff-stale-b1")).toHaveTextContent("lời thoại đã đổi");
    expect(screen.queryByTestId("handoff-review-b1-approve")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("handoff-confirm-b1"));
    await waitFor(() => expect(confirm).toHaveBeenCalledWith("p1", "b1"));
  });

  it("saves a hand edit of a note's sections, one line per item", async () => {
    const edit = vi.spyOn(apiClient, "editUnit").mockResolvedValue({} as never);
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    fireEvent.click(await screen.findByTestId("handoff-review-b2-edit"));
    fireEvent.change(await screen.findByTestId("handoff-edit-b2-field-terms"), { target: { value: "một\nhai" } });
    fireEvent.click(screen.getByTestId("handoff-edit-b2-save"));
    await waitFor(() => expect(edit).toHaveBeenCalledWith("p1", expect.objectContaining({ kind: "handoff_beat", key: "b2" }), { terms: "một\nhai" }));
  });

  it("adds a glossary term from the dialog", async () => {
    const add = vi.spyOn(apiClient, "addGlossaryTerm").mockImplementation(async () => state);
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-handoff"));
    fireEvent.click(await screen.findByTestId("glossary-add"));
    expect(screen.getByTestId("glossary-save")).toBeDisabled();
    fireEvent.change(await screen.findByTestId("glossary-term"), { target: { value: "ostiole" } });
    fireEvent.change(screen.getByTestId("glossary-say"), { target: { value: "cửa quả" } });
    fireEvent.click(screen.getByTestId("glossary-save"));
    await waitFor(() => expect(add).toHaveBeenCalledWith("p1", { term: "ostiole", say: "cửa quả", draw: "", avoid: "" }));
  });

  it("keeps the lock button off, and says what is missing, until every blocking condition holds", async () => {
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-package"));
    expect(await screen.findByTestId("lock-conditions-card")).toHaveTextContent("còn 4");
    expect(screen.getByTestId("lock-conditions-card")).toHaveTextContent("còn 2 beat");
    expect(screen.getByTestId("lock-run")).toBeDisabled();
    expect(screen.getByTestId("lock-run")).toHaveTextContent("Chốt phiên bản v1");
    expect(screen.getByTestId("lock-package-a")).toHaveTextContent("mục tiêu 4–5 phút · ước tính 4:28");
    expect(screen.getByTestId("lock-package-b")).toHaveTextContent("1 thuật ngữ chung");
    expect(screen.getByTestId("lock-next")).toBeDisabled();
  });

  it("lets the Creator lock past open review findings after a confirm that names the warnings", async () => {
    state = baseState({
      canLock: true,
      openCount: 4,
      conditions: [
        { ok: false, text: "Rà soát: không còn mục cần xử lý (còn 4)", blocking: false },
        { ok: false, text: "Rà soát bằng AI: chưa chạy", blocking: false },
        { ok: true, text: "Lời thoại: mọi beat đã duyệt", blocking: true },
        { ok: true, text: "Ghi chú bàn giao: mọi beat đã duyệt", blocking: true },
      ],
    });
    const lock = vi.spyOn(apiClient, "lockScript").mockImplementation(async () => state);
    await ready();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("chỉ cảnh báo, không chặn chốt");
    fireEvent.click(screen.getByTestId("lock-tab-package"));
    const warnings = await screen.findAllByTestId("lock-condition-warning");
    expect(warnings[0]).toHaveTextContent("cảnh báo, không chặn chốt");
    expect(warnings[1]).toHaveTextContent("Rà soát bằng AI: chưa chạy");
    expect(screen.getByTestId("lock-run-hint")).toHaveTextContent("Chốt được, nhưng còn cảnh báo");
    const run = screen.getByTestId("lock-run");
    expect(run).toBeEnabled();
    fireEvent.click(run);
    expect(lock).not.toHaveBeenCalled();
    const listed = await screen.findByTestId("lock-confirm-warnings");
    expect(listed).toHaveTextContent("(còn 4)");
    expect(listed).toHaveTextContent("Rà soát bằng AI: chưa chạy");
    fireEvent.click(screen.getByTestId("confirm-modal-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", ""));
  });

  it("locks the first version straight away with the note typed", async () => {
    state = baseState({ canLock: true, openCount: 0, conditions: ALL_MET });
    const lock = vi.spyOn(apiClient, "lockScript").mockImplementation(async () => state);
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-package"));
    fireEvent.change(await screen.findByTestId("lock-note"), { target: { value: "bản đầu" } });
    fireEvent.click(screen.getByTestId("lock-run"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", "bản đầu"));
  });

  it("lists the draft against the locked version and confirms before locking the next one", async () => {
    state = baseState({
      canLock: true,
      openCount: 0,
      conditions: ALL_MET,
      lockedVersion: 1,
      nextVersion: 2,
      draft: ["Lời thoại · B2"],
      versions: [{ version: 1, lockedAt: "2026-10-22T10:00:00Z", note: "Chốt lần đầu" }],
    });
    const lock = vi.spyOn(apiClient, "lockScript").mockImplementation(async () => state);
    await ready();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("v1 đã chốt · bản nháp v2 có 1 thay đổi");
    fireEvent.click(screen.getByTestId("lock-tab-package"));
    expect(await screen.findByTestId("lock-draft")).toHaveTextContent("Lời thoại · B2");
    expect(screen.getByTestId("lock-history")).toHaveTextContent("Chốt lần đầu");
    fireEvent.click(screen.getByTestId("lock-run"));
    expect(lock).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByTestId("confirm-modal-confirm"));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("p1", ""));
  });

  it("hides the lock controls once locked and nothing changed", async () => {
    state = baseState({ canLock: true, openCount: 0, lockedVersion: 1, nextVersion: 2, versions: [{ version: 1, lockedAt: "2026-10-22T10:00:00Z", note: "x" }] });
    await ready();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Đã chốt v1");
    fireEvent.click(screen.getByTestId("lock-tab-package"));
    expect(await screen.findByTestId("lock-version-chip")).toHaveTextContent("v1 đã chốt");
    expect(screen.queryByTestId("lock-run")).not.toBeInTheDocument();
    expect(screen.getByTestId("lock-next")).toBeEnabled();
  });

  it("shows the reason an action failed", async () => {
    vi.spyOn(apiClient, "lockScript").mockRejectedValue(new apiClient.ApiError("chưa đủ điều kiện chốt", undefined, undefined, 409));
    state = baseState({ canLock: true, openCount: 0, conditions: ALL_MET });
    await ready();
    fireEvent.click(screen.getByTestId("lock-tab-package"));
    fireEvent.click(await screen.findByTestId("lock-run"));
    expect(await screen.findByTestId("lock-error")).toHaveTextContent("chưa đủ điều kiện chốt");
  });
});
