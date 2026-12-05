import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import {
  ANIMATIC_POLL_MS,
  animaticWorkInProgress,
  useAnimaticReview,
} from "../../src/hooks/useAnimaticReview";
import * as client from "../../src/api/client";
import type { AnimaticBuildStatus, AnimaticState } from "../../src/api/client";

function screen(over: Partial<AnimaticState> = {}): AnimaticState {
  return {
    inputs: [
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
    ],
    can_build: true,
    build_blocker: "",
    build: null,
    status: "draft",
    version: 1,
    revision: 1,
    document: null,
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

function withBuild(status: AnimaticBuildStatus): AnimaticState {
  return screen({
    build: {
      build_no: 1,
      status,
      error: "",
      requested_at: "2026-12-05T10:00:00Z",
      finished_at: null,
    },
  });
}

function reading(): AnimaticState {
  const s = screen();
  return { ...s, inputs: [{ ...s.inputs[0], state: "reading", lines_ready: 1 }] };
}

describe("animaticWorkInProgress", () => {
  it("holds while a build is pending or running, or the voice is being read", () => {
    expect(animaticWorkInProgress(null)).toBe(false);
    expect(animaticWorkInProgress(screen())).toBe(false);
    expect(animaticWorkInProgress(withBuild("pending"))).toBe(true);
    expect(animaticWorkInProgress(withBuild("running"))).toBe(true);
    expect(animaticWorkInProgress(withBuild("ready"))).toBe(false);
    expect(animaticWorkInProgress(withBuild("failed"))).toBe(false);
    expect(animaticWorkInProgress(reading())).toBe(true);
  });
});

describe("useAnimaticReview", () => {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("loads the screen", async () => {
    const get = vi.spyOn(client, "getAnimaticReview").mockResolvedValue(screen());
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state?.status).toBe("draft"));
    expect(get).toHaveBeenCalledWith("p1");
  });

  it("reports why the load failed in the server's words", async () => {
    vi.spyOn(client, "getAnimaticReview").mockRejectedValue(
      new client.ApiError("rendering không trả lời", undefined, undefined, 502),
    );
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.loadError).toBe("rendering không trả lời"));
  });

  it("asks again while a build runs and stops once it is ready", async () => {
    const get = vi
      .spyOn(client, "getAnimaticReview")
      .mockResolvedValueOnce(withBuild("pending"))
      .mockResolvedValueOnce(withBuild("running"))
      .mockResolvedValue(withBuild("ready"));
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state?.build?.status).toBe("pending"));

    await act(async () => {
      await vi.advanceTimersByTimeAsync(ANIMATIC_POLL_MS * 2 + 50);
    });
    await waitFor(() => expect(result.current.state?.build?.status).toBe("ready"));
    const callsWhenDone = get.mock.calls.length;
    expect(callsWhenDone).toBe(3);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(ANIMATIC_POLL_MS * 3);
    });
    expect(get).toHaveBeenCalledTimes(callsWhenDone);
  });

  it("asks again while the voice is being read", async () => {
    const get = vi
      .spyOn(client, "getAnimaticReview")
      .mockResolvedValueOnce(reading())
      .mockResolvedValue(screen());
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state?.inputs[0].state).toBe("reading"));

    await act(async () => {
      await vi.advanceTimersByTimeAsync(ANIMATIC_POLL_MS + 50);
    });
    await waitFor(() => expect(result.current.state?.inputs[0].state).toBe("ready"));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ANIMATIC_POLL_MS * 3);
    });
    expect(get).toHaveBeenCalledTimes(2);
  });

  it("does not ask again when nothing is under way", async () => {
    const get = vi.spyOn(client, "getAnimaticReview").mockResolvedValue(screen());
    renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(get).toHaveBeenCalledTimes(1));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ANIMATIC_POLL_MS * 3);
    });
    expect(get).toHaveBeenCalledTimes(1);
  });

  it("stops asking once the screen closes", async () => {
    const get = vi.spyOn(client, "getAnimaticReview").mockResolvedValue(withBuild("running"));
    const { result, unmount } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state?.build?.status).toBe("running"));
    unmount();
    const calls = get.mock.calls.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ANIMATIC_POLL_MS * 3);
    });
    expect(get).toHaveBeenCalledTimes(calls);
  });

  it("starts a build, shows the answered screen and polls from it", async () => {
    const get = vi
      .spyOn(client, "getAnimaticReview")
      .mockResolvedValueOnce(screen())
      .mockResolvedValue(withBuild("ready"));
    const build = vi.spyOn(client, "buildAnimatic").mockResolvedValue(withBuild("pending"));
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state).not.toBeNull());

    let ok = false;
    await act(async () => {
      ok = await result.current.build();
    });
    expect(ok).toBe(true);
    expect(build).toHaveBeenCalledWith("p1");
    expect(result.current.state?.build?.status).toBe("pending");

    await act(async () => {
      await vi.advanceTimersByTimeAsync(ANIMATIC_POLL_MS + 50);
    });
    await waitFor(() => expect(result.current.state?.build?.status).toBe("ready"));
    expect(get).toHaveBeenCalledTimes(2);
  });

  it("keeps a refused button action's error under its key and clears it on retry", async () => {
    vi.spyOn(client, "getAnimaticReview").mockResolvedValue(screen());
    const voice = vi
      .spyOn(client, "readAnimaticVoice")
      .mockRejectedValueOnce(
        new client.ApiError("Chưa nối đường đọc giọng.", undefined, undefined, 503),
      )
      .mockResolvedValue(reading());
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state).not.toBeNull());

    let ok = true;
    await act(async () => {
      ok = await result.current.readVoice(false);
    });
    expect(ok).toBe(false);
    expect(result.current.errorFor("voice")).toBe("Chưa nối đường đọc giọng.");
    expect(result.current.isPending("voice")).toBe(false);

    await act(async () => {
      ok = await result.current.readVoice(true);
    });
    expect(ok).toBe(true);
    expect(voice).toHaveBeenLastCalledWith("p1", true);
    expect(result.current.errorFor("voice")).toBeNull();
    expect(result.current.state?.inputs[0].state).toBe("reading");
  });

  it("throws a refused dialog action so the dialog can show it", async () => {
    vi.spyOn(client, "getAnimaticReview").mockResolvedValue(screen());
    vi.spyOn(client, "lockAnimaticReview").mockRejectedValue(
      new client.ApiError("Còn lỗi.", "checks_failed", undefined, 409),
    );
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state).not.toBeNull());
    await expect(result.current.lock("ok")).rejects.toBeInstanceOf(client.ApiError);
  });

  it("passes issue edits, the decision and the summary through to the client", async () => {
    vi.spyOn(client, "getAnimaticReview").mockResolvedValue(screen());
    const add = vi.spyOn(client, "addAnimaticIssue").mockResolvedValue(screen({ revision: 2 }));
    const update = vi
      .spyOn(client, "updateAnimaticIssue")
      .mockResolvedValue(screen({ revision: 3 }));
    const del = vi.spyOn(client, "deleteAnimaticIssue").mockResolvedValue(screen({ revision: 4 }));
    const decide = vi
      .spyOn(client, "setAnimaticDecision")
      .mockResolvedValue(screen({ revision: 5 }));
    const summary = vi
      .spyOn(client, "saveAnimaticSummary")
      .mockResolvedValue(screen({ revision: 6 }));
    const { result } = renderHook(() => useAnimaticReview("p1"));
    await waitFor(() => expect(result.current.state).not.toBeNull());

    const input: client.AnimaticIssueInput = {
      severity: "minor",
      category: "clarity",
      shot_ids: ["SH-001"],
      description: "d",
      recommended_action: "a",
      fix_step: null,
    };
    await act(async () => {
      await result.current.addIssue(input);
    });
    expect(add).toHaveBeenCalledWith("p1", input);
    await act(async () => {
      await result.current.updateIssue("ANI-001", { ...input, status: "resolved" });
    });
    expect(update).toHaveBeenCalledWith("p1", "ANI-001", { ...input, status: "resolved" });
    await act(async () => {
      await result.current.deleteIssue("ANI-001");
    });
    expect(del).toHaveBeenCalledWith("p1", "ANI-001");
    await act(async () => {
      await result.current.setDecision("approve");
    });
    expect(decide).toHaveBeenCalledWith("p1", "approve");
    await act(async () => {
      await result.current.saveSummary("Mạch rõ.");
    });
    expect(summary).toHaveBeenCalledWith("p1", "Mạch rõ.");
    expect(result.current.state?.revision).toBe(6);
  });
});
