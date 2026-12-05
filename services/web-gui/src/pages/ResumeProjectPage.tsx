import { useContext, useEffect, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { AppShell } from "../components/AppShell";
import { getAuthoringState, getBeats, getProject, getResearch, getScript, getScriptLock, getStory, getVisualConcept, getVisualPlan, getVisualSequence } from "../api/client";
import { ProjectDraftDispatchContext, defaultSubtitleStyle } from "../context/ProjectDraftContext";
import type { ProjectDraft } from "../context/ProjectDraftContext";
import { projectPath } from "../utils/pipelineLabels";
import { FLOW_CONFIG, FLOW_STORY, LAST_VIEWED_RUNNING_STEP, authoringRoute, comingRoute, VIEW_FIRST_COMING, beatsRoute, lockRoute, scriptRoute, storyboardRoute, visualConceptRoute, visualPlanRoute, visualSequenceRoute } from "../utils/flow";
import type { Project } from "../types";
import type { AuthoringState } from "../api/client";
import glass from "../styles/glass.module.css";

const DEFAULT_MUSIC_VOLUME = 0.2;

/** Dựng lại bản nháp phía client từ những gì server đã lưu (bước 1-3). */
function draftFromServer(project: Project, state: AuthoringState): Partial<ProjectDraft> {
  const style = project.subtitle_style;
  return {
    projectId: project.project_id,
    scriptContent: project.script_content || state.code,
    voiceLanguage: project.voice_language,
    videoFont: project.video_font || "Be Vietnam Pro",
    ttsEnabled: project.tts_enabled ?? true,
    voiceId: project.voice_id || null,
    subtitleMode: (project.subtitle_mode as ProjectDraft["subtitleMode"]) || "track",
    subtitleStyle: style
      ? {
          // Projects saved before the font choice existed rendered in DejaVu
          // Sans; showing the new default here would misreport them.
          fontFamily: style.font_family || "DejaVu Sans",
          fontSize: style.font_size,
          textColor: style.text_color,
          backgroundOpacity: style.background_opacity,
          position: style.position,
        }
      : defaultSubtitleStyle,
    renderQuality: project.render_quality ?? "1080p60",
    videoFormatId: project.video_format_id ?? "case_study_essay_8min",
    videoOutputMode: project.video_output_mode ?? "long",
    backgroundMusicPath: project.background_music_path ?? null,
    backgroundMusicVolume: project.background_music_volume || DEFAULT_MUSIC_VOLUME,
    authoringMode: state.mode ?? "manual",
    authoringModels: {
      story: state.story_model ?? "",
      storyboard: state.storyboard_model ?? "",
      brief: state.brief_model ?? "",
      publish: state.publish_model ?? "",
      research: state.research_model ?? "",
      story_frame: state.story_frame_model ?? "",
      beat_sheet: state.beat_sheet_model ?? "",
      code: state.code_model ?? "",
    },
    authoringTopic: state.topic,
    authoringStory: state.story,
    authoringStoryboard: state.storyboard,
  };
}

/** True when the research step is approved or skipped, or its state cannot be read. */
async function researchResolved(projectId: string): Promise<boolean> {
  try {
    return (await getResearch(projectId)).gate.resolved;
  } catch {
    // The story screen is always a valid place to land; do not block opening.
    return true;
  }
}

/** True when the story is approved; an unreadable story counts as not approved so the Creator lands on it. */
async function storyApproved(projectId: string): Promise<boolean> {
  try {
    return (await getStory(projectId)).status === "approved";
  } catch {
    return false;
  }
}

/** True when every beat is approved; an unreadable beat sheet counts as not approved so the Creator lands on it. */
async function beatsApproved(projectId: string): Promise<boolean> {
  try {
    return (await getBeats(projectId)).status === "approved";
  } catch {
    return false;
  }
}

/**
 * The furthest screen the Creator has reached once the beats are approved: the
 * script until it is approved, the lock until a version is locked, then the
 * visual concept, the visual plan, the visual sequence and the storyboard, each
 * once the one before it is locked. An unreadable state lands on the earlier screen.
 */
async function screenAfterBeats(projectId: string): Promise<string> {
  const scriptDone = await getScript(projectId).then((c) => c.status === "approved", () => false);
  if (!scriptDone) return scriptRoute(projectId);
  const locked = await getScriptLock(projectId).then((l) => l.lockedVersion > 0, () => false);
  if (!locked) return lockRoute(projectId);
  const conceptLocked = await getVisualConcept(projectId).then((v) => v.locked_version > 0, () => false);
  if (!conceptLocked) return visualConceptRoute(projectId);
  const planLocked = await getVisualPlan(projectId).then((v) => v.locked_version > 0, () => false);
  if (!planLocked) return visualPlanRoute(projectId);
  const sequenceLocked = await getVisualSequence(projectId).then((v) => v.locked_version > 0, () => false);
  return sequenceLocked ? storyboardRoute(projectId) : visualSequenceRoute(projectId);
}

/**
 * Mở lại một project đang dở ở máy/trình duyệt bất kỳ: nạp bước 1-3 đã lưu trên
 * server vào bản nháp, rồi đưa Creator tới đúng bước `wizard_step`. Project đã
 * chạy saga (bước 4+) thì đi thẳng tới màn của trạng thái hiện tại.
 */
export function ResumeProjectPage() {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  // ?edit=1: "Quay lại sửa script" từ màn lỗi — project chưa render gì nên vẫn
  // mở lại được để sửa, không đẩy về màn theo dõi của trạng thái lỗi.
  const [search] = useSearchParams();
  const editAfterFailure = search.get("edit") === "1";
  // ?view=1&step=N: mở project (kể cả đã khoá) ở bước authoring N để XEM lại.
  // Các màn soạn tự chuyển sang chỉ đọc khi server không cho sửa nữa.
  const viewOnly = search.get("view") === "1";
  const stepParam = Number(search.get("step")) || 0;
  const dispatch = useContext(ProjectDraftDispatchContext);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const project = await getProject(id);
        if (cancelled) return;
        // A project past the storyboard, or a link to a step past it, has no
        // screen in the flow: open the step the project stands at.
        if ((project.flow_step ?? 0) > LAST_VIEWED_RUNNING_STEP || stepParam > LAST_VIEWED_RUNNING_STEP) {
          navigate(comingRoute(VIEW_FIRST_COMING, id), { replace: true });
          return;
        }
        if (project.status !== "draft" && !editAfterFailure && !viewOnly) {
          // projectPath("draft") sẽ trỏ lại đây, nên chỉ gọi khi đã qua draft.
          navigate(projectPath(id, project.status), { replace: true });
          return;
        }
        const state = await getAuthoringState(id);
        if (cancelled) return;
        dispatch({ type: "LOAD_PROJECT", payload: draftFromServer(project, state) });
        // Đích lấy từ vị trí server suy ra (flow_step: bước xa nhất đang ở), không
        // phải màn nào mở lần cuối.
        const flowStep = project.flow_step ?? FLOW_CONFIG;
        const step = stepParam || flowStep;
        // Research (optional) sits between Config and the story but is not one
        // of the server's steps: a project that reached the story with the
        // research neither approved nor skipped is still at the research screen.
        if (!stepParam && step === FLOW_STORY && !(await researchResolved(id))) {
          if (cancelled) return;
          navigate(`/projects/${id}/research`, { replace: true });
          return;
        }
        // The story is a step of its own that the server does not track: until
        // it is approved the project is still on it, not on the script.
        if (!stepParam && step === FLOW_STORY && !(await storyApproved(id))) {
          if (cancelled) return;
          navigate(`/projects/${id}/story`, { replace: true });
          return;
        }
        // Script writing has a screen of its own; the beat sheet comes first
        // until its beats are approved.
        if (step === FLOW_STORY) {
          let target = scriptRoute(id);
          if (!stepParam) target = (await beatsApproved(id)) ? await screenAfterBeats(id) : beatsRoute(id);
          if (cancelled) return;
          navigate(target, { replace: true });
          return;
        }
        navigate(authoringRoute(step), { replace: true });
      } catch {
        if (!cancelled) setError("Không mở lại được dự án. Dự án có thể đã bị xóa hoặc kết nối bị gián đoạn.");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [id, dispatch, navigate, editAfterFailure, viewOnly, stepParam]);

  return (
    <AppShell title="Đang mở dự án" subtitle="Đang tải lại nội dung bạn đã lưu.">
      {error ? (
        <p role="alert" className={glass.helperText}>
          {error} <Link to="/videos">Về danh sách video</Link>
        </p>
      ) : (
        <p className={glass.helperText}>Đang tải...</p>
      )}
    </AppShell>
  );
}
