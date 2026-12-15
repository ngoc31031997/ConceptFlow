import { useState } from "react";
import { finalQcDocumentUrl, type FinalQcDecisionGate, type FinalQcState } from "../../api/client";
import type { FinalQcControls } from "../../hooks/useFinalQc";
import glass from "../../styles/glass.module.css";
import { seconds, when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import {
  CONTINUE_BLOCKER,
  DECISION_CHOICES,
  GATES,
  LEVELS,
  gateOf,
  overridesMachine,
  seekFinalVideo,
  skippedByDecision,
} from "./finalQcModel";
import styles from "./finalQc.module.css";

/**
 * Block 5 of step 20: the machine's suggested gate with its findings, the Creator's decision and whether step 21
 * is open. The machine only suggests: on a draft the Creator picks any decision, which block 6 locks.
 */
export function FinalQcGateBlock({
  state,
  gate,
  readOnly,
  onPick,
  onReveal,
  onNext,
}: {
  state: FinalQcState;
  /** The decision a lock of the draft writes; null when none is chosen. */
  gate: FinalQcDecisionGate | null;
  readOnly: boolean;
  /** Records the Creator's pick of a decision on the draft. */
  onPick: (gate: FinalQcDecisionGate) => void;
  /** Scrolls to the checklist item a finding is about. */
  onReveal: (itemId: string) => void;
  /** Opens step 21. */
  onNext: () => void;
}) {
  const isDraft = state.status === "draft";
  const decision = state.document?.decision;
  const machine = gateOf(isDraft ? state.gate : decision?.machine_gate || state.gate);
  const checked = isDraft ? gate : state.gate;
  const open = state.can_continue;

  return (
    <>
      <div className={motionStyles.row} data-testid="fq-gate">
        <span className={chip(machine.tone)} data-testid="fq-gate-chip">
          Máy đề xuất: {machine.text}
        </span>
        {state.status === "locked" && (
          <span className={chip(gateOf(state.gate).tone)} data-testid="fq-gate-decided">
            Creator chốt: {gateOf(state.gate).text}
          </span>
        )}
        <div role="radiogroup" aria-label="Quyết định QC" className={motionStyles.row}>
          {DECISION_CHOICES.map((c) => (
            <label key={c.value} className={motionStyles.row}>
              <input
                type="radio"
                name="fq-gate"
                value={c.value}
                checked={checked === c.value}
                disabled={readOnly || !isDraft}
                onChange={() => onPick(c.value)}
                data-testid={`fq-gate-pick-${c.value}`}
              />{" "}
              {c.text}
            </label>
          ))}
        </div>
      </div>
      {isDraft && (
        <p className={researchStyles.hint} data-testid="fq-gate-hint">
          {gate === null
            ? "Máy chưa đề xuất được. Bạn chọn quyết định cuối rồi chốt ở khối 6."
            : overridesMachine(state, gate)
              ? `Bạn chọn “${GATES[gate].text}”, khác đề xuất của máy. Khi chốt sẽ hỏi xác nhận.`
              : "Máy chỉ đề xuất; bạn là người quyết định cuối, kể cả chọn khác đề xuất, rồi chốt ở khối 6."}
        </p>
      )}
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
  gate,
  projectId,
  readOnly,
  onLockChanged,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  /** The decision the Creator chose in block 5; null when none is chosen. */
  gate: FinalQcDecisionGate | null;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
}) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";
  const lockedMachine = state.versions.at(-1)?.machine_gate ?? "";
  const tag = state.locked_gate
    ? GATES[state.locked_gate].text +
      (lockedMachine && lockedMachine !== state.locked_gate ? ` (máy đề xuất ${GATES[lockedMachine].text})` : "")
    : "";
  const unchanged = gate !== null && gate === state.unchanged_gate;
  const waits = [
    ...state.blockers,
    ...(isDraft && gate === null ? ["Chọn quyết định QC ở khối 5."] : []),
    ...(isDraft && unchanged ? [`Không có thay đổi so với v${state.locked_version}: đổi quyết định hoặc sửa mục, vấn đề.`] : []),
  ];
  const overrides = overridesMachine(state, gate);
  const skipped = gate ? skippedByDecision(state, gate) : [];

  return (
    <>
      <p className={researchStyles.hint}>
        Chốt tạo bản cố định của final-qc.json (danh mục, số đo, vấn đề, quyết định của bạn, ghi chú) và final-qc-report.md;
        quyết định “Đạt” hoặc “Đạt kèm ghi chú” mở bước 21. Mở khoá để sửa thì bước 21 bị khoá lại và phải xuất lại nếu đã
        chạy.
      </p>
      {isDraft && waits.length > 0 && (
        <div className={storyboardStyles.notice} data-testid="fq-blockers">
          <strong>Chưa chốt được:</strong>
          <ul className={storyboardStyles.noticeList}>
            {waits.map((b) => (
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
            disabled={readOnly || !isDraft || !state.can_lock || gate === null || unchanged}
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
          if (!gate) throw new Error("Chưa chọn quyết định QC: chọn ở khối 5 rồi chốt.");
          await qc.lock(gate, note.trim());
          onLockChanged();
        }}
        testId="fq-lock-dialog"
      >
        <p>
          Tạo bản cố định v{state.version} của final-qc.json, quyết định “{gate ? GATES[gate].text : ""}”.
        </p>
        {gate && overrides && (
          <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} data-testid="fq-lock-override">
            <strong>
              Máy đề xuất “{gateOf(state.gate).text}”; bạn chốt “{GATES[gate].text}”, khác đề xuất của máy.
            </strong>
            {skipped.length > 0 && (
              <>
                <p>Chốt như vậy bỏ qua:</p>
                <ul className={storyboardStyles.noticeList} data-testid="fq-lock-skipped">
                  {skipped.map((s) => (
                    <li key={s}>{s}</li>
                  ))}
                </ul>
              </>
            )}
            <p>Bản chốt và final-qc-report.md ghi cả đề xuất của máy lẫn quyết định của bạn; bước 21 cũng báo điều này.</p>
          </div>
        )}
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="fq-lock-note"
        />
        <ul className={storyboardStyles.noticeList}>
          <li>
            {gate === "fail"
              ? "Bước 21 · Xuất & bàn giao vẫn khoá vì quyết định là “Không đạt”."
              : "Bước 21 · Xuất & bàn giao được mở."}
          </li>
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
