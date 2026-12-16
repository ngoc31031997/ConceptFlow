import type { DeliveryCue, DeliveryState } from "../../api/client";

/** The step the gate of step 21 is on: the final QC. */
export const GATE_STEP = 20;

export const VISIBILITIES = {
  public: "Công khai",
  unlisted: "Không công khai",
  private: "Riêng tư",
} as const;

/** Whether an export is queued or being written. */
export function exportRunning(state: DeliveryState): boolean {
  return state.export?.status === "pending" || state.export?.status === "running";
}

/** Whether the server is working on something, so the screen has to be read again. */
export function busy(state: DeliveryState): boolean {
  return (
    exportRunning(state) ||
    state.publications.some((p) => p.status === "pending" || p.status === "running")
  );
}

/** Whether a publication is waiting for its export, waiting to be sent or being uploaded to YouTube. */
export function publishing(state: DeliveryState): boolean {
  return state.publications.some((p) => p.status === "pending" || p.status === "running");
}

/** Whether a publication is waiting for the package of its version to be exported. */
export function awaitingExport(state: DeliveryState): boolean {
  return state.publications.some((p) => p.status === "pending" && p.awaits_export);
}

/** The zip of the delivery version's package, "" when there is none to download. */
export function deliveredZip(state: DeliveryState): string {
  if (state.status !== "locked") return "";
  return state.document?.package?.zip_path ?? "";
}

/** Whether the Creator can change what goes out: the QC gate is open and no export or publication is under way. */
export function editable(state: DeliveryState, readOnly: boolean): boolean {
  return (
    !readOnly &&
    state.can_run &&
    state.status !== "empty" &&
    !exportRunning(state) &&
    !publishing(state)
  );
}

/** The title, description and tags blockers: what YouTube would refuse. */
export function metadataBlockers(state: DeliveryState) {
  return state.export_blockers.filter((c) => c.code.startsWith("DL-META"));
}

/** What a change of the content does to the delivery, for the dialog that saves it. */
export function changeImpact(state: DeliveryState): string[] {
  if (state.status === "locked") {
    const v = state.locked_version;
    return [
      `Tạo bản nháp v${v + 1} từ v${v}. Bản bàn giao v${v} và gói của nó giữ nguyên.`,
      `Lần đăng sau tự xuất gói v${v + 1} trước rồi mới tải lên YouTube.`,
    ];
  }
  if (state.document?.package) return ["Gói đã xuất thành “cũ”; lần đăng sau tự xuất lại gói."];
  return [];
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
      lines.set(cue.line_id, {
        lineId: cue.line_id,
        start: cue.start_seconds,
        end: cue.end_seconds,
        text,
        edited: cue.edited,
      });
    }
  }
  return [...lines.values()];
}

/** The DOM id of a subtitle line, for a button that points at it. */
export const captionElementId = (lineId: string) => `dl-line-${lineId}`;
