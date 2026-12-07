import { useState } from "react";
import type { ShotReviewState } from "../../api/client";
import type { ShotReviewControls } from "../../hooks/useShotReview";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { chip } from "./shotReviewModel";

/**
 * Block 1 of step 17: the pinned inputs. Only the animation production is chosen here; the other
 * three follow what step 16 was made from, so a newer one is fixed at step 16.
 */
export function ShotReviewInputsBlock({
  review,
  state,
  readOnly,
  onOpenStep,
}: {
  review: ShotReviewControls;
  state: ShotReviewState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}) {
  const [asking, setAsking] = useState(false);
  const animation = state.inputs.find((i) => i.input === "animation_production");
  const stale = animation?.state === "stale" ? animation : null;
  const chain = state.checks.filter((c) => c.code === "RV-CHAIN");
  const draft = state.status === "draft";
  const newer = state.shots.filter((s) => s.newer_render_version !== null);
  const error = review.errorFor("refresh");

  return (
    <>
      <div className={motionStyles.inputs}>
        {state.inputs.map((i) => (
          <div
            key={i.input}
            className={`${motionStyles.input} ${i.state === "missing" ? motionStyles.inputMissing : i.state === "stale" ? motionStyles.inputStale : ""}`}
            data-testid={`sr-input-${i.input}`}
          >
            <div className={motionStyles.row}>
              <strong className={storyboardStyles.mono}>{i.file}</strong>
              <span className={motionStyles.grow} />
              {i.state === "missing" ? (
                <span className={chip("bad")}>chưa chốt</span>
              ) : i.state === "stale" ? (
                <span className={chip("wait")}>có v{i.latest_version}</span>
              ) : (
                <span className={chip("ok")}>đã chốt</span>
              )}
            </div>
            <span className={researchStyles.hint}>
              Bước {i.step}
              {i.version > 0 ? ` · v${i.version}` : ""}
              {i.input === "animation_production" ? "" : " · theo bước 16"}
            </span>
            {i.input === "animation_production" && i.state === "missing" && (
              <Button variant="view" onClick={() => onOpenStep(16)} data-testid="sr-input-open">
                Mở bước 16
              </Button>
            )}
            {i.input === "animation_production" && i.state === "stale" && draft && (
              <Button
                variant="impact"
                disabled={readOnly || review.isPending("refresh")}
                onClick={() => setAsking(true)}
                data-testid="sr-input-use"
              >
                Dùng v{i.latest_version}
              </Button>
            )}
          </div>
        ))}
      </div>
      {!state.can_run && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="sr-run-blocker"
        >
          Chưa chạy được: {state.run_blocker}
        </div>
      )}
      {stale && !draft && state.status === "locked" && (
        <p className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="sr-inputs-stale">
          {stale.file} đã chốt v{stale.latest_version}. Mở khoá để dùng bản mới.
        </p>
      )}
      {chain.length > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="sr-chain">
          {chain.map((c) => (
            <p key={c.text}>{c.text}</p>
          ))}
          <Button variant="view" onClick={() => onOpenStep(16)} data-testid="sr-chain-open">
            Mở bước 16
          </Button>
        </div>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>
            Bắt đầu bước này: ghim bản chốt của bước 16 vào bản nháp shot-review.json và đo từng mp4.
          </span>
          <Button
            variant="primary"
            disabled={readOnly || review.isPending("refresh")}
            onClick={() => void review.refresh()}
            data-testid="sr-start"
          >
            {review.isPending("refresh") ? "Đang tạo và đo…" : "Tạo bản nháp từ input"}
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="sr-refresh-error">
          {error}
        </p>
      )}
      {stale && (
        <FormDialog
          open={asking}
          onClose={() => setAsking(false)}
          title={`Dùng animation-production v${stale.latest_version}?`}
          confirmLabel={`Dùng v${stale.latest_version}`}
          confirmVariant="impact"
          onConfirm={async () => {
            void review.refresh();
          }}
          hasInput={false}
          size="md"
          testId="sr-use-new-dialog"
        >
          <ul className={storyboardStyles.noticeList} data-testid="sr-use-new-impact">
            <li>
              {newer.length > 0
                ? `Có render mới: ${newer.map((s) => `${s.shot_id} v${s.newer_render_version}`).join(", ")}. Các shot đó về “Chưa xem” và được đo lại; issue của chúng giữ nguyên để bạn đối chiếu.`
                : "Danh sách shot theo bản mới."}
            </li>
            <li>Các shot khác giữ nguyên quyết định.</li>
            <li>Nếu bước 18 đã dùng shot-review đã chốt, bước 18 hiện “input đã đổi”.</li>
          </ul>
        </FormDialog>
      )}
    </>
  );
}
