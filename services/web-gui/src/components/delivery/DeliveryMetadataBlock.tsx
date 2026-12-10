import { useState } from "react";
import type { DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyBox, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./delivery.module.css";
import { licenseDate } from "./deliveryModel";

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

/** What editing the metadata or the credits does to the rest of the step. */
function Impact({ exported }: { exported: boolean }) {
  return (
    <ul className={storyboardStyles.noticeList}>
      <li>Metadata về “chưa duyệt” nếu nội dung đổi; duyệt lại rồi mới xuất và chốt được.</li>
      {exported && <li>Gói đã xuất thành “cũ” và phải xuất lại.</li>}
      <li>Video, phụ đề và thumbnail giữ nguyên.</li>
    </ul>
  );
}

/**
 * Block 2 of step 21: the title, description and tags that go out with the video, their approval,
 * and the credits built from the audio licences, to which the Creator may add lines.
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
  const exported = state.export?.status === "ready";
  const locked = readOnly || state.status !== "draft" || !state.can_run;
  const approveError = delivery.errorFor("approve");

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
          <div className={motionStyles.row}>
            {meta.approval ? (
              <span className={chip("ok")} data-testid="dl-meta-approval">
                metadata đã duyệt {when(meta.approval.approved_at)}
              </span>
            ) : (
              <span className={chip("wait")} data-testid="dl-meta-approval">
                metadata chưa duyệt
              </span>
            )}
          </div>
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
              <span className={chip(state.checks.some((c) => c.track_id === l.track_id && c.level === "error") ? "bad" : "ok")}>
                {l.license_ref || "thiếu mã"}
              </span>
              <span>
                {l.track_id} · {l.title} · {l.expires_on ? `giấy phép đến ${licenseDate(l.expires_on)}` : "không hạn"}
              </span>
            </div>
          ))}
        </div>
      </div>
      {state.status === "draft" && (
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
          <span className={motionStyles.grow} />
          <Button
            variant="primary"
            disabled={locked || !!meta.approval || delivery.isPending("approve")}
            onClick={() => void delivery.approveMetadata()}
            data-testid="dl-meta-approve"
          >
            {delivery.isPending("approve") ? "Đang duyệt…" : "Duyệt metadata"}
          </Button>
        </div>
      )}
      {approveError && (
        <p className={researchStyles.error} role="alert" data-testid="dl-approve-error">
          {approveError}
        </p>
      )}
      <FormDialog
        open={editing}
        onClose={() => setEditing(false)}
        title="Sửa metadata"
        confirmLabel={exported ? "Lưu và đánh dấu cần xuất lại" : "Lưu"}
        confirmVariant={exported ? "impact" : "primary"}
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
        <Impact exported={exported} />
      </FormDialog>
      <FormDialog
        open={addingCredits}
        onClose={() => setAddingCredits(false)}
        title="Sửa dòng ghi công thêm"
        confirmLabel={exported ? "Lưu và đánh dấu cần xuất lại" : "Lưu"}
        confirmVariant={exported ? "impact" : "primary"}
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
        <ul className={storyboardStyles.noticeList}>
          <li>credits.md đổi theo; nếu credits được thêm vào mô tả thì mô tả đăng cũng đổi.</li>
          {exported && <li>Gói đã xuất thành “cũ” và phải xuất lại.</li>}
        </ul>
      </FormDialog>
    </>
  );
}
