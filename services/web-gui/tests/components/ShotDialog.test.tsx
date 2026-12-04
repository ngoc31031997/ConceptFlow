import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { StoryboardAsset, StoryboardShot, StoryboardUnit } from "../../src/api/client";
import { ShotDialog } from "../../src/components/storyboard/ShotDialog";

function asset(id: string, name: string, views: StoryboardAsset["views"]): StoryboardAsset {
  return { asset_id: id, name, views, states: [] } as unknown as StoryboardAsset;
}

const ASSETS = [
  asset("AST-HERO-001", "Thỏ", ["front", "side"]),
  asset("AST-OBSERVER-001", "Ếch", ["back", "top"]),
];

const UNIT = {
  unit_id: "VP-001",
  lines: [{ id: "b1.1", text: "Dòng một", facts: [] }],
} as unknown as StoryboardUnit;

function shot(over: Partial<StoryboardShot["composition"]> = {}): StoryboardShot {
  return {
    shot_id: "SH-001",
    shot_purpose: "Mục đích",
    action_summary: "Hành động",
    script_refs: ["b1.1"],
    on_screen_text: [],
    asset_refs: [
      { asset_id: "AST-HERO-001", state: "" },
      { asset_id: "AST-OBSERVER-001", state: "" },
    ],
    notes: [],
    status: "pending",
    composition: {
      subject: "AST-HERO-001",
      subject_position: "lower_left",
      subject_angle: "side",
      main_object: "AST-OBSERVER-001",
      main_object_position: "upper_right",
      main_object_angle: "",
      camera_view: "wide",
      ...over,
    },
  } as unknown as StoryboardShot;
}

function renderDialog(current: StoryboardShot | null) {
  const onSave = vi.fn().mockResolvedValue(undefined);
  render(
    <ShotDialog open onClose={() => {}} unit={UNIT} shot={current} assets={ASSETS} onSave={onSave} />,
  );
  return onSave;
}

function optionLabels(testId: string): string[] {
  return Array.from(screen.getByTestId(testId).querySelectorAll("option")).map((o) => o.textContent ?? "");
}

describe("ShotDialog angles", () => {
  it("offers only the views of the selected subject and main object", () => {
    renderDialog(shot());
    expect(optionLabels("sb-shot-subject-angle")).toEqual(["Chính diện", "Cạnh bên"]);
    expect(optionLabels("sb-shot-main-object-angle")).toEqual(["Phía sau", "Từ trên"]);
    expect(screen.getByTestId("sb-shot-subject-angle")).toHaveValue("side");
    expect(screen.getByTestId("sb-shot-main-object-angle")).toHaveValue("back");
  });

  it("resets the angle to the first view of the new asset when the asset changes", async () => {
    const onSave = renderDialog(shot());
    fireEvent.change(screen.getByTestId("sb-shot-subject"), { target: { value: "AST-OBSERVER-001" } });
    expect(screen.getByTestId("sb-shot-subject-angle")).toHaveValue("back");
    expect(optionLabels("sb-shot-subject-angle")).toEqual(["Phía sau", "Từ trên"]);

    fireEvent.click(screen.getByTestId("sb-shot-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
    const fields = onSave.mock.calls[0][0] as { composition: { subject: string; subject_angle: string } };
    expect(fields.composition.subject).toBe("AST-OBSERVER-001");
    expect(fields.composition.subject_angle).toBe("back");
  });

  it("disables the angle select when the subject is a free name", () => {
    renderDialog(shot({ subject: "Nhân vật khác", subject_angle: "" }));
    const select = screen.getByTestId("sb-shot-subject-angle");
    expect(select).toBeDisabled();
    expect(within(select).getAllByRole("option")).toHaveLength(1);
  });

  it("saves a changed angle of the main object", async () => {
    const onSave = renderDialog(shot());
    fireEvent.change(screen.getByTestId("sb-shot-main-object-angle"), { target: { value: "top" } });
    expect(screen.getByTestId("sb-shot-dialog-confirm")).toBeEnabled();
    fireEvent.click(screen.getByTestId("sb-shot-dialog-confirm"));
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
    const fields = onSave.mock.calls[0][0] as { composition: { main_object_angle: string } };
    expect(fields.composition.main_object_angle).toBe("top");
  });
});

describe("ShotDialog asset states", () => {
  const MACHINE = {
    asset_id: "AST-MACHINE-001",
    name: "Machine",
    views: ["front"],
    states: [
      { state_id: "idle", description: "đứng yên" },
      { state_id: "running", description: "bánh răng quay" },
    ],
  } as unknown as StoryboardAsset;

  function renderWithMachine(current: StoryboardShot | null) {
    const onSave = vi.fn().mockResolvedValue(undefined);
    render(
      <ShotDialog open onClose={() => {}} unit={UNIT} shot={current} assets={[...ASSETS, MACHINE]} onSave={onSave} />,
    );
    return onSave;
  }

  it("offers a state select only for a ticked asset that has states, with the full description", () => {
    renderWithMachine(shot());
    expect(screen.queryByTestId("sb-shot-ref-AST-HERO-001-state")).toBeNull();
    expect(screen.queryByTestId("sb-shot-ref-AST-MACHINE-001-state")).toBeNull();
    fireEvent.click(screen.getByTestId("sb-shot-ref-AST-MACHINE-001"));
    expect(optionLabels("sb-shot-ref-AST-MACHINE-001-state")).toEqual(["idle · đứng yên", "running · bánh răng quay"]);
    expect(screen.getByTestId("sb-shot-ref-AST-MACHINE-001-state")).toHaveValue("idle");
  });

  it("saves the asset references as objects with the chosen state", async () => {
    const onSave = renderWithMachine(shot());
    fireEvent.click(screen.getByTestId("sb-shot-ref-AST-MACHINE-001"));
    fireEvent.change(screen.getByTestId("sb-shot-ref-AST-MACHINE-001-state"), { target: { value: "running" } });
    fireEvent.click(screen.getByTestId("sb-shot-dialog-confirm"));
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith({
        asset_refs: [
          { asset_id: "AST-HERO-001", state: "" },
          { asset_id: "AST-OBSERVER-001", state: "" },
          { asset_id: "AST-MACHINE-001", state: "running" },
        ],
      }),
    );
  });

  it("shows the first state for a stored empty state without counting it as a change", () => {
    renderWithMachine({ ...shot(), asset_refs: [{ asset_id: "AST-MACHINE-001", state: "" }] });
    expect(screen.getByTestId("sb-shot-ref-AST-MACHINE-001-state")).toHaveValue("idle");
    expect(screen.getByTestId("sb-shot-dialog-confirm")).toBeDisabled();
  });
});
