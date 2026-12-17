import { useCallback, useEffect, useRef, useState } from "react";
import {
  ApiError,
  GENERIC_CONNECTION_ERROR,
  acceptFinding,
  addFindingToHandoff,
  addGlossaryTerm,
  addReviewNote,
  applyFinding,
  approveUnit,
  confirmHandoff,
  editUnit,
  generateHandoff,
  getScriptLock,
  handoffBeatUnit,
  isRequestCancelled,
  lockScript,
  unapproveUnit,
  type OperationCall,
  type ScriptLockState,
} from "../api/client";
import { useOperationRun, type OperationRun } from "./useOperationRun";

/** The operation kinds the server records for the AI runs of the lock step. */
const LOCK_RUN_KINDS = ["script_review", "handoff_beat"];

/** What the AI is doing, for the card that follows the run. */
export type LockRunning = "review" | "handoff" | { beat: string } | null;

export interface ScriptLockControls {
  /** null until the server answers. */
  state: ScriptLockState | null;
  loadError: string | null;
  running: LockRunning;
  run: OperationRun;
  /** An action other than an AI run is in flight. */
  busy: boolean;
  actionError: string | null;
  generate: (beat: string) => Promise<boolean>;
  /** Saves a hand edit of sections of a beat's note; throws so the dialog can show why it failed. */
  edit: (beat: string, fields: Record<string, string>) => Promise<void>;
  approve: (beat: string) => Promise<boolean>;
  unapprove: (beat: string) => Promise<boolean>;
  /** Keeps a stale note as it is and approves it. */
  confirm: (beat: string) => Promise<boolean>;
  approveAll: () => Promise<boolean>;
  /**
   * Replaces the line a finding is about with its suggestion. The beat's
   * dialogue then waits for review again at the script step, which closes this
   * step until it is approved; `appliedLine` keeps the line for the notice.
   */
  applyFix: (findingId: string, line: string) => Promise<boolean>;
  /** The line the last applied suggestion replaced, until the Creator closes its notice; null when there is none. */
  appliedLine: string | null;
  clearApplied: () => void;
  toHandoff: (findingId: string) => Promise<boolean>;
  accept: (findingId: string, why: string) => Promise<boolean>;
  addNote: (text: string) => Promise<boolean>;
  addTerm: (term: { term: string; say: string; draw: string; avoid: string }) => Promise<void>;
  lock: (note: string) => Promise<boolean>;
  reload: () => void;
}

function messageOf(err: unknown): string {
  return err instanceof ApiError && err.message ? err.message : GENERIC_CONNECTION_ERROR;
}

/**
 * Loads and changes the lock step; nothing loads until `enabled`. Every change
 * is followed by a reload of the whole state, since one change (a note, a
 * decision, a line) moves the conditions and the draft.
 */
export function useScriptLock(projectId: string, enabled: boolean): ScriptLockControls {
  const [state, setState] = useState<ScriptLockState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [running, setRunning] = useState<LockRunning>(null);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [appliedLine, setAppliedLine] = useState<string | null>(null);
  // Only the newest load may land: an older answer must not overwrite a newer one.
  const loadSeq = useRef(0);

  const load = useCallback(async () => {
    if (!projectId) return;
    const seq = ++loadSeq.current;
    try {
      const next = await getScriptLock(projectId);
      if (seq !== loadSeq.current) return;
      setState(next);
      setLoadError(null);
    } catch (err) {
      if (seq !== loadSeq.current) return;
      setLoadError(messageOf(err));
    }
  }, [projectId]);

  const run = useOperationRun({ projectId: enabled ? projectId : undefined, kinds: LOCK_RUN_KINDS, onSettled: () => void load() });

  useEffect(() => {
    setState(null);
    setLoadError(null);
    setActionError(null);
    setAppliedLine(null);
    if (enabled) void load();
  }, [enabled, load]);

  const act = useCallback(
    async (change: () => Promise<unknown>): Promise<boolean> => {
      setBusy(true);
      setActionError(null);
      try {
        await change();
        await load();
        return true;
      } catch (err) {
        setActionError(messageOf(err));
        await load();
        return false;
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  const runAI = useCallback(
    async (what: Exclude<LockRunning, null>, call: (operation: OperationCall) => Promise<unknown>) => {
      setRunning(what);
      setActionError(null);
      try {
        await call(run.begin());
        run.end();
        await load();
        return true;
      } catch (err) {
        if (isRequestCancelled(err)) return false;
        setActionError(messageOf(err));
        await load();
        return false;
      } finally {
        setRunning(null);
      }
    },
    [run, load],
  );

  return {
    state,
    loadError,
    running: running ?? (run.resumed ? "review" : null),
    run,
    busy,
    actionError,
    generate: (beat) => runAI(beat ? { beat } : "handoff", (op) => generateHandoff(projectId, beat, op)),
    edit: async (beat, fields) => {
      setActionError(null);
      try {
        await editUnit(projectId, handoffBeatUnit(beat), fields);
      } catch (err) {
        throw new Error(messageOf(err));
      }
      await load();
    },
    approve: (beat) => act(() => approveUnit(projectId, handoffBeatUnit(beat))),
    unapprove: (beat) => act(() => unapproveUnit(projectId, handoffBeatUnit(beat))),
    confirm: (beat) => act(() => confirmHandoff(projectId, beat)),
    approveAll: () =>
      act(async () => {
        for (const beat of state?.beats ?? []) {
          if (!beat.written) continue;
          if (beat.stale) await confirmHandoff(projectId, beat.key);
          else if (beat.status === "pending") await approveUnit(projectId, handoffBeatUnit(beat.key));
        }
      }),
    applyFix: async (id, line) => {
      const ok = await act(() => applyFinding(projectId, id));
      if (ok) setAppliedLine(line);
      return ok;
    },
    appliedLine,
    clearApplied: () => setAppliedLine(null),
    toHandoff: (id) => act(() => addFindingToHandoff(projectId, id)),
    accept: (id, why) => act(() => acceptFinding(projectId, id, why)),
    addNote: (text) => act(() => addReviewNote(projectId, text)),
    addTerm: async (term) => {
      try {
        await addGlossaryTerm(projectId, term);
      } catch (err) {
        throw new Error(messageOf(err));
      }
      await load();
    },
    lock: (note) => act(() => lockScript(projectId, note)),
    reload: () => void load(),
  };
}
