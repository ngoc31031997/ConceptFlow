import { useCallback, useEffect, useRef, useState } from "react";
import {
  approveDeliveryMetadata,
  cancelDeliveryExport,
  cancelDeliveryPublish,
  exportDelivery,
  getDelivery,
  lockDelivery,
  publishDelivery,
  refreshDeliveryInputs,
  setDeliveryCaption,
  setDeliveryCredits,
  setDeliveryMetadata,
  setDeliveryOutputs,
  setDeliveryThumbnail,
  unlockDelivery,
  type DeliveryMetadataPatch,
  type DeliveryPublishRequest,
  type DeliveryState,
  type DeliveryThumbnailChoice,
} from "../api/client";
import { busy } from "../components/delivery/deliveryModel";
import { visualErrorText } from "./useVisualConcept";

/** How often the screen is read again while an export or a publication is under way. */
export const DELIVERY_POLL_MS = 3000;

/** What goes into the package: the platform outputs and the zip. */
export type DeliveryOutputs = Parameters<typeof setDeliveryOutputs>[1];

/** What the step 21 screen gets from useDelivery. */
export interface DeliveryControls {
  /** null until the server answers. */
  state: DeliveryState | null;
  loadError: string | null;
  /** Whether the action under `key` (`refresh`, `approve`, `export`, `publish`, `thumbnail`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** The zip choice last saved from this screen; null when none was. */
  zipChosen: boolean | null;
  /** Creates the first draft. */
  start: () => Promise<void>;
  /** Saves the package contents straight from a control; a refusal is kept under `outputs`. */
  setOutputs: (outputs: DeliveryOutputs) => Promise<void>;
  approveMetadata: () => Promise<void>;
  cancelExport: (exportNo: number) => Promise<void>;
  cancelPublish: (publishNo: number) => Promise<void>;
  /** Records the uploaded image at `path` as the thumbnail. */
  selectUploadedThumbnail: (path: string) => Promise<void>;
  /** The changes below answer a dialog: a refusal is thrown so the dialog can show it. */
  refresh: () => Promise<void>;
  saveMetadata: (patch: DeliveryMetadataPatch) => Promise<void>;
  saveCredits: (extraLines: string[]) => Promise<void>;
  saveCaption: (lineId: string, text: string | null) => Promise<void>;
  saveThumbnail: (choice: DeliveryThumbnailChoice) => Promise<void>;
  saveOutputs: (outputs: DeliveryOutputs) => Promise<void>;
  startExport: () => Promise<void>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
  publish: (request: DeliveryPublishRequest) => Promise<void>;
}

/**
 * Loads and changes step 21 "Xuất & bàn giao". Every change answers with the whole screen, which
 * replaces what is shown. A write carries the draft's revision, and a refused one reads the screen
 * again, so a draft written elsewhere is picked up. While an export or a publication is under way
 * the screen is read again on a timer.
 */
export function useDelivery(projectId: string): DeliveryControls {
  const [state, setState] = useState<DeliveryState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  const [zipChosen, setZipChosen] = useState<boolean | null>(null);
  // Only the newest answer may land: an older read must not overwrite a newer one.
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getDelivery(projectId);
      if (mine !== seq.current) return;
      setState(next);
      setLoadError(null);
    } catch (err) {
      if (mine === seq.current) setLoadError(visualErrorText(err));
    }
  }, [projectId]);

  useEffect(() => {
    setState(null);
    setZipChosen(null);
    void reload();
  }, [reload]);

  const working = state !== null && busy(state);
  useEffect(() => {
    if (!working) return;
    const timer = setInterval(() => void reload(), DELIVERY_POLL_MS);
    return () => clearInterval(timer);
  }, [working, reload]);

  /** Applies a change; the screen is read again when it is refused. */
  async function change(call: () => Promise<DeliveryState>) {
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
  async function item(key: string, call: () => Promise<DeliveryState>) {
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

  /** Saves the package contents and remembers the zip choice once the server took it. */
  async function writeOutputs(outputs: DeliveryOutputs) {
    const next = await setDeliveryOutputs(projectId, outputs, revision);
    if (outputs.zip !== undefined) setZipChosen(outputs.zip);
    return next;
  }

  return {
    state,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    zipChosen,
    setOutputs: (outputs) => item("outputs", () => writeOutputs(outputs)),
    start:() => item("refresh", () => refreshDeliveryInputs(projectId)),
    approveMetadata: () => item("approve", () => approveDeliveryMetadata(projectId, revision)),
    cancelExport: (exportNo) => item("export", () => cancelDeliveryExport(projectId, exportNo)),
    cancelPublish: (publishNo) => item("publish", () => cancelDeliveryPublish(projectId, publishNo)),
    selectUploadedThumbnail: (path) =>
      item("thumbnail", () => setDeliveryThumbnail(projectId, { kind: "upload", path }, revision)),
    refresh: () => change(() => refreshDeliveryInputs(projectId)),
    saveMetadata: (patch) => change(() => setDeliveryMetadata(projectId, patch, revision)),
    saveCredits: (lines) => change(() => setDeliveryCredits(projectId, lines, revision)),
    saveCaption: (lineId, text) => change(() => setDeliveryCaption(projectId, lineId, text, revision)),
    saveThumbnail: (choice) => change(() => setDeliveryThumbnail(projectId, choice, revision)),
    saveOutputs: (outputs) => change(() => writeOutputs(outputs)),
    startExport: () => change(() => exportDelivery(projectId)),
    lock: (note) => change(() => lockDelivery(projectId, note)),
    unlock: () => change(() => unlockDelivery(projectId)),
    publish: (request) => change(() => publishDelivery(projectId, request)),
  };
}
