import { useState } from "react";
import type { DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyBox, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./delivery.module.css";
import { changeImpact, editable, licenseDate, metadataBlockers } from "./deliveryModel";

const TAG_SEPARATOR = ",";

const splitTags = (text: string) =>
  text
    .split(TAG_SEPARATOR)
    .map((t) => t.trim())
    .filter(Boolean);

const splitLines = (text: string) =>
  text
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean);

/** What saving the metadata or the credits does to the delivery. */
function Impact({ state, keeps }: { state: DeliveryState; keeps: string }) {
  return (
    <ul className={storyboardStyles.noticeList}>
      {changeImpact(state).map((line) => (
        <li key={line}>{line}</li>
      ))}
      <li>{keeps}</li>
    </ul>
  );
}

/**
 * The title, description and tags that go out with the video, and the credits built from the audio
 * licences, to which the Creator may add lines. What YouTube would refuse is listed under them.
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
  const [addingCredits, setAddingCredits] = useState(false);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [tags, setTags] = useState("");
  const [appendCredits, setAppendCredits] = useState(true);
  const [extra, setExtra] = useState("");
  const doc = state.document;
  if (!doc) return null;
  const meta = doc.metadata;
  const metaTags = meta.tags ?? [];
  const lines = doc.credits.lines ?? [];
  const extraLines = doc.credits.extra_lines ?? [];
  const licenses = doc.credits.audio_licenses ?? [];
  const creditsText = [...lines, ...extraLines].join("\n");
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
    <>
      <div className={styles.pair}>
        <div className={styles.column}>
          <dl className={storyboardStyles.kv}>
            <dt>Tiêu đề</dt>
            <dd data-testid="dl-meta-title">{meta.title || "(trống)"}</dd>
            <dt>Tag</dt>
            <dd data-testid="dl-meta-tags">{metaTags.join(", ") || "(không có)"}</dd>
            <dt>Ngôn ngữ</dt>
            <dd>{meta.language}</dd>
            <dt>Credits</dt>
            <dd>{meta.append_credits ? "thêm vào cuối mô tả" : "không thêm vào mô tả"}</dd>
          </dl>
          <CopyBox text={meta.description} what="mô tả video" copyTestId="dl-copy-description">
            <pre className={styles.text} data-testid="dl-meta-description">
              {meta.description}
            </pre>
          </CopyBox>
        </div>
        <div className={styles.column}>
          <h4>Credits (kèm giấy phép audio)</h4>
          <CopyBox text={creditsText} what="credits" copyTestId="dl-copy-credits">
            <pre className={styles.text} data-testid="dl-credits">
              {creditsText}
            </pre>
          </CopyBox>
          {licenses.map((l) => (
            <div key={l.track_id} className={motionStyles.checkRow}>
              <span className={chip("todo")}>{l.license_ref || "không mã"}</span>
              <span>
                {l.track_id} · {l.title} · {l.expires_on ? `giấy phép đến ${licenseDate(l.expires_on)}` : "không hạn"}
              </span>
            </div>
          ))}
        </div>
      </div>
      {blockers.length > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} role="status" data-testid="dl-meta-blockers">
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
            Sửa metadata
          </Button>
          <Button
            variant="ghost"
            disabled={locked}
            onClick={() => {
              setExtra(extraLines.join("\n"));
              setAddingCredits(true);
            }}
            data-testid="dl-credits-edit"
          >
            Sửa dòng ghi công thêm
          </Button>
        </div>
      )}
      <FormDialog
        open={editing}
        onClose={() => setEditing(false)}
        title="Sửa metadata"
        confirmLabel={saveLabel}
        confirmVariant={saveVariant}
        onConfirm={() =>
          delivery.saveMetadata({ title, description, tags: splitTags(tags), append_credits: appendCredits })
        }
        size="lg"
        testId="dl-meta-dialog"
      >
        <label className={styles.field}>
          Tiêu đề ({[...title].length}/{state.limits.title_max_chars})
          <TextInput value={title} onChange={(e) => setTitle(e.target.value)} data-testid="dl-meta-title-input" />
        </label>
        <label className={styles.field}>
          Mô tả ({[...description].length}/{state.limits.description_max_chars}, chưa tính credits)
          <TextArea
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            rows={8}
            data-testid="dl-meta-description-input"
          />
        </label>
        <label className={styles.field}>
          Tag (cách nhau bằng dấu phẩy, tổng tối đa {state.limits.tags_max_chars} ký tự)
          <TextInput value={tags} onChange={(e) => setTags(e.target.value)} data-testid="dl-meta-tags-input" />
        </label>
        <label className={motionStyles.row}>
          <input
            type="checkbox"
            checked={appendCredits}
            onChange={(e) => setAppendCredits(e.target.checked)}
            data-testid="dl-meta-append-credits"
          />
          Thêm credits vào mô tả
        </label>
        <Impact state={state} keeps="Video, phụ đề và thumbnail giữ nguyên." />
      </FormDialog>
      <FormDialog
        open={addingCredits}
        onClose={() => setAddingCredits(false)}
        title="Sửa dòng ghi công thêm"
        confirmLabel={saveLabel}
        confirmVariant={saveVariant}
        onConfirm={() => delivery.saveCredits(splitLines(extra))}
        size="lg"
        testId="dl-credits-dialog"
      >
        <p className={researchStyles.hint}>
          Dòng ghi công từ giấy phép audio và giọng đọc do máy dựng, không sửa được. Mỗi dòng dưới đây là một dòng bạn thêm
          (tối đa {state.limits.credits_max_extra_lines}).
        </p>
        <TextArea
          value={extra}
          onChange={(e) => setExtra(e.target.value)}
          rows={5}
          aria-label="Dòng ghi công thêm"
          data-testid="dl-credits-input"
        />
        <Impact state={state} keeps="credits.md đổi theo; nếu credits được thêm vào mô tả thì mô tả đăng cũng đổi." />
      </FormDialog>
    </>
  );
}
