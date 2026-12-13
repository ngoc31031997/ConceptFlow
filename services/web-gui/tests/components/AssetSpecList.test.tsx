import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { StoryboardAsset } from "../../src/api/client";
import { AssetSpecList, AssetSpecWarning } from "../../src/components/storyboard/AssetSpecList";
import { gridCountText, specMissingText } from "../../src/components/storyboard/storyboardModel";

function asset(id: string, over: Partial<StoryboardAsset> = {}): StoryboardAsset {
  return {
    asset_id: id,
    concept_id: "c",
    name: id,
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
    portrayal: "p",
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

const HAND = asset("AST-HAND-001", { name: "HandBlue" });

describe("AssetSpecList", () => {
  it("shows the look, the size next to another asset, the anchor and the facing", () => {
    const press = asset("AST-PRESS-001", {
      appearance: "Khung chữ C bằng thép",
      scale: { ref: "AST-HAND-001", ratio: 3.5 },
      anchor: "bottom_center",
      facing: "viewer",
    });
    render(<AssetSpecList asset={press} assets={[HAND, press]} testId="x" />);
    expect(screen.getByTestId("x-appearance")).toHaveTextContent("Khung chữ C bằng thép");
    expect(screen.getByTestId("x-scale")).toHaveTextContent("cao bằng 3.5 lần HandBlue");
    expect(screen.getByTestId("x-anchor")).toHaveTextContent("bottom_center (đứng trên mặt)");
    expect(screen.getByTestId("x-anchor")).toHaveTextContent("Nhìn thẳng");
  });

  it("says a field is not written yet and that no size is compared", () => {
    const a = asset("AST-A-001");
    render(<AssetSpecList asset={a} assets={[a]} testId="x" />);
    expect(screen.getByTestId("x-appearance")).toHaveTextContent("chưa có");
    expect(screen.getByTestId("x-scale")).toHaveTextContent("không so với tài sản nào");
    expect(screen.getByTestId("x-anchor")).toHaveTextContent("chưa có · chưa có");
  });

  it("shows fixed text only for infographic and interface assets", () => {
    const chart = asset("AST-CHART-001", { group: "infographic", content: [{ slot: "axis_x", text: "Q1 · Q2" }] });
    const { unmount } = render(<AssetSpecList asset={chart} assets={[chart]} testId="x" />);
    expect(screen.getByTestId("x-content")).toHaveTextContent("axis_x: Q1 · Q2");
    unmount();
    const prop = asset("AST-PROP-001");
    render(<AssetSpecList asset={prop} assets={[prop]} testId="x" />);
    expect(screen.queryByTestId("x-content")).toBeNull();
  });

  it("shows the layers, horizon and free cells of a backdrop, or that it has no layout", () => {
    const city = asset("AST-CITY-001", {
      kind: "backdrop",
      backdrop_layout: {
        layers: [
          { layer: "far", description: "Núi mờ" },
          { layer: "near", description: "Mặt đường" },
        ],
        horizon: "low",
        free_zones: ["center"],
      },
    });
    const { unmount } = render(<AssetSpecList asset={city} assets={[city]} testId="x" />);
    expect(screen.getByTestId("x-layout")).toHaveTextContent("far · Xa: Núi mờ");
    expect(screen.getByTestId("x-layout")).toHaveTextContent("near · Gần: Mặt đường");
    expect(screen.getByTestId("x-layout")).toHaveTextContent("Chân trời: Thấp · Vùng trống: Giữa");
    unmount();
    const bare = asset("AST-CITY-002", { kind: "backdrop" });
    render(<AssetSpecList asset={bare} assets={[bare]} testId="x" />);
    expect(screen.getByTestId("x-layout")).toHaveTextContent("chưa có");
  });

  it("shows the angles of each state: the first has every angle, another with none has the first angle only", () => {
    const press = asset("AST-PRESS-001", {
      views: ["front", "side"],
      states: [
        { state_id: "idle", description: "a", views: ["front", "side"] },
        { state_id: "pressing", description: "b", views: [] },
        { state_id: "done", description: "c", views: ["side"] },
      ],
    });
    render(<AssetSpecList asset={press} assets={[press]} testId="x" />);
    const text = screen.getByTestId("x-state-views").textContent ?? "";
    expect(text).toContain("idle: Chính diện, Cạnh bên");
    expect(text).toContain("pressing: Chính diện");
    expect(text).not.toContain("pressing: Chính diện, Cạnh bên");
    expect(text).toContain("done: Cạnh bên");
  });
});

describe("AssetSpecWarning", () => {
  it("names the fields the server says are missing and says drawing is still possible", () => {
    const a = asset("AST-A-001", { spec_missing: ["appearance", "backdrop_layout"] });
    render(<AssetSpecWarning asset={a} testId="warn" />);
    expect(screen.getByTestId("warn")).toHaveTextContent("Thiếu: hình dáng, bố cục phông");
    expect(screen.getByTestId("warn")).toHaveTextContent("Vẫn vẽ được");
  });

  it("shows nothing when the server found nothing missing, whatever the fields hold", () => {
    const a = asset("AST-A-001", { spec_missing: [] });
    render(<AssetSpecWarning asset={a} testId="warn" />);
    expect(screen.queryByTestId("warn")).toBeNull();
  });
});

describe("storyboardModel description helpers", () => {
  it("counts the cells of the state grid", () => {
    expect(gridCountText(asset("A", { states: [] }))).toBe("");
    expect(
      gridCountText(
        asset("A", {
          views: ["front", "side"],
          states: [
            { state_id: "a", description: "x", views: ["front", "side"] },
            { state_id: "b", description: "x", views: [] },
          ],
        }),
      ),
    ).toBe("3 ô sẽ vẽ / 4 ô có thể");
  });

  it("keeps a field name it does not know as it is", () => {
    expect(specMissingText(["anchor", "mystery"])).toBe("điểm đặt, mystery");
  });
});
