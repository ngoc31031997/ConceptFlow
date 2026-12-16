import { useState } from "react";
import {
  deliveryThumbnailPromptPath,
  deliveryFileUrl,
  editFileUrl,
  getProjectThumbnailUrl,
  type DeliveryState,
} from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { AiRunPill } from "../airun/AiRunDialog";
import { seconds } from "../animationproduction/animationModel";
import { Disclosure } from "../Disclosure";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { ThumbnailUpload } from "../ThumbnailUpload";
import { Button, CopyBox, Dialog, Dropdown, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { ThumbnailPromptDialog, thumbnailPromptDisabled } from "./DeliveryAiBar";
import styles from "./delivery.module.css";
import {
  captionElementId,
  captionLines,
  changeImpact,
  clock,
  editable,
  type CaptionLine,
} from "./deliveryModel";

/** The value of the shot dropdown when the Creator types the position in seconds instead. */
const AT_SECONDS = "";

/** The thumbnail as it stands: the exported file, the uploaded image, or the chosen frame of the video. */
function ThumbnailPreview({ state, projectId }: { state: DeliveryState; projectId: string }) {
  const thumbnail = state.document?.publishing.thumbnail;
  if (!thumbnail) return null;
  if (thumbnail.path) {
    return (
      <img
        className={styles.media}
        src={deliveryFileUrl(projectId, thumbnail.path)}
        alt="Thumbnail trong gói"
        data-testid="dl-thumbnail-preview"
      />
    );
  }
  if (thumbnail.source.kind === "upload") {
    return (
      <img
        className={styles.media}
        src={getProjectThumbnailUrl(projectId)}
        alt="Ảnh thumbnail đã tải lên"
        data-testid="dl-thumbnail-preview"
      />
    );
  }
  if (!state.video) return null;
  return (
    // A still of the chosen position, not something to play.
    // eslint-disable-next-line jsx-a11y/media-has-caption
    <video
      className={styles.media}
      src={`${editFileUrl(state.video.url)}#t=${thumbnail.source.at_seconds ?? 0}`}
      preload="metadata"
      data-testid="dl-thumbnail-preview"
    />
  );
}

/** What saving a change of the subtitles or the thumbnail does to the delivery. */
function Impact({ state, keeps }: { state: DeliveryState; keeps: string }) {
  return (
    <ul className={storyboardStyles.noticeList}>
      <li>{keeps}</li>
      {changeImpact(state).map((line) => (
        <li key={line}>{line}</li>
      ))}
    </ul>
  );
}

/**
 * The thumbnail and the subtitles that go out with the video. The thumbnail comes first: the image
 * prompt the AI wrote for it (copied into an image tool, or written again), then the image itself, an
 * uploaded one or a frame of the video. The subtitles sit folded below; each line's text can be
 * corrected. Needs an AiRunsProvider above it.
 */
export function DeliveryMediaBlock({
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
  const [editingLine, setEditingLine] = useState<CaptionLine | null>(null);
  const [lineText, setLineText] = useState("");
  const [revertingLine, setRevertingLine] = useState<CaptionLine | null>(null);
  const [pickingFrame, setPickingFrame] = useState(false);
  const [shotId, setShotId] = useState(AT_SECONDS);
  const [atSeconds, setAtSeconds] = useState("");
  const [uploading, setUploading] = useState(false);
  const [promptOpen, setPromptOpen] = useState(false);
  const doc = state.document;
  if (!doc) return null;
  const locked = !editable(state, readOnly);
  const delivered = state.status === "locked";
  const saveLabel = delivered ? `Lưu thành bản nháp v${state.locked_version + 1}` : "Lưu";
  const saveVariant = delivered ? "impact" : "primary";
  const captions = doc.captions?.[0];
  const lines = captionLines(state.captions_preview?.cues ?? []);
  const source = doc.publishing.thumbnail.source;
  const thumbnailError = delivery.errorFor("thumbnail");
  const at = Number(atSeconds.replace(",", "."));
  const frameReady =
    shotId !== AT_SECONDS || (atSeconds.trim() !== "" && Number.isFinite(at) && at >= 0);

  return (
    <>
      <div className={styles.column} data-testid="dl-thumbnail-block">
        <h4>Thumbnail</h4>
        {state.thumbnail_prompt ? (
          <CopyBox
            text={state.thumbnail_prompt}
            what="prompt thumbnail"
            copyTestId="dl-copy-thumbnail-prompt"
          >
            <pre className={styles.text} data-testid="dl-thumbnail-prompt">
              {state.thumbnail_prompt}
            </pre>
          </CopyBox>
        ) : (
          <span className={researchStyles.hint} data-testid="dl-thumbnail-prompt-empty">
            Chưa có prompt sinh ảnh. “AI viết giúp” viết nó sau tiêu đề và mô tả.
          </span>
        )}
        <div className={motionStyles.row}>
          <Button
            variant="run"
            disabled={thumbnailPromptDisabled(state, readOnly)}
            onClick={() => setPromptOpen(true)}
            data-testid="dl-thumbnail-prompt-rewrite"
          >
            Viết lại prompt thumbnail
          </Button>
          <AiRunPill
            runPath={deliveryThumbnailPromptPath(projectId)}
            onOpen={() => setPromptOpen(true)}
            testId="dl-thumbnail-prompt-pill"
          />
        </div>
        <ThumbnailPreview state={state} projectId={projectId} />
        <span className={researchStyles.hint} data-testid="dl-thumbnail-source">
          {source.kind === "upload"
            ? "Ảnh tải lên."
            : `Khung ở ${seconds(source.at_seconds ?? 0)}${source.shot_id ? ` (${source.shot_id})` : ""} của video.`}
        </span>
        {state.status !== "empty" && (
          <div className={motionStyles.row}>
            <Button
              variant="ghost"
              disabled={locked}
              onClick={() => setUploading(true)}
              data-testid="dl-thumbnail-upload"
            >
              Tải ảnh lên
            </Button>
            <Button
              variant="ghost"
              disabled={locked}
              onClick={() => {
                setShotId(source.kind === "frame" ? (source.shot_id ?? AT_SECONDS) : AT_SECONDS);
                setAtSeconds(String(source.at_seconds ?? ""));
                setPickingFrame(true);
              }}
              data-testid="dl-thumbnail-frame"
            >
              Chọn khung hình
            </Button>
          </div>
        )}
      </div>
      {captions && state.captions_preview && (
        <Disclosure
          title="Sửa phụ đề…"
          hint={`Phụ đề ${captions.language} (SRT) · ${captions.cue_count} cue, lấy từ kịch bản đã chốt.`}
          testId="dl-captions-disclosure"
        >
          <div className={styles.scroll}>
            <table className={styles.table} data-testid="dl-captions">
              <thead>
                <tr>
                  <th>Câu</th>
                  <th>Thời điểm</th>
                  <th>Chữ phụ đề</th>
                  <th aria-label="Thao tác" />
                </tr>
              </thead>
              <tbody>
                {lines.map((line) => (
                  <tr key={line.lineId} id={captionElementId(line.lineId)}>
                    <td className={storyboardStyles.mono}>{line.lineId}</td>
                    <td>
                      {clock(line.start)}–{clock(line.end)}
                    </td>
                    <td>
                      {line.text} {line.edited && <span className={chip("wait")}>đã sửa</span>}
                    </td>
                    <td>
                      <div className={motionStyles.row}>
                        <Button
                          variant="ghost"
                          disabled={locked}
                          onClick={() => {
                            setLineText(line.text);
                            setEditingLine(line);
                          }}
                          data-testid={`dl-caption-edit-${line.lineId}`}
                        >
                          Sửa
                        </Button>
                        {line.edited && (
                          <Button
                            variant="dangerGhost"
                            disabled={locked}
                            onClick={() => setRevertingLine(line)}
                            data-testid={`dl-caption-revert-${line.lineId}`}
                          >
                            Bỏ sửa
                          </Button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Disclosure>
      )}
      <FormDialog
        open={editingLine !== null}
        onClose={() => setEditingLine(null)}
        title={`Sửa phụ đề câu ${editingLine?.lineId ?? ""}`}
        confirmLabel={saveLabel}
        confirmVariant={saveVariant}
        confirmDisabled={lineText.trim() === ""}
        onConfirm={() => delivery.saveCaption(editingLine?.lineId ?? "", lineText.trim())}
        testId="dl-caption-dialog"
      >
        <TextArea
          value={lineText}
          onChange={(e) => setLineText(e.target.value)}
          rows={4}
          aria-label="Chữ phụ đề"
          data-testid="dl-caption-input"
        />
        <Impact state={state} keeps="Chỉ đổi chữ trên phụ đề; thời điểm và giọng đọc giữ nguyên." />
      </FormDialog>
      <FormDialog
        open={revertingLine !== null}
        onClose={() => setRevertingLine(null)}
        title={`Bỏ chữ đã sửa của câu ${revertingLine?.lineId ?? ""}?`}
        confirmLabel="Bỏ chữ đã sửa"
        confirmVariant="danger"
        onConfirm={() => delivery.saveCaption(revertingLine?.lineId ?? "", null)}
        hasInput={false}
        testId="dl-caption-revert-dialog"
      >
        <Impact
          state={state}
          keeps={`Chữ bạn đã sửa (“${revertingLine?.text ?? ""}”) bị bỏ, phụ đề dùng lại lời trong kịch bản. Không khôi phục được.`}
        />
      </FormDialog>
      <FormDialog
        open={pickingFrame}
        onClose={() => setPickingFrame(false)}
        title="Chọn khung hình làm thumbnail"
        confirmLabel={saveLabel}
        confirmVariant={saveVariant}
        confirmDisabled={!frameReady}
        onConfirm={() =>
          delivery.saveThumbnail(
            shotId === AT_SECONDS
              ? { kind: "frame", at_seconds: at }
              : { kind: "frame", shot_id: shotId },
          )
        }
        testId="dl-frame-dialog"
      >
        <div className={styles.field}>
          Shot (lấy khung ở giữa shot)
          <Dropdown
            value={shotId}
            onChange={setShotId}
            options={[
              { value: AT_SECONDS, label: "Nhập số giây" },
              ...state.shots.map((s) => ({
                value: s.shot_id,
                label: `${s.shot_id} · ${clock(s.record_in_seconds)}–${clock(s.record_out_seconds)}`,
              })),
            ]}
            aria-label="Shot"
            data-testid="dl-frame-shot"
          />
        </div>
        {shotId === AT_SECONDS && (
          <label className={styles.field} htmlFor="dl-frame-seconds">
            Vị trí trong video (giây)
            <TextInput
              id="dl-frame-seconds"
              inputMode="decimal"
              value={atSeconds}
              onChange={(e) => setAtSeconds(e.target.value)}
              data-testid="dl-frame-seconds"
            />
          </label>
        )}
        <Impact state={state} keeps="Ảnh thumbnail lấy khung này của video đã qua QC." />
      </FormDialog>
      <Dialog
        open={uploading}
        onClose={() => setUploading(false)}
        title="Tải ảnh thumbnail lên"
        testId="dl-upload-dialog"
        footer={
          <Button variant="ghost" onClick={() => setUploading(false)} data-testid="dl-upload-close">
            Đóng
          </Button>
        }
      >
        <p className={researchStyles.hint}>
          Ảnh JPEG hoặc PNG, tối đa 2 MB. Tải xong là ảnh này được chọn làm thumbnail.
        </p>
        <Impact state={state} keeps="Ảnh tải lên thay khung hình đang chọn." />
        <ThumbnailUpload
          projectId={projectId}
          onUploaded={(path) => void delivery.selectUploadedThumbnail(path)}
        />
        {delivery.isPending("thumbnail") && (
          <p className={researchStyles.hint} role="status">
            Đang chọn ảnh làm thumbnail…
          </p>
        )}
        {thumbnailError && (
          <p className={researchStyles.error} role="alert" data-testid="dl-thumbnail-error">
            Ảnh đã tải lên nhưng chưa được chọn làm thumbnail: {thumbnailError}
          </p>
        )}
      </Dialog>
      <ThumbnailPromptDialog
        delivery={delivery}
        projectId={projectId}
        open={promptOpen}
        onClose={() => setPromptOpen(false)}
      />
    </>
  );
}
