import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, cleanup } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { FlowMapPage } from "../../src/pages/FlowMapPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import { FLOW_VIEW, type FlowViewStep } from "../../src/utils/flow";

function Where() {
  return <span data-testid="where">{useLocation().pathname}</span>;
}

function renderMap() {
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/flow"]}>
        <ProjectDraftProvider>
          <Routes>
            <Route path="/flow" element={<FlowMapPage />} />
            <Route path="*" element={<Where />} />
          </Routes>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

describe("FlowMapPage", () => {
  afterEach(() => vi.restoreAllMocks());

  it("shows the 21 steps in four phases, ◆ on the steps the Creator approves, “sắp có” on the ones not built", () => {
    renderMap();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Bản đồ luồng");
    const phases = screen.getAllByTestId("flow-map-phase");
    expect(phases.map((p) => p.querySelector("h3")?.textContent)).toEqual([
      "Tiền kỳ · Nội dung",
      "Tiền kỳ · Hình ảnh",
      "Sản xuất",
      "Hậu kỳ",
    ]);
    for (let step = 1; step <= 21; step += 1) expect(screen.getByTestId(`flow-map-step-${step}`)).toBeInTheDocument();
    expect(screen.getByTestId("flow-map-step-11")).toHaveTextContent("◆ bạn duyệt");
    expect(screen.getByTestId("flow-map-step-2")).toHaveTextContent("◆ bạn duyệt");
    expect(screen.getByTestId("flow-map-step-16")).not.toHaveTextContent("◆");
    expect(screen.getByTestId("flow-map-step-17")).toHaveTextContent("◆ bạn duyệt");
    expect(screen.getByTestId("flow-map-step-21")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-21")).toHaveTextContent("◆ bạn duyệt");
    expect(screen.getByTestId("flow-map-step-20")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-17")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-16")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-15")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-14")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-13")).not.toHaveTextContent("sắp có");
    expect(screen.queryByTestId("flow-map-step-22")).not.toBeInTheDocument();
    expect(screen.getByTestId("flow-map-step-12")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-10")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-9")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-8")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-6")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-7")).not.toHaveTextContent("sắp có");
    // The research step has a screen of its own, so it is not “sắp có”; it is optional.
    expect(screen.getByTestId("flow-map-step-3")).not.toHaveTextContent("sắp có");
    expect(screen.getByTestId("flow-map-step-3")).toHaveTextContent("tuỳ chọn");
  });

  it("opens the not-developed page of a step that is not built", () => {
    // Every step has a screen, so the case is made by taking step 21's away.
    const last = FLOW_VIEW[20] as FlowViewStep;
    const screenName = last.screen;
    delete last.screen;
    try {
      renderMap();
      fireEvent.click(screen.getByTestId("flow-map-step-21"));
      expect(screen.getByTestId("where")).toHaveTextContent("/create/coming/21");
    } finally {
      last.screen = screenName;
    }
  });

  it("opens the research screen of the video last worked on, and only when there is one", async () => {
    renderMap();
    // No video yet: the step is listed but there is nothing to open.
    expect(screen.getByTestId("flow-map-step-3").tagName).toBe("DIV");
    cleanup();

    vi.restoreAllMocks();
    vi.spyOn(apiClient, "listProjects").mockResolvedValue([
      { project_id: "p9", topic: "Sung", status: "draft", run_state: "idle", flow_step: 2, updated_at: "2026-10-18T00:00:00Z" } as never,
    ]);
    render(
      <ThemeProvider>
        <MemoryRouter initialEntries={["/flow"]}>
          <ProjectDraftProvider>
            <Routes>
              <Route path="/flow" element={<FlowMapPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectDraftProvider>
        </MemoryRouter>
      </ThemeProvider>,
    );
    await waitFor(() => expect(screen.getByTestId("flow-map-step-3").tagName).toBe("A"));
    fireEvent.click(screen.getByTestId("flow-map-step-3"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p9/research");
  });

  it("opens a step's preview, and never an old screen from a step past the storyboard", () => {
    renderMap();
    fireEvent.click(screen.getByTestId("flow-map-step-11"));
    expect(screen.getByTestId("where")).toHaveTextContent("/create/preview/4");
    cleanup();
    renderMap();
    // With no video there is no delivery screen to open.
    expect(screen.getByTestId("flow-map-step-21").tagName).toBe("DIV");
  });

  it("is in the main menu with how many steps it shows", () => {
    renderMap();
    expect(screen.getByTestId("nav-flow-map")).toHaveTextContent("Bản đồ luồngxem cả 21 bước");
  });
});
