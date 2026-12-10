import { useState } from "react";
import { editFileUrl, type DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { VideoPlayer } from "../VideoPlayer";
import { GATE_STEP, inputText } from "./deliveryModel";

const INPUT_CHIPS = {
  locked: { text: "đã chốt", tone: "ok" },
  missing: { text: "chưa chốt", tone: "bad" },
  not_passed: { text: "chưa đạt", tone: "bad" },
  stale: { text: "đã đổi", tone: "wait" },
} as const;

/**
 * Block 1 of step 21: the pinned inputs and the video that passed QC. While the final QC gate is
 * closed it says why nothing can run and points at step 20.
 */
export function DeliveryInputsBlock({
  delivery,
  state,
  readOnly,
  onOpenStep,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}) {
  const [asking, setAsking] = useState(false);
  const finalQc = state.inputs.find((i) => i.input === "final_qc");
  const newer = state.can_run && finalQc?.state === "stale" ? finalQc.latest_version : 0;
  const error = delivery.errorFor("refresh");

  return (
    <>
      <div className={motionStyles.inputs}>
        {state.inputs.map((i) => (
          <div
            key={i.input}
            className={`${motionStyles.input} ${
              i.state === "missing" || i.state === "not_passed"
                ? motionStyles.inputMissing
                : i.state === "stale"
                  ? motionStyles.inputStale
                  : ""
            }`}
            data-testid={`dl-input-${i.input}`}
          >
            <div className={motionStyles.row}>
              <strong className={storyboardStyles.mono}>{i.file}</strong>
              <span className={motionStyles.grow} />
              <span className={chip(INPUT_CHIPS[i.state].tone)}>
                {i.state === "stale" && i.latest_version > i.version ? `có v${i.latest_version}` : INPUT_CHIPS[i.state].text}
              </span>
            </div>
            <span className={researchStyles.hint}>{inputText(i, state)}</span>
          </div>
        ))}
      </div>
      {!state.can_run && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="dl-run-blocker"
        >
          <p>Chưa chạy được: {state.run_blocker}</p>
          <div>
            <Button variant="view" onClick={() => onOpenStep(GATE_STEP)} data-testid="dl-blocker-open">
              Mở bước {GATE_STEP}
            </Button>
          </div>
        </div>
      )}
      {newer > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="dl-inputs-stale">
          <p>
            final-qc đã chốt v{newer}. Gói và bản chốt hiện có vẫn được giữ;{" "}
            {state.status === "draft" ? "dùng bản mới rồi xuất lại gói." : "mở khoá ở khối Chốt để dùng bản mới."}
          </p>
          {state.status === "draft" && (
            <div>
              <Button variant="impact" disabled={readOnly} onClick={() => setAsking(true)} data-testid="dl-input-use">
                Dùng v{newer}
              </Button>
            </div>
          )}
        </div>
      )}
      {state.video && (
        <div className={researchStyles.body} data-testid="dl-video-block">
          <span className={researchStyles.hint}>
            Video đã qua QC: <span className={storyboardStyles.mono}>{state.video.path}</span> ·{" "}
            {seconds(state.video.duration_seconds)}
          </span>
          <VideoPlayer videoSrc={editFileUrl(state.video.url)} />
        </div>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>Bắt đầu bước này: ghim final-qc đã chốt và tạo bản nháp bàn giao.</span>
          <Button
            variant="primary"
            disabled={readOnly || delivery.isPending("refresh")}
            onClick={() => void delivery.start()}
            data-testid="dl-start"
          >
            {delivery.isPending("refresh") ? "Đang tạo…" : "Tạo bản nháp từ input"}
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="dl-refresh-error">
          {error}
        </p>
      )}
      <FormDialog
        open={asking}
        onClose={() => setAsking(false)}
        title={`Dùng final-qc v${newer}?`}
        confirmLabel={`Dùng v${newer}`}
        confirmVariant="impact"
        onConfirm={delivery.refresh}
        hasInput={false}
        testId="dl-use-new-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>Metadata được giữ nhưng phải duyệt lại.</li>
          <li>Dòng ghi công thêm và chữ phụ đề đã sửa được giữ theo câu; câu không còn trong video mới bị bỏ.</li>
          <li>Khung thumbnail trở về mặc định nếu video đổi.</li>
          <li>Gói đã xuất thành “cũ” và phải xuất lại.</li>
        </ul>
      </FormDialog>
    </>
  );
}
