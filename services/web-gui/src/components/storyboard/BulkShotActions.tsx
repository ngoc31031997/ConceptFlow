import { useRef, useState } from "react";
import type { StoryboardState } from "../../api/client";
import type { StoryboardControls } from "../../hooks/useStoryboard";
import researchStyles from "../research/research.module.css";
import { Button } from "../ui";
import { approvableShots, redrawableStaleShots } from "./storyboardModel";
import styles from "./storyboard.module.css";

interface BulkShotActionsProps {
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
  /** Prefix of the test ids, so the shots block and the review block each have their own. */
  testId: string;
}

/**
 * The two actions that clear many shots at once, in the order they are done:
 * draw again every stale frame (one shot after another, on the system's drawer;
 * a shot whose frame comes out different goes back to review), then approve
 * every shot that can be approved.
 */
export function BulkShotActions({ state, storyboard, readOnly, testId }: BulkShotActionsProps) {
  const [progress, setProgress] = useState<{ done: number; total: number; shotId: string } | null>(null);
  const stopRef = useRef(false);
  const stale = redrawableStaleShots(state);
  const ready = approvableShots(state);
  const disabled = readOnly || storyboard.busy || storyboard.running !== null || progress !== null;
  const noKit = state.kit.missing;

  /** Draws the stale frames one by one; stops at the first failure or when the Creator stops it. */
  async function redrawAll() {
    const queue = stale.map((s) => ({ unitId: s.unit_id, shotId: s.shot_id }));
    stopRef.current = false;
    try {
      for (let i = 0; i < queue.length; i++) {
        if (stopRef.current) break;
        setProgress({ done: i, total: queue.length, shotId: queue[i].shotId });
        if (!(await storyboard.redrawFrame(queue[i].unitId, queue[i].shotId))) break;
      }
    } finally {
      setProgress(null);
    }
  }

  return (
    <span className={styles.foot} data-testid={testId}>
      {progress ? (
        <>
          <span className={`${researchStyles.chip} ${researchStyles.chipRun}`} data-testid={`${testId}-progress`}>
            Đang vẽ {progress.shotId} · xong {progress.done}/{progress.total}
          </span>
          <span className={researchStyles.hint}>Một khung có thể mất tới vài chục giây.</span>
          <Button variant="ghost" onClick={() => (stopRef.current = true)} data-testid={`${testId}-stop`}>
            Dừng sau khung này
          </Button>
        </>
      ) : (
        <Button
          variant="run"
          onClick={() => void redrawAll()}
          disabled={disabled || stale.length === 0 || noKit}
          title={
            noKit
              ? state.kit.message
              : stale.length === 0
                ? "Không có khung cũ nào cần vẽ lại"
                : "Vẽ lại lần lượt mọi khung cũ (không dùng AI); shot đã duyệt có khung mới về “Chưa duyệt” để bạn xem lại"
          }
          data-testid={`${testId}-redraw`}
        >
          Vẽ lại khung cũ{stale.length > 0 ? ` · ${stale.length}` : ""}
        </Button>
      )}
      <Button
        variant="primary"
        onClick={() => void storyboard.approveAll()}
        disabled={disabled || ready.length === 0}
        title={
          ready.length === 0
            ? stale.length > 0
              ? `Chưa có shot nào chờ duyệt. ${stale.length} shot có khung cũ: bấm “Vẽ lại khung cũ” trước, các shot có khung mới về “Chưa duyệt” rồi duyệt ở đây.`
              : "Không còn shot nào chờ duyệt"
            : "Duyệt mọi shot còn lại; shot có lỗi máy kiểm hoặc khung cũ ở lại"
        }
        data-testid={`${testId}-approve`}
      >
        Duyệt tất cả shot còn lại{ready.length > 0 ? ` · ${ready.length}` : ""}
      </Button>
    </span>
  );
}
