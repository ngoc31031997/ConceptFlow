import { useRef, useState } from "react";
import {
  animaticFileUrl,
  type AnimaticInfo,
  type AnimaticInputView,
  type AnimaticState,
} from "../../api/client";
import type { AnimaticReviewControls } from "../../hooks/useAnimaticReview";
import motionStyles from "../motion/motion.module.css";
import { sec } from "../motion/motionModel";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog } from "../ui";
import { buildInProgress, shotMarks, voiceBox, type ShotMark } from "./animaticModel";
import styles from "./animatic.module.css";

/** The props of AnimaticPlayerBlock. */
export interface AnimaticPlayerBlockProps {
  animatic: AnimaticReviewControls;
  state: AnimaticState;
  projectId: string;
  readOnly: boolean;
}

const MARK_CLASS: Record<ShotMark, string> = {
  issue: styles.shotIssue,
  resolved: styles.shotResolved,
  none: "",
};

/**
 * Block 2 of step 14: the run bar (the temporary narration voice and how many lines it has read,
 * reading the missing lines, "Tạo lại giọng đọc" behind a confirmation, "Dựng animatic"), where
 * the voice and the newest build stand, and the animatic
 * the draft uses: the player, a strip of its shots sized by duration (a shot with an open issue
 * in red; a click seeks the player to it) and the build's details.
 */
export function AnimaticPlayerBlock({
  animatic,
  state,
  projectId,
  readOnly,
}: AnimaticPlayerBlockProps) {
  const [confirmVoice, setConfirmVoice] = useState(false);
  const voice = voiceBox(state);
  const draft = state.status === "draft";
  const built = state.document?.animatic ?? null;
  const building = buildInProgress(state);
  const voiceTotal = voice?.lines_total ?? 0;
  const voiceReady = voice?.lines_ready ?? 0;
  const voiceMissing = voice?.state === "missing" && voiceTotal > 0;
  const voiceBusy = animatic.isPending("voice") || voice?.state === "reading";
  const canTouchVoice = draft && !readOnly && !voiceBusy && voiceTotal > 0;

  function regenerateVoice() {
    setConfirmVoice(false);
    void animatic.readVoice(true);
  }

  return (
    <>
      <div className={motionStyles.bar} data-testid="an-run-bar">
        <span className={researchStyles.hint}>
          Giọng đọc tạm: <strong>{voice?.voice_id || "chưa có"}</strong>
        </span>
        {voice && <VoiceChip voice={voice} />}
        {voiceMissing && (
          <Button
            variant="run"
            disabled={!canTouchVoice}
            onClick={() => void animatic.readVoice(false)}
            data-testid="an-voice-read-missing"
          >
            Đọc câu còn thiếu
          </Button>
        )}
        <Button
          variant={built ? "impact" : "run"}
          disabled={!canTouchVoice}
          onClick={() => setConfirmVoice(true)}
          data-testid="an-voice-regenerate"
        >
          {animatic.isPending("voice") ? "Đang gửi…" : "Tạo lại giọng đọc"}
        </Button>
        <span className={motionStyles.grow} />
        {building && state.build && (
          <span
            className={`${researchStyles.chip} ${researchStyles.chipRun}`}
            data-testid="an-build-chip"
          >
            Đang dựng · bản #{state.build.build_no}
          </span>
        )}
        <Button
          variant="run"
          disabled={readOnly || !state.can_build || animatic.isPending("build")}
          onClick={() => void animatic.build()}
          data-testid="an-build"
        >
          {building || animatic.isPending("build") ? "Đang dựng…" : "Dựng animatic"}
        </Button>
      </div>
      {voice?.state === "reading" && (
        <p className={storyboardStyles.notice} role="status" data-testid="an-voice-reading">
          Đang tạo giọng đọc {voiceReady}/{voiceTotal} câu; màn tự cập nhật khi đọc xong.
        </p>
      )}
      {draft && voiceMissing && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          data-testid="an-voice-missing"
        >
          Giọng đọc thiếu {voiceTotal - voiceReady} câu. Bấm “Đọc câu còn thiếu” trước khi dựng.
        </p>
      )}
      {!state.can_build && state.build_blocker && !building && (
        <p className={researchStyles.hint} data-testid="an-build-blocker">
          {state.build_blocker}
        </p>
      )}
      {animatic.errorFor("voice") && (
        <p className={researchStyles.error} role="alert" data-testid="an-voice-error">
          {animatic.errorFor("voice")}
        </p>
      )}
      {animatic.errorFor("build") && (
        <p className={researchStyles.error} role="alert" data-testid="an-build-error">
          {animatic.errorFor("build")}
        </p>
      )}
      {building && state.build && (
        <p className={storyboardStyles.notice} role="status" data-testid="an-build-running">
          Đang dựng bản #{state.build.build_no} (gửi lúc{" "}
          {new Date(state.build.requested_at).toLocaleString("vi-VN")}). Màn tự cập nhật khi dựng
          xong.
        </p>
      )}
      {state.build?.status === "failed" && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          role="alert"
          data-testid="an-build-failed"
        >
          Bản dựng #{state.build.build_no} hỏng: {state.build.error || "không rõ lý do"}
        </p>
      )}
      {built ? (
        <AnimaticPlayer projectId={projectId} built={built} marks={shotMarks(state.document)} />
      ) : (
        <p className={researchStyles.hint} data-testid="an-no-animatic">
          Chưa có animatic. Bấm “Dựng animatic” khi giọng đọc đã đủ câu.
        </p>
      )}
      <Dialog
        open={confirmVoice}
        onClose={() => setConfirmVoice(false)}
        title="Tạo lại giọng đọc?"
        hasInput={false}
        size="sm"
        testId="an-voice-dialog"
        footer={
          <>
            <Button
              variant="ghost"
              onClick={() => setConfirmVoice(false)}
              data-testid="an-voice-dialog-cancel"
            >
              Huỷ
            </Button>
            <Button
              variant={built ? "impact" : "run"}
              onClick={regenerateVoice}
              data-testid="an-voice-dialog-confirm"
            >
              Tạo lại giọng đọc
            </Button>
          </>
        }
      >
        <div className={storyboardStyles.notice} data-testid="an-voice-impact">
          <strong>Ảnh hưởng:</strong>
          <ul className={storyboardStyles.noticeList}>
            <li>
              Đọc lại cả {voiceTotal} câu bằng giọng {voice?.voice_id || "của dự án"}.
            </li>
            {built && <li>Animatic cần dựng lại với giọng mới.</li>}
            <li>Vấn đề đã ghi và tóm tắt được giữ.</li>
          </ul>
        </div>
      </Dialog>
    </>
  );
}

