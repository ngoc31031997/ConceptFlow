import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, waitFor, cleanup } from "@testing-library/react";
import { App } from "../../src/App";
import * as apiClient from "../../src/api/client";
import type { Project } from "../../src/types";

const atStep = (flowStep: number) =>
  ({
    project_id: "p1",
    status: "rendering",
    voice_language: "vi",
    scenes: [],
    flow_step: flowStep,
    run_state: "running",
    video_output_mode: "long",
  }) as unknown as Project;

function open(path: string, project: Project | null) {
  window.history.pushState({}, "", path);
  if (project) vi.spyOn(apiClient, "getProject").mockResolvedValue(project);
  else vi.spyOn(apiClient, "getProject").mockRejectedValue(new apiClient.ApiError("not found"));
  vi.spyOn(apiClient, "listProjectErrors").mockResolvedValue([]);
  vi.spyOn(apiClient, "listProjects").mockResolvedValue([]);
  return render(<App />);
}

const here = () => window.location.pathname;

describe("links to the former screens of running steps 5-13", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    window.localStorage.clear();
    window.history.pushState({}, "", "/");
  });

  it.each(["validate", "render", "result", "publish", "preview/9", "resume"])(
    "opens the step 13 page from /projects/p1/%s for a project past the storyboard",
    async (tail) => {
      open(`/projects/p1/${tail}`, atStep(10));
      await waitFor(() => expect(here()).toBe("/projects/p1/coming/13"));
      expect(await screen.findByTestId("coming-step-page")).toBeInTheDocument();
      expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Thiết kế chuyển động");
      expect(screen.getByTestId("coming-step-output")).toHaveTextContent(
        "Kết quả của bước: motion-spec.json",
      );
    },
  );

  it.each(["validate", "render", "result", "publish"])(
    "opens the resume page from /projects/p1/%s for a project before the storyboard",
    async (tail) => {
      open(`/projects/p1/${tail}`, atStep(3));
      await waitFor(() => expect(here()).toBe("/projects/p1/resume"));
    },
  );

  it.each([22, 23])("opens the current step from /projects/p1/coming/%i", async (n) => {
    open(`/projects/p1/coming/${n}`, atStep(12));
    await waitFor(() => expect(here()).toBe("/projects/p1/coming/13"));
  });

  it("sends a link to a missing project home", async () => {
    open("/projects/p1/render", null);
    await waitFor(() => expect(here()).toBe("/"));
  });

  it("sends a coming step number outside any step home", async () => {
    open("/projects/p1/coming/24", atStep(10));
    await waitFor(() => expect(here()).toBe("/"));
  });
});
