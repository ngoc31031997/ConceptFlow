import { useState } from "react";
import { animationDocumentUrl, type AnimationProductionState } from "../../api/client";
import type { AnimationProductionControls } from "../../hooks/useAnimationProduction";
import glass from "../../styles/glass.module.css";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { when } from "./animationModel";
import styles from "./animationProduction.module.css";

/** Block 4 of step 16: the deterministic checks of the draft. An error blocks the lock. */
export function AnimationChecksBlock({
  state,
  readOnly,
  onReveal,
  onEdit,
}: {
  state: AnimationProductionState;
  readOnly: boolean;
  /** Scrolls to the shot's row and lights it up. */
  onReveal: (shotId: string) => void;
  onEdit: (shotId: string) => void;
}) {
  if (state.status !== "draft")
    return <p className={researchStyles.hint}>Máy kiểm chạy trên bản nháp.</p>;
  if (state.checks.length === 0) {
    return (
      <p className={researchStyles.hint} data-testid="an-checks-clear">
        Không có lỗi hay cảnh báo.
      </p>
    );
  }
  return (
    <div className={researchStyles.body} data-testid="an-checks">
      {state.checks.map((c, i) => (
        <div key={`${c.code}-${c.shot_id}-${c.action_id}-${i}`} className={motionStyles.checkRow}>
          <span
            className={`${researchStyles.chip} ${c.level === "error" ? storyboardStyles.tagBad : researchStyles.chipWait}`}
          >
            {c.level === "error" ? "Lỗi" : "Cảnh báo"}
          </span>
          <span className={motionStyles.grow}>
            <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
          </span>
          {c.shot_id && (
            <>
              <Button
                variant="view"
                onClick={() => onReveal(c.shot_id)}
                data-testid={`an-check-open-${i}`}
              >
                Mở {c.shot_id}
              </Button>
              <Button
                variant="ghost"
                onClick={() => onEdit(c.shot_id)}
                disabled={
                  readOnly ||
                  state.shots.some((s) => s.shot_id === c.shot_id && s.status === "rendering")
                }
                data-testid={`an-check-edit-${i}`}
              >
                Sửa {c.shot_id}
              </Button>
            </>
          )}
        </div>
      ))}
    </div>
  );
}

const DOCUMENTS = ["animation-production.json", "shot-status.csv"] as const;

/** Block 5 of step 16: the downloads, the lock with its impact and the unlock of a locked version. */
export function AnimationLockBlock({
  animation,
  state,
  projectId,
  readOnly,
  onLockChanged,
  onNext,
}: {
  animation: AnimationProductionControls;
  state: AnimationProductionState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
  /** Opens step 17; offered only while the newest version is locked. */
  onNext: () => void;
}) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";
  const target = isDraft ? state.version : state.locked_version + 1;

  return (
    <>
      {isDraft && state.blockers.length > 0 && (
        <ul className={storyboardStyles.noticeList} data-testid="an-blockers">
          {state.blockers.map((b) => (
            <li key={b}>{b}</li>
          ))}
        </ul>
      )}
      <div className={motionStyles.bar}>
        {state.status !== "empty" &&
          DOCUMENTS.map((file) => (
            <a
              key={file}
              className={`${glass.ghostBtn} ${styles.download}`}
              href={animationDocumentUrl(projectId, file, isDraft)}
              download={file}
              data-testid={`an-download-${file}`}
            >
              Tải {file}
              {isDraft ? " (bản nháp)" : ""}
            </a>
          ))}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span
            className={`${researchStyles.chip} ${researchStyles.chipOk}`}
            data-testid="an-locked"
          >
            Đã chốt v{state.locked_version}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {state.status === "locked" ? (
          <>
            <Button
              variant="impact"
              disabled={readOnly}
              onClick={() => setUnlocking(true)}
              data-testid="an-unlock"
            >
              Mở khoá để sửa
            </Button>
            <Button variant="primary" onClick={onNext} data-testid="an-lock-next">
              Sang bước 17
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
            data-testid="an-lock"
          >
            Chốt animation-production v{target}
          </Button>
        )}
      </div>
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt animation-production v${target}?`}
        confirmLabel={`Chốt v${target}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          await animation.lock(note.trim());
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
          <li>
            Tạo bản cố định v{target} gồm {state.total} video shot; bước 17 duyệt đúng bản này.
          </li>
          {state.warning_count > 0 && (
            <li>{state.warning_count} cảnh báo còn lại được ghi vào review của file.</li>
          )}
          {state.locked_version > 0 && (
            <li>Bước nào đã dùng v{state.locked_version} sẽ hiện “input đã đổi”.</li>
          )}
        </ul>
      </FormDialog>
      <FormDialog
        open={unlocking}
        onClose={() => setUnlocking(false)}
        title="Mở khoá animation-production để sửa?"
        confirmLabel="Mở khoá"
        confirmVariant="impact"
        onConfirm={async () => {
          await animation.unlock();
          onLockChanged();
        }}
        hasInput={false}
        size="sm"
        testId="an-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList} data-testid="an-unlock-impact">
          <li>
            Tạo bản nháp v{state.locked_version + 1} chép timeline, ghi chú và bản render từ v
            {state.locked_version}.
          </li>
          <li>
            Bước 17 trở đi vẫn đọc v{state.locked_version} cho tới khi bạn chốt lại; lúc đó chúng
            hiện “input đã đổi”.
          </li>
        </ul>
      </FormDialog>
    </>
  );
}
