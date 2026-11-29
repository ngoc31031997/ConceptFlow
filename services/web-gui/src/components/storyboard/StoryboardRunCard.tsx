import type { StoryboardState } from "../../api/client";
import { ChannelButton } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import type { StoryboardControls } from "../../hooks/useStoryboard";
import researchStyles from "../research/research.module.css";
import { Card, Dropdown } from "../ui";
import { useShotsRunQueue } from "./ShotsRunQueue";
import { unitsToWrite, writeBlocker } from "./storyboardModel";

interface StoryboardRunCardProps {
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
}

/**
 * "Chạy AI" of step 11: the model the step runs on, and one button that writes
 * the shots of every unit with none, on the step's channel from Settings (▾ for
 * another). It opens one AI run per empty unit in sequence order, each previewed in
 * that unit's dialog before it is stored; the next unit opens once the current one
 * was applied or dropped, so it reads the stored shots of the unit before it, and
 * closing the dialog ends the run. Frames are drawn on the system, not on an AI channel.
 */
export function StoryboardRunCard({ state, storyboard, readOnly }: StoryboardRunCardProps) {
  const ai = useAiRuns();
  const queue = useShotsRunQueue();
  const toWrite = unitsToWrite(state);
  const blocker = writeBlocker(state);
  const disabled =
    readOnly || storyboard.busy || storyboard.running !== null || queue === null || queue.session !== null;
  const modelOptions = [
    { value: "", label: `Theo mặc định của bước (${state.default_model || "chưa đặt"})` },
    ...state.models.map((m) => ({
      value: m.id,
      label: m.label || m.id,
      hint: m.local ? "chạy trên máy" : undefined,
    })),
  ];

  return (
    <Card data-testid="sb-run">
      <div className={researchStyles.body}>
        <div className={researchStyles.head}>
          <h3>Chạy AI</h3>
          <span className={researchStyles.hint}>
            AI viết từng unit còn trống theo thứ tự chuỗi hình, mỗi unit một lượt, đọc shot của unit
            liền trước để giữ nhất quán. Mỗi unit cho xem trước rồi mới lưu; áp dụng hoặc bỏ lượt
            thì unit kế tiếp mở, đóng hộp thoại là dừng.
          </span>
        </div>
        <div className={researchStyles.actions}>
          <Dropdown
            aria-label="Model của bước"
            value={state.model}
            options={modelOptions}
            onChange={(m) => void storyboard.setModel(m)}
            disabled={disabled}
            data-testid="sb-model"
          />
          <ChannelButton
            channel={ai.defaultChannel}
            label={toWrite.length > 0 ? `Viết shot cho ${toWrite.length} unit còn trống` : "Mọi unit đã có shot"}
            onRun={(c) => queue?.start(c)}
            disabled={disabled || blocker !== "" || toWrite.length === 0}
            unavailable={ai.queue.available ? {} : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }}
            testId="sb-generate"
          />
        </div>
        {blocker && (
          <p className={researchStyles.hint} data-testid="sb-run-blocker">
            {blocker}.
          </p>
        )}
        <p className={researchStyles.hint}>
          Vẽ tài sản ở khối 2 chạy qua kênh AI của bước (API, Extension hoặc Thủ công) và cho xem hình
          trước khi lưu. Dựng khung của shot chạy trên hệ thống (Remotion), không đi qua kênh AI.
        </p>
      </div>

    </Card>
  );
}
