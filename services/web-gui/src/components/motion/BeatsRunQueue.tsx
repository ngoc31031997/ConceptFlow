import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { AiChannel, MotionState } from "../../api/client";
import { beatsToWrite } from "./motionModel";

/** The beat whose AI run dialog the queue has open, the channel, and where it stands in the queue. */
export interface BeatsRunSession {
  beatId: string;
  channel: AiChannel;
  /** Beat ids the queue writes after this one, in beat order. */
  rest: string[];
  /** 1-based place of this beat in the queue, and the queue's length. */
  index: number;
  total: number;
  /** Counts the dialogs the queue opened, so each opens fresh and starts its own run. */
  seq: number;
}

interface BeatsRunQueue {
  session: BeatsRunSession | null;
  /** Opens the first beat still to write on the channel; does nothing when none is left. */
  start: (channel: AiChannel) => void;
  /** The current beat was applied or dropped: opens the next beat, or ends the queue after the last. */
  settled: () => void;
  /** Ends the queue; the beats already applied stay stored. */
  stop: () => void;
}

const BeatsRunQueueContext = createContext<BeatsRunQueue | null>(null);

/**
 * The queue behind "Soạn chuyển động · N beat" of step 13: one AI run per beat with no motion or
 * written from older inputs, in beat order, each previewed in that beat's dialog before it is
 * stored. The next beat opens only once the current run was applied or dropped, so its prompt reads
 * the stored motion of the last shot of the beat before it; closing the dialog ends the queue.
 */
export function BeatsRunQueueProvider({
  state,
  children,
}: {
  state: MotionState;
  children: ReactNode;
}) {
  const [session, setSession] = useState<BeatsRunSession | null>(null);
  const due = session ? state.beats.some((b) => b.beat_id === session.beatId) : true;

  // A beat that left the screen while its dialog was due ends the queue.
  useEffect(() => {
    if (!due) setSession(null);
  }, [due]);

  const value = useMemo<BeatsRunQueue>(
    () => ({
      session,
      start: (channel) => {
        const ids = beatsToWrite(state).map((b) => b.beat_id);
        const [first, ...rest] = ids;
        if (first)
          setSession((s) => ({
            beatId: first,
            channel,
            rest,
            index: 1,
            total: ids.length,
            seq: (s?.seq ?? 0) + 1,
          }));
      },
      settled: () =>
        setSession((s) => {
          if (!s || s.rest.length === 0) return null;
          const [next, ...rest] = s.rest;
          return { ...s, beatId: next, rest, index: s.index + 1, seq: s.seq + 1 };
        }),
      stop: () => setSession(null),
    }),
    [session, state],
  );

  return <BeatsRunQueueContext.Provider value={value}>{children}</BeatsRunQueueContext.Provider>;
}

/** The beats run queue of the step page; null outside its provider. */
export function useBeatsRunQueue(): BeatsRunQueue | null {
  return useContext(BeatsRunQueueContext);
}
