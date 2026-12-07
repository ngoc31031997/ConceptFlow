import { useState } from "react";
import { shotReviewDocumentUrl, type ShotDecision, type ShotReviewState } from "../../api/client";
import type { ShotReviewControls } from "../../hooks/useShotReview";
import glass from "../../styles/glass.module.css";
import { when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { DECISIONS, chip } from "./shotReviewModel";
import styles from "./shotReview.module.css";

const LEVELS = {
  error: { text: "Lỗi", tone: "bad" },
  pending: { text: "Chưa xong", tone: "wait" },
  warning: { text: "Cảnh báo", tone: "wait" },
} as const;

/** Block 4 of step 17: the deterministic checks. Errors and unfinished work block the lock. */
export function ShotReviewChecksBlock({
  state,
  onReveal,
}: {
  state: ShotReviewState;
  /** Scrolls to the shot card or issue row with the element id. */
  onReveal: (block: "shots" | "issues", elementId: string) => void;
}) {
  if (state.status !== "draft") return <p className={researchStyles.hint}>Máy kiểm chạy trên bản nháp.</p>;
  if (state.checks.length === 0) {
    return (
      <p className={researchStyles.hint} data-testid="sr-checks-clear">
        Không có lỗi hay cảnh báo.
      </p>
    );
  }
  return (
    <div className={researchStyles.body} data-testid="sr-checks">
      {state.checks.map((c, i) => (
        <div key={`${c.code}-${c.shot_id}-${c.issue_id}-${i}`} className={motionStyles.checkRow}>
          <span className={chip(LEVELS[c.level].tone)}>{LEVELS[c.level].text}</span>
          <span className={motionStyles.grow}>
            <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
          </span>
          {(c.issue_id || c.shot_id) && (
            <Button
              variant="view"
              onClick={() =>
                c.issue_id
                  ? onReveal("issues", `sr-issue-${c.issue_id}`)
                  : onReveal("shots", `sr-shot-${c.shot_id}`)
              }
              data-testid={`sr-check-open-${i}`}
            >
              Mở {c.issue_id || c.shot_id}
            </Button>
          )}
        </div>
      ))}
    </div>
  );
}

const DOCUMENTS = ["shot-review.json", "shot-review-log.csv"] as const;

/** Block 5 of step 17: the approval summary, the downloads, the lock and the unlock. */
export function ShotReviewLockBlock({
  review,
  state,
  projectId,
  readOnly,
  onLockChanged,
  onNext,
}: {
  review: ShotReviewControls;
  state: ShotReviewState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
  /** Opens step 18; offered while the newest version is locked. */
  onNext: () => void;
}) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";
  const summary = state.document?.approval_summary;
  const approved = summary?.approved_shots ?? [];

  return (
    <>
      {summary && (
        <dl className={storyboardStyles.kv} data-testid="sr-summary">
          <dt>approval_summary</dt>
          <dd className={motionStyles.row}>
            {(["approve", "revise", "blocked", "pending"] as ShotDecision[]).map((d) => (
              <span key={d} className={chip(DECISIONS[d].tone)}>
                {DECISIONS[d].text} {summary.decision_counts[d]}
              </span>
            ))}
          </dd>
          <dt>Issue mở</dt>
          <dd>
            critical {summary.open_issue_counts.critical} · major {summary.open_issue_counts.major} · minor{" "}
            {summary.open_issue_counts.minor}
          </dd>
          <dt>approved_shots</dt>
          <dd className={storyboardStyles.mono}>{approved.join(", ") || "—"}</dd>
        </dl>
      )}
      {isDraft && state.blockers.length > 0 && (
        <div className={storyboardStyles.notice} data-testid="sr-blockers">
          <strong>Chưa chốt được:</strong>
          <ul className={storyboardStyles.noticeList}>
            {state.blockers.map((b) => (
              <li key={b}>{b}</li>
            ))}
          </ul>
        </div>
      )}
      <div className={motionStyles.bar}>
        {state.status !== "empty" &&
          DOCUMENTS.map((file) => (
            <a
              key={file}
              className={`${glass.ghostBtn} ${styles.download}`}
              href={shotReviewDocumentUrl(projectId, file, isDraft)}
              download={file}
              data-testid={`sr-download-${file}`}
            >
              Tải {file}
              {isDraft ? " (bản nháp)" : ""}
            </a>
          ))}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span className={chip("ok")} data-testid="sr-locked">
            Đã chốt v{state.locked_version}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {state.status === "locked" ? (
          <>
            <Button variant="impact" disabled={readOnly} onClick={() => setUnlocking(true)} data-testid="sr-unlock">
              Mở khoá để sửa
            </Button>
            <Button variant="primary" disabled={!state.can_continue} onClick={onNext} data-testid="sr-lock-next">
              Sang bước 18
            </Button>
          </>
        ) : (
          <Button
            variant={state.locked_version > 0 ? "impact" : "primary"}
            disabled={readOnly || !isDraft || !state.can_lock}
            onClick={() => {
              setNote("");
              setLocking(true);
            }}
            data-testid="sr-lock"
          >
            Chốt shot-review
          </Button>
        )}
      </div>
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title="Chốt shot-review?"
        confirmLabel={`Chốt v${state.version}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          await review.lock(note.trim());
          onLockChanged();
        }}
        testId="sr-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="sr-lock-note"
        />
        <ul className={storyboardStyles.noticeList} data-testid="sr-lock-impact">
          <li>
            Tạo bản cố định v{state.version} với {approved.length} shot trong approved_shots; bước 18 chỉ nhận các shot
            đó.
          </li>
          {approved.length === 0 && <li>Chưa có shot nào được duyệt: bước 18 không có gì để dựng.</li>}
          {state.locked_version > 0 && <li>Bước nào đã dùng v{state.locked_version} sẽ hiện “input đã đổi”.</li>}
        </ul>
      </FormDialog>
      <FormDialog
        open={unlocking}
        onClose={() => setUnlocking(false)}
        title="Mở khoá để sửa?"
        confirmLabel="Mở khoá"
        confirmVariant="impact"
        onConfirm={async () => {
          await review.unlock();
          onLockChanged();
        }}
        hasInput={false}
        size="sm"
        testId="sr-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>
            Tạo bản nháp v{state.locked_version + 1} chép quyết định và issue từ v{state.locked_version}.
          </li>
          <li>
            Bước 18 vẫn dùng v{state.locked_version} cho tới khi bạn chốt lại; lúc đó bước 18 và các bước sau hiện “input
            đã đổi”.
          </li>
        </ul>
      </FormDialog>
    </>
  );
}
