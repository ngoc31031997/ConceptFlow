import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { MaterialSettingsPage } from "../../src/pages/MaterialSettingsPage";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";

const GLASS: apiClient.Material = {
  name: "glass", label: "Kính", group: "transparent", ai_description: "Kính, chai, cửa sổ.",
  specular_channel: "glass", specular_scale: 1, texture_channel: "none", texture_scale: 0, grain_frequency: 0.3,
  thin: false, emissive: false, softness: 0, position: 3, is_system: true, is_modified: false,
};
const SMOKE: apiClient.Material = {
  ...GLASS, name: "smoke", label: "Khói", group: "light", ai_description: "Khói, sương.", softness: 0.8, emissive: true, position: 30, is_modified: true,
};
const MATTE: apiClient.Material = {
  ...GLASS, name: "matte", label: "Mờ", group: "surface", ai_description: "Vật đục.", specular_channel: "none", specular_scale: 0, position: 1,
};
const MINE: apiClient.Material = {
  ...MATTE, name: "silk", label: "Lụa", group: "surface", ai_description: "Lụa mềm.", position: 40, is_system: false,
};
const GUIDE_FIGURE: apiClient.DrawerGuide = {
  kind: "figure", template_text: "Vật liệu:\n{{materials}}", system_text: "gốc {{materials}}", is_default: false, variables: ["materials", "moods"],
};
const GUIDE_BACKDROP: apiClient.DrawerGuide = {
  kind: "backdrop", template_text: "Nền thô", system_text: "Nền thô", is_default: true, variables: [],
};

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter>
        <MaterialSettingsPage />
      </MemoryRouter>
    </ThemeProvider>,
  );
}

function fill(testId: string, value: string) {
  fireEvent.change(screen.getByTestId(testId), { target: { value } });
}

