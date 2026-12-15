import type { EditBuild, EditCheck, EditManifestState, EditTransitionType } from "../../api/client";
import type { PictureLockProgress } from "../../hooks/usePictureLockProgress";
import type { SectionState } from "../storyboard/StoryboardSection";

export const TRANSITION_TYPES: EditTransitionType[] = ["cut", "fade", "dissolve"];

/** Whether the newest build of the shown version has no outcome yet. */
export const buildRunning = (state: EditManifestState): boolean =>
  state.build?.status === "pending" || state.build?.status === "running";

/**
 * What a running picture lock build is doing, for the line above its progress bar: waiting in
 * video-assembly's queue, checking the shot files before the first report, laying the narration
 * track, or encoding the picture with its percent.
 */
export function buildStageText(status: EditBuild["status"] | undefined, progress: PictureLockProgress | null): string {
  if (progress?.phase === "video") return `Dựng hình và tiếng ${progress.percent}%.`;
  if (progress?.phase === "voice") return "Ghép lời dẫn.";
  return status === "pending" ? "Chờ máy dựng nhận việc." : "Đang kiểm file shot.";
}

export const inputsFine =(state: EditManifestState): boolean => state.inputs.every((i) => i.state === "locked");

/** The first check with the code, if the screen has one. */
export const checkOf = (state: EditManifestState, code: string): EditCheck | undefined =>
  state.checks.find((c) => c.code === code);

/** Whether the picture lock shown was built from the timeline and narration as they are now. */
export function buildCurrent(state: EditManifestState): boolean {
  return !!state.document?.build && !checkOf(state, "ED-BUILD-STALE") && !checkOf(state, "ED-DURATION");
}

/**
 * Where each of the six blocks stands: inputs, narration, timeline, picture lock, checks, lock.
 * Once locked only the lock block opens itself; the checks open themselves while one fails.
 */
export function sectionStates(state: EditManifestState): SectionState[] {
  const inputs: SectionState = inputsFine(state) && state.can_run && state.status !== "empty" ? "done" : "current";
  if (state.status === "empty") return ["current", "locked", "locked", "locked", "locked", "locked"];
  if (state.status === "locked") return [inputs, "done", "done", "done", "done", "current"];
  const narration: SectionState = state.narration_state.state === "ready" ? "open" : "current";
  return [inputs, narration, "open", "current", state.error_count > 0 ? "current" : "done", "open"];
}

/** A length of video as "mm:ss". */
export function clock(totalSeconds: number): string {
  const whole = Math.round(totalSeconds);
  return `${String(Math.floor(whole / 60)).padStart(2, "0")}:${String(whole % 60).padStart(2, "0")}`;
}

/**
 * Pixels per second of the narration timeline. At this scale a line or shot id ("b12.3", "SH-025")
 * of about three seconds still fits its box, so a long video scrolls sideways instead of
 * squeezing every box down to an ellipsis.
 */
export const NARRATION_PX_PER_SECOND = 20;

/**
 * Pixels per second of the shot strip of block 3, and the least width of one shot box: its two lines
 * ("SH-025" and "→ dissolve") stay readable at that width, and a long video scrolls sideways.
 */
export const STRIP_PX_PER_SECOND = 30;
export const STRIP_MIN_CLIP_PX = 76;

/**
 * The CSS flex of one shot box in the strip: it starts at its own length at STRIP_PX_PER_SECOND
 * (never narrower than STRIP_MIN_CLIP_PX) and, when the whole strip is shorter than the block,
 * grows in proportion to its length to fill it.
 */
export function stripClipFlex(durationSeconds: number): string {
  const width = Math.max(STRIP_MIN_CLIP_PX, Math.round(durationSeconds * STRIP_PX_PER_SECOND));
  return `${durationSeconds} 0 ${width}px`;
}

/** Round steps the timeline axis may mark, shortest first. */
const AXIS_STEPS_SECONDS = [5, 10, 15, 30, 60, 120, 300];

/** Least room between two axis marks, so their labels never touch. */
const AXIS_MIN_GAP_PX = 120;

/**
 * Seconds the narration timeline axis marks: 0, every round step that leaves room for its label,
 * and the end of the timeline. A step mark closer than half a step to the end is left out so the
 * end label does not overlap it.
 */
export function narrationAxisTicks(totalSeconds: number): number[] {
  if (totalSeconds <= 0) return [];
  const step =
    AXIS_STEPS_SECONDS.find((s) => s * NARRATION_PX_PER_SECOND >= AXIS_MIN_GAP_PX) ??
    AXIS_STEPS_SECONDS[AXIS_STEPS_SECONDS.length - 1];
  const ticks: number[] = [];
  for (let t = 0; totalSeconds - t >= step / 2; t += step) ticks.push(t);
  ticks.push(totalSeconds);
  return ticks;
}
