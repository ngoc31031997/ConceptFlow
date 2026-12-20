import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { AiChannel, StoryboardState } from "../../api/client";
import { aiFixableFindings, allUnits, assetsWithoutDetail, unitsToWrite } from "./storyboardModel";

/** The item whose AI run dialog a queue has open, the channel it runs on, and the items still to run after it. */
export interface RunQueueSession {
  itemId: string;
  channel: AiChannel;
  /** Item ids the queue runs after this one, in list order. */
  rest: string[];
  /** How many items the queue started with, so the card can say "3/33". */
  total: number;
  /** Counts the dialogs the queue opened, so each opens fresh and starts its own run. */
  seq: number;
}

/** A queue of AI runs over the items of one list of step 11, one run at a time. */
export interface RunQueue {
  session: RunQueueSession | null;
  /** Opens the first item still to run on the channel; does nothing when none is left. */
  start: (channel: AiChannel) => void;
  /** The current item was applied or dropped: opens the next item still to run, or ends the queue after the last. */
  settled: () => void;
  /** Ends the queue; the items already applied stay stored. */
  stop: () => void;
}

type PickIds = (state: StoryboardState) => string[];

/**
 * One AI run per item still to run, in list order, each previewed in that item's own dialog before it
 * is stored. The next item opens only once the current run was applied or dropped, so its prompt reads
 * what the items before it stored; an item that no longer needs a run when its turn comes is skipped,
 * and an item that left the list while its dialog was due ends the queue.
 */
function useRunQueue(state: StoryboardState, toRun: PickIds, listed: PickIds): RunQueue {
  const [session, setSession] = useState<RunQueueSession | null>(null);
  const due = session ? listed(state).includes(session.itemId) : true;

  useEffect(() => {
    if (!due) setSession(null);
  }, [due]);

  return useMemo<RunQueue>(
    () => ({
      session,
      start: (channel) => {
        const [first, ...rest] = toRun(state);
        if (first)
          setSession((s) => ({
            itemId: first,
            channel,
            rest,
            total: rest.length + 1,
            seq: (s?.seq ?? 0) + 1,
          }));
      },
      settled: () =>
        setSession((s) => {
          if (!s) return null;
          const still = new Set(toRun(state));
          const [next, ...rest] = s.rest.filter((id) => still.has(id));
          if (!next) return null;
          return { ...s, itemId: next, rest, seq: s.seq + 1 };
        }),
      stop: () => setSession(null),
    }),
    [session, state, toRun],
  );
}

const unitIdsToWrite: PickIds = (state) => unitsToWrite(state).map((u) => u.unit_id);
const unitIds: PickIds = (state) => allUnits(state).map((u) => u.unit_id);
const assetIdsWithoutDetail: PickIds = (state) => assetsWithoutDetail(state).map((a) => a.asset_id);
const assetIds: PickIds = (state) => state.assets.items.map((a) => a.asset_id);
const findingIdsToFix: PickIds = (state) => aiFixableFindings(state).map((f) => f.id);
const findingIds: PickIds = (state) => state.review.findings.map((f) => f.id);

const ShotsRunQueueContext = createContext<RunQueue | null>(null);
const AssetDetailRunQueueContext = createContext<RunQueue | null>(null);

/**
 * The queue behind "Viết shot cho N unit còn trống" of step 11: one AI run per empty unit, in sequence
 * order, each reading the stored shots of the unit before it; closing a unit's dialog ends the queue.
 */
export function ShotsRunQueueProvider({
  state,
  children,
}: {
  state: StoryboardState;
  children: ReactNode;
}) {
  const queue = useRunQueue(state, unitIdsToWrite, unitIds);
  return <ShotsRunQueueContext.Provider value={queue}>{children}</ShotsRunQueueContext.Provider>;
}

/** The shots run queue of the step page; null outside its provider. */
export function useShotsRunQueue(): RunQueue | null {
  return useContext(ShotsRunQueueContext);
}

/**
 * The queue behind "Viết chi tiết cho N tài sản" of step 11: one AI run per asset without detail, in
 * list order, each reading the details stored before it; closing an asset's dialog ends the queue.
 */
export function AssetDetailRunQueueProvider({
  state,
  children,
}: {
  state: StoryboardState;
  children: ReactNode;
}) {
  const queue = useRunQueue(state, assetIdsWithoutDetail, assetIds);
  return (
    <AssetDetailRunQueueContext.Provider value={queue}>
      {children}
    </AssetDetailRunQueueContext.Provider>
  );
}

/** The asset detail run queue of the asset list; null outside its provider. */
export function useAssetDetailRunQueue(): RunQueue | null {
  return useContext(AssetDetailRunQueueContext);
}

/**
 * The queue behind "AI sửa tất cả" of the review: one "AI sửa" run per open shot finding, in the
 * review's order, each reading the shot as the fixes before it stored it; a finding closed before its
 * turn is skipped, and closing a finding's dialog ends the queue. Only the review tab runs it, so it
 * needs no provider.
 */
export function useFindingFixRunQueue(state: StoryboardState): RunQueue {
  return useRunQueue(state, findingIdsToFix, findingIds);
}
