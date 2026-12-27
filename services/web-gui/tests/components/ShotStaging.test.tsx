import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { AnimationShotPreview, MotionRenderError } from "../../src/api/client";
import { ShotRunPreview } from "../../src/components/animationproduction/ShotDialogs";
import { canRender } from "../../src/components/animationproduction/animationModel";
import { MotionRunPreview } from "../../src/components/motion/MotionShotFix";
import { attachText, renderErrorDetail } from "../../src/components/motion/motionModel";
import { StoryboardRunPreview } from "../../src/components/storyboard/StoryboardRunPreview";

const SHOT = {
  shot_id: "SH-001",
  beat_id: "b1",
  unit_id: "VP-001",
  frame_path: "",
  script_refs: [],
  is_static: false,
  duration_seconds: 4,
  start_state: {},
  actions: [],
  end_state: {},
  narration_sync: [],
  transition_out: null,
  technical_risks: [],
  extra_placements: [
    { asset_id: "AST-B", attach_to: { asset_id: "AST-A", part: "arm", side: "above" as const }, angle: "", state: "" },
    { asset_id: "AST-C", attach_to: { asset_id: "AST-A", part: "", side: "on" as const }, angle: "", state: "" },
    { asset_id: "AST-D", position: "upper_left", angle: "", state: "" },
  ],
};

describe("attached placements and first/last frames", () => {
  it("writes an attachment with its part and side, or the whole asset", () => {
    expect(attachText({ asset_id: "AST-A", part: "arm", side: "above" })).toBe(
      "gắn vào “arm” của AST-A (phía trên)",
    );
    expect(attachText({ asset_id: "AST-A", part: "", side: "left" })).toBe(
      "gắn vào cả AST-A (bên trái)",
    );
  });

  it("names the assets, part and share a builder error carries", () => {
    const e: MotionRenderError = {
      code: "MS-PLACEMENT-OVERLAP",
      action_id: "",
      text: "đè nhau",
      asset_id: "AST-A",
      other_asset_id: "AST-B",
      share: 0.42,
    };
    expect(renderErrorDetail(e)).toBe(" (AST-A, với AST-B, chồng 42%)");
    expect(renderErrorDetail({ code: "x", action_id: "", text: "" })).toBe("");
  });

  it("shows the first and the last frame of a previewed shot and the attachments of its card", () => {
    render(
      <MotionRunPreview
        projectId="p1"
        preview={{
          beat_id: "b1",
          shots: [SHOT],
          checks: [],
          stills: [{ shot_id: "SH-001", first_png_base64: "FIRST", still_png_base64: "LAST" }],
        }}
      />,
    );
    expect(screen.getByTestId("ms-first-SH-001")).toHaveAttribute("src", "data:image/png;base64,FIRST");
    expect(screen.getByTestId("ms-still-SH-001")).toHaveAttribute("src", "data:image/png;base64,LAST");
    const params = screen.getByTestId("ms-preview-SH-001-params");
    expect(params).toHaveTextContent("gắn vào “arm” của AST-A (phía trên)");
    expect(params).toHaveTextContent("gắn vào cả AST-A (đè lên)");
    expect(params).toHaveTextContent("Trên trái");
  });

  it("shows the builder errors with their assets when a shot cannot be built", () => {
    render(
      <MotionRunPreview
        projectId="p1"
        preview={{
          beat_id: "b1",
          shots: [SHOT],
          checks: [],
          stills: [
            {
              shot_id: "SH-001",
              render_errors: [
                { code: "MS-ATTACH-PART", action_id: "", text: "thiếu Part", asset_id: "AST-B", part: "arm" },
              ],
            },
          ],
        }}
      />,
    );
    const box = screen.getByTestId("ms-still-SH-001-errors");
    expect(box).toHaveTextContent("MS-ATTACH-PART");
    expect(box).toHaveTextContent("bộ phận “arm”");
    expect(screen.queryByTestId("ms-first-SH-001")).not.toBeInTheDocument();
  });

  it("shows the first frame and the attachments in a step 16 shot preview", () => {
    const preview: AnimationShotPreview = {
      shot_id: "SH-001",
      timeline: { extra_placements: SHOT.extra_placements, tracks: [] },
      checks: [],
      creator_kept: [],
      first_png_base64: "FIRST",
      still_png_base64: "LAST",
      revision: 1,
    };
    render(<ShotRunPreview preview={preview} />);
    expect(screen.getByTestId("an-run-first")).toHaveAttribute("src", "data:image/png;base64,FIRST");
    expect(screen.getByTestId("an-run-still")).toHaveAttribute("src", "data:image/png;base64,LAST");
    expect(screen.getByTestId("an-run-preview")).toHaveTextContent("AST-B gắn vào “arm” của AST-A (phía trên)");
  });

  it("keeps a shot with a blocking attach check from render", () => {
    const base = {
      status: "draft",
      timeline: { extra_placements: [], tracks: [{ action_id: "ACT-1", params: { a: 1 } }] },
    };
    for (const code of ["AN-ATTACH", "AN-PLACEMENT-OVERLAP", "AN-ATTACH-PART"]) {
      const shot = { ...base, checks: [{ code, level: "error", text: "x" }] };
      expect(canRender(shot as never)).toBe(false);
    }
  });

  it("highlights an asset drawing that paints its own background with its coverage", () => {
    render(
      <StoryboardRunPreview
        kind="asset_draw"
        preview={{ code: "x", png_base64: "AAAA", warnings: [], own_background: true, coverage: 0.96 }}
      />,
    );
    expect(screen.getByTestId("ai-run-draw-own-background")).toHaveTextContent("phủ 96% hộp bao");
  });

  it("shows nothing extra for a drawing without its own background", () => {
    render(
      <StoryboardRunPreview
        kind="asset_draw"
        preview={{ code: "x", png_base64: "AAAA", warnings: [], own_background: false, coverage: 0.3 }}
      />,
    );
    expect(screen.queryByTestId("ai-run-draw-own-background")).not.toBeInTheDocument();
  });
});
