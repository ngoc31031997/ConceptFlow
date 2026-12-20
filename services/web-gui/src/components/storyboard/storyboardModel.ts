import {
  ANCHOR_LABELS,
  FACING_LABELS,
  HORIZON_LABELS,
  INTERACTION_VERB_LABELS,
  LAYER_LABELS,
  SPEC_MISSING_LABELS,
  STORYBOARD_ASSET_VIEWS,
  ZONE_LABELS,
  type BackdropLayout,
  type DetailLevel,
  type AssetTypeCatalog,
  type ShotAssetRef,
  type StoryboardAsset,
  type StoryboardAssetKind,
  type StoryboardAssetState,
  type StoryboardAssetTier,
  type StoryboardAssetView,
  type StoryboardInteraction,
  type StoryboardShot,
  type StoryboardState,
  type StoryboardUnit,
  type VisualPlanFinding,
} from "../../api/client";

/** How each position of a frame is named on the screen; the keys are the contract's closed list. */
export const POSITION_LABELS: Record<string, string> = {
  upper_left: "Trên trái",
  upper_center: "Trên giữa",
  upper_right: "Trên phải",
  center_left: "Giữa trái",
  center: "Giữa",
  center_right: "Giữa phải",
  lower_left: "Dưới trái",
  lower_center: "Dưới giữa",
  lower_right: "Dưới phải",
  split_left: "Nửa trái (chia đôi)",
  split_right: "Nửa phải (chia đôi)",
  full: "Toàn khung",
};

/** How each camera view is named on the screen. */
export const CAMERA_LABELS: Record<string, string> = {
  wide: "Toàn cảnh",
  medium: "Trung cảnh",
  close: "Cận cảnh",
  comparison: "So sánh",
};

/** The machine checks that are warnings: they can be accepted with a reason; the others must be fixed. */
export const ACCEPTABLE_CHECKS = new Set(["m-asset-unused", "m-unit-cover", "m-asset-count", "m-asset-spec"]);

/** What an asset is, for a card's summary line. */
export const ASSET_KIND_LABELS: Record<StoryboardAssetKind, string> = {
  character: "Nhân vật",
  prop: "Đạo cụ",
  graphic: "Graphic",
  backdrop: "Phông nền",
};

/** The tier of an asset, named for each kind: a character is graded A/B/C, a backdrop by distance. */
export const ASSET_TIER_LABELS: Record<StoryboardAssetKind, Record<StoryboardAssetTier, string>> = {
  character: { hero: "A chính", support: "B phụ", background: "C quần chúng" },
  prop: { hero: "Hero", support: "Phụ", background: "Trang trí" },
  graphic: { hero: "Chính", support: "Phụ", background: "Phụ trợ" },
  backdrop: { hero: "Chính", support: "Phụ", background: "Xa" },
};

/** The name of an asset's tier under its kind; the raw tier when it is outside the lists. */
export function assetTierLabel(kind: StoryboardAssetKind, tier: StoryboardAssetTier): string {
  return ASSET_TIER_LABELS[kind]?.[tier] ?? tier;
}

/** How each computed detail level is named on a card. */
export const ASSET_DETAIL_LEVEL_LABELS: Record<DetailLevel, string> = {
  rich: "Chi tiết kỹ",
  medium: "Chi tiết vừa",
  silhouette: "Bóng",
};

/** The name of the asset an interaction aims at; "—" when it aims at nothing, the id when the asset is gone. */
export function interactionTargetName(target: string, assets: StoryboardAsset[]): string {
  if (target === "") return "—";
  return assets.find((a) => a.asset_id === target)?.name ?? target;
}

/** One line per interaction, such as "Nắm Cup bằng thumb". */
export function interactionText(i: StoryboardInteraction, assets: StoryboardAsset[]): string {
  const verb = INTERACTION_VERB_LABELS[i.verb] ?? i.verb;
  const target = i.target === "" ? "" : ` ${interactionTargetName(i.target, assets)}`;
  return `${verb}${target} bằng ${i.part}`;
}

