import { useState } from "react";
import { soundFileUrl, type SoundInputName, type SoundMixState } from "../../api/client";
import type { SoundMixControls } from "../../hooks/useSoundMix";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { mixRunning } from "./soundModel";

/** The step that has to lock again when a document behind the edit manifest has a newer version. */
const FIX_AT: Record<Exclude<SoundInputName, "edit_manifest">, number> = {
  shot_review: 18,
  animation_production: 17,
  motion_spec: 16,
  script: 13,
};

/** Block 1 of step 19: the pinned inputs. Only the edit manifest is chosen here; the others follow it. */
export function SoundInputsBlock({
  sound,
  state,
  readOnly,
  onOpenStep,
}: {
  sound: SoundMixControls;
  state: SoundMixState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}) {
  const [asking, setAsking] = useState(false);
  const edit = state.inputs.find((i) => i.input === "edit_manifest");
  const stale = edit?.state === "stale" ? edit : null;
  const chain = state.checks.filter((c) => c.code === "SM-CHAIN");
  const fixSteps = [
    ...new Set(
      state.inputs.flatMap((i) => (i.input !== "edit_manifest" && i.state === "stale" ? [FIX_AT[i.input]] : [])),
    ),
  ];
  const draft = state.status === "draft";
  const error = sound.errorFor("refresh");

  return (
    <>
      <div className={motionStyles.inputs}>
        {state.inputs.map((i) => (
          <div
            key={i.input}
            className={`${motionStyles.input} ${i.state === "missing" ? motionStyles.inputMissing : i.state === "stale" ? motionStyles.inputStale : ""}`}
            data-testid={`sm-input-${i.input}`}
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
            </span>
            {i.input === "edit_manifest" && i.state === "missing" && (
              <Button variant="view" onClick={() => onOpenStep(18)} data-testid="sm-input-open">
                Mở bước 18
              </Button>
            )}
            {i.input === "edit_manifest" && i.state === "stale" && draft && (
              <Button
                variant="impact"
                disabled={readOnly || mixRunning(state)}
                onClick={() => setAsking(true)}
                data-testid="sm-input-use"
              >
                Dùng v{i.latest_version}
              </Button>
            )}
          </div>
        ))}
      </div>
      {state.picture_lock && (
        <p className={researchStyles.hint} data-testid="sm-picture-lock">
          Bản dựng hình:{" "}
          <a href={soundFileUrl(state.picture_lock.url)} target="_blank" rel="noreferrer">
            {state.picture_lock.path}
          </a>{" "}
          · {seconds(state.picture_lock.duration_seconds)} · {state.picture_lock.fps} fps
        </p>
      )}
      {!state.can_run && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="sm-run-blocker"
        >
          Chưa chạy được: {state.run_blocker}
        </div>
      )}
      {stale && state.status === "locked" && (
        <p className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="sm-inputs-stale">
          {stale.file} đã chốt v{stale.latest_version}. Mở khoá để dùng bản mới.
        </p>
      )}
      {fixSteps.length > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="sm-chain">
          {chain.map((c) => (
            <p key={c.text}>{c.text}</p>
          ))}
          {fixSteps.map((step) => (
            <Button key={step} variant="view" onClick={() => onOpenStep(step)} data-testid={`sm-chain-open-${step}`}>
              Mở bước {step}
            </Button>
          ))}
        </div>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>
            Bắt đầu bước này: ghim edit-manifest đã chốt và tạo track lời dẫn.
          </span>
          <Button
            variant="primary"
            disabled={readOnly || sound.isPending("refresh")}
            onClick={() => void sound.start()}
            data-testid="sm-start"
          >
            {sound.isPending("refresh") ? "Đang tạo…" : "Tạo bản nháp từ input"}
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="sm-refresh-error">
          {error}
        </p>
      )}
      {stale && (
        <FormDialog
          open={asking}
          onClose={() => setAsking(false)}
          title={`Dùng edit-manifest v${stale.latest_version}?`}
          confirmLabel={`Dùng v${stale.latest_version}`}
          confirmVariant="impact"
          onConfirm={sound.refresh}
          hasInput={false}
          testId="sm-use-new-dialog"
        >
          <ul className={storyboardStyles.noticeList}>
            <li>Track lời dẫn lấy lại từ v{stale.latest_version}; track đã neo vào shot được tính lại thời điểm.</li>
            <li>Track không neo giữ thời điểm cũ và được nhắc kiểm lại nếu timeline đổi.</li>
            <li>Lượt duyệt bản mix bị bỏ; phải mix lại.</li>
          </ul>
        </FormDialog>
      )}
    </>
  );
}
