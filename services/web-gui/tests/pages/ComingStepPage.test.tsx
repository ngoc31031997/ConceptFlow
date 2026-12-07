import { describe, it, expect, vi, afterEach } from "vitest";
import { cleanup, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { ComingStepPage } from "../../src/pages/ComingStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { Project } from "../../src/types";

function Where() {
  return <span data-testid="where">{useLocation().pathname}</span>;
}

function renderAt(path: string, project: Project | null = null) {
  if (project) vi.spyOn(apiClient, "getProject").mockResolvedValue(project);
  else vi.spyOn(apiClient, "getProject").mockRejectedValue(new apiClient.ApiError("nf"));
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={[path]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/coming/:n" element={<ComingStepPage />} />
              <Route path="/create/coming/:n" element={<ComingStepPage />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

const draft = { project_id: "p1", status: "draft", voice_language: "vi", scenes: [], flow_step: 2, run_state: "idle", video_output_mode: "long" } as Project;

describe("ComingStepPage", () => {
  afterEach(() => vi.restoreAllMocks());

  it("says the step is not developed, what it is for, and where it sits in the flow", async () => {
    renderAt("/projects/p1/coming/17", draft);
    expect(await screen.findByTestId("coming-step-page")).toBeInTheDocument();
    expect(screen.getByTestId("coming-step-notice")).toHaveTextContent("Bước này chưa phát triển");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Review shot & sửa");
    expect(screen.getByTestId("step-role")).toHaveTextContent(/Xem từng shot đã render/);
    await waitFor(() => expect(screen.getByTestId("phase-line")).toHaveTextContent("Sản xuất · Bước 17/21"));
    expect(screen.getByTestId("rail-step-17")).toHaveAttribute("aria-current", "step");
  });

  it("names the step before it", async () => {
    renderAt("/projects/p1/coming/17", draft);
    expect(await screen.findByTestId("coming-step-back")).toHaveTextContent("Bước trước: Sản xuất animation");
  });

  it("offers another not-developed step as the step before, when that is what precedes it", async () => {
    renderAt("/projects/p1/coming/18", draft);
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent("Dựng & compositing");
    fireEvent.click(screen.getByTestId("coming-step-back"));
    await waitFor(() => expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Review shot & sửa"));
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Bước 17/21");
  });

  it("names the file a step will produce next to what it is for", async () => {
    renderAt("/projects/p1/coming/17", draft);
    expect(await screen.findByTestId("coming-step-output")).toHaveTextContent("Kết quả của bước: shot-review.json");
    cleanup();
    renderAt("/projects/p1/coming/21", draft);
    expect(await screen.findByTestId("coming-step-output")).toHaveTextContent("delivery-manifest.json");
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Hậu kỳ · Bước 21/21");
    expect(screen.getByTestId("coming-step-back")).toHaveTextContent("Bước trước: QC cuối");
  });

  it("works before a video exists", async () => {
    renderAt("/create/coming/17");
    expect(await screen.findByTestId("coming-step-notice")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Review shot & sửa");
  });

  it("sends a number outside the flow home", async () => {
    renderAt("/create/coming/99");
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/"));
    expect(screen.queryByTestId("coming-step-page")).not.toBeInTheDocument();
  });

  it("opens the real screen of a step the app has", async () => {
    renderAt("/projects/p1/coming/3", draft);
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/research"));
    renderAt("/projects/p1/coming/7", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/lock")).toBe(true));
    renderAt("/projects/p1/coming/4", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/story")).toBe(true));
    renderAt("/projects/p1/coming/8", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/visual-concept")).toBe(true));
    renderAt("/projects/p1/coming/11", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/storyboard")).toBe(true));
    renderAt("/projects/p1/coming/12", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/asset-design")).toBe(true));
    renderAt("/projects/p1/coming/13", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/motion")).toBe(true));
    renderAt("/projects/p1/coming/14", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/animatic")).toBe(true));
    renderAt("/projects/p1/coming/15", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/asset-production")).toBe(true));
    renderAt("/projects/p1/coming/16", draft);
    await waitFor(() => expect(screen.getAllByTestId("where").some((el) => el.textContent === "/projects/p1/animation-production")).toBe(true));
  });

  it("says every step from 17 to 21 is not developed, with no running step behind it", async () => {
    for (let n = 17; n <= 21; n += 1) {
      cleanup();
      renderAt(`/projects/p1/coming/${n}`, draft);
      await waitFor(() => expect(screen.getByTestId("coming-step-notice")).toBeInTheDocument());
    }
  });

  it("opens the motion design screen, where the project stands, for the numbers of the former 23-step view", async () => {
    for (const n of [22, 23]) {
      cleanup();
      renderAt(`/projects/p1/coming/${n}`, { ...draft, flow_step: 10 } as Project);
      await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/motion"));
    }
  });
});
