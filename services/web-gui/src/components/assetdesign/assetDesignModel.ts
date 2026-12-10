import type { AssetProposal, ManifestAsset, ManifestFinding, ManifestState, ProposalsView } from "../../api/client";
import type { StoryboardFocus } from "../../utils/flow";
import type { SectionState } from "../storyboard/StoryboardSection";

/** The name a group of the asset type catalog is shown with; an unknown group shows as it is. */
export const GROUP_LABELS: Record<string, string> = {
  character: "Nhân vật",
  prop: "Đạo cụ",
  scene: "Bối cảnh",
  info: "Đồ hoạ thông tin",
  fx: "Hiệu ứng",
};

/** The group an asset without a type is filed under. */
export const NO_GROUP = "none";

/** The group key of an asset for the filter. */
export function groupOf(a: ManifestAsset): string {
  return a.group || NO_GROUP;
}

/** The label of a group key. */
export function groupLabel(group: string): string {
  if (group === NO_GROUP) return "Chưa có loại";
  return GROUP_LABELS[group] ?? group;
}

/** The states of an asset that no shot uses. */
export function unusedStates(a: ManifestAsset): string[] {
  return a.states.filter((s) => s.used_by_shots.length === 0).map((s) => s.state_id);
}

/** The findings of an asset that are still open (not accepted). */
export function openFindings(a: ManifestAsset): ManifestFinding[] {
  return a.findings.filter((f) => !f.accepted);
}

/** The text of the code counts of an asset: "3/3 bộ phận · 2/2 trạng thái", or null when it was not checked. */
export function codeCounts(a: ManifestAsset): string | null {
  if (!a.code) return null;
  return `${a.code.parts.found}/${a.code.parts.required} bộ phận · ${a.code.states.found}/${a.code.states.required} trạng thái`;
}

/**
 * Where in step 11 a problem of step 12 is fixed, and the label of the button that goes
 * there; `fixes` carries the problem's note so step 11 says what to fix.
 */
export interface Step11Target extends StoryboardFocus {
  label: string;
}

/** The finding checks of visual-service's asset manifest (domain.ManifestCheck*). */
export const CHECK_NO_SPEC = "no_type_or_states";
export const CHECK_REF_MISSING = "ref_missing";
export const CHECK_NOT_APPROVED = "drawing_not_approved";
export const CHECK_CODE = "code_incomplete";
export const CHECK_SHOT_STATE = "shot_state_missing";
export const CHECK_STATE_UNUSED = "state_unused";
export const CHECK_ASSET_UNUSED = "asset_unused";

/** The key a finding's id carries after `<check>:<asset id>:` (a shot, a state, "parent" or a rule ref), or "". */
export function findingKey(f: ManifestFinding): string {
  const prefix = `${f.check}:${f.asset_id}:`;
  return f.id.startsWith(prefix) ? f.id.slice(prefix.length) : "";
}

/**
 * Where each finding is fixed in step 11. An asset's type, parent, visual rules and
 * states are edited in block 1; its drawing is redone and approved in block 2; which
 * shots use the asset, and in which state, is set in block 3. A finding that can be
 * fixed either way gets both places. A code check rendering did not answer (the
 * asset's `code` is null) is not the Creator's to fix in step 11: it has no target and
 * is run again with "Kiểm lại". Each target carries the finding's text as its note.
 */
export function findingTargets(f: ManifestFinding, asset: ManifestAsset | undefined): Step11Target[] {
  return placesOf(f, asset).map((t) => ({ ...t, fixes: [f.text] }));
}

function placesOf(f: ManifestFinding, asset: ManifestAsset | undefined): Step11Target[] {
  const id = f.asset_id;
  const key = findingKey(f);
  switch (f.check) {
    case CHECK_NO_SPEC:
      return [{ block: "list", assetId: id, label: "Sửa loại ở 11.1" }];
    case CHECK_REF_MISSING:
      return [
        { block: "list", assetId: id, label: key === "parent" ? "Sửa tài sản cha ở 11.1" : "Sửa mục quy tắc ở 11.1" },
      ];
    case CHECK_NOT_APPROVED:
      return [{ block: "draw", assetId: id, label: "Vẽ / duyệt ở 11.2" }];
    case CHECK_CODE:
      if (asset && asset.code === null) return [];
      return [{ block: "draw", assetId: id, label: "Vẽ lại ở 11.2" }];
    case CHECK_SHOT_STATE:
      return [
        { block: "list", assetId: id, label: "Thêm trạng thái ở 11.1" },
        key
          ? { block: "shots", assetId: id, shotId: key, label: `Mở shot ${key} ở 11.3` }
          : { block: "shots", assetId: id, label: "Mở shot ở 11.3" },
      ];
    case CHECK_STATE_UNUSED:
      return [
        { block: "shots", assetId: id, label: "Gắn vào shot ở 11.3" },
        { block: "list", assetId: id, label: "Bỏ trạng thái ở 11.1" },
      ];
    case CHECK_ASSET_UNUSED:
      return [
        { block: "shots", assetId: id, label: "Dùng trong shot ở 11.3" },
        { block: "list", assetId: id, label: "Xoá tài sản ở 11.1" },
      ];
    default:
      return [{ block: "list", assetId: id, label: "Mở ở bước 11" }];
  }
}

