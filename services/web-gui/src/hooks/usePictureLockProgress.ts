import { useEffect, useState } from "react";
import { subscribeProgress } from "../api/client";
import type { ProgressMessage } from "../types";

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
 * The live progress of picture lock build `buildNo` of the project, or null before its first report.
 * It listens to the progress stream only while a build runs (`buildNo` not null) and ignores reports
 * of any other build, such as a cancelled one video-assembly is still finishing. Progress is live
 * only: a build that started before the screen opened shows up at its next report.
 */
export function usePictureLockProgress(
  projectId: string,
  buildNo: number | null,
): PictureLockProgress | null {
  const [progress, setProgress] = useState<PictureLockProgress | null>(null);

  useEffect(() => {
    setProgress(null);
    if (!projectId || buildNo === null) return;
    const onMessage = (msg: ProgressMessage) => {
      if (msg.step !== PICTURE_LOCK_STEP || msg.build_no !== buildNo) return;
      if (typeof msg.render_percent !== "number") return;
      const phase: PictureLockPhase = msg.phase === "voice" ? "voice" : "video";
      const percent = msg.render_percent;
      // Messages may arrive out of order; the bar never moves back.
      setProgress((prev) => (prev && prev.percent >= percent ? prev : { phase, percent }));
    };
    return subscribeProgress(projectId, onMessage);
  }, [projectId, buildNo]);

  return progress;
}
