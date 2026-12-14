import { useCallback, useEffect, useRef, useState } from "react";
import {
  addShotIssue,
  closeShotIssue,
  deleteShotIssue,
  editShotIssue,
  getShotReview,
  lockShotReview,
  measureShot,
  refreshShotReviewInputs,
  reopenShotIssue,
  requestShotFix,
  setShotDecision,
  setShotReviewModel,
  unlockShotReview,
  type ShotDecision,
  type ShotIssueFields,
  type ShotReviewFixResult,
  type ShotReviewState,
} from "../api/client";
import { visualErrorText } from "./useVisualConcept";

/** What one "Duyệt tất cả shot chưa xem" did. */
export interface ApproveAllResult {
  closed: number;
  approved: number;
}

/** What the step 17 screen gets from useShotReview. */
export interface ShotReviewControls {
  /** null until the server answers. */
  state: ShotReviewState | null;
  loadError: string | null;
  /** Whether the action under `key` (`decide:<shot>`, `measure:<shot>`, `refresh`, `model`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  refresh: () => Promise<void>;
  decide: (shotId: string, decision: ShotDecision) => Promise<void>;
  /**
   * Closes the given issues, then approves, one after another, every shot still "Chưa xem" that the
   * server then lets be approved; a shot the Creator already marked revise or blocked keeps its
   * decision. The caller passes the critical/major issues that hold unseen shots back, once the
   * Creator confirmed closing them. Resolves with how many issues were closed and shots approved,
   * also when it stopped part way; a refusal is kept under `approve-all`.
   */
  approvePendingShots: (closeIssueIds: string[]) => Promise<ApproveAllResult>;
  measure: (shotId: string) => Promise<void>;
  setModel: (model: string) => Promise<void>;
  /** Marks an issue fixed straight from its row; a refusal is kept under `close:<issueId>`. */
  closeIssue: (issueId: string) => Promise<void>;
  /** Closes every unclosed issue one after another; a refusal is kept under `close-all`. */
  closeAllIssues: () => Promise<void>;
  /** The changes below answer a dialog: a refusal is thrown so the dialog can show it. */
  addIssue: (fields: ShotIssueFields) => Promise<void>;
  editIssue: (issueId: string, fields: Partial<ShotIssueFields>) => Promise<void>;
  reopenIssue: (issueId: string, note: string) => Promise<void>;
  deleteIssue: (issueId: string) => Promise<void>;
  requestFix: (shotId: string, issueIds: string[], note: string) => Promise<ShotReviewFixResult["fix"]>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
}

/**
 * Loads and changes step 17 "Review shot & sửa". Every change answers with the whole screen, which
 * replaces what is shown. A write carries the draft's revision, and a refused one reads the screen
 * again, so a draft written elsewhere is picked up.
 */
export function useShotReview(projectId: string): ShotReviewControls {
  const [state, setState] = useState<ShotReviewState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  // Only the newest answer may land: an older read must not overwrite a newer one.
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getShotReview(projectId);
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

  const land = (next: ShotReviewState) => {
    seq.current += 1;
    setState(next);
  };
  const revision = state?.revision ?? 0;

  /** Applies a change; the screen is read again when it is refused. */
  async function change(call: () => Promise<ShotReviewState>) {
    try {
      land(await call());
    } catch (err) {
      await reload();
      throw err;
    }
  }

  /** A change made by a button on the screen; its refusal is kept under `key`. */
  async function item(key: string, call: () => Promise<ShotReviewState>) {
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

  return {
    state,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    refresh: () => item("refresh", () => refreshShotReviewInputs(projectId)),
    decide: (shotId, decision) => {
      const note = state?.shots.find((s) => s.shot_id === shotId)?.note ?? "";
      return item(`decide:${shotId}`, () => setShotDecision(projectId, shotId, decision, note, revision));
    },
    approvePendingShots: async (closeIssueIds) => {
      const done: ApproveAllResult = { closed: 0, approved: 0 };
      await item("approve-all", async () => {
        if (!state) throw new Error("Màn hình chưa tải xong.");
        let latest = state;
        for (const id of closeIssueIds) {
          latest = await closeShotIssue(projectId, id, "", latest.revision);
          done.closed += 1;
        }
        // Which shots may be approved is read from the server's answer after the closes.
        const shots = latest.shots.filter((s) => s.decision === "pending" && s.can_approve);
        for (const s of shots) {
          latest = await setShotDecision(projectId, s.shot_id, "approve", s.note, latest.revision);
          done.approved += 1;
        }
        if (done.approved === 0) throw new Error("Không có shot chưa xem nào duyệt được.");
        return latest;
      });
      return done;
    },
    measure: (shotId) => item(`measure:${shotId}`, () => measureShot(projectId, shotId, revision)),
    setModel: (model) => item("model", () => setShotReviewModel(projectId, model)),
    addIssue: (fields) => change(() => addShotIssue(projectId, fields, revision)),
    editIssue: (id, fields) => change(() => editShotIssue(projectId, id, fields, revision)),
    closeAllIssues: () =>
      item("close-all", async () => {
        const ids = (state?.document?.issues ?? []).filter((i) => i.status !== "closed").map((i) => i.issue_id);
        let rev = revision;
        let latest: ShotReviewState | null = null;
        for (const id of ids) {
          latest = await closeShotIssue(projectId, id, "", rev);
          rev = latest.revision;
        }
        if (!latest) throw new Error("Không có issue nào để đóng.");
        return latest;
      }),
    closeIssue: (id) => item(`close:${id}`, () => closeShotIssue(projectId, id, "", revision)),
    reopenIssue: (id, note) => change(() => reopenShotIssue(projectId, id, note, revision)),
    deleteIssue: (id) => change(() => deleteShotIssue(projectId, id, revision)),
    requestFix: async (shotId, issueIds, note) => {
      let fix: ShotReviewFixResult["fix"] | undefined;
      await change(async () => {
        const res = await requestShotFix(projectId, shotId, issueIds, note, revision);
        fix = res.fix;
        return res.state;
      });
      if (!fix) throw new Error("Máy chủ không trả nơi cần sửa.");
      return fix;
    },
    lock: (note) => change(() => lockShotReview(projectId, note)),
    unlock: () => change(() => unlockShotReview(projectId)),
  };
}