/** The library folder id the asset goes to when the Creator picks none: the system folder "Từ dự án". */
export const DEFAULT_LIBRARY_FOLDER = "";

/** The id rendering gives the system folder "Từ dự án"; a folder list that carries it shows as the default entry. */
export const PROJECT_FOLDER_ID = "tu-du-an";

/** Every unit of the sequence, in sequence order. */
export function allUnits(state: StoryboardState): StoryboardUnit[] {
  return state.beats.flatMap((b) => b.units);
}

/** Every shot of the video, in sequence order. */
export function allShots(state: StoryboardState): StoryboardShot[] {
  return allUnits(state).flatMap((u) => u.shots);
}

/** Why a shot cannot be approved yet; empty when it can. The machine's own reasons come first. */
export function approveBlockers(shot: StoryboardShot): string[] {
  const reasons = shot.problems.map((p) => p.detail);
  if (reasons.length > 0) return reasons;
  if (shot.missing_assets.length > 0) {
    return [`Cần tài sản đã duyệt: ${shot.missing_assets.join(", ")}`];
  }
  if (shot.frame.error) return [`Dựng khung lỗi: ${shot.frame.error}`];
  if (!shot.frame.drawn) return ["Chưa có khung, vẽ khung trước"];
  if (shot.frame.stale) return ["Khung đã cũ, vẽ lại khung trước"];
  return [];
}

/** The machine checks whose failure is a layout problem the AI fix can rewrite: a position or camera view outside the lists, or subject and main object on one position. */
const LAYOUT_CHECKS = new Set(["m-shot-enum"]);

/** Whether a shot's layout can be fixed by the AI: its frame failed to draw, or the machine check found a layout problem. */
export function needsLayoutFix(shot: StoryboardShot): boolean {
  return shot.frame.error !== "" || shot.problems.some((p) => LAYOUT_CHECKS.has(p.check));
}

/** Pending shots that can be approved now. */
/** The shots whose frame is stale and can be drawn again now: every asset they use is approved. */
export function redrawableStaleShots(state: StoryboardState): StoryboardShot[] {
  return allShots(state).filter((s) => s.frame.stale && s.missing_assets.length === 0);
}

export function approvableShots(state: StoryboardState): StoryboardShot[] {
  return allShots(state).filter((s) => s.status === "pending" && approveBlockers(s).length === 0);
}

/**
 * The units "Viết shot cho N unit còn trống" writes: every unit with no shots yet, in sequence
 * order. A unit with shots, approved or not, is left as it is.
 */
export function unitsToWrite(state: StoryboardState): StoryboardUnit[] {
  const empty = new Set(state.empty_units);
  return allUnits(state).filter((u) => empty.has(u.unit_id) && !u.approved);
}

/** The assets without their detail yet, in list order: what the second phase of the asset list writes. */
export function assetsWithoutDetail(state: StoryboardState): StoryboardAsset[] {
  return state.assets.items.filter((a) => !a.has_detail);
}

/** The path of the AI run that writes one asset's detail, as its dialog, its pill and the detail queue know it. */
export function assetDetailRunPath(projectId: string, assetId: string): string {
  return `/v1/projects/${projectId}/storyboard/assets/${assetId}/detail`;
}

/** The open findings "AI sửa" can fix: those on a shot, in the review's order. */
export function aiFixableFindings(state: StoryboardState): VisualPlanFinding[] {
  return state.review.findings.filter((f) => f.state === "open" && f.unit_key.startsWith("SH-"));
}

/** The path of the AI run that fixes a shot from one finding, as its dialog, its pill and the fix queue know it. */
export function findingFixRunPath(projectId: string, findingId: string): string {
  return `/v1/projects/${projectId}/storyboard/findings/${findingId}/ai-fix`;
}

