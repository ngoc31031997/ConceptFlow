import { useState } from "react";
import type { DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyBox, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./delivery.module.css";
import { changeImpact, editable, metadataBlockers } from "./deliveryModel";

const TAG_SEPARATOR = ",";

/** The DOM id of the metadata block, for a button that points at it. */
export const METADATA_ID = "dl-metadata";

const splitTags = (text: string) =>
  text
    .split(TAG_SEPARATOR)
    .map((t) => t.trim())
    .filter(Boolean);

/**
 * The title, description and tags that go out with the video, edited together in one dialog with
 * YouTube's limits beside each field. What YouTube would refuse is listed under them. The music
 * credits are built by the machine; the block only says when they are appended to the description.
 */
export function DeliveryMetadataBlock({
  delivery,
  state,
  readOnly,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  readOnly: boolean;
}) {
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [tags, setTags] = useState("");
  const [appendCredits, setAppendCredits] = useState(true);
  const doc = state.document;
  if (!doc) return null;
  const meta = doc.metadata;
  const metaTags = meta.tags ?? [];
  const creditLines = (doc.credits.lines ?? []).length + (doc.credits.extra_lines ?? []).length;
  const locked = !editable(state, readOnly);
  const delivered = state.status === "locked";
  const blockers = metadataBlockers(state);
  const saveLabel = delivered ? `Lưu thành bản nháp v${state.locked_version + 1}` : "Lưu";
  const saveVariant = delivered ? "impact" : "primary";

  const openEdit = () => {
    setTitle(meta.title);
    setDescription(meta.description);
    setTags(metaTags.join(`${TAG_SEPARATOR} `));
    setAppendCredits(meta.append_credits);
    setEditing(true);
  };

  return (
    <div className={styles.column} id={METADATA_ID} data-testid={METADATA_ID}>
      <dl className={storyboardStyles.kv}>
        <dt>Tiêu đề</dt>
        <dd data-testid="dl-meta-title">{meta.title || "(trống)"}</dd>
      </dl>
      <CopyBox text={meta.description} what="mô tả video" copyTestId="dl-copy-description">
        <pre className={styles.text} data-testid="dl-meta-description">
          {meta.description}
        </pre>
      </CopyBox>
      {meta.append_credits && creditLines > 0 && (
        <span className={researchStyles.hint} data-testid="dl-meta-credits-note">
          Ghi công nhạc tự nối vào cuối mô tả.
        </span>
      )}
      <dl className={storyboardStyles.kv}>
        <dt>Tag</dt>
        <dd data-testid="dl-meta-tags">{metaTags.join(", ") || "(không có)"}</dd>
      </dl>
      {blockers.length > 0 && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="status"
          data-testid="dl-meta-blockers"
        >
          <strong>YouTube sẽ không nhận:</strong>
          <ul className={storyboardStyles.noticeList}>
            {blockers.map((b) => (
              <li key={b.text}>{b.text}</li>
            ))}
          </ul>
        </div>
      )}
      {state.status !== "empty" && (
        <div className={motionStyles.bar}>
          <Button variant="ghost" disabled={locked} onClick={openEdit} data-testid="dl-meta-edit">
            Sửa tiêu đề, mô tả, tag
          </Button>
        </div>
      )}
      <FormDialog
        open={editing}
        onClose={() => setEditing(false)}
        title="Sửa tiêu đề, mô tả, tag"
        confirmLabel={saveLabel}
        confirmVariant={saveVariant}
        onConfirm={() =>
          delivery.saveMetadata({
            title,
            description,
            tags: splitTags(tags),
            append_credits: appendCredits,
          })
        }
        size="lg"
        testId="dl-meta-dialog"
      >
        <label className={styles.field}>
          Tiêu đề ({[...title].length}/{state.limits.title_max_chars})
          <TextInput
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            data-testid="dl-meta-title-input"
          />
        </label>
        <label className={styles.field}>
          Mô tả ({[...description].length}/{state.limits.description_max_chars}, chưa tính ghi công)
          <TextArea
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            rows={8}
            data-testid="dl-meta-description-input"
          />
        </label>
        <label className={styles.field}>
          Tag (cách nhau bằng dấu phẩy, tổng tối đa {state.limits.tags_max_chars} ký tự)
          <TextInput
            value={tags}
            onChange={(e) => setTags(e.target.value)}
            data-testid="dl-meta-tags-input"
          />
        </label>
        <label className={motionStyles.row}>
          <input
            type="checkbox"
            checked={appendCredits}
            onChange={(e) => setAppendCredits(e.target.checked)}
            data-testid="dl-meta-append-credits"
          />
          Nối ghi công nhạc vào cuối mô tả
        </label>
        <ul className={storyboardStyles.noticeList}>
          {changeImpact(state).map((line) => (
            <li key={line}>{line}</li>
          ))}
          <li>Video, phụ đề và thumbnail giữ nguyên.</li>
        </ul>
      </FormDialog>
    </div>
  );
}
