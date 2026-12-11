import type {
  AnimaticCategory,
  AnimaticCheck,
  AnimaticDecision,
  AnimaticInputView,
  AnimaticReview,
  AnimaticReviewPreview,
  AnimaticSeverity,
  AnimaticState,
} from "../../api/client";
import type { SectionState } from "../storyboard/StoryboardSection";

/** The server's input entry of the temporary voice-over, which this step produces itself. */
export const VOICE_INPUT = "voiceover_temp";

/** Where the temporary voice stands; undefined before the server sends it. */
export function voiceBox(state: AnimaticState): AnimaticInputView | undefined {
  return state.inputs.find((i) => i.input === VOICE_INPUT);
}

/** The four document inputs, without the temporary voice. */
export function documentInputs(state: AnimaticState): AnimaticInputView[] {
  return state.inputs.filter((i) => i.input !== VOICE_INPUT);
}

/** Whether a document input of step 13 has no locked version yet, so the step cannot run. */
export function inputsMissing(state: AnimaticState): boolean {
  return documentInputs(state).some((i) => i.state === "missing");
}

/**
 * Whether the Inputs block has nothing to ask: a draft exists and every document input is the
 * newest locked version.
 */
export function inputsFine(state: AnimaticState): boolean {
  return state.status !== "empty" && documentInputs(state).every((i) => i.state === "locked");
}

/**
 * The inputs that "Dùng v{n}" pins anew: motion-spec and visual-concept. The storyboard and
 * script follow the versions the motion-spec pinned, so they change only when step 13 locks again.
 */
export const REFRESHABLE_INPUTS: ReadonlySet<string> = new Set(["motion_spec", "visual_concept"]);

/** Whether the newest build is still pending or running. */
export function buildInProgress(state: AnimaticState): boolean {
  return state.build?.status === "pending" || state.build?.status === "running";
}

/**
 * Where each block of the page stands: Inputs, Animatic, Issues, Checks, Lock. The Checks block
 * is current while a check fails, so it opens itself; with no finding at all it is done and folds.
 */
export function sectionStates(state: AnimaticState): SectionState[] {
  if (state.status === "locked") return ["done", "done", "done", "done", "current"];
  if (state.status === "empty")
    return [inputsFine(state) ? "done" : "current", "locked", "locked", "locked", "locked"];
  const animatic = state.document?.animatic ?? null;
  const animaticWaits =
    !animatic ||
    buildInProgress(state) ||
    state.build?.status === "failed" ||
    voiceBox(state)?.state !== "ready";
  const checks: SectionState =
    state.error_count > 0 ? "current" : state.checks.length === 0 ? "done" : "open";
  return [
    inputsFine(state) ? "done" : "current",
    animaticWaits ? "current" : "open",
    animaticWaits ? "open" : "current",
    checks,
    "open",
  ];
}

/** The checks about the decision itself, shown again beside the approve / revise choice. */
export const DECISION_CHECK_CODES: ReadonlySet<string> = new Set([
  "AR-OPEN-MAJOR",
  "AR-REVISE-EMPTY",
]);

/**
 * What a finding of the checks offers to fix it, from its own row:
 * - `decide`: set the pre-production decision;
 * - `seek`: play the animatic from the shot;
 * - `motion`: open step 13 at the shot (or at the top when `shotId` is "");
 * - `build`: build the animatic again;
 * - `inputs`: show the Inputs block, where a newer input is pinned behind its impact;
 * - `issue`: show the issue in the Issues block, where it is edited.
 */
export type CheckAction =
  | { kind: "decide"; decision: AnimaticDecision }
  | { kind: "seek"; shotId: string }
  | { kind: "motion"; shotId: string }
  | { kind: "build" }
  | { kind: "inputs" }
  | { kind: "issue"; issueId: string };

/** The actions a finding of the checks offers, by its code; none for a code the screen does not know. */
export function checkActions(check: AnimaticCheck): CheckAction[] {
  switch (check.code) {
    case "AR-DECISION":
      return [
        { kind: "decide", decision: "approve" },
        { kind: "decide", decision: "revise" },
      ];
    case "AR-OPEN-MAJOR":
      return [
        { kind: "issue", issueId: check.issue_id },
        { kind: "decide", decision: "revise" },
      ];
    case "AR-REVISE-EMPTY":
      return [{ kind: "decide", decision: "approve" }];
    case "AR-SHOT-REF":
      return [{ kind: "issue", issueId: check.issue_id }];
    case "AR-VOICE-OVERLAP":
    case "AR-VOICE-OVERRUN":
      return check.shot_id
        ? [
            { kind: "seek", shotId: check.shot_id },
            { kind: "motion", shotId: check.shot_id },
          ]
        : [{ kind: "motion", shotId: "" }];
    case "AR-DURATION":
      return [{ kind: "motion", shotId: "" }];
    case "AR-NO-ANIMATIC":
    case "AR-STALE":
      return [{ kind: "build" }];
    case "AR-INPUT-STALE":
      return [{ kind: "inputs" }];
    default:
      return [];
  }
}

