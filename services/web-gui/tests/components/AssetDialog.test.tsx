import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as apiClient from "../../src/api/client";
import type { AssetTypeCatalog, StoryboardAsset } from "../../src/api/client";
import { AssetDialog } from "../../src/components/storyboard/AssetDialog";

const CATALOG: AssetTypeCatalog = {
  groups: [
    { group_id: "character", label: "Nhân vật" },
    { group_id: "prop", label: "Đạo cụ" },
  ],
  types: [
    { type_id: "human", group_id: "character", kind: "character", label: "Người", needs_articulation: true, needs_states: true, layer_hints: "xương, biểu cảm" },
    { type_id: "device", group_id: "prop", kind: "prop", label: "Máy, thiết bị có cơ chế", needs_articulation: true, needs_states: true, layer_hints: "bộ phận chạy" },
    { type_id: "component", group_id: "prop", kind: "prop", label: "Bộ phận gắn vào tài sản khác", needs_articulation: false, needs_states: false, layer_hints: "" },
  ],
};

function asset(id: string, over: Partial<StoryboardAsset> = {}): StoryboardAsset {
  return {
    asset_id: id,
    concept_id: "props.machine",
    name: "Machine",
    kind: "prop",
    group: "",
    type: "",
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

const MACHINE = asset("AST-MACHINE-001");
const TUBE = asset("AST-TUBE-001", { name: "Tube" });

function renderDialog(current: StoryboardAsset | null, extra: { catalog?: AssetTypeCatalog | null; catalogError?: string } = {}) {
  const onSave = vi.fn().mockResolvedValue(undefined);
  render(
    <AssetDialog
      open
      onClose={() => {}}
      asset={current}
      unitIds={["VP-001"]}
      assets={[MACHINE, TUBE]}
      catalog={extra.catalog === undefined ? CATALOG : extra.catalog}
      catalogError={extra.catalogError ?? ""}
      onSave={onSave}
    />,
  );
  return onSave;
}

function optionLabels(testId: string): string[] {
  return Array.from(screen.getByTestId(testId).querySelectorAll("option")).map((o) => o.textContent ?? "");
}

beforeEach(() => {
  vi.spyOn(apiClient, "listIllustrations").mockResolvedValue([]);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("AssetDialog type and states", () => {
  it("offers only the types of the chosen group, in full, and fixes the kind from the type", () => {
    renderDialog(MACHINE);
    expect(screen.getByTestId("sb-asset-type")).toBeDisabled();
    fireEvent.change(screen.getByTestId("sb-asset-group"), { target: { value: "prop" } });
    expect(optionLabels("sb-asset-type")).toEqual([
      "Chưa chọn loại",
      "device · Máy, thiết bị có cơ chế",
      "component · Bộ phận gắn vào tài sản khác",
    ]);
    fireEvent.change(screen.getByTestId("sb-asset-type"), { target: { value: "device" } });
    expect(screen.getByTestId("sb-asset-kind")).toBeDisabled();
    expect(screen.getByTestId("sb-asset-kind")).toHaveValue("prop");
    expect(screen.getByTestId("sb-asset-type-hint")).toHaveTextContent("cần khai bộ phận cử động trước khi vẽ");
    expect(screen.getByTestId("sb-asset-type-hint")).toHaveTextContent("bộ phận chạy");
  });

  it("clears a type that belongs to another group when the group changes", () => {
    renderDialog(MACHINE);
    fireEvent.change(screen.getByTestId("sb-asset-group"), { target: { value: "prop" } });
    fireEvent.change(screen.getByTestId("sb-asset-type"), { target: { value: "device" } });
    fireEvent.change(screen.getByTestId("sb-asset-group"), { target: { value: "character" } });
    expect(screen.getByTestId("sb-asset-type")).toHaveValue("");
    expect(screen.getByTestId("sb-asset-kind")).toBeEnabled();
  });

  it("will not save a component until it names the asset it is attached to", () => {
    renderDialog(MACHINE);
    fireEvent.change(screen.getByTestId("sb-asset-group"), { target: { value: "prop" } });
    fireEvent.change(screen.getByTestId("sb-asset-type"), { target: { value: "component" } });
    expect(screen.getByTestId("sb-asset-parent-error")).toBeInTheDocument();
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
    expect(optionLabels("sb-asset-parent")).toEqual(["— không —", "Tube (AST-TUBE-001)"]);
    fireEvent.change(screen.getByTestId("sb-asset-parent"), { target: { value: "AST-TUBE-001" } });
    expect(screen.queryByTestId("sb-asset-parent-error")).toBeNull();
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeEnabled();
  });

  it("saves only the type, rules and states that changed", async () => {
    const onSave = renderDialog(MACHINE);
    fireEvent.change(screen.getByTestId("sb-asset-group"), { target: { value: "prop" } });
    fireEvent.change(screen.getByTestId("sb-asset-type"), { target: { value: "device" } });
    fireEvent.change(screen.getByTestId("sb-asset-rule-refs"), { target: { value: "color_system\nvisual_language.shape_rules" } });
    fireEvent.click(screen.getByTestId("sb-asset-state-add"));
    fireEvent.change(screen.getByTestId("sb-asset-state-0-id"), { target: { value: "idle_empty" } });
    fireEvent.change(screen.getByTestId("sb-asset-state-0-description"), { target: { value: " đứng yên, ổ khoá trống " } });
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith({
        type: "device",
        visual_rule_refs: ["color_system", "visual_language.shape_rules"],
        states: [{ state_id: "idle_empty", description: "đứng yên, ổ khoá trống", views: ["front"] }],
      }),
    );
  });

  it("holds the save while a state id is not snake_case, repeated or has no description", () => {
    renderDialog(MACHINE);
    fireEvent.click(screen.getByTestId("sb-asset-state-add"));
    fireEvent.change(screen.getByTestId("sb-asset-state-0-id"), { target: { value: "Đang chạy" } });
    fireEvent.change(screen.getByTestId("sb-asset-state-0-description"), { target: { value: "bánh răng quay" } });
    expect(screen.getByTestId("sb-asset-states-error")).toHaveTextContent("chữ thường tiếng Anh");
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
    fireEvent.change(screen.getByTestId("sb-asset-state-0-id"), { target: { value: "running" } });
    fireEvent.click(screen.getByTestId("sb-asset-state-add"));
    fireEvent.change(screen.getByTestId("sb-asset-state-1-id"), { target: { value: "running" } });
    fireEvent.change(screen.getByTestId("sb-asset-state-1-description"), { target: { value: "lặp" } });
    expect(screen.getByTestId("sb-asset-states-error")).toHaveTextContent("hai lần");
    fireEvent.change(screen.getByTestId("sb-asset-state-1-id"), { target: { value: "stopped" } });
    fireEvent.change(screen.getByTestId("sb-asset-state-1-description"), { target: { value: "  " } });
    expect(screen.getByTestId("sb-asset-states-error")).toHaveTextContent("thiếu mô tả");
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
  });

  it("tells that the catalog could not be read instead of showing an empty list", () => {
    renderDialog(MACHINE, { catalog: null, catalogError: "502" });
    expect(screen.getByTestId("sb-asset-type-error")).toHaveTextContent("502");
    expect(screen.getByTestId("sb-asset-group")).toBeDisabled();
    expect(screen.getByTestId("sb-asset-kind")).toBeEnabled();
  });

  it("opens an asset with no type or states as it was, and keeps its old expressions editable", async () => {
    const onSave = renderDialog(asset("AST-OLD-001", { expressions: ["trôi"] }));
    expect(screen.getByTestId("sb-asset-group")).toHaveValue("");
    expect(screen.getByTestId("sb-asset-type")).toHaveValue("");
    expect(screen.getByTestId("sb-asset-expressions")).toHaveValue("trôi");
    expect(screen.getByTestId("sb-asset-dialog-confirm")).toBeDisabled();
    fireEvent.change(screen.getByTestId("sb-asset-expressions"), { target: { value: "trôi\nxoay" } });
    fireEvent.click(screen.getByTestId("sb-asset-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalledWith({ expressions: ["trôi", "xoay"] }));
  });

  it("hides the old expressions once the asset has states, and shows an asset's stored type", () => {
    renderDialog(
      asset("AST-NEW-001", {
        expressions: ["trôi"],
        group: "prop",
        type: "device",
        states: [{ state_id: "idle", description: "đứng yên", views: ["front"] }],
        visual_rule_refs: ["color_system"],
      }),
    );
    expect(screen.queryByTestId("sb-asset-expressions")).toBeNull();
    expect(screen.getByTestId("sb-asset-group")).toHaveValue("prop");
    expect(screen.getByTestId("sb-asset-type")).toHaveValue("device");
    expect(screen.getByTestId("sb-asset-state-0-id")).toHaveValue("idle");
    expect(screen.getByTestId("sb-asset-rule-refs")).toHaveValue("color_system");
  });

  it("warns that a drawn asset goes back to unrendered when its states change", () => {
    renderDialog(asset("AST-DRAWN-001", { status: "drawn", used_by: ["SH-001"] }));
    fireEvent.click(screen.getByTestId("sb-asset-state-add"));
    fireEvent.change(screen.getByTestId("sb-asset-state-0-id"), { target: { value: "open" } });
    fireEvent.change(screen.getByTestId("sb-asset-state-0-description"), { target: { value: "mở" } });
    expect(screen.getByTestId("sb-asset-impact")).toHaveTextContent("SH-001");
  });
});
