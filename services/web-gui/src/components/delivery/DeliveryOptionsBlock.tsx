import { useState } from "react";
import { deliveryFileUrl, editFileUrl, getProjectThumbnailUrl, type DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import { Foldable } from "../storyboard/Foldable";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { ThumbnailUpload } from "../ThumbnailUpload";
import { Button, Dialog, Dropdown, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./delivery.module.css";
import { captionElementId, captionLines, clock, exportRunning, type CaptionLine } from "./deliveryModel";

/** The value of the shot dropdown when the Creator types the position in seconds instead. */
const AT_SECONDS = "";

const YOUTUBE = "youtube";

const ZIP_CHOICES = [
  { zip: true, text: "Có" },
  { zip: false, text: "Không" },
];

type OutputChange = { platform_outputs?: Record<string, boolean>; zip?: boolean };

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

/**
 * Block 3 of step 21: what goes into the package (the platform output and the zip), the subtitles,
 * whose text the Creator may correct, and the thumbnail.
 */
export function DeliveryOptionsBlock({
  delivery,
  state,
  projectId,
  readOnly,
  captionsOpen,
  onToggleCaptions,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  projectId: string;
  readOnly: boolean;
  /** Whether the subtitle table is open; the page opens it for a check that points at a line. */
  captionsOpen: boolean;
  onToggleCaptions: () => void;
}) {
  const [outputChange, setOutputChange] = useState<OutputChange | null>(null);
  const [editingLine, setEditingLine] = useState<CaptionLine | null>(null);
  const [lineText, setLineText] = useState("");
  const [revertingLine, setRevertingLine] = useState<CaptionLine | null>(null);
  const [pickingFrame, setPickingFrame] = useState(false);
  const [shotId, setShotId] = useState(AT_SECONDS);
  const [atSeconds, setAtSeconds] = useState("");
  const [uploading, setUploading] = useState(false);
  const doc = state.document;
  if (!doc) return null;
  const locked = readOnly || state.status !== "draft" || !state.can_run;
  const exported = state.export?.status === "ready" || exportRunning(state);
  const master = doc.final_master;
  const youtube = doc.platform_outputs?.find((o) => o.output_id === YOUTUBE);
  // The screen tells the zip choice only through an exported package; before one, it is known only
  // when it was chosen here.
  const zip = doc.package ? doc.package.zip_path !== "" : delivery.zipChosen;
  const captions = doc.captions?.[0];
  const lines = captionLines(state.captions_preview?.cues ?? []);
  const source = doc.publishing.thumbnail.source;
  const outputsError = delivery.errorFor("outputs");
  const thumbnailError = delivery.errorFor("thumbnail");
  const at = Number(atSeconds.replace(",", "."));
  const frameReady = shotId !== AT_SECONDS || (atSeconds.trim() !== "" && Number.isFinite(at) && at >= 0);

  /** A change that makes an exported package out of date asks first. */
  const changeOutputs = (change: OutputChange) => {
    if (exported) setOutputChange(change);
    else void delivery.setOutputs(change);
  };

  return (
    <>
      <div className={styles.pair}>
        <div className={styles.column}>
          <label className={motionStyles.checkRow}>
            <input type="checkbox" checked disabled readOnly />
            <span>
              <strong>Bản master</strong> · mp4 {master.width}×{master.height} {master.fps} fps · đúng file đã qua QC
            </span>
          </label>
          <label className={motionStyles.checkRow}>
            <input
              type="checkbox"
              checked={youtube?.selected ?? false}
              disabled={locked || delivery.isPending("outputs")}
              onChange={(e) => changeOutputs({ platform_outputs: { [YOUTUBE]: e.target.checked } })}
              data-testid="dl-output-youtube"
            />
            <span>
              <strong>YouTube</strong> · cùng file bản master, không mã lại
            </span>
          </label>
          <div role="radiogroup" aria-label="File zip" className={motionStyles.row}>
            <strong>File zip cả gói:</strong>
            {ZIP_CHOICES.map((choice) => (
              <label key={choice.text} className={motionStyles.row}>
                <input
                  type="radio"
                  name="dl-zip"
                  checked={zip === choice.zip}
                  disabled={locked || delivery.isPending("outputs")}
                  onChange={() => changeOutputs({ zip: choice.zip })}
                  data-testid={`dl-zip-${choice.zip ? "on" : "off"}`}
                />
                {choice.text}
              </label>
            ))}
          </div>
          {zip === null && (
            <span className={researchStyles.hint} data-testid="dl-zip-unknown">
              Lựa chọn đang lưu hiện sau khi xuất gói; bản nháp mới mặc định có zip.
            </span>
          )}
          {outputsError && (
            <p className={researchStyles.error} role="alert" data-testid="dl-outputs-error">
              {outputsError}
            </p>
          )}
          {captions && (
            <div className={motionStyles.row}>
              <span>
                <strong>Phụ đề {captions.language} (SRT)</strong> · {captions.cue_count} cue, lấy từ kịch bản đã chốt
              </span>
              {state.captions_preview && (
                <Button variant="view" onClick={onToggleCaptions} data-testid="dl-captions-toggle">
                  {captionsOpen ? "Ẩn phụ đề" : "Xem phụ đề"}
                </Button>
              )}
            </div>
          )}
        </div>
        <div className={styles.column}>
          <h4>Thumbnail</h4>
          <ThumbnailPreview state={state} projectId={projectId} />
          <span className={researchStyles.hint} data-testid="dl-thumbnail-source">
            {source.kind === "upload"
              ? "Ảnh tải lên riêng."
              : `Khung ở ${seconds(source.at_seconds ?? 0)}${source.shot_id ? ` (${source.shot_id})` : ""} của video.`}
          </span>
          {state.status === "draft" && (
            <div className={motionStyles.row}>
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
              <Button variant="ghost" disabled={locked} onClick={() => setUploading(true)} data-testid="dl-thumbnail-upload">
                Tải ảnh riêng
              </Button>
            </div>
          )}
        </div>
      </div>
      <Foldable folded={!captionsOpen} summary={null}>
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
      </Foldable>
      <FormDialog
        open={outputChange !== null}
        onClose={() => setOutputChange(null)}
        title="Đổi nội dung gói bàn giao?"
        confirmLabel="Đổi và đánh dấu cần xuất lại"
        confirmVariant="impact"
        onConfirm={() => delivery.saveOutputs(outputChange ?? {})}
        hasInput={false}
        testId="dl-outputs-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>Gói đã xuất (hoặc đang xuất) thành “cũ” và phải xuất lại.</li>
          <li>Metadata, phụ đề và thumbnail giữ nguyên.</li>
        </ul>
      </FormDialog>
      <FormDialog
        open={editingLine !== null}
        onClose={() => setEditingLine(null)}
        title={`Sửa phụ đề câu ${editingLine?.lineId ?? ""}`}
        confirmLabel={exported ? "Lưu và đánh dấu cần xuất lại" : "Lưu"}
        confirmVariant={exported ? "impact" : "primary"}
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
        <ul className={storyboardStyles.noticeList}>
          <li>Chỉ đổi chữ trên phụ đề; thời điểm và giọng đọc giữ nguyên.</li>
          {exported && <li>Gói đã xuất thành “cũ” và phải xuất lại.</li>}
        </ul>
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
        <ul className={storyboardStyles.noticeList}>
          <li>Chữ bạn đã sửa (“{revertingLine?.text}”) bị bỏ, phụ đề dùng lại lời trong kịch bản. Không khôi phục được.</li>
          {exported && <li>Gói đã xuất thành “cũ” và phải xuất lại.</li>}
        </ul>
      </FormDialog>
      <FormDialog
        open={pickingFrame}
        onClose={() => setPickingFrame(false)}
        title="Chọn khung hình làm thumbnail"
        confirmLabel={exported ? "Lưu và đánh dấu cần xuất lại" : "Lưu"}
        confirmVariant={exported ? "impact" : "primary"}
        confirmDisabled={!frameReady}
        onConfirm={() =>
          delivery.saveThumbnail(
            shotId === AT_SECONDS ? { kind: "frame", at_seconds: at } : { kind: "frame", shot_id: shotId },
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
      </FormDialog>
      <Dialog
        open={uploading}
        onClose={() => setUploading(false)}
        title="Tải ảnh thumbnail riêng"
        testId="dl-upload-dialog"
        footer={
          <Button variant="ghost" onClick={() => setUploading(false)} data-testid="dl-upload-close">
            Đóng
          </Button>
        }
      >
        <p className={researchStyles.hint}>
          Ảnh JPEG hoặc PNG, tối đa 2 MB. Tải xong là ảnh này được chọn làm thumbnail
          {exported ? " và gói đã xuất thành “cũ”, phải xuất lại" : ""}.
        </p>
        <ThumbnailUpload projectId={projectId} onUploaded={(path) => void delivery.selectUploadedThumbnail(path)} />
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
    </>
  );
}
