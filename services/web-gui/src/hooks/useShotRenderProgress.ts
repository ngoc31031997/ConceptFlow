import { useEffect, useState } from "react";
import { subscribeProgress } from "../api/client";
import type { ProgressMessage } from "../types";

/** The progress step rendering reports a shot video render of step 16 under. */
export const SHOT_RENDER_STEP = "render_shot";

/** How far one shot render has got, as rendering last reported it. */
export interface ShotRenderProgress {
  /** 0-100, renderMedia's own frame progress. */
  percent: number;
  elapsedSeconds: number | null;
}

/**
 * The live percent of each shot render of the project, keyed by build number. It listens to the
 * progress stream only while `active` (a shot of the screen renders) and forgets everything when it
 * stops. Progress is live only: a render that started before the screen opened shows up at its next
 * report, a few seconds later.
 */
export function useShotRenderProgress(
  projectId: string,
  active: boolean,
): ReadonlyMap<number, ShotRenderProgress> {
  const [progress, setProgress] = useState<ReadonlyMap<number, ShotRenderProgress>>(
    () => new Map(),
  );

  useEffect(() => {
    if (!projectId || !active) {
      setProgress(new Map());
      return;
    }
    const onMessage = (msg: ProgressMessage) => {
      if (msg.step !== SHOT_RENDER_STEP || typeof msg.build_no !== "number") return;
      const buildNo = msg.build_no;
      const percent = msg.render_percent ?? 0;
      setProgress((prev) => {
        const next = new Map(prev);
        next.set(buildNo, { percent, elapsedSeconds: msg.elapsed_seconds ?? null });
        return next;
      });
    };
    return subscribeProgress(projectId, onMessage);
  }, [projectId, active]);

  return progress;
}
