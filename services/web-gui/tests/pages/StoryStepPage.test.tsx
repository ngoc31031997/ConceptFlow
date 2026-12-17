import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { StoryStepPage } from "../../src/pages/StoryStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { Story, StoryFact, StoryState } from "../../src/api/client";
import type { Project } from "../../src/types";

vi.mock("../../src/hooks/useAiQueue", () => ({
  useAiQueue: () => ({
    available: true,
    providers: [],
    outdated: false,
    counts: { waiting: 0, running: 0, done: 0, failed: 0, paused: false },
    add: vi.fn(),
    items: {},
  }),
}));

const GENERATE_PATH = "/v1/projects/p1/story/generate";

function aiRun(over: Partial<apiClient.AiRun> = {}): apiClient.AiRun {
  return {
    id: "r1",
    project_id: "p1",
    label: "Viết câu chuyện",
    method: "POST",
    path: GENERATE_PATH,
    body: '{"note":""}',
    channel: "api",
    status: "running",
    prompt: "PROMPT STORY",
    reply: "",
    preview: null,
    error: "",
    created_at: "2026-11-23T00:00:00Z",
    updated_at: "2026-11-23T00:00:00Z",
    ...over,
  };
}

function Where() {
  return <span data-testid="where">{useLocation().pathname}</span>;
}

function arc(): apiClient.ArcBeat[] {
  return [
    { beat: "Hook", text: "Mở từ đĩa sung có xác ong.", facts: [] },
    { beat: "Cơ chế", text: "Sung là chùm hoa kín, ong chui vào và mất cánh.", facts: ["F01", "F02"] },
    { beat: "Payoff", text: "Ficin phân giải xác ong.", facts: ["F03"] },
  ];
}

function story(over: Partial<Story> = {}): Story {
  return {
    centralQuestion: "Vì sao ong chết trong quả sung?",
    coreAnswer: "Ong là cái giá của một quan hệ.",
    narrativeArc: arc(),
    creatorFields: [],
    angle: "",
    angleHook: "",
    angleTurn: "",
    promise: "",
    throughLine: "",
    angleOptions: [],
    arcBeforeAngle: false,
    status: "pending",
    updatedAt: "2026-10-24T10:00:00Z",
    ...over,
  };
}

function storyFact(id: string, over: Partial<StoryFact> = {}): StoryFact {
  return { id, claimVi: `Dữ kiện ${id}`, type: "fact", must: false, cited: true, link: "ok", ...over };
}

function baseState(over: Partial<StoryState> = {}): StoryState {
  const s = "story" in over ? over.story : story();
  return {
    status: s?.status ?? "pending",
    story: s ?? null,
    facts: [storyFact("F01", { must: true }), storyFact("F02"), storyFact("F03", { type: "hypothesis" })],
    brief: { audience: "Học sinh cấp 3", durationSeconds: 360, tone: "Ấm, tò mò", learningObjectives: ["Hiểu quan hệ sung và ong"], avoid: ["Thuật ngữ nặng"] },
    briefApproved: true,
    researchResolved: true,
    researchSkipped: false,
    briefStale: false,
    researchStale: false,
    ...over,
  };
}

let state: StoryState;
let project: Project;

