import type {
  AnimationBuildView,
  AnimationParamSource,
  AnimationProductionState,
  AnimationShot,
  AnimationShotStatus,
} from "../../api/client";
import type { ShotRenderProgress } from "../../hooks/useShotRenderProgress";
import type { SectionState } from "../storyboard/StoryboardSection";

/** How the screen names each status of a shot, and the chip colour it gets. */
export const SHOT_STATUS: Record<
  AnimationShotStatus,
  { text: string; tone: "ok" | "bad" | "wait" | "run" }
> = {
  not_started: { text: "chưa có timeline", tone: "wait" },
  timeline_ready: { text: "đã có timeline", tone: "wait" },
  rendering: { text: "đang render", tone: "run" },
  ready_for_review: { text: "đã render", tone: "ok" },
  needs_fix: { text: "lỗi", tone: "bad" },
};

/** How the screen names a rendering shot whose render still waits in rendering's queue. */
export const QUEUED_STATUS: { text: string; tone: "wait" } = { text: "chờ dựng", tone: "wait" };

/** True while the shot's latest render waits in rendering's queue and nothing builds it yet. */
export function isQueued(shot: AnimationShot): boolean {
  return shot.status === "rendering" && shot.build?.status === "pending";
}

/** The chip a shot gets: its status, except that a queued render is shown as waiting, not rendering. */
export function shotStatusLabel(shot: AnimationShot): (typeof SHOT_STATUS)[AnimationShotStatus] {
  return isQueued(shot) ? QUEUED_STATUS : SHOT_STATUS[shot.status];
}

/** Why a batch render left a shot out. */
export const SKIP_REASONS: Record<string, string> = {
  timeline_incomplete: "timeline còn action chưa có tham số",
  checks_failed: "còn lỗi máy kiểm chặn render",
  build_running: "đang render",
  draft_changed: "shot vừa được ghi ở nơi khác, thử lại",
};

/** Which shots the AI queue fills: every shot that needs AI, or only those whose checks show an error. */
export type ShotScope = "needs" | "errors";

/**
 * The shots an AI run may fill. A static shot has no action to write parameters for, and a shot
 * that renders takes no new timeline until it settles.
 */
export function fillable(shot: AnimationShot): boolean {
  return !shot.is_static && shot.status !== "rendering";
}

/** Whether every action of the shot has its parameters. */
export function timelineComplete(shot: AnimationShot): boolean {
  return shot.is_static || shot.timeline.tracks.every((t) => t.params !== null);
}

/**
 * Whether a check of the shot is an error the AI can fix. The not-yet-rendered note is not one:
 * a shot with complete parameters only waits for its render.
 */
function hasAiError(shot: AnimationShot): boolean {
  return (shot.checks ?? []).some((c) => c.level === "error" && c.code !== "AN-NOT-RENDERED");
}

/**
 * Whether the step 16 AI should fill the shot: an action still has no parameters (a project made
 * before step 13 wrote them, or a shot step 13 left out), or a check shows an error. A shot with
 * all its parameters and no such error is the Creator's to edit, so the AI does not offer it.
 */
export function needsAi(shot: AnimationShot): boolean {
  return fillable(shot) && (!timelineComplete(shot) || hasAiError(shot));
}

/** The shot ids of a queue scope, in shot order. */
export function shotsInScope(state: AnimationProductionState, scope: ShotScope): string[] {
  return state.shots
    .filter(needsAi)
    .filter((s) => scope === "needs" || hasAiError(s))
    .map((s) => s.shot_id);
}

/** The name the screen gives where a set of parameters came from. */
export const PARAM_SOURCE_TEXT: Record<AnimationParamSource, string> = {
  motion_spec: "từ bước 13",
  creator: "Creator sửa ở bước 16",
  ai: "AI bước 16",
};

/** The source label of one action's parameters; "" when the action has none written yet. */
export function paramSourceText(shot: AnimationShot, actionId: string): string {
  const source = shot.param_sources[actionId];
  return source ? PARAM_SOURCE_TEXT[source] : "";
}

/** The source label of the shot's extra placements; "" when it has none. */
export function placementSourceText(shot: AnimationShot): string {
  return shot.extra_placements_source ? PARAM_SOURCE_TEXT[shot.extra_placements_source] : "";
}

