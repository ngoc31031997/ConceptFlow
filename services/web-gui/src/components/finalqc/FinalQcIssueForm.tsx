import { useState } from "react";
import type { FinalQcIssueFields, FinalQcSeverity } from "../../api/client";
import { Dropdown, TextArea, TextInput } from "../ui";
import { FIX_STEPS, SEVERITIES } from "./finalQcModel";
import styles from "./finalQc.module.css";

/** The seconds typed in the form as a number, null when empty and NaN when it is not a number. */
function secondsOf(text: string): number | null {
  if (text.trim() === "") return null;
  return Number(text.replace(",", "."));
}

/**
 * The fields of an issue the Creator writes: level, description, how to fix it, the step to open and
 * the time in the video. `note` is shown when the form also takes a note (the item's, or the one an
 * accepted issue carries).
 */
export function FinalQcIssueForm({
  fields,
  onChange,
  note,
  onNote,
  noteLabel,
  testPrefix,
}: {
  fields: FinalQcIssueFields;
  onChange: (next: FinalQcIssueFields) => void;
  note?: string;
  onNote?: (next: string) => void;
  noteLabel?: string;
  testPrefix: string;
}) {
  const set = (patch: Partial<FinalQcIssueFields>) => onChange({ ...fields, ...patch });
  // The time is typed as text so a half-typed "1," is not rewritten under the Creator's hands.
  const [atText, setAtText] = useState(fields.at_seconds === null ? "" : String(fields.at_seconds));
  return (
    <>
      <div className={styles.pair}>
        <div className={styles.field}>
          Mức
          <Dropdown
            aria-label="Mức"
            value={fields.severity}
            options={SEVERITIES.map((v) => ({ value: v, label: v }))}
            onChange={(v) => set({ severity: v as FinalQcSeverity })}
            data-testid={`${testPrefix}-severity`}
          />
        </div>
        <div className={styles.field}>
          Bước cần sửa
          <Dropdown
            aria-label="Bước cần sửa"
            value={fields.fix_step === null ? "" : String(fields.fix_step)}
            options={[
              { value: "", label: "Chưa chọn" },
              ...FIX_STEPS.map((s) => ({ value: String(s), label: `Bước ${s}` })),
            ]}
            onChange={(v) => set({ fix_step: v === "" ? null : Number(v) })}
            data-testid={`${testPrefix}-fix-step`}
          />
        </div>
      </div>
      <label className={styles.field} htmlFor={`${testPrefix}-issue`}>
        Mô tả vấn đề
        <TextArea
          id={`${testPrefix}-issue`}
          value={fields.issue}
          rows={3}
          onChange={(e) => set({ issue: e.target.value })}
          placeholder="Điều bạn thấy sai trong video"
          data-testid={`${testPrefix}-issue`}
        />
      </label>
      <label className={styles.field} htmlFor={`${testPrefix}-action`}>
        Cách sửa
        <TextArea
          id={`${testPrefix}-action`}
          value={fields.action}
          rows={2}
          onChange={(e) => set({ action: e.target.value })}
          placeholder="Cần đổi gì ở bước đã chọn để hết lỗi"
          data-testid={`${testPrefix}-action`}
        />
      </label>
      <label className={styles.field} htmlFor={`${testPrefix}-at`}>
        Thời điểm trong video (giây, không bắt buộc)
        <TextInput
          id={`${testPrefix}-at`}
          type="text"
          inputMode="decimal"
          value={atText}
          onChange={(e) => {
            setAtText(e.target.value);
            const v = secondsOf(e.target.value);
            set({ at_seconds: v === null || Number.isNaN(v) ? null : v });
          }}
          data-testid={`${testPrefix}-at`}
        />
      </label>
      {onNote && (
        <label className={styles.field} htmlFor={`${testPrefix}-note`}>
          {noteLabel ?? "Ghi chú"}
          <TextArea
            id={`${testPrefix}-note`}
            value={note ?? ""}
            rows={2}
            onChange={(e) => onNote(e.target.value)}
            data-testid={`${testPrefix}-note`}
          />
        </label>
      )}
    </>
  );
}
