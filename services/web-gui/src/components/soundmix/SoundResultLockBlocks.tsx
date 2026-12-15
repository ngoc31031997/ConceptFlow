import { useRef, useState } from "react";
import { soundDocumentUrl, soundFileUrl, type SoundCheck, type SoundMixState } from "../../api/client";
import type { SoundMixControls } from "../../hooks/useSoundMix";
import glass from "../../styles/glass.module.css";
import { seconds, when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { mixCurrent, mixRunning } from "./soundModel";
import styles from "./soundMix.module.css";

const LEVELS = {
  error: { text: "Lỗi", tone: "bad" },
  pending: { text: "Chưa xong", tone: "wait" },
  warning: { text: "Cảnh báo", tone: "wait" },
} as const;

const number = (value: number | undefined, unit: string) =>
  value === undefined ? `— ${unit}` : `${value.toLocaleString("vi-VN", { maximumFractionDigits: 1 })} ${unit}`;

/** Block 5 of step 19: the mixed video and audio, the Creator's approval and the deterministic checks. */
export function SoundResultBlock({
  sound,
  state,
  projectId,
  readOnly,
  onReveal,
}: {
  sound: SoundMixControls;
  state: SoundMixState;
  projectId: string;
  readOnly: boolean;
  /** Scrolls to the track row a check is about. */
  onReveal: (trackId: string) => void;
}) {
  const video = useRef<HTMLVideoElement>(null);
  const doc = state.document;
  const mixed = doc?.mix ?? null;
  const draft = state.status === "draft";
  const current = mixCurrent(state);
  const approved = !!mixed && doc?.approval?.mix_no === mixed.mix_no && (!draft || current);
  const measured = doc?.measurements;
  const file = (path: string) => soundFileUrl(`/v1/projects/${projectId}/${path}`);
  const approvalError = sound.errorFor("approval");
  const approving = sound.isPending("approval");
  const t = state.thresholds;

  const seek = (at: number) => {
    if (!video.current) return;
    video.current.currentTime = at;
    video.current.scrollIntoView?.({ behavior: "smooth", block: "center" });
  };

  return (
    <>
      {state.mix?.status === "failed" && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="alert"
          data-testid="sm-mix-failed"
        >
          Bản mix m{state.mix.mix_no} lỗi: {state.mix.error}
        </div>
      )}
      {mixed && doc ? (
        <div className={styles.result}>
          <div className={researchStyles.body}>
            {/* Subtitles are produced at delivery, so there is no caption file yet. */}
            {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
            <video
              ref={video}
              className={styles.video}
              controls
              preload="metadata"
              src={file(doc.video_with_final_audio_path)}
              data-testid="sm-video"
            />
            {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
            <audio
              className={styles.audio}
              controls
              preload="none"
              src={file(doc.final_mix_path)}
              data-testid="sm-audio"
            />
          </div>
          <dl className={storyboardStyles.kv}>
            <dt>Bản mix</dt>
            <dd data-testid="sm-mix-tag">
              m{mixed.mix_no} · {!draft ? "bản đã chốt" : current ? "khớp track hiện tại" : "mix từ dữ liệu cũ"}
            </dd>
            <dt>Mix lúc</dt>
            <dd>{when(mixed.mixed_at)}</dd>
            <dt>Loudness</dt>
            <dd>{number(measured?.integrated_lufs, "LUFS")}</dd>
            <dt>True peak</dt>
            <dd>{number(measured?.true_peak_dbtp, "dBTP")}</dd>
            <dt>Duyệt</dt>
            <dd>
              <div className={motionStyles.row}>
                {approved ? (
                  <>
                    <span className={chip("ok")} data-testid="sm-approved">
                      Đã duyệt m{mixed.mix_no}
                    </span>
                    {draft && (
                      <Button
                        variant="ghost"
                        loading={approving}
                        disabled={readOnly || mixRunning(state)}
                        onClick={() => void sound.approve(null)}
                        data-testid="sm-unapprove"
                      >
                        {approving ? "Đang bỏ duyệt…" : "Bỏ duyệt"}
                      </Button>
                    )}
                  </>
                ) : (
                  <Button
                    variant="primary"
                    loading={approving}
                    disabled={readOnly || !draft || mixRunning(state) || !current}
                    onClick={() => void sound.approve(mixed.mix_no)}
                    data-testid="sm-approve"
                  >
                    {approving ? "Đang duyệt…" : `Đã nghe, duyệt bản mix m${mixed.mix_no}`}
                  </Button>
                )}
              </div>
              {draft && !current && !approved && (
                <p className={researchStyles.hint} data-testid="sm-approve-stale">
                  Bản mix này làm từ dữ liệu cũ: mix lại rồi mới duyệt được.
                </p>
              )}
              {approvalError && (
                <p className={researchStyles.error} role="alert" data-testid="sm-approve-error">
                  {approvalError}
                </p>
              )}
            </dd>
          </dl>
        </div>
      ) : (
        <p className={researchStyles.hint} data-testid="sm-no-mix">
          Chưa có bản mix. Video nghe thử hiện ở đây sau khi mix.
        </p>
      )}
      {draft && (
        <p className={researchStyles.hint} data-testid="sm-thresholds">
          Ngưỡng đang dùng: lời đọc cao hơn nền tối thiểu {t.clarity_error_lu} LU (khuyến nghị {t.clarity_warn_lu} LU) ·
          loudness lệch đích tối đa {t.loudness_tolerance_lu} LU · lệch tiếng/hình tối đa{" "}
          {Math.round(t.av_offset_tolerance_seconds * 1000)} ms · báo trước giấy phép {t.license_warn_days} ngày · tối
          đa {t.max_tracks} track.
        </p>
      )}
      {draft && state.checks.length === 0 && (
        <p className={researchStyles.hint} data-testid="sm-checks-clear">
          Không có lỗi hay cảnh báo.
        </p>
      )}
      {draft && state.checks.length > 0 && (
        <div className={researchStyles.body} data-testid="sm-checks">
          {state.checks.map((c: SoundCheck, i) => (
            <div key={`${c.code}-${c.track_id}-${c.line_id}-${i}`} className={motionStyles.checkRow}>
              <span className={chip(LEVELS[c.level].tone)}>{LEVELS[c.level].text}</span>
              <span className={motionStyles.grow}>
                <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
              </span>
              {c.track_id && (
                <Button variant="view" onClick={() => onReveal(c.track_id)} data-testid={`sm-check-open-${i}`}>
                  Mở {c.track_id}
                </Button>
              )}
              {c.at_seconds !== null && mixed && (
                <Button variant="view" onClick={() => seek(c.at_seconds ?? 0)} data-testid={`sm-check-seek-${i}`}>
                  Đến {seconds(c.at_seconds)}
                </Button>
              )}
            </div>
          ))}
        </div>
      )}
    </>
  );
}

/** Block 6 of step 19: the download, the lock and the unlock. */
export function SoundLockBlock({
  sound,
  state,
  projectId,
  readOnly,
  onLockChanged,
  onNext,
}: {
  sound: SoundMixControls;
  state: SoundMixState;
  projectId: string;
  readOnly: boolean;
  /** Runs after a lock or an unlock lands, so the step menu reads the gate again. */
  onLockChanged: () => void;
  /** Opens step 20; offered while the newest version is locked. */
  onNext: () => void;
}) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const isDraft = state.status === "draft";

  return (
    <>
      <p className={researchStyles.hint}>
        Chốt cố định sound-mix.json cùng final-mix.wav, video-with-final-audio.mp4 và giấy phép của từng track.
      </p>
      {isDraft && state.blockers.length > 0 && (
        <div className={storyboardStyles.notice} data-testid="sm-blockers">
          <strong>Chưa chốt được:</strong>
          <ul className={storyboardStyles.noticeList}>
            {state.blockers.map((b) => (
              <li key={b}>{b}</li>
            ))}
          </ul>
        </div>
      )}
      <div className={motionStyles.bar}>
        {state.status !== "empty" && (
          <a
            className={`${glass.ghostBtn} ${styles.download}`}
            href={soundDocumentUrl(projectId, isDraft)}
            download="sound-mix.json"
            data-testid="sm-download"
          >
            Tải sound-mix.json{isDraft ? " (bản nháp)" : ""}
          </a>
        )}
        <span className={motionStyles.grow} />
        {state.locked_version > 0 && (
          <span className={chip("ok")} data-testid="sm-locked">
            Đã chốt v{state.locked_version}
            {state.locked_at ? ` · ${when(state.locked_at)}` : ""}
          </span>
        )}
        {state.status === "locked" ? (
          <>
            <Button variant="impact" disabled={readOnly} onClick={() => setUnlocking(true)} data-testid="sm-unlock">
              Mở khoá để sửa
            </Button>
            <Button variant="primary" disabled={!state.can_continue} onClick={onNext} data-testid="sm-lock-next">
              Sang bước 20 · QC cuối
            </Button>
          </>
        ) : (
          <Button
            variant={state.locked_version > 0 ? "impact" : "primary"}
            disabled={readOnly || !isDraft || !state.can_lock}
            onClick={() => {
              setNote("");
              setLocking(true);
            }}
            data-testid="sm-lock"
          >
            Chốt sound-mix v{state.version || 1}
          </Button>
        )}
      </div>
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt sound-mix v${state.version}?`}
        confirmLabel={`Chốt v${state.version}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={async () => {
          await sound.lock(note.trim());
          onLockChanged();
        }}
        testId="sm-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
        />
        <ul className={storyboardStyles.noticeList}>
          <li>Tạo bản cố định v{state.version}; bước 20 (QC cuối) dùng bản này.</li>
          {state.locked_version > 0 && <li>Bước nào đã dùng v{state.locked_version} sẽ hiện “input đã đổi”.</li>}
        </ul>
      </FormDialog>
      <FormDialog
        open={unlocking}
        onClose={() => setUnlocking(false)}
        title="Mở khoá để sửa?"
        confirmLabel="Mở khoá"
        confirmVariant="impact"
        onConfirm={async () => {
          await sound.unlock();
          onLockChanged();
        }}
        hasInput={false}
        size="sm"
        testId="sm-unlock-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>
            Tạo bản nháp v{state.locked_version + 1} chép track và thông số từ v{state.locked_version}; phải mix và
            duyệt lại.
          </li>
          <li>Bước 20 vẫn dùng v{state.locked_version} cho tới khi bạn chốt lại.</li>
        </ul>
      </FormDialog>
    </>
  );
}