describe("MaterialSettingsPage", () => {
  beforeEach(() => {
    vi.spyOn(apiClient, "listMaterials").mockResolvedValue([SMOKE, MINE, GLASS, MATTE]);
    vi.spyOn(apiClient, "listDrawerGuides").mockResolvedValue([GUIDE_FIGURE, GUIDE_BACKDROP]);
    vi.spyOn(apiClient, "listReferenceStyles").mockResolvedValue([]);
  });
  afterEach(() => vi.restoreAllMocks());

  it("lists materials grouped by group in position order with their badges", async () => {
    renderPage();
    const surface = await screen.findByTestId("material-group-surface");
    const rows = within(surface).getAllByTestId(/material-row-/).map((r) => r.getAttribute("data-testid"));
    expect(rows).toEqual(["material-row-matte", "material-row-silk"]);
    expect(within(screen.getByTestId("material-row-smoke")).getByText("đã sửa")).toBeTruthy();
    expect(within(screen.getByTestId("material-row-smoke")).getByText("gốc")).toBeTruthy();
    expect(within(screen.getByTestId("material-row-smoke")).getByText(/nhoè 0.8/)).toBeTruthy();
    expect(within(screen.getByTestId("material-row-matte")).queryByText("đã sửa")).toBeNull();
    // Only a system material that was modified can be reset; only a Creator material can be deleted.
    expect(screen.getByTestId("material-reset-smoke")).toBeTruthy();
    expect(screen.queryByTestId("material-reset-glass")).toBeNull();
    expect(screen.queryByTestId("material-delete-glass")).toBeNull();
    expect(screen.getByTestId("material-delete-silk")).toBeTruthy();
  });

  it("refuses an invalid new material before sending anything", async () => {
    const create = vi.spyOn(apiClient, "createMaterial");
    renderPage();
    fireEvent.click(await screen.findByTestId("material-add"));
    fill("material-name", "Bad Name1");
    fill("material-softness", "1.5");
    fireEvent.click(screen.getByTestId("material-form-save"));
    expect(await screen.findByText(/Tên gồm 2 đến 24 chữ cái/)).toBeTruthy();
    expect(screen.getByText(/Độ nhoè nằm trong khoảng 0 đến 1/)).toBeTruthy();
    expect(screen.getByText(/Tên hiển thị không được để trống/)).toBeTruthy();
    expect(create).not.toHaveBeenCalled();
  });

  it("creates a material with the full profile and shows a server refusal in the modal", async () => {
    const create = vi.spyOn(apiClient, "createMaterial").mockRejectedValueOnce(new apiClient.ApiError("Tên vật liệu đã có", undefined, undefined, 409));
    renderPage();
    fireEvent.click(await screen.findByTestId("material-add"));
    fill("material-name", "velvet");
    fill("material-label", "Nhung");
    fill("material-ai-description", "Nhung, rèm.");
    fireEvent.click(screen.getByTestId("material-form-save"));
    expect(await screen.findByTestId("material-form-error")).toHaveTextContent("Tên vật liệu đã có");
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ name: "velvet", label: "Nhung", softness: 0, thin: false, emissive: false }));
  });

  it("sends the whole profile including softness when saving an edit and warns of the impact", async () => {
    const update = vi.spyOn(apiClient, "updateMaterial").mockResolvedValue(SMOKE);
    renderPage();
    fireEvent.click(await screen.findByTestId("material-edit-smoke"));
    expect(screen.getByTestId("material-form-impact")).toBeTruthy();
    expect((screen.getByTestId("material-name") as HTMLInputElement).disabled).toBe(true);
    fill("material-softness", "0.5");
    fireEvent.click(screen.getByTestId("material-form-save"));
    await waitFor(() => expect(update).toHaveBeenCalled());
    expect(update).toHaveBeenCalledWith("smoke", {
      name: "smoke", label: "Khói", group: "light", ai_description: "Khói, sương.",
      specular_channel: "glass", specular_scale: 1, texture_channel: "none", texture_scale: 0,
      grain_frequency: 0.3, thin: false, emissive: true, softness: 0.5,
    });
  });

  it("lists what still uses a material when the server refuses to delete it", async () => {
    vi.spyOn(apiClient, "deleteMaterial").mockRejectedValue(
      new apiClient.ApiError("Vật liệu còn được dùng", undefined, undefined, 409, [{ id: "i1", name: "Cái váy" }]),
    );
    renderPage();
    fireEvent.click(await screen.findByTestId("material-delete-silk"));
    fireEvent.click(screen.getByTestId("material-delete-dialog-confirm"));
    expect(await screen.findByTestId("material-delete-dialog-error")).toHaveTextContent("Vật liệu còn được dùng");
    expect(screen.getByTestId("material-used-by")).toHaveTextContent("Cái váy");
  });

  it("resets a modified system material after confirmation", async () => {
    const reset = vi.spyOn(apiClient, "resetMaterial").mockResolvedValue(SMOKE);
    renderPage();
    fireEvent.click(await screen.findByTestId("material-reset-smoke"));
    fireEvent.click(screen.getByTestId("material-reset-dialog-confirm"));
    await waitFor(() => expect(reset).toHaveBeenCalledWith("smoke"));
  });

  it("shows the guides with the differs-from-original badge and the server's error on a bad edit", async () => {
    vi.spyOn(apiClient, "updateDrawerGuide").mockRejectedValue(new apiClient.ApiError("Biến {{foo}} không có", undefined, undefined, 400));
    renderPage();
    const figure = await screen.findByTestId("guide-figure");
    expect(within(figure).getByText("khác bản gốc")).toBeTruthy();
    expect(within(screen.getByTestId("guide-backdrop")).queryByText("khác bản gốc")).toBeNull();
    fireEvent.click(screen.getByTestId("guide-edit-figure"));
    fill("drawer-guide-text", "{{foo}}");
    fireEvent.click(screen.getByTestId("drawer-guide-save"));
    expect(await screen.findByTestId("drawer-guide-error")).toHaveTextContent("Biến {{foo}} không có");
    expect((screen.getByTestId("drawer-guide-text") as HTMLTextAreaElement).value).toBe("{{foo}}");
  });

  it("renders a sample of the material through the try-render route and shows the picture", async () => {
    const style = { id: "R12", style_name: "Phát sáng", intent: "x", kit: { ink: "#111" } } as unknown as apiClient.ReferenceStyle;
    vi.spyOn(apiClient, "listReferenceStyles").mockResolvedValue([style]);
    const sample = vi.spyOn(apiClient, "tryIllustrationSample").mockResolvedValue({ png: "AAAA", gif: "" });
    renderPage();
    await waitFor(() => expect((screen.getByTestId("material-preview-glass") as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByTestId("material-preview-glass"));
    expect(await screen.findByTestId("material-preview-image")).toHaveAttribute("src", "data:image/png;base64,AAAA");
    expect(screen.getByTestId("material-preview-image").className).toMatch(/previewImage/);
    expect(screen.getByTestId("material-preview-frame").contains(screen.getByTestId("material-preview-image"))).toBe(true);
    // size xl is the 1200px dialog class.
    expect(screen.getByTestId("material-preview").className).toMatch(/xl/);
    expect(sample.mock.calls[0][1]).toContain('material="glass"');
    expect(sample.mock.calls[0][2]).toBe("R12");
  });

  it("starts the sample in the material's own colour and re-renders when the colour changes", async () => {
    const style = { id: "R12", style_name: "Phát sáng", intent: "x", kit: { ink: "#111" } } as unknown as apiClient.ReferenceStyle;
    vi.spyOn(apiClient, "listReferenceStyles").mockResolvedValue([style]);
    const fire = { ...SMOKE, name: "fire", label: "Lửa", softness: 0.4 };
    vi.spyOn(apiClient, "listMaterials").mockResolvedValue([fire]);
    const sample = vi.spyOn(apiClient, "tryIllustrationSample").mockResolvedValue({ png: "AAAA", gif: "" });
    renderPage();
    await waitFor(() => expect((screen.getByTestId("material-preview-fire") as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByTestId("material-preview-fire"));
    await waitFor(() => expect(sample).toHaveBeenCalledTimes(1));
    expect(sample.mock.calls[0][1]).toContain('color="#FF8C2E"');
    expect(sample.mock.calls[0][1]).not.toContain("#FFD84D");

    fill("material-preview-color-text", "#12ab34");
    await waitFor(() => expect(sample).toHaveBeenCalledTimes(2), { timeout: 2000 });
    expect(sample.mock.calls[1][1]).toContain('color="#12ab34"');

    fireEvent.click(screen.getByTestId("material-preview-color-reset"));
    await waitFor(() => expect(sample).toHaveBeenCalledTimes(3), { timeout: 2000 });
    expect(sample.mock.calls[2][1]).toContain('color="#FF8C2E"');
  });

  it("rejects a colour that is not #RRGGBB and does not render it", async () => {
    const style = { id: "R12", style_name: "Phát sáng", intent: "x", kit: { ink: "#111" } } as unknown as apiClient.ReferenceStyle;
    vi.spyOn(apiClient, "listReferenceStyles").mockResolvedValue([style]);
    const sample = vi.spyOn(apiClient, "tryIllustrationSample").mockResolvedValue({ png: "AAAA", gif: "" });
    renderPage();
    await waitFor(() => expect((screen.getByTestId("material-preview-glass") as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByTestId("material-preview-glass"));
    await waitFor(() => expect(sample).toHaveBeenCalledTimes(1));
    fill("material-preview-color-text", "red");
    expect(await screen.findByTestId("material-preview-color-error")).toBeTruthy();
    await new Promise((r) => setTimeout(r, 700));
    expect(sample).toHaveBeenCalledTimes(1);
  });
});
