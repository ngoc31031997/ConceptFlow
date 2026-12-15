import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom";
import { SoundMixStepPage } from "../../src/pages/SoundMixStepPage";
import { ProjectDraftProvider } from "../../src/context/ProjectDraftContext";
import { ProjectFlowProvider } from "../../src/context/ProjectFlowContext";
import { ThemeProvider } from "../../src/context/ThemeContext";
import * as apiClient from "../../src/api/client";
import type { AudioAsset, SoundMixState, SoundTrack } from "../../src/api/client";
import type { ProgressMessage, Project } from "../../src/types";

function Where() {
  const l = useLocation();
  return <span data-testid="where">{l.pathname}</span>;
}

function track(over: Partial<SoundTrack> = {}): SoundTrack {
  return {
    track_id: "AUD-MUS-001",
    type: "music",
    source: { kind: "audio_library", asset_id: "AUDLIB-0001", file_path: "audio-library/AUDLIB-0001/source.wav" },
    start_seconds: 0,
    source_in_seconds: 0,
    duration_seconds: 10,
    gain_db: -18,
    fade_in_seconds: 1,
    fade_out_seconds: 2,
    loop: false,
    ducking: true,
    anchor: null,
    license_ref: "LIC-001",
    end_seconds: 10,
    file_url: "/v1/audio-library/AUDLIB-0001/file",
    asset_status: "usable",
    ...over,
  };
}

function asset(over: Partial<AudioAsset> = {}): AudioAsset {
  return {
    asset_id: "AUDLIB-0001",
    kind: "music",
    title: "theme",
    original_name: "theme.wav",
    duration_seconds: 30,
    license_ref: "LIC-001",
    license_source: "Artlist",
    license_url: "",
    expires_on: null,
    conditions: "",
    requires_attribution: false,
    attribution_text: "",
    status: "usable",
    revision: 2,
    file_url: "/v1/audio-library/AUDLIB-0001/file",
    used_by: [{ project_id: "p1", version: 1, status: "draft" }],
    ...over,
  };
}

function screenState(over: Partial<SoundMixState> = {}): SoundMixState {
  return {
    inputs: [
      { input: "edit_manifest", file: "edit-manifest.json", step: 18, version: 1, latest_version: 1, state: "locked" },
    ],
    can_run: true,
    run_blocker: "",
    status: "draft",
    version: 1,
    revision: 5,
    picture_lock: {
      path: "edit/v1/b3/picture-lock-v1.mp4",
      url: "/v1/projects/p1/edit/v1/b3/picture-lock-v1.mp4",
      duration_seconds: 10,
      fps: 60,
    },
    tracks: [track()],
    mix_settings: {
      sample_rate: 48000,
      channels: 2,
      loudness_target_lufs: -14,
      true_peak_max_dbtp: -1,
      ducking_db: -8,
      ducking_attack_seconds: 0.2,
      ducking_release_seconds: 0.4,
      voice_highpass_hz: 80,
    },
    mix: { mix_no: 2, status: "ready", error: "" },
    document: {
      final_mix_path: "sound/v1/m2/final-mix.wav",
      video_with_final_audio_path: "sound/v1/m2/video-with-final-audio.mp4",
      measurements: { integrated_lufs: -14.1, true_peak_dbtp: -1.4 },
      mix: { mix_no: 2, mixed_at: "2026-12-06T13:58:00Z" },
      approval: null,
    },
    checks: [],
    error_count: 0,
    pending_count: 0,
    warning_count: 0,
    blockers: ["Chưa nghe duyệt bản mix m2."],
    can_mix: true,
    can_lock: false,
    can_continue: false,
    locked_version: 0,
    locked_at: null,
    thresholds: {
      clarity_error_lu: 6,
      clarity_warn_lu: 10,
      loudness_tolerance_lu: 1.5,
      av_offset_tolerance_seconds: 0.02,
      license_warn_days: 30,
      max_tracks: 32,
    },
    ...over,
  };
}