/** How many narration lines have a voice file: all of them, still being read, or some missing. */
function VoiceChip({ voice }: { voice: AnimaticInputView }) {
  const ready = voice.lines_ready ?? 0;
  const total = voice.lines_total ?? 0;
  const [tone, text] =
    voice.state === "ready"
      ? [researchStyles.chipOk, `đủ ${ready}/${total} câu`]
      : voice.state === "reading"
        ? [researchStyles.chipRun, `đang đọc ${ready}/${total}`]
        : [storyboardStyles.tagBad, total > 0 ? `thiếu ${total - ready} câu` : "chưa có câu"];
  return (
    <span className={`${researchStyles.chip} ${tone}`} data-testid="an-voice-chip">
      {text}
    </span>
  );
}

interface AnimaticPlayerProps {
  projectId: string;
  built: AnimaticInfo;
  marks: Map<string, ShotMark>;
}

/** The animatic video, its shot strip under it, and the build's details beside it. */
function AnimaticPlayer({ projectId, built, marks }: AnimaticPlayerProps) {
  const video = useRef<HTMLVideoElement>(null);
  const [time, setTime] = useState(0);
  const shots = built.shots ?? [];
  const current = shots.find((s) => time >= s.start_seconds && time < s.end_seconds);

  function seek(start: number) {
    if (video.current) video.current.currentTime = start;
    setTime(start);
  }

  return (
    <div className={styles.player} data-testid="an-player">
      <div className={styles.watch}>
        {/*
          No <track>: the animatic is a rough cut for pacing whose frames carry the shot id and
          the line being read, burnt in by video-assembly; there is no caption file to point at.
        */}
        {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
        <video
          key={built.animatic_path}
          ref={video}
          className={styles.video}
          src={animaticFileUrl(projectId, built.animatic_path)}
          controls
          preload="metadata"
          onTimeUpdate={(e) => setTime(e.currentTarget.currentTime)}
          data-testid="an-video"
        />
        {shots.length > 0 && (
          <>
            <div
              className={styles.strip}
              role="group"
              aria-label="Shot của animatic"
              data-testid="an-strip"
            >
              {shots.map((s) => {
                const mark = marks.get(s.shot_id) ?? "none";
                const here = current?.shot_id === s.shot_id;
                return (
                  <button
                    key={s.shot_id}
                    type="button"
                    className={`${styles.shot} ${MARK_CLASS[mark]} ${here ? styles.shotCurrent : ""}`}
                    style={{ flex: `${Math.max(s.end_seconds - s.start_seconds, 0.1)} 1 0` }}
                    title={`${s.shot_id} · ${sec(s.start_seconds)}–${sec(s.end_seconds)}${mark === "issue" ? " · có vấn đề đang mở" : ""}`}
                    aria-current={here ? "true" : undefined}
                    onClick={() => seek(s.start_seconds)}
                    data-mark={mark}
                    data-testid={`an-strip-${s.shot_id}`}
                  >
                    {s.shot_id}
                  </button>
                );
              })}
            </div>
            <p className={researchStyles.hint}>
              Đỏ: shot có vấn đề đang mở. Bấm một shot để nhảy tới.
            </p>
          </>
        )}
      </div>
      <dl className={styles.kv} data-testid="an-info">
        <dt>Thời lượng</dt>
        <dd data-testid="an-info-duration">
          {sec(built.duration_seconds)} · mục tiêu {sec(built.target_duration_seconds)}
        </dd>
        <dt>Đường dẫn</dt>
        <dd className={storyboardStyles.mono}>{built.animatic_path}</dd>
        <dt>Dựng lúc</dt>
        <dd>
          {new Date(built.built_at).toLocaleString("vi-VN")} · bản #{built.build_no}
        </dd>
        <dt>Tóm tắt</dt>
        <dd data-testid="an-info-summary">{built.summary || "Chưa có tóm tắt."}</dd>
      </dl>
    </div>
  );
}
