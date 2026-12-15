import { useRunProgress } from "./useRunProgress";

/** The progress step video-assembly reports a picture lock build of step 18 under. */
export const PICTURE_LOCK_STEP = "picture_lock";

/** The ffmpeg pass a picture lock build is in: laying the narration track, or encoding the picture. */
export type PictureLockPhase = "voice" | "video";

/** How far one picture lock build has got, as video-assembly last reported it. */
export interface PictureLockProgress {
  phase: PictureLockPhase;
  /** 0-99 of the whole build; the build's end comes with the screen's own state, not as 100. */
  percent: number;
}

/**
 * The live progress of picture lock build `buildNo` of the project, or null before its first report;
 * see useRunProgress for when it listens and which reports it keeps.
 */
export function usePictureLockProgress(
  projectId: string,
  buildNo: number | null,
): PictureLockProgress | null {
  const progress = useRunProgress(projectId, PICTURE_LOCK_STEP, "build_no", buildNo);
  if (!progress) return null;
  return { phase: progress.phase === "voice" ? "voice" : "video", percent: progress.percent };
}
