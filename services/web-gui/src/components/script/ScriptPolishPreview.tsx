import { parseScriptPolishPreview, type ScriptPolishChange } from "../../api/client";
import airun from "../airun/AiRun.module.css";
import { Button } from "../ui";
import styles from "./script.module.css";

/** The changes of a read-through the Creator can choose: every one the checks did not drop and the Creator did not untick. */
export function chosenPolishChanges(preview: unknown, unchecked: ReadonlySet<string>): ScriptPolishChange[] {
  return parseScriptPolishPreview(preview).changes.filter((c) => !c.dropped && !unchecked.has(c.lineId));
}

interface ScriptPolishPreviewProps {
  preview: unknown;
  /** Line ids the Creator unticked; every other valid change is ticked. */
  unchecked: ReadonlySet<string>;
  onToggle: (lineId: string) => void;
  /** Ticks every valid change (true) or none (false). */
  onSetAll: (checked: boolean) => void;
}

/** "B3" for the beat key "b3". */
function beatLabel(key: string): string {
  return key.toUpperCase();
}

/**
 * What a read-through of the whole script proposes: the changes grouped by beat, each with its
 * old line struck out, the new line, why, and a tick (all ticked at first). Changes the checks
 * dropped come last, greyed, with the reason and no tick. Nothing is stored until the Creator
 * applies the ticked ones.
 */
export function ScriptPolishPreview({ preview, unchecked, onToggle, onSetAll }: ScriptPolishPreviewProps) {
  const { changes } = parseScriptPolishPreview(preview);
  const valid = changes.filter((c) => !c.dropped);
  const dropped = changes.filter((c) => c.dropped);
  const beats = [...new Set(valid.map((c) => c.beat))];
  const picked = valid.filter((c) => !unchecked.has(c.lineId));
  const chosen = picked.length;
  const touched = [...new Set(picked.map((c) => c.beat))];

  if (valid.length === 0) {
    return (
      <div className={airun.preview} data-testid="ai-run-preview">
        <p className={airun.previewHead} data-testid="polish-summary">
          AI không thấy chỗ nào cần đổi.
        </p>
        {dropped.length > 0 && <DroppedList changes={dropped} />}
      </div>
    );
  }

  return (
    <div className={airun.preview} data-testid="ai-run-preview">
      <p className={airun.previewHead} data-testid="polish-summary">
        AI đề xuất {valid.length} thay đổi ở {beats.length} beat
        {dropped.length > 0 ? `; ${dropped.length} bị bỏ` : ""}. Chưa đổi gì cho tới khi bạn chọn và áp dụng.
      </p>
      <div className={styles.polishTools}>
        <Button variant="ghost" onClick={() => onSetAll(true)} disabled={chosen === valid.length} data-testid="polish-select-all">
          Chọn tất cả
        </Button>
        <Button variant="ghost" onClick={() => onSetAll(false)} disabled={chosen === 0} data-testid="polish-select-none">
          Bỏ chọn tất cả
        </Button>
      </div>
      {beats.map((beat) => (
        <section key={beat} className={styles.polishBeat} data-testid={`polish-beat-${beat}`}>
          <h4 className={styles.polishBeatTitle}>{beatLabel(beat)}</h4>
          {valid
            .filter((c) => c.beat === beat)
            .map((c) => (
              <label key={c.lineId} className={styles.polishChange} data-testid={`polish-change-${c.lineId}`}>
                <input
                  type="checkbox"
                  checked={!unchecked.has(c.lineId)}
                  onChange={() => onToggle(c.lineId)}
                  aria-label={`Áp dụng thay đổi câu ${c.lineId}`}
                  data-testid={`polish-check-${c.lineId}`}
                />
                <span className={styles.polishBody}>
                  <b className={styles.lineId}>{c.lineId}</b>
                  <span className={styles.polishBefore}>{c.before}</span>
                  {c.action === "remove" ? (
                    <span className={styles.polishAfter}>Bỏ câu này</span>
                  ) : (
                    <span className={styles.polishAfter}>→ {c.after}</span>
                  )}
                  {c.spoken !== "" && <span className={airun.previewSub}>Đọc: {c.spoken}</span>}
                  <span className={airun.previewSub}>Vì sao: {c.why}</span>
                </span>
              </label>
            ))}
        </section>
      ))}
      {touched.length > 0 && (
        <p className={styles.polishImpact} data-testid="polish-impact">
          {touched.length} beat sẽ về chờ duyệt ({touched.map(beatLabel).join(", ")}); ghi chú bàn giao của beat đó thành cũ; giọng đọc của câu đổi phải
          tạo lại.
        </p>
      )}
      {dropped.length > 0 && <DroppedList changes={dropped} />}
    </div>
  );
}

function DroppedList({ changes }: { changes: ScriptPolishChange[] }) {
  return (
    <section className={styles.polishBeat} data-testid="polish-dropped">
      <h4 className={styles.polishBeatTitle}>Bị bỏ ({changes.length})</h4>
      {changes.map((c, i) => (
        <div key={`${c.lineId}-${i}`} className={`${styles.polishChange} ${styles.polishDropped}`} data-testid={`polish-dropped-${c.lineId}`}>
          <span className={styles.polishBody}>
            <b className={styles.lineId}>{c.lineId}</b>
            <span>{c.before}</span>
            <span className={airun.previewSub}>Bỏ vì: {c.dropReason}</span>
          </span>
        </div>
      ))}
    </section>
  );
}
