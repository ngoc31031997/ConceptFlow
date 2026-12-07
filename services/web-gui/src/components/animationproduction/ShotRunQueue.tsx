import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { AiChannel } from "../../api/client";

/** The shot whose AI run dialog the queue has open, the channel, and where it stands in the queue. */
export interface ShotRunSession {
  shotId: string;
  channel: AiChannel;
  /** Shot ids the queue fills after this one, in shot order. */
  rest: string[];
  /** 1-based place of this shot in the queue, and the queue's length. */
  index: number;
  total: number;
  /** Counts the dialogs the queue opened, so each opens fresh and starts its own run. */
  seq: number;
}

interface ShotRunQueue {
  session: ShotRunSession | null;
  /** Opens the first of the shots on the channel; does nothing for an empty list. */
  start: (shotIds: string[], channel: AiChannel) => void;
  /** The current shot was applied or dropped: opens the next one, or ends the queue after the last. */
  settled: () => void;
  /** Ends the queue; the shots already applied stay stored. */
  stop: () => void;
}

const ShotRunQueueContext = createContext<ShotRunQueue | null>(null);

/**
 * The queue behind the per-shot AI button of steps 16 and 17: one AI run per shot, in shot order, each previewed
 * before it is stored. The next shot opens only once the current run was applied or dropped, so its
 * prompt reads the stored parameters of the shot before it; closing the dialog ends the queue.
 */
export function ShotRunQueueProvider({
  state,
  children,
}: {
  /** The screen the queue runs over; a queued shot that leaves it ends the queue. */
  state: { shots: readonly { shot_id: string }[] };
  children: ReactNode;
}) {
  const [session, setSession] = useState<ShotRunSession | null>(null);
  const due = session ? state.shots.some((s) => s.shot_id === session.shotId) : true;

  // A shot that left the screen while its dialog was due ends the queue.
  useEffect(() => {
    if (!due) setSession(null);
  }, [due]);

  const value = useMemo<ShotRunQueue>(
    () => ({
      session,
      start: (shotIds, channel) => {
        const [first, ...rest] = shotIds;
        if (first)
          setSession((s) => ({
            shotId: first,
            channel,
            rest,
            index: 1,
            total: shotIds.length,
            seq: (s?.seq ?? 0) + 1,
          }));
      },
      settled: () =>
        setSession((s) => {
          if (!s || s.rest.length === 0) return null;
          const [next, ...rest] = s.rest;
          return { ...s, shotId: next, rest, index: s.index + 1, seq: s.seq + 1 };
        }),
      stop: () => setSession(null),
    }),
    [session],
  );

  return <ShotRunQueueContext.Provider value={value}>{children}</ShotRunQueueContext.Provider>;
}

/** The shot run queue of the step page. */
export function useShotRunQueue(): ShotRunQueue {
  const queue = useContext(ShotRunQueueContext);
  if (!queue) throw new Error("useShotRunQueue needs a ShotRunQueueProvider");
  return queue;
}
