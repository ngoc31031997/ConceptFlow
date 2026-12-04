import { useCallback, useEffect, useRef, useState } from "react";
import {
  ApiError,
  acceptStoryboardFinding,
  addStoryboardAsset,
  addStoryboardShot,
  applyStoryboardFinding,
  approveAllStoryboard,
  approveDrawnStoryboardAssets,
  approveStoryboardAsset,
  approveStoryboardAssetList,
  approveStoryboardShot,
  deleteStoryboardAsset,
  deleteStoryboardShot,
  editStoryboardAsset,
  editStoryboardShot,
  fixStoryboardShot,
  generateStoryboardAssetDetail,
  generateStoryboardAssetDetails,
  generateStoryboardAssets,
  generateStoryboardUnit,
  getStoryboard,
  isRequestCancelled,
  lockStoryboard,
  newOperationId,
  redrawStoryboardFrame,
  setStoryboardModel,
  unapproveStoryboardAsset,
  unapproveStoryboardAssetList,
  unapproveStoryboardShot,
  type StoryboardState,
} from "../api/client";
import { visualErrorText } from "./useVisualConcept";

/**
 * What the system's AI or drawer is doing now: the asset list, the detail of every asset
 * without one, one unit's shots, one asset's detail, or one shot's frame.
 */
export type StoryboardRunning =
  | "assets"
  | "details"
  | { unit: string }
  | { detail: string }
  | { shot: string }
  | null;

/** Why step 11 cannot open yet: the step whose lock it waits for. */
export type StoryboardNotOpen = "script" | "concept" | "plan" | "sequence" | null;

const NOT_OPEN: Record<string, Exclude<StoryboardNotOpen, null>> = {
  script_not_locked: "script",
  concept_not_locked: "concept",
  plan_not_locked: "plan",
  sequence_not_locked: "sequence",
};

/** The pending key of an action on the whole step. */
const STEP_KEY = "step";

/** The screen with one asset's status changed, as approving or unapproving it will store it. */
function withAssetStatus(
  s: StoryboardState,
  assetId: string,
  status: "approved" | "drawn",
): StoryboardState {
  const items = s.assets.items.map((a) => (a.asset_id === assetId ? { ...a, status } : a));
  return {
    ...s,
    assets: {
      ...s.assets,
      items,
      approved_count: items.filter((a) => a.status === "approved").length,
    },
  };
}

/** What the step 11 screen gets from useStoryboard. */
export interface StoryboardControls {
  /** null until the server answers. */
  state: StoryboardState | null;
  /** An earlier step is not locked, so step 11 cannot open. */
  notOpen: StoryboardNotOpen;
  loadError: string | null;
  running: StoryboardRunning;
  /** An action on the whole step (list, model, approve all, lock) is in flight; item actions never set it. */
  busy: boolean;
  /** Whether the action on one item (`asset:<id>`, `shot:<id>`, `finding:<id>`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action on one item failed; null when it did not. */
  errorFor: (key: string) => string | null;
  /** Why the last action on the whole step failed. */
  actionError: string | null;
  reload: () => Promise<void>;
  /** Stops the run in flight; the server drops the call when the connection closes. */
  stop: () => void;
  setModel: (model: string) => Promise<boolean>;
  generateAssets: (note: string) => Promise<boolean>;
  generateAssetDetail: (assetId: string, note: string) => Promise<boolean>;
  generateAssetDetails: (note: string) => Promise<boolean>;
  generateUnit: (unitId: string, note: string) => Promise<boolean>;
  fixShot: (unitId: string, shotId: string, note: string) => Promise<boolean>;
  redrawFrame: (unitId: string, shotId: string) => Promise<boolean>;
  /** Form and confirmation actions throw so the dialog can show why they failed. */
  addAsset: (fields: Record<string, unknown>) => Promise<void>;
  editAsset: (assetId: string, fields: Record<string, unknown>) => Promise<void>;
  deleteAsset: (assetId: string) => Promise<void>;
  /** Changes fields from a control on the card (the library tick); a failure shows as the screen's error. */
  patchAsset: (assetId: string, fields: Record<string, unknown>) => Promise<boolean>;
  addShot: (unitId: string, fields: Record<string, unknown>) => Promise<void>;
  editShot: (unitId: string, shotId: string, fields: Record<string, unknown>) => Promise<void>;
  deleteShot: (unitId: string, shotId: string) => Promise<void>;
  approveAsset: (assetId: string, projectName: string) => Promise<boolean>;
  unapproveAsset: (assetId: string) => Promise<boolean>;
  /** Approves every drawn asset in one call. */
  approveAssets: (projectName: string) => Promise<boolean>;
  approveAssetList: () => Promise<boolean>;
  unapproveAssetList: () => Promise<boolean>;
  approveShot: (unitId: string, shotId: string) => Promise<boolean>;
  unapproveShot: (unitId: string, shotId: string) => Promise<boolean>;
  approveAll: () => Promise<boolean>;
  applyFix: (findingId: string) => Promise<boolean>;
  /** Accepts a finding or a machine check; an empty reason is stored as none given. */
  accept: (findingId: string, why: string) => Promise<boolean>;
  lock: (note: string) => Promise<boolean>;
}

