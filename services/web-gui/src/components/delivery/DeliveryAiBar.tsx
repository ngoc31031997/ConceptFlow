import { useState } from "react";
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
import { AiRunDialog, AiRunPill, CHANNEL_LABEL } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyBox } from "../ui";
import styles from "./delivery.module.css";
import { changeImpact, editable } from "./deliveryModel";

/**
 * The two AI actions of step 21, at the top of "Nội dung đăng": the AI writes the title, description
 * and tags from the locked script, or an image prompt for the thumbnail the Creator makes in an
 * image tool. Each runs through the AI run dialog and stores nothing before "Áp dụng kết quả".
 * Needs an AiRunsProvider above it.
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
  const metadataPath = deliveryMetadataAiPath(projectId);
  const thumbnailPath = deliveryThumbnailPromptPath(projectId);
  const can = editable(state, readOnly);
  const metaTitle = state.document?.metadata.title ?? "";

  return (
    <>
      <div className={motionStyles.bar} data-testid="dl-ai-bar">
        <span className={researchStyles.hint}>
          AI đọc kịch bản đã chốt, không xem video. Kênh mặc định: {CHANNEL_LABEL[ai.defaultChannel]} (Cài đặt · Kênh chạy AI).
        </span>
        <span className={motionStyles.grow} />
        <AiRunPill runPath={metadataPath} onOpen={() => setMetadataOpen(true)} testId="dl-ai-metadata-pill" />
        {state.metadata_running && <span className={chip("run")}>AI đang viết metadata…</span>}
        <Button
          variant="run"
          disabled={!can || state.metadata_running}
          onClick={() => setMetadataOpen(true)}
          data-testid="dl-ai-metadata"
        >
          ▶ Chạy AI · viết metadata
        </Button>
        <AiRunPill runPath={thumbnailPath} onOpen={() => setThumbnailOpen(true)} testId="dl-ai-thumbnail-pill" />
        {state.thumbnail_running && <span className={chip("run")}>AI đang viết prompt…</span>}
        <Button
          variant="run"
          disabled={readOnly || !state.can_run || state.status === "empty" || state.thumbnail_running}
          onClick={() => setThumbnailOpen(true)}
          data-testid="dl-ai-thumbnail"
        >
          ▶ Chạy AI · prompt thumbnail
        </Button>
      </div>
      <AiRunDialog
        open={metadataOpen}
        onClose={() => {
          setMetadataOpen(false);
          void delivery.reload();
        }}
        title="AI viết metadata · Xuất & bàn giao"
        runPath={metadataPath}
        describe={(note) => describeAiRequest((external) => writeDeliveryMetadata(projectId, note, { external }))}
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
            <li>Thay tiêu đề, mô tả và tag đang có{metaTitle ? ` (“${metaTitle}”)` : ""}; credits, phụ đề và thumbnail giữ nguyên.</li>
            {changeImpact(state).map((line) => (
              <li key={line}>{line}</li>
            ))}
            <li>Chưa lưu gì cho tới khi bạn bấm “Áp dụng kết quả”.</li>
          </ul>
        }
        onApplied={delivery.reload}
        testId="dl-ai-metadata-dialog"
      />
      <AiRunDialog
        open={thumbnailOpen}
        onClose={() => {
          setThumbnailOpen(false);
          void delivery.reload();
        }}
        title="AI viết prompt thumbnail · Xuất & bàn giao"
        runPath={thumbnailPath}
        describe={(note) => describeAiRequest((external) => writeDeliveryThumbnailPrompt(projectId, note, { external }))}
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
            <li>Lưu prompt sinh ảnh cho video này (thay prompt cũ). Thumbnail và bản bàn giao không đổi.</li>
            <li>AI dựa vào tiêu đề, mô tả đang có và ngôn ngữ hình đã chốt ở bước 8.</li>
            <li>Bạn dán prompt vào công cụ tạo ảnh, rồi tải ảnh lên bằng “Tải ảnh riêng”.</li>
          </ul>
        }
        onApplied={delivery.reload}
        testId="dl-ai-thumbnail-dialog"
      />
    </>
  );
}
