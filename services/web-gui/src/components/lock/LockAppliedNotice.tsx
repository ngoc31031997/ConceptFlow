import { useState } from "react";
import { Link } from "react-router-dom";
import { usePresence } from "../../hooks/usePresence";
import glass from "../../styles/glass.module.css";
import { beatOfLine, scriptLineRoute } from "../../utils/flow";
import researchStyles from "../research/research.module.css";
import { Button } from "../ui";
import styles from "./lock.module.css";

interface LockAppliedNoticeProps {
  projectId: string;
  /** The line a suggestion replaced; null hides the notice. */
  line: string | null;
  onClose: () => void;
}

/**
 * A small banner after "Áp dụng gợi ý": which line was replaced, that its beat
 * waits for review again at the script step and that this step opens again
 * once it is approved, with a way to that line. It slides in and out.
 */
export function LockAppliedNotice({ projectId, line, onClose }: LockAppliedNoticeProps) {
  // The last line stays on screen while the notice slides out after it was cleared.
  const [shown, setShown] = useState(line);
  if (line !== null && line !== shown) setShown(line);
  const { mounted, closing } = usePresence(line !== null);
  if (!mounted || shown === null) return null;
  const beat = beatOfLine(shown);
  return (
    <div
      className={`${styles.applied} ${closing ? glass.revealOut : glass.reveal}`}
      role="status"
      data-testid="lock-applied-notice"
    >
      <span className={styles.appliedText}>
        Đã thay câu {shown} bằng gợi ý. Lời thoại của beat {beat} đang chờ duyệt lại ở bước Viết
        kịch bản; duyệt xong thì bước Rà soát và chốt mở lại.
      </span>
      <span className={styles.appliedActions}>
        <Link to={scriptLineRoute(projectId, shown)} data-testid="lock-applied-open-line">
          <Button variant="view" className={researchStyles.sm} type="button">
            Mở câu đó
          </Button>
        </Link>
        <button
          type="button"
          className={styles.appliedClose}
          onClick={onClose}
          aria-label="Đóng thông báo"
          title="Đóng thông báo"
          data-testid="lock-applied-close"
        >
          ×
        </button>
      </span>
    </div>
  );
}
