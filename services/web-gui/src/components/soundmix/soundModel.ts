import type { AudioAsset, SoundMixState, SoundTrack } from "../../api/client";
import type { RunProgress } from "../../hooks/useRunProgress";
import type { SectionState } from "../storyboard/StoryboardSection";

/** The Vietnamese name and chip tone of a library file's standing. */
export const ASSET_STATUS = {
  usable: { text: "dùng được", tone: "ok" },
  expired: { text: "hết hạn", tone: "bad" },
  missing_license: { text: "thiếu giấy phép", tone: "bad" },
  uploading: { text: "đang tải lên", tone: "wait" },
  deleted: { text: "đã xoá khỏi kho", tone: "bad" },
} as const;

export const TRACK_TYPES: Record<SoundTrack["type"], string> = {
  voiceover: "lời đọc",
  music: "nhạc",
  sfx: "hiệu ứng",
};

/** Whether the newest mix of the shown version has no outcome yet. */
export const mixRunning = (state: SoundMixState): boolean =>
  state.mix?.status === "pending" || state.mix?.status === "running";

/** What each pass of a running mix does, as video-assembly names the pass. */
const MIX_PHASES: Record<string, string> = {
  stems: "Dựng stem lời đọc và nền",
  loudness: "Đo loudness",
  master: "Chuẩn hoá loudness, ghi master",
  video: "Gắn master vào picture lock",
  measure: "Đo kết quả mix",
};

/**
 * What a running mix is doing, for the line above its progress bar: waiting in video-assembly's
 * queue, checking the input files before the first report, or the pass it is in with the whole mix's
 * percent.
 */
export function mixStageText(
  status: NonNullable<SoundMixState["mix"]>["status"] | undefined,
  progress: RunProgress | null,
): string {
  if (progress) return `${MIX_PHASES[progress.phase] ?? "Đang mix"} ${progress.percent}%.`;
  return status === "pending" ? "Chờ máy mix nhận việc." : "Đang kiểm file đầu vào.";
}

export const hasCheck = (state: SoundMixState, code: string): boolean => state.checks.some((c) => c.code === code);

/** Whether the mix the document points to was made from the tracks and settings as they are now. */
export const mixCurrent = (state: SoundMixState): boolean => !!state.document?.mix && !hasCheck(state, "SM-MIX-STALE");

export const inputsFine = (state: SoundMixState): boolean => state.inputs.every((i) => i.state === "locked");

/** The library file a track plays, when the library still has it. */
export const assetOf = (library: AudioAsset[] | null, track: SoundTrack): AudioAsset | undefined =>
  library?.find((a) => a.asset_id === track.source.asset_id);

/**
 * Where each of the six blocks stands: inputs, library, tracks, mix, results, lock. The library is
 * shared by every video, so it is open before there is a draft. Once locked only the lock block
 * opens itself.
 */
export function sectionStates(state: SoundMixState): SectionState[] {
  const inputs: SectionState = inputsFine(state) && state.can_run && state.status !== "empty" ? "done" : "current";
  if (state.status === "empty") return ["current", "open", "locked", "locked", "locked", "locked"];
  if (state.status === "locked") return [inputs, "done", "done", "done", "done", "current"];
  return [inputs, "open", "open", mixCurrent(state) ? "open" : "current", "open", "open"];
}
