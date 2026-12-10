import { useState } from "react";
import {
  deliveryFileUrl,
  finalQcDocumentUrl,
  type DeliveryPublication,
  type DeliveryState,
  type DeliveryVisibility,
} from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Select, TextInput } from "../ui";
import { VideoPlayer } from "../VideoPlayer";
import { FormDialog } from "../visualplan/PlanDialogs";
import { YoutubeChannels } from "../YoutubeChannels";
import { DeliveryFileDialog, type PreviewFile } from "./DeliveryFileDialog";
import styles from "./delivery.module.css";
import { VISIBILITIES } from "./deliveryModel";

const PUBLICATION_CHIPS = {
  pending: { text: "đang chờ gửi", tone: "run" },
  running: { text: "đang tải lên YouTube", tone: "run" },
  published: { text: "đã đăng", tone: "ok" },
  failed: { text: "đăng thất bại", tone: "bad" },
  cancelled: { text: "đã huỷ", tone: "todo" },
} as const;

const CAPTION_WARNINGS: Record<string, string> = {
  skipped_no_scope: "Video chưa có phụ đề YouTube vì kênh thiếu quyền. Ngắt rồi kết nối lại kênh này.",
  failed: "Video đã đăng nhưng chưa tải được phụ đề. Tải phụ đề lên trong YouTube Studio.",
};

/** One attempt to publish: its standing, the video's address or the reason it failed. */
function Publication({
  publication: p,
  onCancel,
  disabled,
}: {
  publication: DeliveryPublication;
  onCancel: () => void;
  disabled: boolean;
}) {
  const tag = PUBLICATION_CHIPS[p.status];
  return (
    <div className={styles.publication} data-testid={`dl-publication-${p.publish_no}`}>
      <div className={motionStyles.row}>
        <span className={chip(tag.tone)}>{tag.text}</span>
        <span>
          Lượt #{p.publish_no} · bản bàn giao v{p.manifest_version} · {VISIBILITIES[p.visibility]} · {when(p.requested_at)}
        </span>
        <span className={motionStyles.grow} />
        {p.status === "pending" && (
          <Button variant="ghost" disabled={disabled} onClick={onCancel} data-testid={`dl-publish-cancel-${p.publish_no}`}>
            Huỷ lượt đăng
          </Button>
        )}
      </div>
      {p.youtube_video_url && (
        <a href={p.youtube_video_url} target="_blank" rel="noreferrer">
          {p.youtube_video_url}
        </a>
      )}
      {p.status === "failed" && (
        <p className={researchStyles.error} role="alert">
          {p.error}
        </p>
      )}
      {CAPTION_WARNINGS[p.caption_status] && <p role="alert">{CAPTION_WARNINGS[p.caption_status]}</p>}
    </div>
  );
}

/**
 * Block 7 of step 21: publishing the locked version to YouTube. The channel and the visibility
 * come first, the QC report next, and the publish button last; nothing is published from a draft.
 */
