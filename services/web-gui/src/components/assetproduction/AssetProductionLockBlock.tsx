import { useState } from "react";
import { assetProductionDocumentUrl, type AssetProductionState } from "../../api/client";
import type { AssetProductionControls } from "../../hooks/useAssetProduction";
import glass from "../../styles/glass.module.css";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { when } from "./assetProductionModel";
import styles from "./assetProduction.module.css";

/** The file name asset-production.json downloads under. */
const DOCUMENT_FILE = "asset-production.json";

/** The props of AssetProductionLockBlock. */
export interface AssetProductionLockBlockProps {
  production: AssetProductionControls;
  state: AssetProductionState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
  /** Opens step 16; offered only while the newest version is locked. */
  onNext: () => void;
}

/**
 * Block 4 of step 15: the download of asset-production.json, the lock with its impact and the
 * unlock of a locked version. Locking copies each asset's code and preview into the version's
 * files; step 16 builds scenes from exactly those files.
 */
export function AssetProductionLockBlock({
  production,
  state,
  projectId,
  readOnly,
  onLockChanged,
  onNext,
}: AssetProductionLockBlockProps) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";
  const isLocked = state.status === "locked";
  const next = state.locked_version + 1;
  const target = isDraft ? state.version : next;

  return (
    <>
      <p className={researchStyles.hint}>
        Chốt chép code và ảnh hiện tại của từng tài nguyên ra{" "}
        <span className={storyboardStyles.mono}>
          asset-production/v{target}/&lt;asset_id&gt;.tsx
        </span>{" "}
        và <span className={storyboardStyles.mono}>.png</span>; bước 16 dựng cảnh từ đúng các file
        này, kể cả khi bước 11 vẽ lại sau đó.
      </p>
      {isDraft && state.blockers.length > 0 && (
        <ul className={storyboardStyles.noticeList} data-testid="ap-blockers">
          {state.blockers.map((b) => (
            <li key={b}>{b}</li>
          ))}
        </ul>
      )}
      <div className={motionStyles.bar}>
        {state.status === "empty" ? (
          <Button variant="ghost" disabled data-testid="ap-download">
            Tải {DOCUMENT_FILE}
          </Button>
        ) : (
          <a
            className={`${glass.ghostBtn} ${styles.download}`}
            href={assetProductionDocumentUrl(projectId, isDraft ? { draft: true } : {})}
            download={DOCUMENT_FILE}
            data-testid="ap-download"
          >
            Tải {DOCUMENT_FILE}
            {isDraft ? " (bản nháp)" : ""}
          </a>
        )}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span
            className={`${researchStyles.chip} ${researchStyles.chipOk}`}
            data-testid="ap-locked"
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
              data-testid="ap-unlock"
            >
              Mở khoá để sửa
            </Button>
            <Button variant="primary" onClick={onNext} data-testid="ap-lock-next">
              Sang bước 16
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
            data-testid="ap-lock"
          >
            Chốt asset-production v{target}
          </Button>
        )}
      </div>
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt asset-production v${target}?`}
        confirmLabel={`Chốt v${target}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          await production.lock(note.trim());
          onLockChanged();
        }}
        testId="ap-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="ap-lock-note"
        />
        <ul className={storyboardStyles.noticeList} data-testid="ap-lock-impact">
          <li>Tạo bản cố định v{target} của asset-production.json.</li>
          <li>
            Code và hình xem trước của {state.total} tài nguyên được chép ra
            asset-production/v{target}/; bước 16 dùng bản này.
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
        title="Mở khoá asset-production để sửa?"
        confirmLabel="Mở khoá"
        confirmVariant="impact"
        onConfirm={async () => {
          await production.unlock();
          onLockChanged();
        }}
        hasInput={false}
        size="sm"
        testId="ap-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList} data-testid="ap-unlock-impact">
          <li>
            Tạo bản nháp v{state.locked_version + 1} chép từ bản chốt v{state.locked_version},
            giữ các “hoàn tất”.
          </li>
          <li>
            Bước 16 trở đi vẫn đọc v{state.locked_version} cho tới khi anh chốt lại; lúc đó chúng
            hiện “input đã đổi”.
          </li>
        </ul>
      </FormDialog>
    </>
  );
}
