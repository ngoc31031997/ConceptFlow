import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as apiClient from "../../src/api/client";
import type { AssetTypeCatalog, StoryboardAsset } from "../../src/api/client";
import { AssetDialog } from "../../src/components/storyboard/AssetDialog";

const CATALOG: AssetTypeCatalog = {
  groups: [
    { group_id: "prop", label: "Đạo cụ" },
    { group_id: "infographic", label: "Đồ hoạ thông tin" },
    { group_id: "scene", label: "Bối cảnh" },
  ],
  types: [
    { type_id: "device", group_id: "prop", kind: "prop", label: "Máy", needs_articulation: true, needs_states: true, layer_hints: "" },
    { type_id: "chart", group_id: "infographic", kind: "graphic", label: "Biểu đồ", needs_articulation: false, needs_states: true, layer_hints: "" },
    { type_id: "backdrop", group_id: "scene", kind: "backdrop", label: "Phông nền", needs_articulation: false, needs_states: false, layer_hints: "" },
  ],
};

function asset(id: string, over: Partial<StoryboardAsset> = {}): StoryboardAsset {
  return {
    asset_id: id,
    concept_id: "props.machine",
    name: "Machine",
    kind: "prop",
    group: "prop",
    type: "device",
    parent_asset_id: "",
    visual_rule_refs: [],
    states: [],
    tier: "hero",
    closest_view: "close",
    interactions: [],
    views: ["front"],
    articulation: [],
    detail_level: "rich",
    portrayal: "Máy cũ kỹ",
    appearance: "",
    scale: { ref: "", ratio: 0 },
    anchor: "",
    facing: "",
    content: [],
    backdrop_layout: null,
    spec_missing: [],
    must_not_imply: [],
    palette_tokens: [],
    expressions: [],
    base_illustration_id: "",
    units: [],
    has_detail: true,
    version: 1,
    preview_path: "",
    status: "planned",
    to_library: true,
    library_folder_id: "",
    library_illustration_id: "",
    warnings: [],
    list_status: "approved",
    creator_fields: [],
    used_by: [],
    ...over,
  };
}

const TUBE = asset("AST-TUBE-001", { name: "Tube" });

const CHART = asset("AST-CHART-001", {
  name: "Chart",
  kind: "graphic",
  group: "infographic",
  type: "chart",
  content: [{ slot: "axis_x", text: "Q1 · Q2" }],
});

const BACKDROP = asset("AST-CITY-001", {
  name: "City",
  kind: "backdrop",
  group: "scene",
  type: "backdrop",
  backdrop_layout: {
    layers: [
      { layer: "far", description: "Núi mờ" },
      { layer: "near", description: "Mặt đường" },
    ],
    horizon: "low",
    free_zones: ["center", "upper_center"],
  },
});

function renderSpec(current: StoryboardAsset) {
  const onSave = vi.fn().mockResolvedValue(undefined);
  render(
    <AssetDialog
      open
      onClose={() => {}}
      asset={current}
      unitIds={["VP-001"]}
      assets={[TUBE, current]}
      catalog={CATALOG}
      catalogError=""
      onSave={onSave}
    />,
  );
  return onSave;
}

beforeEach(() => {
  vi.spyOn(apiClient, "listIllustrations").mockResolvedValue([]);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("AssetDialog size, anchor and facing", () => {
  it("sends a hand edit of the look, the size, the anchor and the facing in the body the server reads", async () => {
    const onSave = renderSpec(asset("AST-PRESS-001", { name: "Press" }));
    fireEvent.change(screen.getByTestId("sb-asset-appearance"), { target: { value: " Khung chữ C bằng thép " } });
    fireEvent.change(screen.getByTestId("sb-asset-scale-ref"), { target: { value: "AST-TUBE-001" } });
    fireEvent.change(screen.getByTestId("sb-asset-scale-ratio"), { target: { value: "3,5" } });
    fireEvent.change(screen.getByTestId("sb-asset-anchor"), { target: { value: "bottom_center" } });
    fireEvent.change(screen.getByTestId("sb-asset-facing"), { target: { value: "viewer" } });
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith({
        appearance: "Khung chữ C bằng thép",
        scale: { ref: "AST-TUBE-001", ratio: 3.5 },
        anchor: "bottom_center",
        facing: "viewer",
      }),
    );
  });

  it("will not save a size that names an asset without a ratio above zero", () => {
    renderSpec(asset("AST-PRESS-001"));
    expect(screen.getByTestId("sb-asset-scale-ratio")).toBeDisabled();
    fireEvent.change(screen.getByTestId("sb-asset-scale-ref"), { target: { value: "AST-TUBE-001" } });
    expect(screen.getByTestId("sb-asset-scale-error")).toBeInTheDocument();
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
    fireEvent.change(screen.getByTestId("sb-asset-scale-ratio"), { target: { value: "0" } });
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
    fireEvent.change(screen.getByTestId("sb-asset-scale-ratio"), { target: { value: "0.15" } });
    expect(screen.queryByTestId("sb-asset-scale-error")).toBeNull();
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeEnabled();
  });

  it("sends a ratio of 0 when the size is cleared", async () => {
    const onSave = renderSpec(asset("AST-PRESS-001", { scale: { ref: "AST-TUBE-001", ratio: 2 } }));
    expect(screen.getByTestId("sb-asset-scale-ratio")).toHaveValue("2");
    fireEvent.change(screen.getByTestId("sb-asset-scale-ref"), { target: { value: "" } });
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalledWith({ scale: { ref: "", ratio: 0 } }));
  });
});

