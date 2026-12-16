import { useState } from "react";
import { editFileUrl, type DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { seconds } from "../animationproduction/animationModel";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { VideoPlayer } from "../VideoPlayer";
import { FormDialog } from "../visualplan/PlanDialogs";
import { GATE_STEP, exportRunning, publishing } from "./deliveryModel";

/**
 * The top of step 21: the video that passed the final QC. While the QC gate is closed it says why
 * and points at step 20; before the first draft it starts one; when a newer final QC is locked it
 * offers to move to it.
 */
export function DeliveryVideoBlock({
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
  const newer = state.can_run ? state.newer_final_qc : 0;
  const delivered = state.status === "locked";
  const error = delivery.errorFor("refresh");

  return (
    <div className={researchStyles.body} data-testid="dl-video-block">
      {!state.can_run && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} role="status" data-testid="dl-run-blocker">
          <p>Chưa chạy được: {state.run_blocker}</p>
          <div>
            <Button variant="view" onClick={() => onOpenStep(GATE_STEP)} data-testid="dl-blocker-open">
              Mở bước {GATE_STEP}
            </Button>
          </div>
        </div>
      )}
      {newer > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="dl-newer-qc">
          <p>
            QC cuối đã chốt v{newer}; {delivered ? `bản bàn giao v${state.locked_version}` : "bản nháp"} đang dùng video của
            final-qc v{state.final_qc_version}.
          </p>
          <div>
            <Button
              variant="impact"
              disabled={readOnly || exportRunning(state) || publishing(state)}
              onClick={() => setAsking(true)}
              data-testid="dl-use-newer"
            >
              Dùng v{newer}
            </Button>
          </div>
        </div>
      )}
      {state.video && (
        <>
          <span className={researchStyles.hint}>
            Video đã qua QC (final-qc v{state.final_qc_version}): <span className={storyboardStyles.mono}>{state.video.path}</span> ·{" "}
            {seconds(state.video.duration_seconds)}
          </span>
          <VideoPlayer videoSrc={editFileUrl(state.video.url)} />
        </>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>Bắt đầu: lấy video đã qua QC cuối và tạo bản nháp bàn giao.</span>
          <Button
            variant="primary"
            disabled={readOnly}
            loading={delivery.isPending("refresh")}
            onClick={() => void delivery.start()}
            data-testid="dl-start"
          >
            Tạo bản nháp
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
        title={`Dùng video của final-qc v${newer}?`}
        confirmLabel={`Dùng v${newer}`}
        confirmVariant="impact"
        onConfirm={delivery.refresh}
        hasInput={false}
        testId="dl-use-newer-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          {delivered && (
            <li>
              Tạo bản nháp v{state.locked_version + 1}; bản bàn giao v{state.locked_version} và gói của nó giữ nguyên.
            </li>
          )}
          <li>Tiêu đề, mô tả, tag, dòng ghi công và chữ phụ đề đã sửa được giữ; câu không còn trong video mới bị bỏ.</li>
          <li>Khung thumbnail trở về mặc định nếu video đổi.</li>
          <li>Lần đăng sau tự xuất gói mới trước rồi mới tải lên YouTube.</li>
        </ul>
      </FormDialog>
    </div>
  );
}
