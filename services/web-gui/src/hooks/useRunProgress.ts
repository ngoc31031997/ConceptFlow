import { useEffect, useState } from "react";
import { subscribeProgress } from "../api/client";
import type { ProgressMessage } from "../types";

/** The field a progress report names its run with: a picture lock build or a sound mix. */
export type RunKey = "build_no" | "mix_no";

/** How far one run has got, as video-assembly last reported it. */
export interface RunProgress {
  /** The pass the run is in, as video-assembly names it. */
  phase: string;
  /** 0-99 of the whole run; the run's end comes with the screen's own state, not as 100. */
  percent: number;
}

/**
 * The live progress of run `runNo` of the project under progress step `step`, or null before its
 * first report. It listens to the progress stream only while a run is going (`runNo` not null) and
 * ignores reports of any other run, such as a cancelled one video-assembly is still finishing.
 * Progress is live only: a run that started before the screen opened shows up at its next report.
 */
export function useRunProgress(
  projectId: string,
  step: string,
  runKey: RunKey,
  runNo: number | null,
): RunProgress | null {
  const [progress, setProgress] = useState<RunProgress | null>(null);

  useEffect(() => {
    setProgress(null);
    if (!projectId || runNo === null) return;
    const onMessage = (msg: ProgressMessage) => {
      if (msg.step !== step || msg[runKey] !== runNo) return;
      if (typeof msg.render_percent !== "number") return;
      const phase = msg.phase ?? "";
      const percent = msg.render_percent;
      // Messages may arrive out of order; the bar never moves back.
      setProgress((prev) => (prev && prev.percent >= percent ? prev : { phase, percent }));
    };
    return subscribeProgress(projectId, onMessage);
  }, [projectId, step, runKey, runNo]);

  return progress;
}
