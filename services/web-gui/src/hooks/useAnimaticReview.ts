import { useCallback, useEffect, useRef, useState } from "react";
import {
  addAnimaticIssue,
  buildAnimatic,
  deleteAnimaticIssue,
  getAnimaticReview,
  lockAnimaticReview,
  readAnimaticVoice,
  refreshAnimaticInputs,
  saveAnimaticSummary,
  setAnimaticDecision,
  setAnimaticModel,
  unlockAnimaticReview,
  updateAnimaticIssue,
  type AnimaticDecision,
  type AnimaticIssueInput,
  type AnimaticIssueUpdate,
  type AnimaticState,
} from "../api/client";
import { visualErrorText } from "./useVisualConcept";

/** How often the screen asks again while a build or the temporary voice is still under way. */
export const ANIMATIC_POLL_MS = 3000;

/**
 * Whether the server is still working for the screen: the newest build is pending or running,
 * or the temporary voice is being read. The screen is asked for again until neither holds.
 */
export function animaticWorkInProgress(state: AnimaticState | null): boolean {
  if (!state) return false;
  const building = state.build?.status === "pending" || state.build?.status === "running";
  const reading = state.inputs.some((i) => i.input === "voiceover_temp" && i.state === "reading");
  return building || reading;
}

/** What the step 14 screen gets from useAnimaticReview. */
export interface AnimaticReviewControls {
  /** null until the server answers. */
  state: AnimaticState | null;
  loadError: string | null;
  /**
   * Whether the action under `key` is in flight: `voice`, `build`, `decision`, `model` or
   * `delete:<issue id>`.
   */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** Pins the draft to the newest locked inputs, or creates draft v1; a refusal is thrown. */
  refresh: () => Promise<void>;
  /** Has the missing lines read with the temporary voice; `force` reads every line again. */
  readVoice: (force: boolean) => Promise<boolean>;
  /** Starts a build of the animatic. */
  build: () => Promise<boolean>;
  setDecision: (decision: AnimaticDecision | null) => Promise<boolean>;
  setModel: (model: string) => Promise<boolean>;
  deleteIssue: (issueId: string) => Promise<boolean>;
  /** Saves the summary; a refusal is thrown so the editor can show it. */
  saveSummary: (summary: string) => Promise<void>;
  /** Adds a Creator issue; a refusal is thrown so the dialog can show it. */
  addIssue: (issue: AnimaticIssueInput) => Promise<void>;
  /** Saves an issue's fields and status; a refusal is thrown so the dialog can show it. */
  updateIssue: (issueId: string, issue: AnimaticIssueUpdate) => Promise<void>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
}

/**
 * Loads and changes step 14 "Animatic & duyệt tiền kỳ". Every change answers with the whole
 * screen, which replaces what is shown. While a build is pending or running, or the temporary
 * voice is being read, the screen is asked for again every ANIMATIC_POLL_MS until that work ends
 * or the screen closes. The AI review runs as an AI run of the page (`reviewAnimatic`).
 */
export function useAnimaticReview(projectId: string): AnimaticReviewControls {
  const [state, setState] = useState<AnimaticState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getAnimaticReview(projectId);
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

  const working = animaticWorkInProgress(state);
  useEffect(() => {
    if (!working) return;
    const timer = setInterval(() => void reload(), ANIMATIC_POLL_MS);
    return () => clearInterval(timer);
  }, [working, reload]);

  /** Shows a screen an action answered with; a load still in flight no longer lands. */
  const land = useCallback((next: AnimaticState) => {
    seq.current += 1;
    setState(next);
  }, []);

  /** An action shown beside its own button: only it is marked pending, its error kept under its key. */
  const item = useCallback(
    async (key: string, call: () => Promise<AnimaticState>): Promise<boolean> => {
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
    refresh: async () => land(await refreshAnimaticInputs(projectId)),
    readVoice: (force) => item("voice", () => readAnimaticVoice(projectId, force)),
    build: () => item("build", () => buildAnimatic(projectId)),
    setDecision: (decision) => item("decision", () => setAnimaticDecision(projectId, decision)),
    setModel: (model) => item("model", () => setAnimaticModel(projectId, model)),
    deleteIssue: (issueId) =>
      item(`delete:${issueId}`, () => deleteAnimaticIssue(projectId, issueId)),
    saveSummary: async (summary) => land(await saveAnimaticSummary(projectId, summary)),
    addIssue: async (issue) => land(await addAnimaticIssue(projectId, issue)),
    updateIssue: async (issueId, issue) =>
      land(await updateAnimaticIssue(projectId, issueId, issue)),
    lock: async (note) => land(await lockAnimaticReview(projectId, note)),
    unlock: async () => land(await unlockAnimaticReview(projectId)),
  };
}
