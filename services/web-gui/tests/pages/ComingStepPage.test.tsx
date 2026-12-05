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
    renderAt("/projects/p1/coming/12", draft);
    expect(await screen.findByTestId("coming-step-page")).toBeInTheDocument();
    expect(screen.getByTestId("coming-step-notice")).toHaveTextContent("Bước này chưa phát triển");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Thiết kế tài nguyên");
    expect(screen.getByTestId("step-role")).toHaveTextContent(/Nhân vật, vật thể, bối cảnh dùng chung cả video/);
    await waitFor(() => expect(screen.getByTestId("phase-line")).toHaveTextContent("Tiền kỳ · Hình ảnh · Bước 12/21"));
    expect(screen.getByTestId("rail-step-12")).toHaveAttribute("aria-current", "step");
  });

  it("names the step before it", async () => {
    renderAt("/projects/p1/coming/12", draft);
    expect(await screen.findByTestId("coming-step-back")).toHaveTextContent("Bước trước: Storyboard");
  });

  it("offers another not-developed step as the step before, when that is what precedes it", async () => {
    renderAt("/projects/p1/coming/13", draft);
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent("Thiết kế chuyển động");
    fireEvent.click(screen.getByTestId("coming-step-back"));
    await waitFor(() => expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Thiết kế tài nguyên"));
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Bước 12/21");
  });

  it("names the file a step will produce next to what it is for", async () => {
    renderAt("/projects/p1/coming/13", draft);
    expect(await screen.findByTestId("coming-step-output")).toHaveTextContent("Kết quả của bước: motion-spec.json");
    expect(screen.getByTestId("step-role")).toHaveTextContent(/timing, đồng bộ lời đọc và chuyển cảnh theo từng shot/);
    cleanup();
    renderAt("/projects/p1/coming/21", draft);
    expect(await screen.findByTestId("coming-step-output")).toHaveTextContent("delivery-manifest.json");
    expect(screen.getByTestId("phase-line")).toHaveTextContent("Hậu kỳ · Bước 21/21");
    // The last step has no step after it to open, and the step before it is not an old screen.
    expect(screen.getByTestId("coming-step-back")).toHaveTextContent("Bước trước: QC cuối");
  });

  it("shows no output line for a step that has no file name", async () => {
    renderAt("/projects/p1/coming/12", draft);
    await screen.findByTestId("coming-step-page");
    expect(screen.queryByTestId("coming-step-output")).not.toBeInTheDocument();
  });

  it("works before a video exists", async () => {
    renderAt("/create/coming/12");
    expect(await screen.findByTestId("coming-step-notice")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Thiết kế tài nguyên");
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
  });

  it("says every step from 12 to 21 is not developed, with no running step behind it", async () => {
    for (let n = 12; n <= 21; n += 1) {
      cleanup();
      renderAt(`/projects/p1/coming/${n}`, draft);
      await waitFor(() => expect(screen.getByTestId("coming-step-notice")).toBeInTheDocument());
    }
  });

  it("opens the step the project stands at for the numbers of the former 23-step view", async () => {
    for (const n of [22, 23]) {
      cleanup();
      renderAt(`/projects/p1/coming/${n}`, { ...draft, flow_step: 10 } as Project);
      await waitFor(() => expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Thiết kế chuyển động"));
    }
  });
});
