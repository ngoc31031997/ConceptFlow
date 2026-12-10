import { useCallback, useEffect, useRef, useState } from "react";
import {
  ApiError,
  acceptAllManifestWarnings,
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
import { rebuildSummary } from "../components/assetdesign/assetDesignModel";
import { visualErrorText } from "./useVisualConcept";

/** A rebuild answers almost at once; the button stays busy this long so the Creator sees it ran. */
const MIN_REBUILD_BUSY_MS = 400;

/** A copy of `record` without `key`. */
function without(record: Readonly<Record<string, string>>, key: string): Record<string, string> {
  return Object.fromEntries(Object.entries(record).filter(([k]) => k !== key));
}

/** What the step 12 screen gets from useAssetManifest. */
export interface AssetManifestControls {
  /** null until the server answers. */
  state: ManifestState | null;
  proposals: ProposalsView | null;
  /** Step 11 has no locked version, so step 12 cannot open. */
  notOpen: boolean;
  loadError: string | null;
  /** Whether the action under `key` (`rebuild:<where>`, `accept:<finding id>`, `accept:all`, `proposal:<id>`) is in flight; other actions stay usable. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  /** What the last successful action under `key` did; null before it and while it runs. */
  resultFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** Builds the draft again; `key` names the button that asked, so its own state, error and result show there. */
  rebuild: (key: string) => Promise<boolean>;
  /** Accepts one warning; its state and error are kept under `accept:<finding id>`. */
  accept: (findingId: string) => Promise<boolean>;
  /** Accepts every open warning; its state and error are kept under `accept:all`. */
  acceptAll: () => Promise<boolean>;
  /** Whether any acceptance is in flight. They all write the same record, so one runs at a time. */
  accepting: boolean;
  /** Locks the manifest; a refusal is thrown so the dialog can show it. */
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
  const [results, setResults] = useState<Readonly<Record<string, string>>>({});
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
    setResults({});
    void reload();
  }, [reload]);

  /** An action on one item: only that item is marked pending and its error is kept under its key. */
  const item = useCallback(async <T,>(key: string, call: () => Promise<T>, land: (v: T) => void): Promise<boolean> => {
    setPending((p) => new Set(p).add(key));
    setErrors((e) => without(e, key));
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

  /** Shows the screen a change answered with, over any read still in flight. */
  const landState = (next: ManifestState) => {
    seq.current += 1;
    setState(next);
  };

  return {
    state,
    proposals,
    notOpen,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    resultFor: (key) => results[key] ?? null,
    reload,
    rebuild: (key) => {
      setResults((r) => without(r, key));
      const call = async () => {
        const [next] = await Promise.all([
          rebuildAssetManifest(projectId),
          new Promise((resolve) => setTimeout(resolve, MIN_REBUILD_BUSY_MS)),
        ]);
        return next;
      };
      return item(key, call, (next) => {
        seq.current += 1;
        const time = new Date().toLocaleTimeString("vi-VN");
        setResults((r) => ({ ...r, [key]: `${time}: ${rebuildSummary(state, next)}` }));
        setState(next);
      });
    },
    accept: (findingId) => item(`accept:${findingId}`, () => acceptManifestFinding(projectId, findingId), landState),
    acceptAll: () => item("accept:all", () => acceptAllManifestWarnings(projectId), landState),
    accepting: [...pending].some((key) => key.startsWith("accept:")),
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
