import { useState } from "react";
import { deliveryFileUrl, type DeliveryManifest, type DeliveryState } from "../../api/client";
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
import { exportRunning, fileSize, packageStanding, shortHash, type PackageStanding } from "./deliveryModel";

const ARCHIVE_PREFIX = "archive/";

const STANDING_CHIPS = {
  none: { text: "chưa xuất", tone: "todo" },
  running: { text: "đang xuất", tone: "run" },
  stale: { text: "cũ", tone: "wait" },
  failed: { text: "lỗi xuất", tone: "bad" },
  done: { text: "đã xuất", tone: "ok" },
} as const;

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
  specs: string;
  size: number;
  hash: string;
  /** Why the row is left out of the package; "" when it is in. */
  skipped: string;
}

/** The nine lines of the package, filled with what the current export wrote. */
function packageRows(doc: DeliveryManifest, projectId: string, zipOff: boolean): PackageRow[] {
  const master = doc.final_master;
  const captions = doc.captions?.[0];
  const youtube = doc.platform_outputs?.find((o) => o.output_id === "youtube");
  const { thumbnail, video_description: description, credits } = doc.publishing;
  const { edit_project: edit, audio, assets, script_final: script, final_qc_report: report } = doc.archive;
  const pkg = doc.package;
  const srt = `subtitles/${captions?.language ?? ""}.srt`;
  const zipName = `${projectId}-delivery-v${doc.version}.zip`;
  const row = (r: Partial<PackageRow> & Pick<PackageRow, "id" | "name" | "expected" | "specs">): PackageRow => ({
    path: "",
    size: 0,
    hash: "",
    skipped: "",
    ...r,
  });
  const file = (f: { path: string; size_bytes: number; sha256: string } | undefined) =>
    f ? { path: f.path, size: f.size_bytes, hash: f.sha256 } : {};
  return [
    row({
      id: "DL-001",
      name: "Bản master",
      expected: "final-video.mp4",
      specs: `mp4 · ${master.width}×${master.height} · ${master.fps} fps`,
      ...file(master),
    }),
    row({
      id: "DL-002",
      name: "YouTube",
      expected: "final-video.mp4",
      specs: "cùng file bản master",
      ...file(youtube),
      skipped: youtube?.selected ? "" : "không chọn",
    }),
    row({ id: "DL-003", name: "Phụ đề", expected: srt, specs: `SRT · ${captions?.cue_count ?? 0} cue`, ...file(captions) }),
    row({
      id: "DL-004",
      name: "Thumbnail",
      expected: "publishing/thumbnail.png",
      specs: thumbnail.path ? `${thumbnail.format} · ${thumbnail.width}×${thumbnail.height}` : "ảnh 1280×720",
      ...file(thumbnail),
    }),
    row({
      id: "DL-005",
      name: "Mô tả video",
      expected: "publishing/video-description.md",
      specs: "tiêu đề, mô tả, tag",
      ...file(description),
    }),
    row({
      id: "DL-006",
      name: "Credits",
      expected: "publishing/credits.md",
      specs: "dòng ghi công",
      ...file(credits),
    }),
    row({
      id: "DL-007",
      name: "Lưu trữ",
      expected: ARCHIVE_PREFIX,
      specs: pkg
        ? `${edit.file_count + audio.file_count + assets.file_count + (script.path ? 1 : 0) + (report.path ? 1 : 0)} file: dự án dựng, âm thanh, tài nguyên, kịch bản, báo cáo QC`
        : "dự án dựng, âm thanh, tài nguyên, kịch bản, báo cáo QC",
      path: pkg ? `${pkg.dir}/${ARCHIVE_PREFIX}` : "",
      size: edit.size_bytes + audio.size_bytes + assets.size_bytes + script.size_bytes + report.size_bytes,
    }),
    row({
      id: "DL-008",
      name: "Checksum",
      expected: "checksums.sha256",
      specs: "SHA-256 của mọi file",
      path: pkg?.checksums_path ?? "",
      hash: pkg?.checksums_sha256 ?? "",
    }),
    row({
      id: "DL-009",
      name: "File zip",
      expected: zipName,
      specs: "cả gói trong một file",
      path: pkg?.zip_path ?? "",
      size: pkg?.zip_size_bytes ?? 0,
      hash: pkg?.zip_sha256 ?? "",
      skipped: zipOff ? "không chọn" : "",
    }),
  ];
}

