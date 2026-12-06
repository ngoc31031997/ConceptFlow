import { useState } from "react";
import type { AssetProductionInputView, AssetProductionState } from "../../api/client";
import type { AssetProductionControls } from "../../hooks/useAssetProduction";
import { visualErrorText } from "../../hooks/useVisualConcept";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { missingInputs, staleInputs } from "./assetProductionModel";

/** The props of AssetProductionInputsBlock. */
export interface AssetProductionInputsBlockProps {
  production: AssetProductionControls;
  state: AssetProductionState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}

/**
 * Block 1 of step 15: the five locked documents the draft pins, each with its state. A missing
 * document offers "Mở bước N"; a newer one offers "Dùng v{n}" with its impact first. With no
 * draft yet the block starts the step. Step 15 is blocked until the animatic review approves.
 */
export function AssetProductionInputsBlock({
  production,
  state,
  readOnly,
  onOpenStep,
}: AssetProductionInputsBlockProps) {
  const [asking, setAsking] = useState(false);
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<string | null>(null);
  const missing = missingInputs(state);
  const stale = staleInputs(state);
  const draft = state.status === "draft";
  const locked = state.status === "locked";
  const anyDone = state.completed_count > 0;

  async function start() {
    setStarting(true);
    setStartError(null);
    try {
      await production.refresh();
    } catch (err) {
      setStartError(visualErrorText(err));
    } finally {
      setStarting(false);
    }
  }

  return (
    <>
      <div className={motionStyles.inputs}>
        {state.inputs.map((i) => (
          <InputBox
            key={i.input}
            input={i}
            draft={draft}
            readOnly={readOnly}
            useNewVariant={anyDone ? "impact" : "primary"}
            onUseNew={() => setAsking(true)}
            onOpenStep={onOpenStep}
          />
        ))}
      </div>
      {missing.length > 0 && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          data-testid="ap-inputs-missing"
        >
          Chưa chạy được:{" "}
          {missing.map((i, n) => (
            <span key={i.input}>
              {n > 0 && "; "}
              <strong className={storyboardStyles.mono}>{i.file}</strong> chưa chốt ở bước {i.step}
            </span>
          ))}
          .
        </p>
      )}
      {missing.length === 0 && state.run_blocker !== "" && state.status !== "locked" && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="ap-run-blocker"
        >
          {state.run_blocker}
        </p>
      )}
      {stale.length > 0 && (draft || locked) && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          data-testid="ap-inputs-stale"
        >
          {stale.map((i) => i.file).join(", ")} đã chốt bản mới sau khi bước này chạy.{" "}
          {draft
            ? "Bấm “Dùng bản mới” để ghim bản mới; các tài nguyên đã hoàn tất vẫn giữ nếu phiên bản code không đổi."
            : "Mở khoá để dùng bản mới."}
        </p>
      )}
      {state.status === "empty" && missing.length === 0 && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>
            Bắt đầu bước này: ghim các input đã chốt vào bản nháp v1 của asset-production.json.
          </span>
          <Button
            variant="primary"
            disabled={readOnly || starting}
            onClick={() => void start()}
            data-testid="ap-start"
          >
            {starting ? "Đang tạo…" : "Tạo bản nháp từ input"}
          </Button>
        </div>
      )}
      {startError && (
        <p className={researchStyles.error} role="alert" data-testid="ap-start-error">
          {startError}
        </p>
      )}
      <FormDialog
        open={asking}
        onClose={() => setAsking(false)}
        title="Dùng bản input mới?"
        confirmLabel="Dùng bản mới"
        confirmVariant={anyDone ? "impact" : "primary"}
        onConfirm={production.refresh}
        hasInput={false}
        size="md"
        testId="ap-use-new-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          {stale.map((i) => (
            <li key={i.input}>
              <span className={storyboardStyles.mono}>{i.file}</span>: v{i.version} → v
              {i.latest_version}
            </li>
          ))}
        </ul>
        <div className={storyboardStyles.notice} data-testid="ap-use-new-impact">
          <strong>Ảnh hưởng:</strong>
          <ul className={storyboardStyles.noticeList}>
            <li>
              Máy kiểm đọc lại code của mọi tài nguyên theo bản mới; lỗi mới (thiếu Part, state,
              lệch phiên bản) hiện ở khối Máy kiểm.
            </li>
            <li>
              Tài nguyên đã hoàn tất mà phiên bản code không đổi giữ “hoàn tất”; tài nguyên không
              còn trong manifest bị bỏ khỏi bản nháp.
            </li>
          </ul>
        </div>
      </FormDialog>
    </>
  );
}

interface InputBoxProps {
  input: AssetProductionInputView;
  draft: boolean;
  readOnly: boolean;
  useNewVariant: "impact" | "primary";
  onUseNew: () => void;
  onOpenStep: (step: number) => void;
}

/** One locked document the draft pins: its file, step, version and state. */
function InputBox({ input: i, draft, readOnly, useNewVariant, onUseNew, onOpenStep }: InputBoxProps) {
  const stale = i.state === "stale";
  return (
    <div
      className={`${motionStyles.input} ${i.state === "missing" ? motionStyles.inputMissing : stale ? motionStyles.inputStale : ""}`}
      data-testid={`ap-input-${i.input}`}
    >
      <div className={motionStyles.row}>
        <strong className={storyboardStyles.mono}>{i.file}</strong>
        <span className={motionStyles.grow} />
        {i.state === "missing" ? (
          <span className={`${researchStyles.chip} ${storyboardStyles.tagBad}`}>chưa chốt</span>
        ) : stale ? (
          <span className={`${researchStyles.chip} ${researchStyles.chipWait}`}>
            có v{i.latest_version}
          </span>
        ) : (
          <span className={`${researchStyles.chip} ${researchStyles.chipOk}`}>đã chốt</span>
        )}
      </div>
      <span className={researchStyles.hint}>
        Bước {i.step}
        {i.version > 0 ? ` · v${i.version}` : ""}
      </span>
      {i.state === "missing" && (
        <Button variant="view" onClick={() => onOpenStep(i.step)} data-testid={`ap-input-open-${i.input}`}>
          Mở bước {i.step}
        </Button>
      )}
      {stale && draft && (
        <Button
          variant={useNewVariant}
          disabled={readOnly}
          onClick={onUseNew}
          data-testid={`ap-input-use-${i.input}`}
        >
          Dùng v{i.latest_version}
        </Button>
      )}
    </div>
  );
}