export function DeliveryPublishBlock({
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
  const [channelId, setChannelId] = useState<string | null>(null);
  const [visibility, setVisibility] = useState<DeliveryVisibility>("public");
  const [publishAt, setPublishAt] = useState("");
  const [asking, setAsking] = useState(false);
  const [preview, setPreview] = useState<PreviewFile | null>(null);
  const locked = state.status === "locked";
  const master = locked ? state.document?.final_master.path : "";
  const republish = state.publications.some((p) => p.status === "published");
  const retry = state.publications[0]?.status === "failed";
  const label = republish ? "Đăng thêm video mới" : retry ? "Thử đăng lại" : "Đăng lên YouTube";
  const blocker = !locked ? "Chốt bàn giao trước khi đăng." : state.publish_blocker;
  const error = delivery.errorFor("publish");
  const scheduled = visibility === "private" && publishAt !== "";

  return (
    <>
      <div className={styles.pair}>
        <div className={styles.column}>
          {master ? (
            <>
              <span className={researchStyles.hint}>Bản bàn giao v{state.locked_version}</span>
              <VideoPlayer videoSrc={deliveryFileUrl(projectId, master)} />
            </>
          ) : (
            <p className={researchStyles.hint}>Video, phụ đề, thumbnail và mô tả lấy từ gói của bản đã chốt.</p>
          )}
        </div>
        <div className={styles.column}>
          <YoutubeChannels projectId={projectId} onSelectedChannelChange={setChannelId} />
          <label className={styles.field}>
            Hiển thị
            <Select
              value={visibility}
              disabled={readOnly}
              onChange={(e) => setVisibility(e.target.value as DeliveryVisibility)}
              data-testid="dl-visibility"
            >
              {Object.entries(VISIBILITIES).map(([value, text]) => (
                <option key={value} value={value}>
                  {text}
                </option>
              ))}
            </Select>
          </label>
          {visibility === "private" && (
            <label className={styles.field} htmlFor="dl-publish-at">
              Hẹn giờ công khai (không bắt buộc)
              <TextInput
                id="dl-publish-at"
                type="datetime-local"
                value={publishAt}
                disabled={readOnly}
                onChange={(e) => setPublishAt(e.target.value)}
                data-testid="dl-publish-at"
              />
            </label>
          )}
          <div className={motionStyles.row}>
            <span>Báo cáo QC cuối</span>
            <Button
              variant="view"
              onClick={() =>
                setPreview({
                  kind: "text",
                  url: finalQcDocumentUrl(projectId, "final-qc-report.md", false),
                  name: "final-qc-report.md",
                })
              }
              data-testid="dl-qc-report"
            >
              Xem báo cáo
            </Button>
          </div>
        </div>
      </div>
      {state.publications.map((p) => (
        <Publication
          key={p.publish_no}
          publication={p}
          disabled={readOnly || !state.can_run || delivery.isPending("publish")}
          onCancel={() => void delivery.cancelPublish(p.publish_no)}
        />
      ))}
      {blocker && (
        <p className={storyboardStyles.notice} data-testid="dl-publish-blocker">
          Chưa đăng được: {blocker}
        </p>
      )}
      <div className={motionStyles.bar}>
        <span className={researchStyles.hint}>
          {locked && !channelId ? "Nối và chọn một kênh YouTube ở trên." : "Đăng ra ngoài ứng dụng, không rút lại được từ đây."}
        </span>
        <span className={motionStyles.grow} />
        <Button
          variant="impact"
          disabled={readOnly || !locked || !state.can_publish || !channelId}
          onClick={() => setAsking(true)}
          data-testid="dl-publish"
        >
          {label}
        </Button>
      </div>
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="dl-publish-error">
          {error}
        </p>
      )}
      <FormDialog
        open={asking}
        onClose={() => setAsking(false)}
        title="Đăng video lên YouTube?"
        confirmLabel={label}
        confirmVariant="impact"
        onConfirm={() =>
          delivery.publish({
            output_id: "youtube",
            channel_id: channelId ?? undefined,
            visibility,
            publish_at: scheduled ? new Date(publishAt).toISOString() : undefined,
            confirm_republish: republish || undefined,
          })
        }
        hasInput={false}
        testId="dl-publish-dialog"
      >
        <dl className={storyboardStyles.kv}>
          <dt>Bản bàn giao</dt>
          <dd>v{state.locked_version}</dd>
          <dt>Tiêu đề</dt>
          <dd>{state.document?.metadata.title}</dd>
          <dt>Hiển thị</dt>
          <dd>
            {VISIBILITIES[visibility]}
            {scheduled ? ` · công khai lúc ${when(new Date(publishAt).toISOString())}` : ""}
          </dd>
        </dl>
        <ul className={storyboardStyles.noticeList}>
          <li>Video, phụ đề, thumbnail và mô tả của bản đã chốt được tải lên kênh đã chọn.</li>
          {republish && <li>Bản bàn giao đã được đăng trước đó: lần này tạo thêm một video mới trên kênh.</li>}
          <li>Việc này không rút lại được từ ConceptFlow.</li>
        </ul>
      </FormDialog>
      <DeliveryFileDialog file={preview} onClose={() => setPreview(null)} />
    </>
  );
}