/** Why an asset cannot be drawn or redrawn yet; "" when it can. */
export function drawBlocker(asset: StoryboardAsset, state: StoryboardState, catalog: AssetTypeCatalog | null = null): string {
  if (state.kit.missing) return state.kit.message || "Dự án chưa có kit vẽ";
  if (!asset.has_detail) return "Viết chi tiết cho tài sản này trước khi vẽ";
  if (!state.assets.approved) return "Duyệt danh sách tài sản ở khối 1 trước khi vẽ";
  const type = catalog?.types.find((t) => t.type_id === asset.type);
  if (type?.needs_articulation && asset.articulation.length === 0) {
    return `Loại ${type.type_id} cần khai bộ phận cử động trước khi vẽ`;
  }
  return "";
}

/** Why the asset list cannot be approved yet; "" when it can. */
export function listApproveBlocker(state: StoryboardState): string {
  if (state.assets.items.length === 0) return "Chưa có tài sản nào";
  const missing = assetsWithoutDetail(state);
  if (missing.length > 0) {
    return `Viết chi tiết trước khi duyệt danh sách: ${missing.map((a) => a.asset_id).join(", ")}`;
  }
  return "";
}

/** The assets of the approved list not drawn yet: what "Vẽ tất cả" draws, in list order. */
export function assetsToDraw(state: StoryboardState, catalog: AssetTypeCatalog | null = null): StoryboardAsset[] {
  return state.assets.items.filter((a) => a.status === "planned" && drawBlocker(a, state, catalog) === "");
}

/** Whether every unit has shots and every shot is approved. */
export function shotsDone(state: StoryboardState): boolean {
  return (
    state.shots_total > 0 &&
    state.empty_units.length === 0 &&
    state.shots_approved === state.shots_total
  );
}

/** The assets that are not approved yet. */
export function unapprovedAssets(state: StoryboardState): StoryboardAsset[] {
  return state.assets.items.filter((a) => a.status !== "approved");
}

/** Whether the shots can be written: there are assets and every one is approved, and the kit is there. */
export function assetsReady(state: StoryboardState): boolean {
  return (
    state.assets.items.length > 0 && unapprovedAssets(state).length === 0 && !state.kit.missing
  );
}

/** Why the AI cannot write shots yet; "" when it can. */
export function writeBlocker(state: StoryboardState): string {
  if (state.kit.missing) return state.kit.message || "Dự án chưa có kit vẽ";
  if (state.assets.items.length === 0) return "Lập danh sách tài sản trước khi viết shot";
  const pending = unapprovedAssets(state);
  if (pending.length > 0) {
    return `Duyệt tài sản trước khi viết shot: ${pending.map((a) => a.asset_id).join(", ")}`;
  }
  return "";
}

/** One line of the lock conditions. */
export interface StoryboardCriterion {
  label: string;
  ok: boolean;
  detail: string;
  /** False for a criterion that only warns: the storyboard locks with it unmet. */
  blocking: boolean;
}

/**
 * What the storyboard is checked against before it is locked, read off the
 * screen's state. The AI review criteria only warn; every other one blocks the lock.
 */
