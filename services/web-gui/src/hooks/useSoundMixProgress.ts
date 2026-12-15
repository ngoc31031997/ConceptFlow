import { useRunProgress, type RunProgress } from "./useRunProgress";

/** The progress step video-assembly reports a sound mix of step 19 under. */
export const SOUND_MIX_STEP = "sound_mix";

/**
 * The live progress of sound mix `mixNo` of the project, or null before its first report; `phase` is
 * the pass the mix is in ("stems", "loudness", "master", "video", "measure"). See useRunProgress for
 * when it listens and which reports it keeps.
 */
export function useSoundMixProgress(projectId: string, mixNo: number | null): RunProgress | null {
  return useRunProgress(projectId, SOUND_MIX_STEP, "mix_no", mixNo);
}
