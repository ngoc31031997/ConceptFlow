import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { AiChannel, StoryboardState } from "../../api/client";
import { allUnits, unitsToWrite } from "./storyboardModel";

/** The unit whose AI run dialog the queue has open, the channel it runs on, and the units still to write after it. */
export interface ShotsRunSession {
  unitId: string;
  channel: AiChannel;
  /** Unit ids the queue writes after this one, in sequence order. */
  rest: string[];
  /** Counts the dialogs the queue opened, so each opens fresh and starts its own run. */
  seq: number;
}

interface ShotsRunQueue {
  session: ShotsRunSession | null;
  /** Opens the first unit still to write on the channel; does nothing when none is left. */
  start: (channel: AiChannel) => void;
  /** The current unit was applied or dropped: opens the next unit, or ends the queue after the last. */
  settled: () => void;
  /** Ends the queue; the unit already applied stay stored. */
  stop: () => void;
}

const ShotsRunQueueContext = createContext<ShotsRunQueue | null>(null);

/**
 * The queue behind "Viết shot cho N unit còn trống" of step 11: one AI run per empty unit, in
 * sequence order, each previewed in that unit's own dialog before it is stored. The next unit
 * opens only once the current run was applied or dropped, so its prompt reads the stored shots
 * of the unit before it; closing the dialog ends the queue.
 */
export function ShotsRunQueueProvider({ state, children }: { state: StoryboardState; children: ReactNode }) {
  const [session, setSession] = useState<ShotsRunSession | null>(null);
  const due = session ? allUnits(state).some((u) => u.unit_id === session.unitId) : true;

  // A unit that left the list while its dialog was due ends the queue.
  useEffect(() => {
    if (!due) setSession(null);
  }, [due]);

  const value = useMemo<ShotsRunQueue>(
    () => ({
      session,
      start: (channel) => {
        const [first, ...rest] = unitsToWrite(state).map((u) => u.unit_id);
        if (first) setSession((s) => ({ unitId: first, channel, rest, seq: (s?.seq ?? 0) + 1 }));
      },
      settled: () =>
        setSession((s) => {
          if (!s || s.rest.length === 0) return null;
          const [next, ...rest] = s.rest;
          return { unitId: next, channel: s.channel, rest, seq: s.seq + 1 };
        }),
      stop: () => setSession(null),
    }),
    [session, state],
  );

  return <ShotsRunQueueContext.Provider value={value}>{children}</ShotsRunQueueContext.Provider>;
}

/** The shots run queue of the step page; null outside its provider. */
export function useShotsRunQueue(): ShotsRunQueue | null {
  return useContext(ShotsRunQueueContext);
}
