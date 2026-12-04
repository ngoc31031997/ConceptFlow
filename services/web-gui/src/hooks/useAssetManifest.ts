import { useCallback, useEffect, useRef, useState } from "react";
import {
  ApiError,
  acceptManifestFinding,
  approveAssetProposal,
  dropAssetProposal,
  getAssetManifest,
  getAssetProposals,
  lockAssetManifest,
  rebuildAssetManifest,
  type ManifestState,
  type ProposalsView,
} from "../api/client";
import { visualErrorText } from "./useVisualConcept";

/** What the step 12 screen gets from useAssetManifest. */
export interface AssetManifestControls {
  /** null until the server answers. */
  state: ManifestState | null;
  proposals: ProposalsView | null;
  /** Step 11 has no locked version, so step 12 cannot open. */
  notOpen: boolean;
  loadError: string | null;
  /** Whether the action under `key` (`rebuild:<where>`, `proposal:<id>`) is in flight; other actions stay usable. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** Builds the draft again; `key` names the button that asked, so its own state and error show there. */
  rebuild: (key: string) => Promise<boolean>;
  /** Accepts a warning or locks the manifest; a refusal is thrown so the dialog can show it. */
  accept: (findingId: string, why: string) => Promise<void>;
  lock: (note: string) => Promise<void>;
  drop: (proposalId: string) => Promise<boolean>;
  /** Approves a proposal and reads the screen again, since step 11 was reopened. */
  approve: (proposalId: string) => Promise<void>;
  /** Puts the proposals an AI run stored in place and reads the screen again. */
  proposalsChanged: () => Promise<void>;
}

/**
 * Loads and changes step 12 "Thiết kế tài nguyên". Every change answers with the
 * whole screen (or the whole list of proposals), which replaces what is shown.
 */
export function useAssetManifest(projectId: string): AssetManifestControls {
  const [state, setState] = useState<ManifestState | null>(null);
  const [proposals, setProposals] = useState<ProposalsView | null>(null);
  const [notOpen, setNotOpen] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const [next, list] = await Promise.all([getAssetManifest(projectId), getAssetProposals(projectId)]);
      if (mine !== seq.current) return;
      setState(next);
      setProposals(list);
      setNotOpen(false);
      setLoadError(null);
    } catch (err) {
      if (mine !== seq.current) return;
      if (err instanceof ApiError && err.code === "storyboard_not_locked") {
        setNotOpen(true);
        setLoadError(null);
        return;
      }
      setLoadError(visualErrorText(err));
    }
  }, [projectId]);

  useEffect(() => {
    setState(null);
    setProposals(null);
    void reload();
  }, [reload]);

  /** An action on one item: only that item is marked pending and its error is kept under its key. */
  const item = useCallback(async <T,>(key: string, call: () => Promise<T>, land: (v: T) => void): Promise<boolean> => {
    setPending((p) => new Set(p).add(key));
    setErrors(({ [key]: _drop, ...rest }) => rest);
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
  }, []);

  return {
    state,
    proposals,
    notOpen,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    rebuild: (key) =>
      item(key, () => rebuildAssetManifest(projectId), (next) => {
        seq.current += 1;
        setState(next);
      }),
    accept: async (findingId, why) => {
      seq.current += 1;
      setState(await acceptManifestFinding(projectId, findingId, why));
    },
    lock: async (note) => {
      seq.current += 1;
      setState(await lockAssetManifest(projectId, note));
    },
    drop: (proposalId) => item(`proposal:${proposalId}`, () => dropAssetProposal(projectId, proposalId), setProposals),
    approve: async (proposalId) => {
      setProposals(await approveAssetProposal(projectId, proposalId));
      await reload();
    },
    proposalsChanged: reload,
  };
}
