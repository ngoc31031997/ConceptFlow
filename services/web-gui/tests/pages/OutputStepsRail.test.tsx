import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { ResultPage } from "../../src/pages/ResultPage";
import { PublishPage } from "../../src/pages/PublishPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { Project } from "../../src/types";

function renderAt(path: string, status: string, flowStep: number) {
  const project = {
    project_id: "p1", status, voice_language: "vi", scenes: [], flow_step: flowStep, run_state: "idle",
  } as unknown as Project;
  window.localStorage.setItem("conceptflow.draft.v1", JSON.stringify({ projectId: "p1", voiceLanguage: "vi" }));
  vi.spyOn(apiClient, "getProject").mockResolvedValue(project);
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  global.fetch = vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => project }) as unknown as typeof fetch;
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={[path]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/result" element={<ResultPage />} />
              <Route path="/projects/:id/publish" element={<PublishPage />} />
            </Routes>
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

// Result and Publish are no longer a step of the 21-step flow: opened directly,
// the rail marks no step as the one on screen and nothing prints "undefined".
describe("the rail on the former output screens", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    window.localStorage.clear();
  });

  it.each([
    ["/projects/p1/result", "ready_to_publish", 12, "Kết quả"],
    ["/projects/p1/publish", "published", 13, "Publish"],
  ])("%s marks no step of the flow", async (path, status, flowStep, title) => {
    renderAt(path, status, flowStep);
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent(title);
    expect(await screen.findByTestId("rail-step-21")).toBeInTheDocument();
    expect(screen.queryByTestId("rail-step-22")).toBeNull();
    for (let n = 1; n <= 21; n += 1) expect(screen.getByTestId(`rail-step-${n}`)).not.toHaveAttribute("aria-current");
    expect(screen.queryByTestId("phase-line")).toBeNull();
    expect(document.body).not.toHaveTextContent("undefined");
  });
});
