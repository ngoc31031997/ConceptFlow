import type { AssetProposal, ManifestAsset, ManifestFinding, ManifestState, ProposalsView } from "../../api/client";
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

/** The notes shown on a card: untyped asset, open findings and unused states. */
export function cardNotes(a: ManifestAsset): string[] {
  const notes: string[] = [];
  if (!a.type) notes.push("Chưa có loại và trạng thái: bổ sung ở bước 11.");
  for (const f of openFindings(a)) notes.push(f.text);
  const unused = unusedStates(a);
  if (unused.length > 0) notes.push(`Trạng thái không shot nào dùng: ${unused.join(", ")}.`);
  return notes;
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
