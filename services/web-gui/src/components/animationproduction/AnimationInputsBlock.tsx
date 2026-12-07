import { useState } from "react";
import type { AnimationInputView, AnimationProductionState } from "../../api/client";
import type { AnimationProductionControls } from "../../hooks/useAnimationProduction";
import { visualErrorText } from "../../hooks/useVisualConcept";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";

interface InputsProps {
  animation: AnimationProductionControls;
  state: AnimationProductionState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}

/** The first characters of the kit's hash, enough to tell two kits apart. */
const HASH_CHARS = 8;

function shown(input: AnimationInputView, value: string): string {
  return input.input === "kit" ? value.slice(0, HASH_CHARS) : value;
}

/** What a box says of the version in use. */
function inUse(i: AnimationInputView): string {
  const where = i.step > 0 ? `Bước ${i.step}` : "Cài đặt dự án";
  if (i.version > 0) return `${where} · v${i.version}`;
  return i.value ? `${where} · ${shown(i, i.value)}` : where;
}

function newest(i: AnimationInputView): string {
  return i.latest_version > 0 ? `v${i.latest_version}` : shown(i, i.latest_value);
}

/**
 * Block 1 of step 16: the inputs the draft pins, each with its state. A missing one offers "Mở bước
 * N"; a newer one offers "Dùng bản mới" with its impact first. With no draft yet the block starts
 * the step.
 */
export function AnimationInputsBlock({ animation, state, readOnly, onOpenStep }: InputsProps) {
  const [asking, setAsking] = useState(false);
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<string | null>(null);
  const missing = state.inputs.filter((i) => i.state === "missing");
  const stale = state.inputs.filter((i) => i.state === "stale");
  const draft = state.status === "draft";
  const rendered = state.shots.some((s) => s.version > 0);
  /** A motion spec newer than the one the asset production was locked from is fixed upstream. */
  const chainOutdated =
    !state.can_run && missing.length === 0 && stale.some((i) => i.input === "motion_spec");

  async function start() {
    setStarting(true);
    setStartError(null);
    try {
      await animation.refresh();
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
          <div
            key={i.input}
            className={`${motionStyles.input} ${i.state === "missing" ? motionStyles.inputMissing : i.state === "stale" ? motionStyles.inputStale : ""}`}
            data-testid={`an-input-${i.input}`}
          >
            <div className={motionStyles.row}>
              <strong className={storyboardStyles.mono}>{i.file}</strong>
              <span className={motionStyles.grow} />
              {i.state === "missing" ? (
                <span className={`${researchStyles.chip} ${storyboardStyles.tagBad}`}>
                  chưa chốt
                </span>
              ) : i.state === "stale" ? (
                <span className={`${researchStyles.chip} ${researchStyles.chipWait}`}>
                  có {newest(i)}
                </span>
              ) : (
                <span className={`${researchStyles.chip} ${researchStyles.chipOk}`}>đã chốt</span>
              )}
            </div>
            <span className={researchStyles.hint}>{inUse(i)}</span>
            {i.state === "missing" && i.step > 0 && (
              <Button
                variant="view"
                onClick={() => onOpenStep(i.step)}
                data-testid={`an-input-open-${i.input}`}
              >
                Mở bước {i.step}
              </Button>
            )}
            {i.state === "stale" && draft && state.can_run && (
              <Button
                variant={rendered ? "impact" : "primary"}
                disabled={readOnly}
                onClick={() => setAsking(true)}
                data-testid={`an-input-use-${i.input}`}
              >
                Dùng bản mới
              </Button>
            )}
          </div>
        ))}
      </div>
      {!state.can_run && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="an-run-blocker"
        >
          Chưa chạy được: {state.run_blocker}
          {chainOutdated && (
            <div className={researchStyles.actions}>
              {[14, 15].map((step) => (
                <Button
                  key={step}
                  variant="view"
                  onClick={() => onOpenStep(step)}
                  data-testid={`an-chain-open-${step}`}
                >
                  Mở bước {step}
                </Button>
              ))}
            </div>
          )}
        </div>
      )}
      {stale.length > 0 && state.can_run && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          data-testid="an-inputs-stale"
        >
          {stale.map((i) => i.file).join(", ")} đã đổi sau khi bước này ghim.{" "}
          {draft
            ? "Bấm “Dùng bản mới” rồi dựng lại các shot bị ảnh hưởng."
            : "Mở khoá để dùng bản mới."}
        </p>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>
            Bắt đầu bước này: ghim các input đã chốt vào bản nháp v1 của animation-production.json.
          </span>
          <Button
            variant="primary"
            disabled={readOnly || starting}
            onClick={() => void start()}
            data-testid="an-start"
          >
            {starting ? "Đang tạo…" : "Tạo bản nháp từ input"}
          </Button>
        </div>
      )}
      {startError && (
        <p className={researchStyles.error} role="alert" data-testid="an-start-error">
          {startError}
        </p>
      )}
      <FormDialog
        open={asking}
        onClose={() => setAsking(false)}
        title="Dùng bản input mới?"
        confirmLabel="Dùng bản mới"
        confirmVariant={rendered ? "impact" : "primary"}
        onConfirm={animation.refresh}
        hasInput={false}
        size="md"
        testId="an-use-new-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          {stale.map((i) => (
            <li key={i.input}>
              <span className={storyboardStyles.mono}>{i.file}</span>:{" "}
              {i.version > 0 ? `v${i.version}` : shown(i, i.value)} → {newest(i)}
            </li>
          ))}
        </ul>
        <div className={storyboardStyles.notice} data-testid="an-use-new-impact">
          <strong>Ảnh hưởng:</strong>
          <ul className={storyboardStyles.noticeList}>
            <li>Danh sách shot theo motion-spec mới; shot bị bỏ mất khỏi bản nháp.</li>
            <li>Timeline, ghi chú và bản render của các shot còn lại được giữ.</li>
            <li>Máy kiểm đánh dấu shot cần xác nhận lại hoặc render lại.</li>
          </ul>
        </div>
      </FormDialog>
    </>
  );
}
