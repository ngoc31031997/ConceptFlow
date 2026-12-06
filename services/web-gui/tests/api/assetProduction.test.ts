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

afterEach(() => vi.restoreAllMocks());

describe("asset-production client", () => {
  it.each([
    ["getAssetProduction", () => client.getAssetProduction("p1"), "GET", "", undefined],
    [
      "refreshAssetProductionInputs",
      () => client.refreshAssetProductionInputs("p1"),
      "POST",
      "/inputs/refresh",
      {},
    ],
    [
      "completeProductionAsset",
      () => client.completeProductionAsset("p1", "AST-OBS-001", 2, "ok"),
      "POST",
      "/assets/AST-OBS-001/complete",
      { version: 2, note: "ok" },
    ],
    [
      "uncompleteProductionAsset",
      () => client.uncompleteProductionAsset("p1", "AST-OBS-001"),
      "POST",
      "/assets/AST-OBS-001/uncomplete",
      {},
    ],
    [
      "getProductionAssetCode",
      () => client.getProductionAssetCode("p1", "AST-OBS-001"),
      "GET",
      "/assets/AST-OBS-001/code",
      undefined,
    ],
    [
      "lockAssetProduction",
      () => client.lockAssetProduction("p1", "xong"),
      "POST",
      "/lock",
      { note: "xong" },
    ],
    ["unlockAssetProduction", () => client.unlockAssetProduction("p1"), "POST", "/unlock", {}],
  ])("%s sends %s to its route", async (_name, call, method, sub, body) => {
    const fetchFn = mockFetch(200, {});
    await call();
    const req = lastRequest(fetchFn);
    expect(req.method).toBe(method);
    expect(req.url.endsWith(`/v1/projects/p1/asset-production${sub}`)).toBe(true);
    expect(req.body).toEqual(body);
  });

  it("builds the preview and download URLs", () => {
    expect(
      client
        .productionAssetPreviewUrl("/v1/projects/p1/asset-production/assets/AST-1/preview", 3)
        .endsWith("/v1/projects/p1/asset-production/assets/AST-1/preview?v=3"),
    ).toBe(true);
    expect(
      client.assetProductionDocumentUrl("p1").endsWith("/v1/projects/p1/documents/asset-production.json"),
    ).toBe(true);
    expect(
      client.assetProductionDocumentUrl("p1", { draft: true }).endsWith("asset-production.json?draft=true"),
    ).toBe(true);
    expect(
      client.assetProductionDocumentUrl("p1", { version: 2 }).endsWith("asset-production.json?version=2"),
    ).toBe(true);
  });

  it("carries the server's code and message when a completion is refused", async () => {
    mockFetch(409, { error: "Tài nguyên đã đổi phiên bản.", code: "asset_changed" });
    const err = await client.completeProductionAsset("p1", "AST-1", 1, "").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(client.ApiError);
    expect((err as client.ApiError).message).toBe("Tài nguyên đã đổi phiên bản.");
    expect((err as client.ApiError).code).toBe("asset_changed");
  });
});
