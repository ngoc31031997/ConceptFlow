import { useCallback, useEffect, useRef, useState } from "react";
import {
  confirmMotionBeat,
  getMotionSpec,
  lockMotionSpec,
  refreshMotionInputs,
  saveMotionShot,
  setMotionModel,
  unlockMotionSpec,
  type MotionShotFields,
  type MotionState,
} from "../api/client";
import { visualErrorText } from "./useVisualConcept";

/** What the step 13 screen gets from useMotionSpec. */
export interface MotionSpecControls {
  /** null until the server answers. */
  state: MotionState | null;
  loadError: string | null;
  /** Whether the action under `key` (`refresh`, `confirm:<beat>`, `model`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** Moves the draft to the newest locked inputs, or creates draft v1. */
  refresh: () => Promise<void>;
  confirmBeat: (beatId: string) => Promise<boolean>;
  setModel: (model: string) => Promise<boolean>;
  /** Saves a shot, locks or unlocks; a refusal is thrown so the dialog can show it. */
  saveShot: (shotId: string, fields: MotionShotFields) => Promise<void>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
}

/**
 * Loads and changes step 13 "Thiết kế chuyển động". Every change answers with the
 * whole screen, which replaces what is shown.
 */
export function useMotionSpec(projectId: string): MotionSpecControls {
  const [state, setState] = useState<MotionState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getMotionSpec(projectId);
      if (mine !== seq.current) return;
      setState(next);
      setLoadError(null);
    } catch (err) {
      if (mine !== seq.current) return;
      setLoadError(visualErrorText(err));
    }
  }, [projectId]);

  useEffect(() => {
    setState(null);
    void reload();
  }, [reload]);

  const land = useCallback((next: MotionState) => {
    seq.current += 1;
    setState(next);
  }, []);

  /** An action shown beside its own button: only it is marked pending, its error kept under its key. */
  const item = useCallback(
    async (key: string, call: () => Promise<MotionState>): Promise<boolean> => {
      setPending((p) => new Set(p).add(key));
      setErrors((e) => {
        const rest = { ...e };
        delete rest[key];
        return rest;
      });
      try {
        land(await call());
        return true;
      } catch (err) {
        setErrors((e) => ({ ...e, [key]: visualErrorText(err) }));
        return false;
      } finally {
        setPending((p) => {
          const next = new Set(p);
          next.delete(key);
          return next;
        });
      }
    },
    [land],
  );

  return {
    state,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    refresh: async () => land(await refreshMotionInputs(projectId)),
    confirmBeat: (beatId) => item(`confirm:${beatId}`, () => confirmMotionBeat(projectId, beatId)),
    setModel: (model) => item("model", () => setMotionModel(projectId, model)),
    saveShot: async (shotId, fields) => land(await saveMotionShot(projectId, shotId, fields)),
    lock: async (note) => land(await lockMotionSpec(projectId, note)),
    unlock: async () => land(await unlockMotionSpec(projectId)),
  };
}