/**
 * Loads and changes step 11 "Storyboard". Every change answers with the whole
 * screen, which replaces the state. A run of the system's AI or drawer holds
 * the request open until the answer is stored; `stop` cancels it.
 */
export function useStoryboard(projectId: string): StoryboardControls {
  const [state, setState] = useState<StoryboardState | null>(null);
  const [notOpen, setNotOpen] = useState<StoryboardNotOpen>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [running, setRunning] = useState<StoryboardRunning>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [itemErrors, setItemErrors] = useState<Readonly<Record<string, string>>>({});
  const [actionError, setActionError] = useState<string | null>(null);
  const abort = useRef<AbortController | null>(null);
  // Only the newest load may land: an older answer must not overwrite a newer one.
  const loadSeq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const seq = ++loadSeq.current;
    try {
      const next = await getStoryboard(projectId);
      if (seq !== loadSeq.current) return;
      setState(next);
      setNotOpen(null);
      setLoadError(null);
    } catch (err) {
      if (seq !== loadSeq.current) return;
      const gate = err instanceof ApiError && err.code ? NOT_OPEN[err.code] : undefined;
      if (gate) {
        setNotOpen(gate);
        setLoadError(null);
        return;
      }
      setLoadError(visualErrorText(err));
    }
  }, [projectId]);

  useEffect(() => {
    setState(null);
    void reload();
  }, [reload]);

  useEffect(() => () => abort.current?.abort(), []);

  const mark = useCallback((key: string, on: boolean) => {
    setPending((prev) => {
      const next = new Set(prev);
      if (on) next.add(key);
      else next.delete(key);
      return next;
    });
  }, []);

  /** An action on the whole step: it locks the step's controls until the answer lands. */
  const act = useCallback(
    async (call: () => Promise<StoryboardState>): Promise<boolean> => {
      mark(STEP_KEY, true);
      setActionError(null);
      try {
        loadSeq.current += 1;
        setState(await call());
        return true;
      } catch (err) {
        setActionError(visualErrorText(err));
        return false;
      } finally {
        mark(STEP_KEY, false);
      }
    },
    [mark],
  );

  // Item actions in flight, and whether another one overlapped them: each answer is the whole
  // screen as the server saw it then, so after overlapping calls the screen is read once more.
  const itemsInFlight = useRef(0);
  const overlapped = useRef(false);

  /**
   * An action on one item: only that item is locked, and its error shows beside it.
   * `optimistic` shows the expected result at once; a failure puts the item back.
   */
  const actItem = useCallback(
    async (
      key: string,
      call: () => Promise<StoryboardState>,
      optimistic?: (s: StoryboardState) => StoryboardState,
    ): Promise<boolean> => {
      mark(key, true);
      setItemErrors(({ [key]: _drop, ...rest }) => rest);
      if (itemsInFlight.current > 0) overlapped.current = true;
      itemsInFlight.current += 1;
      let before: StoryboardState | null = null;
      if (optimistic) {
        setState((s) => {
          before = s;
          return s ? optimistic(s) : s;
        });
      }
      let ok = true;
      try {
        const next = await call();
        loadSeq.current += 1;
        setState(next);
      } catch (err) {
        ok = false;
        setItemErrors((e) => ({ ...e, [key]: visualErrorText(err) }));
        if (before !== null) {
          const prev: StoryboardState = before;
          setState(prev);
        }
      } finally {
        itemsInFlight.current -= 1;
        mark(key, false);
      }
      if (itemsInFlight.current === 0 && (overlapped.current || !ok)) {
        overlapped.current = false;
        await reload();
      }
      return ok;
    },
    [mark, reload],
  );

  /** A change made from a form or a confirmation: the answer replaces the state, a failure is thrown to the dialog. */
  const change = useCallback(async (call: () => Promise<StoryboardState>): Promise<void> => {
    loadSeq.current += 1;
    setState(await call());
  }, []);

  const runAi = useCallback(
    async (
      what: Exclude<StoryboardRunning, null>,
      call: (op: { id: string; signal: AbortSignal }) => Promise<StoryboardState>,
    ) => {
      const controller = new AbortController();
      abort.current = controller;
      setRunning(what);
      setActionError(null);
      try {
        loadSeq.current += 1;
        setState(await call({ id: newOperationId(), signal: controller.signal }));
        return true;
      } catch (err) {
        if (!isRequestCancelled(err)) setActionError(visualErrorText(err));
        // A run stopped or failed half way may have stored the units written before it.
        await reload();
        return false;
      } finally {
        abort.current = null;
        setRunning(null);
      }
    },
    [reload],
  );

  return {
    state,
    notOpen,
    loadError,
    running,
    busy: pending.has(STEP_KEY),
    isPending: (key) => pending.has(key),
    errorFor: (key) => itemErrors[key] ?? null,
    actionError,
    reload,
    stop: () => abort.current?.abort(),
    setModel: (model) => act(() => setStoryboardModel(projectId, model)),
    generateAssets: (note) => runAi("assets", (op) => generateStoryboardAssets(projectId, note, op)),
    generateAssetDetail: (assetId, note) =>
      runAi({ detail: assetId }, (op) => generateStoryboardAssetDetail(projectId, assetId, note, op)),
    generateAssetDetails: (note) =>
      runAi("details", (op) => generateStoryboardAssetDetails(projectId, note, op)),
    generateUnit: (unitId, note) =>
      runAi({ unit: unitId }, (op) => generateStoryboardUnit(projectId, unitId, note, op)),
    fixShot: (unitId, shotId, note) =>
      runAi({ shot: shotId }, (op) => fixStoryboardShot(projectId, unitId, shotId, note, op)),
    redrawFrame: (unitId, shotId) =>
      runAi({ shot: shotId }, (op) => redrawStoryboardFrame(projectId, unitId, shotId, op)),
    addAsset: (fields) => change(() => addStoryboardAsset(projectId, fields)),
    editAsset: (assetId, fields) => change(() => editStoryboardAsset(projectId, assetId, fields)),
    deleteAsset: (assetId) => change(() => deleteStoryboardAsset(projectId, assetId)),
    patchAsset: (assetId, fields) =>
      actItem(`asset:${assetId}`, () => editStoryboardAsset(projectId, assetId, fields)),
    addShot: (unitId, fields) => change(() => addStoryboardShot(projectId, unitId, fields)),
    editShot: (unitId, shotId, fields) =>
      change(() => editStoryboardShot(projectId, unitId, shotId, fields)),
    deleteShot: (unitId, shotId) => change(() => deleteStoryboardShot(projectId, unitId, shotId)),
    approveAsset: (assetId, projectName) =>
      actItem(
        `asset:${assetId}`,
        () => approveStoryboardAsset(projectId, assetId, projectName),
        (s) => withAssetStatus(s, assetId, "approved"),
      ),
    unapproveAsset: (assetId) =>
      actItem(
        `asset:${assetId}`,
        () => unapproveStoryboardAsset(projectId, assetId),
        (s) => withAssetStatus(s, assetId, "drawn"),
      ),
    approveAssets: (projectName) => act(() => approveDrawnStoryboardAssets(projectId, projectName)),
    approveAssetList: () => act(() => approveStoryboardAssetList(projectId)),
    unapproveAssetList: () => act(() => unapproveStoryboardAssetList(projectId)),
    approveShot: (unitId, shotId) =>
      actItem(`shot:${shotId}`, () => approveStoryboardShot(projectId, unitId, shotId)),
    unapproveShot: (unitId, shotId) =>
      actItem(`shot:${shotId}`, () => unapproveStoryboardShot(projectId, unitId, shotId)),
    approveAll: () => act(() => approveAllStoryboard(projectId)),
    applyFix: (findingId) =>
      actItem(`finding:${findingId}`, () => applyStoryboardFinding(projectId, findingId)),
    accept: (findingId, why) =>
      actItem(`finding:${findingId}`, () => acceptStoryboardFinding(projectId, findingId, why)),
    lock: (note) => act(() => lockStoryboard(projectId, note)),
  };
}
