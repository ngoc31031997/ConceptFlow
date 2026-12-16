import type { DeliveryCue, DeliveryState } from "../../api/client";
import type { SectionState } from "../storyboard/StoryboardSection";

/** The step the gate of step 21 is on: the final QC. */
export const GATE_STEP = 20;

export const VISIBILITIES = { public: "Công khai", unlisted: "Không công khai", private: "Riêng tư" } as const;

/** Whether an export is queued or being written. */
export function exportRunning(state: DeliveryState): boolean {
  return state.export?.status === "pending" || state.export?.status === "running";
}

/** Whether the server is working on something, so the screen has to be read again. */
export function busy(state: DeliveryState): boolean {
  return exportRunning(state) || state.publications.some((p) => p.status === "pending" || p.status === "running");
}

/** Whether a publication is waiting for or being uploaded to YouTube. */
export function publishing(state: DeliveryState): boolean {
  return state.publications.some((p) => p.status === "pending" || p.status === "running");
}

/** Whether the Creator can change what goes out: the QC gate is open and no export or publication is under way. */
export function editable(state: DeliveryState, readOnly: boolean): boolean {
  return !readOnly && state.can_run && state.status !== "empty" && !exportRunning(state) && !publishing(state);
}

/** The title, description and tags blockers: what YouTube would refuse. */
export function metadataBlockers(state: DeliveryState) {
  return state.export_blockers.filter((c) => c.code.startsWith("DL-META"));
}

/**
 * Where the three blocks stand: the content that goes out, the package and the publication. With no
 * draft yet all three wait; once a package is the delivery version the Creator works in publishing,
 * which stays open after a publication so its link shows.
 */
export function sectionStates(state: DeliveryState): SectionState[] {
  if (state.status === "empty") return ["locked", "locked", "locked"];
  if (state.status === "locked") {
    const published = state.publications.some((p) => p.status === "published");
    return ["done", "done", published ? "open" : "current"];
  }
  return [metadataBlockers(state).length > 0 ? "current" : "open", "current", "open"];
}

/** Where the package stands for the version on screen. */
export type PackageStanding = "none" | "running" | "stale" | "failed" | "done";

export function packageStanding(state: DeliveryState): PackageStanding {
  if (exportRunning(state)) return "running";
  if (state.export?.status === "failed") return "failed";
  if (state.package_stale) return "stale";
  if (state.document?.package) return "done";
  return "none";
}

/** What a change of the content does to the delivery, for the dialog that saves it. */
export function changeImpact(state: DeliveryState): string[] {
  if (state.status === "locked") {
    const v = state.locked_version;
    return [
      `Tạo bản nháp v${v + 1} từ v${v}. Bản bàn giao v${v} và gói của nó giữ nguyên.`,
      `Đăng YouTube chờ tới khi xuất gói v${v + 1}.`,
    ];
  }
  if (state.document?.package) return ["Gói đã xuất thành “cũ”; xuất lại gói để dùng bản mới."];
  return [];
}

/** A file size the Vietnamese way ("18,4 MB"). */
export function fileSize(bytes: number): string {
  const [value, unit] = bytes >= 1 << 20 ? [bytes / (1 << 20), "MB"] : [bytes / 1024, "KB"];
  return `${value.toLocaleString("vi-VN", { maximumFractionDigits: 1 })} ${unit}`;
}

/** The first and last characters of a SHA-256, for a table cell. */
export function shortHash(hash: string): string {
  return hash.length > 12 ? `${hash.slice(0, 4)}…${hash.slice(-4)}` : hash;
}

/** A date written YYYY-MM-DD as dd/mm/yyyy. */
export function licenseDate(date: string): string {
  return date.split("-").reverse().join("/");
}

/** A position in the video as mm:ss. */
export function clock(at: number): string {
  const whole = Math.floor(at);
  return `${String(Math.floor(whole / 60)).padStart(2, "0")}:${String(whole % 60).padStart(2, "0")}`;
}

/** One narration line of the subtitles; a long line is split into several cues. */
export interface CaptionLine {
  lineId: string;
  start: number;
  end: number;
  text: string;
  edited: boolean;
}

/** The cues grouped back into their narration lines, in order of appearance. */
export function captionLines(cues: DeliveryCue[]): CaptionLine[] {
  const lines = new Map<string, CaptionLine>();
  for (const cue of cues) {
    const text = cue.text.replace(/\s*\n\s*/g, " ");
    const line = lines.get(cue.line_id);
    if (line) {
      line.end = cue.end_seconds;
      line.text = `${line.text} ${text}`;
    } else {
      lines.set(cue.line_id, { lineId: cue.line_id, start: cue.start_seconds, end: cue.end_seconds, text, edited: cue.edited });
    }
  }
  return [...lines.values()];
}

/** The DOM id of a subtitle line, for a button that points at it. */
export const captionElementId = (lineId: string) => `dl-line-${lineId}`;
