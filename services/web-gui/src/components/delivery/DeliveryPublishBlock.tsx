import { useEffect, useState } from "react";
import {
  deliveryFileUrl,
  listYoutubeAccounts,
  type DeliveryPublication,
  type DeliveryState,
  type DeliveryVisibility,
} from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { visualErrorText } from "../../hooks/useVisualConcept";
import glass from "../../styles/glass.module.css";
import { when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Select, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./delivery.module.css";
import { VISIBILITIES, awaitingExport, deliveredZip, publishing } from "./deliveryModel";

const PUBLICATION_CHIPS = {
  pending: { text: "đang chờ gửi", tone: "run" },
  running: { text: "đang tải lên YouTube", tone: "run" },
  published: { text: "đã đăng", tone: "ok" },
  failed: { text: "đăng thất bại", tone: "bad" },
  cancelled: { text: "đã huỷ", tone: "todo" },
} as const;

/** The chip of a pending publication that waits for its version's package to be exported. */
const AWAITING_EXPORT_CHIP = { text: "đang xuất gói", tone: "run" } as const;

const CAPTION_WARNINGS: Record<string, string> = {
  skipped_no_scope:
    "Video chưa có phụ đề YouTube vì kênh thiếu quyền. Ngắt rồi kết nối lại kênh này.",
  failed: "Video đã đăng nhưng chưa tải được phụ đề. Tải phụ đề lên trong YouTube Studio.",
};

/** One attempt to publish: its standing, the video's address or the reason it failed. */
function Publication({
  publication: p,
  onCancel,
  disabled,
  cancelling,
}: {
  publication: DeliveryPublication;
  onCancel: () => void;
  disabled: boolean;
  cancelling: boolean;
}) {
  const waiting = p.status === "pending" && p.awaits_export;
  const tag = waiting ? AWAITING_EXPORT_CHIP : PUBLICATION_CHIPS[p.status];
  return (
    <div className={styles.publication} data-testid={`dl-publication-${p.publish_no}`}>
      <div className={motionStyles.row}>
        <span className={chip(tag.tone)} data-testid={`dl-publication-chip-${p.publish_no}`}>
          {tag.text}
        </span>
        <span>
          Lượt #{p.publish_no} · bản v{p.manifest_version} · {VISIBILITIES[p.visibility]} ·{" "}
          {when(p.requested_at)}
        </span>
        <span className={motionStyles.grow} />
        {p.status === "pending" && (
          <Button
            variant="ghost"
            disabled={disabled}
            loading={cancelling}
            onClick={onCancel}
            data-testid={`dl-publish-cancel-${p.publish_no}`}
          >
            Huỷ lượt đăng
          </Button>
        )}
      </div>
      {waiting && (
        <span className={researchStyles.hint}>Máy đang xuất gói; xong là tự tải lên YouTube.</span>
      )}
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
      {CAPTION_WARNINGS[p.caption_status] && (
        <p role="alert">{CAPTION_WARNINGS[p.caption_status]}</p>
      )}
    </div>
  );
}

/**
 * The name of the channel the confirmation publishes to, read when the confirmation opens so it
 * names the channel picked in "Kênh". Until it is read, or when it cannot be, the channel id stands in.
 */
function useChannelTitle(channelId: string | null, open: boolean) {
  const [title, setTitle] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!open || !channelId) return;
    let cancelled = false;
    setTitle(null);
    setError(null);
    listYoutubeAccounts().then(
      (accounts) => {
        if (cancelled) return;
        const found = (Array.isArray(accounts) ? accounts : []).find(
          (a) => a.channel_id === channelId,
        );
        setTitle(found?.channel_title ?? null);
      },
      (err) => {
        if (!cancelled) setError(visualErrorText(err));
      },
    );
    return () => {
      cancelled = true;
    };
  }, [channelId, open]);
  return { title, error };
}

/**
 * The end of the "Đăng lên YouTube" column: the visibility (and a scheduled release), what keeps the
 * video from being published, the publications so far, the "Đăng" button and the zip of the delivered
 * package. "Đăng" asks once; with a draft open the server exports its package first and publishes it
 * once exported, which the confirmation says.
 */
