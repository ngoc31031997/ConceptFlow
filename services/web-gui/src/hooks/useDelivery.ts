import { useCallback, useEffect, useRef, useState } from "react";
import {
  cancelDeliveryPublish,
  getDelivery,
  publishDelivery,
  refreshDeliveryInputs,
  setDeliveryCaption,
  setDeliveryMetadata,
  setDeliveryThumbnail,
  type DeliveryMetadataPatch,
  type DeliveryPublishRequest,
  type DeliveryState,
  type DeliveryThumbnailChoice,
} from "../api/client";
import { busy } from "../components/delivery/deliveryModel";
import { visualErrorText } from "./useVisualConcept";

/** How often the screen is read again while an export or a publication is under way. */
export const DELIVERY_POLL_MS = 3000;

/** What the step 21 screen gets from useDelivery. */
export interface DeliveryControls {
  /** null until the server answers. */
  state: DeliveryState | null;
  loadError: string | null;
  /** Whether the action under `key` (`refresh`, `publish`, `thumbnail`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  /** Creates the first draft. */
  start: () => Promise<void>;
  cancelPublish: (publishNo: number) => Promise<void>;
  /** Records the uploaded image at `path` as the thumbnail. */
  selectUploadedThumbnail: (path: string) => Promise<void>;
  /** The changes below answer a dialog: a refusal is thrown so the dialog can show it. */
  refresh: () => Promise<void>;
  saveMetadata: (patch: DeliveryMetadataPatch) => Promise<void>;
  saveCaption: (lineId: string, text: string | null) => Promise<void>;
  saveThumbnail: (choice: DeliveryThumbnailChoice) => Promise<void>;
  /** Publishes; with a draft open the server exports it first and the publication waits for that. */
  publish: (request: DeliveryPublishRequest) => Promise<void>;
}

/**
 * Loads and changes step 21 "Xuất & bàn giao". Every change answers with the whole screen, which
 * replaces what is shown. A write carries the draft's revision, and a refused one reads the screen
 * again, so a draft written elsewhere is picked up. While an export or a publication is under way
 * the screen is read again on a timer, including a publication that waits for its export.
 */
export function useDelivery(projectId: string): DeliveryControls {
  const [state, setState] = useState<DeliveryState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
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

  return {
    state,
    loadError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    start: () => item("refresh", () => refreshDeliveryInputs(projectId)),
    cancelPublish: (publishNo) =>
      item("publish", () => cancelDeliveryPublish(projectId, publishNo)),
    selectUploadedThumbnail: (path) =>
      item("thumbnail", () => setDeliveryThumbnail(projectId, { kind: "upload", path }, revision)),
    refresh: () => change(() => refreshDeliveryInputs(projectId)),
    saveMetadata: (patch) => change(() => setDeliveryMetadata(projectId, patch, revision)),
    saveCaption: (lineId, text) =>
      change(() => setDeliveryCaption(projectId, lineId, text, revision)),
    saveThumbnail: (choice) => change(() => setDeliveryThumbnail(projectId, choice, revision)),
    publish: (request) => change(() => publishDelivery(projectId, request)),
  };
}
