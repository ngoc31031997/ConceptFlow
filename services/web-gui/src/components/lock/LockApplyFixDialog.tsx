import { useRef, useState } from "react";
import { scriptBeatUnit } from "../../api/client";
import { useUnitImpact } from "../../hooks/useUnitImpact";
import { beatOfLine } from "../../utils/flow";
import { Button, Dialog } from "../ui";
import { ImpactList } from "../units/ImpactList";
import unitStyles from "../units/units.module.css";
import styles from "./lock.module.css";

/** The finding whose suggestion is about to replace its line. */
export interface ApplyFixTarget {
  id: string;
  /** The line id the suggestion replaces ("b5.1"). */
  line: string;
  /** The replacement line. */
  fix: string;
}

interface LockApplyFixDialogProps {
  projectId: string;
  /** The finding to confirm; null keeps the dialog closed. */
  target: ApplyFixTarget | null;
  /** The script version later steps read today; 0 before the first lock. */
  lockedVersion: number;
  onClose: () => void;
  onConfirm: (target: ApplyFixTarget) => void;
}

/**
 * Confirms replacing a script line with a finding's suggestion
 * (docs/ux-ui-design-rules.md, rule 5): the replacement is a hand edit of the
 * beat's dialogue, so the approved beat waits for review again at the script
 * step, and this step stays closed until it is approved. The dialog names the
 * line and the new text, lists what the server's dependency tracking sends
 * back, and says the old line can only be restored by hand.
 */
export function LockApplyFixDialog({
  projectId,
  target,
  lockedVersion,
  onClose,
  onConfirm,
}: LockApplyFixDialogProps) {
  // The last target stays on screen while the dialog fades out after it was cleared.
  const [shown, setShown] = useState(target);
  if (target !== null && target !== shown) setShown(target);
  const current = target ?? shown;
  const beat = current ? beatOfLine(current.line) : "";
  const impact = useUnitImpact(projectId, scriptBeatUnit(beat), target !== null && beat !== "");
  const confirmRef = useRef<HTMLButtonElement>(null);

  return (
    <Dialog
      open={target !== null}
      onClose={onClose}
      role="alertdialog"
      size="md"
      title={current ? `Thay câu ${current.line} bằng gợi ý?` : ""}
      initialFocusRef={confirmRef}
      testId="lock-apply-dialog"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} data-testid="lock-apply-dialog-cancel">
            Huỷ
          </Button>
          <Button
            ref={confirmRef}
            variant="impact"
            onClick={() => current && onConfirm(current)}
            disabled={impact.items === null}
            data-testid="lock-apply-dialog-confirm"
          >
            Thay câu
          </Button>
        </>
      }
    >
      {current && (
        <div className={styles.applyBody}>
          <div>
            <b>Câu mới của {current.line}:</b>
            <div className={styles.quote} data-testid="lock-apply-dialog-fix">
              {current.fix}
            </div>
          </div>
          <p data-testid="lock-apply-dialog-effect">
            Lời thoại của beat {beat} quay về chờ duyệt ở bước Viết kịch bản. Bước Rà soát và chốt
            đóng lại tới khi bạn duyệt lại beat đó; các beat khác giữ nguyên.
          </p>
          <ImpactList
            head="Đổi lời thoại beat này thì phần phụ thuộc sẽ làm lại:"
            impact={impact}
            testId="lock-apply-dialog-impact"
          />
          {lockedVersion > 0 && (
            <p>
              Thay đổi vào bản nháp phiên bản mới; các bước sau vẫn dùng v{lockedVersion} tới khi
              bạn chốt bản mới.
            </p>
          )}
          <p className={unitStyles.note}>
            Không có nút hoàn tác: muốn lấy lại câu cũ thì sửa tay câu đó ở bước Viết kịch bản.
          </p>
        </div>
      )}
    </Dialog>
  );
}
