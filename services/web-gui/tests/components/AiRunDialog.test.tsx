import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AiChannel, AiRun } from "../../src/api/client";

const h = vi.hoisted(() => ({
  ai: {} as Record<string, unknown>,
  apply: vi.fn(),
  cancel: vi.fn(),
  requeue: vi.fn(),
}));

vi.mock("../../src/components/airun/AiRunsContext", () => ({
  isOpen: (r: AiRun | undefined) => !!r && !["applied", "cancelled"].includes(r.status),
  useAiRuns: () => h.ai,
}));
vi.mock("../../src/api/client", async (orig) => ({
  ...(await orig<typeof import("../../src/api/client")>()),
  applyAiRun: h.apply,
  cancelAiRun: h.cancel,
}));

import { AiRunDialog } from "../../src/components/airun/AiRunDialog";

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
) {
  const start = vi.fn().mockResolvedValue(runWith("running"));
  h.requeue.mockReset();
  h.requeue.mockResolvedValue(undefined);
  h.ai = {
    service: "authoring", projectId: "p1", defaultChannel: "api", runs,
    queue, queueItems, start, requeue: h.requeue, put: vi.fn(), refresh: vi.fn().mockResolvedValue(undefined),
  };
  return start;
}

function dialog(extra: { autoChannel?: AiChannel; onSettled?: () => void } = {}) {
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
