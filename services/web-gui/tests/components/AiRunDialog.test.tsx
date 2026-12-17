import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, type AiChannel, type AiRun, type RunningWork } from "../../src/api/client";

const h = vi.hoisted(() => ({
  ai: {} as Record<string, unknown>,
  apply: vi.fn(),
  cancel: vi.fn(),
  cancelWork: vi.fn(),
  requeue: vi.fn(),
  noteDropped: vi.fn(),
  clearDropped: vi.fn(),
}));

vi.mock("../../src/components/airun/AiRunsContext", () => ({
  isOpen: (r: AiRun | undefined) => !!r && !["applied", "cancelled"].includes(r.status),
  useAiRuns: () => h.ai,
}));
vi.mock("../../src/api/client", async (orig) => ({
  ...(await orig<typeof import("../../src/api/client")>()),
  applyAiRun: h.apply,
  cancelAiRun: h.cancel,
  cancelRunningWork: h.cancelWork,
}));

import { AiRunDialog, AiRunPill } from "../../src/components/airun/AiRunDialog";

const PATH = "/v1/projects/p1/x";

function runWith(status: AiRun["status"]): AiRun {
  return {
    id: "r1", project_id: "p1", label: "L", channel: "api", status, method: "POST", path: PATH,
    body: "", prompt: "p", reply: "r", preview: {}, error: "", created_at: "", updated_at: "",
  };
}

function setup(
  runs: Record<string, AiRun>,
  queueItems: Record<string, string> = {},
  queue: Record<string, unknown> = { items: {} },
  dropped: Record<string, string> = {},
) {
  const start = vi.fn().mockResolvedValue(runWith("running"));
  h.requeue.mockReset();
  h.requeue.mockResolvedValue(undefined);
  h.noteDropped.mockReset();
  h.clearDropped.mockReset();
  h.ai = {
    service: "authoring", projectId: "p1", defaultChannel: "api", runs,
    queue, queueItems, start, requeue: h.requeue, put: vi.fn(), refresh: vi.fn().mockResolvedValue(undefined),
    dropped, noteDropped: h.noteDropped, clearDropped: h.clearDropped,
  };
  return start;
}

function dialog(
  extra: {
    autoChannel?: AiChannel;
    onSettled?: () => void;
    keepUnreadable?: boolean;
    onKeptUnreadable?: () => void;
    applyOverride?: { label: string; disabled?: boolean; onApply: (run: AiRun) => Promise<void> };
  } = {},
) {
  const props = {
    open: true, onClose: vi.fn(), title: "T", runPath: PATH,
    describe: vi.fn().mockResolvedValue({ method: "POST", path: PATH, body: "" }),
    onApplied: vi.fn(), testId: "d", ...extra,
  } as const;
  render(<AiRunDialog {...props} />);
  return props;
}

describe("AiRunDialog extension provider", () => {
  const bridge = { items: {}, available: true, providers: ["deepseek", "gemini", "grok"], defaultProvider: "deepseek" };

  it("shows no provider choice while the extension is absent", () => {
    setup({});
    dialog();
    expect(screen.queryByTestId("d-provider")).not.toBeInTheDocument();
  });

  it("runs on the extension's default provider unless one is picked", async () => {
    const start = setup({}, {}, bridge);
    dialog();
    expect(screen.getByTestId("d-provider")).toHaveTextContent("Mặc định của extension (DeepSeek)");
    fireEvent.click(screen.getByTestId("d-run-more"));
    fireEvent.click(screen.getByTestId("d-run-extension"));
    await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
    expect(start.mock.calls[0][3]).toBeNull();
  });

  it("starts an extension run on the provider the Creator picked", async () => {
    const start = setup({}, {}, bridge);
    dialog();
    fireEvent.click(screen.getByTestId("d-provider"));
    fireEvent.click(await screen.findByText("Gemini"));
    fireEvent.click(screen.getByTestId("d-run-more"));
    fireEvent.click(screen.getByTestId("d-run-extension"));
    await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
    expect(start.mock.calls[0][1]).toBe("extension");
    expect(start.mock.calls[0][3]).toBe("gemini");
  });
});

