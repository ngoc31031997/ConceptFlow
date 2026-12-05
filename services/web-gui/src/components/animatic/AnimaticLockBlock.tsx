import { useState } from "react";
import {
  animaticReviewDocumentUrl,
  type AnimaticDecision,
  type AnimaticState,
} from "../../api/client";
import type { AnimaticReviewControls } from "../../hooks/useAnimaticReview";
import glass from "../../styles/glass.module.css";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { AnimaticCheckRow } from "./AnimaticChecksBlock";
import { DECISION_CHECK_CODES } from "./animaticModel";
import styles from "./animatic.module.css";

/** The two choices of the pre-production gate, in the order the screen shows them. */
const DECISIONS: { value: AnimaticDecision; label: string }[] = [
  { value: "approve", label: "Duyệt tiền kỳ" },
  { value: "revise", label: "Cần sửa" },
];

/** The file name animatic-review.json downloads under. */
const DOCUMENT_FILE = "animatic-review.json";

/** The props of AnimaticLockBlock. */
export interface AnimaticLockBlockProps {
  animatic: AnimaticReviewControls;
  state: AnimaticState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
  /** Opens step 15; offered only while the newest locked version approves. */
  onNext: () => void;
}

/** A date and time of the server, in the Creator's words. */
function when(iso: string | null): string {
  return iso ? new Date(iso).toLocaleString("vi-VN") : "";
}

/**
 * Block 5 of step 14: the pre-production decision ("Duyệt tiền kỳ" or "Cần sửa"), the download
 * of animatic-review.json, the lock with its impact, and the unlock of a locked version. Only a
 * locked version that approves opens step 15; one locked with "Cần sửa" says what to do next.
 */
