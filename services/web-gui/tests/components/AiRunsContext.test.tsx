import { render, waitFor, act } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AiRun } from "../../src/api/client";
import { installFakeAiBridge, type FakeAiBridge } from "../helpers/fakeAiBridge";

const h = vi.hoisted(() => ({ list: vi.fn(), cancel: vi.fn(), start: vi.fn() }));

vi.mock("../../src/api/client", async (orig) => ({
  ...(await orig<typeof import("../../src/api/client")>()),
  listAiRuns: h.list,
  cancelAiRun: h.cancel,
  startAiRun: h.start,
  getAiChannelSetting: vi.fn().mockResolvedValue({ defaultChannel: "extension", stepChannels: {}, effective: {} }),
}));

import { AiRunsProvider, useAiRuns, type AiRuns } from "../../src/components/airun/AiRunsContext";

function run(id: string, status: AiRun["status"], channel: AiRun["channel"] = "extension"): AiRun {
  return {
    id, project_id: "p1", label: "L", channel, status, method: "POST", path: `/v1/projects/p1/x/${id}`,
    body: "", prompt: "p", reply: "", preview: {}, error: "", created_at: "", updated_at: "",
  };
}

let fake: FakeAiBridge | null = null;

beforeEach(() => {
  h.list.mockReset();
  h.cancel.mockReset();
  h.cancel.mockImplementation((_s: string, _p: string, id: string) => Promise.resolve(run(id, "cancelled")));
});

afterEach(() => {
  fake?.remove();
  fake = null;
});

async function mount(runs: AiRun[]) {
  h.list.mockResolvedValue(runs);
  fake = installFakeAiBridge({ queue: true });
  render(<AiRunsProvider projectId="p1" step="visual_storyboard" service="authoring"><div /></AiRunsProvider>);
  await waitFor(() => expect(h.list).toHaveBeenCalled());
  await act(async () => { await new Promise((r) => setTimeout(r, 20)); });
}

describe("AiRunsProvider and the extension queue", () => {
  it("cancels the run that waits on the extension when its item leaves the queue unfinished", async () => {
    await mount([run("r1", "waiting"), run("r2", "waiting")]);
    act(() => fake?.send({ type: "queue_item", item_id: "q1", path: "/v1/projects/p1/ai-runs/r1/reply", status: "cancelled" }));
    await waitFor(() => expect(h.cancel).toHaveBeenCalledWith("authoring", "p1", "r1"));
    expect(h.cancel).toHaveBeenCalledTimes(1);
  });

  it("keeps a run that no longer waits on the extension", async () => {
    await mount([run("r1", "ready"), run("r2", "waiting", "manual")]);
    act(() => fake?.send({ type: "queue_item", item_id: "q1", path: "/v1/projects/p1/ai-runs/r1/reply", status: "cancelled" }));
    act(() => fake?.send({ type: "queue_item", item_id: "q2", path: "/v1/projects/p1/ai-runs/r2/reply", status: "cancelled" }));
    await act(async () => { await new Promise((r) => setTimeout(r, 20)); });
    expect(h.cancel).not.toHaveBeenCalled();
  });
});

describe("AiRunsProvider dropped notices", () => {
  let ai: AiRuns | null = null;
  function Probe() {
    ai = useAiRuns();
    return null;
  }

  async function mountProbe() {
    h.list.mockResolvedValue([]);
    render(<AiRunsProvider projectId="p1" step="idea" service="authoring"><Probe /></AiRunsProvider>);
    await waitFor(() => expect(h.list).toHaveBeenCalled());
  }

  it("keeps why a run was dropped until it is cleared", async () => {
    await mountProbe();
    act(() => ai?.noteDropped("/v1/projects/p1/x/r1", "không đọc được"));
    expect(ai?.dropped).toEqual({ "/v1/projects/p1/x/r1": "không đọc được" });
    act(() => ai?.clearDropped("/v1/projects/p1/x/r1"));
    expect(ai?.dropped).toEqual({});
  });

  it("forgets why a run was dropped once a new run of that action starts", async () => {
    await mountProbe();
    h.start.mockResolvedValue(run("r1", "running", "api"));
    act(() => ai?.noteDropped("/v1/projects/p1/x/r1", "không đọc được"));
    await act(async () => {
      await ai?.start({ gateway: "", method: "POST", path: "/v1/projects/p1/x/r1" }, "api", "L");
    });
    expect(ai?.dropped).toEqual({});
  });
});