describe("AiRunDialog auto channel and settling", () => {
  beforeEach(() => {
    h.apply.mockReset();
    h.cancel.mockReset();
  });

  it("shows the form and starts nothing without autoChannel", () => {
    const start = setup({});
    dialog();
    expect(screen.getByTestId("d-note")).toBeInTheDocument();
    expect(start).not.toHaveBeenCalled();
  });

  it("starts the first run at once on the auto channel", async () => {
    const start = setup({});
    dialog({ autoChannel: "extension" });
    expect(screen.queryByTestId("d-note")).not.toBeInTheDocument();
    await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
    expect(start.mock.calls[0][1]).toBe("extension");
  });

  it("does not start a second run when one is already open", () => {
    const start = setup({ [PATH]: runWith("ready") });
    dialog({ autoChannel: "api" });
    expect(start).not.toHaveBeenCalled();
  });

  it("queues an open extension run again when this page holds no item for it", async () => {
    const start = setup({ [PATH]: { ...runWith("waiting"), channel: "extension" } });
    dialog({ autoChannel: "extension" });
    await waitFor(() => expect(h.requeue).toHaveBeenCalledTimes(1));
    expect(h.requeue.mock.calls[0][0].id).toBe("r1");
    expect(start).not.toHaveBeenCalled();
  });

  it("does not queue an open extension run again when its item is known", () => {
    setup({ [PATH]: { ...runWith("waiting"), channel: "extension" } }, { r1: "q1" });
    dialog({ autoChannel: "extension" });
    expect(h.requeue).not.toHaveBeenCalled();
  });

  it("does not queue an open run of another channel", () => {
    setup({ [PATH]: { ...runWith("waiting"), channel: "api" } });
    dialog({ autoChannel: "api" });
    expect(h.requeue).not.toHaveBeenCalled();
  });

  it("shows why the extension queue refused a run that is queued again", async () => {
    setup({ [PATH]: { ...runWith("waiting"), channel: "extension" } });
    h.requeue.mockRejectedValue(new Error("Extension không phản hồi"));
    dialog({ autoChannel: "extension" });
    expect(await screen.findByTestId("d-error")).toHaveTextContent("Extension không phản hồi");
  });

  it("calls onSettled, not onClose, after apply", async () => {
    setup({ [PATH]: runWith("ready") });
    h.apply.mockResolvedValue({ run: runWith("applied"), state: {} });
    const p = dialog({ onSettled: vi.fn() });
    fireEvent.click(screen.getByTestId("d-apply"));
    await waitFor(() => expect(p.onSettled).toHaveBeenCalledTimes(1));
    expect(p.onClose).not.toHaveBeenCalled();
  });

  it("calls onSettled after the run is dropped", async () => {
    setup({ [PATH]: runWith("ready") });
    h.cancel.mockResolvedValue(runWith("cancelled"));
    const p = dialog({ onSettled: vi.fn() });
    fireEvent.click(screen.getByTestId("d-drop"));
    await waitFor(() => expect(p.onSettled).toHaveBeenCalledTimes(1));
  });

  it("does not call onSettled when only closed", async () => {
    setup({ [PATH]: runWith("ready") });
    const p = dialog({ onSettled: vi.fn() });
    fireEvent.click(screen.getByTestId("d-done"));
    expect(p.onClose).toHaveBeenCalled();
    expect(p.onSettled).not.toHaveBeenCalled();
  });

  it("closes after apply when no onSettled is given", async () => {
    setup({ [PATH]: runWith("ready") });
    h.apply.mockResolvedValue({ run: runWith("applied"), state: {} });
    const p = dialog();
    fireEvent.click(screen.getByTestId("d-apply"));
    await waitFor(() => expect(p.onClose).toHaveBeenCalledTimes(1));
  });
});

