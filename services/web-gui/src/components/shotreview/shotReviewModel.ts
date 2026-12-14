import type {
  ShotDecision,
  ShotIssueSeverity,
  ShotIssueStatus,
  ShotReviewIssue,
  ShotReviewState,
} from "../../api/client";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import type { SectionState } from "../storyboard/StoryboardSection";

const TONES = {
  ok: researchStyles.chipOk,
  wait: researchStyles.chipWait,
  bad: storyboardStyles.tagBad,
  run: researchStyles.chipRun,
  todo: researchStyles.chipTodo,
};

type Tone = keyof typeof TONES;

/** The class of a status chip in one of the app's tones. */
export function chip(tone: Tone): string {
  return `${researchStyles.chip} ${TONES[tone]}`;
}

export const DECISIONS: Record<ShotDecision, { text: string; tone: Tone }> = {
  approve: { text: "Duyệt", tone: "ok" },
  revise: { text: "Cần sửa", tone: "wait" },
  blocked: { text: "Bị chặn", tone: "bad" },
  pending: { text: "Chưa xem", tone: "todo" },
};

export const SEVERITIES: ShotIssueSeverity[] = ["critical", "major", "minor"];

export const SEVERITY_TONE: Record<ShotIssueSeverity, Tone> = { critical: "bad", major: "bad", minor: "wait" };

export const ISSUE_STATUS: Record<ShotIssueStatus, { text: string; tone: Tone }> = {
  open: { text: "mở", tone: "wait" },
  fixing: { text: "đang sửa ở bước 16", tone: "run" },
  closed: { text: "đã đóng", tone: "ok" },
};

/** Who wrote an issue, as the issue log names it. */
export const ISSUE_SOURCES: Record<ShotReviewIssue["source"], string> = { creator: "Creator", ai: "AI gợi ý", machine: "Máy" };

export const HISTORY_EVENTS: Record<string, string> = {
  created: "tạo",
  edited: "sửa",
  fix_requested: "gửi sang bước 16",
  rendered: "có render mới",
  measured: "đo lại",
  closed: "đóng",
  reopened: "mở lại",
};

export const issuesOf = (state: ShotReviewState): ShotReviewIssue[] => state.document?.issues ?? [];

export const unclosed = (i: ShotReviewIssue): boolean => i.status !== "closed";

/** An unclosed critical or major issue holds back "Duyệt" and the lock. */
export const blocking = (i: ShotReviewIssue): boolean => unclosed(i) && i.severity !== "minor";

/** Only an open issue that was never sent to step 16 may be deleted. */
export const deletable = (i: ShotReviewIssue): boolean =>
  i.status === "open" && !(i.history ?? []).some((e) => e.event === "fix_requested");

/** The note step 16 receives, one line per issue. */
export function fixNoteOf(issues: ShotReviewIssue[]): string {
  return issues.map((i) => `${i.issue_id}: ${i.issue}${i.action ? ` → ${i.action}` : ""}`).join("\n");
}

/** Why the AI cannot run now; "" when it can. */
export function aiBlocker(state: ShotReviewState): string {
  if (!state.can_run) return state.run_blocker;
  const animation = state.inputs.find((i) => i.input === "animation_production");
  return animation?.state === "stale" ? "animation-production.json đã đổi: dùng bản mới trước khi chạy AI" : "";
}

export const inputsFine = (state: ShotReviewState): boolean => state.inputs.every((i) => i.state === "locked");

/** Where each of the five blocks stands: inputs, shots, issues, checks, lock. */
export function sectionStates(state: ShotReviewState): SectionState[] {
  const inputs: SectionState = inputsFine(state) && state.can_run && state.status !== "empty" ? "done" : "current";
  if (state.status === "empty") return ["current", "locked", "locked", "locked", "locked"];
  if (state.status === "locked") return [inputs, "done", "done", "done", "current"];
  const issues: SectionState = issuesOf(state).some(blocking) ? "current" : "open";
  return [inputs, "current", issues, state.error_count > 0 ? "current" : "done", "open"];
}
