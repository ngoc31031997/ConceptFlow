import { describe, expect, it } from "vitest";
import { storyboardFocusOf, storyboardRoute } from "../../src/utils/flow";

describe("storyboardRoute", () => {
  it("opens the storyboard screen without a focus", () => {
    expect(storyboardRoute("p1")).toBe("/projects/p1/storyboard");
  });

  it("carries the asset, the block and the shot as encoded query parameters", () => {
    expect(storyboardRoute("p1", { assetId: "AST-A B/1", block: "shots", shotId: "SH-02" })).toBe(
      "/projects/p1/storyboard?focus=AST-A+B%2F1&block=shots&shot=SH-02",
    );
  });

  it("reads back the focus it wrote", () => {
    for (const focus of [
      { assetId: "AST-X-001", block: "list" as const },
      { assetId: "AST-X-001", block: "draw" as const },
      { assetId: "AST-X-001", block: "shots" as const, shotId: "SH-07" },
      { assetId: "AST-X-001", block: "list" as const, fixes: ["Chưa có loại và trạng thái", "Shot SH-02 cần trạng thái «open» & «shut»"] },
    ]) {
      const url = storyboardRoute("p1", focus);
      expect(storyboardFocusOf(new URLSearchParams(url.split("?")[1]))).toEqual(focus);
    }
  });

  it("has no focus without an asset and falls back to the drawing for an unknown block", () => {
    expect(storyboardFocusOf(new URLSearchParams("block=list"))).toBeNull();
    expect(storyboardFocusOf(new URLSearchParams("focus=AST-1&block=bogus"))).toEqual({ assetId: "AST-1", block: "draw" });
  });
});
