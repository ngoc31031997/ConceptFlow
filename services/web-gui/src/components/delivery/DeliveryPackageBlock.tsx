import { useState } from "react";
import { deliveryDocumentUrl, deliveryFileUrl, type DeliveryManifest, type DeliveryState } from "../../api/client";
import type { DeliveryControls } from "../../hooks/useDelivery";
import { when } from "../animationproduction/animationModel";
import glass from "../../styles/glass.module.css";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import { Foldable } from "../storyboard/Foldable";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { DeliveryFileDialog, type PreviewFile } from "./DeliveryFileDialog";
import styles from "./delivery.module.css";
import { changeImpact, editable, exportRunning, fileSize, packageStanding, shortHash } from "./deliveryModel";

const ARCHIVE_PREFIX = "archive/";

const YOUTUBE = "youtube";

const ZIP_CHOICES = [
  { zip: true, text: "Có" },
  { zip: false, text: "Không" },
];

type OutputChange = { platform_outputs?: Record<string, boolean>; zip?: boolean };

/** How a file of the package is shown, by its extension; others are only downloaded. */
function previewKind(path: string): PreviewFile["kind"] | null {
  if (/\.mp4$/.test(path)) return "video";
  if (/\.(png|jpg)$/.test(path)) return "image";
  if (/\.(srt|md|json|tsx|sha256)$/.test(path)) return "text";
  return null;
}

/** One line of the package table. `path` is relative to the project folder, "" before an export. */
interface PackageRow {
  id: string;
  name: string;
  path: string;
  /** The file name shown before an export. */
  expected: string;
  size: number;
  hash: string;
  /** Why the row is left out of the package; "" when it is in. */
  skipped: string;
}

/** The lines of the package, filled with what the current export wrote. */
function packageRows(doc: DeliveryManifest, projectId: string, zipOff: boolean): PackageRow[] {
  const master = doc.final_master;
  const captions = doc.captions?.[0];
  const youtube = doc.platform_outputs?.find((o) => o.output_id === YOUTUBE);
  const { thumbnail, video_description: description, credits } = doc.publishing;
  const { edit_project: edit, audio, assets, script_final: script, final_qc_report: report } = doc.archive;
  const pkg = doc.package;
  const row = (r: Partial<PackageRow> & Pick<PackageRow, "id" | "name" | "expected">): PackageRow => ({
    path: "",
    size: 0,
    hash: "",
    skipped: "",
    ...r,
  });
  const file = (f: { path: string; size_bytes: number; sha256: string } | undefined) =>
    f ? { path: f.path, size: f.size_bytes, hash: f.sha256 } : {};
  return [
    row({ id: "master", name: `Video ${master.width}×${master.height} ${master.fps} fps`, expected: "final-video.mp4", ...file(master) }),
    row({
      id: "youtube",
      name: "Bản YouTube (cùng file video)",
      expected: "final-video.mp4",
      ...file(youtube),
      skipped: youtube?.selected ? "" : "không chọn",
    }),
    row({ id: "captions", name: `Phụ đề · ${captions?.cue_count ?? 0} câu`, expected: `subtitles/${captions?.language ?? ""}.srt`, ...file(captions) }),
    row({ id: "thumbnail", name: "Thumbnail", expected: "publishing/thumbnail.png", ...file(thumbnail) }),
    row({ id: "description", name: "Tiêu đề, mô tả, tag", expected: "publishing/video-description.md", ...file(description) }),
    row({ id: "credits", name: "Credits", expected: "publishing/credits.md", ...file(credits) }),
    row({
      id: "archive",
      name: "Lưu trữ: dự án dựng, âm thanh, tài nguyên, kịch bản, báo cáo QC",
      expected: ARCHIVE_PREFIX,
      path: pkg ? `${pkg.dir}/${ARCHIVE_PREFIX}` : "",
      size: edit.size_bytes + audio.size_bytes + assets.size_bytes + script.size_bytes + report.size_bytes,
    }),
    row({
      id: "checksums",
      name: "SHA-256 của mọi file",
      expected: "checksums.sha256",
      path: pkg?.checksums_path ?? "",
      hash: pkg?.checksums_sha256 ?? "",
    }),
    row({
      id: "zip",
      name: "Cả gói trong một file",
      expected: `${projectId}-delivery-v${doc.version}.zip`,
      path: pkg?.zip_path ?? "",
      size: pkg?.zip_size_bytes ?? 0,
      hash: pkg?.zip_sha256 ?? "",
      skipped: zipOff ? "không chọn" : "",
    }),
  ];
}

