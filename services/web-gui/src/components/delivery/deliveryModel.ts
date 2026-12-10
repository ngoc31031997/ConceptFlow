import type { DeliveryCheck, DeliveryCue, DeliveryInputView, DeliveryState } from "../../api/client";
import type { SectionState } from "../storyboard/StoryboardSection";

/** The step the gate of step 21 is on: the final QC. */
export const GATE_STEP = 20;

export const LEVELS = {
  error: { text: "Lỗi", tone: "bad" },
  pending: { text: "Chưa xong", tone: "wait" },
  warning: { text: "Cảnh báo", tone: "wait" },
} as const;

export const VISIBILITIES = { public: "Công khai", unlisted: "Không công khai", private: "Riêng tư" } as const;

/** Whether an export is queued or being written. */
export function exportRunning(state: DeliveryState): boolean {
  return state.export?.status === "pending" || state.export?.status === "running";
}

/** Whether the server is working on something, so the screen has to be read again. */
export function busy(state: DeliveryState): boolean {
  return exportRunning(state) || state.publications.some((p) => p.status === "pending" || p.status === "running");
}

export function hasCheck(state: DeliveryState, code: string): boolean {
  return state.checks.some((c) => c.code === code);
}

/** Whether every input is locked and current. */
export function inputsFine(state: DeliveryState): boolean {
  return state.inputs.length > 0 && state.inputs.every((i) => i.state === "locked");
}

/** The checks about the title, the description, the tags, their approval and the attributions. */
function metadataChecks(state: DeliveryState): DeliveryCheck[] {
  return state.checks.filter((c) => c.level !== "warning" && (c.code.startsWith("DL-META") || c.code === "DL-CREDITS-DESC"));
}

/** Whether the metadata is approved and passes its checks. */
export function metadataFine(state: DeliveryState): boolean {
  return !!state.document?.metadata.approval && metadataChecks(state).length === 0;
}

/**
 * Where the seven blocks of the screen stand: inputs, metadata, options, package, checks, lock and
 * publication. With no draft yet only the inputs are open; once locked the Creator works in the
 * lock and publication blocks.
 */
export function sectionStates(state: DeliveryState): SectionState[] {
  if (state.status === "empty") return ["current", "locked", "locked", "locked", "locked", "locked", "locked"];
  const inputs: SectionState = inputsFine(state) ? "done" : "current";
  if (state.status === "locked") return [inputs, "done", "done", "done", "done", "open", "current"];
  const packaged = !!state.document?.package;
  return [
    inputs,
    metadataFine(state) ? "done" : "current",
    "open",
    packaged && state.error_count === 0 ? "open" : "current",
    state.error_count > 0 ? "current" : "done",
    "open",
    "open",
  ];
}

/** Where the package stands for the version on screen. */
export type PackageStanding = "none" | "running" | "stale" | "failed" | "done";

export function packageStanding(state: DeliveryState): PackageStanding {
  if (exportRunning(state)) return "running";
  if (hasCheck(state, "DL-EXPORT-STALE")) return "stale";
  if (state.document?.package) return "done";
  return state.export?.status === "failed" ? "failed" : "none";
}

/** The line under an input's name: its step and version. */
export function inputText(input: DeliveryInputView, state: DeliveryState): string {
  if (input.input === "platform_spec") {
    const master = state.document?.final_master;
    return master ? `Dự án · YouTube ${master.width}×${master.height} · ${master.fps} fps` : "Dự án · cài đặt chất lượng và định dạng video";
  }
  return `Bước ${input.step}${input.version > 0 ? ` · v${input.version}` : ""}`;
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
