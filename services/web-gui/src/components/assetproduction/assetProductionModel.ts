import type {
  AssetCheckValue,
  AssetProductionAsset,
  AssetProductionInputView,
  AssetProductionState,
  AssetProductionStatus,
} from "../../api/client";
import type { SectionState } from "../storyboard/StoryboardSection";

/** How the screen names each status of an asset, and the chip colour it gets. */
export const STATUS_LABELS: Record<AssetProductionStatus, { text: string; tone: "ok" | "bad" | "wait" }> = {
  completed: { text: "hoàn tất", tone: "ok" },
  needs_fix: { text: "cần sửa", tone: "bad" },
  not_started: { text: "chưa xem", tone: "wait" },
};

/** The three check boxes of an asset card, in the order the card shows them. */
export const CHECK_BOXES: { key: keyof AssetProductionAsset["checks"]; label: string }[] = [
  { key: "visual_concept", label: "Đúng ngôn ngữ hình" },
  { key: "layer_structure", label: "Cấu trúc lớp" },
  { key: "animation_ready", label: "Sẵn sàng animation" },
];

/** How the screen names a check box value. */
export const CHECK_VALUE_LABELS: Record<AssetCheckValue, string> = {
  passed: "đạt",
  failed: "lỗi",
  pending: "chờ",
};

/** The filter of the asset list. */
export type AssetFilter = "all" | "needs_fix" | "not_started" | "completed";

/** The filter choices, in the order the list shows them. */
export const FILTERS: { value: AssetFilter; label: string }[] = [
  { value: "all", label: "Tất cả" },
  { value: "needs_fix", label: "Cần sửa" },
  { value: "not_started", label: "Chưa xem" },
  { value: "completed", label: "Hoàn tất" },
];

/** The assets a filter shows. */
export function filterAssets(
  assets: readonly AssetProductionAsset[],
  filter: AssetFilter,
): AssetProductionAsset[] {
  return filter === "all" ? [...assets] : assets.filter((a) => a.status === filter);
}

/** Whether the machine found an error on the asset: it cannot be marked done until that is fixed. */
export function assetHasErrors(asset: AssetProductionAsset): boolean {
  return asset.checks_items.some((c) => c.level === "error");
}

/**
 * The machine's errors on the asset as a redraw note, one per line and without the leading
 * "<asset id> · ", so the note step 11 receives says what the redraw must fix.
 */
export function machineErrorNote(asset: AssetProductionAsset): string {
  const prefix = `${asset.asset_id} · `;
  return asset.checks_items
    .filter((c) => c.level === "error" || c.code === "AP-OWN-BACKGROUND")
    .map((c) => (c.text.startsWith(prefix) ? c.text.slice(prefix.length) : c.text))
    .join("\n");
}

/** Whether the asset's code is at another version than the one the manifest locked (AP-VERSION). */
export function versionDiffers(asset: AssetProductionAsset): boolean {
  return asset.checks_items.some((c) => c.code === "AP-VERSION");
}

/** Whether the manifest has the Part but the asset's code lacks it (AP-PART names it in curly quotes). */
export function partMissing(asset: AssetProductionAsset, part: string): boolean {
  return asset.checks_items.some((c) => c.code === "AP-PART" && c.text.includes(`“${part}”`));
}

/** The input boxes that are missing a locked version. */
export function missingInputs(state: AssetProductionState): AssetProductionInputView[] {
  return state.inputs.filter((i) => i.state === "missing");
}

/** The input boxes whose pinned version is older than the newest locked one. */
export function staleInputs(state: AssetProductionState): AssetProductionInputView[] {
  return state.inputs.filter((i) => i.state === "stale");
}

/** Whether every input is locked at its newest version. */
export function inputsFine(state: AssetProductionState): boolean {
  return state.inputs.every((i) => i.state === "locked");
}

/**
 * Where each block of the page stands: Inputs, Assets, Checks, Lock. Assets are current until
 * every asset is done; the checks are current while one fails, so they open themselves.
 */
export function sectionStates(state: AssetProductionState): SectionState[] {
  // The Inputs block holds the start button and the reasons the step cannot run, so it stays open
  // until every input is locked at its newest version and the step may run.
  const inputs: SectionState = inputsFine(state) && state.run_blocker === "" && state.status !== "empty" ? "done" : "current";
  if (state.status === "locked") return [inputs, "done", "done", "current"];
  if (state.status === "empty") return ["current", "locked", "locked", "locked"];
  const allDone = state.total > 0 && state.completed_count === state.total;
  return [
    inputs,
    allDone ? "open" : "current",
    state.error_count > 0 && allDone ? "current" : state.checks.length === 0 ? "done" : "open",
    "open",
  ];
}

/** A date and time of the server, in the Creator's words. */
export function when(iso: string | null): string {
  return iso ? new Date(iso).toLocaleString("vi-VN") : "";
}

/** The asset's own-background warning (AP-OWN-BACKGROUND), or undefined when the drawing has none. */
export function ownBackgroundWarning(asset: AssetProductionAsset) {
  return asset.checks_items.find((c) => c.code === "AP-OWN-BACKGROUND");
}
