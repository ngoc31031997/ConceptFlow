import { useCallback, useEffect, useRef, useState } from "react";
import {
  buildPictureLock,
  cancelPictureLock,
  getEditManifest,
  lockEditManifest,
  readEditNarration,
  refreshEditInputs,
  resetEditTransition,
  setEditApproval,
  setEditTransition,
  unlockEditManifest,
  type EditManifestState,
  type EditTransitionType,
} from "../api/client";
import { buildRunning } from "../components/editmanifest/editModel";
import { visualErrorText } from "./useVisualConcept";

/** How often the screen is read again while a build or the narration is under way. */
export const EDIT_POLL_MS = 3000;

/** What the step 18 screen gets from useEditManifest. */
export interface EditManifestControls {
  /** null until the server answers. */
  state: EditManifestState | null;
  loadError: string | null;
  /** Whether the action under `key` (`transition:<shot>`, `refresh`, `narration`, `approval`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** Creates the first draft from the inputs. */
  start: () => Promise<void>;
  setTransition: (shotId: string, type: EditTransitionType, seconds: number) => Promise<void>;
  resetTransition: (shotId: string) => Promise<void>;
  readNarration: () => Promise<void>;
  approve: (buildNo: number | null) => Promise<void>;
  /** The changes below answer a dialog: a refusal is thrown so the dialog can show it. */
  refresh: (keepTransitions: boolean) => Promise<void>;
  build: (note: string) => Promise<void>;
  cancel: (buildNo: number) => Promise<void>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
}

/**
 * Loads and changes step 18 "Dựng & compositing". Every change answers with the whole screen, which
 * replaces what is shown, and a refused one reads the screen again. While a build is pending or
 * running, or lines are being read, the screen is read again on a timer.
 */
export function useEditManifest(projectId: string): EditManifestControls {
  const [state, setState] = useState<EditManifestState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  // Only the newest answer may land: an older read must not overwrite a newer one.
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getEditManifest(projectId);
      if (mine !== seq.current) return;
      setState(next);
      setLoadError(null);
    } catch (err) {
      if (mine === seq.current) setLoadError(visualErrorText(err));
    }
  }, [projectId]);

  useEffect(() => {
    setState(null);
    void reload();
  }, [reload]);

  const working = state !== null && (buildRunning(state) || state.narration_state.state === "reading");
  useEffect(() => {
    if (!working) return;
    const timer = setInterval(() => void reload(), EDIT_POLL_MS);
    return () => clearInterval(timer);
  }, [working, reload]);

  /** Applies a change; the screen is read again when it is refused. */
  async function change(call: () => Promise<EditManifestState>) {
    try {
      const next = await call();
      seq.current += 1;
      setState(next);
    } catch (err) {
      await reload();
      throw err;
    }
  }

  /** A change made by a control on the screen; its refusal is kept under `key`. */
  async function item(key: string, call: () => Promise<EditManifestState>) {
    setPending((p) => new Set(p).add(key));
    setErrors((e) => {
      const rest = { ...e };
      delete rest[key];
      return rest;
    });
    try {
      await change(call);
    } catch (err) {
      setErrors((e) => ({ ...e, [key]: visualErrorText(err) }));
    } finally {
      setPending((p) => {
        const next = new Set(p);
        next.delete(key);
        return next;
      });
    }
  }

  const revisionOf = (shotId: string) => state?.clips.find((c) => c.shot_id === shotId)?.revision ?? 0;

  return {
    state,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    start: () => item("refresh", () => refreshEditInputs(projectId, true)),
    setTransition: (shotId, type, seconds) =>
      item(`transition:${shotId}`, () => setEditTransition(projectId, shotId, type, seconds, revisionOf(shotId))),
    resetTransition: (shotId) =>
      item(`transition:${shotId}`, () => resetEditTransition(projectId, shotId, revisionOf(shotId))),
    readNarration: () => item("narration", () => readEditNarration(projectId)),
    approve: (buildNo) => item("approval", () => setEditApproval(projectId, buildNo)),
    refresh: (keep) => change(() => refreshEditInputs(projectId, keep)),
    build: (note) => change(() => buildPictureLock(projectId, note)),
    cancel: (buildNo) => change(() => cancelPictureLock(projectId, buildNo)),
    lock: (note) => change(() => lockEditManifest(projectId, note)),
    unlock: () => change(() => unlockEditManifest(projectId)),
  };
}