/** Whether any parameter of the shot has been written. */
export function hasTimeline(shot: AnimationShot): boolean {
  return (
    shot.timeline.tracks.some((t) => t.params !== null) || shot.timeline.extra_placements.length > 0
  );
}

/** The check codes that keep a shot from being sent to render. */
const RENDER_BLOCKING = new Set([
  "AN-TIMELINE-STALE",
  "AN-UNSUPPORTED",
  "AN-PLACEMENT",
  "AN-POSITION-TAKEN",
  "AN-OVERLAP",
  "AN-ATTACH",
  "AN-PLACEMENT-OVERLAP",
  "AN-ATTACH-PART",
]);

/** Whether the server would take the shot for render now: a complete timeline and nothing blocking. */
export function canRender(shot: AnimationShot): boolean {
  return (
    shot.status !== "rendering" &&
    timelineComplete(shot) &&
    !(shot.checks ?? []).some((c) => RENDER_BLOCKING.has(c.code))
  );
}

/** The shots with no up-to-date render that can be sent to render together. */
export function renderable(state: AnimationProductionState): string[] {
  return state.shots
    .filter((s) => s.status !== "ready_for_review" && canRender(s))
    .map((s) => s.shot_id);
}

/**
 * The errors shown on a shot's row. A missing parameter or a shot not rendered yet is work left to
 * do, which the status already says.
 */
export function shotErrors(shot: AnimationShot): string[] {
  const checks = shot.checks ?? [];
  const found = checks
    .filter((c) => c.level === "error" && c.code !== "AN-PARAMS" && c.code !== "AN-NOT-RENDERED")
    .map((c) => c.text);
  if (shot.error && !checks.some((c) => c.code === "AN-RENDER-FAILED")) found.push(shot.error);
  return found;
}

/** Whether the draft pins the newest inputs and the step may run: the AI and renders need both. */
export function runBlocker(state: AnimationProductionState): string {
  if (!state.can_run) return state.run_blocker;
  if (state.inputs.some((i) => i.state === "stale"))
    return "Input đã đổi: bấm “Dùng bản mới” ở khối Input trước";
  return "";
}

/** Whether every input is locked at its newest version. */
export function inputsFine(state: AnimationProductionState): boolean {
  return state.inputs.every((i) => i.state === "locked");
}

/**
 * Where each block stands: Inputs, Render settings, Shots, Checks, Lock. Once locked only the lock
 * block opens itself; the checks open themselves while one fails.
 */
export function sectionStates(state: AnimationProductionState): SectionState[] {
  const inputs: SectionState =
    inputsFine(state) && state.can_run && state.status !== "empty" ? "done" : "current";
  if (state.status === "locked") return [inputs, "done", "done", "done", "current"];
  if (state.status === "empty") return ["current", "locked", "locked", "locked", "locked"];
  return [inputs, "open", "current", state.error_count > 0 ? "current" : "done", "open"];
}

/** A date and time of the server, in the Creator's words. */
export function when(iso: string | null): string {
  return iso ? new Date(iso).toLocaleString("vi-VN") : "";
}

/** Seconds written the Vietnamese way ("7,6 s"). */
export function seconds(value: number): string {
  return `${value.toLocaleString("vi-VN", { maximumFractionDigits: 2 })} s`;
}

/** Where an unfinished render stands, for the line under a rendering shot's status. */
export interface RenderStage {
  text: string;
  /** 0-100 while rendering reports how far it has got; null while it waits or before the first report. */
  percent: number | null;
}

/**
 * Where the shot's latest render stands: waiting in rendering's queue (with how many renders are
 * ahead of it) or being built (with the live percent when one has arrived). null for a render that
 * has its outcome.
 */
export function renderStage(
  build: AnimationBuildView | null,
  live: ShotRenderProgress | undefined,
): RenderStage | null {
  if (!build) return null;
  if (build.status === "pending") {
    return {
      text: build.queue_ahead > 0 ? `còn ${build.queue_ahead} bản trước` : "bản kế tiếp",
      percent: null,
    };
  }
  if (build.status !== "running") return null;
  return live
    ? { text: `đang dựng ${live.percent}%`, percent: live.percent }
    : { text: "đang dựng", percent: null };
}
