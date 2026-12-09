import { useCallback, useEffect, useRef, useState } from "react";
import {
  addSoundTrack,
  cancelSoundMix,
  deleteAudioAsset,
  deleteSoundTrack,
  getSoundMix,
  listAudioLibrary,
  lockSoundMix,
  refreshSoundInputs,
  setSoundApproval,
  startSoundMix,
  unlockSoundMix,
  updateAudioLicense,
  updateSoundSettings,
  updateSoundTrack,
  uploadAudioAsset,
  type AudioAsset,
  type AudioLicenseFields,
  type SoundMixSettings,
  type SoundMixState,
  type SoundTrackFields,
} from "../api/client";
import { mixRunning } from "../components/soundmix/soundModel";
import { visualErrorText } from "./useVisualConcept";

/** How often the screen is read again while a mix is under way. */
export const SOUND_POLL_MS = 3000;

/** What the step 19 screen gets from useSoundMix. */
export interface SoundMixControls {
  /** null until the server answers. */
  state: SoundMixState | null;
  loadError: string | null;
  /** The licensed audio library; null until the server answers. */
  library: AudioAsset[] | null;
  libraryError: string | null;
  /** Whether the action under `key` (`refresh`, `settings`, `approval`) is in flight. */
  isPending: (key: string) => boolean;
  /** Why the last action under `key` failed; null when it did not. */
  errorFor: (key: string) => string | null;
  reload: () => Promise<void>;
  reloadLibrary: () => Promise<void>;
  /** Creates the first draft from the inputs. */
  start: () => Promise<void>;
  saveSettings: (settings: SoundMixSettings) => Promise<void>;
  approve: (mixNo: number | null) => Promise<void>;
  /** The changes below answer a dialog: a refusal is thrown so the dialog can show it. */
  refresh: () => Promise<void>;
  addTrack: (assetId: string, fields: SoundTrackFields) => Promise<void>;
  saveTrack: (trackId: string, fields: SoundTrackFields) => Promise<void>;
  removeTrack: (trackId: string) => Promise<void>;
  mix: (note: string) => Promise<void>;
  cancel: (mixNo: number) => Promise<void>;
  lock: (note: string) => Promise<void>;
  unlock: () => Promise<void>;
  upload: (file: File, kind: AudioAsset["kind"], licence: AudioLicenseFields) => Promise<void>;
  saveLicense: (asset: AudioAsset, licence: AudioLicenseFields) => Promise<void>;
  /** Resolves to whether the stored file could not be removed from disk. */
  removeAsset: (asset: AudioAsset) => Promise<boolean>;
}

/**
 * Loads and changes step 19 "Âm thanh & mix" and the audio library it picks from. Every change of
 * the step answers with the whole screen, which replaces what is shown, and a refused one reads the
 * screen again. A change of the library reads both again, since the checks read the licences. While
 * a mix is pending or running the screen is read again on a timer.
 */
export function useSoundMix(projectId: string): SoundMixControls {
  const [state, setState] = useState<SoundMixState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [library, setLibrary] = useState<AudioAsset[] | null>(null);
  const [libraryError, setLibraryError] = useState<string | null>(null);
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const [errors, setErrors] = useState<Readonly<Record<string, string>>>({});
  // Only the newest answer may land: an older read must not overwrite a newer one.
  const seq = useRef(0);

  const reload = useCallback(async () => {
    if (!projectId) return;
    const mine = ++seq.current;
    try {
      const next = await getSoundMix(projectId);
      if (mine !== seq.current) return;
      setState(next);
      setLoadError(null);
    } catch (err) {
      if (mine === seq.current) setLoadError(visualErrorText(err));
    }
  }, [projectId]);

  const reloadLibrary = useCallback(async () => {
    try {
      setLibrary(await listAudioLibrary());
      setLibraryError(null);
    } catch (err) {
      setLibraryError(visualErrorText(err));
    }
  }, []);

  useEffect(() => {
    setState(null);
    void reload();
    void reloadLibrary();
  }, [reload, reloadLibrary]);

  const working = state !== null && mixRunning(state);
  useEffect(() => {
    if (!working) return;
    const timer = setInterval(() => void reload(), SOUND_POLL_MS);
    return () => clearInterval(timer);
  }, [working, reload]);

  /** Applies a change; the screen is read again when it is refused. */
  async function change(call: () => Promise<SoundMixState>) {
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
  async function item(key: string, call: () => Promise<SoundMixState>) {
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

  /** A change of the library; the library and the screen are read again whether or not it lands. */
  async function libraryChange<T>(call: () => Promise<T>): Promise<T> {
    try {
      return await call();
    } finally {
      await Promise.all([reloadLibrary(), reload()]);
    }
  }

  const revision = state?.revision ?? 0;

  return {
    state,
    loadError,
    library,
    libraryError,
    isPending: (key) => pending.has(key),
    errorFor: (key) => errors[key] ?? null,
    reload,
    reloadLibrary,
    start: () => item("refresh", () => refreshSoundInputs(projectId)),
    saveSettings: (settings) => item("settings", () => updateSoundSettings(projectId, settings, revision)),
    approve: (mixNo) => item("approval", () => setSoundApproval(projectId, mixNo)),
    refresh: () => change(() => refreshSoundInputs(projectId)),
    addTrack: (assetId, fields) => change(() => addSoundTrack(projectId, assetId, fields, revision)),
    saveTrack: (trackId, fields) => change(() => updateSoundTrack(projectId, trackId, fields, revision)),
    removeTrack: (trackId) => change(() => deleteSoundTrack(projectId, trackId, revision)),
    mix: (note) => change(() => startSoundMix(projectId, note)),
    cancel: (mixNo) => change(() => cancelSoundMix(projectId, mixNo)),
    lock: (note) => change(() => lockSoundMix(projectId, note)),
    unlock: () => change(() => unlockSoundMix(projectId)),
    upload: async (file, kind, licence) => {
      await libraryChange(() => uploadAudioAsset(file, kind, licence));
    },
    saveLicense: async (asset, licence) => {
      await libraryChange(() => updateAudioLicense(asset.asset_id, licence, asset.revision));
    },
    removeAsset: async (asset) => {
      const inDraft = asset.used_by.some((u) => u.status === "draft");
      const result = await libraryChange(() => deleteAudioAsset(asset.asset_id, inDraft));
      return result.file_left === true;
    },
  };
}