export function storyboardCriteria(state: StoryboardState): StoryboardCriterion[] {
  const shots = allShots(state);
  const framesToRedraw = shots.filter((s) => s.frame.stale || !s.frame.drawn || s.frame.error);
  const failing = state.checks.filter((c) => !c.ok && !c.accepted);
  const notApproved = unapprovedAssets(state);
  return [
    {
      label: `Chuỗi hình bước 10 đã chốt (v${state.input.sequence_version})`,
      ok: state.input.outdated.length === 0,
      detail: state.input.outdated.join("; "),
      blocking: true,
    },
    {
      label: "Mọi tài sản đã duyệt",
      ok: state.assets.items.length > 0 && notApproved.length === 0,
      detail:
        state.assets.items.length === 0
          ? "chưa có tài sản"
          : `${notApproved.length} tài sản chưa duyệt`,
      blocking: true,
    },
    {
      label: "Mọi unit có shot",
      ok: state.empty_units.length === 0,
      detail: state.empty_units.join(", "),
      blocking: true,
    },
    {
      label: "Mọi shot đã duyệt",
      ok: state.shots_total > 0 && state.shots_approved === state.shots_total,
      detail: `${state.shots_approved}/${state.shots_total}`,
      blocking: true,
    },
    {
      label: "Mọi khung còn mới",
      ok: framesToRedraw.length === 0,
      detail:
        framesToRedraw.length > 0
          ? `${framesToRedraw.length} khung cần vẽ lại: ${framesToRedraw.map((s) => s.shot_id).join(", ")}`
          : "",
      blocking: true,
    },
    {
      label: "Máy kiểm đạt hoặc đã chấp nhận",
      ok: failing.length === 0,
      detail: failing.length > 0 ? `${failing.length} chưa đạt` : "",
      blocking: true,
    },
    {
      label: "Đã rà soát bằng AI",
      ok: state.review.reviewed,
      detail: `${state.review.rounds} lượt`,
      blocking: false,
    },
    {
      label: "Không còn vấn đề AI chưa xử lý",
      ok: state.review.open_count === 0,
      detail: state.review.open_count > 0 ? `${state.review.open_count} vấn đề` : "",
      blocking: false,
    },
  ];
}

/** Which screen part a finding or a unit key points to. */
export function keyTarget(key: string): "shot" | "unit" | "asset" | "other" {
  if (key.startsWith("SH-")) return "shot";
  if (key.startsWith("VP-")) return "unit";
  if (key.startsWith("AST-")) return "asset";
  return "other";
}

/** Splits a text area into its non-empty trimmed lines. */
export function textLines(text: string): string[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean);
}

/** How many lock blockers the banner lists before "và k điều kiện khác". */
export const BLOCKER_PREVIEW = 3;

/** Compact reason for the bottom bar: the count only, the full list is in the tooltip. */
export function blockersSummary(blockers: readonly string[]): string {
  return `Chưa chốt được: ${blockers.length} điều kiện chưa đạt`;
}

/** The full blocker list, one per line, for a tooltip. */
export function blockersTooltip(blockers: readonly string[]): string {
  return blockers.join("\n");
}

/** The Vietnamese name of each label style. */
export const LABEL_STYLE_LABELS: Record<string, string> = {
  sign: "Biển gắn trên vật",
  print: "Chữ in trên vật",
  callout: "Chú thích có đường chỉ",
};

/** One label as the Creator reads it: «text» → object (style). */
export function labelText(label: { text?: unknown; target?: unknown; style?: unknown }): string {
  const style = typeof label.style === "string" ? label.style : "";
  return `«${String(label.text ?? "")}» → ${String(label.target ?? "")} (${LABEL_STYLE_LABELS[style] ?? style})`;
}

/** The group and type of an asset in one line ("Đạo cụ · device"); "" for an asset with no type. */
export function assetTypeText(asset: StoryboardAsset, catalog: AssetTypeCatalog | null): string {
  if (asset.type === "") return "";
  const group = catalog?.groups.find((g) => g.group_id === asset.group)?.label ?? asset.group;
  return [group, asset.type].filter((x) => x !== "").join(" · ");
}

/** The state a shot shows for an asset it uses: the one it names, or the asset's first state; "" when the asset has none. */
export function shownState(asset: StoryboardAsset | undefined, state: string): string {
  if (asset === undefined || asset.states.length === 0) return "";
  return asset.states.some((s) => s.state_id === state) ? state : asset.states[0].state_id;
}

/** A shot's asset reference as one tag: the asset id, then its state when the shot gives one. */
export function assetRefText(ref: ShotAssetRef, assets: StoryboardAsset[]): string {
  const state = shownState(assets.find((a) => a.asset_id === ref.asset_id), ref.state);
  return state === "" ? ref.asset_id : `${ref.asset_id} · ${state}`;
}

