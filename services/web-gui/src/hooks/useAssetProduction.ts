import { useCallback, useEffect, useRef, useState } from "react";
import {
  completeProductionAsset,
  getAssetProduction,
  lockAssetProduction,
  refreshAssetProductionInputs,
  uncompleteProductionAsset,
  unlockAssetProduction,
  type AssetProductionState,
} from "../api/client";
import { visualErrorText } from "./useVisualConcept";

/** What the step 15 screen gets from useAssetProduction. */
export interface AssetProductionControls {
  /** null until the server answers. */
  state: AssetProductionState | null;
  loadError: string | null;
  /** Whether the action under `key` is in flight: `recheck`. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  /** Reads the screen again; the server reads every asset's code at rendering again. */
  reload: () => Promise<void>;
  /** "Kiểm lại code": reload with its own pending flag and error under the key `recheck`. */
  recheck: () => Promise<void>;
  /** Pins the draft to the newest locked inputs, or creates draft v1; a refusal is thrown. */
  refresh: () => Promise<void>;
  /** Marks an asset done at the code version the Creator saw; a refusal is thrown. */
  complete: (assetId: string, version: number, note: string) => Promise<void>;
  /** Takes a "done" mark back; a refusal is thrown. */
  uncomplete: (assetId: string) => Promise<void>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
}

/**
 * Loads and changes step 15 "Sản xuất hình". Every change answers with the whole screen, which
 * replaces what is shown; a load that was started before a change no longer lands over it.
 * Actions that run in a dialog throw the server's refusal so the dialog can show it.
 */
export function useAssetProduction(projectId: string): AssetProductionControls {
  const [state, setState] = useState<AssetProductionState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getAssetProduction(projectId);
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

  /** Shows a screen an action answered with; a load still in flight no longer lands. */
  const land = useCallback((next: AssetProductionState) => {
    seq.current += 1;
    setState(next);
  }, []);

  const recheck = useCallback(async () => {
    const key = "recheck";
    setPending((p) => new Set(p).add(key));
    setErrors((e) => {
      const rest = { ...e };
      delete rest[key];
      return rest;
    });
    const mine = ++seq.current;
    try {
      const next = await getAssetProduction(projectId);
      if (mine !== seq.current) return;
      setState(next);
      setLoadError(null);
    } catch (err) {
      if (mine !== seq.current) return;
      setErrors((e) => ({ ...e, [key]: visualErrorText(err) }));
    } finally {
      setPending((p) => {
        const next = new Set(p);
        next.delete(key);
        return next;
      });
    }
  }, [projectId]);

  return {
    state,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    recheck,
    refresh: async () => land(await refreshAssetProductionInputs(projectId)),
    complete: async (assetId, version, note) =>
      land(await completeProductionAsset(projectId, assetId, version, note)),
    uncomplete: async (assetId) => land(await uncompleteProductionAsset(projectId, assetId)),
    lock: async (note) => land(await lockAssetProduction(projectId, note)),
    unlock: async () => land(await unlockAssetProduction(projectId)),
  };
}
