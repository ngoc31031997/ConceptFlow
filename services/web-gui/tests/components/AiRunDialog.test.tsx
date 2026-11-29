import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AiChannel, AiRun } from "../../src/api/client";

const h = vi.hoisted(() => ({
  ai: {} as Record<string, unknown>,
  apply: vi.fn(),
  cancel: vi.fn(),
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

function setup(runs: Record<string, AiRun>) {
  const start = vi.fn().mockResolvedValue(runWith("running"));
  h.ai = {
    service: "authoring", projectId: "p1", defaultChannel: "api", runs,
    queue: { items: {} }, queueItems: {}, start, put: vi.fn(), refresh: vi.fn().mockResolvedValue(undefined),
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
