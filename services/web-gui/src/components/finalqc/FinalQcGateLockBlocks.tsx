import { useState } from "react";
import { finalQcDocumentUrl, type FinalQcState } from "../../api/client";
import type { FinalQcControls } from "../../hooks/useFinalQc";
import glass from "../../styles/glass.module.css";
import { seconds, when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { CONTINUE_BLOCKER, GATES, LEVELS, gateOf, seekFinalVideo } from "./finalQcModel";
import styles from "./finalQc.module.css";

const GATE_CHOICES = [
  { value: "pass", text: "pass · Đạt" },
  { value: "pass_with_notes", text: "pass_with_notes · Đạt kèm ghi chú" },
  { value: "fail", text: "fail · Không đạt" },
] as const;

/**
 * Block 5 of step 20: the decision the rules derive, the machine's findings and whether step 21 is
 * open. The gate is never picked by hand: it follows the items and the issues.
 */
export function FinalQcGateBlock({
  state,
  onReveal,
  onNext,
}: {
  state: FinalQcState;
  /** Scrolls to the checklist item a finding is about. */
  onReveal: (itemId: string) => void;
  /** Opens step 21. */
  onNext: () => void;
}) {
  const gate = gateOf(state.gate);
  const decision = state.document?.decision;
  const open = state.can_continue;

  return (
    <>
      <div className={motionStyles.row} data-testid="fq-gate">
        <span className={chip(gate.tone)} data-testid="fq-gate-chip">
          {gate.text}
        </span>
        <div role="radiogroup" aria-label="Quyết định QC" className={motionStyles.row}>
          {GATE_CHOICES.map((c) => (
            <label key={c.value} className={motionStyles.row}>
              <input type="radio" name="fq-gate" checked={state.gate === c.value} disabled readOnly /> {c.text}
            </label>
          ))}
        </div>
      </div>
      {decision?.text && (
        <p className={`${storyboardStyles.notice} ${state.gate === "fail" ? storyboardStyles.noticeBad : ""}`} data-testid="fq-decision-text">
          {decision.text}
        </p>
      )}
      {state.checks.length === 0 ? (
        <p className={researchStyles.hint} data-testid="fq-checks-clear">
          Máy không báo lỗi hay cảnh báo nào.
        </p>
      ) : (
        <div className={researchStyles.body} data-testid="fq-checks">
          {state.checks.map((c, i) => (
            <div key={`${c.code}-${c.item_id}-${c.issue_id}-${i}`} className={motionStyles.checkRow}>
              <span className={chip(LEVELS[c.level].tone)}>{LEVELS[c.level].text}</span>
              <span className={motionStyles.grow}>
                <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
              </span>
              {c.item_id && (
                <Button variant="view" onClick={() => onReveal(c.item_id)} data-testid={`fq-check-open-${i}`}>
                  Đến {c.item_id}
                </Button>
              )}
              {c.at_seconds !== null && (
                <Button variant="view" onClick={() => seekFinalVideo(c.at_seconds ?? 0)} data-testid={`fq-check-seek-${i}`}>
                  Đến {seconds(c.at_seconds)}
                </Button>
              )}
            </div>
          ))}
        </div>
      )}
      <div
        className={motionStyles.bar}
        style={open ? undefined : { borderColor: "var(--danger)" }}
        data-testid="fq-step21"
      >
        {open ? (
          <>
            <span className={chip("ok")}>Bước 21 đã mở</span>
            <span className={researchStyles.hint}>Dùng final-qc v{state.locked_version} để xuất.</span>
          </>
        ) : (
          <>
            <span className={chip("bad")}>Bước 21 bị khoá</span>
            <span className={researchStyles.hint} data-testid="fq-step21-reason">
              {CONTINUE_BLOCKER[state.continue_blocker] ?? "Cần final-qc đã chốt “Đạt” hoặc “Đạt kèm ghi chú”."}
            </span>
          </>
        )}
        <span className={motionStyles.grow} />
        <Button variant="primary" disabled={!open} onClick={onNext} data-testid="fq-gate-next">
          Sang bước 21 →
        </Button>
      </div>
    </>
  );
}

/** Block 6 of step 20: the downloads, the lock and the unlock. */
export function FinalQcLockBlock({
  qc,
  state,
  projectId,
  readOnly,
  onLockChanged,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
}) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";
  const tag = state.locked_gate ? GATES[state.locked_gate].text : "";

  return (
    <>
      <p className={researchStyles.hint}>
        Chốt tạo bản cố định của final-qc.json (danh mục, số đo, vấn đề, quyết định, ghi chú) và final-qc-report.md, rồi mở bước
        21. Mở khoá để sửa thì bước 21 bị khoá lại và phải xuất lại nếu đã chạy.
      </p>
      {isDraft && state.blockers.length > 0 && (
        <div className={storyboardStyles.notice} data-testid="fq-blockers">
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
            <a
              className={`${glass.ghostBtn} ${styles.download}`}
              href={finalQcDocumentUrl(projectId, "final-qc.json", isDraft)}
              download="final-qc.json"
              data-testid="fq-download-json"
            >
              Tải final-qc.json{isDraft ? " (bản nháp)" : ""}
            </a>
            <a
              className={`${glass.ghostBtn} ${styles.download}`}
              href={finalQcDocumentUrl(projectId, "final-qc-report.md", isDraft)}
              download="final-qc-report.md"
              data-testid="fq-download-report"
            >
              Tải final-qc-report.md{isDraft ? " (bản nháp)" : ""}
            </a>
          </>
        )}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span className={chip("ok")} data-testid="fq-locked">
            Đã chốt v{state.locked_version}
            {tag ? ` · ${tag}` : ""}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {state.status === "locked" ? (
          <Button variant="impact" disabled={readOnly} onClick={() => setUnlocking(true)} data-testid="fq-unlock">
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
            data-testid="fq-lock"
          >
            Chốt QC v{state.version || 1}
          </Button>
        )}
      </div>
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt QC cuối v${state.version}?`}
        confirmLabel={`Chốt v${state.version}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          if (!state.gate) throw new Error("Chưa có quyết định QC để chốt: tạo bản nháp từ input trước.");
          await qc.lock(state.gate, note.trim());
          onLockChanged();
        }}
        testId="fq-lock-dialog"
      >
        <p>
          Tạo bản cố định v{state.version} của final-qc.json, quyết định “{gateOf(state.gate).text}”.
        </p>
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="fq-lock-note"
        />
        <ul className={storyboardStyles.noticeList}>
          <li>Bước 21 · Xuất & bàn giao được mở.</li>
          <li>Muốn sửa phải mở khoá; khi đó tạo bản nháp mới và bước 21 khoá lại cho tới lần chốt sau.</li>
        </ul>
      </FormDialog>
      <FormDialog
        open={unlocking}
        onClose={() => setUnlocking(false)}
        title="Mở khoá QC cuối để sửa?"
        confirmLabel="Mở khoá và làm lại"
        confirmVariant="impact"
        onConfirm={async () => {
          await qc.unlock();
          onLockChanged();
        }}
        hasInput={false}
        size="md"
        testId="fq-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>
            Tạo bản nháp v{state.locked_version + 1} chép kết quả các mục, vấn đề và gợi ý AI từ v{state.locked_version}; v
            {state.locked_version} đã chốt giữ nguyên.
          </li>
          <li>Bước 21 bị khoá lại cho tới khi v{state.locked_version + 1} được chốt “Đạt” hoặc “Đạt kèm ghi chú”.</li>
          <li>Nếu bước 21 đã xuất gói từ v{state.locked_version}, gói đó thành “cũ” và phải xuất lại.</li>
        </ul>
      </FormDialog>
    </>
  );
}