describe("AiRunDialog custom apply", () => {
  beforeEach(() => {
    h.apply.mockReset();
  });

  it("replaces the apply button and never applies through the generic route", async () => {
    setup({ [PATH]: runWith("ready") });
    const onApply = vi.fn().mockResolvedValue(undefined);
    const p = dialog({ applyOverride: { label: "Áp dụng 2 thay đổi", onApply } });
    expect(screen.getByTestId("d-apply")).toHaveTextContent("Áp dụng 2 thay đổi");
    fireEvent.click(screen.getByTestId("d-apply"));
    await waitFor(() => expect(onApply).toHaveBeenCalledWith(expect.objectContaining({ id: "r1" })));
    await waitFor(() => expect(p.onClose).toHaveBeenCalledTimes(1));
    expect(h.apply).not.toHaveBeenCalled();
  });

  it("disables the button when the override says nothing is chosen", () => {
    setup({ [PATH]: runWith("ready") });
    dialog({ applyOverride: { label: "Áp dụng 0 thay đổi", disabled: true, onApply: vi.fn() } });
    expect(screen.getByTestId("d-apply")).toBeDisabled();
  });

  it("keeps the dialog open and shows the reason when the custom apply fails", async () => {
    setup({ [PATH]: runWith("ready") });
    const p = dialog({ applyOverride: { label: "Áp dụng", onApply: vi.fn().mockRejectedValue(new ApiError("Lượt đã áp dụng", "conflict")) } });
    fireEvent.click(screen.getByTestId("d-apply"));
    expect(await screen.findByTestId("d-error")).toHaveTextContent("Lượt đã áp dụng");
    expect(p.onClose).not.toHaveBeenCalled();
  });

  it("does not apply a ready run on its own under auto-apply", async () => {
    setup({ [PATH]: runWith("ready") }, {}, { items: {}, autoApply: true });
    const onApply = vi.fn();
    dialog({ applyOverride: { label: "Áp dụng", onApply } });
    await new Promise((r) => setTimeout(r, 30));
    expect(onApply).not.toHaveBeenCalled();
    expect(h.apply).not.toHaveBeenCalled();
  });
});