/** The chip of one row: left out, missing from a finished export, or where the whole package stands. */
function rowChip(row: PackageRow, standing: PackageStanding) {
  if (row.skipped) return { text: row.skipped, tone: "todo" as const };
  if (standing === "done" && !row.path) return { text: "thiếu", tone: "bad" as const };
  return STANDING_CHIPS[standing];
}

/**
 * Block 4 of step 21: the files of the delivery package with their size and SHA-256, and the
 * export button below them. The package is always written whole.
 */
export function DeliveryPackageBlock({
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
  const [asking, setAsking] = useState(false);
  const [archiveOpen, setArchiveOpen] = useState(false);
  const [preview, setPreview] = useState<PreviewFile | null>(null);
  const doc = state.document;
  if (!doc) return null;
  const standing = packageStanding(state);
  const running = exportRunning(state);
  const pkg = doc.package;
  const rows = packageRows(doc, projectId, pkg ? pkg.zip_path === "" : delivery.zipChosen === false);
  const archive = (doc.files ?? []).filter((f) => f.path.startsWith(ARCHIVE_PREFIX));
  const error = delivery.errorFor("export");
  const again = standing !== "none";
  const label = again ? "Xuất lại gói" : "Xuất gói";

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
      <div className={styles.scroll}>
        <table className={styles.table} data-testid="dl-package">
          <thead>
            <tr>
              <th>ID</th>
              <th>Mục</th>
              <th>File</th>
              <th>Thông số</th>
              <th>Kích thước</th>
              <th>SHA-256</th>
              <th>Trạng thái</th>
              <th aria-label="Thao tác" />
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => {
              const tag = rowChip(r, standing);
              const written = !r.skipped && r.path !== "";
              return (
                <tr key={r.id} data-testid={`dl-row-${r.id}`}>
                  <td className={storyboardStyles.mono}>{r.id}</td>
                  <td>
                    <strong>{r.name}</strong>
                  </td>
                  <td className={`${storyboardStyles.mono} ${styles.path}`}>{written ? relative(r.path) : r.expected}</td>
                  <td>{r.specs}</td>
                  <td>{written && r.size > 0 ? fileSize(r.size) : "—"}</td>
                  <td className={storyboardStyles.mono} title={written ? r.hash : undefined}>
                    {written && r.hash ? shortHash(r.hash) : "—"}
                  </td>
                  <td>
                    <span className={chip(tag.tone)}>{tag.text}</span>
                  </td>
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
      {state.export?.status === "failed" && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} role="alert" data-testid="dl-export-failed">
          Lượt xuất #{state.export.export_no} lỗi: {state.export.error}
        </div>
      )}
      {standing === "stale" && (
        <p className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} data-testid="dl-export-stale">
          Dữ liệu đã đổi sau lần xuất trước. Xuất lại gói để dùng bản mới.
        </p>
      )}
      {!state.can_run && (
        <p className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}>
          Nút xuất bị khoá vì QC cuối chưa mở bước 21 (xem khối Input).
        </p>
      )}
      {state.status === "draft" && (
        <div className={motionStyles.bar}>
          {running && state.export ? (
            <>
              <span className={chip("run")} data-testid="dl-exporting">
                Đang xuất · lượt #{state.export.export_no}
              </span>
              <span className={motionStyles.grow} />
              <Button
                variant="ghost"
                disabled={readOnly || !state.can_run || delivery.isPending("export")}
                onClick={() => void delivery.cancelExport(state.export?.export_no ?? 0)}
                data-testid="dl-export-cancel"
              >
                Huỷ xuất
              </Button>
            </>
          ) : (
            <>
              <span className={researchStyles.hint} data-testid="dl-export-hint">
                {state.can_export ? "Ghi cả gói vào thư mục mới; chưa đăng gì ra ngoài." : "Xem các mục chặn xuất ở khối Máy kiểm."}
              </span>
              <span className={motionStyles.grow} />
              <Button
                variant="run"
                disabled={readOnly || !state.can_export}
                onClick={() => setAsking(true)}
                data-testid="dl-export"
              >
                {label}
              </Button>
            </>
          )}
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="dl-export-error">
          {error}
        </p>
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
          <li>Chưa đăng gì ra ngoài. Có thể mất vài phút.</li>
        </ul>
      </FormDialog>
      <DeliveryFileDialog file={preview} onClose={() => setPreview(null)} />
    </>
  );
}
