import { useEffect, useRef, useState } from "react";
import { MAX_ANGLE_FIELD_CHARS, type StoryAngleFields } from "../../api/client";
import { sanitizeIdeaText } from "../../utils/sanitizeIdeaText";
import { Button, Dialog, FormField, TextArea } from "../ui";
import unitStyles from "../units/units.module.css";
import styles from "./story.module.css";

interface StoryAngleEditModalProps {
  open: boolean;
  onClose: () => void;
  /** The angle in use; the form starts from it. */
  value: StoryAngleFields;
  /** What saving sends back in later steps, one line each; empty when nothing depends on the story yet. */
  impact: string[];
  /** Saves the angle; a thrown error stays in the dialog. */
  onSave: (fields: StoryAngleFields) => Promise<void>;
}

const FIELDS: { key: keyof StoryAngleFields; label: string; rows: number }[] = [
  { key: "angle", label: "Góc kể", rows: 2 },
  { key: "hook", label: "Tình huống mở", rows: 3 },
  { key: "throughLine", label: "Đường dây (hình ảnh hay ẩn dụ chạy suốt)", rows: 2 },
  { key: "promise", label: "Lời hứa với người xem", rows: 2 },
  { key: "turn", label: "Bước ngoặt", rows: 3 },
];

/**
 * "Tự viết góc" and "Sửa" for the angle (docs/ux-ui-design-rules.md, rule 4): the five fields,
 * then, when later steps depend on the story, what saving sends back, in the same modal (rule 5).
 * A blank field is cleared. The button is orange while something depends on the story (rule 6).
 */
export function StoryAngleEditModal({ open, onClose, value, impact, onSave }: StoryAngleEditModalProps) {
  const [fields, setFields] = useState(value);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // The text to start from is read when the dialog opens, never while it is open: a reload of
  // the page behind it must not overwrite what is typed.
  const latest = useRef(value);
  useEffect(() => {
    latest.current = value;
  });
  useEffect(() => {
    if (!open) return;
    setFields(latest.current);
    setError(null);
  }, [open]);

  const changed = FIELDS.some((f) => fields[f.key].trim() !== latest.current[f.key].trim());
  const tooLong = FIELDS.some((f) => [...fields[f.key]].length > MAX_ANGLE_FIELD_CHARS);

  async function handleSave() {
    if (!changed) {
      onClose();
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await onSave(fields);
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : "Không lưu được góc kể. Thử lại.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Góc kể"
      size="lg"
      hasInput
      testId="story-angle-edit"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} data-testid="story-angle-edit-cancel">
            Huỷ
          </Button>
          <Button
            variant={impact.length > 0 ? "impact" : "primary"}
            onClick={() => void handleSave()}
            loading={saving}
            disabled={saving || tooLong}
            data-testid="story-angle-edit-save"
          >
            {saving ? "Đang lưu…" : "Lưu góc"}
          </Button>
        </>
      }
    >
      {FIELDS.map((f) => (
        <FormField key={f.key} label={f.label}>
          <TextArea
            value={fields[f.key]}
            onChange={(e) => setFields((prev) => ({ ...prev, [f.key]: sanitizeIdeaText(e.target.value) }))}
            rows={f.rows}
            data-testid={`story-angle-edit-${f.key}`}
          />
          <span className={styles.counter}>
            {[...fields[f.key]].length}/{MAX_ANGLE_FIELD_CHARS}
          </span>
        </FormField>
      ))}
      <p className={unitStyles.note}>
        Ô bạn viết thành “Bạn viết”: AI giữ nguyên khi viết lại mạch. Để trống một ô là xoá ô đó.
      </p>
      {impact.length > 0 && (
        <div data-testid="story-angle-edit-impact">
          <p className={unitStyles.note}>Lưu góc sẽ làm những việc sau:</p>
          <ul className={styles.impactList}>
            {impact.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        </div>
      )}
      {error && (
        <p className={unitStyles.error} role="alert">
          {error}
        </p>
      )}
    </Dialog>
  );
}
