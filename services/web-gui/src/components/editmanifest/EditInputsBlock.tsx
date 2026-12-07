import { useState } from "react";
import type { EditInputName, EditManifestState } from "../../api/client";
import type { EditManifestControls } from "../../hooks/useEditManifest";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { buildRunning } from "./editModel";

/** The step whose pin a box follows, and the step that has to lock again when a newer version exists. */
const CHAIN: Record<Exclude<EditInputName, "shot_review">, { follows: number; fixAt: number }> = {
  animation_production: { follows: 17, fixAt: 17 },
  motion_spec: { follows: 16, fixAt: 16 },
  script: { follows: 13, fixAt: 13 },
};

/** Block 1 of step 18: the pinned inputs. Only the shot review is chosen here; the others follow it. */
export function EditInputsBlock({
  edit,
  state,
  readOnly,
  onOpenStep,
}: {
  edit: EditManifestControls;
  state: EditManifestState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}) {
  const [asking, setAsking] = useState(false);
  const [keep, setKeep] = useState(true);
  const review = state.inputs.find((i) => i.input === "shot_review");
  const stale = review?.state === "stale" ? review : null;
  const chain = state.checks.filter((c) => c.code === "ED-CHAIN");
  const fixSteps = [
    ...new Set(state.inputs.flatMap((i) => (i.input !== "shot_review" && i.state === "stale" ? [CHAIN[i.input].fixAt] : []))),
  ];
  const draft = state.status === "draft";
  const error = edit.errorFor("refresh");

  return (
    <>
      <div className={motionStyles.inputs}>
        {state.inputs.map((i) => (
          <div
            key={i.input}
            className={`${motionStyles.input} ${i.state === "missing" ? motionStyles.inputMissing : i.state === "stale" ? motionStyles.inputStale : ""}`}
            data-testid={`ed-input-${i.input}`}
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
              {i.input === "shot_review" ? "" : ` · theo bước ${CHAIN[i.input].follows}`}
            </span>
            {i.input === "shot_review" && i.state === "missing" && (
              <Button variant="view" onClick={() => onOpenStep(17)} data-testid="ed-input-open">
                Mở bước 17
              </Button>
            )}
            {i.input === "shot_review" && i.state === "stale" && draft && (
              <Button
                variant="impact"
                disabled={readOnly || buildRunning(state)}
                onClick={() => {
                  setKeep(true);
                  setAsking(true);
                }}
                data-testid="ed-input-use"
              >
                Dùng v{i.latest_version}
              </Button>
            )}
          </div>
        ))}
      </div>
      {!state.can_run && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} role="status" data-testid="ed-run-blocker">
          Chưa chạy được: {state.run_blocker}
        </div>
      )}
      {stale && state.status === "locked" && (
        <p className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="ed-inputs-stale">
          {stale.file} đã chốt v{stale.latest_version}. Mở khoá để dùng bản mới.
        </p>
      )}
      {fixSteps.length > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="ed-chain">
          {chain.map((c) => (
            <p key={c.text}>{c.text}</p>
          ))}
          {fixSteps.map((step) => (
            <Button key={step} variant="view" onClick={() => onOpenStep(step)} data-testid={`ed-chain-open-${step}`}>
              Mở bước {step}
            </Button>
          ))}
        </div>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>
            Bắt đầu bước này: ghim shot-review đã chốt và dựng timeline từ các shot của bước 16.
          </span>
          <Button
            variant="primary"
            disabled={readOnly || edit.isPending("refresh")}
            onClick={() => void edit.start()}
            data-testid="ed-start"
          >
            {edit.isPending("refresh") ? "Đang tạo…" : "Tạo bản nháp từ input"}
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="ed-refresh-error">
          {error}
        </p>
      )}
      {stale && (
        <FormDialog
          open={asking}
          onClose={() => setAsking(false)}
          title={`Dùng shot-review v${stale.latest_version}?`}
          confirmLabel={`Dùng v${stale.latest_version}`}
          confirmVariant="impact"
          onConfirm={() => edit.refresh(keep)}
          testId="ed-use-new-dialog"
        >
          <label className={motionStyles.row}>
            <input type="checkbox" checked={keep} onChange={(e) => setKeep(e.target.checked)} />
            Giữ chuyển cảnh bạn đã sửa tay
          </label>
          <ul className={storyboardStyles.noticeList}>
            <li>Timeline được dựng lại theo chuỗi mà shot-review v{stale.latest_version} ghim.</li>
            <li>Lượt duyệt picture lock bị bỏ; phần timeline đổi thì phải dựng lại.</li>
          </ul>
        </FormDialog>
      )}
    </>
  );
}
