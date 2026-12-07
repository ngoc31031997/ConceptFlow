import { useState } from "react";
import type { AnimaticInputView, AnimaticState } from "../../api/client";
import type { AnimaticReviewControls } from "../../hooks/useAnimaticReview";
import { visualErrorText } from "../../hooks/useVisualConcept";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { REFRESHABLE_INPUTS, documentInputs, fileName, voiceBox } from "./animaticModel";

/** The step that locks motion-spec.json, which also decides the storyboard and script versions. */
const MOTION_STEP = 13;

/** The props of AnimaticInputsBlock. */
export interface AnimaticInputsBlockProps {
  animatic: AnimaticReviewControls;
  state: AnimaticState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
}

/**
 * Block 1 of step 14: the four locked documents the draft pins and the narration voice-over,
 * each with its state. A missing document offers "Mở bước N"; a newer motion-spec or visual
 * concept offers "Dùng v{n}" (with its impact first); a newer storyboard or script sends the
 * Creator to step 13, whose motion-spec decides them. With no draft yet the block starts the step.
 */
export function AnimaticInputsBlock({
  animatic,
  state,
  readOnly,
  onOpenStep,
}: AnimaticInputsBlockProps) {
  const [asking, setAsking] = useState(false);
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<string | null>(null);
  const docs = documentInputs(state);
  const voice = voiceBox(state);
  const missing = docs.filter((i) => i.state === "missing");
  const draft = state.status === "draft";
  const staleRefreshable = draft
    ? docs.filter((i) => i.state === "stale" && REFRESHABLE_INPUTS.has(i.input))
    : [];
  const staleUpstream = draft
    ? docs.filter((i) => i.state === "stale" && !REFRESHABLE_INPUTS.has(i.input))
    : [];
  const built = state.document?.animatic ?? null;

  async function start() {
    setStarting(true);
    setStartError(null);
    try {
      await animatic.refresh();
    } catch (err) {
      setStartError(visualErrorText(err));
    } finally {
      setStarting(false);
    }
  }

  return (
    <>
      <div className={motionStyles.inputs}>
        {docs.map((i) => (
          <DocumentBox
            key={i.input}
            input={i}
            draft={draft}
            readOnly={readOnly}
            useNewVariant={built ? "impact" : "primary"}
            onUseNew={() => setAsking(true)}
            onOpenStep={onOpenStep}
          />
        ))}
        {voice && <VoiceBox voice={voice} />}
      </div>
      {missing.length > 0 && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          data-testid="an-inputs-missing"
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
      {staleRefreshable.length > 0 && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          data-testid="an-inputs-stale"
        >
          {staleRefreshable.map((i) => i.file).join(", ")} đã chốt bản mới sau khi bước này chạy.
          Bấm “Dùng bản mới” để ghim bản mới; vấn đề và quyết định đang có được giữ đến khi anh sửa.
        </p>
      )}
      {staleUpstream.length > 0 && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          data-testid="an-inputs-upstream"
        >
          {staleUpstream.map((i) => i.file).join(", ")} có bản chốt mới hơn bản motion-spec đang
          dùng. Chốt lại motion-spec ở bước {MOTION_STEP} để animatic theo bản mới.
        </p>
      )}
      {voice?.state === "reading" && (
        <p className={storyboardStyles.notice} role="status" data-testid="an-voice-reading">
          Đang tạo giọng đọc {voice.lines_ready ?? 0}/{voice.lines_total ?? 0} câu; màn tự cập nhật
          khi đọc xong.
        </p>
      )}
      {draft && voice?.state === "missing" && (voice.lines_total ?? 0) > 0 && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          data-testid="an-voice-missing"
        >
          Giọng đọc thiếu {(voice.lines_total ?? 0) - (voice.lines_ready ?? 0)} câu. Bấm “Đọc câu
          còn thiếu” ở khối Animatic trước khi dựng.
        </p>
      )}
      {state.status === "empty" && missing.length === 0 && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>
            Bắt đầu bước này: ghim các input đã chốt vào bản nháp v1 của animatic-review.json.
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
        confirmVariant={built ? "impact" : "primary"}
        onConfirm={animatic.refresh}
        hasInput={false}
        size="md"
        testId="an-use-new-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          {staleRefreshable.map((i) => (
            <li key={i.input}>
              <span className={storyboardStyles.mono}>{i.file}</span>: v{i.version} → v
              {i.latest_version}
            </li>
          ))}
        </ul>
        <div className={storyboardStyles.notice} data-testid="an-use-new-impact">
          <strong>Ảnh hưởng:</strong>
          <ul className={storyboardStyles.noticeList}>
            {built && (
              <li>
                Animatic{" "}
                <span className={storyboardStyles.mono}>{fileName(built.animatic_path)}</span> dựng
                từ bản cũ: cần dựng lại.
              </li>
            )}
            <li>
              Vấn đề và quyết định đang có được giữ; vấn đề trỏ shot không còn trong bản mới sẽ hiện
              ở máy kiểm.
            </li>
          </ul>
        </div>
      </FormDialog>
    </>
  );
}

