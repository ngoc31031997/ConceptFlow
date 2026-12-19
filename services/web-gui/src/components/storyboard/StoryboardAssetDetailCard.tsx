import { useState } from "react";
import { cancelAiRun, type AiChannel, type StoryboardState } from "../../api/client";
import type { StoryboardControls } from "../../hooks/useStoryboard";
import { usePresence } from "../../hooks/usePresence";
import glass from "../../styles/glass.module.css";
import { CHANNEL_LABEL, ChannelButton } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import researchStyles from "../research/research.module.css";
import { Button, Card } from "../ui";
import { UnitStatusChip } from "../units/UnitStatusChip";
import { useAssetDetailRunQueue, type RunQueueSession } from "./RunQueue";
import { assetDetailRunPath, assetsWithoutDetail } from "./storyboardModel";

/** Where the queue stands, as "3/33 · AST-…". */
function placeOf(session: RunQueueSession): string {
  return `${session.total - session.rest.length}/${session.total} · ${session.itemId}`;
}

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
  const [stopping, setStopping] = useState<RunQueueSession | null>(null);
  const [notice, setNotice] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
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

  /** Ends the queue, then cancels the current asset's run while it still waits for its reply. */
  async function stop() {
    if (!queue || !session) return;
    const run = ai.runs[assetDetailRunPath(projectId, session.itemId)];
    queue.stop();
    const where = `Đã dừng ở tài sản ${placeOf(session)}. Chi tiết đã áp dụng được giữ.`;
    if (!run || (run.status !== "running" && run.status !== "waiting")) {
      setNotice({
        tone: "ok",
        text:
          run?.status === "ready" || run?.status === "unreadable"
            ? `${where} Lượt AI của ${session.itemId} chưa áp dụng; mở nó ở nút trạng thái cạnh tài sản đó.`
            : where,
      });
      return;
    }
    setStopping(session);
    try {
      const { stopped, ...cancelled } = await cancelAiRun(ai.service, ai.projectId, run.id);
      ai.put(cancelled);
      setNotice(
        stopped === false
          ? {
              tone: "error",
              text: `Lượt AI của ${session.itemId} chưa dừng hẳn sau thời gian chờ. Đợi vài giây rồi xem lại.`,
            }
          : { tone: "ok", text: `${where} Lượt AI của ${session.itemId} đã huỷ.` },
      );
    } catch (err) {
      setNotice({
        tone: "error",
        text: `Không huỷ được lượt AI của ${session.itemId}: ${err instanceof Error ? err.message : "lỗi không rõ"}`,
      });
    } finally {
      setStopping(null);
    }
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
                : `Đang viết chi tiết ${placeOf(shown)} (${CHANNEL_LABEL[shown.channel]})`}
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