/**
 * Block 2 of step 21: what goes into the package (the YouTube output and the zip), the files with
 * their size, and the export. A whole package becomes the delivery version at once; a change made
 * after it opens the next draft, which is exported again. Below: what keeps the export back, the
 * downloads and the delivered versions.
 */
export function DeliveryPackageBlock({
  delivery,
  state,
  projectId,
  readOnly,
  onOpenStep,
  onOpenContent,
}: {
  delivery: DeliveryControls;
  state: DeliveryState;
  projectId: string;
  readOnly: boolean;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
  /** Shows the "Nội dung đăng" block, where a title, description or tag is fixed. */
  onOpenContent: () => void;
}) {
  const [asking, setAsking] = useState(false);
  const [outputChange, setOutputChange] = useState<OutputChange | null>(null);
  const [archiveOpen, setArchiveOpen] = useState(false);
  const [preview, setPreview] = useState<PreviewFile | null>(null);
  const doc = state.document;
  if (!doc) return null;
  const standing = packageStanding(state);
  const running = exportRunning(state);
  const draft = state.status === "draft";
  const delivered = state.status === "locked";
  const pkg = doc.package;
  const youtube = doc.platform_outputs?.find((o) => o.output_id === YOUTUBE);
  // The screen tells the zip choice only through an exported package; before one, it is known only
  // when it was chosen here.
  const zip = pkg ? pkg.zip_path !== "" : delivery.zipChosen;
  const rows = packageRows(doc, projectId, zip === false);
  const archive = (doc.files ?? []).filter((f) => f.path.startsWith(ARCHIVE_PREFIX));
  const canChange = editable(state, readOnly);
  const exportError = delivery.errorFor("export");
  const outputsError = delivery.errorFor("outputs");
  const lockError = delivery.errorFor("lock");
  const again = standing !== "none";
  const label = again ? "Xuất lại gói" : "Xuất gói bàn giao";
  const zipPath = pkg?.zip_path;

  /** A change of a delivered version opens the next draft, so it asks first. */
  const changeOutputs = (change: OutputChange) => {
    if (delivered || pkg) setOutputChange(change);
    else void delivery.setOutputs(change);
  };
  const relative = (path: string) => (pkg ? path.replace(`${pkg.dir}/`, "") : path);
  const view = (path: string, key: string) => {
    const kind = previewKind(path);
    const url = deliveryFileUrl(projectId, path);
    if (kind) {
      return (
        <Button variant="view" onClick={() => setPreview({ kind, url, name: relative(path) })} data-testid={`dl-view-${key}`}>
          Xem
        </Button>
      );
    }
    return (
      <a className={`${glass.ghostBtn} ${styles.download}`} href={url} download data-testid={`dl-view-${key}`}>
        Tải
      </a>
    );
  };

  return (
    <>
      <div className={motionStyles.row} data-testid="dl-outputs">
        <label className={motionStyles.row}>
          <input
            type="checkbox"
            checked={youtube?.selected ?? false}
            disabled={!canChange || delivery.isPending("outputs")}
            onChange={(e) => changeOutputs({ platform_outputs: { [YOUTUBE]: e.target.checked } })}
            data-testid="dl-output-youtube"
          />
          <strong>YouTube</strong>
        </label>
        <span role="radiogroup" aria-label="File zip" className={motionStyles.row}>
          <strong>File zip cả gói:</strong>
          {ZIP_CHOICES.map((choice) => (
            <label key={choice.text} className={motionStyles.row}>
              <input
                type="radio"
                name="dl-zip"
                checked={zip === choice.zip}
                disabled={!canChange || delivery.isPending("outputs")}
                onChange={() => changeOutputs({ zip: choice.zip })}
                data-testid={`dl-zip-${choice.zip ? "on" : "off"}`}
              />
              {choice.text}
            </label>
          ))}
        </span>
        {zip === null && (
          <span className={researchStyles.hint} data-testid="dl-zip-unknown">
            (bản nháp mới mặc định có zip)
          </span>
        )}
      </div>
      {outputsError && (
        <p className={researchStyles.error} role="alert" data-testid="dl-outputs-error">
          {outputsError}
        </p>
      )}
      <div className={styles.scroll}>
        <table className={styles.table} data-testid="dl-package">
          <thead>
            <tr>
              <th>Mục</th>
              <th>File</th>
              <th>Kích thước</th>
              <th aria-label="Xem" />
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => {
              const written = !r.skipped && r.path !== "";
              return (
                <tr key={r.id} data-testid={`dl-row-${r.id}`}>
                  <td>
                    {r.name} {r.skipped && <span className={chip("todo")}>{r.skipped}</span>}
                  </td>
                  <td className={`${storyboardStyles.mono} ${styles.path}`} title={written && r.hash ? `SHA-256 ${r.hash}` : undefined}>
                    {written ? relative(r.path) : r.expected}
                    {written && r.hash ? <span className={researchStyles.hint}> · {shortHash(r.hash)}</span> : null}
                  </td>
                  <td>{written && r.size > 0 ? fileSize(r.size) : "—"}</td>
                  <td>
                    {written &&
                      (r.path.endsWith("/") ? (
                        <Button variant="view" onClick={() => setArchiveOpen((v) => !v)} data-testid="dl-archive-toggle">
                          {archiveOpen ? "Ẩn file" : "Xem file"}
                        </Button>
                      ) : (
                        view(r.path, r.id)
                      ))}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <Foldable folded={!archiveOpen || !pkg} summary={null}>
        <div className={styles.scroll}>
          <table className={styles.table} data-testid="dl-archive-files">
            <tbody>
              {archive.map((f) => (
                <tr key={f.path}>
                  <td className={`${storyboardStyles.mono} ${styles.path}`}>{f.path}</td>
                  <td>{fileSize(f.size_bytes)}</td>
                  <td className={storyboardStyles.mono} title={f.sha256}>
                    {shortHash(f.sha256)}
                  </td>
                  <td>{view(`${pkg?.dir}/${f.path}`, f.path)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Foldable>
      {pkg && (
        <p className={researchStyles.hint} data-testid="dl-package-summary">
          Lượt xuất #{pkg.export_no} · {when(pkg.exported_at)} · {pkg.file_count} file, {fileSize(pkg.total_size_bytes)} ·{" "}
          {pkg.verified ? "đã đọc lại, băm khớp" : "chưa kiểm được băm"}
        </p>
      )}
      {draft && state.export_blockers.length > 0 && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} role="status" data-testid="dl-export-blockers">
          <strong>Chưa xuất được:</strong>
          {state.export_blockers.map((b, i) => (
            <div key={`${b.code}-${b.text}`} className={motionStyles.checkRow}>
              <span className={motionStyles.grow}>{b.text}</span>
              {b.fix_step ? (
                <Button variant="view" onClick={() => onOpenStep(b.fix_step ?? 0)} data-testid={`dl-blocker-step-${i}`}>
                  Mở bước {b.fix_step}
                </Button>
              ) : (
                b.code.startsWith("DL-META") && (
                  <Button variant="view" onClick={onOpenContent} data-testid={`dl-blocker-content-${i}`}>
                    Sửa ở Nội dung đăng
                  </Button>
                )
              )}
            </div>
          ))}
        </div>
      )}
      {state.export?.status === "failed" && draft && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} role="alert" data-testid="dl-export-failed">
          Lượt xuất #{state.export.export_no} lỗi: {state.export.error}
        </div>
      )}
      {draft && state.package_stale && !running && (
        <p className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="dl-export-stale">
          {state.package_stale}
        </p>
      )}
      {state.can_lock && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="dl-unrecorded">
          <p>Gói đã xuất xong nhưng chưa được ghi thành bản bàn giao v{state.version}.</p>
          <div>
            <Button
              variant="primary"
              disabled={readOnly}
              loading={delivery.isPending("lock")}
              onClick={() => void delivery.lock()}
              data-testid="dl-record"
            >
              Ghi bản bàn giao v{state.version}
            </Button>
          </div>
        </div>
      )}
      {lockError && (
        <p className={researchStyles.error} role="alert" data-testid="dl-lock-error">
          {lockError}
        </p>
      )}
      <div className={motionStyles.bar}>
        {(["delivery-manifest.json", "delivery-manifest.md"] as const).map((file) => (
          <a
            key={file}
            className={`${glass.ghostBtn} ${styles.download}`}
            href={deliveryDocumentUrl(projectId, file, draft)}
            download={file}
            data-testid={`dl-download-${file.split(".")[1]}`}
          >
            Tải {file}
            {draft ? " (bản nháp)" : ""}
          </a>
        ))}
        {zipPath && (
          <a className={`${glass.ghostBtn} ${styles.download}`} href={deliveryFileUrl(projectId, zipPath)} download data-testid="dl-download-zip">
            Tải gói (.zip)
          </a>
        )}
        <span className={motionStyles.grow} />
        {delivered && (
          <span className={chip("ok")} data-testid="dl-locked">
            Bản bàn giao v{state.locked_version}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {draft &&
          (running && state.export ? (
            <>
              <span className={chip("run")} data-testid="dl-exporting">
                Đang xuất · lượt #{state.export.export_no}
              </span>
              <Button
                variant="ghost"
                disabled={readOnly || !state.can_run}
                loading={delivery.isPending("export")}
                onClick={() => void delivery.cancelExport(state.export?.export_no ?? 0)}
                data-testid="dl-export-cancel"
              >
                Huỷ xuất
              </Button>
            </>
          ) : (
            <Button variant="run" disabled={readOnly || !state.can_export} onClick={() => setAsking(true)} data-testid="dl-export">
              {label}
            </Button>
          ))}
      </div>
      {delivered && (
        <p className={researchStyles.hint} data-testid="dl-delivered-hint">
          Gói này là bản bàn giao. Sửa nội dung ở khối trên sẽ tạo bản nháp v{state.locked_version + 1}, rồi xuất gói lại.
        </p>
      )}
      {exportError && (
        <p className={researchStyles.error} role="alert" data-testid="dl-export-error">
          {exportError}
        </p>
      )}
      {state.versions.length > 0 && (
        <ul className={storyboardStyles.noticeList} data-testid="dl-versions">
          {state.versions.map((v) => (
            <li key={v.version}>
              Bản bàn giao v{v.version} · {when(v.locked_at)} · final-qc v{v.final_qc_version}
              {v.note ? ` · ${v.note}` : ""}
              {v.published_urls.map((url) => (
                <span key={url}>
                  {" · "}
                  <a href={url} target="_blank" rel="noreferrer">
                    {url}
                  </a>
                </span>
              ))}
            </li>
          ))}
        </ul>
      )}
      <FormDialog
        open={asking}
        onClose={() => setAsking(false)}
        title={again ? "Xuất lại gói bàn giao?" : "Xuất gói bàn giao?"}
        confirmLabel={label}
        confirmVariant="run"
        onConfirm={delivery.startExport}
        hasInput={false}
        testId="dl-export-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>Dùng video đã qua QC (final-qc v{doc.release_status.final_qc_version}), không mã lại.</li>
          <li>Ghi cả gói vào một thư mục mới trong dự án; gói của lượt trước được giữ.</li>
          <li>Xuất xong, gói này là bản bàn giao v{state.version} và đăng YouTube được ngay. Có thể mất vài phút.</li>
        </ul>
      </FormDialog>
      <FormDialog
        open={outputChange !== null}
        onClose={() => setOutputChange(null)}
        title="Đổi nội dung gói bàn giao?"
        confirmLabel={delivered ? `Đổi thành bản nháp v${state.locked_version + 1}` : "Đổi"}
        confirmVariant="impact"
        onConfirm={() => delivery.saveOutputs(outputChange ?? {})}
        hasInput={false}
        testId="dl-outputs-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          {changeImpact(state).map((line) => (
            <li key={line}>{line}</li>
          ))}
          <li>Metadata, phụ đề và thumbnail giữ nguyên.</li>
        </ul>
      </FormDialog>
      <DeliveryFileDialog file={preview} onClose={() => setPreview(null)} />
    </>
  );
}