/** The element id of an issue's row in the Issues block, which a check scrolls to. */
export function issueRowId(issueId: string): string {
  return `an-issue-row-${issueId}`;
}

/** How the screen names each kind of animatic issue. */
export const CATEGORY_LABELS: Record<AnimaticCategory, string> = {
  clarity: "dễ hiểu",
  pacing: "nhịp",
  transition: "chuyển cảnh",
  duration: "thời lượng",
  audio_sync: "khớp lời",
  missing_visual: "thiếu hình",
};

/** How the screen names each severity of an animatic issue. */
export const SEVERITY_LABELS: Record<AnimaticSeverity, string> = {
  major: "nặng",
  minor: "nhẹ",
};

/** How many issues of the review are still open. */
export function openIssueCount(doc: AnimaticReview | null): number {
  return (doc?.issues ?? []).filter((i) => i.status === "open").length;
}

/**
 * Why the AI review cannot run now, or "" when it can: it reads the line timings of a ready build
 * that matches the pinned inputs, on a draft, with no other review under way.
 */
export function reviewBlocker(state: AnimaticState): string {
  if (state.status !== "draft") return "AI chỉ rà animatic trên bản nháp.";
  if (state.review_running) return "Đang có một lượt AI rà animatic.";
  const codes = new Set(state.checks.map((c) => c.code));
  if (!state.document?.animatic || codes.has("AR-NO-ANIMATIC"))
    return "Chưa có animatic: dựng animatic trước khi nhờ AI rà.";
  if (codes.has("AR-STALE"))
    return "Animatic đã cũ so với input đang dùng: dựng lại animatic trước khi nhờ AI rà.";
  return "";
}

/** What the Creator keeps from an AI review's preview: which proposed issues and the new summary. */
export interface ReviewSelection {
  /** One flag per issue of the preview, in its order. */
  chosen: boolean[];
  useSummary: boolean;
}

/**
 * The selection a preview starts with: every issue is chosen except one that names a shot the
 * motion-spec does not have, and the new summary is used.
 */
export function defaultSelection(preview: AnimaticReviewPreview): ReviewSelection {
  return {
    chosen: preview.issues.map((i) => (i.unknown_shots ?? []).length === 0),
    useSummary: true,
  };
}

/**
 * The reply an AI review is read again with so that applying stores only the Creator's choice,
 * or null when the choice is the whole reply. It holds the chosen issues (without the preview's
 * `unknown_shots`) and the new summary when it is used, the current one otherwise. The server
 * refuses an empty summary, so with no current summary the new one is always sent.
 */
export function filteredReviewReply(
  preview: AnimaticReviewPreview,
  selection: ReviewSelection,
  currentSummary: string,
): string | null {
  const keepNew = selection.useSummary || currentSummary.trim() === "";
  if (keepNew && preview.issues.every((_, i) => selection.chosen[i])) return null;
  const issues = preview.issues
    .filter((_, i) => selection.chosen[i])
    .map((issue) => ({
      severity: issue.severity,
      category: issue.category,
      shot_ids: issue.shot_ids,
      description: issue.description,
      recommended_action: issue.recommended_action,
      fix_step: issue.fix_step,
    }));
  return JSON.stringify({ summary: keepNew ? preview.summary : currentSummary, issues });
}

/** How a shot of the strip is marked: an open issue names it, only resolved issues do, or none. */
export type ShotMark = "issue" | "resolved" | "none";

/** The mark of every shot named by an issue of the review. */
export function shotMarks(doc: AnimaticReview | null): Map<string, ShotMark> {
  const marks = new Map<string, ShotMark>();
  for (const issue of doc?.issues ?? []) {
    for (const shot of issue.shot_ids) {
      if (issue.status === "open") marks.set(shot, "issue");
      else if (!marks.has(shot)) marks.set(shot, "resolved");
    }
  }
  return marks;
}

/** The file name at the end of a path under the project folder. */
export function fileName(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}
