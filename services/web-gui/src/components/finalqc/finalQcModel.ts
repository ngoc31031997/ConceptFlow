import type {
  FinalQcDecisionGate,
  FinalQcGate,
  FinalQcGroup,
  FinalQcInputName,
  FinalQcIssue,
  FinalQcIssueFields,
  FinalQcItem,
  FinalQcSeverity,
  FinalQcState,
} from "../../api/client";
import type { SectionState } from "../storyboard/StoryboardSection";

/** The four groups of the checklist, in the order of the Creator's template. */
export const GROUPS: { id: FinalQcGroup; title: string }[] = [
  { id: "content", title: "Nội dung" },
  { id: "picture", title: "Hình" },
  { id: "audio", title: "Âm thanh" },
  { id: "technical", title: "Kỹ thuật · theo platform-spec" },
];

export const GROUP_TITLE: Record<FinalQcGroup, string> = {
  content: "Nội dung",
  picture: "Hình",
  audio: "Âm thanh",
  technical: "Kỹ thuật",
};

type Tone = "ok" | "wait" | "bad" | "run" | "todo";

/** The name and tone of a gate, the machine's suggestion or the Creator's decision. */
export const GATES: Record<FinalQcGate, { text: string; tone: Tone }> = {
  hold: { text: "chưa quyết định", tone: "todo" },
  pass: { text: "Đạt", tone: "ok" },
  pass_with_notes: { text: "Đạt kèm ghi chú", tone: "ok" },
  fail: { text: "Không đạt", tone: "bad" },
};

/** The name and tone of a gate; with no draft yet there is no gate, which reads as undecided. */
export function gateOf(gate: FinalQcGate | ""): { text: string; tone: Tone } {
  return gate ? GATES[gate] : GATES.hold;
}

/** The gates the Creator chooses from in block 5, in the order they are shown. */
export const DECISION_CHOICES: { value: FinalQcDecisionGate; text: string }[] = [
  { value: "pass", text: "pass · Đạt" },
  { value: "pass_with_notes", text: "pass_with_notes · Đạt kèm ghi chú" },
  { value: "fail", text: "fail · Không đạt" },
];

/** The Creator's pick of a decision, tied to the draft version it was made on. */
export interface DecisionPick {
  version: number;
  gate: FinalQcDecisionGate;
}

/**
 * The gate a lock of the draft writes: the Creator's pick on this draft version, else the machine's suggestion
 * when it is a decision (not hold); null when nothing is chosen or no draft is open.
 */
export function chosenGate(state: FinalQcState, pick: DecisionPick | null): FinalQcDecisionGate | null {
  if (state.status !== "draft") return null;
  if (pick && pick.version === state.version) return pick.gate;
  return state.gate && state.gate !== "hold" ? state.gate : null;
}

/** Whether the Creator's gate is not the machine's suggestion. */
export const overridesMachine = (state: FinalQcState, gate: FinalQcDecisionGate | null): boolean =>
  gate !== null && state.gate !== "" && gate !== state.gate;

/**
 * What a lock with a passing gate leaves unresolved against the machine: the open issues, then the machine's
 * errors and unfinished items not already named by one of those issues. Empty for "fail", which skips nothing.
 */
export function skippedByDecision(state: FinalQcState, gate: FinalQcDecisionGate): string[] {
  if (gate === "fail") return [];
  const open = issuesOf(state).filter((i) => i.status === "open");
  const named = new Set(open.map((i) => i.issue_id));
  const checks = state.checks.filter((c) => (c.level === "error" || c.level === "pending") && !named.has(c.issue_id));
  return [
    ...open.map((i) => `${i.issue_id} (${i.severity}) · ${i.issue}`),
    ...checks.map((c) => `${LEVELS[c.level].text} · ${c.code} · ${c.text}`),
  ];
}

export const SEVERITIES: FinalQcSeverity[] = ["critical", "major", "minor"];

export const SEVERITY_TONE: Record<FinalQcSeverity, Tone> = { critical: "bad", major: "bad", minor: "wait" };

/** The steps an issue may send the Creator back to. */
export const FIX_STEPS = [7, 13, 16, 17, 18, 19] as const;

export const ISSUE_STATUS: Record<FinalQcIssue["status"], { text: string; tone: Tone }> = {
  open: { text: "mở", tone: "bad" },
  resolved: { text: "đã xử lý", tone: "ok" },
  accepted: { text: "chấp nhận kèm ghi chú", tone: "wait" },
};

export const LEVELS = {
  error: { text: "Lỗi", tone: "bad" },
  pending: { text: "Chưa xong", tone: "wait" },
  warning: { text: "Cảnh báo", tone: "wait" },
} as const;

