import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StoryboardRunPreview } from "../../src/components/storyboard/StoryboardRunPreview";

describe("StoryboardRunPreview new asset fields", () => {
  it("shows the group, type and parent the AI gave each asset of the list", () => {
    render(
      <StoryboardRunPreview
        kind="assets"
        preview={[
          { name: "StateBox", kind: "prop", tier: "support", closest_view: "close", type: "component", group: "prop", parent: "PRNGMachine", views: ["front"], interactions: [], units: ["VP-001"] },
          { name: "Hero", kind: "character", tier: "hero", closest_view: "close", type: "", group: "", parent: "", views: ["front"], interactions: [], units: [] },
        ]}
      />,
    );
    const types = screen.getAllByTestId("ai-run-preview-type");
    expect(types).toHaveLength(1);
    expect(types[0]).toHaveTextContent("Loại: prop · component · gắn vào PRNGMachine");
  });

  it("shows the rules, states and moving parts of one asset's detail before it is applied", () => {
    render(
      <StoryboardRunPreview
        kind="asset_detail"
        preview={{
          portrayal: "Máy cũ",
          palette_tokens: ["accent"],
          must_not_imply: [],
          visual_rule_refs: ["color_system", "visual_language.shape_rules"],
          states: [
            { state_id: "idle", description: "đứng yên" },
            { state_id: "running", description: "bánh răng quay" },
          ],
          articulation: [{ part: "gears", pivot: "tâm cụm" }],
        }}
      />,
    );
    expect(screen.getByTestId("ai-run-preview-rules")).toHaveTextContent("color_system, visual_language.shape_rules");
    expect(screen.getByTestId("ai-run-preview-states")).toHaveTextContent("idle: đứng yên; running: bánh răng quay");
    expect(screen.getByTestId("ai-run-preview-articulation")).toHaveTextContent("gears (tâm cụm)");
  });

  it("names the state of each asset in the shots a unit run would store", () => {
    render(
      <StoryboardRunPreview
        kind="unit"
        preview={[{ shot_id: "SH-009", shot_purpose: "Mở đầu", action_summary: "Chạy", asset_refs: [{ asset_id: "AST-A-001", state: "running" }, "AST-B-001", { asset_id: "AST-C-001", state: "" }] }]}
      />,
    );
    expect(screen.getByTestId("ai-run-preview")).toHaveTextContent("Tài sản: AST-A-001 [running], AST-B-001, AST-C-001");
  });
});
