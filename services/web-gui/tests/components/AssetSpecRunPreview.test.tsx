import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StoryboardRunPreview } from "../../src/components/storyboard/StoryboardRunPreview";

describe("StoryboardRunPreview description fields", () => {
  it("shows the size, anchor and facing the AI gave an asset of the list", () => {
    render(
      <StoryboardRunPreview
        kind="assets"
        preview={[
          {
            name: "HydraulicPress",
            kind: "prop",
            tier: "hero",
            closest_view: "close",
            type: "device",
            group: "prop",
            views: ["front"],
            interactions: [],
            units: [],
            scale: { ref: "HandBlue", ratio: 3.5 },
            anchor: "bottom_center",
            facing: "viewer",
          },
          { name: "Bare", kind: "prop", tier: "support", closest_view: "close", views: ["front"], interactions: [], units: [], scale: { ref: "", ratio: 0 }, anchor: "", facing: "" },
        ]}
      />,
    );
    expect(screen.getByTestId("ai-run-preview-scale")).toHaveTextContent("Cỡ: cao bằng 3.5 lần HandBlue");
    expect(screen.getAllByTestId("ai-run-preview-place")).toHaveLength(1);
    expect(screen.getByTestId("ai-run-preview-place")).toHaveTextContent("Điểm đặt: Đáy giữa · đứng trên mặt");
    expect(screen.getByTestId("ai-run-preview-place")).toHaveTextContent("Hướng mặt: Nhìn thẳng");
  });

  it("shows the look, fixed text, backdrop layout and the angles of each state of one asset's detail", () => {
    render(
      <StoryboardRunPreview
        kind="asset_detail"
        preview={{
          portrayal: "Biểu đồ sạch",
          appearance: "Cột đứng bốn màu",
          palette_tokens: [],
          must_not_imply: [],
          visual_rule_refs: [],
          states: [{ state_id: "full", description: "đủ cột", views: ["front", "side"] }],
          articulation: [],
          content: [
            { slot: "axis_x", text: "Q1 · Q2" },
            { slot: "bar_4", text: "310" },
          ],
          backdrop_layout: {
            layers: [{ layer: "far", description: "Núi" }],
            horizon: "high",
            free_zones: ["upper_center", "center"],
          },
        }}
      />,
    );
    expect(screen.getByTestId("ai-run-preview-appearance")).toHaveTextContent("Cột đứng bốn màu");
    expect(screen.getByTestId("ai-run-preview-content")).toHaveTextContent("axis_x: Q1 · Q2; bar_4: 310");
    expect(screen.getByTestId("ai-run-preview-layout")).toHaveTextContent("far · Xa: Núi");
    expect(screen.getByTestId("ai-run-preview-layout")).toHaveTextContent("Chân trời: Cao");
    expect(screen.getByTestId("ai-run-preview-layout")).toHaveTextContent("Trên-giữa, Giữa");
    expect(screen.getByTestId("ai-run-preview-states")).toHaveTextContent("full: đủ cột (góc: Chính diện, Cạnh bên)");
  });

  it("says a detail reply has no fixed text or layout when it carries none", () => {
    render(
      <StoryboardRunPreview
        kind="asset_detail"
        preview={{ portrayal: "x", states: [], articulation: [], content: [], backdrop_layout: null }}
      />,
    );
    expect(screen.getByTestId("ai-run-preview-content")).toHaveTextContent("(không có)");
    expect(screen.getByTestId("ai-run-preview-layout")).toHaveTextContent("(không có)");
    expect(screen.getByTestId("ai-run-preview-appearance")).toHaveTextContent("(không có)");
  });
});
