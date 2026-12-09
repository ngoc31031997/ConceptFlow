import { useState } from "react";
import { soundFileUrl, type FinalQcInputView, type FinalQcState } from "../../api/client";
import type { FinalQcControls } from "../../hooks/useFinalQc";
import { seconds, when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { INPUT_FIX_STEP, VIDEO_ID, hasCheck, measureRunning } from "./finalQcModel";
import styles from "./finalQc.module.css";

/** The line under an input's name: its step and version. */
function versionText(i: FinalQcInputView): string {
  if (i.input === "platform_spec") return "Dự án · cài đặt chất lượng render và định dạng video";
  return `Bước ${i.step}${i.version > 0 ? ` · v${i.version}` : ""}`;
}

/** The standing of the newest measurement of the final video. */
function MeasureLine({ state }: { state: FinalQcState }) {
  const m = state.measure;
  if (!m) return <span className={researchStyles.hint}>Chưa đo video cuối.</span>;
  if (m.status === "ready") {
    return (
      <span className={researchStyles.hint} data-testid="fq-measure-line">
        Lượt đo #{m.measure_no} xong{m.finished_at ? ` lúc ${when(m.finished_at)}` : ""}.
      </span>
    );
  }
  if (m.status === "failed") {
    return (
      <span className={researchStyles.error} role="alert" data-testid="fq-measure-line">
        Lượt đo #{m.measure_no} lỗi: {m.error}
      </span>
    );
  }
  if (m.status === "cancelled") {
    return (
      <span className={researchStyles.hint} data-testid="fq-measure-line">
        Lượt đo #{m.measure_no} đã huỷ.
      </span>
    );
  }
  return (
    <span className={chip("run")} data-testid="fq-measure-line">
      Đang đo video cuối · lượt #{m.measure_no}
    </span>
  );
}

/**
 * Block 1 of step 20: the pinned inputs, the final video under check and its measurement. The
 * sound mix and the platform spec are renewed here; a document further up the chain is renewed at
 * its own step.
 */
export function FinalQcInputsBlock({
  qc,
  state,
  readOnly,
  onOpenStep,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}) {
  const [asking, setAsking] = useState<FinalQcInputView | null>(null);
  const draft = state.status === "draft";
  const sound = state.inputs.find((i) => i.input === "sound_mix");
  const chainSteps = [
    ...new Set(
      state.inputs.flatMap((i) => {
        const step = INPUT_FIX_STEP[i.input];
        return step !== undefined && i.state === "stale" ? [step] : [];
      }),
    ),
  ];
  const chainTexts = state.checks.filter((c) => c.code === "FQ-CHAIN");
  const running = measureRunning(state);
  const error = qc.errorFor("refresh") ?? qc.errorFor("measure");

  return (
    <>
      <div className={motionStyles.inputs}>
        {state.inputs.map((i) => (
          <div
            key={i.input}
            className={`${motionStyles.input} ${i.state === "missing" ? motionStyles.inputMissing : i.state === "stale" ? motionStyles.inputStale : ""}`}
            data-testid={`fq-input-${i.input}`}
          >
            <div className={motionStyles.row}>
              <strong className={storyboardStyles.mono}>{i.file}</strong>
              <span className={motionStyles.grow} />
              {i.state === "missing" ? (
                <span className={chip("bad")}>chưa chốt</span>
              ) : i.state === "stale" ? (
                <span className={chip("wait")}>{i.input === "platform_spec" ? "đã đổi" : `có v${i.latest_version}`}</span>
              ) : (
                <span className={chip("ok")}>{i.input === "platform_spec" ? "khớp" : "đã chốt"}</span>
              )}
            </div>
            <span className={researchStyles.hint}>{versionText(i)}</span>
            {i.input === "sound_mix" && i.state === "missing" && (
              <Button variant="view" onClick={() => onOpenStep(19)} data-testid="fq-input-open">
                Mở bước 19
              </Button>
            )}
            {(i.input === "sound_mix" || i.input === "platform_spec") && i.state === "stale" && draft && (
              <Button
                variant="impact"
                disabled={readOnly || running}
                onClick={() => setAsking(i)}
                data-testid={`fq-input-use-${i.input}`}
              >
                {i.input === "sound_mix" ? `Dùng v${i.latest_version}` : "Dùng thông số mới"}
              </Button>
            )}
          </div>
        ))}
      </div>
      {!state.can_run && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="fq-run-blocker"
        >
          <p>Chưa chạy được: {state.run_blocker}</p>
          <div>
            <Button variant="view" onClick={() => onOpenStep(19)} data-testid="fq-blocker-open">
              Mở bước 19
            </Button>
          </div>
        </div>
      )}
      {sound?.state === "stale" && state.status === "locked" && (
        <p className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="fq-inputs-stale">
          sound-mix.json đã chốt v{sound.latest_version}. Mở khoá để dùng bản mới.
        </p>
      )}
      {chainSteps.length > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="fq-chain">
          {chainTexts.map((c) => (
            <p key={c.text}>{c.text}</p>
          ))}
          {chainSteps.map((step) => (
            <Button key={step} variant="view" onClick={() => onOpenStep(step)} data-testid={`fq-chain-open-${step}`}>
              Mở bước {step}
            </Button>
          ))}
        </div>
      )}
      {state.video && (
        <div className={researchStyles.body} data-testid="fq-video-block">
          <span className={researchStyles.hint}>
            Video cuối (hình + tiếng):{" "}
            <span className={storyboardStyles.mono}>{state.video.path}</span> · {seconds(state.video.duration_seconds)}
          </span>
          {/* Subtitles are produced at delivery, so there is no caption file yet. */}
          {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
          <video
            id={VIDEO_ID}
            className={styles.video}
            controls
            preload="metadata"
            src={soundFileUrl(state.video.url)}
            data-testid="fq-video"
          />
        </div>
      )}
      {state.status !== "empty" && (
        <div className={motionStyles.bar} data-testid="fq-measure-bar">
          <MeasureLine state={state} />
          <span className={motionStyles.grow} />
          {running && state.measure ? (
            <Button
              variant="danger"
              disabled={readOnly || qc.isPending("measure")}
              onClick={() => void qc.cancelMeasure(state.measure?.measure_no ?? 0)}
              data-testid="fq-measure-cancel"
            >
              Huỷ lượt đo
            </Button>
          ) : (
            <Button
              variant="ghost"
              disabled={readOnly || !draft || !state.can_run || qc.isPending("measure") || hasCheck(state, "FQ-INPUT-STALE")}
              onClick={() => void qc.measure()}
              data-testid="fq-measure"
            >
              {qc.isPending("measure") ? "Đang gửi…" : state.measure ? "Đo lại" : "Đo"}
            </Button>
          )}
        </div>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>
            Bắt đầu bước này: ghim sound-mix đã chốt và đo video cuối.
          </span>
          <Button
            variant="primary"
            disabled={readOnly || qc.isPending("refresh")}
            onClick={() => void qc.start()}
            data-testid="fq-start"
          >
            {qc.isPending("refresh") ? "Đang tạo…" : "Tạo bản nháp từ input"}
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="fq-refresh-error">
          {error}
        </p>
      )}
      {asking && (
        <FormDialog
          open
          onClose={() => setAsking(null)}
          title={asking.input === "sound_mix" ? `Dùng sound-mix v${asking.latest_version}?` : "Dùng thông số nền tảng mới?"}
          confirmLabel={asking.input === "sound_mix" ? `Dùng v${asking.latest_version}` : "Dùng thông số mới"}
          confirmVariant="impact"
          onConfirm={qc.refresh}
          hasInput={false}
          testId="fq-use-new-dialog"
        >
          <ul className={storyboardStyles.noticeList}>
            {asking.input === "sound_mix" ? (
              <>
                <li>Máy đo lại video cuối của bản mới; số đo và kết quả máy kiểm được tính lại.</li>
                <li>Các mục bạn đã tick về “chờ tick” để xem lại video mới; ghi chú được giữ.</li>
                <li>Gợi ý AI được giữ nhưng báo cũ nếu kịch bản đổi. Bước 21 vẫn khoá cho tới khi chốt lại QC.</li>
              </>
            ) : (
              <>
                <li>Ngưỡng kiểm lấy theo cài đặt dự án hiện tại; không cần đo lại vì số đo là số thô.</li>
                <li>Các mục bạn đã tick được giữ.</li>
              </>
            )}
          </ul>
        </FormDialog>
      )}
    </>
  );
}