/** Why step 21 is closed, by the `continue_blocker` the server gives. */
export const CONTINUE_BLOCKER: Record<string, string> = {
  not_locked: "Cần final-qc đã chốt “Đạt” hoặc “Đạt kèm ghi chú”.",
  reopened: "QC đang mở khoá để sửa; chốt lại để mở bước 21.",
  stale_sound_mix: "Bước 19 đã chốt bản mới hơn bản QC đã kiểm; dùng bản mới và chốt lại QC.",
  stale_chain: "Một tài liệu trước bước 19 đã chốt bản mới; chốt lại tới bước 19 rồi chốt lại QC.",
};

/** The step that has to lock again when the document of an input has a newer version. */
export const INPUT_FIX_STEP: Partial<Record<FinalQcInputName, number>> = {
  edit_manifest: 19,
  shot_review: 18,
  animation_production: 17,
  motion_spec: 16,
  script: 13,
};

/** An issue form with nothing written yet; a new issue starts as major. */
export function emptyIssueFields(): FinalQcIssueFields {
  return { severity: "major", issue: "", action: "", fix_step: null, at_seconds: null };
}

/** An issue needs its description; every other field may stay empty. */
export const issueFieldsValid = (f: FinalQcIssueFields): boolean => f.issue.trim() !== "";

/** The id of the final video's player, so an issue can seek to its time. */
export const VIDEO_ID = "fq-video";

/** Moves the final video to `at` seconds and brings it into view. */
export function seekFinalVideo(at: number): void {
  const video = document.getElementById(VIDEO_ID);
  if (!(video instanceof HTMLVideoElement)) return;
  video.currentTime = at;
  video.scrollIntoView?.({ behavior: "smooth", block: "center" });
}

export const itemsOf = (state: FinalQcState, group: FinalQcGroup): FinalQcItem[] =>
  state.document?.checklist[group] ?? [];

export const allItems = (state: FinalQcState): FinalQcItem[] => GROUPS.flatMap((g) => itemsOf(state, g.id));

export const issuesOf = (state: FinalQcState): FinalQcIssue[] => state.document?.issues ?? [];

export const hasCheck = (state: FinalQcState, code: string): boolean => state.checks.some((c) => c.code === code);

export const inputsFine = (state: FinalQcState): boolean => state.inputs.every((i) => i.state === "locked");

/** Whether a measurement of the final video has no outcome yet. */
export const measureRunning = (state: FinalQcState): boolean =>
  state.measure?.status === "pending" || state.measure?.status === "running";

/** Whether the machine or the AI is working, so the Creator's ticks wait. */
export const busy = (state: FinalQcState): boolean => measureRunning(state) || state.content_running;

/** Whether the pinned inputs or the chain moved, so nothing may be ticked or asked before they are renewed. */
export const outdated = (state: FinalQcState): boolean =>
  hasCheck(state, "FQ-INPUT-STALE") || hasCheck(state, "FQ-CHAIN");

/** Why the AI cannot run now; "" when it can. */
export function aiBlocker(state: FinalQcState): string {
  if (!state.can_run) return state.run_blocker;
  if (state.status === "empty") return "Tạo bản nháp từ input trước";
  if (state.status === "locked") return "QC đã chốt; mở khoá ở khối Chốt nếu muốn chạy lại";
  if (outdated(state)) return "Input đã đổi: dùng bản mới trước khi chạy AI";
  return "";
}

/** A value of `measured` or `expected` as the Creator reads it. */
function factText(v: unknown): string {
  // No thousands separator: a size or rate such as 1920 or 48000 must not read as 1.920.
  if (typeof v === "number") return v.toLocaleString("vi-VN", { maximumFractionDigits: 2, useGrouping: false });
  if (typeof v === "boolean") return v ? "có" : "không";
  if (v === null || v === undefined) return "—";
  if (Array.isArray(v)) return v.map(factText).join(", ");
  if (typeof v === "object") return JSON.stringify(v);
  return String(v);
}

/** `{width: 1920, height: 1080}` as "width 1920 · height 1080". */
export function factsText(facts: Record<string, unknown> | null): string {
  if (!facts) return "";
  return Object.entries(facts)
    .map(([k, v]) => `${k} ${factText(v)}`)
    .join(" · ");
}

/** The id of an item's row, for the "Đến mục" buttons. */
export const itemElementId = (itemId: string): string => `fq-item-${itemId}`;

/** Where each of the six blocks stands: inputs, content review, checklist, issues, decision, lock. */
export function sectionStates(state: FinalQcState): SectionState[] {
  if (state.status === "empty") return ["current", "locked", "locked", "locked", "locked", "locked"];
  // Once locked only the decision (whether step 21 is open) and the lock stay open. While a draft
  // is worked on no block folds on its own: the video, the measure and the AI buttons stay at hand.
  if (state.status === "locked") return ["done", "done", "done", "done", "open", "current"];
  const inputs: SectionState = inputsFine(state) && state.can_run ? "open" : "current";
  const issues: SectionState = issuesOf(state).some((i) => i.status === "open") ? "current" : "open";
  const ticked = state.error_count === 0 && state.pending_count === 0;
  return [inputs, "open", ticked ? "open" : "current", issues, state.can_lock ? "current" : "open", "open"];
}
