import type { EditCheck, EditManifestState, EditTransitionType } from "../../api/client";
import type { SectionState } from "../storyboard/StoryboardSection";

export const TRANSITION_TYPES: EditTransitionType[] = ["cut", "fade", "dissolve"];

/** Whether the newest build of the shown version has no outcome yet. */
export const buildRunning = (state: EditManifestState): boolean =>
  state.build?.status === "pending" || state.build?.status === "running";

export const inputsFine = (state: EditManifestState): boolean => state.inputs.every((i) => i.state === "locked");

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