interface DocumentBoxProps {
  input: AnimaticInputView;
  draft: boolean;
  readOnly: boolean;
  useNewVariant: "impact" | "primary";
  onUseNew: () => void;
  onOpenStep: (step: number) => void;
}

/** One locked document the draft pins: its file, step, version and state. */
function DocumentBox({
  input: i,
  draft,
  readOnly,
  useNewVariant,
  onUseNew,
  onOpenStep,
}: DocumentBoxProps) {
  const stale = i.state === "stale";
  return (
    <div
      className={`${motionStyles.input} ${i.state === "missing" ? motionStyles.inputMissing : stale ? motionStyles.inputStale : ""}`}
      data-testid={`an-input-${i.input}`}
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
        <Button
          variant="view"
          onClick={() => onOpenStep(i.step)}
          data-testid={`an-input-open-${i.input}`}
        >
          Mở bước {i.step}
        </Button>
      )}
      {stale && draft && REFRESHABLE_INPUTS.has(i.input) && (
        <Button
          variant={useNewVariant}
          disabled={readOnly}
          onClick={onUseNew}
          data-testid={`an-input-use-${i.input}`}
        >
          Dùng v{i.latest_version}
        </Button>
      )}
      {stale && draft && !REFRESHABLE_INPUTS.has(i.input) && (
        <Button
          variant="view"
          onClick={() => onOpenStep(MOTION_STEP)}
          data-testid={`an-input-open-${i.input}`}
        >
          Mở bước {MOTION_STEP}
        </Button>
      )}
    </div>
  );
}

/**
 * The narration voice-over: how many lines have a voice file and the voice they are read with.
 * Reading the lines is started from the Animatic block, next to the build it feeds.
 */
function VoiceBox({ voice }: { voice: AnimaticInputView }) {
  const ready = voice.lines_ready ?? 0;
  const total = voice.lines_total ?? 0;
  const chip =
    voice.state === "ready" ? (
      <span className={`${researchStyles.chip} ${researchStyles.chipOk}`}>
        đủ {ready}/{total} câu
      </span>
    ) : voice.state === "reading" ? (
      <span className={`${researchStyles.chip} ${researchStyles.chipRun}`}>
        đang đọc {ready}/{total}
      </span>
    ) : (
      <span className={`${researchStyles.chip} ${storyboardStyles.tagBad}`}>
        {total > 0 ? `thiếu ${total - ready} câu` : "chưa có câu"}
      </span>
    );
  return (
    <div
      className={`${motionStyles.input} ${voice.state === "missing" ? motionStyles.inputMissing : ""}`}
      data-testid={`an-input-${voice.input}`}
    >
      <div className={motionStyles.row}>
        <strong className={storyboardStyles.mono}>{voice.file}</strong>
        <span className={motionStyles.grow} />
        {chip}
      </div>
      <span className={researchStyles.hint}>
        Bước {voice.step} · giọng đọc · {ready}/{total} câu
        {voice.voice_id ? ` · ${voice.voice_id}` : ""}
      </span>
    </div>
  );
}