export function AnimaticLockBlock({
  animatic,
  state,
  projectId,
  readOnly,
  onLockChanged,
  onNext,
}: AnimaticLockBlockProps) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";
  const isLocked = state.status === "locked";
  const next = state.locked_version + 1;
  const decision = state.document?.decision ?? null;
  const approval = state.document?.approval ?? null;
  const decisionChecks = state.checks.filter((c) => DECISION_CHECK_CODES.has(c.code));
  const decisionError = animatic.errorFor("decision");

  return (
    <>
      <fieldset className={styles.gate} role="radiogroup" data-testid="an-decision">
        <legend>Quyết định</legend>
        {DECISIONS.map((d) => (
          <label key={d.value}>
            <input
              type="radio"
              name="animatic-decision"
              value={d.value}
              checked={decision === d.value}
              disabled={readOnly || !isDraft || animatic.isPending("decision")}
              onChange={() => void animatic.setDecision(d.value)}
              data-testid={`an-decision-${d.value}`}
            />
            {d.label}
          </label>
        ))}
      </fieldset>
      <p className={researchStyles.hint}>
        Duyệt ghi người duyệt và thời điểm vào{" "}
        <span className={storyboardStyles.mono}>approval</span>; chỉ khi duyệt thì bước 15 mới mở.
      </p>
      {decisionError && (
        <p className={researchStyles.error} role="alert">
          {decisionError}
        </p>
      )}
      {isDraft && decisionChecks.length > 0 && (
        <div className={researchStyles.body} data-testid="an-decision-checks">
          {decisionChecks.map((c, i) => (
            <AnimaticCheckRow
              key={`${c.code}-${c.issue_id}-${i}`}
              check={c}
              testId={`an-decision-check-${i}`}
            />
          ))}
        </div>
      )}
      {isLocked && decision === "approve" && approval && (
        <p className={storyboardStyles.notice} data-testid="an-approval">
          Đã duyệt tiền kỳ ở v{state.locked_version} · {approval.approved_by} ·{" "}
          {when(approval.approved_at)}
          {approval.note ? ` · ${approval.note}` : ""}
        </p>
      )}
      {isLocked && !state.can_continue && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          role="status"
          data-testid="an-revise-notice"
        >
          Tiền kỳ chưa duyệt. Sửa theo vấn đề rồi mở khoá để duyệt lại.
        </p>
      )}
      {isDraft && state.blockers.length > 0 && (
        <ul className={storyboardStyles.noticeList} data-testid="an-blockers">
          {state.blockers.map((b) => (
            <li key={b}>{b}</li>
          ))}
        </ul>
      )}
      <div className={motionStyles.bar}>
        {state.status === "empty" ? (
          <Button variant="ghost" disabled data-testid="an-download">
            Tải {DOCUMENT_FILE}
          </Button>
        ) : (
          <a
            className={`${glass.ghostBtn} ${styles.download}`}
            href={animaticReviewDocumentUrl(projectId, isDraft ? { draft: true } : {})}
            download={DOCUMENT_FILE}
            data-testid="an-download"
          >
            Tải {DOCUMENT_FILE}
            {isDraft ? " (bản nháp)" : ""}
          </a>
        )}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span
            className={`${researchStyles.chip} ${state.can_continue ? researchStyles.chipOk : researchStyles.chipWait}`}
            data-testid="an-locked"
          >
            Đã chốt v{state.locked_version}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {isLocked ? (
          <>
            <Button
              variant="impact"
              disabled={readOnly}
              onClick={() => setUnlocking(true)}
              data-testid="an-unlock"
            >
              Mở khoá để sửa
            </Button>
            {state.can_continue && (
              <Button variant="primary" onClick={onNext} data-testid="an-lock-next">
                Sang bước 15
              </Button>
            )}
          </>
        ) : (
          <Button
            variant={state.locked_version > 0 ? "impact" : "primary"}
            disabled={readOnly || !isDraft || !state.can_lock}
            onClick={() => {
              setNote("");
              setLocking(true);
            }}
            data-testid="an-lock"
          >
            Chốt animatic-review v{next}
          </Button>
        )}
      </div>
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt animatic-review v${next}?`}
        confirmLabel={`Chốt v${next}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          await animatic.lock(note.trim());
          onLockChanged();
        }}
        testId="an-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="an-lock-note"
        />
        <ul className={storyboardStyles.noticeList} data-testid="an-lock-impact">
          <li>Tạo bản cố định v{next} của animatic-review.json.</li>
          {decision === "approve" && (
            <li>
              Quyết định “Duyệt tiền kỳ”: ghi người duyệt và thời điểm vào approval; bước 15 mở và
              dùng bản này.
            </li>
          )}
          {decision === "revise" && (
            <li>Quyết định “Cần sửa”: bước 15 vẫn khoá cho tới khi một bản chốt duyệt tiền kỳ.</li>
          )}
          {state.warning_count > 0 && (
            <li>{state.warning_count} cảnh báo còn lại chỉ hiện trên màn, không ghi vào file.</li>
          )}
          {state.locked_version > 0 && (
            <li>Bước nào đã dùng v{state.locked_version} sẽ hiện “input đã đổi”.</li>
          )}
        </ul>
      </FormDialog>
      <FormDialog
        open={unlocking}
        onClose={() => setUnlocking(false)}
        title="Mở khoá animatic-review để sửa?"
        confirmLabel="Mở khoá"
        confirmVariant="impact"
        onConfirm={async () => {
          await animatic.unlock();
          onLockChanged();
        }}
        hasInput={false}
        size="sm"
        testId="an-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList} data-testid="an-unlock-impact">
          <li>
            Tạo bản nháp v{state.locked_version + 1} chép từ bản chốt v{state.locked_version}; quyết
            định duyệt được xoá, chọn lại trước khi chốt.
          </li>
          {state.can_continue ? (
            <li>
              Bước 15 trở đi vẫn đọc v{state.locked_version} cho tới khi bạn chốt lại; lúc đó chúng
              hiện “input đã đổi”.
            </li>
          ) : (
            <li>Bước 15 vẫn khoá cho tới khi một bản chốt duyệt tiền kỳ.</li>
          )}
        </ul>
      </FormDialog>
    </>
  );
}
