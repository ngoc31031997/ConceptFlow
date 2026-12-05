import {
  ApiError,
  type MotionBeatView,
  type MotionShot,
  type MotionState,
  type MotionStateMap,
} from "../../api/client";

/** A number of seconds the Vietnamese way: up to two decimals, a comma for the point. */
export function sec(n: number): string {
  return `${Number(n.toFixed(2)).toLocaleString("vi-VN", { maximumFractionDigits: 2 })} s`;
}

/** The beats the queue writes: those with no motion yet or written from older inputs, in beat order. */
export function beatsToWrite(state: MotionState): MotionBeatView[] {
  return state.beats.filter((b) => b.state === "empty" || b.state === "stale");
}

/** Why the AI cannot run now; "" when it can. */
export function runBlocker(state: MotionState): string {
  if (!state.can_run) return state.run_blocker;
  if (state.status !== "draft") return "Tạo bản nháp từ input trước";
  return "";
}

/** The state chip of a beat. */
export const BEAT_STATE_LABELS: Record<MotionBeatView["state"], string> = {
  empty: "chưa có chuyển động",
  applied: "đã áp dụng",
  stale: "viết từ input cũ",
  running: "đang soạn…",
};

/** One key of a start or end state as text. */
export function stateValue(v: MotionStateMap[string]): string {
  return typeof v === "boolean" ? (v ? "true" : "false") : String(v);
}

/** Parses the "key: value" lines of a state box; numbers and true/false keep their type. */
export function parseStateLines(text: string): MotionStateMap {
  const out: MotionStateMap = {};
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (!line) continue;
    const at = line.indexOf(":");
    if (at <= 0) throw new ApiError(`Dòng “${line}” phải có dạng khoá: giá trị.`);
    const key = line.slice(0, at).trim();
    const value = line.slice(at + 1).trim();
    if (value === "true" || value === "false") out[key] = value === "true";
    else if (value !== "" && !Number.isNaN(Number(value))) out[key] = Number(value);
    else out[key] = value;
  }
  return out;
}

/** A state map as the "key: value" lines the edit dialog shows. */
export function stateLines(map: MotionStateMap): string {
  return Object.entries(map ?? {})
    .map(([k, v]) => `${k}: ${stateValue(v)}`)
    .join("\n");
}

/** Where a time sits on a shot's timeline, in percent of the shot's duration (0–100). */
export function percentOf(shot: Pick<MotionShot, "duration_seconds">, t: number): number {
  if (shot.duration_seconds <= 0) return 0;
  return Math.max(0, Math.min(100, (t / shot.duration_seconds) * 100));
}