describe("AssetDialog fixed text", () => {
  it("edits the fixed text rows of an infographic", async () => {
    const onSave = renderSpec(CHART);
    expect(screen.getByTestId("sb-asset-content-0-slot")).toHaveValue("axis_x");
    fireEvent.change(screen.getByTestId("sb-asset-content-0-text"), { target: { value: "Q1 · Q2 · Q3" } });
    fireEvent.click(screen.getByTestId("sb-asset-content-add"));
    fireEvent.change(screen.getByTestId("sb-asset-content-1-slot"), { target: { value: "bar_1" } });
    fireEvent.change(screen.getByTestId("sb-asset-content-1-text"), { target: { value: "120" } });
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith({
        content: [
          { slot: "axis_x", text: "Q1 · Q2 · Q3" },
          { slot: "bar_1", text: "120" },
        ],
      }),
    );
  });

  it("does not offer fixed text to a prop", () => {
    renderSpec(asset("AST-PRESS-001"));
    expect(screen.queryByTestId("sb-asset-content")).toBeNull();
  });

  it("sends an empty content list when the asset moves out of the infographic group", async () => {
    const onSave = renderSpec(CHART);
    fireEvent.change(screen.getByTestId("sb-asset-group"), { target: { value: "prop" } });
    fireEvent.change(screen.getByTestId("sb-asset-type"), { target: { value: "device" } });
    expect(screen.queryByTestId("sb-asset-content")).toBeNull();
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    const body = onSave.mock.calls[0][0] as Record<string, unknown>;
    expect(body.content).toEqual([]);
    expect(body.type).toBe("device");
  });

  it("blocks a content slot that is not snake_case, repeated, or has no text", () => {
    renderSpec(CHART);
    fireEvent.click(screen.getByTestId("sb-asset-content-add"));
    expect(screen.getByTestId("sb-asset-content-error")).toBeInTheDocument();
    fireEvent.change(screen.getByTestId("sb-asset-content-1-slot"), { target: { value: "axis_x" } });
    fireEvent.change(screen.getByTestId("sb-asset-content-1-text"), { target: { value: "x" } });
    expect(screen.getByTestId("sb-asset-content-error")).toHaveTextContent("hai lần");
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
  });
});