beforeEach(() => {
  state = baseState();
  project = { project_id: "p1", status: "draft", voice_language: "vi", scenes: [], flow_step: 2, run_state: "idle", video_output_mode: "long" } as Project;
  vi.spyOn(apiClient, "getLlmStatus").mockResolvedValue({
    enabled: true,
    provider: "hive",
    reason: "",
    models: [{ id: "m1", label: "Model 1" }],
  });
  vi.spyOn(apiClient, "getProject").mockImplementation(async () => project);
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAuthoringState").mockResolvedValue({ topic: "", story: "", storyboard: "", code: "" });
  vi.spyOn(apiClient, "getStory").mockImplementation(async () => state);
  vi.spyOn(apiClient, "getUnitImpact").mockResolvedValue([]);
  vi.spyOn(apiClient, "listAiRuns").mockResolvedValue([]);
  vi.spyOn(apiClient, "getAiChannelSetting").mockResolvedValue({
    defaultChannel: "api",
    stepChannels: {},
    effective: { story: "api" },
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/story"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/story" element={<StoryStepPage />} />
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
  await screen.findByTestId("story-card");
}

describe("StoryStepPage", () => {
  it("shows the input, the three fields of the story and the approval", async () => {
    await ready();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Xây dựng câu chuyện");
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Tiền kỳ · Nội dung · Bước 4/21");
    expect(screen.getByTestId("rail-step-4")).toHaveAttribute("aria-current", "step");
    expect(screen.getByTestId("story-input-summary")).toHaveTextContent("Brief đã duyệt · 3 dữ kiện đang giữ");
    expect(screen.getByTestId("story-field-central_question")).toHaveTextContent("Vì sao ong chết trong quả sung?");
    expect(screen.getByTestId("story-field-core_answer")).toHaveTextContent("Ong là cái giá của một quan hệ.");
    const beats = screen.getByTestId("story-arc").querySelectorAll("li");
    expect(beats).toHaveLength(3);
    expect(beats[1]).toHaveTextContent("Cơ chế");
    expect(beats[1]).toHaveTextContent("F01");
    expect(beats[1]).toHaveTextContent("F02");
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chờ bạn duyệt câu chuyện");
    expect(screen.queryByTestId("story-stale")).not.toBeInTheDocument();
  });

  it("tags a field the Creator wrote", async () => {
    state = baseState({ story: story({ creatorFields: ["core_answer"] }) });
    await ready();
    expect(screen.getByTestId("story-mine-core_answer")).toHaveTextContent("Bạn viết");
    expect(screen.queryByTestId("story-mine-central_question")).not.toBeInTheDocument();
  });

  it("says the brief or the facts changed since the story was written", async () => {
    state = baseState({ briefStale: true, researchStale: true });
    await ready();
    expect(screen.getByTestId("story-stale")).toHaveTextContent("Brief và bảng dữ kiện đã đổi");
  });

  it("reads the input again from the server each time the dialog opens", async () => {
    await ready();
    const get = vi.mocked(apiClient.getStory);
    const before = get.mock.calls.length;
    fireEvent.click(screen.getByTestId("story-input-open"));
    expect(await screen.findByTestId("story-input-dialog")).toBeInTheDocument();
    await waitFor(() => expect(get.mock.calls.length).toBeGreaterThan(before));
    const brief = await screen.findByTestId("story-input-brief");
    expect(brief).toHaveTextContent("Học sinh cấp 3");
    expect(brief).toHaveTextContent("Hiểu quan hệ sung và ong");
    expect(screen.getByTestId("story-input-facts")).toHaveTextContent("Dữ kiện F02");
  });

  it("says there are no facts when the research step was skipped", async () => {
    state = baseState({ researchSkipped: true, facts: [] });
    await ready();
    expect(screen.getByTestId("story-input-summary")).toHaveTextContent("bước Nghiên cứu đã bỏ qua");
    fireEvent.click(screen.getByTestId("story-input-open"));
    expect(await screen.findByTestId("story-input-no-facts")).toHaveTextContent("không có dữ kiện");
  });

  it("lets the Creator pick the model the story step runs on", async () => {
    await ready();
    expect(await screen.findByTestId("story-model-field")).toHaveTextContent("Model AI cho bước Câu chuyện");
  });

  it("says what the step waits for while the brief or the research is not done", async () => {
    state = baseState({ briefApproved: true, researchResolved: false, story: null, brief: null });
    await ready();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa mở bước");
    expect(screen.getByTestId("story-not-open")).toHaveTextContent("Duyệt bảng dữ kiện hoặc bỏ qua bước Nghiên cứu");
    expect(screen.queryByTestId("story-generate")).not.toBeInTheDocument();
    expect(screen.queryByTestId("story-write-by-hand")).not.toBeInTheDocument();
  });

  it("lets the AI write the story when none exists yet, previews it and stores it only on apply", async () => {
    state = baseState({ story: null });
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ channel: "manual", status: "waiting" }));
    const preview = {
      central_question: "Câu hỏi mới?",
      core_answer: "Đáp án mới.",
      narrative_arc: [{ beat: "Hook", text: "Mở đầu mới.", facts: ["F01"] }],
    };
    const reply = vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(aiRun({ channel: "manual", status: "ready", reply: "{...}", preview }));
    const apply = vi.spyOn(apiClient, "applyAiRun").mockImplementation(async () => {
      state = baseState();
      return { run: aiRun({ channel: "manual", status: "applied" }), state: story() };
    });
    await ready();
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa có câu chuyện");
    expect(screen.getByTestId("story-approve")).toBeDisabled();
    fireEvent.click(screen.getByTestId("story-generate"));
    expect(await screen.findByTestId("story-run-dialog")).toHaveTextContent("Ô bạn tự viết được giữ nguyên");
    fireEvent.click(await screen.findByTestId("story-run-dialog-run-more"));
    fireEvent.click(screen.getByTestId("story-run-dialog-run-manual"));
    await waitFor(() =>
      expect(start).toHaveBeenCalledWith("authoring", "p1", {
        label: expect.any(String),
        request: expect.objectContaining({ method: "POST", path: GENERATE_PATH, body: JSON.stringify({ note: "" }) }),
        channel: "manual",
      }),
    );
    expect(await screen.findByTestId("story-run-dialog-prompt")).toHaveTextContent("PROMPT STORY");
    fireEvent.click(screen.getByTestId("story-run-dialog-tab-reply"));
    fireEvent.change(screen.getByTestId("story-run-dialog-reply"), { target: { value: "{...}" } });
    fireEvent.click(screen.getByTestId("story-run-dialog-read"));
    await waitFor(() => expect(reply).toHaveBeenCalledWith("authoring", "p1", "r1", "{...}"));
    const shown = await screen.findByTestId("ai-run-preview");
    expect(shown).toHaveTextContent("Câu hỏi mới?");
    expect(shown).toHaveTextContent("Mở đầu mới.");
    expect(apply).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("story-run-dialog-apply"));
    await waitFor(() => expect(apply).toHaveBeenCalledWith("authoring", "p1", "r1"));
    await waitFor(() => expect(screen.getByTestId("story-field-central_question")).toHaveTextContent("Vì sao ong chết trong quả sung?"));
  });

  it("edits the core answer by hand in a dialog and saves only its text", async () => {
    const edit = vi.spyOn(apiClient, "editStory").mockImplementation(async () => {
      state = baseState({ story: story({ coreAnswer: "Đáp án mới", creatorFields: ["core_answer"] }) });
      return state.story as Story;
    });
    await ready();
    fireEvent.click(screen.getByTestId("story-edit-core_answer"));
    const box = await screen.findByTestId("story-edit-answer-dialog-field");
    expect(box).toHaveValue("Ong là cái giá của một quan hệ.");
    fireEvent.change(box, { target: { value: "Đáp án mới" } });
    fireEvent.click(screen.getByTestId("story-edit-answer-dialog-save"));
    await waitFor(() => expect(edit).toHaveBeenCalledWith("p1", { coreAnswer: "Đáp án mới" }));
    await waitFor(() => expect(screen.getByTestId("story-mine-core_answer")).toBeInTheDocument());
  });

  it("edits the arc beat by beat: change, move, add and remove", async () => {
    const edit = vi.spyOn(apiClient, "editStory").mockResolvedValue(story());
    await ready();
    fireEvent.click(screen.getByTestId("story-edit-narrative_arc"));
    await screen.findByTestId("story-arc-edit");
    expect(screen.getByTestId("story-arc-beat-1")).toHaveValue("Cơ chế");
    expect(screen.getByTestId("story-arc-facts-1")).toHaveValue("F01, F02");
    fireEvent.change(screen.getByTestId("story-arc-beat-0"), { target: { value: "Mở đầu" } });
    fireEvent.click(screen.getByTestId("story-arc-down-0"));
    fireEvent.click(screen.getByTestId("story-arc-remove-2"));
    fireEvent.click(screen.getByTestId("story-arc-add"));
    fireEvent.change(screen.getByTestId("story-arc-beat-2"), { target: { value: "Kết" } });
    fireEvent.change(screen.getByTestId("story-arc-text-2"), { target: { value: "Trả lời câu hỏi" } });
    fireEvent.change(screen.getByTestId("story-arc-facts-2"), { target: { value: "f3" } });
    fireEvent.click(screen.getByTestId("story-arc-edit-save"));
    await waitFor(() =>
      expect(edit).toHaveBeenCalledWith("p1", {
        narrativeArc: [
          { beat: "Cơ chế", text: "Sung là chùm hoa kín, ong chui vào và mất cánh.", facts: ["F01", "F02"] },
          { beat: "Mở đầu", text: "Mở từ đĩa sung có xác ong.", facts: [] },
          { beat: "Kết", text: "Trả lời câu hỏi", facts: ["F3"] },
        ],
      }),
    );
  });

  it("does not save an arc that was not changed", async () => {
    const edit = vi.spyOn(apiClient, "editStory").mockResolvedValue(story());
    await ready();
    fireEvent.click(screen.getByTestId("story-edit-narrative_arc"));
    await screen.findByTestId("story-arc-edit");
    fireEvent.click(screen.getByTestId("story-arc-edit-save"));
    await waitFor(() => expect(screen.queryByTestId("story-arc-edit")).not.toBeInTheDocument());
    expect(edit).not.toHaveBeenCalled();
  });

  it("shows why a hand edit was refused and keeps the dialog open", async () => {
    vi.spyOn(apiClient, "editStory").mockRejectedValue(new apiClient.ApiError("dữ kiện F09 không có trong bảng dữ kiện"));
    await ready();
    fireEvent.click(screen.getByTestId("story-edit-narrative_arc"));
    await screen.findByTestId("story-arc-edit");
    fireEvent.change(screen.getByTestId("story-arc-facts-0"), { target: { value: "F09" } });
    fireEvent.click(screen.getByTestId("story-arc-edit-save"));
    expect(await screen.findByText(/F09 không có trong bảng dữ kiện/)).toBeInTheDocument();
    expect(screen.getByTestId("story-arc-edit")).toBeInTheDocument();
  });

  it("writes the story by hand when the Creator starts from nothing", async () => {
    state = baseState({ story: null });
    const edit = vi.spyOn(apiClient, "editStory").mockImplementation(async () => {
      state = baseState({ story: story({ centralQuestion: "Câu hỏi của tôi?", creatorFields: ["central_question"] }) });
      return state.story as Story;
    });
    await ready();
    fireEvent.click(screen.getByTestId("story-write-by-hand"));
    fireEvent.change(await screen.findByTestId("story-edit-question-dialog-field"), { target: { value: "Câu hỏi của tôi?" } });
    fireEvent.click(screen.getByTestId("story-edit-question-dialog-save"));
    await waitFor(() => expect(edit).toHaveBeenCalledWith("p1", { centralQuestion: "Câu hỏi của tôi?" }));
    await waitFor(() => expect(screen.getByTestId("story-mine-central_question")).toBeInTheDocument());
  });

  it("has the AI redo the whole story with the Creator's note", async () => {
    const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ body: '{"note":"ngắn hơn"}' }));
    await ready();
    fireEvent.click(screen.getByTestId("story-redo-all"));
    fireEvent.change(await screen.findByTestId("story-run-dialog-note"), { target: { value: " ngắn hơn " } });
    fireEvent.click(screen.getByTestId("story-run-dialog-run"));
    await waitFor(() =>
      expect(start).toHaveBeenCalledWith("authoring", "p1", {
        label: expect.any(String),
        request: expect.objectContaining({ method: "POST", path: GENERATE_PATH, body: JSON.stringify({ note: "ngắn hơn" }) }),
        channel: "api",
      }),
    );
    expect(await screen.findByTestId("story-run-dialog-status")).toHaveTextContent("Đang gọi API");
  });

  it("approves the story, then lets the Creator take the approval back and move on", async () => {
    const approve = vi.spyOn(apiClient, "approveStory").mockImplementation(async () => {
      state = baseState({ story: story({ status: "approved" }) });
      return state.story as Story;
    });
    vi.spyOn(apiClient, "unapproveStory").mockImplementation(async () => {
      state = baseState();
      return state.story as Story;
    });
    await ready();
    expect(screen.getByTestId("story-next")).toBeDisabled();
    fireEvent.click(screen.getByTestId("story-approve"));
    await waitFor(() => expect(approve).toHaveBeenCalledWith("p1"));
    await waitFor(() => expect(screen.getByTestId("story-unapprove")).toBeInTheDocument());
    expect(screen.getByTestId("step-strip")).toHaveTextContent("Câu chuyện đã duyệt");
    fireEvent.click(screen.getByTestId("story-next"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/beats");
  });

  it("shows why the approval was refused", async () => {
    vi.spyOn(apiClient, "approveStory").mockRejectedValue(new apiClient.ApiError("còn trống Mạch kể"));
    await ready();
    fireEvent.click(screen.getByTestId("story-approve"));
    expect(await screen.findByTestId("story-error")).toHaveTextContent("còn trống Mạch kể");
  });

  it("shows why an AI run failed to start", async () => {
    state = baseState({ story: null });
    vi.spyOn(apiClient, "startAiRun").mockRejectedValue(new apiClient.ApiError("bước Câu chuyện chưa sẵn sàng"));
    await ready();
    fireEvent.click(screen.getByTestId("story-generate"));
    fireEvent.click(await screen.findByTestId("story-run-dialog-run"));
    expect(await screen.findByTestId("story-run-dialog-error")).toHaveTextContent("chưa sẵn sàng");
  });

  it("shows the open run as a pill next to the button", async () => {
    vi.mocked(apiClient.listAiRuns).mockResolvedValue([aiRun({ status: "ready", preview: {} })]);
    await ready();
    fireEvent.click(await screen.findByTestId("story-ai-run"));
    expect(await screen.findByTestId("story-run-dialog")).toBeInTheDocument();
  });

  it("keeps the approval at the foot of the story card", async () => {
    await ready();
    const card = screen.getByTestId("story-card");
    expect(card).toContainElement(screen.getByTestId("story-approve"));
    expect(card).toContainElement(screen.getByTestId("story-input-open"));
    expect(screen.queryByTestId("story-approve-card")).not.toBeInTheDocument();
  });

  describe("angle", () => {
    const ANGLES_PATH = "/v1/projects/p1/story/angles";

    function option(id: string, over: Partial<apiClient.AngleOption> = {}): apiClient.AngleOption {
      return {
        id,
        angle: `Góc ${id}`,
        hook: `Mở bằng cảnh ${id}`,
        throughLine: `Sợi chỉ ${id}`,
        promise: `Lời hứa ${id}`,
        turn: `Ngoặt ${id}`,
        facts: ["F01"],
        ...over,
      };
    }

    function chosen(o: apiClient.AngleOption, over: Partial<Story> = {}): Partial<Story> {
      return { angle: o.angle, angleHook: o.hook, angleTurn: o.turn, promise: o.promise, throughLine: o.throughLine, ...over };
    }

    it("shows an old story without an angle as before, with the angle block saying none is chosen", async () => {
      await ready();
      expect(screen.getByTestId("story-angle-none")).toHaveTextContent("Chưa chọn góc kể");
      expect(screen.queryByTestId("story-angle-current")).not.toBeInTheDocument();
      expect(screen.queryByTestId("story-angle-options")).not.toBeInTheDocument();
      expect(screen.queryByTestId("story-arc-before-angle")).not.toBeInTheDocument();
      expect(screen.getByTestId("story-field-central_question")).toHaveTextContent("Vì sao ong chết trong quả sung?");
      expect(screen.getByTestId("story-approve")).toBeEnabled();
    });

    it("runs the AI for angles, previews the options and stores only the options on apply", async () => {
      const start = vi.spyOn(apiClient, "startAiRun").mockResolvedValue(aiRun({ path: ANGLES_PATH, channel: "manual", status: "waiting" }));
      const preview = {
        angle_options: [
          { id: "a1", angle: "Kể qua vụ mất tiền", hook: "Một tài khoản bị mở", through_line: "Chiếc chìa khoá", promise: "Hiểu vì sao", turn: "Mật khẩu đoán được", facts: ["F01"] },
        ],
      };
      vi.spyOn(apiClient, "replyAiRun").mockResolvedValue(aiRun({ path: ANGLES_PATH, channel: "manual", status: "ready", reply: "{...}", preview }));
      const apply = vi.spyOn(apiClient, "applyAiRun").mockImplementation(async () => {
        state = baseState({ story: story({ angleOptions: [option("a1", { angle: "Kể qua vụ mất tiền" })] }) });
        return { run: aiRun({ path: ANGLES_PATH, channel: "manual", status: "applied" }), state: story() };
      });
      await ready();
      fireEvent.click(screen.getByTestId("story-angle-run"));
      expect(await screen.findByTestId("story-angle-run-dialog")).toHaveTextContent("Đề xuất không đổi gì");
      fireEvent.click(await screen.findByTestId("story-angle-run-dialog-run-more"));
      fireEvent.click(screen.getByTestId("story-angle-run-dialog-run-manual"));
      await waitFor(() =>
        expect(start).toHaveBeenCalledWith("authoring", "p1", {
          label: expect.any(String),
          request: expect.objectContaining({ method: "POST", path: ANGLES_PATH, body: JSON.stringify({ note: "" }) }),
          channel: "manual",
        }),
      );
      fireEvent.click(await screen.findByTestId("story-angle-run-dialog-tab-reply"));
      fireEvent.change(screen.getByTestId("story-angle-run-dialog-reply"), { target: { value: "{...}" } });
      fireEvent.click(screen.getByTestId("story-angle-run-dialog-read"));
      const shown = await screen.findByTestId("ai-run-preview");
      expect(shown).toHaveTextContent("Kể qua vụ mất tiền");
      expect(shown).toHaveTextContent("Chiếc chìa khoá");
      expect(apply).not.toHaveBeenCalled();
      expect(screen.queryByTestId("story-angle-options")).not.toBeInTheDocument();
      fireEvent.click(screen.getByTestId("story-angle-run-dialog-apply"));
      await waitFor(() => expect(apply).toHaveBeenCalledWith("authoring", "p1", "r1"));
      expect(await screen.findByTestId("story-angle-option-a1")).toHaveTextContent("Kể qua vụ mất tiền");
      expect(screen.getByTestId("story-angle-none")).toBeInTheDocument();
    });

    it("chooses an option without asking when nothing depends on the story", async () => {
      state = baseState({ story: story({ narrativeArc: [], angleOptions: [option("a1"), option("a2")] }) });
      const choose = vi.spyOn(apiClient, "chooseStoryAngle").mockImplementation(async () => {
        state = baseState({ story: story({ narrativeArc: [], angleOptions: [option("a1"), option("a2")], ...chosen(option("a2")) }) });
        return state;
      });
      await ready();
      fireEvent.click(screen.getByTestId("story-angle-choose-a2"));
      await waitFor(() => expect(choose).toHaveBeenCalledWith("p1", { option: "a2" }));
      expect(screen.queryByTestId("story-angle-confirm")).not.toBeInTheDocument();
      expect(await screen.findByTestId("story-angle-current")).toHaveTextContent("Góc a2");
      expect(screen.getByTestId("story-angle-current")).toHaveTextContent("Sợi chỉ a2");
      expect(screen.getByTestId("story-angle-current")).toHaveTextContent("Lời hứa a2");
      expect(screen.getByTestId("story-angle-chosen")).toHaveTextContent("a2");
      expect(screen.getByTestId("story-angle-option-a2")).toHaveTextContent("Đang dùng");
      expect(screen.queryByTestId("story-angle-choose-a2")).not.toBeInTheDocument();
    });

    it("asks before changing the angle of an approved story and lists what goes back", async () => {
      state = baseState({ story: story({ status: "approved", angleOptions: [option("a1"), option("a2")], ...chosen(option("a1")) }) });
      const choose = vi.spyOn(apiClient, "chooseStoryAngle").mockImplementation(async () => {
        state = baseState({ story: story({ status: "pending", angleOptions: [option("a1"), option("a2")], ...chosen(option("a2")) }) });
        return state;
      });
      await ready();
      fireEvent.click(screen.getByTestId("story-angle-choose-a2"));
      const dialog = await screen.findByTestId("story-angle-confirm");
      expect(dialog).toHaveTextContent("Góc a1");
      expect(dialog).toHaveTextContent("Góc a2");
      expect(screen.getByTestId("story-angle-confirm-impact")).toHaveTextContent("về lại chờ duyệt");
      expect(screen.getByTestId("story-angle-confirm-impact")).toHaveTextContent("hiện “cũ”");
      expect(choose).not.toHaveBeenCalled();
      fireEvent.click(screen.getByTestId("story-angle-confirm-cancel"));
      await waitFor(() => expect(screen.queryByTestId("story-angle-confirm")).not.toBeInTheDocument());
      expect(choose).not.toHaveBeenCalled();
      fireEvent.click(screen.getByTestId("story-angle-choose-a2"));
      fireEvent.click(await screen.findByTestId("story-angle-confirm-ok"));
      await waitFor(() => expect(choose).toHaveBeenCalledWith("p1", { option: "a2" }));
      await waitFor(() => expect(screen.getByTestId("story-angle-current")).toHaveTextContent("Góc a2"));
      expect(screen.getByTestId("step-strip")).toHaveTextContent("Chờ bạn duyệt");
    });

    it("writes the angle by hand and sends every field, a blank one clearing it", async () => {
      const choose = vi.spyOn(apiClient, "chooseStoryAngle").mockImplementation(async () => {
        state = baseState({ story: story({ angle: "Góc của tôi", throughLine: "Sợi chỉ của tôi", creatorFields: ["angle", "through_line"] }) });
        return state;
      });
      await ready();
      fireEvent.click(screen.getByTestId("story-angle-write"));
      expect(await screen.findByTestId("story-angle-edit")).toBeInTheDocument();
      fireEvent.change(screen.getByTestId("story-angle-edit-angle"), { target: { value: "Góc của tôi" } });
      fireEvent.change(screen.getByTestId("story-angle-edit-throughLine"), { target: { value: "Sợi chỉ của tôi" } });
      fireEvent.click(screen.getByTestId("story-angle-edit-save"));
      await waitFor(() =>
        expect(choose).toHaveBeenCalledWith("p1", {
          fields: { angle: "Góc của tôi", hook: "", throughLine: "Sợi chỉ của tôi", promise: "", turn: "" },
        }),
      );
      await waitFor(() => expect(screen.queryByTestId("story-angle-edit")).not.toBeInTheDocument());
      expect(screen.getByTestId("story-angle-current")).toHaveTextContent("Góc của tôi");
      expect(screen.getByTestId("story-mine-angle")).toBeInTheDocument();
    });

    it("shows the impact inside the hand-edit dialog of an approved story and keeps it open on an error", async () => {
      state = baseState({ story: story({ status: "approved", ...chosen(option("a1")) }) });
      vi.spyOn(apiClient, "chooseStoryAngle").mockRejectedValue(new apiClient.ApiError("góc dài quá"));
      await ready();
      fireEvent.click(screen.getByTestId("story-angle-edit-open"));
      expect(await screen.findByTestId("story-angle-edit-impact")).toHaveTextContent("về lại chờ duyệt");
      fireEvent.change(screen.getByTestId("story-angle-edit-angle"), { target: { value: "Góc khác" } });
      fireEvent.click(screen.getByTestId("story-angle-edit-save"));
      expect(await screen.findByRole("alert")).toHaveTextContent("góc dài quá");
      expect(screen.getByTestId("story-angle-edit")).toBeInTheDocument();
    });

    it("says the arc was written before the angle and offers to rewrite it", async () => {
      state = baseState({ story: story({ arcBeforeAngle: true, ...chosen(option("a1")) }) });
      await ready();
      expect(screen.getByTestId("story-arc-before-angle")).toHaveTextContent("viết trước khi đổi góc");
      expect(screen.queryByTestId("story-arc-angle")).not.toBeInTheDocument();
      fireEvent.click(screen.getByTestId("story-arc-rewrite"));
      expect(await screen.findByTestId("story-run-dialog")).toBeInTheDocument();
    });

    it("names the angle the arc was written from", async () => {
      state = baseState({ story: story(chosen(option("a1"))) });
      await ready();
      expect(screen.getByTestId("story-arc-angle")).toHaveTextContent("Góc a1");
    });

    it("offers to write the story from the chosen angle while its three fields are still empty", async () => {
      const o = option("a1");
      state = baseState({ story: story(chosen(o, { centralQuestion: "", coreAnswer: "", narrativeArc: [], angleOptions: [o] })) });
      await ready();
      expect(screen.getByTestId("step-strip")).toHaveTextContent("Chưa có câu chuyện");
      expect(screen.getByTestId("story-not-written")).toHaveTextContent("Đã chọn góc");
      expect(screen.queryByTestId("story-redo-all")).not.toBeInTheDocument();
      expect(screen.queryByTestId("story-field-central_question")).not.toBeInTheDocument();
      expect(screen.getByTestId("story-write-by-hand")).toBeInTheDocument();
      expect(screen.getByTestId("story-approve")).toBeDisabled();
      const write = screen.getByTestId("story-generate");
      expect(write).toHaveTextContent("Viết câu chuyện theo góc này");
      fireEvent.click(write);
      const dialog = await screen.findByTestId("story-run-dialog");
      expect(dialog).toHaveTextContent("Viết câu chuyện theo góc này");
      expect(dialog).toHaveTextContent("theo góc kể đã chọn");
    });

    it("offers to write the story when only angle options were proposed", async () => {
      state = baseState({ story: story({ centralQuestion: "", coreAnswer: "", narrativeArc: [], angleOptions: [option("a1")] }) });
      await ready();
      expect(screen.getByTestId("story-generate")).toHaveTextContent(/^Viết câu chuyện$/);
      expect(screen.getByTestId("story-not-written")).toHaveTextContent("Chưa có câu chuyện");
      expect(screen.getByTestId("story-approve")).toBeDisabled();
    });
  });
});
