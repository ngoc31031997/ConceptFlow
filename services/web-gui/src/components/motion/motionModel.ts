import {
  ApiError,
  type MotionBeatView,
  type MotionRenderError,
  type MotionShot,
  type PlacementSide,
  type MotionShotView,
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

/** The shot and its beat on the screen; null when the draft has no such shot. */
export function findShot(
  state: MotionState,
  shotId: string,
): { shot: MotionShotView; beat: MotionBeatView } | null {
  for (const beat of state.beats) {
    const shot = beat.shots.find((s) => s.shot_id === shotId);
    if (shot) return { shot, beat };
  }
  return null;
}

/** The shot after this one in video order, which its transition leads to; null for the last shot. */
export function nextShotOf(
  state: MotionState,
  shotId: string,
): { shot_id: string; unit_id: string } | null {
  const all = state.beats.flatMap((b) => b.shots);
  const at = all.findIndex((s) => s.shot_id === shotId);
  const n = at >= 0 ? all[at + 1] : undefined;
  return n ? { shot_id: n.shot_id, unit_id: n.unit_id } : null;
}

/** Whether the Creator can edit the shot now: a draft, not read-only, its beat not being written by the AI. */
export function canEditShot(state: MotionState, shotId: string, readOnly: boolean): boolean {
  const found = findShot(state, shotId);
  return !readOnly && state.status === "draft" && found !== null && found.beat.state !== "running";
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

/** How each side of an attached asset reads on the screen. */
export const SIDE_LABELS: Record<PlacementSide, string> = {
  on: "đè lên",
  above: "phía trên",
  below: "phía dưới",
  left: "bên trái",
  right: "bên phải",
};

/** The sides in the order the edit form lists them. */
export const PLACEMENT_SIDES = Object.keys(SIDE_LABELS) as PlacementSide[];

/** The attachment of an extra placement as "gắn vào “arm” của AST-A (phía trên)"; a whole asset reads "gắn vào cả AST-A". */
export function attachText(a: { asset_id: string; part: string; side: PlacementSide }): string {
  const side = SIDE_LABELS[a.side] ?? a.side;
  return a.part
    ? `gắn vào “${a.part}” của ${a.asset_id} (${side})`
    : `gắn vào cả ${a.asset_id} (${side})`;
}

/** What a builder error names beyond its text (the assets, the Part, the share of the frame they cover); "" when nothing. */
export function renderErrorDetail(e: MotionRenderError): string {
  const parts = [
    e.asset_id,
    e.other_asset_id ? `với ${e.other_asset_id}` : "",
    e.part ? `bộ phận “${e.part}”` : "",
    typeof e.share === "number" ? `chồng ${Math.round(e.share * 100)}%` : "",
  ].filter(Boolean);
  return parts.length ? ` (${parts.join(", ")})` : "";
}