describe("AssetDialog backdrop layout", () => {
  it("sends the layout with the layers far to near and the free cells in grid order", async () => {
    const onSave = renderSpec(BACKDROP);
    expect(screen.getByTestId("sb-asset-layer-far")).toHaveValue("Núi mờ");
    expect(screen.getByTestId("sb-asset-layer-mid")).toHaveValue("");
    expect(screen.getByTestId("sb-asset-horizon")).toHaveValue("low");
    expect(screen.getByTestId("sb-asset-zone-center")).toBeChecked();
    fireEvent.change(screen.getByTestId("sb-asset-layer-sky"), { target: { value: "Bầu trời chạng vạng" } });
    fireEvent.click(screen.getByTestId("sb-asset-zone-lower_center"));
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith({
        backdrop_layout: {
          layers: [
            { layer: "sky", description: "Bầu trời chạng vạng" },
            { layer: "far", description: "Núi mờ" },
            { layer: "near", description: "Mặt đường" },
          ],
          horizon: "low",
          free_zones: ["upper_center", "center", "lower_center"],
        },
      }),
    );
  });

  it("does not offer the layout to an asset that is not a backdrop", () => {
    renderSpec(CHART);
    expect(screen.queryByTestId("sb-asset-layout")).toBeNull();
  });

  it("sends a null layout when every layer is cleared, and says the horizon and zones are not kept", async () => {
    const onSave = renderSpec(BACKDROP);
    fireEvent.change(screen.getByTestId("sb-asset-layer-far"), { target: { value: "" } });
    fireEvent.change(screen.getByTestId("sb-asset-layer-near"), { target: { value: " " } });
    expect(screen.getByTestId("sb-asset-layout-none")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalledWith({ backdrop_layout: null }));
  });

  it("keeps a layer outside the four drawer layers visible and will not save it", () => {
    renderSpec(
      asset("AST-CITY-002", {
        kind: "backdrop",
        group: "scene",
        type: "backdrop",
        backdrop_layout: { layers: [{ layer: "foreground", description: "Cỏ" }], horizon: "none", free_zones: [] },
      }),
    );
    expect(screen.getByTestId("sb-asset-layer-foreground")).toHaveValue("Cỏ");
    expect(screen.getByTestId("sb-asset-layer-error")).toHaveTextContent("foreground");
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
  });
});

describe("AssetDialog angles of each state", () => {
  const PRESS = asset("AST-PRESS-001", {
    views: ["front", "side"],
    states: [
      { state_id: "idle", description: "đứng yên", views: ["front", "side"] },
      { state_id: "pressing", description: "ép", views: ["front"] },
    ],
  });

  it("locks every angle of the first state and picks the angles of the others", async () => {
    const onSave = renderSpec(PRESS);
    expect(screen.getByTestId("sb-asset-state-0-view-front")).toBeChecked();
    expect(screen.getByTestId("sb-asset-state-0-view-front")).toBeDisabled();
    expect(screen.getByTestId("sb-asset-state-0-view-side")).toBeChecked();
    expect(screen.getByTestId("sb-asset-state-0-view-side")).toBeDisabled();
    expect(screen.getByTestId("sb-asset-state-1-view-front")).toBeChecked();
    expect(screen.getByTestId("sb-asset-state-1-view-side")).not.toBeChecked();
    expect(screen.getByTestId("sb-asset-grid-count")).toHaveTextContent("3 ô sẽ vẽ / 4 ô có thể");
    fireEvent.click(screen.getByTestId("sb-asset-state-1-view-side"));
    expect(screen.getByTestId("sb-asset-grid-count")).toHaveTextContent("4 ô sẽ vẽ / 4 ô có thể");
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith({
        states: [
          { state_id: "idle", description: "đứng yên", views: ["front", "side"] },
          { state_id: "pressing", description: "ép", views: ["front", "side"] },
        ],
      }),
    );
  });

  it("drops an angle the asset loses from the states that used it", async () => {
    const onSave = renderSpec(PRESS);
    fireEvent.click(screen.getByTestId("sb-asset-view-side"));
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    const body = onSave.mock.calls[0][0] as { views: string[]; states: { views: string[] }[] };
    expect(body.views).toEqual(["front"]);
    expect(body.states.map((s) => s.views)).toEqual([["front"], ["front"]]);
  });

  it("opens an asset as the server sent it without calling it changed", () => {
    renderSpec(PRESS);
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
  });

  it("hides the angle ticks of a state when the asset has one angle", () => {
    renderSpec(asset("AST-ONE-001", { states: [{ state_id: "idle", description: "x", views: ["front"] }] }));
    expect(screen.queryByTestId("sb-asset-state-0-views")).toBeNull();
    expect(screen.getByTestId("sb-asset-grid-count")).toHaveTextContent("1 ô sẽ vẽ / 1 ô có thể");
  });

  it("adds a new state with no angle picked, which the server reads as the first angle only", async () => {
    const onSave = renderSpec(PRESS);
    fireEvent.click(screen.getByTestId("sb-asset-state-add"));
    fireEvent.change(screen.getByTestId("sb-asset-state-2-id"), { target: { value: "done" } });
    fireEvent.change(screen.getByTestId("sb-asset-state-2-description"), { target: { value: "xong" } });
    expect(screen.getByTestId("sb-asset-grid-count")).toHaveTextContent("4 ô sẽ vẽ / 6 ô có thể");
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    const body = onSave.mock.calls[0][0] as { states: { state_id: string; views: string[] }[] };
    expect(body.states[2]).toEqual({ state_id: "done", description: "xong", views: [] });
  });
});