/** The moving parts and states an asset of this type has to declare before it is drawn, or "" when nothing is missing. */
export function typeRequirementText(asset: StoryboardAsset, catalog: AssetTypeCatalog | null): string {
  const type = catalog?.types.find((t) => t.type_id === asset.type);
  if (type === undefined) return "";
  const missing: string[] = [];
  if (type.needs_articulation && asset.articulation.length === 0) missing.push("bộ phận cử động");
  if (type.needs_states && asset.states.length === 0) missing.push("trạng thái");
  return missing.length > 0 ? `Loại ${type.type_id} cần khai ${missing.join(" và ")}` : "";
}

/** The groups whose assets carry fixed text on the drawing. */
export const CONTENT_GROUPS = ["infographic", "interface"];

/** The angles one state of an asset is drawn from: the first state has every angle, another state its own picks, or the first angle when it has none. */
export function stateViewsOf(
  views: StoryboardAssetView[],
  states: StoryboardAssetState[],
  index: number,
): StoryboardAssetView[] {
  if (index === 0) return views;
  const picked = (states[index]?.views ?? []).filter((v) => views.includes(v));
  return picked.length > 0 ? picked : views.slice(0, 1);
}

/** The angle × state cells an asset will draw and the cells it could draw. */
export function gridCount(
  views: StoryboardAssetView[],
  states: StoryboardAssetState[],
): { drawn: number; possible: number } {
  const drawn = states.reduce((n, _, i) => n + stateViewsOf(views, states, i).length, 0);
  return { drawn, possible: views.length * states.length };
}

/** "N ô sẽ vẽ / M ô có thể" for the state grid of an asset; "" for an asset with no states. */
export function gridCountText(asset: Pick<StoryboardAsset, "views" | "states">): string {
  if (asset.states.length === 0) return "";
  const { drawn, possible } = gridCount(asset.views, asset.states);
  return `${drawn} ô sẽ vẽ / ${possible} ô có thể`;
}

/** The names of the description fields the server found missing, in Vietnamese; "" when none. */
export function specMissingText(missing: string[]): string {
  return missing.map((m) => SPEC_MISSING_LABELS[m] ?? m).join(", ");
}

/** "cao bằng 3.5 lần HandBlue", or "không so với tài sản nào" for an asset that is compared with none. */
export function scaleText(asset: Pick<StoryboardAsset, "scale">, assets: StoryboardAsset[]): string {
  if (asset.scale.ref === "") return "không so với tài sản nào";
  const name = assets.find((a) => a.asset_id === asset.scale.ref)?.name ?? asset.scale.ref;
  return `cao bằng ${asset.scale.ratio} lần ${name}`;
}

/** The anchor of an asset as "bottom_center (Đáy giữa)"; "" when none is set. */
export function anchorText(anchor: string): string {
  if (anchor === "") return "";
  const label = (ANCHOR_LABELS as Record<string, string>)[anchor];
  return label ? `${anchor} (${label.split(" · ")[1] ?? label})` : anchor;
}

/** The facing of an asset as its name; "" when none is set. */
export function facingText(facing: string): string {
  return (FACING_LABELS as Record<string, string>)[facing] ?? facing;
}

/** The layers of a backdrop layout, one per line, far to near. */
export function layerLines(layout: BackdropLayout): string[] {
  return layout.layers.map((l) => `${l.layer} · ${LAYER_LABELS[l.layer] ?? l.layer}: ${l.description}`);
}

/** The horizon and the free cells of a backdrop layout in one line. */
export function layoutFootText(layout: BackdropLayout): string {
  const zones = layout.free_zones.length > 0 ? layout.free_zones.map((z) => ZONE_LABELS[z] ?? z).join(", ") : "không có";
  return `Chân trời: ${(HORIZON_LABELS as Record<string, string>)[layout.horizon] ?? layout.horizon} · Vùng trống: ${zones}`;
}

/** An angle of an asset in the order a turnaround sheet shows them. */
export function orderedViews(views: StoryboardAssetView[]): StoryboardAssetView[] {
  return STORYBOARD_ASSET_VIEWS.filter((v) => views.includes(v));
}