/** A note shown on a card and where in step 11 it is fixed. */
export interface CardNote {
  text: string;
  targets: Step11Target[];
}

/** The notes shown on a card: untyped asset, open findings and unused states. */
export function cardNotes(a: ManifestAsset): CardNote[] {
  const notes: CardNote[] = [];
  if (!a.type) {
    const fix = "Chưa có loại và trạng thái";
    notes.push({
      text: `${fix}: bổ sung ở bước 11.`,
      targets: [{ block: "list", assetId: a.asset_id, label: "Sửa loại ở 11.1", fixes: [fix] }],
    });
  }
  for (const f of openFindings(a)) notes.push({ text: f.text, targets: findingTargets(f, a) });
  const unused = unusedStates(a);
  if (unused.length > 0) {
    const fix = `Trạng thái không shot nào dùng: ${unused.join(", ")}`;
    notes.push({
      text: `${fix}.`,
      targets: [
        { block: "shots", assetId: a.asset_id, label: "Gắn vào shot ở 11.3", fixes: [fix] },
        { block: "list", assetId: a.asset_id, label: "Bỏ trạng thái ở 11.1", fixes: [fix] },
      ],
    });
  }
  return notes;
}

/**
 * The places a card's notes are fixed in, each place once, in the order the notes name
 * them; a place carries the notes of every problem fixed there, each note once.
 */
export function cardTargets(notes: CardNote[]): Step11Target[] {
  const byPlace = new Map<string, Step11Target>();
  for (const n of notes) {
    for (const t of n.targets) {
      const k = `${t.block}:${t.shotId ?? ""}`;
      const have = byPlace.get(k);
      if (!have) {
        byPlace.set(k, { ...t, fixes: [...(t.fixes ?? [])] });
        continue;
      }
      const fixes = have.fixes ?? [];
      for (const fix of t.fixes ?? []) if (!fixes.includes(fix)) fixes.push(fix);
      have.fixes = fixes;
    }
  }
  return [...byPlace.values()];
}

/** Whether the proposals still wait for the Creator. */
export function pendingProposals(p: ProposalsView | null): AssetProposal[] {
  return (p?.proposals ?? []).filter((x) => x.status === "pending");
}

/** The title of a proposal card. */
export function proposalTitle(p: AssetProposal): string {
  if (p.kind === "asset") return p.name ?? p.proposal_id;
  return `${p.asset_id ?? ""} · thêm trạng thái "${p.state_id ?? ""}"`;
}

/** Where each of the four blocks stands, top to bottom, and the line a locked one shows. */
export interface BlockPlan {
  states: SectionState[];
  notes: (string | undefined)[];
}

/**
 * Works out the four blocks. A block is done once its work is settled; the lock
 * block stays closed until a manifest is built, and then shows what still blocks it.
 */
export function blocksOf(s: ManifestState, proposals: ProposalsView | null): BlockPlan {
  const pending = pendingProposals(proposals).length;
  const fresh = s.built && !s.stale;
  const checksDone = fresh && s.blocking_count === 0 && s.warning_count === 0;
  const proposalsDone = fresh && (proposals?.proposals.length ?? 0) > 0 && pending === 0;
  const lockDone = fresh && s.locked_version > 0 && !s.can_lock && s.blockers.length === 0;
  const done = [fresh && checksDone, checksDone, proposalsDone, lockDone];
  let currentSet = false;
  const states: SectionState[] = done.map((d, i) => {
    if (i === 3 && !s.built) return "locked";
    if (d) return "done";
    if (!currentSet) {
      currentSet = true;
      return "current";
    }
    return "open";
  });
  const notes: (string | undefined)[] = states.map((st, i) =>
    i === 3 && st === "locked" ? "Mở khi manifest đã dựng từ storyboard đã chốt." : undefined,
  );
  return { states, notes };
}

/** An asset as built, without the check results the server attaches to it. */
function builtContent(asset: ManifestAsset): string {
  // JSON.stringify leaves out the keys set to undefined.
  return JSON.stringify({ ...asset, findings: undefined, code: undefined });
}

/** One sentence on what a rebuild changed in the draft and what is still open after it. */
export function rebuildSummary(before: ManifestState | null, after: ManifestState): string {
  const old = new Map((before?.assets ?? []).map((a) => [a.asset_id, builtContent(a)]));
  const added = after.assets.filter((a) => !old.has(a.asset_id)).length;
  const changed = after.assets.filter((a) => old.has(a.asset_id) && old.get(a.asset_id) !== builtContent(a)).length;
  const kept = new Set(after.assets.map((a) => a.asset_id));
  const removed = [...old.keys()].filter((id) => !kept.has(id)).length;
  const diff = [
    added > 0 ? `thêm ${added}` : "",
    changed > 0 ? `đổi ${changed}` : "",
    removed > 0 ? `bớt ${removed}` : "",
  ].filter(Boolean);
  const changes = diff.length > 0 ? `${diff.join(", ")} tài sản` : "không có thay đổi";
  const open =
    after.blocking_count === 0 && after.warning_count === 0
      ? "Không còn lỗi."
      : `Còn ${after.blocking_count} lỗi chặn, ${after.warning_count} cảnh báo.`;
  return `${after.assets.length} tài sản, ${changes}. ${open}`;
}
