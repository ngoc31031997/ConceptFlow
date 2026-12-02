import { useEffect, useState, type ReactNode } from "react";
import { Button, Dialog, type ButtonVariant } from "../ui";
import styles from "./materials.module.css";

interface MaterialConfirmDialogProps {
  open: boolean;
  onClose: () => void;
  /** Runs the action; a rejection is shown inside the dialog and keeps it open. */
  onConfirm: () => Promise<void>;
  title: string;
  /** What is changed or deleted, the impact and whether it can be undone. */
  children: ReactNode;
  confirmLabel: string;
  /** Rule 6: `danger` for a delete, `impact` when later drawings change. */
  variant: Extract<ButtonVariant, "danger" | "impact">;
  testId: string;
  /** Replaces the action's error, e.g. to show a list the server sent with a refusal. */
  errorExtra?: ReactNode;
}

/**
 * A confirmation (docs/ux-ui-design-rules.md, rule 5) in the shared dialog
 * shell whose action is asynchronous: it shows the server's refusal inside the
 * dialog and stays open so the Creator reads it.
 */
export function MaterialConfirmDialog({
  open,
  onClose,
  onConfirm,
  title,
  children,
  confirmLabel,
  variant,
  testId,
  errorExtra,
}: MaterialConfirmDialogProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (open) setError(null);
  }, [open]);

  const confirm = async () => {
    setBusy(true);
    setError(null);
    try {
      await onConfirm();
    } catch (e) {
      setError(e instanceof Error && e.message ? e.message : "Không thực hiện được.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      size="sm"
      role="alertdialog"
      title={title}
      testId={testId}
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Huỷ
          </Button>
          <Button variant={variant} onClick={() => void confirm()} disabled={busy} data-testid={`${testId}-confirm`}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      <div className={styles.confirmBody}>{children}</div>
      {error && (
        <p role="alert" className={styles.error} data-testid={`${testId}-error`}>
          {error}
        </p>
      )}
      {errorExtra}
    </Dialog>
  );
}
