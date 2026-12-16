import { useEffect, useState } from "react";
import type { DeliveryMetadataPatch, DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { visualErrorText } from "../../hooks/useVisualConcept";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyButton, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./delivery.module.css";
import { changeImpact, editable, metadataBlockers } from "./deliveryModel";

const TAG_SEPARATOR = ",";

/** The DOM id of the metadata block, for a button that points at it. */
export const METADATA_ID = "dl-metadata";

/** How long a save that answered at once keeps its button busy, so the press is seen (rule 11). */
const MIN_BUSY_MS = 400;

const splitTags = (text: string) =>
  text
    .split(TAG_SEPARATOR)
    .map((t) => t.trim())
    .filter(Boolean);

interface Draft {
  title: string;
  description: string;
  tags: string;
  appendCredits: boolean;
}

function draftOf(state: DeliveryState): Draft {
  const meta = state.document?.metadata;
  return {
    title: meta?.title ?? "",
    description: meta?.description ?? "",
    tags: (meta?.tags ?? []).join(`${TAG_SEPARATOR} `),
    appendCredits: meta?.append_credits ?? true,
  };
}

const sameDraft = (a: Draft, b: Draft) =>
  a.title === b.title &&
  a.description === b.description &&
  splitTags(a.tags).join(TAG_SEPARATOR) === splitTags(b.tags).join(TAG_SEPARATOR) &&
  a.appendCredits === b.appendCredits;

/**
 * The title, description and tags that go out with the video, as fields open on the screen with
 * YouTube's limits beside each one, so the Creator reads and edits them in place. "Lưu" stores them;
 * when the change reaches past the draft (a delivered version becomes a new draft, or an exported
 * package goes stale) it asks once and says so. When the server's values change under the fields
 * (the AI wrote them), the fields follow. What YouTube would refuse is listed under them.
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
  const stored = draftOf(state);
  const [draft, setDraft] = useState<Draft>(stored);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [discarding, setDiscarding] = useState(false);

  const storedKey = JSON.stringify(stored);
  useEffect(() => {
    setDraft(JSON.parse(storedKey) as Draft);
    setError(null);
  }, [storedKey]);

  const doc = state.document;
  if (!doc) return null;
  const creditLines = (doc.credits.lines ?? []).length + (doc.credits.extra_lines ?? []).length;
  const locked = !editable(state, readOnly) || saving;
  const delivered = state.status === "locked";
  const blockers = metadataBlockers(state);
  const impact = changeImpact(state);
  const dirty = !sameDraft(draft, stored);
  const saveLabel = delivered ? `Lưu thành bản nháp v${state.locked_version + 1}` : "Lưu";
  const set = (patch: Partial<Draft>) => setDraft((d) => ({ ...d, ...patch }));

  const patch = (): DeliveryMetadataPatch => ({
    title: draft.title,
    description: draft.description,
    tags: splitTags(draft.tags),
    append_credits: draft.appendCredits,
  });

  /** Stores the fields; the dialog's own error line shows a refusal when it asked first. */
  async function save(throwError: boolean) {
    setSaving(true);
    setError(null);
    const started = Date.now();
    try {
      await delivery.saveMetadata(patch());
    } catch (err) {
      if (throwError) throw err;
      setError(visualErrorText(err));
    } finally {
      const left = MIN_BUSY_MS - (Date.now() - started);
      if (left > 0) await new Promise((r) => setTimeout(r, left));
      setSaving(false);
    }
  }

  return (
    <div className={styles.column} id={METADATA_ID} data-testid={METADATA_ID}>
      <label className={styles.field}>
        Tiêu đề ({[...draft.title].length}/{state.limits.title_max_chars})
        <TextInput
          value={draft.title}
          readOnly={locked}
          onChange={(e) => set({ title: e.target.value })}
          data-testid="dl-meta-title-input"
        />
      </label>
      <div className={styles.field}>
        <div className={motionStyles.row}>
          <label htmlFor="dl-meta-description">
            Mô tả ({[...draft.description].length}/{state.limits.description_max_chars}, chưa tính
            ghi công)
          </label>
          <span className={motionStyles.grow} />
          <CopyButton text={draft.description} what="mô tả video" testId="dl-copy-description" />
        </div>
        <TextArea
          id="dl-meta-description"
          className={styles.description}
          value={draft.description}
          readOnly={locked}
          rows={16}
          onChange={(e) => set({ description: e.target.value })}
          data-testid="dl-meta-description-input"
        />
      </div>
      {draft.appendCredits && creditLines > 0 && (
        <span className={researchStyles.hint} data-testid="dl-meta-credits-note">
          Ghi công nhạc tự nối vào cuối mô tả.
        </span>
      )}
      <label className={styles.field}>
        Tag (cách nhau bằng dấu phẩy, tổng tối đa {state.limits.tags_max_chars} ký tự)
        <TextInput
          value={draft.tags}
          readOnly={locked}
          placeholder="(không có)"
          onChange={(e) => set({ tags: e.target.value })}
          data-testid="dl-meta-tags-input"
        />
      </label>
      <label className={motionStyles.row}>
        <input
          type="checkbox"
          checked={draft.appendCredits}
          disabled={locked}
          onChange={(e) => set({ appendCredits: e.target.checked })}
          data-testid="dl-meta-append-credits"
        />
        Nối ghi công nhạc vào cuối mô tả
      </label>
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
      {state.status !== "empty" && (dirty || saving) && (
        <div className={motionStyles.bar}>
          <span className={researchStyles.hint}>Có thay đổi chưa lưu.</span>
          <span className={motionStyles.grow} />
          <Button
            variant="ghost"
            disabled={saving}
            onClick={() => setDiscarding(true)}
            data-testid="dl-meta-discard"
          >
            Bỏ thay đổi
          </Button>
          <Button
            variant={delivered ? "impact" : "primary"}
            disabled={!editable(state, readOnly)}
            loading={saving}
            onClick={() => (impact.length > 0 ? setConfirming(true) : void save(false))}
            data-testid="dl-meta-save"
          >
            {saving ? "Đang lưu…" : saveLabel}
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="dl-meta-error">
          {error}
        </p>
      )}
      <FormDialog
        open={confirming}
        onClose={() => setConfirming(false)}
        title="Lưu tiêu đề, mô tả, tag?"
        confirmLabel={saveLabel}
        confirmVariant={delivered ? "impact" : "primary"}
        onConfirm={() => save(true)}
        hasInput={false}
        testId="dl-meta-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          {impact.map((line) => (
            <li key={line}>{line}</li>
          ))}
          <li>Video, phụ đề và thumbnail giữ nguyên.</li>
        </ul>
      </FormDialog>
      <FormDialog
        open={discarding}
        onClose={() => setDiscarding(false)}
        title="Bỏ thay đổi chưa lưu?"
        confirmLabel="Bỏ thay đổi"
        confirmVariant="danger"
        onConfirm={async () => {
          setDraft(stored);
          setError(null);
        }}
        hasInput={false}
        testId="dl-meta-discard-dialog"
      >
        <p>Tiêu đề, mô tả và tag trở về bản đã lưu; phần vừa gõ mất.</p>
      </FormDialog>
    </div>
  );
}
