import { useState } from "react";
import { editFileUrl, type EditManifestState } from "../../api/client";
import type { EditManifestControls } from "../../hooks/useEditManifest";
import { usePictureLockProgress } from "../../hooks/usePictureLockProgress";
import { seconds, when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { buildCurrent, buildRunning, buildStageText, clock } from "./editModel";
import styles from "./editManifest.module.css";

/**
 * Block 4 of step 18: the build button below what it builds from, then the picture lock, the
 * voice-over the build joined from the narration lines, and the Creator's approval of that build.
 * The previous video stays until a new build is ready.
 */
export function EditPictureBlock({
  edit,
  state,
  projectId,
  readOnly,
  note,
  onNote,
}: {
  edit: EditManifestControls;
  state: EditManifestState;
  projectId: string;
  readOnly: boolean;
  note: string;
  onNote: (note: string) => void;
}) {
  const [building, setBuilding] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [playing, setPlaying] = useState(false);
  const running = buildRunning(state);
  const progress = usePictureLockProgress(projectId, running ? (state.build?.build_no ?? null) : null);
  const doc = state.document;
  const built = doc?.build ?? null;
  const draft = state.status === "draft";
  const current = buildCurrent(state);
  const approved = !!built && doc?.approval?.build_no === built.build_no && (!draft || current);
  const rs = state.render_settings;
  const total = doc?.timeline.total_seconds ?? 0;
  const file = (path: string) => editFileUrl(`/v1/projects/${projectId}/${path}`);
  const approvalError = edit.errorFor("approval");
  const voicePath = doc?.narration.voiceover_path ?? "";
  const approving = edit.isPending("approval");

  return (
    <>
      {running ? (
        <div className={motionStyles.bar} data-testid="ed-building">
          <span className={`${researchStyles.chip} ${researchStyles.chipRun}`}>Đang dựng b{state.build?.build_no}</span>
          <div className={styles.progress}>
            <span className={researchStyles.hint} role="status" data-testid="ed-build-stage">
              {buildStageText(state.build?.status, progress)} Màn tự cập nhật khi dựng xong.
            </span>
            <div
              className={styles.progressBar}
              role="progressbar"
              aria-label={`Tiến độ dựng b${state.build?.build_no}`}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={progress?.percent}
              data-testid="ed-build-progress"
            >
              <div className={styles.progressFill} style={{ width: `${progress?.percent ?? 0}%` }} />
            </div>
          </div>
          <Button variant="danger" disabled={readOnly} onClick={() => setCancelling(true)} data-testid="ed-cancel">
            Huỷ dựng
          </Button>
        </div>
      ) : (
        <div className={motionStyles.bar}>
          <span className={researchStyles.hint}>
            Dựng từ timeline khối 3 và lời dẫn khối 2; bản cũ giữ đến khi dựng xong.
            {draft && !state.can_build ? " Chưa dựng được: xem Máy kiểm." : ""}
          </span>
          <span className={motionStyles.grow} />
          <Button
            variant="run"
            disabled={readOnly || !draft || !state.can_build}
            onClick={() => setBuilding(true)}
            data-testid="ed-build"
          >
            Dựng picture lock
          </Button>
        </div>
      )}
      {state.build?.status === "failed" && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} role="alert" data-testid="ed-build-failed">
          Bản dựng b{state.build.build_no} lỗi: {state.build.error}
        </div>
      )}
      {built && doc ? (
        <div className={styles.picture}>
          {/* Subtitles are produced at delivery, so there is no caption file yet. */}
          {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
          <video className={styles.video} controls preload="metadata" src={file(doc.picture_lock_path)} data-testid="ed-video" />
          <dl className={storyboardStyles.kv}>
            <dt>Bản dựng</dt>
            <dd data-testid="ed-build-tag">
              b{built.build_no} · {!draft ? "bản đã chốt" : current ? "khớp timeline hiện tại" : "dựng từ dữ liệu cũ"}
            </dd>
            <dt>Tổng</dt>
            <dd>
              {clock(built.duration_seconds)} ({seconds(built.duration_seconds)}) · {rs.width}×{rs.height} · {rs.fps} fps
            </dd>
            <dt>File</dt>
            <dd className={storyboardStyles.mono}>{doc.picture_lock_path}</dd>
            {voicePath && (
              <>
                <dt>Lời dẫn</dt>
                <dd className={motionStyles.row}>
                  <span className={storyboardStyles.mono}>{voicePath}</span>
                  <Button variant="ghost" onClick={() => setPlaying(true)} data-testid="ed-voice-play">
                    ▶ Nghe lời dẫn
                  </Button>
                </dd>
              </>
            )}
            <dt>Dự án dựng</dt>
            <dd className={storyboardStyles.mono}>
              <a href={file(`${doc.edit_project_path}timeline.json`)} target="_blank" rel="noreferrer">
                {doc.edit_project_path}timeline.json
              </a>
            </dd>
            <dt>Dựng lúc</dt>
            <dd>{when(built.built_at)}</dd>
            <dt>Duyệt</dt>
            <dd>
              <div className={motionStyles.row}>
                {approved ? (
                  <>
                    <span className={chip("ok")} data-testid="ed-approved">
                      Đã duyệt b{built.build_no}
                    </span>
                    {draft && (
                      <Button
                        variant="ghost"
                        loading={approving}
                        disabled={readOnly || running}
                        onClick={() => void edit.approve(null)}
                        data-testid="ed-unapprove"
                      >
                        {approving ? "Đang bỏ duyệt…" : "Bỏ duyệt"}
                      </Button>
                    )}
                  </>
                ) : (
                  <Button
                    variant="primary"
                    loading={approving}
                    disabled={readOnly || !draft || running || !current}
                    onClick={() => void edit.approve(built.build_no)}
                    data-testid="ed-approve"
                  >
                    {approving ? "Đang duyệt…" : `Duyệt picture lock b${built.build_no}`}
                  </Button>
                )}
              </div>
              {draft && !current && !approved && (
                <p className={researchStyles.hint} data-testid="ed-approve-stale">
                  Bản này dựng từ dữ liệu cũ: dựng lại picture lock rồi mới duyệt được.
                </p>
              )}
              {approvalError && (
                <p className={researchStyles.error} role="alert" data-testid="ed-approve-error">
                  {approvalError}
                </p>
              )}
            </dd>
          </dl>
        </div>
      ) : (
        <p className={researchStyles.hint} data-testid="ed-no-video">
          Chưa có picture lock.
        </p>
      )}
      <FormDialog
        open={building}
        onClose={() => setBuilding(false)}
        title="Dựng picture lock?"
        confirmLabel="Bắt đầu dựng"
        onConfirm={() => edit.build(note.trim())}
        testId="ed-build-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => onNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho lần dựng (không bắt buộc)"
          aria-label="Ghi chú cho lần dựng"
        />
        <dl className={storyboardStyles.kv}>
          <dt>Timeline</dt>
          <dd>
            {state.clips.length} shot · {seconds(total)}
          </dd>
          <dt>Lời dẫn</dt>
          <dd>{state.narration_state.lines_total} câu</dd>
        </dl>
        <ul className={storyboardStyles.noticeList}>
          <li>Tạo bản picture lock mới; bản cũ giữ nguyên.</li>
          <li>Chưa chốt nên không bước sau nào phải làm lại.</li>
        </ul>
      </FormDialog>
      <FormDialog
        open={cancelling}
        onClose={() => setCancelling(false)}
        title="Huỷ dựng?"
        confirmLabel="Huỷ dựng"
        confirmVariant="danger"
        onConfirm={() => edit.cancel(state.build?.build_no ?? 0)}
        hasInput={false}
        size="sm"
        testId="ed-cancel-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>Kết quả của bản đang dựng bị bỏ; bản cũ (nếu có) giữ nguyên.</li>
          <li>video-assembly có thể vẫn chạy nốt.</li>
        </ul>
      </FormDialog>
      <Dialog
        open={playing}
        onClose={() => setPlaying(false)}
        title="Nghe lời dẫn"
        testId="ed-voice-dialog"
        footer={
          <Button variant="ghost" onClick={() => setPlaying(false)}>
            Đóng
          </Button>
        }
      >
        {/* The audio is the narration of the script itself; no caption file exists at this step. */}
        {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
        <audio className={styles.audio} controls autoPlay src={file(voicePath)} />
      </Dialog>
    </>
  );
}
