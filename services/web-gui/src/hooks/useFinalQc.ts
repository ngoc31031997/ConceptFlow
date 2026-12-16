import { useCallback, useEffect, useRef, useState } from "react";
import {
  acceptFinalQcIssue,
  acceptFinalQcItem,
  addFinalQcIssue,
  cancelFinalQcMeasure,
  deleteFinalQcIssue,
  editFinalQcIssue,
  getFinalQc,
  lockFinalQc,
  measureFinalQc,
  refreshFinalQcInputs,
  setFinalQcItem,
  setFinalQcModel,
  unacceptFinalQcItem,
  unlockFinalQc,
  type FinalQcDecisionGate,
  type FinalQcGroup,
  type FinalQcIssueFields,
  type FinalQcState,
} from "../api/client";
import { busy } from "../components/finalqc/finalQcModel";
import { visualErrorText } from "./useVisualConcept";

/** How often the screen is read again while a measurement or the AI is under way. */
export const FINAL_QC_POLL_MS = 3000;

/** What the step 20 screen gets from useFinalQc. */
export interface FinalQcControls {
  /** null until the server answers. */
  state: FinalQcState | null;
  loadError: string | null;
  /** Whether the action under `key` (`refresh`, `measure`, `model`, `tick:<item>`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** Creates the first draft, or pins the newest inputs. */
  start: () => Promise<void>;
  measure: () => Promise<void>;
  cancelMeasure: (measureNo: number) => Promise<void>;
  setModel: (model: string) => Promise<void>;
  /** Ticks an `ai` or `creator` item; its note is kept. A refusal is kept under `tick:<item>`. */
  tick: (itemId: string, result: "pending" | "pass") => Promise<void>;
  /** The changes below answer a dialog: a refusal is thrown so the dialog can show it. */
  refresh: () => Promise<void>;
  failItem: (itemId: string, note: string, issue: FinalQcIssueFields) => Promise<void>;
  addIssue: (fields: FinalQcIssueFields & { group: FinalQcGroup; item_id?: string }) => Promise<void>;
  editIssue: (
    issueId: string,
    fields: Partial<FinalQcIssueFields> & { status?: "open" | "resolved" },
  ) => Promise<void>;
  /** Accepts an open issue in one click. A refusal is kept under `issue:<issue>`. */
  acceptIssue: (issueId: string) => Promise<void>;
  /** Accepts a failing machine item in one click. A refusal is kept under `tick:<item>`. */
  acceptItem: (itemId: string) => Promise<void>;
  /** Takes back the acceptance of a machine item. A refusal is kept under `tick:<item>`. */
  unacceptItem: (itemId: string) => Promise<void>;
  deleteIssue: (issueId: string) => Promise<void>;
  lock: (gate: FinalQcDecisionGate, note: string) => Promise<void>;
  unlock: () => Promise<void>;
}

/**
 * Loads and changes step 20 "QC cuối". Every change answers with the whole screen, which replaces
 * what is shown. A write carries the draft's revision, and a refused one reads the screen again,
 * so a draft written elsewhere is picked up. While a measurement or the AI review is under way the
 * screen is read again on a timer.
 */
export function useFinalQc(projectId: string): FinalQcControls {
  const [state, setState] = useState<FinalQcState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  // Only the newest answer may land: an older read must not overwrite a newer one.
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getFinalQc(projectId);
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

  const working = state !== null && busy(state);
  useEffect(() => {
    if (!working) return;
    const timer = setInterval(() => void reload(), FINAL_QC_POLL_MS);
    return () => clearInterval(timer);
  }, [working, reload]);

  /** Applies a change; the screen is read again when it is refused. */
  async function change(call: () => Promise<FinalQcState>) {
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
  async function item(key: string, call: () => Promise<FinalQcState>) {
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

  const revision = state?.revision ?? 0;
  const noteOf = (itemId: string): string => {
    const groups = state?.document?.checklist;
    const all = groups ? Object.values(groups).flatMap((g) => g ?? []) : [];
    return all.find((i) => i.item_id === itemId)?.note ?? "";
  };

  return {
    state,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    start: () => item("refresh", () => refreshFinalQcInputs(projectId)),
    measure: () => item("measure", () => measureFinalQc(projectId)),
    cancelMeasure: (measureNo) => item("measure", () => cancelFinalQcMeasure(projectId, measureNo)),
    setModel: (model) => item("model", () => setFinalQcModel(projectId, model)),
    tick: (itemId, result) =>
      item(`tick:${itemId}`, () => setFinalQcItem(projectId, itemId, result, noteOf(itemId), revision)),
    refresh: () => change(() => refreshFinalQcInputs(projectId)),
    failItem: (itemId, note, issue) => change(() => setFinalQcItem(projectId, itemId, "fail", note, revision, issue)),
    addIssue: (fields) => change(() => addFinalQcIssue(projectId, fields, revision)),
    editIssue: (id, fields) => change(() => editFinalQcIssue(projectId, id, fields, revision)),
    acceptIssue: (id) => item(`issue:${id}`, () => acceptFinalQcIssue(projectId, id, revision)),
    acceptItem: (itemId) => item(`tick:${itemId}`, () => acceptFinalQcItem(projectId, itemId, revision)),
    unacceptItem: (itemId) => item(`tick:${itemId}`, () => unacceptFinalQcItem(projectId, itemId, revision)),
    deleteIssue: (id) => change(() => deleteFinalQcIssue(projectId, id, revision)),
    lock: (gate, note) => change(() => lockFinalQc(projectId, gate, note)),
    unlock: () => change(() => unlockFinalQc(projectId)),
  };
}