export function DeliveryPublishBlock({
  delivery,
  state,
  projectId,
  readOnly,
  channelId,
  onOpenStep,
  onOpenContent,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  projectId: string;
  readOnly: boolean;
  /** The channel chosen in "Kênh"; null while none is connected or chosen. */
  channelId: string | null;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
  /** Shows the title, description and tags, where a metadata blocker is fixed. */
  onOpenContent: () => void;
}) {
  const [visibility, setVisibility] = useState<DeliveryVisibility>("public");
  const [publishAt, setPublishAt] = useState("");
  const [asking, setAsking] = useState(false);
  const channel = useChannelTitle(channelId, asking);
  const republish = state.publications.some((p) => p.status === "published");
  const retry = state.publications[0]?.status === "failed";
  const label = republish ? "Đăng thêm video mới" : retry ? "Thử đăng lại" : "Đăng lên YouTube";
  const running = publishing(state);
  const runningLabel = awaitingExport(state) ? "Đang xuất gói…" : "Đang tải lên YouTube…";
  const blockers = state.status === "empty" ? [] : state.export_blockers;
  const blocker =
    state.status === "empty" || state.can_publish || blockers.length > 0
      ? ""
      : state.publish_blocker;
  const error = delivery.errorFor("publish");
  const scheduled = visibility === "private" && publishAt !== "";
  const zipPath = deliveredZip(state);
  const versionText = state.needs_export
    ? `bản nháp v${state.version}`
    : `bản bàn giao v${state.locked_version}`;

  return (
    <div className={styles.column} data-testid="dl-publish-block">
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
      {blockers.length > 0 && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="dl-export-blockers"
        >
          <strong>Chưa đăng được:</strong>
          {blockers.map((b, i) => (
            <div key={`${b.code}-${b.text}`} className={motionStyles.checkRow}>
              <span className={motionStyles.grow}>{b.text}</span>
              {b.fix_step ? (
                <Button
                  variant="view"
                  onClick={() => onOpenStep(b.fix_step ?? 0)}
                  data-testid={`dl-blocker-step-${i}`}
                >
                  Mở bước {b.fix_step}
                </Button>
              ) : (
                b.code.startsWith("DL-META") && (
                  <Button
                    variant="view"
                    onClick={onOpenContent}
                    data-testid={`dl-blocker-content-${i}`}
                  >
                    Sửa tiêu đề, mô tả, tag
                  </Button>
                )
              )}
            </div>
          ))}
        </div>
      )}
      {blocker && (
        <p className={storyboardStyles.notice} data-testid="dl-publish-blocker">
          Chưa đăng được: {blocker}
        </p>
      )}
      {state.publications.map((p) => (
        <Publication
          key={p.publish_no}
          publication={p}
          disabled={readOnly || !state.can_run || delivery.isPending("publish")}
          cancelling={delivery.isPending("publish")}
          onCancel={() => void delivery.cancelPublish(p.publish_no)}
        />
      ))}
      <div className={motionStyles.bar}>
        <span className={researchStyles.hint}>
          {state.can_publish && !channelId
            ? "Nối và chọn một kênh YouTube ở mục Kênh phía trên."
            : state.can_publish && state.needs_export
              ? "Máy xuất gói trước rồi tải lên. Đăng ra ngoài ứng dụng, không rút lại được từ đây."
              : "Đăng ra ngoài ứng dụng, không rút lại được từ đây."}
        </span>
        <span className={motionStyles.grow} />
        <Button
          variant="impact"
          disabled={readOnly || !state.can_publish || !channelId}
          loading={running}
          onClick={() => setAsking(true)}
          data-testid="dl-publish"
        >
          {running ? runningLabel : label}
        </Button>
      </div>
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="dl-publish-error">
          {error}
        </p>
      )}
      {zipPath && (
        <div className={researchStyles.actions}>
          <a
            className={`${glass.ghostBtn} ${styles.download}`}
            href={deliveryFileUrl(projectId, zipPath)}
            download
            data-testid="dl-download-zip"
          >
            Tải gói về máy (zip)
          </a>
          <span className={researchStyles.hint}>Gói của bản bàn giao v{state.locked_version}.</span>
        </div>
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
          <dt>Kênh</dt>
          <dd data-testid="dl-publish-channel">{channel.title ?? channelId}</dd>
          <dt>Tiêu đề</dt>
          <dd>{state.document?.metadata.title}</dd>
          <dt>Hiển thị</dt>
          <dd>
            {VISIBILITIES[visibility]}
            {scheduled ? ` · công khai lúc ${when(new Date(publishAt).toISOString())}` : ""}
          </dd>
        </dl>
        {channel.error && (
          <p className={researchStyles.error} role="alert" data-testid="dl-publish-channel-error">
            Không đọc được tên kênh: {channel.error}
          </p>
        )}
        <ul className={storyboardStyles.noticeList}>
          {state.needs_export && (
            <li data-testid="dl-publish-needs-export">
              Máy sẽ xuất gói trước rồi mới tải lên YouTube.
            </li>
          )}
          <li>Video, phụ đề, thumbnail và mô tả của {versionText} được tải lên kênh đã chọn.</li>
          {republish && (
            <li>Video đã được đăng trước đó: lần này tạo thêm một video mới trên kênh.</li>
          )}
          <li>Việc này không rút lại được từ ConceptFlow.</li>
        </ul>
      </FormDialog>
    </div>
  );
}