const PROJECT = { id: "p1", status: "draft", flow_step: 3, run_state: "idle" } as unknown as Project;

function renderPage() {
  return render(
    <ThemeProvider>
      <MemoryRouter initialEntries={["/projects/p1/sound-mix"]}>
        <ProjectDraftProvider>
          <ProjectFlowProvider>
            <Routes>
              <Route path="/projects/:id/sound-mix" element={<SoundMixStepPage />} />
              <Route path="*" element={null} />
            </Routes>
            <Where />
          </ProjectFlowProvider>
        </ProjectDraftProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

let current: SoundMixState;
let library: AudioAsset[];
/** The progress listener the page subscribed, to push messages as video-assembly would. */
let pushProgress: ((msg: ProgressMessage) => void) | null;

describe("step 19 screen", () => {
  beforeEach(() => {
    current = screenState();
    library = [asset()];
    pushProgress = null;
    vi.spyOn(apiClient, "subscribeProgress").mockImplementation((_id, onMessage) => {
      pushProgress = onMessage;
      return () => {
        pushProgress = null;
      };
    });
    vi.spyOn(apiClient, "getProject").mockResolvedValue(PROJECT);
    vi.spyOn(apiClient, "getResearch").mockRejectedValue(new Error("not needed"));
    vi.spyOn(apiClient, "getSoundMix").mockImplementation(async () => current);
    vi.spyOn(apiClient, "listAudioLibrary").mockImplementation(async () => library);
    vi.spyOn(apiClient, "getEditManifest").mockRejectedValue(new Error("not needed"));
  });
  afterEach(() => vi.restoreAllMocks());

  it("says it cannot run without a locked edit manifest and opens step 18", async () => {
    current = screenState({
      status: "empty",
      can_run: false,
      run_blocker: "edit-manifest.json chưa chốt ở bước 18",
      inputs: [
        {
          input: "edit_manifest",
          file: "edit-manifest.json",
          step: 18,
          version: 0,
          latest_version: 0,
          state: "missing",
        },
      ],
      picture_lock: null,
      tracks: [],
      mix_settings: null,
      mix: null,
      document: null,
    });
    renderPage();
    expect(await screen.findByTestId("sm-run-blocker")).toHaveTextContent("Chưa chạy được: edit-manifest.json");
    expect(screen.getByTestId("sm-upload")).toBeEnabled();
    fireEvent.click(screen.getByTestId("sm-input-open"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/edit-manifest");
  });

  it("saves only the changed track field with the draft's revision", async () => {
    const save = vi.spyOn(apiClient, "updateSoundTrack").mockImplementation(async () => current);
    renderPage();
    fireEvent.click(await screen.findByTestId("sm-track-edit-AUD-MUS-001"));
    fireEvent.change(screen.getByTestId("sm-track-gain_db"), { target: { value: "-20" } });
    fireEvent.click(screen.getByTestId("sm-track-dialog-confirm"));
    await waitFor(() => expect(save).toHaveBeenCalledWith("p1", "AUD-MUS-001", { gain_db: -20 }, 5));
  });

  it("does not mix with settings that are not saved", async () => {
    const save = vi.spyOn(apiClient, "updateSoundSettings").mockImplementation(async () => current);
    renderPage();
    fireEvent.change(await screen.findByTestId("sm-setting-ducking_db"), { target: { value: "-10" } });
    expect(screen.getByTestId("sm-mix")).toBeDisabled();
    fireEvent.click(screen.getByTestId("sm-settings-save"));
    await waitFor(() => expect(save).toHaveBeenCalledWith("p1", expect.objectContaining({ ducking_db: -10 }), 5));
  });

  it("plays the served mix files and approves the mix shown", async () => {
    const approve = vi.spyOn(apiClient, "setSoundApproval").mockImplementation(async () => current);
    renderPage();
    const video = await screen.findByTestId("sm-video");
    expect(video.getAttribute("src")).toContain("/v1/projects/p1/sound/v1/m2/video-with-final-audio.mp4");
    expect(screen.getByTestId("sm-audio").getAttribute("src")).toContain("/v1/projects/p1/sound/v1/m2/final-mix.wav");
    fireEvent.click(screen.getByTestId("sm-approve"));
    await waitFor(() => expect(approve).toHaveBeenCalledWith("p1", 2));
  });

  it("shows an approved mix as approved and takes the approval back with a button", async () => {
    const base = screenState();
    current = screenState({
      document: { ...base.document!, approval: { approved_at: "2026-12-06T14:00:00Z", mix_no: 2, note: "" } },
    });
    const approve = vi.spyOn(apiClient, "setSoundApproval").mockImplementation(async () => current);
    renderPage();
    expect(await screen.findByTestId("sm-approved")).toHaveTextContent("Đã duyệt m2");
    expect(screen.queryByTestId("sm-approve")).toBeNull();
    fireEvent.click(screen.getByTestId("sm-unapprove"));
    await waitFor(() => expect(approve).toHaveBeenCalledWith("p1", null));
  });

  it("does not let a mix made from old data be approved and points to the track of a finding", async () => {
    current = screenState({
      tracks: [track({ asset_status: "deleted" })],
      checks: [
        { code: "SM-MIX-STALE", level: "error", track_id: "", line_id: "", at_seconds: null, text: "mix cũ" },
        {
          code: "SM-LICENSE",
          level: "error",
          track_id: "AUD-MUS-001",
          line_id: "",
          at_seconds: null,
          text: "mất file",
        },
      ],
      error_count: 2,
      can_mix: false,
    });
    renderPage();
    expect(await screen.findByTestId("sm-approve")).toBeDisabled();
    expect(screen.getByTestId("sm-track-row-AUD-MUS-001")).toHaveTextContent("đã xoá khỏi kho");
    expect(screen.getByTestId("sm-check-open-1")).toHaveTextContent("Mở AUD-MUS-001");
    expect(screen.getByTestId("sm-mix")).toBeDisabled();
  });

  it("uploads only once a file, a licence reference and a source are given", async () => {
    const upload = vi.spyOn(apiClient, "uploadAudioAsset").mockResolvedValue(undefined);
    renderPage();
    fireEvent.click(await screen.findByTestId("sm-upload"));
    const file = new File(["x"], "ping.wav", { type: "audio/wav" });
    fireEvent.change(screen.getByTestId("sm-upload-file"), { target: { files: [file] } });
    fireEvent.change(screen.getByTestId("sm-licence-license_ref"), { target: { value: "LIC-009" } });
    expect(screen.getByTestId("sm-upload-dialog-confirm")).toBeDisabled();
    fireEvent.change(screen.getByTestId("sm-licence-license_source"), { target: { value: "tự thu" } });
    fireEvent.click(screen.getByTestId("sm-upload-dialog-confirm"));
    await waitFor(() =>
      expect(upload).toHaveBeenCalledWith(
        file,
        "music",
        expect.objectContaining({ license_ref: "LIC-009", license_source: "tự thu" }),
      ),
    );
  });

  it("deletes a file a draft uses with the confirmation, and refuses one a locked version uses", async () => {
    const remove = vi.spyOn(apiClient, "deleteAudioAsset").mockResolvedValue({});
    library = [
      asset(),
      asset({ asset_id: "AUDLIB-0002", used_by: [{ project_id: "p2", version: 1, status: "locked" }] }),
    ];
    renderPage();
    fireEvent.click(await screen.findByTestId("sm-asset-delete-AUDLIB-0002"));
    expect(screen.getByTestId("sm-delete-asset-dialog-confirm")).toBeDisabled();
    fireEvent.click(screen.getByTestId("sm-delete-asset-dialog-cancel"));
    fireEvent.click(screen.getByTestId("sm-asset-delete-AUDLIB-0001"));
    await waitFor(() => expect(screen.getByTestId("sm-delete-asset-dialog-confirm")).toBeEnabled());
    fireEvent.click(screen.getByTestId("sm-delete-asset-dialog-confirm"));
    await waitFor(() => expect(remove).toHaveBeenCalledWith("AUDLIB-0001", true));
  });

  it("shows a running mix, which can be cancelled", async () => {
    current = screenState({ mix: { mix_no: 3, status: "running", error: "" }, can_mix: false });
    const cancel = vi.spyOn(apiClient, "cancelSoundMix").mockImplementation(async () => current);
    renderPage();
    expect(await screen.findByTestId("sm-mixing")).toHaveTextContent("Đang mix m3");
    expect(screen.getByTestId("sm-track-edit-AUD-MUS-001")).toBeDisabled();
    fireEvent.click(screen.getByTestId("sm-cancel"));
    fireEvent.click(screen.getByTestId("sm-cancel-dialog-confirm"));
    await waitFor(() => expect(cancel).toHaveBeenCalledWith("p1", 3));
  });

  it("shows a running mix's live progress and ignores the reports of another mix", async () => {
    current = screenState({ mix: { mix_no: 3, status: "running", error: "" }, can_mix: false });
    renderPage();
    expect(await screen.findByTestId("sm-mix-stage")).toHaveTextContent("Đang kiểm file đầu vào.");
    const bar = screen.getByTestId("sm-mix-progress");
    expect(bar).not.toHaveAttribute("aria-valuenow");
    await waitFor(() => expect(pushProgress).not.toBeNull());

    act(() => pushProgress?.({ project_id: "p1", step: "sound_mix", status: "in_progress", mix_no: 3, phase: "stems", render_percent: 12 }));
    expect(screen.getByTestId("sm-mix-stage")).toHaveTextContent("Dựng stem lời đọc và nền 12%.");
    expect(bar).toHaveAttribute("aria-valuenow", "12");

    act(() => pushProgress?.({ project_id: "p1", step: "sound_mix", status: "in_progress", mix_no: 3, phase: "video", render_percent: 70 }));
    expect(screen.getByTestId("sm-mix-stage")).toHaveTextContent("Gắn master vào picture lock 70%.");

    act(() => pushProgress?.({ project_id: "p1", step: "sound_mix", status: "in_progress", mix_no: 2, phase: "measure", render_percent: 90 }));
    act(() => pushProgress?.({ project_id: "p1", step: "picture_lock", status: "in_progress", build_no: 3, render_percent: 95 }));
    act(() => pushProgress?.({ project_id: "p1", step: "sound_mix", status: "in_progress", mix_no: 3, phase: "stems", render_percent: 40 }));
    expect(bar).toHaveAttribute("aria-valuenow", "70");
  });

  it("says a queued mix waits for video-assembly", async () => {
    current = screenState({ mix: { mix_no: 3, status: "pending", error: "" }, can_mix: false });
    renderPage();
    expect(await screen.findByTestId("sm-mix-stage")).toHaveTextContent("Chờ máy mix nhận việc.");
  });

  it("does not listen to progress while no mix runs", async () => {
    renderPage();
    await screen.findByTestId("sm-setting-loudness_target_lufs");
    expect(apiClient.subscribeProgress).not.toHaveBeenCalled();
  });

  it("offers step 20 and the unlock once locked", async () => {
    current = screenState({ status: "locked", locked_version: 1, can_continue: true, blockers: [] });
    renderPage();
    expect(await screen.findByTestId("sm-unlock")).toBeEnabled();
    fireEvent.click(screen.getByTestId("sm-lock-next"));
    expect(screen.getByTestId("where")).toHaveTextContent("/projects/p1/final-qc");
  });
});
