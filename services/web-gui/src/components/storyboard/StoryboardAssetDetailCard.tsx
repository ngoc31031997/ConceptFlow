import type { AiChannel, StoryboardState } from "../../api/client";
import type { StoryboardControls } from "../../hooks/useStoryboard";
import { usePresence } from "../../hooks/usePresence";
import glass from "../../styles/glass.module.css";
import { CHANNEL_LABEL, ChannelButton } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import researchStyles from "../research/research.module.css";
import { Button, Card } from "../ui";
import { UnitStatusChip } from "../units/UnitStatusChip";
import { useAssetDetailRunQueue } from "./RunQueue";
import { assetDetailRunPath, assetsWithoutDetail } from "./storyboardModel";
import { queuePlace, useRunQueueStop } from "./useRunQueueStop";

const STOP_WORDS = {
  item: "tài sản",
  kept: "Chi tiết đã áp dụng được giữ.",
  pill: "cạnh tài sản đó",
};

interface StoryboardAssetDetailCardProps {
  projectId: string;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
}

/**
 * The second phase of the asset list: writing the detail of each asset the list named. One button
 * runs every asset without detail on the step's channel (▾ for another), one AI run per asset in list
 * order, each previewed in that asset's own dialog before it is stored; the card shows which asset is
 * being written and stops the queue and the run in flight. One asset's detail is written from its row.
 */
export function StoryboardAssetDetailCard({
  projectId,
  state,
  storyboard,
  readOnly,
}: StoryboardAssetDetailCardProps) {
  const ai = useAiRuns();
  const queue = useAssetDetailRunQueue();
  const session = queue?.session ?? null;
  const { stopping, notice, setNotice, stop } = useRunQueueStop(
    queue,
    (assetId) => assetDetailRunPath(projectId, assetId),
    STOP_WORDS,
  );
  const shown = session ?? stopping;
  const presence = usePresence(shown !== null);
  const missing = assetsWithoutDetail(state);
  const total = state.assets.items.length;
  const disabled =
    readOnly ||
    storyboard.busy ||
    storyboard.running !== null ||
    queue === null ||
    session !== null;

  function start(channel: AiChannel) {
    setNotice(null);
    queue?.start(channel);
  }

  return (
    <Card data-testid="sb-detail-run">
      <div className={researchStyles.body}>
        <div className={researchStyles.head}>
          <h3>Viết chi tiết tài sản</h3>
          <span className={researchStyles.hint} data-testid="sb-detail-counts">
            {state.assets.with_detail}/{total} tài sản đã có chi tiết · phải có chi tiết mới vẽ được
          </span>
        </div>
        <div className={researchStyles.actions}>
          <ChannelButton
            channel={ai.defaultChannel}
            label={
              missing.length > 0
                ? `Viết chi tiết cho ${missing.length} tài sản`
                : "Mọi tài sản đã có chi tiết"
            }
            onRun={start}
            disabled={disabled || missing.length === 0}
            unavailable={
              ai.queue.available
                ? {}
                : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }
            }
            testId="sb-detail-generate"
          />
        </div>
        {presence.mounted && shown && (
          <div
            className={`${researchStyles.actions} ${presence.closing ? glass.revealOut : glass.reveal}`}
            role="status"
            data-testid="sb-detail-progress"
          >
            <UnitStatusChip state="running" />
            <span>
              {stopping
                ? `Đang dừng lượt AI của ${stopping.itemId}…`
                : `Đang viết chi tiết ${queuePlace(shown)} (${CHANNEL_LABEL[shown.channel]})`}
            </span>
            <Button
              variant="ghost"
              onClick={() => void stop()}
              loading={stopping !== null}
              disabled={session === null}
              data-testid="sb-detail-stop"
            >
              {stopping ? "Đang dừng…" : "Dừng"}
            </Button>
          </div>
        )}
        {notice && (
          <p
            className={notice.tone === "ok" ? researchStyles.hint : researchStyles.error}
            role="status"
            data-testid="sb-detail-notice"
          >
            {notice.text}
          </p>
        )}
        <p className={researchStyles.hint}>
          Mỗi tài sản một lượt, theo thứ tự danh sách: AI chỉ đọc mục khái niệm của tài sản, bảng
          màu, các unit tài sản xuất hiện và tóm tắt các tài sản khác (có màu của tài sản đã viết
          trước). Mỗi tài sản cho xem trước rồi mới lưu; áp dụng hoặc bỏ lượt thì tài sản kế tiếp
          mở, đóng hộp thoại hoặc bấm Dừng là dừng. Từng tài sản cũng viết riêng được ở dòng của nó.
        </p>
      </div>
    </Card>
  );
}
