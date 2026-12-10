import { useState } from "react";
import { deliveryDocumentUrl, deliveryFileUrl, type DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import glass from "../../styles/glass.module.css";
import { when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./delivery.module.css";
import { LEVELS } from "./deliveryModel";

/** The check that says a licence needs an attribution the description lacks. */
const CREDITS_CHECK = "DL-CREDITS-DESC";

/** Block 5 of step 21: the findings of the deterministic checks, each with the way to its fix. */
export function DeliveryChecksBlock({
  delivery,
  state,
  readOnly,
  onOpenStep,
  onRevealLine,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
  /** Opens the subtitle table on a line. */
  onRevealLine: (lineId: string) => void;
}) {
  const [appending, setAppending] = useState(false);
  const locked = readOnly || state.status !== "draft" || !state.can_run;

  return (
    <>
      {state.checks.length === 0 ? (
        <p className={researchStyles.hint} data-testid="dl-checks-clear">
          Máy không báo lỗi hay cảnh báo nào.
        </p>
      ) : (
        <div className={researchStyles.body} data-testid="dl-checks">
          {state.checks.map((c, i) => (
            <div key={`${c.code}-${c.line_id}-${c.track_id}-${i}`} className={motionStyles.checkRow}>
              <span className={chip(LEVELS[c.level].tone)}>{LEVELS[c.level].text}</span>
              <span className={motionStyles.grow}>
                <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
              </span>
              {c.line_id && state.captions_preview && (
                <Button variant="view" onClick={() => onRevealLine(c.line_id)} data-testid={`dl-check-line-${i}`}>
                  Mở câu {c.line_id}
                </Button>
              )}
              {c.fix_step !== null && (
                <Button variant="view" onClick={() => onOpenStep(c.fix_step ?? 0)} data-testid={`dl-check-step-${i}`}>
                  Mở bước {c.fix_step}
                </Button>
              )}
              {c.code === CREDITS_CHECK && (
                <Button variant="ghost" disabled={locked} onClick={() => setAppending(true)} data-testid={`dl-check-credits-${i}`}>
                  Bật thêm credits vào mô tả
                </Button>
              )}
            </div>
          ))}
        </div>
      )}
      <FormDialog
        open={appending}
        onClose={() => setAppending(false)}
        title="Thêm credits vào mô tả?"
        confirmLabel="Thêm và duyệt lại"
        confirmVariant="impact"
        onConfirm={() => delivery.saveMetadata({ append_credits: true })}
        hasInput={false}
        testId="dl-append-credits-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>Mô tả đăng có thêm khối credits ở cuối.</li>
          <li>Metadata về “chưa duyệt”; gói đã xuất thành “cũ” và phải xuất lại.</li>
        </ul>
      </FormDialog>
    </>
  );
}

/** Block 6 of step 21: the downloads, the lock, the unlock and the history of locked versions. */
export function DeliveryLockBlock({
  delivery,
  state,
  projectId,
  readOnly,
  onLockChanged,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the step again. */
  onLockChanged: () => void;
}) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";
  const zipPath = state.document?.package?.zip_path;
  const publishing = state.publications.some((p) => p.status === "pending" || p.status === "running");

  return (
    <>
      <p className={researchStyles.hint}>
        Chốt tạo bản cố định của delivery-manifest.json (danh sách file, SHA-256, metadata, credits, final-qc đã dùng) làm hồ sơ
        bàn giao. Chỉ bản đã chốt mới đăng được.
      </p>
      {isDraft && state.blockers.length > 0 && (
        <div className={storyboardStyles.notice} data-testid="dl-blockers">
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
          <>
            {(["delivery-manifest.json", "delivery-manifest.md"] as const).map((file) => (
              <a
                key={file}
                className={`${glass.ghostBtn} ${styles.download}`}
                href={deliveryDocumentUrl(projectId, file, isDraft)}
                download={file}
                data-testid={`dl-download-${file.split(".")[1]}`}
              >
                Tải {file}
                {isDraft ? " (bản nháp)" : ""}
              </a>
            ))}
          </>
        )}
        {zipPath && (
          <a
            className={`${glass.ghostBtn} ${styles.download}`}
            href={deliveryFileUrl(projectId, zipPath)}
            download
            data-testid="dl-download-zip"
          >
            Tải gói bàn giao (.zip)
          </a>
        )}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span className={chip("ok")} data-testid="dl-locked">
            Đã chốt v{state.locked_version}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {state.status === "locked" ? (
          <Button
            variant="impact"
            disabled={readOnly || !state.can_run || publishing}
            onClick={() => setUnlocking(true)}
            data-testid="dl-unlock"
          >
            Mở khoá để sửa
          </Button>
        ) : (
          <Button
            variant={state.locked_version > 0 ? "impact" : "primary"}
            disabled={readOnly || !isDraft || !state.can_lock}
            onClick={() => {
              setNote("");
              setLocking(true);
            }}
            data-testid="dl-lock"
          >
            Chốt delivery-manifest v{state.version || 1}
          </Button>
        )}
      </div>
      {state.versions.length > 0 && (
        <ul className={storyboardStyles.noticeList} data-testid="dl-versions">
          {state.versions.map((v) => (
            <li key={v.version}>
              v{v.version} · {when(v.locked_at)} · final-qc v{v.final_qc_version}
              {v.note ? ` · ${v.note}` : ""}
              {v.published_urls.map((url) => (
                <span key={url}>
                  {" · "}
                  <a href={url} target="_blank" rel="noreferrer">
                    {url}
                  </a>
                </span>
              ))}
            </li>
          ))}
        </ul>
      )}
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt delivery-manifest v${state.version}?`}
        confirmLabel={`Chốt v${state.version}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          await delivery.lock(note.trim());
          onLockChanged();
        }}
        testId="dl-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="dl-lock-note"
        />
        <ul className={storyboardStyles.noticeList}>
          <li>Danh sách file, SHA-256, metadata và credits được khoá làm hồ sơ bàn giao; sau đó đăng được lên YouTube.</li>
          <li>Muốn sửa phải mở khoá và xuất lại gói.</li>
        </ul>
      </FormDialog>
      <FormDialog
        open={unlocking}
        onClose={() => setUnlocking(false)}
        title="Mở khoá bàn giao để sửa?"
        confirmLabel="Mở khoá và làm lại"
        confirmVariant="impact"
        onConfirm={async () => {
          await delivery.unlock();
          onLockChanged();
        }}
        hasInput={false}
        testId="dl-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>
            Tạo bản nháp v{state.locked_version + 1}; v{state.locked_version} đã chốt và gói của nó giữ nguyên. Phải duyệt lại
            metadata và xuất lại gói.
          </li>
          <li>Không đăng được cho tới khi v{state.locked_version + 1} được chốt.</li>
          <li>Đây là bước cuối nên không bước nào khác phải làm lại; các lượt đã đăng giữ trong lịch sử.</li>
        </ul>
      </FormDialog>
    </>
  );
}
