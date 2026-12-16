import { useRef, useState } from "react";
import {
  deliveryMetadataAiPath,
  deliveryThumbnailPromptPath,
  describeAiRequest,
  writeDeliveryMetadata,
  writeDeliveryThumbnailPrompt,
  type DeliveryMetadataPreview,
  type DeliveryState,
  type DeliveryThumbnailPromptPreview,
} from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import type { AiChannel } from "../../api/client";
import { AiRunDialog, AiRunPill, CHANNEL_LABEL } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyBox } from "../ui";
import styles from "./delivery.module.css";
import { changeImpact, editable } from "./deliveryModel";

/** Whether the thumbnail prompt cannot be written now: read-only, nothing to read, or already running. */
export function thumbnailPromptDisabled(state: DeliveryState, readOnly: boolean): boolean {
  return readOnly || !state.can_run || state.status === "empty" || state.thumbnail_running;
}

/**
 * The AI run dialog that writes the image prompt for the thumbnail. It mounts only while `open`, so
 * `autoChannel` (run at once on that channel, no note form) applies to each opening. Stores nothing
 * before "Áp dụng kết quả".
 */
export function ThumbnailPromptDialog({
  delivery,
  projectId,
  open,
  onClose,
  autoChannel,
}: {
  delivery: DeliveryControls;
  projectId: string;
  open: boolean;
  onClose: () => void;
  autoChannel?: AiChannel;
}) {
  if (!open) return null;
  const thumbnailPath = deliveryThumbnailPromptPath(projectId);
  return (
    <AiRunDialog
      open
      autoChannel={autoChannel}
      onClose={() => {
        onClose();
        void delivery.reload();
      }}
      title="AI viết prompt thumbnail · Xuất & bàn giao"
      runPath={thumbnailPath}
      describe={(note) =>
        describeAiRequest((external) => writeDeliveryThumbnailPrompt(projectId, note, { external }))
      }
      renderPreview={(p) => {
        const preview = p as DeliveryThumbnailPromptPreview;
        return (
          <CopyBox text={preview.prompt} what="prompt thumbnail">
            <pre className={styles.text} data-testid="dl-ai-thumbnail-preview">
              {preview.prompt}
            </pre>
          </CopyBox>
        );
      }}
      impact={
        <ul className={storyboardStyles.noticeList}>
          <li>
            Lưu prompt sinh ảnh cho video này (thay prompt cũ). Thumbnail và bản bàn giao không đổi.
          </li>
          <li>AI dựa vào tiêu đề, mô tả đang có và ngôn ngữ hình đã chốt ở bước 8.</li>
          <li>Bạn dán prompt vào công cụ tạo ảnh, rồi tải ảnh lên bằng “Tải ảnh lên”.</li>
        </ul>
      }
      onApplied={delivery.reload}
      testId="dl-ai-thumbnail-dialog"
    />
  );
}

/**
 * The AI action of step 21: one button writes the title, description and tags from the locked script,
 * then, once the Creator applied that, the image prompt for the thumbnail from the new title and
 * description. Each part runs through the AI run dialog and stores nothing before "Áp dụng kết quả";
 * a dropped or merely closed metadata run does not start the thumbnail. Needs an AiRunsProvider above it.
 */