describe("AiRunDialog auto apply", () => {
  const autoQueue = { items: {}, available: true, providers: ["deepseek"], defaultProvider: "deepseek", autoApply: true };

  beforeEach(() => {
    h.apply.mockReset();
    h.cancel.mockReset();
  });

  it("applies a finished run on its own and moves on", async () => {
    setup({ [PATH]: runWith("ready") }, {}, autoQueue);
    h.apply.mockResolvedValue({ run: runWith("applied"), state: { ok: 1 } });
    const onSettled = vi.fn();
    const props = dialog({ onSettled });
    await waitFor(() => expect(onSettled).toHaveBeenCalledTimes(1));
    expect(h.apply).toHaveBeenCalledTimes(1);
    expect(props.onApplied).toHaveBeenCalledWith({ ok: 1 });
    expect(h.cancel).not.toHaveBeenCalled();
  });

  it("applies an extension run too", async () => {
    setup({ [PATH]: { ...runWith("ready"), channel: "extension" } }, { r1: "q1" }, autoQueue);
    h.apply.mockResolvedValue({ run: runWith("applied"), state: {} });
    const props = dialog();
    await waitFor(() => expect(props.onClose).toHaveBeenCalledTimes(1));
    expect(h.apply).toHaveBeenCalledTimes(1);
  });

  it("drops an unreadable run without applying it, notes why and moves on", async () => {
    setup({ [PATH]: { ...runWith("unreadable"), error: "khối JSON không đọc được" } }, {}, autoQueue);
    h.cancel.mockResolvedValue({ ...runWith("cancelled"), stopped: true });
    const onSettled = vi.fn();
    dialog({ onSettled });
    await waitFor(() => expect(onSettled).toHaveBeenCalledTimes(1));
    expect(h.cancel).toHaveBeenCalledTimes(1);
    expect(h.apply).not.toHaveBeenCalled();
    expect(h.noteDropped).toHaveBeenCalledWith(
      PATH,
      "AI đã trả lời nhưng câu trả lời không dùng được nên chưa lưu gì. khối JSON không đọc được",
    );
  });

  it("notes why a failed run was dropped", async () => {
    setup({ [PATH]: { ...runWith("failed"), error: "hết thời gian chờ" } }, {}, autoQueue);
    h.cancel.mockResolvedValue({ ...runWith("cancelled"), stopped: true });
    dialog({ onSettled: vi.fn() });
    await waitFor(() =>
      expect(h.noteDropped).toHaveBeenCalledWith(PATH, "Lượt chạy AI bị lỗi nên chưa lưu gì. hết thời gian chờ"),
    );
  });

  it("keeps an unreadable run open and moves on when the action keeps them", async () => {
    setup({ [PATH]: runWith("unreadable") }, {}, autoQueue);
    const onKeptUnreadable = vi.fn();
    const props = dialog({ keepUnreadable: true, onKeptUnreadable });
    await waitFor(() => expect(onKeptUnreadable).toHaveBeenCalledTimes(1));
    expect(h.cancel).not.toHaveBeenCalled();
    expect(h.apply).not.toHaveBeenCalled();
    expect(props.onClose).not.toHaveBeenCalled();
  });

  it("keeps an unreadable run open and waits for the Creator when nothing moves on", async () => {
    setup({ [PATH]: runWith("unreadable") }, {}, autoQueue);
    const props = dialog({ keepUnreadable: true });
    expect(await screen.findByTestId("d")).toBeInTheDocument();
    await new Promise((r) => setTimeout(r, 20));
    expect(h.cancel).not.toHaveBeenCalled();
    expect(props.onClose).not.toHaveBeenCalled();
  });

  it("still drops a run that got no reply when the action keeps unreadable runs", async () => {
    setup({ [PATH]: runWith("failed") }, {}, autoQueue);
    h.cancel.mockResolvedValue({ ...runWith("cancelled"), stopped: true });
    const onSettled = vi.fn();
    const onKeptUnreadable = vi.fn();
    dialog({ onSettled, keepUnreadable: true, onKeptUnreadable });
    await waitFor(() => expect(onSettled).toHaveBeenCalledTimes(1));
    expect(h.cancel).toHaveBeenCalledTimes(1);
    expect(onKeptUnreadable).not.toHaveBeenCalled();
  });

  it("drops a run the server refuses to apply and moves on to the next", async () => {
    setup({ [PATH]: runWith("ready") }, {}, autoQueue);
    h.apply.mockRejectedValue(new ApiError("Bước đã đổi", "conflict"));
    h.cancel.mockResolvedValue({ ...runWith("cancelled"), stopped: true });
    const onSettled = vi.fn();
    const props = dialog({ onSettled });
    await waitFor(() => expect(onSettled).toHaveBeenCalledTimes(1));
    expect(h.cancel).toHaveBeenCalledTimes(1);
    expect(props.onApplied).not.toHaveBeenCalled();
    expect(h.noteDropped).toHaveBeenCalledWith(PATH, "Không áp dụng được kết quả AI nên chưa lưu gì. Bước đã đổi");
  });

  it("waits for the Creator when the setting is off", async () => {
    setup({ [PATH]: runWith("ready") }, {}, { ...autoQueue, autoApply: false });
    dialog();
    expect(await screen.findByTestId("d-apply")).toBeEnabled();
    expect(h.apply).not.toHaveBeenCalled();
  });

  it("never applies a manual run on its own", async () => {
    setup({ [PATH]: { ...runWith("ready"), channel: "manual" } }, {}, autoQueue);
    dialog();
    expect(await screen.findByTestId("d-apply")).toBeEnabled();
    expect(h.apply).not.toHaveBeenCalled();
  });
});

