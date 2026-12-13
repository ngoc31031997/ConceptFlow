import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { AssetProductionState, ManifestAsset, ManifestFinding } from "../../src/api/client";
import { AssetInfoDialog } from "../../src/components/assetdesign/AssetDesignDialogs";
import { findingTargets, specLines, stateViewLines } from "../../src/components/assetdesign/assetDesignModel";
import { AssetProductionChecksBlock } from "../../src/components/assetproduction/AssetProductionChecksBlock";

const ID = "AST-PRESS-001";

function finding(check: string, key = "", asset = ID): ManifestFinding {
  return {
    id: key ? `${check}:${asset}:${key}` : `${check}:${asset}`,
    check,
    level: "warning",
    asset_id: asset,
    text: `${check} text`,
    label: "",
    accepted: false,
    why: "",
  };
}

function asset(over: Partial<ManifestAsset> = {}): ManifestAsset {
  return {
    asset_id: ID,
    concept_id: "c",
    name: "Press",
    group: "prop",
    type: "device",
    kind: "prop",
    tier: "hero",
    parent_asset_id: "",
    visual_rule_refs: [],
    palette_tokens: [],
    must_not_imply: [],
    parts: [],
    states: [],
    used_by: [],
    render: { format: "tsx", code_version: 1, status: "approved" },
    code: null,
    findings: [],
    ...over,
  };
}

const HAND = asset({ asset_id: "AST-HAND-001", name: "HandBlue" });

describe("specLines of a manifest asset", () => {
  it("lists the look, the size next to another asset, the anchor and the facing", () => {
    const lines = specLines(
      asset({ appearance: "Khung chữ C", scale: { ref: "AST-HAND-001", ratio: 3.5 }, anchor: "bottom_center", facing: "viewer" }),
      [HAND],
    );
    expect(lines).toEqual([
      { label: "Hình dáng", value: "Khung chữ C" },
      { label: "Cỡ tương đối", value: "cao bằng 3.5 lần HandBlue" },
      { label: "Điểm đặt", value: "bottom_center (đứng trên mặt)" },
      { label: "Hướng mặt", value: "Nhìn thẳng" },
    ]);
  });

  it("reads a manifest locked before the fields existed as not written", () => {
    expect(specLines(asset(), []).map((l) => l.value)).toEqual(["", "không so với tài sản nào", "", ""]);
  });

  it("adds the fixed text for an infographic and the layout for a backdrop only", () => {
    const chart = specLines(asset({ group: "infographic", content: [{ slot: "axis_x", text: "Q1" }] }), []);
    expect(chart.find((l) => l.label === "Nội dung trên hình")?.value).toBe("axis_x: Q1");
    expect(chart.find((l) => l.label === "Bố cục phông")).toBeUndefined();
    const city = specLines(
      asset({
        kind: "backdrop",
        backdrop_layout: { layers: [{ layer: "far", description: "Núi" }], horizon: "low", free_zones: ["center"] },
      }),
      [],
    );
    expect(city.find((l) => l.label === "Bố cục phông")?.value).toContain("far · Xa: Núi");
    expect(city.find((l) => l.label === "Nội dung trên hình")).toBeUndefined();
  });

  it("names the angles of each state, leaving out a state whose manifest has none", () => {
    expect(
      stateViewLines(
        asset({
          states: [
            { state_id: "idle", description: "", views: ["front", "side"], used_by_shots: [] },
            { state_id: "old", description: "", used_by_shots: [] },
          ],
        }),
      ),
    ).toEqual(["idle: Chính diện, Cạnh bên"]);
  });
});

describe("step 12 targets of the new warnings", () => {
  const blocks = (f: ManifestFinding) => findingTargets(f, asset()).map((t) => (t.shotId ? `${t.block}:${t.shotId}` : t.block));

  it("sends a missing field, a size and a part problem to the asset list", () => {
    expect(blocks(finding("spec_missing"))).toEqual(["list"]);
    expect(blocks(finding("scale_not_comparable", "AST-HAND-001"))).toEqual(["list"]);
    expect(blocks(finding("parts_mismatch"))).toEqual(["list"]);
  });

  it("sends a subject outside the free zone to its shot and to the layout", () => {
    expect(blocks(finding("outside_free_zone", "SH-004"))).toEqual(["shots:SH-004", "list"]);
  });

  it("sends a missing angle × state to the shot and the states, or to the drawing when the code lacks the cell", () => {
    expect(blocks(finding("view_state_missing", "SH-002"))).toEqual(["shots:SH-002", "list"]);
    expect(blocks(finding("view_state_missing", "code:side:pressing"))).toEqual(["draw"]);
  });
});

describe("AssetInfoDialog description fields", () => {
  it("shows the new fields and the angles of each state, and what is not written yet", () => {
    const a = asset({
      appearance: "Khung chữ C",
      scale: { ref: "AST-HAND-001", ratio: 3.5 },
      states: [{ state_id: "idle", description: "đứng yên", views: ["front", "side"], used_by_shots: ["SH-001"] }],
    });
    render(<AssetInfoDialog asset={a} assets={[HAND, a]} onClose={vi.fn()} onOpenStep11={vi.fn()} />);
    expect(screen.getByTestId("ad-info-spec-Hình dáng")).toHaveTextContent("Khung chữ C");
    expect(screen.getByTestId("ad-info-spec-Cỡ tương đối")).toHaveTextContent("cao bằng 3.5 lần HandBlue");
    expect(screen.getByTestId("ad-info-spec-Điểm đặt")).toHaveTextContent("chưa có");
    expect(screen.getByTestId("ad-info-state-idle-views")).toHaveTextContent("Chính diện, Cạnh bên");
  });

  it("opens step 11 from the dialog", () => {
    const onOpenStep11 = vi.fn();
    render(<AssetInfoDialog asset={asset()} assets={[asset()]} onClose={vi.fn()} onOpenStep11={onOpenStep11} />);
    fireEvent.click(screen.getByTestId("ad-info-step11"));
    expect(onOpenStep11).toHaveBeenCalledOnce();
  });
});

describe("step 15 checks", () => {
  it("lists the spec and angle × state warnings next to their asset", () => {
    const state = {
      status: "draft",
      checks: [
        { code: "AP-SPEC", level: "warning", asset_id: ID, text: `${ID} · thiếu anchor, facing; chạy lại AI chi tiết ở bước 11 hoặc sửa tay.` },
        { code: "AP-VIEW-STATE", level: "warning", asset_id: ID, text: `${ID} · code thiếu trạng thái “pressing” ở góc side.` },
      ],
    } as unknown as AssetProductionState;
    const onOpenAsset = vi.fn();
    render(<AssetProductionChecksBlock state={state} onOpenAsset={onOpenAsset} />);
    expect(screen.getByTestId("ap-check-0")).toHaveTextContent("AP-SPEC");
    expect(screen.getByTestId("ap-check-0")).toHaveTextContent("Cảnh báo");
    expect(screen.getByTestId("ap-check-1")).toHaveTextContent("AP-VIEW-STATE");
    expect(screen.getByTestId("ap-check-1")).toHaveTextContent("thiếu trạng thái “pressing” ở góc side");
    fireEvent.click(screen.getByTestId("ap-check-1-open"));
    expect(onOpenAsset).toHaveBeenCalledWith(ID);
  });
});