export function DeliveryAiBar({
  delivery,
  state,
  projectId,
  readOnly,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  projectId: string;
  readOnly: boolean;
}) {
  const ai = useAiRuns();
  const [metadataOpen, setMetadataOpen] = useState(false);
  const [thumbnailOpen, setThumbnailOpen] = useState(false);
  /** The channel the thumbnail run starts on at once, set only when it follows the metadata run. */
  const [thumbnailAuto, setThumbnailAuto] = useState<AiChannel | undefined>(undefined);
  const metadataApplied = useRef(false);
  const runsNow = useRef(ai.runs);
  runsNow.current = ai.runs;
  const metadataPath = deliveryMetadataAiPath(projectId);
  const thumbnailPath = deliveryThumbnailPromptPath(projectId);
  const can = editable(state, readOnly);
  const metaTitle = state.document?.metadata.title ?? "";

  /** Opens the thumbnail dialog on its own, showing the open run or the note form. */
  function openThumbnail() {
    setThumbnailAuto(undefined);
    setThumbnailOpen(true);
  }

  /** The metadata run was applied or dropped: only an applied one goes on to the thumbnail prompt. */
  function metadataSettled() {
    setMetadataOpen(false);
    void delivery.reload();
    if (!metadataApplied.current) return;
    metadataApplied.current = false;
    setThumbnailAuto(runsNow.current[metadataPath]?.channel ?? ai.defaultChannel);
    setThumbnailOpen(true);
  }

  return (
    <>
      <div className={motionStyles.bar} data-testid="dl-ai-bar">
        <span className={researchStyles.hint}>
          AI đọc kịch bản đã chốt, không xem video. Kênh mặc định:{" "}
          {CHANNEL_LABEL[ai.defaultChannel]} (Cài đặt · Kênh chạy AI).
        </span>
        <span className={motionStyles.grow} />
        <AiRunPill
          runPath={metadataPath}
          onOpen={() => setMetadataOpen(true)}
          testId="dl-ai-metadata-pill"
        />
        {state.metadata_running && <span className={chip("run")}>AI đang viết metadata…</span>}
        <AiRunPill runPath={thumbnailPath} onOpen={openThumbnail} testId="dl-ai-thumbnail-pill" />
        {state.thumbnail_running && <span className={chip("run")}>AI đang viết prompt…</span>}
        <Button
          variant="run"
          disabled={!can || state.metadata_running}
          onClick={() => setMetadataOpen(true)}
          data-testid="dl-ai-run"
        >
          ▶ AI viết giúp
        </Button>
      </div>
      <AiRunDialog
        open={metadataOpen}
        onClose={() => {
          metadataApplied.current = false;
          setMetadataOpen(false);
          void delivery.reload();
        }}
        title="AI viết metadata · Xuất & bàn giao"
        runPath={metadataPath}
        describe={(note) =>
          describeAiRequest((external) => writeDeliveryMetadata(projectId, note, { external }))
        }
        renderPreview={(p) => {
          const preview = p as DeliveryMetadataPreview;
          return (
            <dl className={storyboardStyles.kv} data-testid="dl-ai-metadata-preview">
              <dt>Tiêu đề</dt>
              <dd>{preview.title}</dd>
              <dt>Tag</dt>
              <dd>{(preview.tags ?? []).join(", ") || "(không có)"}</dd>
              <dt>Mô tả</dt>
              <dd>
                <pre className={styles.text}>{preview.description}</pre>
              </dd>
            </dl>
          );
        }}
        impact={
          <ul className={storyboardStyles.noticeList}>
            <li>
              Thay tiêu đề, mô tả và tag đang có{metaTitle ? ` (“${metaTitle}”)` : ""}; credits, phụ
              đề và thumbnail giữ nguyên.
            </li>
            {changeImpact(state).map((line) => (
              <li key={line}>{line}</li>
            ))}
            <li>Sau khi áp dụng, AI viết tiếp prompt thumbnail từ tiêu đề và mô tả mới.</li>
            <li>Chưa lưu gì cho tới khi bạn bấm “Áp dụng kết quả”.</li>
          </ul>
        }
        onApplied={async () => {
          metadataApplied.current = true;
          await delivery.reload();
        }}
        onSettled={metadataSettled}
        testId="dl-ai-metadata-dialog"
      />
      <ThumbnailPromptDialog
        delivery={delivery}
        projectId={projectId}
        open={thumbnailOpen}
        autoChannel={thumbnailAuto}
        onClose={() => setThumbnailOpen(false)}
      />
    </>
  );
}
