import { useState } from "react";
import { editDocumentUrl, type EditCheck, type EditManifestState } from "../../api/client";
import type { EditManifestControls } from "../../hooks/useEditManifest";
import glass from "../../styles/glass.module.css";
import { when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./editManifest.module.css";

const LEVELS = {
  error: { text: "Lỗi", tone: "bad" },
  pending: { text: "Chưa xong", tone: "wait" },
  warning: { text: "Cảnh báo", tone: "wait" },
} as const;

/** Block 5 of step 18: the deterministic checks. Errors and unfinished work block the lock. */
export function EditChecksBlock({
  state,
  onReveal,
}: {
  state: EditManifestState;
  /** Scrolls to the clip row the check is about. */
  onReveal: (check: EditCheck) => void;
}) {
  if (state.status !== "draft") return <p className={researchStyles.hint}>Máy kiểm chạy trên bản nháp.</p>;
  if (state.checks.length === 0) {
    return (
      <p className={researchStyles.hint} data-testid="ed-checks-clear">
        Không có lỗi hay cảnh báo.
      </p>
    );
  }
  return (
    <div className={researchStyles.body} data-testid="ed-checks">
      {state.checks.map((c, i) => (
        <div key={`${c.code}-${c.shot_id}-${c.line_id}-${i}`} className={motionStyles.checkRow}>
          <span className={chip(LEVELS[c.level].tone)}>{LEVELS[c.level].text}</span>
          <span className={motionStyles.grow}>
            <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
          </span>
          {c.shot_id && (
            <Button variant="view" onClick={() => onReveal(c)} data-testid={`ed-check-open-${i}`}>
              Mở {c.shot_id}
            </Button>
          )}
        </div>
      ))}
    </div>
  );
}

/** Block 6 of step 18: the download, the lock and the unlock. */
export function EditLockBlock({
  edit,
  state,
  projectId,
  readOnly,
  onLockChanged,
  onNext,
}: {
  edit: EditManifestControls;
  state: EditManifestState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
  /** Opens step 19; offered while the newest version is locked. */
  onNext: () => void;
}) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";

  return (
    <>
      <p className={researchStyles.hint}>
        Chốt cố định timeline cùng picture lock và voice-over của bản dựng đã duyệt; bước 19 mix âm thanh trên đúng các
        file này.
      </p>
      {isDraft && state.blockers.length > 0 && (
        <div className={storyboardStyles.notice} data-testid="ed-blockers">
          <strong>Chưa chốt được:</strong>
          <ul className={storyboardStyles.noticeList}>
            {state.blockers.map((b) => (
              <li key={b}>{b}</li>
            ))}
          </ul>
        </div>
      )}
      <div className={motionStyles.bar}>
        {state.status !== "empty" && (
          <a
            className={`${glass.ghostBtn} ${styles.download}`}
            href={editDocumentUrl(projectId, isDraft)}
            download="edit-manifest.json"
            data-testid="ed-download"
          >
            Tải edit-manifest.json{isDraft ? " (bản nháp)" : ""}
          </a>
        )}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span className={chip("ok")} data-testid="ed-locked">
            Đã chốt v{state.locked_version}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {state.status === "locked" ? (
          <>
            <Button variant="impact" disabled={readOnly} onClick={() => setUnlocking(true)} data-testid="ed-unlock">
              Mở khoá để sửa
            </Button>
            <Button variant="primary" disabled={!state.can_continue} onClick={onNext} data-testid="ed-lock-next">
              Sang bước 19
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
            data-testid="ed-lock"
          >
            Chốt edit-manifest
          </Button>
        )}
      </div>
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title="Chốt edit-manifest?"
        confirmLabel={`Chốt v${state.version}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          await edit.lock(note.trim());
          onLockChanged();
        }}
        testId="ed-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
        />
        <ul className={storyboardStyles.noticeList}>
          <li>Tạo bản cố định v{state.version}; bước 19 (Âm thanh &amp; mix) dùng bản này.</li>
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
          await edit.unlock();
          onLockChanged();
        }}
        hasInput={false}
        size="sm"
        testId="ed-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>
            Tạo bản nháp v{state.locked_version + 1} chép chuyển cảnh từ v{state.locked_version}; phải dựng và duyệt lại
            picture lock.
          </li>
          <li>
            Bước 19 vẫn dùng v{state.locked_version} cho tới khi bạn chốt lại; lúc đó bước 19 và các bước sau hiện “input
            đã đổi”.
          </li>
        </ul>
      </FormDialog>
    </>
  );
}
