import type { AnimaticCheck, AnimaticState } from "../../api/client";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";

/** One finding of the checks: its level chip, its code and its message. */
export function AnimaticCheckRow({ check, testId }: { check: AnimaticCheck; testId: string }) {
  const error = check.level === "error";
  return (
    <div className={motionStyles.checkRow} data-testid={testId}>
      <span
        className={`${researchStyles.chip} ${error ? storyboardStyles.tagBad : researchStyles.chipWait}`}
      >
        {error ? "Lỗi" : "Cảnh báo"}
      </span>
      <span className={motionStyles.grow}>
        <span className={storyboardStyles.mono}>{check.code}</span> · {check.text}
      </span>
    </div>
  );
}

/**
 * Block 4 of step 14: the deterministic checks the server runs on the draft after every save.
 * An error blocks the lock; a warning does not.
 */
export function AnimaticChecksBlock({ state }: { state: AnimaticState }) {
  if (state.status !== "draft") {
    return <p className={researchStyles.hint}>Máy kiểm chạy trên bản nháp.</p>;
  }
  if (state.checks.length === 0) {
    return (
      <p className={researchStyles.hint} data-testid="an-checks-clear">
        Không có lỗi hay cảnh báo.
      </p>
    );
  }
  return (
    <div className={researchStyles.body} data-testid="an-checks">
      {state.checks.map((c, i) => (
        <AnimaticCheckRow
          key={`${c.code}-${c.issue_id}-${c.shot_id}-${i}`}
          check={c}
          testId={`an-check-${i}`}
        />
      ))}
    </div>
  );
}
