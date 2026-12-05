import { describe, it, expect, vi, afterEach } from "vitest";
import { cleanup, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { StepPreviewPage } from "../../src/pages/StepPreviewPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { Project } from "../../src/types";

function Where() {
  const { pathname, search } = useLocation();
  return <span data-testid="where">{pathname + search}</span>;
}

function renderPreview(path: string, p: Project | null) {
  if (p) vi.spyOn(apiClient, "getProject").mockResolvedValue(p);
  else vi.spyOn(apiClient, "getProject").mockRejectedValue(new apiClient.ApiError("not found"));
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={[path]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/create/preview/:step" element={<StepPreviewPage />} />
              <Route path="/projects/:id/preview/:step" element={<StepPreviewPage />} />
              <Route path="*" element={<div data-testid="elsewhere" />} />
            </Routes>
            <Where />
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

const project = (over: Partial<Project>) =>
  ({ project_id: "p1", status: "draft", voice_language: "vi", scenes: [], ...over }) as Project;

describe("StepPreviewPage — xem trước bước chưa tới", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    window.localStorage.clear();
  });

  it("nói bước làm gì và rằng nó chưa tới, không có ô nhập hay nút hành động", async () => {
    renderPreview("/create/preview/4", null);

    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Storyboard");
    expect(screen.getByTestId("step-preview-notice")).toHaveTextContent("Chưa tới bước này");
    expect(screen.getByTestId("step-preview-page")).toHaveTextContent("Chia chuyện thành cảnh và shot");
    expect(document.querySelector("textarea, input, select")).toBeNull();
    // The step menu marks the previewed step as the one on screen.
    await waitFor(() =>
      expect(screen.getByTestId("rail-step-11")).toHaveAttribute("aria-current", "step"),
    );
  });

  it("chuyển bước chạy sau storyboard về bước hiện tại của project, không hiện màn cũ", async () => {
    renderPreview("/projects/p1/preview/5", project({ flow_step: 4, run_state: "idle" }));
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/resume"));
    expect(screen.queryByTestId("step-preview-page")).not.toBeInTheDocument();
  });

  it("chuyển project đang ở bước chạy 5-13 về bước 13", async () => {
    for (const step of [5, 9, 13]) {
      cleanup();
      renderPreview(
        `/projects/p1/preview/${step}`,
        project({ status: "rendering", flow_step: 10, run_state: "running" }),
      );
      await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/coming/13"));
    }
  });

  it("chuyển về trang chủ khi chưa có project", async () => {
    renderPreview("/create/preview/10", null);
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/"));
    expect(screen.queryByTestId("step-preview-page")).not.toBeInTheDocument();
  });

  it("“Về bước đang làm” mở bước hiện tại của project", async () => {
    renderPreview("/projects/p1/preview/4", project({ flow_step: 2, run_state: "idle" }));
    await waitFor(() =>
      expect(screen.getByTestId("step-preview-back")).toHaveTextContent("Về bước đang làm: Creative brief"),
    );
    fireEvent.click(screen.getByTestId("step-preview-back"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/resume?step=2&view=1");
  });

  it("chuyển sang màn thật khi project đã tới bước này", async () => {
    renderPreview("/projects/p1/preview/2", project({ flow_step: 3, run_state: "idle" }));
    await waitFor(() =>
      expect(screen.getByTestId("where").textContent).toMatch(/^\/projects\/p1\/resume/),
    );
  });

  it("bước Creative brief chưa tới hiện màn thật ở chế độ chỉ đọc", async () => {
    renderPreview("/create/preview/2", null);

    expect(await screen.findByTestId("brief-read-only-notice")).toHaveTextContent("Chưa tới bước này");
    expect(screen.getByTestId("brief-form-card")).toBeInTheDocument();
    // Every control sits inside the inert body, and there is no way forward.
    expect(screen.getByTestId("brief-form-card").closest("[inert]")).not.toBeNull();
    expect(screen.queryByTestId("creative-brief-next")).not.toBeInTheDocument();
    expect(screen.getByTestId("brief-read-only-back")).toHaveTextContent("Về bước Ý tưởng");
  });

  it("đưa về bước 1 khi số bước không hợp lệ", () => {
    renderPreview("/create/preview/99", null);
    expect(screen.getByTestId("where")).toHaveTextContent("/");
    expect(screen.queryByTestId("step-preview-page")).not.toBeInTheDocument();
  });
});
