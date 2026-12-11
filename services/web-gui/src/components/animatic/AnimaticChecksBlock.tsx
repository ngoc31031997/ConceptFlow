import { useState, type ReactNode } from "react";
import type { AnimaticCheck, AnimaticDecision, AnimaticState } from "../../api/client";
import type { AnimaticReviewControls } from "../../hooks/useAnimaticReview";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { buildInProgress, checkActions, type CheckAction } from "./animaticModel";

/** How the decision buttons of a finding read; the same words as the choice in the Lock block. */
const DECISION_LABELS: Record<AnimaticDecision, string> = {
  approve: "Duyệt tiền kỳ",
  revise: "Cần sửa",
};

/** One finding of the checks: its level chip, its code, its message and the actions beside it. */
export function AnimaticCheckRow({
  check,
  testId,
  children,
}: {
  check: AnimaticCheck;
  testId: string;
  children?: ReactNode;
}) {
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
      {children && <div className={motionStyles.row}>{children}</div>}
    </div>
  );
}

/** The props of AnimaticChecksBlock. */
export interface AnimaticChecksBlockProps {
  animatic: AnimaticReviewControls;
  state: AnimaticState;
  readOnly: boolean;
  /** Plays the animatic from the shot, opening the Animatic block when it is folded. */
  onSeek: (shotId: string) => void;
  /** Opens step 13 at the shot, or at its top when `shotId` is "". */
  onOpenMotion: (shotId: string) => void;
  /** Opens the Inputs block and scrolls to it. */
  onShowInputs: () => void;
  /** Opens the Issues block and scrolls to the issue's row. */
  onShowIssue: (issueId: string) => void;
}

/**
 * Block 4 of step 14: the deterministic checks the server runs on the draft after every save.
 * An error blocks the lock; a warning does not. Each finding carries the action that fixes it
 * where it can be fixed: the decision itself, a new build, or a jump to the shot, the input or
 * the issue to change. A finding whose cause lives in another step only opens that step.
 */
export function AnimaticChecksBlock({
  animatic,
  state,
  readOnly,
  onSeek,
  onOpenMotion,
  onShowInputs,
  onShowIssue,
}: AnimaticChecksBlockProps) {
  /** The decision button last pressed, so only it shows the spinner while the choice saves. */
  const [pressed, setPressed] = useState<string | null>(null);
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
  const decisionError = animatic.errorFor("decision");
  const buildError = animatic.errorFor("build");

  function actionButton(action: CheckAction, testId: string) {
    switch (action.kind) {
      case "decide":
        return (
          <Button
            key={testId}
            variant={action.decision === "approve" ? "primary" : "ghost"}
            disabled={readOnly || animatic.isPending("decision")}
            loading={animatic.isPending("decision") && pressed === testId}
            onClick={() => {
              setPressed(testId);
              void animatic.setDecision(action.decision);
            }}
            data-testid={testId}
          >
            {DECISION_LABELS[action.decision]}
          </Button>
        );
      case "seek":
        return (
          <Button
            key={testId}
            variant="view"
            disabled={!state.document?.animatic}
            title={`Phát animatic từ ${action.shotId}`}
            onClick={() => onSeek(action.shotId)}
            data-testid={testId}
          >
            Xem {action.shotId}
          </Button>
        );
      case "motion":
        return (
          <Button
            key={testId}
            variant="view"
            title={`Mở bước 13 · Thiết kế chuyển động${action.shotId ? ` ở ${action.shotId}` : ""}: thời lượng shot và lời đọc`}
            onClick={() => onOpenMotion(action.shotId)}
            data-testid={testId}
          >
            Sửa ở bước 13
          </Button>
        );
      case "build":
        return (
          <Button
            key={testId}
            variant="run"
            disabled={readOnly || !state.can_build || animatic.isPending("build")}
            title={state.can_build ? undefined : state.build_blocker}
            onClick={() => void animatic.build()}
            data-testid={testId}
          >
            {buildInProgress(state) || animatic.isPending("build") ? "Đang dựng…" : "Dựng animatic"}
          </Button>
        );
      case "inputs":
        return (
          <Button key={testId} variant="view" onClick={onShowInputs} data-testid={testId}>
            Xem input
          </Button>
        );
      case "issue":
        return (
          <Button
            key={testId}
            variant="view"
            disabled={!action.issueId}
            onClick={() => onShowIssue(action.issueId)}
            data-testid={testId}
          >
            Xem {action.issueId}
          </Button>
        );
    }
  }

  return (
    <div className={researchStyles.body} data-testid="an-checks">
      {state.checks.map((c, i) => {
        const actions = checkActions(c);
        return (
          <AnimaticCheckRow
            key={`${c.code}-${c.issue_id}-${c.shot_id}-${i}`}
            check={c}
            testId={`an-check-${i}`}
          >
            {actions.length > 0 &&
              actions.map((a, j) => actionButton(a, `an-check-${i}-action-${j}`))}
          </AnimaticCheckRow>
        );
      })}
      {decisionError && (
        <p className={researchStyles.error} role="alert" data-testid="an-checks-decision-error">
          {decisionError}
        </p>
      )}
      {buildError && (
        <p className={researchStyles.error} role="alert" data-testid="an-checks-build-error">
          {buildError}
        </p>
      )}
    </div>
  );
}
