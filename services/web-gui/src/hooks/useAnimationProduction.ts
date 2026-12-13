import { useCallback, useEffect, useRef, useState } from "react";
import {
  cancelAnimationRender,
  confirmAnimationShot,
  getAnimationProduction,
  lockAnimationProduction,
  refreshAnimationInputs,
  renderAnimationShot,
  renderAnimationShots,
  saveAnimationTimeline,
  setAnimationModel,
  unlockAnimationProduction,
  type AnimationProductionState,
  type AnimationRenderSkip,
  type AnimationTimelineFields,
} from "../api/client";
import { visualErrorText } from "./useVisualConcept";

/** How often the screen is read again while a shot renders. */
export const RENDER_POLL_MS = 3000;

/** What the step 16 screen gets from useAnimationProduction. */
export interface AnimationProductionControls {
  /** null until the server answers. */
  state: AnimationProductionState | null;
  loadError: string | null;
  /** Why the latest read of a screen that is already shown failed; null when it did not. */
  pollError: string | null;
  /** Whether the action under `key` (`render:<shot>`, `cancel:<shot>`, `confirm:<shot>`, `render-all`, `model`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  /** The shots the last batch render left out. */
  skipped: AnimationRenderSkip[];
  reload: () => Promise<void>;
  renderShot: (shotId: string) => Promise<void>;
  renderShots: (shotIds: string[]) => Promise<void>;
  /** Drops the shot's render `buildNo` that has no outcome yet. */
  cancelRender: (shotId: string, buildNo: number) => Promise<void>;
  confirmShot: (shotId: string) => Promise<void>;
  setModel: (model: string) => Promise<void>;
  /** Pins the inputs, saves, locks or unlocks; a refusal is thrown so the dialog can show it. */
  refresh: () => Promise<void>;
  saveTimeline: (shotId: string, fields: AnimationTimelineFields) => Promise<void>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
}

/**
 * Loads and changes step 16 "Sản xuất animation". Every change answers with the whole screen,
 * which replaces what is shown; while a shot renders the screen is read again until it settles.
 */
export function useAnimationProduction(projectId: string): AnimationProductionControls {
  const [state, setState] = useState<AnimationProductionState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pollError, setPollError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  const [skipped, setSkipped] = useState<AnimationRenderSkip[]>([]);
  // Only the newest answer may land: an older read must not overwrite a newer one.
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getAnimationProduction(projectId);
      if (mine !== seq.current) return;
      setState(next);
      setLoadError(null);
      setPollError(null);
    } catch (err) {
      if (mine !== seq.current) return;
      setLoadError(visualErrorText(err));
      setPollError(visualErrorText(err));
    }
  }, [projectId]);

  useEffect(() => {
    setState(null);
    setSkipped([]);
    void reload();
  }, [reload]);

  const rendering = state?.status === "draft" && state.shots.some((s) => s.status === "rendering");
  useEffect(() => {
    if (!rendering) return;
    const timer = window.setInterval(() => void reload(), RENDER_POLL_MS);
    return () => window.clearInterval(timer);
  }, [rendering, reload]);

  const land = useCallback((next: AnimationProductionState) => {
    seq.current += 1;
    setState(next);
  }, []);

  /**
   * An action shown beside its own button: only it is marked pending and its error is kept under
   * its key. A refused render has still changed the server (the build is recorded as failed), so
   * the screen is read again after a refusal.
   */
  const item = useCallback(
    async (key: string, call: () => Promise<AnimationProductionState>) => {
      setPending((p) => new Set(p).add(key));
      setErrors((e) => {
        const rest = { ...e };
        delete rest[key];
        return rest;
      });
      try {
        land(await call());
      } catch (err) {
        setErrors((e) => ({ ...e, [key]: visualErrorText(err) }));
        await reload();
      } finally {
        setPending((p) => {
          const next = new Set(p);
          next.delete(key);
          return next;
        });
      }
    },
    [land, reload],
  );

  return {
    state,
    loadError,
    pollError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    skipped,
    reload,
    renderShot: (shotId) => item(`render:${shotId}`, () => renderAnimationShot(projectId, shotId)),
    renderShots: (shotIds) => {
      setSkipped([]);
      return item("render-all", async () => {
        const next = await renderAnimationShots(projectId, shotIds);
        setSkipped(next.skipped);
        return next;
      });
    },
    cancelRender: (shotId, buildNo) =>
      item(`cancel:${shotId}`, () => cancelAnimationRender(projectId, buildNo)),
    confirmShot: (shotId) =>
      item(`confirm:${shotId}`, () => confirmAnimationShot(projectId, shotId)),
    setModel: (model) => item("model", () => setAnimationModel(projectId, model)),
    refresh: async () => land(await refreshAnimationInputs(projectId)),
    saveTimeline: async (shotId, fields) =>
      land(await saveAnimationTimeline(projectId, shotId, fields)),
    lock: async (note) => land(await lockAnimationProduction(projectId, note)),
    unlock: async () => land(await unlockAnimationProduction(projectId)),
  };
}
