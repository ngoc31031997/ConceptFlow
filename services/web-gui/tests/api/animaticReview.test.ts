import { afterEach, describe, expect, it, vi } from "vitest";
import * as client from "../../src/api/client";

function mockFetch(status: number, body?: unknown) {
  const fn = vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    json: async () => body,
  });
  global.fetch = fn as unknown as typeof fetch;
  return fn;
}

function lastRequest(fn: ReturnType<typeof vi.fn>) {
  const [url, init] = fn.mock.calls[fn.mock.calls.length - 1] as [string, RequestInit | undefined];
  return {
    url,
    method: init?.method ?? "GET",
    body: init?.body ? JSON.parse(String(init.body)) : undefined,
  };
}

const issue: client.AnimaticIssueInput = {
  severity: "major",
  category: "pacing",
  shot_ids: ["SH-002"],
  description: "Hai góc nhìn xuất hiện quá nhanh.",
  recommended_action: "Tăng thời gian giữ.",
  fix_step: 13,
};

afterEach(() => vi.restoreAllMocks());

describe("animatic-review client", () => {
  it.each([
    ["getAnimaticReview", () => client.getAnimaticReview("p1"), "GET", "", undefined],
    [
      "refreshAnimaticInputs",
      () => client.refreshAnimaticInputs("p1"),
      "POST",
      "/inputs/refresh",
      {},
    ],
    [
      "readAnimaticVoice",
      () => client.readAnimaticVoice("p1", true),
      "POST",
      "/voice",
      { force: true },
    ],
    ["buildAnimatic", () => client.buildAnimatic("p1"), "POST", "/build", {}],
    [
      "saveAnimaticSummary",
      () => client.saveAnimaticSummary("p1", "Mạch rõ."),
      "PUT",
      "/summary",
      { summary: "Mạch rõ." },
    ],
    ["addAnimaticIssue", () => client.addAnimaticIssue("p1", issue), "POST", "/issues", issue],
    [
      "updateAnimaticIssue",
      () => client.updateAnimaticIssue("p1", "ANI-001", { ...issue, status: "resolved" }),
      "PUT",
      "/issues/ANI-001",
      { ...issue, status: "resolved" },
    ],
    [
      "deleteAnimaticIssue",
      () => client.deleteAnimaticIssue("p1", "ANI-001"),
      "DELETE",
      "/issues/ANI-001",
      undefined,
    ],
    [
      "reviewAnimatic",
      () => client.reviewAnimatic("p1", "xem nhịp"),
      "POST",
      "/review",
      { note: "xem nhịp" },
    ],
    [
      "setAnimaticDecision",
      () => client.setAnimaticDecision("p1", "revise"),
      "PUT",
      "/decision",
      { decision: "revise" },
    ],
    [
      "setAnimaticDecision (clear)",
      () => client.setAnimaticDecision("p1", null),
      "PUT",
      "/decision",
      { decision: null },
    ],
    [
      "lockAnimaticReview",
      () => client.lockAnimaticReview("p1", "ok"),
      "POST",
      "/lock",
      { note: "ok" },
    ],
    ["unlockAnimaticReview", () => client.unlockAnimaticReview("p1"), "POST", "/unlock", {}],
    [
      "getAnimaticReviewVersion",
      () => client.getAnimaticReviewVersion("p1", 2),
      "GET",
      "/versions/2",
      undefined,
    ],
    [
      "setAnimaticModel",
      () => client.setAnimaticModel("p1", "m1"),
      "PUT",
      "/model",
      { model: "m1" },
    ],
  ])("%s sends %s to its route", async (_name, call, method, sub, body) => {
    const fetchFn = mockFetch(200, {});
    await call();
    const req = lastRequest(fetchFn);
    expect(req.method).toBe(method);
    expect(req.url.endsWith(`/v1/projects/p1/animatic-review${sub}`)).toBe(true);
    expect(req.body).toEqual(body);
  });

  it("describes the AI review request without sending it, keyed by the run path", async () => {
    const fetchFn = mockFetch(200, {});
    const request = await client.describeAiRequest((external) =>
      client.reviewAnimatic("p1", "xem nhịp", { external }),
    );
    expect(request.method).toBe("POST");
    expect(request.path).toBe(client.animaticReviewRunPath("p1"));
    expect(request.path).toBe("/v1/projects/p1/animatic-review/review");
    expect(JSON.parse(request.body ?? "")).toEqual({ note: "xem nhịp" });
    expect(fetchFn).not.toHaveBeenCalled();
  });

  it("carries the server's code when a build is refused", async () => {
    mockFetch(409, { error: "Còn câu chưa có giọng tạm.", code: "voice_not_ready" });
    const err = await client.buildAnimatic("p1").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(client.ApiError);
    expect((err as client.ApiError).code).toBe("voice_not_ready");
  });

  it("fetches animatic-review.json: latest locked, one version, or the draft", async () => {
    const fetchFn = mockFetch(200, { schema_version: "1.0" });
    await client.getAnimaticReviewDocument("p1");
    expect(
      lastRequest(fetchFn).url.endsWith("/v1/projects/p1/documents/animatic-review.json"),
    ).toBe(true);
    await client.getAnimaticReviewDocument("p1", { version: 3 });
    expect(lastRequest(fetchFn).url.endsWith("/documents/animatic-review.json?version=3")).toBe(
      true,
    );
    await client.getAnimaticReviewDocument("p1", { draft: true });
    expect(lastRequest(fetchFn).url.endsWith("/documents/animatic-review.json?draft=true")).toBe(
      true,
    );
  });

  it("builds the download URL of animatic-review.json", () => {
    expect(client.animaticReviewDocumentUrl("p1")).toMatch(
      /\/v1\/projects\/p1\/documents\/animatic-review\.json$/,
    );
    expect(client.animaticReviewDocumentUrl("p1", { draft: true })).toMatch(
      /\/documents\/animatic-review\.json\?draft=true$/,
    );
  });

  it("turns a document path into the gateway URL of the animatic file", () => {
    expect(client.animaticFileUrl("p1", "animatic/animatic-v3.mp4")).toMatch(
      /\/v1\/projects\/p1\/animatic\/animatic-v3\.mp4$/,
    );
    expect(client.animaticFileUrl("p1", "animatic/voiceover-temp-v3.wav")).toMatch(
      /\/v1\/projects\/p1\/animatic\/voiceover-temp-v3\.wav$/,
    );
  });
});
