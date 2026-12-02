import { useEffect, useState } from "react";
import { updateDrawerGuide, type DrawerGuide } from "../../api/client";
import { Button, Dialog, TextArea } from "../ui";
import { GUIDE_TITLE } from "./guideTitle";
import styles from "./materials.module.css";

interface DrawerGuideDialogProps {
  /** The guide being edited; null closes the dialog. */
  guide: DrawerGuide | null;
  onClose: () => void;
  onSaved: () => void;
}

/**
 * Edit a drawer guide's wording in an `xl` modal with a mono textarea. The
 * text is set when the dialog opens, so a reload behind it keeps what was
 * typed. The server's 400 (unknown variable, missing {{materials}}) shows here.
 */
export function DrawerGuideDialog({ guide, onClose, onSaved }: DrawerGuideDialogProps) {
  const [text, setText] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const kind = guide?.kind;

  useEffect(() => {
    if (!guide) return;
    setText(guide.template_text);
    setError(null);
    // Typed text must survive the page behind reloading the same guide.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kind]);

  const save = async () => {
    if (!guide) return;
    setBusy(true);
    setError(null);
    try {
      await updateDrawerGuide(guide.kind, text);
      onSaved();
    } catch (e) {
      setError(e instanceof Error && e.message ? e.message : "Không lưu được hướng dẫn.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={guide !== null}
      onClose={onClose}
      size="xl"
      hasInput
      title={guide ? `Sửa hướng dẫn bộ vẽ · ${GUIDE_TITLE[guide.kind]}` : "Sửa hướng dẫn bộ vẽ"}
      testId="drawer-guide-form"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Huỷ
          </Button>
          <Button onClick={() => void save()} disabled={busy || text.trim() === ""} data-testid="drawer-guide-save">
            Lưu hướng dẫn
          </Button>
        </>
      }
    >
      <TextArea
        className={styles.mono}
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={22}
        spellCheck={false}
        aria-label="Nội dung hướng dẫn"
        data-testid="drawer-guide-text"
      />
      <p className={styles.hint}>
        Biến cho phép: {guide && guide.variables.length > 0 ? guide.variables.map((v) => `{{${v}}}`).join(", ") : "không có"}. Lần vẽ sau của AI dùng câu chữ này; hình đã vẽ không đổi.
      </p>
      {error && (
        <p role="alert" className={styles.error} data-testid="drawer-guide-error">
          {error}
        </p>
      )}
    </Dialog>
  );
}