describe("AiRunDialog stopping a running AI command", () => {
  const holder: RunningWork = { scope: "storyboard", key: "A-001", run_id: "r9", started_at: "2026-12-04T09:30:00Z" };
  const busy = (work: RunningWork) =>
    new ApiError("AI đang viết phần này", "unit_running", undefined, 409, undefined, work);

  beforeEach(() => {
    h.cancel.mockReset();
    h.cancelWork.mockReset();
  });

  it("offers to stop a run that is still running", async () => {
    setup({ [PATH]: runWith("running") });
    h.cancel.mockResolvedValue({ ...runWith("cancelled"), stopped: true });
    dialog();
    fireEvent.click(screen.getByTestId("d-drop"));
    expect(screen.getByTestId("d-drop")).toHaveTextContent("Dừng lượt này");
    await waitFor(() => expect(h.cancel).toHaveBeenCalledWith("authoring", "p1", "r1"));
  });

  it("says which run holds the part and stops it by its run", async () => {
    const start = setup({});
    h.ai.service = "visual";
    start.mockRejectedValue(busy(holder));
    h.cancel.mockResolvedValue({ ...runWith("cancelled"), id: "r9", stopped: true });
    dialog();
    fireEvent.click(screen.getByTestId("d-run"));
    expect(await screen.findByTestId("d-error")).toHaveTextContent("Đang có lượt AI khác chạy phần này từ");
    fireEvent.click(screen.getByTestId("d-stop-holder"));
    await waitFor(() => expect(h.cancel).toHaveBeenCalledWith("visual", "p1", "r9"));
    expect(await screen.findByTestId("d-notice")).toHaveTextContent("Đã dừng lượt đó");
    expect(screen.queryByTestId("d-error")).not.toBeInTheDocument();
    expect(start).toHaveBeenCalledTimes(1);
  });

  it("stops a command outside any run by its part", async () => {
    const start = setup({});
    start.mockRejectedValue(busy({ ...holder, run_id: "" }));
    h.cancelWork.mockResolvedValue({ stopped: true });
    dialog();
    fireEvent.click(screen.getByTestId("d-run"));
    fireEvent.click(await screen.findByTestId("d-stop-holder"));
    await waitFor(() => expect(h.cancelWork).toHaveBeenCalledWith("p1", expect.objectContaining({ scope: "storyboard", key: "A-001" })));
    expect(h.cancel).not.toHaveBeenCalled();
  });

  it("keeps the stop button when the command did not let go in time", async () => {
    const start = setup({});
    start.mockRejectedValue(busy({ ...holder, run_id: "" }));
    h.cancelWork.mockResolvedValue({ stopped: false });
    dialog();
    fireEvent.click(screen.getByTestId("d-run"));
    fireEvent.click(await screen.findByTestId("d-stop-holder"));
    expect(await screen.findByTestId("d-notice")).toHaveTextContent("chưa dừng hẳn");
    expect(screen.getByTestId("d-stop-holder")).toBeInTheDocument();
  });
});


describe("AiRunPill dropped notice", () => {
  it("shows nothing when no run is open and none was dropped", () => {
    setup({});
    render(<AiRunPill runPath={PATH} onOpen={vi.fn()} testId="pill" />);
    expect(screen.queryByTestId("pill")).toBeNull();
    expect(screen.queryByTestId("pill-dropped")).toBeNull();
  });

  it("says why a run was dropped, and closing it forgets the reason", () => {
    setup({ [PATH]: runWith("cancelled") }, {}, { items: {} }, { [PATH]: "Lượt chạy AI bị lỗi nên chưa lưu gì." });
    render(<AiRunPill runPath={PATH} onOpen={vi.fn()} testId="pill" />);
    expect(screen.getByTestId("pill-dropped")).toHaveTextContent("Lượt chạy AI bị lỗi nên chưa lưu gì.");
    fireEvent.click(screen.getByTestId("pill-dropped-close"));
    expect(h.clearDropped).toHaveBeenCalledWith(PATH);
  });

  it("opens the action's dialog again from the notice", () => {
    setup({}, {}, { items: {} }, { [PATH]: "Lượt chạy AI bị lỗi nên chưa lưu gì." });
    const onOpen = vi.fn();
    render(<AiRunPill runPath={PATH} onOpen={onOpen} testId="pill" />);
    fireEvent.click(screen.getByTestId("pill-dropped-retry"));
    expect(h.clearDropped).toHaveBeenCalledWith(PATH);
    expect(onOpen).toHaveBeenCalledTimes(1);
  });

  it("shows the open run's status, not the notice, while a run is open", () => {
    setup({ [PATH]: runWith("running") }, {}, { items: {} }, { [PATH]: "cũ" });
    render(<AiRunPill runPath={PATH} onOpen={vi.fn()} testId="pill" />);
    expect(screen.getByTestId("pill")).toBeInTheDocument();
    expect(screen.queryByTestId("pill-dropped")).toBeNull();
  });
});
